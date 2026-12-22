package main

import (
	"os"
	"regexp"
	"strings"
	"testing"
)

const ciWorkflowPath = ".github/workflows/ci.yml"

const (
	ciPinnedCheckout = "actions/checkout@3d3c42e5aac5ba805825da76410c181273ba90b1"
	ciPinnedSetupGo  = "actions/setup-go@d8cbb8045d7f43706b9177cceb36c1f91a6644d5"
)

var ciMatrixEntryPattern = regexp.MustCompile(`(?m)^\s+-\s+goos:\s*(\S+)\s*\n\s+goarch:\s*(\S+)\s*$`)
var ciUsesPattern = regexp.MustCompile(`(?m)^\s+uses:\s*(\S+)`)
var ciJobGatingPattern = regexp.MustCompile(`(?m)^    (?:if|needs):`)

func readCIWorkflow(t *testing.T) string {
	t.Helper()
	data, err := os.ReadFile(ciWorkflowPath)
	if err != nil {
		t.Fatalf("read %s: %v", ciWorkflowPath, err)
	}
	return string(data)
}

func ciJobBlock(t *testing.T, workflow, jobID string) string {
	t.Helper()
	lines := strings.Split(workflow, "\n")
	header := "  " + jobID + ":"
	start := -1
	for i, line := range lines {
		if line == header {
			start = i
			break
		}
	}
	if start == -1 {
		t.Fatalf("workflow is missing job %q", jobID)
	}
	end := len(lines)
	for i := start + 1; i < len(lines); i++ {
		line := lines[i]
		trimmed := strings.TrimSpace(line)
		if trimmed == "" || strings.HasPrefix(trimmed, "#") {
			continue
		}
		if !strings.HasPrefix(line, " ") {
			end = i
			break
		}
		if strings.HasPrefix(line, "  ") && !strings.HasPrefix(line, "   ") {
			end = i
			break
		}
	}
	return strings.Join(lines[start:end], "\n")
}

func TestCIWorkflowCrossBuildMatrix(t *testing.T) {
	workflow := readCIWorkflow(t)
	if count := strings.Count(workflow, "\n  cross_build_targets:"); count != 1 {
		t.Fatalf("expected exactly one cross_build_targets job, found %d", count)
	}
	block := ciJobBlock(t, workflow, "cross_build_targets")
	for _, want := range []string{
		`name: "Cross-build: ${{ matrix.goos }}/${{ matrix.goarch }}"`,
	} {
		if !strings.Contains(block, want) {
			t.Errorf("cross_build_targets is missing %q", want)
		}
	}
	matches := ciMatrixEntryPattern.FindAllStringSubmatch(block, -1)
	want := []string{
		"linux/arm64",
		"darwin/amd64",
		"darwin/arm64",
		"windows/amd64",
		"windows/arm64",
	}
	if len(matches) != len(want) {
		t.Fatalf("expected %d matrix entries, got %d in:\n%s", len(want), len(matches), block)
	}
	got := make(map[string]bool, len(matches))
	for _, match := range matches {
		got[match[1]+"/"+match[2]] = true
	}
	for _, target := range want {
		if !got[target] {
			t.Errorf("cross-build matrix is missing %s", target)
		}
	}
	if len(got) != len(want) {
		t.Errorf("cross-build matrix contains duplicate or unexpected targets: %v", got)
	}
	if got["linux/amd64"] {
		t.Errorf("linux/amd64 is covered by build_vet and must not be duplicated in the cross-build matrix")
	}
}

func TestCIWorkflowCrossBuildSteps(t *testing.T) {
	block := ciJobBlock(t, readCIWorkflow(t), "cross_build_targets")
	vetIndex := strings.Index(block, "go vet ./...")
	buildIndex := strings.Index(block, "go build ./...")
	if vetIndex == -1 || buildIndex == -1 {
		t.Fatalf("cross_build must run go vet ./... and go build ./..., got:\n%s", block)
	}
	if vetIndex >= buildIndex {
		t.Fatalf("cross_build must run go vet ./... before go build ./..., got:\n%s", block)
	}
	for _, want := range []string{
		"GOOS: ${{ matrix.goos }}",
		"GOARCH: ${{ matrix.goarch }}",
	} {
		if !strings.Contains(block, want) {
			t.Errorf("cross_build is missing %q", want)
		}
	}
}

func TestCIWorkflowCrossBuildFailFast(t *testing.T) {
	block := ciJobBlock(t, readCIWorkflow(t), "cross_build_targets")
	if !strings.Contains(block, "fail-fast: false") {
		t.Fatalf("cross_build must set fail-fast: false, got:\n%s", block)
	}
	if strings.Contains(block, "fail-fast: true") {
		t.Fatalf("cross_build must not set fail-fast: true")
	}
}

func TestCIWorkflowCrossBuildPinsAndTimeout(t *testing.T) {
	block := ciJobBlock(t, readCIWorkflow(t), "cross_build_targets")
	for _, want := range []string{
		"runs-on: ubuntu-latest",
		"timeout-minutes: 15",
		ciPinnedCheckout,
		ciPinnedSetupGo,
	} {
		if !strings.Contains(block, want) {
			t.Errorf("cross_build is missing %q", want)
		}
	}
	uses := ciUsesPattern.FindAllStringSubmatch(block, -1)
	if len(uses) != 2 {
		t.Fatalf("cross_build must use exactly checkout and setup-go, found %d", len(uses))
	}
	for _, use := range uses {
		if use[1] != ciPinnedCheckout && use[1] != ciPinnedSetupGo {
			t.Errorf("cross_build uses an unexpected or unpinned action %q", use[1])
		}
	}
}

func TestCIWorkflowCrossBuildTrigger(t *testing.T) {
	block := ciJobBlock(t, readCIWorkflow(t), "cross_build_targets")
	if match := ciJobGatingPattern.FindString(block); match != "" {
		t.Fatalf("cross_build must not be gated by job-level %q", strings.TrimSpace(match))
	}
	if strings.Contains(block, "needs.changes") {
		t.Fatalf("cross_build must not depend on changed-area outputs")
	}
}

func TestCIWorkflowBuildVetHasNoWindowsCrossSteps(t *testing.T) {
	block := ciJobBlock(t, readCIWorkflow(t), "build_vet")
	for _, unwanted := range []string{
		"Build & vet for Windows",
		"GOOS: windows",
		"GOARCH=amd64",
		"GOARCH=arm64",
	} {
		if strings.Contains(block, unwanted) {
			t.Errorf("build_vet must not contain legacy Windows cross-compile step %q", unwanted)
		}
	}
	for _, want := range []string{
		`name: "Linux/amd64: build, vet & tests"`,
		"go build ./...",
		"go vet ./...",
		`go test "${package_list[@]}" -race -timeout 20m`,
		"verify-cli-interactive.py",
	} {
		if !strings.Contains(block, want) {
			t.Errorf("build_vet lost required host step %q", want)
		}
	}
}

func TestCIWorkflowExistingPlatformJobsPreserved(t *testing.T) {
	workflow := readCIWorkflow(t)
	windows := ciJobBlock(t, workflow, "windows-db-test")
	for _, want := range []string{
		"runs-on: windows-latest",
		"go test ./internal/db/...",
	} {
		if !strings.Contains(windows, want) {
			t.Errorf("windows-db-test is missing %q", want)
		}
	}
	macos := ciJobBlock(t, workflow, "macos-keyring-test")
	for _, want := range []string{
		"runs-on: macos-latest",
		"continue-on-error: true",
		"go test ./internal/config/... -v",
		"needs: [changes]",
	} {
		if !strings.Contains(macos, want) {
			t.Errorf("macos-keyring-test is missing %q", want)
		}
	}
}

func TestCIWorkflowAggregateGateIncludesCrossBuild(t *testing.T) {
	block := ciJobBlock(t, readCIWorkflow(t), "build-test")
	for _, want := range []string{
		"needs: [build_vet, ui_test, cross_build_targets]",
		"CROSS_BUILD: ${{ needs.cross_build_targets.result }}",
		`"$CROSS_BUILD" != "success"`,
	} {
		if !strings.Contains(block, want) {
			t.Errorf("build-test aggregate gate is missing %q", want)
		}
	}
}

func TestCIWorkflowCrossBuildCgoDisabled(t *testing.T) {
	block := ciJobBlock(t, readCIWorkflow(t), "cross_build_targets")
	if !strings.Contains(block, `CGO_ENABLED: "0"`) {
		t.Fatalf("cross_build must set CGO_ENABLED: \"0\" to match the release build")
	}
	releaseScript, err := os.ReadFile("scripts/build-release.sh")
	if err != nil {
		t.Fatalf("read scripts/build-release.sh: %v", err)
	}
	if !strings.Contains(string(releaseScript), "CGO_ENABLED=0 go build") {
		t.Fatalf("scripts/build-release.sh no longer builds with CGO_ENABLED=0")
	}
}

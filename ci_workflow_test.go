package main

import (
	"os"
	"regexp"
	"strings"
	"testing"
)

const ciWorkflowPath = ".github/workflows/ci.yml"

const (
	ciPinnedCheckout  = "actions/checkout@3d3c42e5aac5ba805825da76410c181273ba90b1"
	ciPinnedSetupGo   = "actions/setup-go@d8cbb8045d7f43706b9177cceb36c1f91a6644d5"
	ciActionlintImage = "rhysd/actionlint@sha256:b1934ee5f1c509618f2508e6eb47ee0d3520686341fec936f3b79331f9315667"
	ciShellcheckImage = "koalaman/shellcheck@sha256:58f379f5dc85dd049c9795f66706745f7cf9c8638f5149f4a5b87c0d42de4149"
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
	if count := strings.Count(workflow, "\n  build_cross_targets:"); count != 1 {
		t.Fatalf("expected exactly one build_cross_targets job, found %d", count)
	}
	block := ciJobBlock(t, workflow, "build_cross_targets")
	for _, want := range []string{
		`name: "Build: cross ${{ matrix.goos }}/${{ matrix.goarch }}"`,
	} {
		if !strings.Contains(block, want) {
			t.Errorf("build_cross_targets is missing %q", want)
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
	block := ciJobBlock(t, readCIWorkflow(t), "build_cross_targets")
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
	block := ciJobBlock(t, readCIWorkflow(t), "build_cross_targets")
	if !strings.Contains(block, "fail-fast: false") {
		t.Fatalf("cross_build must set fail-fast: false, got:\n%s", block)
	}
	if strings.Contains(block, "fail-fast: true") {
		t.Fatalf("cross_build must not set fail-fast: true")
	}
}

func TestCIWorkflowCrossBuildPinsAndTimeout(t *testing.T) {
	block := ciJobBlock(t, readCIWorkflow(t), "build_cross_targets")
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
	block := ciJobBlock(t, readCIWorkflow(t), "build_cross_targets")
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
		`name: "Build: Linux/amd64 (vet, tests, CLI)"`,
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
		`name: "Gate: required checks"`,
		"needs: [changes, build_vet, ui_test, build_cross_targets, windows-db-test, lint, workflow_lint, vulncheck]",
		"CHANGES: ${{ needs.changes.result }}",
		"BUILD_VET: ${{ needs.build_vet.result }}",
		"UI_TEST: ${{ needs.ui_test.result }}",
		"BUILD_CROSS: ${{ needs.build_cross_targets.result }}",
		"WINDOWS_DB: ${{ needs['windows-db-test'].result }}",
		"LINT: ${{ needs.lint.result }}",
		"WORKFLOW_LINT: ${{ needs.workflow_lint.result }}",
		"VULNCHECK: ${{ needs.vulncheck.result }}",
		`"$CHANGES" != "success"`,
		`"$BUILD_VET" != "success"`,
		`"$UI_TEST" != "success"`,
		`"$BUILD_CROSS" != "success"`,
		`"$WINDOWS_DB" != "success"`,
		`"$LINT" != "success"`,
		`"$WORKFLOW_LINT" != "success"`,
		`"$VULNCHECK" != "success"`,
		"if: always()",
	} {
		if !strings.Contains(block, want) {
			t.Errorf("build-test aggregate gate is missing %q", want)
		}
	}
	if strings.Contains(block, "macos-keyring-test") {
		t.Errorf("macos-keyring-test must stay outside the required aggregate gate")
	}
}

func TestCIWorkflowJobTaxonomyAndCoverageMap(t *testing.T) {
	workflow := readCIWorkflow(t)
	for _, want := range []string{
		"# CI coverage map",
		"# Gate: required checks",
		"# Test: macOS Keychain",
		"# Check: workflow & shell lint",
	} {
		if !strings.Contains(workflow, want) {
			t.Errorf("ci.yml header coverage map is missing %q", want)
		}
	}
	wantNames := map[string]string{
		"changes":             `name: "Check: changed areas"`,
		"build_vet":           `name: "Build: Linux/amd64 (vet, tests, CLI)"`,
		"build_cross_targets": `name: "Build: cross ${{ matrix.goos }}/${{ matrix.goarch }}"`,
		"ui_test":             `name: "Test: UI race (shard ${{ matrix.shard }})"`,
		"build-test":          `name: "Gate: required checks"`,
		"windows-db-test":     `name: "Test: Windows database"`,
		"macos-keyring-test":  `name: "Test: macOS Keychain"`,
		"lint":                `name: "Check: Go lint"`,
		"workflow_lint":       `name: "Check: workflow & shell lint"`,
		"vulncheck":           `name: "Check: vulnerability scan"`,
	}
	for jobID, want := range wantNames {
		block := ciJobBlock(t, workflow, jobID)
		if !strings.Contains(block, want) {
			t.Errorf("job %s is missing display name %q", jobID, want)
		}
	}
}

func TestCIWorkflowWorkflowLintJob(t *testing.T) {
	block := ciJobBlock(t, readCIWorkflow(t), "workflow_lint")
	for _, want := range []string{
		`name: "Check: workflow & shell lint"`,
		"runs-on: ubuntu-latest",
		"timeout-minutes: 10",
		ciPinnedCheckout,
		ciActionlintImage,
		ciShellcheckImage,
		".github/workflows/*.yml",
		`git ls-files '*.sh'`,
		"-S warning",
	} {
		if !strings.Contains(block, want) {
			t.Errorf("workflow_lint is missing %q", want)
		}
	}
	uses := ciUsesPattern.FindAllStringSubmatch(block, -1)
	if len(uses) != 1 || uses[0][1] != ciPinnedCheckout {
		t.Errorf("workflow_lint must use only the pinned checkout action, found %v", uses)
	}
	if strings.Contains(block, "rhysd/actionlint:latest") || strings.Contains(block, "koalaman/shellcheck:v") {
		t.Errorf("workflow_lint must use digest-pinned Docker images, not mutable tags")
	}
}

func TestCIWorkflowReleaseGlobUsesDotPrefix(t *testing.T) {
	data, err := os.ReadFile(".github/workflows/release.yml")
	if err != nil {
		t.Fatalf("read release.yml: %v", err)
	}
	release := string(data)
	if !strings.Contains(release, "sha256sum ./*.tar.gz ./*.zip > SHA256SUMS") {
		t.Errorf("release.yml must use dash-safe ./ globs for sha256sum")
	}
	if strings.Contains(release, "sha256sum *.tar.gz *.zip") {
		t.Errorf("release.yml still contains dash-unsafe sha256sum globs")
	}
}

func TestCIWorkflowCrossBuildCgoDisabled(t *testing.T) {
	block := ciJobBlock(t, readCIWorkflow(t), "build_cross_targets")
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

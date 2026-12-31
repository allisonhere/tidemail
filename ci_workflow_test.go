package main

import (
	"os"
	"os/exec"
	"path/filepath"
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
	for _, want := range []string{
		"needs: [changes]",
		"if: needs.changes.outputs.go == 'true'",
	} {
		if !strings.Contains(block, want) {
			t.Errorf("build_cross_targets is missing trigger %q", want)
		}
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
		"- name: Vet\n        env:\n          CGO_ENABLED: \"0\"\n        run: go vet ./...",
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
	if strings.Contains(workflow, "macos-keyring-test") {
		t.Errorf("macos-keyring-test must not be part of pull-request CI")
	}
}

func TestMacOSKeychainWorkflowSeparate(t *testing.T) {
	data, err := os.ReadFile(".github/workflows/macos-keychain.yml")
	if err != nil {
		t.Fatalf("read macos-keychain.yml: %v", err)
	}
	workflow := string(data)
	for _, want := range []string{
		"name: macOS Keychain",
		"workflow_dispatch:",
		"schedule:",
		"pull_request:",
		"push:",
		"internal/config/**",
		"go.mod",
		"go.sum",
		".github/workflows/**",
		".github/scripts/**",
		"runs-on: macos-latest",
		ciPinnedCheckout,
		ciPinnedSetupGo,
		"go test ./internal/config/... -v",
		"permissions:\n  contents: read",
		"concurrency:",
		"cancel-in-progress: ${{ github.event_name == 'pull_request' }}",
	} {
		if !strings.Contains(workflow, want) {
			t.Errorf("macos-keychain.yml is missing %q", want)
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

func TestCIWorkflowAggregateGateSkippedSemantics(t *testing.T) {
	block := ciJobBlock(t, readCIWorkflow(t), "build-test")
	for _, want := range []string{
		"GO_CHANGED: ${{ needs.changes.outputs.go }}",
		"SHELL_WORKFLOW_CHANGED: ${{ needs.changes.outputs.shell_workflow }}",
		"check_required() {",
		`if [ "$result" = "skipped" ] && [ "$changed" = "false" ]; then`,
		`echo "$name did not succeed: result=$result changed=$changed"`,
		`if [ "$CHANGES" != "success" ]; then`,
		`check_required "Build: Linux/amd64" "$BUILD_VET" "$GO_CHANGED"`,
		`check_required "Test: UI race" "$UI_TEST" "$GO_CHANGED"`,
		`check_required "Build: cross" "$BUILD_CROSS" "$GO_CHANGED"`,
		`check_required "Test: Windows database" "$WINDOWS_DB" "$GO_CHANGED"`,
		`check_required "Check: Go lint" "$LINT" "$GO_CHANGED"`,
		`check_required "Check: vulnerability scan" "$VULNCHECK" "$GO_CHANGED"`,
		`check_required "Check: workflow & shell lint" "$WORKFLOW_LINT" "$SHELL_WORKFLOW_CHANGED"`,
	} {
		if !strings.Contains(block, want) {
			t.Errorf("build-test skipped semantics are missing %q", want)
		}
	}
}

func TestCIWorkflowAggregateGateBehavior(t *testing.T) {
	script := ciJobRunScript(t, ciJobBlock(t, readCIWorkflow(t), "build-test"))
	base := map[string]string{
		"PATH":                   os.Getenv("PATH"),
		"CHANGES":                "success",
		"GO_CHANGED":             "false",
		"SHELL_WORKFLOW_CHANGED": "false",
		"BUILD_VET":              "skipped",
		"UI_TEST":                "skipped",
		"BUILD_CROSS":            "skipped",
		"WINDOWS_DB":             "skipped",
		"LINT":                   "skipped",
		"WORKFLOW_LINT":          "skipped",
		"VULNCHECK":              "skipped",
	}
	cases := []struct {
		name    string
		changes map[string]string
		wantErr bool
	}{
		{
			name:    "docs only skips everything",
			changes: map[string]string{},
		},
		{
			name: "shell or workflow change runs Go jobs and workflow lint",
			changes: map[string]string{
				"GO_CHANGED":             "true",
				"SHELL_WORKFLOW_CHANGED": "true",
				"BUILD_VET":              "success",
				"UI_TEST":                "success",
				"BUILD_CROSS":            "success",
				"WINDOWS_DB":             "success",
				"LINT":                   "success",
				"VULNCHECK":              "success",
				"WORKFLOW_LINT":          "success",
			},
		},
		{
			name: "go only skips workflow lint",
			changes: map[string]string{
				"GO_CHANGED":  "true",
				"BUILD_VET":   "success",
				"UI_TEST":     "success",
				"BUILD_CROSS": "success",
				"WINDOWS_DB":  "success",
				"LINT":        "success",
				"VULNCHECK":   "success",
			},
		},
		{
			name: "unexpected skipped Go job fails",
			changes: map[string]string{
				"GO_CHANGED":  "true",
				"BUILD_VET":   "skipped",
				"UI_TEST":     "success",
				"BUILD_CROSS": "success",
				"WINDOWS_DB":  "success",
				"LINT":        "success",
				"VULNCHECK":   "success",
			},
			wantErr: true,
		},
		{
			name: "failed Go job fails",
			changes: map[string]string{
				"GO_CHANGED":  "true",
				"BUILD_VET":   "failure",
				"UI_TEST":     "success",
				"BUILD_CROSS": "success",
				"WINDOWS_DB":  "success",
				"LINT":        "success",
				"VULNCHECK":   "success",
			},
			wantErr: true,
		},
		{
			name: "unexpected skipped workflow lint fails",
			changes: map[string]string{
				"SHELL_WORKFLOW_CHANGED": "true",
				"WORKFLOW_LINT":          "skipped",
			},
			wantErr: true,
		},
		{
			name: "failed changed-areas detector fails",
			changes: map[string]string{
				"CHANGES": "failure",
			},
			wantErr: true,
		},
		{
			name: "cancelled Go job fails",
			changes: map[string]string{
				"GO_CHANGED":  "true",
				"BUILD_VET":   "cancelled",
				"UI_TEST":     "success",
				"BUILD_CROSS": "success",
				"WINDOWS_DB":  "success",
				"LINT":        "success",
				"VULNCHECK":   "success",
			},
			wantErr: true,
		},
		{
			name: "empty GO_CHANGED does not accept skipped Go jobs",
			changes: map[string]string{
				"GO_CHANGED": "",
			},
			wantErr: true,
		},
		{
			name: "empty SHELL_WORKFLOW_CHANGED does not accept skipped workflow lint",
			changes: map[string]string{
				"SHELL_WORKFLOW_CHANGED": "",
			},
			wantErr: true,
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			dir := t.TempDir()
			path := filepath.Join(dir, "gate.sh")
			if err := os.WriteFile(path, []byte(script), 0o644); err != nil {
				t.Fatalf("write gate script: %v", err)
			}
			envMap := map[string]string{}
			for k, v := range base {
				envMap[k] = v
			}
			for k, v := range tc.changes {
				envMap[k] = v
			}
			env := make([]string, 0, len(envMap))
			for k, v := range envMap {
				env = append(env, k+"="+v)
			}
			cmd := exec.Command("sh", path)
			cmd.Env = env
			out, err := cmd.CombinedOutput()
			if tc.wantErr && err == nil {
				t.Fatalf("expected gate failure, got success:\n%s", out)
			}
			if !tc.wantErr && err != nil {
				t.Fatalf("expected gate success, got %v:\n%s", err, out)
			}
		})
	}
}

func ciJobRunScript(t *testing.T, block string) string {
	t.Helper()
	lines := strings.Split(block, "\n")
	for i, line := range lines {
		if strings.TrimSpace(line) != "run: |" {
			continue
		}
		indent := len(line) - len(strings.TrimLeft(line, " "))
		var script []string
		for _, next := range lines[i+1:] {
			if strings.TrimSpace(next) == "" {
				script = append(script, "")
				continue
			}
			nextIndent := len(next) - len(strings.TrimLeft(next, " "))
			if nextIndent <= indent {
				break
			}
			script = append(script, next[indent+2:])
		}
		return strings.Join(script, "\n")
	}
	t.Fatalf("workflow job has no run: | script")
	return ""
}

func TestCIWorkflowChangeClassOutputs(t *testing.T) {
	workflow := readCIWorkflow(t)
	for _, want := range []string{
		`CHANGE_GO: '^(.*\.go$|go\.mod$|go\.sum$|go\.work$|\.golangci\.ya?ml$|CHANGELOG\.md$|man/|internal/|cmd/|mailcore/|templates/|examples/|docs/plugins/|scripts/|packaging/|\.github/|.*\.sh$|keybindings\.csv$)'`,
		`CHANGE_SHELL_WORKFLOW: '^(\.github/(workflows/.*\.ya?ml|scripts/.*)|.*\.sh$)'`,
		"go: ${{ steps.filter.outputs.go }}",
		"shell_workflow: ${{ steps.filter.outputs.shell_workflow }}",
		"sh .github/scripts/change-classes.sh go shell_workflow",
	} {
		if !strings.Contains(workflow, want) {
			t.Errorf("ci.yml change-class wiring is missing %q", want)
		}
	}
}

func TestCIWorkflowConditionalJobGating(t *testing.T) {
	workflow := readCIWorkflow(t)
	for _, jobID := range []string{
		"build_vet",
		"build_cross_targets",
		"ui_test",
		"windows-db-test",
		"lint",
		"vulncheck",
	} {
		block := ciJobBlock(t, workflow, jobID)
		for _, want := range []string{
			"needs: [changes]",
			"if: needs.changes.outputs.go == 'true'",
		} {
			if !strings.Contains(block, want) {
				t.Errorf("%s is missing conditional gating %q", jobID, want)
			}
		}
	}
	wf := ciJobBlock(t, workflow, "workflow_lint")
	for _, want := range []string{
		"needs: [changes]",
		"if: needs.changes.outputs.shell_workflow == 'true'",
	} {
		if !strings.Contains(wf, want) {
			t.Errorf("workflow_lint is missing conditional gating %q", want)
		}
	}
}

func TestChangeClassesClassifyGoAndShellWorkflowChanges(t *testing.T) {
	script, err := filepath.Abs(".github/scripts/change-classes.sh")
	if err != nil {
		t.Fatalf("resolve change-classes.sh: %v", err)
	}
	env := []string{
		"PATH=" + os.Getenv("PATH"),
		"G_EVENT_NAME=push",
		`CHANGE_GO=^(.*\.go$|go\.mod$|go\.sum$|go\.work$|\.golangci\.ya?ml$|CHANGELOG\.md$|man/|internal/|cmd/|mailcore/|templates/|examples/|docs/plugins/|scripts/|packaging/|\.github/|.*\.sh$|keybindings\.csv$)`,
		`CHANGE_SHELL_WORKFLOW=^(\.github/(workflows/.*\.ya?ml|scripts/.*)|.*\.sh$)`,
	}
	cases := []struct {
		name  string
		files []string
		want  map[string]string
	}{
		{
			name:  "shell only",
			files: []string{"scripts/example.sh"},
			want:  map[string]string{"go": "true", "shell_workflow": "true"},
		},
		{
			name:  "workflow only",
			files: []string{".github/workflows/ci.yml"},
			want:  map[string]string{"go": "true", "shell_workflow": "true"},
		},
		{
			name:  "install script is go-tested",
			files: []string{"install.sh"},
			want:  map[string]string{"go": "true", "shell_workflow": "true"},
		},
		{
			name:  "aur template is go-tested",
			files: []string{"packaging/aur/PKGBUILD.in"},
			want:  map[string]string{"go": "true", "shell_workflow": "false"},
		},
		{
			name:  "cli smoke script is go-tested",
			files: []string{"scripts/verify-cli-interactive.py"},
			want:  map[string]string{"go": "true", "shell_workflow": "false"},
		},
		{
			name:  "go only",
			files: []string{"internal/ui/example.go"},
			want:  map[string]string{"go": "true", "shell_workflow": "false"},
		},
		{
			name:  "go test embed input",
			files: []string{"internal/ui/guides/example.md"},
			want:  map[string]string{"go": "true", "shell_workflow": "false"},
		},
		{
			name:  "docs only",
			files: []string{"docs/themes.md"},
			want:  map[string]string{"go": "false", "shell_workflow": "false"},
		},
		{
			name:  "config go",
			files: []string{"internal/config/example.go"},
			want:  map[string]string{"go": "true", "shell_workflow": "false"},
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			dir := t.TempDir()
			gitRun(t, dir, "init", "-q")
			writeTempRepoFile(t, filepath.Join(dir, "base.txt"))
			gitRun(t, dir, "add", "base.txt")
			gitRun(t, dir, "-c", "user.name=test", "-c", "user.email=test@example.com", "commit", "-q", "-m", "base")
			base := gitRun(t, dir, "rev-parse", "HEAD")
			for _, file := range tc.files {
				writeTempRepoFile(t, filepath.Join(dir, file))
			}
			gitRun(t, dir, "add", "-A")
			gitRun(t, dir, "-c", "user.name=test", "-c", "user.email=test@example.com", "commit", "-q", "-m", "change")
			head := gitRun(t, dir, "rev-parse", "HEAD")
			output := filepath.Join(t.TempDir(), "github-output")
			if err := os.WriteFile(output, nil, 0o644); err != nil {
				t.Fatalf("create github output: %v", err)
			}
			cmd := exec.Command("sh", script, "go", "shell_workflow")
			cmd.Dir = dir
			cmd.Env = append(append([]string{}, env...),
				"G_BEFORE="+base,
				"G_SHA="+head,
				"GITHUB_OUTPUT="+output,
			)
			if out, err := cmd.CombinedOutput(); err != nil {
				t.Fatalf("change-classes.sh failed: %v\n%s", err, out)
			}
			data, err := os.ReadFile(output)
			if err != nil {
				t.Fatalf("read github output: %v", err)
			}
			got := map[string]string{}
			for _, line := range strings.Split(strings.TrimSpace(string(data)), "\n") {
				key, value, ok := strings.Cut(line, "=")
				if !ok {
					t.Fatalf("malformed output line %q", line)
				}
				got[key] = value
			}
			for key, want := range tc.want {
				if got[key] != want {
					t.Errorf("class %s = %q, want %q (all outputs: %v)", key, got[key], want, got)
				}
			}
		})
	}
}

func gitRun(t *testing.T, dir string, args ...string) string {
	t.Helper()
	cmd := exec.Command("git", append([]string{"-C", dir}, args...)...)
	out, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("git %v failed: %v\n%s", args, err, out)
	}
	return strings.TrimSpace(string(out))
}

func writeTempRepoFile(t *testing.T, path string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatalf("mkdir %s: %v", filepath.Dir(path), err)
	}
	if err := os.WriteFile(path, []byte("test\n"), 0o644); err != nil {
		t.Fatalf("write %s: %v", path, err)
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
		"--network none",
		"$PWD:/repo:ro",
		"find .github/workflows -maxdepth 1 -type f",
		"-name '*.yml'",
		"-name '*.yaml'",
		`git ls-files '*.sh'`,
		"-S warning --",
		"needs: [changes]",
		"if: needs.changes.outputs.shell_workflow == 'true'",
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

// A cache written by ordinary CI could put changed code into signed binaries.
func TestReleaseWorkflowDoesNotRestoreGoCaches(t *testing.T) {
	data, err := os.ReadFile(".github/workflows/release.yml")
	if err != nil {
		t.Fatalf("read release.yml: %v", err)
	}
	setups := 0
	for _, step := range strings.Split(string(data), "\n      - ")[1:] {
		if strings.Contains(step, "uses: actions/cache") {
			t.Errorf("release.yml restores a cache:\n%s", step)
		}
		if !strings.Contains(step, "uses: actions/setup-go@") {
			continue
		}
		setups++
		if !regexp.MustCompile(`(?m)^          cache: false$`).MatchString(step) {
			t.Errorf("setup-go in release.yml must set cache: false:\n%s", step)
		}
	}
	if setups == 0 {
		t.Error("release.yml has no setup-go step")
	}
}

func TestCIWorkflowReleaseGlobsPreserveChecksumFormat(t *testing.T) {
	data, err := os.ReadFile(".github/workflows/release.yml")
	if err != nil {
		t.Fatalf("read release.yml: %v", err)
	}
	release := string(data)
	if !strings.Contains(release, "sha256sum -- *.tar.gz *.zip install.sh tidemail-icon.png > SHA256SUMS") {
		t.Errorf("release.yml must use dash-safe -- globs while keeping bare filenames in SHA256SUMS")
	}
	for _, unwanted := range []string{
		"sha256sum ./*.tar.gz ./*.zip",
		"sha256sum ./*.tar.gz *.zip",
		"sha256sum -- ./*.tar.gz",
	} {
		if strings.Contains(release, unwanted) {
			t.Errorf("release.yml must not prefix archive names in SHA256SUMS (%q)", unwanted)
		}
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

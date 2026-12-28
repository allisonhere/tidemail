package main

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

func runDeployBash(t *testing.T, extraEnv []string, body string) (string, error) {
	t.Helper()
	script := "source ./deploy.sh\n" + body
	cmd := exec.Command("bash", "-c", script)
	cmd.Env = append(os.Environ(), extraEnv...)
	out, err := cmd.CombinedOutput()
	return string(out), err
}

func TestDeployImmutableReleasesState(t *testing.T) {
	cases := map[string]struct {
		out  string
		code string
		want string
	}{
		"enabled":  {out: "true", code: "0", want: "enabled"},
		"disabled": {out: "false", code: "0", want: "disabled"},
		"404":      {out: "gh: Not Found (HTTP 404)", code: "1", want: "disabled"},
		"error":    {out: "connection refused", code: "1", want: "error:connection refused"},
	}
	for name, tc := range cases {
		t.Run(name, func(t *testing.T) {
			body := `gh() { printf '%s\n' "$FAKE_GH_OUT"; return "$FAKE_GH_RC"; }
REPO=allisonhere/tidemail
immutable_releases_state
`
			out, err := runDeployBash(t, []string{"FAKE_GH_OUT=" + tc.out, "FAKE_GH_RC=" + tc.code}, body)
			if err != nil {
				t.Fatalf("script failed: %v\n%s", err, out)
			}
			if strings.TrimSpace(out) != tc.want {
				t.Fatalf("state = %q, want %q", strings.TrimSpace(out), tc.want)
			}
		})
	}
}

func TestDeployImmutableReadinessChecks(t *testing.T) {
	cases := map[string]struct {
		state string
		want  string
	}{
		"enabled":  {state: "enabled", want: "ok GitHub Immutable releases is enabled"},
		"disabled": {state: "disabled", want: "fail GitHub Immutable releases is not enabled"},
		"error":    {state: "error:boom", want: "fail could not check GitHub Immutable releases: boom"},
	}
	for name, tc := range cases {
		t.Run(name, func(t *testing.T) {
			body := `check_line() { printf '%s %s\n' "$1" "$2"; }
immutable_releases_state() { echo "$FAKE_STATE"; }
check_immutable_releases_readiness
`
			out, err := runDeployBash(t, []string{"FAKE_STATE=" + tc.state}, body)
			if err != nil {
				t.Fatalf("script failed: %v\n%s", err, out)
			}
			if !strings.Contains(out, tc.want) {
				t.Fatalf("output = %q, want %q", out, tc.want)
			}
		})
	}

	for name, tc := range map[string]struct {
		immutable string
		want      string
	}{
		"latest immutable":     {immutable: "true", want: "ok the latest release v9.8.7 is immutable"},
		"latest not immutable": {immutable: "false", want: "warn v9.8.7 is not immutable"},
	} {
		t.Run(name, func(t *testing.T) {
			body := `check_line() { printf '%s %s\n' "$1" "$2"; }
gh() { echo "$FAKE_IMMUTABLE"; }
REPO=allisonhere/tidemail
check_latest_release_immutable v9.8.7
`
			out, err := runDeployBash(t, []string{"FAKE_IMMUTABLE=" + tc.immutable}, body)
			if err != nil {
				t.Fatalf("script failed: %v\n%s", err, out)
			}
			if !strings.Contains(out, tc.want) {
				t.Fatalf("output = %q, want %q", out, tc.want)
			}
		})
	}
}

func TestDeployEnsureLatestSignedRefusesPublishedUnsigned(t *testing.T) {
	dir := t.TempDir()
	marker := filepath.Join(dir, "called")
	body := "PROJECT_DIR=" + shellQuote(dir) + "\n" + `signs_releases() { return 0; }
read_current_tag() { CURRENT_TAG=v9.8.7; }
release_sign_state() { echo unsigned; }
sign_release() { echo called > ` + shellQuote(marker) + `; }
log_warn() { echo "WARN $*"; }
log_err() { echo "ERR $*" >&2; }
ensure_latest_signed
`
	out, err := runDeployBash(t, nil, body)
	if err == nil || !strings.Contains(out, "cannot be signed after publication") {
		t.Fatalf("ensure_latest_signed unsigned: err=%v out=\n%s", err, out)
	}
	if _, statErr := os.Stat(marker); statErr == nil {
		t.Fatal("sign_release was called for a published unsigned release")
	}
}

func TestDeploySignReleaseSignedReportsOK(t *testing.T) {
	dir := t.TempDir()
	marker := filepath.Join(dir, "called")
	stub := filepath.Join(dir, "sign-stub.sh")
	if err := os.WriteFile(stub, []byte("#!/bin/sh\ntouch "+marker+"\n"), 0o755); err != nil {
		t.Fatal(err)
	}
	body := "PROJECT_DIR=" + shellQuote(dir) + "\n" + `SIGN_SCRIPT=sign-stub.sh
release_sign_state() { echo signed; }
log_ok() { echo "OK $*"; }
sign_release v9.8.7
`
	out, err := runDeployBash(t, nil, body)
	if err != nil || !strings.Contains(out, "v9.8.7 is signed and public") {
		t.Fatalf("sign_release signed: err=%v out=\n%s", err, out)
	}
	if _, statErr := os.Stat(marker); statErr == nil {
		t.Fatal("sign script was called for an already signed release")
	}
}

func TestDeploySignReleaseRefusesPublishedUnsignedRelease(t *testing.T) {
	dir := t.TempDir()
	marker := filepath.Join(dir, "ran")
	stub := filepath.Join(dir, "sign-stub.sh")
	if err := os.WriteFile(stub, []byte("#!/bin/sh\ntouch "+marker+"\n"), 0o755); err != nil {
		t.Fatal(err)
	}
	body := "PROJECT_DIR=" + shellQuote(dir) + "\n" + `SIGN_SCRIPT=sign-stub.sh
REPO=allisonhere/tidemail
dry_run_blocks() { return 1; }
release_sign_state() { echo unsigned; }
log_err() { echo "$*" >&2; }
log_detail() { :; }
log_info() { :; }
log_ok() { :; }
tui_confirm() { :; }
tui_suspend() { :; }
tui_resume() { :; }
sign_release v9.8.7
`
	out, err := runDeployBash(t, nil, body)
	if err == nil || !strings.Contains(out, "already public and cannot be signed") {
		t.Fatalf("published unsigned sign_release: err=%v out=\n%s", err, out)
	}
	if _, statErr := os.Stat(marker); statErr == nil {
		t.Fatal("sign script ran for an already published release")
	}
}

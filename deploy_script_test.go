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

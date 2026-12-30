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

// The plugins catalog lives in another repository, but the same menu entry
// signs it. The stand-in gh keeps each repository's releases in files, and the
// stand-in scripts publish the draft the way the real ones do.
func TestDeploySignsTheOtherRepositoriesToo(t *testing.T) {
	const signScript = `#!/bin/sh
echo "$1" >> "$MARK"
[ -z "$FAIL" ] || exit 1
sed -i.bak "s/^true $1\$/false $1/" "$STATE"
echo "$1" >> "$STATE.signed"
`
	for name, tc := range map[string]struct {
		action, app, plugins string // releases, one "isDraft tag" per line
		signed               string // tags already signed in either repository
		env, setup           string
		wantApp, wantPlugins string // tags the scripts were run for
		wantOut              string
		fails                bool
	}{
		"both waiting": {action: "act_sign_all", app: "true v2.0.0", plugins: "false v0.3.0\ntrue v0.4.0", signed: "v0.3.0",
			wantApp: "v2.0.0", wantPlugins: "v0.4.0", wantOut: "plugins v0.4.0 is signed and public"},
		"only plugins waiting": {action: "act_sign_all", app: "false v2.0.0", plugins: "true v0.4.0", signed: "v2.0.0",
			wantPlugins: "v0.4.0", wantOut: "plugins v0.4.0 is signed and public"},
		"nothing waiting": {action: "act_sign_all", app: "false v2.0.0", plugins: "false v0.10.0\nfalse v0.9.0", signed: "v2.0.0 v0.10.0",
			wantOut: "plugins v0.10.0 is signed and public"},
		"no plugins release yet": {action: "act_sign_all", app: "false v2.0.0", signed: "v2.0.0",
			wantOut: "plugins has no release yet"},
		"an old draft is left alone": {action: "act_sign_all", app: "false v2.0.0", plugins: "false v0.10.0\ntrue v0.9.0", signed: "v2.0.0 v0.10.0",
			wantOut: "plugins v0.10.0 is signed and public"},
		"public without a signature": {action: "act_sign_all", app: "false v2.0.0", plugins: "false v0.4.0", signed: "v2.0.0",
			wantOut: "plugins v0.4.0 is already public and cannot be signed", fails: true},
		"no app release still signs plugins": {action: "act_sign_all", plugins: "true v0.4.0",
			wantPlugins: "v0.4.0", wantOut: "plugins v0.4.0 is signed and public", fails: true},
		"no plugins checkout": {action: "act_sign_all", app: "true v2.0.0", plugins: "true v0.4.0", setup: `rm -r "$DIR/plugins"`,
			wantApp: "v2.0.0", wantOut: "plugins v0.4.0 is waiting, but there is no ../plugins/sign.sh", fails: true},
		"dry run": {action: "act_sign_all", app: "true v2.0.0", plugins: "true v0.4.0", setup: "DRY_RUN=1",
			wantOut: "would sign plugins v0.4.0 with sign.sh"},
		"dry run of a release not tagged yet": {action: "act_sign", plugins: "true v0.4.0", setup: "DRY_RUN=1",
			wantOut: "would sign v2.0.0 with sign.sh"},
		"dry run with nothing waiting": {action: "act_sign_all", app: "false v2.0.0", plugins: "false v0.4.0", signed: "v2.0.0 v0.4.0", setup: "DRY_RUN=1",
			wantOut: "plugins v0.4.0 is signed and public"},
		"the release step signs both": {action: "act_sign", app: "true v2.0.0", plugins: "true v0.4.0",
			wantApp: "v2.0.0", wantPlugins: "v0.4.0"},
		"a plugins failure does not stop the release": {action: "act_sign", app: "true v2.0.0", plugins: "true v0.4.0", env: "PLUGINS_FAIL=1",
			wantApp: "v2.0.0", wantPlugins: "v0.4.0", wantOut: "TideMail v2.0.0 is not affected"},
	} {
		t.Run(name, func(t *testing.T) {
			dir := t.TempDir()
			write := func(path, body string, mode os.FileMode) {
				t.Helper()
				path = filepath.Join(dir, path)
				if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
					t.Fatal(err)
				}
				if err := os.WriteFile(path, []byte(body), mode); err != nil {
					t.Fatal(err)
				}
			}
			for repo, releases := range map[string]string{"app": tc.app, "plugins": tc.plugins} {
				write("state/"+repo, releases+"\n", 0o644)
				write("state/"+repo+".signed", strings.ReplaceAll(tc.signed, " ", "\n")+"\n", 0o644)
				fail := ""
				if repo == "plugins" {
					fail = `FAIL="$PLUGINS_FAIL"` + "\n"
				}
				write(repo+"/sign.sh", strings.Replace(signScript, "\n", "\nMARK=\"$DIR/ran-"+repo+"\"; STATE=\"$DIR/state/"+repo+"\"\n"+fail, 1), 0o755)
			}
			body := `export DIR
setup_colors
PROJECT_DIR="$DIR/app" APP_NAME=TideMail REPO=me/app CHECKSUMS_ASSET=SHA256SUMS SIGN_SCRIPT=sign.sh VERSION=v2.0.0
ALSO_SIGN=("plugins:../plugins:me/plugins:sign.sh:catalog.json")
gh() {
  local args="$*" repo asset
  repo=${args#*--repo me/}
  repo=${repo%% *}
  case "$1 $2" in
    "release list") grep . "$DIR/state/$repo"; return 0 ;;
    "release view")
      asset=SHA256SUMS.sig; [ "$repo" = plugins ] && asset=catalog.json.sig
      [[ "$*" == *"\"$asset\""* ]] || { echo "asked $repo for the wrong asset: $*" >&2; return 1; }
      local draft
      draft=$(awk -v t="$3" '$2 == t { print $1 }' "$DIR/state/$repo")
      [ -n "$draft" ] || return 1
      if grep -qx "$3" "$DIR/state/$repo.signed"; then echo "$draft true"; else echo "$draft false"; fi ;;
    *) echo "unexpected gh $*" >&2; return 1 ;;
  esac
}
require_gh() { :; }
ensure_version() { :; }
git_remote() { :; }
run_quiet() { shift; "$@"; }
log_raw() { echo "$1"; }
draw_frame() { :; }
tui_confirm() { :; }
tui_suspend() { :; }
tui_resume() { :; }
` + tc.setup + "\n" + tc.action + " </dev/null\n"
			out, err := runDeployBash(t, []string{"DIR=" + dir, "NO_COLOR=1", tc.env}, body)
			if (err != nil) != tc.fails || !strings.Contains(out, tc.wantOut) {
				t.Errorf("err=%v, want failure %v and %q in:\n%s", err, tc.fails, tc.wantOut, out)
			}
			for repo, want := range map[string]string{"app": tc.wantApp, "plugins": tc.wantPlugins} {
				ran, _ := os.ReadFile(filepath.Join(dir, "ran-"+repo))
				if got := strings.TrimSpace(string(ran)); got != want {
					t.Errorf("%s script ran for %q, want %q\n%s", repo, got, want, out)
				}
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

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
	for name, tc := range publishedSignatureCases {
		t.Run(name, func(t *testing.T) {
			release := writePublishedRelease(t, tc.key, tc.namespace, tc.tamper)
			body := publishedReleaseStubs + "cp " + shellQuote(stub) + " \"$PROJECT_DIR/\"\n" + `SIGN_SCRIPT=sign-stub.sh
sign_release v9.8.7
`
			out, err := runDeployBash(t, []string{"RELEASE=" + release, "NO_COLOR=1", "TMPDIR=" + t.TempDir()}, body)
			if (err == nil) != tc.ok || strings.Contains(out, "v9.8.7 is signed and public") != tc.ok || !strings.Contains(out, tc.want) {
				t.Fatalf("sign_release: err=%v, want ok=%v and %q in:\n%s", err, tc.ok, tc.want, out)
			}
			if _, statErr := os.Stat(marker); statErr == nil {
				t.Fatal("sign script was called for an already published release")
			}
		})
	}
}

// What a published release can carry as its signature, and whether the console
// may use it. An empty key uploads junk; "none" uploads nothing.
var publishedSignatureCases = map[string]struct {
	key, namespace, want string
	tamper, ok           bool
}{
	"valid":             {key: "release", namespace: "tidemail-release-v9.8.7", want: "✓", ok: true},
	"junk":              {want: "signature of v9.8.7 is NOT valid"},
	"missing":           {key: "none", want: "could not download SHA256SUMS.sig"},
	"unknown key":       {key: "stranger", namespace: "tidemail-release-v9.8.7", want: "signature of v9.8.7 is NOT valid"},
	"another release":   {key: "release", namespace: "tidemail-release-v9.8.6", want: "signature of v9.8.7 is NOT valid"},
	"changed checksums": {key: "release", namespace: "tidemail-release-v9.8.7", tamper: true, want: "signature of v9.8.7 is NOT valid"},
}

// writePublishedRelease makes a directory with a release's assets and, under
// app/, a checkout that knows the temporary "release" key.
func writePublishedRelease(t *testing.T, key, namespace string, tamper bool) string {
	t.Helper()
	keygen, err := exec.LookPath("ssh-keygen")
	if err != nil {
		t.Skip("no ssh-keygen")
	}
	dir := t.TempDir()
	run := func(args ...string) {
		t.Helper()
		if out, err := exec.Command(keygen, args...).CombinedOutput(); err != nil {
			t.Fatalf("ssh-keygen %v: %v\n%s", args, err, out)
		}
	}
	write := func(name, body string) {
		t.Helper()
		if err := os.WriteFile(filepath.Join(dir, name), []byte(body), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	for _, name := range []string{"release", "stranger"} {
		run("-q", "-t", "ed25519", "-N", "", "-f", filepath.Join(dir, name))
	}
	public, err := os.ReadFile(filepath.Join(dir, "release.pub"))
	if err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Join(dir, "app/internal/update"), 0o755); err != nil {
		t.Fatal(err)
	}
	write("app/internal/update/release_signers", "# comment\n"+string(public))

	sums := strings.Repeat("a", 64) + "  tidemail-linux-x86_64.tar.gz\n" + strings.Repeat("b", 64) + "  tidemail-linux-aarch64.tar.gz\n"
	write("SHA256SUMS", sums)
	switch key {
	case "none":
	case "":
		write("SHA256SUMS.sig", "junk\n")
	default:
		run("-Y", "sign", "-q", "-f", filepath.Join(dir, key), "-n", namespace, filepath.Join(dir, "SHA256SUMS"))
	}
	if tamper {
		write("SHA256SUMS", strings.Replace(sums, "a", "c", 1))
	}
	return dir
}

// The stand-in gh serves $RELEASE as a public release that lists a file named
// SHA256SUMS.sig, whatever that file holds.
const publishedReleaseStubs = `setup_colors
PROJECT_DIR="$RELEASE/app" BINARY_NAME=tidemail AUR_PKGNAME=tidemail-bin REPO=me/app CHECKSUMS_ASSET=SHA256SUMS VERSION=v9.8.7
AUR_TAG_FILES=()
gh() {
  case "$1 $2" in
    "release view") echo "false true" ;;
    "release download") cp "$RELEASE/$7" "$9" ;;
    *) echo "unexpected gh $*" >&2; return 1 ;;
  esac
}
log_raw() { echo "$1"; }
draw_frame() { :; }
require_gh() { :; }
ensure_version() { :; }
`

func TestDeployAURPublishNeedsAValidSignature(t *testing.T) {
	// The render step stands in for everything after it: reaching it means the
	// checksums were used.
	const publish = `release_has_all_assets() { :; }
tag_file_sha256() { echo license; }
aur_clone() { mkdir -p "$1"; }
aur_render_into() { echo "RENDER $3 $4"; return 1; }
act_aur_publish
`
	rendered := "RENDER " + strings.Repeat("a", 64) + " " + strings.Repeat("b", 64)
	for name, tc := range publishedSignatureCases {
		t.Run(name, func(t *testing.T) {
			release, tmp := writePublishedRelease(t, tc.key, tc.namespace, tc.tamper), t.TempDir()
			env := []string{"RELEASE=" + release, "NO_COLOR=1", "TMPDIR=" + tmp}
			out, _ := runDeployBash(t, env, publishedReleaseStubs+"SIGN_SCRIPT=sign.sh\n"+publish)
			if strings.Contains(out, "RENDER") != tc.ok || (tc.ok && !strings.Contains(out, rendered)) || !strings.Contains(out, tc.want) {
				t.Fatalf("want rendered=%v and %q in:\n%s", tc.ok, tc.want, out)
			}
			if left, _ := os.ReadDir(tmp); len(left) != 0 {
				t.Errorf("temporary files left behind: %v", left)
			}
		})
	}

	// The console is shared with apps that do not sign their releases.
	t.Run("an app that does not sign", func(t *testing.T) {
		env := []string{"RELEASE=" + writePublishedRelease(t, "none", "", false), "NO_COLOR=1", "TMPDIR=" + t.TempDir()}
		out, _ := runDeployBash(t, env, publishedReleaseStubs+"SIGN_SCRIPT=\n"+publish)
		if !strings.Contains(out, rendered) {
			t.Fatalf("publishing without a sign script did not reach the render step:\n%s", out)
		}
	})
}

// In a shared temporary directory another user could create the file holding a
// step's exit code first, and so turn a failure into a success.
func TestDeployRunStreamedIgnoresAPlantedExitCode(t *testing.T) {
	tmp := t.TempDir()
	planted := filepath.Join(tmp, "known")
	if err := os.WriteFile(planted+".rc", []byte("0\n"), 0o444); err != nil {
		t.Fatal(err)
	}
	out, err := runDeployBash(t, []string{"TMPDIR=" + tmp, "PLANTED=" + planted, "NO_COLOR=1"}, `setup_colors
mktemp() { if [ "$1" = -u ]; then echo "$PLANTED"; else command mktemp "$@"; fi; }
log_raw() { echo "$1"; }
draw_frame() { :; }
run_streamed "failing" bash -c 'echo some output; exit 7'
echo "status $?"
run_streamed "passing" true
echo "status $?"
`)
	if err != nil || !strings.Contains(out, "some output") || !strings.Contains(out, "status 7") || !strings.Contains(out, "status 0") {
		t.Fatalf("err=%v, want the output and statuses 7 and 0:\n%s", err, out)
	}
	if left, _ := os.ReadDir(tmp); len(left) != 1 {
		t.Errorf("temporary files left behind: %v", left)
	}
}

func TestDeployLintKeepsItsLogInAPrivateDirectory(t *testing.T) {
	for name, tc := range map[string]struct {
		rc   string
		logs int
	}{"clean": {rc: "0"}, "problems": {rc: "3", logs: 1}} {
		t.Run(name, func(t *testing.T) {
			tmp, gopath := t.TempDir(), t.TempDir()
			bin := filepath.Join(gopath, "bin")
			if err := os.Mkdir(bin, 0o755); err != nil {
				t.Fatal(err)
			}
			if err := os.WriteFile(filepath.Join(bin, "golangci-lint"), []byte("#!/bin/sh\necho finding\nexit "+tc.rc+"\n"), 0o755); err != nil {
				t.Fatal(err)
			}
			// A link at the old fixed name must not be written through.
			victim := filepath.Join(t.TempDir(), "victim")
			if err := os.WriteFile(victim, []byte("keep me"), 0o600); err != nil {
				t.Fatal(err)
			}
			if err := os.Symlink(victim, filepath.Join(tmp, "tidemail-lint.log")); err != nil {
				t.Fatal(err)
			}
			out, err := runDeployBash(t, []string{"TMPDIR=" + tmp, "NO_COLOR=1", "FAKE_GOPATH=" + gopath, "PATH=" + bin + ":" + os.Getenv("PATH")}, `setup_colors
BINARY_NAME=tidemail
go() { echo "$FAKE_GOPATH"; }
log_raw() { echo "$1"; }
draw_frame() { :; }
act_lint
`)
			if (err != nil) != (tc.logs == 1) {
				t.Fatalf("err=%v\n%s", err, out)
			}
			if data, _ := os.ReadFile(victim); string(data) != "keep me" {
				t.Fatalf("the lint log was written through a link: %q", data)
			}
			dirs, _ := filepath.Glob(filepath.Join(tmp, "tidemail-lint-*"))
			if len(dirs) != tc.logs {
				t.Fatalf("directories left = %v, want %d", dirs, tc.logs)
			}
			for _, dir := range dirs {
				info, err := os.Stat(dir)
				if err != nil || info.Mode().Perm() != 0o700 {
					t.Fatalf("%s: err=%v info=%v, want mode 700", dir, err, info)
				}
				log := filepath.Join(dir, "lint.log")
				if data, err := os.ReadFile(log); err != nil || string(data) != "finding\n" || !strings.Contains(out, log) {
					t.Fatalf("lint log %s: err=%v data=%q\n%s", log, err, data, out)
				}
			}
		})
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
			wantOut: "plugins v0.10.0 is public and has a catalog.json.sig, which is not checked here"},
		"no plugins release yet": {action: "act_sign_all", app: "false v2.0.0", signed: "v2.0.0",
			wantOut: "plugins has no release yet"},
		"an old draft is left alone": {action: "act_sign_all", app: "false v2.0.0", plugins: "false v0.10.0\ntrue v0.9.0", signed: "v2.0.0 v0.10.0",
			wantOut: "plugins v0.10.0 is public and has a catalog.json.sig, which is not checked here"},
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
			wantOut: "plugins v0.4.0 is public and has a catalog.json.sig, which is not checked here"},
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
verify_release_signature() { :; }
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

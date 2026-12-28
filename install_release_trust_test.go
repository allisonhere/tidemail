package main

import (
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
)

func TestDocumentedInstallCommandUsesPinnedImmutableRelease(t *testing.T) {
	const command = "curl -fsSL https://github.com/allisonhere/tidemail/releases/download/v1.16.0/install.sh | sh"
	mutableMain := "raw.githubusercontent.com/allisonhere/tidemail/" + "main/install.sh"
	for _, path := range []string{
		"README.md",
		"docs/guide.md",
		"internal/ui/guides/installation.md",
		"internal/ui/guides/getting-started.md",
	} {
		data, err := os.ReadFile(path)
		if err != nil {
			t.Fatal(err)
		}
		text := string(data)
		if !strings.Contains(text, command) {
			t.Errorf("%s does not use the pinned immutable release installer", path)
		}
		if strings.Contains(text, mutableMain) {
			t.Errorf("%s still points at mutable main", path)
		}
		if strings.Contains(text, "/releases/latest/download/install.sh") {
			t.Errorf("%s uses an unpinned latest installer", path)
		}
	}
}

func TestDocumentedIconURLUsesReleaseAsset(t *testing.T) {
	const want = "https://github.com/allisonhere/tidemail/releases/download/v1.16.0/tidemail-icon.png"
	for _, path := range []string{
		"docs/guide.md",
		"internal/ui/guides/installation.md",
	} {
		data, err := os.ReadFile(path)
		if err != nil {
			t.Fatal(err)
		}
		if !strings.Contains(string(data), want) {
			t.Errorf("%s does not point at the pinned release icon asset", path)
		}
	}
}

func TestNoMutableMainInstallerReferences(t *testing.T) {
	out, err := exec.Command("git", "ls-files", "-z").Output()
	if err != nil {
		t.Skipf("git ls-files unavailable: %v", err)
	}
	patterns := []*regexp.Regexp{
		regexp.MustCompile(`raw\.githubusercontent\.com/allisonhere/tidemail/(?:main|master|HEAD|refs/heads/main)/(?:install\.sh|images/tidemail-icon\.png)`),
		regexp.MustCompile(`github\.com/allisonhere/tidemail/(?:raw|blob)/(?:main|master|HEAD|refs/heads/main)/(?:install\.sh|images/tidemail-icon\.png)`),
	}
	for _, name := range strings.Split(string(out), "\x00") {
		if name == "" || strings.HasPrefix(name, ".git/") {
			continue
		}
		data, err := os.ReadFile(name)
		if err != nil {
			t.Fatal(err)
		}
		if strings.ContainsRune(string(data), '\x00') {
			continue
		}
		for _, re := range patterns {
			if match := re.FindString(string(data)); match != "" {
				t.Errorf("%s references mutable main installer/icon: %s", name, match)
			}
		}
	}
}

func TestReleaseWorkflowPublishesInstallerAssetsInSHA256SUMS(t *testing.T) {
	data, err := os.ReadFile(".github/workflows/release.yml")
	if err != nil {
		t.Fatal(err)
	}
	workflow := string(data)
	for _, want := range []string{
		"cp install.sh dist/install.sh",
		"cp images/tidemail-icon.png dist/tidemail-icon.png",
		"sha256sum -- *.tar.gz *.zip install.sh tidemail-icon.png > SHA256SUMS",
		"actions/upload-artifact@cf430e030ddbb5b0abf93d22962f4752f3646cd9",
		"name: release-SHA256SUMS",
	} {
		if !strings.Contains(workflow, want) {
			t.Errorf("release.yml is missing %q", want)
		}
	}
	uploaded := map[string]bool{}
	inFiles := false
	for _, line := range strings.Split(workflow, "\n") {
		if strings.TrimSpace(line) == "files: |" {
			inFiles = true
			continue
		}
		if !inFiles {
			continue
		}
		if !strings.HasPrefix(line, "            ") {
			if strings.TrimSpace(line) != "" {
				break
			}
			continue
		}
		uploaded[strings.TrimSpace(line)] = true
	}
	wantUploaded := []string{
		"dist/*.tar.gz", "dist/*.zip", "dist/install.sh", "dist/tidemail-icon.png",
		"dist/SHA256SUMS", "dist/plugins/*",
	}
	for _, asset := range wantUploaded {
		if !uploaded[asset] {
			t.Errorf("release.yml upload files block is missing %q", asset)
		}
	}
	if len(uploaded) != len(wantUploaded) {
		t.Errorf("release.yml upload files block has unexpected entries: %v", uploaded)
	}
}

func sha256HexBytes(data []byte) string {
	sum := sha256.Sum256(data)
	return hex.EncodeToString(sum[:])
}

func TestSignReleaseRequiresDraftAndMatchingTaggedAssets(t *testing.T) {
	keygen, err := exec.LookPath("ssh-keygen")
	if err != nil {
		t.Skip("no ssh-keygen")
	}
	scriptSource, err := os.ReadFile("scripts/sign-release.sh")
	if err != nil {
		t.Fatal(err)
	}

	type fixture struct {
		root, bin, work, state, key, sha, files string
	}
	setup := func(t *testing.T, draft bool, mutate func(dir, root string)) (*fixture, func()) {
		t.Helper()
		dir := t.TempDir()
		root := filepath.Join(dir, "repo")
		bin := filepath.Join(dir, "bin")
		state := filepath.Join(dir, "state")
		for _, d := range []string{filepath.Join(root, "scripts"), filepath.Join(root, "internal", "update"), bin, state} {
			if err := os.MkdirAll(d, 0o755); err != nil {
				t.Fatal(err)
			}
		}
		if err := os.WriteFile(filepath.Join(root, "scripts", "sign-release.sh"), scriptSource, 0o755); err != nil {
			t.Fatal(err)
		}
		key := filepath.Join(dir, "key")
		if out, err := exec.Command(keygen, "-q", "-t", "ed25519", "-N", "", "-f", key).CombinedOutput(); err != nil {
			t.Fatalf("ssh-keygen: %v\n%s", err, out)
		}
		pub, err := os.ReadFile(key + ".pub")
		if err != nil {
			t.Fatal(err)
		}
		fields := strings.Fields(string(pub))
		if len(fields) < 2 {
			t.Fatalf("unexpected public key %q", pub)
		}
		if err := os.WriteFile(filepath.Join(root, "internal", "update", "release_signers"), []byte(fields[0]+" "+fields[1]+" test\n"), 0o644); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(root, "install.sh"), []byte("tagged installer\n"), 0o644); err != nil {
			t.Fatal(err)
		}
		if err := os.MkdirAll(filepath.Join(root, "images"), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(root, "images", "tidemail-icon.png"), []byte("tagged icon\n"), 0o644); err != nil {
			t.Fatal(err)
		}
		gitRun(t, root, "init", "-q")
		gitRun(t, root, "config", "user.email", "test@example.com")
		gitRun(t, root, "config", "user.name", "test")
		gitRun(t, root, "add", ".")
		gitRun(t, root, "commit", "-qm", "fixture")
		gitRun(t, root, "tag", "v9.8.7")
		sha := gitRun(t, root, "rev-parse", "HEAD")

		files := filepath.Join(dir, "files")
		if err := os.MkdirAll(files, 0o755); err != nil {
			t.Fatal(err)
		}
		contents := map[string]string{
			"install.sh":                     "tagged installer\n",
			"tidemail-icon.png":              "tagged icon\n",
			"tidemail-linux-x86_64.tar.gz":   "x86",
			"tidemail-linux-aarch64.tar.gz":  "arm",
			"tidemail-darwin-x86_64.tar.gz":  "darwin-x86",
			"tidemail-darwin-aarch64.tar.gz": "darwin-arm",
			"tidemail-windows-x86_64.zip":    "win-x86",
			"tidemail-windows-aarch64.zip":   "win-arm",
		}
		for name, content := range contents {
			if err := os.WriteFile(filepath.Join(files, name), []byte(content), 0o644); err != nil {
				t.Fatal(err)
			}
		}
		if mutate != nil {
			mutate(files, root)
		}
		var sums strings.Builder
		for _, name := range []string{
			"install.sh", "tidemail-icon.png",
			"tidemail-linux-x86_64.tar.gz", "tidemail-linux-aarch64.tar.gz",
			"tidemail-darwin-x86_64.tar.gz", "tidemail-darwin-aarch64.tar.gz",
			"tidemail-windows-x86_64.zip", "tidemail-windows-aarch64.zip",
		} {
			content, err := os.ReadFile(filepath.Join(files, name))
			if err != nil {
				t.Fatal(err)
			}
			fmt.Fprintf(&sums, "%s  %s\n", sha256HexBytes(content), name)
		}
		if err := os.WriteFile(filepath.Join(files, "SHA256SUMS"), []byte(sums.String()), 0o644); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(state, "workflow-SHA256SUMS"), []byte(sums.String()), 0o644); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(state, "immutable"), []byte("true\n"), 0o644); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(state, "immutable-enabled"), []byte("true\n"), 0o644); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(files, "SHA256SUMS.sig"), []byte("pending"), 0o644); err != nil {
			t.Fatal(err)
		}
		draftWord := "false"
		if draft {
			draftWord = "true"
		}
		if err := os.WriteFile(filepath.Join(state, "draft"), []byte(draftWord+"\n"), 0o644); err != nil {
			t.Fatal(err)
		}

		gh := `#!/bin/sh
if [ "$1" = "api" ]; then
  case "$*" in *"--jq "*) ;; *) echo "api call missing --jq: $*" >&2; exit 1 ;; esac
fi
case "$1 $2" in
  "api repos/allisonhere/tidemail/commits/v9.8.7")
    if [ -f ` + shellQuote(filepath.Join(state, "tag-after-publish")) + ` ]; then
      cat ` + shellQuote(filepath.Join(state, "tag-after-publish")) + `
    else
      printf '%s\n' ` + shellQuote(sha) + `
    fi
    exit 0 ;;
  "api repos/allisonhere/tidemail/immutable-releases") cat ` + shellQuote(filepath.Join(state, "immutable-enabled")) + ` || exit 1 ; exit 0 ;;
  "api repos/allisonhere/tidemail/releases/tags/v9.8.7")
    if [ -f ` + shellQuote(filepath.Join(state, "immutable-seq")) + ` ]; then
      line=$(head -n 1 ` + shellQuote(filepath.Join(state, "immutable-seq")) + `)
      tail -n +2 ` + shellQuote(filepath.Join(state, "immutable-seq")) + ` > ` + shellQuote(filepath.Join(state, "immutable-seq.next")) + `
      mv ` + shellQuote(filepath.Join(state, "immutable-seq.next")) + ` ` + shellQuote(filepath.Join(state, "immutable-seq")) + `
      if [ "$line" = error ]; then echo "temporary api error" >&2; exit 1; fi
      printf '%s\n' "$line"
      exit 0
    fi
    cat ` + shellQuote(filepath.Join(state, "immutable")) + ` || exit 1
    exit 0 ;;
  "run list")
    case "$*" in
      *"--repo allisonhere/tidemail"*"--workflow release.yml"*"--commit ` + sha + `"*"--branch v9.8.7"*"--event push"*"--status success"*"--json databaseId,headBranch"*"--jq "*) ;;
      *) echo "unexpected run list args: $*" >&2; exit 1 ;;
    esac
    if [ -f ` + shellQuote(filepath.Join(state, "wrong-branch-run")) + ` ]; then
      printf '9 v9.9.9\n'
    else
      printf '1 v9.8.7\n'
    fi
    exit 0 ;;
  "run download")
    shift 2
    dir=""
    name=""
    while [ "$#" -gt 0 ]; do
      case "$1" in
        --dir) shift; dir="$1" ;;
        --name) shift; name="$1" ;;
      esac
      shift || break
    done
    [ "$name" = release-SHA256SUMS ] || { echo "unexpected run download args: $*" >&2; exit 1; }
    mkdir -p "$dir"
    cp ` + shellQuote(filepath.Join(state, "workflow-SHA256SUMS")) + ` "$dir/SHA256SUMS"
    exit 0 ;;
  "release view") cat ` + shellQuote(filepath.Join(state, "draft")) + `; exit 0 ;;
  "release download")
    case "$*" in *"--repo allisonhere/tidemail"*) ;; *) echo "unexpected release download args: $*" >&2; exit 1 ;; esac
    shift 2
    dir=""
    patterns=""
    while [ "$#" -gt 0 ]; do
      case "$1" in
        --dir) shift; dir="$1" ;;
        --pattern) shift; patterns="$patterns|$1" ;;
      esac
      shift || break
    done
    printf 'download\n' >> ` + shellQuote(filepath.Join(state, "calls")) + `
    for f in ` + shellQuote(files) + `/*; do
      base=${f##*/}
      matched=0
      oldIFS=$IFS; IFS='|'
      for pat in $patterns; do
        [ -n "$pat" ] || continue
        case "$base" in $pat) matched=1 ;; esac
      done
      IFS=$oldIFS
      if [ "$matched" = 1 ]; then cp "$f" "$dir/$base"; fi
    done
    exit 0 ;;
  "release upload")
    case "$*" in *"SHA256SUMS.sig"*"--repo allisonhere/tidemail"*"--clobber"*) ;; *) echo "unexpected release upload args: $*" >&2; exit 1 ;; esac
    printf 'upload\n' >> ` + shellQuote(filepath.Join(state, "calls")) + `
    if [ -f SHA256SUMS.sig ]; then
      cp SHA256SUMS.sig ` + shellQuote(filepath.Join(state, "uploaded.sig")) + `
      cp SHA256SUMS.sig ` + shellQuote(filepath.Join(files, "SHA256SUMS.sig")) + `
    fi
    exit 0 ;;
  "release edit")
    case "$*" in *"--repo allisonhere/tidemail"*"--draft=false"*"--latest"*) ;; *) echo "unexpected release edit args: $*" >&2; exit 1 ;; esac
    printf 'publish\n' >> ` + shellQuote(filepath.Join(state, "calls")) + `
    printf 'false\n' > ` + shellQuote(filepath.Join(state, "draft")) + `
    if [ -f ` + shellQuote(filepath.Join(state, "tamper-on-publish")) + ` ]; then
      printf 'TAMPERED AT PUBLISH\n' > ` + shellQuote(filepath.Join(files, "tidemail-linux-x86_64.tar.gz")) + `
    fi
    if [ -f ` + shellQuote(filepath.Join(state, "tamper-tag-on-publish")) + ` ]; then
      printf 'deadbeef\n' > ` + shellQuote(filepath.Join(state, "tag-after-publish")) + `
    fi
    exit 0 ;;
esac
printf 'unexpected gh args: %s\n' "$*" >&2
exit 1
`
		writeExecutable(t, filepath.Join(bin, "gh"), gh)
		t.Cleanup(func() {
			_ = os.RemoveAll(dir)
		})
		return &fixture{root: root, bin: bin, work: dir, state: state, key: key, sha: sha, files: files}, func() {}
	}

	runSign := func(t *testing.T, f *fixture) (string, error) {
		t.Helper()
		cmd := exec.Command("bash", filepath.Join(f.root, "scripts", "sign-release.sh"), "v9.8.7")
		cmd.Dir = f.root
		cmd.Env = append(os.Environ(),
			"HOME="+f.work,
			"TIDEMAIL_RELEASE_KEY="+f.key,
			"PATH="+f.bin+":/usr/bin:/bin",
		)
		out, err := cmd.CombinedOutput()
		return string(out), err
	}

	t.Run("published release aborts", func(t *testing.T) {
		f, _ := setup(t, false, nil)
		out, err := runSign(t, f)
		if err == nil || !strings.Contains(out, "draft") {
			t.Fatalf("published release: err=%v out=\n%s", err, out)
		}
		calls, _ := os.ReadFile(filepath.Join(f.state, "calls"))
		if strings.Contains(string(calls), "download") || strings.Contains(string(calls), "upload") {
			t.Fatalf("published release was touched:\n%s", calls)
		}
	})

	t.Run("tampered draft installer with rewritten sums aborts", func(t *testing.T) {
		f, _ := setup(t, true, func(dir, _ string) {
			if err := os.WriteFile(filepath.Join(dir, "install.sh"), []byte("TAMPERED\n"), 0o644); err != nil {
				t.Fatal(err)
			}
		})
		out, err := runSign(t, f)
		if err == nil || !strings.Contains(out, "tagged") {
			t.Fatalf("tampered installer: err=%v out=\n%s", err, out)
		}
		calls, _ := os.ReadFile(filepath.Join(f.state, "calls"))
		if strings.Contains(string(calls), "upload") {
			t.Fatalf("tampered draft was signed/uploaded:\n%s", calls)
		}
	})

	t.Run("tampered draft icon with rewritten sums aborts", func(t *testing.T) {
		f, _ := setup(t, true, func(dir, _ string) {
			if err := os.WriteFile(filepath.Join(dir, "tidemail-icon.png"), []byte("TAMPERED ICON\n"), 0o644); err != nil {
				t.Fatal(err)
			}
		})
		out, err := runSign(t, f)
		if err == nil || !strings.Contains(out, "tagged") {
			t.Fatalf("tampered icon: err=%v out=\n%s", err, out)
		}
		calls, _ := os.ReadFile(filepath.Join(f.state, "calls"))
		if strings.Contains(string(calls), "upload") {
			t.Fatalf("tampered icon draft was signed/uploaded:\n%s", calls)
		}
	})

	t.Run("tampered draft archive with rewritten sums aborts", func(t *testing.T) {
		f, _ := setup(t, true, nil)
		const tampered = "TAMPERED ARCHIVE\n"
		if err := os.WriteFile(filepath.Join(f.files, "tidemail-linux-x86_64.tar.gz"), []byte(tampered), 0o644); err != nil {
			t.Fatal(err)
		}
		sumsPath := filepath.Join(f.files, "SHA256SUMS")
		data, err := os.ReadFile(sumsPath)
		if err != nil {
			t.Fatal(err)
		}
		lines := strings.Split(string(data), "\n")
		for i, line := range lines {
			if strings.HasSuffix(line, "  tidemail-linux-x86_64.tar.gz") {
				lines[i] = sha256HexBytes([]byte(tampered)) + "  tidemail-linux-x86_64.tar.gz"
				break
			}
		}
		if err := os.WriteFile(sumsPath, []byte(strings.Join(lines, "\n")), 0o644); err != nil {
			t.Fatal(err)
		}
		out, err := runSign(t, f)
		if err == nil || !strings.Contains(out, "workflow artifact") {
			t.Fatalf("tampered archive: err=%v out=\n%s", err, out)
		}
		calls, _ := os.ReadFile(filepath.Join(f.state, "calls"))
		if strings.Contains(string(calls), "upload") {
			t.Fatalf("tampered archive was signed/uploaded:\n%s", calls)
		}
	})

	t.Run("immutable releases disabled blocks publish", func(t *testing.T) {
		f, _ := setup(t, true, nil)
		if err := os.WriteFile(filepath.Join(f.state, "immutable-enabled"), []byte("false\n"), 0o644); err != nil {
			t.Fatal(err)
		}
		out, err := runSign(t, f)
		if err == nil || !strings.Contains(out, "Immutable releases is not enabled") {
			t.Fatalf("disabled immutable releases: err=%v out=\n%s", err, out)
		}
		calls, _ := os.ReadFile(filepath.Join(f.state, "calls"))
		if strings.Contains(string(calls), "publish") || strings.Contains(string(calls), "upload") {
			t.Fatalf("disabled immutable releases was signed/published:\n%s", calls)
		}
		draft, _ := os.ReadFile(filepath.Join(f.state, "draft"))
		if strings.TrimSpace(string(draft)) != "true" {
			t.Fatalf("draft state changed to %q", draft)
		}
	})

	t.Run("tampered archive with unchanged sums rejects", func(t *testing.T) {
		f, _ := setup(t, true, nil)
		if err := os.WriteFile(filepath.Join(f.files, "tidemail-linux-x86_64.tar.gz"), []byte("TAMPERED ARCHIVE\n"), 0o644); err != nil {
			t.Fatal(err)
		}
		out, err := runSign(t, f)
		if err == nil || !strings.Contains(out, "downloads do not match SHA256SUMS") {
			t.Fatalf("tampered archive without sum rewrite: err=%v out=\n%s", err, out)
		}
		calls, _ := os.ReadFile(filepath.Join(f.state, "calls"))
		if strings.Contains(string(calls), "upload") {
			t.Fatalf("tampered archive was signed/uploaded:\n%s", calls)
		}
	})

	t.Run("asset changed at publication fails verification", func(t *testing.T) {
		f, _ := setup(t, true, nil)
		if err := os.WriteFile(filepath.Join(f.state, "tamper-on-publish"), []byte("1\n"), 0o644); err != nil {
			t.Fatal(err)
		}
		out, err := runSign(t, f)
		if err == nil || !strings.Contains(out, "published release asset") {
			t.Fatalf("post-publish mismatch: err=%v out=\n%s", err, out)
		}
	})

	t.Run("tag changed at publication fails verification", func(t *testing.T) {
		f, _ := setup(t, true, nil)
		if err := os.WriteFile(filepath.Join(f.state, "tamper-tag-on-publish"), []byte("1\n"), 0o644); err != nil {
			t.Fatal(err)
		}
		out, err := runSign(t, f)
		if err == nil || !strings.Contains(out, "no longer points at") {
			t.Fatalf("post-publish tag mismatch: err=%v out=\n%s", err, out)
		}
	})

	t.Run("immutable API error is reported", func(t *testing.T) {
		f, _ := setup(t, true, nil)
		if err := os.Remove(filepath.Join(f.state, "immutable-enabled")); err != nil {
			t.Fatal(err)
		}
		out, err := runSign(t, f)
		if err == nil || !strings.Contains(out, "could not check GitHub Immutable releases") {
			t.Fatalf("immutable API error: err=%v out=\n%s", err, out)
		}
	})

	t.Run("wrong branch workflow run rejects", func(t *testing.T) {
		f, _ := setup(t, true, nil)
		if err := os.WriteFile(filepath.Join(f.state, "wrong-branch-run"), []byte("1\n"), 0o644); err != nil {
			t.Fatal(err)
		}
		out, err := runSign(t, f)
		if err == nil || !strings.Contains(out, "has not finished") {
			t.Fatalf("wrong branch run: err=%v out=\n%s", err, out)
		}
	})

	for name, seq := range map[string]string{
		"release immutable retry recovers after false": "false\ntrue\n",
		"release immutable retry recovers after error": "error\ntrue\n",
	} {
		t.Run(name, func(t *testing.T) {
			f, _ := setup(t, true, nil)
			if err := os.WriteFile(filepath.Join(f.state, "immutable-seq"), []byte(seq), 0o644); err != nil {
				t.Fatal(err)
			}
			if out, err := runSign(t, f); err != nil {
				t.Fatalf("%s: %v\n%s", name, err, out)
			}
		})
	}

	t.Run("release immutable persistent error aborts", func(t *testing.T) {
		f, _ := setup(t, true, nil)
		if err := os.WriteFile(filepath.Join(f.state, "immutable-seq"), []byte("error\nerror\nerror\n"), 0o644); err != nil {
			t.Fatal(err)
		}
		out, err := runSign(t, f)
		if err == nil || !strings.Contains(out, "could not read immutable status") {
			t.Fatalf("persistent immutable error: err=%v out=\n%s", err, out)
		}
	})

	t.Run("published release must be immutable", func(t *testing.T) {
		f, _ := setup(t, true, nil)
		if err := os.WriteFile(filepath.Join(f.state, "immutable"), []byte("false\n"), 0o644); err != nil {
			t.Fatal(err)
		}
		out, err := runSign(t, f)
		if err == nil || !strings.Contains(out, "not immutable") {
			t.Fatalf("non-immutable release: err=%v out=\n%s", err, out)
		}
	})

	t.Run("prefix checksum entry rejects", func(t *testing.T) {
		f, _ := setup(t, true, nil)
		sumsPath := filepath.Join(f.files, "SHA256SUMS")
		data, err := os.ReadFile(sumsPath)
		if err != nil {
			t.Fatal(err)
		}
		bad := strings.Replace(string(data), "  install.sh\n", "  install.sh.evil\n", 1)
		if err := os.WriteFile(sumsPath, []byte(bad), 0o644); err != nil {
			t.Fatal(err)
		}
		out, err := runSign(t, f)
		if err == nil || !strings.Contains(out, "must list install.sh exactly once") {
			t.Fatalf("prefix checksum entry: err=%v out=\n%s", err, out)
		}
	})

	t.Run("missing icon asset rejects", func(t *testing.T) {
		f, _ := setup(t, true, nil)
		if err := os.Remove(filepath.Join(f.files, "tidemail-icon.png")); err != nil {
			t.Fatal(err)
		}
		out, err := runSign(t, f)
		if err == nil || !strings.Contains(out, "tidemail-icon.png") {
			t.Fatalf("missing icon asset: err=%v out=\n%s", err, out)
		}
	})

	replaceEntry := func(text, name, replacement string) string {
		lines := strings.Split(text, "\n")
		for i, line := range lines {
			if strings.HasSuffix(line, "  "+name) {
				lines[i] = replacement
				break
			}
		}
		return strings.Join(lines, "\n")
	}
	appendEntry := func(text, entry string) string {
		return strings.TrimRight(text, "\n") + "\n" + entry + "\n"
	}
	for name, tc := range map[string]struct {
		mutate func(string) string
		want   string
	}{
		"malformed hash": {
			mutate: func(text string) string {
				return replaceEntry(text, "install.sh", strings.Repeat("z", 64)+"  install.sh")
			},
			want: "malformed checksum for install.sh",
		},
		"extra asset": {
			mutate: func(text string) string {
				return appendEntry(text, strings.Repeat("a", 64)+"  unexpected.bin")
			},
			want: "only the expected release assets",
		},
		"duplicate entry": {
			mutate: func(text string) string {
				line := ""
				for _, candidate := range strings.Split(text, "\n") {
					if strings.HasSuffix(candidate, "  install.sh") {
						line = candidate
						break
					}
				}
				return appendEntry(text, line)
			},
			want: "must list install.sh exactly once",
		},
	} {
		t.Run(name, func(t *testing.T) {
			f, _ := setup(t, true, nil)
			sumsPath := filepath.Join(f.files, "SHA256SUMS")
			data, err := os.ReadFile(sumsPath)
			if err != nil {
				t.Fatal(err)
			}
			bad := tc.mutate(string(data))
			if err := os.WriteFile(sumsPath, []byte(bad), 0o644); err != nil {
				t.Fatal(err)
			}
			out, err := runSign(t, f)
			if err == nil || !strings.Contains(out, tc.want) {
				t.Fatalf("%s: err=%v out=\n%s", name, err, out)
			}
			calls, _ := os.ReadFile(filepath.Join(f.state, "calls"))
			if strings.Contains(string(calls), "upload") {
				t.Fatalf("%s was signed/uploaded:\n%s", name, calls)
			}
		})
	}

	t.Run("valid draft signs and publishes", func(t *testing.T) {
		f, _ := setup(t, true, nil)
		out, err := runSign(t, f)
		if err != nil {
			t.Fatalf("valid draft failed: %v\n%s", err, out)
		}
		calls, _ := os.ReadFile(filepath.Join(f.state, "calls"))
		if !strings.Contains(string(calls), "upload") || !strings.Contains(string(calls), "publish") {
			t.Fatalf("valid draft was not uploaded/published:\n%s", calls)
		}
		sig, err := os.ReadFile(filepath.Join(f.state, "uploaded.sig"))
		if err != nil {
			t.Fatal(err)
		}
		if !strings.Contains(string(sig), "SSH SIGNATURE") {
			t.Fatalf("uploaded signature is not an SSH signature: %q", sig)
		}
	})
}

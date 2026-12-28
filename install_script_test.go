package main

import (
	"archive/tar"
	"bytes"
	"compress/gzip"
	"crypto/sha256"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
)

func TestInstallScriptDefaultsToUserLocalBinWithoutSudo(t *testing.T) {
	tmp := t.TempDir()
	archive := writeInstallTestArchive(t, tmp, "tidemail test-version", 0)
	bin := filepath.Join(tmp, "fakebin")
	writeInstallTestTools(t, bin, archive, "")

	cmd := exec.Command("sh", "install.sh")
	cmd.Env = append(installBaseEnv(),
		"HOME="+tmp,
		"PATH="+installTestPath(t, bin),
	)
	out, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("install.sh failed: %v\n%s", err, out)
	}

	installed := filepath.Join(tmp, ".local", "bin", "tidemail")
	if _, err := os.Stat(installed); err != nil {
		t.Fatalf("expected install at %s: %v\n%s", installed, err, out)
	}
	if strings.Contains(string(out), "sudo") || strings.Contains(string(out), "/usr/local/bin") {
		t.Fatalf("expected user-local install without sudo, got output:\n%s", out)
	}
	if !strings.Contains(string(out), "Using Gmail? Sign in with a Google App Password") {
		t.Fatalf("expected the Gmail notice, got output:\n%s", out)
	}

	// Updating must not read as if the user's own Gmail sign-in had stopped.
	again := exec.Command("sh", "install.sh")
	again.Env = cmd.Env
	out, err = again.CombinedOutput()
	if err != nil {
		t.Fatalf("updating failed: %v\n%s", err, out)
	}
	if strings.Contains(string(out), "Gmail") || strings.Contains(string(out), "Google") {
		t.Fatalf("an update should not mention Google sign-in:\n%s", out)
	}
}

func TestInstallScriptRemovesWritableStaleBinaryEarlierOnPath(t *testing.T) {
	tmp := t.TempDir()
	archive := writeInstallTestArchive(t, tmp, "tidemail test-version", 0)
	fakeBin := filepath.Join(tmp, "fakebin")
	staleBin := filepath.Join(tmp, "oldbin")
	writeInstallTestTools(t, fakeBin, archive, "")
	if err := os.MkdirAll(staleBin, 0o755); err != nil {
		t.Fatal(err)
	}
	stale := filepath.Join(staleBin, "tidemail")
	if err := os.WriteFile(stale, []byte("#!/bin/sh\necho stale\n"), 0o755); err != nil {
		t.Fatal(err)
	}

	cmd := exec.Command("sh", "install.sh")
	cmd.Env = append(installBaseEnv(),
		"HOME="+tmp,
		"PATH="+installTestPath(t, fakeBin, staleBin, filepath.Join(tmp, ".local", "bin")),
	)
	out, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("install.sh failed: %v\n%s", err, out)
	}

	if _, err := os.Stat(stale); !os.IsNotExist(err) {
		t.Fatalf("expected stale binary removed, stat err=%v\n%s", err, out)
	}
	if !strings.Contains(string(out), "Removed stale "+stale) {
		t.Fatalf("expected stale binary removal message, got:\n%s", out)
	}
}

// Choosing the folder must never cost someone another copy, wherever it is on PATH.
func TestInstallScriptKeepsOtherCopiesWhenTheFolderIsChosen(t *testing.T) {
	for _, onPath := range []bool{true, false} {
		tmp := t.TempDir()
		archive := writeInstallTestArchive(t, tmp, "tidemail test-version", 0)
		fakeBin := filepath.Join(tmp, "fakebin")
		writeInstallTestTools(t, fakeBin, archive, "")
		earlier := filepath.Join(tmp, "earlier", "tidemail")
		later := filepath.Join(tmp, ".local", "bin", "tidemail")
		for _, other := range []string{earlier, later} {
			if err := os.MkdirAll(filepath.Dir(other), 0o755); err != nil {
				t.Fatal(err)
			}
			writeExecutable(t, other, "#!/bin/sh\necho other\n")
		}
		chosen := filepath.Join(tmp, "chosen")
		dirs := []string{fakeBin, filepath.Dir(earlier)}
		if onPath {
			dirs = append(dirs, chosen)
		}

		cmd := exec.Command("sh", "install.sh")
		cmd.Env = append(installBaseEnv(),
			"HOME="+tmp,
			"INSTALL_DIR="+chosen,
			"PATH="+installTestPath(t, append(dirs, filepath.Dir(later))...),
		)
		out, err := cmd.CombinedOutput()
		if err != nil {
			t.Fatalf("install.sh failed: %v\n%s", err, out)
		}
		if _, err := os.Stat(filepath.Join(chosen, "tidemail")); err != nil {
			t.Fatalf("nothing installed in the chosen folder: %v\n%s", err, out)
		}
		for _, other := range []string{earlier, later} {
			if body, err := os.ReadFile(other); err != nil || !strings.Contains(string(body), "echo other") {
				t.Errorf("on PATH %v: %s was touched: %v\n%s", onPath, other, err, out)
			}
		}
		if want := "Remove it with: rm -f '" + earlier + "'"; !strings.Contains(string(out), want) {
			t.Errorf("on PATH %v: output lacks %q:\n%s", onPath, want, out)
		}
	}
}

func TestInstallScriptRemovesUnwritableStaleBinaryViaSudo(t *testing.T) {
	tmp := t.TempDir()
	archive := writeInstallTestArchive(t, tmp, "tidemail test-version", 0)
	fakeBin := filepath.Join(tmp, "fakebin")
	staleBin := filepath.Join(tmp, "oldbin")
	writeInstallTestTools(t, fakeBin, archive, "")
	if err := os.MkdirAll(staleBin, 0o755); err != nil {
		t.Fatal(err)
	}
	stale := filepath.Join(staleBin, "tidemail")
	if err := os.WriteFile(stale, []byte("#!/bin/sh\necho stale\n"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.Chmod(staleBin, 0o555); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.Chmod(staleBin, 0o755) })
	writeExecutable(t, filepath.Join(fakeBin, "sudo"), "#!/bin/sh\n"+`dir=$(dirname "$4")
chmod u+w "$dir"
rm -f -- "$4"
chmod u-w "$dir" 2>/dev/null || true
exit 0
`)
	tty := filepath.Join(tmp, "tty")
	if err := os.WriteFile(tty, nil, 0o644); err != nil {
		t.Fatal(err)
	}

	cmd := exec.Command("sh", "install.sh")
	cmd.Env = append(installBaseEnv(),
		"HOME="+tmp,
		"PATH="+installTestPath(t, fakeBin, staleBin, filepath.Join(tmp, ".local", "bin")),
		"TIDEMAIL_INSTALL_TTY="+tty,
	)
	out, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("install.sh failed: %v\n%s", err, out)
	}
	if _, err := os.Stat(stale); !os.IsNotExist(err) {
		t.Fatalf("expected stale binary removed via sudo, stat err=%v\n%s", err, out)
	}
	for _, want := range []string{"Removing " + stale + " (needs sudo)", "Removed stale " + stale} {
		if !strings.Contains(string(out), want) {
			t.Fatalf("expected output %q, got:\n%s", want, out)
		}
	}
}

func TestInstallScriptLeavesExistingBinaryWhenDownloadedBinaryFailsVersionCheck(t *testing.T) {
	tmp := t.TempDir()
	installDir := filepath.Join(tmp, "bin")
	if err := os.MkdirAll(installDir, 0o755); err != nil {
		t.Fatal(err)
	}
	installed := filepath.Join(installDir, "tidemail")
	if err := os.WriteFile(installed, []byte("old binary"), 0o755); err != nil {
		t.Fatal(err)
	}

	archive := writeInstallTestArchive(t, tmp, "broken", 42)
	fakeBin := filepath.Join(tmp, "fakebin")
	writeInstallTestTools(t, fakeBin, archive, "")

	cmd := exec.Command("sh", "install.sh")
	cmd.Env = append(installBaseEnv(),
		"HOME="+tmp,
		"INSTALL_DIR="+installDir,
		"PATH="+installTestPath(t, fakeBin),
	)
	out, err := cmd.CombinedOutput()
	if err == nil {
		t.Fatalf("expected install.sh to fail version check\n%s", out)
	}
	got, err := os.ReadFile(installed)
	if err != nil {
		t.Fatal(err)
	}
	if string(got) != "old binary" {
		t.Fatalf("expected existing binary preserved, got %q\n%s", got, out)
	}
	assertNoInstallTemps(t, installDir)
}

func TestInstallScriptFailsClearlyWithoutHomeOrInstallDir(t *testing.T) {
	tmp := t.TempDir()
	archive := writeInstallTestArchive(t, tmp, "tidemail test-version", 0)
	fakeBin := filepath.Join(tmp, "fakebin")
	writeInstallTestTools(t, fakeBin, archive, "")

	cmd := exec.Command("sh", "install.sh")
	cmd.Env = []string{
		"PATH=" + fakeBin + string(os.PathListSeparator) + os.Getenv("PATH"),
	}
	out, err := cmd.CombinedOutput()
	if err == nil {
		t.Fatalf("expected install.sh to fail without HOME or INSTALL_DIR\n%s", out)
	}
	if !strings.Contains(string(out), "No install directory selected") {
		t.Fatalf("expected clear install-dir error, got:\n%s", out)
	}
}

func TestInstallScriptCleansStagedBinaryWhenInstallVerificationFails(t *testing.T) {
	tmp := t.TempDir()
	installDir := filepath.Join(tmp, "bin")
	if err := os.MkdirAll(installDir, 0o755); err != nil {
		t.Fatal(err)
	}
	installed := filepath.Join(installDir, "tidemail")
	if err := os.WriteFile(installed, []byte("old binary"), 0o755); err != nil {
		t.Fatal(err)
	}

	archive := writeInstallTestArchive(t, tmp, "tidemail test-version", 0)
	fakeInstall := "#!/bin/sh\ndst=''\nfor arg do dst=\"$arg\"; done\ncat > \"$dst\" <<'SCRIPT'\n#!/bin/sh\nexit 42\nSCRIPT\nchmod 755 \"$dst\"\n"
	fakeBin := filepath.Join(tmp, "fakebin")
	writeInstallTestTools(t, fakeBin, archive, fakeInstall)

	cmd := exec.Command("sh", "install.sh")
	cmd.Env = append(installBaseEnv(),
		"HOME="+tmp,
		"INSTALL_DIR="+installDir,
		"PATH="+installTestPath(t, fakeBin),
	)
	out, err := cmd.CombinedOutput()
	if err == nil {
		t.Fatalf("expected install.sh to fail staged verification\n%s", out)
	}
	got, err := os.ReadFile(installed)
	if err != nil {
		t.Fatal(err)
	}
	if string(got) != "old binary" {
		t.Fatalf("expected existing binary preserved, got %q\n%s", got, out)
	}
	assertNoInstallTemps(t, installDir)
}

func writeInstallTestArchive(t *testing.T, dir, version string, exitCode int) string {
	t.Helper()
	return writeInstallTestArchiveWithMan(t, dir, version, exitCode, "echo '.TH FAKE 1'; exit 0")
}

// writeInstallTestArchiveWithMan is the same fake release archive, with a
// chosen shell body for "tidemail man".
func writeInstallTestArchiveWithMan(t *testing.T, dir, version string, exitCode int, manBody string) string {
	t.Helper()
	return writeInstallTestArchiveWithBody(t, dir, "#!/bin/sh\nif [ \"${1:-}\" = \"--version\" ]; then echo "+shellQuote(version)+"; exit "+strconv.Itoa(exitCode)+"; fi\nif [ \"${1:-}\" = \"man\" ]; then "+manBody+"; fi\n")
}

func writeInstallTestArchiveWithBody(t *testing.T, dir, body string) string {
	t.Helper()
	path := filepath.Join(dir, "tidemail-linux-x86_64.tar.gz")
	var buf bytes.Buffer
	gz := gzip.NewWriter(&buf)
	tw := tar.NewWriter(gz)
	if err := tw.WriteHeader(&tar.Header{Name: "tidemail-linux-x86_64", Mode: 0o755, Size: int64(len(body))}); err != nil {
		t.Fatal(err)
	}
	if _, err := tw.Write([]byte(body)); err != nil {
		t.Fatal(err)
	}
	if err := tw.Close(); err != nil {
		t.Fatal(err)
	}
	if err := gz.Close(); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, buf.Bytes(), 0o644); err != nil {
		t.Fatal(err)
	}
	return path
}

func writeInstallTestTools(t *testing.T, dir, archive, installScript string) {
	t.Helper()
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	writeExecutable(t, filepath.Join(dir, "uname"), "#!/bin/sh\ncase \"$1\" in -s) echo Linux;; -m) echo x86_64;; *) exit 1;; esac\n")
	data, err := os.ReadFile(archive)
	if err != nil {
		t.Fatal(err)
	}
	writeInstallTestSums(t, archive, fmt.Sprintf("%x  tidemail-linux-x86_64.tar.gz\n", sha256.Sum256(data)))
	// Any signature is good to this ssh-keygen; TestInstallScriptVerifiesTheSignature
	// uses the real one.
	if err := os.WriteFile(archive+".sums.sig", []byte("signature"), 0o644); err != nil {
		t.Fatal(err)
	}
	writeExecutable(t, filepath.Join(dir, "ssh-keygen"), "#!/bin/sh\nexit 0\n")
	// The address is the last argument. A missing file fails like a 404.
	writeExecutable(t, filepath.Join(dir, "curl"), "#!/bin/sh\nout=''\nurl=''\nwhile [ \"$#\" -gt 0 ]; do\n  if [ \"$1\" = '-o' ]; then shift; out=\"$1\"; else url=\"$1\"; fi\n  shift || break\ndone\ncase \"$url\" in\n  */releases/latest) printf 'https://github.com/allisonhere/tidemail/releases/tag/"+installTestTag+"' ;;\n  */"+installTestTag+"/SHA256SUMS) cp "+shellQuote(archive+".sums")+" \"$out\" ;;\n  */"+installTestTag+"/SHA256SUMS.sig) cp "+shellQuote(archive+".sums.sig")+" \"$out\" ;;\n  *) cp "+shellQuote(archive)+" \"$out\" ;;\nesac\n")
	writeExecutable(t, filepath.Join(dir, "sudo"), "#!/bin/sh\necho 'sudo should not be called' >&2\nexit 99\n")
	if installScript != "" {
		writeExecutable(t, filepath.Join(dir, "install"), installScript)
	}
}

// installTestTag is the fake release's version.
const installTestTag = "v9.8.7"

// writeInstallTestSums sets the SHA256SUMS file the fake release publishes.
func writeInstallTestSums(t *testing.T, archive, sums string) {
	t.Helper()
	if err := os.WriteFile(archive+".sums", []byte(sums), 0o644); err != nil {
		t.Fatal(err)
	}
}

// A download that can't be checked, or doesn't match, must be neither run nor
// installed.
func TestInstallScriptVerifiesTheChecksumFirst(t *testing.T) {
	other := strings.Repeat("0", 64)
	for name, tc := range map[string]struct {
		sums, want string
		missing    bool
	}{
		"mismatch":     {sums: other + "  tidemail-linux-x86_64.tar.gz\n", want: "does not match the release checksum"},
		"not listed":   {sums: other + "  tidemail-darwin-x86_64.tar.gz\n", want: "lists no checksum"},
		"no checksums": {missing: true, want: "Could not download the release checksums"},
	} {
		t.Run(name, func(t *testing.T) {
			tmp := t.TempDir()
			ran := filepath.Join(tmp, "ran")
			// The fake binary leaves a mark whenever it is started.
			archive := writeInstallTestArchiveWithBody(t, tmp, "#!/bin/sh\ntouch "+shellQuote(ran)+"\n")
			bin := filepath.Join(tmp, "fakebin")
			writeInstallTestTools(t, bin, archive, "")
			if tc.missing {
				if err := os.Remove(archive + ".sums"); err != nil {
					t.Fatal(err)
				}
			} else {
				writeInstallTestSums(t, archive, tc.sums)
			}
			cmd := exec.Command("sh", "install.sh")
			cmd.Env = append(installBaseEnv(), "HOME="+tmp, "PATH="+installTestPath(t, bin))
			out, err := cmd.CombinedOutput()
			if err == nil || !strings.Contains(string(out), tc.want) {
				t.Errorf("err = %v, want failure saying %q, got:\n%s", err, tc.want, out)
			}
			if _, err := os.Stat(ran); err == nil {
				t.Error("the unverified program was run")
			}
			if _, err := os.Stat(filepath.Join(tmp, ".local", "bin", "tidemail")); err == nil {
				t.Error("the unverified program was installed")
			}
		})
	}
}

func writeExecutable(t *testing.T, path, body string) {
	t.Helper()
	if err := os.WriteFile(path, []byte(body), 0o755); err != nil {
		t.Fatal(err)
	}
}

func assertNoInstallTemps(t *testing.T, dir string) {
	t.Helper()
	matches, err := filepath.Glob(filepath.Join(dir, ".tidemail.tmp.*"))
	if err != nil {
		t.Fatal(err)
	}
	if len(matches) > 0 {
		t.Fatalf("expected no staged install files left behind, found %v", matches)
	}
}

func installTestPath(t *testing.T, dirs ...string) string {
	t.Helper()
	parts := append([]string{}, dirs...)
	parts = append(parts, installTestSystemDir(t))
	return strings.Join(parts, string(os.PathListSeparator))
}

// installTestSystemDir mirrors the host's system utilities into a temp
// directory without any pre-existing tidemail. Tests must not depend on, or
// try to delete, a real install on the machine running them: an unrelated
// /usr/bin/tidemail (e.g. a distro package) used to make the no-sudo test fail.
// ssh-keygen is left out too, so each test says which one it runs with.
func installTestSystemDir(t *testing.T) string {
	t.Helper()
	dir := filepath.Join(t.TempDir(), "system-bin")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	for _, base := range []string{"/usr/bin", "/bin"} {
		entries, err := os.ReadDir(base)
		if err != nil {
			continue
		}
		for _, entry := range entries {
			if entry.Name() == "tidemail" || entry.Name() == "ssh-keygen" {
				continue
			}
			dst := filepath.Join(dir, entry.Name())
			if _, err := os.Lstat(dst); err == nil {
				continue
			}
			_ = os.Symlink(filepath.Join(base, entry.Name()), dst)
		}
	}
	return dir
}

func shellQuote(s string) string {
	return "'" + strings.ReplaceAll(s, "'", "'\\''") + "'"
}

func TestInstallScriptInstallsTheManPageForTheUser(t *testing.T) {
	tmp := t.TempDir()
	archive := writeInstallTestArchive(t, tmp, "tidemail test-version", 0)
	bin := filepath.Join(tmp, "fakebin")
	writeInstallTestTools(t, bin, archive, "")

	cmd := exec.Command("sh", "install.sh")
	cmd.Env = append(installBaseEnv(), "HOME="+tmp, "PATH="+installTestPath(t, bin))
	out, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("install.sh failed: %v\n%s", err, out)
	}
	page, err := os.ReadFile(filepath.Join(tmp, ".local", "share", "man", "man1", "tidemail.1"))
	if err != nil || !strings.Contains(string(page), ".TH FAKE 1") {
		t.Fatalf("expected the man page under ~/.local/share/man/man1: %q, %v\n%s", page, err, out)
	}
	if !strings.Contains(string(out), "man tidemail") {
		t.Errorf("expected a note about the man page, got:\n%s", out)
	}
}

func TestInstallScriptSurvivesAManPageFailure(t *testing.T) {
	tmp := t.TempDir()
	archive := writeInstallTestArchiveWithMan(t, tmp, "tidemail test-version", 0, "exit 7")
	bin := filepath.Join(tmp, "fakebin")
	writeInstallTestTools(t, bin, archive, "")

	cmd := exec.Command("sh", "install.sh")
	cmd.Env = append(installBaseEnv(), "HOME="+tmp, "PATH="+installTestPath(t, bin))
	out, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("a man page failure must not fail the install: %v\n%s", err, out)
	}
	if _, err := os.Stat(filepath.Join(tmp, ".local", "bin", "tidemail")); err != nil {
		t.Fatalf("binary should be installed: %v", err)
	}
	if _, err := os.Stat(filepath.Join(tmp, ".local", "share", "man", "man1", "tidemail.1")); err == nil {
		t.Error("no page should be written when the binary cannot produce one")
	}
	if !strings.Contains(string(out), "Could not install the manual page") {
		t.Errorf("expected a quiet warning, got:\n%s", out)
	}
}

// installBaseEnv is the host environment without XDG_DATA_HOME, so no test can
// write a (fake) man page into the real ~/.local/share.
func installBaseEnv() []string {
	var env []string
	for _, kv := range os.Environ() {
		if !strings.HasPrefix(kv, "XDG_DATA_HOME=") {
			env = append(env, kv)
		}
	}
	return env
}

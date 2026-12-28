package main

import (
	"crypto/sha256"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

func writeIconReleaseTools(t *testing.T, bin, work, archive, icon, sums, logPath string) {
	t.Helper()
	if err := os.MkdirAll(bin, 0o755); err != nil {
		t.Fatal(err)
	}
	writeExecutable(t, filepath.Join(bin, "uname"), "#!/bin/sh\ncase \"$1\" in -s) echo Linux;; -m) echo x86_64;; *) exit 1;; esac\n")
	writeExecutable(t, filepath.Join(bin, "ssh-keygen"), "#!/bin/sh\nexit 0\n")
	writeExecutable(t, filepath.Join(bin, "sudo"), "#!/bin/sh\nexit 99\n")
	if err := os.WriteFile(archive+".sums", []byte(sums), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(archive+".sums.sig", []byte("signature"), 0o644); err != nil {
		t.Fatal(err)
	}
	iconCase := "*/tidemail-icon.png) cp " + shellQuote(icon) + " \"$out\" ;;\n"
	if icon == "" {
		iconCase = "*/tidemail-icon.png) exit 22 ;;\n"
	}
	writeExecutable(t, filepath.Join(bin, "curl"), `#!/bin/sh
out=""
url=""
while [ "$#" -gt 0 ]; do
  case "$1" in
    -o) shift; out="$1" ;;
    http://*|https://*) url="$1" ;;
  esac
  shift || break
done
printf '%s\n' "$url" >> `+shellQuote(logPath)+`
case "$url" in
  */releases/latest) printf '%s' 'https://github.com/allisonhere/tidemail/releases/tag/`+installTestTag+`' ;;
  */`+installTestTag+`/SHA256SUMS) cp `+shellQuote(archive+".sums")+` "$out" ;;
  */`+installTestTag+`/SHA256SUMS.sig) cp `+shellQuote(archive+".sums.sig")+` "$out" ;;
  `+iconCase+`  *) cp `+shellQuote(archive)+` "$out" ;;
esac
`)
}

func iconTestSums(t *testing.T, archive string, iconEntry string) string {
	t.Helper()
	data, err := os.ReadFile(archive)
	if err != nil {
		t.Fatal(err)
	}
	sum := sha256.Sum256(data)
	out := fmt.Sprintf("%x  tidemail-linux-x86_64.tar.gz\n", sum)
	if iconEntry != "" {
		out += iconEntry
	}
	return out
}

func TestInstallScriptFetchesIconFromRelease(t *testing.T) {
	tmp := t.TempDir()
	archive := writeInstallTestArchive(t, tmp, "tidemail test-version", 0)
	icon := []byte("verified-icon")
	iconFixture := filepath.Join(tmp, "icon-fixture.png")
	if err := os.WriteFile(iconFixture, icon, 0o644); err != nil {
		t.Fatal(err)
	}
	iconHash := sha256.Sum256(icon)
	sums := iconTestSums(t, archive, fmt.Sprintf("%x  tidemail-icon.png\n", iconHash))
	bin := filepath.Join(tmp, "fakebin")
	log := filepath.Join(tmp, "curl.log")
	writeIconReleaseTools(t, bin, tmp, archive, iconFixture, sums, log)

	cmd := exec.Command("sh", "install.sh")
	cmd.Env = append(installBaseEnv(), "HOME="+tmp, "PATH="+installTestPath(t, bin))
	out, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("install.sh failed: %v\n%s", err, out)
	}
	dest := filepath.Join(tmp, ".local", "share", "icons", "tidemail.png")
	got, err := os.ReadFile(dest)
	if err != nil {
		t.Fatalf("verified icon was not installed: %v\n%s", err, out)
	}
	if string(got) != string(icon) {
		t.Fatalf("installed icon = %q, want %q", got, icon)
	}
	desktop, err := os.ReadFile(filepath.Join(tmp, ".local", "share", "applications", "tidemail.desktop"))
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(desktop), "Icon="+dest) {
		t.Fatalf("desktop entry does not use verified icon:\n%s", desktop)
	}
	urls, _ := os.ReadFile(log)
	if !strings.Contains(string(urls), "/"+installTestTag+"/tidemail-icon.png") {
		t.Fatalf("installer did not fetch icon from release:\n%s", urls)
	}
	if strings.Contains(string(urls), "raw.githubusercontent.com") {
		t.Fatalf("installer still references raw main:\n%s", urls)
	}
}

func TestInstallScriptRejectsUnlistedOrMismatchedIcon(t *testing.T) {
	icon := []byte("unverified-icon")
	iconHash := sha256.Sum256(icon)
	cases := map[string]struct {
		entry string
		serve bool
	}{
		"unlisted http 200": {entry: "", serve: true},
		"mismatch":          {entry: strings.Repeat("0", 64) + "  tidemail-icon.png\n", serve: true},
		"missing 404":       {entry: fmt.Sprintf("%x  tidemail-icon.png\n", iconHash), serve: false},
	}
	for name, tc := range cases {
		t.Run(name, func(t *testing.T) {
			tmp := t.TempDir()
			archive := writeInstallTestArchive(t, tmp, "tidemail test-version", 0)
			iconFixture := ""
			if tc.serve {
				iconFixture = filepath.Join(tmp, "icon-fixture.png")
				if err := os.WriteFile(iconFixture, icon, 0o644); err != nil {
					t.Fatal(err)
				}
			}
			sums := iconTestSums(t, archive, tc.entry)
			bin := filepath.Join(tmp, "fakebin")
			log := filepath.Join(tmp, "curl.log")
			writeIconReleaseTools(t, bin, tmp, archive, iconFixture, sums, log)

			cmd := exec.Command("sh", "install.sh")
			cmd.Env = append(installBaseEnv(), "HOME="+tmp, "PATH="+installTestPath(t, bin))
			out, err := cmd.CombinedOutput()
			if err != nil {
				t.Fatalf("icon failure must not fail install: %v\n%s", err, out)
			}
			dest := filepath.Join(tmp, ".local", "share", "icons", "tidemail.png")
			if _, err := os.Stat(dest); !os.IsNotExist(err) {
				t.Fatalf("unverified icon was written, stat err=%v\n%s", err, out)
			}
			desktop, err := os.ReadFile(filepath.Join(tmp, ".local", "share", "applications", "tidemail.desktop"))
			if err != nil {
				t.Fatal(err)
			}
			if !strings.Contains(string(desktop), "Icon=mail-unread") {
				t.Fatalf("desktop entry did not fall back:\n%s", desktop)
			}
			if !strings.Contains(string(out), "launcher icon") {
				t.Fatalf("expected launcher icon warning:\n%s", out)
			}
		})
	}
}

func TestInstallScriptIconFallbackWarnsAndPreservesExisting(t *testing.T) {
	tmp := t.TempDir()
	existing := filepath.Join(tmp, ".local", "share", "icons", "tidemail.png")
	if err := os.MkdirAll(filepath.Dir(existing), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(existing, []byte("old-icon"), 0o644); err != nil {
		t.Fatal(err)
	}
	archive := writeInstallTestArchive(t, tmp, "tidemail test-version", 0)
	iconFixture := filepath.Join(tmp, "icon-fixture.png")
	if err := os.WriteFile(iconFixture, []byte("new-icon"), 0o644); err != nil {
		t.Fatal(err)
	}
	sums := iconTestSums(t, archive, strings.Repeat("0", 64)+"  tidemail-icon.png\n")
	bin := filepath.Join(tmp, "fakebin")
	log := filepath.Join(tmp, "curl.log")
	writeIconReleaseTools(t, bin, tmp, archive, iconFixture, sums, log)

	cmd := exec.Command("sh", "install.sh")
	cmd.Env = append(installBaseEnv(), "HOME="+tmp, "PATH="+installTestPath(t, bin))
	out, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("install.sh failed: %v\n%s", err, out)
	}
	got, err := os.ReadFile(existing)
	if err != nil {
		t.Fatal(err)
	}
	if string(got) != "old-icon" {
		t.Fatalf("existing icon was modified: %q", got)
	}
	if !strings.Contains(string(out), "launcher icon") {
		t.Fatalf("expected warning on icon fallback:\n%s", out)
	}
}

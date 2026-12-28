package update

import (
	"crypto/sha256"
	"encoding/hex"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

func TestVerifiedManualInstallCommandRunsOnlyVerifiedInstaller(t *testing.T) {
	tmp := t.TempDir()
	marker := filepath.Join(tmp, "ran")
	installer := filepath.Join(tmp, "release-install.sh")
	write := func(content string) {
		t.Helper()
		if err := os.WriteFile(installer, []byte(content), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	original := "#!/bin/sh\nprintf ran > " + "'" + marker + "'" + "\n"
	write(original)
	sum := sha256.Sum256([]byte(original))
	digest := hex.EncodeToString(sum[:])

	bin := filepath.Join(tmp, "bin")
	if err := os.MkdirAll(bin, 0o755); err != nil {
		t.Fatal(err)
	}
	curl := `#!/bin/sh
out=""
while [ "$#" -gt 0 ]; do
  case "$1" in
    -o) shift; out="$1" ;;
  esac
  shift || break
done
cp ` + "'" + strings.ReplaceAll(installer, "'", "'\\''") + "'" + ` "$out"
`
	if err := os.WriteFile(filepath.Join(bin, "curl"), []byte(curl), 0o755); err != nil {
		t.Fatal(err)
	}
	command := VerifiedManualInstallCommand(ReleaseInfo{
		Version:             "v1.2.3",
		InstallScriptURL:    "https://github.com/allisonhere/tidemail/releases/download/v1.2.3/install.sh",
		InstallScriptSHA256: digest,
	})
	if command == "" {
		t.Fatal("VerifiedManualInstallCommand returned empty")
	}
	weirdTmp := filepath.Join(tmp, "tmp $`dir")
	if err := os.MkdirAll(weirdTmp, 0o755); err != nil {
		t.Fatal(err)
	}
	run := func() (string, error) {
		cmd := exec.Command("sh", "-c", command)
		cmd.Env = append(os.Environ(), "HOME="+tmp, "TMPDIR="+weirdTmp, "PATH="+bin+":/usr/bin:/bin")
		out, err := cmd.CombinedOutput()
		return string(out), err
	}
	if out, err := run(); err != nil {
		t.Fatalf("verified command failed: %v\n%s", err, out)
	}
	if got, err := os.ReadFile(marker); err != nil || string(got) != "ran" {
		t.Fatalf("verified installer did not run: %q, %v", got, err)
	}
	if entries, err := os.ReadDir(weirdTmp); err != nil || len(entries) != 0 {
		t.Fatalf("temp files left behind: %v, err=%v", entries, err)
	}

	if err := os.Remove(marker); err != nil {
		t.Fatal(err)
	}
	tamperedMarker := filepath.Join(tmp, "tampered-ran")
	write("#!/bin/sh\nprintf ran > '" + tamperedMarker + "'\n")
	if out, err := run(); err == nil || !strings.Contains(out, "Installer checksum mismatch") {
		t.Fatalf("tampered installer was not rejected: err=%v\n%s", err, out)
	}
	if _, err := os.Stat(tamperedMarker); err == nil {
		t.Fatal("tampered installer ran")
	}
}

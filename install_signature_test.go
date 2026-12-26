package main

import (
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
)

var installSignersPattern = regexp.MustCompile(`(?s)RELEASE_SIGNERS="([^"]*)"`)

// The installer is downloaded on its own, so it carries its own copy of the
// release keys. A key in only one place would strand users of the other.
func TestInstallScriptListsTheSameReleaseKeys(t *testing.T) {
	keys := func(text string) (out []string) {
		for _, line := range strings.Split(text, "\n") {
			if f := strings.Fields(line); len(f) >= 2 && f[0] == "ssh-ed25519" {
				out = append(out, f[0]+" "+f[1])
			}
		}
		return out
	}
	script, err := os.ReadFile("install.sh")
	if err != nil {
		t.Fatal(err)
	}
	signers, err := os.ReadFile("internal/update/release_signers")
	if err != nil {
		t.Fatal(err)
	}
	match := installSignersPattern.FindSubmatch(script)
	if match == nil {
		t.Fatal("install.sh has no RELEASE_SIGNERS")
	}
	inScript, inApp := keys(string(match[1])), keys(string(signers))
	if len(inApp) == 0 || strings.Join(inScript, "\n") != strings.Join(inApp, "\n") {
		t.Fatalf("install.sh lists %q, the app %q", inScript, inApp)
	}
}

// Runs the installer against releases signed, or not, with a real key.
func TestInstallScriptVerifiesTheSignature(t *testing.T) {
	keygen, err := exec.LookPath("ssh-keygen")
	if err != nil {
		t.Skip("no ssh-keygen")
	}
	run := func(t *testing.T, args ...string) {
		t.Helper()
		if out, err := exec.Command(keygen, args...).CombinedOutput(); err != nil {
			t.Fatalf("ssh-keygen %v: %v\n%s", args, err, out)
		}
	}
	keys := t.TempDir()
	for _, name := range []string{"release", "stranger"} {
		run(t, "-q", "-t", "ed25519", "-N", "", "-f", filepath.Join(keys, name))
	}
	public, err := os.ReadFile(filepath.Join(keys, "release.pub"))
	if err != nil {
		t.Fatal(err)
	}
	source, err := os.ReadFile("install.sh")
	if err != nil {
		t.Fatal(err)
	}
	script := filepath.Join(keys, "install.sh")
	text := installSignersPattern.ReplaceAllLiteralString(string(source), `RELEASE_SIGNERS="`+strings.TrimSpace(string(public))+`"`)
	if err := os.WriteFile(script, []byte(text), 0o600); err != nil {
		t.Fatal(err)
	}

	real := "#!/bin/sh\nexec " + shellQuote(keygen) + " \"$@\"\n"
	for name, tc := range map[string]struct {
		key, version, keygen, want string
		tamper, ok                 bool
	}{
		"signed":            {key: "release", version: installTestTag, keygen: real, want: "Signature verified", ok: true},
		"not signed":        {keygen: real, want: "is not signed yet"},
		"changed checksums": {key: "release", version: installTestTag, keygen: real, tamper: true, want: "signature is not valid"},
		"unknown key":       {key: "stranger", version: installTestTag, keygen: real, want: "signature is not valid"},
		"older release":     {key: "release", version: "v0.0.1", keygen: real, want: "signature is not valid"},
		"no ssh-keygen":     {key: "release", version: installTestTag, want: "Can't check the release signature", ok: true},
		"old ssh-keygen":    {key: "release", version: installTestTag, keygen: "#!/bin/sh\necho 'unknown option -- Y' >&2\nexit 1\n", want: "Can't check the release signature", ok: true},
	} {
		t.Run(name, func(t *testing.T) {
			tmp := t.TempDir()
			ran := filepath.Join(tmp, "ran")
			archive := writeInstallTestArchiveWithBody(t, tmp, "#!/bin/sh\ntouch "+shellQuote(ran)+"\necho tidemail test\n")
			bin := filepath.Join(tmp, "fakebin")
			writeInstallTestTools(t, bin, archive, "")
			if err := os.Remove(archive + ".sums.sig"); err != nil {
				t.Fatal(err)
			}
			if tc.key != "" {
				run(t, "-q", "-Y", "sign", "-f", filepath.Join(keys, tc.key), "-n", "tidemail-release-"+tc.version, archive+".sums")
			}
			if tc.tamper {
				sums, err := os.ReadFile(archive + ".sums")
				if err != nil {
					t.Fatal(err)
				}
				writeInstallTestSums(t, archive, string(sums)+"0000  extra\n")
			}
			if err := os.Remove(filepath.Join(bin, "ssh-keygen")); err != nil {
				t.Fatal(err)
			}
			if tc.keygen != "" {
				writeExecutable(t, filepath.Join(bin, "ssh-keygen"), tc.keygen)
			}
			cmd := exec.Command("sh", script)
			cmd.Env = append(installBaseEnv(), "HOME="+tmp, "PATH="+installTestPath(t, bin))
			out, err := cmd.CombinedOutput()
			if (err == nil) != tc.ok || !strings.Contains(string(out), tc.want) {
				t.Errorf("err = %v, want success %v saying %q, got:\n%s", err, tc.ok, tc.want, out)
			}
			_, installErr := os.Stat(filepath.Join(tmp, ".local", "bin", "tidemail"))
			_, ranErr := os.Stat(ran)
			if installed, started := installErr == nil, ranErr == nil; installed != tc.ok || started != tc.ok {
				t.Errorf("installed %v, program run %v, want both %v", installed, started, tc.ok)
			}
		})
	}
}

func TestReleaseWorkflowLeavesPublishingToTheSigner(t *testing.T) {
	workflow, err := os.ReadFile(".github/workflows/release.yml")
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(workflow), "\n          draft: true\n") {
		t.Error("the release workflow publishes a release nobody has signed")
	}
}

package update

import (
	"bytes"
	"crypto/ed25519"
	"crypto/sha512"
	"encoding/base64"
	"encoding/binary"
	"encoding/pem"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

// builtInSigners are the keys the program ships with; TestMain replaces them so
// the other tests can sign their own releases.
var builtInSigners = releaseSigners

var testKey = ed25519.NewKeyFromSeed(bytes.Repeat([]byte{7}, ed25519.SeedSize))

func TestMain(m *testing.M) {
	releaseSigners = signerLine(testKey)
	os.Exit(m.Run())
}

func publicBlob(key ed25519.PrivateKey) []byte {
	return appendSSHString(appendSSHString(nil, []byte(ed25519KeyType)), key.Public().(ed25519.PublicKey))
}

func signerLine(key ed25519.PrivateKey) string {
	return ed25519KeyType + " " + base64.StdEncoding.EncodeToString(publicBlob(key)) + " test\n"
}

// signRelease signs message the way "ssh-keygen -Y sign" does.
func signRelease(key ed25519.PrivateKey, message, version string) string {
	digest := sha512.Sum512([]byte(message))
	namespace := []byte(signatureNamespace(version))
	signed := []byte(sshSignatureMagic)
	for _, field := range [][]byte{namespace, nil, []byte("sha512"), digest[:]} {
		signed = appendSSHString(signed, field)
	}
	signature := appendSSHString(appendSSHString(nil, []byte(ed25519KeyType)), ed25519.Sign(key, signed))
	blob := binary.BigEndian.AppendUint32([]byte(sshSignatureMagic), 1)
	for _, field := range [][]byte{publicBlob(key), namespace, nil, []byte("sha512"), signature} {
		blob = appendSSHString(blob, field)
	}
	return string(pem.EncodeToMemory(&pem.Block{Type: "SSH SIGNATURE", Bytes: blob}))
}

func TestVerifySignature(t *testing.T) {
	other := ed25519.NewKeyFromSeed(bytes.Repeat([]byte{9}, ed25519.SeedSize))
	const sums = "abc  tidemail-linux-x86_64.tar.gz\n"
	good := signRelease(testKey, sums, "v1.2.3")
	for name, tc := range map[string]struct {
		signers, message, signature, version, want string
	}{
		"valid":             {signerLine(testKey), sums, good, "v1.2.3", ""},
		"second listed key": {"# keys\n\n" + signerLine(other) + signerLine(testKey), sums, good, "v1.2.3", ""},
		"changed checksums": {signerLine(testKey), sums + "x", good, "v1.2.3", "does not match"},
		"another version":   {signerLine(testKey), sums, good, "v1.2.4", `for "tidemail-release-v1.2.3"`},
		"unknown key":       {signerLine(other), sums, good, "v1.2.3", "does not know"},
		"empty":             {signerLine(testKey), sums, "", "v1.2.3", "not readable"},
		"not a signature":   {signerLine(testKey), sums, "<html>404</html>", "v1.2.3", "not readable"},
		"no keys":           {"# none\n", sums, good, "v1.2.3", "no release key"},
		"damaged key":       {"ssh-ed25519 AAAA\n", sums, good, "v1.2.3", "damaged"},
	} {
		err := verifySignature(tc.signers, []byte(tc.message), []byte(tc.signature), signatureNamespace(tc.version))
		if tc.want == "" && err != nil || tc.want != "" && (err == nil || !strings.Contains(err.Error(), tc.want)) {
			t.Errorf("%s: %v, want %q", name, err, tc.want)
		}
	}
}

// Cut or altered anywhere, a signature is refused and never crashes the parser.
func TestVerifySignatureRefusesEveryDamagedForm(t *testing.T) {
	const sums = "abc  file\n"
	block, _ := pem.Decode([]byte(signRelease(testKey, sums, "v1.2.3")))
	check := func(data []byte) error {
		return verifySignature(signerLine(testKey), []byte(sums), pem.EncodeToMemory(&pem.Block{Type: "SSH SIGNATURE", Bytes: data}), signatureNamespace("v1.2.3"))
	}
	if err := check(block.Bytes); err != nil {
		t.Fatal(err)
	}
	for i := range block.Bytes {
		if check(block.Bytes[:i]) == nil {
			t.Fatalf("accepted when cut at %d", i)
		}
		changed := bytes.Clone(block.Bytes)
		changed[i] ^= 0x41
		if check(changed) == nil {
			t.Fatalf("accepted with byte %d changed", i)
		}
	}
	if check(append(bytes.Clone(block.Bytes), 0)) == nil {
		t.Fatal("accepted with data after the end")
	}
}

// The format has to be the one ssh-keygen writes, not only the one above.
func TestVerifySignatureMadeBySSHKeygen(t *testing.T) {
	tool, err := exec.LookPath("ssh-keygen")
	if err != nil {
		t.Skip("no ssh-keygen")
	}
	dir := t.TempDir()
	run := func(args ...string) {
		t.Helper()
		if out, err := exec.Command(tool, args...).CombinedOutput(); err != nil {
			t.Fatalf("ssh-keygen %v: %v\n%s", args, err, out)
		}
	}
	key, sums := filepath.Join(dir, "key"), filepath.Join(dir, checksumsAssetName)
	if err := os.WriteFile(sums, []byte("abc  file\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	run("-q", "-t", "ed25519", "-N", "", "-f", key)
	run("-q", "-Y", "sign", "-f", key, "-n", signatureNamespace("v2.0.0"), sums)
	public, err := os.ReadFile(key + ".pub")
	if err != nil {
		t.Fatal(err)
	}
	signature, err := os.ReadFile(sums + ".sig")
	if err != nil {
		t.Fatal(err)
	}
	if err := verifySignature(string(public), []byte("abc  file\n"), signature, signatureNamespace("v2.0.0")); err != nil {
		t.Fatal(err)
	}
	if verifySignature(string(public), []byte("abc  other\n"), signature, signatureNamespace("v2.0.0")) == nil {
		t.Fatal("accepted for other checksums")
	}
}

func TestBuiltInReleaseKeyIsUsable(t *testing.T) {
	if _, err := parseSigners(builtInSigners); err != nil {
		t.Fatal(err)
	}
}

func TestDownloadRefusesUnsignedReleases(t *testing.T) {
	archive := testArchive(t, "tidemail-linux-x86_64", "payload")
	sums := sha256Hex(archive) + "  tidemail-linux-x86_64.tar.gz\n"
	release := ReleaseInfo{Version: "v1.2.3", AssetName: "tidemail-linux-x86_64", DownloadURL: testDownloadURL, ChecksumsURL: testChecksumsURL}
	updater := &Updater{HTTPClient: archiveServer(archive, sums)}
	if _, err := updater.Download(release); err == nil || !strings.Contains(err.Error(), "not signed yet") {
		t.Errorf("no signature: %v", err)
	}
	release.SignatureURL = "https://evil.example/SHA256SUMS.sig"
	if _, err := updater.Download(release); err == nil || !strings.Contains(err.Error(), "untrusted host") {
		t.Errorf("signature elsewhere: %v", err)
	}
	// A matching archive and checksums are not enough: the signature here was
	// made for an older release, as if that one were being offered again.
	release.SignatureURL, release.Version = testSignatureURL, "v9.9.9"
	if _, err := updater.Download(release); err == nil || !strings.Contains(err.Error(), "nothing was installed") {
		t.Errorf("old release offered as a new one: %v", err)
	}
}

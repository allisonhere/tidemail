package update

import (
	"bufio"
	"bytes"
	"crypto/ed25519"
	"crypto/sha256"
	"crypto/sha512"
	_ "embed"
	"encoding/base64"
	"encoding/binary"
	"encoding/pem"
	"errors"
	"fmt"
	"strings"
)

// signatureAssetName is the release asset holding the signature of
// checksumsAssetName, made with "ssh-keygen -Y sign" by scripts/sign-release.sh.
//
// The checksums are built in the same place as the archives, so whoever could
// replace one could replace the other. The signing key is kept away from GitHub
// on the maintainer's own computer, so neither a stolen GitHub account nor a
// changed workflow can produce an update that installs.
const signatureAssetName = checksumsAssetName + ".sig"

// releaseSigners lists the public keys a release may be signed with, one
// "ssh-ed25519 AAAA..." line each. Every one is accepted: to replace a key, ship
// a release that lists both, signed with the old one, before using the new one.
// install.sh carries the same keys.
//
//go:embed release_signers
var releaseSigners string

// ErrNotSigned reports a release without a signature. A new release has none
// for the few minutes between its build and its signing.
var ErrNotSigned = errors.New("this release is not signed yet, so nothing was installed; try again later")

const (
	sshSignatureMagic = "SSHSIG"
	ed25519KeyType    = "ssh-ed25519"
)

// signatureNamespace is what a signature for one release is bound to. The
// checksums do not name the version, so without this an old, signed release
// could be passed off as a newer one.
func signatureNamespace(version string) string { return "tidemail-release-" + version }

// VerifySignature checks that armored, made with "ssh-keygen -Y sign", is a
// signature of message in namespace by one of the release keys. The namespace
// keeps a signature made for one purpose from being used for another.
func VerifySignature(message, armored []byte, namespace string) error {
	return verifySignature(releaseSigners, message, armored, namespace)
}

func verifySignature(signers string, message, armored []byte, want string) error {
	keys, err := parseSigners(signers)
	if err != nil {
		return err
	}
	block, _ := pem.Decode(armored)
	if block == nil || block.Type != "SSH SIGNATURE" {
		return errors.New("the signature is not readable")
	}
	r := sshReader{data: block.Bytes}
	magic := r.bytes(len(sshSignatureMagic))
	format := r.uint32()
	publicKey := r.string()
	namespace := r.string()
	reserved := r.string()
	hash := r.string()
	signature := sshReader{data: r.string()}
	kind := signature.string()
	raw := signature.string()
	if r.bad || signature.bad || len(r.data) != 0 || len(signature.data) != 0 ||
		string(magic) != sshSignatureMagic || format != 1 || string(kind) != ed25519KeyType || len(raw) != ed25519.SignatureSize {
		return errors.New("the signature is not readable")
	}
	if string(namespace) != want {
		return fmt.Errorf("the signature is for %q, not %q", namespace, want)
	}
	var digest []byte
	switch string(hash) {
	case "sha512":
		sum := sha512.Sum512(message)
		digest = sum[:]
	case "sha256":
		sum := sha256.Sum256(message)
		digest = sum[:]
	default:
		return fmt.Errorf("the signature uses an unknown hash %q", hash)
	}
	signed := []byte(sshSignatureMagic)
	for _, field := range [][]byte{namespace, reserved, hash, digest} {
		signed = appendSSHString(signed, field)
	}
	for _, key := range keys {
		if bytes.Equal(key.blob, publicKey) {
			if ed25519.Verify(key.public, signed, raw) {
				return nil
			}
			return errors.New("the signature does not match the signed file")
		}
	}
	return errors.New("it is signed with a key TideMail does not know")
}

type signerKey struct {
	blob   []byte
	public ed25519.PublicKey
}

func parseSigners(signers string) ([]signerKey, error) {
	var keys []signerKey
	lines := bufio.NewScanner(strings.NewReader(signers))
	for lines.Scan() {
		fields := strings.Fields(lines.Text())
		if len(fields) == 0 || strings.HasPrefix(fields[0], "#") {
			continue
		}
		if len(fields) < 2 || fields[0] != ed25519KeyType {
			return nil, fmt.Errorf("release key %q is not an %s key", lines.Text(), ed25519KeyType)
		}
		blob, err := base64.StdEncoding.DecodeString(fields[1])
		if err != nil {
			return nil, fmt.Errorf("release key: %w", err)
		}
		r := sshReader{data: blob}
		kind, public := r.string(), r.string()
		if r.bad || len(r.data) != 0 || string(kind) != ed25519KeyType || len(public) != ed25519.PublicKeySize {
			return nil, errors.New("release key is damaged")
		}
		keys = append(keys, signerKey{blob: blob, public: public})
	}
	if len(keys) == 0 {
		return nil, errors.New("this build has no release key, so signatures can't be verified")
	}
	return keys, nil
}

// sshReader reads the SSH wire format. After a read past the end, bad is set
// and every further read returns nothing.
type sshReader struct {
	data []byte
	bad  bool
}

func (r *sshReader) bytes(n int) []byte {
	if r.bad || n > len(r.data) {
		r.bad = true
		return nil
	}
	out := r.data[:n]
	r.data = r.data[n:]
	return out
}

func (r *sshReader) uint32() uint32 {
	b := r.bytes(4)
	if b == nil {
		return 0
	}
	return binary.BigEndian.Uint32(b)
}

func (r *sshReader) string() []byte {
	n := r.uint32()
	if uint64(n) > uint64(len(r.data)) {
		r.bad = true
		return nil
	}
	return r.bytes(int(n))
}

func appendSSHString(dst, s []byte) []byte {
	return append(binary.BigEndian.AppendUint32(dst, uint32(len(s))), s...)
}

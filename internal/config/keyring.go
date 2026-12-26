package config

import (
	"context"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"runtime"
	"strings"
	"sync"
	"sync/atomic"
	"time"
	"unicode"
)

const keyringApp = "tidemail"

// keyringOpTimeout bounds every keychain CLI invocation. A locked collection
// with an activatable-but-headless prompter (e.g. org.kde.secretprompter over
// SSH) can otherwise hang the call — and startup with it. UnlockKeyring and
// LoadInteractive allow longer. Both are variables only so tests can shorten them.
var keyringOpTimeout = 3 * time.Second

// keyringUnlockTimeout is how long a call waits where the user can see the
// keychain's prompt: to type its password, choose one for a new keychain, or
// allow the access.
var keyringUnlockTimeout = time.Minute

// keyringNoticeDelay is how long a read may take before LoadInteractive says it
// is waiting. An unlocked keychain answers well inside it.
const keyringNoticeDelay = 700 * time.Millisecond

// keyringSilentReason is the reason for a keychain that never answered a read.
const keyringSilentReason = "keychain is locked or unreachable (no answer)"

// keyringBackend names the CLI tool a platform uses to store secrets in its
// system keychain, and how to build that tool's input for each operation.
type keyringBackend struct {
	tool string

	// store builds the store command's argv and the stdin that carries the
	// value. The value never goes in argv, where any process can read it
	// (ps); err rejects a key or value the tool can't take.
	store func(key, value string) (args []string, stdin string, err error)
	// verifyStore re-reads every store before reporting success, for a tool
	// whose exit status can't be trusted.
	verifyStore bool

	lookupArgs func(key string) []string
	// decode, if set, recovers the stored value from what lookup printed.
	decode    func(out string) (string, error)
	clearArgs func(key string) []string
}

// backendFor returns the keychain backend for goos, or ok=false if the
// platform has none (e.g. Windows, which always uses the plaintext fallback).
func backendFor(goos string) (b keyringBackend, ok bool) {
	switch goos {
	case "linux":
		return keyringBackend{
			tool: "secret-tool",
			store: func(key, value string) ([]string, string, error) {
				return []string{"store", "--label=" + keyringApp, "application", keyringApp, "key", key}, value + "\n", nil
			},
			lookupArgs: func(key string) []string {
				return []string{"lookup", "application", keyringApp, "key", key}
			},
			clearArgs: func(key string) []string {
				return []string{"clear", "application", keyringApp, "key", key}
			},
		}, true
	case "darwin":
		return keyringBackend{
			tool: "security",
			// add-generic-password takes the value only as an argument, so the
			// whole command goes to `security -i` on stdin instead (see
			// securityStoreCommand). Targets the user's default (login)
			// keychain, like secret-tool's default collection; the same binary
			// stores and looks up, so no -T trusted-application flag is needed
			// to avoid an ACL prompt.
			store: securityStoreCommand,
			// `security -i` parses the command line itself, so a line it
			// splits or misreads can store something other than the value.
			verifyStore: true,
			lookupArgs: func(key string) []string {
				return []string{"find-generic-password", "-a", key, "-s", keyringApp, "-w"}
			},
			decode: decodeSecurityValue,
			clearArgs: func(key string) []string {
				return []string{"delete-generic-password", "-a", key, "-s", keyringApp}
			},
		}, true
	default:
		return keyringBackend{}, false
	}
}

// securityLineMax is the longest command line `security -i` reads whole,
// newline excluded. It splits a longer one and runs the first part as its own
// command, which stores a truncated value. Once encoded, the limit caps a
// stored secret at just under 3,000 bytes.
const securityLineMax = 4096

// securityValuePrefix marks a value securityStoreCommand stored as base64.
// find-generic-password -w prints a value that isn't printable ASCII as bare
// hex, which can't be told apart from a password made of hex digits, so the
// value is stored as printable base64 and decoded on lookup.
const securityValuePrefix = "tidemail-base64:"

// securityStoreCommand builds the `security -i` call that stores value under
// key: the add-generic-password command line goes on stdin, so neither the
// value nor its encoding appears in argv. -U updates the item in place if one
// already exists, so store stays idempotent like secret-tool's.
func securityStoreCommand(key, value string) (args []string, stdin string, err error) {
	k, err := securityQuote(key)
	if err != nil {
		return nil, "", err
	}
	s, err := securityQuote(keyringApp)
	if err != nil {
		return nil, "", err
	}
	v, err := securityQuote(securityValuePrefix + base64.StdEncoding.EncodeToString([]byte(value)))
	if err != nil {
		return nil, "", err
	}
	line := "add-generic-password -U -a " + k + " -s " + s + " -w " + v
	if len(line) > securityLineMax {
		return nil, "", fmt.Errorf("secret too long for the macOS keychain: %d-byte command, %d allowed", len(line), securityLineMax)
	}
	return []string{"-i"}, line + "\n", nil
}

// securityQuote quotes s as one word of a `security -i` command line: in
// double quotes, with a backslash before each backslash and double quote. A
// control character can't be carried; a newline would end the command.
func securityQuote(s string) (string, error) {
	if strings.IndexFunc(s, unicode.IsControl) >= 0 {
		return "", errors.New("keychain item name contains a control character")
	}
	return `"` + strings.NewReplacer(`\`, `\\`, `"`, `\"`).Replace(s) + `"`, nil
}

// decodeSecurityValue reverses securityStoreCommand's encoding. A value
// without the prefix was stored raw by an earlier build and is returned as
// printed.
func decodeSecurityValue(out string) (string, error) {
	enc, ok := strings.CutPrefix(out, securityValuePrefix)
	if !ok {
		return out, nil
	}
	b, err := base64.StdEncoding.DecodeString(enc)
	if err != nil {
		return "", fmt.Errorf("keychain value is not valid base64: %w", err)
	}
	return string(b), nil
}

// keyringInstalledFor reports whether goos's keychain CLI is on PATH.
func keyringInstalledFor(goos string) bool {
	b, ok := backendFor(goos)
	if !ok {
		return false
	}
	_, err := exec.LookPath(b.tool)
	return err == nil
}

// keyringProbe remembers whether the keychain works. mu is held during the first
// check, so concurrent callers share it, but never while UnlockKeyring waits for
// the user: the UI must not block on that. LoadInteractive's longer first check
// runs before there is a UI.
var keyringProbe struct {
	mu     sync.Mutex
	done   bool
	usable bool
	reason string
}

var (
	keyringUnlockMu sync.Mutex  // one unlock prompt at a time
	keyringWaiting  atomic.Bool // UnlockKeyring is waiting for the user
)

// keyringDisabled reports the TIDEMAIL_DISABLE_KEYRING opt-out. It is read on
// every call rather than cached with the probe below, so a test can scope it to
// itself. Tests must set it: the keychain is per-user and global, so a test that
// loads a config whose account names match the real ones would otherwise read
// live passwords out of it and write copies back under new keys.
func keyringDisabled() bool {
	v := strings.TrimSpace(os.Getenv("TIDEMAIL_DISABLE_KEYRING"))
	return v != "" && v != "0" && !strings.EqualFold(v, "false")
}

// keyringUsable reports whether the system keychain can actually store and
// retrieve a secret right now — not merely whether the backend tool is
// installed. It probes once with a sentinel round-trip, and again only when
// UnlockKeyring is called; a locked
// login collection/keychain, a missing session bus, or a hung prompter all
// fail the probe, and the caller then falls back to the plaintext config file.
func keyringUsable() bool { return keyringUsableFor(runtime.GOOS) }

func keyringUsableFor(goos string) bool {
	if keyringDisabled() {
		return false
	}
	p := &keyringProbe
	p.mu.Lock()
	defer p.mu.Unlock()
	if !p.done {
		if keyringWaiting.Load() {
			return false // a second probe would only ask the user again
		}
		p.usable, p.reason = probeKeyring(goos, keyringOpTimeout)
		p.done = true
	}
	return p.usable
}

// probeKeyring does the sentinel round-trip. Every call gets timeout, not only
// the one that makes a locked keychain ask for its password: KeePassXC asks the
// user to allow each of them, and a cut-off clear left the test item behind (#266).
func probeKeyring(goos string, timeout time.Duration) (usable bool, reason string) {
	if !keyringInstalledFor(goos) {
		return false, "the system keychain tool is not installed"
	}
	const k = "selftest"
	want := "ok-" + time.Now().Format("150405.000")
	if err := storeSecretWithin(timeout, goos, k, want); err != nil {
		return false, "keychain is locked or unreachable (store failed)"
	}
	got, _ := lookupSecretWithin(timeout, goos, k)
	_ = clearSecretWithin(timeout, goos, k)
	if got != want {
		return false, "keychain is locked or unreachable (readback failed)"
	}
	return true, ""
}

// UnlockKeyring checks the keychain again before a secret is saved, giving the
// user time to answer its unlock prompt, so the secret isn't written to the config
// file just because typing a password takes longer than a startup check may (#262).
// It can block for keyringUnlockTimeout: never call it on the UI loop.
func UnlockKeyring() bool { return unlockKeyringFor(runtime.GOOS) }

func unlockKeyringFor(goos string) bool {
	if keyringDisabled() || !keyringInstalledFor(goos) {
		return false
	}
	keyringUnlockMu.Lock()
	defer keyringUnlockMu.Unlock()
	keyringWaiting.Store(true)
	usable, reason := probeKeyring(goos, keyringPromptTimeout(goos))
	p := &keyringProbe
	p.mu.Lock()
	p.done, p.usable, p.reason = true, usable, reason
	p.mu.Unlock()
	keyringWaiting.Store(false)
	return usable
}

// keyringPromptTimeout is how long to wait on a call the user may have to answer:
// long where they can see the keychain's prompt, short where nobody can.
func keyringPromptTimeout(goos string) time.Duration {
	if canPromptForKeyring(goos) {
		return keyringUnlockTimeout
	}
	return keyringOpTimeout
}

// canPromptForKeyring reports whether the user could see a keychain prompt here.
func canPromptForKeyring(goos string) bool {
	if goos == "linux" {
		return os.Getenv("DISPLAY") != "" || os.Getenv("WAYLAND_DISPLAY") != ""
	}
	return os.Getenv("SSH_CONNECTION") == ""
}

// KeyringWaiting reports that UnlockKeyring is waiting for the keychain.
func KeyringWaiting() bool { return keyringWaiting.Load() }

// KeyringInUse reports whether secrets are meant for a system keychain here: there
// is one, and TIDEMAIL_DISABLE_KEYRING is not set.
func KeyringInUse() bool {
	return !keyringDisabled() && keyringInstalledFor(runtime.GOOS)
}

// KeyringRefused reports that the last check found a keychain that is locked or
// not answering, so a secret saved now goes to the config file instead.
func KeyringRefused() bool {
	if !KeyringInUse() {
		return false
	}
	p := &keyringProbe
	p.mu.Lock()
	defer p.mu.Unlock()
	return p.done && !p.usable
}

// KeyringStatus reports whether the keychain is usable and, if not, a short
// human-readable reason for the UI.
func KeyringStatus() (usable bool, reason string) {
	if keyringDisabled() {
		return false, "credential storage disabled by TIDEMAIL_DISABLE_KEYRING"
	}
	// With nothing saved there is nothing a locked keychain keeps from the user,
	// so this doesn't probe it: that could ask them to unlock it for no reason.
	if keyringHoldsNothing() {
		return true, ""
	}
	if keyringUsable() {
		return true, ""
	}
	return false, keyringUnusableReason()
}

// keyringUnusableReason says why keyringAvailable just returned false.
func keyringUnusableReason() string {
	if keyringDisabled() {
		return "credential storage disabled by TIDEMAIL_DISABLE_KEYRING"
	}
	keyringProbe.mu.Lock()
	defer keyringProbe.mu.Unlock()
	if !keyringProbe.done {
		return "waiting for the keychain to be unlocked"
	}
	return keyringProbe.reason
}

// keyringAvailable is kept for callers that gate a write attempt; it now means
// "usable", so a locked keychain no longer looks writable.
func keyringAvailable() bool { return keyringUsable() }

// keyringReadable gates removing secrets. It is false without probing when the
// keyring holds nothing of TideMail's: the probe stores an item, which makes a
// locked keyring ask for its password, or for one to create it with (#262).
// Reading goes through secretReader, which needs no probe to find a secret.
func keyringReadable() bool {
	return !keyringDisabled() && !keyringHoldsNothing() && keyringUsable()
}

// readSecret returns the secret saved under key, or "" and why. The first read
// is also the check that the keychain works: a secret that comes back proves it.
// Only a read that finds nothing leaves the question open, and the test item
// settles it then. Storing that item first cost three more calls, and KeePassXC
// asks the user to allow each one (#266).
func readSecret(timeout time.Duration, key string) (string, error) {
	goos := runtime.GOOS
	p := &keyringProbe
	p.mu.Lock()
	if p.done {
		usable := p.usable
		p.mu.Unlock()
		if !usable {
			return "", nil
		}
		return lookupSecretWithin(timeout, goos, key)
	}
	defer p.mu.Unlock()
	if keyringWaiting.Load() {
		return "", nil // UnlockKeyring is already asking the user
	}
	v, err := lookupSecretWithin(timeout, goos, key)
	switch {
	case v != "":
		p.usable, p.reason = true, ""
	case errors.Is(err, context.DeadlineExceeded):
		// No answer at all: the test item would only wait as long again.
		p.usable, p.reason = false, keyringSilentReason
	default:
		p.usable, p.reason = probeKeyring(goos, timeout)
	}
	p.done = true
	return v, err
}

// secretReader reads saved secrets, waiting up to timeout for each.
type secretReader struct {
	timeout time.Duration
	// seen holds the answers of one pass over the config (newSecretPass), so a
	// secret the pass wants twice is asked for once: with KeePassXC every read
	// is a dialog the user has to answer (#266). Nil for a single read.
	seen map[string]string
	// slow, if set, is called when a read waits longer than keyringNoticeDelay.
	slow func()

	gated bool // skip and known are decided
	skip  bool // the keychain is disabled, or stopped answering
	// known holds the keys the keyring has, when it could say: a key outside it
	// is not asked for, which saves starting the keychain tool for a sure miss.
	// Nil means unknown, and every key is asked for.
	known map[string]bool
}

// newSecretPass returns a reader for one pass over the config.
func newSecretPass(timeout time.Duration) *secretReader {
	return &secretReader{timeout: timeout, seen: map[string]string{}}
}

func (r *secretReader) read(key string) string {
	if !r.gated {
		r.gated, r.skip = true, keyringDisabled()
		if !r.skip {
			r.known, _ = savedKeyringKeys()
		}
	}
	if r.skip || r.known != nil && !r.known[key] {
		return ""
	}
	if v, ok := r.seen[key]; ok {
		return v
	}
	if r.slow != nil {
		defer time.AfterFunc(keyringNoticeDelay, r.slow).Stop()
	}
	v, err := readSecret(r.timeout, key)
	if r.seen == nil {
		return v
	}
	if errors.Is(err, context.DeadlineExceeded) {
		// Nobody answered. Waiting as long again for every other secret would
		// hold startup for minutes, so the pass ends here and says why.
		r.skip = true
		p := &keyringProbe
		p.mu.Lock()
		p.done, p.usable, p.reason = true, false, keyringSilentReason
		p.mu.Unlock()
	}
	r.seen[key] = v
	return v
}

// withLegacy reads the ID-keyed item, falling back to the item an older build
// wrote under the display name.
func (r *secretReader) withLegacy(key func(string) string, id, legacyName string) string {
	if id != "" {
		if v := r.read(key(id)); v != "" {
			return v
		}
	}
	if legacyName == "" || legacyName == id {
		return ""
	}
	return r.read(key(legacyName))
}

func (r *secretReader) accountPassword(id, legacyName string) string {
	return r.withLegacy(accountPasswordKey, id, legacyName)
}

func (r *secretReader) refreshToken(id, legacyName string) string {
	return r.withLegacy(oauth2RefreshKey, id, legacyName)
}

func (r *secretReader) smtpPassword(id string) string {
	if id == "" {
		return ""
	}
	return r.read(smtpPasswordKey(id))
}

func (r *secretReader) aiKey(providerField string) string {
	return r.read(aiKeyKey(providerField))
}

// runBackendTool runs a keychain CLI tool with the given arguments and returns
// stdout. Its error is context.DeadlineExceeded when the tool did not finish
// within timeout.
func runBackendTool(timeout time.Duration, tool string, args ...string) (string, error) {
	ctx, cancel := context.WithTimeout(context.Background(), timeout)
	defer cancel()
	out, err := exec.CommandContext(ctx, tool, args...).Output()
	if err != nil {
		if ctx.Err() != nil {
			err = ctx.Err() // killed for taking too long
		}
		return "", fmt.Errorf("%s %s: %w", tool, strings.Join(args, " "), err)
	}
	return strings.TrimRight(string(out), "\n"), nil
}

// storeSecret stores a secret in the system keychain.
func storeSecret(key, value string) error { return storeSecretFor(runtime.GOOS, key, value) }

func storeSecretFor(goos, key, value string) error {
	return storeSecretWithin(keyringOpTimeout, goos, key, value)
}

func storeSecretWithin(timeout time.Duration, goos, key, value string) error {
	if value == "" {
		return nil
	}
	b, ok := backendFor(goos)
	if !ok {
		return fmt.Errorf("no keychain backend for %s", goos)
	}
	args, stdin, err := b.store(key, value)
	if err != nil {
		return err
	}
	ctx, cancel := context.WithTimeout(context.Background(), timeout)
	defer cancel()
	cmd := exec.CommandContext(ctx, b.tool, args...)
	cmd.Stdin = strings.NewReader(stdin)
	if err := cmd.Run(); err != nil {
		return err
	}
	// A caller that's told a secret was stored drops its plaintext copy, so a
	// store the tool may have failed silently only counts once it reads back.
	if b.verifyStore && lookupSecretFor(goos, key) != value {
		return errors.New("keychain store did not read back")
	}
	return nil
}

// lookupSecret retrieves a secret from the system keychain.
// Returns empty string if the key doesn't exist or the lookup fails.
func lookupSecret(key string) string { return lookupSecretFor(runtime.GOOS, key) }

func lookupSecretFor(goos, key string) string {
	v, _ := lookupSecretWithin(keyringOpTimeout, goos, key)
	return v
}

// lookupSecretWithin is lookupSecretFor with its own time limit and the reason
// for an empty answer.
func lookupSecretWithin(timeout time.Duration, goos, key string) (string, error) {
	b, ok := backendFor(goos)
	if !ok {
		return "", fmt.Errorf("no keychain backend for %s", goos)
	}
	out, err := runBackendTool(timeout, b.tool, b.lookupArgs(key)...)
	if err != nil || b.decode == nil {
		return out, err
	}
	return b.decode(out)
}

// clearSecret removes a secret from the system keychain.
func clearSecret(key string) error { return clearSecretFor(runtime.GOOS, key) }

func clearSecretFor(goos, key string) error {
	return clearSecretWithin(keyringOpTimeout, goos, key)
}

func clearSecretWithin(timeout time.Duration, goos, key string) error {
	b, ok := backendFor(goos)
	if !ok {
		return fmt.Errorf("no keychain backend for %s", goos)
	}
	_, err := runBackendTool(timeout, b.tool, b.clearArgs(key)...)
	return err
}

// ── Account secrets ────────────────────────────────────────────────────────────
//
// Every account secret is stored under the account's stable ID. Builds up to
// v1.0.19 keyed them by display name instead, so each getter falls back to the
// name-keyed item when the ID-keyed one is absent.
//
// The fallback is read-only on purpose: nothing rewrites or clears the legacy
// item as a "migration". keyringUsable() probes the keychain with a 3s timeout
// and a locked or momentarily unreachable collection fails that probe, so a
// migration that cleared the old item could destroy the only copy of a
// password. The legacy item is removed only when the user deletes the account.

// HasSecretToSave reports whether saving a puts a password or token in the keychain.
func (a AccountConfig) HasSecretToSave() bool {
	return a.Password != "" && a.PasswordCommand == "" ||
		a.SMTPPassword != "" && a.SMTPPasswordCommand == "" ||
		a.AuthMethod == AuthOAuth2 && a.RefreshToken != ""
}

func accountPasswordKey(id string) string {
	return "account:" + id
}

// lookupWithLegacy reads one secret outside a config load.
func lookupWithLegacy(key func(string) string, id, legacyName string) string {
	r := secretReader{timeout: keyringOpTimeout}
	return r.withLegacy(key, id, legacyName)
}

// StoreAccountPassword saves an account password to the keychain under the
// account's stable ID. Returns true on success, false if keyring is unavailable.
func StoreAccountPassword(id, password string) bool {
	if id == "" || password == "" || !keyringAvailable() {
		return false
	}
	if err := storeSecret(accountPasswordKey(id), password); err != nil {
		return false
	}
	return true
}

// GetAccountPassword retrieves an account password from the keychain, falling
// back to the legacy name-keyed item. Returns empty string if not found or
// keyring unavailable.
func GetAccountPassword(id, legacyName string) string {
	return lookupWithLegacy(accountPasswordKey, id, legacyName)
}

// DeleteAccountPassword removes an account password from the keychain, both
// generations of the key.
func DeleteAccountPassword(id, legacyName string) {
	if !keyringReadable() {
		return
	}
	if id != "" {
		_ = clearSecret(accountPasswordKey(id))
	}
	if legacyName != "" && legacyName != id {
		_ = clearSecret(accountPasswordKey(legacyName))
	}
}

func smtpPasswordKey(id string) string {
	return "smtp:" + id
}

// StoreSMTPPassword saves an account's separate SMTP password to the keychain
// under the account's stable ID. Returns true on success, false if the
// keychain is unavailable.
func StoreSMTPPassword(id, password string) bool {
	if id == "" || password == "" || !keyringAvailable() {
		return false
	}
	return storeSecret(smtpPasswordKey(id), password) == nil
}

// GetSMTPPassword retrieves an account's separate SMTP password from the
// keychain. Returns empty string if there is none or the keychain is
// unavailable.
func GetSMTPPassword(id string) string {
	r := secretReader{timeout: keyringOpTimeout}
	return r.smtpPassword(id)
}

// DeleteSMTPPassword removes an account's separate SMTP password from the
// keychain.
func DeleteSMTPPassword(id string) {
	if !keyringReadable() || id == "" {
		return
	}
	_ = clearSecret(smtpPasswordKey(id))
}

// SMTPPasswordCleared reports whether saving next removes a separate SMTP
// password that prev had. An empty SMTPPassword otherwise means "keep what the
// keychain holds" and the next load would bring the old one back, so the
// account form deletes the keychain item itself, and only for this case: a
// save from a config whose keychain was unreadable at load must not delete it.
func SMTPPasswordCleared(prev Config, next AccountConfig) bool {
	if next.SMTPPassword != "" || next.SMTPPasswordCommand != "" {
		return false
	}
	for _, a := range prev.Accounts {
		if a.ID == next.ID {
			return a.SMTPPassword != ""
		}
	}
	return false
}

// ── AI API keys ────────────────────────────────────────────────────────────────

func aiKeyKey(providerField string) string {
	return "ai:" + providerField
}

// CompatKeySlot is the keychain slot for an OpenAI-compatible server's key.
// It is scoped to the address, so a key saved for one server is never sent
// to another: changing the URL finds that address's own key, or none.
// It returns "" for an empty URL.
func CompatKeySlot(rawURL string) string {
	base := strings.ToLower(strings.TrimRight(strings.TrimSpace(rawURL), "/"))
	if base == "" {
		return ""
	}
	// A hash keeps slashes and colons out of the item name on every backend.
	sum := sha256.Sum256([]byte(base))
	return "compatible:" + hex.EncodeToString(sum[:8])
}

// StoreAIKey saves an AI provider API key to the keychain.
// Returns true on success, false if keyring is unavailable.
func StoreAIKey(providerField, key string) bool {
	if key == "" || !keyringAvailable() {
		return false
	}
	if err := storeSecret(aiKeyKey(providerField), key); err != nil {
		return false
	}
	return true
}

// GetAIKey retrieves an AI provider API key from the keychain.
func GetAIKey(providerField string) string {
	r := secretReader{timeout: keyringOpTimeout}
	return r.aiKey(providerField)
}

// DeleteAIKey removes an AI provider API key from the keychain.
func DeleteAIKey(providerField string) {
	if !keyringReadable() {
		return
	}
	_ = clearSecret(aiKeyKey(providerField))
}

// ── Plugin secrets ─────────────────────────────────────────────────────────────
//
// Plugin secret settings are keyed by plugin ID and setting key, so one
// plugin's secrets are never visible under another plugin's name. There is no
// plaintext fallback: without a usable keychain a plugin secret is not saved.

func pluginSecretKey(pluginID, key string) string {
	return "plugin:" + pluginID + ":" + key
}

// MinPluginSecretLen is the shortest plugin secret TideMail will store. Plugin
// output is scrubbed of secret values before it reaches an error message, and
// that scrub skips values shorter than this (masking them would mangle ordinary
// text), so a shorter secret could leak.
const MinPluginSecretLen = 6

// StorePluginSecret saves a plugin secret to the keychain.
func StorePluginSecret(pluginID, key, value string) error {
	if value == "" {
		return errors.New("empty secret")
	}
	if len(value) < MinPluginSecretLen {
		return fmt.Errorf("secret must be at least %d characters", MinPluginSecretLen)
	}
	if !keyringAvailable() {
		return fmt.Errorf("system keychain unavailable: %s", keyringUnusableReason())
	}
	if err := storeSecret(pluginSecretKey(pluginID, key), value); err != nil {
		return errors.New("could not write to the system keychain")
	}
	return nil
}

// GetPluginSecret returns a plugin secret and whether it is usable. Older
// short values remain in the keychain but appear unset until replaced.
func GetPluginSecret(pluginID, key string) (string, bool) {
	r := secretReader{timeout: keyringOpTimeout}
	v := r.read(pluginSecretKey(pluginID, key))
	if len(v) < MinPluginSecretLen {
		return "", false
	}
	return v, true
}

// DeletePluginSecret removes a plugin secret from the keychain.
func DeletePluginSecret(pluginID, key string) error {
	if !keyringReadable() {
		if keyringDisabled() || !keyringHoldsNothing() {
			return fmt.Errorf("system keychain unavailable: %s", keyringUnusableReason())
		}
		return nil // nothing to delete
	}
	_ = clearSecret(pluginSecretKey(pluginID, key))
	return nil
}

// ── OAuth2 tokens ──────────────────────────────────────────────────────────────

func oauth2SecretKey(id string) string {
	return "oauth2:" + id
}

func oauth2RefreshKey(id string) string {
	return "oauth2_refresh:" + id
}

// googleClientSecretID names the secret of the user's own Google client in the
// keychain. It holds the client ID, so another client never gets this secret.
func googleClientSecretID(clientID string) string {
	return "google-client:" + clientID
}

// StoreOAuth2Secret saves an OAuth2 client secret to the keychain.
func StoreOAuth2Secret(id, secret string) bool {
	if id == "" || secret == "" || !keyringAvailable() {
		return false
	}
	if err := storeSecret(oauth2SecretKey(id), secret); err != nil {
		return false
	}
	return true
}

// GetOAuth2Secret retrieves an OAuth2 client secret from the keychain, falling
// back to the legacy name-keyed item.
func GetOAuth2Secret(id, legacyName string) string {
	return lookupWithLegacy(oauth2SecretKey, id, legacyName)
}

// StoreOAuth2RefreshToken saves an OAuth2 refresh token to the keychain.
func StoreOAuth2RefreshToken(id, token string) bool {
	if id == "" || token == "" || !keyringAvailable() {
		return false
	}
	if err := storeSecret(oauth2RefreshKey(id), token); err != nil {
		return false
	}
	return true
}

// GetOAuth2RefreshToken retrieves an OAuth2 refresh token from the keychain,
// falling back to the legacy name-keyed item.
func GetOAuth2RefreshToken(id, legacyName string) string {
	return lookupWithLegacy(oauth2RefreshKey, id, legacyName)
}

// DeleteOAuth2Secrets removes an account's OAuth2 secrets from the keychain,
// both generations of the key.
func DeleteOAuth2Secrets(id, legacyName string) {
	if !keyringReadable() {
		return
	}
	for _, key := range []func(string) string{oauth2SecretKey, oauth2RefreshKey} {
		if id != "" {
			_ = clearSecret(key(id))
		}
		if legacyName != "" && legacyName != id {
			_ = clearSecret(key(legacyName))
		}
	}
}

// ── Bulk operations ────────────────────────────────────────────────────────────

// stripSecrets moves all secrets from cfg into the keychain and clears the
// in-memory fields so they won't be written to the TOML config file.
// Secrets that were already in the keychain (password field empty) are left as-is.
// Returns the number of secrets successfully stored. Failing to store a secret
// leaves its in-memory value intact so it still gets written to the TOML file.
func stripSecrets(cfg *Config) int {
	stored := 0
	for i := range cfg.Accounts {
		// A password that came from a password command stays with the
		// password manager that owns it: it is never copied into the
		// keychain or the config file.
		if cfg.Accounts[i].PasswordCommand != "" {
			cfg.Accounts[i].Password = ""
		}
		if cfg.Accounts[i].SMTPPasswordCommand != "" {
			cfg.Accounts[i].SMTPPassword = ""
		}
		if cfg.Accounts[i].Password != "" {
			if StoreAccountPassword(cfg.Accounts[i].ID, cfg.Accounts[i].Password) {
				cfg.Accounts[i].Password = ""
				stored++
			}
		}
		if cfg.Accounts[i].SMTPPassword != "" {
			if StoreSMTPPassword(cfg.Accounts[i].ID, cfg.Accounts[i].SMTPPassword) {
				cfg.Accounts[i].SMTPPassword = ""
				stored++
			}
		}
		// OAuth2 refresh_token — per-user secret, store in keychain for OAuth
		// accounts. A non-OAuth account's token (if any) is left untouched: it
		// is already inert (fillSecrets and Uses*OAuth2 gate on AuthMethod), and
		// wiping it here would destroy a token an auto-migration mis-classified.
		// Real cleanup happens on account delete (deleteAccountCmd).
		if cfg.Accounts[i].AuthMethod == AuthOAuth2 && cfg.Accounts[i].RefreshToken != "" &&
			StoreOAuth2RefreshToken(cfg.Accounts[i].ID, cfg.Accounts[i].RefreshToken) {
			cfg.Accounts[i].RefreshToken = ""
			stored++
		}
	}
	// Only a client the user configured: Save has already removed a bundled one.
	if o := &cfg.OAuth; o.GoogleClientID != "" && o.GoogleClientSecret != "" &&
		StoreOAuth2Secret(googleClientSecretID(o.GoogleClientID), o.GoogleClientSecret) {
		o.GoogleClientSecret = ""
		stored++
	}
	if cfg.AI.OpenAIKey != "" && StoreAIKey("openai", cfg.AI.OpenAIKey) {
		cfg.AI.OpenAIKey = ""
		stored++
	}
	if cfg.AI.ClaudeKey != "" && StoreAIKey("claude", cfg.AI.ClaudeKey) {
		cfg.AI.ClaudeKey = ""
		stored++
	}
	if cfg.AI.GeminiKey != "" && StoreAIKey("gemini", cfg.AI.GeminiKey) {
		cfg.AI.GeminiKey = ""
		stored++
	}
	if slot := CompatKeySlot(cfg.AI.CompatURL); cfg.AI.CompatKey != "" && slot != "" && StoreAIKey(slot, cfg.AI.CompatKey) {
		cfg.AI.CompatKey = ""
		stored++
	}
	return stored
}

// fillSecrets fills in any empty password/key fields in cfg by reading them
// from the system keychain through r. This is called after loading from TOML so
// that in-memory usage (IMAP/SMTP login, AI calls) has the real values.
func fillSecrets(cfg *Config, r *secretReader) {
	if o := &cfg.OAuth; o.GoogleClientID != "" && o.GoogleClientSecret == "" {
		o.GoogleClientSecret = r.read(oauth2SecretKey(googleClientSecretID(o.GoogleClientID)))
	}
	for i := range cfg.Accounts {
		if cfg.Accounts[i].Password == "" && cfg.Accounts[i].PasswordCommand == "" {
			if pw := r.accountPassword(cfg.Accounts[i].ID, cfg.Accounts[i].Name); pw != "" {
				cfg.Accounts[i].Password = pw
			}
		}
		if cfg.Accounts[i].SMTPPassword == "" && cfg.Accounts[i].SMTPPasswordCommand == "" {
			cfg.Accounts[i].SMTPPassword = r.smtpPassword(cfg.Accounts[i].ID)
		}
		// OAuth secrets are restored only for accounts that explicitly opted in
		// (AuthMethod == "oauth2"). This is set by the account form or by
		// migrateAuthMethod at load — never inferred from a keychain entry
		// alone, so an orphaned oauth2_refresh:<name> item stays inert.
		if cfg.Accounts[i].AuthMethod == AuthOAuth2 {
			if cfg.Accounts[i].RefreshToken == "" {
				if t := r.refreshToken(cfg.Accounts[i].ID, cfg.Accounts[i].Name); t != "" {
					cfg.Accounts[i].RefreshToken = t
				}
			}
			if cfg.Accounts[i].Provider == "Outlook" {
				// Microsoft is a public client: client ID only, no secret.
				if cfg.Accounts[i].ClientID == "" {
					cfg.Accounts[i].ClientID = cfg.OAuth.MSClientID
				}
			} else {
				if cfg.Accounts[i].ClientID == "" {
					cfg.Accounts[i].ClientID = cfg.OAuth.GoogleClientID
				}
				if cfg.Accounts[i].ClientSecret == "" {
					cfg.Accounts[i].ClientSecret = cfg.OAuth.GoogleClientSecret
				}
			}
		}
	}
	if cfg.AI.OpenAIKey == "" {
		if k := r.aiKey("openai"); k != "" {
			cfg.AI.OpenAIKey = k
		}
	}
	if cfg.AI.ClaudeKey == "" {
		if k := r.aiKey("claude"); k != "" {
			cfg.AI.ClaudeKey = k
		}
	}
	if cfg.AI.GeminiKey == "" {
		if k := r.aiKey("gemini"); k != "" {
			cfg.AI.GeminiKey = k
		}
	}
	if slot := CompatKeySlot(cfg.AI.CompatURL); cfg.AI.CompatKey == "" && slot != "" {
		cfg.AI.CompatKey = r.aiKey(slot)
	}
}

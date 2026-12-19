package config

import (
	"encoding/base64"
	"errors"
	"os"
	"path/filepath"
	"reflect"
	"runtime"
	"strings"
	"testing"
	"time"
)

// fillSecrets / stripSecrets shell out to secret-tool; without it every keychain
// lookup returns "" and every store fails. These tests exercise the parts that
// don't depend on a live keychain: the AuthMethod gating.

func TestFillSecretsSkipsClientCredsForPasswordAccount(t *testing.T) {
	cfg := &Config{
		OAuth:    OAuthConfig{GoogleClientID: "app-id", GoogleClientSecret: "app-secret", MSClientID: "ms-id"},
		Accounts: []AccountConfig{{Name: "Gmail", Provider: "Gmail", AuthMethod: AuthPassword}},
	}
	fillSecrets(cfg, newSecretPass(keyringOpTimeout))
	a := cfg.Accounts[0]
	if a.ClientID != "" || a.ClientSecret != "" {
		t.Fatalf("app-password account got OAuth client creds filled: id=%q secret=%q", a.ClientID, a.ClientSecret)
	}
}

func TestFillSecretsFillsClientCredsForOAuthAccount(t *testing.T) {
	gmail := &Config{
		OAuth:    OAuthConfig{GoogleClientID: "app-id", GoogleClientSecret: "app-secret"},
		Accounts: []AccountConfig{{Name: "Gmail", Provider: "Gmail", AuthMethod: AuthOAuth2}},
	}
	fillSecrets(gmail, newSecretPass(keyringOpTimeout))
	if a := gmail.Accounts[0]; a.ClientID != "app-id" || a.ClientSecret != "app-secret" {
		t.Fatalf("oauth2 Gmail account: id=%q secret=%q, want app-id/app-secret", a.ClientID, a.ClientSecret)
	}

	outlook := &Config{
		OAuth:    OAuthConfig{MSClientID: "ms-id"},
		Accounts: []AccountConfig{{Name: "Work", Provider: "Outlook", AuthMethod: AuthOAuth2}},
	}
	fillSecrets(outlook, newSecretPass(keyringOpTimeout))
	if a := outlook.Accounts[0]; a.ClientID != "ms-id" || a.ClientSecret != "" {
		t.Fatalf("oauth2 Outlook account: id=%q secret=%q, want ms-id and no secret", a.ClientID, a.ClientSecret)
	}
}

func TestStripSecretsLeavesTokenOnPasswordAccountUntouched(t *testing.T) {
	// A token on a "password" account is inert (fillSecrets / Uses*OAuth2 gate on
	// AuthMethod). stripSecrets must not wipe it — a wrong auto-migration would
	// otherwise be unrecoverable.
	cfg := &Config{Accounts: []AccountConfig{
		{Name: "Gmail", Provider: "Gmail", AuthMethod: AuthPassword, RefreshToken: "keep-me"},
	}}
	stripSecrets(cfg)
	if got := cfg.Accounts[0].RefreshToken; got != "keep-me" {
		t.Fatalf("stripSecrets wiped a token off an app-password account: %q", got)
	}
}

// fakeSecretTool installs a secret-tool that keeps items in files and logs every
// invocation's arguments, so a test can see exactly what reached the backend.
func fakeSecretTool(t *testing.T) (argLog string) {
	t.Helper()
	dir := t.TempDir()
	store := filepath.Join(dir, "items")
	if err := os.MkdirAll(store, 0o700); err != nil {
		t.Fatal(err)
	}
	argLog = filepath.Join(dir, "args.log")
	script := `#!/bin/sh
cmd=$1
for a; do key=$a; done
printf '%s\n' "$*" >> ` + argLog + `
case "$cmd" in
  store) cat > "` + store + `/$key" ;;
  lookup) [ -f "` + store + `/$key" ] && cat "` + store + `/$key" || exit 1 ;;
  clear) rm -f "` + store + `/$key" ;;
  *) exit 2 ;;
esac
`
	if err := os.WriteFile(filepath.Join(dir, "secret-tool"), []byte(script), 0o755); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", dir+string(os.PathListSeparator)+os.Getenv("PATH"))
	t.Setenv("TIDEMAIL_DISABLE_KEYRING", "")
	resetKeyringProbe(t)
	// Never ask the developer's own keyring; the fake is not on the session bus.
	fakeKeyringItems(t, nil, errors.New("no session bus"))
	return argLog
}

// fakeKeyringItems sets what the search for saved items answers.
func fakeKeyringItems(t *testing.T, keys []string, err error) {
	t.Helper()
	old := savedKeyringItems
	keyringSearchFailed.Store(false)
	savedKeyringItems = func() ([]string, error) { return keys, err }
	t.Cleanup(func() {
		savedKeyringItems = old
		keyringSearchFailed.Store(false)
	})
}

// resetKeyringProbe clears the remembered keyringUsable probe so a test gets a
// fresh one instead of a previous test's outcome, and clears it again afterward.
func resetKeyringProbe(t *testing.T) {
	t.Helper()
	reset := func() {
		keyringProbe.mu.Lock()
		defer keyringProbe.mu.Unlock()
		keyringProbe.done, keyringProbe.usable, keyringProbe.reason = false, false, ""
	}
	reset()
	t.Cleanup(reset)
}

// A password entered anywhere (typed or via the graphical dialog) is saved
// through StoreAccountPassword. It must reach secret-tool on stdin, never in the
// command line, and read back unchanged.
//
// This exercises the public API, which now dispatches on runtime.GOOS, so it
// only applies on Linux: on a real Mac, StoreAccountPassword would reach the
// actual `security` binary instead of the fake secret-tool below, writing to
// the developer's real login keychain. TestDarwinStoreLookupRoundTrip covers
// the equivalent round trip for darwin via the injectable goos parameter,
// safely on any host.
func TestStoreAccountPasswordKeepsTheSecretOutOfArguments(t *testing.T) {
	if runtime.GOOS != "linux" {
		t.Skip("exercises the Linux secret-tool backend through the public API")
	}
	argLog := fakeSecretTool(t)
	const secret = "pa55 w0rd/with spaces"
	if !StoreAccountPassword("acct-1", secret) {
		t.Fatal("StoreAccountPassword failed against the fake backend")
	}
	if got := GetAccountPassword("acct-1", ""); got != secret {
		t.Errorf("round trip = %q, want %q", got, secret)
	}
	logged, err := os.ReadFile(argLog)
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(logged), "pa55") {
		t.Errorf("the secret appeared in secret-tool arguments:\n%s", logged)
	}
	if !strings.Contains(string(logged), "store --label=tidemail application tidemail key") {
		t.Errorf("expected a libsecret store call, got:\n%s", logged)
	}
	if StoreAccountPassword("acct-2", "") {
		t.Error("an empty password (a canceled dialog) must not be stored")
	}
}

// TestBackendForArgv pins the exact argv (and store stdin) each platform's
// backend builds, so an accidental argument-order change is caught immediately.
func TestBackendForArgv(t *testing.T) {
	const key, value = "account:abc", "pa55"
	tests := []struct {
		goos       string
		wantOK     bool
		wantTool   string
		wantStore  []string
		wantStdin  string
		wantLookup []string
		wantClear  []string
	}{
		{
			goos: "linux", wantOK: true, wantTool: "secret-tool",
			wantStore:  []string{"store", "--label=tidemail", "application", "tidemail", "key", key},
			wantStdin:  value + "\n",
			wantLookup: []string{"lookup", "application", "tidemail", "key", key},
			wantClear:  []string{"clear", "application", "tidemail", "key", key},
		},
		{
			goos: "darwin", wantOK: true, wantTool: "security",
			wantStore:  []string{"-i"},
			wantStdin:  `add-generic-password -U -a "account:abc" -s "tidemail" -w "tidemail-base64:cGE1NQ=="` + "\n",
			wantLookup: []string{"find-generic-password", "-a", key, "-s", "tidemail", "-w"},
			wantClear:  []string{"delete-generic-password", "-a", key, "-s", "tidemail"},
		},
		{goos: "windows", wantOK: false},
	}
	for _, tt := range tests {
		t.Run(tt.goos, func(t *testing.T) {
			b, ok := backendFor(tt.goos)
			if ok != tt.wantOK {
				t.Fatalf("backendFor(%q) ok = %v, want %v", tt.goos, ok, tt.wantOK)
			}
			if !ok {
				return
			}
			if b.tool != tt.wantTool {
				t.Errorf("tool = %q, want %q", b.tool, tt.wantTool)
			}
			args, stdin, err := b.store(key, value)
			if err != nil {
				t.Fatalf("store: %v", err)
			}
			if !reflect.DeepEqual(args, tt.wantStore) {
				t.Errorf("store args = %v, want %v", args, tt.wantStore)
			}
			if stdin != tt.wantStdin {
				t.Errorf("store stdin = %q, want %q", stdin, tt.wantStdin)
			}
			if got := b.lookupArgs(key); !reflect.DeepEqual(got, tt.wantLookup) {
				t.Errorf("lookupArgs = %v, want %v", got, tt.wantLookup)
			}
			if got := b.clearArgs(key); !reflect.DeepEqual(got, tt.wantClear) {
				t.Errorf("clearArgs = %v, want %v", got, tt.wantClear)
			}
		})
	}
}

// fakeSecurity installs a fake `security` binary on PATH that mimics macOS's
// add-generic-password/find-generic-password/delete-generic-password well
// enough to exercise the darwin backend: items are kept in files under store,
// every invocation's arguments are logged, `-i` reads one command line from
// stdin, and a lookup or delete miss exits 44 (errSecItemNotFound), matching
// the real tool's exit code rather than just "any nonzero".
func fakeSecurity(t *testing.T) (argLog, store string) {
	t.Helper()
	dir := t.TempDir()
	store = filepath.Join(dir, "items")
	if err := os.MkdirAll(store, 0o700); err != nil {
		t.Fatal(err)
	}
	argLog = filepath.Join(dir, "args.log")
	// Argument positions are fixed because this double only needs to handle
	// the exact shapes keyring.go's darwin backend builds (the -i line's
	// double-quoted words are split by the shell, as security splits them):
	//   -i, then on stdin:
	//   add-generic-password -U -a "<key>" -s "<service>" -w "<value>"  ($3=key $7=value)
	//   find-generic-password -a <key> -s <service> -w                 ($2=key)
	//   delete-generic-password -a <key> -s <service>                  ($2=key)
	script := `#!/bin/sh
printf '%s\n' "$*" >> ` + argLog + `
if [ "$1" = -i ]; then
  IFS= read -r line
  eval "set -- $line"
fi
cmd=$1
shift
case "$cmd" in
  add-generic-password)
    printf '%s' "$7" > "` + store + `/$3"
    ;;
  find-generic-password)
    [ -f "` + store + `/$2" ] && cat "` + store + `/$2" || exit 44
    ;;
  delete-generic-password)
    [ -f "` + store + `/$2" ] && rm -f "` + store + `/$2" || exit 44
    ;;
  *) exit 2 ;;
esac
`
	if err := os.WriteFile(filepath.Join(dir, "security"), []byte(script), 0o755); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", dir+string(os.PathListSeparator)+os.Getenv("PATH"))
	t.Setenv("TIDEMAIL_DISABLE_KEYRING", "")
	resetKeyringProbe(t)
	return argLog, store
}

// The darwin backend is reached through an injectable goos parameter, not
// runtime.GOOS, so these round trips run on any CI runner (including the
// Linux one this repo actually uses) while still exercising the macOS-only
// code path end to end against the fake security binary above.

func TestDarwinStoreLookupRoundTrip(t *testing.T) {
	fakeSecurity(t)
	const key, secret = "account:acct-1", "pa55 w0rd/with spaces"
	if err := storeSecretFor("darwin", key, secret); err != nil {
		t.Fatalf("storeSecretFor(darwin) failed: %v", err)
	}
	if got := lookupSecretFor("darwin", key); got != secret {
		t.Errorf("lookupSecretFor(darwin) = %q, want %q", got, secret)
	}
}

// A secret must never reach security's argv, which any process can read
// (ps), and must read back exactly: quotes and backslashes have to survive the
// -i command line, and a tab or non-ASCII text has to survive
// find-generic-password -w, which prints such a value as bare hex. So the
// keychain only ever holds the printable encoded form.
func TestDarwinStoreKeepsTheSecretOutOfArguments(t *testing.T) {
	argLog, store := fakeSecurity(t)
	const key, secret = "account:acct-1", "pa55 \"w0rd\" \\ päss✓\ttab"
	if err := storeSecretFor("darwin", key, secret); err != nil {
		t.Fatalf("storeSecretFor(darwin) failed: %v", err)
	}
	if got := lookupSecretFor("darwin", key); got != secret {
		t.Errorf("round trip = %q, want %q", got, secret)
	}
	logged, err := os.ReadFile(argLog)
	if err != nil {
		t.Fatal(err)
	}
	for _, leak := range []string{"pa55", base64.StdEncoding.EncodeToString([]byte(secret))} {
		if strings.Contains(string(logged), leak) {
			t.Errorf("the secret appeared in security arguments:\n%s", logged)
		}
	}
	stored, err := os.ReadFile(filepath.Join(store, key))
	if err != nil {
		t.Fatal(err)
	}
	if !strings.HasPrefix(string(stored), securityValuePrefix) {
		t.Errorf("the keychain holds %q, want the %q-prefixed encoding", stored, securityValuePrefix)
	}
}

// `security -i` parses its own command line, so a line it splits or misreads
// can store something other than the value. A store that doesn't read back
// must fail, or stripSecrets drops the config file's copy of a secret the
// keychain never got.
func TestDarwinStoreFailsWhenTheValueDoesNotReadBack(t *testing.T) {
	dir := t.TempDir()
	// Succeeds at everything and stores nothing.
	if err := os.WriteFile(filepath.Join(dir, "security"), []byte("#!/bin/sh\ncat >/dev/null\nexit 0\n"), 0o755); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", dir+string(os.PathListSeparator)+os.Getenv("PATH"))
	if err := storeSecretFor("darwin", "account:acct-1", "pa55"); err == nil {
		t.Fatal("storeSecretFor(darwin) reported success for a value that never reached the keychain")
	}
}

// Items an earlier build stored raw (the value as add-generic-password's
// argument) still read back unchanged.
func TestDarwinLookupReadsAValueStoredRaw(t *testing.T) {
	_, store := fakeSecurity(t)
	if err := os.WriteFile(filepath.Join(store, "account:acct-1"), []byte("pa55 w0rd"), 0o600); err != nil {
		t.Fatal(err)
	}
	if got := lookupSecretFor("darwin", "account:acct-1"); got != "pa55 w0rd" {
		t.Errorf("lookup of a raw item = %q, want %q", got, "pa55 w0rd")
	}
}

// A secret that itself starts with the encoding prefix is encoded whole like
// any other, so lookup strips only the prefix store added and returns the
// secret unchanged, whether or not what follows its own prefix is valid base64.
func TestDarwinStoreLookupRoundTripsASecretWithTheEncodingPrefix(t *testing.T) {
	fakeSecurity(t)
	for _, secret := range []string{
		securityValuePrefix + "cGE1NQ==",
		securityValuePrefix + "not base64!",
		securityValuePrefix,
	} {
		if err := storeSecretFor("darwin", "account:acct-1", secret); err != nil {
			t.Fatalf("storeSecretFor(darwin, %q) failed: %v", secret, err)
		}
		if got := lookupSecretFor("darwin", "account:acct-1"); got != secret {
			t.Errorf("round trip = %q, want %q", got, secret)
		}
	}
}

// `security -i` splits a command line over securityLineMax bytes and stores
// its first part truncated. An OAuth refresh token far past Microsoft's
// guidance (plan for at least 1000 characters) still fits; one that can't is
// refused before security runs.
func TestDarwinStoreLength(t *testing.T) {
	argLog, _ := fakeSecurity(t)
	key := oauth2RefreshKey(strings.Repeat("a", 32))
	if err := storeSecretFor("darwin", key, strings.Repeat("x", 2900)); err != nil {
		t.Fatalf("a 2900-byte secret was refused: %v", err)
	}
	before, err := os.ReadFile(argLog)
	if err != nil {
		t.Fatal(err)
	}
	if err := storeSecretFor("darwin", key, strings.Repeat("x", 3000)); err == nil {
		t.Fatal("a 3000-byte secret was accepted past security's line limit")
	}
	if after, _ := os.ReadFile(argLog); string(after) != string(before) {
		t.Error("security ran for a secret too long to store")
	}
}

// securityQuote follows the quoting `security -i` was measured to parse:
// double quotes, with backslash escapes. Shell-style single-quote escaping
// reaches the keychain mangled.
func TestSecurityQuote(t *testing.T) {
	for in, want := range map[string]string{
		"account:abc": `"account:abc"`,
		"it's":        `"it's"`,
		`a "b" \c`:    `"a \"b\" \\c"`,
	} {
		if got, err := securityQuote(in); err != nil || got != want {
			t.Errorf("securityQuote(%q) = %q, %v; want %q", in, got, err, want)
		}
	}
	if _, err := securityQuote("a\nb"); err == nil {
		t.Error("a newline would end the -i command line; securityQuote must refuse it")
	}
}

func TestDarwinLookupMissReturnsEmptyNotError(t *testing.T) {
	fakeSecurity(t)
	if got := lookupSecretFor("darwin", "account:never-stored"); got != "" {
		t.Errorf("lookup of a never-stored key = %q, want empty (first run must not be an error)", got)
	}
}

func TestDarwinClearOnMissingItemDoesNotPanic(t *testing.T) {
	fakeSecurity(t)
	if err := clearSecretFor("darwin", "account:never-stored"); err == nil {
		t.Error("expected an error clearing a nonexistent item")
	}
}

func TestDarwinKeyringUsableProbe(t *testing.T) {
	fakeSecurity(t)
	if !keyringUsableFor("darwin") {
		t.Fatalf("keyringUsableFor(darwin) = false, reason: %s", keyringProbe.reason)
	}
}

func TestDarwinKeyringUsableProbeReportsLockedKeychain(t *testing.T) {
	dir := t.TempDir()
	// A `security` that always fails simulates a locked/unreachable keychain.
	if err := os.WriteFile(filepath.Join(dir, "security"), []byte("#!/bin/sh\nexit 1\n"), 0o755); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", dir+string(os.PathListSeparator)+os.Getenv("PATH"))
	t.Setenv("TIDEMAIL_DISABLE_KEYRING", "")
	resetKeyringProbe(t)

	if keyringUsableFor("darwin") {
		t.Fatal("keyringUsableFor(darwin) = true against a failing security binary")
	}
	if keyringProbe.reason == "" {
		t.Error("expected a non-empty probe failure reason")
	}
}

// Issue #188: an OpenAI-compatible server's key is kept per address, so
// pointing the provider at another server never sends it there.
func TestCompatibleKeyIsScopedToItsAddress(t *testing.T) {
	if runtime.GOOS != "linux" {
		t.Skip("uses the fake secret-tool")
	}
	resetKeyringProbe(t)
	fakeSecretTool(t)
	cfg := &Config{AI: AIConfig{CompatURL: "https://openrouter.ai/api/v1/", CompatKey: "sk-or-secret"}}
	if stripSecrets(cfg) != 1 || cfg.AI.CompatKey != "" {
		t.Fatalf("the key should move to the keychain: %+v", cfg.AI)
	}
	same := &Config{AI: AIConfig{CompatURL: "https://OpenRouter.ai/api/v1"}}
	fillSecrets(same, newSecretPass(keyringOpTimeout))
	if same.AI.CompatKey != "sk-or-secret" {
		t.Fatalf("same address should find its key, got %q", same.AI.CompatKey)
	}
	other := &Config{AI: AIConfig{CompatURL: "https://proxy.example.com/v1"}}
	fillSecrets(other, newSecretPass(keyringOpTimeout))
	if other.AI.CompatKey != "" {
		t.Fatalf("another address must not get OpenRouter's key, got %q", other.AI.CompatKey)
	}
	if got := RedactSecrets("key=sk-or-secret", *same); strings.Contains(got, "sk-or-secret") {
		t.Fatalf("the key must be redacted from logs: %q", got)
	}
}

// Issue #262: the usability probe stores an item, so a locked GNOME Keyring asked
// for its password at every start even when TideMail had nothing saved in it.
func TestEmptyKeyringIsNotProbed(t *testing.T) {
	if runtime.GOOS != "linux" {
		t.Skip("uses the fake secret-tool")
	}
	argLog := fakeSecretTool(t)
	fakeKeyringItems(t, nil, nil)
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())

	cfg := DefaultConfig()
	cfg.Accounts = []AccountConfig{{ID: "a1", Name: "Work", User: "me@example.com", PasswordCommand: "echo x"}}
	if err := Save(cfg); err != nil {
		t.Fatal(err)
	}
	if _, err := Load(); err != nil {
		t.Fatal(err)
	}
	DeleteAccountPassword("a1", "Work")
	DeleteSMTPPassword("a1")
	DeleteOAuth2Secrets("a1", "Work")
	if err := DeletePluginSecret("p", "k"); err != nil {
		t.Fatalf("deleting a secret that isn't there: %v", err)
	}
	if StoreAccountPassword("a1", "") {
		t.Fatal("stored an empty password")
	}
	if usable, reason := KeyringStatus(); !usable || reason != "" {
		t.Fatalf("status = %v %q; an empty keyring hides nothing", usable, reason)
	}
	if calls, _ := os.ReadFile(argLog); len(calls) != 0 {
		t.Fatalf("the keyring was used with nothing saved in it:\n%s", calls)
	}

	// Saving a password does use it, and the password is found from then on.
	if !StoreAccountPassword("a1", "hunter2hunter2") {
		t.Fatal("could not save a password")
	}
	fakeKeyringItems(t, []string{accountPasswordKey("a1")}, nil)
	if got := GetAccountPassword("a1", ""); got != "hunter2hunter2" {
		t.Fatalf("saved password = %q", got)
	}
}

// A keyring that can't say what it holds is read as before.
func TestUnknownKeyringIsStillRead(t *testing.T) {
	if runtime.GOOS != "linux" {
		t.Skip("uses the fake secret-tool")
	}
	fakeSecretTool(t)
	searches := 0
	savedKeyringItems = func() ([]string, error) { searches++; return nil, errors.New("timed out") }
	defer func() {
		if searches != 1 {
			t.Errorf("asked an unresponsive keyring %d times, want once", searches)
		}
	}()
	if !StoreAccountPassword("a1", "hunter2hunter2") {
		t.Fatal("could not save a password")
	}
	GetSMTPPassword("a1")
	if got := GetAccountPassword("a1", ""); got != "hunter2hunter2" {
		t.Fatalf("saved password = %q", got)
	}
}

// Issue #262: typing the keyring password took longer than the startup check
// allows, so the new mail password went to config.toml without a word.
func TestSavingWaitsForTheKeyringToBeUnlocked(t *testing.T) {
	if runtime.GOOS != "linux" {
		t.Skip("uses the fake secret-tool")
	}
	t.Setenv("DISPLAY", ":0")
	oldOp, oldUnlock := keyringOpTimeout, keyringUnlockTimeout
	t.Cleanup(func() { keyringOpTimeout, keyringUnlockTimeout = oldOp, oldUnlock })
	keyringOpTimeout, keyringUnlockTimeout = 300*time.Millisecond, 20*time.Second

	argLog := fakeSecretTool(t)
	dir := filepath.Dir(argLog)
	unlocked := filepath.Join(dir, "unlocked")
	// Like the real tool, store blocks on the prompt until the keyring is unlocked.
	if err := os.Rename(filepath.Join(dir, "secret-tool"), filepath.Join(dir, "real-tool")); err != nil {
		t.Fatal(err)
	}
	script := "#!/bin/sh\nif [ \"$1\" = store ]; then while [ ! -e '" + unlocked + "' ]; do sleep 0.02; done; fi\nexec '" + filepath.Join(dir, "real-tool") + "' \"$@\"\n"
	if err := os.WriteFile(filepath.Join(dir, "secret-tool"), []byte(script), 0o755); err != nil {
		t.Fatal(err)
	}

	// The short check gives up, and says so.
	if StoreAccountPassword("a1", "hunter2hunter2") || !KeyringRefused() {
		t.Fatal("a locked keyring took a password")
	}

	done := make(chan bool, 1)
	go func() { done <- UnlockKeyring() }()
	for !KeyringWaiting() {
		time.Sleep(time.Millisecond)
	}
	// Others must not hang while the user types.
	start := time.Now()
	keyringUsable()
	if d := time.Since(start); d > 250*time.Millisecond {
		t.Fatalf("a check during the wait blocked for %s", d)
	}
	time.Sleep(3 * keyringOpTimeout)
	if err := os.WriteFile(unlocked, nil, 0o600); err != nil {
		t.Fatal(err)
	}
	if !<-done || KeyringRefused() || KeyringWaiting() {
		t.Fatal("the unlocked keyring was not used")
	}
	if !StoreAccountPassword("a1", "hunter2hunter2") {
		t.Fatal("could not save after the unlock")
	}
	if got := GetAccountPassword("a1", ""); got != "hunter2hunter2" {
		t.Fatalf("saved password = %q", got)
	}
}

// savedPasswordConfig writes a config whose accounts keep their passwords in the
// fake keychain, and leaves the keychain unchecked and its call log empty.
func savedPasswordConfig(t *testing.T, argLog string, ids ...string) {
	t.Helper()
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	cfg := DefaultConfig()
	for _, id := range ids {
		cfg.Accounts = append(cfg.Accounts, AccountConfig{ID: id, Name: "Mail " + id, User: id + "@example.com"})
		if err := storeSecret(accountPasswordKey(id), "password-of-"+id); err != nil {
			t.Fatal(err)
		}
	}
	if err := Save(cfg); err != nil {
		t.Fatal(err)
	}
	resetKeyringProbe(t)
	if err := os.Truncate(argLog, 0); err != nil {
		t.Fatal(err)
	}
}

// Issue #266: KeePassXC asks the user to allow every keychain call. Starting with
// one saved password made five: three for a test item, and the password twice.
func TestLoadReadsASavedPasswordOnceAndStoresNoTestItem(t *testing.T) {
	if runtime.GOOS != "linux" {
		t.Skip("uses the fake secret-tool")
	}
	argLog := fakeSecretTool(t)
	savedPasswordConfig(t, argLog, "a1")

	cfg, err := Load()
	if err != nil {
		t.Fatal(err)
	}
	if got := cfg.Accounts[0].Password; got != "password-of-a1" {
		t.Fatalf("loaded password = %q", got)
	}
	if usable, reason := KeyringStatus(); !usable {
		t.Fatalf("a keychain that returned the password is unusable: %s", reason)
	}
	calls, _ := os.ReadFile(argLog)
	reads := 0
	for _, line := range strings.Split(string(calls), "\n") {
		if strings.Contains(line, "selftest") {
			t.Fatalf("stored a test item although the password read back:\n%s", calls)
		}
		if line == "lookup application tidemail key account:a1" {
			reads++
		}
	}
	if reads != 1 {
		t.Fatalf("read the password %d times, want once:\n%s", reads, calls)
	}
}

// Issue #266: startup gave a keychain prompt three seconds, the same as a
// command with nobody watching, so saved passwords were lost to a slow answer.
func TestStartupWaitsForTheKeyringPrompt(t *testing.T) {
	if runtime.GOOS != "linux" {
		t.Skip("uses the fake secret-tool")
	}
	t.Setenv("DISPLAY", ":0")
	oldOp, oldUnlock := keyringOpTimeout, keyringUnlockTimeout
	t.Cleanup(func() { keyringOpTimeout, keyringUnlockTimeout = oldOp, oldUnlock })
	keyringOpTimeout, keyringUnlockTimeout = 300*time.Millisecond, 20*time.Second

	argLog := fakeSecretTool(t)
	savedPasswordConfig(t, argLog, "a1", "a2")
	dir := filepath.Dir(argLog)
	answered := filepath.Join(dir, "answered")
	// Like the real tool, lookup blocks until the user answers the prompt.
	if err := os.Rename(filepath.Join(dir, "secret-tool"), filepath.Join(dir, "real-tool")); err != nil {
		t.Fatal(err)
	}
	script := "#!/bin/sh\nif [ \"$1\" = lookup ]; then while [ ! -e '" + answered + "' ]; do sleep 0.02; done; fi\nexec '" + filepath.Join(dir, "real-tool") + "' \"$@\"\n"
	if err := os.WriteFile(filepath.Join(dir, "secret-tool"), []byte(script), 0o755); err != nil {
		t.Fatal(err)
	}

	// A plain load gives up after the first unanswered read, and does not go on
	// to wait for every other secret or for a test item.
	start := time.Now()
	cfg, err := Load()
	if err != nil {
		t.Fatal(err)
	}
	if d := time.Since(start); d > 4*keyringOpTimeout {
		t.Fatalf("an unanswered keychain held the load for %s", d)
	}
	if cfg.Accounts[0].Password != "" || cfg.Accounts[1].Password != "" {
		t.Fatal("read a password from a keychain that never answered")
	}
	if usable, reason := KeyringStatus(); usable || reason != keyringSilentReason {
		t.Fatalf("status = %v %q, want the unanswered keychain reported", usable, reason)
	}
	if calls, _ := os.ReadFile(argLog); strings.Contains(string(calls), "store") {
		t.Fatalf("stored a test item in a keychain that never answered:\n%s", calls)
	}

	// The app waits for the answer, and says that it is waiting.
	resetKeyringProbe(t)
	noticed := make(chan struct{})
	go func() {
		<-noticed
		_ = os.WriteFile(answered, nil, 0o600)
	}()
	start = time.Now()
	cfg, err = LoadInteractive(func() { close(noticed) })
	if err != nil {
		t.Fatal(err)
	}
	if d := time.Since(start); d <= keyringOpTimeout {
		t.Fatalf("the load returned after %s, before the prompt was answered", d)
	}
	if cfg.Accounts[0].Password != "password-of-a1" || cfg.Accounts[1].Password != "password-of-a2" {
		t.Fatalf("passwords after the prompt was answered: %q, %q", cfg.Accounts[0].Password, cfg.Accounts[1].Password)
	}
}

// With no screen to show a prompt on, saving must not hang for a minute.
func TestNoLongKeyringWaitWithoutADisplay(t *testing.T) {
	t.Setenv("DISPLAY", "")
	t.Setenv("WAYLAND_DISPLAY", "")
	if canPromptForKeyring("linux") {
		t.Fatal("waits for a prompt nobody can see")
	}
	t.Setenv("WAYLAND_DISPLAY", "wayland-1")
	if !canPromptForKeyring("linux") {
		t.Fatal("does not wait for a prompt on Wayland")
	}
}

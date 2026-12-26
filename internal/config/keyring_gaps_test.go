package config

import (
	"os"
	"runtime"
	"strings"
	"testing"
)

func TestKeyringDisabledValues(t *testing.T) {
	cases := map[string]bool{
		"":       false,
		"0":      false,
		"false":  false,
		"FALSE":  false,
		" true ": true,
		"1":      true,
		"yes":    true,
	}
	for value, want := range cases {
		t.Run(value, func(t *testing.T) {
			t.Setenv("TIDEMAIL_DISABLE_KEYRING", value)
			if got := keyringDisabled(); got != want {
				t.Fatalf("keyringDisabled(%q) = %v, want %v", value, got, want)
			}
		})
	}
}

func TestSecurityQuoteRejectsLeadingControl(t *testing.T) {
	if _, err := securityQuote("\tname"); err == nil {
		t.Fatal("a leading control character must be rejected")
	}
}

func TestUnlockKeyringGuards(t *testing.T) {
	if runtime.GOOS != "linux" {
		t.Skip("uses the fake secret-tool")
	}
	fakeSecretTool(t)
	t.Setenv("DISPLAY", "")
	t.Setenv("WAYLAND_DISPLAY", "")
	t.Setenv("TIDEMAIL_DISABLE_KEYRING", "1")
	resetKeyringProbe(t)
	if unlockKeyringFor("linux") {
		t.Fatal("disabled keyring must not unlock")
	}
	t.Setenv("TIDEMAIL_DISABLE_KEYRING", "")
	t.Setenv("PATH", t.TempDir())
	resetKeyringProbe(t)
	if unlockKeyringFor("linux") || keyringProbe.done {
		t.Fatal("missing keyring tool must return before probing")
	}
}

func TestKeyringInUseRequiresEnabledAndInstalled(t *testing.T) {
	if runtime.GOOS != "linux" {
		t.Skip("uses the fake secret-tool")
	}
	fakeSecretTool(t)
	t.Setenv("TIDEMAIL_DISABLE_KEYRING", "1")
	if KeyringInUse() {
		t.Fatal("disabled keyring must not be in use")
	}
	t.Setenv("TIDEMAIL_DISABLE_KEYRING", "")
	if !KeyringInUse() {
		t.Fatal("enabled fake keyring must be in use")
	}
	t.Setenv("PATH", t.TempDir())
	if KeyringInUse() {
		t.Fatal("missing keyring tool must not be in use")
	}
}

func TestSMTPPasswordStoreGetDelete(t *testing.T) {
	if runtime.GOOS != "linux" {
		t.Skip("uses the fake secret-tool")
	}
	fakeSecretTool(t)
	if !StoreSMTPPassword("acct-1", "smtp-secret") {
		t.Fatal("StoreSMTPPassword failed")
	}
	if got := GetSMTPPassword("acct-1"); got != "smtp-secret" {
		t.Fatalf("GetSMTPPassword = %q", got)
	}
	DeleteSMTPPassword("acct-1")
	if got := GetSMTPPassword("acct-1"); got != "" {
		t.Fatalf("GetSMTPPassword after delete = %q", got)
	}
	if GetSMTPPassword("") != "" {
		t.Fatal("empty id returned a password")
	}
}

func TestStoreOAuth2RefreshTokenValidation(t *testing.T) {
	if runtime.GOOS != "linux" {
		t.Skip("uses the fake secret-tool")
	}
	fakeSecretTool(t)
	if StoreOAuth2RefreshToken("", "token") || StoreOAuth2RefreshToken("acct", "") {
		t.Fatal("empty id or token must be rejected")
	}
	if !StoreOAuth2RefreshToken("acct", "token") {
		t.Fatal("valid refresh token was rejected")
	}
	t.Setenv("TIDEMAIL_DISABLE_KEYRING", "1")
	if StoreOAuth2RefreshToken("acct", "token") {
		t.Fatal("disabled keyring accepted a refresh token")
	}
}

func TestStoreAIKeyValidationAndRoundTrip(t *testing.T) {
	if runtime.GOOS != "linux" {
		t.Skip("uses the fake secret-tool")
	}
	fakeSecretTool(t)
	if StoreAIKey("openai", "") {
		t.Fatal("empty key was stored")
	}
	if !StoreAIKey("openai", "sk-test") {
		t.Fatal("valid key was rejected")
	}
	if got := GetAIKey("openai"); got != "sk-test" {
		t.Fatalf("GetAIKey = %q", got)
	}
	t.Setenv("TIDEMAIL_DISABLE_KEYRING", "1")
	if StoreAIKey("openai", "sk-test") {
		t.Fatal("disabled keyring accepted a key")
	}
}

func TestPluginSecretLengthAndDisabledDelete(t *testing.T) {
	if runtime.GOOS != "linux" {
		t.Skip("uses the fake secret-tool")
	}
	fakeSecretTool(t)
	if err := StorePluginSecret("p", "k", "12345"); err == nil {
		t.Fatal("5-character secret was accepted")
	}
	if err := StorePluginSecret("p", "k", "123456"); err != nil {
		t.Fatalf("6-character secret was rejected: %v", err)
	}
	if got, ok := GetPluginSecret("p", "k"); !ok || got != "123456" {
		t.Fatalf("GetPluginSecret = %q, %v", got, ok)
	}
	if err := DeletePluginSecret("p", "k"); err != nil {
		t.Fatalf("DeletePluginSecret: %v", err)
	}
	fakeKeyringItems(t, nil, nil)
	t.Setenv("TIDEMAIL_DISABLE_KEYRING", "1")
	if err := DeletePluginSecret("p", "k"); err == nil {
		t.Fatal("disabled keyring with empty search must report unavailable")
	}
}

func TestStripAndFillAllSecrets(t *testing.T) {
	if runtime.GOOS != "linux" {
		t.Skip("uses the fake secret-tool")
	}
	fakeSecretTool(t)
	cfg := &Config{
		Accounts: []AccountConfig{{
			ID: "acct", Name: "Work", AuthMethod: AuthOAuth2,
			Password: "pw", SMTPPassword: "smtp", RefreshToken: "refresh",
		}},
		AI: AIConfig{
			OpenAIKey: "openai-key", ClaudeKey: "claude-key", GeminiKey: "gemini-key",
			CompatURL: "https://compat.example/v1", CompatKey: "compat-key",
		},
	}
	if stored := stripSecrets(cfg); stored != 7 {
		t.Fatalf("stripSecrets stored %d secrets, want 7", stored)
	}
	a := cfg.Accounts[0]
	if a.Password != "" || a.SMTPPassword != "" || a.RefreshToken != "" {
		t.Fatalf("account secrets not cleared: %+v", a)
	}
	if cfg.AI.OpenAIKey != "" || cfg.AI.ClaudeKey != "" || cfg.AI.GeminiKey != "" || cfg.AI.CompatKey != "" {
		t.Fatalf("AI secrets not cleared: %+v", cfg.AI)
	}
	filled := &Config{
		Accounts: []AccountConfig{{ID: "acct", Name: "Work", AuthMethod: AuthOAuth2}},
		AI:       AIConfig{CompatURL: "https://compat.example/v1"},
	}
	fillSecrets(filled, newSecretPass(keyringOpTimeout))
	if got := filled.Accounts[0]; got.Password != "pw" || got.SMTPPassword != "smtp" || got.RefreshToken != "refresh" {
		t.Fatalf("fillSecrets account = %+v", got)
	}
	if filled.AI.OpenAIKey != "openai-key" || filled.AI.ClaudeKey != "claude-key" || filled.AI.GeminiKey != "gemini-key" || filled.AI.CompatKey != "compat-key" {
		t.Fatalf("fillSecrets AI = %+v", filled.AI)
	}
	kept := &Config{
		Accounts: []AccountConfig{{
			ID: "acct", Name: "Work", AuthMethod: AuthOAuth2,
			Password: "typed", SMTPPassword: "typed-smtp", RefreshToken: "typed-refresh",
			PasswordCommand: "echo pw", SMTPPasswordCommand: "echo smtp",
		}},
		AI: AIConfig{OpenAIKey: "typed-openai", ClaudeKey: "typed-claude", GeminiKey: "typed-gemini", CompatURL: "https://compat.example/v1", CompatKey: "typed-compat"},
	}
	fillSecrets(kept, newSecretPass(keyringOpTimeout))
	if got := kept.Accounts[0]; got.Password != "typed" || got.SMTPPassword != "typed-smtp" || got.RefreshToken != "typed-refresh" {
		t.Fatalf("fillSecrets overwrote account secrets: %+v", got)
	}
	if kept.AI.OpenAIKey != "typed-openai" || kept.AI.ClaudeKey != "typed-claude" || kept.AI.GeminiKey != "typed-gemini" || kept.AI.CompatKey != "typed-compat" {
		t.Fatalf("fillSecrets overwrote AI secrets: %+v", kept.AI)
	}
}

func TestStripKeepsSecretsWhenKeyringUnavailable(t *testing.T) {
	if runtime.GOOS != "linux" {
		t.Skip("uses the fake secret-tool")
	}
	fakeSecretTool(t)
	t.Setenv("TIDEMAIL_DISABLE_KEYRING", "1")
	cfg := &Config{
		Accounts: []AccountConfig{{
			ID: "acct", Name: "Work", AuthMethod: AuthOAuth2,
			Password: "pw", SMTPPassword: "smtp", RefreshToken: "refresh",
		}},
		AI: AIConfig{
			OpenAIKey: "openai-key", ClaudeKey: "claude-key", GeminiKey: "gemini-key",
			CompatURL: "https://compat.example/v1", CompatKey: "compat-key",
		},
	}
	if stored := stripSecrets(cfg); stored != 0 {
		t.Fatalf("stripSecrets stored %d secrets with disabled keyring", stored)
	}
	if cfg.Accounts[0].Password != "pw" || cfg.Accounts[0].SMTPPassword != "smtp" || cfg.Accounts[0].RefreshToken != "refresh" {
		t.Fatalf("account secrets cleared: %+v", cfg.Accounts[0])
	}
	if cfg.AI.OpenAIKey != "openai-key" || cfg.AI.ClaudeKey != "claude-key" || cfg.AI.GeminiKey != "gemini-key" || cfg.AI.CompatKey != "compat-key" {
		t.Fatalf("AI secrets cleared: %+v", cfg.AI)
	}
}

func TestFillSecretsSkipsCommandAccountsAndInertTokens(t *testing.T) {
	if runtime.GOOS != "linux" {
		t.Skip("uses the fake secret-tool")
	}
	fakeSecretTool(t)
	cfg := &Config{
		Accounts: []AccountConfig{{
			ID: "acct", Name: "Work", AuthMethod: AuthOAuth2,
			Password: "pw", SMTPPassword: "smtp", RefreshToken: "refresh",
		}},
	}
	stripSecrets(cfg)
	cmd := &Config{Accounts: []AccountConfig{{
		ID: "acct", Name: "Work", AuthMethod: AuthOAuth2,
		PasswordCommand: "echo pw", SMTPPasswordCommand: "echo smtp", RefreshToken: "kept",
	}}}
	fillSecrets(cmd, newSecretPass(keyringOpTimeout))
	if got := cmd.Accounts[0]; got.Password != "" || got.SMTPPassword != "" || got.RefreshToken != "kept" {
		t.Fatalf("command/inert account filled = %+v", got)
	}
}

func TestStoreSMTPPasswordValidation(t *testing.T) {
	if runtime.GOOS != "linux" {
		t.Skip("uses the fake secret-tool")
	}
	fakeSecretTool(t)
	if StoreSMTPPassword("", "smtp-secret") {
		t.Fatal("empty id accepted")
	}
	if StoreSMTPPassword("acct", "") {
		t.Fatal("empty password accepted")
	}
	t.Setenv("TIDEMAIL_DISABLE_KEYRING", "1")
	if StoreSMTPPassword("acct", "smtp-secret") {
		t.Fatal("disabled keyring accepted a password")
	}
}

func TestStripSecretsKeepsNonOAuthTokenWithUsableKeyring(t *testing.T) {
	if runtime.GOOS != "linux" {
		t.Skip("uses the fake secret-tool")
	}
	fakeSecretTool(t)
	cfg := &Config{Accounts: []AccountConfig{{
		ID: "acct", Name: "Work", AuthMethod: AuthPassword, RefreshToken: "keep-me",
	}}}
	if stored := stripSecrets(cfg); stored != 0 {
		t.Fatalf("stripSecrets stored %d secrets", stored)
	}
	if got := cfg.Accounts[0].RefreshToken; got != "keep-me" {
		t.Fatalf("stripSecrets wiped non-OAuth token: %q", got)
	}
}

func TestCanPromptForKeyring(t *testing.T) {
	t.Setenv("SSH_CONNECTION", "")
	if !canPromptForKeyring("darwin") {
		t.Fatal("local darwin session should allow a prompt")
	}
	t.Setenv("SSH_CONNECTION", "client 1 server 22")
	if canPromptForKeyring("darwin") {
		t.Fatal("SSH darwin session should not allow a prompt")
	}
}

func TestHasSecretToSaveTruthTable(t *testing.T) {
	cases := []struct {
		name string
		a    AccountConfig
		want bool
	}{
		{"password", AccountConfig{Password: "x"}, true},
		{"password-from-command", AccountConfig{Password: "x", PasswordCommand: "echo x"}, false},
		{"smtp", AccountConfig{SMTPPassword: "x"}, true},
		{"smtp-from-command", AccountConfig{SMTPPassword: "x", SMTPPasswordCommand: "echo x"}, false},
		{"oauth2-refresh", AccountConfig{AuthMethod: AuthOAuth2, RefreshToken: "x"}, true},
		{"password-refresh", AccountConfig{AuthMethod: AuthPassword, RefreshToken: "x"}, false},
		{"empty", AccountConfig{}, false},
	}
	for _, tc := range cases {
		if got := tc.a.HasSecretToSave(); got != tc.want {
			t.Errorf("%s: HasSecretToSave = %v, want %v", tc.name, got, tc.want)
		}
	}
}

func TestLookupAndDeleteAccountPasswordLegacyFallback(t *testing.T) {
	if runtime.GOOS != "linux" {
		t.Skip("uses the fake secret-tool")
	}
	argLog := fakeSecretTool(t)
	if StoreAccountPassword("acct", "id-secret") != true {
		t.Fatal("could not store id secret")
	}
	if err := storeSecret(accountPasswordKey("Work"), "legacy-secret"); err != nil {
		t.Fatal(err)
	}
	if got := GetAccountPassword("acct", "Work"); got != "id-secret" {
		t.Fatalf("id lookup = %q", got)
	}
	if got := GetAccountPassword("missing", "Work"); got != "legacy-secret" {
		t.Fatalf("legacy lookup = %q", got)
	}
	if got := GetAccountPassword("", "Work"); got != "legacy-secret" {
		t.Fatalf("empty-id legacy lookup = %q", got)
	}
	if got := GetAccountPassword("missing", ""); got != "" {
		t.Fatalf("empty legacy lookup = %q", got)
	}
	DeleteAccountPassword("acct", "Work")
	if got := GetAccountPassword("acct", ""); got != "" {
		t.Fatalf("id secret survived delete: %q", got)
	}
	// The smoke account above may have been cleaned by the same prefix; verify legacy is gone too.
	if got := lookupSecret(accountPasswordKey("Work")); got != "" {
		t.Fatalf("legacy secret survived delete: %q", got)
	}
	// Legacy name equal to id must not be looked up twice.
	if err := storeSecret(accountPasswordKey("same"), "same-secret"); err != nil {
		t.Fatal(err)
	}
	if got := GetAccountPassword("same", "same"); got != "same-secret" {
		t.Fatalf("same id/name = %q", got)
	}
	before, err := os.ReadFile(argLog)
	if err != nil {
		t.Fatal(err)
	}
	if got := GetAccountPassword("missing-same", "missing-same"); got != "" {
		t.Fatalf("missing same id/name = %q", got)
	}
	after, err := os.ReadFile(argLog)
	if err != nil {
		t.Fatal(err)
	}
	calls := 0
	for _, line := range strings.Split(strings.TrimPrefix(string(after), string(before)), "\n") {
		if strings.HasPrefix(line, "lookup ") && strings.Contains(line, "account:missing-same") {
			calls++
		}
	}
	if calls != 1 {
		t.Fatalf("same id/name missing key was looked up %d times, want 1:\n%s", calls, string(after)[len(before):])
	}
}

func TestDeleteSameIDAndLegacyNameDoesNotDuplicateClears(t *testing.T) {
	if runtime.GOOS != "linux" {
		t.Skip("uses the fake secret-tool")
	}
	argLog := fakeSecretTool(t)
	if !StoreAccountPassword("same", "pw") {
		t.Fatal("could not store account password")
	}
	before, err := os.ReadFile(argLog)
	if err != nil {
		t.Fatal(err)
	}
	DeleteAccountPassword("same", "same")
	after, err := os.ReadFile(argLog)
	if err != nil {
		t.Fatal(err)
	}
	clears := 0
	for _, line := range strings.Split(strings.TrimPrefix(string(after), string(before)), "\n") {
		if strings.HasPrefix(line, "clear ") && strings.Contains(line, "account:same") {
			clears++
		}
	}
	if clears != 1 {
		t.Fatalf("DeleteAccountPassword cleared same key %d times, want 1:\n%s", clears, string(after)[len(before):])
	}
	before, err = os.ReadFile(argLog)
	if err != nil {
		t.Fatal(err)
	}
	DeleteOAuth2Secrets("same", "same")
	after, err = os.ReadFile(argLog)
	if err != nil {
		t.Fatal(err)
	}
	clears = 0
	for _, line := range strings.Split(strings.TrimPrefix(string(after), string(before)), "\n") {
		if strings.HasPrefix(line, "clear ") && strings.Contains(line, "oauth2") {
			clears++
		}
	}
	if clears != 2 {
		t.Fatalf("DeleteOAuth2Secrets cleared same id/name %d times, want 2:\n%s", clears, string(after)[len(before):])
	}
}

func TestStoreOAuth2SecretValidation(t *testing.T) {
	if runtime.GOOS != "linux" {
		t.Skip("uses the fake secret-tool")
	}
	fakeSecretTool(t)
	if StoreOAuth2Secret("", "secret") || StoreOAuth2Secret("acct", "") {
		t.Fatal("empty id or secret accepted")
	}
	if !StoreOAuth2Secret("acct", "secret") {
		t.Fatal("valid secret rejected")
	}
	t.Setenv("TIDEMAIL_DISABLE_KEYRING", "1")
	if StoreOAuth2Secret("acct", "secret") {
		t.Fatal("disabled keyring accepted a secret")
	}
}

// The secret of a user's own Google client goes to the keychain like every
// other secret, and stays in the file only when there is no keychain.
func TestCustomGoogleClientSecretIsKeptInTheKeychain(t *testing.T) {
	if runtime.GOOS != "linux" {
		t.Skip("uses the fake secret-tool")
	}
	for _, name := range []string{"TIDEMAIL_GOOGLE_CLIENT_ID", "TIDEMAIL_GOOGLE_CLIENT_SECRET"} {
		t.Setenv(name, "")
	}
	for _, keychain := range []bool{true, false} {
		t.Setenv("XDG_CONFIG_HOME", t.TempDir())
		fakeSecretTool(t)
		if !keychain {
			t.Setenv("TIDEMAIL_DISABLE_KEYRING", "1")
		}
		cfg := DefaultConfig()
		cfg.OAuth.GoogleClientID, cfg.OAuth.GoogleClientSecret = "my-client", "my-client-secret"
		if err := Save(cfg); err != nil {
			t.Fatal(err)
		}
		if cfg.OAuth.GoogleClientSecret != "my-client-secret" {
			t.Fatal("saving cleared the secret in use")
		}
		path, err := configPath()
		if err != nil {
			t.Fatal(err)
		}
		data, err := os.ReadFile(path)
		if err != nil {
			t.Fatal(err)
		}
		if inFile := strings.Contains(string(data), "my-client-secret"); inFile == keychain {
			t.Errorf("keychain %v: secret in the config file = %v", keychain, inFile)
		}
		loaded, err := Load()
		if err != nil || loaded.OAuth.GoogleClientSecret != "my-client-secret" {
			t.Errorf("keychain %v: loaded secret %q, %v", keychain, loaded.OAuth.GoogleClientSecret, err)
		}
		// Another client must not get it.
		other := &Config{OAuth: OAuthConfig{GoogleClientID: "other-client"}}
		fillSecrets(other, newSecretPass(keyringOpTimeout))
		if other.OAuth.GoogleClientSecret != "" {
			t.Errorf("another client got the secret %q", other.OAuth.GoogleClientSecret)
		}
	}
}

func TestDeleteOAuth2SecretsClearsBothGenerations(t *testing.T) {
	if runtime.GOOS != "linux" {
		t.Skip("uses the fake secret-tool")
	}
	fakeSecretTool(t)
	for key, value := range map[string]string{
		oauth2SecretKey("acct"):  "client-id-secret",
		oauth2RefreshKey("acct"): "refresh-id",
		oauth2SecretKey("Work"):  "client-legacy-secret",
		oauth2RefreshKey("Work"): "refresh-legacy",
	} {
		if err := storeSecret(key, value); err != nil {
			t.Fatalf("store %s: %v", key, err)
		}
	}
	DeleteOAuth2Secrets("acct", "Work")
	for _, key := range []string{oauth2SecretKey("acct"), oauth2RefreshKey("acct"), oauth2SecretKey("Work"), oauth2RefreshKey("Work")} {
		if got := lookupSecret(key); got != "" {
			t.Errorf("secret %s survived delete: %q", key, got)
		}
	}
}

func TestStripKeepsCompatKeyWithoutURL(t *testing.T) {
	if runtime.GOOS != "linux" {
		t.Skip("uses the fake secret-tool")
	}
	fakeSecretTool(t)
	cfg := &Config{AI: AIConfig{CompatKey: "compat-key"}}
	if stored := stripSecrets(cfg); stored != 0 || cfg.AI.CompatKey != "compat-key" {
		t.Fatalf("stripSecrets without URL stored %d, key %q", stored, cfg.AI.CompatKey)
	}
}

func TestSecurityStoreCommandLineLimitBoundary(t *testing.T) {
	_, stdin, err := securityStoreCommand("abc", strings.Repeat("x", 3020))
	if err != nil {
		t.Fatalf("exact-limit command rejected: %v", err)
	}
	if len(stdin) != securityLineMax+1 {
		t.Fatalf("exact-limit command line = %d bytes, want %d", len(stdin)-1, securityLineMax)
	}
	if _, _, err := securityStoreCommand("abc", strings.Repeat("x", 3022)); err == nil {
		t.Fatal("over-limit command was accepted")
	}
}

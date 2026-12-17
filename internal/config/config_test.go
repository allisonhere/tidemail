package config

import (
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
)

func writeTestConfig(t *testing.T, raw string) string {
	t.Helper()
	dir := t.TempDir()
	t.Setenv("XDG_CONFIG_HOME", dir)
	path := filepath.Join(dir, "tidemail", "config.toml")
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(raw), 0o600); err != nil {
		t.Fatal(err)
	}
	return path
}

func TestNormalizeSendMaxAttempts(t *testing.T) {
	for input, want := range map[int]int{-1: 1, 0: 1, 1: 1, 3: 3, 20: 10} {
		if got := NormalizeSendMaxAttempts(input); got != want {
			t.Errorf("NormalizeSendMaxAttempts(%d) = %d, want %d", input, got, want)
		}
	}
}

func TestDefaultConfigMSClientIDFallsBackToThunderbird(t *testing.T) {
	t.Setenv("TIDEMAIL_MS_CLIENT_ID", "")
	if got := DefaultConfig().OAuth.MSClientID; got != ThunderbirdMSClientID {
		t.Fatalf("MSClientID = %q, want the Thunderbird default", got)
	}
	t.Setenv("TIDEMAIL_MS_CLIENT_ID", "my-azure-app")
	if got := DefaultConfig().OAuth.MSClientID; got != "my-azure-app" {
		t.Fatalf("MSClientID = %q, want the env override", got)
	}
}

func TestUsesOAuth2ProviderGates(t *testing.T) {
	gmail := AccountConfig{Provider: "Gmail", AuthMethod: AuthOAuth2, RefreshToken: "x"}
	outlook := AccountConfig{Provider: "Outlook", AuthMethod: AuthOAuth2, RefreshToken: "x"}
	other := AccountConfig{Provider: "Custom", AuthMethod: AuthOAuth2, RefreshToken: "x"}
	if !gmail.UsesGoogleOAuth2() || gmail.UsesMicrosoftOAuth2() {
		t.Fatal("Gmail account misclassified")
	}
	if !outlook.UsesMicrosoftOAuth2() || outlook.UsesGoogleOAuth2() {
		t.Fatal("Outlook account misclassified")
	}
	if other.UsesGoogleOAuth2() || other.UsesMicrosoftOAuth2() {
		t.Fatal("oauth2 marker on a non-OAuth provider must not trigger XOAUTH2")
	}

	// The regression: a leftover refresh token with NO explicit marker must not
	// route the account to XOAUTH2.
	stale := AccountConfig{Provider: "Gmail", RefreshToken: "leftover"}
	if stale.UsesGoogleOAuth2() || stale.UsesOAuth2() {
		t.Fatal("a stale refresh token without auth_method=oauth2 must stay on app-password auth")
	}
	pw := AccountConfig{Provider: "Gmail", AuthMethod: AuthPassword, RefreshToken: "leftover"}
	if pw.UsesGoogleOAuth2() {
		t.Fatal("auth_method=password must stay on app-password auth even with a token present")
	}
}

func TestSMTPLoginUserFallsBackToUser(t *testing.T) {
	shared := AccountConfig{User: "shared@example.com"}
	if got := shared.SMTPLoginUser(); got != "shared@example.com" {
		t.Fatalf("SMTPLoginUser() = %q, want fallback to User", got)
	}

	delegated := AccountConfig{User: "shared@example.com", SMTPUser: "me@example.com"}
	if got := delegated.SMTPLoginUser(); got != "me@example.com" {
		t.Fatalf("SMTPLoginUser() = %q, want SMTPUser override", got)
	}
}

func TestMigrateAuthMethod(t *testing.T) {
	none := func(id, legacyName string) string { return "" }
	pw := func(id, legacyName string) string { return "pw" }
	tok := func(id, legacyName string) string { return "1//refresh" }

	cases := []struct {
		name        string
		acct        AccountConfig
		getPassword func(id, legacyName string) string
		getToken    func(id, legacyName string) string
		want        string
	}{
		{"legacy gmail with app password", AccountConfig{Provider: "Gmail", Password: "pw"}, none, none, AuthPassword},
		{"legacy gmail, password only in keychain", AccountConfig{Provider: "Gmail"}, pw, tok, AuthPassword},
		{"legacy gmail, token only in keychain, no password anywhere", AccountConfig{Provider: "Gmail"}, none, tok, AuthOAuth2},
		{"legacy gmail, token in TOML, no keychain", AccountConfig{Provider: "Gmail", RefreshToken: "1//from-toml"}, none, none, AuthOAuth2},
		{"legacy outlook, token only", AccountConfig{Provider: "Outlook"}, none, tok, AuthOAuth2},
		{"legacy custom provider", AccountConfig{Provider: "Custom"}, none, tok, AuthPassword},
		{"password stamp with a real password stays put (v1.0.6 hazard)", AccountConfig{Provider: "Gmail", AuthMethod: AuthPassword, Password: "pw"}, none, tok, AuthPassword},
		{"password stamp with NO password + a token is healed to oauth2", AccountConfig{Provider: "Gmail", AuthMethod: AuthPassword}, none, tok, AuthOAuth2},
		{"oauth2 stamp is left alone even with no token yet", AccountConfig{Provider: "Gmail", AuthMethod: AuthOAuth2}, none, none, AuthOAuth2},
	}
	for _, tc := range cases {
		cfg := &Config{Accounts: []AccountConfig{tc.acct}}
		migrateAuthMethod(cfg, tc.getPassword, tc.getToken)
		if got := cfg.Accounts[0].AuthMethod; got != tc.want {
			t.Errorf("%s: AuthMethod = %q, want %q", tc.name, got, tc.want)
		}
	}
}

func TestDefaultConfigDisplayDensityCompact(t *testing.T) {
	cfg := DefaultConfig()
	if cfg.Display.Density != "compact" {
		t.Fatalf("expected default display density compact, got %q", cfg.Display.Density)
	}
	if cfg.Display.MarkReadOnFocus {
		t.Fatal("expected mark-read-on-focus to default off")
	}
	if !cfg.Display.FocusLine {
		t.Fatal("expected focus line to default on")
	}
	if !cfg.Display.SupportReminder {
		t.Fatal("expected the support reminder to default on")
	}
}

func TestDefaultConfigShowsPaneHeaders(t *testing.T) {
	if !DefaultConfig().Display.ShowPaneHeaders {
		t.Fatal("pane header bars should default to visible")
	}
}

func TestDefaultConfigShowsMessageTagsInHeader(t *testing.T) {
	if !DefaultConfig().Display.ShowMessageTagsInHeader {
		t.Fatal("message tags should default to visible in content headers")
	}
}

func TestNormalizeDisplayDensity(t *testing.T) {
	if got := NormalizeDisplayDensity(""); got != "compact" {
		t.Fatalf("empty: got %q", got)
	}
	if got := NormalizeDisplayDensity("COMPACT"); got != "compact" {
		t.Fatalf("compact: got %q", got)
	}
	if got := NormalizeDisplayDensity("comfortable"); got != "comfortable" {
		t.Fatalf("comfortable: got %q", got)
	}
	if got := NormalizeDisplayDensity("unknown"); got != "compact" {
		t.Fatalf("unknown: got %q", got)
	}
}

func TestDefaultConfigIncludesUpdateDefaults(t *testing.T) {
	cfg := DefaultConfig()
	if !cfg.Updates.CheckOnStartup {
		t.Fatal("expected update checks to be enabled by default")
	}
	if cfg.Updates.CheckIntervalHours != 24 {
		t.Fatalf("expected 24 hour update interval, got %d", cfg.Updates.CheckIntervalHours)
	}
	if cfg.Display.UnreadFirst {
		t.Fatal("expected unread-first ordering to be disabled by default")
	}
	if len(cfg.Accounts) != 0 {
		t.Fatalf("expected default accounts to be empty, got %#v", cfg.Accounts)
	}
}

func TestSaveWritesPrivateConfigFile(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("XDG_CONFIG_HOME", dir)

	cfg := DefaultConfig()
	cfg.Accounts = []AccountConfig{{Name: "Personal", User: "alice@example.com", Password: "secret"}}
	if err := Save(cfg); err != nil {
		t.Fatalf("Save returned error: %v", err)
	}

	cfgPath := filepath.Join(dir, "tidemail", "config.toml")
	info, err := os.Stat(cfgPath)
	if err != nil {
		t.Fatalf("stat config: %v", err)
	}
	if got := info.Mode().Perm(); got != 0o600 {
		t.Fatalf("expected config file mode 0600, got %04o", got)
	}

	dirInfo, err := os.Stat(filepath.Dir(cfgPath))
	if err != nil {
		t.Fatalf("stat config dir: %v", err)
	}
	if got := dirInfo.Mode().Perm(); got != 0o700 {
		t.Fatalf("expected config dir mode 0700, got %04o", got)
	}
}

func TestSecurityWarningsDetectsReadableConfig(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("XDG_CONFIG_HOME", dir)
	cfgPath := filepath.Join(dir, "tidemail", "config.toml")
	if err := os.MkdirAll(filepath.Dir(cfgPath), 0o755); err != nil {
		t.Fatalf("mkdir config dir: %v", err)
	}
	if err := os.WriteFile(cfgPath, []byte("theme = \"dracula\"\n"), 0o644); err != nil {
		t.Fatalf("write config: %v", err)
	}

	warnings, err := SecurityWarnings()
	if err != nil {
		t.Fatalf("SecurityWarnings returned error: %v", err)
	}
	if len(warnings) != 1 {
		t.Fatalf("expected one warning, got %d: %#v", len(warnings), warnings)
	}
	if !strings.Contains(warnings[0], "chmod 600") {
		t.Fatalf("expected chmod guidance in warning, got %q", warnings[0])
	}
}

func TestRedactSecretsRemovesConfiguredSecrets(t *testing.T) {
	cfg := DefaultConfig()
	cfg.AI.OpenAIKey = "openai-token"
	cfg.Accounts = []AccountConfig{{Name: "Personal", Password: "mail-secret"}}

	got := RedactSecrets("openai=openai-token password=mail-secret harmless=visible", cfg)
	if strings.Contains(got, "openai-token") || strings.Contains(got, "mail-secret") {
		t.Fatalf("expected secrets to be redacted, got %q", got)
	}
	if !strings.Contains(got, "harmless=visible") {
		t.Fatalf("expected harmless text to remain, got %q", got)
	}
}

func TestRedactSecretsRemovesOAuthTokens(t *testing.T) {
	cfg := DefaultConfig()
	cfg.OAuth.GoogleClientSecret = "app-client-secret"
	cfg.Accounts = []AccountConfig{{
		Name:         "Gmail",
		RefreshToken: "1//0-refresh-token",
		ClientSecret: "app-client-secret",
	}}

	got := RedactSecrets("refresh=1//0-refresh-token secret=app-client-secret ok=visible", cfg)
	if strings.Contains(got, "1//0-refresh-token") || strings.Contains(got, "app-client-secret") {
		t.Fatalf("expected OAuth secrets to be redacted, got %q", got)
	}
	if !strings.Contains(got, "ok=visible") {
		t.Fatalf("expected harmless text to remain, got %q", got)
	}
}

func TestRedactSecretsIgnoresShortValuesThatMangleErrors(t *testing.T) {
	cfg := DefaultConfig()
	cfg.Accounts = []AccountConfig{{Password: "p"}}
	want := "open config.toml.pre-account-ids.bak: permission denied"
	if got := RedactSecrets(want, cfg); got != want {
		t.Fatalf("short password mangled the error:\n got: %q\nwant: %q", got, want)
	}
}

func TestRedactSecretsMinimumLengthBoundary(t *testing.T) {
	cfg := DefaultConfig()
	cfg.Accounts = []AccountConfig{{Password: "1234567", RefreshToken: "12345678"}}
	got := RedactSecrets("short=1234567 long=12345678", cfg)
	if !strings.Contains(got, "short=1234567") {
		t.Fatalf("seven-character value should remain readable: %q", got)
	}
	if strings.Contains(got, "12345678") || !strings.Contains(got, "long=[redacted]") {
		t.Fatalf("eight-character value should be redacted: %q", got)
	}
}

func TestPathUsesXDGConfigHome(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("XDG_CONFIG_HOME", dir)
	got, err := Path()
	if err != nil {
		t.Fatal(err)
	}
	want := filepath.Join(dir, "tidemail", "config.toml")
	if got != want {
		t.Fatalf("Path() = %q, want %q", got, want)
	}
}

func TestLoadPreservesUpdateConfig(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("XDG_CONFIG_HOME", dir)

	cfgPath := filepath.Join(dir, "tidemail", "config.toml")
	if err := os.MkdirAll(filepath.Dir(cfgPath), 0o755); err != nil {
		t.Fatalf("mkdir config dir: %v", err)
	}
	data := `
theme = "catppuccin-mocha"

[display]
icons = true
date_format = "relative"
mark_read_on_open = true
mark_read_on_focus = true
focus_line = false
unread_first = true
browser = ""
density = "compact"

[updates]
check_on_startup = false
check_interval_hours = 12
last_checked_unix = 1710000000
dismissed_version = "v1.2.3"
available_version = "v1.3.0"
available_summary = "New version available."
available_published_unix = 1710001234

[[account]]
name = "Personal"
imap_host = "imap.example.com"
imap_port = 993
imap_tls = true
smtp_host = "smtp.example.com"
smtp_port = 587
smtp_tls = true
user = "alice"
password = "secret"
from = "alice@example.com"
`
	if err := os.WriteFile(cfgPath, []byte(data), 0o644); err != nil {
		t.Fatalf("write config: %v", err)
	}

	cfg, err := Load()
	if err != nil {
		t.Fatalf("Load returned error: %v", err)
	}
	if cfg.Updates.CheckOnStartup {
		t.Fatal("expected check_on_startup to be false")
	}
	if cfg.Updates.CheckIntervalHours != 12 {
		t.Fatalf("expected interval 12, got %d", cfg.Updates.CheckIntervalHours)
	}
	if cfg.Updates.LastCheckedUnix != 1710000000 {
		t.Fatalf("unexpected last_checked_unix: %d", cfg.Updates.LastCheckedUnix)
	}
	if cfg.Updates.DismissedVersion != "v1.2.3" {
		t.Fatalf("unexpected dismissed_version: %q", cfg.Updates.DismissedVersion)
	}
	if cfg.Updates.AvailableVersion != "v1.3.0" {
		t.Fatalf("unexpected available_version: %q", cfg.Updates.AvailableVersion)
	}
	if cfg.Updates.AvailableSummary != "New version available." {
		t.Fatalf("unexpected available_summary: %q", cfg.Updates.AvailableSummary)
	}
	if cfg.Updates.AvailablePublished != 1710001234 {
		t.Fatalf("unexpected available_published_unix: %d", cfg.Updates.AvailablePublished)
	}
	if len(cfg.Accounts) != 1 {
		t.Fatalf("expected one account, got %d", len(cfg.Accounts))
	}
	if cfg.Accounts[0].Name != "Personal" {
		t.Fatalf("unexpected account name: %q", cfg.Accounts[0].Name)
	}
	if cfg.Accounts[0].IMAPHost != "imap.example.com" {
		t.Fatalf("unexpected imap host: %q", cfg.Accounts[0].IMAPHost)
	}
	if cfg.Accounts[0].User != "alice" {
		t.Fatalf("unexpected account user: %q", cfg.Accounts[0].User)
	}
	if cfg.Accounts[0].Password != "secret" {
		t.Fatalf("unexpected account password: %q", cfg.Accounts[0].Password)
	}
	if cfg.Display.Density != "compact" {
		t.Fatalf("expected display density compact, got %q", cfg.Display.Density)
	}
	if !cfg.Display.MarkReadOnFocus {
		t.Fatal("expected mark_read_on_focus to load true")
	}
	if cfg.Display.FocusLine {
		t.Fatal("expected focus_line to load false")
	}
	if !cfg.Display.UnreadFirst {
		t.Fatal("expected unread_first to load true")
	}
}

func TestPluginDirFollowsXDGConfigHome(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("XDG_CONFIG_HOME", dir)
	got, err := PluginDir()
	if err != nil {
		t.Fatal(err)
	}
	if want := filepath.Join(dir, "tidemail", "plugins"); got != want {
		t.Fatalf("PluginDir() = %q, want %q", got, want)
	}
}

func TestThemesDirFollowsXDGConfigHome(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("XDG_CONFIG_HOME", dir)
	got, err := ThemesDir()
	if err != nil {
		t.Fatal(err)
	}
	if want := filepath.Join(dir, "tidemail", "themes"); got != want {
		t.Fatalf("ThemesDir() = %q, want %q", got, want)
	}
}

const testFingerprint = "0123456789abcdef0123456789abcdef0123456789abcdef0123456789abcdef"

func TestPluginTerminalConsentRoundTripsAndRevokes(t *testing.T) {
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	cfg := DefaultConfig()
	if cfg.PluginTerminalConsent("term") != "" {
		t.Fatal("no program is approved by default")
	}
	cfg.SetPluginAutoEvents("term", true)
	cfg.SetPluginTerminalConsent("term", testFingerprint)
	if !cfg.PluginAutoEvents("term") {
		t.Fatal("approving a program changed another plugin setting")
	}
	if err := Save(cfg); err != nil {
		t.Fatal(err)
	}
	loaded, err := Load()
	if err != nil {
		t.Fatal(err)
	}
	if loaded.PluginTerminalConsent("term") != testFingerprint || !loaded.PluginAutoEvents("term") || loaded.PluginTerminalConsent("other") != "" {
		t.Fatalf("plugins = %+v", loaded.Plugins)
	}
	loaded.SetPluginTerminalConsent("term", "")
	if err := Save(loaded); err != nil {
		t.Fatal(err)
	}
	if again, err := Load(); err != nil || again.PluginTerminalConsent("term") != "" {
		t.Fatalf("revoke did not persist: %+v %v", again.Plugins, err)
	}
}

func TestMalformedTerminalConsentReadsAsNotApproved(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("XDG_CONFIG_HOME", dir)
	path := filepath.Join(dir, "tidemail", "config.toml")
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	data := "[plugins.a]\nterminal_consent = \"nothex\"\n[plugins.b]\nterminal_consent = 5\n[plugins.c]\nterminal_consent = \"" +
		strings.ToUpper(testFingerprint) + "\"\n[plugins.d]\nterminal_consent = \"" + testFingerprint + "\"\n"
	if err := os.WriteFile(path, []byte(data), 0o600); err != nil {
		t.Fatal(err)
	}
	cfg, err := Load()
	if err != nil {
		t.Fatalf("a malformed approval stopped startup: %v", err)
	}
	for _, id := range []string{"a", "b", "c"} {
		if got := cfg.PluginTerminalConsent(id); got != "" {
			t.Errorf("plugin %s: malformed consent read as %q", id, got)
		}
	}
	if cfg.PluginTerminalConsent("d") != testFingerprint {
		t.Fatal("a valid fingerprint was dropped")
	}
	cfg.SetPluginTerminalConsent("x", "not-a-fingerprint")
	if cfg.PluginTerminalConsent("x") != "" {
		t.Fatal("an invalid fingerprint must not be stored")
	}
}

func TestPluginSettingsDefaultOffAndRoundTrip(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("XDG_CONFIG_HOME", dir)
	cfg := DefaultConfig()
	if cfg.PluginAutoEvents("smart") {
		t.Fatal("automatic events must default to off")
	}
	cfg.SetPluginAutoEvents("smart", true)
	cfg.SetPluginAutoEvents("gone", true) // a removed plugin's setting is harmless
	if err := Save(cfg); err != nil {
		t.Fatal(err)
	}
	loaded, err := Load()
	if err != nil {
		t.Fatal(err)
	}
	if !loaded.PluginAutoEvents("smart") || !loaded.PluginAutoEvents("gone") || loaded.PluginAutoEvents("other") {
		t.Fatalf("plugins = %+v", loaded.Plugins)
	}
	loaded.SetPluginAutoEvents("smart", false)
	if err := Save(loaded); err != nil {
		t.Fatal(err)
	}
	again, err := Load()
	if err != nil || again.PluginAutoEvents("smart") {
		t.Fatalf("disable did not persist: %+v %v", again.Plugins, err)
	}
}

func TestMalformedPluginSettingsDoNotBlockStartup(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("XDG_CONFIG_HOME", dir)
	path := filepath.Join(dir, "tidemail", "config.toml")
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	data := "[plugins]\nsmart = 5\n[plugins.echo]\nauto_events = \"yes\"\n[plugins.ok]\nauto_events = true\n"
	if err := os.WriteFile(path, []byte(data), 0o600); err != nil {
		t.Fatal(err)
	}
	cfg, err := Load()
	if err != nil {
		t.Fatalf("malformed plugin settings stopped startup: %v", err)
	}
	if cfg.PluginAutoEvents("smart") || cfg.PluginAutoEvents("echo") || !cfg.PluginAutoEvents("ok") {
		t.Fatalf("plugins = %+v", cfg.Plugins)
	}
}

func TestPluginNonSecretSettingsRoundTrip(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("XDG_CONFIG_HOME", dir)
	cfg := DefaultConfig()
	cfg.SetPluginSetting("smart", "mode", "jev")
	cfg.SetPluginSetting("smart", "jev_enabled", false)
	cfg.SetPluginAutoEvents("smart", true)
	if err := Save(cfg); err != nil {
		t.Fatal(err)
	}
	loaded, err := Load()
	if err != nil {
		t.Fatal(err)
	}
	got := loaded.PluginStoredSettings("smart")
	if got["mode"] != "jev" || got["jev_enabled"] != false || !loaded.PluginAutoEvents("smart") {
		t.Fatalf("settings = %v", got)
	}
	// Only bool and string values survive a hand-edited file.
	path := filepath.Join(dir, "tidemail", "config.toml")
	if err := os.WriteFile(path, []byte("[plugins.smart.settings]\nmode = \"local\"\nlevel = 5\nnested = { a = 1 }\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	loaded, err = Load()
	if err != nil {
		t.Fatal(err)
	}
	if got := loaded.PluginStoredSettings("smart"); len(got) != 1 || got["mode"] != "local" {
		t.Fatalf("settings = %v", got)
	}
}

func TestPluginSecretsRefuseWithoutKeychain(t *testing.T) {
	t.Setenv("TIDEMAIL_DISABLE_KEYRING", "1")
	if err := StorePluginSecret("smart", "jev_api_key", "sk-test"); err == nil {
		t.Fatal("storing a plugin secret without a keychain must fail, not fall back to plaintext")
	}
	if _, ok := GetPluginSecret("smart", "jev_api_key"); ok {
		t.Fatal("no secret should be readable without a keychain")
	}
	if pluginSecretKey("a", "k") == pluginSecretKey("b", "k") {
		t.Fatal("secret names must be namespaced by plugin")
	}
}

// A secret shorter than the redaction minimum would be echoed unmasked in
// plugin error text, so it is refused up front (before any keychain access).
func TestPluginSecretsRefuseValuesTooShortToRedact(t *testing.T) {
	t.Setenv("TIDEMAIL_DISABLE_KEYRING", "1")
	err := StorePluginSecret("smart", "pin", "12345")
	if err == nil || !strings.Contains(err.Error(), "at least") {
		t.Fatalf("a 5-character secret must be refused for its length, got %v", err)
	}
}

func TestDefaultConfigCLISwitches(t *testing.T) {
	d := DefaultConfig().Display
	if d.CLIQuitAfterSend || d.CLISkipReview || !d.CLISignature {
		t.Fatalf("CLI defaults changed: %+v", d)
	}
}

func TestLoadKeepsCLISignatureDefaultWhenKeyIsAbsent(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("XDG_CONFIG_HOME", dir)
	if err := os.MkdirAll(filepath.Join(dir, "tidemail"), 0o700); err != nil {
		t.Fatal(err)
	}
	text := "[display]\ncli_quit_after_send = true\n"
	if err := os.WriteFile(filepath.Join(dir, "tidemail", "config.toml"), []byte(text), 0o600); err != nil {
		t.Fatal(err)
	}
	cfg, err := Load()
	if err != nil {
		t.Fatal(err)
	}
	if !cfg.Display.CLIQuitAfterSend || !cfg.Display.CLISignature || cfg.Display.CLISkipReview {
		t.Fatalf("unexpected CLI settings: %+v", cfg.Display)
	}
}

func TestComposeSearchRegexDefaultAndPersistence(t *testing.T) {
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	cfg := DefaultConfig()
	if cfg.Display.ComposeSearchRegex {
		t.Fatal("regex must default off")
	}
	for _, enabled := range []bool{true, false} {
		cfg.Display.ComposeSearchRegex = enabled
		if err := Save(cfg); err != nil {
			t.Fatal(err)
		}
		loaded, err := Load()
		if err != nil {
			t.Fatal(err)
		}
		if loaded.Display.ComposeSearchRegex != enabled {
			t.Fatal("regex setting did not survive save/load")
		}
	}
}

func TestReplyFocusBodySurvivesSaveAndLoad(t *testing.T) {
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	cfg := DefaultConfig()
	if cfg.Display.ReplyFocusBody {
		t.Fatal("reply_focus_body must default to off")
	}
	cfg.Display.ReplyFocusBody = true
	if err := Save(cfg); err != nil {
		t.Fatal(err)
	}
	got, err := Load()
	if err != nil {
		t.Fatal(err)
	}
	if !got.Display.ReplyFocusBody {
		t.Fatal("reply_focus_body did not survive save/load")
	}
}

func TestReorderAccountsTwoAccounts(t *testing.T) {
	cfg := Config{Accounts: []AccountConfig{{ID: "a", Name: "A"}, {ID: "b", Name: "B"}}}
	cfg.ReorderAccounts([]string{"b", "a"})
	if len(cfg.Accounts) != 2 || cfg.Accounts[0].ID != "b" || cfg.Accounts[1].ID != "a" {
		t.Fatalf("reordered accounts = %+v", cfg.Accounts)
	}
}

func TestLoadZeroUpdateIntervalFallsBackToDefault(t *testing.T) {
	writeTestConfig(t, "[updates]\ncheck_interval_hours = 0\n")
	cfg, err := Load()
	if err != nil {
		t.Fatal(err)
	}
	if want := DefaultConfig().Updates.CheckIntervalHours; cfg.Updates.CheckIntervalHours != want {
		t.Fatalf("check_interval_hours = %d, want default %d", cfg.Updates.CheckIntervalHours, want)
	}
}

func TestSaveKeepsNonDefaultGoogleOAuthCredentials(t *testing.T) {
	oldID, oldSecret := DefaultGoogleClientID, DefaultGoogleClientSecret
	DefaultGoogleClientID, DefaultGoogleClientSecret = "default-id", "default-secret"
	t.Cleanup(func() { DefaultGoogleClientID, DefaultGoogleClientSecret = oldID, oldSecret })
	writeTestConfig(t, "")
	cfg := DefaultConfig()
	cfg.OAuth = OAuthConfig{GoogleClientID: "default-id", GoogleClientSecret: "custom-secret"}
	if err := Save(cfg); err != nil {
		t.Fatal(err)
	}
	path, err := Path()
	if err != nil {
		t.Fatal(err)
	}
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(data), "default-id") || !strings.Contains(string(data), "custom-secret") {
		t.Fatalf("Save stripped non-default OAuth credentials:\n%s", data)
	}
}

func TestBackupPreAccountIDConfigRejectsInvalidPath(t *testing.T) {
	if err := backupPreAccountIDConfig("/dev/null/config.toml", []byte("data")); err == nil {
		t.Fatal("backup under a non-directory path must fail")
	}
}

func TestFoldThemeTagColors(t *testing.T) {
	empty := DisplayConfig{ThemeTagColors: map[string]map[string]TagColor{}}
	empty.FoldThemeTagColors("dark")
	if len(empty.ThemeTagColors) != 0 || empty.TagColors != nil {
		t.Fatalf("empty fold changed config: %+v", empty)
	}
	d := DisplayConfig{
		TagColors: map[string]TagColor{"reply": {Fg: "#111111", Bg: "#222222"}},
		ThemeTagColors: map[string]map[string]TagColor{
			"zeta":   {"reply": {Fg: "#aaaaaa", Bg: "#bbbbbb"}, "urgent": {Fg: "#cccccc"}},
			"alpha":  {"reply": {Fg: "#dddddd"}},
			"active": {"reply": {Bg: "#eeeeee"}, "fresh": {Fg: "#ffffff"}},
		},
	}
	d.FoldThemeTagColors("active")
	if d.ThemeTagColors != nil {
		t.Fatalf("ThemeTagColors not cleared: %+v", d.ThemeTagColors)
	}
	want := map[string]TagColor{
		"reply":  {Fg: "#aaaaaa", Bg: "#eeeeee"},
		"urgent": {Fg: "#cccccc"},
		"fresh":  {Fg: "#ffffff"},
	}
	if !reflect.DeepEqual(d.TagColors, want) {
		t.Fatalf("folded TagColors = %+v, want %+v", d.TagColors, want)
	}
	nilColors := DisplayConfig{ThemeTagColors: map[string]map[string]TagColor{
		"dark": {"reply": {Fg: "#123456"}},
	}}
	nilColors.FoldThemeTagColors("dark")
	if nilColors.TagColors["reply"].Fg != "#123456" {
		t.Fatalf("fold from nil TagColors = %+v", nilColors.TagColors)
	}
}

func TestNormalizeTagHex(t *testing.T) {
	cases := []struct {
		in   string
		want string
		ok   bool
	}{
		{" #abc ", "#aabbcc", true},
		{"#ABCDEF", "#abcdef", true},
		{"#abcd", "", false},
		{"", "", false},
		{"red", "", false},
	}
	for _, tc := range cases {
		got, ok := NormalizeTagHex(tc.in)
		if got != tc.want || ok != tc.ok {
			t.Errorf("NormalizeTagHex(%q) = %q, %v; want %q, %v", tc.in, got, ok, tc.want, tc.ok)
		}
	}
}

func TestIsRetroTerminalTheme(t *testing.T) {
	for _, name := range []string{"vt52", "VT100", "  vt52  "} {
		if !IsRetroTerminalTheme(name) {
			t.Errorf("IsRetroTerminalTheme(%q) = false", name)
		}
	}
	for _, name := range []string{"", "mono", "vt220"} {
		if IsRetroTerminalTheme(name) {
			t.Errorf("IsRetroTerminalTheme(%q) = true", name)
		}
	}
}

func TestLogAndTemplatesDirAndConfigPathErrors(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("XDG_CONFIG_HOME", dir)
	logPath, err := LogPath()
	if err != nil || logPath != filepath.Join(dir, "tidemail", "fetch.log") {
		t.Fatalf("LogPath = %q, %v", logPath, err)
	}
	templates, err := TemplatesDir()
	if err != nil || templates != filepath.Join(dir, "tidemail", "templates") {
		t.Fatalf("TemplatesDir = %q, %v", templates, err)
	}
	t.Setenv("XDG_CONFIG_HOME", "")
	t.Setenv("HOME", "")
	if _, err := LogPath(); err == nil {
		t.Fatal("LogPath without a home directory must fail")
	}
	if _, err := TemplatesDir(); err == nil {
		t.Fatal("TemplatesDir without a home directory must fail")
	}
}

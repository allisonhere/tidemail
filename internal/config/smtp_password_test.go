package config

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestSMTPLoginPasswordFallsBackToPassword(t *testing.T) {
	plain := AccountConfig{Password: "imap-secret"}
	if got := plain.SMTPLoginPassword(); got != "imap-secret" {
		t.Fatalf("SMTPLoginPassword() = %q, want fallback to Password", got)
	}
	separate := AccountConfig{Password: "imap-secret", SMTPPassword: "smtp-secret"}
	if got := separate.SMTPLoginPassword(); got != "smtp-secret" {
		t.Fatalf("SMTPLoginPassword() = %q, want SMTPPassword override", got)
	}
}

func TestLoadReadsSMTPPassword(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("XDG_CONFIG_HOME", dir)
	path := filepath.Join(dir, "tidemail", "config.toml")
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		t.Fatal(err)
	}
	raw := `[[account]]
id = "acct-smtp-password-test"
name = "Work"
user = "me@example.com"
password = "imap-secret"
smtp_password = "smtp-secret"
imap_host = "imap.example.com"
smtp_host = "smtp.example.com"
`
	if err := os.WriteFile(path, []byte(raw), 0o600); err != nil {
		t.Fatal(err)
	}
	cfg, err := Load()
	if err != nil {
		t.Fatalf("Load: %v", err)
	}
	if len(cfg.Accounts) != 1 || cfg.Accounts[0].SMTPPassword != "smtp-secret" || cfg.Accounts[0].Password != "imap-secret" {
		t.Fatalf("accounts = %#v", cfg.Accounts)
	}
}

// The SMTP password is a secret like the account password: error text that
// quotes it must be redacted.
func TestRedactSecretsRemovesSMTPPassword(t *testing.T) {
	cfg := Config{Accounts: []AccountConfig{{Password: "imap-secret", SMTPPassword: "smtp-secret-9"}}}
	got := RedactSecrets("535 bad login smtp-secret-9 for imap-secret", cfg)
	if strings.Contains(got, "smtp-secret-9") || strings.Contains(got, "imap-secret") {
		t.Fatalf("secrets not redacted: %q", got)
	}
}

func TestSMTPPasswordCleared(t *testing.T) {
	prev := Config{Accounts: []AccountConfig{
		{ID: "a", SMTPPassword: "smtp-secret"},
		{ID: "b"},
	}}
	cases := []struct {
		name string
		next AccountConfig
		want bool
	}{
		{"emptied after having one", AccountConfig{ID: "a"}, true},
		{"kept", AccountConfig{ID: "a", SMTPPassword: "smtp-secret"}, false},
		{"changed", AccountConfig{ID: "a", SMTPPassword: "other"}, false},
		{"never had one", AccountConfig{ID: "b"}, false},
		{"a new account", AccountConfig{ID: "c"}, false},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			if got := SMTPPasswordCleared(prev, c.next); got != c.want {
				t.Fatalf("SMTPPasswordCleared = %v, want %v", got, c.want)
			}
		})
	}
}

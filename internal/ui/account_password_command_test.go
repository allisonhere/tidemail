package ui

import (
	"strings"
	"testing"

	"github.com/allisonhere/tidemail/internal/config"
)

// Password commands are set in config.toml only; editing the account in the
// form must keep them, or one save would silently switch the account back to
// a stored password.
func TestAccountFormKeepsPasswordCommands(t *testing.T) {
	am := NewAccountManager(nil)
	am.mode = amEdit
	am.populateFormFrom(config.AccountConfig{
		ID:                  "acct-1",
		Provider:            "Custom",
		User:                "me@example.com",
		Password:            "from-pass",
		PasswordCommand:     "pass show mail/work",
		SMTPPasswordCommand: "pass show mail/smtp",
	})
	cfg := am.buildCfg()
	if cfg.PasswordCommand != "pass show mail/work" || cfg.SMTPPasswordCommand != "pass show mail/smtp" {
		t.Fatalf("commands dropped: %q, %q", cfg.PasswordCommand, cfg.SMTPPasswordCommand)
	}
	if cfg.Password != "from-pass" {
		t.Fatalf("Password = %q, want the resolved password kept for a connection test", cfg.Password)
	}

	am.resetForm()
	if cfg := am.buildCfg(); cfg.PasswordCommand != "" || cfg.SMTPPasswordCommand != "" {
		t.Fatalf("a new account inherited commands: %q, %q", cfg.PasswordCommand, cfg.SMTPPasswordCommand)
	}
}

func TestCredentialCommandFailuresNamesEachAccount(t *testing.T) {
	if got := credentialCommandFailures(config.Config{Accounts: []config.AccountConfig{{Name: "Work"}}}); got != "" {
		t.Fatalf("no failures should give no message, got %q", got)
	}
	got := credentialCommandFailures(config.Config{Accounts: []config.AccountConfig{
		{Name: "Work", CredentialCommandErr: "password_command exit status 1: gpg: decryption failed"},
		{Name: "Home"},
	}})
	if !strings.Contains(got, "Work: password_command") || strings.Contains(got, "Home") {
		t.Fatalf("message = %q", got)
	}
}

func TestPasswordCommandAccountsDoNotBlameTheKeychain(t *testing.T) {
	m := Model{cfg: config.Config{Accounts: []config.AccountConfig{{
		AuthMethod: config.AuthPassword, PasswordCommand: "pass show mail/work",
	}}}}
	if m.anyAccountNeedsKeychain() {
		t.Fatal("an account whose password comes from a command does not need the keychain")
	}
}

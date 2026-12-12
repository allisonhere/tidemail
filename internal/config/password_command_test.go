//go:build !windows

package config

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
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

func TestRunPasswordCommandReturnsFirstLine(t *testing.T) {
	// pass prints the password first and any notes on later lines.
	got, err := RunPasswordCommand(`printf 's3cret pass\r\nurl: example.com\n'`)
	if err != nil || got != "s3cret pass" {
		t.Fatalf("RunPasswordCommand = %q, %v", got, err)
	}
	got, err = RunPasswordCommand(`printf 'no-newline'`)
	if err != nil || got != "no-newline" {
		t.Fatalf("RunPasswordCommand = %q, %v", got, err)
	}
}

func TestRunPasswordCommandErrorsNeverQuoteStdout(t *testing.T) {
	_, err := RunPasswordCommand(`echo leaked-secret; echo 'Error: mail/work is not in the password store.' >&2; exit 1`)
	if err == nil {
		t.Fatal("want an error for a failing command")
	}
	if strings.Contains(err.Error(), "leaked-secret") {
		t.Fatalf("error quotes stdout: %v", err)
	}
	if !strings.Contains(err.Error(), "not in the password store") {
		t.Fatalf("error should carry stderr's reason: %v", err)
	}
	if _, err := RunPasswordCommand(`true`); err == nil {
		t.Fatal("want an error when the command prints nothing")
	}
}

func TestRunPasswordCommandTimesOut(t *testing.T) {
	old := passwordCommandTimeout
	passwordCommandTimeout = 100 * time.Millisecond
	t.Cleanup(func() { passwordCommandTimeout = old })
	// The backgrounded child keeps the output pipe open: the timeout must
	// still end the call promptly, as a pinentry left running would.
	start := time.Now()
	if _, err := RunPasswordCommand(`sleep 5 & sleep 5`); err == nil || !strings.Contains(err.Error(), "timed out") {
		t.Fatalf("want a timeout error, got %v", err)
	}
	if took := time.Since(start); took > 3*time.Second {
		t.Fatalf("timeout took %v; a child holding the pipe must not stall it", took)
	}
}

func TestLoadRunsPasswordCommandsAndSaveNeverStoresTheirOutput(t *testing.T) {
	path := writeTestConfig(t, `[[account]]
id = "acct-password-command"
name = "Work"
user = "me@example.com"
password = "stale-from-file"
password_command = "echo imap-from-command"
smtp_password_command = "echo smtp-from-command"
imap_host = "imap.example.com"
smtp_host = "smtp.example.com"
`)
	cfg, err := Load()
	if err != nil {
		t.Fatalf("Load: %v", err)
	}
	a := cfg.Accounts[0]
	if a.Password != "imap-from-command" || a.SMTPPassword != "smtp-from-command" || a.CredentialCommandErr != "" {
		t.Fatalf("account = %#v", a)
	}
	if err := Save(cfg); err != nil {
		t.Fatalf("Save: %v", err)
	}
	if cfg.Accounts[0].Password != "imap-from-command" {
		t.Fatal("Save must not clear the caller's in-memory password")
	}
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	saved := string(data)
	for _, leak := range []string{`= "imap-from-command"`, `= "smtp-from-command"`, "stale-from-file"} {
		if strings.Contains(saved, leak) {
			t.Fatalf("config.toml holds %q:\n%s", leak, saved)
		}
	}
	if !strings.Contains(saved, `password_command = "echo imap-from-command"`) ||
		!strings.Contains(saved, `smtp_password_command = "echo smtp-from-command"`) {
		t.Fatalf("commands not kept:\n%s", saved)
	}
}

func TestLoadRecordsAFailedPasswordCommand(t *testing.T) {
	writeTestConfig(t, `[[account]]
id = "acct-password-command-fail"
name = "Work"
user = "me@example.com"
password = "stale-from-file"
password_command = "echo 'gpg: decryption failed' >&2; exit 2"
imap_host = "imap.example.com"
smtp_host = "smtp.example.com"
`)
	cfg, err := Load()
	if err != nil {
		t.Fatalf("Load: %v", err)
	}
	a := cfg.Accounts[0]
	if a.Password != "" {
		t.Fatalf("a failed command must not fall back to a stale password, got %q", a.Password)
	}
	if !strings.Contains(a.CredentialCommandErr, "password command") || !strings.Contains(a.CredentialCommandErr, "decryption failed") {
		t.Fatalf("CredentialCommandErr = %q", a.CredentialCommandErr)
	}
}

func TestOAuthAccountsSkipPasswordCommands(t *testing.T) {
	marker := filepath.Join(t.TempDir(), "ran")
	writeTestConfig(t, `[[account]]
id = "acct-oauth-command"
name = "Work"
provider = "Gmail"
auth_method = "oauth2"
user = "me@example.com"
password_command = "touch `+marker+`; echo pw"
`)
	if _, err := Load(); err != nil {
		t.Fatalf("Load: %v", err)
	}
	if _, err := os.Stat(marker); err == nil {
		t.Fatal("an OAuth account's password_command must not run")
	}
}

func TestSMTPPasswordClearedIgnoresCommandAccounts(t *testing.T) {
	prev := Config{Accounts: []AccountConfig{{ID: "a", SMTPPassword: "smtp-secret"}}}
	if SMTPPasswordCleared(prev, AccountConfig{ID: "a", SMTPPasswordCommand: "pass show smtp"}) {
		t.Fatal("an account that reads its SMTP password from a command has not cleared it")
	}
}

func TestSMTPLoginPasswordDoesNotFallBackWhenItsCommandFailed(t *testing.T) {
	a := AccountConfig{Password: "imap-secret", SMTPPasswordCommand: "pass show smtp"}
	if got := a.SMTPLoginPassword(); got != "" {
		t.Fatalf("SMTPLoginPassword() = %q, want empty so the command failure is reported", got)
	}
}

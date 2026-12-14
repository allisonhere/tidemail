package ui

import (
	"strings"
	"testing"

	tea "github.com/charmbracelet/bubbletea"

	"github.com/allisonhere/tidemail/internal/config"
)

// An account's password commands are edited in the form like any other field,
// and survive a save.
func TestAccountFormEditsPasswordCommands(t *testing.T) {
	am := NewAccountManager(nil)
	am.mode = amEdit
	am.populateFormFrom(config.AccountConfig{
		ID:                  "acct-1",
		Provider:            "Custom",
		User:                "me@example.com",
		Password:            "printed-by-pass",
		SMTPPassword:        "printed-by-pass-smtp",
		PasswordCommand:     "pass show mail/work",
		SMTPPasswordCommand: "pass show mail/smtp",
	})
	if am.passInput.Value() != "" || am.smtpPassInput.Value() != "" {
		t.Fatal("a password a command printed must not be shown in the form")
	}
	if am.passCmdInput.Value() != "pass show mail/work" || am.smtpPassCmdInput.Value() != "pass show mail/smtp" {
		t.Fatalf("command rows = %q, %q", am.passCmdInput.Value(), am.smtpPassCmdInput.Value())
	}
	cfg := am.buildCfg()
	if cfg.PasswordCommand != "pass show mail/work" || cfg.SMTPPasswordCommand != "pass show mail/smtp" {
		t.Fatalf("commands dropped: %q, %q", cfg.PasswordCommand, cfg.SMTPPasswordCommand)
	}

	am.passCmdInput.SetValue("  rbw get mail  ")
	if got := am.buildCfg().PasswordCommand; got != "rbw get mail" {
		t.Fatalf("PasswordCommand = %q, want trimmed", got)
	}

	am.resetForm()
	if cfg := am.buildCfg(); cfg.PasswordCommand != "" || cfg.SMTPPasswordCommand != "" {
		t.Fatalf("a new account inherited commands: %q, %q", cfg.PasswordCommand, cfg.SMTPPasswordCommand)
	}
}

func TestAccountFormPasswordCommandRowFollowsPasswordAndTakesTyping(t *testing.T) {
	am := NewAccountManager(nil)
	am.mode = amAdd
	am.focusField(amFieldPass)
	am.advanceField(1)
	if am.focusedField != amFieldPassCmd {
		t.Fatalf("after Password expected the Password cmd row, got %v", am.focusedField)
	}
	next, _, exit := am.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'p'}}, DefaultKeys)
	if exit || next.passCmdInput.Value() != "p" {
		t.Fatalf("typing in the Password cmd row: exit=%v value=%q", exit, next.passCmdInput.Value())
	}

	next.focusField(amFieldSMTPPass)
	next.advanceField(1)
	if next.focusedField != amFieldSMTPPassCmd {
		t.Fatalf("after SMTP Password expected the SMTP Pass cmd row, got %v", next.focusedField)
	}
}

func TestAccountFormRendersPasswordCommandRows(t *testing.T) {
	am := NewAccountManager(nil)
	am.mode = amAdd
	am.passCmdInput.SetValue("pass show mail/work")
	view := am.viewForm(80, 80, newManagerChrome(80, CatppuccinMocha, false))
	for _, want := range []string{"Password cmd", "SMTP Pass cmd", "Not used: the command below supplies the password"} {
		if !strings.Contains(view, want) {
			t.Fatalf("form lacks %q", want)
		}
	}
}

func TestPasswordCommandSatisfiesPresetCredentialCheck(t *testing.T) {
	acfg := config.AccountConfig{
		Name: "Mail", Provider: "Outlook", User: "me@example.com",
		IMAPHost: "outlook.office365.com", IMAPPort: 993,
		SMTPHost: "smtp.office365.com", SMTPPort: 587,
		PasswordCommand: "pass show mail/work",
	}
	if f := validateAccountForConnect(acfg); f.field == amFieldAuthMethod && !f.ok() {
		t.Fatalf("a password command should count as a credential: %q", f.msg)
	}
}

func TestTestingAnAccountReportsAFailedPasswordCommand(t *testing.T) {
	// After a quiet run fails, the form hands the terminal to the commands
	// (tea.Exec), then gives their error to the connect step, which reports
	// it without connecting.
	config.SetPasswordCommandTerminal(false)
	acfg := config.AccountConfig{PasswordCommand: "exit 1"}
	err := formPasswordCommands{acfg: acfg}.Run()
	if err == nil || !strings.Contains(err.Error(), "password command") {
		t.Fatalf("want a password command error, got %v", err)
	}
	if _, plain := testAccountCmd(acfg)().(AccountTestedMsg); plain {
		t.Fatal("a failed password command must be run again through tea.Exec, with the terminal")
	}
}

// A command that needs no terminal must not make the TUI step aside: saving
// an account that uses pass with gpg-agent should not flicker the screen.
func TestAPasswordCommandThatWorksQuietlyKeepsTheTUI(t *testing.T) {
	config.SetPasswordCommandTerminal(false)
	acfg := config.AccountConfig{IMAPHost: "127.0.0.1", IMAPPort: 1, User: "u", PasswordCommand: "echo quiet-secret-1"}
	defer acfg.ForgetCommandPasswords()
	tested, ok := testAccountCmd(acfg)().(AccountTestedMsg)
	if !ok {
		t.Fatal("a command that printed its password quietly must not go through tea.Exec")
	}
	if tested.Err == nil || !strings.Contains(tested.Err.Error(), "IMAP connect failed") {
		t.Fatalf("want the connection step reached, got %v", tested.Err)
	}
}

func TestFormPasswordCommandResultIsCachedForTheConnection(t *testing.T) {
	acfg := config.AccountConfig{PasswordCommand: "echo form-secret-1"}
	defer acfg.ForgetCommandPasswords()
	if err := (formPasswordCommands{acfg: acfg}).Run(); err != nil {
		t.Fatal(err)
	}
	// Were it not cached, the connection would run the command a second time
	// inside the TUI, where it cannot prompt.
	config.SetPasswordCommandTerminal(false)
	if pw, err := acfg.IMAPPassword(); err != nil || pw != "form-secret-1" {
		t.Fatalf("IMAPPassword = %q, %v", pw, err)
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

// The form sets no length limit on passwords: IMAP and SMTP don't define
// one, so a long password must load, save and take typing unchanged.
func TestAccountFormKeepsLongPasswords(t *testing.T) {
	long := strings.Repeat("p4ss-w0rd!", 100) // 1000 characters
	am := NewAccountManager(nil)
	am.mode = amEdit
	am.populateFormFrom(config.AccountConfig{ID: "a", Provider: "Custom", User: "me@example.com", Password: long, SMTPPassword: long + "s"})
	cfg := am.buildCfg()
	if cfg.Password != long || cfg.SMTPPassword != long+"s" {
		t.Fatalf("long passwords were cut: %d and %d characters", len(cfg.Password), len(cfg.SMTPPassword))
	}

	am.focusField(amFieldPass)
	am, _, _ = am.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune("!")}, DefaultKeys)
	if got := am.passInput.Value(); got != long+"!" {
		t.Fatalf("typing past 1000 characters: got %d characters", len(got))
	}
}

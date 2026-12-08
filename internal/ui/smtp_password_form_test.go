package ui

import (
	"errors"
	"strings"
	"testing"

	tea "github.com/charmbracelet/bubbletea"

	"github.com/allisonhere/tidemail/internal/config"
)

// The account form carries the separate SMTP password through load and save,
// and emptying it is how a user goes back to reusing the account password.
func TestAccountFormKeepsAndClearsSMTPPassword(t *testing.T) {
	loaded := config.AccountConfig{
		ID: "acct", Name: "Work", User: "me@example.com", Password: "imap-secret",
		SMTPPassword: "smtp-secret", From: "me@example.com",
		IMAPHost: "imap.example.com", IMAPPort: 993, IMAPTLS: true,
		SMTPHost: "smtp.example.com", SMTPPort: 587, SMTPTLS: true,
	}
	am := NewAccountManager(nil)
	am.populateFormFrom(loaded)
	if am.smtpPassInput.Value() != "smtp-secret" {
		t.Fatalf("SMTP password row = %q, want the stored value", am.smtpPassInput.Value())
	}
	if got := am.buildCfg(); got.SMTPPassword != "smtp-secret" || got.Password != "imap-secret" {
		t.Fatalf("saved account lost a password: smtp=%q imap=%q", got.SMTPPassword, got.Password)
	}

	am.smtpPassInput.SetValue("")
	cleared := am.buildCfg()
	if cleared.SMTPPassword != "" || cleared.Password != "imap-secret" {
		t.Fatalf("emptying the row should clear only the SMTP password: smtp=%q imap=%q", cleared.SMTPPassword, cleared.Password)
	}
	if !config.SMTPPasswordCleared(config.Config{Accounts: []config.AccountConfig{loaded}}, cleared) {
		t.Fatal("saving the emptied row must count as clearing the stored SMTP password")
	}
}

func TestAccountManagerTypesIntoSMTPPasswordRow(t *testing.T) {
	am := NewAccountManager(nil)
	am.mode = amAdd
	am.focusField(amFieldSMTPPass)
	next, _, exit := am.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'t'}}, DefaultKeys)
	if exit || next.smtpPassInput.Value() != "t" {
		t.Fatalf("typing in the SMTP Password row: exit=%v value=%q", exit, next.smtpPassInput.Value())
	}
}

func TestAccountFormNeverRendersOrLogsTheSMTPPassword(t *testing.T) {
	am := NewAccountManager(nil)
	am.mode = amEdit
	am.focusField(amFieldSMTPPass)
	am.smtpPassInput.SetValue("smtp-secret-9")
	am.statusMsg = "TEST FAILED: smtp-secret-9 rejected"
	chrome := newManagerChrome(80, CatppuccinMocha, false)

	view := am.viewForm(80, 40, chrome)
	if !strings.Contains(view, "SMTP Password") {
		t.Fatalf("the account form has no SMTP Password row: %q", view)
	}
	if strings.Contains(view, "smtp-secret-9") {
		t.Fatalf("the rendered form shows the SMTP password: %q", view)
	}

	m := Model{keys: DefaultKeys, accountManager: am}
	next, _ := m.Update(AccountTestedMsg{Err: errors.New("login failed for smtp-secret-9")})
	m = next.(Model)
	if strings.Contains(m.accountManager.statusMsg, "smtp-secret-9") {
		t.Fatalf("test status leaks the SMTP password: %q", m.accountManager.statusMsg)
	}
}

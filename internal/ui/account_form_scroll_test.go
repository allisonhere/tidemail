package ui

import (
	"strings"
	"testing"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/x/ansi"

	"github.com/allisonhere/tidemail/internal/config"
)

const longPasswordCommand = "openssl enc -d -aes-256-cbc -pbkdf2 -in /home/someone/.config/tidemail/secrets/work-mail.enc -pass env:TIDEMAIL_KEY"

// accountFormRow returns the rendered form line holding label.
func accountFormRow(t *testing.T, am AccountManager, width int, label string) string {
	t.Helper()
	view := ansi.Strip(am.View(width, 80, BuildStyles(CatppuccinMocha, "compact", "square")))
	for _, line := range strings.Split(view, "\n") {
		if strings.Contains(line, label) {
			return line
		}
	}
	t.Fatalf("no %q row in:\n%s", label, view)
	return ""
}

// Typing past the end of the Password cmd field scrolls the text so the
// cursor stays in view (#240). The stored input, not just the render copy,
// has to know the field width for bubbles to scroll it.
func TestAccountFormTypingPastFieldWidthKeepsCursorVisible(t *testing.T) {
	acfg := config.AccountConfig{ID: "a", User: "me@example.com"}
	m := NewModel(nil, config.Config{Accounts: []config.AccountConfig{acfg}, Display: config.DefaultConfig().Display}, "", false)
	m.width, m.height = 80, 40
	m.accountManager = NewAccountManager(nil)
	m.accountManager.mode = amAdd
	m.accountManager.focusField(amFieldPassCmd)
	m.overlay = overlayAccountManager

	for _, r := range longPasswordCommand {
		next, _ := m.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{r}})
		m = next.(Model)
	}
	if got := m.accountManager.passCmdInput.Value(); got != longPasswordCommand {
		t.Fatalf("typed value = %q", got)
	}
	row := accountFormRow(t, m.accountManager, accountManagerOverlayWidth(m.width), "Password cmd")
	if !strings.Contains(row, "TIDEMAIL_KEY") || strings.Contains(row, "openssl") {
		t.Fatalf("typed text should scroll with the cursor: %q", row)
	}
}

// Moving the cursor back to the start scrolls the window back with it.
func TestAccountFormLongFieldScrollsBackToStart(t *testing.T) {
	am := NewAccountManager(nil)
	am.mode = amEdit
	am.populateFormFrom(config.AccountConfig{ID: "a", Provider: "Custom", User: "me@example.com", PasswordCommand: longPasswordCommand})
	am.focusField(amFieldPassCmd)
	am.SetWidth(74)

	if row := accountFormRow(t, am, 74, "Password cmd"); !strings.Contains(row, "TIDEMAIL_KEY") {
		t.Fatalf("a loaded command should show its end, where the cursor is: %q", row)
	}
	am, _, _ = am.Update(tea.KeyMsg{Type: tea.KeyHome}, DefaultKeys)
	if row := accountFormRow(t, am, 74, "Password cmd"); !strings.Contains(row, "openssl") || strings.Contains(row, "TIDEMAIL_KEY") {
		t.Fatalf("Home should scroll back to the start: %q", row)
	}
}

// The cursor block at the end of a full field fits inside the row.
func TestAccountFormLongFieldCursorCellIsNotClipped(t *testing.T) {
	am := NewAccountManager(nil)
	am.mode = amAdd
	am.passCmdInput.SetValue(longPasswordCommand)
	am.focusField(amFieldPassCmd)
	am.SetWidth(74)

	fieldW := accountFormFieldWidth(74)
	in := am.passCmdInput
	in.Prompt = "" // formInputRow drops the prompt
	if got := ansi.StringWidth(inputViewWithCursor(in, true)); got > fieldW {
		t.Fatalf("input view is %d cells, field is %d: cursor would be clipped", got, fieldW)
	}
}

// The identity editor's From field scrolls the same way.
func TestIdentityEditorLongFieldScrollsWithCursor(t *testing.T) {
	am := NewAccountManager(nil)
	am.mode = amIdentityEdit
	am.identityField = idFieldFrom
	long := "Someone With A Very Long Display Name Indeed <someone.with.a.long.address@subdomain.example.com>"
	am.idFromInput.SetValue(long)
	am.idFromInput.CursorEnd()
	_ = am.idFromInput.Focus()
	am.SetWidth(74)

	row := accountFormRow(t, am, 74, "From")
	if !strings.Contains(row, "example.com>") || strings.Contains(row, "Someone With") {
		t.Fatalf("identity From should scroll to the cursor: %q", row)
	}
}

// Settings text rows scroll with the cursor the same way: typing a browser
// command longer than its row keeps the end, where the cursor is, in view.
func TestSettingsTypingPastFieldWidthKeepsCursorVisible(t *testing.T) {
	acfg := config.AccountConfig{ID: "a", User: "me@example.com"}
	cfg := config.Config{Accounts: []config.AccountConfig{acfg}, Display: config.DefaultConfig().Display}
	m := NewModel(nil, cfg, "", false)
	m.width, m.height = 120, 40
	m.overlay = overlaySettings
	m.settings = newSettings(cfg, m.settingsUpdateState())
	m.settings.setFocusedPane(settingsPaneDetail)
	m.settings.activeSection = ssGeneral
	m.settings.focusedField = sfBrowser
	m.settings.browserInput.SetValue("")
	m.settings.startTextEdit()

	const command = "firefox --new-window --private-window --profile /home/someone/.mozilla/work-profile"
	for _, r := range command {
		next, _ := m.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{r}})
		m = next.(Model)
	}
	if got := m.settings.browserInput.Value(); got != command {
		t.Fatalf("typed value = %q", got)
	}
	var row string
	for _, line := range strings.Split(ansi.Strip(m.View()), "\n") {
		if strings.Contains(line, "Browser command") {
			row = line
		}
	}
	if !strings.Contains(row, "work-profile") || strings.Contains(row, "firefox") {
		t.Fatalf("typed text should scroll with the cursor: %q", row)
	}
}

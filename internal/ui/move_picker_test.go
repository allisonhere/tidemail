package ui

import (
	"strings"
	"testing"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"
	"github.com/charmbracelet/x/ansi"
	"github.com/muesli/termenv"

	"github.com/allisonhere/tidemail/internal/config"
	"github.com/allisonhere/tidemail/internal/db"
)

func TestBuildMoveEntriesUsesSameAccountAndExcludesSource(t *testing.T) {
	mailboxes := []db.Mailbox{
		{ID: 1, AccountID: 10, Name: "INBOX", Delimiter: "/"},
		{ID: 2, AccountID: 10, Name: "Archive", Delimiter: "/"},
		{ID: 3, AccountID: 20, Name: "Work", Delimiter: "/"},
	}

	entries := buildMoveEntries(mailboxes, 10, "", map[int64]bool{1: true})

	labels := moveEntryLabels(entries)
	if strings.Contains(labels, "INBOX") {
		t.Fatalf("expected source mailbox to be excluded, got %q", labels)
	}
	if strings.Contains(labels, "Work") {
		t.Fatalf("expected other account mailbox to be excluded, got %q", labels)
	}
	if !strings.Contains(labels, "Archive") {
		t.Fatalf("expected same-account target, got %q", labels)
	}
}

func TestFlatMovePickerKeepsPunctuationLiteral(t *testing.T) {
	mailboxes := []db.Mailbox{{ID: 1, AccountID: 10, Name: "INBOX"}, {ID: 2, AccountID: 10, Name: "INBOX.Receipts"}, {ID: 3, AccountID: 10, Name: "Work/Projects"}}
	entries := buildMoveEntries(mailboxes, 10, "", map[int64]bool{1: true})
	if got := moveEntryLabels(entries); !strings.Contains(got, "INBOX.Receipts") || !strings.Contains(got, "Work/Projects") {
		t.Fatalf("flat names were split: %q", got)
	}
	if got := moveDelimiter(mailboxes, 10, ""); got != "" {
		t.Fatalf("delimiter = %q", got)
	}
	if got := moveParentPath("Work/Projects", ""); got != "" {
		t.Fatalf("flat folder has parent %q", got)
	}
}

func TestBuildMoveEntriesAllowsNoselectParentNavigationOnly(t *testing.T) {
	mailboxes := []db.Mailbox{
		{ID: 1, AccountID: 10, Name: "INBOX", Delimiter: "/"},
		{ID: 2, AccountID: 10, Name: "Projects", Delimiter: "/", Flags: []string{"\\Noselect"}},
		{ID: 3, AccountID: 10, Name: "Projects/Client", Delimiter: "/"},
	}

	root := moveEntryLabels(buildMoveEntries(mailboxes, 10, "", map[int64]bool{1: true}))
	if !strings.Contains(root, "Projects") {
		t.Fatalf("expected noselect parent with children to be navigable, got %q", root)
	}

	entries := buildMoveEntries(mailboxes, 10, "Projects", map[int64]bool{1: true})
	labels := moveEntryLabels(entries)
	if strings.Contains(labels, "move here") {
		t.Fatalf("expected noselect current folder not to be confirmable, got %q", labels)
	}
	if !strings.Contains(labels, "Client") {
		t.Fatalf("expected child target under noselect parent, got %q", labels)
	}
}

func TestMoveKeyOpensMovePickerAndUpperMOpensAccountManager(t *testing.T) {
	m := movePickerTestModel()

	next, _ := m.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'m'}})
	moved := next.(Model)
	if moved.overlay != overlayMoveMessage {
		t.Fatalf("expected m to open move picker, got overlay %v", moved.overlay)
	}

	m = movePickerTestModel()
	next, _ = m.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'M'}})
	accounts := next.(Model)
	if accounts.overlay != overlayAccountManager {
		t.Fatalf("expected M to open account manager, got overlay %v", accounts.overlay)
	}
}

// The summary window's keys work in either case, and each says what it did.
func TestSummaryOverlayCopiesAndSaves(t *testing.T) {
	copied := ""
	previous := clipboardWriteCmd
	clipboardWriteCmd = func(text string) tea.Cmd {
		copied = text
		return func() tea.Msg { return ClipboardCopiedMsg{} }
	}
	t.Cleanup(func() { clipboardWriteCmd = previous })
	for key, want := range map[rune]string{'c': "copied to clipboard", 'C': "copied to clipboard", 'm': "saved → ", 'M': "saved → "} {
		m := movePickerTestModel()
		m.width, m.height = 110, 30
		m.cfg.AI.SavePath = t.TempDir()
		m.overlay = overlaySummary
		m.summaryMessage = db.Message{ID: 9, Subject: "Summary", Summary: "Done"}
		copied = ""

		next, cmd := m.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{key}})
		if cmd == nil {
			t.Fatalf("%c does nothing in the summary window", key)
		}
		next, _ = next.(Model).Update(cmd())
		m = next.(Model)
		if m.overlay != overlaySummary || !strings.Contains(m.View(), want) {
			t.Errorf("%c: overlay %v, no %q on screen", key, m.overlay, want)
		}
		if strings.HasPrefix(want, "copied") && copied != "Done" {
			t.Errorf("%c copied %q", key, copied)
		}
	}
}

func TestMovePickerRejectsMixedAccountSelection(t *testing.T) {
	m := movePickerTestModel()
	m.mailboxes = append(m.mailboxes, db.Mailbox{ID: 3, AccountID: 20, Name: "INBOX", Delimiter: "/"})
	m.messages = append(m.messages, db.Message{ID: 2, MailboxID: 3, Subject: "Work"})
	m.filteredMessages = m.messages
	m.selectedMessages = map[int64]bool{1: true, 2: true}

	next, _ := m.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'m'}})
	m = next.(Model)

	if m.overlay == overlayMoveMessage {
		t.Fatal("expected mixed-account move selection not to open picker")
	}
	if !strings.Contains(m.statusMsg, "one account") {
		t.Fatalf("expected mixed-account status, got %q", m.statusMsg)
	}
}

func TestMovePickerConfirmReturnsMoveCommandAndClearsOverlay(t *testing.T) {
	m := movePickerTestModel()
	m.openMovePicker([]db.Message{m.messages[0]})
	m.movePicker.currentPath = "Archive"
	m.refreshMovePickerEntries()

	next, cmd := m.Update(tea.KeyMsg{Type: tea.KeyEnter})
	m = next.(Model)

	if cmd == nil {
		t.Fatal("expected confirming move target to return command")
	}
	if m.overlay != overlayNone {
		t.Fatalf("expected move picker to close after confirm, got %v", m.overlay)
	}
}

func movePickerTestModel() Model {
	msg := db.Message{ID: 1, MailboxID: 1, UID: 11, Subject: "Hello"}
	m := Model{
		keys:             DefaultKeys,
		focused:          paneMessages,
		accounts:         []db.Account{{ID: 10, Name: "Personal"}},
		mailboxes:        []db.Mailbox{{ID: 1, AccountID: 10, Name: "INBOX", Delimiter: "/"}, {ID: 2, AccountID: 10, Name: "Archive", Delimiter: "/"}},
		messages:         []db.Message{msg},
		filteredMessages: []db.Message{msg},
		selectedMessages: make(map[int64]bool),
	}
	m.accountManager = m.newAccountManager()
	return m
}

func moveEntryLabels(entries []moveEntry) string {
	labels := make([]string, 0, len(entries))
	for _, entry := range entries {
		labels = append(labels, entry.label)
	}
	return strings.Join(labels, ",")
}

// Found driving a real mailbox: "Claude Test account / INBOX" wrapped onto two
// lines in a 74-column picker because the path was padded past its padding.
func TestMovePickerPathStaysOnOneLine(t *testing.T) {
	previous := lipgloss.ColorProfile()
	lipgloss.SetColorProfile(termenv.TrueColor)
	t.Cleanup(func() { lipgloss.SetColorProfile(previous) })
	m := NewModel(nil, config.DefaultConfig(), "dev", false)
	m.movePicker = movePicker{accountName: "Claude Test account", currentPath: "INBOX"}
	chrome := newManagerChrome(74, m.styles.Theme, false)
	view := ansi.Strip(m.renderMovePicker(74, 20, chrome))
	first := strings.Split(view, "\n")[0]
	if !strings.Contains(first, "Claude Test account / INBOX") {
		t.Fatalf("path line wrapped: first line %q", first)
	}
	for i, line := range strings.Split(view, "\n") {
		if w := lipgloss.Width(line); w != 74 {
			t.Fatalf("line %d is %d cells wide, want 74: %q", i, w, line)
		}
	}
}

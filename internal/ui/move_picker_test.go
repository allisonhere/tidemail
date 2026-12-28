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

// The picker lists folders as the sidebar does, at every level and before a
// filter is typed (#317).
func TestMovePickerFollowsTheSidebarOrder(t *testing.T) {
	folders := func(delimiter string, names ...string) []db.Mailbox {
		var out []db.Mailbox
		for i, name := range names {
			mb := db.Mailbox{ID: int64(i + 1), AccountID: 10, Delimiter: delimiter, Name: strings.TrimPrefix(name, "!")}
			if mb.Name != name {
				mb.Flags = []string{"\\Noselect"}
			}
			out = append(out, mb)
		}
		return out
	}
	for name, tc := range map[string]struct {
		mailboxes  []db.Mailbox
		order      map[string]int
		hidden     string
		inside     string
		tree, flat string
	}{
		"never reordered": {
			mailboxes: folders("/", "INBOX", "Alpha", "Zulu", "Trash", "Sent"),
			tree:      "Sent,Trash,Alpha,Zulu",
			flat:      "Sent,Trash,Alpha,Zulu",
		},
		"reordered, a new folder last": {
			mailboxes: folders("/", "INBOX", "Alpha", "Orders", "Photos", "Sent", "Brand new"),
			order:     map[string]int{"Photos": 10, "Orders": 20, "Sent": 30, "Alpha": 40},
			tree:      "Photos,Orders,Sent,Alpha,Brand new",
			flat:      "Photos,Orders,Sent,Alpha,Brand new",
		},
		"hidden folders stay listed": {
			mailboxes: folders("/", "INBOX", "Alpha", "Orders"),
			order:     map[string]int{"Orders": 10, "Alpha": 20},
			hidden:    "Orders",
			tree:      "Orders,Alpha",
			flat:      "Orders,Alpha",
		},
		"subfolders": {
			mailboxes: folders("/", "INBOX", "Work", "Work/A", "Work/B", "Work/C"),
			order:     map[string]int{"Work/C": 10, "Work/A": 20, "Work/B": 30},
			inside:    "Work",
			tree:      "move here,..,C,A,B",
			flat:      "Work,Work/C,Work/A,Work/B",
		},
		"everything under INBOX": {
			mailboxes: folders(".", "INBOX", "INBOX.Alpha", "INBOX.Zulu"),
			order:     map[string]int{"INBOX.Zulu": 10, "INBOX.Alpha": 20},
			inside:    "INBOX",
			tree:      "..,Zulu,Alpha",
			flat:      "INBOX.Zulu,INBOX.Alpha",
		},
		"a parent that holds no mail goes where its subfolders are": {
			mailboxes: folders("/", "INBOX", "Alpha", "!Work", "Work/Client"),
			order:     map[string]int{"Work/Client": 10, "Alpha": 20},
			tree:      "Work,Alpha",
			flat:      "Work/Client,Alpha",
		},
		"Gmail's own folders before labels": {
			mailboxes: folders("/", "INBOX", "Alpha", "Orders", "![Gmail]", "[Gmail]/All Mail", "[Gmail]/Trash"),
			order:     map[string]int{"Orders": 10, "Alpha": 20},
			tree:      "[Gmail],Orders,Alpha",
			flat:      "[Gmail]/All Mail,[Gmail]/Trash,Orders,Alpha",
		},
	} {
		t.Run(name, func(t *testing.T) {
			m := movePickerTestModel()
			m.mailboxes = append(tc.mailboxes, db.Mailbox{ID: 99, AccountID: 20, Name: "Elsewhere", Delimiter: "/"})
			prefs := map[string]db.MailboxPref{}
			for folder, order := range tc.order {
				prefs[folder] = db.MailboxPref{Order: order, Hidden: folder == tc.hidden}
			}
			m.mailboxPrefs = map[int64]map[string]db.MailboxPref{10: prefs}
			// What is open in the sidebar must not matter.
			m.collapsedSections = map[string]bool{"personal:10": true, "system:10": true, "folder:10:Work": true}
			m.openMovePicker(m.messages)
			m.movePicker.currentPath = tc.inside
			m.refreshMovePickerEntries()
			tree := strings.TrimPrefix(moveEntryLabels(m.movePicker.entries), "INBOX,")
			if tree != tc.tree {
				t.Errorf("tree = %s, want %s", tree, tc.tree)
			}
			m.refreshMoveFilterEntries()
			if flat := moveEntryLabels(m.movePicker.entries); flat != tc.flat {
				t.Errorf("filter list = %s, want %s", flat, tc.flat)
			}
		})
	}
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

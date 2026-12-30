package ui

import (
	"strings"
	"testing"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/x/ansi"

	"github.com/allisonhere/tidemail/internal/config"
	"github.com/allisonhere/tidemail/internal/db"
)

func TestHomeAndEndGoToTheEdges(t *testing.T) {
	home, end := tea.KeyMsg{Type: tea.KeyHome}, tea.KeyMsg{Type: tea.KeyEnd}
	press := func(m Model, k tea.KeyMsg) Model {
		next, _ := m.handleKey(k)
		return next.(Model)
	}
	m := shortcutTestModel(t, 'm')
	if m = press(m, end); m.messageCursor != 2 {
		t.Errorf("End in the list: row %d", m.messageCursor)
	}
	if m = press(m, home); m.messageCursor != 0 || m.focused != paneMessages {
		t.Errorf("Home in the list: row %d, pane %v", m.messageCursor, m.focused)
	}
	m = shortcutTestModel(t, 'f')
	if m = press(m, end); m.sidebarCursor != len(m.sidebarRows)-1 {
		t.Errorf("End in the folders: row %d of %d", m.sidebarCursor, len(m.sidebarRows))
	}
	if m = press(m, home); m.sidebarCursor != 0 {
		t.Errorf("Home in the folders: row %d", m.sidebarCursor)
	}
	for _, focusLine := range []bool{true, false} {
		m = shortcutTestModel(t, 'r')
		m.cfg.Display.FocusLine = focusLine
		if m = press(m, end); !m.viewport.AtBottom() || focusLine && m.contentFocusLine != m.contentLineCount-1 {
			t.Errorf("End in the message, focus line %v: at %d, line %d of %d", focusLine, m.viewport.YOffset, m.contentFocusLine, m.contentLineCount)
		}
		if m = press(m, home); m.viewport.YOffset != 0 {
			t.Errorf("Home in the message, focus line %v: at %d", focusLine, m.viewport.YOffset)
		}
	}
	// Nothing to move through is not a crash.
	empty := NewModel(nil, config.DefaultConfig(), "dev", false)
	for _, p := range []pane{paneAccounts, paneMessages, paneContent} {
		empty.focused = p
		press(press(empty, home), end)
	}
}

func TestJumpsGoWhereTheySay(t *testing.T) {
	row := func(m Model) string {
		r := m.sidebarRows[m.sidebarCursor]
		if mb := m.selectedMailbox(); mb != nil {
			return m.accountName(mb.AccountID) + "/" + mb.Name
		}
		return standingViewName(r.kind)
	}
	base := shortcutTestModel(t, 'm')
	// A second account, which is the default.
	other, err := base.db.AddAccount("", "Other", "")
	if err != nil {
		t.Fatal(err)
	}
	base.accounts = append(base.accounts, db.Account{ID: other, Name: "Other"})
	for _, name := range []string{"INBOX", "Deleted Items"} {
		id, err := base.db.UpsertMailbox(db.Mailbox{AccountID: other, Name: name})
		if err != nil {
			t.Fatal(err)
		}
		base.mailboxes = append(base.mailboxes, db.Mailbox{ID: id, AccountID: other, Name: name})
	}
	base.cfg.Accounts = append(base.cfg.Accounts, config.AccountConfig{ID: "other", Name: "Other"})
	base.cfg.SetDefaultAccount("other")
	base.rebuildSidebar()
	first := base.accounts[0].Name
	from := func(kind sidebarRowKind, folder string) Model {
		m := base
		for i, r := range m.sidebarRows {
			if folder == "" && r.kind == kind {
				m.sidebarCursor = i
			}
			if mb := m.mailboxByID(r.mailboxID); folder != "" && r.kind == rowKindMailbox && mb != nil && mb.Name == folder && m.accountName(mb.AccountID) == first {
				m.sidebarCursor = i
			}
		}
		return m
	}
	for name, tc := range map[string]struct {
		m          Model
		jump, want string
	}{
		"Inbox of the account you're in": {from(0, "Archive"), "GoInbox", first + "/INBOX"},
		"Trash of the account you're in": {from(0, "Archive"), "GoTrash", first + "/Trash"},
		"Inbox of the default account":   {from(rowKindUnified, ""), "GoInbox", "Other/INBOX"},
		"Trash of the default account":   {from(rowKindUnified, ""), "GoTrash", "Other/Deleted Items"},
		"Unified Inbox":                  {from(0, "Archive"), "GoUnified", "Unified Inbox"},
		"Waiting on Them":                {from(0, "Archive"), "GoWaiting", "Waiting on Them"},
	} {
		t.Run(name, func(t *testing.T) {
			next, _ := tc.m.executeCommand(tc.jump)
			if got := row(next.(Model)); got != tc.want {
				t.Errorf("went to %q, want %q", got, tc.want)
			}
		})
	}
	for id, want := range map[string]pane{"GoFolders": paneAccounts, "GoMessages": paneMessages, "GoReader": paneContent} {
		for _, start := range []pane{paneAccounts, paneMessages, paneContent} {
			m := base
			m.focused = start
			useShortcuts(t, &m, config.KeyOverrides{id: {"f4"}})
			if next, _ := m.handleKey(tea.KeyMsg{Type: tea.KeyF4}); next.(Model).focused != want {
				t.Errorf("%s from %v went to %v", id, start, next.(Model).focused)
			}
		}
	}
}

func TestShortcutWithoutADefaultKeyIsNotAProblem(t *testing.T) {
	m := scAt(t, "GoInbox")
	m.width, m.height = 126, 40
	view := ansi.Strip(m.box())
	if !strings.Contains(view, "not set") || strings.Contains(view, "no key") || !strings.Contains(view, "give it a key") {
		t.Errorf("an unset jump:\n%s", view)
	}
	if n, without := m.changes(); n != 0 || without != 0 {
		t.Errorf("%d changed, %d without a key", n, without)
	}
	set := scPress(t, m, tea.KeyMsg{Type: tea.KeyEnter}, tea.KeyMsg{Type: tea.KeyF4})
	set.width, set.height = 126, 40
	if set.keysOf("GoInbox") != "f4" || !strings.Contains(ansi.Strip(set.box()), "was not set") {
		t.Errorf("after setting it: %s", set.keysOf("GoInbox"))
	}
	set.fresh = false
	if back := scPress(t, set, tea.KeyMsg{Type: tea.KeyBackspace}); back.keysOf("GoInbox") != "" || !strings.Contains(back.toast, "not set") {
		t.Errorf("going back: %q, %q", back.keysOf("GoInbox"), back.toast)
	}
}

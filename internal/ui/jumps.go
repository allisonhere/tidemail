package ui

import (
	"slices"
	"strings"

	tea "github.com/charmbracelet/bubbletea"

	"github.com/allisonhere/tidemail/internal/db"
)

// Jumps go somewhere in one step. All of them are in the command palette; only
// the top and the bottom have a key of their own (Home, End) until the user
// gives the others one.

// jumpTitles names the jumps for the command palette, by shortcut name.
var jumpTitles = []struct{ id, title string }{
	{"GoTop", "Go to the top"},
	{"GoBottom", "Go to the bottom"},
	{"GoFolders", "Go to the folder list"},
	{"GoMessages", "Go to the message list"},
	{"GoReader", "Go to the open message"},
	{"GoInbox", "Go to Inbox"},
	{"GoUnified", "Go to Unified Inbox"},
	{"GoWaiting", "Go to Waiting on Them"},
	{"GoTrash", "Go to Trash"},
}

func isJump(id string) bool {
	return slices.ContainsFunc(jumpTitles, func(j struct{ id, title string }) bool { return j.id == id })
}

func (m Model) jump(id string) (tea.Model, tea.Cmd) {
	switch id {
	case "GoTop":
		return m.goToEnd(-1)
	case "GoBottom":
		return m.goToEnd(1)
	case "GoFolders":
		return m.focusPane(paneAccounts)
	case "GoMessages":
		return m.focusPane(paneMessages)
	case "GoReader":
		// By way of the list, which is what opens the message.
		next, first := m.focusPane(paneMessages)
		next, second := next.(Model).focusPane(paneContent)
		return next, tea.Batch(first, second)
	case "GoUnified":
		return m.goToView(rowKindUnified)
	case "GoWaiting":
		if !slices.ContainsFunc(m.sidebarRows, func(r sidebarRow) bool { return r.kind == rowKindWaiting }) {
			m.setStatus("Waiting on Them is turned off in Settings → Display", false)
			return m, m.clearStatusCmd()
		}
		return m.goToView(rowKindWaiting)
	case "GoInbox":
		return m.goToAccountFolder("Inbox", func(mb db.Mailbox) bool { return strings.EqualFold(mb.Name, "INBOX") })
	case "GoTrash":
		if m.db != nil {
			if trash, err := m.db.FindTrashMailbox(m.jumpAccount()); err == nil {
				return m.goToMailbox(trash.ID)
			}
		}
		return m.goToAccountFolder("Trash", db.InTrash)
	}
	return m, nil
}

// goToEnd goes to the first (dir < 0) or last row of the focused pane.
func (m Model) goToEnd(dir int) (tea.Model, tea.Cmd) {
	switch m.focused {
	case paneAccounts:
		if dir < 0 {
			return m.selectSidebarRow(0)
		}
		return m.selectSidebarRow(len(m.sidebarRows) - 1)
	case paneMessages:
		last := m.activeMessageRowCount() - 1
		if m.selectedDraftsMailbox() {
			last = len(m.drafts) - 1
		}
		switch {
		case dir < 0:
			return m.selectMessageRow(0)
		case last >= 0 && m.messageCursor == last:
			return m.handleDown() // as Down there: load older mail
		}
		return m.selectMessageRow(last)
	}
	if !m.cfg.Display.FocusLine {
		m.clearContentLinkSelection()
		if dir < 0 {
			m.viewport.GotoTop()
		} else {
			m.viewport.GotoBottom()
		}
		m.reconcileContentFocus(dir)
		return m, nil
	}
	// Put the highlight on the outermost line that takes it. Stepping on from
	// there goes no further, but scrolls and picks up a link as a step does.
	line := slices.Index(m.contentFocusable, true)
	if dir > 0 {
		for i, ok := range m.contentFocusable {
			if ok {
				line = i
			}
		}
	}
	if line >= 0 {
		m.contentFocusPending = false
		m.contentFocusLine = line
	}
	m.moveContentFocusLine(dir)
	return m, nil
}

// jumpAccount is the account whose Inbox and Trash are meant: that of the
// selected folder, or else the default account.
func (m Model) jumpAccount() int64 {
	if m.sidebarCursor >= 0 && m.sidebarCursor < len(m.sidebarRows) {
		row := m.sidebarRows[m.sidebarCursor]
		if row.accountID != 0 {
			return row.accountID
		}
		if mb := m.selectedMailbox(); mb != nil {
			return mb.AccountID
		}
	}
	if acc, ok := m.defaultAccountRow(); ok {
		return acc.ID
	}
	if len(m.accounts) > 0 {
		return m.accounts[0].ID
	}
	return 0
}

func (m Model) goToAccountFolder(name string, is func(db.Mailbox) bool) (tea.Model, tea.Cmd) {
	account := m.jumpAccount()
	for _, mb := range m.mailboxes {
		if mb.AccountID == account && is(mb) {
			return m.goToMailbox(mb.ID)
		}
	}
	m.setStatus("this account has no "+name+" folder", false)
	return m, m.clearStatusCmd()
}

// jumpHelp lists the jumps with the keys the user gave them.
func jumpHelp(keys KeyMap) string {
	var parts []string
	for _, jump := range []struct {
		name string
		key  string
	}{
		{"folder list", keyText(keys.GoFolders)}, {"message list", keyText(keys.GoMessages)}, {"open message", keyText(keys.GoReader)},
		{"Inbox", keyText(keys.GoInbox)}, {"Unified Inbox", keyText(keys.GoUnified)}, {"Waiting on Them", keyText(keys.GoWaiting)}, {"Trash", keyText(keys.GoTrash)},
	} {
		if jump.key == noKeyLabel {
			parts = append(parts, jump.name)
		} else {
			parts = append(parts, jump.key+" "+jump.name)
		}
	}
	return "go straight to: " + strings.Join(parts, ", ") + "; all in the command palette, and Keyboard shortcuts gives them keys"
}

package ui

import (
	"fmt"

	tea "github.com/charmbracelet/bubbletea"
)

// pendingMarkAllRead is what the mark-all-read prompt is about to change.
type pendingMarkAllRead struct {
	MailboxIDs []int64
	Where      string // "Test / Inbox", or "every folder of Test"
	Unread     int64
}

// requestMarkAllRead is R / ctrl+x: it names the sidebar folder (or every folder
// of the sidebar account) and how much unread mail that is, and asks first.
// Marking read on the server can't be undone, and R is reply-all in other mail
// clients, so it never acts straight away.
func (m Model) requestMarkAllRead() (tea.Model, tea.Cmd) {
	var p pendingMarkAllRead
	if mailbox := m.selectedMailbox(); mailbox != nil {
		p = pendingMarkAllRead{
			MailboxIDs: []int64{mailbox.ID},
			Where:      m.accountName(mailbox.AccountID) + " / " + mailboxLabel(*mailbox),
			Unread:     mailbox.UnreadCount,
		}
	} else if accountID, ok := m.selectedAccountID(); ok {
		p.Where = "every folder of " + m.accountName(accountID)
		for _, mb := range m.mailboxes {
			if mb.AccountID == accountID {
				p.MailboxIDs = append(p.MailboxIDs, mb.ID)
				p.Unread += mb.UnreadCount
			}
		}
	} else {
		m.setStatus("mark all read: pick a folder or account in the sidebar first", false)
		return m, m.clearStatusCmd()
	}
	if p.Unread <= 0 {
		m.setStatus("nothing unread in "+p.Where, false)
		return m, m.clearStatusCmd()
	}
	m.pendingMarkAllRead = p
	m.overlay = overlayMarkAllReadConfirm
	return m, nil
}

func (m Model) handleMarkAllReadConfirmKey(msg tea.KeyMsg) (tea.Model, tea.Cmd) {
	switch {
	case keyMatches(msg, m.keys.Yes), keyMatches(msg, m.keys.Confirm):
		p := m.pendingMarkAllRead
		m.pendingMarkAllRead = pendingMarkAllRead{}
		m.overlay = overlayNone
		return m, m.markMailboxesReadCmd(p.MailboxIDs)
	case keyMatches(msg, m.keys.No), keyMatches(msg, m.keys.Cancel):
		m.pendingMarkAllRead = pendingMarkAllRead{}
		m.overlay = overlayNone
	}
	return m, nil
}

// markAllReadConfirmText is the question the prompt asks.
func (m Model) markAllReadConfirmText() string {
	p := m.pendingMarkAllRead
	noun := "messages"
	if p.Unread == 1 {
		noun = "message"
	}
	return fmt.Sprintf("Mark %d unread %s in %s as read?\n\nThis changes them on the server and can't be undone.",
		p.Unread, noun, p.Where)
}

// markedAllReadStatus says what a finished mark-all-read changed.
func (m Model) markedAllReadStatus(mailboxIDs []int64) string {
	if len(mailboxIDs) == 1 {
		if mb := m.mailboxByID(mailboxIDs[0]); mb != nil {
			return "marked all read in " + m.accountName(mb.AccountID) + " / " + mailboxLabel(*mb)
		}
	}
	return fmt.Sprintf("marked all read in %d folders", len(mailboxIDs))
}

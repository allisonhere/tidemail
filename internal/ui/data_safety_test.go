package ui

import (
	"strings"
	"testing"

	"github.com/allisonhere/tidemail/internal/db"
	tea "github.com/charmbracelet/bubbletea"
)

// removeTrashForTest takes the fixture's Trash folder away.
func removeTrashForTest(t *testing.T, f *undoTestFixture) {
	t.Helper()
	kept := f.model.mailboxes[:0]
	for _, mb := range f.model.mailboxes {
		if mb.Name == "Trash" {
			if err := f.database.DeleteMailbox(mb.ID); err != nil {
				t.Fatal(err)
			}
			continue
		}
		kept = append(kept, mb)
	}
	f.model.mailboxes = kept
}

func TestDeleteWithoutTrashAsksBeforeDeletingForGood(t *testing.T) {
	f := newUndoTestFixture(t, 1)
	removeTrashForTest(t, &f)
	m := f.model
	m.focused = paneMessages

	m, _ = pressKey(m, runeKey('d'))
	if m.overlay != overlayPermanentDeleteConfirm || len(m.pendingDestructiveActions) != 0 {
		t.Fatalf("d without a Trash folder must ask first: overlay=%v pending=%d", m.overlay, len(m.pendingDestructiveActions))
	}
	if len(m.pendingNoTrashAccounts) != 1 || !strings.Contains(noTrashExplanation(m.pendingNoTrashAccounts), "no Trash folder") {
		t.Fatalf("prompt does not say why it asks: %v", m.pendingNoTrashAccounts)
	}
	m.width, m.height = 120, 40
	if view := m.View(); !strings.Contains(view, "delete forever?") || !strings.Contains(view, "Trash") {
		t.Fatalf("prompt not shown:\n%s", view)
	}

	m, _ = pressKey(m, tea.KeyMsg{Type: tea.KeyEsc})
	if m.overlay != overlayNone || len(m.pendingDestructiveActions) != 0 || len(m.filteredMessages) != 1 {
		t.Fatal("cancel must leave the message alone")
	}

	m, _ = pressKey(m, runeKey('d'))
	m, _ = pressKey(m, runeKey('y'))
	if len(m.pendingDestructiveActions) != 1 {
		t.Fatal("confirming must schedule the delete")
	}
	if entry := m.pendingDestructiveActions[0].Entries[0]; entry.Target.ID != 0 {
		t.Fatalf("with no Trash the delete is in place, got target %+v", entry.Target)
	}
}

func TestDeleteWithTrashDoesNotAsk(t *testing.T) {
	f := newUndoTestFixture(t, 1)
	m := f.model
	m.focused = paneMessages
	m, _ = pressKey(m, runeKey('d'))
	if m.overlay != overlayNone || len(m.pendingDestructiveActions) != 1 {
		t.Fatalf("a delete into Trash goes at once: overlay=%v pending=%d", m.overlay, len(m.pendingDestructiveActions))
	}
}

func markAllReadModel(t *testing.T) undoTestFixture {
	t.Helper()
	f := newUndoTestFixture(t, 3)
	f.model.focused = paneMessages
	f.model.sidebarRows = []sidebarRow{{kind: rowKindMailbox, accountID: f.source.AccountID, mailboxID: f.source.ID}}
	f.model.sidebarCursor = 0
	return f
}

func TestMarkAllReadAsksAndNamesTheFolder(t *testing.T) {
	f := markAllReadModel(t)
	m := f.model

	m, cmd := pressKey(m, runeKey('R'))
	if cmd != nil || m.overlay != overlayMarkAllReadConfirm {
		t.Fatalf("R must ask first, from the message list too: overlay=%v", m.overlay)
	}
	if text := m.markAllReadConfirmText(); !strings.Contains(text, "Mark 3 unread messages in") || !strings.Contains(text, "/ INBOX") {
		t.Fatalf("prompt must name the count and the folder: %q", text)
	}
	m.width, m.height = 120, 40
	if view := m.View(); !strings.Contains(view, "mark all read?") {
		t.Fatalf("prompt not shown:\n%s", view)
	}

	m, cmd = pressKey(m, tea.KeyMsg{Type: tea.KeyEsc})
	if cmd != nil || m.overlay != overlayNone {
		t.Fatal("cancel must not mark anything")
	}

	m, _ = pressKey(m, runeKey('R'))
	m, cmd = pressKey(m, tea.KeyMsg{Type: tea.KeyEnter})
	if cmd == nil {
		t.Fatal("confirming must start marking read")
	}
	result, ok := cmd().(MailboxReadUpdatedMsg)
	if !ok || result.Err != nil {
		t.Fatalf("mark read result: %+v", result)
	}
	next, _ := m.Update(result)
	m = next.(Model)
	if !strings.Contains(m.statusMsg, "marked all read in") {
		t.Fatalf("success must be reported, got %q", m.statusMsg)
	}
}

func TestMarkAllReadExplainsWhenThereIsNothingToDo(t *testing.T) {
	f := markAllReadModel(t)
	m := f.model
	m.mailboxes[0].UnreadCount = 0
	m, _ = pressKey(m, runeKey('R'))
	if m.overlay != overlayNone || !strings.Contains(m.statusMsg, "nothing unread") {
		t.Fatalf("nothing unread: overlay=%v status=%q", m.overlay, m.statusMsg)
	}

	m.sidebarRows = nil // a virtual view such as Unified Inbox
	m, _ = pressKey(m, runeKey('R'))
	if m.overlay != overlayNone || !strings.Contains(m.statusMsg, "pick a folder or account") {
		t.Fatalf("no folder: overlay=%v status=%q", m.overlay, m.statusMsg)
	}
}

func TestReaderActsOnTheOpenMessageNotTheSelection(t *testing.T) {
	f := newUndoTestFixture(t, 3)
	m := f.model
	open := m.filteredMessages[2]
	m.selectedMessages = map[int64]bool{m.filteredMessages[0].ID: true, m.filteredMessages[1].ID: true}
	m.contentMessageID = open.ID
	m.focused = paneContent

	m, _ = pressKey(m, runeKey('a'))
	if len(m.pendingDestructiveActions) != 1 {
		t.Fatal("archive from the reader must schedule")
	}
	entries := m.pendingDestructiveActions[0].Entries
	if len(entries) != 1 || entries[0].Message.ID != open.ID {
		t.Fatalf("archive from the reader must take only the open message, got %d entries", len(entries))
	}
	if len(m.selectedMessages) != 2 {
		t.Fatalf("the list selection must survive, got %v", m.selectedMessages)
	}
}

func TestDraftDeleteAsksFirst(t *testing.T) {
	f := newUndoTestFixture(t, 1)
	m := f.model
	m.focused = paneMessages
	m.mailboxes = append(m.mailboxes, db.Mailbox{ID: 9999, AccountID: f.source.AccountID, Name: "Drafts", Flags: []string{`\Drafts`}})
	m.sidebarRows = []sidebarRow{{kind: rowKindMailbox, accountID: f.source.AccountID, mailboxID: 9999}}
	m.sidebarCursor = 0
	m.drafts = []db.Draft{{ID: 41, Subject: "Plans"}, {ID: 42, Subject: "Other"}}
	m.messageCursor = 0

	m, cmd := pressKey(m, runeKey('d'))
	if cmd != nil || m.overlay != overlayDraftDeleteConfirm || len(m.drafts) != 2 {
		t.Fatalf("d on a draft must ask first: overlay=%v drafts=%d", m.overlay, len(m.drafts))
	}
	if text := m.draftDeleteConfirmText(60); !strings.Contains(text, `"Plans"`) {
		t.Fatalf("prompt must name the draft: %q", text)
	}
	m, _ = pressKey(m, tea.KeyMsg{Type: tea.KeyEsc})
	if m.overlay != overlayNone || len(m.drafts) != 2 {
		t.Fatal("cancel must keep the draft")
	}
	m, _ = pressKey(m, runeKey('d'))
	m, cmd = pressKey(m, runeKey('y'))
	if cmd == nil || len(m.drafts) != 1 || m.drafts[0].ID != 42 {
		t.Fatalf("confirm must delete the draft: drafts=%+v", m.drafts)
	}
}

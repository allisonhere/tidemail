package ui

import (
	"strings"
	"testing"

	"github.com/allisonhere/tidemail/internal/db"
	tea "github.com/charmbracelet/bubbletea"
)

// addTrashForTest gives the fixture's account a Trash folder.
func addTrashForTest(t *testing.T, f *undoTestFixture, name string) db.Mailbox {
	t.Helper()
	id, err := f.database.UpsertMailbox(db.Mailbox{AccountID: f.source.AccountID, Name: name, Flags: []string{`\Trash`}})
	if err != nil {
		t.Fatal(err)
	}
	trash := db.Mailbox{ID: id, AccountID: f.source.AccountID, Name: name, Flags: []string{`\Trash`}}
	f.model.mailboxes = append(f.model.mailboxes, trash)
	return trash
}

func withMessageID(f undoTestFixture, id string) []db.Message {
	msgs := append([]db.Message(nil), f.messages...)
	for i := range msgs {
		msgs[i].MessageID = id
	}
	return msgs
}

func TestDeleteForeverSkipsTrashOnOrdinaryIMAP(t *testing.T) {
	f := newUndoTestFixture(t, 1)
	trash := addTrashForTest(t, &f, "Trash")
	m := f.model
	m.cfg.Accounts[0].IMAPHost = "imap.example.test"

	m.scheduleDeleteForever(f.messages)
	entry := m.pendingDestructiveActions[0].Entries[0]
	if !entry.Forever || entry.Target.ID != 0 || entry.PurgeTrash != "" {
		t.Fatalf("forever delete must expunge in place, got %+v", entry)
	}
	if got := m.destructiveUndoPrompt(); !strings.Contains(got, "delete forever pending") {
		t.Fatalf("undo prompt %q does not say the delete is permanent", got)
	}

	m.undoLatestDestructive()
	m.scheduleDelete(f.messages)
	if entry := m.pendingDestructiveActions[0].Entries[0]; entry.Forever || entry.Target.ID != trash.ID {
		t.Fatalf("plain delete must still go through Trash, got %+v", entry)
	}
}

func TestDeleteForeverOnGmailGoesThroughTrashAndIsErasedThere(t *testing.T) {
	f := newUndoTestFixture(t, 1)
	addTrashForTest(t, &f, "[Gmail]/Trash")
	m := f.model
	m.cfg.Accounts[0].IMAPHost = "imap.gmail.com"

	m.scheduleDeleteForever(withMessageID(f, "<a@example.test>"))
	entry := m.pendingDestructiveActions[0].Entries[0]
	if entry.PurgeTrash != "[Gmail]/Trash" || entry.Target.ID != 0 {
		t.Fatalf("Gmail forever delete must purge through its Trash, got %+v", entry)
	}
}

func TestDeleteForeverOnGmailRefusesMessageWithoutMessageID(t *testing.T) {
	f := newUndoTestFixture(t, 1)
	addTrashForTest(t, &f, "[Gmail]/Trash")
	m := f.model
	m.cfg.Accounts[0].IMAPHost = "imap.gmail.com"

	m.scheduleDeleteForever(f.messages)
	if len(m.pendingDestructiveActions) != 0 {
		t.Fatalf("a message that cannot be found again in Trash must not be scheduled: %+v", m.pendingDestructiveActions)
	}
	if len(m.filteredMessages) != 1 {
		t.Fatal("the refused message must stay visible")
	}
}

func TestDeleteForeverKeyAsksAndOnlyYConfirms(t *testing.T) {
	f := newUndoTestFixture(t, 1)
	m := f.model
	m.focused = paneMessages
	alt := tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'d'}, Alt: true}

	next, _ := m.handleKey(alt)
	m = next.(Model)
	if m.overlay != overlayPermanentDeleteConfirm || len(m.pendingDestructiveActions) != 0 {
		t.Fatalf("alt+d must only open the prompt: overlay=%v pending=%d", m.overlay, len(m.pendingDestructiveActions))
	}

	next, _ = m.handleKey(tea.KeyMsg{Type: tea.KeyEnter})
	m = next.(Model)
	if m.overlay != overlayPermanentDeleteConfirm || len(m.pendingDestructiveActions) != 0 {
		t.Fatal("Enter must not confirm a permanent delete")
	}

	next, _ = m.handleKey(tea.KeyMsg{Type: tea.KeyEsc})
	m = next.(Model)
	if m.overlay != overlayNone || len(m.pendingDestructiveActions) != 0 || len(m.filteredMessages) != 1 {
		t.Fatal("Esc must cancel without deleting")
	}

	next, _ = m.handleKey(alt)
	m = next.(Model)
	next, _ = m.handleKey(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'y'}})
	m = next.(Model)
	if m.overlay != overlayNone || len(m.pendingDestructiveActions) != 1 || !m.pendingDestructiveActions[0].Entries[0].Forever {
		t.Fatalf("y must schedule the forever delete: overlay=%v pending=%+v", m.overlay, m.pendingDestructiveActions)
	}
}

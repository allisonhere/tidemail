package ui

import (
	"testing"
	"time"

	"github.com/allisonhere/tidemail/internal/config"
	"github.com/allisonhere/tidemail/internal/db"
	tea "github.com/charmbracelet/bubbletea"
)

type copiesFixture struct {
	model                                Model
	first, second, reply, retitled, last db.Message
	noID1, noID2                         db.Message
}

// newCopiesFixture opens the Unified Inbox on an email held by two accounts,
// with a reply to it, a message reusing its Message-ID under another subject, and
// two messages without a Message-ID.
func newCopiesFixture(t *testing.T, threaded bool) copiesFixture {
	t.Helper()
	database, err := db.OpenPath(t.TempDir() + "/mail.db")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { database.Close() })
	cfg := config.DefaultConfig()
	cfg.Display.ThreadedConversations = threaded
	cfg.Display.UnreadFirst = false
	var boxes []int64
	for _, name := range []string{"one", "two"} {
		accountID, err := database.AddAccount("", name, "")
		if err != nil {
			t.Fatal(err)
		}
		cfg.Accounts = append(cfg.Accounts, config.AccountConfig{Name: name})
		for _, mb := range []db.Mailbox{{Name: "INBOX"}, {Name: "Archive", Flags: []string{"\\Archive"}}, {Name: "Trash", Flags: []string{"\\Trash"}}} {
			mb.AccountID = accountID
			id, err := database.UpsertMailbox(mb)
			if err != nil {
				t.Fatal(err)
			}
			if mb.Name == "INBOX" {
				boxes = append(boxes, id)
			}
		}
	}
	m := NewModel(database, cfg, "dev", false)
	if m.accounts, err = database.ListAccounts(); err != nil {
		t.Fatal(err)
	}
	for _, account := range m.accounts {
		mailboxes, err := database.ListMailboxes(account.ID)
		if err != nil {
			t.Fatal(err)
		}
		m.mailboxes = append(m.mailboxes, mailboxes...)
	}
	m.rebuildSidebar()
	for i, row := range m.sidebarRows {
		if row.kind == rowKindUnified {
			m.sidebarCursor = i
		}
	}
	if !m.selectedUnifiedInbox() {
		t.Fatal("Unified Inbox is not selected")
	}
	m.focused = paneMessages
	now := time.Now()
	mk := func(id, box int64, key, subject string, age time.Duration) db.Message {
		return db.Message{ID: id, MailboxID: box, UID: uint32(id), MessageID: key, From: "a@x", Subject: subject, Date: now.Add(-age)}
	}
	f := copiesFixture{
		first:    mk(901, boxes[0], "<dup@x>", "Stale", time.Hour),
		second:   mk(902, boxes[1], "dup@x", "Stale", time.Hour),
		reply:    mk(903, boxes[0], "re@x", "Re: Stale", 30*time.Minute),
		retitled: mk(904, boxes[0], "dup@x", "Something else", 2*time.Hour),
		noID1:    mk(905, boxes[0], "", "Backup", 3*time.Hour),
		noID2:    mk(906, boxes[1], "", "Backup", 3*time.Hour),
		last:     mk(907, boxes[0], "z@x", "Last", 4*time.Hour),
	}
	f.reply.InReplyTo = "<dup@x>"
	f.model = m
	return f
}

func (f *copiesFixture) show(t *testing.T, cursorID int64, msgs ...db.Message) {
	t.Helper()
	f.model.messages = msgs
	f.model.applyFilter()
	idx := f.model.indexOfFilteredMessage(cursorID)
	if idx < 0 {
		t.Fatalf("message %d is not a row", cursorID)
	}
	f.model.messageCursor = idx
}

func (f *copiesFixture) press(r rune) {
	next, _ := f.model.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{r}})
	f.model = next.(Model)
}

func (f *copiesFixture) pendingIDs() map[int64]bool {
	ids := make(map[int64]bool)
	for _, action := range f.model.pendingDestructiveActions {
		for _, entry := range action.Entries {
			ids[entry.Message.ID] = true
		}
	}
	return ids
}

func TestUnifiedDeleteAndArchiveClearEveryCopy(t *testing.T) {
	for _, threaded := range []bool{true, false} {
		for _, key := range []rune{'d', 'a'} {
			f := newCopiesFixture(t, threaded)
			// Grouped copies share one row, so the cursor is on whichever leads it.
			f.show(t, f.last.ID, f.second, f.first, f.last)
			f.model.messageCursor = 0
			f.press(key)
			if ids := f.pendingIDs(); len(ids) != 2 || !ids[f.first.ID] || !ids[f.second.ID] {
				t.Fatalf("threaded=%v key=%c acted on %v, want both copies", threaded, key, ids)
			}
			if len(f.model.pendingDestructiveActions) != 1 {
				t.Fatal("copies must share one undo")
			}
			for _, entry := range f.model.pendingDestructiveActions[0].Entries {
				if entry.Target.AccountID != entry.Source.AccountID {
					t.Fatal("a copy must stay in its own account")
				}
			}
			if cur := f.model.currentRowMessage(); cur == nil || cur.ID != f.last.ID || len(f.model.filteredMessages) != 1 {
				t.Fatalf("threaded=%v key=%c left the email in the list", threaded, key)
			}
			f.model.undoLatestDestructive()
			if len(f.model.filteredMessages) != 3 {
				t.Fatal("undo must restore every copy")
			}
		}
	}
}

func TestUnifiedDeleteLeavesOtherMail(t *testing.T) {
	f := newCopiesFixture(t, false)
	f.show(t, f.first.ID, f.reply, f.first, f.second, f.retitled)
	f.press('d')
	if ids := f.pendingIDs(); len(ids) != 2 || ids[f.reply.ID] || ids[f.retitled.ID] {
		t.Fatalf("acted on %v, want only the two copies", ids)
	}

	f = newCopiesFixture(t, false)
	f.show(t, f.noID1.ID, f.noID1, f.noID2)
	f.press('d')
	if ids := f.pendingIDs(); len(ids) != 1 {
		t.Fatalf("acted on %v, mail without a Message-ID has no known copies", ids)
	}
}

func TestCopiesOnlyJoinInMixedViews(t *testing.T) {
	f := newCopiesFixture(t, false)
	f.show(t, f.first.ID, f.first, f.second)
	one := []db.Message{f.first}
	f.model.searchMode = true
	if got := f.model.withMixedViewCopies(one); len(got) != 1 {
		t.Fatal("search results must act on the selected email only")
	}
	f.model.searchMode = false
	f.model.cursorToMailbox(f.first.MailboxID)
	if got := f.model.withMixedViewCopies(one); len(got) != 1 {
		t.Fatal("a single folder must act on the selected email only")
	}
}

func TestGmailAccountContributesOneCopy(t *testing.T) {
	f := newCopiesFixture(t, false)
	for i := range f.model.cfg.Accounts {
		f.model.cfg.Accounts[i].Provider = "Gmail"
	}
	label := f.first
	label.ID, label.UID = 910, 910
	f.show(t, f.first.ID, f.first, label, f.second)
	got := f.model.withMixedViewCopies([]db.Message{f.first})
	if len(got) != 2 || got[1].ID != f.second.ID {
		t.Fatalf("got %d messages, want the other account's copy and not the label's", len(got))
	}
}

func TestBulkDeleteConfirmCountsCopies(t *testing.T) {
	f := newCopiesFixture(t, false)
	f.show(t, f.first.ID, f.first, f.second, f.last)
	f.model.selectedMessages = map[int64]bool{f.first.ID: true, f.last.ID: true}
	f.press('d')
	if f.model.overlay != overlayBulkDeleteConfirm || len(f.model.pendingBulkDelete) != 3 {
		t.Fatalf("confirmation covers %d messages, want 3", len(f.model.pendingBulkDelete))
	}
}

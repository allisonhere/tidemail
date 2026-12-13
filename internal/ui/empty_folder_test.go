package ui

import (
	"strings"
	"testing"

	tea "github.com/charmbracelet/bubbletea"

	"github.com/allisonhere/tidemail/internal/db"
)

// emptyFolderModel adds Trash (marked \Trash) and Junk (by name) to the folder
// fixture, with n messages in Trash. The account has no server, so the cache
// is what gets counted and emptied.
func emptyFolderModel(t *testing.T, n int) (Model, *db.DB, int64) {
	t.Helper()
	m, database, accountID := folderManageModel(t)
	for _, mb := range []db.Mailbox{{Name: "Trash", Flags: []string{`\Trash`}}, {Name: "Junk"}} {
		mb.AccountID, mb.Delimiter = accountID, "/"
		if _, err := database.UpsertMailbox(mb); err != nil {
			t.Fatal(err)
		}
	}
	next, _ := m.Update(AccountsLoadedMsg{
		Accounts:  []db.Account{{ID: accountID, Name: "Personal"}},
		Mailboxes: mustListMailboxes(t, database, accountID),
	})
	m = next.(Model)
	trash := mailboxIDByName(t, m, "Trash")
	for i := 1; i <= n; i++ {
		if err := database.UpsertMessage(db.Message{MailboxID: trash, UID: uint32(i), Subject: "old"}); err != nil {
			t.Fatal(err)
		}
	}
	if err := database.UpsertMessage(db.Message{MailboxID: mailboxIDByName(t, m, "INBOX"), UID: 1, Subject: "keep"}); err != nil {
		t.Fatal(err)
	}
	return m, database, accountID
}

func contextLabels(m Model) []string {
	var out []string
	for _, it := range m.sidebarContextItems() {
		out = append(out, it.label)
	}
	return out
}

func TestEmptyIsOfferedOnlyOnTrashAndJunk(t *testing.T) {
	m, _, _ := emptyFolderModel(t, 0)
	for name, want := range map[string]string{"Trash": "Empty Trash…", "Junk": "Empty Junk…", "INBOX": "", "Work": "", "Sent": ""} {
		cursorOnMailbox(t, &m, mailboxIDByName(t, m, name))
		labels := contextLabels(m)
		last := labels[len(labels)-1]
		if want == "" {
			if strings.HasPrefix(last, "Empty") {
				t.Errorf("%s offers %q", name, last)
			}
			if next, _ := m.executeCommand("empty-folder"); next.(Model).overlay == overlayEmptyFolderConfirm {
				t.Errorf("%s can be emptied from the palette", name)
			}
			continue
		}
		if last != want {
			t.Errorf("%s: last menu entry %q, want %q after the folder's own entries", name, last, want)
		}
	}
}

func TestEmptyTrashCountsConfirmsAndDeletes(t *testing.T) {
	m, database, _ := emptyFolderModel(t, 3)
	trash := mailboxIDByName(t, m, "Trash")
	cursorOnMailbox(t, &m, trash)

	next, cmd := m.executeCommand("empty-folder")
	m = next.(Model)
	if m.overlay != overlayEmptyFolderConfirm || !strings.Contains(m.emptyFolderConfirmText(), "Counting") {
		t.Fatalf("should open the dialog and count first: %v %q", m.overlay, m.emptyFolderConfirmText())
	}
	// Enter before the count arrives does nothing destructive.
	if early, _ := pressKey(m, tea.KeyMsg{Type: tea.KeyEnter}); early.folderOpBusy {
		t.Fatal("nothing may run before the count is shown")
	}
	m = applyCmd(t, m, cmd)
	if got := m.emptyFolderConfirmText(); !strings.Contains(got, "Permanently delete 3 messages in Trash") {
		t.Fatalf("confirmation = %q", got)
	}

	cancelled, _ := pressKey(m, tea.KeyMsg{Type: tea.KeyEscape})
	if cancelled.overlay != overlayNone {
		t.Fatal("esc should close the dialog")
	}
	if msgs, _ := database.ListMessages(trash); len(msgs) != 3 {
		t.Fatalf("esc must delete nothing, %d left", len(msgs))
	}

	m, cmd = pressKey(m, tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'y'}})
	if m.overlay != overlayNone || !m.folderOpBusy {
		t.Fatal("y should start emptying")
	}
	done := cmd().(EmptyFolderDoneMsg)
	if done.Err != nil || done.Deleted != 3 {
		t.Fatalf("done = %+v", done)
	}
	next, _ = m.Update(done)
	m = next.(Model)
	if m.folderOpBusy || !strings.Contains(m.statusMsg, "Trash emptied: 3 deleted") {
		t.Fatalf("status %q busy %v", m.statusMsg, m.folderOpBusy)
	}
	if msgs, _ := database.ListMessages(trash); len(msgs) != 0 {
		t.Fatalf("%d left in Trash", len(msgs))
	}
	if msgs, _ := database.ListMessages(mailboxIDByName(t, m, "INBOX")); len(msgs) != 1 {
		t.Fatal("other folders must not be touched")
	}
}

func TestEmptyingALargeFolderAsksTwice(t *testing.T) {
	m, database, _ := emptyFolderModel(t, 0)
	trash := mailboxIDByName(t, m, "Trash")
	cursorOnMailbox(t, &m, trash)
	next, _ := m.executeCommand("empty-folder")
	m = next.(Model)
	ids := make([]int64, emptyFolderSureAt)
	next, _ = m.Update(EmptyFolderCountedMsg{MailboxID: trash, LocalIDs: ids, Local: true})
	m = next.(Model)

	m, cmd := pressKey(m, tea.KeyMsg{Type: tea.KeyEnter})
	if cmd != nil || m.emptyFolder.phase != emptySure || !strings.Contains(m.emptyFolderConfirmText(), "Are you sure") {
		t.Fatalf("a large count should ask again: phase %v cmd %v", m.emptyFolder.phase, cmd != nil)
	}
	// Enter can't confirm the second step; only y does.
	if m2, cmd := pressKey(m, tea.KeyMsg{Type: tea.KeyEnter}); cmd != nil || m2.folderOpBusy {
		t.Fatal("enter must not confirm the second step")
	}
	if m2, _ := pressKey(m, tea.KeyMsg{Type: tea.KeyEscape}); m2.overlay != overlayNone || m2.folderOpBusy {
		t.Fatal("esc should cancel the second step")
	}
	if m2, cmd := pressKey(m, tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'y'}}); cmd == nil || !m2.folderOpBusy {
		t.Fatal("y should confirm the second step")
	}
	_ = database
}

func TestEmptyingAnEmptyFolderOnlyCloses(t *testing.T) {
	m, _, _ := emptyFolderModel(t, 0)
	cursorOnMailbox(t, &m, mailboxIDByName(t, m, "Junk"))
	next, cmd := m.executeCommand("empty-folder")
	m = applyCmd(t, next.(Model), cmd)
	if got := m.emptyFolderConfirmText(); !strings.Contains(got, "already empty") {
		t.Fatalf("text = %q", got)
	}
	m, cmd = pressKey(m, tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'y'}})
	if cmd != nil || m.folderOpBusy || m.overlay != overlayNone {
		t.Fatal("an empty folder has nothing to delete; y just closes")
	}
}

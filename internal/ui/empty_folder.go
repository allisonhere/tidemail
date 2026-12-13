package ui

import (
	"context"
	"fmt"
	"time"

	tea "github.com/charmbracelet/bubbletea"

	"github.com/allisonhere/tidemail/internal/db"
	imapClient "github.com/allisonhere/tidemail/internal/imap"
)

// Empty Trash and Junk (issue #233). Deleting selected messages only reaches
// the copies TideMail downloaded; emptying asks the server for every message
// in the folder, shows that count, and after the user agrees deletes exactly
// those messages for good with STORE \Deleted and UID EXPUNGE. Only Trash and
// Junk can be emptied, and nothing runs without the confirmation.

type emptyFolderPhase int

const (
	emptyCounting emptyFolderPhase = iota
	emptyReady
	emptySure // a large count asks a second time
	emptyFailed
)

// emptyFolderSureAt is the count at which emptying asks twice.
const emptyFolderSureAt = 1000

type emptyFolderState struct {
	mailboxID int64
	phase     emptyFolderPhase
	contents  imapClient.FolderContents // on a server
	localIDs  []int64                   // an account with no server: the cache is all there is
	local     bool
	err       string
}

func (s emptyFolderState) count() int {
	if s.local {
		return len(s.localIDs)
	}
	return len(s.contents.UIDs)
}

// EmptyFolderCountedMsg brings the server's count for the confirmation.
type EmptyFolderCountedMsg struct {
	MailboxID int64
	Contents  imapClient.FolderContents
	LocalIDs  []int64
	Local     bool
	Err       error
}

// EmptyFolderDoneMsg reports how many messages were deleted.
type EmptyFolderDoneMsg struct {
	MailboxID int64
	Name      string
	Deleted   int
	Err       error
}

// emptyableFolder reports whether mb is the account's Trash or Junk folder,
// and its name for menus ("Trash" or "Junk").
func (m Model) emptyableFolder(mb *db.Mailbox) (string, bool) {
	if mb == nil || m.db == nil {
		return "", false
	}
	if trash, err := m.db.FindTrashMailbox(mb.AccountID); err == nil && trash.ID == mb.ID {
		return "Trash", true
	}
	if junk, err := m.db.FindJunkMailbox(mb.AccountID); err == nil && junk.ID == mb.ID {
		return "Junk", true
	}
	return "", false
}

// emptyFolderLabel is the menu label for the selected folder, or "" when it
// can't be emptied.
func (m Model) emptyFolderLabel() string {
	_, mb, ok := m.sidebarFolderTarget()
	if !ok {
		return ""
	}
	if kind, ok := m.emptyableFolder(mb); ok {
		return "Empty " + kind + "…"
	}
	return ""
}

func (m Model) startEmptyFolder() (tea.Model, tea.Cmd) {
	if m.folderOpBusy {
		m.setStatus(folderBusyMsg, false)
		return m, m.clearStatusCmd()
	}
	_, mb, ok := m.sidebarFolderTarget()
	if !ok || mb == nil {
		m.setStatus("select Trash or Junk to empty it", false)
		return m, m.clearStatusCmd()
	}
	if _, ok := m.emptyableFolder(mb); !ok {
		m.setStatus("only Trash and Junk can be emptied", true)
		return m, m.clearStatusCmd()
	}
	m.emptyFolder = emptyFolderState{mailboxID: mb.ID, phase: emptyCounting}
	m.overlay = overlayEmptyFolderConfirm
	return m, m.countFolderCmd(*mb)
}

func (m Model) countFolderCmd(mb db.Mailbox) tea.Cmd {
	acfg, err := m.accountCfgForAccountID(mb.AccountID)
	if err != nil {
		return func() tea.Msg { return EmptyFolderCountedMsg{MailboxID: mb.ID, Err: err} }
	}
	database, sessions := m.db, m.sessions
	return func() tea.Msg {
		if acfg.IMAPHost == "" {
			msgs, err := database.ListMessages(mb.ID)
			ids := make([]int64, 0, len(msgs))
			for _, msg := range msgs {
				ids = append(ids, msg.ID)
			}
			return EmptyFolderCountedMsg{MailboxID: mb.ID, LocalIDs: ids, Local: true, Err: err}
		}
		ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
		defer cancel()
		var contents imapClient.FolderContents
		err := sessions.Do(ctx, acfg, func(client *imapClient.Client) error {
			var err error
			contents, err = client.FolderUIDs(ctx, mb.Name)
			return err
		})
		return EmptyFolderCountedMsg{MailboxID: mb.ID, Contents: contents, Err: err}
	}
}

func (m Model) handleEmptyFolderCounted(msg EmptyFolderCountedMsg) (tea.Model, tea.Cmd) {
	if m.overlay != overlayEmptyFolderConfirm || msg.MailboxID != m.emptyFolder.mailboxID {
		return m, nil // closed or replaced while counting
	}
	if msg.Err != nil {
		m.emptyFolder.phase, m.emptyFolder.err = emptyFailed, msg.Err.Error()
		return m, nil
	}
	m.emptyFolder.contents, m.emptyFolder.localIDs, m.emptyFolder.local = msg.Contents, msg.LocalIDs, msg.Local
	m.emptyFolder.phase = emptyReady
	return m, nil
}

// emptyFolderConfirmText is the dialog's text for each step.
func (m Model) emptyFolderConfirmText() string {
	s := m.emptyFolder
	name := "this folder"
	if mb := m.mailboxByID(s.mailboxID); mb != nil {
		name = cleanDisplayName(mb.Name)
	}
	where := "on the server"
	if s.local {
		where = "in TideMail"
	}
	switch s.phase {
	case emptyCounting:
		return fmt.Sprintf("Counting the messages in %s…", name)
	case emptyFailed:
		return fmt.Sprintf("Couldn't count the messages in %s:\n%s\n\nNothing was deleted.", name, s.err)
	}
	n := s.count()
	if n == 0 {
		return fmt.Sprintf("%s is already empty %s.", name, where)
	}
	noun := "messages"
	if n == 1 {
		noun = "message"
	}
	if s.phase == emptySure {
		return fmt.Sprintf("Are you sure? All %d %s in %s will be deleted for good.\n\nPress y again to delete them.", n, noun, name)
	}
	text := fmt.Sprintf("Permanently delete %d %s in %s %s?\n\nThis includes mail TideMail never downloaded. It can't be undone.", n, noun, name, where)
	if s.local {
		text = fmt.Sprintf("Permanently delete %d %s in %s?\n\nThis can't be undone.", n, noun, name)
	}
	return text
}

// emptyFolderHints are the dialog's key hints for each step.
func (m Model) emptyFolderHints() []string {
	switch {
	case m.emptyFolder.phase == emptyCounting, m.emptyFolder.phase == emptyFailed, m.emptyFolder.count() == 0:
		return []string{"esc", "close"}
	case m.emptyFolder.phase == emptySure:
		return []string{"y", "delete for good", "esc", "cancel"}
	}
	return []string{"y/enter", "delete", "esc", "cancel"}
}

func (m Model) handleEmptyFolderConfirmKey(msg tea.KeyMsg) (tea.Model, tea.Cmd) {
	s := m.emptyFolder
	ready := (s.phase == emptyReady || s.phase == emptySure) && s.count() > 0
	switch {
	case keyMatches(msg, m.keys.No), keyMatches(msg, m.keys.Cancel):
		m.overlay, m.emptyFolder = overlayNone, emptyFolderState{}
	case !ready:
		if keyMatches(msg, m.keys.Confirm) || keyMatches(msg, m.keys.Yes) {
			m.overlay, m.emptyFolder = overlayNone, emptyFolderState{}
		}
	case s.phase == emptyReady && s.count() >= emptyFolderSureAt && (keyMatches(msg, m.keys.Yes) || keyMatches(msg, m.keys.Confirm)):
		m.emptyFolder.phase = emptySure
	case keyMatches(msg, m.keys.Yes), s.phase == emptyReady && keyMatches(msg, m.keys.Confirm):
		mb := m.mailboxByID(s.mailboxID)
		m.overlay, m.emptyFolder = overlayNone, emptyFolderState{}
		if mb == nil {
			return m, nil
		}
		m.folderOpBusy = true
		m.setStatus(fmt.Sprintf("emptying %s...", cleanDisplayName(mb.Name)), false)
		return m, m.emptyFolderCmd(*mb, s)
	}
	return m, nil
}

func (m Model) emptyFolderCmd(mb db.Mailbox, s emptyFolderState) tea.Cmd {
	acfg, err := m.accountCfgForAccountID(mb.AccountID)
	if err != nil {
		return func() tea.Msg { return EmptyFolderDoneMsg{MailboxID: mb.ID, Name: mb.Name, Err: err} }
	}
	database, sessions := m.db, m.sessions
	return func() tea.Msg {
		done := EmptyFolderDoneMsg{MailboxID: mb.ID, Name: mb.Name}
		if s.local {
			for _, id := range s.localIDs {
				if err := database.EvictMessage(id); err != nil {
					done.Err = err
					break
				}
				done.Deleted++
			}
			refreshUnread(database, mb.ID)
			return done
		}
		ctx, cancel := context.WithTimeout(context.Background(), 5*time.Minute)
		defer cancel()
		done.Err = sessions.Do(ctx, acfg, func(client *imapClient.Client) error {
			var err error
			done.Deleted, err = client.EmptyFolder(ctx, mb.Name, s.contents, func(batch []uint32) error {
				// Cached UIDs name these messages only under the same UIDVALIDITY.
				if cached, err := database.MailboxUIDValidity(mb.ID); err == nil && cached == s.contents.Validity {
					return database.EvictMessagesByUID(mb.ID, batch)
				}
				return nil
			})
			return err
		})
		refreshUnread(database, mb.ID)
		return done
	}
}

func refreshUnread(database *db.DB, mailboxID int64) {
	if n, err := database.CountUnread(mailboxID); err == nil {
		_ = database.SetMailboxUnreadCount(mailboxID, n)
	}
}

func (m Model) handleEmptyFolderDone(msg EmptyFolderDoneMsg) (tea.Model, tea.Cmd) {
	m.folderOpBusy = false
	name := cleanDisplayName(msg.Name)
	cmds := []tea.Cmd{m.clearStatusCmd()}
	if msg.Deleted > 0 {
		cmds = append(cmds, m.loadAccountsCmd(), m.reloadAfterFolderRemovalCmd())
	}
	if msg.Err != nil {
		text := fmt.Sprintf("emptying %s failed: %v", name, msg.Err)
		if msg.Deleted > 0 {
			text = fmt.Sprintf("emptying %s stopped after %d: %v", name, msg.Deleted, msg.Err)
		}
		m.setStatus(text, true)
		return m, tea.Batch(cmds...)
	}
	m.setStatus(fmt.Sprintf("%s emptied: %d deleted", name, msg.Deleted), false)
	return m, tea.Batch(cmds...)
}

package ui

import (
	"context"
	"time"

	"github.com/allisonhere/tidemail/internal/config"
	"github.com/allisonhere/tidemail/internal/db"
	imapClient "github.com/allisonhere/tidemail/internal/imap"
	tea "github.com/charmbracelet/bubbletea"
)

type readStoreFunc func(context.Context, string, []uint32, bool) error
type readSessionFunc func(context.Context, config.AccountConfig, func(readStoreFunc) error) error

type pendingRead struct {
	Token     uint64
	Read      bool
	MailboxID int64
	// Started is when the change was queued. A zero value means "never
	// expire", which keeps hand-built test entries alive.
	Started time.Time
}

// readPendingMaxAge is how long a read or unread change may stay pending. The
// server call gives up after 30 seconds, so anything older has lost its
// completion message (or is blocked outside that timeout). Without this, the
// message would show the working indicator forever and ignore every later
// read toggle.
const readPendingMaxAge = 45 * time.Second

// readStillSavingNotice explains a read toggle that did nothing because the
// message's last change is still being saved. A key that silently does nothing
// reads as the app being broken. With no messages it assumes the caller already
// knows a change is pending (the collapsed-thread check).
func (m *Model) readStillSavingNotice(msgs []db.Message) tea.Cmd {
	if m.statusErr {
		return nil // never replace a real error with a hint
	}
	pending := msgs == nil
	for _, msg := range msgs {
		if _, ok := m.pendingReads[msg.ID]; ok {
			pending = true
			break
		}
	}
	if !pending {
		return nil
	}
	m.setStatus("still saving the last change to this message; try again in a moment", false)
	return m.clearStatusCmd()
}

// expireStaleReads releases pending changes older than readPendingMaxAge and
// reports how many it released.
func (m *Model) expireStaleReads(now time.Time) int {
	n := 0
	for id, pending := range m.pendingReads {
		if !pending.Started.IsZero() && now.Sub(pending.Started) > readPendingMaxAge {
			delete(m.pendingReads, id)
			n++
		}
	}
	return n
}

type readRemoteCompletedMsg struct {
	Token   uint64
	IDs     []int64
	Success []MessageReadBatchEntry
	Err     error
}

// acceptReadChanges runs on the UI goroutine. Reserving IDs here closes the
// duplicate-request window before any asynchronous command starts.
// A nil target retains the selected-message per-message toggle semantics.
func (m *Model) acceptReadChanges(messages []db.Message, target *bool, advance bool) tea.Cmd {
	if m.pendingReads == nil {
		m.pendingReads = make(map[int64]pendingRead)
	}
	type batch struct {
		messages []db.Message
		entries  []MessageReadBatchEntry
	}
	batches := make(map[int64]*batch)
	var order []int64
	var entries []MessageReadBatchEntry
	seen := make(map[int64]bool)
	for _, msg := range messages {
		if m.messageActionPending(msg.ID) || m.pendingBulkReads[msg.MailboxID] != 0 || seen[msg.ID] {
			continue
		}
		seen[msg.ID] = true
		read := !msg.Read
		if target != nil {
			read = *target
		}
		entry := MessageReadBatchEntry{MessageID: msg.ID, MailboxID: msg.MailboxID, WasRead: msg.Read, Read: read}
		entries = append(entries, entry)
		if batches[msg.MailboxID] == nil {
			batches[msg.MailboxID] = &batch{}
			order = append(order, msg.MailboxID)
		}
		b := batches[msg.MailboxID]
		b.messages = append(b.messages, msg)
		b.entries = append(b.entries, entry)
	}
	if len(entries) == 0 {
		return nil
	}
	if m.db == nil {
		m.setStatus("mark read failed: database unavailable", true)
		return m.clearStatusCmd()
	}
	var cmds []tea.Cmd
	for _, mailboxID := range order {
		b := batches[mailboxID]
		mailbox := m.mailboxByID(mailboxID)
		account, cfgErr := m.accountCfgForMailbox(mailboxID)
		// Copy model-owned mailbox data before handing it to a worker.
		var mailboxName string
		if mailbox != nil {
			mailboxName = mailbox.Name
		}
		m.nextReadOperation++
		token := m.nextReadOperation
		ids := messageIDs(b.messages)
		for _, entry := range b.entries {
			m.pendingReads[entry.MessageID] = pendingRead{Token: token, Read: entry.Read, MailboxID: entry.MailboxID, Started: time.Now()}
		}
		database, sessions := m.db, m.sessions
		withSession := m.readSession
		if withSession == nil {
			withSession = func(ctx context.Context, account config.AccountConfig, fn func(readStoreFunc) error) error {
				return sessions.Do(ctx, account, func(client *imapClient.Client) error { return fn(client.MarkSeenUIDs) })
			}
		}
		cmds = append(cmds, func() tea.Msg {
			result := readRemoteCompletedMsg{Token: token, IDs: ids, Err: cfgErr}
			if cfgErr != nil {
				return result
			}
			var reads, unreads []db.Message
			for i, msg := range b.messages {
				if b.entries[i].Read {
					reads = append(reads, msg)
				} else {
					unreads = append(unreads, msg)
				}
			}
			persist := func(messages []db.Message, read bool) error {
				var r, u []int64
				if read {
					r = messageIDs(messages)
				} else {
					u = messageIDs(messages)
				}
				if err := database.MarkReadBatch(r, u); err != nil {
					return err
				}
				for _, msg := range messages {
					result.Success = append(result.Success, MessageReadBatchEntry{MessageID: msg.ID, MailboxID: msg.MailboxID, WasRead: msg.Read, Read: read})
				}
				return nil
			}
			if mailboxName == "" || account.IMAPHost == "" || len(messageUIDs(b.messages)) == 0 {
				result.Err = persist(reads, true)
				if err := persist(unreads, false); result.Err == nil {
					result.Err = err
				}
				return result
			}
			ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
			defer cancel()
			ctx = uidWriteContext(ctx, database, mailboxID, mailboxName)
			result.Err = withSession(ctx, account, func(store readStoreFunc) error {
				var firstErr error
				for _, group := range []struct {
					messages []db.Message
					read     bool
				}{{reads, true}, {unreads, false}} {
					if len(group.messages) == 0 {
						continue
					}
					err := store(ctx, mailboxName, messageUIDs(group.messages), group.read)
					if err == nil {
						// Publish confirmed server state before releasing the session,
						// so an earlier sync snapshot cannot overwrite this write.
						err = persist(group.messages, group.read)
					}
					if firstErr == nil {
						firstErr = err
					}
				}
				return firstErr
			})
			return result
		})
	}
	if target != nil && advance {
		m.advanceReadCursor(messages[0].ID)
	}
	cmds = append(cmds, m.ensureReadAnimation())
	return tea.Batch(cmds...)
}

func (m *Model) rowReadPending(msg db.Message, thread messageThread) bool {
	if _, ok := m.pendingReads[msg.ID]; ok {
		return true
	}
	for _, member := range thread.Messages {
		if _, ok := m.pendingReads[member.ID]; ok {
			return true
		}
	}
	return false
}

func (m *Model) pendingReadIndicator() string {
	if m.styles.PlainUI || !m.iconsEnabled() {
		return "~"
	}
	return readAnimationFrames[m.readAnimationFrame]
}

func (m *Model) advanceReadCursor(messageID int64) {
	rowCount := m.activeMessageRowCount()
	if idx := m.indexOfFilteredMessage(messageID); idx >= 0 && idx == m.messageCursor && idx < rowCount-1 {
		// Capture the following visible email before read state can reorder rows.
		nextID := m.rowMessage(idx + 1).ID
		m.messageCursor = m.indexOfFilteredMessage(nextID)
		visible := max(1, m.articleRowsVisible())
		if m.messageCursor >= m.listOffset+visible {
			m.listOffset = m.messageCursor - visible + 1
		}
	} else {
		m.messageCursor = clamp(m.messageCursor, 0, max(0, rowCount-1))
		m.listOffset = clamp(m.listOffset, 0, max(0, rowCount-1))
	}
	m.setViewportForCurrentRow()
}

// Read feedback has its own low-frequency clock. Reuse the existing Braille
// assets without slowing any unrelated spinner or waking at its 10 FPS rate.
func (m *Model) ensureReadAnimation() tea.Cmd {
	if (len(m.pendingReads) == 0 && !m.deleteFeedbackActive()) || m.readAnimationRunning {
		return nil
	}
	m.readAnimationRunning = true
	m.readAnimationGeneration++
	return readAnimationTick(m.readAnimationGeneration)
}

// Reload through the normal view-specific SQL ordering and ID-based selection.
func (m *Model) reloadReadMessagesCmd(readIDs ...int64) tea.Cmd {
	var cmd tea.Cmd
	if m.searchActive() {
		cmd = m.searchAllMessagesCmd(m.searchQuery)
	} else {
		cmd = m.visibleMessagesCmd()
	}
	if cmd == nil {
		return nil
	}
	return func() tea.Msg {
		msg := cmd()
		if loaded, ok := msg.(MessagesLoadedMsg); ok {
			loaded.ReadReloadIDs = readIDs
			return loaded
		}
		return msg
	}
}

func (m *Model) finishReadChanges(msg readRemoteCompletedMsg) tea.Cmd {
	matched := make(map[int64]bool, len(msg.IDs))
	for _, id := range msg.IDs {
		if pending, ok := m.pendingReads[id]; ok && pending.Token == msg.Token {
			delete(m.pendingReads, id)
			matched[id] = true
		}
	}
	if (len(m.pendingReads) == 0 && !m.deleteFeedbackActive()) && m.readAnimationRunning {
		m.readAnimationRunning = false
		m.readAnimationGeneration++
	}
	if len(matched) == 0 {
		return nil
	}
	mailboxes := make(map[int64]bool)
	currentID := int64(0)
	collapsed := m.preserveCollapsedReadSelection(msg.IDs)
	if current := m.currentRowMessage(); current != nil {
		currentID = current.ID
	}
	for _, entry := range msg.Success {
		if matched[entry.MessageID] {
			mailboxes[entry.MailboxID] = true
			// Unlock against the confirmed state, even if the SQL reload has
			// not arrived when the user immediately toggles this message again.
			for i := range m.messages {
				if m.messages[i].ID == entry.MessageID {
					m.messages[i].Read = entry.Read
					m.ecoPublishRead(m.messages[i], entry.Read)
					break
				}
			}
		}
	}
	var cmds []tea.Cmd
	if len(mailboxes) > 0 {
		m.readVersion++
		m.applyFilterPreservingCollapsed(collapsed)
		if idx := m.indexOfMessageSelection(currentID, collapsed); idx >= 0 {
			m.messageCursor = idx
		} else {
			m.messageCursor = clamp(m.messageCursor, 0, max(0, m.activeMessageRowCount()-1))
		}
		m.listOffset = clamp(m.listOffset, 0, max(0, m.activeMessageRowCount()-1))
		if m.activeMessageRowCount() == 0 {
			m.clearViewportMessage()
		} else {
			m.setViewportForCurrentRow()
		}
		// Recount instead of applying captured deltas: another completed operation
		// or a sync may already have changed the cached state before this event.
		for id := range mailboxes {
			if err := m.recountMailboxUnread(id); err != nil && msg.Err == nil {
				msg.Err = err
			}
		}
		cmds = append(cmds, m.reloadReadMessagesCmd(msg.IDs...))
	}
	if msg.Err != nil {
		m.setStatus("mark read failed: "+msg.Err.Error(), true)
		cmds = append(cmds, m.clearStatusCmd())
	}
	return tea.Batch(cmds...)
}

// recountMailboxUnread uses confirmed cache state instead of completion-order
// deltas. Suppressed remote deletions may still have a failed local cache row.
func (m *Model) recountMailboxUnread(id int64) error {
	// Count and pending-entry membership must describe one SQL snapshot, even
	// when another worker is finishing a move before its UI result arrives.
	tx, err := m.db.Begin()
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback() }()
	var count int64
	if err := tx.QueryRow("SELECT COUNT(*) FROM messages WHERE mailbox_id = ? AND read = 0", id).Scan(&count); err != nil {
		return err
	}
	represented := func(messageID int64) (int64, error) {
		var n int64
		err := tx.QueryRow("SELECT COUNT(*) FROM messages WHERE id = ? AND mailbox_id = ? AND read = 0", messageID, id).Scan(&n)
		return n, err
	}
	excluded := make(map[int64]bool)
	for _, action := range m.pendingDestructiveActions {
		for _, entry := range action.Entries {
			if entry.Message.MailboxID != id || entry.Message.Read {
				continue
			}
			n, err := represented(entry.Message.ID)
			if err != nil {
				return err
			}
			excluded[entry.Message.ID] = n == 0
		}
	}
	for messageID, ref := range m.confirmedDeleteCache {
		if ref.MailboxID != id {
			continue
		}
		n, err := represented(messageID)
		if err != nil {
			return err
		}
		count -= n
	}
	count = max(0, count)
	if _, err := tx.Exec("UPDATE mailboxes SET unread_count = ? WHERE id = ?", count, id); err != nil {
		return err
	}
	if err := tx.Commit(); err != nil {
		return err
	}
	if len(excluded) > 0 && m.pendingUnreadExcluded == nil {
		m.pendingUnreadExcluded = make(map[int64]bool)
	}
	for messageID, absent := range excluded {
		m.pendingUnreadExcluded[messageID] = absent
	}
	for i := range m.mailboxes {
		if m.mailboxes[i].ID == id {
			m.mailboxes[i].UnreadCount = count
			break
		}
	}
	return nil
}

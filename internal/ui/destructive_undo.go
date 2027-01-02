package ui

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/allisonhere/tidemail/internal/config"
	"github.com/allisonhere/tidemail/internal/db"
	imapClient "github.com/allisonhere/tidemail/internal/imap"
	tea "github.com/charmbracelet/bubbletea"
)

const destructiveUndoWindow = 6 * time.Second

type destructiveActionKind string

const (
	destructiveArchive destructiveActionKind = "archive"
	destructiveMove    destructiveActionKind = "move"
	destructiveDelete  destructiveActionKind = "delete"
)

type pendingDestructiveEntry struct {
	Message db.Message
	Source  db.Mailbox
	Target  db.Mailbox
	Account config.AccountConfig
	// Forever marks a delete that skips Trash. PurgeTrash is the Trash folder
	// such a delete must pass through on Gmail, where expunging from an ordinary
	// folder only removes a label; empty when the message is erased in place.
	Forever    bool
	PurgeTrash string
}

type pendingDestructiveAction struct {
	Deadline   time.Time
	ID         uint64
	Kind       destructiveActionKind
	Entries    []pendingDestructiveEntry
	Committing bool
	// CommitStarted is when the server call was launched, for the Logs pane.
	CommitStarted time.Time
	Runtime       *destructiveActionRuntime
	// FocusedID is the message the cursor was on when it was one of the entries,
	// and ReplacementID the message the cursor moved to when it disappeared. If
	// the action fails and the cursor hasn't moved since, it goes back to
	// FocusedID, so a retry acts on the same message rather than its neighbour.
	FocusedID     int64
	ReplacementID int64
}

type destructiveActionRuntime struct {
	done   chan struct{}
	result DestructiveActionResultMsg
}

type CommitDestructiveActionMsg struct{ ID uint64 }

// destructiveCommitTimeout is a watchdog on top of the 45s server timeout. If
// an action's result never reaches the UI, its rows would otherwise sit on the
// spinner forever and ignore further keys; after this long it is treated as
// failed and the message is restored. A later sync reconciles the real state.
const destructiveCommitTimeout = 90 * time.Second

// DestructiveCommitTimeoutMsg fires destructiveCommitTimeout after a commit starts.
type DestructiveCommitTimeoutMsg struct{ ID uint64 }

type DestructiveActionResultMsg struct {
	ID          uint64
	Kind        destructiveActionKind
	Succeeded   []MessageRef
	CacheFailed []MessageRef
	// Evicted are a Gmail message's cached copies in other folders, dropped
	// from the cache once Gmail confirmed the delete.
	Evicted   []MessageRef
	CacheErr  error
	RemoteErr error
	Failed    []db.Message
	Err       error
	// Elapsed is how long the server and cache work itself took.
	Elapsed time.Duration
}

// destructiveBlocked reports whether msg can't be archived, moved or deleted
// now. A pending read/unread change doesn't block it: both run on the account's
// one serialized connection, and a read that lands after the message has left
// matches nothing. Blocking on it dropped the key silently for as long as the
// server took to answer, usually right after opening a message. Mark-all-read
// reserves its whole folder, so that refusal is explained.
func (m *Model) destructiveBlocked(msg db.Message) bool {
	if m.messageHiddenDestructive(msg.ID) {
		return true
	}
	if m.pendingBulkReads[msg.MailboxID] != 0 {
		m.setStatus("still marking this folder read; try again in a moment", false)
		return true
	}
	return false
}

// withMixedViewCopies adds the other copies of msgs that the Unified Inbox or
// Needs You holds, so deleting or archiving an email clears it from the list. The
// same email can arrive in two accounts, for example when Gmail collects another
// mailbox over POP. Grouping folds the copies into one row, and acting on one
// alone left the row in place, showing the other.
//
// A copy has the same Message-ID, sender and subject; a reply never matches. A
// Gmail account contributes one copy: deleting it already clears its other
// folders, and archiving those too would strip labels.
func (m *Model) withMixedViewCopies(msgs []db.Message) []db.Message {
	if m.searchActive() || (!m.selectedUnifiedInbox() && !m.selectedNeedsYou()) {
		return msgs
	}
	type copyKey struct{ id, from, subject string }
	// Copies cached before 1.17.3 have no quotes around the sender's name.
	unquote := strings.NewReplacer(`"`, "", `\`, "")
	keyOf := func(msg db.Message) (copyKey, bool) {
		id := db.MessageKey(msg)
		return copyKey{id, strings.TrimSpace(unquote.Replace(msg.From)), strings.TrimSpace(msg.Subject)}, strings.HasPrefix(id, "<")
	}
	type accountKey struct {
		copyKey
		accountID int64
	}
	wanted := make(map[copyKey]bool, len(msgs))
	included := make(map[int64]bool, len(msgs))
	accounts := make(map[accountKey]bool, len(msgs))
	for _, msg := range msgs {
		included[msg.ID] = true
		if key, ok := keyOf(msg); ok {
			wanted[key] = true
			if mb := m.mailboxByID(msg.MailboxID); mb != nil {
				accounts[accountKey{key, mb.AccountID}] = true
			}
		}
	}
	out := append([]db.Message(nil), msgs...)
	for _, msg := range m.messages {
		key, ok := keyOf(msg)
		if !ok || !wanted[key] || included[msg.ID] {
			continue
		}
		mb := m.mailboxByID(msg.MailboxID)
		if mb == nil {
			continue
		}
		acfg, err := m.accountCfgForMailbox(msg.MailboxID)
		if err != nil {
			continue
		}
		account := accountKey{key, mb.AccountID}
		if accounts[account] && gmailAccount(acfg) {
			continue
		}
		included[msg.ID] = true
		accounts[account] = true
		out = append(out, msg)
	}
	return out
}

func (m *Model) scheduleArchive(msgs []db.Message) tea.Cmd {
	entries := make([]pendingDestructiveEntry, 0, len(msgs))
	for _, msg := range msgs {
		if m.destructiveBlocked(msg) {
			continue
		}
		source := m.mailboxByID(msg.MailboxID)
		if source == nil {
			m.setStatus("archive failed: mailbox not found", true)
			continue
		}
		target, err := m.db.FindArchiveMailbox(source.AccountID)
		if err != nil {
			m.setStatus("archive failed: "+err.Error(), true)
			continue
		}
		if target.ID == source.ID {
			m.setStatus("already in Archive", false)
			continue
		}
		acfg, err := m.accountCfgForMailbox(msg.MailboxID)
		if err != nil {
			m.setStatus("archive failed: "+err.Error(), true)
			return m.clearStatusCmd()
		}
		entries = append(entries, pendingDestructiveEntry{Message: msg, Source: *source, Target: target, Account: acfg})
	}
	return m.scheduleDestructive(destructiveArchive, entries)
}

func (m *Model) scheduleMove(msgs []db.Message, target db.Mailbox) tea.Cmd {
	entries := make([]pendingDestructiveEntry, 0, len(msgs))
	for _, msg := range msgs {
		if m.destructiveBlocked(msg) {
			continue
		}
		source := m.mailboxByID(msg.MailboxID)
		if source == nil || source.AccountID != target.AccountID {
			m.setStatus("move failed: source and target must be in one account", true)
			continue
		}
		acfg, err := m.accountCfgForMailbox(msg.MailboxID)
		if err != nil {
			m.setStatus("move failed: "+err.Error(), true)
			return m.clearStatusCmd()
		}
		entries = append(entries, pendingDestructiveEntry{Message: msg, Source: *source, Target: target, Account: acfg})
	}
	return m.scheduleDestructive(destructiveMove, entries)
}

// scheduleDelete moves msgs to Trash. An account with no Trash folder would lose
// its messages for good, so then it asks first with the delete-forever prompt,
// naming the account; confirming deletes as asked (Trash where there is one).
func (m *Model) scheduleDelete(msgs []db.Message) tea.Cmd {
	if names := m.accountsWithoutTrash(msgs); len(names) > 0 {
		m.pendingPermanentDelete = append([]db.Message(nil), msgs...)
		m.pendingNoTrashAccounts = names
		m.overlay = overlayPermanentDeleteConfirm
		return nil
	}
	return m.scheduleDeleteEntries(msgs, false)
}

// accountsWithoutTrash names the accounts of msgs that have no Trash folder, one
// lookup per account. Mail already in Trash doesn't count: deleting it there is
// meant to be permanent.
func (m *Model) accountsWithoutTrash(msgs []db.Message) []string {
	if m.db == nil {
		return nil
	}
	checked := map[int64]bool{}
	var names []string
	for _, msg := range msgs {
		if _, err := m.accountCfgForMailbox(msg.MailboxID); err != nil {
			return nil // scheduleDeleteEntries refuses the whole batch and says why
		}
		source := m.mailboxByID(msg.MailboxID)
		if source == nil || checked[source.AccountID] {
			continue
		}
		checked[source.AccountID] = true
		if _, err := m.db.FindTrashMailbox(source.AccountID); err != nil {
			names = append(names, m.accountName(source.AccountID))
		}
	}
	return names
}

// noTrashExplanation is why a plain delete opened the delete-forever prompt, and
// how to get undoable deletes back.
func noTrashExplanation(names []string) string {
	verb := "has"
	if len(names) > 1 {
		verb = "have"
	}
	return strings.Join(names, ", ") + " " + verb + " no Trash folder, so this mail can't go there. " +
		"Add a folder named Trash (n in the sidebar) to make deletes recoverable."
}

// scheduleDeleteForever deletes messages without leaving them in Trash.
func (m *Model) scheduleDeleteForever(msgs []db.Message) tea.Cmd {
	return m.scheduleDeleteEntries(msgs, true)
}

func (m *Model) scheduleDeleteEntries(msgs []db.Message, forever bool) tea.Cmd {
	entries := make([]pendingDestructiveEntry, 0, len(msgs))
	for _, msg := range msgs {
		if m.destructiveBlocked(msg) {
			continue
		}
		source := m.mailboxByID(msg.MailboxID)
		if source == nil {
			m.setStatus("delete failed: mailbox not found", true)
			continue
		}
		acfg, err := m.accountCfgForMailbox(msg.MailboxID)
		if err != nil {
			m.setStatus("delete failed: "+err.Error(), true)
			return m.clearStatusCmd()
		}
		entry := pendingDestructiveEntry{Message: msg, Source: *source, Account: acfg, Forever: forever}
		trash, trashErr := m.db.FindTrashMailbox(source.AccountID)
		inTrash := trashErr != nil || trash.ID == source.ID || trash.Name == source.Name
		switch {
		case forever && !inTrash && gmailAccount(acfg):
			if strings.TrimSpace(msg.MessageID) == "" {
				m.setStatus("delete forever failed: the message has no Message-ID to find it again in Trash", true)
				continue
			}
			entry.PurgeTrash = trash.Name
		case !forever && !inTrash:
			entry.Target = trash
		}
		entries = append(entries, entry)
	}
	return m.scheduleDestructive(destructiveDelete, entries)
}

func (m *Model) scheduleDestructive(kind destructiveActionKind, entries []pendingDestructiveEntry) tea.Cmd {
	if len(entries) == 0 {
		return m.clearStatusCmd()
	}
	m.nextDestructiveActionID++
	id := m.nextDestructiveActionID
	m.pendingDestructiveActions = append(m.pendingDestructiveActions, pendingDestructiveAction{ID: id, Kind: kind, Entries: entries, Deadline: time.Now().Add(destructiveUndoWindow)})
	// Drop only what is acted on: acting on the email in the reader leaves a
	// selection made in the list alone.
	for _, entry := range entries {
		delete(m.selectedMessages, entry.Message.ID)
	}
	m.invalidateComposePanes()
	// Focus only moves when the focused message is one being acted on; acting on
	// other messages (a selection made elsewhere) leaves the cursor where it is.
	focusedID, focusedAffected := int64(0), false
	if current := m.currentRowMessage(); current != nil {
		focusedID = current.ID
		for _, entry := range entries {
			if entry.Message.ID == focusedID {
				focusedAffected = true
				break
			}
		}
	}
	follow := focusedID
	if focusedAffected {
		follow = m.nearestRemainingRow()
	}
	m.applyFilter()
	// Removed rows above the cursor shift every index; follow the message.
	if idx := m.indexOfFilteredMessage(follow); idx >= 0 {
		m.messageCursor = idx
	}
	m.clampMessageViewAfterDestructiveChange()
	if focusedAffected {
		action := &m.pendingDestructiveActions[len(m.pendingDestructiveActions)-1]
		action.FocusedID = focusedID
		if replacement := m.currentRowMessage(); replacement != nil {
			action.ReplacementID = replacement.ID
		}
	}
	timer := m.backgroundBuilder(func() tea.Cmd {
		return tea.Tick(destructiveUndoWindow, func(time.Time) tea.Msg {
			return CommitDestructiveActionMsg{ID: id}
		})
	})
	// The read clock also redraws the undo gauge in the status bar.
	return tea.Batch(timer, m.ensureReadAnimation())
}

// nearestRemainingRow is the message the cursor goes to when its own row is
// being removed: the first row below it that stays, else the nearest above, or
// 0 when none stays. The cursor's index cannot stand in for it: with several
// rows going, the ones above the cursor shift everything below them up.
func (m *Model) nearestRemainingRow() int64 {
	stays := func(i int) (int64, bool) {
		msg := m.rowMessage(i)
		return msg.ID, !m.messageHiddenDestructive(msg.ID) && !m.gmailCopyPendingDelete(*msg)
	}
	for i := m.messageCursor + 1; i < m.activeMessageRowCount(); i++ {
		if id, ok := stays(i); ok {
			return id
		}
	}
	for i := m.messageCursor - 1; i >= 0; i-- {
		if id, ok := stays(i); ok {
			return id
		}
	}
	return 0
}

func (m *Model) undoLatestDestructive() tea.Cmd {
	for i := len(m.pendingDestructiveActions) - 1; i >= 0; i-- {
		action := m.pendingDestructiveActions[i]
		if action.Committing {
			continue
		}
		m.removeDestructiveAction(action.ID)
		m.applyFilter()
		m.focusRestoredMessage(action.Entries)
		m.setStatus(fmt.Sprintf("restored %d", len(action.Entries)), false)
		return m.clearStatusCmd()
	}
	return nil
}

func (m *Model) beginDestructiveCommit(id uint64) tea.Cmd {
	for i := range m.pendingDestructiveActions {
		if m.pendingDestructiveActions[i].ID != id || m.pendingDestructiveActions[i].Committing {
			continue
		}
		m.pendingDestructiveActions[i].Committing = true
		m.pendingDestructiveActions[i].CommitStarted = time.Now()
		m.pendingDestructiveActions[i].Runtime = &destructiveActionRuntime{done: make(chan struct{})}
		action := m.pendingDestructiveActions[i]
		m.addToLog(fmt.Sprintf("%s: sending %d message(s) to the server", action.Kind, len(action.Entries)), false)
		return m.commitDestructiveActionCmd(action)
	}
	return nil
}

// failStuckDestructive restores an action whose result never arrived. It does
// nothing when the result already did.
func (m *Model) failStuckDestructive(id uint64) tea.Cmd {
	for _, action := range m.pendingDestructiveActions {
		if action.ID != id || !action.Committing {
			continue
		}
		failed := make([]db.Message, 0, len(action.Entries))
		for _, entry := range action.Entries {
			failed = append(failed, entry.Message)
		}
		m.addToLog(fmt.Sprintf("%s: no answer after %s; restoring the message(s)", action.Kind, destructiveCommitTimeout), true)
		return m.handleDestructiveResult(DestructiveActionResultMsg{
			ID: id, Kind: action.Kind, Failed: failed,
			Err: errors.New("timed out waiting for the server; the next sync will show the real state"),
		})
	}
	return nil
}

func (m Model) commitDestructiveActionCmd(action pendingDestructiveAction) tea.Cmd {
	database := m.db
	sessions := m.sessions
	return func() tea.Msg {
		defer close(action.Runtime.done)
		started := time.Now()
		result := executeDestructiveAction(action, database, sessions)
		result.Elapsed = time.Since(started)
		action.Runtime.result = result
		return result
	}
}

type destructiveBatchKey struct {
	sourceID int64
	targetID int64
}

func executeDestructiveAction(action pendingDestructiveAction, database *db.DB, sessions *imapClient.SessionPool) DestructiveActionResultMsg {
	return executeDestructiveBatches(action, database, func(entries []pendingDestructiveEntry) error {
		return executeDestructiveRemote(action.Kind, database, sessions, entries)
	})
}

// Keep remote confirmation and local result classification independently testable.
func executeDestructiveBatches(action pendingDestructiveAction, database *db.DB, remote func([]pendingDestructiveEntry) error) DestructiveActionResultMsg {
	result := DestructiveActionResultMsg{ID: action.ID, Kind: action.Kind}
	batches := make(map[destructiveBatchKey][]pendingDestructiveEntry)
	var order []destructiveBatchKey
	for _, entry := range action.Entries {
		key := destructiveBatchKey{sourceID: entry.Source.ID, targetID: entry.Target.ID}
		if _, ok := batches[key]; !ok {
			order = append(order, key)
		}
		batches[key] = append(batches[key], entry)
	}
	for _, key := range order {
		entries := batches[key]
		if err := remote(entries); err != nil {
			if result.RemoteErr == nil {
				result.RemoteErr = err
			}
			if result.Err == nil {
				result.Err = err
			}
			for _, entry := range entries {
				result.Failed = append(result.Failed, entry.Message)
			}
			continue
		}
		for _, entry := range entries {
			var err error
			if action.Kind == destructiveDelete {
				err = database.DeleteMessage(entry.Message.ID)
				// Already gone from the cache (another instance, or a sync, removed
				// it first): the server delete succeeded, so nothing is left to do.
				if errors.Is(err, db.ErrMessageNotFound) {
					err = nil
				}
				if err == nil && gmailAccount(entry.Account) {
					// Gmail trashed every copy; the other folders' caches would show
					// theirs until synced. A failure here only delays that cleanup.
					if copies, copyErr := database.EvictMessageCopies(entry.Source.AccountID, db.MessageKey(entry.Message), entry.Target.ID); copyErr == nil {
						for _, c := range copies {
							result.Evicted = append(result.Evicted, MessageRef{ID: c.ID, MailboxID: c.MailboxID})
						}
					}
				}
			} else if entry.Account.IMAPHost != "" && entry.Message.UID != 0 {
				err = database.EvictMessage(entry.Message.ID)
			} else {
				err = database.MoveMessage(entry.Message.ID, entry.Target.ID)
			}
			if err != nil {
				if result.Err == nil {
					result.Err = err
				}
				// A completed remote action remains hidden; sync will reconcile a
				// rare local cache write failure on the next mailbox refresh.
				if entry.Account.IMAPHost == "" || entry.Message.UID == 0 {
					result.Failed = append(result.Failed, entry.Message)
					continue
				}
				if action.Kind == destructiveDelete {
					if result.CacheErr == nil {
						result.CacheErr = err
					}
					result.CacheFailed = append(result.CacheFailed, MessageRef{ID: entry.Message.ID, MailboxID: entry.Message.MailboxID})
				}
			}
			result.Succeeded = append(result.Succeeded, MessageRef{ID: entry.Message.ID, MailboxID: entry.Message.MailboxID})
		}
	}
	return result
}

func executeDestructiveRemote(kind destructiveActionKind, database *db.DB, sessions *imapClient.SessionPool, entries []pendingDestructiveEntry) error {
	if len(entries) == 0 || entries[0].Account.IMAPHost == "" {
		return nil
	}
	uids := make([]uint32, 0, len(entries))
	for _, entry := range entries {
		if entry.Message.UID != 0 {
			uids = append(uids, entry.Message.UID)
		}
	}
	if len(uids) == 0 {
		return nil
	}
	ctx, cancel := context.WithTimeout(context.Background(), 45*time.Second)
	defer cancel()
	entry := entries[0]
	ctx = uidWriteContext(ctx, database, entry.Source.ID, entry.Source.Name)
	return sessions.Do(ctx, entry.Account, func(client *imapClient.Client) error {
		if kind == destructiveDelete && entry.Target.ID == 0 {
			if entry.PurgeTrash != "" {
				purge := make([]imapClient.PurgeMessage, 0, len(entries))
				for _, e := range entries {
					if e.Message.UID != 0 {
						purge = append(purge, imapClient.PurgeMessage{UID: e.Message.UID, MessageID: e.Message.MessageID})
					}
				}
				return client.PurgeViaTrash(ctx, entry.Source.Name, entry.PurgeTrash, purge)
			}
			return client.DeleteMessages(ctx, entry.Source.Name, uids)
		}
		return client.MoveMessages(ctx, entry.Source.Name, uids, entry.Target.Name)
	})
}

func (m *Model) handleDestructiveResult(result DestructiveActionResultMsg) tea.Cmd {
	// The working pill is on screen unless another action's undo pill is.
	workingShown := m.latestUndoableDestructive() == nil
	action, ok := m.removeDestructiveAction(result.ID)
	if !ok {
		return nil
	}
	if !action.CommitStarted.IsZero() {
		// Two clocks: how long the work took, and how long until the UI saw the
		// result. A big gap between them means the UI loop was blocked.
		m.addToLog(fmt.Sprintf("%s: server work took %s, result seen %s after sending; %d ok, %d failed",
			action.Kind, result.Elapsed.Round(time.Millisecond), time.Since(action.CommitStarted).Round(time.Millisecond),
			len(result.Succeeded), len(result.Failed)), len(result.Failed) > 0)
	}
	currentID := int64(0)
	if current := m.currentRowMessage(); current != nil {
		currentID = current.ID
	}
	if action.FocusedID != 0 && currentID == action.ReplacementID {
		for _, failed := range result.Failed {
			if failed.ID == action.FocusedID {
				currentID = action.FocusedID
				break
			}
		}
	}
	if m.threadedMessagesEnabled() {
		removed := make(map[int64]bool, len(result.Succeeded))
		for _, ref := range result.Succeeded {
			removed[ref.ID] = true
		}
		if removed[currentID] {
			// Keep the conversation selected when its representative is deleted.
			members := m.currentRowMessages()
			if thread := m.currentParentThread(); thread != nil {
				members = thread.Messages
			}
			for _, member := range members {
				if !removed[member.ID] {
					currentID = member.ID
					break
				}
			}
		}
	}
	if len(result.Succeeded) > 0 {
		// Reject list snapshots captured before this confirmed removal.
		m.readVersion++
	}
	for _, ref := range result.CacheFailed {
		if m.confirmedDeleteCache == nil {
			m.confirmedDeleteCache = make(map[int64]MessageRef)
		}
		m.confirmedDeleteCache[ref.ID] = ref
	}
	mailboxes := make(map[int64]bool)
	for _, ref := range result.Succeeded {
		mailboxes[ref.MailboxID] = true
		if m.needsYou.messageIDs[ref.ID] {
			delete(m.needsYou.messageIDs, ref.ID)
			m.needsYou.count--
		}
		m.removeMessageFromMemory(ref.ID)
	}
	for _, ref := range result.Evicted {
		mailboxes[ref.MailboxID] = true
		if m.needsYou.messageIDs[ref.ID] {
			delete(m.needsYou.messageIDs, ref.ID)
			m.needsYou.count--
		}
		m.removeMessageFromMemory(ref.ID)
	}
	for id := range mailboxes {
		if err := m.recountMailboxUnread(id); err != nil && result.Err == nil {
			result.Err = err
		}
	}
	m.applyFilter()
	if idx := m.indexOfFilteredMessage(currentID); idx >= 0 {
		m.messageCursor = idx
	}
	m.clampMessageViewAfterDestructiveChange()
	verb := destructivePastTense(action.Kind)
	switch {
	case len(result.CacheFailed) > 0 && len(result.Failed) > 0:
		failedErr := result.RemoteErr
		if failedErr == nil {
			failedErr = result.Err
		}
		m.setStatus(fmt.Sprintf("%s %d; %d failed: %v; local cache update failed for %d: %v", verb, len(result.Succeeded), len(result.Failed), failedErr, len(result.CacheFailed), result.CacheErr), true)
	case len(result.CacheFailed) > 0:
		m.setStatus(fmt.Sprintf("%s %d; %d failed; local cache update failed for %d: %v", verb, len(result.Succeeded), len(result.Failed), len(result.CacheFailed), result.CacheErr), true)
	case result.Err != nil && len(result.Failed) == 0:
		m.setStatus(fmt.Sprintf("%s; local cache update failed: %v", verb, result.Err), true)
	case len(result.Failed) > 0 && len(result.Succeeded) == 0:
		m.setStatus(fmt.Sprintf("%s failed: %v", action.Kind, result.Err), true)
	case len(result.Failed) > 0:
		m.setStatus(fmt.Sprintf("%s %d; %d failed and restored: %v", verb, len(result.Succeeded), len(result.Failed), result.Err), true)
	case len(result.Succeeded) > 1:
		m.setStatusPill(fmt.Sprintf("%s %d", verb, len(result.Succeeded)))
	default:
		m.setStatusPill(verb)
	}
	if workingShown && (m.statusPill || m.statusErr) {
		// Fade the yellow working pill into the green or red result.
		return tea.Batch(m.clearStatusCmd(), m.startPillFade(m.pill(alertWarn)))
	}
	return m.clearStatusCmd()
}

// gmailAccount reports whether an account is Gmail, where one message shows
// under several folders and deleting it removes it from all of them.
func gmailAccount(a config.AccountConfig) bool {
	return a.Provider == "Gmail" || strings.EqualFold(strings.TrimSpace(a.IMAPHost), "imap.gmail.com")
}

// gmailCopyPendingDelete reports whether msg is another folder's copy of a
// Gmail message with a delete pending, such as its All Mail copy. Those copies
// are hidden too, so switching folders mid-delete can't bring the message back.
func (m Model) gmailCopyPendingDelete(msg db.Message) bool {
	key := ""
	for _, action := range m.pendingDestructiveActions {
		if action.Kind != destructiveDelete {
			continue
		}
		for _, entry := range action.Entries {
			if entry.Message.ID == msg.ID || msg.MailboxID == entry.Target.ID || !gmailAccount(entry.Account) {
				continue
			}
			if key == "" {
				key = db.MessageKey(msg)
				if !strings.HasPrefix(key, "<") {
					return false
				}
			}
			if db.MessageKey(entry.Message) != key {
				continue
			}
			if mb := m.mailboxByID(msg.MailboxID); mb != nil && mb.AccountID == entry.Source.AccountID {
				return true
			}
		}
	}
	return false
}

func (m *Model) removeDestructiveAction(id uint64) (pendingDestructiveAction, bool) {
	for i, action := range m.pendingDestructiveActions {
		if action.ID == id {
			for _, entry := range action.Entries {
				delete(m.pendingUnreadExcluded, entry.Message.ID)
			}
			m.pendingDestructiveActions = append(m.pendingDestructiveActions[:i], m.pendingDestructiveActions[i+1:]...)
			return action, true
		}
	}
	return pendingDestructiveAction{}, false
}

func (m Model) messagePendingDestructive(id int64) bool {
	for _, action := range m.pendingDestructiveActions {
		for _, entry := range action.Entries {
			if entry.Message.ID == id {
				return true
			}
		}
	}
	return false
}

func (m Model) pendingUnreadCount(mailboxID int64) int64 {
	var count int64
	for _, action := range m.pendingDestructiveActions {
		for _, entry := range action.Entries {
			if entry.Message.MailboxID == mailboxID && !entry.Message.Read && !m.pendingUnreadExcluded[entry.Message.ID] {
				count++
			}
		}
	}
	return count
}

func (m Model) latestUndoableDestructive() *pendingDestructiveAction {
	for i := len(m.pendingDestructiveActions) - 1; i >= 0; i-- {
		if !m.pendingDestructiveActions[i].Committing {
			return &m.pendingDestructiveActions[i]
		}
	}
	return nil
}

func (m Model) destructiveUndoPrompt() string {
	action := m.latestUndoableDestructive()
	if action == nil {
		return ""
	}
	return destructiveVerb(*action, false) + " · ctrl+z undo"
}

// committingDestructive returns the latest action whose undo window has passed
// and is now waiting on the server, or nil.
func (m Model) committingDestructive() *pendingDestructiveAction {
	for i := len(m.pendingDestructiveActions) - 1; i >= 0; i-- {
		if m.pendingDestructiveActions[i].Committing {
			return &m.pendingDestructiveActions[i]
		}
	}
	return nil
}

// destructiveWorkingPrompt is the status pill shown while an action waits on
// the server, after its undo window: "deleting ⠋", "moving to Work ⠋". Plain
// themes get an ellipsis instead of the spinner.
func (m Model) destructiveWorkingPrompt() string {
	action := m.committingDestructive()
	if action == nil {
		return ""
	}
	verb := destructiveVerb(*action, true)
	if m.styles.PlainUI {
		return verb + "…"
	}
	return verb + " " + readAnimationFrames[m.readAnimationFrame%len(readAnimationFrames)]
}

// destructiveVerb describes an action for the status bar, as it waits out its
// undo window ("delete pending", "moved 2 to Work") or, when working, while the
// server confirms it ("deleting", "moving 2 to Work").
func destructiveVerb(action pendingDestructiveAction, working bool) string {
	verb := destructivePastTense(action.Kind)
	switch {
	case working:
		verb = destructivePresentTense(action.Kind)
	case action.Kind == destructiveDelete && len(action.Entries) > 0 && action.Entries[0].Forever:
		verb = "delete forever pending"
	case action.Kind == destructiveDelete:
		verb = "delete pending"
	}
	if action.Kind == destructiveMove && len(action.Entries) > 0 {
		target := action.Entries[0].Target.DisplayName
		if target == "" {
			target = action.Entries[0].Target.Name
		}
		if len(action.Entries) > 1 {
			return fmt.Sprintf("%s %d to %s", verb, len(action.Entries), cleanDisplayName(target))
		}
		return verb + " to " + cleanDisplayName(target)
	}
	if len(action.Entries) > 1 {
		verb += fmt.Sprintf(" %d", len(action.Entries))
	}
	return verb
}

func destructivePresentTense(kind destructiveActionKind) string {
	switch kind {
	case destructiveArchive:
		return "archiving"
	case destructiveDelete:
		return "deleting"
	default:
		return "moving"
	}
}

func destructivePastTense(kind destructiveActionKind) string {
	switch kind {
	case destructiveArchive:
		return "archived"
	case destructiveDelete:
		return "deleted"
	default:
		return "moved"
	}
}

func (m *Model) clampMessageViewAfterDestructiveChange() {
	count := m.activeMessageRowCount()
	if count == 0 {
		m.messageCursor = 0
		m.listOffset = 0
		m.clearViewportMessage()
		return
	}
	m.messageCursor = clamp(m.messageCursor, 0, count-1)
	m.listOffset = clamp(m.listOffset, 0, max(0, count-1))
	m.keepMessageCursorVisible()
	m.setViewportForCurrentRow()
}

func (m *Model) focusRestoredMessage(entries []pendingDestructiveEntry) {
	if len(entries) == 0 {
		m.clampMessageViewAfterDestructiveChange()
		return
	}
	id := entries[0].Message.ID
	if idx := m.indexOfFilteredMessage(id); idx >= 0 {
		m.messageCursor = idx
		m.keepMessageCursorVisible()
		m.setViewportForCurrentRow()
		return
	}
	m.clampMessageViewAfterDestructiveChange()
}

// FlushPendingDestructiveActions commits all cleanly pending actions before
// sessions close. It is used after Bubble Tea restores the terminal on exit.
func (m Model) FlushPendingDestructiveActions() error {
	var report quitFailures
	for _, action := range m.pendingDestructiveActions {
		report.total += len(action.Entries)
		if action.Committing {
			if action.Runtime != nil {
				<-action.Runtime.done
				report.collect(action.Runtime.result)
			}
			continue
		}
		result := executeDestructiveAction(action, m.db, m.sessions)
		report.collect(result)
	}
	return report.error("message(s), left unchanged in their folders")
}

func (m Model) HasPendingDestructiveActions() bool {
	return len(m.pendingDestructiveActions) > 0
}

// Delete row feedback, the status bar's undo gauge and the working pill's
// spinner share the read clock; each deadline remains independent.
func (m Model) deleteFeedbackActive() bool {
	return len(m.pendingDestructiveActions) > 0
}

func (m Model) messageActionPending(id int64) bool {
	_, read := m.pendingReads[id]
	_, suppressed := m.confirmedDeleteCache[id]
	return read || suppressed || m.messagePendingDestructive(id)
}

func (m Model) messageHiddenDestructive(id int64) bool {
	if _, suppressed := m.confirmedDeleteCache[id]; suppressed {
		return true
	}
	for _, action := range m.pendingDestructiveActions {
		for _, entry := range action.Entries {
			if entry.Message.ID == id {
				return true
			}
		}
	}
	return false
}

// A failed local write must not undo confirmed remote deletion. Retry only the
// local cleanup on list reloads; no new timer, IMAP request, or persistent queue.
func (m *Model) reconcileConfirmedDeletes(messages []db.Message) []db.Message {
	if len(m.confirmedDeleteCache) == 0 {
		return messages
	}
	filtered := make([]db.Message, 0, len(messages))
	for _, msg := range messages {
		if _, suppressed := m.confirmedDeleteCache[msg.ID]; !suppressed {
			filtered = append(filtered, msg)
		}
	}
	for id, ref := range m.confirmedDeleteCache {
		err := m.db.DeleteMessage(id)
		if err != nil {
			_, lookupErr := m.db.GetMessage(id)
			if !errors.Is(lookupErr, sql.ErrNoRows) {
				continue
			}
		}
		delete(m.confirmedDeleteCache, id)
		if m.needsYou.messageIDs[id] {
			delete(m.needsYou.messageIDs, id)
			m.needsYou.count--
		}
		m.readVersion++
		if err := m.recountMailboxUnread(ref.MailboxID); err != nil {
			m.setStatus("delete cache reconciliation failed: "+err.Error(), true)
		}
	}
	return filtered
}

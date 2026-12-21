package ui

import (
	"fmt"
	"sort"
	"strings"

	"github.com/allisonhere/tidemail/internal/conversation"
	"github.com/allisonhere/tidemail/internal/db"
	tea "github.com/charmbracelet/bubbletea"
)

// messageThread is a conversation from TideMail's shared thread engine.
type messageThread = conversation.Thread

func buildMessageThreads(messages []db.Message) []messageThread {
	return conversation.BuildThreads(messages)
}

func (m *Model) threadedMessagesEnabled() bool {
	return m.cfg.Display.ThreadedConversations && !m.selectedDraftsMailbox()
}

// messageRow references one real message; index zero is the conversation parent,
// the conversation's oldest message, with children following oldest to newest.
// The shared thread engine orders messages chronologically and the UI keeps that
// order; only the ordering of whole conversations follows the list sort.
type messageRow struct {
	ThreadIndex  int
	MessageIndex int
}

// Expansion belongs to one folder or search result, never to persistent mail state.
type conversationView struct {
	kind      sidebarRowKind
	mailboxID int64
	query     string
	open      bool // the default the marks are relative to
}

func (m *Model) conversationView() conversationView {
	if m.searchActive() {
		return conversationView{query: m.searchQuery, open: m.cfg.Display.ConversationsOpen}
	}
	if m.sidebarCursor >= 0 && m.sidebarCursor < len(m.sidebarRows) {
		row := m.sidebarRows[m.sidebarCursor]
		return conversationView{kind: row.kind, mailboxID: row.mailboxID, open: m.cfg.Display.ConversationsOpen}
	}
	return conversationView{open: m.cfg.Display.ConversationsOpen}
}

func (m *Model) rebuildMessageThreads() {
	if !m.threadedMessagesEnabled() {
		m.messageThreads = nil
		m.messageRows = nil
		m.toggledMessages = nil
		return
	}
	threads := buildMessageThreads(m.filteredMessages)
	virtual := m.selectedNeedsYou() || m.selectedWaiting() || m.selectedSnoozed()
	var positions map[int64]int
	if virtual {
		positions = make(map[int64]int, len(m.filteredMessages))
		for i, msg := range m.filteredMessages {
			positions[msg.ID] = i
		}
	}
	less := func(a, b db.Message) bool {
		if virtual {
			return positions[a.ID] < positions[b.ID]
		}
		if m.starredFirst && a.Starred != b.Starred {
			return a.Starred
		}
		if m.cfg.Display.UnreadFirst && m.sortsAsRead(a) != m.sortsAsRead(b) {
			return !m.sortsAsRead(a)
		}
		if !a.Date.Equal(b.Date) {
			return a.Date.After(b.Date)
		}
		return a.ID > b.ID
	}
	// A conversation's place in the list is decided by the message that ranks
	// first under the list ordering. The parent is its oldest message (or its
	// newest with conversation_newest_parent), whatever the ordering, so
	// reordering the list never reparents a conversation.
	type rankedThread struct {
		thread messageThread
		lead   db.Message
	}
	ranked := make([]rankedThread, len(threads))
	for i, t := range threads {
		lead := t.Messages[0]
		for _, msg := range t.Messages[1:] {
			if less(msg, lead) {
				lead = msg
			}
		}
		if m.cfg.Display.ConversationNewestParent {
			for i, j := 0, len(t.Messages)-1; i < j; i, j = i+1, j-1 {
				t.Messages[i], t.Messages[j] = t.Messages[j], t.Messages[i]
			}
		}
		t.Representative = t.Messages[0]
		ranked[i] = rankedThread{thread: t, lead: lead}
	}
	sort.SliceStable(ranked, func(i, j int) bool {
		if m.starredFirst && threadStarred(ranked[i].thread) != threadStarred(ranked[j].thread) {
			return threadStarred(ranked[i].thread)
		}
		return less(ranked[i].lead, ranked[j].lead)
	})
	for i := range ranked {
		threads[i] = ranked[i].thread
	}
	m.messageThreads = threads
	m.rebuildMessageRows()
}

// threadExpanded reports whether a conversation shows its children. They start
// the way the conversations_open setting says; a mark in toggledMessages on any
// member means the user switched this one.
func (m *Model) threadExpanded(thread messageThread) bool {
	open := m.cfg.Display.ConversationsOpen && thread.Count > 1
	return m.threadToggled(thread) != open
}

func (m *Model) threadToggled(thread messageThread) bool {
	for _, msg := range thread.Messages {
		if m.toggledMessages[msg.ID] {
			return true
		}
	}
	return false
}

func (m *Model) rebuildMessageRows() {
	m.invalidateComposePanes()
	m.messageRows = nil
	for i, thread := range m.messageThreads {
		m.messageRows = append(m.messageRows, messageRow{ThreadIndex: i})
		if m.threadToggled(thread) {
			for _, msg := range thread.Messages {
				m.toggledMessages[msg.ID] = true // include new arrivals
			}
		}
		if !m.threadExpanded(thread) {
			continue
		}
		for j := range thread.Messages {
			if j > 0 {
				m.messageRows = append(m.messageRows, messageRow{ThreadIndex: i, MessageIndex: j})
			}
		}
	}
}

func (m *Model) rowMessage(index int) *db.Message {
	if m.threadedMessagesEnabled() {
		if index < 0 || index >= len(m.messageRows) {
			return nil
		}
		row := m.messageRows[index]
		return &m.messageThreads[row.ThreadIndex].Messages[row.MessageIndex]
	}
	if index < 0 || index >= len(m.filteredMessages) {
		return nil
	}
	return &m.filteredMessages[index]
}

// currentParentThread is deliberately separate from ordinary message actions.
func (m *Model) currentParentThread() *messageThread {
	if !m.threadedMessagesEnabled() || m.messageCursor < 0 || m.messageCursor >= len(m.messageRows) {
		return nil
	}
	row := m.messageRows[m.messageCursor]
	if row.MessageIndex != 0 {
		return nil
	}
	return &m.messageThreads[row.ThreadIndex]
}

// Collapsed rows select a conversation; expanded rows select an exact email.
func (m *Model) currentConversationCollapsed() bool {
	thread := m.currentParentThread()
	return thread != nil && thread.Count > 1 && !m.threadExpanded(*thread)
}

// A SQL snapshot can see a successful write before its completion event arrives.
// Preserve the collapsed read selection during that pending window as well.
func (m *Model) preserveCollapsedReadSelection(readIDs []int64) bool {
	if !m.currentConversationCollapsed() {
		return false
	}
	thread := m.currentParentThread()
	for _, member := range thread.Messages {
		for _, id := range readIDs {
			if member.ID == id {
				return true
			}
		}
	}
	return m.rowReadPending(thread.Representative, *thread)
}

// A collapsed selection follows its representative without revealing children.
// Explicit message requests still use indexOfFilteredMessage directly.
func (m *Model) indexOfMessageSelection(messageID int64, collapsed bool) int {
	if collapsed && m.threadedMessagesEnabled() {
		for i, row := range m.messageRows {
			if row.MessageIndex != 0 {
				continue
			}
			for _, msg := range m.messageThreads[row.ThreadIndex].Messages {
				if msg.ID == messageID {
					return i
				}
			}
		}
		return -1
	}
	return m.indexOfFilteredMessage(messageID)
}

func (m *Model) toggleCurrentConversation() bool {
	thread := m.currentParentThread()
	if thread == nil || thread.Count < 2 {
		return false
	}
	id := thread.Representative.ID
	toggled := m.threadToggled(*thread)
	if m.toggledMessages == nil {
		m.toggledMessages = make(map[int64]bool)
	}
	members := thread.Messages
	if toggled && m.showUnreadOnly {
		// Hidden cached members may still carry marks. Clear only
		// this conversation, without exposing read history in the visible rows.
		for _, cached := range buildMessageThreads(m.messages) {
			for _, member := range cached.Messages {
				if member.ID == id {
					members = cached.Messages
					break
				}
			}
		}
	}
	for _, msg := range members {
		if toggled {
			delete(m.toggledMessages, msg.ID)
		} else {
			m.toggledMessages[msg.ID] = true
		}
	}
	m.rebuildMessageRows()
	m.messageCursor = m.indexOfFilteredMessage(id)
	m.keepMessageCursorVisible()
	return true
}

// Keep the existing cursor/offset model for every visible row.
func (m *Model) keepMessageCursorVisible() {
	count := m.activeMessageRowCount()
	if m.selectedDraftsMailbox() {
		count = len(m.drafts)
	}
	m.messageCursor = clamp(m.messageCursor, 0, max(0, count-1))
	m.listOffset = clamp(m.listOffset, 0, max(0, count-1))
	visible := max(1, m.articleRowsVisible())
	if m.messageCursor < m.listOffset {
		m.listOffset = m.messageCursor
	} else if m.messageCursor >= m.listOffset+visible {
		m.listOffset = m.messageCursor - visible + 1
	}
}

// threadStarred reports whether any message in the thread is starred.
func threadStarred(t messageThread) bool {
	for _, msg := range t.Messages {
		if msg.Starred {
			return true
		}
	}
	return false
}

func (m *Model) activeMessageRowCount() int {
	if m.threadedMessagesEnabled() {
		return len(m.messageRows)
	}
	return len(m.filteredMessages)
}

func (m *Model) currentRowMessage() *db.Message {
	return m.rowMessage(m.messageCursor)
}

// Ordinary actions always address real selected emails, including parents.
func (m Model) currentRowMessages() []db.Message {
	if msg := m.currentRowMessage(); msg != nil {
		return []db.Message{*msg}
	}
	return nil
}

func (m Model) selectedActionMessages() []db.Message {
	if !m.hasSelection() {
		return m.currentRowMessages()
	}
	msgs := make([]db.Message, 0, len(m.selectedMessages))
	for _, msg := range m.filteredMessages {
		if m.selectedMessages[msg.ID] {
			msgs = append(msgs, msg)
		}
	}
	return msgs
}

// lineMessages is what archive, delete, delete forever, move, star and snooze act
// on. In the reader it is the email on screen, even when messages are selected
// in the list. In the list it is the selection, else the line under the cursor;
// a collapsed conversation is one line, so all the messages it shows are
// included, for a selected line too. On an expanded conversation it is the one
// email.
func (m *Model) lineMessages() []db.Message {
	if m.focused == paneContent {
		if msg := m.currentContentMessage(); msg != nil {
			return []db.Message{*msg}
		}
		return m.currentRowMessages()
	}
	if m.focused != paneMessages || !m.threadedMessagesEnabled() {
		return m.selectedActionMessages()
	}
	if !m.hasSelection() {
		if m.currentConversationCollapsed() {
			return append([]db.Message(nil), m.currentParentThread().Messages...)
		}
		return m.currentRowMessages()
	}
	var msgs []db.Message
	for _, thread := range m.messageThreads {
		whole := m.selectedMessages[thread.Messages[0].ID] && !m.threadExpanded(thread)
		for _, msg := range thread.Messages {
			if whole || m.selectedMessages[msg.ID] {
				msgs = append(msgs, msg)
			}
		}
	}
	return msgs
}

// commandRemovalMessages is lineMessages for the command palette, whose target
// may be the email in the reader rather than the row under the cursor.
func (m *Model) commandRemovalMessages(target db.Message) []db.Message {
	if row := m.currentRowMessage(); m.focused == paneMessages && row != nil && row.ID == target.ID && m.currentConversationCollapsed() {
		return append([]db.Message(nil), m.currentParentThread().Messages...)
	}
	return []db.Message{target}
}

// distinctEmails keeps one of each email in msgs, in order: the same email can be
// there more than once, as copies from several accounts.
func distinctEmails(msgs []db.Message) []db.Message {
	seen := make(map[string]bool, len(msgs))
	var out []db.Message
	for _, msg := range msgs {
		if key := db.MessageKey(msg); !seen[key] {
			seen[key] = true
			out = append(out, msg)
		}
	}
	return out
}

// deleteLine deletes the messages one line of the list stands for. A conversation
// of several emails asks first; a single email, or copies of one, go at once.
func (m *Model) deleteLine(msgs []db.Message) tea.Cmd {
	all := m.withMixedViewCopies(msgs)
	if len(distinctEmails(msgs)) < 2 {
		m.pendingBulkDelete = nil
		return m.scheduleDelete(all)
	}
	m.pendingBulkDelete = append([]db.Message(nil), all...)
	m.pendingConversationDelete = true
	m.overlay = overlayBulkDeleteConfirm
	return nil
}

// conversationDeletePrompt is the question deleteLine asks: how many emails, from
// whom, about what.
func conversationDeletePrompt(msgs []db.Message, width int) string {
	emails := distinctEmails(msgs)
	seen := map[string]bool{}
	var senders []string
	for _, msg := range emails {
		if name := sanitizePluginLine(senderDisplay(msg.From)); name != "" && !seen[name] {
			seen[name] = true
			senders = append(senders, name)
		}
	}
	from := strings.Join(senders, ", ")
	if len(senders) > 3 {
		from = fmt.Sprintf("%s and %d more", strings.Join(senders[:3], ", "), len(senders)-3)
	}
	return "Delete the entire conversation?\n\n" +
		truncate(sanitizePluginLine(emails[0].Subject), width) + "\n" +
		truncate(fmt.Sprintf("%d emails from %s", len(emails), from), width)
}

func (m *Model) toggleCurrentRowSelection() {
	msgs := m.currentRowMessages()
	if len(msgs) == 0 {
		return
	}
	allSelected := true
	for _, msg := range msgs {
		if !m.selectedMessages[msg.ID] {
			allSelected = false
			break
		}
	}
	for _, msg := range msgs {
		if allSelected {
			delete(m.selectedMessages, msg.ID)
		} else {
			m.selectedMessages[msg.ID] = true
		}
	}
}

func (m *Model) messageRowSelected(msg db.Message, _ messageThread) bool {
	return m.selectedMessages[msg.ID]
}

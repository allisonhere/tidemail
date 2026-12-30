package ui

import (
	"encoding/json"
	"fmt"
	"strings"
	"time"

	"github.com/allisonhere/tidemail/internal/config"
	"github.com/allisonhere/tidemail/internal/db"
	"github.com/allisonhere/tidemail/internal/mailapp"
	"github.com/allisonhere/tidemail/internal/smtp"
	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"
)

func (m *Model) refreshOutbox() {
	m.invalidateComposePanes()
	if m.db == nil {
		return
	}
	items, err := m.db.ListOutbox()
	if err != nil {
		m.outboxStatus = "load failed: " + err.Error()
		return
	}
	m.outboxItems = items
	m.outboxCursor = clamp(m.outboxCursor, 0, max(0, len(items)-1))
}

// outboxTrouble summarizes the Outbox entries that need a person.
//
// Failed and uncertain are counted apart, and must stay apart. An uncertain
// entry is one RecoverOutbox found mid-flight at startup: the server may well
// have taken the message, which is why CanRetry refuses to retry it on its own
// rather than risk a duplicate. Calling that a failed send tells someone their
// mail did not go out when it probably did.
//
// retrying is an entry whose earlier attempt failed and that TideMail will try
// again, as opposed to a fresh one sitting in its undo window, which is the
// normal path for every message.
type outboxTrouble struct {
	failed    int
	uncertain int
	retrying  int
	// since is when the most recent failed or uncertain one last changed state.
	// The status bar reports it, because a standing warning with no age reads
	// as though it were about whatever the reader just did. Retries are left
	// out: one waiting for a connection changes every minute.
	since time.Time
}

func (t outboxTrouble) needsAttention() int { return t.failed + t.uncertain }

// summarizeOutbox reads m.outboxItems, which refreshOutbox keeps current after
// every enqueue, send result, retry and cancel, so this costs no query.
func (m Model) summarizeOutbox() outboxTrouble {
	var t outboxTrouble
	for _, item := range m.outboxItems {
		switch {
		case item.State == db.OutboxFailed:
			t.failed++
		case item.State == db.OutboxUncertain:
			t.uncertain++
		case item.Retrying():
			t.retrying++
			continue
		default:
			continue
		}
		if at := time.Unix(item.UpdatedAt, 0); item.UpdatedAt > 0 && at.After(t.since) {
			t.since = at
		}
	}
	return t
}

func (m *Model) openOutbox() {
	m.outboxStatus = ""
	m.outboxConfirmID = 0
	m.outboxConfirmEdit = false
	m.refreshOutbox()
	m.overlay = overlayOutbox
}

// outboxAccount resolves the account a queued message sends from. It matches on
// the stable config ID, falling back to the (name, user) pair for rows queued
// before that column existed — matching on the pair alone stranded every queued
// message when its account was renamed.
func (m Model) outboxAccount(item db.OutboxItem) (config.AccountConfig, bool) {
	return mailapp.ResolveOutboxAccount(m.cfg, item)
}

func (m *Model) scheduleOutbox(id int64) tea.Cmd {
	for _, p := range m.pendingSends {
		if p.ID == uint64(id) {
			return nil
		}
	}
	item, err := m.db.GetOutbox(id)
	if err != nil {
		m.outboxStatus = err.Error()
		return nil
	}
	if item.State != db.OutboxQueued {
		return nil
	}
	account, ok := m.outboxAccount(item)
	if !ok {
		m.outboxStatus = "Sender account unavailable; add or restore it before retrying."
		if err := m.db.FailQueuedOutbox(id, m.outboxStatus); err != nil {
			m.outboxStatus = err.Error()
		}
		m.refreshOutbox()
		return nil
	}
	var draft db.Draft
	msg, err := outboxMessage(item, account)
	if err == nil {
		err = json.Unmarshal(item.DraftJSON, &draft)
	}
	if err != nil {
		if saveErr := m.db.FailQueuedOutbox(id, "Cannot read saved message: "+err.Error()); saveErr != nil {
			m.outboxStatus = saveErr.Error()
		}
		m.refreshOutbox()
		return nil
	}
	m.pendingSends = append(m.pendingSends, pendingSend{
		ID: uint64(id), Account: account, Msg: msg, DraftID: item.DraftID, Attempts: item.Attempts,
		DueAt: item.NextAttempt,
		// Queued entries loaded on startup must retain a future delivery time;
		// there is no transient undo window to complete after a restart.
		Scheduled: item.NextAttempt > time.Now().Unix(),
		Compose:   m.composeRestored(draft, item.MessageJSON),
		Runtime:   newOutboxRuntime(m.db, m.sessions, id, account, m.deleteDraftCmd(item.DraftID)),
	})
	delay := time.Until(time.Unix(item.NextAttempt, 0))
	if delay <= 0 {
		return m.commitPendingSend(uint64(id))
	}
	return m.backgroundBuilder(func() tea.Cmd { return outboxTick(uint64(id), delay) })
}

// rearmOutbox restarts the timers of waiting messages after a suspend, during
// which they stood still. What came due in the meantime is sent now.
func (m *Model) rearmOutbox() tea.Cmd {
	var cmds []tea.Cmd
	for _, p := range m.pendingSends {
		if p.Committing {
			continue
		}
		if delay := time.Until(time.Unix(p.DueAt, 0)); delay > 0 {
			cmds = append(cmds, m.backgroundBuilder(func() tea.Cmd { return outboxTick(p.ID, delay) }))
		} else {
			cmds = append(cmds, m.commitPendingSend(p.ID))
		}
	}
	return tea.Batch(cmds...)
}

func (m *Model) resumeOutbox() tea.Cmd {
	if m.db == nil {
		return nil
	}
	if err := m.db.RecoverStaleOutbox(); err != nil {
		m.setStatus("outbox recovery failed: "+err.Error(), true)
		return nil
	}
	m.refreshOutbox()
	var cmds []tea.Cmd
	for _, item := range m.outboxItems {
		if item.State == db.OutboxQueued {
			cmds = append(cmds, m.scheduleOutbox(item.ID))
		}
	}
	return tea.Batch(cmds...)
}

func (m Model) handleOutboxSent(msg MessageSentMsg) (tea.Model, tea.Cmd) {
	sentFrom := ""
	wasOffline := false
	for _, p := range m.pendingSends {
		if p.ID == msg.PendingID {
			sentFrom = p.Account.ID
			wasOffline = p.Offline
		}
	}
	m.removePendingSend(msg.PendingID)
	m.refreshOutbox()
	if msg.Skipped {
		return m, nil
	}
	if msg.CleanupErr != nil {
		m.setStatus(fmt.Sprintf("message sent, but cleanup failed: %v", msg.CleanupErr), true)
		return m, m.clearStatusCmd()
	}
	if msg.Err != nil {
		cmd := m.scheduleOutbox(int64(msg.PendingID))
		item, err := m.db.GetOutbox(int64(msg.PendingID))
		if err == nil && item.State == db.OutboxQueued && smtp.Offline(msg.Err) {
			for i := range m.pendingSends {
				if m.pendingSends[i].ID == msg.PendingID {
					m.pendingSends[i].Offline = true
				}
			}
			if wasOffline {
				// Said once; the status bar keeps showing the retry.
				return m, cmd
			}
			m.setStatus("can't reach the mail server · will send once connected"+outboxHint(m.keys), true)
			return m, tea.Batch(cmd, m.clearStatusCmd())
		}
		switch {
		case err == nil && item.State == db.OutboxQueued:
			m.setStatus(fmt.Sprintf("send failed · retry %d/%d in 1 minute", item.Attempts+1, item.MaxAttempts)+outboxHint(m.keys), true)
		case err == nil && item.State == db.OutboxUncertain:
			// Not a confirmed failure: smtp.ErrDeliveryUncertain means the
			// server may have taken the message. Calling this "failed" leads
			// to a needless retry and a duplicate if it actually sent.
			m.setStatus("delivery unconfirmed · saved in Outbox"+inParens(" ", m.keys.Outbox)+": "+msg.Err.Error(), true)
		default:
			m.setStatus("send failed · saved in Outbox"+inParens(" ", m.keys.Outbox)+": "+msg.Err.Error(), true)
		}
		return m, tea.Batch(cmd, m.clearStatusCmd())
	}
	// Delivered: fetch the Sent folder so the stored copy (the earliest
	// reliable record of the message) can start a Waiting on Them wait.
	syncSent := m.syncSentAfterSendCmd(sentFrom)
	if msg.Answered > 0 {
		// The replied-to message is now \Answered in the cache: redraw the
		// list so its row shows it.
		syncSent = tea.Batch(syncSent, m.reloadReadMessagesCmd())
	}
	if msg.SentCopyErr != nil {
		// The message was delivered — only the Sent-folder copy failed, so this
		// is not an error state.
		m.setStatus("message sent (no copy saved to Sent: "+msg.SentCopyErr.Error()+")", false)
		return m, tea.Batch(m.clearStatusCmd(), syncSent)
	}
	m.setStatus("message sent", false)
	return m, tea.Batch(m.clearStatusCmd(), syncSent)
}

func (m Model) outboxSending(id int64) bool {
	for _, p := range m.pendingSends {
		if p.ID == uint64(id) && p.Committing {
			return true
		}
	}
	return false
}

func (m Model) handleOutboxKey(key tea.KeyMsg) (tea.Model, tea.Cmd) {
	if m.outboxConfirmID != 0 {
		id := m.outboxConfirmID
		asEdit := m.outboxConfirmEdit
		m.outboxConfirmID = 0
		m.outboxConfirmEdit = false
		if key.String() != "y" {
			if asEdit {
				m.outboxStatus = "Edit canceled."
			} else {
				m.outboxStatus = "Retry canceled."
			}
			return m, nil
		}
		if asEdit {
			item, err := m.db.GetOutbox(id)
			if err != nil {
				m.outboxStatus = err.Error()
				return m, nil
			}
			return m.editOutboxItem(item)
		}
		return m.retryOutbox(id)
	}
	switch {
	case keyMatches(key, m.keys.Cancel), key.String() == "q":
		m.overlay = overlayNone
		return m, nil
	case keyMatches(key, m.keys.Up):
		m.outboxCursor = max(0, m.outboxCursor-1)
		m.outboxStatus = ""
		return m, nil
	case keyMatches(key, m.keys.Down):
		m.outboxCursor = min(max(0, len(m.outboxItems)-1), m.outboxCursor+1)
		m.outboxStatus = ""
		return m, nil
	}
	if len(m.outboxItems) == 0 {
		return m, nil
	}
	item := m.outboxItems[m.outboxCursor]
	if item.State == db.OutboxSending || m.outboxSending(item.ID) {
		m.outboxStatus = "Wait for this delivery attempt to finish."
		return m, nil
	}
	switch key.String() {
	case "r":
		if item.State == db.OutboxUncertain {
			m.outboxConfirmID = item.ID
			m.outboxStatus = "Delivery may have succeeded. Retry anyway? y / n"
			return m, nil
		}
		if item.State != db.OutboxFailed {
			m.outboxStatus = "Only failed messages need retrying."
			return m, nil
		}
		return m.retryOutbox(item.ID)
	case "e", "enter":
		if item.State == db.OutboxSent {
			m.outboxStatus = "This message has already been sent."
			return m, nil
		}
		if item.State == db.OutboxUncertain {
			m.outboxConfirmID = item.ID
			m.outboxConfirmEdit = true
			m.outboxStatus = "Delivery may have succeeded. Editing gives up this record. Edit anyway? y / n"
			return m, nil
		}
		return m.editOutboxItem(item)
	case "d":
		if item.State != db.OutboxSent {
			m.outboxStatus = "Use e to cancel delivery and move this message to Drafts."
			return m, nil
		}
		if err := m.db.DeleteOutbox(item.ID); err != nil {
			m.outboxStatus = err.Error()
			return m, nil
		}
		m.refreshOutbox()
	}
	return m, nil
}

// editOutboxItem turns a queued/failed/uncertain outbox entry back into a
// draft for editing. Callers must gate OutboxUncertain through a y/n
// confirmation first (handleOutboxKey's "e"/"enter" case) — EditOutbox
// unconditionally deletes the outbox row, so for an uncertain delivery this
// is the only record that it existed.
func (m Model) editOutboxItem(item db.OutboxItem) (tea.Model, tea.Cmd) {
	if _, ok := m.outboxAccount(item); !ok {
		m.outboxStatus = "Restore the sender account before editing."
		return m, nil
	}
	draft, err := m.db.EditOutbox(item.ID)
	if err != nil {
		m.outboxStatus = err.Error()
		return m, nil
	}
	m.removePendingSend(uint64(item.ID))
	m.refreshOutbox()
	m.compose = m.composeRestored(draft, item.MessageJSON)
	m.overlay = overlayCompose
	return m, nil
}

func (m Model) retryOutbox(id int64) (tea.Model, tea.Cmd) {
	item, err := m.db.GetOutbox(id)
	if err != nil {
		m.outboxStatus = err.Error()
		return m, nil
	}
	if _, ok := m.outboxAccount(item); !ok {
		m.outboxStatus = "Restore the sender account before retrying."
		return m, nil
	}
	if err := m.db.RetryOutbox(id, config.NormalizeSendMaxAttempts(m.cfg.Display.SendMaxAttempts)); err != nil {
		m.outboxStatus = err.Error()
		return m, nil
	}
	m.outboxStatus = "Retrying with the current attempt limit."
	m.refreshOutbox()
	cmd := m.scheduleOutbox(id)
	return m, cmd
}

func (m Model) renderOutbox(width, height int, chrome managerChrome) string {
	width = max(1, width)
	height = max(1, height)
	style := lipgloss.NewStyle().Background(chrome.baseBg).Foreground(chrome.text).Width(width)
	line := func(text string) string {
		return style.Render(clampView(unescapeDisplayText(text), width, 1, chrome.baseBg))
	}
	rows := []string{}
	visible := max(1, height-7)
	start := max(0, m.outboxCursor-visible+1)
	for i := start; i < min(len(m.outboxItems), start+visible); i++ {
		item := m.outboxItems[i]
		subject := item.Subject
		if subject == "" {
			subject = "(no subject)"
		}
		text := fmt.Sprintf("%-9s %d/%d  %s", item.State, item.Attempts, item.MaxAttempts, subject)
		rowStyle := style
		prefix := "  "
		if i == m.outboxCursor {
			prefix = "> "
			rowStyle = rowStyle.Background(chrome.highlight).Foreground(chrome.highlightFg)
		}
		rows = append(rows, listRowHit(i, m.outboxCursor, rowStyle.Render(clampView(prefix+unescapeDisplayText(text), width, 1, chrome.baseBg))))
	}
	if len(m.outboxItems) == 0 {
		rows = append(rows, line("No queued or sent messages yet."))
	}
	body := padBlock(rows, visible, width, chrome.baseBg)
	details := []string{}
	if len(m.outboxItems) > 0 {
		item := m.outboxItems[m.outboxCursor]
		details = append(details, line("From: "+item.AccountUser), line("To: "+item.Recipients))
		detail := item.LastError
		if item.State == db.OutboxQueued {
			detail = "Next attempt: " + time.Unix(item.NextAttempt, 0).Local().Format("Jan 2 3:04:05 PM")
			if item.LastError != "" {
				detail += " · " + item.LastError
			}
		}
		if item.State == db.OutboxUncertain {
			detail = "Check Sent mail before retrying; delivery may have succeeded."
		}
		details = append(details, line(detail))
	}
	footer := line("r retry · e/enter edit · d clear sent · esc close")
	return clampView(strings.Join([]string{line("State     Tries  Subject"), body, padBlock(details, 3, width, chrome.baseBg), line(m.outboxStatus), footer}, "\n"), width, height, chrome.baseBg)
}

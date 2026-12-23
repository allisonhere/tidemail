package ui

import (
	"fmt"
	"net"
	"strings"
	"testing"
	"time"

	tea "github.com/charmbracelet/bubbletea"

	"github.com/allisonhere/tidemail/internal/config"
	"github.com/allisonhere/tidemail/internal/db"
)

// offlineAttempt plays one delivery that finds no connection: the claim, the
// result recorded by mailapp.Deliver, and the message the UI gets.
func offlineAttempt(t *testing.T, m Model, id uint64) (Model, tea.Cmd) {
	t.Helper()
	if ok, err := m.db.ClaimOutbox(int64(id)); err != nil || !ok {
		t.Fatalf("claim: %v %v", ok, err)
	}
	err := fmt.Errorf("dial smtp: %w", &net.OpError{Op: "dial", Net: "tcp", Err: &net.DNSError{Err: "no such host", Name: "smtp.example.com"}})
	if err := m.db.WaitOutbox(int64(id), err.Error(), time.Now().Add(time.Minute).Unix()); err != nil {
		t.Fatal(err)
	}
	next, cmd := m.Update(MessageSentMsg{PendingID: id, Err: err})
	return next.(Model), cmd
}

func queueOfflineSend(t *testing.T) (Model, uint64) {
	t.Helper()
	m := newSendTestModel(t, 5)
	account := config.AccountConfig{ID: "acct-offline", Name: "Personal", User: "me@example.com"}
	m.cfg.Accounts = []config.AccountConfig{account}
	m, _ = queueTestSendFrom(t, m, account)
	return m, m.pendingSends[0].ID
}

func TestOfflineSendKeepsWaitingQuietly(t *testing.T) {
	m, id := queueOfflineSend(t)
	for attempt := range 5 {
		m.statusMsg = ""
		m.commitPendingSend(id)
		if attempt > 0 && m.statusMsg != "" {
			t.Fatalf("attempt %d announced %q", attempt+1, m.statusMsg)
		}
		var cmd tea.Cmd
		m, cmd = offlineAttempt(t, m, id)
		if cmd == nil || len(m.pendingSends) != 1 || m.pendingSends[0].Committing {
			t.Fatalf("attempt %d: no further attempt is planned", attempt+1)
		}
		if said := strings.Contains(m.statusMsg, "will send once connected"); said != (attempt == 0) {
			t.Fatalf("attempt %d: status %q", attempt+1, m.statusMsg)
		}
		if trouble := m.summarizeOutbox(); trouble.retrying != 1 || trouble.needsAttention() != 0 {
			t.Fatalf("attempt %d: %+v", attempt+1, trouble)
		}
	}
	if m.undoLatestPendingSend() {
		t.Error("Ctrl+Z took back a message waiting for a connection")
	}
	if err := m.FlushPendingSends(); err != nil {
		t.Errorf("quitting tried to send it: %v", err)
	}
}

// Timers stand still while the computer sleeps, so waking has to restart them.
func TestResumeSendsWhatCameDue(t *testing.T) {
	m, id := queueOfflineSend(t)
	m, _ = offlineAttempt(t, m, id)
	m.lastResumeTick = time.Now().Add(-time.Hour)

	// Not due yet: it keeps waiting, on a new timer.
	next, _ := m.handleResumeTick(resumeTickMsg{at: time.Now()})
	m = next.(Model)
	if m.pendingSends[0].Committing {
		t.Fatal("sent before it was due")
	}

	m.pendingSends[0].DueAt = time.Now().Add(-10 * time.Minute).Unix()
	m.lastResumeTick = time.Now().Add(-time.Hour)
	next, _ = m.handleResumeTick(resumeTickMsg{at: time.Now()})
	m = next.(Model)
	if !m.pendingSends[0].Committing || m.outboxItems[0].State != db.OutboxSending {
		t.Fatalf("a message that came due during sleep was not sent: %+v", m.outboxItems[0])
	}
}

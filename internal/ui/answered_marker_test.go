package ui

import (
	"strings"
	"testing"
	"time"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/x/ansi"

	"github.com/allisonhere/tidemail/internal/config"
	"github.com/allisonhere/tidemail/internal/db"
)

// answeredModel loads three INBOX messages: read and answered, read, and
// unread but answered (answered from another client before it was read here).
func answeredModel(t *testing.T, cfg config.Config) Model {
	t.Helper()
	database := newContactTestDB(t)
	acct, err := database.AddAccount("a", "A", "")
	if err != nil {
		t.Fatal(err)
	}
	box, err := database.UpsertMailbox(db.Mailbox{AccountID: acct, Name: "INBOX"})
	if err != nil {
		t.Fatal(err)
	}
	now := time.Now()
	for i, s := range []struct {
		subject string
		read    bool
		flags   []string
	}{
		{"Replied already", true, []string{`\Seen`, `\Answered`}},
		{"Just read", true, []string{`\Seen`}},
		{"Unread answered", false, []string{`\Answered`}},
	} {
		msg := db.Message{MailboxID: box, UID: uint32(i + 1), Subject: s.subject, Date: now.Add(-time.Duration(i) * time.Minute), Read: s.read, Flags: s.flags}
		if err := database.UpsertMessage(msg); err != nil {
			t.Fatal(err)
		}
	}
	msgs, err := database.ListMessages(box)
	if err != nil {
		t.Fatal(err)
	}
	m := NewModel(database, cfg, "dev", false)
	m.width, m.height = 100, 20
	m.mailboxes = []db.Mailbox{{ID: box, AccountID: acct, Name: "INBOX"}}
	m.sidebarRows = []sidebarRow{{kind: rowKindMailbox, accountID: acct, mailboxID: box}}
	m.messages = msgs
	m.applyFilter()
	m.messageCursor = -1
	return m
}

// statusCell is the row's first two cells: the unread/answered/cursor column.
func statusCell(t *testing.T, m Model, subject string) string {
	t.Helper()
	line := []rune(lineContaining(t, ansi.Strip(m.renderMessagesPane()), subject))
	// The status column sits a fixed distance before the subject: two cells
	// of status, the star column and the sender column.
	ref := []rune(lineContaining(t, ansi.Strip(m.renderMessagesPane()), "Unread answered"))
	start := 0
	for start < len(ref) && string(ref[start:start+2]) != m.messageRowPrefix(false) {
		start++
	}
	return string(line[start : start+2])
}

// A read message you have replied to shows ↪ (r without icons) where read
// mail shows its dot;
// unread mail keeps the unread marker, which matters more (#247).
func TestAnsweredMarkerInStatusColumn(t *testing.T) {
	for _, c := range []struct {
		name   string
		mutate func(*config.Config)
		read   string
		marker string
	}{
		{"icons", func(*config.Config) {}, "· ", "↪ "},
		{"no icons", func(c *config.Config) { c.Display.Icons = false }, "  ", "r "},
	} {
		t.Run(c.name, func(t *testing.T) {
			cfg := config.DefaultConfig()
			c.mutate(&cfg)
			m := answeredModel(t, cfg)
			if got := statusCell(t, m, "Replied already"); got != c.marker {
				t.Fatalf("answered row status = %q, want %q", got, c.marker)
			}
			if got := statusCell(t, m, "Just read"); got != c.read {
				t.Fatalf("read row status = %q, want %q", got, c.read)
			}
			if got := statusCell(t, m, "Unread answered"); got != m.messageRowPrefix(false) {
				t.Fatalf("unread answered row status = %q, want the unread marker %q", got, m.messageRowPrefix(false))
			}
			col := func(subject string) int {
				line := lineContaining(t, ansi.Strip(m.renderMessagesPane()), subject)
				return ansi.StringWidth(line[:strings.Index(line, subject)])
			}
			if a, b := col("Replied already"), col("Just read"); a != b {
				t.Fatalf("subjects not aligned: %d vs %d", a, b)
			}
		})
	}
}

// After a reply is delivered and its original marked \Answered, the list
// reloads so the original's row shows r without waiting for a sync.
func TestSentReplyReloadsListToShowAnswered(t *testing.T) {
	m := answeredModel(t, config.DefaultConfig())
	var target db.Message
	for _, msg := range m.messages {
		if msg.Subject == "Just read" {
			target = msg
		}
	}
	if err := m.db.AddMessageFlag(target.ID, `\Answered`); err != nil {
		t.Fatal(err)
	}
	next, cmd := m.handleOutboxSent(MessageSentMsg{Answered: 1})
	m = next.(Model)
	var loaded *MessagesLoadedMsg
	for _, msg := range runCmdsBriefly(cmd) {
		if l, ok := msg.(MessagesLoadedMsg); ok {
			loaded = &l
		}
	}
	if loaded == nil {
		t.Fatal("sending a reply that marked its original did not reload the list")
	}
	updated, _ := m.Update(*loaded)
	if got := statusCell(t, updated.(Model), "Just read"); got != "↪ " {
		t.Fatalf("replied-to row status = %q, want %q", got, "↪ ")
	}
}

// runCmdsBriefly runs cmd, expanding batches, and collects the messages that
// arrive quickly; timers (status clears, retries) are left behind.
func runCmdsBriefly(cmd tea.Cmd) []tea.Msg {
	if cmd == nil {
		return nil
	}
	done := make(chan tea.Msg, 1)
	go func() { done <- cmd() }()
	select {
	case msg := <-done:
		if batch, ok := msg.(tea.BatchMsg); ok {
			var out []tea.Msg
			for _, c := range batch {
				out = append(out, runCmdsBriefly(c)...)
			}
			return out
		}
		return []tea.Msg{msg}
	case <-time.After(300 * time.Millisecond):
		return nil
	}
}

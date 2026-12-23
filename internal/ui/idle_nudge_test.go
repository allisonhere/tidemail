package ui

import (
	"context"
	"errors"
	"net"
	"testing"
	"time"

	"github.com/allisonhere/tidemail/internal/config"
	imapClient "github.com/allisonhere/tidemail/internal/imap"
	"github.com/emersion/go-imap/v2/imapserver"
	"github.com/emersion/go-imap/v2/imapserver/imapmemserver"
)

// The server announces a message once. One that comes in after a sync has
// searched, but before it has finished, must not wait for the safety poll.
func TestMailArrivingDuringASyncIsFetchedAfterIt(t *testing.T) {
	backend := imapmemserver.New()
	user := imapmemserver.NewUser("test", "password")
	backend.AddUser(user)
	if err := user.Create("INBOX", nil); err != nil {
		t.Fatal(err)
	}
	server := imapserver.New(&imapserver.Options{InsecureAuth: true, NewSession: func(*imapserver.Conn) (imapserver.Session, *imapserver.GreetingData, error) {
		return backend.NewSession(), nil, nil
	}})
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	go func() { _ = server.Serve(listener) }()
	t.Cleanup(func() { _ = server.Close(); _ = listener.Close() })

	m, database, _ := newAnnotationDBModel(t, t.TempDir(), 0)
	t.Cleanup(m.sessions.Close)
	inbox := m.mailboxes[0]
	cfg := config.AccountConfig{Name: "Personal", IMAPHost: "127.0.0.1", IMAPPort: listener.Addr().(*net.TCPAddr).Port, User: "test", Password: "password"}
	m.cfg.Accounts = []config.AccountConfig{cfg}
	m.cfg.Display.Notifications = false

	sender := imapClient.New(cfg)
	if err := sender.Connect(context.Background()); err != nil {
		t.Fatal(err)
	}
	defer sender.Close()
	deliver := func(subject string) {
		t.Helper()
		now := time.Now()
		raw := []byte("From: a@example.com\r\nTo: b@example.com\r\nSubject: " + subject + "\r\nDate: " + now.Format(time.RFC1123Z) + "\r\n\r\nbody\r\n")
		if err := sender.AppendWithFlags(context.Background(), "INBOX", raw, now); err != nil {
			t.Fatal(err)
		}
	}
	cached := func() int {
		t.Helper()
		msgs, err := database.ListMessages(inbox.ID)
		if err != nil {
			t.Fatal(err)
		}
		return len(msgs)
	}

	// The bogus port keeps this watcher silent; the test sends its events.
	w := imapClient.NewWatcher(config.AccountConfig{Name: "Personal", IMAPHost: "127.0.0.1", IMAPPort: 1}, "INBOX", nil)
	defer w.Close()
	m.idleWatchers[inbox.AccountID] = idleWatcherEntry{watcher: w, mailboxID: inbox.ID, mailboxName: "INBOX"}
	nudge := func() {
		t.Helper()
		next, _ := m.Update(IdleEventMsg{AccountID: inbox.AccountID, MailboxID: inbox.ID, Watcher: w})
		m = next.(Model)
	}

	deliver("first")
	first := syncResultOf(t, m.syncMailboxCmd(inbox.ID, false))
	deliver("second")
	nudge()
	nudge()
	if got := cached(); first.Err != nil || got != 1 {
		t.Fatalf("first sync cached %d messages, %v", got, first.Err)
	}

	next, cmd := m.Update(first)
	m = next.(Model)
	second := syncResultOf(t, cmd)
	if got := cached(); second.Err != nil || got != 2 {
		t.Fatalf("the message that came mid-sync was not fetched: %d cached, %v", got, second.Err)
	}
	next, _ = m.Update(second)
	m = next.(Model)
	if m.syncing[inbox.ID] {
		t.Fatal("two announcements led to more than one extra sync")
	}

	// The other ways a mailbox stops being busy.
	for name, done := range map[string]any{
		"failed sync":     MailboxSyncedMsg{MailboxID: inbox.ID, Err: errors.New("connection reset")},
		"older mail":      OlderMessagesLoadedMsg{MailboxID: inbox.ID, Count: 3},
		"no older mail":   OlderMessagesLoadedMsg{MailboxID: inbox.ID, Exhausted: true},
		"older mail fail": OlderMessagesLoadedMsg{MailboxID: inbox.ID, Err: errors.New("connection reset")},
	} {
		for _, nudged := range []bool{true, false} {
			m.syncing[inbox.ID] = true
			if nudged {
				nudge()
			}
			next, _ = m.Update(done)
			m = next.(Model)
			if m.syncing[inbox.ID] != nudged {
				t.Errorf("%s, announced=%v: syncing again = %v", name, nudged, m.syncing[inbox.ID])
			}
			delete(m.syncing, inbox.ID)
			delete(m.syncNudged, inbox.ID)
		}
	}
}

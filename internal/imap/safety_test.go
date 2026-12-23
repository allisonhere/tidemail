package imap

import (
	"bufio"
	"context"
	"errors"
	"fmt"
	"net"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/allisonhere/tidemail/internal/config"
	"github.com/emersion/go-imap/v2"
)

func TestFetchSincePagePreservesReadState(t *testing.T) {
	port, cleanup := startTestServer(t)
	defer cleanup()
	unread := appendTestMessage(t, port, "INBOX", false)
	read := appendTestMessage(t, port, "INBOX", true)
	want := map[uint32]bool{unread: false, read: true}

	c := New(config.AccountConfig{IMAPHost: "127.0.0.1", IMAPPort: port, User: "testuser", Password: "testpass"})
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	if err := c.Connect(ctx); err != nil {
		t.Fatal(err)
	}
	defer c.Close()

	msgs, more, err := c.FetchSincePage(ctx, "INBOX", time.Now().Add(-24*time.Hour), 10, nil)
	if err != nil || more || len(msgs) != len(want) {
		t.Fatalf("fetch got %d messages, more=%v, err=%v", len(msgs), more, err)
	}
	for _, msg := range msgs {
		if seen, ok := want[msg.UID]; !ok || msg.Read != seen {
			t.Errorf("fetched UID %d has read=%v, want %v", msg.UID, msg.Read, seen)
		}
		if !strings.Contains(msg.BodyText, "Hello world") || !strings.Contains(msg.RawHeaders, "Subject: Test") {
			t.Errorf("fetched UID %d is missing its body or headers", msg.UID)
		}
	}
	state, _, err := c.ServerState(ctx, "INBOX")
	if err != nil || len(state) != len(want) {
		t.Fatalf("server state got %d messages, err=%v", len(state), err)
	}
	for _, msg := range state {
		if seen, ok := want[msg.UID]; !ok || msg.Seen != seen {
			t.Errorf("server UID %d has seen=%v, want %v", msg.UID, msg.Seen, seen)
		}
	}
}

func TestIncrementalPagesBoundBodiesAndCoverBacklog(t *testing.T) {
	port, cleanup := startTestServer(t)
	defer cleanup()
	for range 7 {
		appendTestMessage(t, port, "INBOX", false)
	}
	c := New(config.AccountConfig{IMAPHost: "127.0.0.1", IMAPPort: port, User: "testuser", Password: "testpass"})
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	if err := c.Connect(ctx); err != nil {
		t.Fatal(err)
	}
	defer c.Close()
	known := map[uint32]bool{}
	for page := 0; page < 4; page++ {
		msgs, more, err := c.FetchSincePage(ctx, "INBOX", time.Now().Add(-24*time.Hour), 2, known)
		if err != nil {
			t.Fatal(err)
		}
		if len(msgs) > 2 || len(msgs) == 0 {
			t.Fatalf("page %d fetched %d", page, len(msgs))
		}
		for _, m := range msgs {
			if known[m.UID] {
				t.Fatal("repeated UID", m.UID)
			}
			known[m.UID] = true
		}
		if more != (page < 3) {
			t.Fatalf("page %d more=%v", page, more)
		}
	}
	if len(known) != 7 {
		t.Fatalf("backlog skipped: %v", known)
	}
	msgs, more, err := c.FetchSincePage(ctx, "INBOX", time.Now().Add(-24*time.Hour), 2, known)
	if err != nil || more || len(msgs) != 0 {
		t.Fatalf("completed backlog: %v %v %v", msgs, more, err)
	}
}

func TestMarkAllSeenIncludesUncachedMessages(t *testing.T) {
	port, cleanup := startTestServer(t)
	defer cleanup()
	for range 4 {
		appendTestMessage(t, port, "INBOX", false)
	}
	c := New(config.AccountConfig{IMAPHost: "127.0.0.1", IMAPPort: port, User: "testuser", Password: "testpass"})
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	if err := c.Connect(ctx); err != nil {
		t.Fatal(err)
	}
	defer c.Close()
	if msgs, err := c.FetchMessages(ctx, "INBOX", 1); err != nil || len(msgs) != 1 {
		t.Fatalf("initial page %v %v", msgs, err)
	}
	if err := c.MarkAllSeen(ctx, "INBOX"); err != nil {
		t.Fatal(err)
	}
	msgs, _, err := c.ServerState(ctx, "INBOX")
	if err != nil || len(msgs) != 4 {
		t.Fatalf("state %v %v", msgs, err)
	}
	for _, m := range msgs {
		if !m.Seen {
			t.Fatal("server message still unread", m.UID)
		}
	}
}

func TestIncrementalPagesIncludeOldDatedMoves(t *testing.T) {
	port, cleanup := startTestServer(t)
	defer cleanup()
	for range 7 {
		appendTestMessage(t, port, "INBOX", false)
	}
	c := New(config.AccountConfig{IMAPHost: "127.0.0.1", IMAPPort: port, User: "testuser", Password: "testpass"})
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	if err := c.Connect(ctx); err != nil {
		t.Fatal(err)
	}
	defer c.Close()
	known := map[uint32]bool{1: true}
	// All message dates precede this watermark, as with a moved older message.
	for page := 0; page < 3; page++ {
		msgs, more, err := c.FetchSincePage(ctx, "INBOX", time.Now().Add(48*time.Hour), 2, known)
		if err != nil || len(msgs) != 2 || more != (page < 2) {
			t.Fatalf("page %d: %v more=%v err=%v", page, msgs, more, err)
		}
		for _, msg := range msgs {
			if known[msg.UID] {
				t.Fatal("duplicate UID")
			}
			known[msg.UID] = true
		}
	}
	if len(known) != 7 {
		t.Fatal("old-dated moves skipped", known)
	}
}

// searchRejectingProxy forwards IMAP traffic to port but answers any command
// containing match with reply, counting how many searches were rejected.
func searchRejectingProxy(t *testing.T, port int, match, reply string) (int, *atomic.Int32) {
	t.Helper()
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { ln.Close() })
	var rejected atomic.Int32
	go func() {
		for {
			client, err := ln.Accept()
			if err != nil {
				return
			}
			server, err := net.Dial("tcp", fmt.Sprintf("127.0.0.1:%d", port))
			if err != nil {
				client.Close()
				return
			}
			var mu sync.Mutex
			go func() {
				buf := make([]byte, 4096)
				for {
					n, err := server.Read(buf)
					if n > 0 {
						mu.Lock()
						_, _ = client.Write(buf[:n])
						mu.Unlock()
					}
					if err != nil {
						client.Close()
						return
					}
				}
			}()
			go func() {
				defer server.Close()
				r := bufio.NewReader(client)
				for {
					line, err := r.ReadString('\n')
					if err != nil {
						return
					}
					if strings.Contains(line, match) {
						rejected.Add(1)
						tag := strings.Fields(line)[0]
						mu.Lock()
						_, _ = client.Write([]byte(tag + " " + reply + "\r\n"))
						mu.Unlock()
						continue
					}
					if _, err := server.Write([]byte(line)); err != nil {
						return
					}
				}
			}()
		}
	}()
	return ln.Addr().(*net.TCPAddr).Port, &rejected
}

// sinceRejectingProxy answers any command using SINCE with NO, as Seznam's
// server does for go-imap's quoted dates.
func sinceRejectingProxy(t *testing.T, port int) (int, *atomic.Int32) {
	t.Helper()
	return searchRejectingProxy(t, port, " SINCE ", "NO SEARCH: mtd: internal error: Bad token (expecting date specification)")
}

// orRejectingProxy answers go-imap's parenthesized OR search key with the BAD
// reply azet.sk returns, as reported in #310.
func orRejectingProxy(t *testing.T, port int) (int, *atomic.Int32) {
	t.Helper()
	return searchRejectingProxy(t, port, " OR ", "BAD Server error: sequence item 1: expected string, list found")
}

func TestIncrementalSyncFallsBackWhenServerRejectsSince(t *testing.T) {
	port, cleanup := startTestServer(t)
	defer cleanup()
	for range 5 {
		appendTestMessage(t, port, "INBOX", false)
	}
	proxyPort, rejected := sinceRejectingProxy(t, port)
	c := New(config.AccountConfig{IMAPHost: "127.0.0.1", IMAPPort: proxyPort, User: "testuser", Password: "testpass"})
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	if err := c.Connect(ctx); err != nil {
		t.Fatal(err)
	}
	defer c.Close()

	since := time.Now().Add(-24 * time.Hour)
	// No cache yet: the fallback searches the whole mailbox, newest first.
	msgs, more, err := c.FetchSincePage(ctx, "INBOX", since, 3, nil)
	if err != nil || !more || len(msgs) != 3 {
		t.Fatalf("first page: %d messages, more=%v, err=%v", len(msgs), more, err)
	}
	known := map[uint32]bool{}
	for _, m := range msgs {
		known[m.UID] = true
	}
	// New mail arrives above the cached UIDs and is found by UID alone.
	appendTestMessage(t, port, "INBOX", false)
	appendTestMessage(t, port, "INBOX", false)
	msgs, more, err = c.FetchSincePage(ctx, "INBOX", since, 3, known)
	if err != nil || more || len(msgs) != 2 {
		t.Fatalf("second page: %d messages, more=%v, err=%v", len(msgs), more, err)
	}
	for _, m := range msgs {
		if known[m.UID] {
			t.Fatalf("UID %d fetched twice", m.UID)
		}
	}
	if got := rejected.Load(); got != 1 {
		t.Fatalf("server saw %d SINCE searches, want 1 before falling back", got)
	}
}

func TestIncrementalSyncFallsBackWhenServerRejectsOrSearch(t *testing.T) {
	port, cleanup := startTestServer(t)
	defer cleanup()
	for range 5 {
		appendTestMessage(t, port, "INBOX", false)
	}
	proxyPort, rejected := orRejectingProxy(t, port)
	c := New(config.AccountConfig{IMAPHost: "127.0.0.1", IMAPPort: proxyPort, User: "testuser", Password: "testpass"})
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	if err := c.Connect(ctx); err != nil {
		t.Fatal(err)
	}
	defer c.Close()

	since := time.Now().Add(-24 * time.Hour)
	// No cache yet: this sync uses SINCE alone, which the proxy accepts. It
	// warms the cache so the next sync sends the fused SINCE/UID OR criteria.
	msgs, more, err := c.FetchSincePage(ctx, "INBOX", since, 3, nil)
	if err != nil || !more || len(msgs) != 3 {
		t.Fatalf("first page: %d messages, more=%v, err=%v", len(msgs), more, err)
	}
	known := map[uint32]bool{}
	for _, m := range msgs {
		known[m.UID] = true
	}
	appendTestMessage(t, port, "INBOX", false)
	appendTestMessage(t, port, "INBOX", false)
	msgs, more, err = c.FetchSincePage(ctx, "INBOX", since, 3, known)
	if err != nil || more || len(msgs) != 2 {
		t.Fatalf("second page: %d messages, more=%v, err=%v", len(msgs), more, err)
	}
	for _, m := range msgs {
		if known[m.UID] {
			t.Fatalf("UID %d fetched twice", m.UID)
		}
	}
	if got := rejected.Load(); got != 1 {
		t.Fatalf("server saw %d OR searches, want 1 before falling back", got)
	}
}

func TestFetchSincePageDoesNotRetryUIDOnlySearch(t *testing.T) {
	port, cleanup := startTestServer(t)
	defer cleanup()
	appendTestMessage(t, port, "INBOX", false)
	proxyPort, rejected := searchRejectingProxy(t, port, "UID SEARCH", "BAD Server error: search failed")
	c := New(config.AccountConfig{IMAPHost: "127.0.0.1", IMAPPort: proxyPort, User: "testuser", Password: "testpass"})
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	if err := c.Connect(ctx); err != nil {
		t.Fatal(err)
	}
	defer c.Close()

	// A previous SINCE rejection left the connection on the UID-only search.
	// If that search itself fails, retrying the same criterion would only
	// duplicate the request.
	c.sinceRejected = true
	if _, _, err := c.FetchSincePage(ctx, "INBOX", time.Now().Add(-24*time.Hour), 3, nil); err == nil {
		t.Fatal("expected the rejected UID search to fail")
	}
	if got := rejected.Load(); got != 1 {
		t.Fatalf("server saw %d UID SEARCH commands, want 1 (no retry after a failed UID-only search)", got)
	}
}

func TestFetchSincePageLimitZero(t *testing.T) {
	t.Run("initial sync fetches all messages", func(t *testing.T) {
		port, cleanup := startTestServer(t)
		defer cleanup()
		for range 3 {
			appendTestMessage(t, port, "INBOX", false)
		}
		c := New(config.AccountConfig{IMAPHost: "127.0.0.1", IMAPPort: port, User: "testuser", Password: "testpass"})
		ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer cancel()
		if err := c.Connect(ctx); err != nil {
			t.Fatal(err)
		}
		defer c.Close()

		msgs, more, err := c.FetchSincePage(ctx, "INBOX", time.Time{}, 0, nil)
		if err != nil || more || len(msgs) != 3 {
			t.Fatalf("got %d messages, more=%v, err=%v; want all 3", len(msgs), more, err)
		}
	})

	t.Run("incremental sync uses the default page size", func(t *testing.T) {
		port, cleanup := startTestServer(t)
		defer cleanup()
		for range MessagesPerInitialSync + 1 {
			appendTestMessage(t, port, "INBOX", false)
		}
		c := New(config.AccountConfig{IMAPHost: "127.0.0.1", IMAPPort: port, User: "testuser", Password: "testpass"})
		ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer cancel()
		if err := c.Connect(ctx); err != nil {
			t.Fatal(err)
		}
		defer c.Close()

		msgs, more, err := c.FetchSincePage(ctx, "INBOX", time.Now().Add(-24*time.Hour), 0, nil)
		if err != nil || !more || len(msgs) != MessagesPerInitialSync {
			t.Fatalf("got %d messages, more=%v, err=%v; want default page of %d from %d", len(msgs), more, err, MessagesPerInitialSync, MessagesPerInitialSync+1)
		}
	})
}

func TestIncrementalSyncFetchErrorIsNotMasked(t *testing.T) {
	port, cleanup := startTestServer(t)
	defer cleanup()
	for range 5 {
		appendTestMessage(t, port, "INBOX", false)
	}
	proxyPort, _ := searchRejectingProxy(t, port, " FETCH ", "NO FETCH failed")
	c := New(config.AccountConfig{IMAPHost: "127.0.0.1", IMAPPort: proxyPort, User: "testuser", Password: "testpass"})
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	if err := c.Connect(ctx); err != nil {
		t.Fatal(err)
	}
	defer c.Close()

	// The search finds more than the page limit and then the FETCH fails:
	// the server error must reach the caller, not be replaced by the
	// "incremental page made no progress" diagnostic.
	msgs, _, err := c.FetchSincePage(ctx, "INBOX", time.Now().Add(-24*time.Hour), 3, nil)
	var imapErr *imap.Error
	if !errors.As(err, &imapErr) || imapErr.Type != imap.StatusResponseTypeNo || imapErr.Text != "FETCH failed" {
		t.Fatalf("got %d messages, err=%v; want *imap.Error type NO with text %q", len(msgs), err, "FETCH failed")
	}
}

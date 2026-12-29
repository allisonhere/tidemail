package imap

import (
	"context"
	"fmt"
	"slices"
	"testing"
	"time"

	"github.com/allisonhere/tidemail/internal/config"
	"github.com/emersion/go-imap/v2"
	"github.com/emersion/go-imap/v2/imapclient"
)

// appendAt puts a message in a folder with a given internal date and flags.
func appendAt(t *testing.T, c *Client, mailbox string, when time.Time, flags ...imap.Flag) uint32 {
	t.Helper()
	body := fmt.Sprintf("Subject: m %d\r\n\r\nbody", when.UnixNano())
	cmd := c.conn.Append(mailbox, int64(len(body)), &imap.AppendOptions{Flags: flags, Time: when})
	if _, err := cmd.Write([]byte(body)); err != nil {
		t.Fatal(err)
	}
	if err := cmd.Close(); err != nil {
		t.Fatal(err)
	}
	data, err := cmd.Wait()
	if err != nil {
		t.Fatalf("append: %v", err)
	}
	return uint32(data.UID)
}

func TestSearchOlderFindsOldMailAndHonorsProtections(t *testing.T) {
	c, done := connectTest(t)
	defer done()
	ctx := context.Background()
	old := time.Now().AddDate(0, 0, -40)

	oldSeen := appendAt(t, c, "INBOX", old, imap.FlagSeen)
	oldSeen2 := appendAt(t, c, "INBOX", old.Add(time.Hour), imap.FlagSeen)
	oldUnread := appendAt(t, c, "INBOX", old)
	oldStarred := appendAt(t, c, "INBOX", old, imap.FlagSeen, imap.FlagFlagged)
	oldDeleted := appendAt(t, c, "INBOX", old, imap.FlagSeen, imap.FlagDeleted)
	appendAt(t, c, "INBOX", time.Now(), imap.FlagSeen) // recent

	cutoff := time.Now().AddDate(0, 0, -14)
	got, err := c.SearchOlder(ctx, "INBOX", cutoff, true, true)
	if err != nil {
		t.Fatalf("SearchOlder: %v", err)
	}
	if want := []uint32{oldSeen, oldSeen2}; !slices.Equal(got.UIDs, want) {
		t.Fatalf("movable = %v, want %v (not the unread, starred, deleted or recent mail)", got.UIDs, want)
	}
	if got.Total != 4 {
		t.Fatalf("total = %d, want the four old messages that are not \\Deleted", got.Total)
	}
	if got.Validity == 0 {
		t.Fatal("the folder's UIDVALIDITY should come back for the move")
	}
	_ = oldDeleted

	// Without protections starred and unread mail are movable too.
	got, err = c.SearchOlder(ctx, "INBOX", cutoff, false, false)
	if err != nil {
		t.Fatal(err)
	}
	if want := []uint32{oldSeen, oldSeen2, oldUnread, oldStarred}; !slices.Equal(got.UIDs, want) {
		t.Fatalf("unprotected = %v, want %v", got.UIDs, want)
	}

	// Nothing is that old.
	got, err = c.SearchOlder(ctx, "INBOX", time.Now().AddDate(-5, 0, 0), true, true)
	if err != nil || len(got.UIDs) != 0 || got.Total != 0 {
		t.Fatalf("far past: %+v, %v", got, err)
	}
}

func TestSearchOlderChecksDatesItselfWhenServerRejectsBefore(t *testing.T) {
	port, cleanup := startTestServer(t)
	defer cleanup()
	proxyPort, rejected := searchRejectingProxy(t, port, "BEFORE ", "NO SEARCH: mtd: internal error: Bad token (expecting date specification)")
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	connect := func(port int) *Client {
		c := New(config.AccountConfig{IMAPHost: "127.0.0.1", IMAPPort: port, User: "testuser", Password: "testpass"})
		if err := c.Connect(ctx); err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() { c.Close() })
		return c
	}
	direct, c := connect(port), connect(proxyPort)
	old := time.Now().AddDate(0, 0, -40)
	cutoff := time.Now().AddDate(0, 0, -14)

	// Recent mail comes first, so old mail is not simply the lowest UIDs.
	appendAt(t, direct, "INBOX", time.Now(), imap.FlagSeen)
	oldSeen := appendAt(t, direct, "INBOX", old, imap.FlagSeen)
	oldUnread := appendAt(t, direct, "INBOX", old)
	oldStarred := appendAt(t, direct, "INBOX", old, imap.FlagSeen, imap.FlagFlagged)
	appendAt(t, direct, "INBOX", old, imap.FlagSeen, imap.FlagDeleted)
	appendAt(t, direct, "INBOX", time.Now(), imap.FlagSeen)

	got, err := c.SearchOlder(ctx, "INBOX", cutoff, true, true)
	if err != nil {
		t.Fatalf("SearchOlder: %v", err)
	}
	if want := []uint32{oldSeen}; !slices.Equal(got.UIDs, want) || got.Total != 3 || got.Validity == 0 {
		t.Fatalf("protected: %+v, want UIDs %v of 3 old messages", got, want)
	}
	got, err = c.SearchOlder(ctx, "INBOX", cutoff, false, false)
	if err != nil {
		t.Fatal(err)
	}
	if want := []uint32{oldSeen, oldUnread, oldStarred}; !slices.Equal(got.UIDs, want) {
		t.Fatalf("unprotected = %v, want %v", got.UIDs, want)
	}
	got, err = c.SearchOlder(ctx, "INBOX", time.Now().AddDate(-5, 0, 0), true, true)
	if err != nil || len(got.UIDs) != 0 || got.Total != 0 {
		t.Fatalf("far past: %+v, %v", got, err)
	}
	if n := rejected.Load(); n != 1 {
		t.Fatalf("server saw %d BEFORE searches, want 1 before falling back", n)
	}
}

func TestReceivedBeforeComparesWholeDaysAndSkipsUndatedMail(t *testing.T) {
	east, west := time.FixedZone("", 9*3600), time.FixedZone("", -8*3600)
	cutoff := time.Date(2026, 12, 15, 13, 0, 0, 0, west)
	msgs := []*imapclient.FetchMessageBuffer{
		{UID: 1, InternalDate: time.Date(2026, 12, 14, 23, 59, 0, 0, west)},
		{UID: 2, InternalDate: time.Date(2026, 12, 15, 0, 0, 0, 0, west)},
		// An earlier instant than UID 1, but the 15th where it was received.
		{UID: 3, InternalDate: time.Date(2026, 12, 15, 0, 30, 0, 0, east)},
		{UID: 4}, // the server sent no date
	}
	got := receivedBefore(msgs, cutoff)
	if len(got) != 1 || !got[1] {
		t.Fatalf("older = %v, want only UID 1", got)
	}
}

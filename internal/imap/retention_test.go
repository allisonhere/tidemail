package imap

import (
	"context"
	"fmt"
	"slices"
	"testing"
	"time"

	"github.com/emersion/go-imap/v2"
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

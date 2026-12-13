package imap

import (
	"context"
	"errors"
	"slices"
	"testing"
	"time"

	"github.com/emersion/go-imap/v2"
)

func TestEmptyFolderDeletesExactlyWhatWasListed(t *testing.T) {
	c, done := connectTest(t)
	defer done()
	ctx := context.Background()
	if err := c.conn.Create("Trash", nil).Wait(); err != nil {
		t.Fatal(err)
	}
	now := time.Now()
	a := appendAt(t, c, "Trash", now, imap.FlagSeen)
	b := appendAt(t, c, "Trash", now)
	d := appendAt(t, c, "Trash", now, imap.FlagSeen, imap.FlagDeleted) // another client's \Deleted
	inbox := appendAt(t, c, "INBOX", now)

	got, err := c.FolderUIDs(ctx, "Trash")
	if err != nil {
		t.Fatal(err)
	}
	if want := []uint32{a, b, d}; !slices.Equal(got.UIDs, want) || got.Validity == 0 {
		t.Fatalf("listing = %+v, want UIDs %v and a UIDVALIDITY", got, want)
	}

	late := appendAt(t, c, "Trash", now) // arrives after the count was shown
	var seen []uint32
	n, err := c.EmptyFolder(ctx, "Trash", got, func(batch []uint32) error { seen = append(seen, batch...); return nil })
	if err != nil || n != 3 || !slices.Equal(seen, got.UIDs) {
		t.Fatalf("EmptyFolder = %d, %v; batches %v", n, err, seen)
	}
	left, err := c.FolderUIDs(ctx, "Trash")
	if err != nil {
		t.Fatal(err)
	}
	if !slices.Equal(left.UIDs, []uint32{late}) {
		t.Fatalf("left in Trash = %v, want only the late arrival %d", left.UIDs, late)
	}
	if other, _ := c.FolderUIDs(ctx, "INBOX"); !slices.Contains(other.UIDs, inbox) {
		t.Fatal("other folders must not be touched")
	}
}

func TestEmptyFolderRefusesARenumberedFolder(t *testing.T) {
	c, done := connectTest(t)
	defer done()
	ctx := context.Background()
	uid := appendAt(t, c, "INBOX", time.Now())
	got, err := c.FolderUIDs(ctx, "INBOX")
	if err != nil {
		t.Fatal(err)
	}
	got.Validity++ // as if the server renumbered the folder since the count
	if n, err := c.EmptyFolder(ctx, "INBOX", got, nil); !errors.Is(err, ErrUIDValidityChanged) || n != 0 {
		t.Fatalf("EmptyFolder = %d, %v; want ErrUIDValidityChanged", n, err)
	}
	if left, _ := c.FolderUIDs(ctx, "INBOX"); !slices.Contains(left.UIDs, uid) {
		t.Fatal("nothing should be deleted from a renumbered folder")
	}
}

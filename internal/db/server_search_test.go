package db

import (
	"context"
	"testing"
)

func TestCacheServerSearchMatchesPreservesLocalStateAndPaging(t *testing.T) {
	database := openReconcileTestDB(t)
	accountID, err := database.AddAccount("", "Account", "")
	if err != nil {
		t.Fatal(err)
	}
	folder, err := database.UpsertMailbox(Mailbox{AccountID: accountID, Name: "INBOX"})
	if err != nil {
		t.Fatal(err)
	}
	if err := database.SetMailboxUIDValidity(folder, 99); err != nil {
		t.Fatal(err)
	}
	for _, uid := range []uint32{10, 20} {
		if err := database.UpsertMessage(Message{MailboxID: folder, UID: uid, Subject: "local", Read: true}); err != nil {
			t.Fatal(err)
		}
	}
	if err := database.DeleteMessage(messageIDForUID(t, database, folder, 10)); err != nil {
		t.Fatal(err)
	}
	matches := []Message{{UID: 5, Subject: "old"}, {UID: 10, Subject: "deleted"}, {UID: 20, Subject: "stale flags"}}
	ids, err := database.CacheServerSearchMatches(context.Background(), folder, 99, matches)
	if err != nil || len(ids) != 2 {
		t.Fatalf("cached IDs=%v err=%v", ids, err)
	}
	item, err := database.GetMessage(ids[1])
	if err != nil || !item.Read || item.Subject != "local" {
		t.Fatalf("search overwrote cached state: %+v err=%v", item, err)
	}
	if floor, err := database.OldestMessageUID(folder); err != nil || floor != 20 {
		t.Fatalf("backfill floor=%d err=%v", floor, err)
	}
	if _, err := database.CacheServerSearchMatches(context.Background(), folder, 100, matches); err == nil {
		t.Fatal("different UID validity must be rejected")
	}

	if err := database.UpsertMessage(Message{MailboxID: folder, UID: 5, Subject: "old"}); err != nil {
		t.Fatal(err)
	}
	if floor, err := database.OldestMessageUID(folder); err != nil || floor != 5 {
		t.Fatalf("backfilled UID did not advance the cursor: floor=%d err=%v", floor, err)
	}
}

// A message that search cached first is still new to the sync that fetches it,
// so it must get filter rules and a notification.
func TestSearchOnlyMessageIsStillNewToSync(t *testing.T) {
	database := openReconcileTestDB(t)
	accountID, err := database.AddAccount("", "Account", "")
	if err != nil {
		t.Fatal(err)
	}
	folder, err := database.UpsertMailbox(Mailbox{AccountID: accountID, Name: "INBOX"})
	if err != nil {
		t.Fatal(err)
	}
	match := Message{UID: 7, Subject: "just arrived"}
	if _, err := database.CacheServerSearchMatches(context.Background(), folder, 99, []Message{match}); err != nil {
		t.Fatal(err)
	}
	if exists, err := database.MessageExists(folder, 7); err != nil || exists {
		t.Fatalf("search-only message exists=%v err=%v, want it to count as unsynced", exists, err)
	}
	match.MailboxID = folder
	if err := database.UpsertMessage(match); err != nil {
		t.Fatal(err)
	}
	if exists, err := database.MessageExists(folder, 7); err != nil || !exists {
		t.Fatalf("synced message exists=%v err=%v", exists, err)
	}
}

package db

import "testing"

func TestEvictMessageCopiesKeepsFoldersAndAccountScope(t *testing.T) {
	d := newTestDB(t)
	account, err := d.AddAccount("copy-a", "Copy A", "")
	if err != nil {
		t.Fatal(err)
	}
	otherAccount, err := d.AddAccount("copy-b", "Copy B", "")
	if err != nil {
		t.Fatal(err)
	}
	mailbox := func(accountID int64, name string) int64 {
		t.Helper()
		id, err := d.UpsertMailbox(Mailbox{AccountID: accountID, Name: name})
		if err != nil {
			t.Fatal(err)
		}
		return id
	}
	source := mailbox(account, "INBOX")
	target := mailbox(account, "Archive")
	keep := mailbox(account, "Trash")
	other := mailbox(otherAccount, "INBOX")
	for _, m := range []Message{
		{MailboxID: source, UID: 1, MessageID: "<dup@example.com>", Subject: "source copy"},
		{MailboxID: target, UID: 2, MessageID: "<dup@example.com>", Subject: "target copy"},
		{MailboxID: keep, UID: 3, MessageID: "<dup@example.com>", Subject: "kept copy"},
		{MailboxID: other, UID: 4, MessageID: "<dup@example.com>", Subject: "other account"},
		{MailboxID: source, UID: 5, MessageID: "<other@example.com>", Subject: "other message"},
	} {
		if err := d.UpsertMessage(m); err != nil {
			t.Fatal(err)
		}
	}

	if copies, err := d.EvictMessageCopies(account, "row:1"); err != nil || copies != nil {
		t.Fatalf("non Message-ID key: copies=%v err=%v", copies, err)
	}
	if copies, err := d.EvictMessageCopies(account, "<missing@example.com>"); err != nil || len(copies) != 0 {
		t.Fatalf("missing key: copies=%v err=%v", copies, err)
	}

	copies, err := d.EvictMessageCopies(account, "<dup@example.com>", keep)
	if err != nil {
		t.Fatal(err)
	}
	if len(copies) != 2 {
		t.Fatalf("evicted %d copies, want 2: %+v", len(copies), copies)
	}
	evicted := map[int64]bool{}
	for _, m := range copies {
		evicted[m.MailboxID] = true
	}
	if !evicted[source] || !evicted[target] || evicted[keep] || evicted[other] {
		t.Fatalf("evicted mailboxes = %v, want source and target only", evicted)
	}
	if got, err := d.ListMessages(source); err != nil || len(got) != 1 || got[0].MessageID != "<other@example.com>" {
		t.Fatalf("source after eviction = %v, err=%v", got, err)
	}
	if got, err := d.ListMessages(target); err != nil || len(got) != 0 {
		t.Fatalf("target after eviction = %v, err=%v", got, err)
	}
	if got, err := d.ListMessages(keep); err != nil || len(got) != 1 || got[0].MessageID != "<dup@example.com>" {
		t.Fatalf("kept mailbox after eviction = %v, err=%v", got, err)
	}
	if got, err := d.ListMessages(other); err != nil || len(got) != 1 || got[0].MessageID != "<dup@example.com>" {
		t.Fatalf("other account after eviction = %v, err=%v", got, err)
	}
}

func TestEvictionPreservesCollidingDestinationAndAllowsReturn(t *testing.T) {
	d := newTestDB(t)
	account, err := d.AddAccount("safety", "Safety", "")
	if err != nil {
		t.Fatal(err)
	}
	source, err := d.UpsertMailbox(Mailbox{AccountID: account, Name: "INBOX", UnreadCount: 1})
	if err != nil {
		t.Fatal(err)
	}
	target, err := d.UpsertMailbox(Mailbox{AccountID: account, Name: "Archive"})
	if err != nil {
		t.Fatal(err)
	}
	for _, m := range []Message{{MailboxID: source, UID: 1, MessageID: "<source>", Subject: "source"}, {MailboxID: target, UID: 1, MessageID: "<other>", Subject: "other"}} {
		if err := d.UpsertMessage(m); err != nil {
			t.Fatal(err)
		}
	}
	id, err := d.MessageIDByUID(source, 1)
	if err != nil {
		t.Fatal(err)
	}
	if err := d.EvictMessage(id); err != nil {
		t.Fatal(err)
	}
	dest, err := d.ListMessages(target)
	if err != nil || len(dest) != 1 || dest[0].Subject != "other" {
		t.Fatalf("destination damaged: %v %v", dest, err)
	}
	deleted, err := d.MessageDeletedLocally(source, 1, "<source>")
	if err != nil || deleted {
		t.Fatalf("eviction created tombstone: %v %v", deleted, err)
	}
	if err := d.UpsertMessage(Message{MailboxID: target, UID: 2, MessageID: "<source>"}); err != nil {
		t.Fatal(err)
	}
	if err := d.UpsertMessage(Message{MailboxID: source, UID: 3, MessageID: "<source>"}); err != nil {
		t.Fatal(err)
	}
	if err := d.MarkAllRead(source); err != nil {
		t.Fatal(err)
	}
	mb, err := d.GetMailbox(source)
	if err != nil || mb.UnreadCount != 0 {
		t.Fatalf("persisted unread count: %v %v", mb, err)
	}
}

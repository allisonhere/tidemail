package db

import (
	"testing"
	"time"
)

func TestMarkDraftPushedKeepsLaterEditsDirty(t *testing.T) {
	database, err := OpenPath(t.TempDir() + "/mail.db")
	if err != nil {
		t.Fatal(err)
	}
	defer database.Close()
	accountID, _ := database.AddAccount("a1", "A", "")
	mailboxID, err := database.UpsertMailbox(Mailbox{AccountID: accountID, Name: "Drafts"})
	if err != nil {
		t.Fatal(err)
	}
	uploaded := time.Unix(1_800_000_000, 0)
	id, err := database.SaveDraft(Draft{AccountConfigID: "a1", AccountName: "A", Subject: "s", Dirty: true, UpdatedAt: uploaded})
	if err != nil {
		t.Fatal(err)
	}

	// Edited again after the upload began: the newer text still has to go up.
	d, _ := database.GetDraft(id)
	d.Subject, d.UpdatedAt = "edited meanwhile", uploaded.Add(2*time.Second)
	if _, err := database.SaveDraft(d); err != nil {
		t.Fatal(err)
	}
	if err := database.MarkDraftPushed(id, mailboxID, 42, "<m@x>", uploaded); err != nil {
		t.Fatal(err)
	}
	if d, _ = database.GetDraft(id); !d.Dirty || d.RemoteUID != 42 || d.RemoteMessageID != "<m@x>" {
		t.Fatalf("a draft edited during the upload must stay dirty but still link to the new copy: %+v", d)
	}

	// Unchanged since the upload: clean.
	if err := database.MarkDraftPushed(id, mailboxID, 43, "<n@x>", uploaded.Add(2*time.Second)); err != nil {
		t.Fatal(err)
	}
	if d, _ = database.GetDraft(id); d.Dirty || d.RemoteUID != 43 {
		t.Fatalf("an unchanged draft must be clean after its upload: %+v", d)
	}
}

func TestDraftRemoteCopyCachedSeesDeletionElsewhere(t *testing.T) {
	database, err := OpenPath(t.TempDir() + "/mail.db")
	if err != nil {
		t.Fatal(err)
	}
	defer database.Close()
	accountID, _ := database.AddAccount("a1", "A", "")
	mailboxID, _ := database.UpsertMailbox(Mailbox{AccountID: accountID, Name: "Drafts"})
	if err := database.UpsertMessage(Message{MailboxID: mailboxID, UID: 7, Subject: "on the server"}); err != nil {
		t.Fatal(err)
	}
	if ok, err := database.DraftRemoteCopyCached(Draft{MailboxID: mailboxID, RemoteUID: 7}); err != nil || !ok {
		t.Fatalf("a draft whose server copy is cached must say so: ok=%v err=%v", ok, err)
	}
	if ok, err := database.DraftRemoteCopyCached(Draft{MailboxID: mailboxID, RemoteUID: 8}); err != nil || ok {
		t.Fatalf("a draft whose server copy vanished must say so: ok=%v err=%v", ok, err)
	}
}

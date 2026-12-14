package mailapp

import (
	"context"
	"slices"
	"testing"
	"time"

	"github.com/allisonhere/tidemail/internal/db"
	"github.com/emersion/go-imap/v2"
)

// MarkOriginalAnswered flags the replied-to message on the server and in the
// cache, keeping its other flags (#247).
func TestMarkOriginalAnsweredFlagsServerAndCache(t *testing.T) {
	f := newDraftSyncFixture(t)
	ctx := context.Background()
	raw := []byte("From: a@example.test\r\nTo: me@example.test\r\nSubject: hi\r\nMessage-ID: <orig@example.test>\r\n\r\nbody\r\n")
	uid, err := f.probe.AppendWithFlagsUID(ctx, "INBOX", raw, time.Now(), imap.FlagSeen)
	if err != nil {
		t.Fatal(err)
	}
	_, validity, err := f.probe.ServerState(ctx, "INBOX")
	if err != nil {
		t.Fatal(err)
	}
	inbox, err := f.database.UpsertMailbox(db.Mailbox{AccountID: f.drafts.AccountID, Name: "INBOX"})
	if err != nil {
		t.Fatal(err)
	}
	if err := f.database.SetMailboxUIDValidity(inbox, validity); err != nil {
		t.Fatal(err)
	}
	if err := f.database.UpsertMessage(db.Message{MailboxID: inbox, UID: uid, MessageID: "orig@example.test", Flags: []string{`\Seen`}}); err != nil {
		t.Fatal(err)
	}

	n, err := MarkOriginalAnswered(f.database, f.sessions, f.acfg, "<orig@example.test>")
	if err != nil || n != 1 {
		t.Fatalf("marked %d, err %v; want 1, nil", n, err)
	}
	state, _, err := f.probe.ServerState(ctx, "INBOX")
	if err != nil {
		t.Fatal(err)
	}
	if !slices.Contains(state[0].Flags, `\Answered`) || !slices.Contains(state[0].Flags, `\Seen`) {
		t.Fatalf("server flags = %q", state[0].Flags)
	}
	msgs, err := f.database.ListMessages(inbox)
	if err != nil {
		t.Fatal(err)
	}
	if !slices.Contains(msgs[0].Flags, `\Answered`) {
		t.Fatalf("cached flags = %q", msgs[0].Flags)
	}
}

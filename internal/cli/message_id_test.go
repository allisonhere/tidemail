package cli

import (
	"bytes"
	"strings"
	"testing"
	"time"

	"github.com/allisonhere/tidemail/internal/db"
)

func messageIDFixture(t *testing.T) {
	t.Helper()
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	t.Setenv("XDG_DATA_HOME", t.TempDir())
	database, err := db.Open()
	if err != nil {
		t.Fatal(err)
	}
	defer database.Close() //nolint:errcheck
	account, err := database.AddAccount("account-stable", "Personal", "")
	if err != nil {
		t.Fatal(err)
	}
	other, err := database.AddAccount("account-other", "Work", "")
	if err != nil {
		t.Fatal(err)
	}
	inbox, _ := database.UpsertMailbox(db.Mailbox{AccountID: account, Name: "INBOX"})
	otherInbox, _ := database.UpsertMailbox(db.Mailbox{AccountID: other, Name: "INBOX"})
	for _, m := range []db.Message{
		{MailboxID: inbox, UID: 1, MessageID: "<Root.1@Example.com>", Subject: "Plan", From: "a@example.com", BodyText: "first", Date: time.Unix(100, 0)},
		{MailboxID: inbox, UID: 2, MessageID: "<reply.2@example.com>", InReplyTo: "<Root.1@Example.com>", References: "<Root.1@Example.com>", Subject: "Re: Plan", From: "b@example.com", BodyText: "second", Date: time.Unix(200, 0)},
		{MailboxID: otherInbox, UID: 1, MessageID: "<Root.1@Example.com>", Subject: "Plan (work copy)", From: "a@example.com", BodyText: "work", Date: time.Unix(100, 0)},
	} {
		if err := database.UpsertMessage(m); err != nil {
			t.Fatal(err)
		}
	}
}

func TestMessagesReadByMessageIDAndReference(t *testing.T) {
	messageIDFixture(t)
	run := func(args ...string) (int, string) {
		var out, diag bytes.Buffer
		code := RunMailRead("messages", append(args, "--json"), &out, &diag)
		return code, out.String()
	}
	// Brackets and case do not matter, and the account decides which copy.
	for _, id := range []string{"Root.1@Example.com", "<root.1@example.com>"} {
		code, out := run("read", "--account", "account-stable", "--message-id", id)
		if code != 0 || !strings.Contains(out, `"subject":"Plan"`) || strings.Contains(out, "work copy") {
			t.Fatalf("--message-id %s: %d %s", id, code, out)
		}
	}
	if code, out := run("read", "--account", "account-other", "--message-id", "root.1@example.com"); code != 0 || !strings.Contains(out, "work copy") {
		t.Fatalf("other account: %d %s", code, out)
	}
	if code, out := run("read", "--account", "account-stable", "--message-id", "nope@example.com"); code != 1 || !strings.Contains(out, "not_found") {
		t.Fatalf("missing: %d %s", code, out)
	}
	if code, out := run("read", "--message-id", "root.1@example.com"); code != 2 || !strings.Contains(out, "--account") {
		t.Fatalf("without --account: %d %s", code, out)
	}
	if code, _ := run("read", "cache:1", "--message-id", "root.1@example.com", "--account", "account-stable"); code != 2 {
		t.Fatalf("both forms: %d", code)
	}
	if code, _ := run("read", "cache:1", "--account", "account-stable"); code != 2 {
		t.Fatalf("--account alone: %d", code)
	}
	// A tide:// reference is accepted in place of cache:ID, and only if valid.
	if code, out := run("read", "tide://mail/message/account-stable~Root.1@Example.com"); code != 0 || !strings.Contains(out, `"subject":"Plan"`) {
		t.Fatalf("reference: %d %s", code, out)
	}
	for _, bad := range []string{"tide://calendar/event/e1", "tide://mail/message/account-stable", "tide://mail/message/%00~x", "tide://mail/message/a~b/../c"} {
		if code, _ := run("read", bad); code != 2 {
			t.Errorf("%s: exit %d", bad, code)
		}
	}
	// Thread works the same way, and never leaks a body.
	code, out := run("thread", "--account", "account-stable", "--message-id", "reply.2@example.com")
	if code != 0 || !strings.Contains(out, `"total":2`) || strings.Contains(out, "second") {
		t.Fatalf("thread: %d %s", code, out)
	}
}

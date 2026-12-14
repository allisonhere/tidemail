package db

import (
	"reflect"
	"testing"
)

func TestMessageCopiesAndAddMessageFlag(t *testing.T) {
	d := newTestDB(t)
	acct, err := d.AddAccount("a", "A", "")
	if err != nil {
		t.Fatal(err)
	}
	other, err := d.AddAccount("b", "B", "")
	if err != nil {
		t.Fatal(err)
	}
	inbox, _ := d.UpsertMailbox(Mailbox{AccountID: acct, Name: "INBOX"})
	archive, _ := d.UpsertMailbox(Mailbox{AccountID: acct, Name: "Archive"})
	otherInbox, _ := d.UpsertMailbox(Mailbox{AccountID: other, Name: "INBOX"})
	for _, m := range []Message{
		{MailboxID: inbox, UID: 7, MessageID: "orig@example.com", Flags: []string{`\Seen`}},
		{MailboxID: archive, UID: 9, MessageID: "<orig@example.com>"},
		{MailboxID: otherInbox, UID: 3, MessageID: "orig@example.com"},
		{MailboxID: inbox, UID: 8, MessageID: "unrelated@example.com"},
	} {
		if err := d.UpsertMessage(m); err != nil {
			t.Fatal(err)
		}
	}

	copies, err := d.MessageCopies(acct, "<orig@example.com>")
	if err != nil {
		t.Fatal(err)
	}
	got := map[string]uint32{}
	for _, c := range copies {
		got[c.MailboxName] = c.UID
	}
	if want := map[string]uint32{"INBOX": 7, "Archive": 9}; !reflect.DeepEqual(got, want) {
		t.Fatalf("copies = %v, want %v (only this account, brackets ignored)", got, want)
	}
	if none, err := d.MessageCopies(acct, ""); err != nil || len(none) != 0 {
		t.Fatalf("empty Message-ID matched %v, %v", none, err)
	}

	for _, c := range copies {
		for i := 0; i < 2; i++ { // the second add must not duplicate the flag
			if err := d.AddMessageFlag(c.ID, `\Answered`); err != nil {
				t.Fatal(err)
			}
		}
	}
	msgs, err := d.ListMessages(inbox)
	if err != nil {
		t.Fatal(err)
	}
	for _, m := range msgs {
		switch m.UID {
		case 7:
			if !reflect.DeepEqual(m.Flags, []string{`\Seen`, `\Answered`}) {
				t.Fatalf("flags = %q, want Seen kept and Answered added once", m.Flags)
			}
		case 8:
			if len(m.Flags) != 0 {
				t.Fatalf("unrelated message got flags %q", m.Flags)
			}
		}
	}
}

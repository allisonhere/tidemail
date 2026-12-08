package db

import (
	"database/sql"
	"errors"
	"testing"
	"time"
)

func TestAttachmentIsCalendar(t *testing.T) {
	for _, tc := range []struct {
		a    Attachment
		want bool
	}{
		{Attachment{ContentType: "text/calendar"}, true},
		{Attachment{ContentType: "Text/Calendar; method=REQUEST; charset=utf-8"}, true},
		{Attachment{ContentType: "application/ics"}, true},
		{Attachment{ContentType: "application/octet-stream", Filename: "Invite.ICS"}, true},
		{Attachment{ContentType: "application/pdf", Filename: "report.pdf"}, false},
		{Attachment{ContentType: "text/plain", Filename: "ics.txt"}, false},
		{Attachment{ContentType: "text/calendarish"}, false},
		{Attachment{}, false},
	} {
		if got := tc.a.IsCalendar(); got != tc.want {
			t.Errorf("%+v: %v", tc.a, got)
		}
	}
}

func ecoFixture(t *testing.T) (d *DB, inbox, trash, other int64) {
	t.Helper()
	d = newTestDB(t)
	a, err := d.AddAccount("acct1", "Personal", "")
	if err != nil {
		t.Fatal(err)
	}
	b, err := d.AddAccount("acct2", "Work", "")
	if err != nil {
		t.Fatal(err)
	}
	if inbox, err = d.UpsertMailbox(Mailbox{AccountID: a, Name: "INBOX"}); err != nil {
		t.Fatal(err)
	}
	if trash, err = d.UpsertMailbox(Mailbox{AccountID: a, Name: "Trash", Flags: []string{`\Trash`}}); err != nil {
		t.Fatal(err)
	}
	if other, err = d.UpsertMailbox(Mailbox{AccountID: b, Name: "INBOX"}); err != nil {
		t.Fatal(err)
	}
	return d, inbox, trash, other
}

func TestMessageByMessageIDMatchesLikeMessageKey(t *testing.T) {
	d, inbox, trash, other := ecoFixture(t)
	put := func(box int64, uid uint32, id, subject string) {
		t.Helper()
		if err := d.UpsertMessage(Message{MailboxID: box, UID: uid, MessageID: id, Subject: subject, Date: time.Unix(100, 0)}); err != nil {
			t.Fatal(err)
		}
	}
	put(trash, 1, "<Dup@Example.com>", "trash copy") // lower row ID, but in Trash
	put(inbox, 2, "<dup@example.com>", "inbox copy")
	put(other, 3, "<dup@example.com>", "other account")
	put(inbox, 4, "  <spaced@example.com> ", "spaced")
	put(inbox, 5, "", "no id")

	for _, id := range []string{"dup@example.com", "<DUP@EXAMPLE.COM>", " dup@example.com "} {
		m, err := d.MessageByMessageID("acct1", id)
		if err != nil || m.Subject != "inbox copy" || m.AccountConfigID != "acct1" || m.MailboxRawName != "INBOX" {
			t.Fatalf("%q: %+v %v (a copy outside Trash must win, in the right account)", id, m, err)
		}
	}
	if m, err := d.MessageByMessageID("acct2", "dup@example.com"); err != nil || m.Subject != "other account" {
		t.Fatalf("other account: %+v %v", m, err)
	}
	if m, err := d.MessageByMessageID("acct1", "spaced@example.com"); err != nil || m.Subject != "spaced" {
		t.Fatalf("whitespace: %+v %v", m, err)
	}
	// Only a Trash copy: still found.
	put(trash, 6, "<only-trash@example.com>", "only trash")
	if m, err := d.MessageByMessageID("acct1", "only-trash@example.com"); err != nil || m.Subject != "only trash" {
		t.Fatalf("trash only: %+v %v", m, err)
	}
	for _, bad := range []struct{ acct, id string }{{"acct1", ""}, {"acct1", "   "}, {"acct1", "<>"}, {"acct1", "has space@x"}, {"acct3", "dup@example.com"}, {"acct1", "missing@x"}, {"", "dup@example.com"}} {
		if _, err := d.MessageByMessageID(bad.acct, bad.id); !errors.Is(err, sql.ErrNoRows) {
			t.Errorf("%+v: %v", bad, err)
		}
	}
	// SQL metacharacters are data.
	if _, err := d.MessageByMessageID("acct1", "x' OR '1'='1"); !errors.Is(err, sql.ErrNoRows) {
		t.Errorf("injection: %v", err)
	}
}

func TestCalendarMessagesAreDedupedPagedAndScoped(t *testing.T) {
	d, inbox, trash, other := ecoFixture(t)
	ics := []Attachment{{Filename: "invite.ics", ContentType: "text/calendar", Data: []byte("BEGIN:VCALENDAR")}}
	pdf := []Attachment{{Filename: "a.pdf", ContentType: "application/pdf", Data: []byte("x")}}
	put := func(box int64, uid uint32, id string, at int64, atts []Attachment) {
		t.Helper()
		if err := d.UpsertMessage(Message{MailboxID: box, UID: uid, MessageID: id, Subject: id, Date: time.Unix(at, 0), HasAttachment: len(atts) > 0, AttachmentData: atts}); err != nil {
			t.Fatal(err)
		}
	}
	put(inbox, 1, "<a@x>", 300, ics)
	put(inbox, 2, "<b@x>", 200, ics)
	put(inbox, 3, "<c@x>", 100, ics)
	put(inbox, 4, "<pdf@x>", 400, pdf)
	put(trash, 5, "<trashed@x>", 500, ics)
	put(other, 6, "<a@x>", 300, ics) // same Message-ID, other account: a different message
	put(inbox, 7, "<a@x>", 300, ics) // second copy in the same account: one row

	page, more, err := d.CalendarMessages(time.Time{}, 3, 0)
	if err != nil || !more || len(page) != 3 {
		t.Fatalf("page 1: %d more=%v %v", len(page), more, err)
	}
	for _, m := range page {
		if m.AccountConfigID == "" || m.Subject == "<trashed@x>" || m.Subject == "<pdf@x>" {
			t.Fatalf("unexpected row %+v", m)
		}
	}
	rest, more, err := d.CalendarMessages(time.Time{}, 3, 3)
	if err != nil || more || len(rest) != 1 {
		t.Fatalf("page 2: %d more=%v %v", len(rest), more, err)
	}
	seen := map[string]int{}
	for _, m := range append(page, rest...) {
		seen[m.AccountConfigID+m.MessageID]++
	}
	if len(seen) != 4 {
		t.Fatalf("expected a, b, c in acct1 and a in acct2: %v", seen)
	}
	for k, n := range seen {
		if n != 1 {
			t.Errorf("%s listed %d times", k, n)
		}
	}
	recent, _, err := d.CalendarMessages(time.Unix(250, 0), 10, 0)
	if err != nil || len(recent) != 2 {
		t.Fatalf("since: %d %v", len(recent), err)
	}
}

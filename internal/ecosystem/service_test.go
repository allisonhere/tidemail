package ecosystem

import (
	"context"
	"strings"
	"testing"
	"time"

	"github.com/allisonhere/tidewire"
	"github.com/allisonhere/tidewire/svc"

	"github.com/allisonhere/tidemail/internal/db"
)

var bg = context.Background()

func TestRefsRoundTripAndHostileRefsAreRejected(t *testing.T) {
	for _, id := range []string{"abc@example.com", "<a/b?c#d%e@x.example>", "x@y~z", "über@exämple.org"} {
		ref, ok := MessageRef(testAccount, id)
		if !ok {
			t.Fatalf("no ref for %q", id)
		}
		if strings.Contains(ref, "cache:") {
			t.Fatalf("a cache row ID leaked into %q", ref)
		}
		acct, got, err := ParseMessageRef(ref, false)
		want := strings.TrimSuffix(strings.TrimPrefix(id, "<"), ">")
		if err != nil || acct != testAccount || got != want {
			t.Fatalf("round trip of %q: %q %q %v", id, acct, got, err)
		}
	}
	if _, ok := MessageRef(testAccount, "  "); ok {
		t.Fatal("an empty Message-ID has no reference")
	}
	if _, ok := MessageRef("bad account", "x@y"); ok {
		t.Fatal("an invalid account ID has no reference")
	}
	for _, bad := range []string{
		"", "cache:12", "tide://calendar/event/e1", "tide://mail/message/acct1", "tide://mail/message/acct1~", "tide://mail/message/%00~x",
		"tide://mail/message/a~b\nc", "tide://mail/draft/3", "http://example.com", "tide://mail/message/acct1~x@y?evil=1",
		"tide://mail/message/acct1~x@y/../..", "javascript:alert(1)", strings.Repeat("a", 5000),
	} {
		if _, _, err := ParseMessageRef(bad, false); err == nil {
			t.Errorf("ParseMessageRef(%q) accepted a hostile reference", bad)
		}
	}
	thread, _ := ThreadRef(testAccount, "root@x")
	if _, _, err := ParseMessageRef(thread, false); err == nil {
		t.Error("a thread reference must not parse as a message")
	}
	if _, _, err := ParseMessageRef(thread, true); err != nil {
		t.Errorf("a thread reference parses when threads are allowed: %v", err)
	}
	if n, err := ParseDraftRef(DraftRef(42)); err != nil || n != 42 {
		t.Errorf("draft ref: %d %v", n, err)
	}
	for _, bad := range []string{"tide://mail/draft/0", "tide://mail/draft/-1", "tide://mail/draft/x", "tide://mail/message/a~b"} {
		if _, err := ParseDraftRef(bad); err == nil {
			t.Errorf("ParseDraftRef(%q) accepted", bad)
		}
	}
}

func TestSearchGetAndBodyScope(t *testing.T) {
	f := newFixture(t, map[string][]string{
		"reader": {tidewire.ScopeMailMeta, tidewire.ScopeMailSearch},
		"full":   allScopes,
	})
	big := strings.Repeat("0123456789", 20_000) // 200 KB
	ref := f.add(db.Message{MessageID: "<inv-1@example.com>", Subject: "Invoice \x1b[31mred\x07", From: "Ada <ada@example.com>", To: "me@example.com", BodyText: "hello\x1b]0;title\x07 world\n" + big})
	f.add(db.Message{MessageID: "<other@example.com>", Subject: "Lunch", From: "bob@example.com", BodyText: "sandwich"})

	reader := f.client("reader")
	res, err := svc.Do[svc.MailSearchResult](bg, reader, svc.MMailSearch, svc.MailSearchParams{Query: "invoice"})
	if err != nil || len(res.Items) != 1 {
		t.Fatalf("search: %+v %v", res, err)
	}
	it := res.Items[0]
	if it.Ref != ref || it.Account != testAccount || it.From.Email != "ada@example.com" || it.From.Name != "Ada" || !it.Unread {
		t.Fatalf("item = %+v", it)
	}
	if strings.ContainsAny(it.Subject, "\x1b\x07") {
		t.Fatalf("control characters reached the wire: %q", it.Subject)
	}
	if it.Snippet != "" {
		t.Fatalf("a snippet needs mail.body: %q", it.Snippet)
	}

	// Body: refused without the scope, present and capped with it.
	if _, err := svc.Do[svc.MailMessage](bg, reader, svc.MMailMessageGet, svc.MailGetParams{Ref: ref, Body: true}); !tidewire.IsCode(err, tidewire.CodeForbidden) {
		t.Fatalf("body without mail.body: %v", err)
	}
	msg, err := svc.Do[svc.MailMessage](bg, reader, svc.MMailMessageGet, svc.MailGetParams{Ref: ref})
	if err != nil || msg.Body != "" || msg.MessageID != "inv-1@example.com" || len(msg.To) != 1 {
		t.Fatalf("headers only: %+v %v", msg, err)
	}
	full := f.client("full")
	msg, err = svc.Do[svc.MailMessage](bg, full, svc.MMailMessageGet, svc.MailGetParams{Ref: ref, Body: true})
	if err != nil {
		t.Fatal(err)
	}
	if len(msg.Body) > MaxBodyBytes || len(msg.Body) < MaxBodyBytes-4 || strings.ContainsAny(msg.Body, "\x1b\x07") || !strings.HasPrefix(msg.Body, "hello") {
		t.Fatalf("body len=%d prefix=%q", len(msg.Body), msg.Body[:20])
	}
	res, _ = svc.Do[svc.MailSearchResult](bg, full, svc.MMailSearch, svc.MailSearchParams{Query: "invoice"})
	if len(res.Items) != 1 || res.Items[0].Snippet == "" || len(res.Items[0].Snippet) > 200 {
		t.Fatalf("snippet with mail.body: %+v", res.Items)
	}
	if _, err := svc.Do[svc.MailMessage](bg, full, svc.MMailMessageGet, svc.MailGetParams{Ref: "tide://mail/message/" + testAccount + "~nope@x"}); !tidewire.IsCode(err, tidewire.CodeNotFound) {
		t.Fatalf("missing message: %v", err)
	}
	if _, err := svc.Do[svc.MailMessage](bg, full, svc.MMailMessageGet, svc.MailGetParams{Ref: "cache:1"}); !tidewire.IsCode(err, tidewire.CodeInvalid) {
		t.Fatalf("cache ID must be rejected: %v", err)
	}
}

func TestScopeDenialAndRevocation(t *testing.T) {
	grants := map[string][]string{"peer": {tidewire.ScopeMailMeta}}
	f := newFixture(t, grants)
	ref := f.add(db.Message{MessageID: "<a@x>", Subject: "S", From: "a@x.org"})
	c := f.client("peer")
	if _, err := svc.Do[svc.MailSearchResult](bg, c, svc.MMailSearch, svc.MailSearchParams{}); !tidewire.IsCode(err, tidewire.CodeForbidden) {
		t.Fatalf("search without mail.search: %v", err)
	}
	if _, err := svc.Do[svc.DraftResult](bg, c, svc.MMailDraftCreate, svc.DraftParams{Subject: "x", IdempotencyKey: "k"}); !tidewire.IsCode(err, tidewire.CodeForbidden) {
		t.Fatalf("draft without mail.draft: %v", err)
	}
	if _, err := svc.Do[svc.AttachmentData](bg, c, svc.MMailAttachment, svc.AttachmentParams{Ref: ref, Part: "1"}); !tidewire.IsCode(err, tidewire.CodeForbidden) {
		t.Fatalf("attachment without mail.attachments: %v", err)
	}
	if _, err := svc.Do[svc.SearchResult](bg, c, svc.MSearch, svc.SearchParams{}); !tidewire.IsCode(err, tidewire.CodeForbidden) {
		t.Fatalf("search.query without search.query: %v", err)
	}
	// A peer holding no scopes at all sees nothing.
	none := f.client("stranger")
	if _, err := svc.Do[svc.MailMessage](bg, none, svc.MMailMessageGet, svc.MailGetParams{Ref: ref}); !tidewire.IsCode(err, tidewire.CodeForbidden) {
		t.Fatalf("stranger: %v", err)
	}
	// Revoking mail.body is honored on the next call even for an open session.
	grants["peer"] = []string{tidewire.ScopeMailMeta, tidewire.ScopeMailBody}
	if _, err := svc.Do[svc.MailMessage](bg, c, svc.MMailMessageGet, svc.MailGetParams{Ref: ref, Body: true}); err != nil {
		t.Fatalf("granted body: %v", err)
	}
	grants["peer"] = []string{tidewire.ScopeMailMeta}
	if _, err := svc.Do[svc.MailMessage](bg, c, svc.MMailMessageGet, svc.MailGetParams{Ref: ref, Body: true}); !tidewire.IsCode(err, tidewire.CodeForbidden) {
		t.Fatalf("revoked body: %v", err)
	}
}

func TestSearchFiltersPagingAndMessagesWithoutIDs(t *testing.T) {
	f := newFixture(t, map[string][]string{"p": allScopes})
	for i := range 7 {
		f.add(db.Message{MessageID: "<m" + itoa(int64(i)) + "@x>", Subject: "Report " + itoa(int64(i)), From: "boss@corp.example", BodyText: "numbers", HasAttachment: i%2 == 0})
	}
	f.add(db.Message{MessageID: "", Subject: "Report without id", From: "boss@corp.example"})
	f.add(db.Message{MessageID: "<n@x>", Subject: "Report spam", From: "spam@elsewhere.example", BodyText: "unsubscribe"})
	f.add(db.Message{MessageID: "<t@x>", Subject: "Report in trash", From: "boss@corp.example", MailboxID: f.trash})
	c := f.client("p")

	var seen []string
	cursor := ""
	for range 10 {
		res, err := svc.Do[svc.MailSearchResult](bg, c, svc.MMailSearch, svc.MailSearchParams{Query: "report from:corp.example", Page: svc.Page{Limit: 3, Cursor: cursor}})
		if err != nil {
			t.Fatal(err)
		}
		for _, it := range res.Items {
			seen = append(seen, it.Subject)
		}
		if res.Next == "" {
			break
		}
		cursor = res.Next
	}
	if len(seen) != 7 {
		t.Fatalf("paged results = %v (the message without a Message-ID and the one in Trash must not appear)", seen)
	}
	res, _ := svc.Do[svc.MailSearchResult](bg, c, svc.MMailSearch, svc.MailSearchParams{Query: `report -unsubscribe has:attachment`, Page: svc.Page{Limit: 50}})
	if len(res.Items) != 4 {
		t.Fatalf("exclusion plus attachment filter: %d items", len(res.Items))
	}
	if _, err := svc.Do[svc.MailSearchResult](bg, c, svc.MMailSearch, svc.MailSearchParams{Page: svc.Page{Cursor: "'; DROP TABLE messages;--"}}); !tidewire.IsCode(err, tidewire.CodeInvalid) {
		t.Fatalf("hostile cursor: %v", err)
	}
	// Operators typed as plain words stay words.
	if _, err := svc.Do[svc.MailSearchResult](bg, c, svc.MMailSearch, svc.MailSearchParams{Query: `"from:" #x* "` + strings.Repeat("a", 600)}); err != nil {
		t.Fatalf("odd query: %v", err)
	}

	// search.query: mail only, honors type filters.
	sr, err := svc.Do[svc.SearchResult](bg, c, svc.MSearch, svc.SearchParams{Query: svc.ParseQuery("report type:message"), Page: svc.Page{Limit: 5}})
	if err != nil || len(sr.Items) != 5 || sr.Items[0].App != "tidemail" || sr.Items[0].Type != "message" || sr.Items[0].Rank <= sr.Items[4].Rank {
		t.Fatalf("search.query: %+v %v", sr, err)
	}
	sr, _ = svc.Do[svc.SearchResult](bg, c, svc.MSearch, svc.SearchParams{Query: svc.ParseQuery("report type:event")})
	if len(sr.Items) != 0 {
		t.Fatalf("type:event must not return mail: %+v", sr.Items)
	}
}

func TestThreadOldestFirstAndDeduplicated(t *testing.T) {
	f := newFixture(t, map[string][]string{"p": allScopes})
	t0 := time.Unix(1_700_000_000, 0)
	root := f.add(db.Message{MessageID: "<root@x>", Subject: "Plan", From: "a@x.org", Date: t0})
	f.add(db.Message{MessageID: "<r1@x>", Subject: "Re: Plan", From: "b@x.org", InReplyTo: "<root@x>", References: "<root@x>", Date: t0.Add(time.Hour)})
	last := f.add(db.Message{MessageID: "<r2@x>", Subject: "Re: Plan", From: "a@x.org", InReplyTo: "<r1@x>", References: "<root@x> <r1@x>", Date: t0.Add(2 * time.Hour)})
	f.add(db.Message{MessageID: "<r2@x>", Subject: "Re: Plan", From: "a@x.org", InReplyTo: "<r1@x>", References: "<root@x> <r1@x>", Date: t0.Add(2 * time.Hour), MailboxID: f.trash}) // a copy
	f.add(db.Message{MessageID: "<unrelated@x>", Subject: "Other", From: "z@x.org"})
	c := f.client("p")
	for _, ask := range []string{last, root} {
		res, err := svc.Do[svc.ThreadResult](bg, c, svc.MMailThreadGet, refParams{Ref: ask})
		if err != nil || len(res.Items) != 3 {
			t.Fatalf("thread via %s: %+v %v", ask, res, err)
		}
		if res.Items[0].Ref != root || res.Items[2].Ref != last || res.Items[0].Thread == "" || res.Items[0].Thread != res.Items[2].Thread {
			t.Fatalf("order or thread ref wrong: %+v", res.Items)
		}
		// The thread reference resolves back to the same conversation.
		again, err := svc.Do[svc.ThreadResult](bg, c, svc.MMailThreadGet, refParams{Ref: res.Items[0].Thread})
		if err != nil || len(again.Items) != 3 {
			t.Fatalf("thread ref: %+v %v", again, err)
		}
	}
}

func TestAttachmentsAreCalendarOnlyByDefault(t *testing.T) {
	f := newFixture(t, map[string][]string{"p": allScopes})
	pdf := []byte("%PDF-1.4 secret")
	ref := f.add(db.Message{MessageID: "<att@x>", Subject: "Meeting", From: "a@x.org", HasAttachment: true, AttachmentData: []db.Attachment{
		{Filename: "report.pdf", ContentType: "application/pdf", Data: pdf},
		{Filename: "invite.ics", ContentType: "text/calendar; method=REQUEST", Data: ics("REQUEST")},
		{Filename: "renamed.ics", ContentType: "application/octet-stream", Data: ics("REQUEST")},
		{Filename: "huge.ics", ContentType: "text/calendar", Data: make([]byte, MaxAttachmentBytes+1)},
		{Filename: "evil\x1b[0m.ics", ContentType: "text/calendar", Data: ics("CANCEL")},
	}})
	c := f.client("p")
	msg, err := svc.Do[svc.MailMessage](bg, c, svc.MMailMessageGet, svc.MailGetParams{Ref: ref})
	if err != nil || len(msg.Attachments) != 5 || msg.Attachments[1].Part != "2" || msg.Attachments[1].Type != "text/calendar" {
		t.Fatalf("attachment list: %+v %v", msg.Attachments, err)
	}
	if strings.Contains(msg.Attachments[4].Name, "\x1b") {
		t.Fatalf("attachment name not cleaned: %q", msg.Attachments[4].Name)
	}
	if _, err := svc.Do[svc.AttachmentData](bg, c, svc.MMailAttachment, svc.AttachmentParams{Ref: ref, Part: "1"}); !tidewire.IsCode(err, tidewire.CodeForbidden) {
		t.Fatalf("a PDF must be refused by default: %v", err)
	}
	for _, part := range []string{"2", "3"} {
		got, err := svc.Do[svc.AttachmentData](bg, c, svc.MMailAttachment, svc.AttachmentParams{Ref: ref, Part: part})
		if err != nil || !strings.Contains(string(got.Data), "BEGIN:VCALENDAR") || int(got.Size) != len(got.Data) {
			t.Fatalf("calendar part %s: %v", part, err)
		}
	}
	if _, err := svc.Do[svc.AttachmentData](bg, c, svc.MMailAttachment, svc.AttachmentParams{Ref: ref, Part: "4"}); !tidewire.IsCode(err, tidewire.CodeTooLarge) {
		t.Fatalf("oversized part: %v", err)
	}
	if _, err := svc.Do[svc.AttachmentData](bg, c, svc.MMailAttachment, svc.AttachmentParams{Ref: ref, Part: "2", MaxBytes: 10}); !tidewire.IsCode(err, tidewire.CodeTooLarge) {
		t.Fatalf("a lower max_bytes is honored: %v", err)
	}
	for _, part := range []string{"0", "6", "-1", "x", ""} {
		if _, err := svc.Do[svc.AttachmentData](bg, c, svc.MMailAttachment, svc.AttachmentParams{Ref: ref, Part: part}); err == nil {
			t.Errorf("part %q accepted", part)
		}
	}

	all := newFixture(t, map[string][]string{"p": allScopes}, func(o *Options) { o.Attachments = AttachAll })
	ref2 := all.add(db.Message{MessageID: "<att@x>", Subject: "Meeting", From: "a@x.org", HasAttachment: true, AttachmentData: []db.Attachment{{Filename: "report.pdf", ContentType: "application/pdf", Data: pdf}}})
	got, err := svc.Do[svc.AttachmentData](bg, all.client("p"), svc.MMailAttachment, svc.AttachmentParams{Ref: ref2, Part: "1"})
	if err != nil || string(got.Data) != string(pdf) {
		t.Fatalf("policy all: %v", err)
	}
}

func TestDraftCreateIsIdempotentAndNeverSends(t *testing.T) {
	f := newFixture(t, map[string][]string{"tidecal": allScopes, "other": allScopes})
	orig := f.add(db.Message{MessageID: "<orig@x>", Subject: "Invite", From: "org@x.org", References: "<before@x>"})
	c := f.client("tidecal")
	p := svc.DraftParams{To: []svc.Person{{Name: "Org\r\nBcc: evil@x.org", Email: "org@x.org"}}, Subject: "Accepted: Standup\r\nBcc: evil@x.org", Body: "I will be there.\x1b[2J",
		InReplyTo: orig, Refs: []string{"tide://calendar/event/e1"}, IdempotencyKey: "inv-1-accept",
		Attach: []svc.DraftAttach{{Name: "../../etc/passwd.ics", Type: "text/calendar", Data: ics("REPLY")}}}
	first, err := svc.Do[svc.DraftResult](bg, c, svc.MMailDraftCreate, p)
	if err != nil || !first.Created || !strings.HasPrefix(first.Ref, "tide://mail/draft/") {
		t.Fatalf("create: %+v %v", first, err)
	}
	second, err := svc.Do[svc.DraftResult](bg, c, svc.MMailDraftCreate, p)
	if err != nil || second.Created || second.Ref != first.Ref {
		t.Fatalf("duplicate delivery must return the same draft: %+v %v", second, err)
	}
	id, _ := ParseDraftRef(first.Ref)
	drafts, err := f.db.ListDrafts(testAccount, "Personal", "me@example.com")
	if err != nil || len(drafts) != 1 {
		t.Fatalf("drafts = %d %v", len(drafts), err)
	}
	d, err := f.db.GetDraft(id)
	if err != nil {
		t.Fatal(err)
	}
	if strings.ContainsAny(d.Subject+d.To+d.BodyText, "\r\x1b") || strings.Contains(d.Subject, "\n") || strings.Contains(d.To, "\n") {
		t.Fatalf("header injection or control characters survived: %q %q %q", d.Subject, d.To, d.BodyText)
	}
	if d.InReplyTo != "<orig@x>" || !strings.Contains(d.References, "<before@x>") || !strings.Contains(d.References, "<orig@x>") {
		t.Fatalf("reply headers: %q %q", d.InReplyTo, d.References)
	}
	if !strings.Contains(d.BodyText, "Related: tide://calendar/event/e1") {
		t.Fatalf("related reference missing: %q", d.BodyText)
	}
	atts, _ := f.db.ListDraftAttachments(id)
	if len(atts) != 1 || strings.Contains(atts[0].Filename, "/") || strings.Contains(atts[0].Filename, "..") {
		t.Fatalf("attachment name not made safe: %+v", atts)
	}
	if !d.Dirty {
		t.Fatal("the draft must be marked for upload like any local draft")
	}
	// The same key from another application is a different request.
	other, err := svc.Do[svc.DraftResult](bg, f.client("other"), svc.MMailDraftCreate, p)
	if err != nil || !other.Created || other.Ref == first.Ref {
		t.Fatalf("key scoped per application: %+v %v", other, err)
	}
	// A retry after the user deleted the draft must not bring it back.
	if err := f.db.DeleteDraft(id); err != nil {
		t.Fatal(err)
	}
	third, err := svc.Do[svc.DraftResult](bg, c, svc.MMailDraftCreate, p)
	if err != nil || third.Created || third.Ref != first.Ref {
		t.Fatalf("retry after delete: %+v %v", third, err)
	}
	// Nothing was queued for delivery.
	if items, err := f.db.ListOutbox(); err != nil || len(items) != 0 {
		t.Fatalf("outbox = %d %v: the ecosystem must never send", len(items), err)
	}
}

func TestDraftCreateRejectsBadInput(t *testing.T) {
	f := newFixture(t, map[string][]string{"p": allScopes})
	c := f.client("p")
	cases := map[string]svc.DraftParams{
		"no key":            {Subject: "x"},
		"key with control":  {Subject: "x", IdempotencyKey: "a\nb"},
		"long key":          {Subject: "x", IdempotencyKey: strings.Repeat("k", 129)},
		"bad recipient":     {Subject: "x", To: []svc.Person{{Email: "not an address"}}, IdempotencyKey: "k1"},
		"recipient newline": {Subject: "x", To: []svc.Person{{Email: "a@b.c\nBcc: d@e.f"}}, IdempotencyKey: "k2"},
		"bad related":       {Subject: "x", Refs: []string{"javascript:alert(1)"}, IdempotencyKey: "k3"},
		"unknown account":   {Subject: "x", Account: "nope", IdempotencyKey: "k4"},
		"big attachment":    {Subject: "x", Attach: []svc.DraftAttach{{Name: "a", Type: "x/y", Data: make([]byte, maxDraftAttachLen+1)}}, IdempotencyKey: "k5"},
		"missing reply to":  {Subject: "x", InReplyTo: "tide://mail/message/" + testAccount + "~gone@x", IdempotencyKey: "k6"},
	}
	for name, p := range cases {
		if _, err := svc.Do[svc.DraftResult](bg, c, svc.MMailDraftCreate, p); err == nil {
			t.Errorf("%s: accepted", name)
		}
	}
	if drafts, _ := f.db.ListDrafts(testAccount, "Personal", "me@example.com"); len(drafts) != 0 {
		t.Fatalf("a rejected request left %d draft(s)", len(drafts))
	}
}

func TestOpenNeedsARunningInterface(t *testing.T) {
	f := newFixture(t, map[string][]string{"p": allScopes})
	ref := f.add(db.Message{MessageID: "<o@x>", Subject: "S", From: "a@x.org"})
	c := f.client("p")
	r, err := svc.Do[svc.OpenResult](bg, c, svc.MMailOpen, svc.OpenParams{Ref: ref})
	if err != nil || r.Opened {
		t.Fatalf("headless: %+v %v", r, err)
	}
	var got []tidewire.Ref
	f.svc.SetOpener(func(r tidewire.Ref) bool { got = append(got, r); return true })
	r, err = svc.Do[svc.OpenResult](bg, c, svc.MMailOpen, svc.OpenParams{Ref: ref})
	if err != nil || !r.Opened || len(got) != 1 || got[0].String() != ref {
		t.Fatalf("with a UI: %+v %v %v", r, err, got)
	}
	for _, bad := range []string{"tide://calendar/event/e1", "tide://contacts/contact/c1", "tide://mail/account/a1", "file:///etc/passwd", "tide://mail/message/%zz"} {
		if _, err := svc.Do[svc.OpenResult](bg, c, svc.MMailOpen, svc.OpenParams{Ref: bad}); !tidewire.IsCode(err, tidewire.CodeInvalid) {
			t.Errorf("open %q: %v", bad, err)
		}
	}
	if len(got) != 1 {
		t.Fatalf("a rejected reference reached the interface: %v", got)
	}
}

func TestInvitationsListSkipsAnsweredAndReadsMethod(t *testing.T) {
	f := newFixture(t, map[string][]string{"p": allScopes})
	a := f.add(db.Message{MessageID: "<i1@x>", Subject: "Standup", From: "org@x.org", HasAttachment: true, AttachmentData: []db.Attachment{{Filename: "x.png", ContentType: "image/png", Data: []byte{1}}, {Filename: "invite.ics", ContentType: "text/calendar", Data: ics("REQUEST")}}})
	b := f.add(db.Message{MessageID: "<i2@x>", Subject: "Cancelled", From: "org@x.org", HasAttachment: true, AttachmentData: []db.Attachment{{Filename: "invite.ics", ContentType: "text/calendar", Data: ics("CANCEL")}}})
	f.add(db.Message{MessageID: "<plain@x>", Subject: "No invite", From: "org@x.org", HasAttachment: true, AttachmentData: []db.Attachment{{Filename: "x.pdf", ContentType: "application/pdf", Data: []byte{1}}}})
	f.add(db.Message{MessageID: "<in-trash@x>", Subject: "Trashed", From: "org@x.org", MailboxID: f.trash, HasAttachment: true, AttachmentData: []db.Attachment{{Filename: "invite.ics", ContentType: "text/calendar", Data: ics("REQUEST")}}})
	c := f.client("p")
	res, err := svc.Do[svc.MailInvitationsResult](bg, c, svc.MMailInvitations, svc.MailInvitationsParams{})
	if err != nil || len(res.Items) != 2 {
		t.Fatalf("list: %+v %v", res, err)
	}
	byRef := map[string]svc.MailInvitation{}
	for _, it := range res.Items {
		byRef[it.Ref] = it
	}
	if byRef[a].Part != "2" || byRef[a].Method != "REQUEST" || byRef[b].Part != "1" || byRef[b].Method != "CANCEL" {
		t.Fatalf("parts or methods wrong: %+v", res.Items)
	}
	if err := MarkAnswered(f.db, a, "2", Accept, time.Now()); err != nil {
		t.Fatal(err)
	}
	res, _ = svc.Do[svc.MailInvitationsResult](bg, c, svc.MMailInvitations, svc.MailInvitationsParams{})
	if len(res.Items) != 1 || res.Items[0].Ref != b {
		t.Fatalf("an answered invitation must not be listed: %+v", res.Items)
	}
	if r, at, ok := Answered(f.db, a, "2"); !ok || r != Accept || at.IsZero() {
		t.Fatalf("answered record: %q %v %v", r, at, ok)
	}
	if _, _, ok := Answered(f.db, a, "1"); ok {
		t.Fatal("answers are per part")
	}
}

func TestICSMethodIgnoresHostileInput(t *testing.T) {
	for in, want := range map[string]string{
		"BEGIN:VCALENDAR\r\nMETHOD:REQUEST\r\nEND:VCALENDAR":                       "REQUEST",
		"begin:vcalendar\nmethod:cancel\nend:vcalendar":                            "CANCEL",
		"BEGIN:VCALENDAR\nBEGIN:VEVENT\nMETHOD:REQUEST\nEND:VEVENT\nEND:VCALENDAR": "", // not a calendar-level property
		"BEGIN:VCALENDAR\nMETHOD:\x1b[31mREQUEST\nEND:VCALENDAR":                   "",
		"BEGIN:VCALENDAR\nMETHOD:EVIL\nEND:VCALENDAR":                              "",
		"": "", "\x00\x01\x02": "",
	} {
		if got := ICSMethod([]byte(in)); got != want {
			t.Errorf("ICSMethod(%q) = %q, want %q", in, got, want)
		}
	}
}

func TestCommandsListAndInvoke(t *testing.T) {
	f := newFixture(t, map[string][]string{"p": allScopes})
	ref := f.add(db.Message{MessageID: "<c@x>", Subject: "Contract", From: "a@x.org"})
	c := f.client("p")
	list, err := svc.Do[svc.CommandsResult](bg, c, svc.MCommandsList, nil)
	if err != nil || len(list.Commands) != 3 {
		t.Fatalf("list: %+v %v", list, err)
	}
	for _, cmd := range list.Commands {
		if cmd.App != App || !strings.HasPrefix(cmd.ID, "tidemail.") || cmd.Effect == "external" {
			t.Fatalf("command %+v", cmd)
		}
	}
	res, err := svc.Do[svc.InvokeResult](bg, c, svc.MCommandsInvoke, svc.InvokeParams{ID: CmdSearch, Args: map[string]string{"query": "contract"}})
	if err != nil || res.Open != ref {
		t.Fatalf("search command: %+v %v", res, err)
	}
	if _, err := svc.Do[svc.InvokeResult](bg, c, svc.MCommandsInvoke, svc.InvokeParams{ID: CmdSearch}); !tidewire.IsCode(err, tidewire.CodeInvalid) {
		t.Fatalf("missing argument: %v", err)
	}
	if _, err := svc.Do[svc.InvokeResult](bg, c, svc.MCommandsInvoke, svc.InvokeParams{ID: "tidemail.format-disk"}); !tidewire.IsCode(err, tidewire.CodeNotFound) {
		t.Fatalf("unknown command: %v", err)
	}
	if _, err := svc.Do[svc.InvokeResult](bg, c, svc.MCommandsInvoke, svc.InvokeParams{ID: CmdOpen, Args: map[string]string{"ref": ref}}); !tidewire.IsCode(err, tidewire.CodeUnavailable) {
		t.Fatalf("open without a UI: %v", err)
	}
}

func TestCapabilitiesMatchTheCatalogAndOmitWhatIsNotServed(t *testing.T) {
	f := newFixture(t, map[string][]string{"p": allScopes})
	caps := f.client("p").Welcome().Capabilities
	for _, m := range svc.MailMethods() {
		if !caps.HasMethod(m.Name) {
			t.Errorf("missing %s", m.Name)
		}
	}
	for _, m := range []string{svc.MSearch, svc.MCommandsList, svc.MCommandsInvoke} {
		if !caps.HasMethod(m) {
			t.Errorf("missing %s", m)
		}
	}
	for _, m := range append(svc.CalendarMethods(), svc.ContactsMethods()...) {
		if caps.HasMethod(m.Name) {
			t.Errorf("TideMail must not claim %s", m.Name)
		}
	}
	for _, m := range []string{svc.MPanelsList, svc.MPanelsRender, svc.MNotifyList} {
		if caps.HasMethod(m) {
			t.Errorf("TideMail serves no %s", m)
		}
	}
}

func TestEventsCarryReferencesOnly(t *testing.T) {
	f := newFixture(t, map[string][]string{"p": allScopes})
	c := f.client("p")
	sub, err := c.Subscribe(bg, []string{"mail.*"}, 0)
	if err != nil {
		t.Fatal(err)
	}
	f.svc.PublishMessage(tidewire.EvMailReceived, testAccount, "<e1@x>")
	f.svc.PublishMessage(tidewire.EvMailDeleted, testAccount, "") // no Message-ID: nothing to say
	f.svc.PublishInvitation(testAccount, "<e1@x>", "2", "REQUEST")
	var got []tidewire.Event
	for len(got) < 2 {
		select {
		case ev := <-sub.C:
			got = append(got, ev)
		case <-time.After(2 * time.Second):
			t.Fatalf("got %d events", len(got))
		}
	}
	want, _ := MessageRef(testAccount, "<e1@x>")
	if got[0].Type != tidewire.EvMailReceived || got[0].Subject != want || got[0].Seq != 0 {
		t.Fatalf("event 0 = %+v", got[0])
	}
	if got[1].Type != tidewire.EvMailInvitation || !strings.Contains(string(got[1].Data), `"part":"2"`) {
		t.Fatalf("event 1 = %+v", got[1])
	}
	for _, ev := range got {
		if len(ev.Data) > 200 || strings.Contains(string(ev.Data), "subject") || strings.Contains(string(ev.Data), "body") {
			t.Fatalf("event payload is not ID-only: %s", ev.Data)
		}
	}
}

func TestDescribeNeedsNoConfiguration(t *testing.T) {
	d, err := describe("v1", AttachCalendar)
	if err != nil || d.App != App || len(d.Methods) < 10 || len(d.Commands) != 3 {
		t.Fatalf("%+v %v", d, err)
	}
	names := map[string]bool{}
	for _, m := range d.Methods {
		names[m.Name] = true
	}
	for _, want := range []string{"mail.search", "mail.message.get", "mail.draft.create", "ecosystem.health"} {
		if !names[want] {
			t.Errorf("describe lacks %s", want)
		}
	}
}

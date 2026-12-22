package retention

import (
	"context"
	"errors"
	"slices"
	"testing"
	"time"

	"github.com/allisonhere/tidemail/internal/db"
	"github.com/allisonhere/tidemail/internal/imap"
)

type fakeMail struct {
	older    imap.OlderMail
	moves    [][]uint32
	target   string
	failMove int // 1-based batch that fails; 0 = none
	searched time.Time
}

func (f *fakeMail) SearchOlder(_ context.Context, _ string, before time.Time, _, _ bool) (imap.OlderMail, error) {
	f.searched = before
	return f.older, nil
}

func (f *fakeMail) MoveMessages(_ context.Context, _ string, uids []uint32, target string) error {
	f.moves = append(f.moves, slices.Clone(uids))
	f.target = target
	if f.failMove != 0 && len(f.moves) == f.failMove {
		return errors.New("server said no")
	}
	return nil
}

type fixture struct {
	db      *db.DB
	account int64
	source  db.Mailbox
	trash   db.Mailbox
}

func newFixture(t *testing.T) fixture {
	t.Helper()
	t.Setenv("XDG_DATA_HOME", t.TempDir())
	database, err := db.Open()
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { database.Close() })
	account, _ := database.AddAccount("", "A", "")
	srcID, _ := database.UpsertMailbox(db.Mailbox{AccountID: account, Name: "Alerts", Delimiter: "/"})
	trashID, _ := database.UpsertMailbox(db.Mailbox{AccountID: account, Name: "Trash", Delimiter: "/"})
	database.UpsertMailbox(db.Mailbox{AccountID: account, Name: "INBOX", Delimiter: "/"})
	src, _ := database.GetMailbox(srcID)
	trash, _ := database.GetMailbox(trashID)
	return fixture{database, account, src, trash}
}

func (f fixture) policy(days int) db.RetentionPolicy {
	return db.RetentionPolicy{AccountID: f.account, Mailbox: "Alerts", Days: days, Action: db.RetentionTrash,
		ProtectStarred: true, ProtectUnread: true, Enabled: true}
}

func uids(from, to uint32) []uint32 {
	var out []uint32
	for u := from; u <= to; u++ {
		out = append(out, u)
	}
	return out
}

func TestParseAndFormatAge(t *testing.T) {
	for in, want := range map[string]Age{
		"14": {Days: 14}, "14d": {Days: 14}, "2w": {Days: 14}, "30D": {Days: 30},
		" 6M ": {Months: 6}, "1y": {Months: 12}, "18m": {Months: 18}, "10y": {Months: 120},
	} {
		if got, err := ParseAge(in); err != nil || got != want {
			t.Errorf("ParseAge(%q) = %+v, %v; want %+v", in, got, err, want)
		}
	}
	for _, bad := range []string{"", "d", "0d", "-3d", "1.5w", "abc", "99y", "11y", "121m", "3h", "0m",
		// Counts large enough that multiplying by the unit wraps int64
		// back under the 10-year cap (to 5 days and 8 months).
		"2635249153387078803w", "1537228672809129302y"} {
		if _, err := ParseAge(bad); err == nil {
			t.Errorf("ParseAge(%q) should fail", bad)
		}
	}
	for _, c := range []struct {
		age          Age
		short, words string
	}{
		{Age{Days: 1}, "1d", "1 day"}, {Age{Days: 14}, "2w", "2 weeks"}, {Age{Days: 45}, "45d", "45 days"},
		{Age{Days: 180}, "180d", "180 days"}, {Age{Days: 21}, "3w", "3 weeks"},
		{Age{Months: 1}, "1m", "1 month"}, {Age{Months: 6}, "6m", "6 months"},
		{Age{Months: 12}, "1y", "1 year"}, {Age{Months: 24}, "2y", "2 years"}, {Age{Months: 18}, "18m", "18 months"},
	} {
		if got := c.age.String(); got != c.short {
			t.Errorf("%+v.String() = %q, want %q", c.age, got, c.short)
		}
		if got := c.age.Words(); got != c.words {
			t.Errorf("%+v.Words() = %q, want %q", c.age, got, c.words)
		}
		if back, err := ParseAge(c.age.String()); err != nil || back != c.age {
			t.Errorf("%+v does not read back: %+v, %v", c.age, back, err)
		}
	}
}

// The cutoff counts back on the user's own calendar and is a whole day.
func TestCutoffIsAWholeDayOnTheLocalCalendar(t *testing.T) {
	now := time.Date(2026, 12, 10, 23, 59, 0, 0, time.FixedZone("x", -8*3600)) // 2026-12-11 07:59 UTC
	got := Cutoff(now, Age{Days: 14})
	if want := time.Date(2026, 11, 26, 0, 0, 0, 0, time.UTC); !got.Equal(want) {
		t.Fatalf("Cutoff = %v, want %v", got, want)
	}
	if s := CutoffDate(got); s != "26 Nov 2026" {
		t.Fatalf("CutoffDate = %q", s)
	}
}

// Issue #216: "6m" is six calendar months, not 180 days.
func TestMonthAgesAreCalendarMonths(t *testing.T) {
	now := time.Date(2026, 12, 11, 9, 0, 0, 0, time.FixedZone("CEST", 2*3600))
	if got, want := Cutoff(now, Age{Months: 6}), time.Date(2026, 6, 11, 0, 0, 0, 0, time.UTC); !got.Equal(want) {
		t.Fatalf("6 months before 11 Dec = %v, want 11 Jun", got)
	}
	if got, want := Cutoff(now, Age{Months: 12}), time.Date(2025, 12, 11, 0, 0, 0, 0, time.UTC); !got.Equal(want) {
		t.Fatalf("1 year before 11 Dec 2026 = %v", got)
	}
	// A policy saved before months existed keeps counting days.
	if got := PolicyAge(db.RetentionPolicy{Days: 180}); got != (Age{Days: 180}) {
		t.Fatalf("old policy age = %+v", got)
	}
	var p db.RetentionPolicy
	Age{Months: 6}.Set(&p)
	if p.Months != 6 || p.Days != 182 || PolicyAge(p) != (Age{Months: 6}) {
		t.Fatalf("Set(6m) = days %d months %d", p.Days, p.Months)
	}
}

func TestDueNeedsConfirmationAndInterval(t *testing.T) {
	now := time.Now()
	p := db.RetentionPolicy{Enabled: true, Confirmed: true}
	if !Due(p, now) {
		t.Fatal("a confirmed policy that never ran is due")
	}
	p.Confirmed = false
	if Due(p, now) {
		t.Fatal("an unconfirmed policy must never run on its own")
	}
	p.Confirmed, p.Enabled = true, false
	if Due(p, now) {
		t.Fatal("a switched-off policy must not run")
	}
	p.Enabled, p.LastRun = true, now.Add(-time.Hour)
	if Due(p, now) {
		t.Fatal("ran an hour ago: not due for six")
	}
	p.LastRun = now.Add(-Interval - time.Minute)
	if !Due(p, now) {
		t.Fatal("past the interval: due")
	}
	p.LastRun, p.LastMore = now.Add(-RetryInterval-time.Minute), true
	if !Due(p, now) {
		t.Fatal("a capped run is retried after the short interval")
	}
}

func TestResolveRefusesBadFolders(t *testing.T) {
	f := newFixture(t)
	p := f.policy(14)
	if got, err := Resolve(f.db, p); err != nil || got.Target.ID != f.trash.ID || got.Source.ID != f.source.ID {
		t.Fatalf("Resolve = %+v, %v", got, err)
	}
	p.Mailbox = "Nope"
	if _, err := Resolve(f.db, p); err == nil {
		t.Fatal("a missing source folder must be an error")
	}
	p = f.policy(14)
	p.Action, p.Target = db.RetentionMove, "Alerts"
	if _, err := Resolve(f.db, p); err == nil {
		t.Fatal("moving a folder into itself must be refused")
	}
	p.Action = db.RetentionArchive // this account has no Archive
	if _, err := Resolve(f.db, p); err == nil {
		t.Fatal("no Archive folder must be an error, not a guess")
	}
}

func TestRunMovesInBatchesAndEvictsCachedCopies(t *testing.T) {
	f := newFixture(t)
	for u := uint32(1); u <= 250; u++ {
		f.db.UpsertMessage(db.Message{MailboxID: f.source.ID, UID: u, Subject: "x", Read: true})
	}
	f.db.SetMailboxUIDValidity(f.source.ID, 7)
	mail := &fakeMail{older: imap.OlderMail{UIDs: uids(1, 250), Total: 260, Validity: 7}}

	res, err := Run(context.Background(), f.db, mail, f.policy(14), time.Now(), ManualCap)
	if err != nil {
		t.Fatalf("Run: %v", err)
	}
	if res.Moved != 250 || res.Protected != 10 || res.More {
		t.Fatalf("result = %+v", res)
	}
	if len(mail.moves) != 3 || len(mail.moves[0]) != BatchSize || len(mail.moves[2]) != 50 || mail.target != "Trash" {
		t.Fatalf("moves = %d batches, first %d, target %q", len(mail.moves), len(mail.moves[0]), mail.target)
	}
	if left, _ := f.db.ListMessages(f.source.ID); len(left) != 0 {
		t.Fatalf("%d cached copies left after the server moved them", len(left))
	}
	runs, _ := f.db.ListRetentionRuns(10)
	if len(runs) != 1 || runs[0].Moved != 250 || runs[0].Protected != 10 || runs[0].Error != "" {
		t.Fatalf("history = %+v", runs)
	}
}

func TestRunStopsAtTheCap(t *testing.T) {
	f := newFixture(t)
	mail := &fakeMail{older: imap.OlderMail{UIDs: uids(1, 700), Total: 700, Validity: 1}}
	res, err := Run(context.Background(), f.db, mail, f.policy(14), time.Now(), ScheduledCap)
	if err != nil {
		t.Fatal(err)
	}
	if res.Moved != ScheduledCap || !res.More {
		t.Fatalf("result = %+v, want a capped run that says more remains", res)
	}
	var moved int
	for _, b := range mail.moves {
		moved += len(b)
	}
	if moved != ScheduledCap {
		t.Fatalf("server was asked to move %d, want the cap %d", moved, ScheduledCap)
	}
	// The oldest go first.
	if mail.moves[0][0] != 1 {
		t.Fatalf("first batch starts at %d, want the oldest (1)", mail.moves[0][0])
	}
	p := f.policy(14)
	id, _ := f.db.UpsertRetentionPolicy(p)
	p.ID = id
	Run(context.Background(), f.db, mail, p, time.Now(), ScheduledCap) //nolint:errcheck
	policies, _ := f.db.ListRetentionPolicies()
	if !policies[0].LastMore || policies[0].LastRun.IsZero() {
		t.Fatalf("policy not stamped: %+v", policies[0])
	}
}

func TestRunKeepsCachedMailWhenTheMoveFailsMidway(t *testing.T) {
	f := newFixture(t)
	for u := uint32(1); u <= 250; u++ {
		f.db.UpsertMessage(db.Message{MailboxID: f.source.ID, UID: u, Subject: "x", Read: true})
	}
	f.db.SetMailboxUIDValidity(f.source.ID, 7)
	mail := &fakeMail{older: imap.OlderMail{UIDs: uids(1, 250), Total: 250, Validity: 7}, failMove: 2}

	res, err := Run(context.Background(), f.db, mail, f.policy(14), time.Now(), ManualCap)
	if err == nil {
		t.Fatal("a refused move must be reported")
	}
	if res.Moved != BatchSize {
		t.Fatalf("moved = %d, want only the first batch that the server accepted", res.Moved)
	}
	left, _ := f.db.ListMessages(f.source.ID)
	if len(left) != 150 {
		t.Fatalf("%d cached messages left, want 150: only the confirmed batch is evicted", len(left))
	}
	runs, _ := f.db.ListRetentionRuns(1)
	if runs[0].Error == "" || runs[0].Moved != BatchSize {
		t.Fatalf("history = %+v, want the partial run and the error", runs[0])
	}
}

func TestRunDoesNotEvictWhenTheCacheIsForAnotherUIDValidity(t *testing.T) {
	f := newFixture(t)
	f.db.UpsertMessage(db.Message{MailboxID: f.source.ID, UID: 1, Subject: "x", Read: true})
	f.db.SetMailboxUIDValidity(f.source.ID, 5) // the cache is for an older numbering
	mail := &fakeMail{older: imap.OlderMail{UIDs: []uint32{1}, Total: 1, Validity: 9}}
	if _, err := Run(context.Background(), f.db, mail, f.policy(14), time.Now(), ManualCap); err != nil {
		t.Fatal(err)
	}
	// UID 1 in the cache is not the message the server moved.
	if left, _ := f.db.ListMessages(f.source.ID); len(left) != 1 {
		t.Fatal("a cached UID from a different UIDVALIDITY must not be evicted")
	}
}

func TestRunOnALocalAccountUsesTheCache(t *testing.T) {
	f := newFixture(t)
	old := time.Now().AddDate(0, 0, -60)
	f.db.UpsertMessage(db.Message{MailboxID: f.source.ID, UID: 1, Subject: "old read", Date: old, Read: true})
	f.db.UpsertMessage(db.Message{MailboxID: f.source.ID, UID: 2, Subject: "old unread", Date: old})
	f.db.UpsertMessage(db.Message{MailboxID: f.source.ID, UID: 3, Subject: "old starred", Date: old, Read: true, Starred: true})
	f.db.UpsertMessage(db.Message{MailboxID: f.source.ID, UID: 4, Subject: "new", Date: time.Now(), Read: true})

	pv, err := Check(context.Background(), f.db, nil, f.policy(14), time.Now())
	if err != nil || pv.Total != 3 || pv.Eligible != 1 || pv.Protected != 2 {
		t.Fatalf("Check = %+v, %v", pv, err)
	}
	res, err := Run(context.Background(), f.db, nil, f.policy(14), time.Now(), ManualCap)
	if err != nil || res.Moved != 1 || res.Protected != 2 {
		t.Fatalf("Run = %+v, %v", res, err)
	}
	inTrash, _ := f.db.ListMessages(f.trash.ID)
	if len(inTrash) != 1 || inTrash[0].Subject != "old read" {
		t.Fatalf("Trash holds %+v, want only the old read message", inTrash)
	}
	if left, _ := f.db.ListMessages(f.source.ID); len(left) != 3 {
		t.Fatalf("%d left in the folder, want 3 (unread, starred, new)", len(left))
	}
}

func TestCheckReportsProtectionsAndTheServerSearchDate(t *testing.T) {
	f := newFixture(t)
	mail := &fakeMail{older: imap.OlderMail{UIDs: uids(1, 8), Total: 12, Validity: 1}}
	now := time.Date(2026, 12, 10, 12, 0, 0, 0, time.UTC)
	pv, err := Check(context.Background(), f.db, mail, f.policy(14), now)
	if err != nil || pv.Eligible != 8 || pv.Protected != 4 || pv.Total != 12 {
		t.Fatalf("Check = %+v, %v", pv, err)
	}
	if want := time.Date(2026, 11, 26, 0, 0, 0, 0, time.UTC); !mail.searched.Equal(want) {
		t.Fatalf("searched before %v, want %v", mail.searched, want)
	}
	if len(mail.moves) != 0 {
		t.Fatal("a preview must not move anything")
	}
}

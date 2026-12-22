// Package retention moves mail out of a folder once it is older than a number
// of days. It never deletes: mail goes to Trash, Archive, or a folder the user
// names, and the user decides what happens next. A policy is not a filter rule;
// it runs on a schedule over mail already in the folder, and on a server it
// asks the server for the old mail, so mail outside the local cache is covered.
package retention

import (
	"context"
	"errors"
	"fmt"
	"strconv"
	"strings"
	"time"

	"github.com/allisonhere/tidemail/internal/db"
	"github.com/allisonhere/tidemail/internal/imap"
)

const (
	// ScheduledCap bounds how much one automatic run moves, so a policy that
	// matches more than expected does limited harm before anyone notices.
	ScheduledCap = 500
	// ManualCap is the bound for a run the user confirmed after a preview.
	ManualCap = 5000
	// BatchSize is how many messages one MOVE command carries.
	BatchSize = 100
	// Interval is how often a policy runs on its own.
	Interval = 6 * time.Hour
	// RetryInterval is how soon a run that hit its cap runs again.
	RetryInterval = 10 * time.Minute
)

// Mail is the part of an IMAP connection retention uses; *imap.Client has it.
type Mail interface {
	SearchOlder(ctx context.Context, mailbox string, before time.Time, protectStarred, protectUnread bool) (imap.OlderMail, error)
	MoveMessages(ctx context.Context, mailbox string, uids []uint32, target string) error
}

// Age is how old mail must be before a policy moves it: a number of days, or
// of calendar months when Months is above 0. "6m" is six calendar months, so
// mail received before the same day six months ago, not 180 days.
type Age struct {
	Days   int
	Months int
}

// ParseAge reads an age such as "14", "14d", "2w", "6m" or "1y". Days and weeks
// count days; months and years count calendar months (a year is 12). IMAP
// compares whole days, so nothing shorter than a day exists.
func ParseAge(s string) (Age, error) {
	s = strings.ToLower(strings.TrimSpace(s))
	if s == "" {
		return Age{}, fmt.Errorf("enter an age such as 14d, 4w or 6m")
	}
	unit, months := 1, false
	switch s[len(s)-1] {
	case 'd':
		s = s[:len(s)-1]
	case 'w':
		unit, s = 7, s[:len(s)-1]
	case 'm':
		months, s = true, s[:len(s)-1]
	case 'y':
		unit, months, s = 12, true, s[:len(s)-1]
	}
	n, err := strconv.Atoi(strings.TrimSpace(s))
	if err != nil || n < 1 {
		return Age{}, fmt.Errorf("enter an age such as 14d, 4w or 6m")
	}
	// Compare before multiplying: a count near int64's limit would wrap
	// n*unit back under the cap (a huge week count reading as a few days).
	if months {
		if n > 120/unit {
			return Age{}, fmt.Errorf("age must be at most 10 years")
		}
		return Age{Months: n * unit}, nil
	}
	if n > 3650/unit {
		return Age{}, fmt.Errorf("age must be at most 10 years")
	}
	return Age{Days: n * unit}, nil
}

// PolicyAge is a policy's age.
func PolicyAge(p db.RetentionPolicy) Age {
	if p.Months > 0 {
		return Age{Months: p.Months}
	}
	return Age{Days: p.Days}
}

// Set puts the age on a policy. A month age also stores about as many days,
// for the range check and for older TideMail versions that read only days.
func (a Age) Set(p *db.RetentionPolicy) {
	p.Months, p.Days = a.Months, a.Days
	if a.Months > 0 {
		p.Days = max(1, a.Months*365/12)
	}
}

// String writes the age the way ParseAge reads it, in the largest whole unit.
func (a Age) String() string {
	switch {
	case a.Months > 0 && a.Months%12 == 0:
		return fmt.Sprintf("%dy", a.Months/12)
	case a.Months > 0:
		return fmt.Sprintf("%dm", a.Months)
	case a.Days >= 7 && a.Days%7 == 0:
		return fmt.Sprintf("%dw", a.Days/7)
	}
	return fmt.Sprintf("%dd", a.Days)
}

// Words is the age in plain words: "6 months", "1 year", "2 weeks", "45 days".
func (a Age) Words() string {
	plural := func(n int, unit string) string {
		if n == 1 {
			return "1 " + unit
		}
		return fmt.Sprintf("%d %ss", n, unit)
	}
	switch {
	case a.Months > 0 && a.Months%12 == 0:
		return plural(a.Months/12, "year")
	case a.Months > 0:
		return plural(a.Months, "month")
	case a.Days >= 7 && a.Days%7 == 0:
		return plural(a.Days/7, "week")
	}
	return plural(a.Days, "day")
}

// Cutoff is the day before which mail counts as old, counted back on the
// calendar of now's zone (the user's own day). IMAP's BEFORE compares whole
// days, so this is a date, held as midnight UTC so it names the same day
// everywhere: mail received on an earlier day is older than the age.
func Cutoff(now time.Time, a Age) time.Time {
	d := now.AddDate(0, -a.Months, -a.Days)
	return time.Date(d.Year(), d.Month(), d.Day(), 0, 0, 0, 0, time.UTC)
}

// CutoffDate writes a cutoff as a date, such as "14 Jun 2026".
func CutoffDate(cutoff time.Time) string {
	return cutoff.Format("2 Jan 2006")
}

// Due reports whether a policy should run on its own now. A policy the user has
// not previewed and confirmed never does.
func Due(p db.RetentionPolicy, now time.Time) bool {
	if !p.Enabled || !p.Confirmed {
		return false
	}
	wait := Interval
	if p.LastMore {
		wait = RetryInterval
	}
	return p.LastRun.IsZero() || now.Sub(p.LastRun) >= wait
}

// Folders are the two folders a policy names, found in the cache.
type Folders struct {
	Source, Target db.Mailbox
}

// Resolve finds the policy's source and destination folders. It refuses a
// policy whose two folders are the same.
func Resolve(database *db.DB, p db.RetentionPolicy) (Folders, error) {
	mailboxes, err := database.ListMailboxes(p.AccountID)
	if err != nil {
		return Folders{}, err
	}
	find := func(name string) (db.Mailbox, bool) {
		for _, mb := range mailboxes {
			if strings.EqualFold(mb.Name, name) || strings.EqualFold(mb.DisplayName, name) {
				return mb, true
			}
		}
		return db.Mailbox{}, false
	}
	var f Folders
	var ok bool
	if f.Source, ok = find(p.Mailbox); !ok {
		return f, fmt.Errorf("folder %q was not found", p.Mailbox)
	}
	switch p.Action {
	case db.RetentionTrash:
		f.Target, err = database.FindTrashMailbox(p.AccountID)
		if err != nil {
			return f, errors.New("this account has no Trash folder")
		}
	case db.RetentionArchive:
		f.Target, err = database.FindArchiveMailbox(p.AccountID)
		if err != nil {
			return f, errors.New("this account has no Archive folder")
		}
	case db.RetentionMove:
		if f.Target, ok = find(p.Target); !ok {
			return f, fmt.Errorf("destination folder %q was not found", p.Target)
		}
	default:
		return f, fmt.Errorf("unknown action %q", p.Action)
	}
	if f.Source.ID == f.Target.ID {
		return f, errors.New("the destination must be a different folder")
	}
	return f, nil
}

// Preview says what a run would do now, without moving anything.
type Preview struct {
	Folders
	Cutoff    time.Time // mail received before this day is old (see Cutoff)
	Total     int       // mail older than the policy's age
	Eligible  int       // of it, what the policy would move
	Protected int       // of it, what is starred or unread and so stays
	Capped    bool
}

// Check counts what the policy would move. mail is nil for an account with no
// server, where the cache is all there is.
func Check(ctx context.Context, database *db.DB, mail Mail, p db.RetentionPolicy, now time.Time) (Preview, error) {
	folders, err := Resolve(database, p)
	if err != nil {
		return Preview{}, err
	}
	pv := Preview{Folders: folders, Cutoff: Cutoff(now, PolicyAge(p))}
	if mail == nil {
		ids, total, err := database.RetentionCandidates(folders.Source.ID, pv.Cutoff, p.ProtectStarred, p.ProtectUnread)
		if err != nil {
			return pv, err
		}
		pv.Total, pv.Eligible = total, len(ids)
	} else {
		older, err := mail.SearchOlder(ctx, folders.Source.Name, pv.Cutoff, p.ProtectStarred, p.ProtectUnread)
		if err != nil {
			return pv, err
		}
		pv.Total, pv.Eligible = older.Total, len(older.UIDs)
	}
	pv.Protected = pv.Total - pv.Eligible
	pv.Capped = pv.Eligible > ScheduledCap
	return pv, nil
}

// Result is what a run did.
type Result struct {
	Moved     int
	Protected int
	More      bool // stopped at the cap with more to move
}

// Run moves the policy's old mail, at most limit messages, and records the run
// in the history whether or not it succeeded. On a server it searches for the
// mail, moves it in batches under the folder's UIDVALIDITY, and drops the cached
// copies only after the server confirms each batch.
func Run(ctx context.Context, database *db.DB, mail Mail, p db.RetentionPolicy, now time.Time, limit int) (Result, error) {
	res, err := run(ctx, database, mail, p, now, limit)
	entry := db.RetentionRun{PolicyID: p.ID, Summary: Describe(p), RanAt: now, Moved: res.Moved, Protected: res.Protected, More: res.More}
	if err != nil {
		entry.Error = err.Error()
	}
	if logErr := database.RecordRetentionRun(entry); logErr != nil && err == nil {
		err = logErr
	}
	return res, err
}

func run(ctx context.Context, database *db.DB, mail Mail, p db.RetentionPolicy, now time.Time, limit int) (Result, error) {
	var res Result
	folders, err := Resolve(database, p)
	if err != nil {
		return res, err
	}
	if limit <= 0 {
		limit = ScheduledCap
	}
	cutoff := Cutoff(now, PolicyAge(p))

	if mail == nil {
		ids, total, err := database.RetentionCandidates(folders.Source.ID, cutoff, p.ProtectStarred, p.ProtectUnread)
		if err != nil {
			return res, err
		}
		res.Protected = total - len(ids)
		if res.More = len(ids) > limit; res.More {
			ids = ids[:limit]
		}
		for _, id := range ids {
			if err := database.MoveMessage(id, folders.Target.ID); err != nil {
				return res, err
			}
			res.Moved++
		}
		refreshUnread(database, folders.Source.ID)
		return res, nil
	}

	older, err := mail.SearchOlder(ctx, folders.Source.Name, cutoff, p.ProtectStarred, p.ProtectUnread)
	if err != nil {
		return res, err
	}
	res.Protected = older.Total - len(older.UIDs)
	uids := older.UIDs
	if res.More = len(uids) > limit; res.More {
		uids = uids[:limit]
	}
	// A folder renumbered since the search would make these UIDs name other mail.
	moveCtx := imap.WithUIDValidity(ctx, folders.Source.Name, older.Validity)
	for start := 0; start < len(uids); start += BatchSize {
		if err := ctx.Err(); err != nil {
			return res, err
		}
		batch := uids[start:min(start+BatchSize, len(uids))]
		if err := mail.MoveMessages(moveCtx, folders.Source.Name, batch, folders.Target.Name); err != nil {
			return res, fmt.Errorf("move from %s: %w", folders.Source.Name, err)
		}
		res.Moved += len(batch)
		// Cached UIDs are only meaningful while the cache is for the same
		// UIDVALIDITY as the server's.
		if cached, err := database.MailboxUIDValidity(folders.Source.ID); err == nil && cached == older.Validity {
			if err := database.EvictMessagesByUID(folders.Source.ID, batch); err != nil {
				return res, err
			}
		}
	}
	refreshUnread(database, folders.Source.ID)
	return res, nil
}

func refreshUnread(database *db.DB, mailboxID int64) {
	if n, err := database.CountUnread(mailboxID); err == nil {
		_ = database.SetMailboxUnreadCount(mailboxID, n)
	}
}

// Describe is a policy in words for lists and the history.
func Describe(p db.RetentionPolicy) string {
	where := "Trash"
	switch p.Action {
	case db.RetentionArchive:
		where = "Archive"
	case db.RetentionMove:
		where = p.Target
	}
	return fmt.Sprintf("%s → %s after %s", p.Mailbox, where, PolicyAge(p))
}

package db

import (
	"fmt"
	"strings"
	"time"
)

// Retention action kinds.
const (
	RetentionTrash   = "trash"   // move to the account's Trash
	RetentionArchive = "archive" // move to the account's Archive
	RetentionMove    = "move"    // move to the folder named in Target
)

// RetentionPolicy moves mail out of one folder once it is Days old. It never
// deletes: the mail goes to another folder, where the user decides.
type RetentionPolicy struct {
	ID        int64
	AccountID int64
	Mailbox   string // the folder's server name
	// Days is the age in days. Months, when above 0, is the age in calendar
	// months instead ("6m" is six months, "1y" twelve) and Days then holds
	// about as many days, for the range check and older TideMail versions.
	Days           int
	Months         int
	Action         string
	Target         string // RetentionMove only: the destination folder's name
	ProtectStarred bool
	ProtectUnread  bool
	Enabled        bool
	// Confirmed is set once the user has seen what the policy would move and
	// agreed. A policy that is not confirmed never runs on its own.
	Confirmed bool
	LastRun   time.Time
	// LastMore says the last run stopped at its per-run cap with more to move.
	LastMore  bool
	CreatedAt time.Time
}

// RetentionRun is one entry in the history.
type RetentionRun struct {
	ID        int64
	PolicyID  int64
	Summary   string
	RanAt     time.Time
	Moved     int
	Protected int // older mail left alone because it was starred or unread
	More      bool
	Error     string
}

// ValidateRetentionPolicy checks what the form and the runner both rely on.
func ValidateRetentionPolicy(p RetentionPolicy) error {
	switch {
	case p.AccountID == 0:
		return fmt.Errorf("choose an account")
	case strings.TrimSpace(p.Mailbox) == "":
		return fmt.Errorf("choose a folder")
	case p.Days < 1 || p.Days > 3650 || p.Months < 0 || p.Months > 120:
		return fmt.Errorf("age must be between 1 day and 10 years")
	}
	switch p.Action {
	case RetentionTrash, RetentionArchive:
	case RetentionMove:
		if strings.TrimSpace(p.Target) == "" {
			return fmt.Errorf("choose a folder to move mail to")
		}
		if strings.EqualFold(strings.TrimSpace(p.Target), strings.TrimSpace(p.Mailbox)) {
			return fmt.Errorf("the destination must be a different folder")
		}
	default:
		return fmt.Errorf("unknown action %q", p.Action)
	}
	return nil
}

func b2i(b bool) int {
	if b {
		return 1
	}
	return 0
}

// ListRetentionPolicies returns every policy, oldest first.
func (db *DB) ListRetentionPolicies() ([]RetentionPolicy, error) {
	rows, err := db.Query(`SELECT id, account_id, mailbox, days, months, action, target, protect_starred, protect_unread,
		enabled, confirmed, last_run, last_more, created_at FROM retention_policies ORDER BY id`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []RetentionPolicy
	for rows.Next() {
		var p RetentionPolicy
		var starred, unread, enabled, confirmed, more int
		var last, created int64
		if err := rows.Scan(&p.ID, &p.AccountID, &p.Mailbox, &p.Days, &p.Months, &p.Action, &p.Target, &starred, &unread, &enabled, &confirmed, &last, &more, &created); err != nil {
			return nil, err
		}
		p.ProtectStarred, p.ProtectUnread, p.Enabled, p.Confirmed, p.LastMore = starred != 0, unread != 0, enabled != 0, confirmed != 0, more != 0
		if last > 0 {
			p.LastRun = time.Unix(last, 0)
		}
		p.CreatedAt = time.Unix(created, 0)
		out = append(out, p)
	}
	return out, rows.Err()
}

// UpsertRetentionPolicy inserts a policy (ID 0) or updates one, and returns its
// ID. Changing what a policy does withdraws its confirmation: it has to be
// previewed again before it runs on its own.
func (db *DB) UpsertRetentionPolicy(p RetentionPolicy) (int64, error) {
	if err := ValidateRetentionPolicy(p); err != nil {
		return 0, err
	}
	if p.ID == 0 {
		res, err := db.Exec(`INSERT INTO retention_policies
			(account_id, mailbox, days, months, action, target, protect_starred, protect_unread, enabled, confirmed, last_run, created_at)
			VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, 0, 0, ?)`,
			p.AccountID, p.Mailbox, p.Days, p.Months, p.Action, p.Target, b2i(p.ProtectStarred), b2i(p.ProtectUnread), b2i(p.Enabled), time.Now().Unix())
		if err != nil {
			return 0, err
		}
		return res.LastInsertId()
	}
	_, err := db.Exec(`UPDATE retention_policies SET account_id = ?, mailbox = ?, days = ?, months = ?, action = ?, target = ?,
		protect_starred = ?, protect_unread = ?, enabled = ?,
		confirmed = CASE WHEN account_id = ? AND mailbox = ? AND days = ? AND months = ? AND action = ? AND target = ?
			AND protect_starred = ? AND protect_unread = ? THEN confirmed ELSE 0 END
		WHERE id = ?`,
		p.AccountID, p.Mailbox, p.Days, p.Months, p.Action, p.Target, b2i(p.ProtectStarred), b2i(p.ProtectUnread), b2i(p.Enabled),
		p.AccountID, p.Mailbox, p.Days, p.Months, p.Action, p.Target, b2i(p.ProtectStarred), b2i(p.ProtectUnread), p.ID)
	return p.ID, err
}

// DeleteRetentionPolicy removes a policy; its history stays.
func (db *DB) DeleteRetentionPolicy(id int64) error {
	_, err := db.Exec(`DELETE FROM retention_policies WHERE id = ?`, id)
	return err
}

// SetRetentionEnabled switches a policy on or off.
func (db *DB) SetRetentionEnabled(id int64, enabled bool) error {
	_, err := db.Exec(`UPDATE retention_policies SET enabled = ? WHERE id = ?`, b2i(enabled), id)
	return err
}

// ConfirmRetentionPolicy records that the user has seen what the policy moves
// and agreed, so it may run on its own.
func (db *DB) ConfirmRetentionPolicy(id int64) error {
	_, err := db.Exec(`UPDATE retention_policies SET confirmed = 1 WHERE id = ?`, id)
	return err
}

// RecordRetentionRun appends to the history and stamps the policy's last run.
// A policy that has since been deleted only gets the history entry.
func (db *DB) RecordRetentionRun(r RetentionRun) error {
	if r.RanAt.IsZero() {
		r.RanAt = time.Now()
	}
	tx, err := db.Begin()
	if err != nil {
		return err
	}
	defer tx.Rollback() //nolint:errcheck
	if _, err := tx.Exec(`INSERT INTO retention_runs (policy_id, summary, ran_at, moved, protected, more, error) VALUES (?, ?, ?, ?, ?, ?, ?)`,
		r.PolicyID, r.Summary, r.RanAt.Unix(), r.Moved, r.Protected, b2i(r.More), r.Error); err != nil {
		return err
	}
	if _, err := tx.Exec(`UPDATE retention_policies SET last_run = ?, last_more = ? WHERE id = ?`, r.RanAt.Unix(), b2i(r.More), r.PolicyID); err != nil {
		return err
	}
	// The history is for review, not an archive: keep the latest few hundred.
	if _, err := tx.Exec(`DELETE FROM retention_runs WHERE id NOT IN (SELECT id FROM retention_runs ORDER BY id DESC LIMIT 500)`); err != nil {
		return err
	}
	return tx.Commit()
}

// ListRetentionRuns returns the newest runs first.
func (db *DB) ListRetentionRuns(limit int) ([]RetentionRun, error) {
	rows, err := db.Query(`SELECT id, policy_id, summary, ran_at, moved, protected, more, error FROM retention_runs ORDER BY id DESC LIMIT ?`, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []RetentionRun
	for rows.Next() {
		var r RetentionRun
		var ran int64
		var more int
		if err := rows.Scan(&r.ID, &r.PolicyID, &r.Summary, &ran, &r.Moved, &r.Protected, &more, &r.Error); err != nil {
			return nil, err
		}
		r.RanAt, r.More = time.Unix(ran, 0), more != 0
		out = append(out, r)
	}
	return out, rows.Err()
}

// RetentionCandidates are the cached messages in a folder that are older than
// cutoff, for an account with no server to ask. total counts every older
// message; the rest exclude what the policy protects.
func (db *DB) RetentionCandidates(mailboxID int64, cutoff time.Time, protectStarred, protectUnread bool) (ids []int64, total int, err error) {
	rows, err := db.Query(`SELECT id, read, starred FROM messages WHERE mailbox_id = ? AND search_only = 0 AND date > 0 AND date < ? ORDER BY date, id`,
		mailboxID, cutoff.Unix())
	if err != nil {
		return nil, 0, err
	}
	defer rows.Close()
	for rows.Next() {
		var id int64
		var read, starred int
		if err := rows.Scan(&id, &read, &starred); err != nil {
			return nil, 0, err
		}
		total++
		if (protectStarred && starred != 0) || (protectUnread && read == 0) {
			continue
		}
		ids = append(ids, id)
	}
	return ids, total, rows.Err()
}

// EvictMessagesByUID drops the cached copies of messages that were moved away on
// the server. Only call it when the cache's UIDVALIDITY still matches the server's:
// otherwise a cached UID names a different message.
func (db *DB) EvictMessagesByUID(mailboxID int64, uids []uint32) error {
	for _, uid := range uids {
		var id int64
		err := db.QueryRow(`SELECT id FROM messages WHERE mailbox_id = ? AND uid = ?`, mailboxID, uid).Scan(&id)
		if err != nil {
			continue // not cached: nothing to evict
		}
		if err := db.EvictMessage(id); err != nil {
			return err
		}
	}
	return nil
}

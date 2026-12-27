package db

import (
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/allisonhere/tidemail/internal/config"
	"github.com/allisonhere/tidemail/internal/mailtag"
)

func (db *DB) SaveMailTag(d mailtag.Definition) error {
	if err := mailtag.ValidateKeyword(d.Keyword); err != nil {
		return err
	}
	d.Name = strings.TrimSpace(d.Name)
	if err := mailtag.ValidateName(d.Name); err != nil {
		return err
	}
	if d.Color != "" {
		color, ok := config.NormalizeTagHex(d.Color)
		if !ok {
			return fmt.Errorf("tag color must be #rgb or #rrggbb")
		}
		d.Color = color
	}
	_, err := db.Exec(`INSERT INTO mail_tags(account_id, keyword, name, name_search, color) VALUES (?, ?, ?, ?, ?)
 ON CONFLICT(account_id, keyword) DO UPDATE SET name=excluded.name, name_search=excluded.name_search, color=excluded.color`, d.AccountID, d.Keyword, d.Name, strings.ToLower(d.Name), d.Color)
	return err
}

// NoteMailTagUse records that the user put a tag on mail at now, so the quick tag
// list can offer it first. A tag without a definition is ignored.
func (db *DB) NoteMailTagUse(accountID int64, keyword string, now time.Time) error {
	tx, err := db.Begin()
	if err != nil {
		return err
	}
	defer tx.Rollback() //nolint:errcheck
	var d mailtag.Definition
	err = tx.QueryRow(`SELECT uses, last_used FROM mail_tags WHERE account_id=? AND keyword=?`, accountID, keyword).Scan(&d.Uses, &d.LastUsed)
	if errors.Is(err, sql.ErrNoRows) {
		return nil
	}
	if err != nil {
		return err
	}
	d = d.Used(now.Unix())
	if _, err := tx.Exec(`UPDATE mail_tags SET uses=?, last_used=? WHERE account_id=? AND keyword=?`, d.Uses, d.LastUsed, accountID, keyword); err != nil {
		return err
	}
	return tx.Commit()
}

func (db *DB) ListMailTags() ([]mailtag.Definition, error) {
	rows, err := db.Query(`SELECT account_id, keyword, name, color, uses, last_used FROM mail_tags ORDER BY account_id, lower(name), keyword`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []mailtag.Definition
	for rows.Next() {
		var d mailtag.Definition
		if err := rows.Scan(&d.AccountID, &d.Keyword, &d.Name, &d.Color, &d.Uses, &d.LastUsed); err != nil {
			return nil, err
		}
		out = append(out, d)
	}
	return out, rows.Err()
}

// pruneStatusMailTags removes discovered definitions for keywords that are now
// recognized as mail status flags (for example $HasNoAttachment).
func (db *DB) pruneStatusMailTags() error {
	status := mailtag.StatusKeywords()
	args := make([]any, len(status))
	for i, k := range status {
		args[i] = k
	}
	_, err := db.Exec(`DELETE FROM mail_tags WHERE lower(keyword) IN (`+strings.TrimSuffix(strings.Repeat("?,", len(status)), ",")+`)`, args...)
	return err
}

func discoverMailTags(tx *sql.Tx, mailboxID int64, flags []string) error {
	for _, keyword := range mailtag.Keywords(flags) {
		d := mailtag.Default(0, keyword)
		if _, err := tx.Exec(`INSERT INTO mail_tags(account_id, keyword, name, name_search, color)
   SELECT account_id, ?, ?, ?, ? FROM mailboxes WHERE id=?
   ON CONFLICT(account_id, keyword) DO NOTHING`, d.Keyword, d.Name, strings.ToLower(d.Name), d.Color, mailboxID); err != nil {
			return err
		}
	}
	return nil
}

// ApplyServerFlags updates only flag data. Plugin classifications and local
// overrides are independent; read and starred are reconciled by their owners.
func (db *DB) ApplyServerFlags(mailboxID int64, flagsByUID map[uint32][]string) error {
	tx, err := db.Begin()
	if err != nil {
		return err
	}
	defer tx.Rollback() //nolint:errcheck
	if err := applyServerFlagsTx(tx, mailboxID, flagsByUID); err != nil {
		return err
	}
	return tx.Commit()
}

func applyServerFlagsTx(tx *sql.Tx, mailboxID int64, flagsByUID map[uint32][]string) error {
	var discovered []string
	for uid, flags := range flagsByUID {
		encoded, err := json.Marshal(flags)
		if err != nil {
			return err
		}
		if _, err := tx.Exec(`UPDATE messages SET flags=? WHERE mailbox_id=? AND uid=? AND flags != ?`, string(encoded), mailboxID, uid, string(encoded)); err != nil {
			return err
		}
		discovered = append(discovered, flags...)
	}
	return discoverMailTags(tx, mailboxID, discovered)
}

// DiscoverCachedMailTags also covers databases created before mail tag support.
func (db *DB) DiscoverCachedMailTags() error {
	type cached struct {
		mailboxID int64
		flags     []string
	}
	var items []cached
	if err := func() error {
		rows, err := db.Query(`SELECT DISTINCT mailbox_id, flags FROM messages WHERE flags != '[]' AND flags != 'null'`)
		if err != nil {
			return err
		}
		defer rows.Close()
		for rows.Next() {
			var item cached
			var raw string
			if err := rows.Scan(&item.mailboxID, &raw); err != nil {
				return err
			}
			if err := json.Unmarshal([]byte(raw), &item.flags); err != nil {
				return err
			}
			items = append(items, item)
		}
		return rows.Err()
	}(); err != nil {
		return err
	}
	tx, err := db.Begin()
	if err != nil {
		return err
	}
	defer tx.Rollback() //nolint:errcheck
	for _, item := range items {
		if err := discoverMailTags(tx, item.mailboxID, item.flags); err != nil {
			return err
		}
	}
	if _, err := tx.Exec(`INSERT INTO settings(key, value) VALUES ('mail_tags_backfill_v1', 'done')
 ON CONFLICT(key) DO UPDATE SET value='done'`); err != nil {
		return err
	}
	return tx.Commit()
}

// RefreshMailFlags prevents an older asynchronous list result from restoring
// flags captured before a tag edit. Deleted or moved rows are left untouched.
func (db *DB) RefreshMailFlags(messages []Message) error {
	if len(messages) == 0 {
		return nil
	}
	args := make([]any, len(messages))
	byID := make(map[int64]int, len(messages))
	for i, message := range messages {
		args[i] = message.ID
		byID[message.ID] = i
	}
	rows, err := db.Query(`SELECT id, mailbox_id, uid, flags FROM messages WHERE id IN (`+strings.TrimSuffix(strings.Repeat("?,", len(args)), ",")+`)`, args...)
	if err != nil {
		return err
	}
	defer rows.Close()
	for rows.Next() {
		var id, mailboxID int64
		var uid uint32
		var raw string
		if err := rows.Scan(&id, &mailboxID, &uid, &raw); err != nil {
			return err
		}
		i := byID[id]
		if messages[i].MailboxID == mailboxID && messages[i].UID == uid {
			if err := json.Unmarshal([]byte(raw), &messages[i].Flags); err != nil {
				return err
			}
		}
	}
	return rows.Err()
}

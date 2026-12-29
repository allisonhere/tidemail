package db

import (
	"database/sql"
	"errors"
	"fmt"
	"time"
)

// ErrDraftNotFound is returned by GetDraft when no draft has the given id.
var ErrDraftNotFound = errors.New("draft not found")

type Draft struct {
	ID int64
	// AccountConfigID is the stable ID of the owning [[account]] block. Name and
	// user are kept for display and as the fallback for rows written before this
	// column existed; on their own they orphaned every draft when an account was
	// renamed.
	AccountConfigID string
	AccountName     string
	AccountUser     string
	AccountIndex    int
	SenderFrom      string
	PGPSign         bool
	PGPEncrypt      bool
	Format          string // "html" or "plain"; empty takes the account's
	MailboxID       int64
	RemoteUID       uint32
	RemoteMessageID string
	To              string
	CC              string
	BCC             string
	Subject         string
	BodyText        string
	InReplyTo       string
	References      string
	CreatedAt       time.Time
	UpdatedAt       time.Time
	LastRemoteSync  time.Time
	Dirty           bool
	Attachments     []DraftAttachment
}

type DraftAttachment struct {
	ID          int64
	DraftID     int64
	Filename    string
	Path        string
	ContentType string
	Data        []byte
	Size        int64
	Position    int
}

func (db *DB) SaveDraft(d Draft) (int64, error) {
	tx, err := db.Begin()
	if err != nil {
		return 0, err
	}
	defer tx.Rollback() //nolint:errcheck
	id, err := saveDraft(tx, d)
	if err != nil {
		return 0, err
	}
	if err := tx.Commit(); err != nil {
		return 0, err
	}
	return id, nil
}

func saveDraft(tx *sql.Tx, d Draft) (int64, error) {
	now := time.Now()
	if d.UpdatedAt.IsZero() {
		d.UpdatedAt = now
	}
	dirty := 0
	if d.Dirty {
		dirty = 1
	}
	createdAt := int64(0)
	if !d.CreatedAt.IsZero() {
		createdAt = d.CreatedAt.Unix()
	}
	updatedAt := d.UpdatedAt.Unix()
	lastRemoteSync := int64(0)
	if !d.LastRemoteSync.IsZero() {
		lastRemoteSync = d.LastRemoteSync.Unix()
	}

	id := d.ID
	if id == 0 {
		if createdAt == 0 {
			createdAt = now.Unix()
		}
		res, err := tx.Exec(`
			INSERT INTO drafts
				(account_config_id, account_name, account_user, account_index, mailbox_id, remote_uid, remote_message_id,
				 to_addr, cc_addr, bcc_addr, subject, body_text, in_reply_to, references_text, sender_from, pgp_sign, pgp_encrypt, format,
				 created_at, updated_at, last_remote_sync, dirty)
			VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`,
			d.AccountConfigID, d.AccountName, d.AccountUser, d.AccountIndex, d.MailboxID, d.RemoteUID, d.RemoteMessageID,
			d.To, d.CC, d.BCC, d.Subject, d.BodyText, d.InReplyTo, d.References, d.SenderFrom, d.PGPSign, d.PGPEncrypt, d.Format,
			createdAt, updatedAt, lastRemoteSync, dirty)
		if err != nil {
			return 0, err
		}
		id, err = res.LastInsertId()
		if err != nil {
			return 0, err
		}
	} else {
		// Zero-valued linkage fields keep their stored values: compose autosaves
		// rebuild the draft from screen state and don't carry mailbox/remote
		// linkage or creation time — overwriting those would orphan a mirrored
		// remote draft and re-import it as a duplicate on the next sync.
		if _, err := tx.Exec(`
			UPDATE drafts SET
				account_config_id = CASE WHEN ? != '' THEN ? ELSE account_config_id END,
				account_name = ?, account_user = ?, account_index = ?,
				mailbox_id = CASE WHEN ? != 0 THEN ? ELSE mailbox_id END,
				remote_uid = CASE WHEN ? != 0 THEN ? ELSE remote_uid END,
				remote_message_id = CASE WHEN ? != '' THEN ? ELSE remote_message_id END,
				to_addr = ?, cc_addr = ?, bcc_addr = ?,
				subject = ?, body_text = ?, in_reply_to = ?, references_text = ?, sender_from = ?, pgp_sign = ?, pgp_encrypt = ?,
				format = CASE WHEN ? != '' THEN ? ELSE format END,
				created_at = CASE WHEN ? != 0 THEN ? ELSE created_at END,
				updated_at = ?,
				last_remote_sync = CASE WHEN ? != 0 THEN ? ELSE last_remote_sync END,
				dirty = ?
			WHERE id = ?`,
			d.AccountConfigID, d.AccountConfigID,
			d.AccountName, d.AccountUser, d.AccountIndex,
			d.MailboxID, d.MailboxID,
			d.RemoteUID, d.RemoteUID,
			d.RemoteMessageID, d.RemoteMessageID,
			d.To, d.CC, d.BCC,
			d.Subject, d.BodyText, d.InReplyTo, d.References, d.SenderFrom, d.PGPSign, d.PGPEncrypt,
			d.Format, d.Format,
			createdAt, createdAt,
			updatedAt,
			lastRemoteSync, lastRemoteSync,
			dirty, id); err != nil {
			return 0, err
		}
	}

	if _, err := tx.Exec(`DELETE FROM draft_attachments WHERE draft_id = ?`, id); err != nil {
		return 0, err
	}
	for i, a := range d.Attachments {
		pos := a.Position
		if pos == 0 {
			pos = i
		}
		size := a.Size
		if size == 0 {
			size = int64(len(a.Data))
		}
		if _, err := tx.Exec(`
			INSERT INTO draft_attachments
				(draft_id, filename, path, content_type, data, size, position)
			VALUES (?, ?, ?, ?, ?, ?, ?)`,
			id, a.Filename, a.Path, a.ContentType, a.Data, size, pos); err != nil {
			return 0, err
		}
	}

	return id, nil
}

func (db *DB) GetDraft(id int64) (Draft, error) {
	row := db.QueryRow(`
		SELECT id, account_config_id, account_name, account_user, account_index, mailbox_id, remote_uid, remote_message_id,
		       to_addr, cc_addr, bcc_addr, subject, body_text, in_reply_to, references_text, sender_from, pgp_sign, pgp_encrypt, format,
		       created_at, updated_at, last_remote_sync, dirty
		FROM drafts WHERE id = ?`, id)
	d, err := scanDraft(row)
	if err != nil {
		return Draft{}, err
	}
	attachments, err := db.ListDraftAttachments(id)
	if err != nil {
		return Draft{}, err
	}
	d.Attachments = attachments
	return d, nil
}

// draftOwnerClause matches a draft to its account. It prefers the stable config
// ID and falls back to the legacy (name, user) pair only for rows that have no
// ID stamped — so renaming an account no longer hides its drafts.
const draftOwnerClause = `((account_config_id != '' AND account_config_id = ?)
		 OR (account_config_id = '' AND account_name = ? AND account_user = ?))`

func (db *DB) ListDrafts(accountConfigID, accountName, accountUser string) ([]Draft, error) {
	rows, err := db.Query(`
		SELECT id, account_config_id, account_name, account_user, account_index, mailbox_id, remote_uid, remote_message_id,
		       to_addr, cc_addr, bcc_addr, subject, body_text, in_reply_to, references_text, sender_from, pgp_sign, pgp_encrypt, format,
		       created_at, updated_at, last_remote_sync, dirty
		FROM drafts
		WHERE `+draftOwnerClause+`
          AND NOT EXISTS (SELECT 1 FROM outbox o WHERE o.draft_id=drafts.id)
		ORDER BY updated_at DESC, id DESC`, accountConfigID, accountName, accountUser)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var drafts []Draft
	for rows.Next() {
		d, err := scanDraft(rows)
		if err != nil {
			return nil, err
		}
		drafts = append(drafts, d)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	if err := rows.Close(); err != nil {
		return nil, err
	}
	for i := range drafts {
		attachments, err := db.ListDraftAttachments(drafts[i].ID)
		if err != nil {
			return nil, err
		}
		drafts[i].Attachments = attachments
	}
	return drafts, nil
}

func (db *DB) ListDraftAttachments(draftID int64) ([]DraftAttachment, error) {
	rows, err := db.Query(`
		SELECT id, draft_id, filename, path, content_type, data, size, position
		FROM draft_attachments WHERE draft_id = ? ORDER BY position, id`, draftID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var out []DraftAttachment
	for rows.Next() {
		var a DraftAttachment
		if err := rows.Scan(&a.ID, &a.DraftID, &a.Filename, &a.Path, &a.ContentType, &a.Data, &a.Size, &a.Position); err != nil {
			return nil, err
		}
		out = append(out, a)
	}
	return out, rows.Err()
}

func (db *DB) DeleteDraft(id int64) error {
	_, err := db.Exec(`DELETE FROM drafts WHERE id = ?`, id)
	return err
}

func (db *DB) MarkDraftRemoteSynced(id int64, mailboxID int64, uid uint32, messageID string) error {
	_, err := db.Exec(`
		UPDATE drafts
		SET mailbox_id = ?, remote_uid = ?, remote_message_id = ?, last_remote_sync = ?, dirty = 0
		WHERE id = ?`, mailboxID, uid, messageID, time.Now().Unix(), id)
	return err
}

// MarkDraftPushed records that a draft's text was uploaded to the server as mailboxID/uid with
// messageID. The draft stays dirty when it was edited again after the upload began (its updated_at
// no longer equals pushedUpdatedAt), so the newer edit is uploaded next time.
func (db *DB) MarkDraftPushed(id, mailboxID int64, uid uint32, messageID string, pushedUpdatedAt time.Time) error {
	_, err := db.Exec(`
		UPDATE drafts
		SET mailbox_id = ?, remote_uid = ?, remote_message_id = ?, last_remote_sync = ?,
		    dirty = CASE WHEN updated_at = ? THEN 0 ELSE dirty END
		WHERE id = ?`, mailboxID, uid, messageID, time.Now().Unix(), pushedUpdatedAt.Unix(), id)
	return err
}

// DraftRemoteCopyCached reports whether the server copy a draft points at is still in the cached
// folder. A draft that points at a copy the last sync no longer saw was deleted elsewhere (another
// device, webmail), and must not be uploaded again on its own.
func (db *DB) DraftRemoteCopyCached(d Draft) (bool, error) {
	var n int
	err := db.QueryRow(`SELECT COUNT(*) FROM messages WHERE mailbox_id = ? AND uid = ?`, d.MailboxID, d.RemoteUID).Scan(&n)
	return n > 0, err
}

// DraftQueued reports whether a draft is already queued for sending. Such a draft belongs to the
// Outbox now and is not uploaded as a draft.
func (db *DB) DraftQueued(id int64) (bool, error) {
	var n int
	err := db.QueryRow(`SELECT COUNT(*) FROM outbox WHERE draft_id = ?`, id).Scan(&n)
	return n > 0, err
}

func (db *DB) DraftCount(accountConfigID, accountName, accountUser string) (int64, error) {
	var n int64
	err := db.QueryRow(`SELECT COUNT(*) FROM drafts WHERE `+draftOwnerClause+`
  AND NOT EXISTS (SELECT 1 FROM outbox o WHERE o.draft_id=drafts.id)`,
		accountConfigID, accountName, accountUser).Scan(&n)
	return n, err
}

// MigrateDraftAccountConfigIDs backfills account_config_id on drafts and outbox
// rows written before the column existed, matching the legacy (name, user) pair.
// An ambiguous pair is left blank; the fallback in draftOwnerClause still finds
// those rows.
func (db *DB) MigrateDraftAccountConfigIDs(links []DraftAccountLink) error {
	type legacyIdentity struct{ name, user string }
	counts := make(map[legacyIdentity]int, len(links))
	for _, l := range links {
		if l.ConfigID != "" && l.Name != "" {
			counts[legacyIdentity{l.Name, l.User}]++
		}
	}
	for _, l := range links {
		if l.ConfigID == "" || l.Name == "" {
			continue
		}
		if counts[legacyIdentity{l.Name, l.User}] != 1 {
			continue
		}
		for _, table := range []string{"drafts", "outbox"} {
			if _, err := db.Exec(`UPDATE `+table+` SET account_config_id = ?
				WHERE account_config_id = '' AND account_name = ? AND account_user = ?`,
				l.ConfigID, l.Name, l.User); err != nil {
				return err
			}
		}
	}
	return nil
}

// DraftAccountLink maps a config account's stable ID to the (name, user) pair
// that older builds stored on its drafts and outbox rows.
type DraftAccountLink struct {
	ConfigID string
	Name     string
	User     string
}

// ImportRemoteDraft inserts a server-side draft as a local mirror, keyed by
// (mailbox_id, remote_uid). INSERT OR IGNORE + the unique index makes this a
// no-op when the mirror already exists, so concurrent imports (e.g. an auto-sync
// racing a manual sync) can't create duplicates. Attachments are imported in the
// same transaction; existing mirrors and local edits are left untouched.
func (db *DB) ImportRemoteDraft(d Draft) error {
	if d.RemoteUID == 0 {
		return fmt.Errorf("import remote draft: missing remote uid")
	}
	createdAt := int64(0)
	if !d.CreatedAt.IsZero() {
		createdAt = d.CreatedAt.Unix()
	}
	updatedAt := createdAt
	if !d.UpdatedAt.IsZero() {
		updatedAt = d.UpdatedAt.Unix()
	}
	lastRemoteSync := int64(0)
	if !d.LastRemoteSync.IsZero() {
		lastRemoteSync = d.LastRemoteSync.Unix()
	}
	tx, err := db.Begin()
	if err != nil {
		return err
	}
	defer tx.Rollback() //nolint:errcheck
	res, err := tx.Exec(`
		INSERT OR IGNORE INTO drafts
			(account_config_id, account_name, account_user, account_index, mailbox_id, remote_uid, remote_message_id,
			 to_addr, cc_addr, bcc_addr, subject, body_text, in_reply_to, references_text,
			 created_at, updated_at, last_remote_sync, dirty)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, 0)`,
		d.AccountConfigID, d.AccountName, d.AccountUser, d.AccountIndex, d.MailboxID, d.RemoteUID, d.RemoteMessageID,
		d.To, d.CC, d.BCC, d.Subject, d.BodyText, d.InReplyTo, d.References,
		createdAt, updatedAt, lastRemoteSync)
	if err != nil {
		return err
	}
	inserted, err := res.RowsAffected()
	if err != nil {
		return err
	}
	if inserted > 0 {
		id, err := res.LastInsertId()
		if err != nil {
			return err
		}
		for i, a := range d.Attachments {
			size := a.Size
			if size == 0 {
				size = int64(len(a.Data))
			}
			if _, err := tx.Exec(`INSERT INTO draft_attachments
                (draft_id, filename, path, content_type, data, size, position)
                VALUES (?, ?, ?, ?, ?, ?, ?)`, id, a.Filename, a.Path, a.ContentType, a.Data, size, i); err != nil {
				return err
			}
		}
	}
	return tx.Commit()
}

// UnmirroredDraftMessageCount counts messages in a drafts mailbox that have not
// been imported into the drafts table yet, so sidebar counts stay accurate
// without double-counting mirrored drafts.
func (db *DB) UnmirroredDraftMessageCount(mailboxID int64) (int64, error) {
	var n int64
	err := db.QueryRow(`
		SELECT COUNT(1) FROM messages m
		WHERE m.mailbox_id = ?
		  AND NOT EXISTS (
			SELECT 1 FROM drafts d
			WHERE (d.remote_message_id != '' AND d.remote_message_id = m.message_id)
			   OR (d.mailbox_id = m.mailbox_id AND d.remote_uid != 0 AND d.remote_uid = m.uid)
		  )`, mailboxID).Scan(&n)
	return n, err
}

// DeleteMessageByUID removes the messages-table mirror of a remote draft (with
// its resync tombstone, via DeleteMessage). No-op when no such row exists.
func (db *DB) DeleteMessageByUID(mailboxID int64, uid uint32) error {
	var id int64
	err := db.QueryRow(`SELECT id FROM messages WHERE mailbox_id = ? AND uid = ?`, mailboxID, uid).Scan(&id)
	if err == sql.ErrNoRows {
		return nil
	}
	if err != nil {
		return err
	}
	return db.DeleteMessage(id)
}

type draftScanner interface {
	Scan(dest ...any) error
}

func scanDraft(row draftScanner) (Draft, error) {
	var d Draft
	var createdAt, updatedAt, lastRemoteSync int64
	var dirty int
	if err := row.Scan(
		&d.ID, &d.AccountConfigID, &d.AccountName, &d.AccountUser, &d.AccountIndex, &d.MailboxID, &d.RemoteUID, &d.RemoteMessageID,
		&d.To, &d.CC, &d.BCC, &d.Subject, &d.BodyText, &d.InReplyTo, &d.References, &d.SenderFrom, &d.PGPSign, &d.PGPEncrypt, &d.Format,
		&createdAt, &updatedAt, &lastRemoteSync, &dirty,
	); err != nil {
		if err == sql.ErrNoRows {
			return Draft{}, ErrDraftNotFound
		}
		return Draft{}, err
	}
	if createdAt > 0 {
		d.CreatedAt = time.Unix(createdAt, 0)
	}
	if updatedAt > 0 {
		d.UpdatedAt = time.Unix(updatedAt, 0)
	}
	if lastRemoteSync > 0 {
		d.LastRemoteSync = time.Unix(lastRemoteSync, 0)
	}
	d.Dirty = dirty != 0
	return d, nil
}

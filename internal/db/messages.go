package db

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"strings"
	"time"
	"unicode"

	"github.com/allisonhere/tidemail/internal/bodytext"
	"github.com/allisonhere/tidemail/internal/mailtag"
)

type Message struct {
	ID              int64
	MailboxID       int64
	UID             uint32
	MessageID       string
	InReplyTo       string
	References      string
	Subject         string
	From            string
	To              string
	CC              string
	ReplyTo         string
	Date            time.Time
	BodyText        string
	BodyHTML        string
	Summary         string
	Flags           []string
	Read            bool
	Starred         bool
	HasAttachment   bool
	Headers         string       // auth-related headers parsed from MIME
	RawHeaders      string       // cached header block, when available
	Tags            []string     // transient: tag identities for filter matching, set by filter.LoadTags
	AttachmentData  []Attachment // transient, not stored in messages table
	AccountName     string       // transient, populated for cross-mailbox search results
	AccountConfigID string
	MailboxRawName  string
	MailboxName     string // transient, populated for cross-mailbox search results
}

func (db *DB) ListMessages(mailboxID int64) ([]Message, error) {
	return db.ListMessagesContext(context.Background(), mailboxID)
}

// ListMessagesContext is ListMessages, stopped when ctx is done.
func (db *DB) ListMessagesContext(ctx context.Context, mailboxID int64) ([]Message, error) {
	rows, err := db.QueryContext(ctx, `
		SELECT id, mailbox_id, uid, message_id, in_reply_to, references_text, subject, from_addr, to_addr, cc_addr,
		       reply_to, date, body_text, body_html, summary,		flags, read, starred, has_attachment, headers
		FROM messages WHERE mailbox_id = ?
		ORDER BY date DESC, id DESC`, mailboxID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	return scanMessages(rows)
}

func (db *DB) ListMessagesUnreadFirst(mailboxID int64) ([]Message, error) {
	return db.ListMessagesUnreadFirstContext(context.Background(), mailboxID)
}

// ListMessagesUnreadFirstContext is ListMessagesUnreadFirst, stopped when ctx is done.
func (db *DB) ListMessagesUnreadFirstContext(ctx context.Context, mailboxID int64) ([]Message, error) {
	rows, err := db.QueryContext(ctx, `
		SELECT id, mailbox_id, uid, message_id, in_reply_to, references_text, subject, from_addr, to_addr, cc_addr,
		       reply_to, date, body_text, body_html, summary,		flags, read, starred, has_attachment, headers
		FROM messages WHERE mailbox_id = ?
		ORDER BY read ASC, date DESC, id DESC`, mailboxID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	return scanMessages(rows)
}

func (db *DB) CountMessages(mailboxID int64) (int64, error) {
	var n int64
	err := db.QueryRow(`SELECT COUNT(*) FROM messages WHERE mailbox_id = ?`, mailboxID).Scan(&n)
	return n, err
}

// OldestMessageUID returns the lowest UID cached for a mailbox, which is the
// cursor for paging further back into server history. Returns 0 when nothing is
// cached yet — there is no history to page past until the first sync lands.
func (db *DB) OldestMessageUID(mailboxID int64) (uint32, error) {
	var uid sql.NullInt64
	err := db.QueryRow(`SELECT MIN(uid) FROM messages WHERE mailbox_id = ? AND search_only = 0`, mailboxID).Scan(&uid)
	if err != nil {
		return 0, err
	}
	if !uid.Valid || uid.Int64 < 0 {
		return 0, nil
	}
	return uint32(uid.Int64), nil
}

func (db *DB) ListUnreadMessages(mailboxID int64) ([]Message, error) {
	rows, err := db.Query(`
		SELECT id, mailbox_id, uid, message_id, in_reply_to, references_text, subject, from_addr, to_addr, cc_addr,
		       reply_to, date, body_text, body_html, summary,		flags, read, starred, has_attachment, headers
		FROM messages WHERE mailbox_id = ? AND read = 0
		ORDER BY date DESC, id DESC`, mailboxID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	return scanMessages(rows)
}

// inboxMailboxPredicate selects inbox mailboxes (joined as mailboxes) across
// accounts, plus folders the user included in the Unified Inbox
// (mailbox_prefs.unified). Unified Inbox, Needs You (attention.go), CLI
// messages list (message_scope.go) and ListAllMailboxes share it.
const inboxMailboxPredicate = `(
			lower(mailboxes.name) = 'inbox'
			OR (mailboxes.delimiter != '' AND lower(mailboxes.display_name) = 'inbox')
			OR instr(lower(mailboxes.flags), '\inbox') > 0
			OR EXISTS (SELECT 1 FROM mailbox_prefs p
				WHERE p.account_id = mailboxes.account_id AND p.name = mailboxes.name AND p.unified = 1)
		)`

// messageColumns is the column list scanMessages reads, qualified by table.
const messageColumns = `messages.id, messages.mailbox_id, messages.uid, messages.message_id,
		       messages.in_reply_to, messages.references_text, messages.subject, messages.from_addr, messages.to_addr, messages.cc_addr,
		       messages.reply_to, messages.date, messages.body_text, messages.body_html,
		       messages.summary, messages.flags, messages.read, messages.starred, messages.has_attachment, messages.headers`

func (db *DB) ListUnifiedInbox(unreadOnly bool) ([]Message, error) {
	return db.ListUnifiedInboxContext(context.Background(), unreadOnly)
}

// ListUnifiedInboxContext is ListUnifiedInbox, stopped when ctx is done.
func (db *DB) ListUnifiedInboxContext(ctx context.Context, unreadOnly bool) ([]Message, error) {
	readClause := ""
	if unreadOnly {
		readClause = " AND messages.read = 0"
	}
	rows, err := db.QueryContext(ctx, `
		SELECT messages.id, messages.mailbox_id, messages.uid, messages.message_id,
		       messages.in_reply_to, messages.references_text, messages.subject, messages.from_addr, messages.to_addr, messages.cc_addr,
		       messages.reply_to, messages.date, messages.body_text, messages.body_html,
		       messages.summary, messages.flags, messages.read, messages.starred, messages.has_attachment, messages.headers
		FROM messages
		JOIN mailboxes ON mailboxes.id = messages.mailbox_id
		WHERE `+inboxMailboxPredicate+readClause+`
		ORDER BY messages.date DESC, messages.id DESC`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	return scanMessages(rows)
}

func (db *DB) ListUnifiedInboxUnreadFirst(unreadOnly bool) ([]Message, error) {
	return db.ListUnifiedInboxUnreadFirstContext(context.Background(), unreadOnly)
}

// ListUnifiedInboxUnreadFirstContext is ListUnifiedInboxUnreadFirst, stopped when ctx is done.
func (db *DB) ListUnifiedInboxUnreadFirstContext(ctx context.Context, unreadOnly bool) ([]Message, error) {
	readClause := ""
	if unreadOnly {
		readClause = " AND messages.read = 0"
	}
	rows, err := db.QueryContext(ctx, `
		SELECT messages.id, messages.mailbox_id, messages.uid, messages.message_id,
		       messages.in_reply_to, messages.references_text, messages.subject, messages.from_addr, messages.to_addr, messages.cc_addr,
		       messages.reply_to, messages.date, messages.body_text, messages.body_html,
		       messages.summary, messages.flags, messages.read, messages.starred, messages.has_attachment, messages.headers
		FROM messages
		JOIN mailboxes ON mailboxes.id = messages.mailbox_id
		WHERE `+inboxMailboxPredicate+readClause+`
		ORDER BY messages.read ASC, messages.date DESC, messages.id DESC`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	return scanMessages(rows)
}

// SearchAllMessages searches every cached message. Words match subject,
// sender, recipients, and body (full-text, the last word as a prefix);
// "#tag" terms match the tags shown on rows (see search_tags.go). Both kinds
// may be combined.
func (db *DB) SearchAllMessages(query string, unreadFirst bool) ([]Message, error) {
	messages, _, err := db.searchAllMessages(query, unreadFirst, false, -1, 0, searchInteractive)
	return messages, err
}

// SearchAllMessagesPage is a page of SearchAllMessages, in the interactive
// search grammar.
func (db *DB) SearchAllMessagesPage(query string, unreadOnly bool, limit, offset int) ([]Message, int, error) {
	return db.searchAllMessages(query, false, unreadOnly, limit, offset, searchInteractive)
}

func (db *DB) searchAllMessages(query string, unreadFirst, unreadOnly bool, limit, offset int, mode searchMode) ([]Message, int, error) {
	return db.searchScopedMessages(query, unreadFirst, unreadOnly, limit, offset, nil, false, mode)
}

func (db *DB) searchScopedMessages(query string, unreadFirst, unreadOnly bool, limit, offset int, scope *MessageScope, inbox bool, mode searchMode) ([]Message, int, error) {
	var terms SearchTerms
	var textMatch string
	if mode != searchInteractive {
		var words []string
		terms, words = parseSearch(query, mode)
		textMatch = cliFTSQuery(words, mode == searchCLI && !terms.LastIsField)
	} else {
		terms = ParseSearch(query)
		textMatch = ftsQueryPrefix(terms.Text, !terms.LastIsField)
	}
	if textMatch != "" && scope != nil && scope.MetadataOnly {
		textMatch = "{subject from_addr to_addr cc_addr} : (" + textMatch + ")"
	}
	match := searchMatch(terms, textMatch)
	if scope == nil && match == "" && len(terms.Tags) == 0 {
		return nil, 0, nil
	}
	const columns = `messages.id, messages.mailbox_id, messages.uid, messages.message_id,
		       messages.in_reply_to, messages.references_text, messages.subject, messages.from_addr, messages.to_addr, messages.cc_addr,
		       messages.reply_to, messages.date, messages.body_text, messages.body_html, messages.summary,
		       messages.flags, messages.read, messages.starred, messages.has_attachment, messages.headers,
		       accounts.config_id, mailboxes.name, accounts.name, CASE WHEN mailboxes.delimiter = '' THEN mailboxes.name ELSE COALESCE(NULLIF(mailboxes.display_name, ''), mailboxes.name) END`
	const joins = `
		JOIN mailboxes ON mailboxes.id = messages.mailbox_id
		JOIN accounts ON accounts.id = mailboxes.account_id`
	var where []string
	var args []any
	from := "messages"
	orderBy := "messages.date DESC, messages.id DESC"
	if match != "" {
		from = "messages_fts JOIN messages ON messages.id = messages_fts.rowid"
		where = append(where, "messages_fts MATCH ?")
		args = append(args, match)
		orderBy = "bm25(messages_fts), " + orderBy
	}
	// FTS phrases match a token run anywhere, so a complete address also needs
	// an end-anchored check or to:work@example.com finds work@example.com.au.
	for _, f := range terms.Fields {
		if expr, exactArgs := exactAddressWhere(f); expr != "" {
			where = append(where, expr)
			args = append(args, exactArgs...)
		}
	}
	if len(terms.Tags) > 0 {
		expr, tagArgs := tagsWhere(terms.Tags)
		where = append(where, expr)
		args = append(args, tagArgs...)
	}
	if unreadOnly {
		where = append(where, "messages.read = 0")
	}
	if scope != nil {
		if scope.Sort == "date" || (scope.Sort == "" && (inbox || scope.AccountID != "" || len(scope.Mailboxes) > 0)) {
			orderBy = "messages.date DESC, messages.id DESC"
		}
		expr, scopeArgs := scope.where(inbox)
		where = append(where, expr)
		args = append(args, scopeArgs...)
	}
	if unreadFirst {
		orderBy = "messages.read ASC, " + orderBy
	}
	clause := from + joins + ` WHERE ` + strings.Join(where, " AND ")
	if scope != nil && scope.Dedupe {
		original := clause
		clause += " AND messages.id IN (SELECT MIN(messages.id) FROM " + original + " GROUP BY " + messageKeySQL + ")"
		args = append(args, append([]any(nil), args...)...)
	}
	total := 0
	if limit >= 0 {
		if err := db.QueryRow("SELECT COUNT(*) FROM "+clause, args...).Scan(&total); err != nil {
			return nil, 0, err
		}
	}
	sqlQuery := `SELECT ` + columns + ` FROM ` + clause + ` ORDER BY ` + orderBy
	if limit >= 0 {
		sqlQuery += " LIMIT ? OFFSET ?"
		args = append(args, limit, offset)
	}
	rows, err := db.Query(sqlQuery, args...)
	if err != nil {
		return nil, 0, err
	}
	defer rows.Close()
	messages, err := scanMessagesWithContext(rows)
	return messages, total, err
}

func (db *DB) GetMessage(id int64) (Message, error) {
	var m Message
	var flagsJSON string
	var dateUnix int64
	var read, starred, att int
	err := db.QueryRow(`
		SELECT id, mailbox_id, uid, message_id, in_reply_to, references_text, subject, from_addr, to_addr, cc_addr,
		       reply_to, date, body_text, body_html, summary,		flags, read, starred, has_attachment, headers, raw_headers
		FROM messages WHERE id = ?`, id).
		Scan(&m.ID, &m.MailboxID, &m.UID, &m.MessageID, &m.InReplyTo, &m.References, &m.Subject,
			&m.From, &m.To, &m.CC, &m.ReplyTo, &dateUnix,
			&m.BodyText, &m.BodyHTML, &m.Summary, &flagsJSON, &read, &starred, &att,
			&m.Headers, &m.RawHeaders)
	if err != nil {
		return Message{}, err
	}
	json.Unmarshal([]byte(flagsJSON), &m.Flags) //nolint:errcheck
	if dateUnix > 0 {
		m.Date = time.Unix(dateUnix, 0)
	}
	m.Read = read != 0
	m.Starred = starred != 0
	m.HasAttachment = att != 0
	return m, nil
}

func (db *DB) UpsertMessage(m Message) error {
	// One transaction: a failure part-way must not leave the row stored with
	// its old attachments gone, because the known-UID filter would then never
	// refetch it.
	tx, err := db.Begin()
	if err != nil {
		return err
	}
	defer tx.Rollback() //nolint:errcheck
	if err := upsertMessageTx(tx, m); err != nil {
		return err
	}
	return tx.Commit()
}

func upsertMessageTx(tx *sql.Tx, m Message) error {
	flagsJSON, _ := json.Marshal(m.Flags)
	read := 0
	if m.Read {
		read = 1
	}
	att := 0
	if m.HasAttachment {
		att = 1
	}
	var dateUnix int64
	if !m.Date.IsZero() {
		dateUnix = m.Date.Unix()
	}
	starred := 0
	if m.Starred {
		starred = 1
	}
	_, err := tx.Exec(`
		INSERT INTO messages
			(mailbox_id, uid, message_id, in_reply_to, references_text, subject, from_addr, to_addr, cc_addr,
			 reply_to, date, body_text, body_html, summary, flags, read, starred, has_attachment, headers, raw_headers)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)
		ON CONFLICT(mailbox_id, uid) DO UPDATE SET
			search_only     = 0,
			message_id     = excluded.message_id,
			in_reply_to    = excluded.in_reply_to,
			references_text = excluded.references_text,
			subject        = excluded.subject,
			from_addr      = excluded.from_addr,
			to_addr        = excluded.to_addr,
			cc_addr        = excluded.cc_addr,
			reply_to       = excluded.reply_to,
			date           = excluded.date,
			body_text      = CASE WHEN excluded.body_text != '' THEN excluded.body_text ELSE body_text END,
			body_html      = CASE WHEN excluded.body_html != '' THEN excluded.body_html ELSE body_html END,
			flags          = excluded.flags,
			starred        = excluded.starred,
			has_attachment = excluded.has_attachment,
			headers        = CASE WHEN excluded.headers != '' THEN excluded.headers ELSE headers END,
			raw_headers    = CASE WHEN excluded.raw_headers != '' THEN excluded.raw_headers ELSE raw_headers END
	`, m.MailboxID, m.UID, m.MessageID, m.InReplyTo, m.References, m.Subject, m.From, m.To, m.CC,
		m.ReplyTo, dateUnix, m.BodyText, m.BodyHTML, m.Summary,
		string(flagsJSON), read, starred, att, m.Headers, m.RawHeaders)
	if err != nil {
		return err
	}

	if len(mailtag.Keywords(m.Flags)) > 0 {
		if err := applyServerFlagsTx(tx, m.MailboxID, map[uint32][]string{m.UID: m.Flags}); err != nil {
			return err
		}
	}

	msgID := m.ID
	if msgID == 0 {
		if err := tx.QueryRow(`SELECT id FROM messages WHERE mailbox_id = ? AND uid = ?`, m.MailboxID, m.UID).Scan(&msgID); err != nil {
			return err
		}
	}
	if err := upsertMessageFTS(tx, msgID); err != nil {
		return err
	}

	// Save attachments if any
	if len(m.AttachmentData) > 0 {
		// Get the message ID (works with INSERT or ON CONFLICT UPDATE)
		if msgID != 0 {
			// Delete old attachments and re-insert
			if delErr := deleteAttachmentsForMessage(tx, msgID); delErr != nil {
				return delErr
			}
			for _, a := range m.AttachmentData {
				if _, err := saveAttachment(tx, msgID, a); err != nil {
					return err
				}
			}
		}
	}

	return nil
}

func (db *DB) MessageDeletedLocally(mailboxID int64, uid uint32, messageID string) (bool, error) {
	return messageDeletedLocally(db, mailboxID, uid, messageID)
}

func messageDeletedLocally(q interface{ QueryRow(string, ...any) *sql.Row }, mailboxID int64, uid uint32, messageID string) (bool, error) {
	var n int
	messageID = strings.TrimSpace(messageID)
	if messageID != "" {
		err := q.QueryRow(`
			SELECT COUNT(1)
			FROM deleted_messages
			WHERE mailbox_id = ?
			  AND message_id != ''
			  AND message_id = ?`,
			mailboxID, messageID).Scan(&n)
		return n > 0, err
	}
	err := q.QueryRow(`
		SELECT COUNT(1)
		FROM deleted_messages
		WHERE mailbox_id = ?
		  AND uid != 0
		  AND uid = ?
		  AND message_id = ''`,
		mailboxID, uid).Scan(&n)
	return n > 0, err
}

func (db *DB) PruneDeletedMessageTombstones() error {
	cutoff := time.Now().Add(-90 * 24 * time.Hour).Unix()
	_, err := db.Exec(`DELETE FROM deleted_messages WHERE deleted_at != 0 AND deleted_at < ?`, cutoff)
	return err
}

// MessageExists reports whether a message with the given mailbox/uid is already
// stored. Used to distinguish genuinely-new mail from re-fetches: IMAP SINCE is
// date-granular, so a poll re-downloads messages we already hold. A row that
// only server search has cached doesn't count: sync hasn't seen it yet.
func (db *DB) MessageExists(mailboxID int64, uid uint32) (bool, error) {
	var n int
	err := db.QueryRow(`SELECT COUNT(1) FROM messages WHERE mailbox_id = ? AND uid = ? AND search_only = 0`, mailboxID, uid).Scan(&n)
	return n > 0, err
}

func (db *DB) MarkRead(id int64, read bool) error {
	v := 0
	if read {
		v = 1
	}
	_, err := db.Exec(`UPDATE messages SET read = ? WHERE id = ?`, v, id)
	return err
}

// MarkReadBatch applies read and unread IDs in one transaction. Empty slices
// are ignored so callers can preserve per-message toggle behavior in a batch.
func (db *DB) MarkReadBatch(readIDs, unreadIDs []int64) error {
	if len(readIDs) == 0 && len(unreadIDs) == 0 {
		return nil
	}
	tx, err := db.Begin()
	if err != nil {
		return fmt.Errorf("begin mark-read batch: %w", err)
	}
	defer tx.Rollback() //nolint:errcheck
	for _, batch := range []struct {
		ids   []int64
		value int
	}{{readIDs, 1}, {unreadIDs, 0}} {
		for start := 0; start < len(batch.ids); start += 500 {
			end := min(start+500, len(batch.ids))
			ids := batch.ids[start:end]
			placeholders := strings.TrimSuffix(strings.Repeat("?,", len(ids)), ",")
			args := make([]any, 1, len(ids)+1)
			args[0] = batch.value
			for _, id := range ids {
				args = append(args, id)
			}
			query := `UPDATE messages SET read = ? WHERE id IN (` + placeholders + `)`
			if _, err := tx.Exec(query, args...); err != nil {
				return fmt.Errorf("update mark-read batch: %w", err)
			}
		}
	}
	if err := tx.Commit(); err != nil {
		return fmt.Errorf("commit mark-read batch: %w", err)
	}
	return nil
}

// UnreadMessageIDs reports which of ids still exist and are unread. IDs that
// are missing or read are simply absent from the result.
func (db *DB) UnreadMessageIDs(ids []int64) (map[int64]bool, error) {
	unread := make(map[int64]bool)
	for start := 0; start < len(ids); start += 500 {
		chunk := ids[start:min(start+500, len(ids))]
		placeholders := strings.TrimSuffix(strings.Repeat("?,", len(chunk)), ",")
		args := make([]any, 0, len(chunk))
		for _, id := range chunk {
			args = append(args, id)
		}
		if err := func() error {
			rows, err := db.Query(`SELECT id FROM messages WHERE read = 0 AND id IN (`+placeholders+`)`, args...)
			if err != nil {
				return fmt.Errorf("query unread messages: %w", err)
			}
			defer rows.Close()
			for rows.Next() {
				var id int64
				if err := rows.Scan(&id); err != nil {
					return fmt.Errorf("scan unread message: %w", err)
				}
				unread[id] = true
			}
			if err := rows.Err(); err != nil {
				return fmt.Errorf("read unread messages: %w", err)
			}
			return nil
		}(); err != nil {
			return nil, err
		}
	}
	return unread, nil
}

func (db *DB) MarkStarred(id int64, starred bool) error {
	v := 0
	if starred {
		v = 1
	}
	_, err := db.Exec(`UPDATE messages SET starred = ? WHERE id = ?`, v, id)
	return err
}

func (db *DB) MarkAllRead(mailboxID int64) error {
	tx, err := db.Begin()
	if err != nil {
		return err
	}
	defer tx.Rollback() //nolint:errcheck
	if _, err := tx.Exec(`UPDATE messages SET read = 1 WHERE mailbox_id = ? AND read = 0`, mailboxID); err != nil {
		return err
	}
	if _, err := tx.Exec(`UPDATE mailboxes SET unread_count = 0 WHERE id = ?`, mailboxID); err != nil {
		return err
	}
	return tx.Commit()
}

func (db *DB) SaveSummary(id int64, summary string) error {
	_, err := db.Exec(`UPDATE messages SET summary = ? WHERE id = ?`, summary, id)
	return err
}

// ErrMessageNotFound is returned when a cached message row no longer exists,
// for example because another TideMail instance already removed it.
var ErrMessageNotFound = errors.New("message not found")

func (db *DB) DeleteMessage(id int64) error {
	tx, err := db.Begin()
	if err != nil {
		return err
	}
	defer tx.Rollback() //nolint:errcheck
	var mailboxID int64
	var uid uint32
	var messageID string
	if err := tx.QueryRow(`SELECT mailbox_id, uid, message_id FROM messages WHERE id = ?`, id).Scan(&mailboxID, &uid, &messageID); err != nil {
		if err == sql.ErrNoRows {
			return fmt.Errorf("delete message: message %d: %w", id, ErrMessageNotFound)
		}
		return fmt.Errorf("delete message lookup: %w", err)
	}
	if mailboxID != 0 && (uid != 0 || messageID != "") {
		_, err := tx.Exec(`
			INSERT OR IGNORE INTO deleted_messages (mailbox_id, uid, message_id, deleted_at)
			VALUES (?, ?, ?, ?)`,
			mailboxID, uid, messageID, time.Now().Unix())
		if err != nil {
			return err
		}
	}
	for _, query := range []string{`DELETE FROM attachments WHERE message_id = ?`, `DELETE FROM messages_fts WHERE rowid = ?`, `DELETE FROM messages WHERE id = ?`} {
		if _, err := tx.Exec(query, id); err != nil {
			return err
		}
	}
	return tx.Commit()
}

// MessageIDByUID returns the cached row ID of the message with uid in
// mailboxID.
func (db *DB) MessageIDByUID(mailboxID int64, uid uint32) (int64, error) {
	var id int64
	err := db.QueryRow(`SELECT id FROM messages WHERE mailbox_id = ? AND uid = ?`, mailboxID, uid).Scan(&id)
	return id, err
}

func (db *DB) MoveMessage(id, mailboxID int64) error {
	_, err := db.Exec(`UPDATE messages SET mailbox_id = ? WHERE id = ?`, mailboxID, id)
	return err
}

func (db *DB) CountUnread(mailboxID int64) (int64, error) {
	var n int64
	err := db.QueryRow(`SELECT COUNT(*) FROM messages WHERE mailbox_id = ? AND read = 0`, mailboxID).Scan(&n)
	return n, err
}

func scanMessagesWithContext(rows interface {
	Next() bool
	Scan(...any) error
	Err() error
}) ([]Message, error) {
	var msgs []Message
	for rows.Next() {
		var m Message
		var flagsJSON string
		var dateUnix int64
		var read, starred, att int
		if err := rows.Scan(
			&m.ID, &m.MailboxID, &m.UID, &m.MessageID, &m.InReplyTo, &m.References, &m.Subject,
			&m.From, &m.To, &m.CC, &m.ReplyTo, &dateUnix,
			&m.BodyText, &m.BodyHTML, &m.Summary, &flagsJSON, &read, &starred, &att,
			&m.Headers, &m.AccountConfigID, &m.MailboxRawName, &m.AccountName, &m.MailboxName,
		); err != nil {
			return nil, err
		}
		json.Unmarshal([]byte(flagsJSON), &m.Flags) //nolint:errcheck
		if dateUnix > 0 {
			m.Date = time.Unix(dateUnix, 0)
		}
		m.Read = read != 0
		m.Starred = starred != 0
		m.HasAttachment = att != 0
		msgs = append(msgs, m)
	}
	return msgs, rows.Err()
}

// searchMatch combines the free-text match expression and field operators,
// ANDed together; "" when there is nothing to match.
func searchMatch(terms SearchTerms, text string) string {
	var parts []string
	if text != "" {
		parts = append(parts, text)
	}
	for _, f := range terms.Fields {
		if !ftsIndexable(f.Value) {
			continue // nothing the tokenizer would index, e.g. "to:@"
		}
		phrase := `"` + strings.ReplaceAll(f.Value, `"`, `""`) + `"`
		if f.Prefix {
			phrase += "*"
		}
		parts = append(parts, "{"+strings.Join(f.Columns, " ")+"} : "+phrase)
	}
	return strings.Join(parts, " AND ")
}

// addressSeparators are the characters that delimit one address from the next
// (or from its display name) in a stored header value.
var addressSeparators = []string{"<", ">", ",", ";", `"`, "(", ")", "\t", "\n", "\r"}

// exactAddressWhere restricts a complete-address operator (to:a@b.com) to rows
// where that address appears as a whole address in one of the columns, not as a
// prefix of a longer one. It returns "" for terms that are not a complete
// address or that are still being typed.
func exactAddressWhere(f FieldTerm) (string, []any) {
	if f.Prefix || !completeAddress(f.Value) {
		return "", nil
	}
	want := " " + strings.ToLower(f.Value) + " "
	var exprs []string
	var args []any
	for _, col := range f.Columns {
		norm := "lower(messages." + col + ")"
		for _, sep := range addressSeparators {
			switch sep {
			case "\t", "\n", "\r":
				norm = "replace(" + norm + ", char(" + map[string]string{"\t": "9", "\n": "10", "\r": "13"}[sep] + "), ' ')"
			default:
				norm = "replace(" + norm + ", '" + sep + "', ' ')"
			}
		}
		exprs = append(exprs, "instr(' ' || "+norm+" || ' ', ?) > 0")
		args = append(args, want)
	}
	return "(" + strings.Join(exprs, " OR ") + ")", args
}

// ftsQueryPrefix turns typed words into an FTS5 MATCH expression. Terms are
// quoted, so punctuation in an address can't be read as FTS operators, and
// ANDed together. Interactive search runs on every keystroke, so the last word
// may also get the prefix operator: otherwise a half-typed word matches no token
// and results vanish until the word is finished.
func ftsQueryPrefix(query string, prefixLast bool) string {
	parts := strings.Fields(strings.TrimSpace(query))
	if len(parts) == 0 {
		return ""
	}
	quoted := make([]string, 0, len(parts))
	for _, part := range parts {
		part = strings.ReplaceAll(part, `"`, `""`)
		if part == "" {
			continue
		}
		quoted = append(quoted, `"`+part+`"`)
	}
	if len(quoted) == 0 {
		return ""
	}
	if prefixLast {
		quoted[len(quoted)-1] += "*"
	}
	return strings.Join(quoted, " AND ")
}

// ftsIndexable reports whether the FTS tokenizer would index anything in s.
func ftsIndexable(s string) bool {
	return strings.ContainsFunc(s, func(r rune) bool { return unicode.IsLetter(r) || unicode.IsDigit(r) })
}

// cliFTSQuery quotes user terms as FTS literals. A quoted phrase stays one
// unit. A trailing * makes a prefix, and prefixLast does the same for a final
// plain word. A term with nothing the tokenizer indexes, such as "-" or a lone
// "*", is left out: as an FTS phrase it would match no row and empty the
// whole search.
func cliFTSQuery(words []string, prefixLast bool) string {
	var parts []string
	for i, token := range words {
		value, prefix := strings.CutSuffix(token, "*")
		phrase := len(value) >= 2 && strings.HasPrefix(value, `"`) && strings.HasSuffix(value, `"`)
		if phrase {
			value = strings.NewReplacer(`\"`, `"`, `\\`, `\`).Replace(value[1 : len(value)-1])
		} else if prefixLast && i == len(words)-1 {
			prefix = true
		}
		if !ftsIndexable(value) {
			continue
		}
		part := `"` + strings.ReplaceAll(value, `"`, `""`) + `"`
		if prefix {
			part += "*"
		}
		parts = append(parts, part)
	}
	return strings.Join(parts, " AND ")
}

func upsertMessageFTS(x interface {
	execer
	QueryRow(string, ...any) *sql.Row
}, id int64) error {
	var plain, markup string
	if err := x.QueryRow("SELECT body_text, body_html FROM messages WHERE id=?", id).Scan(&plain, &markup); err != nil {
		return err
	}
	text, _ := bodytext.Resolve(plain, markup)
	return writeMessageFTS(x, id, text)
}

// writeMessageFTS replaces a message's index row, indexing text as its body.
func writeMessageFTS(x execer, id int64, text string) error {
	if _, err := x.Exec(`DELETE FROM messages_fts WHERE rowid = ?`, id); err != nil {
		return err
	}
	_, err := x.Exec(`
		INSERT INTO messages_fts(rowid, subject, from_addr, to_addr, cc_addr, body_text)
		SELECT id, subject, from_addr, to_addr, cc_addr, ?
		FROM messages
		WHERE id = ?
	`, text, id)
	return err
}

func scanMessages(rows interface {
	Next() bool
	Scan(...any) error
	Err() error
}) ([]Message, error) {
	var msgs []Message
	for rows.Next() {
		var m Message
		var flagsJSON string
		var dateUnix int64
		var read, starred, att int
		if err := rows.Scan(
			&m.ID, &m.MailboxID, &m.UID, &m.MessageID, &m.InReplyTo, &m.References, &m.Subject,
			&m.From, &m.To, &m.CC, &m.ReplyTo, &dateUnix,
			&m.BodyText, &m.BodyHTML, &m.Summary, &flagsJSON, &read, &starred, &att,
			&m.Headers,
		); err != nil {
			return nil, err
		}
		json.Unmarshal([]byte(flagsJSON), &m.Flags) //nolint:errcheck
		if dateUnix > 0 {
			m.Date = time.Unix(dateUnix, 0)
		}
		m.Read = read != 0
		m.Starred = starred != 0
		m.HasAttachment = att != 0
		msgs = append(msgs, m)
	}
	return msgs, rows.Err()
}

// ListAddresses returns all unique email addresses seen in From, To, and CC
// fields across all messages, suitable for compose autocomplete.
func (db *DB) ListAddresses() ([]string, error) {
	rows, err := db.Query(`
		SELECT DISTINCT addr FROM (
			SELECT from_addr AS addr FROM messages WHERE from_addr != ''
			UNION
			SELECT to_addr AS addr FROM messages WHERE to_addr != ''
			UNION
			SELECT cc_addr AS addr FROM messages WHERE cc_addr != ''
		) ORDER BY addr`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var addrs []string
	for rows.Next() {
		var a string
		if err := rows.Scan(&a); err != nil {
			return addrs, err
		}
		// Split comma-separated addresses
		for _, part := range strings.Split(a, ",") {
			part = strings.TrimSpace(part)
			if part != "" {
				addrs = append(addrs, part)
			}
		}
	}
	return addrs, rows.Err()
}

// ListUnifiedInboxPage reads one bounded cache page without contacting IMAP.
func (db *DB) ListUnifiedInboxPage(unreadOnly bool, limit, offset int) ([]Message, int, error) {
	where := inboxMailboxPredicate
	if unreadOnly {
		where += " AND messages.read = 0"
	}
	clause := ` FROM messages JOIN mailboxes ON mailboxes.id=messages.mailbox_id WHERE ` + where
	var total int
	if err := db.QueryRow("SELECT COUNT(*)" + clause).Scan(&total); err != nil {
		return nil, 0, err
	}
	rows, err := db.Query("SELECT "+messageColumns+clause+" ORDER BY messages.date DESC, messages.id DESC LIMIT ? OFFSET ?", limit, offset)
	if err != nil {
		return nil, 0, err
	}
	defer rows.Close()
	messages, err := scanMessages(rows)
	return messages, total, err
}

// EvictMessage removes a cached source after a remote move without recording a
// deletion tombstone. Destination UIDs must be learned from the server.
func (db *DB) EvictMessage(id int64) error {
	tx, err := db.Begin()
	if err != nil {
		return err
	}
	defer tx.Rollback() //nolint:errcheck
	for _, query := range []string{`DELETE FROM attachments WHERE message_id = ?`, `DELETE FROM messages_fts WHERE rowid = ?`, `DELETE FROM messages WHERE id = ?`} {
		if _, err := tx.Exec(query, id); err != nil {
			return err
		}
	}
	return tx.Commit()
}

// KnownMessageUIDs includes tombstones so incremental pages can advance past
// intentionally deleted messages without downloading them on every page.
func (db *DB) KnownMessageUIDs(mailboxID int64) (map[uint32]bool, error) {
	rows, err := db.Query(`SELECT uid FROM messages WHERE mailbox_id = ? AND search_only = 0 UNION SELECT uid FROM deleted_messages WHERE mailbox_id = ?`, mailboxID, mailboxID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	known := make(map[uint32]bool)
	for rows.Next() {
		var uid uint32
		if err := rows.Scan(&uid); err != nil {
			return nil, err
		}
		known[uid] = true
	}
	return known, rows.Err()
}

// EvictMessageCopies removes the cached copies of a message from an account's
// other folders without recording deletion tombstones, and returns them. Gmail
// shows one message under several folders (Inbox, All Mail, labels); once it
// confirms a delete, every copy is gone, but each folder's cache would keep its
// own until that folder is next synced. Copies are matched by MessageKey; keep
// lists folders to leave alone, such as the Trash the message was moved to.
func (db *DB) EvictMessageCopies(accountID int64, key string, keep ...int64) ([]Message, error) {
	if !strings.HasPrefix(key, "<") {
		return nil, nil // no Message-ID: nothing identifies the copies safely
	}
	var copies []Message
	if err := func() error {
		rows, err := db.Query(`
		SELECT messages.id, messages.mailbox_id FROM messages
		JOIN mailboxes ON mailboxes.id = messages.mailbox_id
		WHERE mailboxes.account_id = ? AND `+messageKeySQL+` = ?`, accountID, key)
		if err != nil {
			return err
		}
		defer rows.Close()
		for rows.Next() {
			var m Message
			if err := rows.Scan(&m.ID, &m.MailboxID); err != nil {
				return err
			}
			if !slices.Contains(keep, m.MailboxID) {
				copies = append(copies, m)
			}
		}
		return rows.Err()
	}(); err != nil {
		return nil, err
	}
	for _, m := range copies {
		if err := db.EvictMessage(m.ID); err != nil {
			return nil, err
		}
	}
	return copies, nil
}

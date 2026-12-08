package db

import (
	"database/sql"
	"strings"
	"time"
)

// calendarAttachmentSQL selects attachments that are calendar invitation
// parts, as IsCalendar does. The attachments table is joined as a.
const calendarAttachmentSQL = `(lower(a.content_type) LIKE 'text/calendar%' OR lower(a.content_type) = 'application/ics' OR lower(a.filename) LIKE '%.ics')`

// IsCalendar reports whether the attachment is an iCalendar part: a
// text/calendar (or application/ics) part, or a file named *.ics. Invitations
// from some senders arrive as the second kind.
func (a Attachment) IsCalendar() bool {
	ct := strings.ToLower(strings.TrimSpace(a.ContentType))
	if i := strings.IndexByte(ct, ';'); i >= 0 {
		ct = strings.TrimSpace(ct[:i])
	}
	return ct == "text/calendar" || ct == "application/ics" || strings.HasSuffix(strings.ToLower(strings.TrimSpace(a.Filename)), ".ics")
}

const joinedMessageColumns = `messages.id, messages.mailbox_id, messages.uid, messages.message_id,
	messages.in_reply_to, messages.references_text, messages.subject, messages.from_addr, messages.to_addr, messages.cc_addr,
	messages.reply_to, messages.date, messages.body_text, messages.body_html, messages.summary,
	messages.flags, messages.read, messages.starred, messages.has_attachment, messages.headers,
	accounts.config_id, mailboxes.name, accounts.name, CASE WHEN mailboxes.delimiter = '' THEN mailboxes.name ELSE COALESCE(NULLIF(mailboxes.display_name, ''), mailboxes.name) END`

const joinedMessageFrom = ` FROM messages
	JOIN mailboxes ON mailboxes.id = messages.mailbox_id
	JOIN accounts ON accounts.id = mailboxes.account_id`

// MessageByMessageID finds a cached message by the stable ID of its account
// and its RFC 5322 Message-ID (angle brackets optional, case-insensitive, as
// MessageKey compares them). Copies in several folders share a Message-ID;
// the one outside Trash and Junk wins, then the oldest row. It returns
// sql.ErrNoRows when nothing matches. The result carries AccountConfigID and
// the mailbox names, like search results.
func (db *DB) MessageByMessageID(accountConfigID, messageID string) (Message, error) {
	key := MessageKey(Message{MessageID: messageID})
	if strings.HasPrefix(key, "row:") {
		return Message{}, sql.ErrNoRows
	}
	rows, err := db.Query(`SELECT `+joinedMessageColumns+joinedMessageFrom+`
		WHERE accounts.config_id = ? AND `+messageKeySQL+` = ?
		ORDER BY CASE WHEN `+excludedMailboxesPredicate+` THEN 0 ELSE 1 END, messages.id LIMIT 1`, accountConfigID, key)
	if err != nil {
		return Message{}, err
	}
	defer rows.Close()
	msgs, err := scanMessagesWithContext(rows)
	if err != nil {
		return Message{}, err
	}
	if len(msgs) == 0 {
		return Message{}, sql.ErrNoRows
	}
	return msgs[0], nil
}

// MessageWithContext reads one cached message by row ID with the account and
// mailbox fields that GetMessage leaves empty.
func (db *DB) MessageWithContext(id int64) (Message, error) {
	rows, err := db.Query(`SELECT `+joinedMessageColumns+joinedMessageFrom+` WHERE messages.id = ?`, id)
	if err != nil {
		return Message{}, err
	}
	defer rows.Close()
	msgs, err := scanMessagesWithContext(rows)
	if err != nil {
		return Message{}, err
	}
	if len(msgs) == 0 {
		return Message{}, sql.ErrNoRows
	}
	return msgs[0], nil
}

// CalendarMessages lists cached messages that carry a calendar part, newest
// first, one row per Message-ID, outside Trash and Junk. since, when set,
// keeps only messages dated on or after it. It returns a page and whether
// more rows follow.
func (db *DB) CalendarMessages(since time.Time, limit, offset int) ([]Message, bool, error) {
	where := ` WHERE ` + excludedMailboxesPredicate + ` AND messages.has_attachment = 1
		AND EXISTS (SELECT 1 FROM attachments a WHERE a.message_id = messages.id AND ` + calendarAttachmentSQL + `)`
	var args []any
	if !since.IsZero() {
		where += ` AND messages.date >= ?`
		args = append(args, since.Unix())
	}
	// One row per Message-ID within an account, as --dedupe does.
	clause := joinedMessageFrom + where
	where += ` AND messages.id IN (SELECT MIN(messages.id)` + clause + ` GROUP BY accounts.id, ` + messageKeySQL + `)`
	args = append(args, args...)
	args = append(args, limit+1, offset)
	rows, err := db.Query(`SELECT `+joinedMessageColumns+joinedMessageFrom+where+` ORDER BY messages.date DESC, messages.id DESC LIMIT ? OFFSET ?`, args...)
	if err != nil {
		return nil, false, err
	}
	defer rows.Close()
	msgs, err := scanMessagesWithContext(rows)
	if err != nil {
		return nil, false, err
	}
	more := len(msgs) > limit
	if more {
		msgs = msgs[:limit]
	}
	return msgs, more, nil
}

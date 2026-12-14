package db

import (
	"encoding/json"
	"strings"
)

// MessageCopy is one cached copy of a message, enough to change its flags on
// the server: Gmail and moved mail can leave a Message-ID in several folders.
type MessageCopy struct {
	ID          int64
	MailboxID   int64
	MailboxName string
	UID         uint32
}

// trimMessageID drops the angle brackets a Message-ID may be stored or
// written with, so "<a@b>" and "a@b" compare equal.
func trimMessageID(id string) string {
	return strings.TrimSuffix(strings.TrimPrefix(strings.TrimSpace(id), "<"), ">")
}

// MessageCopies lists the cached copies of the message with messageID in one
// account, in every folder. An empty Message-ID matches nothing.
func (db *DB) MessageCopies(accountID int64, messageID string) ([]MessageCopy, error) {
	id := trimMessageID(messageID)
	if id == "" {
		return nil, nil
	}
	rows, err := db.Query(`
		SELECT messages.id, messages.mailbox_id, mailboxes.name, messages.uid
		FROM messages JOIN mailboxes ON mailboxes.id = messages.mailbox_id
		WHERE mailboxes.account_id = ? AND messages.message_id IN (?, ?)`,
		accountID, id, "<"+id+">")
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var copies []MessageCopy
	for rows.Next() {
		var c MessageCopy
		if err := rows.Scan(&c.ID, &c.MailboxID, &c.MailboxName, &c.UID); err != nil {
			return nil, err
		}
		copies = append(copies, c)
	}
	return copies, rows.Err()
}

// AddMessageFlag adds one IMAP flag (such as \Answered) to a cached message,
// keeping its other flags. A flag already present, in any case, is kept as is.
func (db *DB) AddMessageFlag(messageID int64, flag string) error {
	var raw string
	if err := db.QueryRow(`SELECT flags FROM messages WHERE id = ?`, messageID).Scan(&raw); err != nil {
		return err
	}
	flags := parseFlags(raw)
	for _, f := range flags {
		if strings.EqualFold(f, flag) {
			return nil
		}
	}
	encoded, err := json.Marshal(append(flags, flag))
	if err != nil {
		return err
	}
	_, err = db.Exec(`UPDATE messages SET flags = ? WHERE id = ?`, string(encoded), messageID)
	return err
}

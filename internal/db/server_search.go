package db

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
)

// CacheServerSearchMatches adds search results without overwriting local mail
// state, advancing sync, or bringing back a deleted message. Establish the UID
// epoch for a new cache, and require a normal sync to repair an ambiguous one.
func (db *DB) CacheServerSearchMatches(ctx context.Context, mailboxID int64, validity uint32, matches []Message) ([]int64, error) {
	if len(matches) == 0 {
		return nil, nil
	}
	if validity == 0 {
		return nil, fmt.Errorf("server did not provide a mailbox UID validity")
	}
	tx, err := db.BeginTx(ctx, nil)
	if err != nil {
		return nil, err
	}
	defer tx.Rollback() //nolint:errcheck

	res, err := tx.ExecContext(ctx, `UPDATE mailboxes SET uid_validity = ? WHERE id = ?
   AND (uid_validity = ? OR (uid_validity = 0 AND
     NOT EXISTS (SELECT 1 FROM messages WHERE mailbox_id = mailboxes.id) AND
     NOT EXISTS (SELECT 1 FROM deleted_messages WHERE mailbox_id = mailboxes.id)))`, validity, mailboxID, validity)
	if err != nil {
		return nil, err
	}
	if n, err := res.RowsAffected(); err != nil {
		return nil, err
	} else if n == 0 {
		return nil, fmt.Errorf("sync the folder before searching it again")
	}

	ids := make([]int64, 0, len(matches))
	for _, match := range matches {
		if match.UID == 0 {
			return nil, fmt.Errorf("server search returned a zero message UID")
		}
		deleted, err := messageDeletedLocally(tx, mailboxID, match.UID, match.MessageID)
		if err != nil {
			return nil, err
		}
		if deleted {
			continue
		}
		var id int64
		err = tx.QueryRowContext(ctx, `SELECT id FROM messages WHERE mailbox_id = ? AND uid = ?`, mailboxID, match.UID).Scan(&id)
		if errors.Is(err, sql.ErrNoRows) {
			match.ID, match.MailboxID = 0, mailboxID
			if err := upsertMessageTx(tx, match); err != nil {
				return nil, err
			}
			err = tx.QueryRowContext(ctx, `UPDATE messages SET search_only = 1 WHERE mailbox_id = ? AND uid = ? RETURNING id`, mailboxID, match.UID).Scan(&id)
		}
		if err != nil {
			return nil, err
		}
		ids = append(ids, id)
	}
	return ids, tx.Commit()
}

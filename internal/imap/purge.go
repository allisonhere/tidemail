package imap

import (
	"context"
	"fmt"
	"strings"

	"github.com/emersion/go-imap/v2"
)

// PurgeMessage names one message to erase: its UID in the mailbox it is shown
// in, and its Message-ID header, which survives the trip through Trash.
type PurgeMessage struct {
	UID       uint32
	MessageID string
}

// PurgeViaTrash permanently deletes messages that are not in Trash, without
// leaving anything there afterwards. Gmail needs this path: STORE \Deleted and
// EXPUNGE in an ordinary Gmail folder only removes that folder's label, so the
// message survives in All Mail. Gmail erases a message for good only when it is
// expunged from Trash or Spam.
//
// The messages are moved to trash, found there again by Message-ID, and
// expunged at once. Only copies that were not already in Trash beforehand are
// expunged, so older Trash messages with the same Message-ID are left alone.
// If the move works but the expunge fails, the messages stay in Trash and the
// error says so; nothing is ever lost silently.
func (c *Client) PurgeViaTrash(ctx context.Context, mailbox, trash string, msgs []PurgeMessage) error {
	if c.conn == nil {
		return fmt.Errorf("not connected")
	}
	if len(msgs) == 0 {
		return nil
	}
	uids := make([]uint32, 0, len(msgs))
	ids := make([]string, 0, len(msgs))
	for _, m := range msgs {
		id := strings.TrimSpace(m.MessageID)
		if m.UID == 0 || id == "" {
			return fmt.Errorf("cannot delete forever: a message has no UID or Message-ID")
		}
		uids = append(uids, m.UID)
		ids = append(ids, id)
	}
	if mailbox == trash {
		return c.DeleteMessages(ctx, mailbox, uids)
	}

	// A MOVE to Gmail's Trash can end the connection (see isCopyUIDParseError),
	// so the Trash work runs on its own connection.
	trashConn := New(c.cfg)
	if err := trashConn.Connect(ctx); err != nil {
		return fmt.Errorf("connect for Trash: %w", err)
	}
	defer trashConn.Close() //nolint:errcheck
	before, err := trashConn.trashUIDsByMessageID(ctx, trash, ids)
	if err != nil {
		return err
	}
	if err := c.MoveMessages(ctx, mailbox, uids, trash); err != nil {
		return err
	}
	after, err := trashConn.trashUIDsByMessageID(ctx, trash, ids)
	if err != nil {
		return fmt.Errorf("moved to %s but not erased: %w", trash, err)
	}
	var erase imap.UIDSet
	for _, id := range ids {
		found := false
		for uid := range after[id] {
			if !before[id][uid] {
				erase.AddNum(uid)
				found = true
			}
		}
		if !found {
			return fmt.Errorf("moved to %s but not erased: %s not found there", trash, id)
		}
	}
	if err := trashConn.markDeletedAndExpunge(erase); err != nil {
		return fmt.Errorf("moved to %s but not erased: %w", trash, err)
	}
	return nil
}

// trashUIDsByMessageID selects trash and returns, for each Message-ID, the UIDs
// of the messages carrying it. The mailbox is selected again on every call so a
// message moved in by another connection is seen.
func (c *Client) trashUIDsByMessageID(ctx context.Context, trash string, ids []string) (map[string]map[imap.UID]bool, error) {
	defer c.applyDeadline(ctx)()
	if err := c.selectForUIDWrite(ctx, trash); err != nil {
		return nil, err
	}
	out := make(map[string]map[imap.UID]bool, len(ids))
	for _, id := range ids {
		if _, done := out[id]; done {
			continue
		}
		criteria := &imap.SearchCriteria{Header: []imap.SearchCriteriaHeaderField{{Key: "Message-ID", Value: id}}}
		found, err := c.conn.UIDSearch(criteria, nil).Wait()
		if err != nil {
			return nil, fmt.Errorf("search %s: %w", trash, err)
		}
		uids, err := searchUIDs(found)
		if err != nil {
			return nil, fmt.Errorf("search %s: %w", trash, err)
		}
		set := make(map[imap.UID]bool, len(uids))
		for _, uid := range uids {
			set[uid] = true
		}
		out[id] = set
	}
	return out, nil
}

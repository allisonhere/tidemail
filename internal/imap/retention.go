package imap

import (
	"context"
	"fmt"
	"slices"
	"time"

	"github.com/emersion/go-imap/v2"
)

// OlderMail is what the server holds in a folder older than a cutoff.
type OlderMail struct {
	// UIDs are the messages a retention policy may move, oldest first: older
	// than the cutoff, not marked \Deleted by another client, and not excluded
	// by the protections asked for.
	UIDs []uint32
	// Total counts every older message that is not marked \Deleted, protected or
	// not, so a caller can say how many were left alone.
	Total int
	// Validity is the folder's UIDVALIDITY when it was searched. Pass it to
	// WithUIDValidity for the move, so a renumbered folder is never acted on.
	Validity uint32
}

// SearchOlder asks the server for mail older than before in a folder, with
// UID SEARCH BEFORE. IMAP compares the message's internal date, the day the
// server received it, ignoring the time and zone; a moved message keeps its
// original date. protectStarred leaves \Flagged mail out of UIDs, and
// protectUnread leaves out mail that is not \Seen.
func (c *Client) SearchOlder(ctx context.Context, mailboxName string, before time.Time, protectStarred, protectUnread bool) (OlderMail, error) {
	if c.conn == nil {
		return OlderMail{}, fmt.Errorf("not connected")
	}
	defer c.applyDeadline(ctx)()
	interrupted := make(chan struct{})
	stop := context.AfterFunc(ctx, func() {
		c.interrupt()
		close(interrupted)
	})
	defer func() {
		if !stop() {
			<-interrupted
		}
	}()

	validity, err := c.selectReadUIDValidity(ctx, mailboxName)
	if err != nil {
		return OlderMail{}, err
	}
	search := func(criteria *imap.SearchCriteria) ([]uint32, error) {
		data, err := c.conn.UIDSearch(criteria, nil).Wait()
		if err != nil {
			return nil, fmt.Errorf("uid search: %w", err)
		}
		var uids []uint32
		for _, uid := range data.AllUIDs() {
			if uid == 0 {
				return nil, fmt.Errorf("uid search returned a zero UID")
			}
			uids = append(uids, uint32(uid))
		}
		slices.Sort(uids)
		return uids, nil
	}
	older := &imap.SearchCriteria{Before: before, NotFlag: []imap.Flag{imap.FlagDeleted}}
	all, err := search(older)
	if err != nil {
		return OlderMail{}, err
	}
	result := OlderMail{Total: len(all), Validity: validity}
	if len(all) == 0 {
		return result, nil
	}
	movable := &imap.SearchCriteria{Before: before, NotFlag: []imap.Flag{imap.FlagDeleted}}
	if protectStarred {
		movable.NotFlag = append(movable.NotFlag, imap.FlagFlagged)
	}
	if protectUnread {
		movable.Flag = append(movable.Flag, imap.FlagSeen)
	}
	if result.UIDs, err = search(movable); err != nil {
		return OlderMail{}, err
	}
	return result, nil
}

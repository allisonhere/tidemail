package imap

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"time"

	"github.com/emersion/go-imap/v2"
	"github.com/emersion/go-imap/v2/imapclient"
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
// protectUnread leaves out mail that is not \Seen. On a server that refuses
// BEFORE, it fetches the internal dates and compares them the same way.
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
	// received holds the UIDs older than the cutoff once BEFORE was refused.
	var received map[imap.UID]bool
	search := func(criteria imap.SearchCriteria) ([]uint32, error) {
		if !c.beforeRejected {
			criteria.Before = before
		}
		data, err := c.conn.UIDSearch(&criteria, nil).Wait()
		var rejected *imap.Error
		if err != nil && !c.beforeRejected && errors.As(err, &rejected) {
			// Seznam's server rejects the quoted date go-imap sends, as it does
			// with SINCE. Search by flags alone and check the dates here.
			c.beforeRejected = true
			criteria.Before = time.Time{}
			data, err = c.conn.UIDSearch(&criteria, nil).Wait()
		}
		if err != nil {
			return nil, fmt.Errorf("uid search: %w", err)
		}
		found := data.AllUIDs()
		if c.beforeRejected && received == nil && len(found) > 0 {
			msgs, err := c.conn.Fetch(imap.UIDSet{{Start: 1, Stop: 0}}, &imap.FetchOptions{UID: true, InternalDate: true}).Collect()
			if err != nil {
				return nil, fmt.Errorf("fetch dates: %w", err)
			}
			received = receivedBefore(msgs, before)
		}
		var uids []uint32
		for _, uid := range found {
			if uid == 0 {
				return nil, fmt.Errorf("uid search returned a zero UID")
			}
			if c.beforeRejected && !received[uid] {
				continue
			}
			uids = append(uids, uint32(uid))
		}
		slices.Sort(uids)
		return uids, nil
	}
	all, err := search(imap.SearchCriteria{NotFlag: []imap.Flag{imap.FlagDeleted}})
	if err != nil {
		return OlderMail{}, err
	}
	result := OlderMail{Total: len(all), Validity: validity}
	if len(all) == 0 {
		return result, nil
	}
	movable := imap.SearchCriteria{NotFlag: []imap.Flag{imap.FlagDeleted}}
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

// receivedBefore returns the messages BEFORE would match: those whose internal
// date, read in its own zone, falls on an earlier day than before. A message
// the server gave no date for is left out, so it is never taken for old mail.
func receivedBefore(msgs []*imapclient.FetchMessageBuffer, before time.Time) map[imap.UID]bool {
	day := func(t time.Time) time.Time {
		y, m, d := t.Date()
		return time.Date(y, m, d, 0, 0, 0, 0, time.UTC)
	}
	cutoff := day(before)
	older := make(map[imap.UID]bool)
	for _, msg := range msgs {
		if !msg.InternalDate.IsZero() && day(msg.InternalDate).Before(cutoff) {
			older[msg.UID] = true
		}
	}
	return older
}

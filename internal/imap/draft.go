package imap

import (
	"context"
	"fmt"
	"strings"
	"time"

	"github.com/emersion/go-imap/v2"
)

// AppendDraft stores raw in the drafts mailbox flagged \Draft and \Seen, and returns the new
// message's UID. A server that does not report APPENDUID is asked for it by Message-ID, so the
// caller can always replace or delete this exact copy later. messageID is the Message-ID header
// of raw.
func (c *Client) AppendDraft(ctx context.Context, mailbox string, raw []byte, when time.Time, messageID string) (uint32, error) {
	uid, err := c.AppendWithFlagsUID(ctx, mailbox, raw, when, imap.FlagSeen, imap.FlagDraft)
	if err != nil {
		return 0, err
	}
	if uid != 0 {
		return uid, nil
	}
	uid, err = c.FindUIDByMessageID(ctx, mailbox, messageID)
	if err != nil {
		return 0, fmt.Errorf("draft stored in %s but its UID is unknown: %w", mailbox, err)
	}
	return uid, nil
}

// FindUIDByMessageID returns the highest UID in mailbox whose Message-ID header contains id, or an
// error when there is none.
func (c *Client) FindUIDByMessageID(ctx context.Context, mailbox, id string) (uint32, error) {
	id = strings.TrimSpace(id)
	if id == "" {
		return 0, fmt.Errorf("no Message-ID to look for")
	}
	if c.conn == nil {
		return 0, fmt.Errorf("not connected")
	}
	defer c.applyDeadline(ctx)()
	if err := c.selectForUIDRead(ctx, mailbox); err != nil {
		return 0, err
	}
	found, err := c.conn.UIDSearch(&imap.SearchCriteria{Header: []imap.SearchCriteriaHeaderField{{Key: "Message-ID", Value: id}}}, nil).Wait()
	if err != nil {
		return 0, fmt.Errorf("search %s: %w", mailbox, err)
	}
	uids, err := searchUIDs(found)
	if err != nil {
		return 0, fmt.Errorf("search %s: %w", mailbox, err)
	}
	if len(uids) == 0 {
		return 0, fmt.Errorf("%s not found in %s", id, mailbox)
	}
	return uint32(uids[len(uids)-1]), nil
}

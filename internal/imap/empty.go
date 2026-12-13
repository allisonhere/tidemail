package imap

import (
	"context"
	"fmt"
	"slices"

	"github.com/emersion/go-imap/v2"
)

// FolderContents is every message in a folder on the server, as UIDs under
// the folder's UIDVALIDITY.
type FolderContents struct {
	UIDs     []uint32
	Validity uint32
}

// emptyBatch is how many messages one STORE/EXPUNGE round trip removes.
const emptyBatch = 500

// FolderUIDs lists every message in a folder on the server with UID SEARCH ALL,
// including mail TideMail never downloaded and mail another client already
// marked \Deleted. Emptying deletes exactly these UIDs, so mail that arrives
// after the count is shown is not touched.
func (c *Client) FolderUIDs(ctx context.Context, mailboxName string) (FolderContents, error) {
	if c.conn == nil {
		return FolderContents{}, fmt.Errorf("not connected")
	}
	defer c.applyDeadline(ctx)()
	validity, err := c.selectReadUIDValidity(ctx, mailboxName)
	if err != nil {
		return FolderContents{}, err
	}
	data, err := c.conn.UIDSearch(&imap.SearchCriteria{}, nil).Wait()
	if err != nil {
		return FolderContents{}, fmt.Errorf("uid search: %w", err)
	}
	out := FolderContents{Validity: validity}
	for _, uid := range data.AllUIDs() {
		if uid == 0 {
			return FolderContents{}, fmt.Errorf("uid search returned a zero UID")
		}
		out.UIDs = append(out.UIDs, uint32(uid))
	}
	slices.Sort(out.UIDs)
	return out, nil
}

// EmptyFolder permanently deletes the listed messages from a folder, in
// batches of STORE \Deleted and UID EXPUNGE (see markDeletedAndExpunge). It
// refuses to touch the folder if its UIDVALIDITY changed since the listing,
// because the UIDs would then name other mail. done is called after each
// batch the server confirmed, with that batch's UIDs, and the count of
// messages deleted so far is returned even when a later batch fails.
func (c *Client) EmptyFolder(ctx context.Context, mailboxName string, contents FolderContents, done func([]uint32) error) (int, error) {
	if contents.Validity == 0 {
		return 0, fmt.Errorf("no UIDVALIDITY for %s", mailboxName)
	}
	ctx = WithUIDValidity(ctx, mailboxName, contents.Validity)
	deleted := 0
	for start := 0; start < len(contents.UIDs); start += emptyBatch {
		if err := ctx.Err(); err != nil {
			return deleted, err
		}
		batch := contents.UIDs[start:min(start+emptyBatch, len(contents.UIDs))]
		if err := c.DeleteMessages(ctx, mailboxName, batch); err != nil {
			return deleted, err
		}
		deleted += len(batch)
		if done != nil {
			if err := done(batch); err != nil {
				return deleted, err
			}
		}
	}
	return deleted, nil
}

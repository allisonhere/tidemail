package imap

import (
	"context"
	"errors"
	"fmt"
	"strings"

	"github.com/allisonhere/tidemail/internal/mailtag"
	"github.com/emersion/go-imap/v2"
)

// SetKeyword changes exactly one keyword, and returns confirmed server flags.
func (c *Client) SetKeyword(ctx context.Context, mailbox string, uid, uidValidity uint32, keyword string, enabled bool) ([]string, error) {
	if uid == 0 {
		return nil, fmt.Errorf("sync this mailbox before editing tags")
	}
	found, err := c.SetKeywords(ctx, mailbox, []uint32{uid}, uidValidity, []string{keyword}, enabled)
	if err != nil {
		return nil, err
	}
	flags, ok := found[uid]
	if !ok {
		return nil, ErrMessageGone
	}
	if mailtag.Has(flags, keyword) != enabled {
		return nil, ErrTagNotSaved
	}
	return flags, nil
}

var (
	// ErrMessageGone means a message left the mailbox before it could be tagged.
	ErrMessageGone = errors.New("message is no longer in this mailbox")
	// ErrTagNotSaved means the server accepted a tag change but did not make it.
	ErrTagNotSaved = errors.New("server did not save the tag change")
)

// SetKeywords adds keywords to the messages, or removes them, and returns the
// flags the server then reports for each. A message absent from the result is no
// longer in the mailbox. Check the flags: a server may accept a keyword without
// saving it. UIDVALIDITY must match the cached mailbox before a UID is used for a
// write.
func (c *Client) SetKeywords(ctx context.Context, mailbox string, uids []uint32, uidValidity uint32, keywords []string, enabled bool) (map[uint32][]string, error) {
	for _, keyword := range keywords {
		if err := mailtag.ValidateKeyword(keyword); err != nil {
			return nil, err
		}
	}
	if len(uids) == 0 || len(keywords) == 0 {
		return nil, nil
	}
	if err := validateUIDs(uids); err != nil {
		return nil, err
	}
	if uidValidity == 0 {
		return nil, fmt.Errorf("sync this mailbox before editing tags")
	}
	if c.conn == nil {
		return nil, fmt.Errorf("not connected")
	}
	defer c.applyDeadline(ctx)()
	selected, err := c.conn.Select(mailbox, nil).Wait()
	if err != nil {
		return nil, fmt.Errorf("select %s for writing: %w", mailbox, err)
	}
	if selected.UIDValidity != uidValidity {
		return nil, fmt.Errorf("mailbox identifiers changed; sync before editing tags")
	}
	store := &imap.StoreFlags{Op: imap.StoreFlagsDel, Silent: true}
	if enabled {
		store.Op = imap.StoreFlagsAdd
	}
	for _, keyword := range keywords {
		if !keywordWritable(selected.PermanentFlags, keyword) {
			return nil, fmt.Errorf("this mailbox does not allow saving keyword %q (it may be read-only)", keyword)
		}
		store.Flags = append(store.Flags, imap.Flag(keyword))
	}
	uidSet := uidSetOf(uids)
	if err := c.conn.Store(uidSet, store, nil).Close(); err != nil {
		return nil, fmt.Errorf("tag change was not confirmed; sync to check its state: %w", err)
	}
	// STORE of a vanished UID succeeds as a no-op, so ask what was saved.
	msgs, err := c.conn.Fetch(uidSet, &imap.FetchOptions{UID: true, Flags: true}).Collect()
	if err != nil {
		return nil, fmt.Errorf("tag change was not confirmed; sync to check its state: %w", err)
	}
	found := make(map[uint32][]string, len(msgs))
	for _, msg := range msgs {
		flags := make([]string, len(msg.Flags))
		for i, flag := range msg.Flags {
			flags[i] = string(flag)
		}
		found[uint32(msg.UID)] = flags
	}
	return found, nil
}

func keywordWritable(permanent []imap.Flag, keyword string) bool {
	for _, flag := range permanent {
		if flag == imap.FlagWildcard || strings.EqualFold(string(flag), keyword) {
			return true
		}
	}
	return false
}

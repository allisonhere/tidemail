package imap

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"strings"

	"github.com/allisonhere/tidemail/internal/db"
	"github.com/emersion/go-imap/v2"
)

// Limits on what one fetch may download, so a huge or hostile message cannot
// use up the memory. They are variables so tests can lower them.
var (
	// maxMessageBytes is the largest message downloaded whole. Providers stop
	// at 50 to 150 MB on the wire.
	maxMessageBytes int64 = 100 << 20
	// maxPageBytes bounds the messages one page downloads together. A page
	// always holds at least one message.
	maxPageBytes int64 = 128 << 20
	// maxBodyTextBytes bounds the text and the HTML kept from a message.
	maxBodyTextBytes int64 = 8 << 20
)

const (
	// maxBodyParts bounds how many parts of a message are read.
	maxBodyParts = 1000
	// maxMIMEDepth bounds how many multiparts may be nested in one another.
	// Every byte is copied once for each level around it, so without a limit a
	// small message takes time and memory out of all proportion to its size.
	maxMIMEDepth = 100
	// maxSearchUIDs bounds the messages one search may return. A server can
	// name four billion UIDs in a range a few bytes long.
	maxSearchUIDs = 5_000_000
	// oversizedHeaderBytes is how much header an oversized message may send.
	oversizedHeaderBytes = 256 << 10
)

// ErrMessageTooLarge reports a message or attachment over maxMessageBytes.
var ErrMessageTooLarge = errors.New("too large to download")

func tooLarge(what string, size int64) error {
	return fmt.Errorf("%s is %s: %w (the limit is %s)", what, megabytes(size), ErrMessageTooLarge, megabytes(maxMessageBytes))
}

func megabytes(n int64) string { return fmt.Sprintf("%d MB", (n+(1<<20)-1)>>20) }

// searchUIDs lists the messages a UID SEARCH found, in ascending order. It
// replaces SearchData.AllUIDs, which expands whatever range the server sent:
// one that ends at the highest UID never finishes, and a zero UID panics.
func searchUIDs(data *imap.SearchData) ([]imap.UID, error) {
	set, ok := data.All.(imap.UIDSet)
	if !ok {
		return nil, nil
	}
	var total uint64
	for _, r := range set {
		if r.Start == 0 || r.Stop == 0 {
			return nil, errors.New("uid search returned a zero UID")
		}
		if r.Stop < r.Start {
			return nil, fmt.Errorf("uid search returned an invalid range %d:%d", r.Start, r.Stop)
		}
		if total += uint64(r.Stop-r.Start) + 1; total > maxSearchUIDs {
			return nil, fmt.Errorf("uid search returned more than %d messages", maxSearchUIDs)
		}
	}
	uids := make([]imap.UID, 0, total)
	for _, r := range set {
		for n := uint64(r.Start); n <= uint64(r.Stop); n++ {
			uids = append(uids, imap.UID(n))
		}
	}
	return uids, nil
}

type messageSize struct {
	uid  imap.UID
	size int64
}

// messageSizes asks for the sizes of the messages in numSet, newest first.
func (c *Client) messageSizes(numSet imap.NumSet) ([]messageSize, error) {
	msgs, err := c.conn.Fetch(numSet, &imap.FetchOptions{UID: true, RFC822Size: true}).Collect()
	if err != nil {
		return nil, fmt.Errorf("fetch sizes: %w", err)
	}
	sizes := make([]messageSize, 0, len(msgs))
	for _, m := range msgs {
		if m.UID != 0 {
			sizes = append(sizes, messageSize{m.UID, m.RFC822Size})
		}
	}
	slices.SortFunc(sizes, func(a, b messageSize) int { return int(int64(b.uid) - int64(a.uid)) })
	return sizes, nil
}

// planPage picks what one page downloads from sizes, which is newest first:
// the messages to fetch whole, and those over maxMessageBytes. cut reports that
// the page was full before the end; what is left out is older than all of it.
func planPage(sizes []messageSize) (whole, oversized []imap.UID, cut bool) {
	var total int64
	for _, s := range sizes {
		if s.size > maxMessageBytes {
			oversized = append(oversized, s.uid)
			continue
		}
		if total > 0 && total+s.size > maxPageBytes {
			return whole, oversized, true
		}
		total += s.size
		whole = append(whole, s.uid)
	}
	return whole, oversized, false
}

// fetchOversized fetches messages that are too large to download: who they are
// from and the start of their text, with a note saying why the rest is missing.
func (c *Client) fetchOversized(ctx context.Context, mailboxName string, uids []imap.UID, sizes []messageSize) ([]db.Message, error) {
	msgs, err := c.fetchWithEnvelope(ctx, mailboxName, imap.UIDSetNum(uids...), &imap.FetchOptions{
		UID:          true,
		Flags:        true,
		InternalDate: true,
		BodySection: []*imap.FetchItemBodySection{
			{Specifier: imap.PartSpecifierHeader, Partial: &imap.SectionPartial{Size: oversizedHeaderBytes}, Peek: true},
			{Specifier: imap.PartSpecifierText, Partial: &imap.SectionPartial{Size: readablePrefixBytes}, Peek: true},
		},
	})
	if err != nil {
		return nil, fmt.Errorf("fetch: %w", err)
	}
	bytes := make(map[imap.UID]int64, len(sizes))
	for _, s := range sizes {
		bytes[s.uid] = s.size
	}
	results := make([]db.Message, 0, len(msgs))
	for _, msg := range msgs {
		m := envelopeMessage(msg)
		if header := sectionBytes(msg, imap.PartSpecifierHeader); len(header) > 0 {
			applyHeader(&m, header)
		}
		text, _ := summaryPreview(msg, readablePrefixBytes)
		m.BodyText = strings.TrimSpace(text + "\n\n[This message is " + megabytes(bytes[msg.UID]) +
			", too large for TideMail to download. Only the start of its text is shown, without its attachments. " +
			"Open it in your mail provider's own app or website to see the rest.]")
		results = append(results, m)
	}
	return results, nil
}

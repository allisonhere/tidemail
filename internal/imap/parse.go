package imap

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"mime"
	"net/textproto"
	"regexp"
	"slices"
	"sort"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"

	"github.com/allisonhere/tidemail/internal/db"
	"github.com/allisonhere/tidemail/internal/tnefmail"
	"github.com/emersion/go-imap/v2"
	"github.com/emersion/go-imap/v2/imapclient"
	"github.com/emersion/go-message"
	// Registers the global message.CharsetReader so non-UTF-8 parts
	// (ISO-8859-1, Windows-1252, Shift_JIS, …) decode to UTF-8 instead of
	// producing U+FFFD replacement chars — and so an unknown charset no longer
	// aborts the walk and drops the rest of the message.
	_ "github.com/emersion/go-message/charset"
	"github.com/emersion/go-message/mail"
)

type bodyAttachment struct {
	Filename        string
	ContentType     string
	ContentID       string
	Disposition     string
	ContentLocation string
	Inline          bool
	Data            []byte
	// Ordinal is the part's position among the message's leaf parts, in order.
	Ordinal int
}

func (c *Client) fetchMessages(ctx context.Context, mailboxName string, limit int, since time.Time) ([]db.Message, error) {
	msgs, _, err := c.FetchSincePage(ctx, mailboxName, since, limit, nil)
	return msgs, err
}

// FetchSincePage fetches at most limit bodies. Known UIDs are skipped during
// incremental sync; more reports whether another page is needed before advancing
// the sync watermark. A cold mailbox still loads only its newest history page.
func (c *Client) FetchSincePage(ctx context.Context, mailboxName string, since time.Time, limit int, known map[uint32]bool) ([]db.Message, bool, error) {
	more := false
	if c.conn == nil {
		return nil, false, fmt.Errorf("not connected")
	}
	defer c.applyDeadline(ctx)()

	selectData, err := c.conn.Select(mailboxName, &imap.SelectOptions{ReadOnly: true}).Wait()
	if err != nil {
		return nil, false, fmt.Errorf("select %s: %w", mailboxName, err)
	}
	c.readUIDValidity = selectData.UIDValidity

	total := selectData.NumMessages
	if total == 0 {
		return nil, false, nil
	}

	var numSet imap.NumSet

	if !since.IsZero() {
		// Incremental sync: use UID SEARCH SINCE to ask the server for
		// only messages received since the last sync. This avoids fetching
		// and discarding the full body of every previously-seen message.
		// A move/APPEND can preserve an old INTERNALDATE while assigning a new
		// destination UID. Fill unknown UIDs above the cached history floor as
		// well, so subsequent pages also recover old-dated moves.
		var oldest uint32
		for uid := range known {
			if uid != 0 && (oldest == 0 || uid < oldest) {
				oldest = uid
			}
		}
		// Without SINCE, every UID from the cached floor up (or the whole
		// mailbox when nothing is cached) is a candidate; known UIDs are
		// dropped and the page limit keeps the newest.
		floor := imap.UID(max(oldest, 1))
		uidOnly := &imap.SearchCriteria{UID: []imap.UIDSet{{{Start: floor, Stop: 0}}}}
		criteria := uidOnly
		if !c.sinceRejected {
			criteria = &imap.SearchCriteria{Since: since}
			if oldest != 0 {
				criteria = &imap.SearchCriteria{Or: [][2]imap.SearchCriteria{{{Since: since}, *uidOnly}}}
			}
		}
		searchData, err := c.conn.UIDSearch(criteria, nil).Wait()
		var rejected *imap.Error
		if err != nil && criteria != uidOnly && errors.As(err, &rejected) {
			// Some servers (Seznam's, for one) reject the quoted date go-imap
			// sends with SINCE, though RFC 3501 allows it. Search by UID alone
			// for the rest of this connection.
			c.sinceRejected = true
			searchData, err = c.conn.UIDSearch(uidOnly, nil).Wait()
		}
		if err != nil {
			return nil, false, fmt.Errorf("uid search: %w", err)
		}
		uids, err := searchUIDs(searchData)
		if err != nil {
			return nil, false, err
		}
		remaining := uids[:0]
		for _, uid := range uids {
			if !known[uint32(uid)] {
				remaining = append(remaining, uid)
			}
		}
		uids = remaining
		sort.Slice(uids, func(i, j int) bool { return uids[i] > uids[j] })
		if limit <= 0 {
			limit = MessagesPerInitialSync
		}
		if len(uids) > limit {
			more = true
			uids = uids[:limit]
		}
		if len(uids) == 0 {
			return nil, false, nil
		}
		numSet = imap.UIDSetNum(uids...)
	} else {
		// Initial sync: fetch last N messages by sequence number.
		start := uint32(1)
		if limit > 0 && total > uint32(limit) {
			start = total - uint32(limit) + 1
		}
		seqSet := imap.SeqSetNum()
		seqSet.AddRange(start, total)
		numSet = seqSet
	}

	msgs, cut, err := c.fetchNumSet(ctx, mailboxName, numSet)
	// A first page that was cut is still a complete newest page: what it left
	// out is older, and paging back through history reaches it.
	more = more || cut && !since.IsZero()
	if err == nil && more && len(msgs) == 0 {
		err = fmt.Errorf("incremental page made no progress")
	}
	return msgs, more, err
}

// FetchOlderThan fetches up to limit messages immediately below beforeUID, used
// to page further back into a mailbox than the initial sync reached. Callers
// pass the oldest UID they already hold, so the result is the next page of
// history rather than anything already cached. more reports whether the server
// holds messages older still.
//
// The mailbox must already be selected by the caller's connection or this
// selects it read-only itself.
func (c *Client) FetchOlderThan(ctx context.Context, mailboxName string, beforeUID uint32, limit int) (msgs []db.Message, more bool, err error) {
	return c.fetchOlder(ctx, mailboxName, beforeUID, limit, c.fetchNumSet)
}

// FetchOlderSummaries is FetchOlderThan for a list view: it pages back the same
// way but downloads what FetchSummaries does, not the bodies.
func (c *Client) FetchOlderSummaries(ctx context.Context, mailboxName string, beforeUID uint32, limit int) ([]db.Message, error) {
	msgs, _, err := c.fetchOlder(ctx, mailboxName, beforeUID, limit, c.fetchSummaryPage)
	return msgs, err
}

// fetchSet is fetchNumSet or fetchSummaryPage. cut reports that the oldest
// messages asked for were left out to keep the download within bounds.
type fetchSet func(ctx context.Context, mailboxName string, numSet imap.NumSet) (msgs []db.Message, cut bool, err error)

func (c *Client) fetchSummaryPage(ctx context.Context, mailboxName string, numSet imap.NumSet) ([]db.Message, bool, error) {
	msgs, err := c.fetchSummaryNumSet(ctx, mailboxName, numSet)
	return msgs, false, err
}

func (c *Client) fetchOlder(ctx context.Context, mailboxName string, beforeUID uint32, limit int, fetch fetchSet) ([]db.Message, bool, error) {
	if c.conn == nil {
		return nil, false, fmt.Errorf("not connected")
	}
	if beforeUID <= 1 || limit <= 0 {
		return nil, false, nil
	}
	defer c.applyDeadline(ctx)()

	if err := c.selectForUIDRead(ctx, mailboxName); err != nil {
		return nil, false, err
	}

	// Ask which UIDs actually exist below the cutoff rather than assuming a
	// contiguous range — UIDs are sparse wherever mail has been deleted or
	// moved, so a blind 1:beforeUID-1 fetch would mostly request nothing.
	searchData, err := c.conn.UIDSearch(&imap.SearchCriteria{
		UID: []imap.UIDSet{{imap.UIDRange{Start: 1, Stop: imap.UID(beforeUID - 1)}}},
	}, nil).Wait()
	if err != nil {
		return nil, false, fmt.Errorf("uid search: %w", err)
	}
	uids, err := searchUIDs(searchData)
	if err != nil {
		return nil, false, err
	}
	if len(uids) == 0 {
		return nil, false, nil
	}
	// searchUIDs is ascending; the newest of the older messages are the ones the
	// user is about to scroll into, so take from the tail.
	more := len(uids) > limit
	if more {
		uids = uids[len(uids)-limit:]
	}
	msgs, cut, err := fetch(ctx, mailboxName, imap.UIDSetNum(uids...))
	return msgs, more || cut, err
}

// FetchByUID fetches one message for a detail view without downloading a
// whole page of the mailbox. The UID, not a sequence number, identifies it.
func (c *Client) FetchByUID(ctx context.Context, mailboxName string, uid uint32) (db.Message, error) {
	if err := validateUIDs([]uint32{uid}); err != nil {
		return db.Message{}, err
	}
	if c.conn == nil {
		return db.Message{}, fmt.Errorf("not connected")
	}
	defer c.applyDeadline(ctx)()

	if err := c.selectForUIDRead(ctx, mailboxName); err != nil {
		return db.Message{}, err
	}
	msgs, _, err := c.fetchNumSet(ctx, mailboxName, imap.UIDSetNum(imap.UID(uid)))
	if err != nil {
		return db.Message{}, err
	}
	if len(msgs) == 0 {
		return db.Message{}, fmt.Errorf("message uid %d not found", uid)
	}
	return msgs[0], nil
}

// FetchRaw returns one message's complete RFC 822 bytes without marking it
// read. It is for features that need the exact bytes, such as verifying a
// signature; the caller must not store the result. A message over
// maxMessageBytes is refused with ErrMessageTooLarge.
func (c *Client) FetchRaw(ctx context.Context, mailboxName string, uid uint32) ([]byte, error) {
	if err := validateUIDs([]uint32{uid}); err != nil {
		return nil, err
	}
	if c.conn == nil {
		return nil, fmt.Errorf("not connected")
	}
	defer c.applyDeadline(ctx)()

	if err := c.selectForUIDRead(ctx, mailboxName); err != nil {
		return nil, err
	}
	sizes, err := c.messageSizes(imap.UIDSetNum(imap.UID(uid)))
	if err != nil {
		return nil, err
	}
	if len(sizes) > 0 && sizes[0].size > maxMessageBytes {
		return nil, tooLarge("this message", sizes[0].size)
	}
	section := &imap.FetchItemBodySection{Peek: true}
	msgs, err := c.conn.Fetch(imap.UIDSetNum(imap.UID(uid)), &imap.FetchOptions{
		UID:         true,
		BodySection: []*imap.FetchItemBodySection{section},
	}).Collect()
	if err != nil {
		return nil, fmt.Errorf("fetch: %w", err)
	}
	for _, msg := range msgs {
		for _, s := range msg.BodySection {
			if len(s.Bytes) > 0 {
				return s.Bytes, nil
			}
		}
	}
	return nil, fmt.Errorf("message uid %d not found", uid)
}

// fetchNumSet fetches and parses a set of messages. Parse failures skip the
// individual message rather than failing the batch — one malformed message
// must not cost the user the whole page.
//
// It asks for the sizes first. A message over maxMessageBytes comes back
// without most of its body (see fetchOversized), and once maxPageBytes is
// reached the older messages are left out and cut is true.
func (c *Client) fetchNumSet(ctx context.Context, mailboxName string, numSet imap.NumSet) (results []db.Message, cut bool, err error) {
	sizes, err := c.messageSizes(numSet)
	if err != nil {
		return nil, false, err
	}
	whole, oversized, cut := planPage(sizes)
	if len(whole) > 0 {
		if results, err = c.fetchWhole(ctx, mailboxName, imap.UIDSetNum(whole...)); err != nil {
			return nil, false, err
		}
	}
	if len(oversized) > 0 {
		large, err := c.fetchOversized(ctx, mailboxName, oversized, sizes)
		if err != nil {
			return nil, false, err
		}
		results = append(results, large...)
	}
	sort.Slice(results, func(i, j int) bool { return results[i].UID < results[j].UID })
	return results, cut, nil
}

// fetchWhole downloads and parses complete messages.
func (c *Client) fetchWhole(ctx context.Context, mailboxName string, numSet imap.NumSet) ([]db.Message, error) {
	bodySection := &imap.FetchItemBodySection{Peek: true}
	headerSection := &imap.FetchItemBodySection{Specifier: imap.PartSpecifierHeader, Peek: true}
	// No BODYSTRUCTURE: the body is parsed from BodySection, and iCloud sends
	// multipart structures go-imap can't parse, failing the whole fetch (#62).
	msgs, err := c.fetchWithEnvelope(ctx, mailboxName, numSet, &imap.FetchOptions{
		UID:          true,
		Flags:        true,
		InternalDate: true,
		BodySection:  []*imap.FetchItemBodySection{bodySection, headerSection},
	})
	if err != nil {
		return nil, fmt.Errorf("fetch: %w", err)
	}

	var results []db.Message
	for _, msg := range msgs {
		parsed, err := parseIMAPMessage(msg)
		if err != nil {
			continue
		}
		results = append(results, parsed)
	}
	return results, nil
}

// summaryTextBytes is how much of a message's body a list fetch downloads to
// build a preview: enough for the opening of the text in nearly every message.
// summaryDeepTextBytes is the larger slice asked for only when the first did
// not hold a preview's worth (summaryPreviewRunes) of readable text, which is
// an HTML-only message that opens with its title and stylesheet.
const (
	summaryTextBytes     = 4 << 10
	summaryDeepTextBytes = 48 << 10
	summaryPreviewRunes  = 200
)

// FetchSummaries returns the newest limit messages of a mailbox for a list
// view: envelope, flags, date, and the opening of the text in BodyText. Bodies
// and attachments are not downloaded, so a page costs a few kilobytes a
// message however large the messages are. Everything else FetchByUID fills
// (the HTML body, attachments, headers) stays empty.
func (c *Client) FetchSummaries(ctx context.Context, mailboxName string, limit int) ([]db.Message, error) {
	msgs, _, err := c.FetchSummariesExcept(ctx, mailboxName, limit, nil, 0)
	return msgs, err
}

// FetchSummariesExcept is FetchSummaries for a caller that kept what an
// earlier fetch returned. known lists the UIDs it still holds, stored under
// the UIDVALIDITY knownValidity: for those only the UID and flags come back,
// so a refresh that finds nothing new downloads no summaries at all.
//
// The mailbox's current UIDVALIDITY is returned too. When it differs from
// knownValidity the stored UIDs name other messages, so known is ignored and
// every summary comes back complete.
func (c *Client) FetchSummariesExcept(ctx context.Context, mailboxName string, limit int, known []uint32, knownValidity uint32) ([]db.Message, uint32, error) {
	if c.conn == nil {
		return nil, 0, fmt.Errorf("not connected")
	}
	defer c.applyDeadline(ctx)()

	selectData, err := c.conn.Select(mailboxName, &imap.SelectOptions{ReadOnly: true}).Wait()
	if err != nil {
		return nil, 0, fmt.Errorf("select %s: %w", mailboxName, err)
	}
	validity := selectData.UIDValidity
	c.readUIDValidity = validity
	total := selectData.NumMessages
	if total == 0 {
		return nil, validity, nil
	}
	start := uint32(1)
	if limit > 0 && total > uint32(limit) {
		start = total - uint32(limit) + 1
	}
	seqSet := imap.SeqSetNum()
	seqSet.AddRange(start, total)
	if len(known) == 0 || knownValidity == 0 || knownValidity != validity {
		msgs, err := c.fetchSummaryNumSet(ctx, mailboxName, seqSet)
		return msgs, validity, err
	}

	state, err := c.conn.Fetch(seqSet, &imap.FetchOptions{UID: true, Flags: true}).Collect()
	if err != nil {
		return nil, validity, fmt.Errorf("fetch state: %w", err)
	}
	held := make(map[uint32]bool, len(known))
	for _, uid := range known {
		held[uid] = true
	}
	var missing []imap.UID
	for _, msg := range state {
		if !held[uint32(msg.UID)] {
			missing = append(missing, msg.UID)
		}
	}
	fresh := make(map[uint32]db.Message, len(missing))
	if len(missing) > 0 {
		msgs, err := c.fetchSummaryNumSet(ctx, mailboxName, imap.UIDSetNum(missing...))
		if err != nil {
			return nil, validity, err
		}
		for _, m := range msgs {
			fresh[m.UID] = m
		}
	}
	out := make([]db.Message, 0, len(state))
	for _, msg := range state {
		if held[uint32(msg.UID)] {
			out = append(out, envelopeMessage(msg))
			continue
		}
		// A message removed between the two commands is just not there any more.
		if m, ok := fresh[uint32(msg.UID)]; ok {
			out = append(out, m)
		}
	}
	return out, validity, nil
}

// summarySections are the two pieces of a message a list fetch asks for in
// place of the whole of it: the header fields that say how the body is
// encoded, and the first size bytes of the body.
func summarySections(size int64) []*imap.FetchItemBodySection {
	return []*imap.FetchItemBodySection{
		{
			Specifier:    imap.PartSpecifierHeader,
			HeaderFields: []string{"Content-Type", "Content-Transfer-Encoding"},
			Peek:         true,
		},
		{
			Specifier: imap.PartSpecifierText,
			Partial:   &imap.SectionPartial{Offset: 0, Size: size},
			Peek:      true,
		},
	}
}

// sectionBytes returns the fetched body section with the given specifier.
func sectionBytes(msg *imapclient.FetchMessageBuffer, specifier imap.PartSpecifier) []byte {
	for _, section := range msg.BodySection {
		if section.Section != nil && section.Section.Specifier == specifier {
			return section.Bytes
		}
	}
	return nil
}

// summaryPreview is the preview text of a message fetched with
// summarySections(size), and whether a larger slice could improve on it: this
// one was cut, and held no text or only a few words taken from HTML. Plain
// text is taken as it comes, however short, because a larger slice would only
// return the same part again.
func summaryPreview(msg *imapclient.FetchMessageBuffer, size int64) (preview string, thin bool) {
	body := sectionBytes(msg, imap.PartSpecifierText)
	text, fromHTML := previewText(sectionBytes(msg, imap.PartSpecifierHeader), body)
	// The cut can land inside a character; drop the broken tail.
	preview = strings.ToValidUTF8(sanitizeControl(text), "")
	cut := int64(len(body)) >= size
	thin = cut && (preview == "" || fromHTML && utf8.RuneCountInString(preview) < summaryPreviewRunes)
	return preview, thin
}

// fetchSummaryNumSet fetches a set of messages the way FetchSummaries
// describes.
func (c *Client) fetchSummaryNumSet(ctx context.Context, mailboxName string, numSet imap.NumSet) ([]db.Message, error) {
	msgs, err := c.fetchWithEnvelope(ctx, mailboxName, numSet, &imap.FetchOptions{
		UID:          true,
		Flags:        true,
		InternalDate: true,
		BodySection:  summarySections(summaryTextBytes),
	})
	if err != nil {
		return nil, fmt.Errorf("fetch: %w", err)
	}

	results := make([]db.Message, 0, len(msgs))
	var deep []imap.UID
	for _, msg := range msgs {
		m := envelopeMessage(msg)
		var thin bool
		m.BodyText, thin = summaryPreview(msg, summaryTextBytes)
		if thin {
			deep = append(deep, msg.UID)
		}
		results = append(results, m)
	}
	if len(deep) == 0 {
		return results, nil
	}

	// The list is complete without these previews, so failing to get them does
	// not fail the fetch.
	more, err := c.conn.Fetch(imap.UIDSetNum(deep...), &imap.FetchOptions{
		UID:         true,
		BodySection: summarySections(summaryDeepTextBytes),
	}).Collect()
	if err != nil {
		return results, nil
	}
	previews := make(map[uint32]string, len(more))
	for _, msg := range more {
		previews[uint32(msg.UID)], _ = summaryPreview(msg, summaryDeepTextBytes)
	}
	for i := range results {
		if preview := previews[results[i].UID]; len(preview) > len(results[i].BodyText) {
			results[i].BodyText = preview
		}
	}
	return results, nil
}

// previewText returns the opening text of a message from the header fields
// that describe its body and the first bytes of that body, and whether that
// text was taken from HTML for want of a plain-text part. The body is cut at
// an arbitrary byte, usually inside a part, so unlike parseBody this keeps
// whatever a part held before the cut.
func previewText(header, body []byte) (text string, fromHTML bool) {
	if len(body) == 0 {
		return "", false
	}
	// Servers send the blank line that ends the header with the fields; make
	// sure of it, or the body would be read as more header.
	head := slices.Concat(bytes.TrimRight(header, "\r\n"), []byte("\r\n\r\n"))
	r, err := newPartWalker(io.MultiReader(bytes.NewReader(head), bytes.NewReader(body)))
	if err != nil {
		return strings.TrimSpace(string(body)), false
	}

	var html string
	for {
		part, err := r.next()
		if errors.Is(err, errTooNested) && html == "" {
			return strings.TrimSpace(string(body)), false
		}
		// An unknown charset still yields a usable part. Anything else ends
		// the walk: the end of the message, or the cut.
		if err != nil && !message.IsUnknownCharset(err) {
			break
		}
		ct, _, _ := mime.ParseMediaType(part.Header.Get("Content-Type"))
		if ct == "" {
			ct = "text/plain"
		}
		if (ct != "text/plain" && ct != "text/html") || contentDisposition(part) == "attachment" {
			continue
		}
		data, _ := io.ReadAll(part.Body) // a part the cut ends keeps what arrived
		if ct == "text/plain" {
			if text := strings.TrimSpace(string(data)); text != "" {
				return text, false
			}
			continue
		}
		if html == "" {
			if stripped := stripHTML(string(data)); meaningfulBodyText(stripped) {
				html = stripped
			}
		}
	}
	return html, html != ""
}

// envelopeMessage fills a message from everything in a fetch response except
// its body: UID, flags, envelope and date. Without an envelope the header
// section, if one was fetched, stands in for it; see fetchWithEnvelope.
func envelopeMessage(msg *imapclient.FetchMessageBuffer) db.Message {
	m := db.Message{
		UID: uint32(msg.UID),
	}

	for _, f := range msg.Flags {
		m.Flags = append(m.Flags, string(f))
		if f == imap.FlagSeen {
			m.Read = true
		}
		if f == imap.FlagFlagged {
			m.Starred = true
		}
	}

	if env := msg.Envelope; env != nil {
		m.Subject = sanitizeHeader(env.Subject)
		m.MessageID = sanitizeHeader(env.MessageID)
		if len(env.InReplyTo) > 0 {
			m.InReplyTo = sanitizeHeader(strings.Join(env.InReplyTo, " "))
		}
		if !env.Date.IsZero() {
			m.Date = env.Date
		}
		m.From = sanitizeHeader(addressList(env.From))
		m.To = sanitizeHeader(addressList(env.To))
		m.CC = sanitizeHeader(addressList(env.Cc))
		m.ReplyTo = sanitizeHeader(addressList(env.ReplyTo))
	} else if header := sectionBytes(msg, imap.PartSpecifierHeader); len(header) > 0 {
		applyEnvelopeHeader(&m, header)
	}
	// Fallback: some servers (Dovecot) may omit envelope date for system messages.
	// INTERNALDATE is always present and never zero.
	if m.Date.IsZero() && !msg.InternalDate.IsZero() {
		m.Date = msg.InternalDate
	}
	return m
}

func parseIMAPMessage(msg *imapclient.FetchMessageBuffer) (db.Message, error) {
	m := envelopeMessage(msg)

	for _, section := range msg.BodySection {
		raw := section.Bytes
		if len(raw) == 0 {
			continue
		}
		// Distinguish header section from body section
		if section.Section != nil && section.Section.Specifier == imap.PartSpecifierHeader {
			applyHeader(&m, raw)
			continue
		}
		applyBody(&m, raw)
	}

	return m, nil
}

// applyHeader fills what is read from a message's raw header block.
func applyHeader(m *db.Message, raw []byte) {
	m.Headers = sanitizeControl(parseAuthHeaders(raw))
	m.RawHeaders = sanitizeControl(string(raw[:min(len(raw), maxRawHeaders)]))
	m.References = sanitizeControl(parseHeaderValue(raw, "References"))
}

// applyBody parses a raw RFC 822 body into m's text, HTML, and attachments,
// sanitizing the text the same way for every caller.
func applyBody(m *db.Message, raw []byte) {
	text, html, atts := parseBody(raw)
	applyParsedBody(m, text, html, atts)
}

func applyParsedBody(m *db.Message, text, html string, atts []bodyAttachment) {
	if text != "" {
		m.BodyText = sanitizeControl(text)
	}
	if html != "" {
		// Raw control bytes are stripped here; HTML entity-encoded escapes
		// (e.g. &#27;) are neutralized downstream after decoding, before the
		// text is styled and written to the terminal.
		m.BodyHTML = sanitizeControl(html)
	}
	if len(atts) > 0 {
		m.HasAttachment = true
		m.AttachmentData = make([]db.Attachment, len(atts))
		for i, a := range atts {
			m.AttachmentData[i] = db.Attachment{
				Filename:        sanitizeHeader(a.Filename),
				ContentType:     a.ContentType,
				ContentID:       sanitizeHeader(a.ContentID),
				Disposition:     a.Disposition,
				ContentLocation: sanitizeHeader(a.ContentLocation),
				Inline:          a.Inline,
				Data:            a.Data,
				Size:            int64(len(a.Data)),
			}
		}
	}
}

// DecodeBody parses a raw MIME entity into a message carrying only the body
// fields (BodyText, BodyHTML, HasAttachment, AttachmentData), exactly as sync
// would store them. It is used for content that never reaches the database,
// such as a decrypted message.
func DecodeBody(raw []byte) db.Message {
	var m db.Message
	applyBody(&m, raw)
	return m
}

// sanitizeControl strips C0 control bytes (and DEL) that a terminal would
// interpret as escape sequences from untrusted message text, preserving only
// tab and newline. CRLF retains its newline; bare CR is removed. Message content is rendered straight to
// the user's terminal, so without this an attacker could embed ANSI/OSC
// sequences in a subject, address, filename, or body and — when the message is
// viewed — hijack the clipboard (OSC 52), spoof the UI, or move the cursor.
// C1 controls (U+0080–U+009F) go too: xterm, VTE and others act on them in UTF-8.
// NEL (U+0085) is a line break, so it becomes one.
func sanitizeControl(s string) string {
	return strings.Map(func(r rune) rune {
		switch {
		case r == '\t', r == '\n':
			return r
		case r == 0x85:
			return '\n'
		case unicode.IsControl(r):
			return -1
		}
		return r
	}, s)
}

// sanitizeHeader is sanitizeControl for a value that is one line. An encoded
// word can hold a line break, and a name with one could draw a line of its own
// under the sender, such as a false signature result.
func sanitizeHeader(s string) string {
	return strings.Map(func(r rune) rune {
		switch r {
		case '\t', '\n', 0x2028, 0x2029:
			return ' '
		}
		return r
	}, sanitizeControl(s))
}

// maxRawHeaders caps the raw header block kept for display; real headers are a few KB.
const maxRawHeaders = 64 << 10

func parseHeaderValue(raw []byte, name string) string {
	return normalizeHeaderWhitespace(headerFields(raw).Get(name))
}

// headerFields reads a raw header block up to its blank line, unfolding each
// field. net/textproto gives up at the first malformed line, which would let a
// sender hide the mail server's own verdict with one bad header; here a line
// that is not a field is left out along with its continuation lines. A field
// with control bytes in its value is kept, for the caller to clean: leaving it
// out would let a forged field further down stand in for the server's.
func headerFields(raw []byte) textproto.MIMEHeader {
	fields := textproto.MIMEHeader{}
	var key string // empty while there is no field to add to
	var value []byte
	flush := func() {
		if key != "" {
			fields[key] = append(fields[key], string(value))
		}
		key = ""
	}
	for len(raw) > 0 {
		var line []byte
		line, raw, _ = bytes.Cut(raw, []byte("\n"))
		line = bytes.TrimSuffix(line, []byte("\r"))
		if len(line) == 0 {
			break
		}
		if line[0] == ' ' || line[0] == '\t' {
			if key != "" {
				value = append(append(value, ' '), bytes.Trim(line, " \t")...)
			}
			continue
		}
		flush()
		if name, rest, ok := bytes.Cut(line, []byte(":")); ok && isHeaderName(name) {
			key = textproto.CanonicalMIMEHeaderKey(string(name))
			value = append(value[:0], bytes.Trim(rest, " \t")...)
		}
	}
	flush()
	return fields
}

// isHeaderName reports whether b can name a header field: printable ASCII
// without spaces (RFC 5322, 2.2).
func isHeaderName(b []byte) bool {
	for _, c := range b {
		if c <= ' ' || c > '~' {
			return false
		}
	}
	return len(b) > 0
}

func normalizeHeaderWhitespace(s string) string {
	return strings.Join(strings.Fields(strings.TrimSpace(s)), " ")
}

// parseAuthHeaders extracts SPF, DKIM, DMARC, Return-Path, Received, and
// List-Unsubscribe headers from raw MIME header text. Returns a compact
// display string of "Label\nvalue\n" pairs.
func parseAuthHeaders(raw []byte) string {
	hdr := headerFields(raw)

	type authLine struct{ label, value string }
	var lines []authLine
	// The readers of this text split it into lines, so a value must be one.
	add := func(label, value string) {
		lines = append(lines, authLine{label, sanitizeHeader(value)})
	}

	// Authentication-Results: compound auth info
	if v := hdr.Get("Authentication-Results"); v != "" {
		add("Authentication-Results", v)
	}
	// Received-SPF: SPF check result
	if v := hdr.Get("Received-SPF"); v != "" {
		add("Received-SPF", v)
	}
	// DKIM-Signature (truncated — just show presence and domain)
	if v := hdr.Get("DKIM-Signature"); v != "" {
		// Extract d= tag if present
		domain := ""
		for _, part := range strings.Split(v, ";") {
			kv := strings.SplitN(strings.TrimSpace(part), "=", 2)
			if len(kv) == 2 && strings.TrimSpace(kv[0]) == "d" {
				domain = strings.TrimSpace(kv[1])
			}
		}
		if domain != "" {
			add("DKIM-Signature", "present (d="+domain+")")
		} else {
			add("DKIM-Signature", "present")
		}
	}
	// Return-Path
	if v := hdr.Get("Return-Path"); v != "" {
		add("Return-Path", v)
	}
	// Received: most recent hop only
	if v := hdr.Get("Received"); v != "" {
		// Show only first Received header (most recent hop)
		add("Received", v)
	}
	// X-Spam headers
	if v := hdr.Get("X-Spam-Status"); v != "" {
		add("X-Spam-Status", v)
	}
	if v := hdr.Get("X-Spam-Score"); v != "" {
		add("X-Spam-Score", v)
	}
	// List-Unsubscribe: kept so the UI can offer one-key unsubscribe. The
	// -Post companion marks RFC 8058 one-click support (unsubscribe via a
	// single background POST instead of a browser round-trip).
	if v := hdr.Get("List-Unsubscribe"); v != "" {
		add("List-Unsubscribe", v)
		if p := hdr.Get("List-Unsubscribe-Post"); p != "" {
			add("List-Unsubscribe-Post", p)
		}
	}

	if len(lines) == 0 {
		return ""
	}

	var out strings.Builder
	for _, l := range lines {
		out.WriteString(l.label)
		out.WriteByte('\n')
		out.WriteString(l.value)
		out.WriteByte('\n')
	}
	return out.String()
}

// errTooNested reports a multipart more than maxMIMEDepth levels down, or more
// than maxBodyParts of them in all.
var errTooNested = errors.New("too many nested multiparts")

// partWalker reads the parts of a message in order, as mail.Reader does.
// mail.Reader descends through any number of nested multiparts within one call,
// so a caller cannot bound it; next stops at a limit instead.
type partWalker struct {
	root    *message.Entity // until the first call to next
	readers []message.MultipartReader
	opened  int // multiparts entered so far
}

func newPartWalker(r io.Reader) (*partWalker, error) {
	root, err := message.Read(r)
	if err != nil {
		return nil, err
	}
	return &partWalker{root: root}, nil
}

// next returns the next part that is not a multipart, io.EOF after the last
// one, or errTooNested. With an error for which message.IsUnknownCharset is
// true the part is usable too.
func (w *partWalker) next() (*mail.Part, error) {
	for {
		entity, err := w.root, error(nil)
		w.root = nil
		if entity == nil {
			if len(w.readers) == 0 {
				return nil, io.EOF
			}
			entity, err = w.readers[len(w.readers)-1].NextPart()
			if err == io.EOF {
				w.readers = w.readers[:len(w.readers)-1]
				continue
			}
			if err != nil && !message.IsUnknownCharset(err) {
				return nil, err
			}
		}
		nested := entity.MultipartReader()
		if nested == nil {
			return &mail.Part{Header: &entity.Header, Body: entity.Body}, err
		}
		if len(w.readers) == maxMIMEDepth || w.opened == maxBodyParts {
			return nil, errTooNested
		}
		w.opened++
		w.readers = append(w.readers, nested)
	}
}

// unparsedText is the text shown for a message that cannot be taken apart: its
// source, as far as maxBodyTextBytes allows.
func unparsedText(raw []byte) string {
	if int64(len(raw)) > maxBodyTextBytes {
		// The cut can land inside a character; drop the broken tail.
		raw = bytes.ToValidUTF8(raw[:maxBodyTextBytes], nil)
	}
	return strings.TrimSpace(string(raw))
}

func parseBody(raw []byte) (text, html string, attachments []bodyAttachment) {
	r, err := newPartWalker(bytes.NewReader(raw))
	if err != nil {
		return unparsedText(raw), "", nil
	}

	ordinal := -1
	tooDeep := false
	var tnef tnefmail.Result // the first body found in a TNEF part
	var richTextOnly []bodyAttachment
	tnefCIDs := map[int]string{}
	for {
		part, err := r.next()
		if errors.Is(err, io.EOF) {
			break
		}
		if errors.Is(err, errTooNested) {
			// Keep what came before it. Reading on would mean passing the
			// rest of the message through every level again.
			tooDeep = true
			break
		}
		// An unknown charset still yields a usable part whose body reads as raw
		// bytes, so keep going; only a genuine error aborts the message.
		if err != nil && !message.IsUnknownCharset(err) {
			break
		}
		if ordinal++; ordinal >= maxBodyParts {
			break
		}
		ct, params, _ := mime.ParseMediaType(part.Header.Get("Content-Type"))
		if ct == "" {
			ct = "text/plain"
		}
		disposition := contentDisposition(part)
		// The message was bounded when it was fetched. What is shown as text is
		// bounded further, because rendering it costs far more than keeping it.
		body := part.Body
		isText := (ct == "text/plain" || ct == "text/html") && disposition != "attachment"
		if isText {
			body = io.LimitReader(body, maxBodyTextBytes)
		}
		data, readErr := io.ReadAll(body)
		if readErr != nil {
			continue
		}
		if isText && int64(len(data)) == maxBodyTextBytes {
			// The cut can land inside a character; drop the broken tail.
			data = bytes.ToValidUTF8(data, nil)
		}
		contentID := normalizeCID(part.Header.Get("Content-ID"))
		asAttachment := func() bodyAttachment {
			return bodyAttachment{
				Filename:        filenameFromPart(part, params, ct),
				ContentType:     ct,
				ContentID:       contentID,
				Disposition:     disposition,
				ContentLocation: normalizeContentLocation(part.Header.Get("Content-Location")),
				Inline:          disposition == "inline" || (contentID != "" && disposition != "attachment"),
				Data:            data,
				Ordinal:         ordinal,
			}
		}
		addAttachment := func() { attachments = append(attachments, asAttachment()) }
		switch {
		case strings.HasPrefix(ct, "multipart/"):
		// Outlook's winmail.dat: list the files packed inside it instead.
		case tnefmail.IsTNEF(ct):
			res, err := tnefmail.Unpack(data)
			// winmail.dat itself stays listed when something in it can't be.
			if err != nil || res.Incomplete || len(attachments)+len(res.Files) > maxBodyParts {
				addAttachment()
			}
			if err != nil || len(attachments)+len(res.Files) > maxBodyParts {
				break
			}
			if tnef.HTML == "" && tnef.Text == "" {
				tnef = res
			}
			if res.RichTextOnly && !res.Incomplete {
				richTextOnly = append(richTextOnly, asAttachment())
			}
			for _, f := range res.Files {
				if f.ContentID != "" {
					tnefCIDs[len(attachments)] = f.ContentID
				}
				attachments = append(attachments, bodyAttachment{
					Filename:    f.Name,
					ContentType: f.ContentType,
					Disposition: "attachment",
					Data:        f.Data,
					Ordinal:     ordinal,
				})
			}
		// A text part explicitly marked as an attachment (e.g. a .txt file) is a
		// file, not the message body.
		case disposition == "attachment":
			addAttachment()
		// Delivery and read-receipt reports and the original's headers that a
		// bounce carries are protocol metadata for mail software, not files the
		// user was sent; the human-readable explanation is the text part.
		case isReportMetadata(ct):
		case ct == "text/plain":
			if text == "" {
				text = strings.TrimSpace(string(data))
			}
		case ct == "text/html":
			if html == "" {
				html = string(data)
				if text == "" {
					if stripped := stripHTML(string(data)); meaningfulBodyText(stripped) {
						text = stripped
					}
				}
			}
		default:
			addAttachment()
		}
	}
	// A message Outlook sent entirely as TNEF has no MIME body of its own.
	if text == "" && html == "" {
		text, html = tnef.Text, tnef.HTML
		if text == "" {
			if stripped := stripHTML(html); meaningfulBodyText(stripped) {
				text = stripped
			}
		}
		// Text that can't be shown must not disappear with its container.
		if text == "" && html == "" {
			attachments = append(attachments, richTextOnly...)
		}
	}
	if tooDeep && text == "" && html == "" {
		text = unparsedText(raw)
	}
	// Outlook gives ordinary files a Content-ID too, so only the ones the body
	// shows are embedded.
	if len(tnefCIDs) > 0 {
		shown := map[string]bool{}
		for _, m := range cidReference.FindAllStringSubmatch(html, -1) {
			shown[strings.ToLower(m[1])] = true
		}
		for i, cid := range tnefCIDs {
			if a := &attachments[i]; shown[strings.ToLower(cid)] {
				a.ContentID, a.Disposition, a.Inline = cid, "inline", true
			}
		}
	}
	return text, html, attachments
}

// cidReference finds the Content-IDs an HTML body refers to.
var cidReference = regexp.MustCompile(`(?i)\bcid:([^"'\s<>)]+)`)

// ExtractHTML returns the original decoded HTML body, without the terminal
// control-character filtering applied to stored messages. MIME attachments
// are excluded using the same parser as message synchronization.
func ExtractHTML(raw []byte) string {
	_, html, _ := parseBody(raw)
	return html
}

// normalizeCID strips the RFC 2045 angle brackets and surrounding whitespace
// from a Content-ID header. HTML addresses these parts as src="cid:<id>",
// where the id is the bare form, so the stored value must be the bare form too.
// Returns "" for missing or empty values.
func normalizeCID(raw string) string {
	s := strings.TrimSpace(raw)
	if s == "" {
		return ""
	}
	// A malformed header can name several ids; the first is the part's own.
	if i := strings.IndexAny(s, " \t\r\n,"); i >= 0 {
		s = s[:i]
	}
	s = strings.TrimSpace(s)
	if len(s) >= 2 && s[0] == '<' && s[len(s)-1] == '>' {
		s = s[1 : len(s)-1]
	}
	s = strings.Trim(s, "<>")
	return strings.TrimSpace(s)
}

// contentDisposition returns the lower-cased disposition type of a part, with
// parameters stripped ("inline", "attachment", or "" when absent).
func contentDisposition(part *mail.Part) string {
	raw := strings.TrimSpace(part.Header.Get("Content-Disposition"))
	if raw == "" {
		return ""
	}
	disp, _, err := mime.ParseMediaType(raw)
	if err != nil {
		// A malformed parameter list still has a usable leading token.
		disp = strings.TrimSpace(strings.SplitN(raw, ";", 2)[0])
	}
	return strings.ToLower(strings.TrimSpace(disp))
}

// normalizeContentLocation trims whitespace and quotes from a Content-Location
// header so it can be matched against an HTML src value.
func normalizeContentLocation(raw string) string {
	s := strings.TrimSpace(raw)
	s = strings.Trim(s, "<>")
	s = strings.Trim(s, `"`)
	return strings.TrimSpace(s)
}

// isReportMetadata reports whether a MIME type is the machine-readable part of
// a delivery or disposition report (RFC 3464, RFC 8098, RFC 6533) or the header
// copy of the original message that a bounce returns.
func isReportMetadata(ct string) bool {
	switch ct {
	case "message/delivery-status", "message/global-delivery-status",
		"message/disposition-notification", "message/global-disposition-notification",
		"message/global-headers", "text/rfc822-headers":
		return true
	}
	return false
}

// filenameFromPart extracts a filename from a MIME part's Content-Disposition
// or Content-Type params, falling back to "attachment.ext" based on content type.
func filenameFromPart(part *mail.Part, ctParams map[string]string, ct string) string {
	if fn := part.Header.Get("Content-Disposition"); fn != "" {
		if _, dispParams, err := mime.ParseMediaType(fn); err == nil {
			if name := dispParams["filename"]; name != "" {
				return db.DecodeFilename(name)
			}
		}
	}
	if name := ctParams["name"]; name != "" {
		return db.DecodeFilename(name)
	}
	// Fallback based on Content-Type
	ext := ".bin"
	switch {
	case strings.HasPrefix(ct, "application/pdf"):
		ext = ".pdf"
	case strings.HasPrefix(ct, "application/zip"):
		ext = ".zip"
	case ct == "message/rfc822":
		ext = ".eml"
	case strings.HasPrefix(ct, "image/"):
		parts := strings.Split(ct, "/")
		if len(parts) == 2 {
			ext = "." + parts[1]
		}
	case strings.HasPrefix(ct, "text/"):
		parts := strings.Split(ct, "/")
		if len(parts) == 2 {
			ext = "." + parts[1]
		}
	}
	return "attachment" + ext
}

// addressList joins addresses into a list that parses back into the same ones:
// names are decoded, so one can hold text that looks like another address.
func addressList(addrs []imap.Address) string {
	parts := make([]string, 0, len(addrs))
	for _, a := range addrs {
		parts = append(parts, db.FormatMailbox(a.Name, a.Mailbox+"@"+a.Host))
	}
	return strings.Join(parts, ", ")
}

// stripComments drops HTML comments. The conditional ones only Outlook reads
// ("<!--[if mso]>…<![endif]-->") hold markup whose text, such as
// <o:PixelsPerInch>96</o:PixelsPerInch>, no reader sees. A comment the text
// ends inside (a preview is cut at an arbitrary byte) is dropped to the end.
func stripComments(s string) string {
	start := strings.Index(s, "<!--")
	if start < 0 {
		return s
	}
	var b strings.Builder
	for start >= 0 {
		b.WriteString(s[:start])
		end := strings.Index(s[start+len("<!--"):], "-->")
		if end < 0 {
			return b.String()
		}
		s = s[start+len("<!--")+end+len("-->"):]
		start = strings.Index(s, "<!--")
	}
	b.WriteString(s)
	return b.String()
}

func stripHTML(s string) string {
	s = stripComments(s)
	var b strings.Builder
	inTag := false
	skipContent := false
	tagBuf := strings.Builder{}
	for _, r := range s {
		switch {
		case r == '<':
			inTag = true
			tagBuf.Reset()
		case r == '>':
			inTag = false
			tagName := strings.ToLower(strings.TrimSpace(tagBuf.String()))
			// Strip leading /
			tagName = strings.TrimPrefix(tagName, "/")
			// Get just the tag name (first word)
			if idx := strings.IndexAny(tagName, " \t\n"); idx >= 0 {
				tagName = tagName[:idx]
			}
			switch tagName {
			case "script", "style":
				// Opening tag: skip content until closing tag
				// Closing tag: resume output
				if strings.HasPrefix(strings.ToLower(strings.TrimSpace(tagBuf.String())), "/") {
					skipContent = false
				} else {
					skipContent = true
				}
			case "br", "p", "div", "tr", "li", "h1", "h2", "h3", "h4", "h5", "h6":
				b.WriteByte('\n')
			}
		case inTag:
			tagBuf.WriteRune(r)
		case !skipContent && !inTag:
			b.WriteRune(r)
		}
	}
	lines := strings.Split(b.String(), "\n")
	var out []string
	for _, l := range lines {
		l = strings.TrimSpace(l)
		if l != "" {
			out = append(out, l)
		}
	}
	return strings.Join(out, "\n")
}

func meaningfulBodyText(s string) bool {
	text := strings.Join(strings.Fields(strings.TrimSpace(s)), " ")
	if text == "" {
		return false
	}
	phrase := strings.ToLower(text)
	switch phrase {
	case "view in browser", "open in browser", "view this email in your browser", "unsubscribe", "manage preferences":
		return false
	}
	words := strings.Fields(strings.NewReplacer(
		"[", " ",
		"]", " ",
		":", " ",
		"|", " ",
		"-", " ",
		"_", " ",
	).Replace(phrase))
	contentWords := 0
	for _, word := range words {
		switch word {
		case "image", "logo", "icon", "spacer", "pixel", "tracking", "open", "view", "browser":
			continue
		default:
			contentWords++
		}
	}
	return contentWords > 0
}

// SearchTextWithValidity finds messages in mailboxName whose headers or body contain text, newest
// first, and fetches at most limit of them. The server does the matching (IMAP TEXT search), so it
// covers the whole mailbox and not only what the client has already downloaded. It also returns
// the UID epoch of the fetched messages so callers can verify the epoch before storing results in
// a local cache.
func (c *Client) SearchTextWithValidity(ctx context.Context, mailboxName string, text string, limit int) ([]db.Message, uint32, error) {
	return c.searchText(ctx, mailboxName, text, limit, c.fetchNumSet)
}

// SearchTextSummaries is SearchTextWithValidity for a list view: the matches come back as
// FetchSummaries returns them, without their bodies.
func (c *Client) SearchTextSummaries(ctx context.Context, mailboxName string, text string, limit int) ([]db.Message, error) {
	messages, _, err := c.searchText(ctx, mailboxName, text, limit, c.fetchSummaryPage)
	return messages, err
}

func (c *Client) searchText(ctx context.Context, mailboxName string, text string, limit int, fetch fetchSet) ([]db.Message, uint32, error) {
	if c.conn == nil {
		return nil, 0, fmt.Errorf("not connected")
	}
	if strings.TrimSpace(text) == "" || limit <= 0 {
		return nil, 0, nil
	}
	defer c.applyDeadline(ctx)()
	// IMAP can reset transport deadlines between responses. Close this pooled
	// connection on cancellation so a stalled server cannot hold up mail sync.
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
		return nil, 0, err
	}
	data, err := c.conn.UIDSearch(&imap.SearchCriteria{Text: []string{text}}, nil).Wait()
	if err != nil {
		return nil, 0, fmt.Errorf("uid search: %w", err)
	}
	uids, err := searchUIDs(data)
	if err != nil {
		return nil, 0, err
	}
	if len(uids) == 0 {
		return nil, validity, nil
	}
	sort.Slice(uids, func(i, j int) bool { return uids[i] > uids[j] })
	messages, _, err := fetch(ctx, mailboxName, imap.UIDSetNum(uids[:min(len(uids), limit)]...))
	sort.Slice(messages, func(i, j int) bool { return messages[i].UID > messages[j].UID })
	return messages, validity, err
}

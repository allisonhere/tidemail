package imap

import (
	"bytes"
	"context"
	"crypto/rand"
	"encoding/hex"
	"errors"
	"fmt"
	"slices"
	"strconv"
	"strings"

	"github.com/allisonhere/tidemail/internal/db"
	"github.com/allisonhere/tidemail/internal/tnefmail"
	"github.com/emersion/go-imap/v2"
	"github.com/emersion/go-imap/v2/imapclient"
)

const (
	// readablePrefixBytes is how much of a message's body FetchReadable asks
	// for first. Most mail is smaller and arrives whole in that round trip.
	readablePrefixBytes = 128 << 10
	// readableSkipBytes is the least that leaving attachments on the server
	// must save. Below it the rest of the message is fetched instead.
	readableSkipBytes = 64 << 10
	// readableInlineBytes caps the encoded size of an inline image that is
	// fetched along with the text.
	readableInlineBytes = 3 << 20
	// readableMaxParts caps how many parts a message may have and still be
	// fetched part by part.
	readableMaxParts = 64
)

// ErrStructure wraps a failure to read a message's BODYSTRUCTURE. The
// connection is not usable afterwards.
var ErrStructure = errors.New("imap: the message's structure could not be read")

// readableLeaf is one part of a message that is not itself a multipart.
type readableLeaf struct {
	path []int
	part *imap.BodyStructureSinglePart
	// wanted parts are what a reader shows; the others stay on the server.
	wanted bool
}

// FetchReadable fetches one message for reading. A message whose body fits in
// readablePrefixBytes comes back whole, exactly as FetchByUID returns it. Of a
// larger one only what a reader shows is downloaded: the text, the HTML and
// the inline images it uses. Its other attachments are listed with Part set
// and no Data, for FetchAttachment to download when one is opened.
//
// That takes the message's BODYSTRUCTURE, which some servers send in a form
// go-imap rejects (iCloud, #62). The error then ends the connection too, so a
// caller falls back to FetchByUID on a new one.
func (c *Client) FetchReadable(ctx context.Context, mailboxName string, uid uint32) (db.Message, error) {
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
	uidSet := imap.UIDSetNum(imap.UID(uid))
	first, err := c.fetchWithEnvelope(ctx, mailboxName, uidSet, &imap.FetchOptions{
		UID:          true,
		Flags:        true,
		InternalDate: true,
		BodySection: []*imap.FetchItemBodySection{
			{Specifier: imap.PartSpecifierHeader, Peek: true},
			{Specifier: imap.PartSpecifierText, Partial: &imap.SectionPartial{Size: readablePrefixBytes}, Peek: true},
		},
	})
	if err != nil {
		return db.Message{}, fmt.Errorf("fetch: %w", err)
	}
	if len(first) == 0 {
		return db.Message{}, fmt.Errorf("message uid %d not found", uid)
	}
	m := envelopeMessage(first[0])
	header := sectionBytes(first[0], imap.PartSpecifierHeader)
	if len(header) > 0 {
		applyHeader(&m, header)
	}
	prefix := sectionBytes(first[0], imap.PartSpecifierText)
	if len(prefix) < readablePrefixBytes {
		applyBody(&m, slices.Concat(header, prefix))
		return m, nil
	}

	// whole fetches the rest of the body, for a message that has nothing worth
	// leaving behind or that cannot be taken apart.
	whole := func() (db.Message, error) {
		rest, err := c.conn.Fetch(uidSet, &imap.FetchOptions{
			UID: true,
			BodySection: []*imap.FetchItemBodySection{
				{Specifier: imap.PartSpecifierText, Partial: &imap.SectionPartial{Offset: readablePrefixBytes, Size: maxMessageBytes}, Peek: true},
			},
		}).Collect()
		if err != nil {
			return db.Message{}, fmt.Errorf("fetch: %w", err)
		}
		if len(rest) == 0 {
			return db.Message{}, fmt.Errorf("message uid %d not found", uid)
		}
		tail := sectionBytes(rest[0], imap.PartSpecifierText)
		if int64(len(tail)) >= maxMessageBytes {
			return db.Message{}, tooLarge("this message", int64(len(prefix)+len(tail)))
		}
		applyBody(&m, slices.Concat(header, prefix, tail))
		return m, nil
	}

	leaves, err := c.readableLeaves(uidSet)
	if err != nil {
		return db.Message{}, err
	}
	var skippable, wanted int64
	for _, leaf := range leaves {
		if leaf.wanted {
			wanted += int64(leaf.part.Size)
		} else {
			skippable += int64(leaf.part.Size)
		}
	}
	if wanted > maxMessageBytes {
		return db.Message{}, tooLarge("this message", wanted)
	}
	if skippable < readableSkipBytes {
		return whole()
	}

	sections := make([]*imap.FetchItemBodySection, 0, 2*len(leaves))
	for _, leaf := range leaves {
		sections = append(sections, &imap.FetchItemBodySection{Specifier: imap.PartSpecifierMIME, Part: leaf.path, Peek: true})
		if leaf.wanted {
			sections = append(sections, &imap.FetchItemBodySection{Part: leaf.path, Peek: true})
		}
	}
	parts, err := c.conn.Fetch(uidSet, &imap.FetchOptions{UID: true, BodySection: sections}).Collect()
	if err != nil {
		return db.Message{}, fmt.Errorf("fetch parts: %w", err)
	}
	if len(parts) == 0 {
		return db.Message{}, fmt.Errorf("message uid %d not found", uid)
	}
	raw, ok := assembleLeaves(leaves, sectionsByPart(parts[0]))
	if !ok {
		// The server did not hand out a part's own header, and without it the
		// part cannot be named or decoded.
		return whole()
	}
	text, html, atts := parseBody(raw)
	applyParsedBody(&m, text, html, atts)
	for i, a := range atts {
		if a.Ordinal < 0 || a.Ordinal >= len(leaves) || leaves[a.Ordinal].wanted {
			continue
		}
		leaf := leaves[a.Ordinal]
		m.AttachmentData[i].Part = formatPartPath(leaf.path)
		m.AttachmentData[i].Size = decodedSize(leaf.part)
	}
	return m, nil
}

// FetchAttachment downloads one attachment FetchReadable left on the server,
// by the Part it reported for it.
func (c *Client) FetchAttachment(ctx context.Context, mailboxName string, uid uint32, part string) ([]byte, error) {
	if err := validateUIDs([]uint32{uid}); err != nil {
		return nil, err
	}
	path, err := parsePartPath(part)
	if err != nil {
		return nil, err
	}
	if c.conn == nil {
		return nil, fmt.Errorf("not connected")
	}
	defer c.applyDeadline(ctx)()

	if err := c.selectForUIDRead(ctx, mailboxName); err != nil {
		return nil, err
	}
	msgs, err := c.conn.Fetch(imap.UIDSetNum(imap.UID(uid)), &imap.FetchOptions{
		UID: true,
		BodySection: []*imap.FetchItemBodySection{
			{Specifier: imap.PartSpecifierMIME, Part: path, Peek: true},
			{Part: path, Partial: &imap.SectionPartial{Size: maxMessageBytes}, Peek: true},
		},
	}).Collect()
	if err != nil {
		return nil, fmt.Errorf("fetch: %w", err)
	}
	if len(msgs) == 0 {
		return nil, fmt.Errorf("message uid %d not found", uid)
	}
	got := sectionsByPart(msgs[0])
	header := got[sectionKey(path, imap.PartSpecifierMIME)]
	if len(header) == 0 {
		return nil, fmt.Errorf("attachment part %s not found", part)
	}
	content := got[sectionKey(path, imap.PartSpecifierNone)]
	if int64(len(content)) >= maxMessageBytes {
		return nil, tooLarge("this attachment", int64(len(content)))
	}
	// The part with its own header is a complete MIME entity, so it decodes
	// the way it would inside the message.
	raw := slices.Concat(bytes.TrimRight(header, "\r\n"), []byte("\r\n\r\n"), content)
	_, _, atts := parseBody(raw)
	if len(atts) == 0 {
		return nil, fmt.Errorf("part %s is not an attachment", part)
	}
	return atts[0].Data, nil
}

// readableLeaves reads the message's structure and lists its parts in order.
// It returns none for a message that is not multipart, has too many
// parts or nests them too deeply: such a message is fetched whole.
func (c *Client) readableLeaves(uidSet imap.UIDSet) ([]readableLeaf, error) {
	msgs, err := c.conn.Fetch(uidSet, &imap.FetchOptions{
		UID:           true,
		BodyStructure: &imap.FetchItemBodyStructure{Extended: true},
	}).Collect()
	if err != nil {
		return nil, fmt.Errorf("%w: %w", ErrStructure, err)
	}
	if len(msgs) == 0 {
		return nil, nil
	}
	multi, ok := msgs[0].BodyStructure.(*imap.BodyStructureMultiPart)
	if !ok {
		return nil, nil
	}
	var leaves []readableLeaf
	tooDeep := false
	multi.Walk(func(path []int, part imap.BodyStructure) bool {
		if len(path) > maxMIMEDepth {
			tooDeep = true
			return false
		}
		if single, ok := part.(*imap.BodyStructureSinglePart); ok {
			leaves = append(leaves, readableLeaf{path: slices.Clone(path), part: single, wanted: wantedForReading(single)})
		}
		return true
	})
	if tooDeep || len(leaves) > readableMaxParts {
		return nil, nil
	}
	return leaves, nil
}

// wantedForReading reports whether a part is something the reader shows: the
// text, the HTML, or an image the HTML embeds by Content-ID. A TNEF part
// (winmail.dat) is wanted too: it is unpacked into the files it carries,
// which needs its bytes.
func wantedForReading(part *imap.BodyStructureSinglePart) bool {
	if tnefmail.IsTNEF(part.MediaType()) {
		return true
	}
	if d := part.Disposition(); d != nil && strings.EqualFold(d.Value, "attachment") {
		return false
	}
	switch mediaType := part.MediaType(); {
	case mediaType == "text/plain", mediaType == "text/html":
		return true
	case strings.HasPrefix(mediaType, "image/"):
		return part.ID != "" && part.Size <= readableInlineBytes
	}
	return false
}

// decodedSize is the size of a part's content once decoded, from the encoded
// size the server reports.
func decodedSize(part *imap.BodyStructureSinglePart) int64 {
	if strings.EqualFold(part.Encoding, "base64") {
		// A line of 76 characters and its line break carries 57 bytes.
		return int64(part.Size) * 57 / 78
	}
	return int64(part.Size)
}

// assembleLeaves rebuilds a message from its parts' own headers and the bodies
// that were fetched, as one flat multipart in the original order, so that
// parseBody reads it as it would the message. A part left on the server keeps
// its header and has an empty body. It reports false when a header is missing.
func assembleLeaves(leaves []readableLeaf, got map[string][]byte) ([]byte, bool) {
	random := make([]byte, 12)
	rand.Read(random) //nolint:errcheck // never fails
	boundary := "tidemail-" + hex.EncodeToString(random)

	var raw bytes.Buffer
	raw.WriteString("Content-Type: multipart/mixed; boundary=" + boundary + "\r\n\r\n")
	for _, leaf := range leaves {
		header := got[sectionKey(leaf.path, imap.PartSpecifierMIME)]
		if len(bytes.TrimSpace(header)) == 0 {
			return nil, false
		}
		raw.WriteString("--" + boundary + "\r\n")
		raw.Write(bytes.TrimRight(header, "\r\n"))
		raw.WriteString("\r\n\r\n")
		raw.Write(got[sectionKey(leaf.path, imap.PartSpecifierNone)])
		raw.WriteString("\r\n")
	}
	raw.WriteString("--" + boundary + "--\r\n")
	return raw.Bytes(), true
}

// sectionsByPart indexes a fetched message's body sections by sectionKey.
func sectionsByPart(msg *imapclient.FetchMessageBuffer) map[string][]byte {
	got := make(map[string][]byte, len(msg.BodySection))
	for _, section := range msg.BodySection {
		if section.Section != nil {
			got[sectionKey(section.Section.Part, section.Section.Specifier)] = section.Bytes
		}
	}
	return got
}

func sectionKey(path []int, specifier imap.PartSpecifier) string {
	return formatPartPath(path) + "/" + string(specifier)
}

// formatPartPath writes an IMAP part number such as "1.2".
func formatPartPath(path []int) string {
	parts := make([]string, len(path))
	for i, n := range path {
		parts[i] = strconv.Itoa(n)
	}
	return strings.Join(parts, ".")
}

// parsePartPath reads an IMAP part number such as "1.2".
func parsePartPath(part string) ([]int, error) {
	fields := strings.Split(part, ".")
	if len(fields) > 16 {
		return nil, fmt.Errorf("invalid attachment part %q", part)
	}
	path := make([]int, len(fields))
	for i, field := range fields {
		n, err := strconv.Atoi(field)
		if err != nil || n < 1 {
			return nil, fmt.Errorf("invalid attachment part %q", part)
		}
		path[i] = n
	}
	return path, nil
}

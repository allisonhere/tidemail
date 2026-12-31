package imap

import (
	"bufio"
	"bytes"
	"context"
	"fmt"
	"strings"

	"github.com/allisonhere/tidemail/internal/db"
	"github.com/emersion/go-imap/v2"
	"github.com/emersion/go-imap/v2/imapclient"
	"github.com/emersion/go-message"
	"github.com/emersion/go-message/mail"
	"github.com/emersion/go-message/textproto"
)

// envelopeHeaderFields are the header fields envelopeFromHeader reads.
var envelopeHeaderFields = []string{"Date", "Subject", "From", "Reply-To", "To", "Cc", "In-Reply-To", "Message-Id"}

// isEnvelopeParseError reports whether err is go-imap refusing an ENVELOPE the
// server sent, such as an address with fewer than its four fields. go-imap
// does not export the error, and a timeout while reading an envelope carries
// the same "in envelope" prefix, so both parts of the text are needed.
func isEnvelopeParseError(err error) bool {
	if err == nil {
		return false
	}
	text := err.Error()
	return strings.Contains(text, "in envelope:") && strings.Contains(text, "imapwire: expected")
}

// fetchWithEnvelope fetches opts plus the envelope of each message in numSet
// from mailboxName, which the caller has selected read-only.
//
// One envelope go-imap can't parse fails the whole fetch and ends the
// connection. The fetch is then repeated on a new connection without
// envelopes, and envelopeMessage reads the messages' own headers instead. opts
// must therefore ask for a header section; one limited to certain fields has
// the envelope's fields added.
func (c *Client) fetchWithEnvelope(ctx context.Context, mailboxName string, numSet imap.NumSet, opts *imap.FetchOptions) ([]*imapclient.FetchMessageBuffer, error) {
	if !c.envelopeRejected {
		opts.Envelope = true
		msgs, err := c.conn.Fetch(numSet, opts).Collect()
		if !isEnvelopeParseError(err) {
			return msgs, err
		}
		if err := c.reconnectReadOnly(ctx, mailboxName); err != nil {
			return nil, fmt.Errorf("reconnect after an unreadable envelope: %w", err)
		}
		c.envelopeRejected = true
	}
	opts.Envelope = false
	for _, section := range opts.BodySection {
		if section.Specifier == imap.PartSpecifierHeader && len(section.HeaderFields) > 0 {
			section.HeaderFields = append(section.HeaderFields, envelopeHeaderFields...)
		}
	}
	return c.conn.Fetch(numSet, opts).Collect()
}

// reconnectReadOnly replaces a connection that go-imap has given up on and
// selects mailboxName again. It refuses to go on if the mailbox was renumbered
// in between, because the caller's UIDs would then name other messages. ctx's
// deadline is left on the new connection for the caller's applyDeadline to clear.
func (c *Client) reconnectReadOnly(ctx context.Context, mailboxName string) error {
	validity := c.readUIDValidity
	c.closeConn(false) //nolint:errcheck
	if err := c.Connect(ctx); err != nil {
		return err
	}
	c.applyDeadline(ctx)
	now, err := c.selectReadUIDValidity(ctx, mailboxName)
	if err != nil {
		return err
	}
	if now != validity {
		return ErrUIDValidityChanged
	}
	return nil
}

// applyEnvelopeHeader fills m from a raw header block the way envelopeMessage
// does from the server's envelope. An address field that can't be parsed is
// kept as written, so the reader still sees who a broken message is from.
func applyEnvelopeHeader(m *db.Message, raw []byte) {
	// A malformed line ends the parse; the fields before it are still returned.
	fields, _ := textproto.ReadHeader(bufio.NewReader(bytes.NewReader(raw)))
	h := mail.Header{Header: message.Header{Header: fields}}

	subject, _ := h.Subject()
	m.Subject = sanitizeHeader(subject)
	id, _ := h.MessageID()
	m.MessageID = sanitizeHeader(id)
	replies, _ := h.MsgIDList("In-Reply-To")
	m.InReplyTo = sanitizeHeader(strings.Join(replies, " "))
	if date, err := h.Date(); err == nil {
		m.Date = date
	}
	m.From = headerAddresses(&h, "From")
	m.To = headerAddresses(&h, "To")
	m.CC = headerAddresses(&h, "Cc")
	m.ReplyTo = headerAddresses(&h, "Reply-To")
	if m.ReplyTo == "" {
		// As servers do when they build an envelope (RFC 3501, 7.4.2).
		m.ReplyTo = m.From
	}
}

// WithHeaderAddresses returns m with its address fields read again from its
// cached header block. Versions before 1.17.3 stored names unquoted, so one
// address could read as several. A field the block doesn't give is kept, as is
// everything when the block may have been cut short.
func WithHeaderAddresses(m db.Message) db.Message {
	if m.RawHeaders == "" || len(m.RawHeaders) >= maxRawHeaders {
		return m
	}
	fields, _ := textproto.ReadHeader(bufio.NewReader(strings.NewReader(m.RawHeaders + "\r\n\r\n")))
	h := mail.Header{Header: message.Header{Header: fields}}
	for _, f := range []struct {
		name string
		dst  *string
	}{{"From", &m.ReplyTo}, {"Reply-To", &m.ReplyTo}, {"From", &m.From}, {"To", &m.To}, {"Cc", &m.CC}} {
		if list, err := h.AddressList(f.name); err == nil && len(list) > 0 {
			*f.dst = headerAddresses(&h, f.name)
		}
	}
	return m
}

// headerAddresses formats an address field like addressList.
func headerAddresses(h *mail.Header, field string) string {
	addrs, err := h.AddressList(field)
	if err != nil {
		text, _ := h.Text(field)
		return sanitizeHeader(normalizeHeaderWhitespace(text))
	}
	list := make([]imap.Address, 0, len(addrs))
	for _, a := range addrs {
		mailbox, host := a.Address, ""
		if at := strings.LastIndex(a.Address, "@"); at >= 0 {
			mailbox, host = a.Address[:at], a.Address[at+1:]
		}
		list = append(list, imap.Address{Name: a.Name, Mailbox: mailbox, Host: host})
	}
	return sanitizeHeader(addressList(list))
}

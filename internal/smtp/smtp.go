package smtp

import (
	"bytes"
	"context"
	"crypto/rand"
	"crypto/sha256"
	"crypto/tls"
	"encoding/base64"
	"encoding/hex"
	"errors"
	"fmt"
	"html"
	"mime"
	"mime/multipart"
	"mime/quotedprintable"
	"net"
	"net/mail"
	"net/smtp"
	"net/textproto"
	"os"
	"strings"
	"syscall"
	"time"
	"unicode/utf8"

	"github.com/allisonhere/tidemail/internal/auth"
	"github.com/allisonhere/tidemail/internal/config"
	"github.com/yuin/goldmark"
	"github.com/yuin/goldmark/extension"
	"github.com/yuin/goldmark/renderer"
	"github.com/yuin/goldmark/util"
)

var (
	smtpNewClient = smtp.NewClient
	osHostname    = os.Hostname
	smtpDial      = (&net.Dialer{Timeout: 30 * time.Second}).DialContext
	tlsDial       = func(ctx context.Context, network, addr string, cfg *tls.Config) (net.Conn, error) {
		return (&tls.Dialer{
			NetDialer: &net.Dialer{Timeout: 30 * time.Second},
			Config:    cfg,
		}).DialContext(ctx, network, addr)
	}
)

type Attachment struct {
	Name string
	Data []byte
}

// InlineImage is a MIME resource referenced by the HTML body as cid:ContentID.
type InlineImage struct {
	ContentType string
	ContentID   string // bare ID, generated once during message preparation
	Data        []byte
}

type OutgoingMessage struct {
	From         string
	To           []string
	CC           []string
	BCC          []string
	Subject      string
	Body         string
	HTMLBody     string
	InReplyTo    string
	References   string
	Attachments  []Attachment
	InlineImages []InlineImage `json:"inline_images,omitempty"`
	// Date and MessageID are stamped once, before the message is transmitted,
	// so that a copy appended to the Sent folder is byte-identical to what was
	// delivered. Generating them inside buildRaw would differ per call.
	Date      time.Time
	MessageID string
	// Protected, when set, replaces the content: the message was already
	// signed or encrypted before it was queued (see Protection). The plain
	// Body, HTMLBody, Attachments and InlineImages are then empty, so an
	// encrypted message's contents are never stored with the outgoing mail.
	Protected *Protection `json:"protected,omitempty"`
	// Draft marks a message that is being stored, not sent: the To header may be
	// empty, and Bcc is written so the draft keeps its Bcc recipients. It is
	// never set on mail that is transmitted, so Bcc never reaches a recipient.
	Draft bool `json:"-"`
}

// EnsureIdentity stamps the Date and Message-ID if they are not set yet. Call
// it before Send so BuildRaw reproduces exactly the transmitted bytes.
func (m *OutgoingMessage) EnsureIdentity(from string) {
	if m.Date.IsZero() {
		m.Date = time.Now()
	}
	if m.MessageID == "" {
		m.MessageID = newMessageID(from)
	}
}

func (m OutgoingMessage) sentAt() time.Time {
	if m.Date.IsZero() {
		return time.Now()
	}
	return m.Date
}

func (m OutgoingMessage) messageID(from string) string {
	if m.MessageID != "" {
		return m.MessageID
	}
	return newMessageID(from)
}

// newMessageID builds an RFC 5322 msg-id using the sender's domain, falling
// back to the local host when the address has none.
func newMessageID(from string) string {
	domain := "localhost"
	if addr := cleanEmail(from); addr != "" {
		if at := strings.LastIndex(addr, "@"); at >= 0 && at+1 < len(addr) {
			domain = addr[at+1:]
		}
	}
	var b [16]byte
	if _, err := rand.Read(b[:]); err != nil {
		return fmt.Sprintf("<%d@%s>", time.Now().UnixNano(), domain)
	}
	return fmt.Sprintf("<%s@%s>", hex.EncodeToString(b[:]), domain)
}

// BuildRaw returns the exact RFC822 bytes Send transmits for msg, so a caller
// can append an identical copy to the server's Sent folder. SMTP submission
// leaves no copy behind.
func BuildRaw(cfg config.AccountConfig, msg OutgoingMessage) []byte {
	return buildRaw(senderAddress(cfg, msg), msg)
}

// AccountSender resolves an account's own sending identity, independent of
// anything a message carries. Callers that must not honour a stale per-message
// From — an Outbox retry, whose message was serialized before the account was
// corrected — resolve through this instead.
func AccountSender(cfg config.AccountConfig) string {
	if cfg.From != "" {
		return cfg.From
	}
	return cfg.User
}

// senderAddress resolves the From: header value the same way Send does. A
// message that names its own From wins, so a caller can override per message.
func senderAddress(cfg config.AccountConfig, msg OutgoingMessage) string {
	if msg.From != "" {
		return msg.From
	}
	return AccountSender(cfg)
}

func Send(ctx context.Context, cfg config.AccountConfig, msg OutgoingMessage) error {
	from := senderAddress(cfg, msg)
	// The envelope (MAIL FROM) must be a bare address — Gmail rejects "Name <addr>" —
	// but the From: header should keep the display name, so clean only the envelope copy.
	envelopeFrom := cleanEmail(from)

	var allTo []string
	allTo = append(allTo, msg.To...)
	allTo = append(allTo, msg.CC...)
	allTo = append(allTo, msg.BCC...)
	if len(allTo) == 0 {
		return fmt.Errorf("no recipients")
	}
	if envelopeFrom == "" {
		return fmt.Errorf("no sender address: configure 'from' or check account user")
	}

	raw := buildRaw(from, msg)

	// Run a password command before dialing, not between EHLO and AUTH: an
	// unlock prompt can take longer than a server waits on an idle connection.
	if !cfg.UsesGoogleOAuth2() && !cfg.UsesMicrosoftOAuth2() {
		if _, err := cfg.SMTPAuthPassword(); err != nil {
			return err
		}
	}

	addr := fmt.Sprintf("%s:%d", cfg.SMTPHost, cfg.SMTPPort)

	if cfg.SMTPPort == 465 {
		return sendTLS(ctx, addr, cfg, envelopeFrom, allTo, raw)
	}
	return sendSTARTTLS(ctx, addr, cfg, envelopeFrom, allTo, raw)
}

// xoauth2Auth implements the smtp.Auth interface for XOAUTH2.
type xoauth2Auth struct {
	user, token string
}

func (a *xoauth2Auth) Start(server *smtp.ServerInfo) (string, []byte, error) {
	if !server.TLS {
		return "", nil, fmt.Errorf("OAuth requires an encrypted SMTP connection")
	}
	// Return the RAW initial-response bytes. net/smtp's Client.Auth base64-encodes
	// whatever Start returns before sending "AUTH XOAUTH2 <base64>"; encoding here
	// too would double-encode and the server rejects it with "501 5.5.2 Cannot Decode".
	resp := "user=" + a.user + "\x01auth=Bearer " + a.token + "\x01\x01"
	return "XOAUTH2", []byte(resp), nil
}

func (a *xoauth2Auth) Next(fromServer []byte, more bool) ([]byte, error) {
	if more {
		// On auth failure the server sends a challenge whose body is a JSON
		// error description (already base64-decoded by net/smtp) — surface it.
		return nil, fmt.Errorf("xoauth2 rejected: %s", fromServer)
	}
	return nil, nil
}

// passwordAuth authenticates with a password over PLAIN, or over LOGIN when
// the server offers LOGIN and not PLAIN. Exchange and some older servers do
// that, and answer AUTH PLAIN with "504 5.7.4 Unrecognized authentication type".
type passwordAuth struct {
	user, password, host string
	loginStep            int
	useLogin             bool
}

func (a *passwordAuth) Start(server *smtp.ServerInfo) (string, []byte, error) {
	var plain, login bool
	for _, mech := range server.Auth {
		switch strings.ToUpper(mech) {
		case "PLAIN":
			plain = true
		case "LOGIN":
			login = true
		}
	}
	if plain || !login {
		a.useLogin = false
		return smtp.PlainAuth("", a.user, a.password, a.host).Start(server)
	}
	// Same rules as net/smtp's PlainAuth: never send the password in the
	// clear, and never to a host other than the one configured.
	if !server.TLS && !isLocalhost(server.Name) {
		return "", nil, errors.New("unencrypted connection")
	}
	if server.Name != a.host {
		return "", nil, errors.New("wrong host name")
	}
	a.useLogin = true
	a.loginStep = 0
	return "LOGIN", nil, nil
}

func (a *passwordAuth) Next(fromServer []byte, more bool) ([]byte, error) {
	if !a.useLogin {
		if more {
			return nil, errors.New("unexpected server challenge")
		}
		return nil, nil
	}
	if !more {
		return nil, nil
	}
	// The server asks "Username:" and then "Password:". The prompt text
	// varies between servers, so go by order.
	a.loginStep++
	switch a.loginStep {
	case 1:
		return []byte(a.user), nil
	case 2:
		return []byte(a.password), nil
	}
	return nil, fmt.Errorf("unexpected server challenge: %s", fromServer)
}

func isLocalhost(name string) bool {
	return name == "localhost" || name == "127.0.0.1" || name == "::1"
}

// smtpAuth returns the smtp.Auth for the given config: XOAUTH2 for Gmail /
// Outlook accounts with a refresh token, otherwise app password over PLAIN
// or LOGIN (Gmail requires an app password + 2FA).
func smtpAuth(ctx context.Context, cfg config.AccountConfig, host string) (smtp.Auth, error) {
	var tok string
	var err error
	switch {
	case cfg.UsesGoogleOAuth2():
		tok, err = auth.GoogleAccessToken(ctx, cfg.ClientID, cfg.ClientSecret, cfg.SessionKey(), cfg.RefreshToken)
	case cfg.UsesMicrosoftOAuth2():
		tok, err = auth.MSAccessToken(ctx, cfg.ClientID, cfg.SessionKey(), cfg.RefreshToken)
	default:
		pw, err := cfg.SMTPAuthPassword()
		if err != nil {
			return nil, err
		}
		return &passwordAuth{user: cfg.SMTPLoginUser(), password: pw, host: host}, nil
	}
	if err != nil {
		return nil, fmt.Errorf("oauth2: %w", err)
	}
	return &xoauth2Auth{user: cfg.SMTPLoginUser(), token: tok}, nil
}

func sendSTARTTLS(ctx context.Context, addr string, cfg config.AccountConfig, from string, to []string, raw []byte) error {
	if (cfg.UsesGoogleOAuth2() || cfg.UsesMicrosoftOAuth2()) && !cfg.SMTPTLS {
		return fmt.Errorf("OAuth requires an encrypted SMTP connection; enable SMTP TLS (STARTTLS) or use port 465")
	}
	conn, err := smtpDial(ctx, "tcp", addr)
	if err != nil {
		return fmt.Errorf("dial smtp: %w", err)
	}
	// ctx only bounds the dial by default (net/smtp doesn't take a context for
	// the session that follows); set the deadline on the raw socket too so a
	// connection left stale by e.g. a laptop suspend/resume can't block Auth/
	// Mail/Rcpt/Data forever instead of erroring out.
	setupDeadline := time.Now().Add(30 * time.Second)
	if dl, ok := ctx.Deadline(); ok && dl.Before(setupDeadline) {
		setupDeadline = dl
	}
	_ = conn.SetDeadline(setupDeadline)

	host, _, _ := net.SplitHostPort(addr)
	client, err := smtpNewClient(conn, host)
	if err != nil {
		conn.Close()
		return fmt.Errorf("smtp client: %w", err)
	}
	defer client.Close()
	if err := client.Hello(heloName(conn)); err != nil {
		return fmt.Errorf("helo: %w", err)
	}

	if cfg.SMTPTLS {
		tlsCfg := &tls.Config{ServerName: host}
		if err := client.StartTLS(tlsCfg); err != nil {
			return fmt.Errorf("starttls: %w", err)
		}
	}

	auth, err := smtpAuth(ctx, cfg, host)
	if err != nil {
		return fmt.Errorf("smtp auth: %w", err)
	}
	if err := client.Auth(auth); err != nil {
		// A rotated password: the next send asks the password command again.
		cfg.ForgetSMTPPasswordCommand()
		return fmt.Errorf("auth: %w", err)
	}

	deadline := time.Now().Add(10 * time.Minute)
	if dl, ok := ctx.Deadline(); ok && dl.Before(deadline) {
		deadline = dl
	}
	if err := conn.SetDeadline(deadline); err != nil {
		return fmt.Errorf("submission deadline: %w", err)
	}
	return sendMail(client, from, to, raw)
}

func sendTLS(ctx context.Context, addr string, cfg config.AccountConfig, from string, to []string, raw []byte) error {
	host, _, _ := net.SplitHostPort(addr)
	tlsCfg := &tls.Config{ServerName: host}

	conn, err := tlsDial(ctx, "tcp", addr, tlsCfg)
	if err != nil {
		return fmt.Errorf("dial smtp tls: %w", err)
	}
	// See the matching comment in sendSTARTTLS: bound the whole session, not
	// just the dial, so a stale post-suspend socket errors out instead of
	// hanging Auth/Mail/Rcpt/Data indefinitely.
	setupDeadline := time.Now().Add(30 * time.Second)
	if dl, ok := ctx.Deadline(); ok && dl.Before(setupDeadline) {
		setupDeadline = dl
	}
	_ = conn.SetDeadline(setupDeadline)

	client, err := smtpNewClient(conn, host)
	if err != nil {
		conn.Close()
		return fmt.Errorf("smtp client: %w", err)
	}
	defer client.Close()
	if err := client.Hello(heloName(conn)); err != nil {
		return fmt.Errorf("helo: %w", err)
	}

	auth, err := smtpAuth(ctx, cfg, host)
	if err != nil {
		return fmt.Errorf("smtp auth: %w", err)
	}
	if err := client.Auth(auth); err != nil {
		// A rotated password: the next send asks the password command again.
		cfg.ForgetSMTPPasswordCommand()
		return fmt.Errorf("auth: %w", err)
	}

	deadline := time.Now().Add(10 * time.Minute)
	if dl, ok := ctx.Deadline(); ok && dl.Before(deadline) {
		deadline = dl
	}
	if err := conn.SetDeadline(deadline); err != nil {
		return fmt.Errorf("submission deadline: %w", err)
	}
	return sendMail(client, from, to, raw)
}

// heloName picks the name announced in EHLO. net/smtp defaults to "localhost",
// which servers enforcing reject_non_fqdn_helo_hostname (504 5.5.2) refuse.
// Preference: this machine's fully-qualified hostname, then the connection's
// local IP as an RFC 5321 address literal, which those servers accept. Never
// the sender's mail domain: that is the provider's name, not this machine's,
// and servers such as azet.sk's refuse it as an impostor (#309).
func heloName(conn net.Conn) string {
	if h, err := osHostname(); err == nil && isFQDN(h) {
		return h
	}
	if conn != nil {
		if ta, ok := conn.LocalAddr().(*net.TCPAddr); ok && ta != nil && ta.IP != nil && !ta.IP.IsUnspecified() {
			if ip4 := ta.IP.To4(); ip4 != nil {
				return "[" + ip4.String() + "]"
			}
			return "[IPv6:" + ta.IP.String() + "]"
		}
	}
	return "localhost"
}

// isFQDN reports whether h is a dotted DNS name of letters, digits, '-' and
// '.', excluding names that only resolve locally.
func isFQDN(h string) bool {
	h = strings.TrimSuffix(strings.ToLower(h), ".")
	if len(h) < 4 || len(h) > 253 || !strings.Contains(h, ".") {
		return false
	}
	for _, suffix := range []string{".local", ".localdomain", ".localhost", ".lan", ".home", ".internal"} {
		if strings.HasSuffix(h, suffix) {
			return false
		}
	}
	for _, label := range strings.Split(h, ".") {
		if label == "" || len(label) > 63 || label[0] == '-' || label[len(label)-1] == '-' {
			return false
		}
		for _, r := range label {
			if (r < 'a' || r > 'z') && (r < '0' || r > '9') && r != '-' {
				return false
			}
		}
	}
	return true
}

func sendMail(client *smtp.Client, from string, to []string, raw []byte) error {
	if err := client.Mail(from); err != nil {
		return fmt.Errorf("MAIL FROM: %w", err)
	}
	for _, addr := range to {
		if err := client.Rcpt(addr); err != nil {
			return fmt.Errorf("RCPT TO %s: %w", addr, err)
		}
	}
	w, err := client.Data()
	if err != nil {
		return fmt.Errorf("DATA: %w", err)
	}
	if _, err := w.Write(raw); err != nil {
		return fmt.Errorf("write: %w", err)
	}
	err = w.Close()
	if err != nil {
		var response *textproto.Error
		if !errors.As(err, &response) {
			return fmt.Errorf("%w: %v", ErrDeliveryUncertain, err)
		}
	}
	return err
}

// crlf converts bare LF line endings to CRLF. Bodies arrive with LF (a terminal or Android
// editor), but net/smtp rewrites them to CRLF on the wire; doing it here keeps the bytes returned
// by BuildRaw identical to what is transmitted, so a copy filed under Sent matches the sent mail.
func crlf(s string) string {
	return strings.ReplaceAll(strings.ReplaceAll(s, "\r\n", "\n"), "\n", "\r\n")
}

// encodeAddressHeader RFC 2047-encodes the display name of a "Name <addr>"
// value when it is not ASCII. Anything else, or a value net/mail can't parse,
// passes through unchanged.
func encodeAddressHeader(value string) string {
	for _, r := range value {
		if r >= utf8.RuneSelf {
			if a, err := mail.ParseAddress(value); err == nil {
				return a.String()
			}
			break
		}
	}
	return value
}

// headerLine writes one header. A line break inside a value would end the
// header and start another, so breaks and NULs become spaces: values such as
// References come from the message being answered. That also unfolds a header
// that was folded over several lines.
func headerLine(name, value string) string {
	if strings.ContainsAny(value, "\r\n\x00") {
		value = strings.Join(strings.FieldsFunc(value, func(r rune) bool {
			return r == '\r' || r == '\n' || r == 0
		}), " ")
	}
	return name + ": " + value + "\r\n"
}

func buildRaw(from string, msg OutgoingMessage) []byte {
	var hdr strings.Builder
	// Header values must be ASCII: a non-ASCII subject or display name goes out
	// as an RFC 2047 encoded-word, or strict servers reject it and clients show
	// it garbled. ASCII text passes through unchanged.
	hdr.WriteString(headerLine("From", encodeAddressHeader(from)))
	if !msg.Draft || len(msg.To) > 0 {
		hdr.WriteString(headerLine("To", strings.Join(msg.To, ", ")))
	}
	if len(msg.CC) > 0 {
		hdr.WriteString(headerLine("Cc", strings.Join(msg.CC, ", ")))
	}
	if msg.Draft && len(msg.BCC) > 0 {
		hdr.WriteString(headerLine("Bcc", strings.Join(msg.BCC, ", ")))
	}
	hdr.WriteString(headerLine("Subject", mime.QEncoding.Encode("utf-8", msg.Subject)))
	// RFC 5322 requires Date and an originator. A submission server stamps
	// these when they are missing, but a copy we APPEND to Sent is our own
	// bytes — without them it would have no date, and nothing for threading or
	// duplicate detection to key on.
	hdr.WriteString("Date: " + msg.sentAt().Format(time.RFC1123Z) + "\r\n")
	hdr.WriteString(headerLine("Message-ID", msg.messageID(from)))
	if msg.InReplyTo != "" {
		hdr.WriteString(headerLine("In-Reply-To", msg.InReplyTo))
	}
	if msg.References != "" {
		hdr.WriteString(headerLine("References", msg.References))
	}
	hdr.WriteString("MIME-Version: 1.0\r\n")
	if msg.Protected != nil {
		return append([]byte(hdr.String()), msg.Protected.assemble()...)
	}
	return append([]byte(hdr.String()), BuildEntity(msg)...)
}

// BuildEntity returns the message's content as a MIME entity (its Content-*
// headers and body, CRLF line endings) without the envelope headers. It is
// what gets signed or encrypted. Text parts are quoted-printable: that keeps
// every line within SMTP's limit however long the paragraph, declares non-ASCII
// text properly, and stops a mail server re-encoding it in transit and breaking
// a signature that covers it.
func BuildEntity(msg OutgoingMessage) []byte {
	// Part boundaries come from the Message-ID, so building a message again
	// gives the same bytes. Mail that is signed or encrypted is built before it
	// has one: use a random stand-in, because text quoting a boundary that can
	// be guessed would add or replace parts.
	if msg.MessageID == "" {
		msg.MessageID = newMessageID("")
	}
	msg.Body = crlf(msg.Body)
	msg.HTMLBody = crlf(msg.HTMLBody)
	var hdr strings.Builder

	if len(msg.Attachments) == 0 {
		if msg.HTMLBody == "" {
			hdr.WriteString("Content-Type: text/plain; charset=utf-8\r\n")
			hdr.WriteString("Content-Transfer-Encoding: quoted-printable\r\n")
			body := quotedPrintable(msg.Body)
			hdr.WriteString("\r\n")
			hdr.WriteString(body)
			// net/smtp ends the DATA stream with CRLF when the body does not; end it here so
			// the bytes match what is transmitted. (Multipart output already ends in CRLF.)
			if !strings.HasSuffix(body, "\r\n") {
				hdr.WriteString("\r\n")
			}
			return []byte(hdr.String())
		}
		// multipart/alternative: plain text + HTML
		var buf bytes.Buffer
		mw := multipart.NewWriter(&buf)
		_ = mw.SetBoundary(fmt.Sprintf("tm-%x", sha256.Sum256([]byte(msg.MessageID+"outer"))))
		hdr.WriteString("Content-Type: multipart/alternative; boundary=\"" + mw.Boundary() + "\"\r\n")
		hdr.WriteString("\r\n")
		buf.WriteString(hdr.String())
		addTextPart(mw, msg.Body)
		addHTMLAlternative(mw, msg)
		mw.Close()
		return buf.Bytes()
	}

	// Attachments present
	var buf bytes.Buffer
	mw := multipart.NewWriter(&buf)
	_ = mw.SetBoundary(fmt.Sprintf("tm-%x", sha256.Sum256([]byte(msg.MessageID+"outer"))))
	hdr.WriteString("Content-Type: multipart/mixed; boundary=\"" + mw.Boundary() + "\"\r\n")
	hdr.WriteString("\r\n")
	buf.WriteString(hdr.String())

	if msg.HTMLBody != "" {
		// Wrap text+html in multipart/alternative inside multipart/mixed
		altWriter := multipart.NewWriter(&buf)
		_ = altWriter.SetBoundary(fmt.Sprintf("tm-%x", sha256.Sum256([]byte(msg.MessageID+"inner"))))
		altHdr := textproto.MIMEHeader{"Content-Type": {"multipart/alternative; boundary=\"" + altWriter.Boundary() + "\""}}
		altPart, _ := mw.CreatePart(altHdr)
		boundary := altWriter.Boundary()
		altWriter = multipart.NewWriter(altPart)
		_ = altWriter.SetBoundary(boundary)
		addTextPart(altWriter, msg.Body)
		addHTMLAlternative(altWriter, msg)
		altWriter.Close()
	} else {
		addTextPart(mw, msg.Body)
	}

	// Attachment parts
	for _, att := range msg.Attachments {
		attHdr := textproto.MIMEHeader{
			"Content-Type":              {"application/octet-stream"},
			"Content-Disposition":       {mime.FormatMediaType("attachment", map[string]string{"filename": att.Name})},
			"Content-Transfer-Encoding": {"base64"},
		}
		addBinaryPart(mw, attHdr, att.Data)
	}

	mw.Close()
	return buf.Bytes()
}

func addHTMLAlternative(w *multipart.Writer, msg OutgoingMessage) {
	if len(msg.InlineImages) == 0 {
		addHTMLPart(w, msg.HTMLBody)
		return
	}
	boundary := fmt.Sprintf("tm-%x", sha256.Sum256([]byte(msg.MessageID+"related")))
	part, _ := w.CreatePart(textproto.MIMEHeader{
		"Content-Type": {mime.FormatMediaType("multipart/related", map[string]string{
			"boundary": boundary,
			"type":     "text/html",
		})},
	})
	related := multipart.NewWriter(part)
	_ = related.SetBoundary(boundary)
	// RFC 2387: with no start parameter, the first part is the root.
	addHTMLPart(related, msg.HTMLBody)
	for _, img := range msg.InlineImages {
		addBinaryPart(related, textproto.MIMEHeader{
			"Content-Type":              {mime.FormatMediaType(img.ContentType, nil)},
			"Content-ID":                {"<" + img.ContentID + ">"},
			"Content-Disposition":       {"inline"},
			"Content-Transfer-Encoding": {"base64"},
		}, img.Data)
	}
	related.Close()
}

func addBinaryPart(mw *multipart.Writer, hdr textproto.MIMEHeader, data []byte) {
	w, _ := mw.CreatePart(hdr)
	encoded := base64.StdEncoding.EncodeToString(data)
	for i := 0; i < len(encoded); i += 76 {
		_, _ = w.Write([]byte(encoded[i:min(i+76, len(encoded))] + "\r\n"))
	}
}

func addTextPart(mw *multipart.Writer, body string) {
	addTextual(mw, "text/plain; charset=utf-8", body)
}

func addHTMLPart(mw *multipart.Writer, html string) {
	addTextual(mw, "text/html; charset=utf-8", html)
}

func addTextual(mw *multipart.Writer, contentType, body string) {
	w, _ := mw.CreatePart(textproto.MIMEHeader{
		"Content-Type":              {contentType},
		"Content-Transfer-Encoding": {"quoted-printable"},
	})
	_, _ = w.Write([]byte(quotedPrintable(body)))
}

// quotedPrintable encodes text that already has CRLF line endings.
func quotedPrintable(s string) string {
	var buf bytes.Buffer
	w := quotedprintable.NewWriter(&buf)
	_, _ = w.Write([]byte(s))
	_ = w.Close()
	return buf.String()
}

// NewMarkdown builds the Markdown converter for outgoing mail: goldmark with
// the GitHub-flavored extensions (pipe tables, strikethrough, autolinks, task
// lists). Plain goldmark is CommonMark only, so a pipe table would be sent as
// literal text. Every converter for compose must come from here, with callers
// adding only their own options: a second hand-built converter is how GFM went
// missing on the signature-marker path. Raw HTML is sent as text (see
// rawHTMLAsText).
func NewMarkdown(opts ...goldmark.Option) goldmark.Markdown {
	base := []goldmark.Option{
		goldmark.WithExtensions(extension.GFM),
		// A lower number than goldmark's HTML renderer (1000) takes precedence.
		goldmark.WithRendererOptions(renderer.WithNodeRenderers(util.Prioritized(rawHTMLAsText{}, 500))),
	}
	return goldmark.New(append(base, opts...)...)
}

var markdownConverter = NewMarkdown()

// MarkdownToHTML converts Markdown text to HTML using goldmark.
func MarkdownToHTML(md string) string {
	var buf bytes.Buffer
	if err := markdownConverter.Convert([]byte(md), &buf); err != nil {
		return ""
	}
	return buf.String()
}

// SignatureHTML renders a signature block for the HTML part of a message.
//
// It deliberately does not go through MarkdownToHTML. Markdown folds
// consecutive lines into one paragraph, so a three-line signature arrived as a
// single run-on line in every client that prefers the HTML part — even though
// the plain-text part was correct. A signature is not prose to be reflowed; the
// lines are the point.
func SignatureHTML(sig string) string {
	sig = strings.TrimSpace(sig)
	if sig == "" {
		return ""
	}
	lines := strings.Split(strings.ReplaceAll(sig, "\r\n", "\n"), "\n")
	for i, line := range lines {
		lines[i] = html.EscapeString(line)
	}
	// A div rather than a paragraph: <p> carries a margin above as well as
	// below, which opened a gap visibly wider than the single blank line the
	// text part has. The preceding paragraph's own bottom margin is the
	// separation, and this block adds nothing on top of it.
	//
	// "-- " on its own line is the standard delimiter; clients use it to fold or
	// strip the signature, and the trailing space is part of the convention.
	return "<div>-- <br>\n" + strings.Join(lines, "<br>\n") + "</div>\n"
}

// cleanEmail extracts a bare email address from formats like "user@host" or "Name <user@host>".
func cleanEmail(s string) string {
	s = strings.TrimSpace(s)
	// "Name <addr>" format
	if idx := strings.LastIndex(s, "<"); idx >= 0 {
		if end := strings.Index(s[idx:], ">"); end >= 0 {
			return strings.TrimSpace(s[idx+1 : idx+end])
		}
	}
	// Otherwise accept a bare token: no whitespace and no stray angle brackets.
	// No "@" requirement, so a non-email login like "alice" still works (the server
	// validates the address); a leftover "<"/">" from malformed input is rejected.
	if s != "" && !strings.ContainsAny(s, " \t<>") {
		return s
	}
	return ""
}

// ErrDeliveryUncertain means the connection failed while waiting for the final
// acceptance response. Retrying automatically could deliver a duplicate.
var ErrDeliveryUncertain = errors.New("delivery not confirmed; check Sent mail before retrying")

// Offline reports whether err means no server was reached: the name did not
// resolve, or no connection was made. The message cannot have been delivered,
// and the server has said nothing against it. A refused connection does not
// count, because then a machine did answer, which points at the settings.
func Offline(err error) bool {
	var lookup *net.DNSError
	if errors.As(err, &lookup) {
		return true
	}
	var dial *net.OpError
	if !errors.As(err, &dial) || dial.Op != "dial" {
		return false
	}
	const windowsRefused = syscall.Errno(10061) // WSAECONNREFUSED
	var code syscall.Errno
	return !errors.As(dial, &code) || (code != syscall.ECONNREFUSED && code != windowsRefused)
}

func CanRetry(err error) bool {
	if err == nil || errors.Is(err, ErrDeliveryUncertain) {
		return false
	}
	var response *textproto.Error
	if errors.As(err, &response) {
		return response.Code >= 400 && response.Code < 500
	}
	return true
}

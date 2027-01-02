package imap

import (
	"context"
	"crypto/tls"
	"errors"
	"fmt"
	"mime"
	"net"
	"strings"
	"sync"
	"time"

	"github.com/allisonhere/tidemail/internal/auth"
	"github.com/allisonhere/tidemail/internal/config"
	"github.com/allisonhere/tidemail/internal/db"
	"github.com/emersion/go-imap/v2"
	imapclient "github.com/emersion/go-imap/v2/imapclient"
	"github.com/emersion/go-message/charset"
)

type MailboxInfo struct {
	Name      string
	Delimiter string
	Flags     []string
}

type Client struct {
	cfg config.AccountConfig
	// conn is the IMAP protocol client; netConn is the underlying transport it
	// rides on, retained so per-operation deadlines can be applied (go-imap v2
	// commands don't take a context, so a deadline on the socket is the only way
	// to keep a hung read from blocking forever — see applyDeadline).
	conn                *imapclient.Client
	selectedUIDValidity uint32
	netConn             net.Conn
	// connMu guards writes to netConn against interrupt, which runs on another
	// goroutine. interrupted keeps an operation that is reconnecting at that
	// moment from carrying on over a new connection.
	connMu      sync.Mutex
	interrupted bool
	// readUIDValidity is the UIDVALIDITY of the mailbox last selected for a
	// fetch.
	readUIDValidity uint32
	// envelopeRejected records that go-imap could not parse an envelope this
	// server sent, so fetches read the messages' headers instead.
	envelopeRejected bool
	// sinceRejected records that the server refused a UID SEARCH with SINCE,
	// so incremental sync searches by UID alone on this connection.
	sinceRejected bool
	// beforeRejected records that the server refused a UID SEARCH with BEFORE,
	// so retention compares the messages' dates itself on this connection.
	beforeRejected bool
	// onUpdate, when set, is invoked from the client's read goroutine whenever
	// the server sends unilateral mailbox data for the selected mailbox. Used
	// by Watcher for IMAP IDLE push notifications.
	onUpdate func(MailboxUpdate)
}

// MailboxUpdate is unilateral mailbox data relayed to NewWithUpdates' callback.
// NumMessages is set for EXISTS updates (nil for flags-only chatter);
// Expunged marks an EXPUNGE.
type MailboxUpdate struct {
	NumMessages *uint32
	Expunged    bool
}

func New(cfg config.AccountConfig) *Client {
	return &Client{cfg: cfg}
}

// NewWithUpdates returns a Client that reports unilateral mailbox updates
// (EXISTS/FLAGS/EXPUNGE while a mailbox is selected) by calling onUpdate.
// onUpdate runs on the connection's read goroutine and must not block.
func NewWithUpdates(cfg config.AccountConfig, onUpdate func(MailboxUpdate)) *Client {
	return &Client{cfg: cfg, onUpdate: onUpdate}
}

func (c *Client) Connect(ctx context.Context) error {
	if (c.cfg.UsesGoogleOAuth2() || c.cfg.UsesMicrosoftOAuth2()) && !c.cfg.IMAPTLS {
		return fmt.Errorf("OAuth requires an encrypted IMAP connection; enable IMAP TLS")
	}
	if c.cfg.IMAPLoginExposed() {
		return errors.New("IMAP TLS is off, so the password would be sent unencrypted; turn on IMAP TLS (usually port 993), or set imap_allow_unencrypted = true for this account in config.toml")
	}
	// Run a password command before dialing, not between the greeting and
	// LOGIN: an unlock prompt can take longer than a server waits on an idle
	// connection. The result is cached, so this is free after the first time.
	var password string
	if !c.cfg.UsesGoogleOAuth2() && !c.cfg.UsesMicrosoftOAuth2() {
		pw, err := c.cfg.IMAPPassword()
		if err != nil {
			return err
		}
		password = pw
	}
	addr := fmt.Sprintf("%s:%d", c.cfg.IMAPHost, c.cfg.IMAPPort)
	dialer := &net.Dialer{}
	conn, err := dialer.DialContext(ctx, "tcp", addr)
	if err != nil {
		return fmt.Errorf("dial %s: %w", addr, err)
	}
	if c.cfg.IMAPTLS {
		// Dial the TCP socket ourselves (above) and layer TLS on top, rather than
		// imapclient.DialTLS, so we keep a handle on the transport for deadlines
		// and so the handshake honors ctx.
		tlsConn := tls.Client(conn, &tls.Config{ServerName: c.cfg.IMAPHost})
		if dl, ok := ctx.Deadline(); ok {
			tlsConn.SetDeadline(dl) //nolint:errcheck
		}
		if err := tlsConn.HandshakeContext(ctx); err != nil {
			tlsConn.Close() //nolint:errcheck
			return fmt.Errorf("tls handshake %s: %w", addr, err)
		}
		tlsConn.SetDeadline(time.Time{}) //nolint:errcheck
		conn = tlsConn
	}
	if !c.setNetConn(conn) {
		conn.Close() //nolint:errcheck
		return net.ErrClosed
	}
	opts := &imapclient.Options{WordDecoder: &mime.WordDecoder{CharsetReader: charset.Reader}}
	if c.onUpdate != nil {
		notify := c.onUpdate
		opts.UnilateralDataHandler = &imapclient.UnilateralDataHandler{
			Mailbox: func(d *imapclient.UnilateralDataMailbox) { notify(MailboxUpdate{NumMessages: d.NumMessages}) },
			Expunge: func(uint32) { notify(MailboxUpdate{Expunged: true}) },
		}
	}
	client := imapclient.New(conn, opts)
	// Wait for the greeting before writing anything: QQ Mail's IMAP server
	// (QQMail XMIMAP4Server) drops a command that arrives before its greeting
	// has been processed and never answers it, so a pipelined LOGIN dies at the
	// ctx deadline with only "login: unexpected EOF" to show for it.
	if err := client.WaitGreeting(); err != nil {
		client.Close()
		c.setNetConn(nil)
		return fmt.Errorf("greeting: %w", err)
	}

	// Gmail / Outlook accounts with a refresh token authenticate over SASL
	// XOAUTH2; everything else uses an app password over IMAP LOGIN (Gmail
	// requires an app password + 2FA).
	var loginErr error
	if tok, err := c.oauthAccessToken(ctx); err != nil {
		client.Close()
		c.setNetConn(nil)
		return fmt.Errorf("oauth2: %w", err)
	} else if tok != "" {
		clear := c.applyDeadline(ctx)
		loginErr = client.Authenticate(&xoauth2Client{user: c.cfg.User, token: tok})
		clear()
	} else {
		clear := c.applyDeadline(ctx)
		loginErr = client.Login(c.cfg.User, password).Wait()
		clear()
		if loginErr != nil {
			// A rotated password: the next connection asks the password
			// command again.
			c.cfg.ForgetIMAPPasswordCommand()
		}
	}
	if loginErr != nil {
		client.Close()
		c.setNetConn(nil)
		return fmt.Errorf("login: %w", loginErr)
	}
	if err := announceID(ctx, client, conn); err != nil {
		client.Close()
		c.setNetConn(nil)
		return fmt.Errorf("id: %w", err)
	}
	c.conn = client
	return nil
}

// idTimeout caps the ID exchange for callers whose context allows longer, or
// has no deadline at all.
const idTimeout = 30 * time.Second

// announceID introduces the client to servers that refuse to serve anonymous
// ones. NetEase (163.com, 126.com, yeah.net) accepts LOGIN and then answers
// every mailbox command with "NO ... Unsafe Login. Please contact
// kefu@188.com for help" until the client has sent the RFC 2971 ID command, so
// without this a 163 account connects and then fails to select any mailbox.
//
// The exchange closes conn when ctx expires. A socket deadline isn't enough:
// go-imap resets the read deadline after every response, so a server that went
// quiet after one would leave the next read blocked forever.
func announceID(ctx context.Context, client *imapclient.Client, conn net.Conn) error {
	ctx, cancel := context.WithTimeout(ctx, idTimeout)
	defer cancel()
	// Close the raw TCP socket under TLS, so nothing waits on a close_notify
	// write to a stalled server.
	if tc, ok := conn.(*tls.Conn); ok {
		conn = tc.NetConn()
	}
	stop := context.AfterFunc(ctx, func() { conn.Close() }) //nolint:errcheck

	err := sendID(client)
	if !stop() {
		// The context expired, so the socket is closed even if the exchange
		// just managed to finish.
		return ctx.Err()
	}
	// A NO or BAD reply leaves the login intact; only a broken connection makes
	// it unusable.
	var rejected *imap.Error
	if errors.As(err, &rejected) {
		return nil
	}
	return err
}

// sendID sends the ID command if the server advertises it; the rest would
// answer BAD. The capability set is fetched explicitly because Coremail's
// greeting carries none.
func sendID(client *imapclient.Client) error {
	caps, err := client.Capability().Wait()
	if err != nil {
		return fmt.Errorf("capability: %w", err)
	}
	if !caps.Has(imap.CapID) {
		return nil
	}
	_, err = client.ID(&imap.IDData{Name: "TideMail"}).Wait()
	return err
}

// oauthAccessToken returns a fresh XOAUTH2 access token for an OAuth account, or
// "" when the account authenticates with a password.
func (c *Client) oauthAccessToken(ctx context.Context) (string, error) {
	switch {
	case c.cfg.UsesGoogleOAuth2():
		return auth.GoogleAccessToken(ctx, c.cfg.ClientID, c.cfg.ClientSecret, c.cfg.SessionKey(), c.cfg.RefreshToken)
	case c.cfg.UsesMicrosoftOAuth2():
		return auth.MSAccessToken(ctx, c.cfg.ClientID, c.cfg.SessionKey(), c.cfg.RefreshToken)
	default:
		return "", nil
	}
}

// applyDeadline bounds the IMAP commands that follow it by ctx's deadline and
// returns a func that clears the deadline again; callers use it as
// `defer c.applyDeadline(ctx)()`. go-imap v2's command results
// (.Wait()/.Collect()) block on the socket with no context awareness, so a
// stalled server read would otherwise hang indefinitely and — because the
// SessionPool serializes one operation per account — wedge every later
// operation for that account. Setting the deadline on the transport makes the
// blocked read fail; the timed-out connection is torn down and the pool dials a
// fresh one on next use.
func (c *Client) applyDeadline(ctx context.Context) func() {
	if c.netConn == nil {
		return func() {}
	}
	dl, ok := ctx.Deadline()
	if !ok {
		return func() {}
	}
	c.netConn.SetDeadline(dl) //nolint:errcheck
	return func() {
		// The operation may have replaced the connection, or lost it.
		if c.netConn != nil {
			c.netConn.SetDeadline(time.Time{}) //nolint:errcheck
		}
	}
}

// setNetConn replaces the transport. It reports false, leaving it alone, when
// the client was interrupted and must not start on a new connection.
func (c *Client) setNetConn(conn net.Conn) bool {
	c.connMu.Lock()
	defer c.connMu.Unlock()
	if conn != nil && c.interrupted {
		return false
	}
	c.netConn = conn
	return true
}

func (c *Client) Close() error {
	return c.closeConn(true)
}

// interrupt aborts whatever operation is in flight on the connection, for
// shutdown. It closes the transport rather than only expiring its deadline:
// go-imap resets the read deadline around every response it reads, so an
// expired deadline set between two responses is erased and the reader then
// blocks with no deadline at all, which hung quitting mid-sync. A closed
// socket can't be reopened, so the blocked read always fails. For TLS the raw
// TCP socket is closed, so nothing waits on a close_notify write.
func (c *Client) interrupt() {
	c.connMu.Lock()
	c.interrupted = true
	conn := c.netConn
	c.connMu.Unlock()
	if conn == nil {
		return
	}
	conn.SetDeadline(time.Now()) //nolint:errcheck
	if tc, ok := conn.(*tls.Conn); ok {
		conn = tc.NetConn()
	}
	conn.Close() //nolint:errcheck
}

// closeConn tears down the connection. When logout is true it sends a graceful
// IMAP LOGOUT first, but bounded by a short socket deadline so a wedged
// connection can't hang the caller (quitting must not wait on the network — a
// dropped TCP connection is fine for IMAP servers). Callers that have already
// expired the socket (e.g. an IDLE watcher shutting down) pass logout=false to
// skip the pointless round-trip entirely.
func (c *Client) closeConn(logout bool) error {
	if c.conn == nil {
		return nil
	}
	if logout {
		if c.netConn != nil {
			c.netConn.SetDeadline(time.Now().Add(2 * time.Second)) //nolint:errcheck
		}
		c.conn.Logout() //nolint:errcheck
	}
	err := c.conn.Close()
	c.conn = nil
	c.setNetConn(nil)
	return err
}

// Noop probes connection liveness; the SessionPool uses it to validate a
// pooled connection before reuse.
func (c *Client) Noop(ctx context.Context) error {
	if c.conn == nil {
		return fmt.Errorf("not connected")
	}
	defer c.applyDeadline(ctx)()
	return c.conn.Noop().Wait()
}

// ServerMessage is the lightweight per-message state used by sync reconciliation:
// the UID and whether the server considers the message read (\Seen) or starred
// (\Flagged).
type ServerMessage struct {
	UID     uint32
	Seen    bool
	Flagged bool
	Flags   []string
}

// ServerState returns the state of every message currently in the mailbox plus
// the mailbox's UIDVALIDITY, via one FETCH 1:* (UID FLAGS). It is the full
// snapshot SyncState falls back to; routine syncs use SyncState so a large
// mailbox is not re-downloaded each time.
func (c *Client) ServerState(ctx context.Context, mailboxName string) (msgs []ServerMessage, uidValidity uint32, err error) {
	res, err := c.SyncState(ctx, mailboxName, db.SyncToken{}, true)
	return res.Msgs, res.UIDValidity, err
}

func (c *Client) ListMailboxes(ctx context.Context) ([]MailboxInfo, error) {
	if c.conn == nil {
		return nil, fmt.Errorf("not connected")
	}
	defer c.applyDeadline(ctx)()

	cmd := c.conn.List("", "*", nil)
	data, err := cmd.Collect()
	if err != nil {
		return nil, fmt.Errorf("list mailboxes: %w", err)
	}

	var infos []MailboxInfo
	for _, mb := range data {
		info := MailboxInfo{
			Name:      mb.Mailbox,
			Delimiter: listDelimiter(mb.Delim),
		}
		for _, f := range mb.Attrs {
			info.Flags = append(info.Flags, string(f))
		}
		infos = append(infos, info)
	}
	return infos, nil
}

// MessagesPerInitialSync bounds the first sync of a mailbox: it fetches this
// many of the most recent messages rather than the entire history, which on a
// large mailbox would mean downloading every body before the UI showed
// anything. Older mail is paged in on demand — see Client.FetchOlderThan.
const MessagesPerInitialSync = 100

// MessagesPerFolderFirstSync is the smaller first page used for folders other
// than the inbox. A fetch pulls whole bodies, attachments included, and buffers
// the batch before returning — and Sent is exactly where a user's large
// outgoing attachments accumulate. Asking Gmail for 100 of those makes it drop
// the connection mid-response ("unexpected EOF") after about a minute, where 25
// completes in three seconds. Older mail still pages in on demand.
const MessagesPerFolderFirstSync = 25

func (c *Client) FetchMessages(ctx context.Context, mailboxName string, limit int) ([]db.Message, error) {
	return c.fetchMessages(ctx, mailboxName, limit, time.Time{})
}

func (c *Client) FetchSince(ctx context.Context, mailboxName string, since time.Time) ([]db.Message, error) {
	return c.fetchMessages(ctx, mailboxName, MessagesPerInitialSync, since)
}

// FetchSinceLimit returns at most limit messages. Callers processing a whole
// incremental backlog should use FetchSincePage and follow its more result.
func (c *Client) FetchSinceLimit(ctx context.Context, mailboxName string, since time.Time, limit int) ([]db.Message, error) {
	if limit <= 0 {
		limit = MessagesPerInitialSync
	}
	return c.fetchMessages(ctx, mailboxName, limit, since)
}

// AppendSent stores a copy of an outgoing message in mailboxName, flagged
// \Seen because mail you just sent is not unread. SMTP submission leaves no
// copy behind, so without this the Sent folder stays empty on any server that
// does not file submitted mail itself.
//
// APPEND writes to a mailbox without selecting it, so this does not disturb
// whichever mailbox the pooled connection currently has selected.
func (c *Client) AppendSent(ctx context.Context, mailboxName string, raw []byte, when time.Time) error {
	return c.AppendWithFlags(ctx, mailboxName, raw, when, imap.FlagSeen)
}

// AppendWithFlags stores raw in mailboxName with the given flags (for example \Seen, or
// \Seen and \Draft for a saved draft).
func (c *Client) AppendWithFlags(ctx context.Context, mailboxName string, raw []byte, when time.Time, flags ...imap.Flag) error {
	_, err := c.AppendWithFlagsUID(ctx, mailboxName, raw, when, flags...)
	return err
}

// AppendWithFlagsUID is AppendWithFlags that also reports the UID the server gave the new
// message (APPENDUID, RFC 4315). It is 0 when the server does not report one.
func (c *Client) AppendWithFlagsUID(ctx context.Context, mailboxName string, raw []byte, when time.Time, flags ...imap.Flag) (uint32, error) {
	if c.conn == nil {
		return 0, fmt.Errorf("not connected")
	}
	if len(raw) == 0 {
		return 0, fmt.Errorf("empty message")
	}
	defer c.applyDeadline(ctx)()

	cmd := c.conn.Append(mailboxName, int64(len(raw)), &imap.AppendOptions{
		Flags: flags,
		Time:  when,
	})
	if _, err := cmd.Write(raw); err != nil {
		// The literal must still be closed, or the encoder keeps hold of the
		// connection and every later command on this pooled session hangs.
		cmd.Close() //nolint:errcheck // the write error is the one worth reporting
		return 0, fmt.Errorf("append %s: %w", mailboxName, err)
	}
	if err := cmd.Close(); err != nil {
		return 0, fmt.Errorf("append %s: %w", mailboxName, err)
	}
	data, err := cmd.Wait()
	if err != nil {
		return 0, fmt.Errorf("append %s: %w", mailboxName, err)
	}
	if data == nil {
		return 0, nil
	}
	return uint32(data.UID), nil
}

// ErrUIDValidityChanged means the server renumbered a mailbox since its UIDs
// were cached, so a read or write by cached UID would hit a different message. The next
// sync notices the new UIDVALIDITY and rebuilds the cache.
var ErrUIDValidityChanged = errors.New("mailbox changed on the server; sync before trying again")

type uidValidityKey struct{}

type uidValidityExpectation struct {
	mailbox string
	value   uint32
}

// WithUIDValidity records which UIDVALIDITY the caller's cached UIDs for
// mailbox belong to. A UID read or write to that mailbox under the returned
// context refuses to run (ErrUIDValidityChanged) when the server reports a different
// one. Zero, or another mailbox, leaves the check off.
func WithUIDValidity(ctx context.Context, mailbox string, uidValidity uint32) context.Context {
	return context.WithValue(ctx, uidValidityKey{}, uidValidityExpectation{mailbox, uidValidity})
}

// selectForUIDRead selects mailbox read-only and enforces the context's
// expected UIDVALIDITY, if any, before a cached UID is used to fetch, so a
// renumbered mailbox is never read as if the old UIDs still applied.
func (c *Client) selectForUIDRead(ctx context.Context, mailboxName string) error {
	_, err := c.selectReadUIDValidity(ctx, mailboxName)
	return err
}

func (c *Client) selectReadUIDValidity(ctx context.Context, mailboxName string) (uint32, error) {
	selected, err := c.conn.Select(mailboxName, &imap.SelectOptions{ReadOnly: true}).Wait()
	if err != nil {
		return 0, fmt.Errorf("select %s: %w", mailboxName, err)
	}
	if want, ok := ctx.Value(uidValidityKey{}).(uidValidityExpectation); ok &&
		want.mailbox == mailboxName && want.value != 0 && selected.UIDValidity != want.value {
		return 0, ErrUIDValidityChanged
	}
	c.readUIDValidity = selected.UIDValidity
	return selected.UIDValidity, nil
}

// selectForUIDWrite selects mailbox read-write and enforces the context's
// expected UIDVALIDITY, if any, before UIDs are used for a write.
func (c *Client) selectForUIDWrite(ctx context.Context, mailboxName string) error {
	selected, err := c.conn.Select(mailboxName, nil).Wait()
	if err != nil {
		return fmt.Errorf("select %s: %w", mailboxName, err)
	}
	if want, ok := ctx.Value(uidValidityKey{}).(uidValidityExpectation); ok &&
		want.mailbox == mailboxName && want.value != 0 && selected.UIDValidity != want.value {
		return ErrUIDValidityChanged
	}
	c.selectedUIDValidity = selected.UIDValidity
	return nil
}

func (c *Client) MarkSeen(ctx context.Context, mailboxName string, uid uint32, seen bool) error {
	return c.MarkSeenUIDs(ctx, mailboxName, []uint32{uid}, seen)
}

// MarkSeenUIDs updates the \Seen flag for a set of UIDs with one IMAP STORE.
func (c *Client) MarkSeenUIDs(ctx context.Context, mailboxName string, uids []uint32, seen bool) error {
	if err := validateUIDs(uids); err != nil {
		return err
	}
	if len(uids) == 0 {
		return nil
	}
	if c.conn == nil {
		return fmt.Errorf("not connected")
	}
	defer c.applyDeadline(ctx)()
	if err := c.selectForUIDWrite(ctx, mailboxName); err != nil {
		return err
	}

	op := imap.StoreFlagsDel
	if seen {
		op = imap.StoreFlagsAdd
	}
	flags := &imap.StoreFlags{
		Op:     op,
		Silent: true,
		Flags:  []imap.Flag{imap.FlagSeen},
	}
	uidSet := uidSetOf(uids)
	return c.conn.Store(uidSet, flags, nil).Close()
}

// MarkFlagged adds or removes the \Flagged keyword (the "star") on a message.
func (c *Client) MarkFlagged(ctx context.Context, mailboxName string, uid uint32, flagged bool) error {
	if err := validateUIDs([]uint32{uid}); err != nil {
		return err
	}
	if c.conn == nil {
		return fmt.Errorf("not connected")
	}
	defer c.applyDeadline(ctx)()
	if err := c.selectForUIDWrite(ctx, mailboxName); err != nil {
		return err
	}

	op := imap.StoreFlagsDel
	if flagged {
		op = imap.StoreFlagsAdd
	}
	flags := &imap.StoreFlags{
		Op:     op,
		Silent: true,
		Flags:  []imap.Flag{imap.FlagFlagged},
	}
	return c.conn.Store(imap.UIDSetNum(imap.UID(uid)), flags, nil).Close()
}

// MarkAnswered adds \Answered to a message, as mail clients do when a reply
// to it is sent. Pass the cached UIDVALIDITY with WithUIDValidity so a
// renumbered folder is refused rather than flagging the wrong message.
func (c *Client) MarkAnswered(ctx context.Context, mailboxName string, uid uint32) error {
	if err := validateUIDs([]uint32{uid}); err != nil {
		return err
	}
	if c.conn == nil {
		return fmt.Errorf("not connected")
	}
	defer c.applyDeadline(ctx)()
	if err := c.selectForUIDWrite(ctx, mailboxName); err != nil {
		return err
	}
	flags := &imap.StoreFlags{Op: imap.StoreFlagsAdd, Silent: true, Flags: []imap.Flag{imap.FlagAnswered}}
	return c.conn.Store(imap.UIDSetNum(imap.UID(uid)), flags, nil).Close()
}

func (c *Client) markDeletedAndExpunge(uidSet imap.UIDSet) error {
	flags := &imap.StoreFlags{
		Op:     imap.StoreFlagsAdd,
		Silent: true,
		Flags:  []imap.Flag{imap.FlagDeleted},
	}
	if err := c.conn.Store(uidSet, flags, nil).Close(); err != nil {
		return fmt.Errorf("mark deleted: %w", err)
	}
	if c.conn.Caps().Has(imap.CapUIDPlus) || c.conn.Caps().Has(imap.CapIMAP4rev2) {
		if _, err := c.conn.UIDExpunge(uidSet).Collect(); err != nil {
			return fmt.Errorf("expunge: %w", err)
		}
		return nil
	}
	// A plain EXPUNGE removes every \Deleted message in the mailbox, including
	// ones another client flagged but has not expunged. Lift \Deleted from
	// those for the duration, then put it back.
	found, err := c.conn.UIDSearch(&imap.SearchCriteria{Flag: []imap.Flag{imap.FlagDeleted}}, nil).Wait()
	if err != nil {
		return fmt.Errorf("find other deleted messages: %w", err)
	}
	deleted, err := searchUIDs(found)
	if err != nil {
		return fmt.Errorf("find other deleted messages: %w", err)
	}
	var others imap.UIDSet
	for _, uid := range deleted {
		if !uidSet.Contains(uid) {
			others.AddNum(uid)
		}
	}
	keep := func(op imap.StoreFlagsOp) error {
		return c.conn.Store(others, &imap.StoreFlags{Op: op, Silent: true, Flags: []imap.Flag{imap.FlagDeleted}}, nil).Close()
	}
	if len(others) > 0 {
		if err := keep(imap.StoreFlagsDel); err != nil {
			return fmt.Errorf("protect other deleted messages: %w", err)
		}
	}
	_, expungeErr := c.conn.Expunge().Collect()
	if len(others) > 0 {
		if err := keep(imap.StoreFlagsAdd); err != nil && expungeErr == nil {
			return fmt.Errorf("restore other deleted messages: %w", err)
		}
	}
	if expungeErr != nil {
		return fmt.Errorf("expunge: %w", expungeErr)
	}
	return nil
}

func (c *Client) MoveMessage(ctx context.Context, mailboxName string, uid uint32, targetMailbox string) error {
	return c.MoveMessages(ctx, mailboxName, []uint32{uid}, targetMailbox)
}

// MoveMessages moves a batch of messages in one SELECT/MOVE round trip when the
// server supports MOVE. The IMAP library falls back internally when needed.
// Bulk actions must share one connection: issuing one connection per message
// trips per-user connection caps (Gmail: 15, Dovecot default: 10) and the
// overflow silently fails.
func (c *Client) MoveMessages(ctx context.Context, mailboxName string, uids []uint32, targetMailbox string) error {
	if err := validateUIDs(uids); err != nil {
		return err
	}
	if c.conn == nil {
		return fmt.Errorf("not connected")
	}
	if len(uids) == 0 {
		return nil
	}
	defer c.applyDeadline(ctx)()
	if err := c.selectForUIDWrite(ctx, mailboxName); err != nil {
		return err
	}
	uidSet := uidSetOf(uids)
	caps := c.conn.Caps()
	if !caps.Has(imap.CapMove) && !caps.Has(imap.CapIMAP4rev2) && !caps.Has(imap.CapUIDPlus) {
		// go-imap's MOVE fallback would finish with a plain EXPUNGE, removing
		// other clients' \Deleted messages too. Copy, then expunge only ours.
		validity := c.selectedUIDValidity
		if _, err := c.conn.Copy(uidSet, targetMailbox).Wait(); err != nil {
			if !isCopyUIDParseError(err) {
				return fmt.Errorf("copy to %s: %w", targetMailbox, err)
			}
			if validity == 0 {
				return &PartialMoveError{Target: targetMailbox, Err: ErrUIDValidityChanged}
			}
			recovery := New(c.cfg)
			if err := recovery.Connect(ctx); err != nil {
				return &PartialMoveError{Target: targetMailbox, Err: err}
			}
			defer recovery.Close() //nolint:errcheck
			recoveryCtx := WithUIDValidity(ctx, mailboxName, validity)
			defer recovery.applyDeadline(recoveryCtx)()
			if err := recovery.selectForUIDWrite(recoveryCtx, mailboxName); err != nil {
				return &PartialMoveError{Target: targetMailbox, Err: err}
			}
			if err := recovery.markDeletedAndExpunge(uidSet); err != nil {
				return &PartialMoveError{Target: targetMailbox, Err: err}
			}
			return nil
		}
		return c.markDeletedAndExpunge(uidSet)
	}
	var err error
	for attempt := 0; ; attempt++ {
		_, err = c.conn.Move(uidSet, targetMailbox).Wait()
		if err == nil {
			return nil
		}
		if isCopyUIDParseError(err) {
			// The MOVE succeeded; go-imap only choked parsing the COPYUID
			// resp-code on the OK response (see isCopyUIDParseError).
			return nil
		}
		if attempt == 0 && !isTransientServerError(err) {
			break
		}
		// Gmail sometimes completes the move and still answers NO, so look
		// at the source mailbox before deciding anything: if our messages
		// are gone, the move worked. This also covers a retry that fails
		// because the earlier attempt had in fact moved the mail. If the
		// check itself fails, report the original error rather than
		// re-sending a MOVE that may already have happened.
		remaining, serr := c.remainingUIDs(uidSet)
		if serr != nil {
			break
		}
		if len(remaining) == 0 {
			return nil
		}
		if !isTransientServerError(err) || attempt >= len(moveRetryDelays) {
			break
		}
		select {
		case <-time.After(moveRetryDelays[attempt]):
		case <-ctx.Done():
			return fmt.Errorf("move to %s: %w", targetMailbox, err)
		}
	}
	return fmt.Errorf("move to %s: %w", targetMailbox, err)
}

// remainingUIDs returns which of uidSet are still present in the selected mailbox.
func (c *Client) remainingUIDs(uidSet imap.UIDSet) ([]imap.UID, error) {
	found, err := c.conn.UIDSearch(&imap.SearchCriteria{UID: []imap.UIDSet{uidSet}}, nil).Wait()
	if err != nil {
		return nil, err
	}
	return searchUIDs(found)
}

// moveRetryDelays is the pause before each retry of a MOVE the server refused
// with a transient error. A var so tests can shorten it.
var moveRetryDelays = []time.Duration{500 * time.Millisecond, 1500 * time.Millisecond}

// isTransientServerError reports whether err is a tagged NO that the server
// itself calls a system failure. Gmail answers moves to [Gmail]/Trash with
// "NO System Error (Failure)" intermittently, sometimes after the move already
// happened and sometimes before it did.
func isTransientServerError(err error) bool {
	var ie *imap.Error
	if !errors.As(err, &ie) || ie.Type != imap.StatusResponseTypeNo {
		return false
	}
	return strings.Contains(strings.ToLower(ie.Text), "system error")
}

// isCopyUIDParseError reports whether err is go-imap failing to parse a COPYUID
// resp-code rather than the MOVE/COPY itself failing. Gmail returns a malformed
// `[COPYUID <validity> <src> 0]` on a successful MOVE to Trash, and go-imap
// rejects the `0` ("imap: bad number set value") because IMAP seq-numbers must
// be >= 1. Per RFC 4315 the COPYUID code only appears in a tagged OK response,
// so a parse failure here means the server completed the move — we treat it as
// success. (The failed parse also tripped go-imap's read loop and closed this
// connection; the SessionPool's NOOP probe reconnects before the next use.)
func isCopyUIDParseError(err error) bool {
	return err != nil && strings.Contains(err.Error(), "resp-code-copy")
}

func (c *Client) CreateMailbox(ctx context.Context, name string) error {
	if c.conn == nil {
		return fmt.Errorf("not connected")
	}
	defer c.applyDeadline(ctx)()
	if err := c.conn.Create(name, nil).Wait(); err != nil {
		return fmt.Errorf("create %s: %w", name, err)
	}
	return nil
}

// RenameMailbox renames a mailbox (and, on most servers, its children).
func (c *Client) RenameMailbox(ctx context.Context, oldName, newName string) error {
	if c.conn == nil {
		return fmt.Errorf("not connected")
	}
	defer c.applyDeadline(ctx)()
	if err := c.conn.Rename(oldName, newName, nil).Wait(); err != nil {
		return fmt.Errorf("rename %s: %w", oldName, err)
	}
	return nil
}

// DeleteMailbox removes a mailbox and every message in it.
func (c *Client) DeleteMailbox(ctx context.Context, name string) error {
	if c.conn == nil {
		return fmt.Errorf("not connected")
	}
	defer c.applyDeadline(ctx)()
	if err := c.conn.Delete(name).Wait(); err != nil {
		return fmt.Errorf("delete %s: %w", name, err)
	}
	return nil
}

// UnseenCounts returns the number of unread messages in each named mailbox, using STATUS (which does
// not select the mailbox). A mailbox the server will not report on is left out of the result.
func (c *Client) UnseenCounts(ctx context.Context, names []string) (map[string]uint32, error) {
	if c.conn == nil {
		return nil, fmt.Errorf("not connected")
	}
	out := make(map[string]uint32, len(names))
	for _, name := range names {
		func() {
			defer c.applyDeadline(ctx)()
			data, err := c.conn.Status(name, &imap.StatusOptions{NumUnseen: true}).Wait()
			if err != nil || data == nil || data.NumUnseen == nil {
				return
			}
			out[name] = *data.NumUnseen
		}()
		if ctx.Err() != nil {
			return out, ctx.Err()
		}
	}
	return out, nil
}

func (c *Client) DeleteMessage(ctx context.Context, mailboxName string, uid uint32) error {
	return c.DeleteMessages(ctx, mailboxName, []uint32{uid})
}

// DeleteMessages expunges a batch of messages in one SELECT/STORE/EXPUNGE round
// trip on this connection (see MoveMessages for why batching matters).
func (c *Client) DeleteMessages(ctx context.Context, mailboxName string, uids []uint32) error {
	if err := validateUIDs(uids); err != nil {
		return err
	}
	if c.conn == nil {
		return fmt.Errorf("not connected")
	}
	if len(uids) == 0 {
		return nil
	}
	defer c.applyDeadline(ctx)()
	if err := c.selectForUIDWrite(ctx, mailboxName); err != nil {
		return err
	}
	return c.markDeletedAndExpunge(uidSetOf(uids))
}

// validateUIDs rejects IMAP's wildcard representation before any command can
// select or mutate a mailbox. Reject the whole batch to avoid partial actions.
func validateUIDs(uids []uint32) error {
	for _, uid := range uids {
		if uid == 0 {
			return fmt.Errorf("message UID must be greater than zero")
		}
	}
	return nil
}

func uidSetOf(uids []uint32) imap.UIDSet {
	var set imap.UIDSet
	for _, uid := range uids {
		if uid != 0 {
			set.AddNum(imap.UID(uid))
		}
	}
	return set
}

// listDelimiter turns a LIST hierarchy delimiter into a string. A flat
// namespace reports NIL, which the library decodes as the zero rune; that means
// "no hierarchy", not a NUL delimiter.
func listDelimiter(r rune) string {
	if r == 0 {
		return ""
	}
	return string(r)
}

// MarkAllSeen searches the server, including unread mail not cached locally.
func (c *Client) MarkAllSeen(ctx context.Context, mailbox string) error {
	if c.conn == nil {
		return fmt.Errorf("not connected")
	}
	defer c.applyDeadline(ctx)()
	if err := c.selectForUIDWrite(ctx, mailbox); err != nil {
		return err
	}
	found, err := c.conn.UIDSearch(&imap.SearchCriteria{NotFlag: []imap.Flag{imap.FlagSeen}}, nil).Wait()
	if err != nil {
		return fmt.Errorf("search unread: %w", err)
	}
	uids, err := searchUIDs(found)
	if err != nil {
		return fmt.Errorf("search unread: %w", err)
	}
	for len(uids) > 0 {
		n := min(1000, len(uids))
		if err := c.conn.Store(imap.UIDSetNum(uids[:n]...), &imap.StoreFlags{Op: imap.StoreFlagsAdd, Silent: true, Flags: []imap.Flag{imap.FlagSeen}}, nil).Close(); err != nil {
			return fmt.Errorf("mark unread messages seen: %w", err)
		}
		uids = uids[n:]
	}
	return nil
}

// PartialMoveError means COPY completed but source removal could not be confirmed.
// Callers must not automatically retry the original COPY operation.
type PartialMoveError struct {
	Target string
	Err    error
}

func (e *PartialMoveError) Error() string {
	return fmt.Sprintf("copied to %s; source cleanup unconfirmed: %v", e.Target, e.Err)
}
func (e *PartialMoveError) Unwrap() error { return e.Err }

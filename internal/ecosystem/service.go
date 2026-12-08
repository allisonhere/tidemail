package ecosystem

import (
	"context"
	"database/sql"
	"errors"
	"sort"
	"strings"
	"sync"
	"sync/atomic"

	"github.com/allisonhere/tidewire"
	"github.com/allisonhere/tidewire/svc"

	"github.com/allisonhere/tidemail/internal/config"
	"github.com/allisonhere/tidemail/internal/conversation"
	"github.com/allisonhere/tidemail/internal/db"
)

// Limits on what the service hands out. They keep one request from reading
// the whole cache or filling a frame.
const (
	// MaxBodyBytes caps the plain text returned by mail.message.get.
	MaxBodyBytes = 64 << 10
	// MaxAttachmentBytes caps mail.attachment.fetch; a larger part is refused,
	// never truncated, because half a calendar part is not a calendar part.
	MaxAttachmentBytes = 256 << 10

	defaultPage = 25
	maxPage     = 100
	maxThread   = 200
	maxScan     = 500 // raw rows examined for one search page
)

// Attachment policies for [ecosystem] attachments.
const (
	AttachCalendar = "calendar"
	AttachAll      = "all"
)

// Options configure a Service.
type Options struct {
	// DB is the message cache. The service reads it and writes drafts; it
	// never syncs.
	DB *db.DB
	// Config loads the user's configuration for each draft. Nil means
	// config.Load.
	Config func() (config.Config, error)
	// Auth decides which scopes each peer holds. Nil grants nothing.
	Auth  tidewire.Authorizer
	Audit tidewire.Auditor
	// Version is reported in the welcome frame.
	Version string
	// Attachments is AttachCalendar (the default) or AttachAll.
	Attachments string
}

// Opener shows a resource in a running interface and reports whether it did.
type Opener func(ref tidewire.Ref) bool

// Service serves TideMail's mail view over TEP.
type Service struct {
	o   Options
	srv *tidewire.Server

	draftMu sync.Mutex // serializes idempotent draft creation
	opener  atomic.Pointer[Opener]
}

// NewService builds the service and its protocol server.
func NewService(o Options) (*Service, error) {
	if o.DB == nil {
		return nil, tidewire.Errorf(tidewire.CodeInvalid, "a message cache is required")
	}
	if o.Config == nil {
		o.Config = config.Load
	}
	if o.Attachments != AttachAll {
		o.Attachments = AttachCalendar
	}
	s := &Service{o: o}
	srv, err := tidewire.NewServer(tidewire.Config{
		App: App, Version: o.Version, Authorizer: o.Auth, Audit: o.Audit,
		Methods:   s.methods(),
		Events:    eventInfos(),
		Resources: []tidewire.ResourceInfo{{Type: "mail/message", Owner: true}, {Type: "mail/thread", Owner: true}, {Type: "mail/draft", Owner: true}},
		Features:  []string{"search.paged", "attachments." + o.Attachments},
		Health:    s.health,
	})
	if err != nil {
		return nil, err
	}
	s.srv = srv
	return s, nil
}

// Server returns the protocol server, for Serve and Publish.
func (s *Service) Server() *tidewire.Server { return s.srv }

// SetOpener installs the function mail.open and the open commands use. The
// interactive client sets it; a headless service has none, so mail.open
// answers opened=false.
func (s *Service) SetOpener(fn Opener) {
	if fn == nil {
		s.opener.Store(nil)
		return
	}
	s.opener.Store(&fn)
}

func (s *Service) open(r tidewire.Ref) bool {
	if fn := s.opener.Load(); fn != nil {
		return (*fn)(r)
	}
	return false
}

func (s *Service) health(ctx context.Context) (string, string) {
	if err := s.o.DB.PingContext(ctx); err != nil {
		return "down", "the mail cache cannot be read"
	}
	return "ok", ""
}

func eventInfos() []tidewire.EventInfo {
	return []tidewire.EventInfo{
		{Type: tidewire.EvMailReceived, V: 1, Scope: tidewire.ScopeMailMeta},
		{Type: tidewire.EvMailRead, V: 1, Scope: tidewire.ScopeMailMeta},
		{Type: tidewire.EvMailDeleted, V: 1, Scope: tidewire.ScopeMailMeta},
		{Type: tidewire.EvMailInvitation, V: 1, Scope: tidewire.ScopeMailMeta},
	}
}

// MessageEvent is the payload of the message events: the reference, nothing
// else. Subjects, senders and bodies are fetched through mail.message.get.
type MessageEvent struct {
	Message string `json:"message"`
}

// Publish sends an event to subscribed peers. It never blocks and drops the
// event when nobody listens; events are best effort and not durable.
func (s *Service) Publish(typ, subject string, data any) {
	ev, err := tidewire.NewEvent(App, typ, 1, subject, data)
	if err != nil {
		return
	}
	s.srv.Publish(ev)
}

// PublishMessage publishes mail.message.received, .read or .deleted for a
// message. Messages without a usable Message-ID are skipped.
func (s *Service) PublishMessage(typ, accountConfigID, messageID string) {
	if ref, ok := MessageRef(accountConfigID, messageID); ok {
		s.Publish(typ, ref, MessageEvent{Message: ref})
	}
}

// PublishInvitation publishes mail.invitation.detected.
func (s *Service) PublishInvitation(accountConfigID, messageID, part, method string) {
	if ref, ok := MessageRef(accountConfigID, messageID); ok {
		s.Publish(tidewire.EvMailInvitation, ref, svc.InvitationDetected{Message: ref, Part: part, Method: method})
	}
}

func (s *Service) methods() []tidewire.Method {
	h := map[string]tidewire.Handler{
		svc.MMailSearch:      s.mailSearch,
		svc.MMailMessageGet:  s.messageGet,
		svc.MMailThreadGet:   s.threadGet,
		svc.MMailAttachment:  s.attachmentFetch,
		svc.MMailDraftCreate: s.draftCreate,
		svc.MMailOpen:        s.mailOpen,
		svc.MMailInvitations: s.invitationsList,
		svc.MSearch:          s.searchQuery,
		svc.MCommandsList:    s.commandsList,
		svc.MCommandsInvoke:  s.commandsInvoke,
	}
	var out []tidewire.Method
	for _, mi := range append(svc.MailMethods(), svc.SharedMethods()...) {
		if fn, ok := h[mi.Name]; ok {
			out = append(out, tidewire.Method{Info: mi, Handler: fn})
		}
	}
	return out
}

// Description is what "ecosystem describe" prints: the contract of this
// build, without starting anything.
type Description struct {
	App       string                  `json:"app"`
	Version   string                  `json:"version"`
	Proto     tidewire.Range          `json:"proto"`
	Methods   []tidewire.MethodInfo   `json:"methods"`
	Events    []tidewire.EventInfo    `json:"events"`
	Resources []tidewire.ResourceInfo `json:"resources"`
	Commands  []svc.Command           `json:"commands"`
	Features  []string                `json:"features"`
	Scopes    []string                `json:"scopes_used"`
}

// Describe returns the service contract.
func (s *Service) Describe() Description {
	caps := s.srv.Capabilities()
	scopes := map[string]bool{}
	for _, m := range caps.Methods {
		if m.Scope != "" {
			scopes[m.Scope] = true
		}
	}
	scopes[tidewire.ScopeMailBody] = true // read inside mail.message.get
	var used []string
	for k := range scopes {
		used = append(used, k)
	}
	sort.Strings(used)
	return Description{App: App, Version: s.o.Version, Proto: tidewire.Range{Min: tidewire.ProtoMin, Max: tidewire.ProtoMax},
		Methods: caps.Methods, Events: caps.Events, Resources: caps.Resources, Commands: commandList(), Features: caps.Features, Scopes: used}
}

// granted reports whether the calling peer currently holds scope. It asks the
// authorizer again, so a grant the user revoked a moment ago no longer counts.
func (s *Service) granted(c *tidewire.Call, scope string) bool {
	if s.o.Auth == nil {
		return false
	}
	return s.o.Auth.Authorize(c.Peer.App, c.Peer.Cred).Scopes.Has(scope)
}

// ---- helpers ----------------------------------------------------------------

func invalid(format string, a ...any) error {
	return tidewire.Errorf(tidewire.CodeInvalid, format, a...)
}

// cacheErr turns a database failure into a protocol error without leaking the
// path or SQL to the peer.
func cacheErr(err error) error {
	if err == nil {
		return nil
	}
	if errors.Is(err, context.Canceled) || errors.Is(err, context.DeadlineExceeded) {
		return tidewire.AsError(err)
	}
	return tidewire.Errorf(tidewire.CodeUnavailable, "the mail cache could not be read")
}

func notFound() error { return tidewire.Errorf(tidewire.CodeNotFound, "no such message in the cache") }

// pageOf reads a bounded page request. The cursor is opaque to peers.
func pageOf(p svc.Page) (limit, offset int, err error) {
	limit = p.Limit
	if limit <= 0 {
		limit = defaultPage
	}
	limit = min(limit, maxPage)
	if p.Cursor != "" {
		rest, ok := strings.CutPrefix(p.Cursor, "o")
		if !ok || rest == "" || len(rest) > 9 {
			return 0, 0, invalid("invalid cursor")
		}
		for _, c := range rest {
			if c < '0' || c > '9' {
				return 0, 0, invalid("invalid cursor")
			}
			offset = offset*10 + int(c-'0')
		}
	}
	return limit, offset, nil
}

func cursorAt(offset int) string { return "o" + itoa(int64(offset)) }

func personOf(raw string) svc.Person {
	if ps := conversation.ParseParticipants(raw); len(ps) > 0 {
		return svc.Person{Name: Clean(ps[0].Name, 100), Email: ps[0].Addr}
	}
	return svc.Person{Name: Clean(raw, 100)}
}

func peopleOf(raw string) []svc.Person {
	var out []svc.Person
	for _, p := range conversation.ParseParticipants(raw) {
		if len(out) == 50 {
			break
		}
		out = append(out, svc.Person{Name: Clean(p.Name, 100), Email: p.Addr})
	}
	return out
}

// item converts a cached message to the wire form. It reports false for a
// message that has no stable reference.
func (s *Service) item(m db.Message, snippet bool) (svc.MailItem, bool) {
	ref, ok := MessageRef(m.AccountConfigID, m.MessageID)
	if !ok {
		return svc.MailItem{}, false
	}
	it := svc.MailItem{Ref: ref, Account: m.AccountConfigID, Subject: Clean(m.Subject, 300), From: personOf(m.From),
		Date: m.Date.UTC(), Unread: !m.Read, Attachment: m.HasAttachment}
	if snippet {
		it.Snippet = snippetOf(m)
	}
	return it, true
}

// lookup resolves a message reference to its cached row.
func (s *Service) lookup(ref string) (db.Message, error) {
	account, messageID, err := ParseMessageRef(ref, false)
	if err != nil {
		return db.Message{}, err
	}
	return s.lookupID(account, messageID)
}

func (s *Service) lookupID(account, messageID string) (db.Message, error) {
	m, err := s.o.DB.MessageByMessageID(account, messageID)
	switch {
	case errors.Is(err, sql.ErrNoRows):
		return db.Message{}, notFound()
	case err != nil:
		return db.Message{}, cacheErr(err)
	}
	return m, nil
}

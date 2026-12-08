package ecosystem

import (
	"context"
	"fmt"
	"net/mail"
	"strings"
	"unicode/utf8"

	"github.com/allisonhere/tidewire"
	"github.com/allisonhere/tidewire/svc"

	"github.com/allisonhere/tidemail/internal/bodytext"
	"github.com/allisonhere/tidemail/internal/conversation"
	"github.com/allisonhere/tidemail/internal/db"
	"github.com/allisonhere/tidemail/internal/filename"
	"github.com/allisonhere/tidemail/internal/mailapp"
)

func snippetOf(m db.Message) string {
	text, _ := bodytext.Resolve(m.BodyText, m.BodyHTML)
	return Clean(text, 160)
}

// refParams is the parameter shape shared by the methods that take one
// reference.
type refParams struct {
	Ref string `json:"ref"`
}

// ---- search -----------------------------------------------------------------

// searchSpec is a mail search after the ecosystem syntax was parsed.
type searchSpec struct {
	Query         svc.Query
	Account       string
	From          string
	Since, Before int64 // unix seconds, zero when unset
	HasAttachment bool
}

// dbQuery renders the free-text part of a query in TideMail's search grammar.
// Terms that would be read as operators or tags are quoted so they stay text.
func dbQuery(q svc.Query, from string) string {
	var parts []string
	quote := func(s string) string {
		s = strings.NewReplacer(`"`, " ", `\`, " ").Replace(s)
		return `"` + strings.TrimSpace(s) + `"`
	}
	for _, t := range q.Terms {
		t = strings.TrimSpace(t)
		if t == "" {
			continue
		}
		if strings.ContainsAny(t, `:#"*\`) {
			t = quote(t)
		}
		parts = append(parts, t)
	}
	for _, e := range q.Exact {
		if strings.TrimSpace(e) != "" {
			parts = append(parts, quote(e))
		}
	}
	for _, k := range []string{"from", "to"} {
		for _, v := range q.Filters[k] {
			if strings.TrimSpace(v) != "" {
				parts = append(parts, k+":"+quote(v))
			}
		}
	}
	if strings.TrimSpace(from) != "" {
		parts = append(parts, "from:"+quote(from))
	}
	return strings.Join(parts, " ")
}

func specOf(q svc.Query, account, from string, since, before int64, hasAttachment bool) searchSpec {
	sp := searchSpec{Query: q, Account: account, From: from, Since: since, Before: before, HasAttachment: hasAttachment}
	if sp.Since == 0 && !q.After.IsZero() {
		sp.Since = q.After.Unix()
	}
	if sp.Before == 0 && !q.Before.IsZero() {
		sp.Before = q.Before.Unix()
	}
	for _, v := range q.Filters["has"] {
		if v == "attachment" || v == "attachments" {
			sp.HasAttachment = true
		}
	}
	return sp
}

// find returns up to limit matching messages starting at raw row offset, and
// the raw offset to continue from ("" when there are no more). Terms the
// cache cannot express (excluded words, has:attachment) are applied after the
// query, over at most maxScan rows.
func (s *Service) find(ctx context.Context, sp searchSpec, limit, offset int) (msgs []db.Message, next string, err error) {
	scope := db.MessageScope{AccountID: sp.Account}
	if sp.Since != 0 {
		scope.Since = timeAt(sp.Since)
	}
	if sp.Before != 0 {
		scope.Before = timeAt(sp.Before)
	}
	for _, v := range sp.Query.Filters["is"] {
		switch v {
		case "unread":
			scope.Unread = true
		case "starred":
			scope.Starred = true
		}
	}
	scope.Dedupe = true
	query := dbQuery(sp.Query, sp.From)
	post := len(sp.Query.Not) > 0 || sp.HasAttachment
	scanned := 0
	for len(msgs) < limit && scanned < maxScan {
		if err := ctx.Err(); err != nil {
			return nil, "", err
		}
		batch := limit
		if post {
			batch = maxPage
		}
		rows, total, err := s.o.DB.ScopedMessagesPage(query, scope, false, batch, offset)
		if err != nil {
			return nil, "", cacheErr(err)
		}
		for _, m := range rows {
			scanned++
			offset++
			if keep(m, sp) {
				msgs = append(msgs, m)
				if len(msgs) == limit {
					// The remaining rows of this batch are still unread.
					return msgs, moreAfter(offset, total), nil
				}
			}
		}
		if len(rows) == 0 || offset >= total {
			return msgs, "", nil
		}
	}
	return msgs, moreAfter(offset, offset+1), nil
}

func moreAfter(offset, total int) string {
	if offset < total {
		return cursorAt(offset)
	}
	return ""
}

func keep(m db.Message, sp searchSpec) bool {
	if _, ok := MessageRef(m.AccountConfigID, m.MessageID); !ok {
		return false // no stable reference: not shareable
	}
	if sp.HasAttachment && !m.HasAttachment {
		return false
	}
	if len(sp.Query.Not) > 0 {
		hay := strings.ToLower(m.Subject + "\n" + m.From + "\n" + m.To + "\n" + m.BodyText)
		for _, n := range sp.Query.Not {
			if n != "" && strings.Contains(hay, strings.ToLower(n)) {
				return false
			}
		}
	}
	return true
}

func (s *Service) mailSearch(ctx context.Context, c *tidewire.Call) (any, error) {
	var p svc.MailSearchParams
	if err := c.Decode(&p); err != nil {
		return nil, err
	}
	limit, offset, err := pageOf(p.Page)
	if err != nil {
		return nil, err
	}
	var since, before int64
	if !p.Since.IsZero() {
		since = p.Since.Unix()
	}
	if !p.Before.IsZero() {
		before = p.Before.Unix()
	}
	sp := specOf(svc.ParseQuery(p.Query), p.Account, p.From, since, before, p.HasAttachment)
	msgs, next, err := s.find(ctx, sp, limit, offset)
	if err != nil {
		return nil, err
	}
	snip := s.granted(c, tidewire.ScopeMailBody)
	res := svc.MailSearchResult{Items: make([]svc.MailItem, 0, len(msgs)), Next: next}
	for _, m := range msgs {
		if it, ok := s.item(m, snip); ok {
			res.Items = append(res.Items, it)
			c.Touch(it.Ref)
		}
	}
	return res, nil
}

// searchQuery serves search.query for the federated ecosystem search: mail
// only, and a hit never carries more than a short snippet (and only with the
// mail.body scope).
func (s *Service) searchQuery(ctx context.Context, c *tidewire.Call) (any, error) {
	var p svc.SearchParams
	if err := c.Decode(&p); err != nil {
		return nil, err
	}
	q := p.Query
	if !q.Wants("type", "message") && !q.Wants("type", "mail") {
		return svc.SearchResult{Items: []svc.SearchItem{}}, nil
	}
	if len(q.Filters["app"]) > 0 && !q.Wants("app", "tidemail") && !q.Wants("app", "mail") {
		return svc.SearchResult{Items: []svc.SearchItem{}}, nil
	}
	limit, offset, err := pageOf(p.Page)
	if err != nil {
		return nil, err
	}
	msgs, next, err := s.find(ctx, specOf(q, "", "", 0, 0, false), limit, offset)
	if err != nil {
		return nil, err
	}
	snip := s.granted(c, tidewire.ScopeMailBody)
	res := svc.SearchResult{Items: make([]svc.SearchItem, 0, len(msgs)), Next: next}
	for i, m := range msgs {
		it, ok := s.item(m, snip)
		if !ok {
			continue
		}
		rank := 1 - float64(i)/float64(max(len(msgs), 1))*0.9
		res.Items = append(res.Items, svc.SearchItem{Ref: it.Ref, App: App, Type: "message", Title: it.Subject,
			Subtitle: firstNonEmpty(it.From.Name, it.From.Email), Snippet: it.Snippet, Time: it.Date, Rank: rank})
		c.Touch(it.Ref)
	}
	return res, nil
}

func firstNonEmpty(a, b string) string {
	if a != "" {
		return a
	}
	return b
}

// ---- messages and threads ---------------------------------------------------

func (s *Service) messageGet(ctx context.Context, c *tidewire.Call) (any, error) {
	var p svc.MailGetParams
	if err := c.Decode(&p); err != nil {
		return nil, err
	}
	if p.Body && !s.granted(c, tidewire.ScopeMailBody) {
		return nil, tidewire.Errorf(tidewire.CodeForbidden, "reading the message text needs the %s scope", tidewire.ScopeMailBody)
	}
	m, err := s.lookup(p.Ref)
	if err != nil {
		return nil, err
	}
	it, ok := s.item(m, false)
	if !ok {
		return nil, notFound()
	}
	c.Touch(it.Ref)
	out := svc.MailMessage{MailItem: it, To: peopleOf(m.To), Cc: peopleOf(m.CC), MessageID: strings.Trim(strings.TrimSpace(m.MessageID), "<>")}
	atts, err := s.o.DB.GetAttachmentsMeta(m.ID)
	if err != nil {
		return nil, cacheErr(err)
	}
	for i, a := range atts {
		if len(out.Attachments) == 100 {
			break
		}
		out.Attachments = append(out.Attachments, svc.AttachmentInfo{Part: itoa(int64(i + 1)), Name: Clean(a.Filename, 200), Type: baseType(a.ContentType), Size: a.Size})
	}
	if p.Body {
		text, _ := bodytext.Resolve(m.BodyText, m.BodyHTML)
		out.Body = capBytes(CleanBlock(text, 0), MaxBodyBytes)
	}
	return out, nil
}

// capBytes cuts s to at most n bytes on a rune boundary.
func capBytes(s string, n int) string {
	if len(s) <= n {
		return s
	}
	s = s[:n]
	for !utf8.ValidString(s) && len(s) > 0 {
		s = s[:len(s)-1]
	}
	return s
}

func baseType(ct string) string {
	ct = strings.ToLower(strings.TrimSpace(ct))
	if i := strings.IndexByte(ct, ';'); i >= 0 {
		ct = strings.TrimSpace(ct[:i])
	}
	if ct == "" || len(ct) > 100 || strings.ContainsAny(ct, " \r\n\x00") {
		return "application/octet-stream"
	}
	return ct
}

func (s *Service) threadGet(ctx context.Context, c *tidewire.Call) (any, error) {
	var p refParams
	if err := c.Decode(&p); err != nil {
		return nil, err
	}
	account, messageID, err := ParseMessageRef(p.Ref, true)
	if err != nil {
		return nil, err
	}
	m, err := s.lookupID(account, messageID)
	if err != nil {
		return nil, err
	}
	cands, err := conversation.ThreadCandidates(s.o.DB, m.ID)
	if err != nil {
		return nil, cacheErr(err)
	}
	var thread []db.Message
	for _, t := range conversation.BuildThreads(cands) {
		for _, tm := range t.Messages {
			if tm.ID == m.ID {
				thread = t.Messages
			}
		}
		if thread != nil {
			break
		}
	}
	if thread == nil {
		thread = []db.Message{m}
	}
	res := svc.ThreadResult{Items: []svc.MailItem{}}
	seen := map[string]bool{}
	var threadRef string
	for _, tm := range thread {
		if len(res.Items) == maxThread {
			break
		}
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		full, err := s.o.DB.MessageWithContext(tm.ID)
		if err != nil {
			return nil, cacheErr(err)
		}
		key := db.MessageKey(full)
		if seen[key] {
			continue
		}
		seen[key] = true
		it, ok := s.item(full, false)
		if !ok {
			continue
		}
		if threadRef == "" {
			threadRef, _ = ThreadRef(full.AccountConfigID, full.MessageID)
		}
		res.Items = append(res.Items, it)
		c.Touch(it.Ref)
	}
	for i := range res.Items {
		res.Items[i].Thread = threadRef
	}
	return res, nil
}

// ---- attachments ------------------------------------------------------------

func (s *Service) attachmentFetch(ctx context.Context, c *tidewire.Call) (any, error) {
	var p svc.AttachmentParams
	if err := c.Decode(&p); err != nil {
		return nil, err
	}
	m, err := s.lookup(p.Ref)
	if err != nil {
		return nil, err
	}
	n, ok := ordinal(p.Part)
	if !ok {
		return nil, invalid("invalid attachment part")
	}
	atts, err := s.o.DB.GetAttachmentsMeta(m.ID)
	if err != nil {
		return nil, cacheErr(err)
	}
	if n > len(atts) {
		return nil, tidewire.Errorf(tidewire.CodeNotFound, "no such attachment")
	}
	a := atts[n-1]
	if s.o.Attachments != AttachAll && !a.IsCalendar() {
		return nil, tidewire.Errorf(tidewire.CodeForbidden, "only calendar invitation parts can be fetched")
	}
	limit := int64(MaxAttachmentBytes)
	if p.MaxBytes > 0 && p.MaxBytes < limit {
		limit = p.MaxBytes
	}
	if a.Size > limit {
		return nil, tidewire.Errorf(tidewire.CodeTooLarge, "the attachment is %d bytes; the limit is %d", a.Size, limit)
	}
	cached, err := s.o.DB.AttachmentCached(a.ID)
	if err != nil {
		return nil, cacheErr(err)
	}
	if !cached {
		return nil, tidewire.Errorf(tidewire.CodeNotFound, "the attachment is not in the cache; open the message in TideMail first")
	}
	data, err := s.o.DB.GetAttachmentData(a.ID)
	if err != nil {
		return nil, cacheErr(err)
	}
	if int64(len(data)) > limit {
		return nil, tidewire.Errorf(tidewire.CodeTooLarge, "the attachment is %d bytes; the limit is %d", len(data), limit)
	}
	if ref, ok := MessageRef(m.AccountConfigID, m.MessageID); ok {
		c.Touch(ref)
	}
	return svc.AttachmentData{Name: Clean(a.Filename, 200), Type: baseType(a.ContentType), Size: int64(len(data)), Data: data}, nil
}

func ordinal(s string) (int, bool) {
	if s == "" || len(s) > 4 {
		return 0, false
	}
	n := 0
	for _, c := range s {
		if c < '0' || c > '9' {
			return 0, false
		}
		n = n*10 + int(c-'0')
	}
	return n, n >= 1
}

// ---- drafts -----------------------------------------------------------------

const (
	maxDraftAttach    = 4
	maxDraftAttachLen = 256 << 10
	maxDraftBody      = 256 << 10
	maxRecipients     = 50
	maxRelated        = 8
)

func addressList(ps []svc.Person) (string, error) {
	if len(ps) > maxRecipients {
		return "", invalid("at most %d recipients", maxRecipients)
	}
	var out []string
	for _, p := range ps {
		email := strings.TrimSpace(p.Email)
		if strings.ContainsAny(email, "\r\n\x00") {
			return "", invalid("invalid recipient address")
		}
		a, err := mail.ParseAddress(email)
		if err != nil || !strings.Contains(a.Address, "@") || a.Name != "" {
			return "", invalid("invalid recipient address")
		}
		out = append(out, (&mail.Address{Name: Clean(p.Name, 100), Address: a.Address}).String())
	}
	return strings.Join(out, ", "), nil
}

func (s *Service) draftCreate(ctx context.Context, c *tidewire.Call) (any, error) {
	var p svc.DraftParams
	if err := c.Decode(&p); err != nil {
		return nil, err
	}
	key := strings.TrimSpace(p.IdempotencyKey)
	if key == "" || len(key) > 128 || Clean(key, 0) != key {
		return nil, invalid("an idempotency key of 1 to 128 printable characters is required")
	}
	if len(p.Body) > maxDraftBody {
		return nil, tidewire.Errorf(tidewire.CodeTooLarge, "the draft body is limited to %d bytes", maxDraftBody)
	}
	if len(p.Attach) > maxDraftAttach {
		return nil, invalid("at most %d attachments", maxDraftAttach)
	}
	if len(p.Refs) > maxRelated {
		return nil, invalid("at most %d related references", maxRelated)
	}
	var related []string
	for _, r := range p.Refs {
		ref, err := tidewire.ParseRef(r)
		if err != nil {
			return nil, invalid("invalid related reference")
		}
		related = append(related, ref.String())
	}
	to, err := addressList(p.To)
	if err != nil {
		return nil, err
	}
	cc, err := addressList(p.Cc)
	if err != nil {
		return nil, err
	}

	s.draftMu.Lock()
	defer s.draftMu.Unlock()
	settingKey := draftKey(c.Peer.App, key)
	if v, err := s.o.DB.GetSetting(settingKey); err != nil {
		return nil, cacheErr(err)
	} else if id := parseID(v); id > 0 {
		// The same key names the same draft, even if the user has since sent
		// or deleted it: a retry must never bring it back.
		return svc.DraftResult{Ref: DraftRef(id), Created: false}, nil
	}

	cfg, err := s.o.Config()
	if err != nil {
		return nil, tidewire.Errorf(tidewire.CodeUnavailable, "TideMail's configuration could not be read")
	}
	account, err := mailapp.ResolveAccount(cfg, strings.TrimSpace(p.Account))
	if err != nil {
		return nil, invalid("%s", err.Error())
	}
	d := db.Draft{To: to, CC: cc, Subject: Clean(p.Subject, 998), BodyText: CleanBlock(p.Body, 0)}
	if len(related) > 0 {
		d.BodyText = strings.TrimRight(d.BodyText, "\n") + "\n\nRelated: " + strings.Join(related, "\nRelated: ") + "\n"
	}
	if p.InReplyTo != "" {
		orig, err := s.lookup(p.InReplyTo)
		if err != nil {
			return nil, err
		}
		if strings.TrimSpace(orig.MessageID) != "" {
			d.InReplyTo = orig.MessageID
			d.References = strings.TrimSpace(orig.References + " " + orig.MessageID)
		}
	}
	for _, a := range p.Attach {
		if len(a.Data) > maxDraftAttachLen {
			return nil, tidewire.Errorf(tidewire.CodeTooLarge, "an attachment is limited to %d bytes", maxDraftAttachLen)
		}
		d.Attachments = append(d.Attachments, db.DraftAttachment{Filename: filename.Safe(a.Name), ContentType: baseType(a.Type), Data: a.Data, Size: int64(len(a.Data))})
	}
	id, err := mailapp.SaveDraft(s.o.DB, account, d)
	if err != nil {
		return nil, cacheErr(err)
	}
	if err := s.o.DB.SetSetting(settingKey, itoa(id)); err != nil {
		// Without the record a retry would create a second draft; remove the
		// first so the failure is clean.
		_ = s.o.DB.DeleteDraft(id)
		return nil, cacheErr(err)
	}
	ref := DraftRef(id)
	c.Touch(ref)
	if p.Open {
		if r, err := tidewire.ParseRef(ref); err == nil {
			s.open(r)
		}
	}
	return svc.DraftResult{Ref: ref, Created: true}, nil
}

func parseID(s string) int64 {
	var n int64
	if s == "" || len(s) > 18 {
		return 0
	}
	for _, c := range s {
		if c < '0' || c > '9' {
			return 0
		}
		n = n*10 + int64(c-'0')
	}
	return n
}

// ---- open -------------------------------------------------------------------

func (s *Service) mailOpen(ctx context.Context, c *tidewire.Call) (any, error) {
	var p svc.OpenParams
	if err := c.Decode(&p); err != nil {
		return nil, err
	}
	r, err := tidewire.ParseRef(p.Ref)
	if err != nil {
		return nil, err
	}
	if r.App != "mail" || (r.Type != "message" && r.Type != "thread" && r.Type != "draft") {
		return nil, invalid("expected a mail message, thread or draft reference")
	}
	c.Touch(r.String())
	return svc.OpenResult{Opened: s.open(r)}, nil
}

// ---- invitations ------------------------------------------------------------

// calendarPart returns the 1-based position of the first calendar part among
// a message's attachments, or 0.
func calendarPart(atts []db.Attachment) int {
	for i, a := range atts {
		if a.IsCalendar() {
			return i + 1
		}
	}
	return 0
}

func (s *Service) invitationsList(ctx context.Context, c *tidewire.Call) (any, error) {
	var p svc.MailInvitationsParams
	if err := c.Decode(&p); err != nil {
		return nil, err
	}
	return s.listInvitations(ctx, c, p)
}

func (s *Service) listInvitations(ctx context.Context, c *tidewire.Call, p svc.MailInvitationsParams) (svc.MailInvitationsResult, error) {
	limit, offset, err := pageOf(p.Page)
	if err != nil {
		return svc.MailInvitationsResult{}, err
	}
	res := svc.MailInvitationsResult{Items: []svc.MailInvitation{}}
	const batch = maxPage
	for pages := 0; len(res.Items) < limit && pages < 5; pages++ {
		if err := ctx.Err(); err != nil {
			return svc.MailInvitationsResult{}, err
		}
		msgs, more, err := s.o.DB.CalendarMessages(p.Since, batch, offset)
		if err != nil {
			return svc.MailInvitationsResult{}, cacheErr(err)
		}
		for _, m := range msgs {
			offset++
			it, ok := s.item(m, false)
			if !ok {
				continue
			}
			atts, err := s.o.DB.GetAttachmentsMeta(m.ID)
			if err != nil {
				return svc.MailInvitationsResult{}, cacheErr(err)
			}
			part := calendarPart(atts)
			if part == 0 {
				continue
			}
			if _, _, answered := Answered(s.o.DB, it.Ref, itoa(int64(part))); answered {
				continue
			}
			inv := svc.MailInvitation{MailItem: it, Part: itoa(int64(part))}
			if a := atts[part-1]; a.Size > 0 && a.Size <= MaxAttachmentBytes {
				if data, err := s.o.DB.GetAttachmentData(a.ID); err == nil {
					inv.Method = ICSMethod(data)
				}
			}
			res.Items = append(res.Items, inv)
			c.Touch(it.Ref)
			if len(res.Items) == limit {
				break
			}
		}
		if !more {
			return res, nil
		}
		if len(res.Items) == limit {
			break
		}
	}
	res.Next = cursorAt(offset)
	return res, nil
}

// ---- small shared pieces ----------------------------------------------------

func draftKey(peer, key string) string {
	return fmt.Sprintf("ecosystem.draft.%s", hash(peer+"\x00"+key))
}

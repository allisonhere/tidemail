package ui

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"net/url"
	"os"
	"os/exec"
	"strings"
	"time"

	"github.com/allisonhere/tidewire"
	"github.com/allisonhere/tidewire/svc"
	tea "github.com/charmbracelet/bubbletea"

	"github.com/allisonhere/tidemail/internal/db"
	"github.com/allisonhere/tidemail/internal/ecosystem"
	imapClient "github.com/allisonhere/tidemail/internal/imap"
)

// EcosystemHooks connects the interactive client to the other Tide
// applications. Both parts are optional, and the zero value leaves TideMail
// exactly as it was: no calendar entries in the palette, no card in the
// reader, no socket.
type EcosystemHooks struct {
	// Calendar is the connection to a running TideCal. Nil turns the calendar
	// features off ([ecosystem] calendar = false); the entries then do not
	// appear at all. When set but TideCal is absent, the entries show as
	// disabled with the reason.
	Calendar ecosystem.CalendarAPI
	// Service, when serving, receives best-effort events about mail.
	Service *ecosystem.Service
	// CalendarCommand is the tidecal executable "open linked event" runs.
	CalendarCommand string
}

// SetEcosystem installs the hooks. Call it before the program starts.
func (m *Model) SetEcosystem(h EcosystemHooks) { m.eco.hooks = h }

// EcosystemOpenMsg asks the interface to show a mail resource, from mail.open
// or an open command of another application. Ref is untrusted: it is
// validated with tidewire.ParseRef before use.
type EcosystemOpenMsg struct{ Ref string }

const ecoCallTimeout = 5 * time.Second

// Messages produced by background work. Each carries the generation of the
// request that started it, so a reply for something the user already moved
// away from is dropped.
type (
	ecoCalChangedMsg struct{}
	ecoCardInitMsg   struct {
		MsgID      int64
		Gen        uint64
		ICS        string // empty when the part is not in the cache
		Err        error
		Previous   string
		PreviousAt time.Time
	}
	ecoPreviewMsg struct {
		Gen     uint64
		Preview svc.InvitePreview
		Err     error
	}
	ecoRespondMsg struct {
		Gen    uint64
		Result svc.InviteRespondResult
		Err    error
	}
	ecoPanelMsg struct {
		Gen  uint64
		Data ecoPanelData
		Err  error
	}
	ecoSlotsMsg struct {
		Gen  uint64
		Slot svc.ProposeResult
		Err  error
	}
	ecoLinkedMsg struct {
		Gen   uint64
		Items []svc.AgendaItem
		Err   error
	}
	ecoReviewMsg struct {
		Gen   uint64
		Items []ecoReviewItem
		Err   error
	}
	ecoCreatedMsg struct {
		Gen uint64
		Res svc.CreateResult
		Err error
	}
	ecoMarkedMsg struct{ Err error }
)

// ecoState is everything the ecosystem features keep in the Model.
type ecoState struct {
	hooks EcosystemHooks

	// The invitation card of the message in the reader.
	card    ecosystem.InvitationCard
	cardMsg int64 // cache ID of the message the card belongs to
	info    ecoCardInfo
	cardRev int // bumped whenever what the reader shows for the card changes

	view ecoView
	gen  uint64 // generation of view requests

	wasUp bool // TideCal was connected the last time we looked
}

// ecoCardInfo is what is known about the message holding an invitation.
type ecoCardInfo struct {
	msg        db.Message
	ref        string
	part       int
	sender     string
	identity   string
	unverified bool
	fetched    bool // ICS is loaded (from the cache or, on request, the server)
	fetching   bool
}

// ---- availability -------------------------------------------------------------

func (m Model) ecoOn() bool { return m.eco.hooks.Calendar != nil }

// ecoAvail reports whether a calendar feature can be used now, with the
// reason when it cannot.
func (m Model) ecoAvail(methods ...string) (bool, string) {
	if m.eco.hooks.Calendar == nil {
		return false, "calendar features are off"
	}
	return m.eco.hooks.Calendar.Available(methods...)
}

// ecoListenCmd waits for the next change of the TideCal connection state.
func (m Model) ecoListenCmd() tea.Cmd {
	cal := m.eco.hooks.Calendar
	if cal == nil {
		return nil
	}
	ch := cal.Changes()
	return func() tea.Msg {
		<-ch
		return ecoCalChangedMsg{}
	}
}

// ---- dispatch -----------------------------------------------------------------

// handleEcosystemMsg handles the messages of this file. ok is false for any
// other message.
func (m Model) handleEcosystemMsg(msg tea.Msg) (tea.Model, tea.Cmd, bool) {
	switch msg := msg.(type) {
	case ecoCalChangedMsg:
		next, cmd := m.ecoCalendarChanged()
		return next, cmd, true
	case ecoCardInitMsg:
		next, cmd := m.ecoCardInit(msg)
		return next, cmd, true
	case ecoPreviewMsg:
		next, cmd := m.ecoPreviewed(msg)
		return next, cmd, true
	case ecoRespondMsg:
		next, cmd := m.ecoResponded(msg)
		return next, cmd, true
	case ecoPanelMsg:
		return m.ecoPanelLoaded(msg), nil, true
	case ecoSlotsMsg:
		return m.ecoSlotsLoaded(msg), nil, true
	case ecoLinkedMsg:
		return m.ecoLinkedLoaded(msg), nil, true
	case ecoReviewMsg:
		return m.ecoReviewLoaded(msg), nil, true
	case ecoCreatedMsg:
		next, cmd := m.ecoCreated(msg)
		return next, cmd, true
	case ecoMarkedMsg:
		if msg.Err != nil {
			m.setStatus("could not remember the answer: "+msg.Err.Error(), true)
			return m, m.clearStatusCmd(), true
		}
		return m, nil, true
	case EcosystemOpenMsg:
		next, cmd := m.ecoOpen(msg.Ref)
		return next, cmd, true
	}
	return m, nil, false
}

// ecoCalendarChanged reacts to TideCal appearing, going away or changing what
// it grants. A lost connection earns one quiet status line, and only if it was
// up before: a TideCal that was never running says nothing.
func (m Model) ecoCalendarChanged() (tea.Model, tea.Cmd) {
	cmds := []tea.Cmd{m.ecoListenCmd()}
	up, _ := m.ecoAvail()
	was := m.eco.wasUp
	m.eco.wasUp = up
	if was && !up {
		m.setStatus("TideCal went away; calendar features are paused until it is back", false)
		cmds = append(cmds, m.clearStatusCmd())
		if m.overlay == overlayEcosystem {
			m.eco.view.loading = false
			m.eco.view.err = "TideCal went away"
		}
	}
	// Re-evaluate the open message: a card may now be possible or not.
	m.eco.cardMsg = -1
	if !up {
		m.eco.card = ecosystem.InvitationCard{Gen: m.eco.card.Gen + 1}
		m.eco.cardRev++
	}
	return m, tea.Batch(cmds...)
}

// ---- reader: invitation card detection ----------------------------------------

// ecoReaderChanged runs after every update. When the message in the reader
// changed it works out whether the message carries a calendar part and, if
// so, starts the card. It reads only the cache; nothing is fetched from the
// server until the user asks.
func (m *Model) ecoReaderChanged() tea.Cmd {
	if m.eco.hooks.Calendar == nil || m.contentMessageID == m.eco.cardMsg {
		return nil
	}
	id := m.contentMessageID
	m.eco.cardMsg = id
	if m.eco.card.Message != "" || m.eco.card.Phase != ecosystem.PhaseIdle {
		m.eco.cardRev++
	}
	m.eco.card = ecosystem.InvitationCard{Gen: m.eco.card.Gen + 1}
	m.eco.info = ecoCardInfo{}
	if id == 0 || m.db == nil {
		return nil
	}
	if ok, _ := m.ecoAvail(ecosystem.Needs.Invitations...); !ok {
		return nil
	}
	msg := m.currentContentMessage()
	if msg == nil || !msg.HasAttachment {
		return nil
	}
	part := 0
	for i, a := range m.contentAttachments {
		if a.IsCalendar() {
			part = i + 1
			break
		}
	}
	if part == 0 {
		return nil
	}
	acfg, err := m.accountCfgForMailbox(msg.MailboxID)
	if err != nil {
		return nil
	}
	ref, ok := ecosystem.MessageRef(acfg.ID, msg.MessageID)
	if !ok {
		return nil
	}
	sender, unverified := ecosystem.SenderFor(msg.From, msg.Headers)
	m.eco.info = ecoCardInfo{msg: *msg, ref: ref, part: part, sender: sender, unverified: unverified,
		identity: ecosystem.IdentityFor(acfg, msg.To, msg.CC)}
	m.eco.card = ecosystem.InvitationCard{Gen: m.eco.card.Gen, Message: ref, Part: itoa(part)}
	m.eco.cardRev++
	return m.ecoCardInitCmd(false)
}

func itoa(n int) string { return fmt.Sprint(n) }

// ecoCardInitCmd looks up the earlier answer and the calendar part. With
// fetch false it uses only the cache; with true it downloads the message from
// the server when the part is not cached (the user pressed the key).
func (m Model) ecoCardInitCmd(fetch bool) tea.Cmd {
	info, gen, msgID := m.eco.info, m.eco.card.Gen, m.eco.cardMsg
	database := m.db
	var fetcher func() ([]byte, error)
	if fetch {
		fetcher = m.messageSourceFetcher(info.msg)
	}
	return func() tea.Msg {
		out := ecoCardInitMsg{MsgID: msgID, Gen: gen}
		if r, at, ok := ecosystem.Answered(database, info.ref, itoa(info.part)); ok {
			out.Previous, out.PreviousAt = r, at
		}
		atts, err := database.GetAttachmentsMeta(info.msg.ID)
		if err != nil || info.part > len(atts) {
			out.Err = errors.New("the invitation is no longer in the cache")
			return out
		}
		a := atts[info.part-1]
		if a.Size > ecosystem.MaxAttachmentBytes {
			out.Err = errors.New("the invitation is too large to read")
			return out
		}
		if cached, err := database.AttachmentCached(a.ID); err == nil && cached {
			data, err := database.GetAttachmentData(a.ID)
			if err != nil {
				out.Err = errors.New("the invitation could not be read from the cache")
				return out
			}
			out.ICS = string(data)
			return out
		}
		if fetcher == nil {
			return out // not cached; wait for the user
		}
		raw, err := fetcher()
		if err != nil {
			out.Err = err
			return out
		}
		for _, att := range imapClient.DecodeBody(raw).AttachmentData {
			if att.IsCalendar() {
				if len(att.Data) > ecosystem.MaxAttachmentBytes {
					out.Err = errors.New("the invitation is too large to read")
					return out
				}
				out.ICS = string(att.Data)
				return out
			}
		}
		out.Err = errors.New("the server's copy has no calendar part")
		return out
	}
}

func (m Model) ecoCardInit(msg ecoCardInitMsg) (tea.Model, tea.Cmd) {
	if msg.MsgID != m.eco.cardMsg || msg.Gen != m.eco.card.Gen {
		return m, nil
	}
	m.eco.info.fetching = false
	c := m.eco.card
	c.Previous, c.PreviousAt = msg.Previous, msg.PreviousAt
	if msg.Err != nil {
		c.Phase, c.Err = ecosystem.PhaseFailed, ecosystem.Clean(msg.Err.Error(), 160)
		m.eco.card = c
		m.ecoCardChanged()
		return m, nil
	}
	if msg.ICS == "" {
		m.eco.card = c // wait for the user to ask
		m.ecoCardChanged()
		return m, nil
	}
	m.eco.info.fetched = true
	info := m.eco.info
	card, eff := c.Open(info.ref, itoa(info.part), msg.ICS, info.sender, info.identity, info.unverified, msg.Previous, msg.PreviousAt)
	m.eco.card = card
	m.ecoCardChanged()
	if eff != ecosystem.EffectPreview {
		return m, nil
	}
	return m, m.ecoPreviewCmd(card)
}

// ecoCardChanged redraws the reader so the card line reflects the new state.
func (m *Model) ecoCardChanged() {
	m.eco.cardRev++
	if m.contentMessageID != 0 && m.contentMessageID == m.eco.cardMsg && m.activeMessageRowCount() > 0 {
		m.setViewportForCurrentRow()
	}
}

func (m Model) ecoPreviewCmd(c ecosystem.InvitationCard) tea.Cmd {
	cal, p, gen := m.eco.hooks.Calendar, c.PreviewParams(), c.Gen
	return func() tea.Msg {
		ctx, cancel := context.WithTimeout(context.Background(), ecoCallTimeout)
		defer cancel()
		res, err := svc.Do[svc.InvitePreview](ctx, cal, svc.MCalInvitePreview, p)
		return ecoPreviewMsg{Gen: gen, Preview: res, Err: err}
	}
}

func (m Model) ecoPreviewed(msg ecoPreviewMsg) (tea.Model, tea.Cmd) {
	if msg.Gen != m.eco.card.Gen {
		return m, nil
	}
	m.eco.card = m.eco.card.Previewed(msg.Gen, msg.Preview, msg.Err)
	m.ecoCardChanged()
	return m, nil
}

// ---- reader: card line ---------------------------------------------------------

// ecoKeyFor is part of the reader cache key: it changes whenever the card
// line of the message with the given cache ID (the "msg:<id>" form) would.
func (m Model) ecoKeyFor(id string) string {
	if m.eco.hooks.Calendar == nil || m.eco.card.Message == "" || id != fmt.Sprintf("msg:%d", m.eco.cardMsg) {
		return ""
	}
	return fmt.Sprintf("card:%d", m.eco.cardRev)
}

// ecoReaderLine is the invitation card shown under the message header: one or
// two lines. Everything in it that came from the invitation is cleaned first.
func (m Model) ecoReaderLine(msg db.Message, width int) string {
	if m.eco.hooks.Calendar == nil || msg.ID != m.eco.cardMsg || m.eco.card.Message == "" {
		return ""
	}
	c, key := m.eco.card, m.keys.Invitation.Help().Key
	glyph := "▦"
	if m.styles.PlainUI {
		glyph = "[cal]"
	}
	var first, second string
	bad := false
	switch c.Phase {
	case ecosystem.PhaseLoading:
		first = "checking this invitation with TideCal…"
	case ecosystem.PhaseReady, ecosystem.PhaseConfirming, ecosystem.PhaseResponding:
		first, second = ecoSummary(c)
		if c.AlreadyAnswered() {
			second += " · already answered · press " + key + " to review"
		} else {
			second += " · press " + key + " to respond"
		}
	case ecosystem.PhaseDone:
		first = "answered; a reply draft was prepared for you to review and send"
		if c.Result != nil && c.Result.Duplicate {
			first = "already answered; nothing new to send"
		}
	case ecosystem.PhaseFailed:
		first, bad = c.Err, true
	default:
		first = "calendar invitation · press " + key + " to review"
	}
	style := m.styles.ContentMeta.Width(width)
	if bad {
		style = style.Foreground(m.styles.Theme.Error)
	}
	inner := max(1, width-m.styles.ContentMeta.GetHorizontalFrameSize())
	out := " " + style.Render(truncate(glyph+" "+ecosystem.Clean(first, 400), inner))
	if second != "" {
		out += "\n " + style.Render(truncate("  "+ecosystem.Clean(strings.TrimPrefix(second, " · "), 400), inner))
	}
	return out
}

// ecoSummary splits a preview into "title · when" and the details after it:
// organizer, state and conflicts.
func ecoSummary(c ecosystem.InvitationCard) (head, tail string) {
	p := c.Preview
	if p == nil {
		return "calendar invitation", ""
	}
	head = "Invitation: " + ecosystem.Clean(firstNonEmptyStr(p.Title, "(no title)"), 80)
	if !p.Start.IsZero() {
		head += " · " + ecoWhen(p.Start, p.End)
	}
	var parts []string
	if p.Organizer != "" {
		parts = append(parts, "from "+ecosystem.Clean(p.Organizer, 60))
	}
	if p.State != "" && p.State != "new" {
		parts = append(parts, ecosystem.Clean(p.State, 20))
	}
	if n := len(p.Conflicts); n == 1 {
		parts = append(parts, "1 conflict")
	} else if n > 1 {
		parts = append(parts, fmt.Sprintf("%d conflicts", n))
	}
	return head, strings.Join(parts, " · ")
}

func firstNonEmptyStr(a, b string) string {
	if strings.TrimSpace(a) != "" {
		return a
	}
	return b
}

// ecoWhen formats a time span in the user's local time.
func ecoWhen(start, end time.Time) string {
	s := start.Local()
	out := s.Format("Mon Jan 2, 15:04")
	if !end.IsZero() && end.After(start) {
		e := end.Local()
		if e.YearDay() == s.YearDay() && e.Year() == s.Year() {
			out += "–" + e.Format("15:04")
		} else {
			out += " – " + e.Format("Mon Jan 2, 15:04")
		}
	}
	return out
}

// ---- palette ----------------------------------------------------------------------

// ecoCommandItems are the Calendar entries of the command palette. Without
// the calendar features they are absent; with them but without a usable
// TideCal they are shown disabled, with the reason.
func (m Model) ecoCommandItems(hasMessage, composing bool) []commandItem {
	if !m.ecoOn() {
		return nil
	}
	entry := func(id, label string, ok bool, why string) commandItem {
		if !ok {
			label += " (" + why + ")"
		}
		return commandItem{id: id, label: label, enabled: ok}
	}
	agendaOK, agendaWhy := m.ecoAvail(ecosystem.Needs.Agenda...)
	if composing {
		ok, why := m.ecoAvail(ecosystem.Needs.Slots...)
		return []commandItem{entry("eco-slots", "Calendar: insert available times", ok, why)}
	}
	items := []commandItem{entry("eco-today", "Calendar: today", agendaOK, agendaWhy)}
	invOK, invWhy := m.ecoAvail(ecosystem.Needs.Invitations...)
	hasCard := m.eco.card.Message != "" && m.eco.cardMsg == m.contentMessageID
	respondOK, respondWhy := invOK, invWhy
	if invOK && !hasCard {
		respondOK, respondWhy = false, "no invitation in this message"
	}
	items = append(items, entry("eco-respond", "Calendar: respond to this invitation", respondOK, respondWhy))
	items = append(items, entry("eco-review", "Calendar: review invitations", invOK, invWhy))
	createOK, createWhy := m.ecoAvail(ecosystem.Needs.Create...)
	if createOK && !hasMessage {
		createOK, createWhy = false, "select a message first"
	}
	items = append(items, entry("eco-create", "Calendar: create event from this message", createOK, createWhy))
	linkedOK, linkedWhy := m.ecoAvail(ecosystem.Needs.Linked...)
	if linkedOK && !hasMessage {
		linkedOK, linkedWhy = false, "select a message first"
	}
	return append(items, entry("eco-linked", "Calendar: open linked event", linkedOK, linkedWhy))
}

// executeEcosystemCommand runs a Calendar palette entry.
func (m Model) executeEcosystemCommand(id string) (tea.Model, tea.Cmd) {
	switch id {
	case "eco-today":
		return m.ecoOpenPanel()
	case "eco-respond":
		return m.ecoOpenInvitation()
	case "eco-review":
		return m.ecoOpenReview()
	case "eco-create":
		return m.ecoOpenCreate()
	case "eco-linked":
		return m.ecoOpenLinked()
	case "eco-slots":
		return m.ecoOpenSlots()
	}
	return m, nil
}

// ---- keys ---------------------------------------------------------------------------

// ecoMainKey handles the two calendar keys in the main panes. ok is false for
// any other key, and for these keys when the calendar features are off, so the
// keys do nothing at all for someone who does not use TideCal.
func (m Model) ecoMainKey(msg tea.KeyMsg) (tea.Model, tea.Cmd, bool) {
	if !m.ecoOn() || m.focused == paneAccounts {
		return m, nil, false
	}
	switch {
	case keyMatches(msg, m.keys.CalendarPanel):
		next, cmd := m.ecoOpenPanel()
		return next, cmd, true
	case keyMatches(msg, m.keys.Invitation):
		next, cmd := m.ecoOpenInvitation()
		return next, cmd, true
	}
	return m, nil, false
}

// ---- opening resources from other applications -----------------------------------

// ecoOpen shows a message or draft another application asked for. It refuses
// politely rather than disturbing a message being written.
func (m Model) ecoOpen(raw string) (tea.Model, tea.Cmd) {
	ref, err := tidewire.ParseRef(raw)
	if err != nil || ref.App != "mail" {
		return m, nil
	}
	if m.overlay != overlayNone {
		m.setStatus("another Tide application asked to open a message; close this dialog and ask again", false)
		return m, m.clearStatusCmd()
	}
	switch ref.Type {
	case "draft":
		id, err := ecosystem.ParseDraftRef(ref.String())
		if err != nil || m.db == nil {
			return m, nil
		}
		d, err := m.db.GetDraft(id)
		if err != nil {
			m.setStatus("that draft is no longer here", true)
			return m, m.clearStatusCmd()
		}
		m.compose = NewComposeFromDraft(d, m.cfg.Accounts, m.addressBook)
		m.overlay = overlayCompose
		return m, nil
	case "message", "thread":
		account, messageID, err := ecosystem.ParseMessageRef(ref.String(), true)
		if err != nil || m.db == nil {
			return m, nil
		}
		found, err := m.db.MessageByMessageID(account, messageID)
		if errors.Is(err, sql.ErrNoRows) || err != nil {
			m.setStatus("that message is not in this TideMail's cache", true)
			return m, m.clearStatusCmd()
		}
		m.pendingNotificationMessage = found.ID
		return m, m.openPendingNotification()
	}
	return m, nil
}

// ---- opening a calendar event in TideCal ------------------------------------------

// ecoCalendarLink turns a validated tide://calendar reference into the
// tidecal:// link `tidecal tui --link` takes. ok is false for anything that is
// not an event, occurrence or calendar reference.
func ecoCalendarLink(raw string) (string, bool) {
	ref, err := tidewire.ParseRef(raw)
	if err != nil || ref.App != "calendar" {
		return "", false
	}
	switch ref.Type {
	case "event", "occurrence":
		link := "tidecal://event/" + url.PathEscape(ref.ID)
		if r := ref.Get("r"); r != "" {
			link += "?r=" + url.QueryEscape(r)
		}
		return link, true
	case "calendar":
		return "tidecal://calendar/" + url.PathEscape(ref.ID), true
	}
	return "", false
}

// ecoOpenInCalendar opens a calendar reference in TideCal's terminal
// interface, but only when [ecosystem] calendar_command names the executable.
// Otherwise it says what the reference is and how to enable opening.
func (m Model) ecoOpenInCalendar(raw string) (tea.Model, tea.Cmd) {
	link, ok := ecoCalendarLink(raw)
	if !ok {
		m.setStatus("that is not an event reference", true)
		return m, m.clearStatusCmd()
	}
	command := strings.TrimSpace(m.eco.hooks.CalendarCommand)
	if command == "" {
		m.setStatus("event "+ecosystem.Clean(raw, 120)+" (set [ecosystem] calendar_command to open it from here)", false)
		return m, m.clearStatusCmd()
	}
	if _, err := os.Stat(command); err != nil {
		if _, err := exec.LookPath(command); err != nil {
			m.setStatus("calendar_command is not an executable I can find", true)
			return m, m.clearStatusCmd()
		}
	}
	cmd := exec.Command(command, "tui", "--link", link) //nolint:gosec // the user named the program; the link is validated above
	m.overlay = overlayNone
	return m, tea.ExecProcess(cmd, func(err error) tea.Msg {
		if err != nil {
			return ErrMsg{Err: fmt.Errorf("tidecal ended with an error")}
		}
		return nil
	})
}

// ---- events published to other applications -------------------------------------------

// ecoMessageRef returns the stable reference of a cached message, resolving
// the account through its mailbox. ok is false without a Message-ID.
func (m Model) ecoMessageRef(msg db.Message) (accountID string, ok bool) {
	acfg, err := m.accountCfgForMailbox(msg.MailboxID)
	if err != nil {
		return "", false
	}
	if _, ok := ecosystem.MessageRef(acfg.ID, msg.MessageID); !ok {
		return "", false
	}
	return acfg.ID, true
}

// ecoPublishArrivals announces genuinely new mail (cold syncs are history, not
// arrivals) and invitations among it. Events are best effort and not durable.
func (m *Model) ecoPublishArrivals(msg MailboxSyncedMsg) {
	s := m.eco.hooks.Service
	if s == nil || msg.Err != nil || msg.Cold || len(msg.NewMessages) == 0 {
		return
	}
	for i, nm := range msg.NewMessages {
		if i == 50 {
			return // a flood is not worth thousands of events
		}
		account, ok := m.ecoMessageRef(nm)
		if !ok {
			continue
		}
		s.PublishMessage(tidewire.EvMailReceived, account, nm.MessageID)
		if !nm.HasAttachment || nm.ID == 0 || m.db == nil {
			continue
		}
		if atts, err := m.db.GetAttachmentsMeta(nm.ID); err == nil {
			for j, a := range atts {
				if a.IsCalendar() {
					s.PublishInvitation(account, nm.MessageID, itoa(j+1), "")
					break
				}
			}
		}
	}
}

// ecoPublishRead announces a confirmed read-state change to read.
func (m *Model) ecoPublishRead(msg db.Message, read bool) {
	if s := m.eco.hooks.Service; s != nil && read {
		if account, ok := m.ecoMessageRef(msg); ok {
			s.PublishMessage(tidewire.EvMailRead, account, msg.MessageID)
		}
	}
}

// ecoPublishDeleted announces messages that were removed. It runs before the
// messages leave memory, because the reference needs their Message-ID.
func (m *Model) ecoPublishDeleted(refs []MessageRef) {
	s := m.eco.hooks.Service
	if s == nil {
		return
	}
	for _, r := range refs {
		for i := range m.messages {
			if m.messages[i].ID == r.ID {
				if account, ok := m.ecoMessageRef(m.messages[i]); ok {
					s.PublishMessage(tidewire.EvMailDeleted, account, m.messages[i].MessageID)
				}
				break
			}
		}
	}
}

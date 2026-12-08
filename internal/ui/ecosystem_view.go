package ui

import (
	"context"
	"fmt"
	"sort"
	"strings"
	"time"

	"github.com/allisonhere/tidewire/svc"
	"github.com/charmbracelet/bubbles/textinput"
	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"

	"github.com/allisonhere/tidemail/internal/db"
	"github.com/allisonhere/tidemail/internal/ecosystem"
)

// ecoKind says which calendar view the ecosystem overlay is showing.
type ecoKind int

const (
	ecoNone ecoKind = iota
	ecoPanel
	ecoInvitation
	ecoSlots
	ecoCreate
	ecoReview
	ecoLinked
)

// ecoLine is one row of a list view. Only rows with a ref (or, in the review
// list, a message) can be selected.
type ecoLine struct {
	text  string
	role  string // svc.Role*; header rows use "header"
	ref   string // tide:// reference to open in TideCal
	msgID int64  // cache ID of a message to jump to
}

// ecoView is the state of the overlay.
type ecoView struct {
	kind    ecoKind
	gen     uint64
	loading bool
	err     string
	lines   []ecoLine
	cursor  int
	ret     overlayMode // overlay to return to on close (compose, when inserting times)

	// slots
	slots    []svc.Slot
	zone     string
	picked   map[int]bool
	duration int

	// create
	form ecoForm
}

// ecoForm is the "create event from this message" form.
type ecoForm struct {
	fields   []textinput.Model
	labels   []string
	focus    int
	confirm  bool
	err      string
	msgRef   string
	draft    svc.EventDraft
	creating bool
}

type ecoReviewItem struct {
	MsgID int64
	Title string
	From  string
	Date  time.Time
}

type ecoPanelData struct {
	Today, Upcoming []svc.AgendaItem
	Busy            []svc.Span
	Slots           []svc.Slot
	Zone            string
	AvailNote       string
}

var ecoDurations = []int{15, 30, 45, 60, 90}

// ---- opening --------------------------------------------------------------------

func (m *Model) ecoStartView(kind ecoKind) {
	m.eco.gen++
	m.eco.view = ecoView{kind: kind, gen: m.eco.gen, loading: true, ret: m.overlay}
	m.overlay = overlayEcosystem
}

func (m Model) ecoRefuse(why string) (tea.Model, tea.Cmd) {
	m.setStatus(why, false)
	return m, m.clearStatusCmd()
}

func (m Model) ecoOpenPanel() (tea.Model, tea.Cmd) {
	if ok, why := m.ecoAvail(ecosystem.Needs.Agenda...); !ok {
		return m.ecoRefuse("Calendar: " + why)
	}
	m.ecoStartView(ecoPanel)
	withAvail, _ := m.ecoAvail(svc.MCalAvailability)
	return m, ecoPanelCmd(m.eco.hooks.Calendar, m.eco.view.gen, time.Now(), withAvail)
}

func ecoPanelCmd(cal ecosystem.CalendarAPI, gen uint64, now time.Time, withAvail bool) tea.Cmd {
	return func() tea.Msg {
		ctx, cancel := context.WithTimeout(context.Background(), ecoCallTimeout)
		defer cancel()
		dayStart := time.Date(now.Year(), now.Month(), now.Day(), 0, 0, 0, 0, now.Location())
		dayEnd := dayStart.AddDate(0, 0, 1)
		var d ecoPanelData
		today, err := svc.Do[svc.AgendaResult](ctx, cal, svc.MCalAgenda, svc.AgendaParams{From: dayStart.UTC(), To: dayEnd.UTC(), Page: svc.Page{Limit: 50}})
		if err != nil {
			return ecoPanelMsg{Gen: gen, Err: err}
		}
		d.Today = today.Items
		up, err := svc.Do[svc.AgendaResult](ctx, cal, svc.MCalAgenda, svc.AgendaParams{From: dayEnd.UTC(), To: dayEnd.AddDate(0, 0, 14).UTC(), Page: svc.Page{Limit: 3}})
		if err != nil {
			return ecoPanelMsg{Gen: gen, Err: err}
		}
		d.Upcoming = up.Items
		if !withAvail {
			d.AvailNote = "availability is not shared by TideCal"
		} else if av, err := svc.Do[svc.AvailabilityResult](ctx, cal, svc.MCalAvailability, svc.AvailabilityParams{From: now.UTC(), To: dayEnd.UTC(), Duration: 30, Limit: 3}); err != nil {
			d.AvailNote = "availability could not be read"
		} else {
			d.Busy, d.Slots, d.Zone = av.Busy, av.Slots, av.Zone
		}
		return ecoPanelMsg{Gen: gen, Data: d}
	}
}

func agendaRow(it svc.AgendaItem, withDay bool) ecoLine {
	when := it.Start.Local().Format("15:04") + "–" + it.End.Local().Format("15:04")
	if it.AllDay {
		when = "all day"
	}
	if withDay {
		when = it.Start.Local().Format("Mon Jan 2") + " " + when
	}
	text := when + "  " + ecosystem.Clean(firstNonEmptyStr(it.Title, "(no title)"), 80)
	role := svc.RoleNormal
	if it.Conflicts > 0 {
		text += "  (conflict)"
		role = svc.RoleWarning
	}
	ref := ""
	if _, ok := ecoCalendarLink(it.Event); ok {
		ref = it.Event
	}
	return ecoLine{text: text, role: role, ref: ref}
}

func (m Model) ecoPanelLoaded(msg ecoPanelMsg) Model {
	v := &m.eco.view
	if m.overlay != overlayEcosystem || v.kind != ecoPanel || msg.Gen != v.gen {
		return m
	}
	v.loading = false
	if msg.Err != nil {
		v.err = ecosystem.Failure(msg.Err)
		return m
	}
	d := msg.Data
	v.lines = []ecoLine{{text: "Today · " + time.Now().Format("Mon Jan 2"), role: "header"}}
	sort.SliceStable(d.Today, func(i, j int) bool { return d.Today[i].Start.Before(d.Today[j].Start) })
	for _, it := range d.Today {
		v.lines = append(v.lines, agendaRow(it, false))
	}
	if len(d.Today) == 0 {
		v.lines = append(v.lines, ecoLine{text: "Nothing scheduled", role: svc.RoleMuted})
	}
	v.lines = append(v.lines, ecoLine{text: "Next up", role: "header"})
	for _, it := range d.Upcoming {
		v.lines = append(v.lines, agendaRow(it, true))
	}
	if len(d.Upcoming) == 0 {
		v.lines = append(v.lines, ecoLine{text: "Nothing in the next two weeks", role: svc.RoleMuted})
	}
	if p := m.eco.card.Preview; p != nil && m.eco.cardMsg == m.contentMessageID && !p.Start.IsZero() {
		v.lines = append(v.lines, ecoLine{text: "This invitation · " + p.Start.Local().Format("Mon Jan 2"), role: "header"})
		if len(p.Conflicts) == 0 {
			v.lines = append(v.lines, ecoLine{text: "No conflicts", role: svc.RoleSuccess})
		}
		for _, c := range p.Conflicts {
			row := agendaRow(c, true)
			row.role = svc.RoleWarning
			v.lines = append(v.lines, row)
		}
	}
	v.lines = append(v.lines, ecoLine{text: "Availability today", role: "header"})
	if d.AvailNote != "" {
		v.lines = append(v.lines, ecoLine{text: d.AvailNote, role: svc.RoleMuted})
	} else {
		v.lines = append(v.lines, ecoLine{text: "Busy: " + spanList(d.Busy, "none")}, ecoLine{text: "Free: " + slotList(d.Slots)})
	}
	v.cursor = firstSelectable(v.lines)
	return m
}

func spanList(spans []svc.Span, none string) string {
	out := make([]string, 0, len(spans))
	for _, b := range spans {
		out = append(out, b.Start.Local().Format("15:04")+"–"+b.End.Local().Format("15:04"))
	}
	if len(out) == 0 {
		return none
	}
	return strings.Join(out, ", ")
}

func slotList(slots []svc.Slot) string {
	spans := make([]svc.Span, len(slots))
	for i, s := range slots {
		spans[i] = s.Span
	}
	return spanList(spans, "no free 30-minute slot left today")
}

func firstSelectable(lines []ecoLine) int {
	for i, l := range lines {
		if l.ref != "" || l.msgID != 0 {
			return i
		}
	}
	return 0
}

// ---- invitation ------------------------------------------------------------------

func (m Model) ecoOpenInvitation() (tea.Model, tea.Cmd) {
	if ok, why := m.ecoAvail(ecosystem.Needs.Invitations...); !ok {
		return m.ecoRefuse("Calendar: " + why)
	}
	if m.eco.card.Message == "" || m.eco.cardMsg != m.contentMessageID {
		return m.ecoRefuse("There is no calendar invitation in the open message")
	}
	m.ecoStartView(ecoInvitation)
	m.eco.view.loading = false
	// An invitation that is not in the cache yet is fetched when the user
	// presses enter in the overlay, never automatically.
	return m, nil
}

func (m Model) ecoResponded(msg ecoRespondMsg) (tea.Model, tea.Cmd) {
	if msg.Gen != m.eco.card.Gen {
		return m, nil
	}
	card, eff := m.eco.card.Responded(msg.Gen, msg.Result, msg.Err)
	answered := m.eco.card.Pending
	m.eco.card = card
	m.ecoCardChanged()
	var cmds []tea.Cmd
	if card.Phase == ecosystem.PhaseDone {
		cmds = append(cmds, ecoMarkAnswered(m.db, card.Message, card.Part, answered))
	}
	if eff == ecosystem.EffectDraft && card.Result != nil && card.Result.Reply != nil {
		m.ecoOpenReplyDraft(*card.Result.Reply)
		m.setStatus("reply draft ready: review it and press send when you are happy with it", false)
		cmds = append(cmds, m.clearStatusCmd())
	} else if card.Phase == ecosystem.PhaseDone {
		// A duplicate answer, or one TideCal delivers itself: nothing to compose.
		m.setStatus("already answered; nothing new to send", false)
		cmds = append(cmds, m.clearStatusCmd())
	}
	return m, tea.Batch(cmds...)
}

func ecoMarkAnswered(database *db.DB, ref, part, response string) tea.Cmd {
	if database == nil || response == "" {
		return nil
	}
	return func() tea.Msg {
		return ecoMarkedMsg{Err: ecosystem.MarkAnswered(database, ref, part, response, time.Now())}
	}
}

// ecoOpenReplyDraft turns TideCal's reply into a compose window for the user
// to review. It never sends: the reply is an ordinary unsent draft, with the
// calendar reply attached, addressed and threaded to the invitation.
func (m *Model) ecoOpenReplyDraft(r svc.ReplyDraft) {
	info := m.eco.info
	acfg, err := m.accountCfgForMailbox(info.msg.MailboxID)
	if err != nil {
		m.setStatus("could not prepare the reply draft: "+err.Error(), true)
		return
	}
	to, subject, body := ecosystem.ReplyDraftText(r)
	c := NewReply(info.msg, acfg, m.cfg.Accounts, m.addressBook)
	c.toInput.SetValue(to)
	c.subjectInput.SetValue(subject)
	c.setInitialBody(body, "")
	if r.ICS != "" {
		c.attachments = append(c.attachments, attachmentFile{Name: "invitation-reply.ics", Data: []byte(r.ICS)})
	}
	c.dirty = true
	m.compose = focusReplyBody(c, true)
	m.eco.view = ecoView{}
	m.overlay = overlayCompose
}

// ---- review invitations ------------------------------------------------------------

func (m Model) ecoOpenReview() (tea.Model, tea.Cmd) {
	if ok, why := m.ecoAvail(ecosystem.Needs.Invitations...); !ok {
		return m.ecoRefuse("Calendar: " + why)
	}
	m.ecoStartView(ecoReview)
	database, gen := m.db, m.eco.view.gen
	return m, func() tea.Msg {
		msgs, _, err := database.CalendarMessages(time.Time{}, 50, 0)
		if err != nil {
			return ecoReviewMsg{Gen: gen, Err: err}
		}
		var items []ecoReviewItem
		for _, x := range msgs {
			atts, err := database.GetAttachmentsMeta(x.ID)
			if err != nil {
				return ecoReviewMsg{Gen: gen, Err: err}
			}
			part := 0
			for i, a := range atts {
				if a.IsCalendar() {
					part = i + 1
					break
				}
			}
			ref, ok := ecosystem.MessageRef(x.AccountConfigID, x.MessageID)
			if part == 0 || !ok {
				continue
			}
			if _, _, answered := ecosystem.Answered(database, ref, itoa(part)); answered {
				continue
			}
			items = append(items, ecoReviewItem{MsgID: x.ID, Title: x.Subject, From: x.From, Date: x.Date})
		}
		return ecoReviewMsg{Gen: gen, Items: items}
	}
}

func (m Model) ecoReviewLoaded(msg ecoReviewMsg) Model {
	v := &m.eco.view
	if m.overlay != overlayEcosystem || v.kind != ecoReview || msg.Gen != v.gen {
		return m
	}
	v.loading = false
	if msg.Err != nil {
		v.err = "could not read the cache"
		return m
	}
	for _, it := range msg.Items {
		v.lines = append(v.lines, ecoLine{msgID: it.MsgID,
			text: it.Date.Format("Jan 2") + "  " + ecosystem.Clean(firstNonEmptyStr(it.Title, "(no subject)"), 70) + "  ·  " + ecosystem.Clean(it.From, 40)})
	}
	if len(v.lines) == 0 {
		v.lines = []ecoLine{{text: "No unanswered invitations in the cache", role: svc.RoleMuted}}
	}
	v.cursor = firstSelectable(v.lines)
	return m
}

// ---- linked events -------------------------------------------------------------------

func (m Model) ecoOpenLinked() (tea.Model, tea.Cmd) {
	if ok, why := m.ecoAvail(ecosystem.Needs.Linked...); !ok {
		return m.ecoRefuse("Calendar: " + why)
	}
	msg := m.commandMessage()
	if msg == nil {
		return m.ecoRefuse("Select a message first")
	}
	account, ok := m.ecoMessageRef(*msg)
	if !ok {
		return m.ecoRefuse("This message has no stable reference (no Message-ID)")
	}
	ref, _ := ecosystem.MessageRef(account, msg.MessageID)
	m.ecoStartView(ecoLinked)
	cal, gen := m.eco.hooks.Calendar, m.eco.view.gen
	return m, func() tea.Msg {
		ctx, cancel := context.WithTimeout(context.Background(), ecoCallTimeout)
		defer cancel()
		res, err := svc.Do[svc.AgendaResult](ctx, cal, svc.MCalEventsLinked, svc.LinkedParams{Target: ref, Page: svc.Page{Limit: 25}})
		return ecoLinkedMsg{Gen: gen, Items: res.Items, Err: err}
	}
}

func (m Model) ecoLinkedLoaded(msg ecoLinkedMsg) Model {
	v := &m.eco.view
	if m.overlay != overlayEcosystem || v.kind != ecoLinked || msg.Gen != v.gen {
		return m
	}
	v.loading = false
	if msg.Err != nil {
		v.err = ecosystem.Failure(msg.Err)
		return m
	}
	for _, it := range msg.Items {
		v.lines = append(v.lines, agendaRow(it, true))
	}
	if len(v.lines) == 0 {
		v.lines = []ecoLine{{text: "No events are linked to this message", role: svc.RoleMuted}}
	}
	v.cursor = firstSelectable(v.lines)
	return m
}

// ---- available times --------------------------------------------------------------------

func (m Model) ecoOpenSlots() (tea.Model, tea.Cmd) {
	if ok, why := m.ecoAvail(ecosystem.Needs.Slots...); !ok {
		return m.ecoRefuse("Calendar: " + why)
	}
	m.ecoStartView(ecoSlots)
	m.eco.view.duration = 1 // 30 minutes
	m.eco.view.picked = map[int]bool{}
	return m, m.ecoSlotsCmd()
}

func (m Model) ecoSlotsCmd() tea.Cmd {
	cal, gen, minutes := m.eco.hooks.Calendar, m.eco.view.gen, ecoDurations[m.eco.view.duration]
	return func() tea.Msg {
		ctx, cancel := context.WithTimeout(context.Background(), ecoCallTimeout)
		defer cancel()
		now := time.Now()
		res, err := svc.Do[svc.ProposeResult](ctx, cal, svc.MCalSlotsPropose, svc.ProposeParams{Duration: minutes, From: now.UTC(), To: now.AddDate(0, 0, 14).UTC(), Limit: 8})
		return ecoSlotsMsg{Gen: gen, Slot: res, Err: err}
	}
}

func (m Model) ecoSlotsLoaded(msg ecoSlotsMsg) Model {
	v := &m.eco.view
	if m.overlay != overlayEcosystem || v.kind != ecoSlots || msg.Gen != v.gen {
		return m
	}
	v.loading = false
	if msg.Err != nil {
		v.err = ecosystem.Failure(msg.Err)
		return m
	}
	v.slots, v.zone, v.picked, v.cursor = msg.Slot.Slots, msg.Slot.Zone, map[int]bool{}, 0
	return m
}

// ---- create event ----------------------------------------------------------------------

func (m Model) ecoOpenCreate() (tea.Model, tea.Cmd) {
	if ok, why := m.ecoAvail(ecosystem.Needs.Create...); !ok {
		return m.ecoRefuse("Calendar: " + why)
	}
	msg := m.commandMessage()
	if msg == nil {
		return m.ecoRefuse("Select a message first")
	}
	account, ok := m.ecoMessageRef(*msg)
	if !ok {
		return m.ecoRefuse("This message has no stable reference (no Message-ID)")
	}
	ref, _ := ecosystem.MessageRef(account, msg.MessageID)
	m.ecoStartView(ecoCreate)
	v := &m.eco.view
	v.loading = false
	when := time.Now().Add(24 * time.Hour).Truncate(time.Hour)
	if p := m.eco.card.Preview; p != nil && m.eco.cardMsg == msg.ID && !p.Start.IsZero() {
		when = p.Start.Local()
	}
	mk := func(value, placeholder string, limit int) textinput.Model {
		t := textinput.New()
		t.Placeholder, t.CharLimit = placeholder, limit
		t.SetValue(value)
		return t
	}
	v.form = ecoForm{
		labels: []string{"Title", "Date", "Start", "Minutes", "Where"},
		fields: []textinput.Model{
			mk(ecosystem.Clean(msg.Subject, ecosystem.MaxTitle), "event title", 200),
			mk(when.Format("2006-01-02"), "YYYY-MM-DD", 10),
			mk(when.Format("15:04"), "HH:MM", 5),
			mk("30", "length in minutes", 4),
			mk("", "optional", 200),
		},
		msgRef: ref,
	}
	v.form.fields[0].Focus()
	return m, nil
}

func (m Model) ecoFormKey(msg tea.KeyMsg) (tea.Model, tea.Cmd) {
	f := &m.eco.view.form
	if f.creating {
		return m, nil
	}
	if f.confirm {
		switch {
		case keyMatches(msg, m.keys.Yes):
			f.creating = true
			cal, gen, draft, ref := m.eco.hooks.Calendar, m.eco.view.gen, f.draft, f.msgRef
			return m, func() tea.Msg {
				ctx, cancel := context.WithTimeout(context.Background(), ecoCallTimeout)
				defer cancel()
				res, err := svc.Do[svc.CreateResult](ctx, cal, svc.MCalEventCreate, svc.CreateParams{Draft: draft, Links: []string{ref}, IdempotencyKey: ecosystem.EventKey(ref, draft)})
				return ecoCreatedMsg{Gen: gen, Res: res, Err: err}
			}
		case keyMatches(msg, m.keys.No), keyMatches(msg, m.keys.Cancel):
			f.confirm = false
		}
		return m, nil
	}
	switch msg.String() {
	case "esc":
		return m.ecoClose()
	case "tab", "down":
		f.fields[f.focus].Blur()
		f.focus = (f.focus + 1) % len(f.fields)
		f.fields[f.focus].Focus()
		return m, nil
	case "shift+tab", "up":
		f.fields[f.focus].Blur()
		f.focus = (f.focus + len(f.fields) - 1) % len(f.fields)
		f.fields[f.focus].Focus()
		return m, nil
	case "enter":
		draft, err := ecosystem.BuildEventDraft(f.fields[0].Value(), f.fields[1].Value(), f.fields[2].Value(), f.fields[3].Value(), f.fields[4].Value(), ecosystem.LocalZone())
		if err != nil {
			f.err = err.Error()
			return m, nil
		}
		f.err, f.draft, f.confirm = "", draft, true
		return m, nil
	}
	var cmd tea.Cmd
	f.fields[f.focus], cmd = f.fields[f.focus].Update(msg)
	return m, cmd
}

func (m Model) ecoCreated(msg ecoCreatedMsg) (tea.Model, tea.Cmd) {
	if m.overlay != overlayEcosystem || m.eco.view.kind != ecoCreate || msg.Gen != m.eco.view.gen {
		return m, nil
	}
	f := &m.eco.view.form
	f.creating = false
	if msg.Err != nil {
		f.confirm = false
		f.err = ecosystem.Failure(msg.Err)
		return m, nil
	}
	m.overlay = m.eco.view.ret
	m.eco.view = ecoView{}
	text := "event created in TideCal"
	if !msg.Res.Created {
		text = "that event already exists in TideCal; nothing new was created"
	}
	m.setStatus(text, false)
	return m, m.clearStatusCmd()
}

// ---- closing and keys ----------------------------------------------------------------------

func (m Model) ecoClose() (tea.Model, tea.Cmd) {
	m.overlay = m.eco.view.ret
	m.eco.view = ecoView{}
	return m, nil
}

func (m Model) handleEcosystemKey(msg tea.KeyMsg) (tea.Model, tea.Cmd) {
	v := &m.eco.view
	if v.kind == ecoNone {
		return m.ecoClose()
	}
	if v.kind == ecoCreate {
		return m.ecoFormKey(msg)
	}
	s := msg.String()
	if s == "esc" || (v.kind == ecoPanel && keyMatches(msg, m.keys.CalendarPanel)) || (v.kind == ecoInvitation && keyMatches(msg, m.keys.Invitation)) {
		if v.kind == ecoInvitation && m.eco.card.Phase == ecosystem.PhaseConfirming {
			m.eco.card, _ = m.eco.card.Confirm(false)
			return m, nil
		}
		return m.ecoClose()
	}
	switch v.kind {
	case ecoInvitation:
		return m.ecoInvitationKey(msg)
	case ecoSlots:
		return m.ecoSlotsKey(msg)
	}
	// Lists: panel, review, linked.
	switch s {
	case "down", "j":
		v.cursor = nextSelectable(v.lines, v.cursor, 1)
	case "up", "k":
		v.cursor = nextSelectable(v.lines, v.cursor, -1)
	case "r":
		if v.kind == ecoPanel {
			m.overlay = v.ret
			return m.ecoOpenPanel()
		}
	case "enter":
		if v.cursor < 0 || v.cursor >= len(v.lines) {
			return m, nil
		}
		l := v.lines[v.cursor]
		switch {
		case l.msgID != 0:
			m.overlay = overlayNone
			m.eco.view = ecoView{}
			m.pendingNotificationMessage = l.msgID
			return m, m.openPendingNotification()
		case l.ref != "":
			return m.ecoOpenInCalendar(l.ref)
		}
	}
	return m, nil
}

func nextSelectable(lines []ecoLine, from, delta int) int {
	for i := from + delta; i >= 0 && i < len(lines); i += delta {
		if lines[i].ref != "" || lines[i].msgID != 0 {
			return i
		}
	}
	return from
}

func (m Model) ecoInvitationKey(msg tea.KeyMsg) (tea.Model, tea.Cmd) {
	c := m.eco.card
	switch c.Phase {
	case ecosystem.PhaseIdle:
		if msg.String() == "enter" && !m.eco.info.fetching {
			m.eco.info.fetching = true
			m.eco.card.Gen++
			return m, m.ecoCardInitCmd(true)
		}
	case ecosystem.PhaseReady:
		pick := map[string]string{"a": ecosystem.Accept, "d": ecosystem.Decline, "t": ecosystem.Tentative}[msg.String()]
		if pick == "" {
			return m, nil
		}
		if ok, why := c.CanAnswer(pick); !ok {
			m.setStatus(why, false)
			return m, m.clearStatusCmd()
		}
		m.eco.card = c.Choose(pick)
	case ecosystem.PhaseConfirming:
		switch {
		case keyMatches(msg, m.keys.Yes):
			next, eff := c.Confirm(true)
			m.eco.card = next
			if eff != ecosystem.EffectRespond {
				return m, nil
			}
			cal, p, gen := m.eco.hooks.Calendar, next.RespondParams(), next.Gen
			return m, func() tea.Msg {
				ctx, cancel := context.WithTimeout(context.Background(), ecoCallTimeout)
				defer cancel()
				res, err := svc.Do[svc.InviteRespondResult](ctx, cal, svc.MCalInviteRespond, p)
				return ecoRespondMsg{Gen: gen, Result: res, Err: err}
			}
		case keyMatches(msg, m.keys.No):
			m.eco.card, _ = c.Confirm(false)
		}
	case ecosystem.PhaseFailed:
		if msg.String() == "r" {
			next, eff := c.Retry()
			m.eco.card = next
			if eff == ecosystem.EffectPreview {
				return m, m.ecoPreviewCmd(next)
			}
		}
	}
	return m, nil
}

func (m Model) ecoSlotsKey(msg tea.KeyMsg) (tea.Model, tea.Cmd) {
	v := &m.eco.view
	switch msg.String() {
	case "down", "j":
		if v.cursor < len(v.slots)-1 {
			v.cursor++
		}
	case "up", "k":
		if v.cursor > 0 {
			v.cursor--
		}
	case " ", "space":
		if v.cursor < len(v.slots) {
			v.picked[v.cursor] = !v.picked[v.cursor]
		}
	case "left", "h", "right", "l":
		step := 1
		if msg.String() == "left" || msg.String() == "h" {
			step = -1
		}
		next := v.duration + step
		if next >= 0 && next < len(ecoDurations) && !v.loading {
			v.duration, v.loading = next, true
			m.eco.gen++
			v.gen = m.eco.gen
			return m, m.ecoSlotsCmd()
		}
	case "enter":
		var chosen []svc.Slot
		for i, s := range v.slots {
			if v.picked[i] {
				chosen = append(chosen, s)
			}
		}
		if len(chosen) == 0 && v.cursor < len(v.slots) {
			chosen = []svc.Slot{v.slots[v.cursor]}
		}
		if len(chosen) == 0 {
			return m, nil
		}
		text := ecosystem.FormatSlots(chosen, v.zone)
		ret := v.ret
		m.eco.view = ecoView{}
		m.overlay = ret
		if ret == overlayCompose {
			m.compose.bodyInput.InsertText(text)
			m.compose.dirty = true
		}
		return m, nil
	}
	return m, nil
}

// ---- rendering --------------------------------------------------------------------------------

func (m Model) renderEcosystemOverlay() string {
	winW := max(30, min(m.width-6, 88))
	chrome := newManagerChrome(winW, m.styles.Theme, m.styles.PlainUI)
	rows, hints, title := m.ecoRows(winW-4, chrome)
	maxRows := max(4, min(m.height-9, 26))
	if len(rows) > maxRows {
		rows = rows[:maxRows]
	}
	body := lipgloss.NewStyle().Background(chrome.baseBg).Foreground(chrome.text).Width(winW).Padding(1, 2).Render(strings.Join(rows, "\n"))
	inner := lipgloss.JoinVertical(lipgloss.Left, body, renderSoftHints(winW, chrome, hints...))
	inner = clampView(inner, winW, strings.Count(inner, "\n")+1, chrome.baseBg)
	return renderSoftPanelBox(inner, winW, "tidemail", title, chrome)
}

// ecoRows lays out the rows of the current view. Every piece of text that
// came from TideCal or from a message passes through ecosystem.Clean on its
// way into a row, so it is drawn as text and never as terminal control.
func (m Model) ecoRows(width int, chrome managerChrome) (rows, hints []string, title string) {
	base := lipgloss.NewStyle().Background(chrome.baseBg)
	text := base.Foreground(chrome.text)
	muted := base.Foreground(chrome.muted)
	accent := base.Foreground(chrome.accent).Bold(true)
	bad := base.Foreground(chrome.errorFg)
	line := func(st lipgloss.Style, s string) string {
		return st.Render(truncate(ecosystem.Clean(s, 0), max(1, width)))
	}
	roleStyle := func(role string) lipgloss.Style {
		switch role {
		case "header":
			return accent
		case svc.RoleMuted:
			return muted
		case svc.RoleError, svc.RoleWarning:
			return bad
		}
		return text
	}
	v := m.eco.view
	hints = []string{"esc", "close"}
	if v.err != "" {
		return []string{line(bad, v.err)}, hints, "calendar"
	}
	if v.loading {
		return []string{line(muted, "Asking TideCal…")}, hints, "calendar"
	}
	switch v.kind {
	case ecoInvitation:
		return m.ecoInvitationRows(chrome, line)
	case ecoCreate:
		return m.ecoFormRows(width, chrome, line)
	case ecoSlots:
		title = "available times"
		rows = append(rows, line(muted, fmt.Sprintf("%d-minute slots, next two weeks (zone %s)", ecoDurations[v.duration], ecosystem.Clean(v.zone, 40))))
		if len(v.slots) == 0 {
			rows = append(rows, line(muted, "TideCal found no free slot"))
		}
		for i, s := range v.slots {
			mark := "[ ] "
			if v.picked[i] {
				mark = "[x] "
			}
			rows = append(rows, softRail(chrome, i == v.cursor, chrome.baseBg)+line(text, mark+ecoWhen(s.Start, s.End)))
		}
		return rows, []string{"↑↓", "move", "space", "pick", "←→", "length", "enter", "insert", "esc", "cancel"}, title
	}
	title = map[ecoKind]string{ecoPanel: "calendar", ecoReview: "invitations", ecoLinked: "linked events"}[v.kind]
	start := clamp(v.cursor-8, 0, max(0, len(v.lines)-1))
	for i := start; i < len(v.lines); i++ {
		l := v.lines[i]
		st := roleStyle(l.role)
		if l.ref != "" || l.msgID != 0 {
			rows = append(rows, softRail(chrome, i == v.cursor, chrome.baseBg)+line(st, l.text))
		} else {
			rows = append(rows, base.Render("  ")+line(st, l.text))
		}
	}
	switch v.kind {
	case ecoPanel:
		hints = []string{"↑↓", "move", "enter", "open in tidecal", "r", "refresh", "esc", "close"}
	case ecoReview:
		hints = []string{"↑↓", "move", "enter", "go to message", "esc", "close"}
	default:
		hints = []string{"↑↓", "move", "enter", "open in tidecal", "esc", "close"}
	}
	return rows, hints, title
}

func (m Model) ecoInvitationRows(chrome managerChrome, line func(lipgloss.Style, string) string) (rows, hints []string, title string) {
	base := lipgloss.NewStyle().Background(chrome.baseBg)
	text := base.Foreground(chrome.text)
	muted := base.Foreground(chrome.muted)
	accent := base.Foreground(chrome.accent).Bold(true)
	bad := base.Foreground(chrome.errorFg)
	c, info := m.eco.card, m.eco.info
	title = "invitation"
	hints = []string{"esc", "close"}
	if p := c.Preview; p != nil {
		rows = append(rows, line(accent, firstNonEmptyStr(p.Title, "(no title)")))
		if !p.Start.IsZero() {
			rows = append(rows, line(text, ecoWhen(p.Start, p.End)))
		}
		if p.Organizer != "" {
			who := "From: " + p.Organizer
			if p.Role != "" {
				who += "  (you are: " + p.Role + ")"
			}
			rows = append(rows, line(text, who))
		}
		state := "Status: " + firstNonEmptyStr(p.State, "new")
		if p.Method != "" {
			state += " · " + p.Method
		}
		rows = append(rows, line(text, state))
		if len(p.Conflicts) == 0 {
			rows = append(rows, line(muted, "No conflicts in your calendar"))
		}
		for _, x := range p.Conflicts {
			rows = append(rows, line(bad, "Conflict: "+agendaRow(x, true).text))
		}
		for _, w := range p.Warnings {
			rows = append(rows, line(bad, "! "+w))
		}
	}
	if info.unverified {
		rows = append(rows, line(bad, "! The sender could not be verified from the message's own checks; TideCal was told so."))
	}
	if c.Previous != "" {
		when := ""
		if !c.PreviousAt.IsZero() {
			when = " on " + c.PreviousAt.Local().Format("Jan 2")
		}
		rows = append(rows, line(muted, "You answered: "+c.Previous+when))
	}
	rows = append(rows, "")
	switch c.Phase {
	case ecosystem.PhaseIdle:
		if info.fetching {
			rows = append(rows, line(muted, "Fetching the invitation from the server…"))
		} else {
			rows = append(rows, line(text, "The invitation is not downloaded yet. Press enter to fetch it."))
			hints = []string{"enter", "fetch", "esc", "close"}
		}
	case ecosystem.PhaseLoading:
		rows = append(rows, line(muted, "Checking with TideCal…"))
	case ecosystem.PhaseReady:
		if c.AlreadyAnswered() {
			rows = append(rows, line(text, "Already answered. You can answer again; TideCal ignores a repeated identical answer."))
		}
		hints = []string{"a", "accept", "d", "decline", "t", "tentative", "esc", "close"}
	case ecosystem.PhaseConfirming:
		rows = append(rows,
			line(accent, strings.ToUpper(c.Pending[:1])+c.Pending[1:]+" this invitation?"),
			line(muted, "TideCal records your answer and TideMail prepares a reply draft."),
			line(muted, "Nothing is sent until you review the draft and send it."))
		hints = []string{"y", "yes", "n", "no"}
	case ecosystem.PhaseResponding:
		rows = append(rows, line(muted, "Recording your answer…"))
	case ecosystem.PhaseDone:
		if c.Result != nil && c.Result.Duplicate {
			rows = append(rows, line(text, "Already answered the same way. Nothing new to send."))
		} else {
			rows = append(rows, line(text, "Answered. The reply draft is open for you to review."))
		}
	case ecosystem.PhaseFailed:
		rows = append(rows, line(bad, c.Err))
		hints = []string{"r", "retry", "esc", "close"}
	}
	return rows, hints, title
}

func (m Model) ecoFormRows(width int, chrome managerChrome, line func(lipgloss.Style, string) string) (rows, hints []string, title string) {
	base := lipgloss.NewStyle().Background(chrome.baseBg)
	text := base.Foreground(chrome.text)
	muted := base.Foreground(chrome.muted)
	accent := base.Foreground(chrome.accent).Bold(true)
	bad := base.Foreground(chrome.errorFg)
	f := m.eco.view.form
	title = "create event"
	if f.confirm || f.creating {
		d := f.draft
		rows = append(rows, line(accent, "Create this event in TideCal?"), "",
			line(text, d.Title), line(text, d.Start+" to "+d.End), line(muted, firstNonEmptyStr(d.Location, "(no location)")), "",
			line(muted, "The event links back to this message. No invitations are sent."))
		if f.creating {
			rows = append(rows, line(muted, "Creating…"))
			return rows, []string{"esc", "wait"}, title
		}
		return rows, []string{"y", "create", "n", "back"}, title
	}
	for i, in := range f.fields {
		in.Width = max(10, width-12)
		in.PromptStyle = base.Foreground(chrome.accent)
		in.TextStyle = text
		in.PlaceholderStyle = muted
		in.Cursor.Style = lipgloss.NewStyle().Background(chrome.accent).Foreground(accentReadableOn(chrome.text, chrome.accent, 4.5))
		in.Prompt = ""
		label := base.Foreground(chrome.muted).Width(9).Render(f.labels[i])
		rows = append(rows, softRail(chrome, i == f.focus, chrome.baseBg)+label+inputViewWithCursor(in, i == f.focus))
	}
	if f.err != "" {
		rows = append(rows, "", line(bad, f.err))
	}
	return rows, []string{"tab", "next field", "enter", "review", "esc", "cancel"}, title
}

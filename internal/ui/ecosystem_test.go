package ui

import (
	"context"
	"encoding/json"
	"errors"
	"net"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/allisonhere/tidewire"
	"github.com/allisonhere/tidewire/svc"
	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/x/ansi"

	"github.com/allisonhere/tidemail/internal/config"
	"github.com/allisonhere/tidemail/internal/db"
	"github.com/allisonhere/tidemail/internal/ecosystem"
)

// fakeCal is a TideCal stand-in: it answers calls from handlers, can be
// "down", and records what it was asked.
type fakeCal struct {
	mu       sync.Mutex
	down     string // when set, nothing is available and calls fail
	denied   map[string]string
	handlers map[string]func(params json.RawMessage) (any, error)
	calls    []string
	params   map[string]json.RawMessage
	ch       chan struct{}
}

func newFakeCal() *fakeCal {
	return &fakeCal{handlers: map[string]func(json.RawMessage) (any, error){}, params: map[string]json.RawMessage{}, denied: map[string]string{}, ch: make(chan struct{}, 1)}
}

func (f *fakeCal) Available(methods ...string) (bool, string) {
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.down != "" {
		return false, f.down
	}
	for _, m := range methods {
		if why := f.denied[m]; why != "" {
			return false, why
		}
	}
	return true, ""
}

func (f *fakeCal) Changes() <-chan struct{} { return f.ch }

func (f *fakeCal) Call(ctx context.Context, method string, params, result any) error {
	f.mu.Lock()
	down, h := f.down, f.handlers[method]
	b, _ := json.Marshal(params)
	f.calls = append(f.calls, method)
	f.params[method] = b
	f.mu.Unlock()
	if down != "" {
		return tidewire.Errorf(tidewire.CodeUnavailable, "TideCal is not available")
	}
	if h == nil {
		return tidewire.Errorf(tidewire.CodeUnknownMethod, "no such method")
	}
	v, err := h(b)
	if err != nil {
		return err
	}
	out, _ := json.Marshal(v)
	return json.Unmarshal(out, result)
}

func (f *fakeCal) called(method string) int {
	f.mu.Lock()
	defer f.mu.Unlock()
	n := 0
	for _, c := range f.calls {
		if c == method {
			n++
		}
	}
	return n
}

func (f *fakeCal) lastParams(method string) json.RawMessage {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.params[method]
}

const ecoAccount = "acct1"

var ecoICS = []byte("BEGIN:VCALENDAR\r\nMETHOD:REQUEST\r\nBEGIN:VEVENT\r\nUID:u1\r\nSUMMARY:Standup\r\nEND:VEVENT\r\nEND:VCALENDAR\r\n")

// ecoModel builds a model on a real scratch cache holding one invitation, with
// that message open in the reader.
func ecoModel(t *testing.T, cal ecosystem.CalendarAPI, headers string) (Model, *db.DB, int64) {
	t.Helper()
	database, err := db.OpenPath(filepath.Join(t.TempDir(), "mail.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { database.Close() })
	acct, err := database.AddAccount(ecoAccount, "Personal", "")
	if err != nil {
		t.Fatal(err)
	}
	box, err := database.UpsertMailbox(db.Mailbox{AccountID: acct, Name: "INBOX"})
	if err != nil {
		t.Fatal(err)
	}
	if err := database.UpsertMessage(db.Message{MailboxID: box, UID: 1, MessageID: "<inv1@example.com>", Subject: "Invitation: Standup", From: "Org <org@example.com>",
		To: "me@example.com", BodyText: "Join us.", Date: time.Unix(1_700_000_000, 0), HasAttachment: true, Headers: headers,
		AttachmentData: []db.Attachment{{Filename: "invite.ics", ContentType: "text/calendar; method=REQUEST", Data: ecoICS}}}); err != nil {
		t.Fatal(err)
	}
	cfg := config.DefaultConfig()
	cfg.Accounts = []config.AccountConfig{{ID: ecoAccount, Name: "Personal", User: "me@example.com", From: "me@example.com"}}
	m := NewModel(database, cfg, "dev", false)
	m.width, m.height = 110, 36
	m.accounts = []db.Account{{ID: acct, ConfigID: ecoAccount, Name: "Personal"}}
	m.mailboxes = []db.Mailbox{{ID: box, AccountID: acct, Name: "INBOX"}}
	m.rebuildSidebar()
	for i, row := range m.sidebarRows {
		if row.kind == rowKindMailbox && row.mailboxID == box {
			m.sidebarCursor = i
		}
	}
	msgs, err := database.ListMessages(box)
	if err != nil || len(msgs) != 1 {
		t.Fatalf("messages: %v %v", msgs, err)
	}
	m.messages = msgs
	m.applyFilter()
	m.focused = paneContent
	m.SetEcosystem(EcosystemHooks{Calendar: cal})
	if cal != nil {
		m.eco.wasUp, _ = m.ecoAvail()
	}
	m.setViewportForCurrentRow()
	return m, database, msgs[0].ID
}

// run executes a command and feeds its message back into the model. Commands
// that do not finish quickly (status timers) are skipped.
func ecoRun(t *testing.T, m Model, cmd tea.Cmd) Model {
	t.Helper()
	if cmd == nil {
		return m
	}
	done := make(chan tea.Msg, 1)
	go func() { done <- cmd() }()
	select {
	case msg := <-done:
		switch msg := msg.(type) {
		case nil:
		case tea.BatchMsg:
			for _, c := range msg {
				m = ecoRun(t, m, c)
			}
		default:
			next, c := m.Update(msg)
			m = ecoRun(t, next.(Model), c)
		}
	case <-time.After(300 * time.Millisecond):
	}
	return m
}

// settle processes a no-op update so the reader notices the open message, then
// runs everything that follows from it.
func ecoSettle(t *testing.T, m Model) Model {
	t.Helper()
	next, cmd := m.Update(ecoMarkedMsg{})
	return ecoRun(t, next.(Model), cmd)
}

func ecoPress(t *testing.T, m Model, keys ...string) (Model, tea.Cmd) {
	t.Helper()
	var cmd tea.Cmd
	for _, k := range keys {
		var msg tea.KeyMsg
		switch k {
		case "enter":
			msg = tea.KeyMsg{Type: tea.KeyEnter}
		case "esc":
			msg = tea.KeyMsg{Type: tea.KeyEsc}
		case "down":
			msg = tea.KeyMsg{Type: tea.KeyDown}
		case "tab":
			msg = tea.KeyMsg{Type: tea.KeyTab}
		case " ":
			msg = tea.KeyMsg{Type: tea.KeySpace, Runes: []rune{' '}}
		default:
			msg = tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune(k)}
		}
		var next tea.Model
		next, cmd = m.Update(msg)
		m = next.(Model)
		if cmd != nil && k != keys[len(keys)-1] {
			m = ecoRun(t, m, cmd)
			cmd = nil
		}
	}
	return m, cmd
}

func previewHandler(p svc.InvitePreview) func(json.RawMessage) (any, error) {
	return func(json.RawMessage) (any, error) { return p, nil }
}

const authPass = "Authentication-Results\nmx.example.com; dkim=pass; spf=pass; dmarc=pass\n"

func calWithInvitation() *fakeCal {
	f := newFakeCal()
	start := time.Date(2026, 12, 10, 10, 0, 0, 0, time.UTC)
	f.handlers[svc.MCalInvitePreview] = previewHandler(svc.InvitePreview{ID: "uid-1", Method: "REQUEST", State: "new", Title: "Standup", Start: start, End: start.Add(30 * time.Minute),
		Organizer: "org@example.com", Role: "attendee", Options: []string{"accept", "decline", "tentative"},
		Conflicts: []svc.AgendaItem{{Title: "Planning", Start: start, End: start.Add(time.Hour), Event: "tide://calendar/event/e9"}}})
	f.handlers[svc.MCalInviteRespond] = func(json.RawMessage) (any, error) {
		return svc.InviteRespondResult{Delivery: "draft", Reply: &svc.ReplyDraft{To: "org@example.com", Subject: "Accepted: Standup", Body: "I will attend.", ICS: "BEGIN:VCALENDAR\r\nMETHOD:REPLY\r\nEND:VCALENDAR\r\n"}}, nil
	}
	return f
}

// ---- off or missing ------------------------------------------------------------

func TestEcosystemIsInvisibleWhenTheCalendarIsOff(t *testing.T) {
	m, _, _ := ecoModel(t, nil, authPass)
	m = ecoSettle(t, m)
	for _, it := range m.mainCommandItems() {
		if strings.HasPrefix(it.id, "eco-") {
			t.Fatalf("calendar entry %q present with the calendar off", it.id)
		}
	}
	for _, it := range m.composeCommandItems() {
		if strings.HasPrefix(it.id, "eco-") {
			t.Fatalf("compose entry %q present with the calendar off", it.id)
		}
	}
	if cmd := m.ecoListenCmd(); cmd != nil {
		t.Fatal("nothing to listen to without a calendar")
	}
	for _, k := range []string{"E", "W"} {
		before := m.statusMsg
		m, _ = ecoPress(t, m, k)
		if m.overlay != overlayNone || m.statusMsg != before {
			t.Fatalf("%s did something with the calendar off", k)
		}
	}
	if strings.Contains(ansi.Strip(m.View()), "invitation") && strings.Contains(ansi.Strip(m.View()), "TideCal") {
		t.Fatal("the reader mentions TideCal with the calendar off")
	}
}

func TestEntriesAreDisabledWithTheReasonWhenTideCalIsNotRunning(t *testing.T) {
	cal := newFakeCal()
	cal.down = "TideCal is not running"
	m, _, _ := ecoModel(t, cal, authPass)
	m = ecoSettle(t, m)
	var found int
	for _, it := range m.mainCommandItems() {
		if strings.HasPrefix(it.id, "eco-") {
			found++
			if it.enabled || !strings.Contains(it.label, "TideCal is not running") {
				t.Fatalf("%+v must be disabled with the reason", it)
			}
		}
	}
	if found != 5 {
		t.Fatalf("%d calendar entries, want 5 (today, respond, review, create, linked)", found)
	}
	slots := m.ecoCommandItems(false, true)
	if len(slots) != 1 || slots[0].enabled || slots[0].id != "eco-slots" {
		t.Fatalf("compose entry: %+v", slots)
	}
	// The key says why instead of opening anything, and nothing was called.
	m, _ = ecoPress(t, m, "E")
	if m.overlay != overlayNone || !strings.Contains(m.statusMsg, "TideCal is not running") {
		t.Fatalf("overlay %v status %q", m.overlay, m.statusMsg)
	}
	// No card, no error line in the reader, no calls.
	if strings.Contains(ansi.Strip(m.View()), "invitation") && strings.Contains(ansi.Strip(m.View()), "press W") {
		t.Fatal("a card appeared without TideCal")
	}
	if len(cal.calls) != 0 {
		t.Fatalf("calls made while TideCal is down: %v", cal.calls)
	}
}

func TestLosingTideCalSaysSoOnceAndANeverSeenOneSaysNothing(t *testing.T) {
	cal := newFakeCal()
	m, _, _ := ecoModel(t, cal, authPass)
	// It was up; now it goes away.
	cal.down = "TideCal is not running"
	next, _ := m.Update(ecoCalChangedMsg{})
	m = next.(Model)
	if !strings.Contains(m.statusMsg, "TideCal went away") {
		t.Fatalf("status %q", m.statusMsg)
	}
	m.setStatus("", false)
	next, _ = m.Update(ecoCalChangedMsg{}) // another failed retry
	m = next.(Model)
	if m.statusMsg != "" {
		t.Fatalf("a second note: %q", m.statusMsg)
	}
	// Never up: no note at all.
	never := newFakeCal()
	never.down = "TideCal is not running"
	n, _, _ := ecoModel(t, never, authPass)
	next, _ = n.Update(ecoCalChangedMsg{})
	n = next.(Model)
	if n.statusMsg != "" {
		t.Fatalf("a TideCal that never ran caused a note: %q", n.statusMsg)
	}
}

// ---- invitation card -----------------------------------------------------------------

func TestInvitationCardAppearsAndAnsweringNeedsConfirmationThenOpensADraft(t *testing.T) {
	cal := calWithInvitation()
	m, database, _ := ecoModel(t, cal, authPass)
	m = ecoSettle(t, m)
	if m.eco.card.Phase != ecosystem.PhaseReady {
		t.Fatalf("card phase %v err %q", m.eco.card.Phase, m.eco.card.Err)
	}
	reader := ansi.Strip(m.View())
	for _, want := range []string{"Standup", "org@example.com", "1 conflict", "press W"} {
		if !strings.Contains(reader, want) {
			t.Fatalf("the reader card lacks %q:\n%s", want, reader)
		}
	}
	var pv svc.InvitePreviewParams
	_ = json.Unmarshal(cal.lastParams(svc.MCalInvitePreview), &pv)
	if pv.Sender != "org@example.com" || !strings.Contains(pv.ICS, "BEGIN:VCALENDAR") {
		t.Fatalf("preview params %+v: the authenticated From and the part must be sent", pv)
	}

	m, _ = ecoPress(t, m, "W")
	if m.overlay != overlayEcosystem || m.eco.view.kind != ecoInvitation {
		t.Fatalf("W: overlay %v", m.overlay)
	}
	view := ansi.Strip(m.View())
	for _, want := range []string{"Standup", "Conflict:", "Planning", "accept", "decline", "tentative"} {
		if !strings.Contains(view, want) {
			t.Fatalf("invitation overlay lacks %q:\n%s", want, view)
		}
	}
	// Choosing asks first and sends nothing.
	m, _ = ecoPress(t, m, "a")
	if m.eco.card.Phase != ecosystem.PhaseConfirming || !strings.Contains(ansi.Strip(m.View()), "Accept this invitation?") {
		t.Fatalf("phase %v", m.eco.card.Phase)
	}
	if cal.called(svc.MCalInviteRespond) != 0 {
		t.Fatal("respond was called before the user confirmed")
	}
	m, _ = ecoPress(t, m, "n")
	if m.eco.card.Phase != ecosystem.PhaseReady || cal.called(svc.MCalInviteRespond) != 0 {
		t.Fatal("n must cancel the answer")
	}
	m, cmd := ecoPress(t, m, "a", "y")
	if cmd == nil || m.eco.card.Phase != ecosystem.PhaseResponding {
		t.Fatalf("y did not start the answer: %v", m.eco.card.Phase)
	}
	m = ecoRun(t, m, cmd)
	var rp svc.InviteRespondParams
	_ = json.Unmarshal(cal.lastParams(svc.MCalInviteRespond), &rp)
	if !rp.Confirm || rp.Response != "accept" || rp.ID != "uid-1" || rp.Sender != "org@example.com" || rp.Identity != "me@example.com" || !strings.Contains(rp.ICS, "BEGIN:VCALENDAR") {
		t.Fatalf("respond params %+v", rp)
	}
	// The reply is an unsent compose window, addressed and threaded.
	if m.overlay != overlayCompose {
		t.Fatalf("overlay %v: the reply draft must open for review", m.overlay)
	}
	c := m.compose
	if c.toInput.Value() != "org@example.com" || c.subjectInput.Value() != "Accepted: Standup" || !strings.Contains(c.bodyInput.Value(), "I will attend.") {
		t.Fatalf("compose: %q %q %q", c.toInput.Value(), c.subjectInput.Value(), c.bodyInput.Value())
	}
	if len(c.attachments) != 1 || !strings.Contains(string(c.attachments[0].Data), "METHOD:REPLY") || c.inReplyTo != "<inv1@example.com>" {
		t.Fatalf("attachments %d inReplyTo %q", len(c.attachments), c.inReplyTo)
	}
	if items, _ := database.ListOutbox(); len(items) != 0 {
		t.Fatal("answering an invitation must never queue a send")
	}
	// The answer is remembered, so the card says so next time.
	ref, _ := ecosystem.MessageRef(ecoAccount, "<inv1@example.com>")
	ecoWaitUntil(t, func() bool { _, _, ok := ecosystem.Answered(database, ref, "1"); return ok })
}

func ecoWaitUntil(t *testing.T, cond func() bool) {
	t.Helper()
	deadline := time.Now().Add(2 * time.Second)
	for !cond() {
		if time.Now().After(deadline) {
			t.Fatal("condition not met")
		}
		time.Sleep(5 * time.Millisecond)
	}
}

func TestADuplicateAnswerOpensNoSecondDraft(t *testing.T) {
	cal := calWithInvitation()
	cal.handlers[svc.MCalInviteRespond] = func(json.RawMessage) (any, error) {
		return svc.InviteRespondResult{Duplicate: true, Delivery: "draft", Reply: &svc.ReplyDraft{To: "org@example.com", Subject: "x"}}, nil
	}
	m, _, _ := ecoModel(t, cal, authPass)
	m = ecoSettle(t, m)
	m, _ = ecoPress(t, m, "W")
	m, cmd := ecoPress(t, m, "d", "y")
	m = ecoRun(t, m, cmd)
	if m.overlay == overlayCompose {
		t.Fatal("a duplicate answer must not open another draft")
	}
	if m.eco.card.Phase != ecosystem.PhaseDone || !m.eco.card.AlreadyAnswered() || !strings.Contains(m.statusMsg, "already answered") {
		t.Fatalf("phase %v status %q", m.eco.card.Phase, m.statusMsg)
	}
	if !strings.Contains(ansi.Strip(m.View()), "Already answered the same way") {
		t.Fatalf("the overlay should say so:\n%s", ansi.Strip(m.View()))
	}
}

func TestAnUnauthenticatedSenderIsNotClaimed(t *testing.T) {
	cal := calWithInvitation()
	m, _, _ := ecoModel(t, cal, "Received\nfrom nowhere\n")
	m = ecoSettle(t, m)
	var pv svc.InvitePreviewParams
	_ = json.Unmarshal(cal.lastParams(svc.MCalInvitePreview), &pv)
	if pv.Sender != "" {
		t.Fatalf("sender %q was claimed without authentication", pv.Sender)
	}
	m, _ = ecoPress(t, m, "W")
	if !strings.Contains(ansi.Strip(m.View()), "sender could not be verified") {
		t.Fatalf("the user should be told:\n%s", ansi.Strip(m.View()))
	}
}

func TestHostileInvitationTextIsDrawnAsText(t *testing.T) {
	cal := newFakeCal()
	hostile := "\x1b]52;c;ZXZpbA==\x07\x1b[2J\u202EevilTitle\x00"
	cal.handlers[svc.MCalInvitePreview] = previewHandler(svc.InvitePreview{ID: "x", State: "new", Title: hostile, Organizer: "a@b.c" + hostile, Options: []string{"accept"},
		Warnings: []string{hostile}, Conflicts: []svc.AgendaItem{{Title: hostile, Start: time.Now(), End: time.Now().Add(time.Hour)}}})
	m, _, _ := ecoModel(t, cal, authPass)
	m = ecoSettle(t, m)
	for _, view := range []string{m.View()} {
		if strings.Contains(view, "\x1b]52") || strings.Contains(view, "\x07") || strings.Contains(view, "\u202e") || strings.Contains(view, "\x00") {
			t.Fatalf("hostile bytes reached the screen: %q", view)
		}
	}
	m, _ = ecoPress(t, m, "W")
	view := m.View()
	if strings.Contains(view, "\x1b]52") || strings.Contains(view, "\x07") || strings.Contains(view, "\u202e") || strings.Contains(view, "\x00") || strings.Contains(view, "\x1b[2J") {
		t.Fatalf("hostile bytes reached the overlay: %q", view)
	}
	if !strings.Contains(ansi.Strip(view), "evilTitle") {
		t.Fatalf("the text itself should still be shown:\n%s", ansi.Strip(view))
	}
}

func TestInvitationFailuresAreQuietAndRetryable(t *testing.T) {
	cal := calWithInvitation()
	fail := true
	cal.handlers[svc.MCalInviteRespond] = func(json.RawMessage) (any, error) {
		if fail {
			return nil, tidewire.Errorf(tidewire.CodeForbidden, "no")
		}
		return svc.InviteRespondResult{Duplicate: true}, nil
	}
	m, _, _ := ecoModel(t, cal, authPass)
	m = ecoSettle(t, m)
	m, _ = ecoPress(t, m, "W")
	m, cmd := ecoPress(t, m, "t", "y")
	m = ecoRun(t, m, cmd)
	if m.eco.card.Phase != ecosystem.PhaseFailed || !strings.Contains(ansi.Strip(m.View()), "has not allowed this") {
		t.Fatalf("phase %v", m.eco.card.Phase)
	}
	fail = false
	m, _ = ecoPress(t, m, "r")
	if m.eco.card.Phase != ecosystem.PhaseReady {
		t.Fatalf("retry: %v", m.eco.card.Phase)
	}
}

func TestInvitationNotInTheCacheIsFetchedOnlyWhenAsked(t *testing.T) {
	cal := calWithInvitation()
	m, database, id := ecoModel(t, cal, authPass)
	// Pretend the part's contents were never downloaded.
	if _, err := database.Exec(`UPDATE attachments SET data = X'', size = 5000 WHERE message_id = ?`, id); err != nil {
		t.Fatal(err)
	}
	m.eco.cardMsg = -1
	m = ecoSettle(t, m)
	if m.eco.card.Phase != ecosystem.PhaseIdle || m.eco.card.Message == "" {
		t.Fatalf("phase %v", m.eco.card.Phase)
	}
	if cal.called(svc.MCalInvitePreview) != 0 {
		t.Fatal("TideCal was called before the invitation was downloaded")
	}
	if !strings.Contains(ansi.Strip(m.View()), "press W to review") {
		t.Fatalf("reader:\n%s", ansi.Strip(m.View()))
	}
	m, _ = ecoPress(t, m, "W")
	if !strings.Contains(ansi.Strip(m.View()), "Press enter to fetch it") {
		t.Fatalf("overlay:\n%s", ansi.Strip(m.View()))
	}
}

// ---- palette and views ----------------------------------------------------------------

func TestTodayPanelListsTheAgendaAndEnterNeedsAConfiguredCommand(t *testing.T) {
	cal := newFakeCal()
	now := time.Now()
	cal.handlers[svc.MCalAgenda] = func(raw json.RawMessage) (any, error) {
		var p svc.AgendaParams
		_ = json.Unmarshal(raw, &p)
		if p.Limit == 3 { // upcoming
			return svc.AgendaResult{Items: []svc.AgendaItem{{Title: "Dentist", Start: now.Add(30 * time.Hour), End: now.Add(31 * time.Hour), Event: "tide://calendar/event/e2"}}}, nil
		}
		return svc.AgendaResult{Items: []svc.AgendaItem{
			{Title: "Later \x1b[31mred\x1b[0m", Start: now.Add(2 * time.Hour), End: now.Add(3 * time.Hour), Event: "tide://calendar/event/e1", Conflicts: 1},
			{Title: "Earlier", Start: now.Add(time.Hour), End: now.Add(90 * time.Minute), Event: "tide://calendar/event/e0"},
			{Title: "Bad ref", Start: now, End: now.Add(time.Hour), Event: "javascript:alert(1)"},
		}}, nil
	}
	cal.handlers[svc.MCalAvailability] = func(json.RawMessage) (any, error) {
		return svc.AvailabilityResult{Zone: "UTC", Busy: []svc.Span{{Start: now, End: now.Add(time.Hour)}}, Slots: []svc.Slot{{Span: svc.Span{Start: now.Add(4 * time.Hour), End: now.Add(5 * time.Hour)}}}}, nil
	}
	m, _, _ := ecoModel(t, cal, authPass)
	m = ecoSettle(t, m)

	next, cmd := m.executeEcosystemCommand("eco-today")
	m = ecoRun(t, next.(Model), cmd)
	if m.overlay != overlayEcosystem || m.eco.view.kind != ecoPanel || m.eco.view.loading {
		t.Fatalf("overlay %v loading %v err %q", m.overlay, m.eco.view.loading, m.eco.view.err)
	}
	view := ansi.Strip(m.View())
	for _, want := range []string{"Today", "Next up", "Dentist", "Earlier", "Later [31mred[0m", "(conflict)", "Availability today", "Busy:", "Free:"} {
		if !strings.Contains(view, want) {
			t.Fatalf("panel lacks %q:\n%s", want, view)
		}
	}
	if strings.Contains(m.View(), "\x1b[31mred") {
		t.Fatal("event title escape sequence reached the screen")
	}
	// Today is sorted; the row with a hostile reference is not selectable.
	var selectable []string
	for _, l := range m.eco.view.lines {
		if l.ref != "" {
			selectable = append(selectable, l.text)
		}
	}
	if len(selectable) != 3 || !strings.Contains(selectable[0], "Earlier") || strings.Contains(strings.Join(selectable, "|"), "Bad ref") {
		t.Fatalf("selectable rows: %v", selectable)
	}
	// Keyboard navigation.
	first := m.eco.view.cursor
	m, _ = ecoPress(t, m, "j")
	if m.eco.view.cursor == first {
		t.Fatal("j did not move the selection")
	}
	m, _ = ecoPress(t, m, "k")
	if m.eco.view.cursor != first {
		t.Fatal("k did not move back")
	}
	// Enter without calendar_command only says what the reference is.
	m, cmd = ecoPress(t, m, "enter")
	if cmd != nil && m.overlay != overlayEcosystem || !strings.Contains(m.statusMsg, "calendar_command") {
		t.Fatalf("status %q", m.statusMsg)
	}
	m, _ = ecoPress(t, m, "esc")
	if m.overlay != overlayNone {
		t.Fatal("esc must close the panel")
	}
}

func TestPanelToggleKeyOpensAndClosesIt(t *testing.T) {
	cal := newFakeCal()
	cal.handlers[svc.MCalAgenda] = func(json.RawMessage) (any, error) { return svc.AgendaResult{}, nil }
	cal.denied[svc.MCalAvailability] = "TideCal has not granted TideMail the calendar.availability scope"
	m, _, _ := ecoModel(t, cal, authPass)
	m, cmd := ecoPress(t, m, "E")
	m = ecoRun(t, m, cmd)
	if m.overlay != overlayEcosystem || !strings.Contains(ansi.Strip(m.View()), "availability is not shared by TideCal") {
		t.Fatalf("overlay %v:\n%s", m.overlay, ansi.Strip(m.View()))
	}
	m, _ = ecoPress(t, m, "E")
	if m.overlay != overlayNone {
		t.Fatal("E again must close the panel")
	}
}

func TestSlotsAreInsertedIntoTheComposeBodyAfterThePick(t *testing.T) {
	cal := newFakeCal()
	start := time.Date(2026, 12, 10, 10, 0, 0, 0, time.UTC)
	cal.handlers[svc.MCalSlotsPropose] = func(json.RawMessage) (any, error) {
		return svc.ProposeResult{Zone: "UTC", Slots: []svc.Slot{
			{Span: svc.Span{Start: start, End: start.Add(30 * time.Minute)}},
			{Span: svc.Span{Start: start.Add(24 * time.Hour), End: start.Add(24*time.Hour + 30*time.Minute)}},
			{Span: svc.Span{Start: start.Add(48 * time.Hour), End: start.Add(48*time.Hour + 30*time.Minute)}},
		}}, nil
	}
	m, _, _ := ecoModel(t, cal, authPass)
	m.compose = NewCompose(m.cfg.Accounts[0], m.cfg.Accounts, nil)
	m.overlay = overlayCompose
	m.compose.bodyInput.SetValue("Hi,\n\nBye\n")
	items := m.composeCommandItems()
	var slotItem *commandItem
	for i := range items {
		if items[i].id == "eco-slots" {
			slotItem = &items[i]
		}
	}
	if slotItem == nil || !slotItem.enabled {
		t.Fatalf("compose entry missing or disabled: %+v", items)
	}
	next, cmd := m.executeCommand("eco-slots")
	m = ecoRun(t, next.(Model), cmd)
	if m.overlay != overlayEcosystem || len(m.eco.view.slots) != 3 {
		t.Fatalf("overlay %v slots %d err %q", m.overlay, len(m.eco.view.slots), m.eco.view.err)
	}
	if strings.Contains(m.compose.bodyInput.Value(), "work for me") {
		t.Fatal("nothing may be inserted before the user picks")
	}
	m, _ = ecoPress(t, m, "down", " ", "down", " ", "enter")
	if m.overlay != overlayCompose {
		t.Fatalf("overlay %v: must return to compose", m.overlay)
	}
	body := m.compose.bodyInput.Value()
	if !strings.Contains(body, "Here are some times that work for me:") || !strings.Contains(body, "Fri Dec 11, 10:00–10:30 UTC") || !strings.Contains(body, "Sat Dec 12, 10:00–10:30 UTC") || strings.Contains(body, "Thu Dec 10") {
		t.Fatalf("body = %q", body)
	}
	if !m.compose.dirty {
		t.Fatal("inserting must mark the draft changed so it autosaves")
	}
	// Cancelling inserts nothing and also returns to compose.
	m2, _, _ := ecoModel(t, cal, authPass)
	m2.compose = NewCompose(m2.cfg.Accounts[0], m2.cfg.Accounts, nil)
	m2.overlay = overlayCompose
	next, cmd = m2.executeCommand("eco-slots")
	m2 = ecoRun(t, next.(Model), cmd)
	m2, _ = ecoPress(t, m2, "esc")
	if m2.overlay != overlayCompose || strings.Contains(m2.compose.bodyInput.Value(), "work for me") {
		t.Fatal("esc must cancel without inserting")
	}
}

func TestCreateEventNeedsAFormAndAConfirmationAndIsIdempotent(t *testing.T) {
	cal := newFakeCal()
	seen := map[string]bool{}
	cal.handlers[svc.MCalEventCreate] = func(raw json.RawMessage) (any, error) {
		var p svc.CreateParams
		_ = json.Unmarshal(raw, &p)
		created := !seen[p.IdempotencyKey]
		seen[p.IdempotencyKey] = true
		return svc.CreateResult{Event: "tide://calendar/event/new1", Created: created}, nil
	}
	m, _, _ := ecoModel(t, cal, authPass)
	m = ecoSettle(t, m)
	next, _ := m.executeEcosystemCommand("eco-create")
	m = next.(Model)
	if m.overlay != overlayEcosystem || m.eco.view.kind != ecoCreate {
		t.Fatalf("overlay %v status %q", m.overlay, m.statusMsg)
	}
	if got := m.eco.view.form.fields[0].Value(); got != "Invitation: Standup" {
		t.Fatalf("the title should come from the subject: %q", got)
	}
	// An invalid date is explained and nothing is called.
	m.eco.view.form.fields[1].SetValue("tomorrow")
	m, _ = ecoPress(t, m, "enter")
	if m.eco.view.form.confirm || m.eco.view.form.err == "" || cal.called(svc.MCalEventCreate) != 0 {
		t.Fatalf("invalid date: confirm=%v err=%q", m.eco.view.form.confirm, m.eco.view.form.err)
	}
	m.eco.view.form.fields[1].SetValue("2026-12-10")
	m.eco.view.form.fields[2].SetValue("14:30")
	m, _ = ecoPress(t, m, "enter")
	if !m.eco.view.form.confirm || cal.called(svc.MCalEventCreate) != 0 {
		t.Fatal("the form must ask for confirmation before creating anything")
	}
	if view := ansi.Strip(m.View()); !strings.Contains(view, "Create this event in TideCal?") || !strings.Contains(view, "2026-12-10T14:30:00") || !strings.Contains(view, "No invitations are sent") {
		t.Fatalf("confirmation:\n%s", view)
	}
	m, _ = ecoPress(t, m, "n")
	if m.eco.view.form.confirm {
		t.Fatal("n goes back to the form")
	}
	m, _ = ecoPress(t, m, "enter")
	m, cmd := ecoPress(t, m, "y")
	m = ecoRun(t, m, cmd)
	if cal.called(svc.MCalEventCreate) != 1 || m.overlay != overlayNone || !strings.Contains(m.statusMsg, "event created") {
		t.Fatalf("calls %d overlay %v status %q", cal.called(svc.MCalEventCreate), m.overlay, m.statusMsg)
	}
	var p svc.CreateParams
	_ = json.Unmarshal(cal.lastParams(svc.MCalEventCreate), &p)
	wantRef, _ := ecosystem.MessageRef(ecoAccount, "<inv1@example.com>")
	if len(p.Links) != 1 || p.Links[0] != wantRef || p.IdempotencyKey == "" || p.Draft.Title != "Invitation: Standup" || p.Draft.Start != "2026-12-10T14:30:00" {
		t.Fatalf("create params %+v", p)
	}
	// Doing it again names the same event.
	next, _ = m.executeEcosystemCommand("eco-create")
	m = next.(Model)
	m.eco.view.form.fields[1].SetValue("2026-12-10")
	m.eco.view.form.fields[2].SetValue("14:30")
	m, _ = ecoPress(t, m, "enter")
	m, cmd = ecoPress(t, m, "y")
	m = ecoRun(t, m, cmd)
	var p2 svc.CreateParams
	_ = json.Unmarshal(cal.lastParams(svc.MCalEventCreate), &p2)
	if p2.IdempotencyKey != p.IdempotencyKey || !strings.Contains(m.statusMsg, "already exists") {
		t.Fatalf("second key %q status %q", p2.IdempotencyKey, m.statusMsg)
	}
}

func TestReviewInvitationsListsUnansweredOnesAndJumpsToTheMessage(t *testing.T) {
	cal := calWithInvitation()
	m, database, id := ecoModel(t, cal, authPass)
	next, cmd := m.executeEcosystemCommand("eco-review")
	m = ecoRun(t, next.(Model), cmd)
	if m.overlay != overlayEcosystem || len(m.eco.view.lines) != 1 || m.eco.view.lines[0].msgID != id {
		t.Fatalf("lines %+v err %q", m.eco.view.lines, m.eco.view.err)
	}
	if !strings.Contains(ansi.Strip(m.View()), "Invitation: Standup") {
		t.Fatalf("review:\n%s", ansi.Strip(m.View()))
	}
	ref, _ := ecosystem.MessageRef(ecoAccount, "<inv1@example.com>")
	if err := ecosystem.MarkAnswered(database, ref, "1", "accept", time.Now()); err != nil {
		t.Fatal(err)
	}
	m, _ = ecoPress(t, m, "esc")
	next, cmd = m.executeEcosystemCommand("eco-review")
	m = ecoRun(t, next.(Model), cmd)
	if len(m.eco.view.lines) != 1 || m.eco.view.lines[0].msgID != 0 || !strings.Contains(m.eco.view.lines[0].text, "No unanswered") {
		t.Fatalf("an answered invitation must drop out: %+v", m.eco.view.lines)
	}
}

func TestLinkedEventsListAndOpenOnlyThroughAConfiguredCommand(t *testing.T) {
	cal := newFakeCal()
	cal.handlers[svc.MCalEventsLinked] = func(raw json.RawMessage) (any, error) {
		var p svc.LinkedParams
		_ = json.Unmarshal(raw, &p)
		if !strings.HasPrefix(p.Target, "tide://mail/message/acct1~") || strings.Contains(p.Target, "cache:") {
			return nil, tidewire.Errorf(tidewire.CodeInvalid, "bad target")
		}
		return svc.AgendaResult{Items: []svc.AgendaItem{{Title: "Standup", Start: time.Now(), End: time.Now().Add(time.Hour), Event: "tide://calendar/event/e1?r=20261210T100000Z"}}}, nil
	}
	m, _, _ := ecoModel(t, cal, authPass)
	next, cmd := m.executeEcosystemCommand("eco-linked")
	m = ecoRun(t, next.(Model), cmd)
	if m.overlay != overlayEcosystem || len(m.eco.view.lines) != 1 || m.eco.view.lines[0].ref == "" {
		t.Fatalf("lines %+v err %q", m.eco.view.lines, m.eco.view.err)
	}
	m, _ = ecoPress(t, m, "enter")
	if !strings.Contains(m.statusMsg, "calendar_command") {
		t.Fatalf("status %q", m.statusMsg)
	}
	// With a command that cannot be found, nothing runs.
	m.eco.hooks.CalendarCommand = "/nonexistent/tidecal"
	m, _ = ecoPress(t, m, "enter")
	if !strings.Contains(m.statusMsg, "calendar_command is not an executable") {
		t.Fatalf("status %q", m.statusMsg)
	}
}

func TestCalendarLinksAreOnlyMadeFromValidReferences(t *testing.T) {
	for in, want := range map[string]string{
		"tide://calendar/event/e1":                    "tidecal://event/e1",
		"tide://calendar/event/e1?r=20261210T100000Z": "tidecal://event/e1?r=20261210T100000Z",
		"tide://calendar/occurrence/o1":               "tidecal://event/o1",
		"tidecal://event/e1":                          "tidecal://event/e1", // the legacy form ParseRef normalizes
		"tide://calendar/calendar/work":               "tidecal://calendar/work",
	} {
		if got, ok := ecoCalendarLink(in); !ok || got != want {
			t.Errorf("ecoCalendarLink(%q) = %q, %v; want %q", in, got, ok, want)
		}
	}
	for _, bad := range []string{"", "javascript:alert(1)", "tide://mail/message/a~b", "tide://calendar/event/e1;rm -rf", "tide://calendar/event/e 1",
		"tide://calendar/event/e1?r=; evil", "tide://calendar/date/2026-12-10", "-tui", "tide://calendar/event/%00"} {
		if got, ok := ecoCalendarLink(bad); ok {
			t.Errorf("ecoCalendarLink(%q) = %q, want rejected", bad, got)
		}
	}
}

// ---- opening and events -------------------------------------------------------------------

func TestOpenRequestsFromOtherApplicationsAreValidated(t *testing.T) {
	m, database, _ := ecoModel(t, newFakeCal(), authPass)
	for _, bad := range []string{"", "cache:1", "tide://calendar/event/e1", "tide://mail/message/%zz", "tide://mail/draft/abc", "file:///etc/passwd", "tide://mail/message/acct1~x\ny"} {
		next, cmd := m.Update(EcosystemOpenMsg{Ref: bad})
		n := next.(Model)
		if n.overlay != overlayNone || cmd != nil && n.statusMsg != "" {
			t.Errorf("%q: overlay %v status %q", bad, n.overlay, n.statusMsg)
		}
	}
	// A draft opens in compose.
	acfg := m.cfg.Accounts[0]
	id, err := database.SaveDraft(db.Draft{AccountConfigID: acfg.ID, AccountName: acfg.Name, AccountUser: acfg.User, To: "x@example.com", Subject: "Prepared", BodyText: "hello"})
	if err != nil {
		t.Fatal(err)
	}
	next, _ := m.Update(EcosystemOpenMsg{Ref: ecosystem.DraftRef(id)})
	n := next.(Model)
	if n.overlay != overlayCompose || n.compose.subjectInput.Value() != "Prepared" {
		t.Fatalf("overlay %v subject %q", n.overlay, n.compose.subjectInput.Value())
	}
	// It does not disturb a message being written.
	n.overlay = overlayCompose
	n.compose.subjectInput.SetValue("mine")
	next, _ = n.Update(EcosystemOpenMsg{Ref: ecosystem.DraftRef(id)})
	n2 := next.(Model)
	if n2.compose.subjectInput.Value() != "mine" || !strings.Contains(n2.statusMsg, "close this dialog") {
		t.Fatalf("subject %q status %q", n2.compose.subjectInput.Value(), n2.statusMsg)
	}
	// A message that is not cached says so.
	next, _ = m.Update(EcosystemOpenMsg{Ref: "tide://mail/message/acct1~missing@example.com"})
	if n3 := next.(Model); !strings.Contains(n3.statusMsg, "not in this TideMail's cache") {
		t.Fatalf("status %q", n3.statusMsg)
	}
}

func TestMailEventsCarryOnlyReferences(t *testing.T) {
	m, database, id := ecoModel(t, newFakeCal(), authPass)
	s, err := ecosystem.NewService(ecosystem.Options{DB: database, Auth: tidewire.StaticGrants{"watcher": {tidewire.ScopeMailMeta}}})
	if err != nil {
		t.Fatal(err)
	}
	m.SetEcosystem(EcosystemHooks{Calendar: newFakeCal(), Service: s})
	a, b := net.Pipe()
	ctx, cancel := context.WithCancel(context.Background())
	t.Cleanup(cancel)
	go s.Server().ServeConn(ctx, a, tidewire.Cred{UID: -1})
	c, err := tidewire.NewClient(ctx, b, tidewire.ClientOptions{App: "watcher"})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { c.Close() })
	sub, err := c.Subscribe(ctx, []string{"mail.*"}, 0)
	if err != nil {
		t.Fatal(err)
	}
	msg := m.messages[0]

	m.ecoPublishArrivals(MailboxSyncedMsg{NewMessages: []db.Message{msg}, NewCount: 1})
	m.ecoPublishArrivals(MailboxSyncedMsg{NewMessages: []db.Message{msg}, Cold: true}) // history, not arrivals
	m.ecoPublishRead(msg, true)
	m.ecoPublishRead(msg, false) // marking unread is not announced
	m.ecoPublishDeleted([]MessageRef{{ID: id, MailboxID: msg.MailboxID}})

	want, _ := ecosystem.MessageRef(ecoAccount, "<inv1@example.com>")
	var got []tidewire.Event
	for len(got) < 4 {
		select {
		case ev := <-sub.C:
			got = append(got, ev)
		case <-time.After(2 * time.Second):
			t.Fatalf("got %d events: %+v", len(got), got)
		}
	}
	types := []string{got[0].Type, got[1].Type, got[2].Type, got[3].Type}
	if strings.Join(types, ",") != "mail.message.received,mail.invitation.detected,mail.message.read,mail.message.deleted" {
		t.Fatalf("events %v", types)
	}
	for _, ev := range got {
		if ev.Subject != want || strings.Contains(string(ev.Data), "Standup") || strings.Contains(string(ev.Data), "Join us") {
			t.Fatalf("event %+v is not ID-only", ev)
		}
	}
	select {
	case ev := <-sub.C:
		t.Fatalf("unexpected extra event %+v", ev)
	case <-time.After(150 * time.Millisecond):
	}
	// Without a service nothing is published and nothing breaks.
	m.SetEcosystem(EcosystemHooks{Calendar: newFakeCal()})
	m.ecoPublishArrivals(MailboxSyncedMsg{NewMessages: []db.Message{msg}})
	m.ecoPublishDeleted([]MessageRef{{ID: id}})
}

func TestEcosystemRequestsAfterConnectionLossFailQuietly(t *testing.T) {
	cal := newFakeCal()
	cal.handlers[svc.MCalAgenda] = func(json.RawMessage) (any, error) { return nil, errors.New("boom \x1b[31m") }
	m, _, _ := ecoModel(t, cal, authPass)
	next, cmd := m.executeEcosystemCommand("eco-today")
	m = ecoRun(t, next.(Model), cmd)
	view := m.View()
	if m.eco.view.err == "" || strings.Contains(view, "boom") || strings.Contains(view, "\x1b[31m boom") {
		t.Fatalf("err %q: internal errors must not leak through", m.eco.view.err)
	}
}

func TestHostileSubjectsInTheReviewListAreDrawnAsText(t *testing.T) {
	cal := calWithInvitation()
	m, database, id := ecoModel(t, cal, authPass)
	hostile := "\x1b]52;c;ZXZpbA==\x07\x1b[2J\u202Esubject"
	if _, err := database.Exec(`UPDATE messages SET subject = ?, from_addr = ? WHERE id = ?`, hostile, "evil\x1b[31m <a@b.c>", id); err != nil {
		t.Fatal(err)
	}
	next, cmd := m.executeEcosystemCommand("eco-review")
	m = ecoRun(t, next.(Model), cmd)
	view := m.View()
	if strings.Contains(view, "\x1b]52") || strings.Contains(view, "\x07") || strings.Contains(view, "\u202e") || strings.Contains(view, "\x1b[2J") {
		t.Fatalf("hostile bytes reached the review list: %q", view)
	}
	if !strings.Contains(ansi.Strip(view), "subject") {
		t.Fatalf("the visible text should remain:\n%s", ansi.Strip(view))
	}
}

package ui

import (
	"context"
	"encoding/json"
	"net"
	"strings"
	"testing"
	"time"

	"github.com/allisonhere/tidemail/internal/config"
	"github.com/allisonhere/tidemail/internal/db"
	"github.com/allisonhere/tidemail/internal/filter"
	imapClient "github.com/allisonhere/tidemail/internal/imap"
	"github.com/allisonhere/tidemail/internal/mailtag"
	tea "github.com/charmbracelet/bubbletea"
	"github.com/emersion/go-imap/v2"
	"github.com/emersion/go-imap/v2/imapserver"
	"github.com/emersion/go-imap/v2/imapserver/imapmemserver"
)

func addTagIndex(t *testing.T) int {
	t.Helper()
	for i, a := range filter.Actions() {
		if a.Type == filter.ActionTag {
			return i
		}
	}
	t.Fatal("no add tag action")
	return 0
}

// tagFormModel is the form with a substack condition and the cursor in the Tag row.
func tagFormModel(t *testing.T) (Model, *db.DB, int64) {
	t.Helper()
	m, database, inbox := newFormTestModel(t)
	m = toFormCell(m, 2, 2)
	m = typeRunes(t, m, "substack.com")
	m.filterManager.form.action = addTagIndex(t)
	m = toFormCell(m, 5, 0)
	if got := m.filterManager.form.current().kind; got != rowTag {
		t.Fatalf("row 5 is %v, want the tag row", got)
	}
	return m, database, inbox
}

func saveForm(t *testing.T, m Model) Model {
	t.Helper()
	m, _ = sendFormKey(t, m, tea.KeyMsg{Type: tea.KeyCtrlS})
	if m.filterManager.mode != fmReview {
		t.Fatalf("not in review: %q", m.filterManager.status)
	}
	m, _ = sendFormKey(t, m, tea.KeyMsg{Type: tea.KeyEnter})
	if m.filterManager.status != "saved" {
		t.Fatalf("status = %q", m.filterManager.status)
	}
	return m
}

func savedRule(t *testing.T, database *db.DB) filter.Rule {
	t.Helper()
	records, err := database.ListRules()
	if err != nil || len(records) != 1 {
		t.Fatalf("rules = %v, %v", records, err)
	}
	var rule filter.Rule
	if err := json.Unmarshal([]byte(records[0].JSON), &rule); err != nil {
		t.Fatal(err)
	}
	return rule
}

func TestFormCreatesANewTagAndAppliesIt(t *testing.T) {
	m, database, inbox := tagFormModel(t)
	m = typeRunes(t, m, "Home Lab")
	list := m.filterManager.form.picker
	if !list.visible() || !list.matches[0].create {
		t.Fatalf("no create row: %+v", list.matches)
	}
	m, _ = sendFormKey(t, m, tea.KeyMsg{Type: tea.KeyEnter})
	if m.filterManager.form.tag.Value() != "Home Lab" || m.filterManager.form.picker.visible() {
		t.Fatal("accepting the create row should fill the cell and close the list")
	}
	if defs, _ := database.ListMailTags(); len(defs) != 1 {
		t.Fatalf("a tag was created before its rule was saved: %v", defs)
	}
	m = saveForm(t, m)
	if rule := savedRule(t, database); rule.Action != (filter.Action{Type: filter.ActionTag, Target: "Home Lab", Key: "Home_Lab"}) {
		t.Fatalf("action = %+v", rule.Action)
	}
	if !hasTagChoice(m.tagChoices(m.accounts[0].ID), "Home Lab") || hasTagChoice(m.tagChoices(m.accounts[1].ID), "Home Lab") {
		t.Fatal("the tag should now be offered in the rule's account only")
	}

	run := m.applyRulesCmd([]int64{inbox}, false, 0)().(FilterRunMsg)
	msgs, _ := database.ListMessages(inbox)
	if run.Err != nil || run.Applied != 1 || len(msgs) != 1 || !mailtag.Has(msgs[0].Flags, "Home_Lab") {
		t.Fatalf("run = %+v, messages = %+v", run, msgs)
	}
	if run = m.applyRulesCmd([]int64{inbox}, false, 0)().(FilterRunMsg); run.Matched != 1 || run.Applied != 0 || run.Err != nil {
		t.Fatalf("a second run should change nothing: %+v", run)
	}
}

func TestFormReusesAnExistingTag(t *testing.T) {
	m, database, _ := tagFormModel(t)
	m = typeRunes(t, m, "to do")
	m = saveForm(t, m)
	if rule := savedRule(t, database); rule.Action.Key != "$label4" || rule.Action.Target != "To Do" {
		t.Fatalf("action = %+v", rule.Action)
	}
	if defs, _ := database.ListMailTags(); len(defs) != 1 {
		t.Fatalf("definitions = %v", defs)
	}
	// Reopening the saved rule shows its tag.
	m = pressFilterKey(t, m, 'e')
	if m.filterManager.mode != fmForm || m.filterManager.form.tag.Value() != "To Do" {
		t.Fatalf("tag cell = %q", m.filterManager.form.tag.Value())
	}
}

func TestAllAccountsTagKeepsExistingNames(t *testing.T) {
	m, database, _ := tagFormModel(t)
	m.filterManager.form.acct = 0
	m.refreshFormChoices()
	m = toFormCell(m, 5, 0)
	m = typeRunes(t, m, "To Do")
	saveForm(t, m)
	defs, _ := database.ListMailTags()
	if len(defs) != len(m.accounts) {
		t.Fatalf("definitions = %v, want one per account", defs)
	}
}

func TestDescriptionOffersToCreateATag(t *testing.T) {
	m, _, _ := newFormTestModel(t)
	m.filterManager.mode = fmInput
	m.filterManager.input = newFilterInput()
	m.filterManager.draftAcct = m.accounts[0].ID
	m.openFilterCompletion()
	m = typeRunes(t, m, "tag substack with #servers")
	view := m.renderFilterManager(90, 24, newManagerChrome(90, m.styles.Theme, m.styles.PlainUI))
	if !strings.Contains(view, `+ create tag "servers"`) {
		t.Fatalf("no create row in:\n%s", view)
	}
	m, _ = sendFormKey(t, m, tea.KeyMsg{Type: tea.KeyTab})
	if got := m.filterManager.input.Value(); got != "tag substack with #servers " {
		t.Fatalf("text = %q", got)
	}
	// Existing tags that match come first, and the create row stays in view.
	m = typeRunes(t, m, "#bill")
	matches := m.filterManager.tags.matches
	if len(matches) != 2 || matches[0].tag.Name != "billing" || !matches[1].create {
		t.Fatalf("matches = %+v", matches)
	}
	// Editing the text again keeps the tag; search never offers to create one.
	m.openFilterCompletion()
	if !hasTagChoice(m.filterManager.tags.choices, "servers") {
		t.Fatal("the created tag was forgotten")
	}
	search := newTagComplete(m.tagChoices(0))
	search.refresh("#servers", 8)
	if search.visible() {
		t.Fatal("search offers to create a tag")
	}
}

func TestTagRuleLetsLaterRulesRun(t *testing.T) {
	rule := func(field, op, value string, action filter.Action) compiledRule {
		return compiledRule{rule: filter.Rule{Match: filter.MatchAll, Conditions: []filter.Condition{{Field: field, Op: op, Value: value}}, Action: action}}
	}
	tag := rule(filter.FieldFrom, filter.OpContains, "substack", filter.Action{Type: filter.ActionTag, Target: "news", Key: "news"})
	move := rule(filter.FieldTag, filter.OpHas, "news", filter.Action{Type: filter.ActionMove, Target: "Reading"})
	archive := rule(filter.FieldFrom, filter.OpContains, "substack", filter.Action{Type: filter.ActionArchive})
	got := matchRules([]compiledRule{tag, move, archive}, 1, db.Message{From: "a@substack.com"})
	if len(got) != 2 || got[1].rule.Action.Type != filter.ActionMove {
		t.Fatalf("rules = %+v, want the tag then the move, and no archive", got)
	}
}

func TestTaggedArrivalIsStillNew(t *testing.T) {
	m, database, inbox := tagFormModel(t)
	m = typeRunes(t, m, "news")
	saveForm(t, m)
	mailbox, _ := database.GetMailbox(inbox)
	msgs, _ := database.ListMessages(inbox)
	survivors, err := applyRulesOnArrival(context.Background(), database, nil, mailbox, msgs, false)
	if err != nil || len(survivors) != 1 {
		t.Fatalf("survivors = %v, %v", survivors, err)
	}
	if stored, _ := database.ListMessages(inbox); !mailtag.Has(stored[0].Flags, "news") {
		t.Fatal("the arrival was not tagged")
	}
}

func TestTagRuleWritesToTheServer(t *testing.T) {
	backend := imapmemserver.New()
	user := imapmemserver.NewUser("test", "password")
	backend.AddUser(user)
	if err := user.Create("INBOX", nil); err != nil {
		t.Fatal(err)
	}
	server := imapserver.New(&imapserver.Options{InsecureAuth: true, NewSession: func(*imapserver.Conn) (imapserver.Session, *imapserver.GreetingData, error) {
		return backend.NewSession(), nil, nil
	}})
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	go func() { _ = server.Serve(listener) }()
	t.Cleanup(func() { _ = server.Close(); _ = listener.Close() })
	m, database, message := mailTagTestModel(t)
	m.cfg.Accounts = []config.AccountConfig{{Name: "Personal", IMAPHost: "127.0.0.1", IMAPPort: listener.Addr().(*net.TCPAddr).Port, User: "test", Password: "password"}}
	ctx := context.Background()
	observer := imapClient.New(m.cfg.Accounts[0])
	if err := observer.Connect(ctx); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = observer.Close() })
	raw := []byte("From: a@example.com\r\nSubject: x\r\n\r\nbody\r\n")
	if err := observer.AppendWithFlags(ctx, "INBOX", raw, time.Unix(1000, 0), imap.FlagSeen); err != nil {
		t.Fatal(err)
	}
	_, validity, err := observer.ServerState(ctx, "INBOX")
	if err != nil {
		t.Fatal(err)
	}
	if err := database.SetMailboxUIDValidity(message.MailboxID, validity); err != nil {
		t.Fatal(err)
	}
	blob, _ := json.Marshal(filter.Rule{
		Match:      filter.MatchAll,
		Conditions: []filter.Condition{{Field: filter.FieldFrom, Op: filter.OpNotContains, Value: "nobody"}},
		Action:     filter.Action{Type: filter.ActionTag, Target: "Home Lab", Key: "Home_Lab"},
	})
	if _, err := database.UpsertRule(db.RuleRecord{Enabled: true, Name: "tag", JSON: string(blob)}); err != nil {
		t.Fatal(err)
	}
	if run := m.applyRulesCmd([]int64{message.MailboxID}, false, 0)().(FilterRunMsg); run.Err != nil || run.Applied != 1 {
		t.Fatalf("run = %+v", run)
	}
	state, _, err := observer.ServerState(ctx, "INBOX")
	if err != nil || len(state) != 1 || !mailtag.Has(state[0].Flags, "Home_Lab") {
		t.Fatalf("server state = %+v, %v", state, err)
	}
}

package ui

import (
	"encoding/json"
	"strings"
	"testing"

	"github.com/allisonhere/tidemail/internal/db"
	"github.com/allisonhere/tidemail/internal/filter"
	tea "github.com/charmbracelet/bubbletea"
)

func sendFormKey(t *testing.T, m Model, msg tea.KeyMsg) (Model, tea.Cmd) {
	t.Helper()
	next, cmd := m.Update(msg)
	return next.(Model), cmd
}

func sendFormKeys(t *testing.T, m Model, types ...tea.KeyType) Model {
	t.Helper()
	for _, k := range types {
		m, _ = sendFormKey(t, m, tea.KeyMsg{Type: k})
	}
	return m
}

// newFormTestModel opens the manual form on account A's inbox, which holds one message
// from substack.com and a Thunderbird "To Do" tag.
func newFormTestModel(t *testing.T) (Model, *db.DB, int64) {
	t.Helper()
	m, database, inbox, msgID := taggedInboxModel(t)
	if err := database.ReplacePluginAnnotations("smart", msgID, []db.PluginAnnotation{{PluginID: "smart", MessageID: msgID, Key: db.ClassificationCategory, Value: "billing"}}); err != nil {
		t.Fatal(err)
	}
	m.filterManager = m.newFilterManager()
	m.overlay = overlayFilterManager
	m = pressFilterKey(t, m, 'n') // no AI provider: straight to the form
	if m.filterManager.mode != fmForm {
		t.Fatalf("mode = %v, want the form", m.filterManager.mode)
	}
	m.filterManager.form.acct = 1 // account A
	m.refreshFormChoices()
	_ = inbox
	return m, database, inbox
}

// toFormCell moves the form's focus to a row and column.
func toFormCell(m Model, row, col int) Model {
	m.filterManager.form.row, m.filterManager.form.col = row, col
	m.filterManager.form.syncFocus()
	return m
}

func TestFormBuildsAndSavesARule(t *testing.T) {
	m, database, _ := newFormTestModel(t)

	m = toFormCell(m, 2, 2) // first condition's value
	m = typeRunes(t, m, "substack.com")
	m = toFormCell(m, 5, 0) // folder (rows: account, match, condition, add, action, folder)
	if got := m.filterManager.form.current().kind; got != rowTarget {
		t.Fatalf("row 5 is %v, want the folder row", got)
	}
	m = typeRunes(t, m, "Reading")
	m = toFormCell(m, 7, 0) // Review
	m, _ = sendFormKey(t, m, tea.KeyMsg{Type: tea.KeyEnter})

	if m.filterManager.mode != fmReview || !m.filterManager.draftFromForm {
		t.Fatalf("mode %v, fromForm %v; want review of a form draft", m.filterManager.mode, m.filterManager.draftFromForm)
	}
	want := filter.Rule{
		Match:      filter.MatchAll,
		Conditions: []filter.Condition{{Field: filter.FieldFrom, Op: filter.OpContains, Value: "substack.com"}},
		Action:     filter.Action{Type: filter.ActionMove, Target: "Reading"},
	}
	if got, _ := json.Marshal(m.filterManager.draft); string(got) != jsonString(t, want) {
		t.Fatalf("draft = %s, want %s", got, jsonString(t, want))
	}

	m, cmd := sendFormKey(t, m, tea.KeyMsg{Type: tea.KeyEnter}) // save: the new folder is made first
	if !m.filterManager.saving || cmd == nil {
		t.Fatalf("saving a move rule should prepare its folder first (saving %v)", m.filterManager.saving)
	}
	next, _ := m.Update(cmd())
	m = next.(Model)
	rules, _ := database.ListRules()
	if len(rules) != 1 || rules[0].Name != want.Summary() || rules[0].AccountID != m.accounts[0].ID {
		t.Fatalf("saved rules = %+v", rules)
	}
}

func jsonString(t *testing.T, v any) string {
	t.Helper()
	b, err := json.Marshal(v)
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}

func TestFormRefusesAnIncompleteRule(t *testing.T) {
	m, _, _ := newFormTestModel(t)
	m, _ = sendFormKey(t, m, tea.KeyMsg{Type: tea.KeyCtrlS})
	if m.filterManager.mode != fmForm || !strings.Contains(m.filterManager.status, "fill in a value") {
		t.Fatalf("mode %v, status %q; want the form to stay with a reason", m.filterManager.mode, m.filterManager.status)
	}
}

func TestFormTagFieldOffersTagsAndResolvesThem(t *testing.T) {
	m, _, _ := newFormTestModel(t)
	m = toFormCell(m, 2, 0)
	m, _ = sendFormKey(t, m, tea.KeyMsg{Type: tea.KeyLeft}) // From wraps back to Tag
	cond := m.filterManager.form.conds[0]
	if got := filter.Fields()[cond.field].Name; got != filter.FieldTag {
		t.Fatalf("field = %s, want tag", got)
	}
	m = toFormCell(m, 2, 2)
	m = typeRunes(t, m, "bi")
	if !m.filterManager.form.picker.visible() {
		t.Fatal("typing in a tag value should list the matching tags")
	}
	m, _ = sendFormKey(t, m, tea.KeyMsg{Type: tea.KeyTab})
	if got := m.filterManager.form.conds[0].value.Value(); got != "billing" {
		t.Fatalf("value = %q, want the picked tag", got)
	}
	m = toFormCell(m, 4, 0)
	m, _ = sendFormKey(t, m, tea.KeyMsg{Type: tea.KeyRight}) // Move -> Mark as read: no folder needed
	rule, err := m.formRule()
	if err != nil {
		t.Fatalf("formRule: %v", err)
	}
	if c := rule.Conditions[0]; c.Field != filter.FieldTag || c.Op != filter.OpHas || c.Value != "billing" {
		t.Fatalf("condition = %+v", c)
	}
	// An unknown tag is refused, as it is for the AI.
	m.filterManager.form.conds[0].value.SetValue("nonsense")
	if _, err := m.formRule(); err == nil || !strings.Contains(err.Error(), "unknown tag") {
		t.Fatalf("err = %v, want unknown tag", err)
	}
}

func TestFormConditionsAddRemoveAndOperators(t *testing.T) {
	m, _, _ := newFormTestModel(t)
	m = toFormCell(m, 3, 0) // + add a condition
	m, _ = sendFormKey(t, m, tea.KeyMsg{Type: tea.KeyEnter})
	f := m.filterManager.form
	if len(f.conds) != 2 || f.row != 3 || f.col != 0 {
		t.Fatalf("after add: %d conditions, focus %d.%d", len(f.conds), f.row, f.col)
	}
	// The attachment field has a yes/no operator and no value cell.
	for filter.Fields()[m.filterManager.form.conds[1].field].Kind != filter.ValueBool {
		m, _ = sendFormKey(t, m, tea.KeyMsg{Type: tea.KeyRight})
	}
	m, _ = sendFormKey(t, m, tea.KeyMsg{Type: tea.KeyTab}) // to the operator
	m, _ = sendFormKey(t, m, tea.KeyMsg{Type: tea.KeyRight})
	m = toFormCell(m, 2, 2)
	m = typeRunes(t, m, "x")
	m.filterManager.form.target.SetValue("Reading")
	rule, err := m.formRule()
	if err != nil {
		t.Fatalf("formRule: %v", err)
	}
	if got := rule.Conditions[1]; got.Field != filter.FieldHasAttachment || got.Op != filter.OpIsTrue || got.Value != "false" {
		t.Fatalf("attachment condition = %+v, want is_true false", got)
	}
	if got := m.filterManager.form.cellsIn(formRow{kind: rowCond, cond: 1}); got != 2 {
		t.Fatalf("a yes/no condition has %d cells, want 2", got)
	}

	m = toFormCell(m, 3, 0)
	m, _ = sendFormKey(t, m, tea.KeyMsg{Type: tea.KeyCtrlD})
	if got := len(m.filterManager.form.conds); got != 1 {
		t.Fatalf("ctrl+d left %d conditions, want 1", got)
	}
	m, _ = sendFormKey(t, m, tea.KeyMsg{Type: tea.KeyCtrlD}) // the last one stays
	if got := len(m.filterManager.form.conds); got != 1 {
		t.Fatalf("the only condition was removed")
	}
}

func TestEditOpensTheFormAndSavesInPlace(t *testing.T) {
	m, database := filterListModel(t)
	rules, _ := database.ListRules()
	target := rules[1]
	target.Enabled = false
	if _, err := database.UpsertRule(target); err != nil {
		t.Fatal(err)
	}
	m.filterManager = m.newFilterManager()

	m = pressFilterKey(t, m, 'j')
	m = pressFilterKey(t, m, 'e')
	f := m.filterManager.form
	if m.filterManager.mode != fmForm || m.filterManager.editID != target.ID {
		t.Fatalf("mode %v, editID %d", m.filterManager.mode, m.filterManager.editID)
	}
	if f.conds[0].value.Value() != "substack.com" || f.target.Value() != "Reading" || f.acct != 0 {
		t.Fatalf("form not filled from the rule: value %q, target %q, acct %d", f.conds[0].value.Value(), f.target.Value(), f.acct)
	}

	m = toFormCell(m, 2, 2)
	m.filterManager.form.conds[0].value.SetValue("medium.com")
	m = toFormCell(m, 4, 0)
	m, _ = sendFormKey(t, m, tea.KeyMsg{Type: tea.KeyRight}) // mark as read
	m, _ = sendFormKey(t, m, tea.KeyMsg{Type: tea.KeyCtrlS})
	if m.filterManager.mode != fmReview {
		t.Fatalf("mode = %v, status %q", m.filterManager.mode, m.filterManager.status)
	}
	m, _ = sendFormKey(t, m, tea.KeyMsg{Type: tea.KeyEnter})

	rules, _ = database.ListRules()
	if len(rules) != 2 {
		t.Fatalf("editing must not add a rule: %d", len(rules))
	}
	got := rules[1]
	var saved filter.Rule
	if err := json.Unmarshal([]byte(got.JSON), &saved); err != nil {
		t.Fatal(err)
	}
	if got.ID != target.ID || got.Enabled || got.Priority != target.Priority ||
		saved.Conditions[0].Value != "medium.com" || saved.Action.Type != filter.ActionMarkRead {
		t.Fatalf("rule = %+v / %+v", got, saved)
	}
}

func TestFormFolderListAndEscape(t *testing.T) {
	m, _, _ := newFormTestModel(t)
	m = toFormCell(m, 5, 0)
	m = typeRunes(t, m, "INB")
	if !m.filterManager.form.picker.visible() {
		t.Fatal("the folder cell should list folders as you type")
	}
	m, _ = sendFormKey(t, m, tea.KeyMsg{Type: tea.KeyEsc})
	if m.filterManager.mode != fmForm {
		t.Fatal("first esc closes the list only")
	}
	m, _ = sendFormKey(t, m, tea.KeyMsg{Type: tea.KeyEsc})
	if m.filterManager.mode != fmList {
		t.Fatalf("second esc should leave the form, mode %v", m.filterManager.mode)
	}
}

func TestFormMatchCountPreview(t *testing.T) {
	m, _, _ := newFormTestModel(t)
	m = toFormCell(m, 2, 2)
	m = typeRunes(t, m, "substack.com")
	m = toFormCell(m, 5, 0)
	m = typeRunes(t, m, "Reading")

	seq := m.filterManager.form.countSeq
	next, cmd := m.Update(filterFormTickMsg{seq: seq})
	m = next.(Model)
	if cmd == nil {
		t.Fatal("a ready rule should be counted")
	}
	next, _ = m.Update(cmd())
	m = next.(Model)
	if got := m.filterManager.form.count; got != "Matches 1 of 1 cached messages in the inbox" {
		t.Fatalf("count = %q", got)
	}
	// A tick from before the latest change is ignored.
	if _, stale := m.Update(filterFormTickMsg{seq: seq - 1}); stale != nil {
		t.Fatal("a stale tick should do nothing")
	}
}

func TestNewRuleOffersBothWaysWhenAIIsSetUp(t *testing.T) {
	m, _, _ := newFormTestModel(t)
	m.filterManager.mode = fmList
	m.cfg.AI.Provider = "ollama"
	m = pressFilterKey(t, m, 'n')
	if m.filterManager.mode != fmChoose {
		t.Fatalf("mode = %v, want the chooser", m.filterManager.mode)
	}
	if view := m.renderFilterManager(70, 24, newManagerChrome(70, m.styles.Theme, m.styles.PlainUI)); !strings.Contains(view, "Build by hand") || !strings.Contains(view, "Describe in English") {
		t.Fatalf("chooser not drawn:\n%s", view)
	}
	if m2 := pressFilterKey(t, m, 'b'); m2.filterManager.mode != fmForm {
		t.Fatalf("b -> %v, want the form", m2.filterManager.mode)
	}
	if m2 := pressFilterKey(t, m, 'd'); m2.filterManager.mode != fmPickAccount {
		t.Fatalf("d -> %v, want the account picker", m2.filterManager.mode)
	}
}

func TestReviewOffersTheFormForAnAIDraft(t *testing.T) {
	m, _, _ := newFormTestModel(t)
	m.filterManager.draft = filter.Rule{
		Match:      filter.MatchAll,
		Conditions: []filter.Condition{{Field: filter.FieldSubject, Op: filter.OpContains, Value: "invoice"}},
		Action:     filter.Action{Type: filter.ActionArchive},
	}
	m.filterManager.draftEn = "archive invoices"
	m.filterManager.draftAcct = m.accounts[0].ID
	m.filterManager.mode = fmReview
	m.filterManager.draftFromForm = false

	m = pressFilterKey(t, m, 'f')
	f := m.filterManager.form
	if m.filterManager.mode != fmForm || f.conds[0].value.Value() != "invoice" || f.name.Value() != "archive invoices" || f.acct != 1 {
		t.Fatalf("form not loaded from the draft: mode %v, %q, %q, acct %d", m.filterManager.mode, f.conds[0].value.Value(), f.name.Value(), f.acct)
	}
}

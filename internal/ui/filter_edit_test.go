package ui

import (
	"encoding/json"
	"strings"
	"testing"

	"github.com/allisonhere/tidemail/internal/db"
	"github.com/allisonhere/tidemail/internal/filter"
	tea "github.com/charmbracelet/bubbletea"
)

func pressFilterKey(t *testing.T, m Model, r rune) Model {
	t.Helper()
	next, _ := m.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{r}})
	return next.(Model)
}

// filterListModel has two saved rules, listed in the filter manager.
func filterListModel(t *testing.T) (Model, *db.DB) {
	t.Helper()
	m, database, accA, _ := modelWithTwoAccounts(t)
	saveSubstackRule(t, database, accA)
	saveSubstackRule(t, database, 0)
	m.filterManager = m.newFilterManager()
	m.overlay = overlayFilterManager
	if len(m.filterManager.rules) != 2 {
		t.Fatalf("rules = %d, want 2", len(m.filterManager.rules))
	}
	return m, database
}

func TestFilterDeleteNeedsSecondPress(t *testing.T) {
	m, database := filterListModel(t)

	m = pressFilterKey(t, m, 'd')
	if rules, _ := database.ListRules(); len(rules) != 2 {
		t.Fatalf("one press deleted a rule, %d left", len(rules))
	}
	if !strings.Contains(m.filterManager.status, "press d again") {
		t.Fatalf("status = %q, want a prompt to press d again", m.filterManager.status)
	}

	// Any other key withdraws the confirmation, so the next d only asks again.
	m = pressFilterKey(t, m, 'j')
	m = pressFilterKey(t, m, 'd')
	if rules, _ := database.ListRules(); len(rules) != 2 {
		t.Fatalf("d after another key deleted a rule, %d left", len(rules))
	}
	// Moving to another rule must not carry the confirmation over either.
	m = pressFilterKey(t, m, 'k')
	m = pressFilterKey(t, m, 'd')
	if rules, _ := database.ListRules(); len(rules) != 2 {
		t.Fatalf("d on a different rule deleted it, %d left", len(rules))
	}

	m = pressFilterKey(t, m, 'd')
	rules, _ := database.ListRules()
	if len(rules) != 1 || len(m.filterManager.rules) != 1 {
		t.Fatalf("second press should delete exactly one rule: db %d, list %d", len(rules), len(m.filterManager.rules))
	}
}

func TestEditRuleReplacesItInPlace(t *testing.T) {
	m, database := filterListModel(t)
	// Rules store the description they were made from; the second is switched off.
	rules, _ := database.ListRules()
	for i, r := range rules {
		r.Name = []string{"move substack to Reading", "move substack everywhere"}[i]
		if i == 1 {
			r.Enabled = false
		}
		if _, err := database.UpsertRule(r); err != nil {
			t.Fatal(err)
		}
	}
	m.filterManager = m.newFilterManager()
	target := m.filterManager.rules[1]

	m = pressFilterKey(t, m, 'j')
	m = pressFilterKey(t, m, 'E') // E rewords from the description; e opens the form
	fm := m.filterManager
	if fm.mode != fmInput || fm.input.Value() != "move substack everywhere" || fm.draftAcct != target.AccountID || fm.editID != target.ID {
		t.Fatalf("edit did not open the rule's description: mode %v, input %q, account %d, editID %d", fm.mode, fm.input.Value(), fm.draftAcct, fm.editID)
	}
	if view := m.renderFilterManager(70, 24, newManagerChrome(70, m.styles.Theme, m.styles.PlainUI)); !strings.Contains(view, "Edit the filter") {
		t.Fatalf("edit title missing:\n%s", view)
	}

	// The AI answers with a changed rule; saving replaces the old one.
	updated := filter.Rule{
		Match:      filter.MatchAll,
		Conditions: []filter.Condition{{Field: filter.FieldFrom, Op: filter.OpContains, Value: "medium.com"}},
		Action:     filter.Action{Type: filter.ActionArchive},
	}
	m.filterManager.draftEn = "archive medium"
	next, _ := m.Update(FilterGeneratedMsg{English: "archive medium", Rule: updated})
	m = next.(Model)
	if m.filterManager.mode != fmReview {
		t.Fatalf("mode = %v, want review", m.filterManager.mode)
	}
	next, _ = m.Update(tea.KeyMsg{Type: tea.KeyEnter})
	m = next.(Model)

	rules, _ = database.ListRules()
	if len(rules) != 2 {
		t.Fatalf("editing must not add a rule: %d rules", len(rules))
	}
	got := rules[1]
	var saved filter.Rule
	if err := json.Unmarshal([]byte(got.JSON), &saved); err != nil {
		t.Fatal(err)
	}
	if got.ID != target.ID || got.Priority != target.Priority || got.Enabled || got.AccountID != target.AccountID {
		t.Fatalf("rule moved or changed state: %+v, was %+v", got, target)
	}
	if got.Name != "archive medium" || saved.Action.Type != filter.ActionArchive {
		t.Fatalf("rule not replaced: %+v", got)
	}
	if m.filterManager.editID != 0 {
		t.Fatal("editing should end once the rule is saved")
	}

	// A new rule after an edit is a new rule.
	m = pressFilterKey(t, m, 'n')
	if m.filterManager.editID != 0 {
		t.Fatal("n must start a new rule, not another edit")
	}
}

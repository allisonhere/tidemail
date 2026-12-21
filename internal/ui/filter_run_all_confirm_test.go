package ui

import (
	"strings"
	"testing"

	tea "github.com/charmbracelet/bubbletea"
)

func runAllModel(t *testing.T, withRule bool) Model {
	t.Helper()
	m, database, _, _ := modelWithTwoAccounts(t)
	if withRule {
		saveSubstackRule(t, database, 0)
	}
	if err := m.reloadFilterRules(); err != nil {
		t.Fatal(err)
	}
	m.overlay = overlayFilterManager
	m.filterManager.mode = fmList
	return m
}

func pressRunAllKey(t *testing.T, m Model, k tea.KeyMsg) (Model, tea.Cmd) {
	t.Helper()
	next, cmd := m.handleFilterList(k)
	return next.(Model), cmd
}

var keyA = tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'a'}}

func TestRunAllAsksBeforeRunning(t *testing.T) {
	m := runAllModel(t, true)
	m, cmd := pressRunAllKey(t, m, keyA)
	if cmd != nil {
		t.Fatal("first a ran the rules without asking")
	}
	if !strings.Contains(m.filterManager.status, "1 enabled rule on all cached mail") {
		t.Fatalf("question does not name the scope: %q", m.filterManager.status)
	}
	m, cmd = pressRunAllKey(t, m, keyA)
	if cmd == nil {
		t.Fatal("second a did not run the rules")
	}
	if _, ok := cmd().(FilterRunMsg); !ok {
		t.Fatal("confirmed run-all did not produce a filter run")
	}
	if m.filterManager.runAllArmed {
		t.Fatal("run-all stayed armed after running")
	}
}

func TestRunAllCancel(t *testing.T) {
	for name, k := range map[string]tea.KeyMsg{
		"esc": {Type: tea.KeyEsc},
		"n":   {Type: tea.KeyRunes, Runes: []rune{'n'}},
	} {
		t.Run(name, func(t *testing.T) {
			m := runAllModel(t, true)
			m, _ = pressRunAllKey(t, m, keyA)
			m, _ = pressRunAllKey(t, m, k)
			if m.overlay != overlayFilterManager {
				t.Fatal("cancelling the question closed the Filters screen")
			}
			if m.filterManager.runAllArmed {
				t.Fatal("question still armed after cancel")
			}
			if strings.HasPrefix(m.filterManager.status, "press a again") {
				t.Fatalf("question still shown: %q", m.filterManager.status)
			}
			if _, cmd := pressRunAllKey(t, m, keyA); cmd != nil {
				t.Fatal("a after cancel ran without asking again")
			}
		})
	}
}

func TestRunAllWithNoEnabledRules(t *testing.T) {
	m := runAllModel(t, false)
	m, cmd := pressRunAllKey(t, m, keyA)
	if cmd != nil || m.filterManager.runAllArmed {
		t.Fatal("run-all asked or ran with no enabled rules")
	}
	if m.filterManager.status != "no enabled rules to run" {
		t.Fatalf("status = %q", m.filterManager.status)
	}
}

func TestFilterListHintsShowRealKeys(t *testing.T) {
	m := runAllModel(t, true)
	chrome := managerChrome{}
	out := m.renderFilterManager(120, 30, chrome)
	for _, want := range []string{"shift+j/k", "shift+e", "a a"} {
		if !strings.Contains(out, want) {
			t.Errorf("hint %q missing", want)
		}
	}
	m, _ = pressRunAllKey(t, m, keyA)
	out = m.renderFilterManager(120, 30, chrome)
	if !strings.Contains(out, "run all rules now") || !strings.Contains(out, "cancel") {
		t.Error("armed hints do not show confirm and cancel keys")
	}
}

package ui

import (
	"reflect"
	"slices"
	"strings"
	"testing"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"
	"github.com/charmbracelet/x/ansi"
)

func scPress(t *testing.T, m tea.Model, keys ...tea.KeyMsg) shortcutsPrototype {
	t.Helper()
	for _, k := range keys {
		m, _ = m.Update(k)
	}
	return m.(shortcutsPrototype)
}

func scRune(r rune) tea.KeyMsg { return tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{r}} }

func scAt(t *testing.T, id string) shortcutsPrototype {
	t.Helper()
	m := NewShortcutsPrototype(CatppuccinMocha, "").(shortcutsPrototype)
	for i, r := range m.rows {
		if m.all[r].id == id {
			m.move(i)
			return m
		}
	}
	t.Fatalf("no %s", id)
	return m
}

func (m shortcutsPrototype) keysOf(id string) string {
	for _, s := range m.all {
		if s.id == id {
			return strings.Join(s.keys, ",")
		}
	}
	return "missing"
}

func TestShortcutTableCoversEveryBindingWithoutClashes(t *testing.T) {
	all := loadShortcuts()
	seen := map[string]bool{}
	for _, s := range all {
		if seen[s.id] || len(s.def) == 0 || s.help == "" {
			t.Errorf("bad row %+v", s)
		}
		seen[s.id] = true
	}
	for _, f := range reflect.VisibleFields(reflect.TypeOf(DefaultKeys)) {
		if !seen[f.Name] {
			t.Errorf("%s has no row", f.Name)
		}
	}
	for i, a := range all {
		for _, b := range all[i+1:] {
			for _, k := range a.def {
				for _, o := range b.def {
					if k == o && clashOn(a, b, k) != "" {
						t.Errorf("%s and %s share %q in %s", a.id, b.id, k, screenNames(clashOn(a, b, k)))
					}
				}
			}
		}
	}
	t.Log(len(all), "shortcuts")
}

func TestShortcutEditorChanges(t *testing.T) {
	enter, esc := tea.KeyMsg{Type: tea.KeyEnter}, tea.KeyMsg{Type: tea.KeyEsc}
	down := tea.KeyMsg{Type: tea.KeyDown}
	free := scPress(t, scAt(t, "AttachFile"), enter, tea.KeyMsg{Type: tea.KeyCtrlO})
	// Ctrl+O signs in on the account form, where attaching works too.
	if free.mode != scClash {
		t.Fatalf("mode %v, toast %q", free.mode, free.toast)
	}
	if m := scPress(t, scAt(t, "AttachFile"), enter, tea.KeyMsg{Type: tea.KeyCtrlB}); m.keysOf("AttachFile") != "ctrl+b" || m.mode != scBrowse {
		t.Fatalf("free key: %s", m.keysOf("AttachFile"))
	}
	if m := scPress(t, scAt(t, "AttachFile"), enter, scRune('w')); m.keysOf("AttachFile") != "alt+f" || m.problem == "" {
		t.Fatal("a letter was accepted where people type")
	}
	if m := scPress(t, scAt(t, "AttachFile"), enter, tea.KeyMsg{Type: tea.KeyCtrlX}); m.keysOf("AttachFile") != "alt+f" || !strings.Contains(m.problem, "Cut") {
		t.Fatalf("a text editor key was accepted: %q", m.problem)
	}
	swap := scPress(t, scAt(t, "AttachFile"), enter, tea.KeyMsg{Type: tea.KeyCtrlR}, enter)
	if swap.keysOf("AttachFile") != "ctrl+r" || swap.keysOf("RemoveAttach") != "alt+f" {
		t.Fatalf("swap: %s, %s", swap.keysOf("AttachFile"), swap.keysOf("RemoveAttach"))
	}
	if m := scPress(t, swap, scRune('u')); m.keysOf("AttachFile") != "alt+f" || m.keysOf("RemoveAttach") != "ctrl+r" {
		t.Fatal("undo did not restore both")
	}
	take := scPress(t, scAt(t, "AttachFile"), enter, tea.KeyMsg{Type: tea.KeyCtrlR}, down, enter)
	if take.keysOf("AttachFile") != "ctrl+r" || take.keysOf("RemoveAttach") != "" {
		t.Fatal("take")
	}
	// Resetting the shortcut that lost its key asks for it back.
	if m := scPress(t, take, scRune('j')); m.current().id != "RemoveAttach" {
		t.Fatal("wrong row")
	} else if m = scPress(t, m, tea.KeyMsg{Type: tea.KeyBackspace}); m.mode != scClash {
		t.Fatal("reset took a key silently")
	} else if m = scPress(t, m, esc); m.mode != scBrowse || m.keysOf("RemoveAttach") != "" {
		t.Fatal("esc changed something")
	}
	second := scPress(t, scAt(t, "Archive"), scRune('+'), tea.KeyMsg{Type: tea.KeyF4})
	if second.keysOf("Archive") != "a,f4" {
		t.Fatalf("second key: %s", second.keysOf("Archive"))
	}
	found := scPress(t, scAt(t, "Archive"), scRune('f'), tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'p'}, Alt: true})
	if len(found.rows) != 2 {
		t.Fatalf("Alt+P does two things, found %d", len(found.rows))
	}
}

func TestShortcutSuggestionsAreFree(t *testing.T) {
	m := NewShortcutsPrototype(CatppuccinMocha, "").(shortcutsPrototype)
	for _, s := range m.all {
		for _, k := range m.suggest(s) {
			if !m.free(s, k) {
				t.Errorf("%s: %s is taken", s.id, k)
			}
		}
	}
}

func TestShortcutEditorFitsTheWindow(t *testing.T) {
	enter := tea.KeyMsg{Type: tea.KeyEnter}
	for _, size := range [][2]int{{60, 18}, {80, 24}, {110, 30}, {180, 50}} {
		for name, keys := range map[string][]tea.KeyMsg{
			"browse": nil, "capture": {enter}, "refused": {enter, scRune('w')},
			"clash": {enter, {Type: tea.KeyCtrlR}}, "review": {enter, {Type: tea.KeyCtrlR}, enter, scRune('s')},
			"more":    {scRune('?')},
			"nothing": {scRune('f'), {Type: tea.KeyF12}},
		} {
			m, _ := scAt(t, "AttachFile").Update(tea.WindowSizeMsg{Width: size[0], Height: size[1]})
			view := scPress(t, m, keys...).View()
			if w, h := lipgloss.Width(view), lipgloss.Height(view); w > size[0] || h != size[1] {
				t.Errorf("%s at %v is %dx%d", name, size, w, h)
			}
			if text := ansi.Strip(view); name == "browse" && !strings.Contains(text, "enter change") {
				t.Errorf("%s at %v lost its hints", name, size)
			}
			if size[0] == 180 || size[0] == 80 && name == "clash" {
				t.Logf("%s\n%s", name, ansi.Strip(view))
			}
		}
	}
}

func TestShortcutEditorSearchFindsNamesFromAnyTab(t *testing.T) {
	for _, query := range []string{"attach file", "Attach a file", "/ attach file", "-/attach file", "alt+f"} {
		m := scPress(t, scAt(t, "Reply"), tea.KeyMsg{Type: tea.KeyTab}, tea.KeyMsg{Type: tea.KeyTab}, scRune('/'))
		for _, r := range query {
			m = scPress(t, m, scRune(r))
		}
		if s := m.current(); s == nil || s.id != "AttachFile" {
			t.Errorf("%q found %+v", query, s)
		}
	}
	if m := scPress(t, scAt(t, "Reply"), scRune('/'), scRune('/')); m.current() == nil || m.current().id != "Search" {
		t.Error("searching for the key / should find Search")
	}
}

// The keys drawn as unusable must be the ones the editor turns down.
func TestShortcutEditorRefusesTheKeysItMarks(t *testing.T) {
	for _, id := range []string{"AttachFile", "Archive", "RenameFolder", "Save"} {
		for _, k := range []tea.KeyMsg{{Type: tea.KeyCtrlX}, {Type: tea.KeyCtrlA}, {Type: tea.KeyF3}, {Type: tea.KeyF4}, scRune('w'), scRune('j'), scRune('r'), scRune('K')} {
			m := scAt(t, id)
			if slices.Contains(m.current().keys, k.String()) {
				continue
			}
			marked := m.refuses(m.current(), k.String())
			after := scPress(t, m, tea.KeyMsg{Type: tea.KeyEnter}, k)
			if refused := after.problem != ""; refused != marked {
				t.Errorf("%s with %s: marked %v, refused %v", id, k, marked, refused)
			}
		}
	}
}

func TestShortcutEditorShowsOnlyUsefulActions(t *testing.T) {
	size := tea.WindowSizeMsg{Width: 126, Height: 38}
	shows := func(m tea.Model, want string, yes bool) {
		t.Helper()
		m, _ = m.Update(size)
		if got := strings.Contains(ansi.Strip(m.View()), want); got != yes {
			t.Errorf("shows %q: %v, want %v", want, got, yes)
		}
	}
	m := scAt(t, "Archive")
	shows(m, "go back to", false)
	shows(m, "remove a", false)
	shows(m, "undo", false)
	shows(scAt(t, "SyncAll"), "pick the other key", true)
	changed := scPress(t, m, tea.KeyMsg{Type: tea.KeyEnter}, tea.KeyMsg{Type: tea.KeyF4})
	shows(changed, "go back to a", true)
	shows(changed, "Press u to undo", true)
	if m := scPress(t, changed, scRune('?'), scRune('x')); m.mode != scBrowse || m.keysOf("Archive") != "f4" {
		t.Error("closing the list of extras also ran one")
	}
}

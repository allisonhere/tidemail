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

func newTestShortcutEditor() shortcutEditor {
	m := newShortcutEditor(defaultShortcuts, newManagerChrome(100, CatppuccinMocha, false), overlayNone)
	m.width, m.height = 100, 32
	return m
}

func scPress(t *testing.T, m shortcutEditor, keys ...tea.KeyMsg) shortcutEditor {
	t.Helper()
	// The app only ever goes forward, so its copies share the list. Tests
	// branch from one state.
	m.all, m.undo = slices.Clone(m.all), slices.Clone(m.undo)
	for _, k := range keys {
		m, _ = m.Update(k)
	}
	return m
}

func scRune(r rune) tea.KeyMsg { return tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{r}} }

func scAt(t *testing.T, id string) shortcutEditor {
	t.Helper()
	m := newTestShortcutEditor()
	for i, r := range m.rows {
		if m.all[r].id == id {
			m.move(i)
			return m
		}
	}
	t.Fatalf("no %s", id)
	return m
}

func (m shortcutEditor) keysOf(id string) string {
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
		if seen[s.id] || len(s.def) == 0 && !isJump(s.id) || s.help == "" {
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
	if m := scPress(t, scAt(t, "AttachFile"), enter, tea.KeyMsg{Type: tea.KeyF4}); m.keysOf("AttachFile") != "f4" || m.mode != scBrowse {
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
	if m := scPress(t, swap, tea.KeyMsg{Type: tea.KeyBackspace}); m.keysOf("AttachFile") != "alt+f" || m.keysOf("RemoveAttach") != "ctrl+r" {
		t.Fatal("undo did not restore both")
	}
	take := scPress(t, scAt(t, "AttachFile"), enter, tea.KeyMsg{Type: tea.KeyCtrlR}, down, enter)
	if take.keysOf("AttachFile") != "ctrl+r" || take.keysOf("RemoveAttach") != "" {
		t.Fatal("take")
	}
	// Resetting the shortcut that lost its key asks for it back.
	if m := scPress(t, take, down); m.current().id != "RemoveAttach" {
		t.Fatal("wrong row")
	} else if m = scPress(t, m, tea.KeyMsg{Type: tea.KeyBackspace}); m.mode != scClash {
		t.Fatal("reset took a key silently")
	} else if m = scPress(t, m, esc); m.mode != scBrowse || m.keysOf("RemoveAttach") != "" {
		t.Fatal("esc changed something")
	}
	second := scPress(t, scAt(t, "Archive"), scRune('?'), scRune('a'), tea.KeyMsg{Type: tea.KeyF4})
	if second.keysOf("Archive") != "a,f4" {
		t.Fatalf("second key: %s", second.keysOf("Archive"))
	}
}

func TestShortcutSuggestionsAreFree(t *testing.T) {
	m := newTestShortcutEditor()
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
			"clash": {enter, {Type: tea.KeyCtrlR}}, "review": {enter, {Type: tea.KeyCtrlR}, enter, scRune('?'), scRune('s')},
			"more":    {scRune('?')},
			"nothing": {{Type: tea.KeyF12}},
		} {
			m := scAt(t, "AttachFile")
			m.width, m.height = size[0], size[1]
			view := scPress(t, m, keys...).box()
			if w, h := lipgloss.Width(view), lipgloss.Height(view); w > size[0]-4 || h > size[1]-2 {
				t.Errorf("%s at %v is %dx%d", name, size, w, h)
			}
			if text := ansi.Strip(view); name == "browse" && !strings.Contains(text, "enter change") {
				t.Errorf("%s at %v lost its hints", name, size)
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
	shows := func(m shortcutEditor, want string, yes bool) {
		t.Helper()
		m.width, m.height = 126, 38
		if got := strings.Contains(ansi.Strip(m.box()), want); got != yes {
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
	shows(changed, "Press Backspace to undo", true)
}

func TestShortcutEditorShowsThePressedShortcut(t *testing.T) {
	altP := tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'p'}, Alt: true}
	for _, tc := range []struct {
		key tea.KeyMsg
		id  string
	}{
		{scRune('M'), "AccountManager"}, {scRune('s'), "Sync"}, {scRune('u'), "UnreadOnly"}, {scRune('f'), "Forward"}, {scRune('x'), "MarkRead"},
		{scRune('q'), "Quit"}, {tea.KeyMsg{Type: tea.KeyCtrlS}, "SyncAll"}, {altP, "PrevLink"},
	} {
		// From a tab that hides it, and with a search in the way.
		m := scPress(t, scAt(t, "Archive"), tea.KeyMsg{Type: tea.KeyShiftTab}, tc.key)
		if s := m.current(); s == nil || s.id != tc.id || s.keys[m.slot] != tc.key.String() || !strings.Contains(m.toast, s.name) {
			t.Errorf("%s went to %+v, %q", tc.key, s, m.toast)
		}
		if n, _ := m.changes(); n != 0 || m.mode != scBrowse {
			t.Errorf("%s did more than look", tc.key)
		}
	}
	m := scPress(t, scAt(t, "Archive"), altP, altP)
	if m.current().id != "PasswordDialog" {
		t.Errorf("second Alt+P went to %s", m.current().id)
	}
	if m = scPress(t, m, altP); m.current().id != "PrevLink" {
		t.Errorf("third Alt+P went to %s", m.current().id)
	}
	if m := scPress(t, scAt(t, "Archive"), tea.KeyMsg{Type: tea.KeyF12}); m.current().id != "Archive" || !strings.Contains(m.toast, "F12 is free") {
		t.Errorf("free key: %s, %q", m.current().id, m.toast)
	}
}

func TestShortcutEditorInputTranslation(t *testing.T) {
	var sent []tea.Msg
	in := &KeyboardInput{Send: func(m tea.Msg) { sent = append(sent, m) }}
	for name, tc := range map[string][2]string{
		"letter":         {"\x1b[97;;97u\x1b[97;1:3u", "a"},
		"shifted letter": {"\x1b[109:77;2;77u", "M"},
		"shifted mark":   {"\x1b[47:63;2;63u", "?"},
		"other alphabet": {"\x1b[233;;233u", "é"},
		"ctrl":           {"\x1b[114;5u", "\x12"},
		"ctrl+digit":     {"\x1b[49;5u", ""},
		"alt":            {"\x1b[102;3u", "\x1bf"},
		"alt+shift":      {"\x1b[102:70;4u", "\x1bF"},
		"caps lock on":   {"\x1b[114;69u", "\x12"},
		"enter":          {"\x1b[13u\x1b[13;1:3u", "\r"},
		"escape":         {"\x1b[27u", "\x1b"},
		"backspace":      {"\x1b[127;1:1u", "\x7f"},
		"tab, shift+tab": {"\x1b[9u\x1b[9;2u", "\t\x1b[Z"},
		"space":          {"\x1b[32;;32u", " "},
		"arrow":          {"\x1b[B\x1b[1;1:3B", "\x1b[B"},
		"shift+arrow":    {"\x1b[1;2D", "\x1b[1;2D"},
		"f1, f3, f7":     {"\x1b[P\x1b[13~\x1b[18;1:1~", "\x1bOP\x1b[13~\x1b[18~"},
		"mouse":          {"\x1b[<0;10;5M", "\x1b[<0;10;5M"},
		"the usual form": {"aM\x12\x1bf", "aM\x12\x1bf"},
	} {
		if got := string(in.translate([]byte(tc[0]))); got != tc[1] {
			t.Errorf("%s: %q, want %q", name, got, tc[1])
		}
	}
	if len(sent) != 0 {
		t.Errorf("sent %v", sent)
	}
	// A sequence split between two reads.
	if got := string(in.translate([]byte("\x1b[10"))) + string(in.translate([]byte("9:77;2;77u"))); got != "M" {
		t.Errorf("split: %q", got)
	}
	in.translate([]byte("\x1b[?31u\x1b[57441;2u\x1b[57442;6u\x1b[57442;2:3u\x1b[57441;1:3u\x1b[57443;3u"))
	want := []tea.Msg{scReportsHeld{}, scHeld{1}, scHeld{2}, scHeld{1}, scHeld{0}, scHeld{3}}
	if !slices.Equal(sent, want) {
		t.Errorf("sent %v, want %v", sent, want)
	}
}

func TestShortcutEditorFollowsHeldKeys(t *testing.T) {
	step := func(m shortcutEditor, layer int) shortcutEditor {
		m, _ = m.Update(scHeld{layer})
		return m
	}
	m := scAt(t, "Reply") // a plain r
	if m = step(m, 2); m.layer != 2 {
		t.Fatal("holding Ctrl didn't flip the keyboard")
	}
	if m = step(m, 0); m.layer != 0 {
		t.Fatal("letting go didn't flip it back")
	}
	// Ctrl+R while held, then let go: the keyboard stays with the shortcut.
	if m = step(scPress(t, step(m, 2), tea.KeyMsg{Type: tea.KeyCtrlR}), 0); m.current().id != "ReplyAll" || m.layer != 2 {
		t.Fatalf("%s, layer %d", m.current().id, m.layer)
	}
	if m = step(scPress(t, step(m, 2), tea.KeyMsg{Type: tea.KeyCtrlY}), 0); m.layer != 2 {
		t.Fatal("a free key's view went away on letting go")
	}
	c := scPress(t, scAt(t, "Reply"), tea.KeyMsg{Type: tea.KeyEnter})
	if c = step(c, 3); c.mode != scCapture || c.layer != 3 {
		t.Fatal("holding Alt while choosing")
	}
}

func TestShortcutEditorSaveAndRestore(t *testing.T) {
	enter, down, back := tea.KeyMsg{Type: tea.KeyEnter}, tea.KeyMsg{Type: tea.KeyDown}, tea.KeyMsg{Type: tea.KeyBackspace}
	f4, f1 := tea.KeyMsg{Type: tea.KeyF4}, tea.KeyMsg{Type: tea.KeyF1}
	more := func(r rune) []tea.KeyMsg { return []tea.KeyMsg{scRune('?'), scRune(r)} }
	m := scPress(t, scAt(t, "Archive"), enter, f4)
	m = scPress(t, scPress(t, m, more('s')...), enter)
	if !m.save || m.done {
		t.Fatalf("saving should ask the model to save and stay open: save %v, done %v", m.save, m.done)
	}
	m.save, m.saved = false, m.allKeys() // as updateShortcuts does
	if m.mode != scBrowse || m.unsaved() != 0 || m.keysOf("Archive") != "f4" {
		t.Fatalf("saving: mode %v, %d unsaved, %s", m.mode, m.unsaved(), m.keysOf("Archive"))
	}
	m = scPress(t, m, enter, f1)
	last := scPress(t, scPress(t, m, more('o')...), enter)
	if last.keysOf("Archive") != "f4" || last.unsaved() != 0 {
		t.Fatalf("last save: %s", last.keysOf("Archive"))
	}
	if m := scPress(t, last, back); m.keysOf("Archive") != "f1" {
		t.Fatalf("undoing it: %s", m.keysOf("Archive"))
	}
	def := scPress(t, scPress(t, m, more('o')...), down, enter)
	if n, _ := def.changes(); n != 0 || def.unsaved() != 1 {
		t.Fatalf("defaults: %d changed, %d unsaved", n, def.unsaved())
	}
	// The save is still there after going back to the defaults.
	if m := scPress(t, scPress(t, def, more('o')...), enter); m.keysOf("Archive") != "f4" {
		t.Fatalf("defaults, then last save: %s", m.keysOf("Archive"))
	}
	if m := scPress(t, m, tea.KeyMsg{Type: tea.KeyEsc}); m.mode != scReview || !m.leaving {
		t.Fatal("left without asking about unsaved changes")
	}
}

func TestShortcutEditorListsEveryUseOfAKey(t *testing.T) {
	m := scAt(t, "Archive")
	m.width, m.height = 126, 38
	r := scPress(t, m, scRune('r'))
	for _, want := range []string{"does 2 things", "Rename a folder", "r again", "change Reply"} {
		if !strings.Contains(ansi.Strip(r.box()), want) {
			t.Errorf("missing %q", want)
		}
	}
	if r = scPress(t, r, scRune('r')); !strings.Contains(ansi.Strip(r.box()), "change Rename a folder") {
		t.Error("the second press should offer the folder")
	}
	if one := scPress(t, m, scRune('T')); strings.Contains(ansi.Strip(one.box()), "again") {
		t.Error("one use needs one press")
	}
}

func TestShortcutEditorKnowsTextBoxKeys(t *testing.T) {
	enter, ctrlB := tea.KeyMsg{Type: tea.KeyEnter}, tea.KeyMsg{Type: tea.KeyCtrlB}
	m := scAt(t, "AttachFile")
	if slices.Contains(m.suggest(*m.current()), "ctrl+b") || m.free(*m.current(), "ctrl+b") {
		t.Error("a key text boxes use is offered as free")
	}
	if m = scPress(t, m, enter, ctrlB); m.keysOf("AttachFile") != "ctrl+b" || !strings.Contains(m.toast, "no longer moves a letter back") {
		t.Errorf("%s, %q", m.keysOf("AttachFile"), m.toast)
	}
	if m = scAt(t, "MaximizeReader"); textBoxUse(*m.current(), "ctrl+w") != "" {
		t.Error("reading has no text boxes")
	}
}

func TestShortcutEditorSaveKey(t *testing.T) {
	ctrlS := tea.KeyMsg{Type: tea.KeyCtrlS}
	m := scPress(t, scAt(t, "Archive"), ctrlS)
	if m.save || m.current().id != "SyncAll" || strings.Contains(ansi.Strip(m.box()), "ctrl+s save") {
		t.Fatal("with nothing to save, Ctrl+S is looked up like any key")
	}
	m = scPress(t, scAt(t, "Archive"), tea.KeyMsg{Type: tea.KeyEnter}, tea.KeyMsg{Type: tea.KeyF4})
	if !strings.Contains(ansi.Strip(m.box()), "ctrl+s save") {
		t.Fatal("no hint to save")
	}
	if m = scPress(t, m, ctrlS); !m.save || m.done {
		t.Fatal("Ctrl+S should save and stay")
	}
}

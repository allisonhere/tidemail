package ui

import (
	"slices"
	"strings"
	"testing"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"
	"github.com/charmbracelet/x/ansi"

	"github.com/allisonhere/tidemail/internal/config"
)

func vimKeys() config.KeyOverrides {
	out := config.KeyOverrides{}
	for _, v := range vimStyle {
		out[v.id] = v.keys
	}
	return out
}

func typeKeys(m Model, text string) Model {
	for _, r := range text {
		next, _ := m.update(scRune(r))
		m = next.(Model)
	}
	return m
}

func TestVimStyleInTheMainWindow(t *testing.T) {
	start := func(screen rune) Model {
		m := shortcutTestModel(t, screen)
		useShortcuts(t, &m, vimKeys())
		return m
	}
	m := typeKeys(start('m'), "g")
	view := ansi.Strip(m.View())
	for _, want := range []string{"g …", "Go to the top", "Inbox", "Trash", "Group conversations", "esc cancels"} {
		if !strings.Contains(view, want) {
			t.Errorf("after g the list lacks %q:\n%s", want, view)
		}
	}
	if m.messageCursor != 1 || m.overlay != overlayNone {
		t.Error("g alone did something")
	}
	if m = typeKeys(m, "g"); m.messageCursor != 0 || m.pendingKey != "" || strings.Contains(ansi.Strip(m.View()), "g …") {
		t.Errorf("gg: row %d, pending %q", m.messageCursor, m.pendingKey)
	}
	if m = typeKeys(m, "G"); m.messageCursor != 2 {
		t.Errorf("G: row %d", m.messageCursor)
	}
	threads := m.cfg.Display.ThreadedConversations
	if m = typeKeys(m, "gr"); m.cfg.Display.ThreadedConversations == threads {
		t.Error("gr didn't group conversations")
	}
	if m = typeKeys(m, "gm"); m.focused != paneContent {
		t.Errorf("gm went to %v", m.focused)
	}
	if m = typeKeys(m, "gf"); m.focused != paneAccounts {
		t.Errorf("gf went to %v", m.focused)
	}
	if m = typeKeys(m, "gt"); m.overlay != overlayGotoFolder {
		t.Errorf("gt opened %v", m.overlay)
	}
	// Esc, a wrong key and a click all let go of the first key.
	next, _ := typeKeys(start('m'), "g").update(tea.KeyMsg{Type: tea.KeyEsc})
	if m = next.(Model); m.pendingKey != "" || m.statusMsg != "" {
		t.Error("Esc should just cancel")
	}
	if m = typeKeys(start('m'), "ga"); m.pendingKey != "" || len(m.pendingDestructiveActions) != 0 || !strings.Contains(m.statusMsg, "g a isn't a shortcut") {
		t.Errorf("g a: %q, %d pending", m.statusMsg, len(m.pendingDestructiveActions))
	}
	next, _ = typeKeys(start('m'), "g").update(tea.MouseMsg{X: 1, Y: 1, Action: tea.MouseActionPress, Button: tea.MouseButtonLeft})
	if m = next.(Model); m.pendingKey != "" {
		t.Error("a click should let go of the first key")
	}
	// Typing is never held up.
	m = typeKeys(start('m'), "/gg")
	if m.searchInput.Value() != "gg" {
		t.Errorf("the search box has %q", m.searchInput.Value())
	}
}

func TestNextKeyListFitsAnyWindow(t *testing.T) {
	for _, size := range [][2]int{{20, 6}, {40, 12}, {80, 24}, {200, 50}} {
		m := shortcutTestModel(t, 'm')
		useShortcuts(t, &m, vimKeys())
		m.width, m.height = size[0], size[1]
		if view := typeKeys(m, "g").View(); lipgloss.Width(view) != size[0] || lipgloss.Height(view) != size[1] {
			t.Errorf("%v: %dx%d", size, lipgloss.Width(view), lipgloss.Height(view))
		}
	}
}

func TestTwoKeyShortcutsInConfig(t *testing.T) {
	if _, list, problems := buildShortcuts(vimKeys()); len(problems) > 0 {
		t.Fatal(problems)
	} else if a, _, k := findClash(list); a >= 0 {
		t.Fatalf("the Vim set clashes on %s", k)
	}
	for name, tc := range map[string]struct {
		keys config.KeyOverrides
		want string
	}{
		"as people write it":            {config.KeyOverrides{"GoInbox": {"Ctrl+W  Shift+I"}}, ""},
		"first key is a shortcut":       {config.KeyOverrides{"GoInbox": {"g i"}}, "already"},
		"first key is one elsewhere":    {config.KeyOverrides{"NextLink": {"n i"}}, ""},
		"three keys":                    {config.KeyOverrides{"GoInbox": {"w i n"}}, "not a key"},
		"a key that always moves first": {config.KeyOverrides{"GoInbox": {"j i"}}, "already Down"},
		"Esc second":                    {config.KeyOverrides{"GoInbox": {"w esc"}}, "Esc always"},
		"where text is typed":           {config.KeyOverrides{"AttachFile": {"w i"}}, "only in the message list"},
	} {
		t.Run(name, func(t *testing.T) {
			_, _, problems := buildShortcuts(tc.keys)
			if tc.want == "" && len(problems) > 0 || tc.want != "" && !strings.Contains(strings.Join(problems, "\n"), tc.want) {
				t.Errorf("problems %q, want %q", problems, tc.want)
			}
		})
	}
	if got := parseKey("Ctrl+W Shift+I"); got != "ctrl+w I" || prettyKey(got) != "Ctrl+W Shift+I" {
		t.Errorf("%q, %q", got, prettyKey(got))
	}
}

func TestShortcutEditorTwoKeys(t *testing.T) {
	enter, down, back := tea.KeyMsg{Type: tea.KeyEnter}, tea.KeyMsg{Type: tea.KeyDown}, tea.KeyMsg{Type: tea.KeyBackspace}
	two := []tea.KeyMsg{scRune('?'), scRune('t')}
	// g groups conversations, so it is offered a place behind g.
	m := scPress(t, scPress(t, scAt(t, "GoInbox"), two...), scRune('g'), scRune('i'))
	if m.mode != scClash || m.choices()[0].id != "behind" {
		t.Fatalf("mode %v, choices %+v", m.mode, m.choices())
	}
	if m = scPress(t, m, enter); m.keysOf("GoInbox") != "g i" || m.keysOf("ToggleThreads") != "g r" {
		t.Fatalf("Inbox %q, threads %q", m.keysOf("GoInbox"), m.keysOf("ToggleThreads"))
	}
	if undone := scPress(t, m, back); undone.keysOf("ToggleThreads") != "g" || undone.keysOf("GoInbox") != "" {
		t.Error("undo")
	}
	// With g in use as a first key, a plain change expects the second too.
	next := scPress(t, m, down, enter, scRune('g'))
	if next.first != "g" || next.mode != scCapture {
		t.Fatalf("first %q, mode %v", next.first, next.mode)
	}
	if next = scPress(t, next, scRune('u')); next.keysOf("GoUnified") != "g u" {
		t.Errorf("Unified Inbox %q", next.keysOf("GoUnified"))
	}
	// Looking one up takes both keys as well.
	if found := scPress(t, m, scRune('g'), scRune('r')); found.current().id != "ToggleThreads" || found.first != "" {
		t.Errorf("g r found %s", found.current().id)
	}
	if free := scPress(t, m, scRune('g'), scRune('z')); !strings.Contains(free.toast, "g z is free") {
		t.Errorf("g z: %q", free.toast)
	}
	// Taking it instead leaves the other without a key.
	took := scPress(t, scPress(t, scAt(t, "GoInbox"), two...), scRune('g'), scRune('i'), down, enter)
	if took.keysOf("GoInbox") != "g i" || took.keysOf("ToggleThreads") != "" {
		t.Errorf("take: %q, %q", took.keysOf("GoInbox"), took.keysOf("ToggleThreads"))
	}
	if j := scPress(t, scPress(t, scAt(t, "GoInbox"), two...), scRune('j')); j.first != "" || !strings.Contains(j.problem, "Down") {
		t.Errorf("j can't begin two keys: %q", j.problem)
	}
	if a := scPress(t, scPress(t, scAt(t, "AttachFile"), two...), scRune('w')); a.first != "" || a.problem == "" {
		t.Error("two keys were accepted where people type")
	}
	for _, s := range m.all {
		probe := m
		probe.first = "g"
		for _, k := range probe.suggest(s) {
			if !strings.HasPrefix(k, "g ") || !probe.free(s, k) {
				t.Errorf("%s: suggested %q", s.id, k)
			}
		}
	}
}

func TestShortcutEditorVimStyle(t *testing.T) {
	enter, back := tea.KeyMsg{Type: tea.KeyEnter}, tea.KeyMsg{Type: tea.KeyBackspace}
	vim := []tea.KeyMsg{scRune('?'), scRune('v')}
	on := scPress(t, scAt(t, "Archive"), vim...)
	if on.keysOf("GoTop") != "home,g g" || on.keysOf("GoFolder") != "g t" || !strings.Contains(on.toast, "Vim style is on") {
		t.Fatalf("top %q, folder %q, %q", on.keysOf("GoTop"), on.keysOf("GoFolder"), on.toast)
	}
	if a, b, k := findClash(on.all); a >= 0 {
		t.Fatalf("%s and %s clash on %s", on.all[a].id, on.all[b].id, k)
	}
	if _, _, problems := buildShortcuts(overridesOf(on.all)); len(problems) > 0 {
		t.Fatalf("what it saves is refused: %q", problems)
	}
	if off := scPress(t, on, vim...); !strings.Contains(off.toast, "off") {
		t.Fatal(off.toast)
	} else if n, _ := off.changes(); n != 0 {
		t.Errorf("%d still changed after turning it off", n)
	}
	if undone := scPress(t, on, back); undone.keysOf("GoFolder") != "G" {
		t.Error("undo")
	}
	// Your own use of G gives way, and it says so.
	mine := scPress(t, scAt(t, "GoFolder"), enter, tea.KeyMsg{Type: tea.KeyF4})
	i := slices.IndexFunc(mine.all, func(s shortcut) bool { return s.id == "Archive" })
	mine.all[i].keys = []string{"a", "G"}
	if on = scPress(t, mine, vim...); on.keysOf("Archive") != "a" || !strings.Contains(on.toast, "1 of your own") {
		t.Errorf("archive %q, %q", on.keysOf("Archive"), on.toast)
	}
	on.width, on.height = 126, 40
	for _, id := range []string{"GoTop", "ToggleThreads"} {
		for !strings.Contains(on.current().id, id) {
			on.move(1)
		}
		if w := lipgloss.Width(on.box()); w > 122 {
			t.Errorf("%s: %d wide", id, w)
		}
	}
}

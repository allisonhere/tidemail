package ui

import (
	"strings"
	"testing"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/x/ansi"

	"github.com/allisonhere/tidemail/internal/config"
)

func keysIn(list []shortcut, id string) string {
	for _, s := range list {
		if s.id == id {
			return strings.Join(s.keys, ",")
		}
	}
	return "?"
}

func TestKeymapsAreSound(t *testing.T) {
	for _, k := range keymaps {
		list := keymapShortcuts(k)
		if a, b, on := findClash(list); a >= 0 {
			t.Errorf("%s: %s and %s clash on %s", k.label, list[a].id, list[b].id, on)
		}
		for _, entry := range k.keys {
			if got := keysIn(list, entry.id); got != strings.Join(entry.keys, ",") {
				t.Errorf("%s: %s has %q", k.label, entry.id, got)
			}
			for _, s := range list {
				if s.id != entry.id {
					continue
				}
				for _, key := range entry.keys {
					if why := refusal(s, key); why != "" {
						t.Errorf("%s: %s on %s: %s", k.label, s.id, key, why)
					}
				}
			}
		}
	}
}

func TestYourShortcutsGoOverTheKeymap(t *testing.T) {
	for name, tc := range map[string]struct {
		keys          config.KeyOverrides
		keymap        string
		want          map[string]string
		left, problem string
		overrides     int
	}{
		"nothing of your own":      {nil, "vim", map[string]string{"GoTop": "home,g g", "GoFolder": "g t"}, "", "", 0},
		"yours takes one key":      {config.KeyOverrides{"Archive": {"G"}}, "vim", map[string]string{"Archive": "G", "GoBottom": "end"}, "Go to the bottom (Shift+G)", "", 1},
		"yours takes a first key":  {config.KeyOverrides{"Archive": {"g"}}, "vim", map[string]string{"Archive": "g", "GoInbox": "", "GoTop": "home"}, "Inbox (g i)", "", 1},
		"and it comes back":        {config.KeyOverrides{"Archive": {"g"}}, "", map[string]string{"Archive": "g", "ToggleThreads": ""}, "Group conversations (g)", "", 1},
		"over the standard keys":   {config.KeyOverrides{"GoInbox": {"g i"}}, "", map[string]string{"GoInbox": "g i", "ToggleThreads": ""}, "Group conversations (g)", "", 1},
		"never over a fixed one":   {config.KeyOverrides{"Archive": {"j"}}, "vim", map[string]string{"Archive": "a"}, "", "already Down", 0},
		"two of yours":             {config.KeyOverrides{"Archive": {"f5"}, "Snooze": {"f5"}}, "vim", map[string]string{"Archive": "f5"}, "", "already", 1},
		"a name nobody knows":      {nil, "emacs", map[string]string{"GoFolder": "G"}, "", "no keymap", 0},
		"same as the keymap's own": {config.KeyOverrides{"GoFolder": {"g t"}}, "vim", map[string]string{"GoFolder": "g t"}, "", "", 0},
	} {
		t.Run(name, func(t *testing.T) {
			_, list, problems := buildShortcuts(tc.keys, tc.keymap)
			for id, want := range tc.want {
				if got := keysIn(list, id); got != want {
					t.Errorf("%s has %q, want %q", id, got, want)
				}
			}
			if left := leftOut(list); (tc.left == "") != (left == "") || !strings.Contains(left, tc.left) {
				t.Errorf("left out %q, want %q", left, tc.left)
			}
			if all := strings.Join(problems, "\n"); (tc.problem == "") != (all == "") || !strings.Contains(all, tc.problem) {
				t.Errorf("problems %q, want %q", all, tc.problem)
			}
			if a, _, k := findClash(list); a >= 0 {
				t.Errorf("still a clash on %s", k)
			}
			// Giving a key up is not a change to save, or it would never come back.
			if got := overridesOf(list); len(got) != tc.overrides {
				t.Errorf("would save %v", got)
			}
		})
	}
}

func TestKeyboardSettings(t *testing.T) {
	enter, down, right := tea.KeyMsg{Type: tea.KeyEnter}, tea.KeyMsg{Type: tea.KeyDown}, tea.KeyMsg{Type: tea.KeyRight}
	press := func(m Model, keys ...tea.KeyMsg) Model {
		for _, k := range keys {
			next, _ := m.update(k)
			m = next.(Model)
		}
		return m
	}
	m := shortcutTestModel(t, 'm')
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	m.width, m.height = 126, 40
	useShortcuts(t, &m, config.KeyOverrides{"Archive": {"G"}})
	next, _ := m.executeCommand("keyboard-settings")
	m = next.(Model)
	if m.settings.activeSection != ssKeyboard || m.settings.focusedField != sfKeymap {
		t.Fatalf("section %v, field %v", m.settings.activeSection, m.settings.focusedField)
	}
	if view := ansi.Strip(m.View()); !strings.Contains(view, "Standard") || !strings.Contains(view, "1 of your own") {
		t.Errorf("view:\n%s", view)
	}
	m = press(m, right)
	if view := ansi.Strip(m.View()); !strings.Contains(view, "Vim style") || !strings.Contains(view, "Go to the bottom") {
		t.Errorf("Vim style, with a key of its own left out:\n%s", view)
	}
	if !m.settings.hasUnsavedChanges() || m.cfg.Keymap != "" {
		t.Error("picking a keymap is a change to save, not saved at once")
	}
	if back := press(m, right); back.settings.hasUnsavedChanges() {
		t.Error("going round to Standard is no change")
	}
	// The editor shows the keymap that is picked, and saves it with the keys.
	editor := press(m, down, down, enter)
	if editor.overlay != overlayShortcuts || editor.shortcutEditor.keysOf("GoFolder") != "g t" {
		t.Fatalf("overlay %v, folder %q", editor.overlay, editor.shortcutEditor.keysOf("GoFolder"))
	}
	if n := editor.shortcutEditor.unsaved(); n != 0 {
		t.Errorf("%d unsaved changes on opening", n)
	}
	// Restore opens on its box.
	if r := press(m, down, down, down, enter); r.overlay != overlayShortcuts || r.shortcutEditor.mode != scRestore {
		t.Errorf("restore: overlay %v, mode %v", r.overlay, r.shortcutEditor.mode)
	}
	// Saving puts it to work at once.
	m = press(m, tea.KeyMsg{Type: tea.KeyCtrlS})
	if saved, err := config.Load(); err != nil || saved.Keymap != "vim" || len(saved.Keys) != 1 {
		t.Fatalf("saved keymap %q, keys %v, %v", saved.Keymap, saved.Keys, err)
	}
	if m = press(m, tea.KeyMsg{Type: tea.KeyEsc}); m.overlay != overlayNone {
		m.overlay = overlayNone
	}
	if m = typeKeys(m, "gg"); m.messageCursor != 0 {
		t.Errorf("gg after saving: row %d", m.messageCursor)
	}
}

func TestSettingsKeepsAnUnknownKeymap(t *testing.T) {
	cfg := config.DefaultConfig()
	cfg.Keymap = "from-a-later-version"
	if got := newSettings(cfg, settingsUpdateState{}).ApplyTo(cfg).Keymap; got != "from-a-later-version" {
		t.Errorf("saving other settings changed it to %q", got)
	}
}

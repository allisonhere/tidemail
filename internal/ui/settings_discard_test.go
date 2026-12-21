package ui

import (
	"strings"
	"testing"

	"github.com/allisonhere/tidemail/internal/config"
	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/x/ansi"
)

// editedSettings opens Settings on the section list after changing one value.
func editedSettings(t *testing.T) Settings {
	t.Helper()
	s := newSettings(config.DefaultConfig(), settingsUpdateState{})
	s.setActiveSection(ssDisplay)
	s.setFocusedPane(settingsPaneDetail)
	s.setFocusedField(sfIcons)
	s, _, _ = s.Update(tea.KeyMsg{Type: tea.KeySpace, Runes: []rune{' '}}, DefaultKeys)
	s, _, _ = s.Update(tea.KeyMsg{Type: tea.KeyEsc}, DefaultKeys)
	if s.focusedPane != settingsPaneSidebar || !s.hasUnsavedChanges() {
		t.Fatalf("setup: pane %v, unsaved %v", s.focusedPane, s.hasUnsavedChanges())
	}
	return s
}

func settingsHintsText(s Settings) string {
	return ansi.Strip(s.viewHints(110, newManagerChrome(110, CatppuccinMocha, false)))
}

func TestSettingsCloseWithoutEditsClosesAtOnce(t *testing.T) {
	for _, k := range []tea.KeyMsg{{Type: tea.KeyEsc}, {Type: tea.KeyRunes, Runes: []rune{'q'}}} {
		s := newSettings(config.DefaultConfig(), settingsUpdateState{})
		next, _, done := s.Update(k, DefaultKeys)
		if !done || next.shouldSave || next.discardConfirm {
			t.Fatalf("%s with no edits: done %v save %v confirm %v", k, done, next.shouldSave, next.discardConfirm)
		}
	}
}

func TestSettingsCloseWithEditsAsksAndKeepsEdit(t *testing.T) {
	for _, k := range []tea.KeyMsg{{Type: tea.KeyEsc}, {Type: tea.KeyRunes, Runes: []rune{'q'}}} {
		s := editedSettings(t)
		icons := s.icons
		next, _, done := s.Update(k, DefaultKeys)
		if done || next.shouldExit || !next.discardConfirm {
			t.Fatalf("%s with edits: done %v exit %v confirm %v", k, done, next.shouldExit, next.discardConfirm)
		}
		if next.icons != icons {
			t.Fatalf("%s lost the edit", k)
		}
		if hints := settingsHintsText(next); !strings.Contains(hints, "Discard unsaved changes?") || !strings.Contains(hints, "keep editing") {
			t.Fatalf("prompt not shown: %q", hints)
		}
	}
}

func TestSettingsDiscardPromptKeys(t *testing.T) {
	cases := []struct {
		name       string
		key        tea.KeyMsg
		done, save bool
	}{
		{"y discards", tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'y'}}, true, false},
		{"enter discards", tea.KeyMsg{Type: tea.KeyEnter}, true, false},
		{"ctrl+s saves", tea.KeyMsg{Type: tea.KeyCtrlS}, true, true},
		{"f2 saves", tea.KeyMsg{Type: tea.KeyF2}, true, true},
		{"esc keeps editing", tea.KeyMsg{Type: tea.KeyEsc}, false, false},
		{"n keeps editing", tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'n'}}, false, false},
		{"other keys are ignored", tea.KeyMsg{Type: tea.KeyDown}, false, false},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			s := editedSettings(t)
			section := s.activeSection
			s, _, _ = s.Update(tea.KeyMsg{Type: tea.KeyEsc}, DefaultKeys)
			next, _, done := s.Update(tc.key, DefaultKeys)
			if done != tc.done || next.shouldSave != tc.save || next.shouldExit != tc.done {
				t.Fatalf("done %v save %v exit %v, want done %v save %v", done, next.shouldSave, next.shouldExit, tc.done, tc.save)
			}
			if tc.done {
				return
			}
			if tc.key.Type == tea.KeyDown {
				if !next.discardConfirm || next.activeSection != section {
					t.Fatalf("down while asking: confirm %v section %v", next.discardConfirm, next.activeSection)
				}
				return
			}
			if next.discardConfirm || !next.hasUnsavedChanges() {
				t.Fatalf("back to editing: confirm %v unsaved %v", next.discardConfirm, next.hasUnsavedChanges())
			}
			if hints := settingsHintsText(next); strings.Contains(hints, "Discard") {
				t.Fatalf("prompt still shown: %q", hints)
			}
		})
	}
}

func TestSettingsF2Saves(t *testing.T) {
	s := editedSettings(t)
	next, _, done := s.Update(tea.KeyMsg{Type: tea.KeyF2}, DefaultKeys)
	if !done || !next.shouldSave {
		t.Fatalf("f2: done %v save %v", done, next.shouldSave)
	}
}

func TestSettingsRevertedEditClosesWithoutAsking(t *testing.T) {
	s := editedSettings(t)
	s.icons = !s.icons
	next, _, done := s.Update(tea.KeyMsg{Type: tea.KeyEsc}, DefaultKeys)
	if !done || next.discardConfirm {
		t.Fatalf("reverted edit: done %v confirm %v", done, next.discardConfirm)
	}
}

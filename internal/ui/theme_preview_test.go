package ui

import (
	"strings"
	"testing"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"
	"github.com/charmbracelet/x/ansi"
)

const previewManifest = "capabilities = [\"ui.screen\"]\n[permissions]\ntheme_preview = true\n"

const noPreviewReply = `{"screen":{"title":"Studio","list":{"items":[{"id":"ocean","label":"Ocean"}]},
 "actions":[{"id":"preview","label":"Preview","default":true,"preview":true}]},"state":{}}`

func previewReply(id, accent string) string {
	idField := ""
	if id != "" {
		idField = `"id":"` + id + `",`
	}
	return `{"screen":{"title":"Studio","list":{"items":[{"id":"ocean","label":"Ocean"}]},
 "actions":[{"id":"preview","label":"Preview","default":true,"preview":true}]},
 "preview":{` + idField + `"label":"Ocean","palette":{"background":"#0b1d2a","foreground":"#d7e3ee","accent":"` + accent + `"}},"state":{}}`
}

// previewFixture opens a Studio-like screen whose Preview action returns reply.
// ocean.toml exists when saved is true.
func previewFixture(t *testing.T, saved bool, reply string) (Model, string) {
	t.Helper()
	themes := useThemesDir(t)
	if saved {
		writeThemeFile(t, themes, themeSpec("ocean", "#4fb3d9"))
	}
	m, dir := screenFixture(t, previewManifest, noPreviewReply)
	m.cfg.Theme = "midnight"
	m = openScreen(t, m)
	setReply(t, dir, reply)
	m, cmd := updateKey(t, m, tea.KeyMsg{Type: tea.KeyEnter})
	m = deliver(t, m, cmd)
	return m, dir
}

func TestThemePreviewIsIsolatedAndChangesNothing(t *testing.T) {
	m, _ := previewFixture(t, true, previewReply("user/ocean", "#4fb3d9"))
	if m.plugins.screen == nil || m.plugins.screen.preview == nil {
		t.Fatal("a preview reply did not open the preview")
	}
	if m.styles.Theme.Name == "user/ocean" || m.cfg.Theme != "midnight" {
		t.Fatalf("previewing must not change the app: styles %q, config %q", m.styles.Theme.Name, m.cfg.Theme)
	}
	out := ansi.Strip(m.renderPluginOverlay())
	for _, want := range []string{"theme preview", "Ocean", "user/ocean", "Inbox", "a apply"} {
		if !strings.Contains(out, want) {
			t.Errorf("preview is missing %q:\n%s", want, out)
		}
	}
}

func TestThemePreviewEscReturnsToTheScreen(t *testing.T) {
	m, _ := previewFixture(t, true, previewReply("user/ocean", "#4fb3d9"))
	m, _ = updateKey(t, m, tea.KeyMsg{Type: tea.KeyEsc})
	if m.overlay != overlayPluginScreen || m.plugins.screen == nil || m.plugins.screen.preview != nil {
		t.Fatalf("esc should close only the preview: overlay %v", m.overlay)
	}
	if !strings.Contains(ansi.Strip(m.renderPluginOverlay()), "Ocean") {
		t.Fatal("the screen is not drawn again")
	}
}

func TestThemePreviewApplyNeedsAConfirmation(t *testing.T) {
	m, _ := previewFixture(t, true, previewReply("user/ocean", "#4fb3d9"))
	m, _ = updateKey(t, m, runes("a"))
	if !m.plugins.screen.preview.confirm {
		t.Fatalf("a should ask first; note %q", m.plugins.screen.preview.note)
	}
	if m.cfg.Theme != "midnight" {
		t.Fatal("the theme changed before the user confirmed")
	}
	// Cancel keeps the old theme and the preview.
	m, _ = updateKey(t, m, tea.KeyMsg{Type: tea.KeyEsc})
	if m.plugins.screen.preview == nil || m.plugins.screen.preview.confirm || m.cfg.Theme != "midnight" {
		t.Fatal("esc in the confirmation must only cancel it")
	}

	m, _ = updateKey(t, m, runes("a"))
	m, cmd := updateKey(t, m, runes("y"))
	if m.cfg.Theme != "user/ocean" || m.confirmedThemeName != "user/ocean" || m.activeThemeName != "user/ocean" {
		t.Fatalf("theme not applied: cfg %q confirmed %q active %q", m.cfg.Theme, m.confirmedThemeName, m.activeThemeName)
	}
	if m.styles.Theme.Name != "user/ocean" {
		t.Fatalf("styles still %q", m.styles.Theme.Name)
	}
	if cmd == nil {
		t.Fatal("applying should update the terminal colors")
	}
	if m.plugins.screen == nil || m.plugins.screen.preview != nil {
		t.Fatal("the screen should stay open, the preview closed")
	}
}

func TestThemePreviewDraftCannotBeApplied(t *testing.T) {
	m, _ := previewFixture(t, false, previewReply("", "#4fb3d9"))
	if m.plugins.screen.preview == nil {
		t.Fatal("a draft can be previewed")
	}
	if out := ansi.Strip(m.renderPluginOverlay()); !strings.Contains(out, "draft, not saved") {
		t.Fatalf("a draft must say so:\n%s", out)
	}
	m, _ = updateKey(t, m, runes("a"))
	if m.plugins.screen.preview.confirm || !strings.Contains(m.plugins.screen.preview.note, "draft") {
		t.Fatalf("a draft must not reach the confirmation; note %q", m.plugins.screen.preview.note)
	}
	if m.cfg.Theme != "midnight" {
		t.Fatal("a draft changed the theme")
	}
}

func TestThemePreviewOfAMissingThemeCannotBeApplied(t *testing.T) {
	m, _ := previewFixture(t, false, previewReply("user/ocean", "#4fb3d9"))
	m, _ = updateKey(t, m, runes("a"))
	if m.plugins.screen.preview.confirm || !strings.Contains(m.plugins.screen.preview.note, "no longer") {
		t.Fatalf("note %q", m.plugins.screen.preview.note)
	}
}

func TestThemePreviewRefusesAFileThatChangedSincePreview(t *testing.T) {
	// The preview shows one accent; the file on disk has another.
	m, _ := previewFixture(t, true, previewReply("user/ocean", "#ff3366"))
	m, _ = updateKey(t, m, runes("a"))
	if m.plugins.screen.preview.confirm || !strings.Contains(m.plugins.screen.preview.note, "changed after") {
		t.Fatalf("note %q", m.plugins.screen.preview.note)
	}
	if m.cfg.Theme != "midnight" {
		t.Fatal("a mismatched preview changed the theme")
	}
}

func TestThemePreviewIgnoredWithoutThePermission(t *testing.T) {
	themes := useThemesDir(t)
	writeThemeFile(t, themes, themeSpec("ocean", "#4fb3d9"))
	m, dir := screenFixture(t, "capabilities = [\"ui.screen\"]\n", listReply)
	m = openScreen(t, m)
	setReply(t, dir, strings.Replace(previewReply("user/ocean", "#4fb3d9"), `"default":true,"preview":true`, `"default":true`, 1))
	m, cmd := updateKey(t, m, tea.KeyMsg{Type: tea.KeyEnter})
	next, _ := m.Update(cmd())
	m = next.(Model)
	if m.plugins.screen != nil && m.plugins.screen.preview != nil {
		t.Fatal("a plugin without theme_preview must not open the preview")
	}
}

func TestThemePreviewRendersWithinThePanelAtEverySize(t *testing.T) {
	m, _ := previewFixture(t, true, previewReply("user/ocean", "#4fb3d9"))
	for _, size := range [][2]int{{120, 40}, {80, 24}, {60, 20}, {40, 14}, {24, 10}} {
		m.width, m.height = size[0], size[1]
		for _, confirm := range []bool{false, true} {
			m.plugins.screen.preview.confirm = confirm
			for i, line := range strings.Split(ansi.Strip(m.renderPluginOverlay()), "\n") {
				if w := lipgloss.Width(line); w > size[0] {
					t.Fatalf("%dx%d confirm=%v: line %d is %d cells wide", size[0], size[1], confirm, i, w)
				}
			}
		}
	}
}

func TestThemeCorrectionsNameWhatWasAdjusted(t *testing.T) {
	// Dark gray text on a dark background cannot stay as written.
	spec := themeSpec("dim", "#4fb3d9")
	spec.Foreground = "#202830"
	fixes := themeCorrections(spec)
	if len(fixes) == 0 || !strings.HasPrefix(fixes[0], "Foreground #202830 → ") {
		t.Fatalf("corrections = %v", fixes)
	}
	if got := themeCorrections(themeSpec("fine", "#4fb3d9")); len(got) != 0 {
		t.Fatalf("a readable palette needs no corrections, got %v", got)
	}
}

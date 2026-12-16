package ui

import (
	"strings"
	"testing"

	"github.com/allisonhere/tidemail/internal/mailtag"
	tea "github.com/charmbracelet/bubbletea"
)

func TestTagColorsListsAndColorsServerTags(t *testing.T) {
	m, database, _, _ := taggedInboxModel(t)
	for _, account := range m.accounts {
		if err := database.SaveMailTag(mailtag.Definition{AccountID: account.ID, Keyword: "SUCCESS", Name: "Success"}); err != nil {
			t.Fatal(err)
		}
	}
	m.width, m.height = 100, 40
	next, _ := m.openTagColors(overlaySettings)
	m = next.(Model)
	rows := m.tagColorRows()
	if want := len(tagColorKeys()) + 2; len(rows) != want { // To Do and Success, once each
		t.Fatalf("%d rows, want %d: %v", len(rows), want, rows)
	}
	view := m.renderTagColors()
	if !strings.Contains(view, "Server tag: Success") || !strings.Contains(view, "Server tag: To Do") {
		t.Fatalf("server tags missing:\n%s", view)
	}
	for i, key := range rows {
		if key == mailTagKeyPrefix+"SUCCESS" {
			m.tagColors.cursor = i
		}
	}
	m, _ = sendFormKey(t, m, tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'f'}})
	if m.overlay != overlayTagColors || m.tagColors.note == "" {
		t.Fatal("f should explain that the text color is automatic")
	}
	m, _ = sendFormKey(t, m, tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'b'}})
	if m.overlay != overlayColorPicker || !strings.Contains(m.renderColorPicker(), "Server tag: Success") {
		t.Fatal("b should open the picker for the tag")
	}
	m.colorPicker.rgb = [3]uint8{0x12, 0x34, 0x56}
	m.colorPicker.focus = colorPickerFocus{kind: cpFocusRGBSlider}
	m, _ = sendFormKey(t, m, tea.KeyMsg{Type: tea.KeyEnter})
	if m.overlay != overlayTagColors {
		t.Fatal("applying should return to the list")
	}
	colors := func() (out []string) {
		defs, _ := database.ListMailTags()
		for _, d := range defs {
			if d.Keyword == "SUCCESS" {
				out = append(out, d.Color)
			}
		}
		return out
	}
	if got := strings.Join(colors(), ","); got != "#123456,#123456" {
		t.Fatalf("colors = %s, want both accounts", got)
	}
	if len(m.cfg.Display.TagColors) != 0 {
		t.Fatal("a server tag's color must not go into the config")
	}
	m, _ = sendFormKey(t, m, tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'r'}})
	if got := strings.Join(colors(), ","); got != "," {
		t.Fatalf("after reset colors = %q", got)
	}
	// On a short terminal the list scrolls to the selected row.
	m.height = 20
	if view := m.renderTagColors(); !strings.Contains(view, "Server tag: Success") || strings.Contains(view, "Needs reply") {
		t.Fatalf("the list did not scroll:\n%s", view)
	}
}

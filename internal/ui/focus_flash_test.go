package ui

import (
	"testing"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"
	"github.com/muesli/termenv"

	"github.com/allisonhere/tidemail/internal/flash"
)

func TestFlashTickUsesBackgroundPolicy(t *testing.T) {
	old := lipgloss.ColorProfile()
	lipgloss.SetColorProfile(termenv.TrueColor)
	t.Cleanup(func() { lipgloss.SetColorProfile(old) })
	m, calls := withCountingBackground(helpModel(t, 120, 40))
	m.overlay = overlayNone
	_, cmd := m.Update(tea.KeyMsg{Type: tea.KeyTab})
	if cmd == nil || *calls != 1 {
		t.Fatalf("flash update cmd=%v wraps=%d, want cmd and 1 wrap", cmd, *calls)
	}
	if got := backgroundStartCount(t, cmd); got != 1 {
		t.Fatalf("flash background markers = %d, want 1", got)
	}
}

func TestSelectedRowFlashesWhenFocusMoves(t *testing.T) {
	old := lipgloss.ColorProfile()
	lipgloss.SetColorProfile(termenv.TrueColor)
	t.Cleanup(func() { lipgloss.SetColorProfile(old) })
	m := helpModel(t, 120, 40)
	m.overlay = overlayNone
	send := func(msg tea.Msg) {
		next, _ := m.Update(msg)
		m = next.(Model)
	}
	for i := range 4 {
		was := m.focusName()
		send(tea.KeyMsg{Type: tea.KeyTab})
		if m.focusName() == was || !m.flash.On() {
			t.Fatalf("move %d, %s to %s: no flash", i, was, m.focusName())
		}
		first := m.View()
		tick := flash.Tick(i + 1)
		for m.flash.On() {
			send(tick)
		}
		if first == m.View() {
			t.Errorf("%s: the flash does not show", m.focusName())
		}
	}
	send(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'?'}})
	if m.flash.On() {
		t.Error("opening a dialog must not flash")
	}
}

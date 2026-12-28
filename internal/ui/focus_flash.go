package ui

import (
	"time"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"

	"github.com/allisonhere/tidemail/internal/flash"
)

// The selected row flashes when focus moves to another pane.

func flashTick(t flash.Tick) tea.Cmd {
	return tea.Tick(flash.Every, func(time.Time) tea.Msg { return t })
}

func (m Model) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	if t, ok := msg.(flash.Tick); ok {
		if m.flash.Next(t) {
			return m, m.backgroundBuilder(func() tea.Cmd { return flashTick(t) })
		}
		return m, nil
	}
	was := m.focusName()
	next, cmd := m.updateModel(msg)
	nm, ok := next.(Model)
	if !ok {
		return next, cmd
	}
	nm.refreshContentTags()
	if tick, ok := nm.flash.Moved(was, nm.focusName()); ok {
		return nm, tea.Batch(cmd, nm.backgroundBuilder(func() tea.Cmd { return flashTick(tick) }))
	}
	return nm, cmd
}

// focusName is the pane that has the keyboard, or "" while a dialog does.
func (m Model) focusName() string {
	if m.overlay != overlayNone {
		return ""
	}
	return [...]string{paneAccounts: "accounts", paneMessages: "messages", paneContent: "content"}[m.focused]
}

func (m *Model) flashing() bool {
	return m.flash.On() && m.overlay == overlayNone && !m.styles.PlainUI
}

// flashStyle is the row style s during the flash.
func (m *Model) flashStyle(s lipgloss.Style) lipgloss.Style {
	t := m.styles.Theme
	bg, ink, ok := m.flash.Colors(string(terminalColorAsColor(s.GetBackground())), string(t.BorderFocus), string(t.Fg))
	if !ok {
		return s
	}
	return s.Background(lipgloss.Color(bg)).Foreground(lipgloss.Color(ink))
}

// flashRows flashes the selected row of the focused pane. View works on its
// own copy of the model, so the styles are back on the next frame.
func (m *Model) flashRows() {
	if !m.flashing() {
		return
	}
	switch m.focused {
	case paneMessages:
		m.styles.ArticleSelected = m.flashStyle(m.styles.ArticleSelected)
	case paneContent:
		m.styles.ContentFocusLine = m.flashStyle(m.styles.ContentFocusLine)
	}
}

// flashHeader reports whether the title has to flash because the focused pane
// shows no selected row.
func (m *Model) flashHeader(p pane) bool {
	if !m.flashing() {
		return false
	}
	switch p {
	case paneAccounts:
		return len(m.sidebarRows) == 0
	case paneMessages:
		rows := m.activeMessageRowCount()
		if m.selectedDraftsMailbox() {
			rows = len(m.drafts)
		}
		return rows == 0 || m.messageCursor < 0
	}
	return !m.cfg.Display.FocusLine || m.contentFocusPending || m.contentLineCount == 0
}

package ui

import (
	"strings"
	"testing"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/x/ansi"
)

var altM = tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'m'}, Alt: true}

func maximizeTestModel(t *testing.T) Model {
	t.Helper()
	m, _ := newMailboxListModel(7, 40)
	m.messages[2].BodyText = strings.Repeat("a line of the message body\n", 200)
	m.applyFilter()
	next, _ := m.Update(tea.WindowSizeMsg{Width: 120, Height: 40})
	m = next.(Model)
	m.messageCursor = 2
	m.focused = paneContent
	m.setViewportForCurrentRow()
	return m
}

func keyed(m Model, key tea.KeyMsg) Model {
	next, _ := pressKey(m, key)
	return next
}

// Alt+M gives the open message the whole window and keeps reading keys,
// scroll position and the list selection; Alt+M or Esc brings the panes back.
func TestReaderMaximizeFillsWindowAndRestores(t *testing.T) {
	m := maximizeTestModel(t)
	narrow := m.viewport.Width
	if !strings.Contains(ansi.Strip(m.View()), "msg 5") {
		t.Fatal("the message list should be visible before maximizing")
	}

	m = keyed(m, altM)
	if !m.readerMaximized || m.focused != paneContent {
		t.Fatalf("maximized=%v focus=%v", m.readerMaximized, m.focused)
	}
	if m.viewport.Width <= narrow || m.viewport.Width != m.contentBodyWidth() || m.contentPaneContentWidth() != m.width-2 {
		t.Fatalf("reader width %d (was %d), content width %d of %d", m.viewport.Width, narrow, m.contentPaneContentWidth(), m.width)
	}
	view := ansi.Strip(m.View())
	if strings.Contains(view, "msg 5") || strings.Contains(view, "INBOX") {
		t.Fatalf("list or folders still drawn while maximized:\n%s", view)
	}
	if got := strings.Count(view, "\n") + 1; got != m.height {
		t.Fatalf("maximized view is %d rows, want %d", got, m.height)
	}

	// Reading keys still work, and Alt+M restores without losing the place.
	for range 5 {
		m = keyed(m, tea.KeyMsg{Type: tea.KeyDown})
	}
	m = keyed(m, altM)
	if m.readerMaximized || m.focused != paneContent || m.messageCursor != 2 || m.viewport.Width != narrow {
		t.Fatalf("restore: maximized=%v focus=%v cursor=%d width=%d", m.readerMaximized, m.focused, m.messageCursor, m.viewport.Width)
	}
	if !strings.Contains(ansi.Strip(m.View()), "msg 5") {
		t.Fatal("the message list should be back after restoring")
	}

	// Esc leaves the reader as usual, which also restores the panes.
	m = keyed(m, altM)
	m = keyed(m, tea.KeyMsg{Type: tea.KeyEsc})
	if m.readerMaximized || m.focused == paneContent || m.messageCursor != 2 {
		t.Fatalf("esc: maximized=%v focus=%v cursor=%d", m.readerMaximized, m.focused, m.messageCursor)
	}
}

func TestReaderMaximizeNeedsAnOpenMessage(t *testing.T) {
	m := maximizeTestModel(t)
	m.contentMessageID = 0
	m = keyed(m, altM)
	if m.readerMaximized {
		t.Fatal("maximized with no message open")
	}
	m = maximizeTestModel(t)
	m.focused = paneAccounts
	if m = keyed(m, altM); m.readerMaximized {
		t.Fatal("Alt+M in the folder pane should do nothing")
	}
}

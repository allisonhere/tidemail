package ui

import (
	"strings"
	"testing"

	tea "github.com/charmbracelet/bubbletea"
)

func pressDraftKey(t *testing.T, m Model, k tea.KeyMsg) Model {
	t.Helper()
	next, _ := m.Update(k)
	return next.(Model)
}

// Moving the cursor to the preview pane only lets you read a draft; it must never open the editor.
func TestMovingToThePreviewPaneDoesNotOpenTheDraftInCompose(t *testing.T) {
	for name, key := range map[string]tea.KeyMsg{
		"right arrow": {Type: tea.KeyRight},
		"tab":         {Type: tea.KeyTab},
	} {
		m := draftsPreviewModel(t)
		m.setViewportForCurrentRow()
		m = pressDraftKey(t, m, key)
		if m.overlay == overlayCompose {
			t.Fatalf("%s: moving to the preview pane opened compose", name)
		}
		if m.focused != paneContent {
			t.Fatalf("%s: focus = %v, want the preview pane", name, m.focused)
		}
		if body := contentText(m); body == "" {
			t.Fatalf("%s: the draft is not shown in the preview pane", name)
		}
	}
}

// Enter and c are what start editing a draft, from the list and from the preview pane.
func TestEnterAndCOpenTheDraftUnderTheCursor(t *testing.T) {
	enter := tea.KeyMsg{Type: tea.KeyEnter}
	c := tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'c'}}
	for name, tc := range map[string]struct {
		focus pane
		key   tea.KeyMsg
	}{
		"enter in the list":    {paneMessages, enter},
		"c in the list":        {paneMessages, c},
		"enter in the preview": {paneContent, enter},
		"c in the preview":     {paneContent, c},
	} {
		m := draftsPreviewModel(t)
		m.setViewportForCurrentRow()
		m.messageCursor = 1 // the second draft, so a wrong index would show
		m.focused = tc.focus
		m = pressDraftKey(t, m, tc.key)
		if m.overlay != overlayCompose {
			t.Fatalf("%s: compose did not open", name)
		}
		if got := m.compose.bodyInput.Value(); got != "body of the second draft" {
			t.Fatalf("%s: compose holds %q, want the draft under the cursor", name, got)
		}
		if m.focused != paneMessages {
			t.Fatalf("%s: focus after opening = %v, want the message list", name, m.focused)
		}
	}
}

// Outside Drafts, and from the sidebar, c still starts a new message.
func TestCStillComposesANewMessageWhenNoDraftIsSelected(t *testing.T) {
	m := draftsPreviewModel(t)
	m.focused = paneAccounts
	m = pressDraftKey(t, m, tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'c'}})
	if m.overlay != overlayCompose || strings.Contains(m.compose.bodyInput.Value(), "draft") || m.compose.subjectInput.Value() != "" {
		t.Fatalf("c from the sidebar should open a new message, got overlay=%v subject=%q body=%q",
			m.overlay, m.compose.subjectInput.Value(), m.compose.bodyInput.Value())
	}
}

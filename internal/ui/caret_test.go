package ui

import (
	"fmt"
	"strings"
	"testing"

	"github.com/charmbracelet/lipgloss"
	"github.com/charmbracelet/x/ansi"
	"github.com/muesli/termenv"
)

// caretAt returns the screen cell recorded for the latest frame.
func caretAt(t *testing.T) (row, col int) {
	t.Helper()
	cell := caretCell.Load()
	if cell == 0 {
		t.Fatal("frame recorded no caret")
	}
	return int(cell>>32) - 1, int(cell&0xffffffff) - 1
}

// The terminal cursor must sit on the drawn cursor block so an input method
// shows its uncommitted text there (#293), in both Subject and the body.
func TestComposeCaretTracksDrawnCursor(t *testing.T) {
	preserveComposeEditorState(t)
	prev := lipgloss.ColorProfile()
	t.Cleanup(func() { lipgloss.SetColorProfile(prev) })
	for _, profile := range []termenv.Profile{termenv.TrueColor, termenv.ANSI256, termenv.ANSI} {
		lipgloss.SetColorProfile(profile)
		for _, field := range []string{"subject", "body"} {
			t.Run(fmt.Sprint(profile, field), func(t *testing.T) {
				m := composeEventModel(100, 30, false)
				m.compose.bodyInput.SetValue("きょうは")
				if field == "subject" {
					m.compose.bodyInput.Blur()
					m.compose.focusedField = composeFieldSubject
					m.compose.subjectInput.Focus()
					m.compose.subjectInput.SetValue("今日 kyou")
				}
				view := m.View()
				if strings.Contains(view, caretMarker) {
					t.Fatal("caret marker leaked into the frame")
				}
				row, col := caretAt(t)
				line := ansi.Strip(strings.Split(view, "\n")[row])
				want := map[string]string{"subject": "今日 kyou", "body": "きょうは"}[field]
				if got := ansi.Cut(line, col-ansi.StringWidth(want), col); got != want {
					t.Fatalf("caret at row %d col %d follows %q, want %q", row, col, got, want)
				}
				frame := []byte(ansi.CursorHomePosition + "frame")
				if got, wantSeq := string(caretSuffix(frame)), ansi.CursorPosition(col+1, row+1); got != wantSeq {
					t.Fatalf("suffix %q, want %q", got, wantSeq)
				}
				if caretSuffix([]byte("\x1b[?1049l")) != nil {
					t.Fatal("non-frame write moved the cursor")
				}
			})
		}
	}

	m := composeEventModel(100, 30, false)
	m.overlay = overlayNone
	_ = m.View()
	if caretCell.Load() != 0 || caretSuffix([]byte(ansi.CursorHomePosition)) != nil {
		t.Fatal("frame without a text field kept a caret")
	}
}

package ui

import (
	"errors"
	"fmt"
	"testing"

	tea "github.com/charmbracelet/bubbletea"

	"github.com/allisonhere/tidemail/internal/config"
)

// collectMsgTypes runs cmd and any batch it returns, and lists the types of
// the messages produced.
func collectMsgTypes(cmd tea.Cmd) []string {
	if cmd == nil {
		return nil
	}
	msg := cmd()
	if batch, ok := msg.(tea.BatchMsg); ok {
		var out []string
		for _, c := range batch {
			out = append(out, collectMsgTypes(c)...)
		}
		return out
	}
	return []string{fmt.Sprintf("%T", msg)}
}

func hasType(types []string, want string) bool {
	for _, t := range types {
		if t == want {
			return true
		}
	}
	return false
}

const enableMouseType = "tea.enableMouseCellMotionMsg"

// After a password command prompts on the terminal, Bubble Tea takes the
// terminal back with mouse reporting off; the model must turn it back on when
// mouse support is enabled (#244), and still handle the command's result.
func TestTerminalHandoffRestoresMouse(t *testing.T) {
	for _, mouse := range []bool{true, false} {
		t.Run(fmt.Sprintf("mouse=%v", mouse), func(t *testing.T) {
			cfg := config.Config{Display: config.DefaultConfig().Display}
			cfg.Display.MouseSupport = mouse
			m := NewModel(nil, cfg, "", false)
			m.width, m.height = 100, 40
			m.accountManager.busy = true

			callback := afterTerminalHandoff(func(err error) tea.Msg { return AccountTestedMsg{Err: err} })
			next, cmd := m.Update(callback(errors.New("password command failed")))
			m = next.(Model)

			if got := hasType(collectMsgTypes(cmd), enableMouseType); got != mouse {
				t.Fatalf("mouse re-enabled = %v, want %v", got, mouse)
			}
			if m.accountManager.busy {
				t.Fatal("the wrapped AccountTestedMsg was not handled")
			}
		})
	}
}

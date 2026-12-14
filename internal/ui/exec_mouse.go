package ui

import (
	tea "github.com/charmbracelet/bubbletea"
)

// terminalReturnedMsg carries the result of a program that ran with the
// terminal handed over (tea.Exec, tea.ExecProcess) back to the model.
//
// Bubble Tea turns mouse reporting off when it releases the terminal and does
// not turn it back on when it takes the terminal back, so after a password
// command prompt, an external program or a plugin's terminal app, clicks and
// the wheel stopped working until mouse support was toggled in Settings. The
// model re-enables it on this message, then handles msg as usual.
type terminalReturnedMsg struct{ msg tea.Msg }

// afterTerminalHandoff wraps the callback of a tea.Exec or tea.ExecProcess so
// its result arrives as a terminalReturnedMsg.
func afterTerminalHandoff(fn tea.ExecCallback) tea.ExecCallback {
	return func(err error) tea.Msg {
		var msg tea.Msg
		if fn != nil {
			msg = fn(err)
		}
		return terminalReturnedMsg{msg: msg}
	}
}

// handleTerminalReturned puts mouse reporting back when mouse support is on,
// then passes the wrapped result on.
func (m Model) handleTerminalReturned(msg terminalReturnedMsg) (tea.Model, tea.Cmd) {
	var restore tea.Cmd
	if m.cfg.Display.MouseSupport {
		restore = tea.EnableMouseCellMotion
	}
	if msg.msg == nil {
		return m, restore
	}
	next, cmd := m.Update(msg.msg)
	return next, tea.Batch(restore, cmd)
}

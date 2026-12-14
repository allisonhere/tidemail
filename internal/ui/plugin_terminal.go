package ui

import (
	tea "github.com/charmbracelet/bubbletea"

	"github.com/allisonhere/tidemail/internal/plugin"
)

// Terminal hand-over (ui.terminal). The plugin's terminal_command runs on the
// real terminal while TideMail's interface is suspended (tea.ExecProcess), the
// same mechanism the TideContacts launcher uses. Because TideMail cannot
// filter or limit that program, the user approves it first, once, and the
// approval is bound to a fingerprint of the program: a changed program asks
// again, and the approval can be revoked from the plugin's settings.

// pluginTerminalClosedMsg reports that a terminal program has exited.
type pluginTerminalClosedMsg struct {
	PluginID string
	Err      error
}

// startPluginTerminal launches a plugin's terminal program, asking for the
// user's approval first unless this exact program was approved before.
func (m Model) startPluginTerminal(pluginID string) (tea.Model, tea.Cmd) {
	fp, err := m.plugins.manager.TerminalFingerprint(pluginID)
	if err != nil {
		m.setStatus(m.displayPluginError(err), true)
		return m, m.clearStatusCmd()
	}
	if m.cfg.PluginTerminalConsent(pluginID) == fp {
		return m.runPluginTerminal(pluginID, fp)
	}
	command := ""
	if p, ok := m.plugins.manager.Plugin(pluginID); ok {
		command = p.Manifest.TerminalCommand
	}
	m.confirmPluginAction(pluginConfirmAction{
		kind: trustTerminal, pluginID: pluginID, label: m.pluginDisplayName(pluginID),
		command: command, fingerprint: fp,
	})
	return m, nil
}

// approveAndRunTerminal records the user's approval and launches the program.
func (m Model) approveAndRunTerminal(a pluginConfirmAction) (tea.Model, tea.Cmd) {
	previous := m.cfg
	m.cfg.SetPluginTerminalConsent(a.pluginID, a.fingerprint)
	if err := m.saveConfig(); err != nil {
		// The user did approve this launch; just do not remember it.
		m.cfg = previous
		m.setStatus("could not save the approval; you will be asked again", true)
	}
	return m.runPluginTerminal(a.pluginID, a.fingerprint)
}

// runPluginTerminal starts the program. The fingerprint is checked once more
// immediately before launch, so a program swapped after the approval prompt
// does not run on the old approval.
func (m Model) runPluginTerminal(pluginID, approved string) (tea.Model, tea.Cmd) {
	if now, err := m.plugins.manager.TerminalFingerprint(pluginID); err != nil || now != approved {
		m.setStatus(m.pluginDisplayName(pluginID)+"'s terminal program changed; try again", true)
		return m, m.clearStatusCmd()
	}
	cmd, err := m.plugins.manager.TerminalCommand(pluginID)
	if err != nil {
		m.setStatus(m.displayPluginError(err), true)
		return m, m.clearStatusCmd()
	}
	return m, tea.ExecProcess(cmd, afterTerminalHandoff(func(err error) tea.Msg {
		return pluginTerminalClosedMsg{PluginID: pluginID, Err: err}
	}))
}

// handlePluginTerminalClosed reports how the program ended and puts TideMail's
// terminal colors back, in case the program changed them.
func (m Model) handlePluginTerminalClosed(msg pluginTerminalClosedMsg) (tea.Model, tea.Cmd) {
	if msg.Err != nil {
		m.setStatus(m.displayPluginError(msg.Err), true)
	} else {
		m.setStatus(m.pluginDisplayName(msg.PluginID)+" closed", false)
	}
	return m, tea.Batch(m.clearStatusCmd(), m.termColorsCmd(m.styles.Theme.Fg, m.styles.Theme.Bg))
}

// pluginTerminalApproved reports whether the plugin's terminal program is
// approved to run (and so can be revoked).
func (m Model) pluginTerminalApproved(pluginID string) bool {
	p, ok := m.plugins.manager.Plugin(pluginID)
	return ok && p.Manifest.HasCapability(plugin.CapabilityTerminal) && m.cfg.PluginTerminalConsent(pluginID) != ""
}

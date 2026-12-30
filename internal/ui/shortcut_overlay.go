package ui

import (
	tea "github.com/charmbracelet/bubbletea"
)

// openShortcuts opens the shortcut editor over origin, which it returns to.
func (m Model) openShortcuts(origin overlayMode) (tea.Model, tea.Cmd) {
	m.shortcutEditor = newShortcutEditor(m.shortcutList(), newManagerChrome(100, m.styles.Theme, m.styles.PlainUI), origin)
	m.overlay = overlayShortcuts
	return m, reportHeldKeys(true)
}

// updateShortcuts passes a message to the shortcut editor and does what it asks:
// saving puts the new keys into effect at once.
func (m Model) updateShortcuts(msg tea.Msg) (tea.Model, tea.Cmd) {
	m.shortcutEditor.width, m.shortcutEditor.height = m.width, m.height
	editor, cmd := m.shortcutEditor.Update(msg)
	if editor.save {
		editor.save = false
		before := m.cfg.Keys
		m.cfg.Keys = overridesOf(editor.all)
		if err := m.saveConfig(); err != nil {
			m.cfg.Keys = before
			editor.done = false
			editor.toast = "Couldn't save: " + err.Error()
		} else {
			m.applyShortcuts()
			// Drawn mail and forms name keys ("press i to load").
			m.setStyles(m.styles)
			editor.saved = editor.allKeys()
			editor.toast = "Saved. Your shortcuts work now."
		}
	}
	m.shortcutEditor = editor
	if editor.done {
		m.overlay = editor.origin
		m.shortcutEditor = shortcutEditor{}
		return m, tea.Batch(cmd, reportHeldKeys(false))
	}
	return m, cmd
}

func (m Model) renderShortcuts() string {
	editor := m.shortcutEditor
	editor.width, editor.height = m.width, m.height
	return editor.box()
}

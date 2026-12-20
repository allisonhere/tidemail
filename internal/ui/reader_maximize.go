package ui

// Full-screen reading. Alt+M, as in compose, gives the open message the whole
// window: the accounts and messages panes are hidden and the reading pane
// takes their space, with every reading key unchanged. Alt+M again, or Esc,
// brings back the three panes as they were. Like compose's, it lasts only for
// the session.

// toggleReaderMaximized maximizes the reading pane, or restores the panes. It
// needs an open message.
func (m Model) toggleReaderMaximized() (Model, bool) {
	if m.readerMaximized {
		m.setReaderMaximized(false)
		return m, true
	}
	if m.contentMessageID == 0 {
		return m, false
	}
	m.setReaderMaximized(true)
	m.setStatus("reading full screen · "+m.keyHint(m.keys.MaximizeReader)+" or "+m.keyHint(m.keys.Back)+" restores", false)
	return m, true
}

// setReaderMaximized switches the layout and rewraps the message for the new
// width, keeping the reading position.
func (m *Model) setReaderMaximized(on bool) {
	if m.readerMaximized == on {
		return
	}
	m.readerMaximized = on
	if on {
		m.focused = paneContent
	}
	if m.readerPanes != nil {
		m.readerPanes.valid = false
	}
	offset := m.viewport.YOffset
	m.refreshContentAfterPaneResize()
	m.viewport.SetYOffset(offset)
}

// leaveReaderMaximizedIfDone restores the panes once full-screen reading has
// nothing to show: focus left the reading pane (Esc, Tab), or the message
// went away.
func (m *Model) leaveReaderMaximizedIfDone() {
	if m.readerMaximized && (m.focused != paneContent || m.contentMessageID == 0) {
		m.setReaderMaximized(false)
	}
}

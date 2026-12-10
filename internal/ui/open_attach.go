package ui

import (
	"fmt"
	"strings"
	"unicode"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"

	"github.com/allisonhere/tidemail/internal/attachopen"
	"github.com/allisonhere/tidemail/internal/db"
)

// Opening one attachment with the system's default application, without
// choosing a folder to save it in. The file is staged in a private temporary
// directory that is removed when TideMail exits (internal/attachopen).
//
// Security rules, in order:
//   - mail that is encrypted is never opened this way: its attachments would be
//     written to disk in the clear, which TideMail promises not to do;
//   - only ordinary document, image and media types open straight away; programs,
//     macros, web pages, archives, unfamiliar types and files that look disguised
//     ask first, with a warning, and only "y" confirms.

type openAttachPhase int

const (
	openAttachIdle openAttachPhase = iota
	openAttachPick
	openAttachLoading
	openAttachConfirm
)

type openAttachState struct {
	atts    []db.Attachment
	cursor  int
	phase   openAttachPhase
	pending db.Attachment
	data    []byte
	assess  attachopen.Assessment
}

type openAttachLoadedMsg struct {
	att  db.Attachment
	data []byte
	err  error
}

type attachOpenedMsg struct {
	name string
	err  error
}

// revealName shows hidden characters in a file name as \uXXXX, so a name that
// disguises its type is visible as what it is.
func revealName(name string) string {
	var b strings.Builder
	for _, r := range name {
		if unicode.Is(unicode.Cf, r) || unicode.IsControl(r) || r == '\u2028' || r == '\u2029' {
			fmt.Fprintf(&b, "\\u%04X", r)
			continue
		}
		b.WriteRune(r)
	}
	return b.String()
}

// openBlockedByEncryption reports an attachment of mail that is encrypted, or
// that the user decrypted in memory: opening it would put plaintext on disk.
// When it cannot tell, it refuses.
func (m Model) openBlockedByEncryption(a db.Attachment) bool {
	id := a.MessageID
	if id == 0 {
		id = m.contentMessageID
	}
	if m.pgp.entries[id] != nil {
		return true
	}
	if m.db == nil || id == 0 {
		return true
	}
	msg, err := m.db.GetMessage(id)
	if err != nil {
		return true
	}
	atts, err := m.db.GetAttachmentsMeta(id)
	if err != nil {
		return true
	}
	types := make([]string, len(atts))
	for i, att := range atts {
		types[i] = att.ContentType
	}
	return attachopen.LooksEncrypted(msg.BodyText, types)
}

// startOpenAttachment opens the picker for the current message's attachments,
// or goes straight on when there is only one.
func (m Model) startOpenAttachment() (tea.Model, tea.Cmd) {
	atts := m.contentAttachments
	if m.contentMessageID == 0 || len(atts) == 0 {
		m.setStatus("no attachments to open", false)
		return m, m.clearStatusCmd()
	}
	m.openAttach = openAttachState{atts: atts}
	if len(atts) == 1 {
		return m.beginOpenAttachment(atts[0])
	}
	m.openAttach.phase = openAttachPick
	m.overlay = overlayOpenAttach
	return m, nil
}

// beginOpenAttachment refuses encrypted mail, then loads the file's contents.
func (m Model) beginOpenAttachment(a db.Attachment) (tea.Model, tea.Cmd) {
	if m.openBlockedByEncryption(a) {
		m.overlay = overlayNone
		m.openAttach = openAttachState{}
		m.setStatus("Not opened: this message is encrypted, and opening an attachment would write it to disk unprotected", true)
		return m, m.clearStatusCmd()
	}
	m.openAttach.pending = a
	m.openAttach.phase = openAttachLoading
	database := m.db
	return m, func() tea.Msg {
		data := a.Data
		if len(data) == 0 && database != nil && a.ID != 0 {
			var err error
			if data, err = database.GetAttachmentData(a.ID); err != nil {
				return openAttachLoadedMsg{att: a, err: err}
			}
		}
		if len(data) == 0 {
			return openAttachLoadedMsg{att: a, err: fmt.Errorf("its contents are not downloaded yet; open the message again to fetch it")}
		}
		return openAttachLoadedMsg{att: a, data: data}
	}
}

func (m Model) handleOpenAttachLoaded(msg openAttachLoadedMsg) (tea.Model, tea.Cmd) {
	st := &m.openAttach
	if st.phase != openAttachLoading || st.pending.ID != msg.att.ID || st.pending.Filename != msg.att.Filename {
		return m, nil // cancelled or superseded
	}
	if msg.err != nil {
		m.overlay = overlayNone
		m.openAttach = openAttachState{}
		m.setStatus("could not open "+sanitizePluginLine(revealName(msg.att.Filename))+": "+msg.err.Error(), true)
		return m, m.clearStatusCmd()
	}
	st.assess = attachopen.Assess(msg.att.Filename, msg.att.ContentType, msg.data)
	if st.assess.Ask() {
		st.data, st.phase = msg.data, openAttachConfirm
		m.overlay = overlayOpenAttach
		return m, nil
	}
	m.overlay = overlayNone
	name := msg.att.Filename
	m.openAttach = openAttachState{}
	return m, openAttachmentCmd(name, msg.data)
}

func openAttachmentCmd(name string, data []byte) tea.Cmd {
	return func() tea.Msg {
		_, err := attachopen.Open(name, data)
		return attachOpenedMsg{name: name, err: err}
	}
}

func (m Model) handleAttachOpened(msg attachOpenedMsg) (tea.Model, tea.Cmd) {
	name := sanitizePluginLine(revealName(msg.name))
	if msg.err != nil {
		m.setStatus("could not open "+name+": "+msg.err.Error(), true)
	} else {
		m.setStatus("opened "+name+" (the temporary copy is deleted when TideMail closes)", false)
	}
	return m, m.clearStatusCmd()
}

func (m Model) handleOpenAttachKey(key tea.KeyMsg) (tea.Model, tea.Cmd) {
	st := &m.openAttach
	switch st.phase {
	case openAttachConfirm:
		// Only an explicit "y" opens a file that was flagged. Enter, Space and
		// Esc all decline, so a stray key cannot approve it.
		if key.String() == "y" {
			name, data := st.pending.Filename, st.data
			m.overlay = overlayNone
			m.openAttach = openAttachState{}
			return m, openAttachmentCmd(name, data)
		}
		m.overlay = overlayNone
		m.openAttach = openAttachState{}
		return m, nil
	case openAttachLoading:
		if keyMatches(key, m.keys.Cancel) {
			m.overlay = overlayNone
			m.openAttach = openAttachState{}
		}
		return m, nil
	}
	switch {
	case keyMatches(key, m.keys.Cancel):
		m.overlay = overlayNone
		m.openAttach = openAttachState{}
	case keyMatches(key, m.keys.Up):
		st.cursor = max(0, st.cursor-1)
	case keyMatches(key, m.keys.Down):
		st.cursor = min(len(st.atts)-1, st.cursor+1)
	case keyMatches(key, m.keys.Confirm):
		if st.cursor >= 0 && st.cursor < len(st.atts) {
			return m.beginOpenAttachment(st.atts[st.cursor])
		}
	}
	return m, nil
}

func (m Model) renderOpenAttach(width, height int, chrome managerChrome) string {
	st := m.openAttach
	bg := chrome.baseBg
	if st.phase == openAttachConfirm || st.phase == openAttachLoading {
		a := st.pending
		var b strings.Builder
		if st.phase == openAttachLoading {
			b.WriteString("Loading " + revealName(a.Filename) + "…")
			return padBlock(wrapBodyBlock(b.String(), width, chrome), max(1, height-3), width, bg)
		}
		b.WriteString("Open this file?\n\n")
		b.WriteString("  " + revealName(a.Filename) + "\n")
		fmt.Fprintf(&b, "  %s · %s\n\n", a.ContentType, formatFileSize(int64(len(st.data))))
		b.WriteString("Warning: " + st.assess.Warning + "\n\n")
		b.WriteString("It is saved to a private temporary folder and opened with your default application. TideMail deletes it when it closes.\n\n")
		b.WriteString("y  open anyway        any other key  cancel")
		return padBlock(wrapBodyBlock(b.String(), width, chrome), max(1, height-3), width, bg)
	}
	labelW := max(1, width-2)
	rows := []string{lipgloss.NewStyle().Background(bg).Width(width).Render("")}
	for i, a := range st.atts {
		fg := chrome.text
		text := fmt.Sprintf(" %s %s  %s", fileTypeIcon(a.Filename, a.ContentType), truncate(revealName(a.Filename), max(1, labelW-18)), formatFileSize(a.Size))
		if a.Inline {
			text += "  (inline)"
		}
		cell := lipgloss.NewStyle().Background(bg).Foreground(fg).Render(text)
		rows = append(rows, listRowHit(i, st.cursor, softRail(chrome, i == st.cursor, bg)+padStyled(cell, labelW, bg)))
	}
	return padBlock(rows, max(1, height-3), width, bg)
}

func (m Model) openAttachHints(width int, chrome managerChrome) string {
	switch m.openAttach.phase {
	case openAttachConfirm:
		return renderSoftHints(width, chrome, "y", "open anyway", "any other key", "cancel")
	case openAttachLoading:
		return renderSoftHints(width, chrome, "esc", "cancel")
	}
	return renderSoftHints(width, chrome, "↑↓", "choose", "enter", "open", "esc", "cancel")
}

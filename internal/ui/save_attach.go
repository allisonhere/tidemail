package ui

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/allisonhere/tidemail/internal/config"
	"github.com/allisonhere/tidemail/internal/db"
	"github.com/allisonhere/tidemail/internal/filename"
	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"
)

// saveAttachPickerKind says what the shared folder-browser picker is for,
// since the same overlay (m.saveAttachPicker) is reused to save different
// things — attachments, the in-app log, or a whole message — by branching
// Confirm on it rather than duplicating the browser.
type saveAttachPickerKind int

const (
	saveAttachKindAttachments saveAttachPickerKind = iota
	saveAttachKindLogs
	saveAttachKindMessage
)

// closeSaveAttachPicker closes the picker, returning to the source view when
// a message save started there.
func (m *Model) closeSaveAttachPicker() {
	m.saveAttachPicker.active = false
	m.overlay = overlayNone
	if m.saveAttachPickerKind == saveAttachKindMessage && m.saveMessage.fromSource && m.source.raw != "" {
		m.overlay = overlaySource
	}
	m.saveMessage = saveMessageState{}
}

// saveToPickerFolder closes the picker and saves what it was opened for into
// its current folder.
func (m Model) saveToPickerFolder() (tea.Model, tea.Cmd) {
	message := m.saveMessage
	m.closeSaveAttachPicker()
	dir := m.saveAttachPicker.currentDir
	switch m.saveAttachPickerKind {
	case saveAttachKindLogs:
		return m, saveLogsCmdTo(logBufferPlainText(m.logBuffer), dir)
	case saveAttachKindMessage:
		return m, saveMessageCmdTo(message, dir)
	}
	return m, saveAttachmentsCmdTo(m.db, m.contentAttachments, dir)
}

func (m *Model) openSaveAttachPicker(dir string) error {
	fe, err := listDirEntries(dir, m.saveAttachPicker.showHidden)
	if err != nil {
		return err
	}

	// Prepend "select this folder" entry above the parent-dir entry.
	fe = append([]fileEntry{{name: "✓ select this folder"}}, fe...)

	m.saveAttachPicker.currentDir = dir
	m.saveAttachPicker.entries = fe
	m.saveAttachPicker.cursor = 0
	m.saveAttachPicker.active = true
	return nil
}

func (m *Model) saveAttachPickerUp() {
	if m.saveAttachPicker.cursor > 0 {
		m.saveAttachPicker.cursor--
	}
}

func (m *Model) saveAttachPickerDown() {
	if m.saveAttachPicker.cursor < len(m.saveAttachPicker.entries)-1 {
		m.saveAttachPicker.cursor++
	}
}

func (m *Model) saveAttachPickerEnterDir() {
	if m.saveAttachPicker.cursor < 0 || m.saveAttachPicker.cursor >= len(m.saveAttachPicker.entries) {
		return
	}
	entry := m.saveAttachPicker.entries[m.saveAttachPicker.cursor]
	if entry.name == ".." {
		parent := filepath.Dir(m.saveAttachPicker.currentDir)
		m.openSaveAttachPicker(parent) //nolint:errcheck // retain the current directory on failure
		return
	}
	if entry.isDir {
		sub := filepath.Join(m.saveAttachPicker.currentDir, entry.name)
		m.openSaveAttachPicker(sub) //nolint:errcheck // retain the current directory on failure
		return
	}
}

func (m *Model) saveAttachPickerUpDir() {
	parent := filepath.Dir(m.saveAttachPicker.currentDir)
	if parent == m.saveAttachPicker.currentDir {
		m.closeSaveAttachPicker()
		return
	}
	m.openSaveAttachPicker(parent) //nolint:errcheck // retain the current directory on failure
}

func (m Model) handleSaveAttachPicker(msg tea.KeyMsg) (tea.Model, tea.Cmd) {
	switch {
	case keyMatches(msg, m.keys.Cancel):
		m.closeSaveAttachPicker()
		return m, nil

	case keyMatches(msg, m.keys.Up):
		m.saveAttachPickerUp()
		return m, nil

	case keyMatches(msg, m.keys.Down):
		m.saveAttachPickerDown()
		return m, nil

	case keyMatches(msg, m.keys.Confirm):
		if m.saveAttachPicker.cursor < 0 || m.saveAttachPicker.cursor >= len(m.saveAttachPicker.entries) {
			m.closeSaveAttachPicker()
			return m, nil
		}
		entry := m.saveAttachPicker.entries[m.saveAttachPicker.cursor]
		if entry.isDir {
			m.saveAttachPickerEnterDir()
			return m, nil
		}
		// "select this folder" entry or a file — choose current directory
		return m.saveToPickerFolder()

	case keyMatches(msg, m.keys.Left), keyMatches(msg, m.keys.Back):
		m.saveAttachPickerUpDir()
		return m, nil

	case msg.String() == ".":
		m.saveAttachPicker.showHidden = !m.saveAttachPicker.showHidden
		m.openSaveAttachPicker(m.saveAttachPicker.currentDir) //nolint:errcheck // retain the current listing on failure
		return m, nil

	default:
		// Single-key quick-jump: press a letter to jump to first entry starting with it
		if k := msg.String(); len(k) == 1 && (k >= "a" && k <= "z" || k >= "A" && k <= "Z") {
			lower := strings.ToLower(msg.String())
			for i, e := range m.saveAttachPicker.entries {
				if strings.HasPrefix(strings.ToLower(e.name), lower) {
					m.saveAttachPicker.cursor = i
					return m, nil
				}
			}
		}
		return m, nil
	}
}

// saveAttachmentsCmdTo writes attachments to dir. The reading pane holds only
// their metadata, so each one's contents are read here, at the point of use.
// database may be nil in tests that pass fully populated attachments.
func saveAttachmentsCmdTo(database *db.DB, atts []db.Attachment, dir string) tea.Cmd {
	return func() tea.Msg {
		if err := os.MkdirAll(dir, 0o755); err != nil {
			return AttachmentsSavedMsg{Err: fmt.Errorf("create dir: %w", err)}
		}
		saved := 0
		for _, a := range atts {
			if len(a.Data) == 0 && database != nil && a.ID != 0 {
				data, err := database.GetAttachmentData(a.ID)
				if err != nil {
					return AttachmentsSavedMsg{Err: fmt.Errorf("read %s: %w", sanitizePluginLine(a.Filename), err)}
				}
				a.Data = data
			}
			if err := saveAttachmentFile(dir, a); err != nil {
				return AttachmentsSavedMsg{Err: fmt.Errorf("write %s: %w", sanitizePluginLine(a.Filename), err)}
			}
			saved++
		}
		return AttachmentsSavedMsg{Path: dir, Count: saved}
	}
}

func (m Model) renderSaveAttachPicker(width, height int, chrome managerChrome) string {
	// Current directory display
	dirStr := m.saveAttachPicker.currentDir
	if dirStr == "" {
		dirStr = "~"
	}
	dirLine := lipgloss.NewStyle().
		Background(chrome.baseBg).
		Foreground(chrome.muted).
		Width(width).
		Padding(0, 2).
		Render(clampView(dirStr, max(1, width-4), 1, chrome.baseBg))

	// Entry list — scroll within available height
	labelW := max(1, width-2) // minus the 2-cell rail
	listH := max(1, height-6)
	entries := m.saveAttachPicker.entries

	// Calculate visible range
	start := 0
	if m.saveAttachPicker.cursor >= listH {
		start = m.saveAttachPicker.cursor - listH + 1
	}
	end := min(start+listH, len(entries))
	visible := entries[start:end]

	var rows []string
	for i, e := range visible {
		idx := start + i
		selected := idx == m.saveAttachPicker.cursor

		// Selection is the accent rail; entries keep their semantic colour.
		fg := chrome.text
		var text string
		switch {
		case e.name == "✓ select this folder":
			text = e.name
			if !selected {
				fg = chrome.successFg
			}
		case e.isDir && e.name == "..":
			text = "📁 " + e.name
			fg = chrome.accent
		case e.isDir:
			text = "📁 " + e.name
			fg = chrome.accent
		default:
			text = "📄 " + e.name
		}
		if selected {
			fg = chrome.text
		}
		cell := lipgloss.NewStyle().Background(chrome.baseBg).Foreground(fg).Render(" " + text)
		cell = truncateStyled(cell, labelW, chrome.baseBg)
		rows = append(rows, listRowHit(idx, m.saveAttachPicker.cursor, softRail(chrome, selected, chrome.baseBg)+padStyled(cell, labelW, chrome.baseBg)))
	}

	// Fill remaining rows to maintain consistent height
	for len(rows) < listH {
		rows = append(rows, lipgloss.NewStyle().
			Background(chrome.baseBg).
			Width(width).
			Render(""))
	}

	body := lipgloss.JoinVertical(lipgloss.Left, rows...)

	hints := renderSoftHints(width, chrome,
		"↵", "open/confirm",
		"←", "parent",
		".", "hidden",
		"esc", "cancel",
	)

	return lipgloss.JoinVertical(lipgloss.Left, dirLine, body, hints)
}

// downloadDir is where the save pickers start and the fixed fallbacks write:
// the folder chosen in Settings, else the system's Downloads folder. Empty
// only when there is no home directory to fall back on.
func (m Model) downloadDir() string {
	return config.ResolveDownloadDir(m.cfg.DownloadDir)
}

// saveAttachmentsCmd is the fallback used when the folder picker can't open:
// a tidemail-attachments folder inside downloads, so a save still succeeds
// without asking anything.
func saveAttachmentsCmd(database *db.DB, atts []db.Attachment, downloads string) tea.Cmd {
	return func() tea.Msg {
		if downloads == "" {
			return AttachmentsSavedMsg{Err: errors.New("no downloads folder: home directory not found")}
		}
		return saveAttachmentsCmdTo(database, atts, filepath.Join(downloads, "tidemail-attachments"))()
	}
}

// saveAttachmentFile writes one attachment under its cleaned name, never
// overwriting anything (see writeNewFile).
func saveAttachmentFile(dir string, a db.Attachment) error {
	_, err := writeNewFile(dir, filename.Safe(a.Filename), a.Data, 0o644)
	return err
}

package ui

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	tea "github.com/charmbracelet/bubbletea"

	"github.com/allisonhere/tidemail/internal/db"
	"github.com/allisonhere/tidemail/internal/filename"
)

// Saving a message as an .eml file: its exact RFC 822 bytes, as Ctrl+O shows
// them, written to a folder chosen in the shared save picker. From the source
// view the bytes are already fetched; from the command palette they are
// fetched when the folder is confirmed, so nothing is held while choosing.

type saveMessageState struct {
	name       string // file name, see filename.Message
	raw        []byte // exact bytes, when already fetched
	fetch      func() ([]byte, error)
	fromSource bool // return to the source view when the picker closes
}

type messageSavedMsg struct {
	Path string
	Err  error
}

// startSaveMessage opens the save picker for msg; its source is fetched once
// a folder is chosen.
func (m Model) startSaveMessage(msg db.Message) (tea.Model, tea.Cmd) {
	if !m.canFetchSource(msg) {
		m.setStatus("This message can't be fetched from a server", true)
		return m, m.clearStatusCmd()
	}
	return m.openSaveMessagePicker(saveMessageState{
		name:  filename.Message(msg.Date, msg.Subject),
		fetch: m.messageSourceFetcher(msg),
	})
}

// saveShownSource opens the save picker for the source the source view has
// already fetched.
func (m Model) saveShownSource() (tea.Model, tea.Cmd) {
	if m.source.raw == "" {
		return m, nil
	}
	return m.openSaveMessagePicker(saveMessageState{
		name:       m.source.filename,
		raw:        []byte(m.source.raw),
		fromSource: true,
	})
}

func (m Model) openSaveMessagePicker(state saveMessageState) (tea.Model, tea.Cmd) {
	m.saveMessage = state
	m.saveAttachPickerKind = saveAttachKindMessage
	downloads := m.downloadDir()
	if downloads == "" {
		return m, saveMessageCmd(state, "")
	}
	if err := m.openSaveAttachPicker(downloads); err != nil {
		return m, saveMessageCmd(state, downloads)
	}
	m.overlay = overlaySaveAttach
	return m, nil
}

// saveMessageCmd is the fallback used when the folder picker can't open: a
// tidemail-messages folder inside downloads, so a save still succeeds
// without asking anything.
func saveMessageCmd(state saveMessageState, downloads string) tea.Cmd {
	return func() tea.Msg {
		if downloads == "" {
			return messageSavedMsg{Err: errors.New("couldn't save the message: no downloads folder: home directory not found")}
		}
		return saveMessageCmdTo(state, filepath.Join(downloads, "tidemail-messages"))()
	}
}

// saveMessageCmdTo fetches the message if needed, then writes it into dir. A
// failed fetch writes nothing.
func saveMessageCmdTo(state saveMessageState, dir string) tea.Cmd {
	return func() tea.Msg {
		raw := state.raw
		if raw == nil {
			var err error
			if raw, err = state.fetch(); err != nil {
				return messageSavedMsg{Err: err}
			}
		}
		if err := os.MkdirAll(dir, 0o755); err != nil {
			return messageSavedMsg{Err: fmt.Errorf("couldn't save the message: %w", err)}
		}
		// Mail is private, unlike most attachments a user saves to share.
		path, err := writeNewFile(dir, state.name, raw, 0o600)
		if err != nil {
			return messageSavedMsg{Err: fmt.Errorf("couldn't save the message: %w", err)}
		}
		return messageSavedMsg{Path: path}
	}
}

func (m Model) handleMessageSaved(msg messageSavedMsg) (tea.Model, tea.Cmd) {
	if msg.Err != nil {
		m.setStatus(sanitizePluginLine(msg.Err.Error()), true)
	} else {
		m.setStatus("saved message to "+msg.Path, false)
	}
	return m, m.clearStatusCmd()
}

// writeNewFile writes data to name in dir, or to "name (1).ext", "name
// (2).ext" and so on when that exists. The file is reserved atomically, so
// existing files and symlinks are never overwritten, including when two saves
// run concurrently. It returns the path written.
func writeNewFile(dir, name string, data []byte, perm os.FileMode) (string, error) {
	ext := filepath.Ext(name)
	stem := strings.TrimSuffix(name, ext)
	for n := 0; ; n++ {
		candidate := name
		if n > 0 {
			candidate = fmt.Sprintf("%s (%d)%s", stem, n, ext)
		}
		path := filepath.Join(dir, candidate)
		f, err := os.OpenFile(path, os.O_WRONLY|os.O_CREATE|os.O_EXCL, perm)
		if errors.Is(err, os.ErrExist) {
			continue
		}
		if err != nil {
			return "", err
		}
		_, writeErr := f.Write(data)
		closeErr := f.Close()
		if writeErr != nil {
			return "", writeErr
		}
		return path, closeErr
	}
}

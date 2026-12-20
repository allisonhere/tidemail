package ui

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	tea "github.com/charmbracelet/bubbletea"
)

// s in the source view saves the exact bytes shown as an .eml file in the
// chosen folder, never over an existing file, and returns to the source.
func TestSourceViewSavesExactMessageAsEml(t *testing.T) {
	downloads := t.TempDir()
	raw := "Subject: Order 12/2026\r\n\r\nbody\r\n\x00tail"
	m := Model{keys: DefaultKeys}
	m.width, m.height = 100, 40
	m.cfg.DownloadDir = downloads
	m.overlay = overlaySource
	m.source = sourceState{messageID: 7, raw: raw, filename: "2026-12-20-order-12-2026.eml"}

	if err := os.WriteFile(filepath.Join(downloads, m.source.filename), []byte("keep"), 0o600); err != nil {
		t.Fatal(err)
	}
	var saved []string
	for range 2 {
		next, cmd := m.handleSourceKey(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'s'}})
		m = next.(Model)
		if cmd != nil || m.overlay != overlaySaveAttach || m.saveAttachPickerKind != saveAttachKindMessage {
			t.Fatalf("s should open the message picker: overlay=%v kind=%v cmd=%v", m.overlay, m.saveAttachPickerKind, cmd != nil)
		}
		if view := m.renderOverlay("base"); !strings.Contains(view, "save message") {
			t.Fatalf("picker title missing:\n%s", view)
		}
		next, cmd = m.handleSaveAttachPicker(tea.KeyMsg{Type: tea.KeyEnter})
		m = next.(Model)
		if m.overlay != overlaySource {
			t.Fatalf("overlay after saving = %v, want the source view back", m.overlay)
		}
		result := cmd().(messageSavedMsg)
		if result.Err != nil {
			t.Fatal(result.Err)
		}
		saved = append(saved, filepath.Base(result.Path))
	}
	if want := []string{"2026-12-20-order-12-2026 (1).eml", "2026-12-20-order-12-2026 (2).eml"}; strings.Join(saved, "|") != strings.Join(want, "|") {
		t.Fatalf("saved as %q, want %q", saved, want)
	}
	for _, name := range saved {
		got, err := os.ReadFile(filepath.Join(downloads, name))
		if err != nil || string(got) != raw {
			t.Fatalf("%s = %q, %v; want the exact source", name, got, err)
		}
		if info, _ := os.Stat(filepath.Join(downloads, name)); info.Mode().Perm() != 0o600 {
			t.Fatalf("%s mode %v, want 0600", name, info.Mode().Perm())
		}
	}
	if got, _ := os.ReadFile(filepath.Join(downloads, m.source.filename)); string(got) != "keep" {
		t.Fatal("overwrote an existing file")
	}

	// Esc in the picker also returns to the source view and saves nothing.
	next, _ := m.handleSourceKey(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'s'}})
	m = next.(Model)
	next, cmd := m.handleSaveAttachPicker(tea.KeyMsg{Type: tea.KeyEsc})
	m = next.(Model)
	if cmd != nil || m.overlay != overlaySource || m.saveMessage.raw != nil {
		t.Fatalf("cancel: overlay=%v cmd=%v held=%d bytes", m.overlay, cmd != nil, len(m.saveMessage.raw))
	}
}

// A save started from the command palette fetches on confirm; a failed fetch
// reports the error and creates nothing.
func TestSaveMessageFetchFailureWritesNothing(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "not-yet")
	state := saveMessageState{name: "x.eml", fetch: func() ([]byte, error) {
		return nil, errors.New("couldn't fetch the message: offline")
	}}
	result := saveMessageCmdTo(state, dir)().(messageSavedMsg)
	if result.Err == nil || !strings.Contains(result.Err.Error(), "offline") {
		t.Fatalf("error = %v, want the fetch error", result.Err)
	}
	if _, err := os.Stat(dir); !os.IsNotExist(err) {
		t.Fatalf("failed fetch created output: %v", err)
	}

	state.fetch = func() ([]byte, error) { return []byte("Subject: hi\r\n\r\n"), nil }
	result = saveMessageCmdTo(state, dir)().(messageSavedMsg)
	if got, err := os.ReadFile(result.Path); result.Err != nil || err != nil || string(got) != "Subject: hi\r\n\r\n" {
		t.Fatalf("save after fetch: %+v %q %v", result, got, err)
	}
}

package ui

import (
	"strings"
	"testing"

	tea "github.com/charmbracelet/bubbletea"

	"github.com/allisonhere/tidemail/internal/config"
)

// newKeyRoutingCompose builds a compose with the body focused, one attachment,
// and an empty To — so any send attempt reports "TO is required".
func newKeyRoutingCompose(t *testing.T, vim bool) ComposeModel {
	t.Helper()
	setEditorVimMode(vim)
	t.Cleanup(func() { setEditorVimMode(false) })
	c := NewCompose(config.AccountConfig{}, nil, nil)
	c.focusedField = composeFieldBody
	c.bodyInput.SetValue("the cat sat")
	c.attachments = []attachmentFile{{Name: "file.txt", Data: []byte("x")}}
	return c
}

func composeSendAttempted(c ComposeModel) bool { return c.statusMsg == "TO is required" }

func TestComposeVimBodyCtrlDAndCtrlRBelongToTheEditor(t *testing.T) {
	c := newKeyRoutingCompose(t, true)
	// Normal mode: x deletes a character, u undoes it, ctrl+r must redo it.
	c.bodyInput.ed.StartInsert()
	c, _, _ = c.Update(tea.KeyMsg{Type: tea.KeyEsc}, DefaultKeys)
	if c.bodyInput.Mode() != "NORMAL" {
		t.Fatalf("setup mode = %q", c.bodyInput.Mode())
	}
	c, _, _ = c.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune("x")}, DefaultKeys)
	edited := c.bodyInput.Value()
	c, _, _ = c.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune("u")}, DefaultKeys)
	if c.bodyInput.Value() != "the cat sat" {
		t.Fatalf("undo left %q", c.bodyInput.Value())
	}

	c, _, closed := c.Update(tea.KeyMsg{Type: tea.KeyCtrlR}, DefaultKeys)
	if closed || len(c.attachments) != 1 {
		t.Fatalf("ctrl+r removed an attachment: %+v", c.attachments)
	}
	if c.bodyInput.Value() != edited {
		t.Fatalf("ctrl+r did not redo: %q, want %q", c.bodyInput.Value(), edited)
	}

	c, cmd, closed := c.Update(tea.KeyMsg{Type: tea.KeyCtrlD}, DefaultKeys)
	if composeSendAttempted(c) || c.busy || cmd != nil || closed {
		t.Fatalf("ctrl+d tried to send: status %q busy %v", c.statusMsg, c.busy)
	}

	c, _, _ = c.Update(tea.KeyMsg{Type: tea.KeyCtrlS}, DefaultKeys)
	if !composeSendAttempted(c) {
		t.Fatalf("ctrl+s did not send in vim mode: status %q", c.statusMsg)
	}
}

func TestComposeCtrlDSendsOutsideTheVimBody(t *testing.T) {
	// Plain editor in the body, and vim mode with a header field focused.
	plain := newKeyRoutingCompose(t, false)
	header := newKeyRoutingCompose(t, true)
	header.focusedField = composeFieldSubject
	for name, c := range map[string]ComposeModel{"plain body": plain, "vim header": header} {
		for _, k := range []tea.KeyType{tea.KeyCtrlD, tea.KeyCtrlS} {
			got, _, _ := c.Update(tea.KeyMsg{Type: k}, DefaultKeys)
			if !composeSendAttempted(got) {
				t.Fatalf("%s: %v did not send: status %q", name, k, got.statusMsg)
			}
		}
		got, _, _ := c.Update(tea.KeyMsg{Type: tea.KeyCtrlR}, DefaultKeys)
		if len(got.attachments) != 0 {
			t.Fatalf("%s: ctrl+r kept the attachment", name)
		}
	}
}

func TestComposeRemoveHintHiddenInTheVimBody(t *testing.T) {
	chrome := newManagerChrome(110, CatppuccinMocha, false)
	vim := newKeyRoutingCompose(t, true)
	if strings.Contains(plainComposeHintText(vim.composeHints(110, chrome)), "^r remove") {
		t.Fatal("vim body advertises ^r remove, but ctrl+r redoes there")
	}
	vim.focusedField = composeFieldSubject
	if !strings.Contains(plainComposeHintText(vim.composeHints(110, chrome)), "^r remove") {
		t.Fatal("header field lost the ^r remove hint")
	}
}

package ui

import (
	"time"

	tea "github.com/charmbracelet/bubbletea"

	"github.com/allisonhere/tidemail/internal/config"
)

// Seams over the system keychain, so tests never reach a real one.
var (
	keyringInUse   = config.KeyringInUse
	unlockKeyring  = config.UnlockKeyring
	keyringWaiting = config.KeyringWaiting
	keyringRefused = config.KeyringRefused
)

const keyringWaitStatus = "waiting for you to unlock your keyring…"

// keyringNoticeDelay keeps the notice off the screen when the keychain is already
// unlocked and answers at once.
const keyringNoticeDelay = 700 * time.Millisecond

// keyringNoticeMsg asks whether the keychain is still waiting for the user.
type keyringNoticeMsg struct{}

// keyringReadyMsg reports that a save waiting on the keychain can go ahead. The
// keychain may still have refused; keyringRefused tells.
type keyringReadyMsg struct{}

// afterKeyringUnlock waits off the UI loop for the user to unlock the keychain,
// then delivers next. A notice appears if that takes a moment.
func (m Model) afterKeyringUnlock(next func() tea.Msg) tea.Cmd {
	return tea.Batch(
		func() tea.Msg {
			unlockKeyring()
			return next()
		},
		m.backgroundBuilder(func() tea.Cmd {
			return tea.Tick(keyringNoticeDelay, func(time.Time) tea.Msg { return keyringNoticeMsg{} })
		}),
	)
}

func (m *Model) showKeyringNotice() {
	if !keyringWaiting() {
		return
	}
	if m.accountManager.busy {
		m.accountManager.busyMsg = "WAITING FOR YOU TO UNLOCK YOUR KEYRING..."
	}
	m.setStatus(keyringWaitStatus, false)
}

// saveSettingsSecrets saves the config after Settings closes. A new AI key may need
// the keychain unlocked first; then the save happens on keyringReadyMsg.
func (m *Model) saveSettingsSecrets(before config.AIConfig) tea.Cmd {
	ai := m.cfg.AI
	isNew := func(now, old string) bool { return now != "" && now != old }
	hasNewKey := isNew(ai.OpenAIKey, before.OpenAIKey) || isNew(ai.ClaudeKey, before.ClaudeKey) ||
		isNew(ai.GeminiKey, before.GeminiKey) || isNew(ai.CompatKey, before.CompatKey)
	if !keyringInUse() || !hasNewKey {
		_ = m.saveConfig()
		return nil
	}
	m.settingsSavePending = true
	return m.afterKeyringUnlock(func() tea.Msg { return keyringReadyMsg{} })
}

func (m *Model) finishSettingsSave() tea.Cmd {
	if !m.settingsSavePending {
		return nil
	}
	m.settingsSavePending = false
	if m.saveConfig() != nil {
		return m.clearStatusCmd()
	}
	if keyringRefused() {
		m.setStatus("keyring locked: API key saved in config.toml as plain text", true)
		return nil // stays until the next message
	}
	m.setStatus("settings saved", false)
	return m.clearStatusCmd()
}

// quit ends the program, first writing settings still waiting for the keychain.
func (m *Model) quit() tea.Cmd {
	if m.settingsSavePending {
		m.settingsSavePending = false
		_ = m.saveConfig()
	}
	return tea.Quit
}

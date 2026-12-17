package ui

import (
	"strings"
	"testing"

	tea "github.com/charmbracelet/bubbletea"

	"github.com/allisonhere/tidemail/internal/config"
)

// fakeKeychain stands in for a keychain that is locked until unlocked, and that
// the user then opens or refuses to open.
func fakeKeychain(t *testing.T, opens bool) (unlocks *int) {
	t.Helper()
	inUse, unlock, waiting, refused := keyringInUse, unlockKeyring, keyringWaiting, keyringRefused
	t.Cleanup(func() {
		keyringInUse, unlockKeyring, keyringWaiting, keyringRefused = inUse, unlock, waiting, refused
	})
	unlocks = new(int)
	keyringInUse = func() bool { return true }
	unlockKeyring = func() bool { *unlocks++; return opens }
	keyringWaiting = func() bool { return *unlocks == 0 }
	keyringRefused = func() bool { return *unlocks > 0 && !opens }
	return unlocks
}

// runUnlock runs the unlock half of afterKeyringUnlock and returns what it delivers.
func runUnlock(t *testing.T, cmd tea.Cmd) tea.Msg {
	t.Helper()
	batch, ok := cmd().(tea.BatchMsg)
	if !ok || len(batch) != 2 {
		t.Fatalf("expected the unlock and its notice, got %T", batch)
	}
	return batch[0]()
}

func TestAccountSaveWaitsForTheKeychain(t *testing.T) {
	for _, opens := range []bool{true, false} {
		m, saved, called := newIdentityModel(t, acct("Work", "imap.example.com", "me@example.com", "oldpass"))
		unlocks := fakeKeychain(t, opens)
		added := acct("Home", "imap.example.org", "me@example.org", "newpass")
		added.ID = config.NewAccountID()

		next, cmd := m.Update(AccountSavedMsg{AccountCfg: added})
		m = next.(Model)
		if *called {
			t.Fatal("saved before the keychain was unlocked")
		}
		next, _ = m.Update(keyringNoticeMsg{})
		m = next.(Model)
		if !m.accountManager.busy || !strings.Contains(m.accountManager.busyMsg, "UNLOCK YOUR KEYRING") {
			t.Fatalf("no notice while waiting: %q", m.accountManager.busyMsg)
		}

		m = runAccountPersistence(t, m, runUnlock(t, cmd))
		if *unlocks != 1 || !*called || len(saved.Accounts) != 2 {
			t.Fatalf("unlocks = %d, saved = %v with %d accounts", *unlocks, *called, len(saved.Accounts))
		}
		if told := strings.Contains(m.statusMsg, "config.toml"); told == opens {
			t.Fatalf("keychain opened = %v, status = %q", opens, m.statusMsg)
		}
	}
}

// A password command leaves nothing to save, so nothing should ask for the keychain.
func TestPasswordCommandAccountDoesNotTouchTheKeychain(t *testing.T) {
	m, _, called := newIdentityModel(t, acct("Work", "imap.example.com", "me@example.com", "oldpass"))
	unlocks := fakeKeychain(t, false)
	added := acct("Home", "imap.example.org", "me@example.org", "")
	added.ID = config.NewAccountID()
	added.PasswordCommand = "echo x"
	m = runAccountPersistence(t, m, AccountSavedMsg{AccountCfg: added})
	if *unlocks != 0 || !*called || strings.Contains(m.statusMsg, "config.toml") {
		t.Fatalf("unlocks = %d, saved = %v, status = %q", *unlocks, *called, m.statusMsg)
	}
}

func TestNewAIKeyWaitsForTheKeychain(t *testing.T) {
	m, saved, called := newIdentityModel(t, acct("Work", "imap.example.com", "me@example.com", "oldpass"))
	unlocks := fakeKeychain(t, false)
	before := m.cfg.AI

	// No new key: saved straight away.
	if cmd := m.saveSettingsSecrets(before); cmd != nil || !*called || *unlocks != 0 {
		t.Fatal("settings without a new key waited for the keychain")
	}

	*called = false
	m.cfg.AI.ClaudeKey = "sk-ant-new"
	cmd := m.saveSettingsSecrets(before)
	if *called {
		t.Fatal("saved before the keychain was unlocked")
	}
	next, _ := m.Update(runUnlock(t, cmd))
	if !*called || saved.AI.ClaudeKey != "sk-ant-new" {
		t.Fatal("the settings were not saved")
	}
	if got := next.(Model).statusMsg; !strings.Contains(got, "config.toml") {
		t.Fatalf("status = %q", got)
	}

	// Quitting during the wait must not lose the settings.
	*called = false
	_ = m.saveSettingsSecrets(before)
	if m.quit(); !*called {
		t.Fatal("quitting lost the settings")
	}
}

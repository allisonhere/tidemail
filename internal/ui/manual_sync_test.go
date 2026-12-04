package ui

import (
	"strings"
	"testing"

	"github.com/allisonhere/tidemail/internal/config"
	"github.com/allisonhere/tidemail/internal/db"
	"github.com/charmbracelet/x/ansi"
)

// A manual-only account (sync_minutes = -1) must not fetch mail on launch; the
// guide promises it refreshes only on an explicit request.
func TestLaunchSyncSkipsManualOnlyAccounts(t *testing.T) {
	cfg := config.DefaultConfig()
	cfg.Accounts = []config.AccountConfig{
		{Name: "Auto", IMAPHost: "imap.example.com", SyncMinutes: 15},
		{Name: "Manual", IMAPHost: "imap.example.com", SyncMinutes: -1},
	}
	t.Setenv("XDG_DATA_HOME", t.TempDir())
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	database, err := db.Open()
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { database.Close() })
	var inbox [2]int64
	m := NewModel(database, cfg, "dev", false)
	for i, name := range []string{"Auto", "Manual"} {
		accID, err := database.AddAccount("", name, "")
		if err != nil {
			t.Fatal(err)
		}
		inbox[i], err = database.UpsertMailbox(db.Mailbox{AccountID: accID, Name: "INBOX", Delimiter: "/"})
		if err != nil {
			t.Fatal(err)
		}
		m.accounts = append(m.accounts, db.Account{ID: accID, Name: name})
		m.mailboxes = append(m.mailboxes, db.Mailbox{ID: inbox[i], AccountID: accID, Name: "INBOX"})
	}
	m.syncInboxesNowCmd()
	if !m.syncing[inbox[0]] {
		t.Fatal("the polling account's inbox should sync at launch")
	}
	if m.syncing[inbox[1]] {
		t.Fatal("the manual-only account's inbox must not sync at launch")
	}

	m.syncing = map[int64]bool{}
	m.startSyncTimers()
	if m.syncing[inbox[1]] {
		t.Fatal("startSyncTimers must not sync a manual-only account either")
	}
}

func TestAutoSyncTickSkipsAManualOnlyAccount(t *testing.T) {
	cfg := config.DefaultConfig()
	cfg.Accounts = []config.AccountConfig{{Name: "Manual", IMAPHost: "imap.example.com", SyncMinutes: -1}}
	t.Setenv("XDG_DATA_HOME", t.TempDir())
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	database, err := db.Open()
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { database.Close() })
	accID, _ := database.AddAccount("", "Manual", "")
	inbox, _ := database.UpsertMailbox(db.Mailbox{AccountID: accID, Name: "INBOX", Delimiter: "/"})
	m := NewModel(database, cfg, "dev", false)
	m.accounts = []db.Account{{ID: accID, Name: "Manual"}}
	m.mailboxes = []db.Mailbox{{ID: inbox, AccountID: accID, Name: "INBOX"}}

	next, _ := m.Update(AutoSyncMsg{AccountID: accID})
	if next.(Model).syncing[inbox] {
		t.Fatal("a stray timer tick must not sync a manual-only account")
	}
}

// The sync at launch spins each inbox row in the sidebar, like any other sync, and never
// puts "syncing..." on the status line. A refresh after a resume from sleep does the same.
func TestLaunchAndResumeSyncsSpinTheInboxRowButNotTheStatusLine(t *testing.T) {
	cfg := config.DefaultConfig()
	cfg.Accounts = []config.AccountConfig{{Name: "Auto", IMAPHost: "imap.example.com", SyncMinutes: 15}}
	t.Setenv("XDG_DATA_HOME", t.TempDir())
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	database, err := db.Open()
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { database.Close() })
	m := NewModel(database, cfg, "dev", false)
	accID, err := database.AddAccount("", "Auto", "")
	if err != nil {
		t.Fatal(err)
	}
	inbox, err := database.UpsertMailbox(db.Mailbox{AccountID: accID, Name: "INBOX", Delimiter: "/"})
	if err != nil {
		t.Fatal(err)
	}
	m.accounts = append(m.accounts, db.Account{ID: accID, Name: "Auto"})
	m.mailboxes = append(m.mailboxes, db.Mailbox{ID: inbox, AccountID: accID, Name: "INBOX"})
	m.initialLoading = false

	for name, start := range map[string]func(){
		"launch": func() { m.startSyncTimers(); m.syncInboxesNowCmd() },
		"resume": func() { m.startSyncTimers() },
	} {
		m.syncing, m.syncVisible, m.syncRow = map[int64]bool{}, map[int64]bool{}, map[int64]bool{}
		start()
		if !m.syncing[inbox] || !m.syncRow[inbox] || !m.spinnerActive() {
			t.Fatalf("%s: the inbox sync should spin its row in the sidebar", name)
		}
		if m.syncVisible[inbox] {
			t.Fatalf("%s: the sync must not put \"syncing...\" on the status line", name)
		}
		if strings.Contains(ansi.Strip(m.renderStatusBarMarked()), "syncing") {
			t.Fatalf("%s: the status line mentions syncing", name)
		}
	}
}

// The periodic sync of an automatic account spins that account's inbox row, so
// the sidebar shows which folders are being fetched, but stays off the status line.
func TestAutoSyncTickSpinsTheInboxRow(t *testing.T) {
	cfg := config.DefaultConfig()
	cfg.Accounts = []config.AccountConfig{{Name: "Auto", IMAPHost: "imap.example.com", SyncMinutes: 15}}
	t.Setenv("XDG_DATA_HOME", t.TempDir())
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	database, err := db.Open()
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { database.Close() })
	accID, _ := database.AddAccount("", "Auto", "")
	inbox, _ := database.UpsertMailbox(db.Mailbox{AccountID: accID, Name: "INBOX", Delimiter: "/"})
	m := NewModel(database, cfg, "dev", false)
	m.initialLoading = false
	m.accounts = []db.Account{{ID: accID, Name: "Auto"}}
	m.mailboxes = []db.Mailbox{{ID: inbox, AccountID: accID, Name: "INBOX"}}

	next, _ := m.Update(AutoSyncMsg{AccountID: accID})
	got := next.(Model)
	if !got.syncRow[inbox] || !got.spinnerActive() {
		t.Fatal("the timer sync should spin the inbox row")
	}
	if got.syncVisible[inbox] {
		t.Fatal("the timer sync must not light the status line")
	}
}

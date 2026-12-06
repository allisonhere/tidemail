package ui

import (
	"testing"

	"github.com/allisonhere/tidemail/internal/config"
	"github.com/allisonhere/tidemail/internal/db"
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
	m.startSyncTimers(true)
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

// The launch sync is the one the user is waiting on, so it shows the status-line
// and sidebar spinner; a refresh after a resume from sleep spins only its
// folder row, like every other unattended sync.
func TestLaunchSyncShowsProgressButResumeDoesNot(t *testing.T) {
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

	m.startSyncTimers(true)
	m.syncInboxesNowCmd()
	if !m.syncVisible[inbox] || !m.spinnerActive() {
		t.Fatal("the launch sync should show the syncing spinner")
	}

	m.syncing = map[int64]bool{}
	m.syncVisible = map[int64]bool{}
	m.syncRow = map[int64]bool{}
	m.startSyncTimers(false)
	if !m.syncing[inbox] {
		t.Fatal("a resume should still sync the inbox")
	}
	if m.syncVisible[inbox] {
		t.Fatal("a resume sync must not light the status line")
	}
	if !m.syncRow[inbox] {
		t.Fatal("a resume sync still spins the inbox row in the sidebar")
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

func TestAutoSyncTickSyncsIncludedFolders(t *testing.T) {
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
	unknown, _ := database.UpsertMailbox(db.Mailbox{AccountID: accID, Name: "Unbekannt", Delimiter: "/"})
	m := NewModel(database, cfg, "dev", false)
	m.accounts = []db.Account{{ID: accID, Name: "Auto"}}
	m.mailboxes = []db.Mailbox{
		{ID: inbox, AccountID: accID, Name: "INBOX"},
		{ID: unknown, AccountID: accID, Name: "Unbekannt"},
	}

	next, _ := m.Update(AutoSyncMsg{AccountID: accID})
	if got := next.(Model); !got.syncing[inbox] || got.syncing[unknown] {
		t.Fatalf("without the pref only INBOX syncs: %v", got.syncing)
	}

	m.mailboxPrefs = map[int64]map[string]db.MailboxPref{accID: {"Unbekannt": {Unified: true}}}
	next, _ = m.Update(AutoSyncMsg{AccountID: accID})
	if got := next.(Model); !got.syncing[inbox] || !got.syncing[unknown] {
		t.Fatalf("included folder should sync on the tick: %v", got.syncing)
	}
}

package ui

import (
	"fmt"
	"os"
	"strings"
	"testing"
	"time"

	tea "github.com/charmbracelet/bubbletea"

	"github.com/allisonhere/tidemail/internal/config"
	"github.com/allisonhere/tidemail/internal/db"
)

// TestFolderPassingLatency times holding Down through a sidebar with one huge
// folder, through a real Bubble Tea program. Set TIDEMAIL_FOLDER_PERF=1 to run.
func TestFolderPassingLatency(t *testing.T) {
	if os.Getenv("TIDEMAIL_FOLDER_PERF") == "" {
		t.Skip("set TIDEMAIL_FOLDER_PERF=1")
	}
	m, last := folderPassingModel(t, 30000, 8<<10)
	for _, gap := range []time.Duration{30 * time.Millisecond, 150 * time.Millisecond} {
		for range 3 {
			fmt.Printf("%v between presses: list shown %v after the last press\n", gap, passFolders(t, m, last, gap))
		}
	}
}

type watchedModel struct {
	Model
	want  int64
	shown chan time.Time
}

func (w watchedModel) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	next, cmd := w.Model.Update(msg)
	w.Model = next.(Model)
	if len(w.messages) > 0 && w.messages[0].MailboxID == w.want {
		select {
		case w.shown <- time.Now():
		default:
		}
	}
	return w, cmd
}

func passFolders(t *testing.T, m Model, last int64, gap time.Duration) time.Duration {
	t.Helper()
	shown := make(chan time.Time, 1)
	r, w, err := os.Pipe()
	if err != nil {
		t.Fatal(err)
	}
	defer w.Close()
	var out strings.Builder
	p := tea.NewProgram(watchedModel{m, last, shown}, tea.WithInput(r), tea.WithOutput(&out))
	done := make(chan struct{})
	go func() { _, _ = p.Run(); close(done) }()
	time.Sleep(300 * time.Millisecond)
	presses := len(m.sidebarRows) - 1 - m.sidebarCursor
	var pressed time.Time
	for range presses {
		pressed = time.Now()
		p.Send(tea.KeyMsg{Type: tea.KeyDown})
		time.Sleep(gap)
	}
	var at time.Time
	select {
	case at = <-shown:
	case <-time.After(30 * time.Second):
		t.Fatal("the last folder never appeared")
	}
	p.Kill()
	<-done
	return at.Sub(pressed)
}

func folderPassingModel(t *testing.T, big, body int) (Model, int64) {
	t.Helper()
	t.Setenv("XDG_DATA_HOME", t.TempDir())
	database, err := db.Open()
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { database.Close() })
	account, err := database.AddAccount("a", "Work", "")
	if err != nil {
		t.Fatal(err)
	}
	text := strings.Repeat("lorem ipsum ", body/12)
	var last int64
	for i, name := range []string{"INBOX", "A1", "A2", "Big", "C1", "C2", "C3"} {
		id, err := database.UpsertMailbox(db.Mailbox{AccountID: account, Name: name, DisplayName: name, Delimiter: "/"})
		if err != nil {
			t.Fatal(err)
		}
		last = id
		count := 10
		if name == "Big" {
			count = big
		}
		tx, err := database.Begin()
		if err != nil {
			t.Fatal(err)
		}
		for n := range count {
			if _, err := tx.Exec(`INSERT INTO messages (mailbox_id, uid, message_id, subject, from_addr, date, body_text) VALUES (?,?,?,?,?,?,?)`,
				id, n+1, fmt.Sprintf("<%d-%d@x>", i, n), fmt.Sprintf("%s %d", name, n), "a@example.com", 1700000000+n, text); err != nil {
				t.Fatal(err)
			}
		}
		if err := tx.Commit(); err != nil {
			t.Fatal(err)
		}
	}
	cfg := config.DefaultConfig()
	cfg.Accounts = []config.AccountConfig{{ID: "a", Name: "Work", User: "a@example.com", SyncMinutes: -1}}
	m := NewModel(database, cfg, "dev", false)
	t.Cleanup(m.CloseSessions)
	m.width, m.height = 140, 45
	if m.accounts, err = database.ListAccounts(); err != nil {
		t.Fatal(err)
	}
	if m.mailboxes, err = database.ListMailboxes(account); err != nil {
		t.Fatal(err)
	}
	m.focused = paneAccounts
	m.rebuildSidebar()
	return m, last
}

// loadedFolders runs a command and returns the folders it loaded messages for.
func loadedFolders(cmd tea.Cmd) []int64 {
	if cmd == nil {
		return nil
	}
	switch msg := cmd().(type) {
	case tea.BatchMsg:
		var ids []int64
		for _, c := range msg {
			ids = append(ids, loadedFolders(c)...)
		}
		return ids
	case MessagesLoadedMsg:
		return []int64{msg.MailboxID}
	}
	return nil
}

func TestLeavingAFolderStopsItsLoad(t *testing.T) {
	m, _ := folderPassingModel(t, 20, 100)
	m = withSettleBackground(m)
	step := func(key tea.KeyType) tea.Cmd {
		next, cmd := m.Update(tea.KeyMsg{Type: key})
		m = next.(Model)
		return cmd
	}
	m.cursorToMailbox(m.mailboxes[0].ID)
	if m.selectedMailbox() == nil {
		t.Fatal("the test starts on a folder")
	}
	first := step(tea.KeyDown)
	left := m.selectedMailbox().ID
	second := step(tea.KeyDown)
	here := m.selectedMailbox().ID
	if got := loadedFolders(first); len(got) != 0 {
		t.Fatalf("the folder the cursor left still loaded: %v", got)
	}
	if got := loadedFolders(second); len(got) != 1 || got[0] != here {
		t.Fatalf("loaded %v, want the selected folder %d", got, here)
	}
	// Coming back loads it again.
	if got := loadedFolders(step(tea.KeyUp)); len(got) != 1 || got[0] != left {
		t.Fatalf("loaded %v on return, want %d", got, left)
	}
}

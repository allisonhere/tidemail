package ui

import (
	"context"
	"fmt"
	"net"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/allisonhere/tidemail/internal/config"
	"github.com/allisonhere/tidemail/internal/db"
	imapClient "github.com/allisonhere/tidemail/internal/imap"
	"github.com/allisonhere/tidemail/internal/mailtag"
	tea "github.com/charmbracelet/bubbletea"
	"github.com/emersion/go-imap/v2"
	"github.com/emersion/go-imap/v2/imapserver"
	"github.com/emersion/go-imap/v2/imapserver/imapmemserver"
)

// tagFixture is two accounts with their own mail servers, Home (account 0) and
// Work (account 1), with their inboxes listed together.
type tagFixture struct {
	t         *testing.T
	m         Model
	database  *db.DB
	accounts  [2]int64
	observers [2]*imapClient.Client
	servers   [2]*imapserver.Server
}

func newTagFixture(t *testing.T, perAccount int) *tagFixture {
	t.Helper()
	m, database, _ := newAnnotationDBModel(t, t.TempDir(), 0)
	t.Cleanup(m.sessions.Close)
	f := &tagFixture{t: t, database: database}
	ctx := context.Background()
	m.accounts, m.mailboxes, m.messages = nil, nil, nil
	for i, name := range []string{"Home", "Work"} {
		backend := imapmemserver.New()
		user := imapmemserver.NewUser("test", "password")
		backend.AddUser(user)
		for _, folder := range []string{"INBOX", "Archive"} {
			if err := user.Create(folder, nil); err != nil {
				t.Fatal(err)
			}
		}
		server := imapserver.New(&imapserver.Options{InsecureAuth: true, NewSession: func(*imapserver.Conn) (imapserver.Session, *imapserver.GreetingData, error) {
			return backend.NewSession(), nil, nil
		}})
		listener, err := net.Listen("tcp", "127.0.0.1:0")
		if err != nil {
			t.Fatal(err)
		}
		go func() { _ = server.Serve(listener) }()
		t.Cleanup(func() { _ = server.Close(); _ = listener.Close() })
		cfg := config.AccountConfig{Name: name, IMAPHost: "127.0.0.1", IMAPPort: listener.Addr().(*net.TCPAddr).Port, User: "test", Password: "password"}
		m.cfg.Accounts = append(m.cfg.Accounts, cfg)
		observer := imapClient.New(cfg)
		if err := observer.Connect(ctx); err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() { _ = observer.Close() })
		f.observers[i], f.servers[i] = observer, server

		accountID, err := database.AddAccount("", name, "")
		if err != nil {
			t.Fatal(err)
		}
		f.accounts[i] = accountID
		m.accounts = append(m.accounts, db.Account{ID: accountID, Name: name})
		for _, folder := range []string{"INBOX", "Archive"} {
			id, err := database.UpsertMailbox(db.Mailbox{AccountID: accountID, Name: folder, Delimiter: "/"})
			if err != nil {
				t.Fatal(err)
			}
			m.mailboxes = append(m.mailboxes, db.Mailbox{ID: id, AccountID: accountID, Name: folder, Delimiter: "/"})
			_, validity, err := observer.ServerState(ctx, folder)
			if err != nil {
				t.Fatal(err)
			}
			if err := database.SetMailboxUIDValidity(id, validity); err != nil {
				t.Fatal(err)
			}
			if folder != "INBOX" {
				continue
			}
			for n := range perAccount {
				subject := fmt.Sprintf("%s %d", name, n+1)
				raw := []byte("From: a@example.com\r\nSubject: " + subject + "\r\n\r\nbody\r\n")
				if err := observer.AppendWithFlags(ctx, folder, raw, time.Unix(1000, 0), imap.FlagSeen); err != nil {
					t.Fatal(err)
				}
				if err := database.UpsertMessage(db.Message{MailboxID: id, UID: uint32(n + 1), Subject: subject, From: "a@example.com", Date: time.Unix(int64(5000-1000*i-n), 0), Flags: []string{`\Seen`}, Read: true}); err != nil {
					t.Fatal(err)
				}
			}
			messages, err := database.ListMessages(id)
			if err != nil {
				t.Fatal(err)
			}
			m.messages = append(m.messages, messages...)
		}
	}
	m.focused = paneMessages
	m.rebuildSidebar()
	for i, row := range m.sidebarRows {
		if row.kind == rowKindUnified {
			m.sidebarCursor = i
		}
	}
	m.applyFilter()
	f.m = m
	return f
}

func (f *tagFixture) define(account int, keyword, name string) {
	f.t.Helper()
	if err := f.database.SaveMailTag(mailtag.Definition{AccountID: f.accounts[account], Keyword: keyword, Name: name}); err != nil {
		f.t.Fatal(err)
	}
}

// press sends keys and returns the last one's tag save, if it started one.
func (f *tagFixture) press(keys ...string) func() tagSaveMsg {
	f.t.Helper()
	var save func() tagSaveMsg
	for _, key := range keys {
		before := f.m.mailTags.saves.lastID
		var m Model
		var cmd tea.Cmd
		if key == "tab" {
			m, cmd = pressKey(f.m, tea.KeyMsg{Type: tea.KeyTab})
		} else {
			m, cmd = press(f.t, f.m, key)
		}
		f.m, save = m, nil
		if m.mailTags.saves.lastID != before {
			save = func() tagSaveMsg { return cmd().(tagSaveMsg) }
		}
	}
	return save
}

func (f *tagFixture) finish(save func() tagSaveMsg) {
	f.t.Helper()
	if save == nil {
		f.t.Fatal("no tag save started")
	}
	next, _ := f.m.Update(save())
	f.m = next.(Model)
}

func (f *tagFixture) selectAll() {
	for _, msg := range f.m.messages {
		f.m.selectedMessages[msg.ID] = true
	}
}

// serverFlags is what another mail program sees, by folder order.
func (f *tagFixture) serverFlags(account int, folder string) [][]string {
	f.t.Helper()
	state, _, err := f.observers[account].ServerState(context.Background(), folder)
	if err != nil {
		f.t.Fatal(err)
	}
	var out [][]string
	for _, s := range state {
		out = append(out, s.Flags)
	}
	return out
}

func (f *tagFixture) listed() []string {
	var out []string
	for _, c := range f.m.tagPicker.matches {
		out = append(out, c.tag.Name)
	}
	return out
}

func TestQuickTagSelectionAcrossAccounts(t *testing.T) {
	f := newTagFixture(t, 2)
	f.define(0, "ord-1", "order") // Work does not have the tag yet
	if _, err := f.observers[1].SetKeyword(context.Background(), "INBOX", 1, f.validity(1), "Project-X", true); err != nil {
		t.Fatal(err)
	}
	f.selectAll()
	save := f.press("#", "o", "r", "d", "enter")
	if f.m.overlay != overlayNone || !strings.Contains(f.m.statusMsg, "Adding #order") {
		t.Fatalf("overlay %v, status %q", f.m.overlay, f.m.statusMsg)
	}
	f.finish(save)
	if f.m.statusErr || f.m.statusMsg != "Added #order to 4 emails" {
		t.Fatalf("status = %q", f.m.statusMsg)
	}
	for account := range f.accounts {
		for i, flags := range f.serverFlags(account, "INBOX") {
			if !mailtag.Has(flags, "ord-1") || !mailtag.Has(flags, `\Seen`) {
				t.Errorf("account %d message %d has %q", account, i, flags)
			}
		}
	}
	if !mailtag.Has(f.serverFlags(1, "INBOX")[0], "Project-X") {
		t.Error("another tag was lost")
	}
	if len(f.m.selectedMessages) != 4 {
		t.Error("the selection must stay for the next action")
	}

	// One loses the tag elsewhere: the list says so and Enter completes the set.
	first := f.m.messages[0]
	if err := f.database.ApplyServerFlags(first.MailboxID, map[uint32][]string{first.UID: {`\Seen`}}); err != nil {
		t.Fatal(err)
	}
	f.press("#")
	if view := f.m.View(); !strings.Contains(view, "on 3 of 4") || !strings.Contains(view, "tag 4 emails") {
		t.Fatalf("mixed state not shown:\n%s", view)
	}
	f.finish(f.press("enter"))
	if f.m.statusMsg != "Added #order" && f.m.statusMsg != "Added #order to 1 email" {
		t.Fatalf("status = %q", f.m.statusMsg)
	}

	// Now they all have it, so Enter removes it, and only it.
	f.press("#")
	if view := f.m.View(); !strings.Contains(view, "enter removes") || !strings.Contains(view, "remove") {
		t.Fatalf("removal not announced:\n%s", view)
	}
	f.finish(f.press("enter"))
	if f.m.statusMsg != "Removed #order from 4 emails" {
		t.Fatalf("status = %q", f.m.statusMsg)
	}
	for account := range f.accounts {
		for _, flags := range f.serverFlags(account, "INBOX") {
			if mailtag.Has(flags, "ord-1") || !mailtag.Has(flags, `\Seen`) {
				t.Errorf("account %d has %q", account, flags)
			}
		}
	}
	if !mailtag.Has(f.serverFlags(1, "INBOX")[0], "Project-X") {
		t.Error("removing a tag removed another")
	}
}

func (f *tagFixture) validity(account int) uint32 {
	_, validity, err := f.observers[account].ServerState(context.Background(), "INBOX")
	if err != nil {
		f.t.Fatal(err)
	}
	return validity
}

func TestQuickTagReportsWhatFailed(t *testing.T) {
	f := newTagFixture(t, 2)
	f.define(0, "order", "order")
	// One message is gone from Home's server, and Work's server is down.
	if err := f.observers[0].DeleteMessages(context.Background(), "INBOX", []uint32{2}); err != nil {
		t.Fatal(err)
	}
	_ = f.servers[1].Close()
	f.selectAll()
	f.finish(f.press("#", "o", "r", "d", "enter"))
	if !f.m.statusErr || !strings.HasPrefix(f.m.statusMsg, "Added #order to 1 email; 3 failed: ") {
		t.Fatalf("status = %q (error %v)", f.m.statusMsg, f.m.statusErr)
	}
	for _, msg := range f.m.messages {
		current, err := f.database.GetMessage(msg.ID)
		if err != nil {
			t.Fatal(err)
		}
		if want := msg.Subject == "Home 1"; mailtag.Has(current.Flags, "order") != want {
			t.Errorf("%s cached as tagged = %v", msg.Subject, !want)
		}
		if !f.m.selectedMessages[msg.ID] {
			t.Errorf("%s lost its selection", msg.Subject)
		}
	}

	// A single message says plainly that nothing was saved.
	clear(f.m.selectedMessages)
	f.m.messageCursor = f.m.indexOfFilteredMessage(f.m.messages[2].ID)
	f.finish(f.press("#", "enter"))
	if !f.m.statusErr || !strings.HasPrefix(f.m.statusMsg, "#order was not added: ") {
		t.Fatalf("status = %q", f.m.statusMsg)
	}
}

func TestQuickTagOrder(t *testing.T) {
	f := newTagFixture(t, 1)
	now := time.Now()
	for keyword, uses := range map[string][]time.Duration{
		"order": {48 * time.Hour, 47 * time.Hour, 46 * time.Hour},
		"photo": {24 * time.Hour},
		"bills": nil,
		"stale": {400 * 24 * time.Hour, 400 * 24 * time.Hour, 400 * 24 * time.Hour, 400 * 24 * time.Hour},
	} {
		f.define(0, keyword, keyword)
		for _, ago := range uses {
			if err := f.database.NoteMailTagUse(f.accounts[0], keyword, now.Add(-ago)); err != nil {
				t.Fatal(err)
			}
		}
	}
	f.press("#")
	// Last used, then most used of late, then the rest by name.
	want := []string{"photo", "order", "stale", "bills", "Important", "Later", "Personal", "To Do", "Work"}
	if got := f.listed(); !slices.Equal(got, want) {
		t.Fatalf("order = %q, want %q", got, want)
	}

	// Tab tags and keeps the list as it is, ready for the next tag.
	save := f.press("b", "tab")
	if f.m.overlay != overlayQuickTag || !slices.Equal(f.listed(), want) || f.m.tagPicker.matches[f.m.tagPicker.cursor].tag.Name != "bills" {
		t.Fatalf("after tab: overlay %v, %q, cursor %d", f.m.overlay, f.listed(), f.m.tagPicker.cursor)
	}
	if view := f.m.View(); !strings.Contains(view, "enter removes") {
		t.Fatalf("tab must show the tag as set:\n%s", view)
	}
	f.press("esc")

	// Repeating it is # and Enter, even before the server has answered.
	f.m.messageCursor = 1
	second := f.press("#", "enter")
	f.finish(save)
	f.finish(second)
	for account := range f.accounts {
		if !mailtag.Has(f.serverFlags(account, "INBOX")[0], "bills") {
			t.Errorf("account %d was not tagged", account)
		}
	}
}

func TestQuickTagCreatesATag(t *testing.T) {
	f := newTagFixture(t, 1)
	// Home has renamed Thunderbird's "Important" keyword. In Work that keyword
	// still means Important, so the tag needs one of its own there.
	f.define(0, "$label1", "Home Lab")
	f.press("#")
	f.m = typeText(f.m, "#Garden Club")
	if got := f.listed(); !slices.Equal(got, []string{"Garden Club"}) || !f.m.tagPicker.matches[0].create {
		t.Fatalf("matches = %q", got)
	}
	f.finish(f.press("enter"))
	if !mailtag.Has(f.serverFlags(0, "INBOX")[0], "Garden_Club") {
		t.Fatalf("server has %q", f.serverFlags(0, "INBOX"))
	}

	f.m.messageCursor = 1 // the message in Work
	f.press("#")
	f.m = typeText(f.m, "home lab")
	f.finish(f.press("enter"))
	if flags := f.serverFlags(1, "INBOX")[0]; !mailtag.Has(flags, "Home_Lab") || mailtag.Has(flags, "$label1") {
		t.Fatalf("Work's message has %q", flags)
	}

	// A name nothing can have offers nothing, and Enter does nothing.
	f.press("#")
	f.m = typeText(f.m, "bad\u202ename")
	if save := f.press("enter"); save != nil || len(f.listed()) != 0 || f.m.overlay != overlayQuickTag {
		t.Fatalf("accepted a bad name: %q", f.listed())
	}
}

// The open message's header shows its tags as they are now, however they changed.
func TestReaderHeaderFollowsTagChanges(t *testing.T) {
	f := newTagFixture(t, 1)
	f.define(0, "order", "order")
	f.m.width, f.m.height = 120, 34
	f.m.setViewportForCurrentRow()
	message := *f.m.currentContentMessage()
	header := func() string { return strings.Join(f.m.contentLines, "\n") }
	apply := func(msg tea.Msg) {
		next, _ := f.m.Update(msg)
		f.m = next.(Model)
	}
	tag := func(keys ...string) {
		f.finish(f.press(keys...))
		apply(f.m.visibleTagMessagesCmd()()) // the reload a saved tag asks for
	}
	if strings.Contains(header(), "ORDER") {
		t.Fatalf("tagged too early:\n%s", header())
	}
	tag("#", "o", "r", "d", "enter")
	if !strings.Contains(header(), "ORDER") {
		t.Fatalf("header does not show the new tag:\n%s", header())
	}

	// Renamed in Settings: the message itself does not change.
	f.m.overlay = overlaySettings
	f.define(0, "order", "purchase")
	f.m.reloadMailTags()
	f.m.overlay = overlayNone
	apply(idleTestMsg{})
	if !strings.Contains(header(), "PURCHASE") {
		t.Fatalf("header kept the old name:\n%s", header())
	}

	// Corrected with e.
	apply(classificationOverrideCmd(f.database, message.ID, db.ClassificationNeedsReply, "true", false)())
	if !strings.Contains(header(), "REPLY") {
		t.Fatalf("header does not show the correction:\n%s", header())
	}

	tag("#", "enter")
	if strings.Contains(header(), "PURCHASE") || !strings.Contains(header(), "REPLY") {
		t.Fatalf("header kept a removed tag:\n%s", header())
	}
}

// idleTestMsg is an event that does nothing by itself.
type idleTestMsg struct{}

func BenchmarkRefreshContentTags(b *testing.B) {
	m := NewModel(nil, config.DefaultConfig(), "dev", false)
	m.width, m.height = 120, 34
	m.accounts = []db.Account{{ID: 1, Name: "Personal"}}
	m.mailboxes = []db.Mailbox{{ID: 7, AccountID: 1, Name: "INBOX"}}
	for i := range 2000 {
		m.filteredMessages = append(m.filteredMessages, db.Message{ID: int64(i + 1), MailboxID: 7, Flags: []string{"$label1", "order", "photo"}, BodyText: "body"})
	}
	m.setViewportMessage(m.filteredMessages[1999])
	b.ReportAllocs()
	for b.Loop() {
		m.refreshContentTags()
	}
}

// Tagging and archiving in one go: the archive must not take the message away
// before its tag is on it.
func TestArchiveWaitsForItsTag(t *testing.T) {
	f := newTagFixture(t, 1)
	f.define(0, "order", "order")
	save := f.press("#", "o", "r", "d", "enter")
	f.press("a")
	if len(f.m.pendingDestructiveActions) != 1 {
		t.Fatal("archive was not scheduled")
	}
	id := f.m.pendingDestructiveActions[0].ID
	next, retry := f.m.Update(CommitDestructiveActionMsg{ID: id})
	f.m = next.(Model)
	if f.m.pendingDestructiveActions[0].Committing || retry == nil {
		t.Fatal("archive went ahead while the tag was being saved")
	}
	f.finish(save)
	next, _ = f.m.Update(CommitDestructiveActionMsg{ID: id})
	f.m = next.(Model)
	if !f.m.pendingDestructiveActions[0].Committing {
		t.Fatal("archive still waiting after the tag was saved")
	}
	result := executeDestructiveAction(f.m.pendingDestructiveActions[0], f.m.db, f.m.sessions)
	if result.Err != nil {
		t.Fatal(result.Err)
	}
	if flags := f.serverFlags(0, "Archive"); len(flags) != 1 || !mailtag.Has(flags[0], "order") {
		t.Fatalf("archived message has %q", flags)
	}
}

// A tag that could not be saved is reported even while the undo prompt of the
// archive that followed it fills the status bar.
func TestTagFailureShowsBesideUndo(t *testing.T) {
	f := newTagFixture(t, 1)
	_ = f.servers[0].Close()
	save := f.press("#", "w", "o", "r", "k", "enter")
	f.press("a")
	f.finish(save)
	if view := f.m.View(); !strings.Contains(view, "undo") || !strings.Contains(view, "#Work was not added") {
		t.Fatalf("failure hidden:\n%s", view)
	}
}

// Quitting right after # Enter a saves the tag first, then archives.
func TestQuitFinishesTagsBeforeArchiving(t *testing.T) {
	f := newTagFixture(t, 1)
	f.define(0, "order", "order")
	f.press("#", "o", "r", "d", "enter")
	f.press("a")
	if !f.m.HasPendingTags() {
		t.Fatal("no tag pending")
	}
	if err := f.m.FlushPendingTags(); err != nil {
		t.Fatal(err)
	}
	if err := f.m.FlushPendingDestructiveActions(); err != nil {
		t.Fatal(err)
	}
	if flags := f.serverFlags(0, "Archive"); len(flags) != 1 || !mailtag.Has(flags[0], "order") {
		t.Fatalf("archived message has %q", flags)
	}
}

// Changes to one account are saved in the order they were made, whichever
// command the runtime happens to start first.
func TestQuickTagKeepsOrderOfChanges(t *testing.T) {
	f := newTagFixture(t, 1)
	f.define(0, "order", "order")
	add := f.press("#", "o", "r", "d", "enter")
	f.press("#")
	if view := f.m.View(); !strings.Contains(view, "enter removes") {
		t.Fatalf("a tag being saved must count as set:\n%s", view)
	}
	remove := f.press("enter")
	f.finish(remove)
	f.finish(add)
	if mailtag.Has(f.serverFlags(0, "INBOX")[0], "order") {
		t.Fatal("the message kept a tag that was removed last")
	}
	if f.m.HasPendingTags() {
		t.Fatal("saves still pending")
	}
}

func TestQuickTagFitsSmallTerminals(t *testing.T) {
	f := newTagFixture(t, 1)
	for i := range 30 {
		f.define(0, fmt.Sprintf("tag%02d", i), fmt.Sprintf("a rather long tag name that goes on and on number %02d", i))
	}
	for _, size := range [][2]int{{110, 30}, {80, 24}, {40, 12}, {20, 8}} {
		f.m.width, f.m.height = size[0], size[1]
		f.press("#")
		for range 34 {
			f.press("down")
		}
		view := f.m.View()
		if lines := strings.Split(view, "\n"); len(lines) > size[1] {
			t.Errorf("%v: %d lines", size, len(lines))
		}
		if size[0] >= 40 && !strings.Contains(view, "▌") && !strings.Contains(view, ">") {
			t.Errorf("%v: highlighted row not visible", size)
		}
		f.press("esc")
	}
}

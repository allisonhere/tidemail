package ecosystem

import (
	"context"
	"net"
	"path/filepath"
	"testing"
	"time"

	"github.com/allisonhere/tidewire"

	"github.com/allisonhere/tidemail/internal/config"
	"github.com/allisonhere/tidemail/internal/db"
)

const testAccount = "acct1"

type fixture struct {
	t     *testing.T
	db    *db.DB
	svc   *Service
	inbox int64
	trash int64
	uid   uint32
}

func testConfig() (config.Config, error) {
	return config.Config{Accounts: []config.AccountConfig{{ID: testAccount, Name: "Personal", User: "me@example.com", From: "me@example.com"}}}, nil
}

// newFixture builds a scratch cache with one account, an Inbox and a Trash.
func newFixture(t *testing.T, grants map[string][]string, mut ...func(*Options)) *fixture {
	t.Helper()
	database, err := db.OpenPath(filepath.Join(t.TempDir(), "mail.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { database.Close() })
	acct, err := database.AddAccount(testAccount, "Personal", "")
	if err != nil {
		t.Fatal(err)
	}
	inbox, err := database.UpsertMailbox(db.Mailbox{AccountID: acct, Name: "INBOX"})
	if err != nil {
		t.Fatal(err)
	}
	trash, err := database.UpsertMailbox(db.Mailbox{AccountID: acct, Name: "Trash", Flags: []string{`\Trash`}})
	if err != nil {
		t.Fatal(err)
	}
	o := Options{DB: database, Config: testConfig, Auth: tidewire.StaticGrants(grants), Version: "test"}
	for _, f := range mut {
		f(&o)
	}
	s, err := NewService(o)
	if err != nil {
		t.Fatal(err)
	}
	return &fixture{t: t, db: database, svc: s, inbox: inbox, trash: trash}
}

// add stores a message in the inbox and returns its reference.
func (f *fixture) add(m db.Message) string {
	f.t.Helper()
	f.uid++
	if m.MailboxID == 0 {
		m.MailboxID = f.inbox
	}
	m.UID = f.uid
	if m.Date.IsZero() {
		m.Date = time.Unix(1_700_000_000+int64(f.uid)*60, 0)
	}
	if err := f.db.UpsertMessage(m); err != nil {
		f.t.Fatal(err)
	}
	ref, _ := MessageRef(testAccount, m.MessageID)
	return ref
}

// client connects an application to the service over an in-process pipe.
func (f *fixture) client(app string) *tidewire.Client {
	f.t.Helper()
	a, b := net.Pipe()
	ctx, cancel := context.WithCancel(context.Background())
	f.t.Cleanup(cancel)
	go f.svc.Server().ServeConn(ctx, a, tidewire.Cred{UID: -1})
	c, err := tidewire.NewClient(ctx, b, tidewire.ClientOptions{App: app})
	if err != nil {
		f.t.Fatal(err)
	}
	f.t.Cleanup(func() { c.Close() })
	return c
}

var allScopes = []string{tidewire.ScopeMailMeta, tidewire.ScopeMailBody, tidewire.ScopeMailSearch, tidewire.ScopeMailAttachments, tidewire.ScopeMailDraft, tidewire.ScopeSearch, tidewire.ScopeCommands, tidewire.ScopeEvents}

func ics(method string) []byte {
	return []byte("BEGIN:VCALENDAR\r\nVERSION:2.0\r\nMETHOD:" + method + "\r\nBEGIN:VEVENT\r\nUID:1@example.com\r\nSUMMARY:Standup\r\nDTSTART:20261210T100000Z\r\nEND:VEVENT\r\nEND:VCALENDAR\r\n")
}

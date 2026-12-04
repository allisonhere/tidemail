package mailapp

import (
	"context"
	"net"
	"strings"
	"testing"
	"time"

	"github.com/allisonhere/tidemail/internal/config"
	"github.com/allisonhere/tidemail/internal/db"
	imapClient "github.com/allisonhere/tidemail/internal/imap"
	"github.com/emersion/go-imap/v2/imapserver"
	"github.com/emersion/go-imap/v2/imapserver/imapmemserver"
)

type draftSyncFixture struct {
	database *db.DB
	sessions *imapClient.SessionPool
	acfg     config.AccountConfig
	drafts   db.Mailbox
	probe    *imapClient.Client
}

// newDraftSyncFixture starts an in-memory IMAP server with INBOX, Drafts and Trash and an account
// that points at it.
func newDraftSyncFixture(t *testing.T) *draftSyncFixture {
	t.Helper()
	mem := imapmemserver.New()
	user := imapmemserver.NewUser("testuser", "testpass")
	mem.AddUser(user)
	for _, name := range []string{"INBOX", "Drafts", "Trash"} {
		if err := user.Create(name, nil); err != nil {
			t.Fatal(err)
		}
	}
	srv := imapserver.New(&imapserver.Options{
		NewSession: func(*imapserver.Conn) (imapserver.Session, *imapserver.GreetingData, error) {
			return mem.NewSession(), nil, nil
		},
		InsecureAuth: true,
	})
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	go srv.Serve(ln) //nolint:errcheck
	t.Cleanup(func() { srv.Close(); ln.Close() })

	database, err := db.OpenPath(t.TempDir() + "/mail.db")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { database.Close() })
	accountID, err := database.AddAccount("acct-1", "Test", "")
	if err != nil {
		t.Fatal(err)
	}
	draftsID, err := database.UpsertMailbox(db.Mailbox{AccountID: accountID, Name: "Drafts", Flags: []string{`\Drafts`}})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := database.UpsertMailbox(db.Mailbox{AccountID: accountID, Name: "Trash", Flags: []string{`\Trash`}}); err != nil {
		t.Fatal(err)
	}
	acfg := config.AccountConfig{ID: "acct-1", Name: "Test", User: "testuser", Password: "testpass", From: "me@example.test",
		IMAPHost: "127.0.0.1", IMAPPort: ln.Addr().(*net.TCPAddr).Port}
	sessions := imapClient.NewSessionPool()
	t.Cleanup(sessions.Close)
	probe := imapClient.New(acfg)
	if err := probe.Connect(context.Background()); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { probe.Close() })
	return &draftSyncFixture{database: database, sessions: sessions, acfg: acfg, drafts: db.Mailbox{ID: draftsID, AccountID: accountID, Name: "Drafts"}, probe: probe}
}

func (f *draftSyncFixture) saveDraft(t *testing.T, d db.Draft) int64 {
	t.Helper()
	d.AccountConfigID, d.AccountName, d.AccountUser = f.acfg.ID, f.acfg.Name, f.acfg.User
	d.Dirty = true
	id, err := f.database.SaveDraft(d)
	if err != nil {
		t.Fatal(err)
	}
	return id
}

func (f *draftSyncFixture) serverDrafts(t *testing.T) []imapClient.ServerMessage {
	t.Helper()
	state, _, err := f.probe.ServerState(context.Background(), "Drafts")
	if err != nil {
		t.Fatal(err)
	}
	return state
}

func TestPushDraftUploadsThenReplacesTheServerCopy(t *testing.T) {
	f := newDraftSyncFixture(t)
	ctx := context.Background()
	id := f.saveDraft(t, db.Draft{To: "friend@example.test", Subject: "First", BodyText: "first body"})

	pushed, err := PushDraft(ctx, f.database, f.sessions, f.acfg, id)
	if err != nil || !pushed {
		t.Fatalf("first push: pushed=%v err=%v", pushed, err)
	}
	server := f.serverDrafts(t)
	if len(server) != 1 {
		t.Fatalf("server drafts after first push = %d, want 1", len(server))
	}
	d, _ := f.database.GetDraft(id)
	if d.Dirty || d.RemoteUID != server[0].UID || d.MailboxID != f.drafts.ID || d.RemoteMessageID == "" {
		t.Fatalf("draft not linked to its server copy: %+v (server uid %d)", d, server[0].UID)
	}

	// Edit and push again: the server keeps exactly one copy, with the new text.
	d.Subject, d.BodyText, d.Dirty = "Second", "second body", true
	d.UpdatedAt = time.Now().Add(time.Second)
	if _, err := f.database.SaveDraft(d); err != nil {
		t.Fatal(err)
	}
	if pushed, err = PushDraft(ctx, f.database, f.sessions, f.acfg, id); err != nil || !pushed {
		t.Fatalf("second push: pushed=%v err=%v", pushed, err)
	}
	server = f.serverDrafts(t)
	if len(server) != 1 {
		t.Fatalf("server drafts after edit = %d, want 1 (old copy must be replaced)", len(server))
	}
	if d2, _ := f.database.GetDraft(id); d2.RemoteUID != server[0].UID || d2.RemoteUID == d.RemoteUID {
		t.Fatalf("draft still points at the old copy: %+v", d2)
	}

	// Nothing changed since: no upload at all.
	if pushed, _ = PushDraft(ctx, f.database, f.sessions, f.acfg, id); pushed {
		t.Fatal("a clean draft was uploaded again")
	}
}

func TestPushDraftNeverUploadsPGPDrafts(t *testing.T) {
	f := newDraftSyncFixture(t)
	for _, d := range []db.Draft{
		{To: "a@example.test", Subject: "secret", BodyText: "plain text that must stay local", PGPEncrypt: true},
		{To: "a@example.test", Subject: "signed", BodyText: "x", PGPSign: true},
	} {
		id := f.saveDraft(t, d)
		if pushed, err := PushDraft(context.Background(), f.database, f.sessions, f.acfg, id); pushed || err != nil {
			t.Fatalf("PGP draft %q: pushed=%v err=%v", d.Subject, pushed, err)
		}
	}
	if got := f.serverDrafts(t); len(got) != 0 {
		t.Fatalf("PGP drafts reached the server: %d message(s)", len(got))
	}
}

func TestRemoveRemoteDraftDeletesTheServerCopy(t *testing.T) {
	f := newDraftSyncFixture(t)
	ctx := context.Background()
	id := f.saveDraft(t, db.Draft{Subject: "gone soon", BodyText: "body"})
	if _, err := PushDraft(ctx, f.database, f.sessions, f.acfg, id); err != nil {
		t.Fatal(err)
	}
	d, _ := f.database.GetDraft(id)
	if err := RemoveRemoteDraft(ctx, f.database, f.sessions, f.acfg, d); err != nil {
		t.Fatalf("RemoveRemoteDraft: %v", err)
	}
	if got := f.serverDrafts(t); len(got) != 0 {
		t.Fatalf("server still holds %d draft(s)", len(got))
	}
}

func TestBuildDraftMessageKeepsBccAndAllowsNoRecipients(t *testing.T) {
	acfg := config.AccountConfig{User: "me@example.test"}
	raw := string(smtpRaw(acfg, db.Draft{Subject: "Hi", BodyText: "body", BCC: "hidden@example.test"}))
	if !strings.Contains(raw, "\r\nBcc: ") || !strings.Contains(raw, "hidden@example.test") {
		t.Fatalf("a draft must keep its Bcc:\n%s", raw)
	}
	if strings.Contains(raw, "\r\nTo:") {
		t.Fatalf("a draft with no recipients must not carry an empty To header:\n%s", raw)
	}
	// A half-typed address is stored as typed rather than refused.
	raw = string(smtpRaw(acfg, db.Draft{To: "half.typed@", Subject: "x", BodyText: "y"}))
	if !strings.Contains(raw, "To: half.typed@") {
		t.Fatalf("half-typed recipient lost:\n%s", raw)
	}
}

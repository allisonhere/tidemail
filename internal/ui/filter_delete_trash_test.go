package ui

import (
	"context"
	"errors"
	"net"
	"strings"
	"testing"
	"time"

	"github.com/allisonhere/tidemail/internal/config"
	"github.com/allisonhere/tidemail/internal/db"
	"github.com/allisonhere/tidemail/internal/filter"
	imapClient "github.com/allisonhere/tidemail/internal/imap"
	"github.com/emersion/go-imap/v2"
	"github.com/emersion/go-imap/v2/imapserver"
	"github.com/emersion/go-imap/v2/imapserver/imapmemserver"
)

// noCreateSession is a server that lets nobody make folders.
type noCreateSession struct{ imapserver.Session }

func (noCreateSession) Create(string, *imap.CreateOptions) error {
	return &imap.Error{Type: imap.StatusResponseTypeNo, Text: "folders are managed by your administrator"}
}

// A delete rule asks nobody, so when there is no Trash folder and none can be
// made, the message has to stay on the server and in the cache.
func TestDeleteRuleKeepsMailWhenTrashCannotBeCreated(t *testing.T) {
	backend := imapmemserver.New()
	user := imapmemserver.NewUser("test", "password")
	backend.AddUser(user)
	if err := user.Create("INBOX", nil); err != nil {
		t.Fatal(err)
	}
	server := imapserver.New(&imapserver.Options{InsecureAuth: true, NewSession: func(*imapserver.Conn) (imapserver.Session, *imapserver.GreetingData, error) {
		return noCreateSession{backend.NewSession()}, nil, nil
	}})
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	go func() { _ = server.Serve(listener) }()
	t.Cleanup(func() { _ = server.Close(); _ = listener.Close() })

	client := imapClient.New(config.AccountConfig{Name: "Personal", IMAPHost: "127.0.0.1", IMAPPort: listener.Addr().(*net.TCPAddr).Port, User: "test", Password: "password"})
	if err := client.Connect(context.Background()); err != nil {
		t.Fatal(err)
	}
	defer client.Close()
	raw := []byte("From: news@example.com\r\nSubject: weekly\r\n\r\nbody\r\n")
	if err := client.AppendWithFlags(context.Background(), "INBOX", raw, time.Now()); err != nil {
		t.Fatal(err)
	}

	database, inbox, msg := deleteRuleFixture(t)
	acted, err := applyFilterAction(context.Background(), database, client, inbox, msg, filter.Action{Type: filter.ActionDelete})
	if acted || err == nil || !strings.Contains(err.Error(), "no Trash folder") {
		t.Fatalf("acted=%v err=%v, want the missing Trash folder reported", acted, err)
	}
	state, _, err := client.ServerState(context.Background(), "INBOX")
	if err != nil {
		t.Fatal(err)
	}
	if len(state) != 1 {
		t.Errorf("the server has %d messages in INBOX, want 1", len(state))
	}
	if _, err := database.GetMessage(msg.ID); err != nil {
		t.Errorf("the cached message is gone: %v", err)
	}
	if _, err := database.FindTrashMailbox(inbox.AccountID); err == nil {
		t.Error("a Trash folder that is not on the server was cached")
	}
}

// An account without a mail server keeps the only copy, so a delete rule moves
// it to a Trash folder there too, and leaves it alone once it is in Trash.
func TestDeleteRuleOnLocalAccountMovesToTrash(t *testing.T) {
	database, inbox, msg := deleteRuleFixture(t)
	deleteMail := filter.Action{Type: filter.ActionDelete}
	acted, err := applyFilterAction(context.Background(), database, nil, inbox, msg, deleteMail)
	if err != nil || !acted {
		t.Fatalf("acted=%v err=%v", acted, err)
	}
	trash, err := database.FindTrashMailbox(inbox.AccountID)
	if err != nil {
		t.Fatal(err)
	}
	msg, err = database.GetMessage(msg.ID)
	if errors.Is(err, db.ErrMessageNotFound) || msg.MailboxID != trash.ID {
		t.Fatalf("the message is in mailbox %d (%v), want Trash %d", msg.MailboxID, err, trash.ID)
	}
	acted, err = applyFilterAction(context.Background(), database, nil, trash, msg, deleteMail)
	if err != nil || acted {
		t.Fatalf("in Trash: acted=%v err=%v, want nothing done", acted, err)
	}
	if _, err := database.GetMessage(msg.ID); err != nil {
		t.Errorf("the rule erased mail from Trash: %v", err)
	}
}

// deleteRuleFixture is an account whose only folder is an Inbox with one message.
func deleteRuleFixture(t *testing.T) (*db.DB, db.Mailbox, db.Message) {
	t.Helper()
	database, err := db.OpenPath(t.TempDir() + "/mail.db")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { database.Close() })
	accountID, err := database.AddAccount("", "Personal", "")
	if err != nil {
		t.Fatal(err)
	}
	inbox := db.Mailbox{AccountID: accountID, Name: "INBOX", DisplayName: "INBOX", Delimiter: "/"}
	if inbox.ID, err = database.UpsertMailbox(inbox); err != nil {
		t.Fatal(err)
	}
	if err := database.UpsertMessage(db.Message{MailboxID: inbox.ID, UID: 1, From: "news@example.com", Subject: "weekly"}); err != nil {
		t.Fatal(err)
	}
	messages, err := database.ListMessages(inbox.ID)
	if err != nil || len(messages) != 1 {
		t.Fatalf("messages: %v %v", messages, err)
	}
	return database, inbox, messages[0]
}

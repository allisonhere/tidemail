package retention

import (
	"context"
	"fmt"
	"net"
	"testing"
	"time"

	"github.com/emersion/go-imap/v2"
	"github.com/emersion/go-imap/v2/imapclient"
	"github.com/emersion/go-imap/v2/imapserver"
	"github.com/emersion/go-imap/v2/imapserver/imapmemserver"

	"github.com/allisonhere/tidemail/internal/config"
	"github.com/allisonhere/tidemail/internal/db"
	imapc "github.com/allisonhere/tidemail/internal/imap"
)

// A real server end to end: UID SEARCH BEFORE, the protections, the batched
// MOVE, and the cache following the server.
func TestRunAgainstAnIMAPServer(t *testing.T) {
	memServer := imapmemserver.New()
	user := imapmemserver.NewUser("testuser", "testpass")
	memServer.AddUser(user)
	for _, name := range []string{"INBOX", "Alerts", "Trash"} {
		if err := user.Create(name, nil); err != nil {
			t.Fatal(err)
		}
	}
	srv := imapserver.New(&imapserver.Options{
		NewSession: func(*imapserver.Conn) (imapserver.Session, *imapserver.GreetingData, error) {
			return memServer.NewSession(), nil, nil
		},
		InsecureAuth: true,
	})
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	go srv.Serve(ln) //nolint:errcheck
	defer func() { srv.Close(); ln.Close() }()
	port := ln.Addr().(*net.TCPAddr).Port

	raw := func() *imapclient.Client {
		conn, err := net.Dial("tcp", fmt.Sprintf("127.0.0.1:%d", port))
		if err != nil {
			t.Fatal(err)
		}
		c := imapclient.New(conn, nil)
		if err := c.Login("testuser", "testpass").Wait(); err != nil {
			t.Fatal(err)
		}
		return c
	}
	admin := raw()
	defer admin.Close()
	appendMsg := func(mailbox string, when time.Time, flags ...imap.Flag) uint32 {
		body := fmt.Sprintf("Subject: m %d\r\n\r\nbody", when.UnixNano())
		cmd := admin.Append(mailbox, int64(len(body)), &imap.AppendOptions{Flags: flags, Time: when})
		cmd.Write([]byte(body)) //nolint:errcheck
		cmd.Close()
		data, err := cmd.Wait()
		if err != nil {
			t.Fatal(err)
		}
		return uint32(data.UID)
	}
	count := func(mailbox string) int {
		sel, err := admin.Select(mailbox, &imap.SelectOptions{ReadOnly: true}).Wait()
		if err != nil {
			t.Fatal(err)
		}
		return int(sel.NumMessages)
	}

	old := time.Now().AddDate(0, 0, -40)
	oldSeen := []uint32{
		appendMsg("Alerts", old, imap.FlagSeen),
		appendMsg("Alerts", old.Add(time.Minute), imap.FlagSeen),
		appendMsg("Alerts", old.Add(2*time.Minute), imap.FlagSeen),
	}
	unread := appendMsg("Alerts", old)
	starred := appendMsg("Alerts", old, imap.FlagSeen, imap.FlagFlagged)
	fresh := appendMsg("Alerts", time.Now(), imap.FlagSeen)

	// The cache: the same six messages, numbered by the server's UIDVALIDITY.
	t.Setenv("XDG_DATA_HOME", t.TempDir())
	database, err := db.Open()
	if err != nil {
		t.Fatal(err)
	}
	defer database.Close()
	account, _ := database.AddAccount("", "A", "")
	srcID, _ := database.UpsertMailbox(db.Mailbox{AccountID: account, Name: "Alerts", Delimiter: "/"})
	database.UpsertMailbox(db.Mailbox{AccountID: account, Name: "Trash", Delimiter: "/"})
	sel, err := admin.Select("Alerts", &imap.SelectOptions{ReadOnly: true}).Wait()
	if err != nil {
		t.Fatal(err)
	}
	database.SetMailboxUIDValidity(srcID, sel.UIDValidity)
	for _, u := range append([]uint32{unread, starred, fresh}, oldSeen...) {
		database.UpsertMessage(db.Message{MailboxID: srcID, UID: u, Subject: fmt.Sprint(u), Read: u != unread})
	}

	client := imapc.New(config.AccountConfig{IMAPHost: "127.0.0.1", IMAPPort: port, User: "testuser", Password: "testpass"})
	if err := client.Connect(context.Background()); err != nil {
		t.Fatal(err)
	}
	defer client.Close()

	p := db.RetentionPolicy{AccountID: account, Mailbox: "Alerts", Days: 14, Action: db.RetentionTrash, ProtectStarred: true, ProtectUnread: true, Enabled: true}
	pv, err := Check(context.Background(), database, client, p, time.Now())
	if err != nil || pv.Total != 5 || pv.Eligible != 3 || pv.Protected != 2 {
		t.Fatalf("Check = %+v, %v; want 3 of 5 movable (the unread and the starred stay)", pv, err)
	}
	if count("Alerts") != 6 || count("Trash") != 0 {
		t.Fatal("a preview must not move anything")
	}

	res, err := Run(context.Background(), database, client, p, time.Now(), ManualCap)
	if err != nil || res.Moved != 3 || res.Protected != 2 || res.More {
		t.Fatalf("Run = %+v, %v", res, err)
	}
	if got, trash := count("Alerts"), count("Trash"); got != 3 || trash != 3 {
		t.Fatalf("server: Alerts %d, Trash %d; want 3 and 3", got, trash)
	}
	if cached, _ := database.ListMessages(srcID); len(cached) != 3 {
		t.Fatalf("cache has %d messages, want the 3 that stayed", len(cached))
	}

	// Nothing more is due; running again moves nothing.
	res, err = Run(context.Background(), database, client, p, time.Now(), ManualCap)
	if err != nil || res.Moved != 0 {
		t.Fatalf("second run = %+v, %v", res, err)
	}
}

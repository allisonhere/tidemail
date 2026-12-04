package imap

import (
	"context"
	"fmt"
	"net"
	"testing"

	"github.com/allisonhere/tidemail/internal/config"
	"github.com/emersion/go-imap/v2/imapclient"
)

// purgeFixture connects a raw client to the test server, creates Trash and
// returns a helper that appends a message with the given Message-ID.
func purgeFixture(t *testing.T, port int) func(mailbox, messageID string) uint32 {
	t.Helper()
	conn, err := net.Dial("tcp", fmt.Sprintf("127.0.0.1:%d", port))
	if err != nil {
		t.Fatal(err)
	}
	raw := imapclient.New(conn, nil)
	t.Cleanup(func() { raw.Close() })
	if err := raw.Login("testuser", "testpass").Wait(); err != nil {
		t.Fatal(err)
	}
	if err := raw.Create("Trash", nil).Wait(); err != nil {
		t.Fatal(err)
	}
	return func(mailbox, messageID string) uint32 {
		body := fmt.Sprintf("Message-ID: %s\r\nSubject: purge test\r\n\r\nbody", messageID)
		cmd := raw.Append(mailbox, int64(len(body)), nil)
		_, _ = cmd.Write([]byte(body))
		_ = cmd.Close()
		data, err := cmd.Wait()
		if err != nil {
			t.Fatal(err)
		}
		return uint32(data.UID)
	}
}

func serverUIDs(t *testing.T, c *Client, mailbox string) []uint32 {
	t.Helper()
	state, _, err := c.ServerState(context.Background(), mailbox)
	if err != nil {
		t.Fatal(err)
	}
	var uids []uint32
	for _, m := range state {
		uids = append(uids, m.UID)
	}
	return uids
}

func TestPurgeViaTrashErasesOnlyWhatItMoved(t *testing.T) {
	port, cleanup := startTestServer(t)
	defer cleanup()
	appendTo := purgeFixture(t, port)
	older := appendTo("Trash", "<same@example.test>") // an earlier Trash message with the same Message-ID
	target := appendTo("INBOX", "<same@example.test>")
	other := appendTo("INBOX", "<other@example.test>")

	c := New(config.AccountConfig{IMAPHost: "127.0.0.1", IMAPPort: port, User: "testuser", Password: "testpass"})
	ctx := context.Background()
	if err := c.Connect(ctx); err != nil {
		t.Fatal(err)
	}
	defer c.Close()

	if err := c.PurgeViaTrash(ctx, "INBOX", "Trash", []PurgeMessage{{UID: target, MessageID: "<same@example.test>"}}); err != nil {
		t.Fatalf("PurgeViaTrash: %v", err)
	}
	if got := serverUIDs(t, c, "INBOX"); len(got) != 1 || got[0] != other {
		t.Fatalf("INBOX = %v, want only the untouched message %d", got, other)
	}
	if got := serverUIDs(t, c, "Trash"); len(got) != 1 || got[0] != older {
		t.Fatalf("Trash = %v, want only the older message %d", got, older)
	}
}

func TestPurgeViaTrashLeavesNothingInTrash(t *testing.T) {
	port, cleanup := startTestServer(t)
	defer cleanup()
	appendTo := purgeFixture(t, port)
	a := appendTo("INBOX", "<a@example.test>")
	b := appendTo("INBOX", "<b@example.test>")

	c := New(config.AccountConfig{IMAPHost: "127.0.0.1", IMAPPort: port, User: "testuser", Password: "testpass"})
	ctx := context.Background()
	if err := c.Connect(ctx); err != nil {
		t.Fatal(err)
	}
	defer c.Close()

	msgs := []PurgeMessage{{UID: a, MessageID: "<a@example.test>"}, {UID: b, MessageID: "<b@example.test>"}}
	if err := c.PurgeViaTrash(ctx, "INBOX", "Trash", msgs); err != nil {
		t.Fatalf("PurgeViaTrash: %v", err)
	}
	if got := serverUIDs(t, c, "INBOX"); len(got) != 0 {
		t.Fatalf("INBOX still holds %v", got)
	}
	if got := serverUIDs(t, c, "Trash"); len(got) != 0 {
		t.Fatalf("Trash still holds %v", got)
	}
}

func TestPurgeViaTrashRefusesMessageWithoutMessageID(t *testing.T) {
	port, cleanup := startTestServer(t)
	defer cleanup()
	appendTo := purgeFixture(t, port)
	uid := appendTo("INBOX", "<a@example.test>")

	c := New(config.AccountConfig{IMAPHost: "127.0.0.1", IMAPPort: port, User: "testuser", Password: "testpass"})
	ctx := context.Background()
	if err := c.Connect(ctx); err != nil {
		t.Fatal(err)
	}
	defer c.Close()

	if err := c.PurgeViaTrash(ctx, "INBOX", "Trash", []PurgeMessage{{UID: uid}}); err == nil {
		t.Fatal("a message with no Message-ID must be refused")
	}
	if got := serverUIDs(t, c, "INBOX"); len(got) != 1 || got[0] != uid {
		t.Fatalf("the refused message was touched: INBOX = %v", got)
	}
}

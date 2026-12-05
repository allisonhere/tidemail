package mailcore

import (
	"bytes"
	"context"
	"encoding/base64"
	"strings"
	"testing"
)

func TestReadableMessageLeavesAFileOnTheServerUntilItIsOpened(t *testing.T) {
	account := startIMAP(t)
	file := bytes.Repeat([]byte("0123456789abcdef"), 25_000)
	encoded := base64.StdEncoding.EncodeToString(file)
	var lines strings.Builder
	for len(encoded) > 76 {
		lines.WriteString(encoded[:76] + "\r\n")
		encoded = encoded[76:]
	}
	lines.WriteString(encoded)
	raw := "From: Alice <alice@example.test>\r\nTo: bob@example.test\r\nSubject: with a file\r\nMIME-Version: 1.0\r\n" +
		"Content-Type: multipart/mixed; boundary=b1\r\n\r\n" +
		"--b1\r\nContent-Type: text/plain\r\n\r\nHere it is.\r\n" +
		"--b1\r\nContent-Type: application/zip\r\nContent-Disposition: attachment; filename=\"backup.zip\"\r\n" +
		"Content-Transfer-Encoding: base64\r\n\r\n" + lines.String() + "\r\n--b1--\r\n"
	uid := seedRaw(t, account, "INBOX", raw, false)
	c := connect(t, account)
	ctx := context.Background()

	m, err := c.FetchReadableMessage(ctx, "INBOX", uid)
	if err != nil {
		t.Fatal(err)
	}
	if m.Subject != "with a file" || m.BodyText != "Here it is." || len(m.Attachments) != 1 {
		t.Fatalf("unexpected message: %q %q, %d attachments", m.Subject, m.BodyText, len(m.Attachments))
	}
	att := m.Attachments[0]
	if att.Filename != "backup.zip" || att.Part == "" || len(att.Data) != 0 {
		t.Fatalf("the file should be listed and left on the server: %q part %q, %d bytes", att.Filename, att.Part, len(att.Data))
	}
	if att.Size < int64(len(file))*95/100 || att.Size > int64(len(file))*105/100 {
		t.Errorf("the file is listed as %d bytes, want about %d", att.Size, len(file))
	}

	data, err := c.FetchAttachment(ctx, "INBOX", uid, att.Part)
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(data, file) {
		t.Errorf("the attachment came back as %d bytes that differ from the %d sent", len(data), len(file))
	}
	if _, err := c.FetchAttachment(ctx, "INBOX", uid, "9"); err == nil {
		t.Error("a part the message does not have should fail")
	}

	whole, err := c.FetchMessage(ctx, uid)
	if err != nil {
		t.Fatal(err)
	}
	if len(whole.Attachments) != 1 || whole.Attachments[0].Part != "" || !bytes.Equal(whole.Attachments[0].Data, file) {
		t.Errorf("FetchMessage should still return the file itself")
	}
}

func TestRefreshMailboxSendsNewMailAndCurrentFlagsOnly(t *testing.T) {
	account := startIMAP(t)
	one := seed(t, account, "INBOX", "one", "first body", false)
	two := seed(t, account, "INBOX", "two", "second body", false)
	c := connect(t, account)
	ctx := context.Background()

	first, epoch, err := c.RefreshMailbox(ctx, "INBOX", 10, nil, 0)
	if err != nil || len(first) != 2 || epoch == 0 {
		t.Fatalf("first refresh: %v, epoch %d, %v", uids(first), epoch, err)
	}
	if first[0].Subject != "one" || first[1].BodyText != "second body" {
		t.Fatalf("with nothing held every message should be complete: %+v", first)
	}

	if err := c.SetRead(ctx, one, true); err != nil {
		t.Fatal(err)
	}
	three := seed(t, account, "INBOX", "three", "third body", false)
	next, again, err := c.RefreshMailbox(ctx, "INBOX", 10, []uint32{one, two}, epoch)
	if err != nil || again != epoch || len(next) != 3 {
		t.Fatalf("second refresh: %v, epoch %d, %v", uids(next), again, err)
	}
	if next[0].UID != one || next[0].Subject != "" || !next[0].Read {
		t.Errorf("a held message should carry its UID and current flags only: %+v", next[0])
	}
	if next[1].UID != two || next[1].Subject != "" || next[1].Read {
		t.Errorf("a held message should carry its UID and current flags only: %+v", next[1])
	}
	if next[2].UID != three || next[2].Subject != "three" || next[2].BodyText != "third body" {
		t.Errorf("new mail should be complete: %+v", next[2])
	}
}

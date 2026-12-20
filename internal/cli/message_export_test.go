package cli

import (
	"bytes"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/allisonhere/tidemail/internal/db"
	"github.com/allisonhere/tidemail/internal/filename"
)

func TestMessageExportWritesExactSource(t *testing.T) {
	raw := "Message-ID: <export-test@example.com>\r\nSubject: Receipt\r\nContent-Type: text/plain\r\n\r\nexact body \xff bytes\r\n"
	id, port, client, appended := imapMessageFixture(t, raw, "<export-test@example.com>")
	database, err := db.Open()
	if err != nil {
		t.Fatal(err)
	}
	m, err := database.GetMessage(id)
	database.Close()
	if err != nil {
		t.Fatal(err)
	}
	name := filename.Message(m.Date, m.Subject)
	target := filepath.Join(t.TempDir(), "archive")
	export := func(args ...string) (int, string) {
		var out, diag bytes.Buffer
		code := RunMailRead("messages", append([]string{"export", fmt.Sprintf("cache:%d", id), "--out", target}, args...), &out, &diag)
		return code, out.String() + diag.String()
	}

	// The file holds the body and the attachments, so agents need both grants.
	for _, permissions := range []string{`'messages.read'`, `'attachments.read'`} {
		imapAccountConfig(t, permissions, port)
		if code, out := export("--agent", "--json"); code != 3 || !strings.Contains(out, "permission_denied") {
			t.Fatalf("%s alone: %d %s", permissions, code, out)
		}
	}
	imapAccountConfig(t, `'messages.read', 'attachments.read'`, port)
	if err := os.MkdirAll(target, 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(target, name), []byte("keep"), 0o600); err != nil {
		t.Fatal(err)
	}
	code, out := export("--agent", "--json")
	if code != 0 {
		t.Fatalf("%d %s", code, out)
	}
	var envelope struct {
		Data struct {
			Items []struct {
				Name, Path, Type string
				Size             int
			}
		}
	}
	if err := json.Unmarshal([]byte(out), &envelope); err != nil || len(envelope.Data.Items) != 1 {
		t.Fatalf("%v %s", err, out)
	}
	item := envelope.Data.Items[0]
	if item.Type != "message/rfc822" || item.Size != len(raw) || filepath.Dir(item.Path) != target || filepath.Base(item.Path) == name {
		t.Fatalf("item %+v; want a new file beside the existing %s", item, name)
	}
	if got, err := os.ReadFile(item.Path); err != nil || string(got) != raw {
		t.Fatalf("saved %q, %v; want the exact source", got, err)
	}
	if got, _ := os.ReadFile(filepath.Join(target, name)); string(got) != "keep" {
		t.Fatal("overwrote an existing file")
	}
	assertUnread(t, client, appended.UID)

	// A failed fetch creates no output.
	target = filepath.Join(t.TempDir(), "failed")
	database, err = db.Open()
	if err != nil {
		t.Fatal(err)
	}
	err = database.SetMailboxUIDValidity(m.MailboxID, appended.UIDValidity+1)
	database.Close()
	if err != nil {
		t.Fatal(err)
	}
	if code, out := export("--json"); code != 1 || !strings.Contains(out, "message_fetch_failed") {
		t.Fatalf("%d %s", code, out)
	}
	if _, err := os.Stat(target); !os.IsNotExist(err) {
		t.Fatalf("failed fetch created output: %v", err)
	}

	for _, args := range [][]string{{"export"}, {"export", "cache:0", "--out", target}, {"export", fmt.Sprint(id)}} {
		var out, diag bytes.Buffer
		if code := RunMailRead("messages", append(args, "--json"), &out, &diag); code != 2 || !strings.Contains(out.String(), "invalid_arguments") {
			t.Fatalf("%v: %d %s %s", args, code, &out, &diag)
		}
	}
}

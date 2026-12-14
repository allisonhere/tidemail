package ui

import (
	"strings"
	"testing"
	"time"

	"github.com/charmbracelet/x/ansi"

	"github.com/allisonhere/tidemail/internal/config"
	"github.com/allisonhere/tidemail/internal/db"
)

// attachmentModel stores three INBOX messages (a PDF attachment, an inline
// logo only, and none) and loads them into a model the way a folder load does.
func attachmentModel(t *testing.T, cfg config.Config) Model {
	t.Helper()
	database := newContactTestDB(t)
	acct, err := database.AddAccount("a", "A", "")
	if err != nil {
		t.Fatal(err)
	}
	box, err := database.UpsertMailbox(db.Mailbox{AccountID: acct, Name: "INBOX"})
	if err != nil {
		t.Fatal(err)
	}
	now := time.Now()
	for i, s := range []struct {
		subject string
		att     *db.Attachment
	}{
		{"Invoice attached", &db.Attachment{Filename: "invoice.pdf", ContentType: "application/pdf", Data: []byte("x")}},
		{"Newsletter with logo", &db.Attachment{Filename: "logo.png", ContentType: "image/png", Inline: true, Data: []byte("x")}},
		{"Plain note", nil},
	} {
		msg := db.Message{MailboxID: box, UID: uint32(i + 1), Subject: s.subject, Date: now.Add(-time.Duration(i) * time.Minute), HasAttachment: s.att != nil}
		if err := database.UpsertMessage(msg); err != nil {
			t.Fatal(err)
		}
		if s.att != nil {
			var id int64
			if err := database.QueryRow(`SELECT id FROM messages WHERE mailbox_id = ? AND uid = ?`, box, i+1).Scan(&id); err != nil {
				t.Fatal(err)
			}
			if _, err := database.SaveAttachment(id, *s.att); err != nil {
				t.Fatal(err)
			}
		}
	}
	msgs, err := database.ListMessages(box)
	if err != nil {
		t.Fatal(err)
	}
	m := NewModel(database, cfg, "dev", false)
	m.width, m.height = 100, 20
	m.sidebarRows = []sidebarRow{{kind: rowKindMailbox, accountID: acct, mailboxID: box}}
	m.messages = msgs
	m.applyFilter()
	m.messageCursor = -1 // keep rows off the cursor style
	return m
}

func rowFor(t *testing.T, m Model, subject string) string {
	t.Helper()
	return lineContaining(t, ansi.Strip(m.renderMessagesPane()), subject)
}

// A message with a file attachment shows @ next to the star; an inline logo
// alone and a plain message show blank space, and subjects stay aligned (#246).
func TestAttachmentMarkerOnRows(t *testing.T) {
	m := attachmentModel(t, config.DefaultConfig())
	invoice := rowFor(t, m, "Invoice attached")
	logo := rowFor(t, m, "Newsletter with logo")
	plain := rowFor(t, m, "Plain note")
	if !strings.Contains(invoice, "@ ") {
		t.Fatalf("file attachment row lacks the marker: %q", invoice)
	}
	if strings.Contains(logo, "@") || strings.Contains(plain, "@") {
		t.Fatalf("rows without a file attachment show a marker:\n%q\n%q", logo, plain)
	}
	if a, b := strings.Index(invoice, "Invoice"), strings.Index(plain, "Plain note"); a != b {
		t.Fatalf("subjects not aligned: %d vs %d\n%q\n%q", a, b, invoice, plain)
	}
}

// Users who already run a Nerd Font style get the paperclip glyph; icons off
// and the Plain UI keep @.
func TestAttachmentMarkerGlyph(t *testing.T) {
	cfg := config.DefaultConfig()
	cfg.Display.TagStyle = config.TagStyleIcons
	if row := rowFor(t, attachmentModel(t, cfg), "Invoice attached"); !strings.Contains(row, "\uf0c6") {
		t.Fatalf("Nerd Font style should use the paperclip glyph: %q", row)
	}
	cfg.Display.Icons = false
	if row := rowFor(t, attachmentModel(t, cfg), "Invoice attached"); !strings.Contains(row, "@ ") || strings.Contains(row, "\uf0c6") {
		t.Fatalf("icons off should use @: %q", row)
	}
}

// A collapsed conversation shows the marker when any of its messages has a
// file attachment.
func TestAttachmentMarkerOnCollapsedThread(t *testing.T) {
	m := attachmentModel(t, config.DefaultConfig())
	withFile := db.Message{ID: 900, HasAttachment: true}
	m.fileAttachments[900] = true
	thread := messageThread{Count: 2, Messages: []db.Message{{ID: 901}, withFile}}
	if !m.rowHasFileAttachment(db.Message{ID: 901}, thread) {
		t.Fatal("collapsed thread with an attachment in a later message shows no marker")
	}
	if m.rowHasFileAttachment(db.Message{ID: 901}, messageThread{}) {
		t.Fatal("single message without an attachment shows a marker")
	}
}

// The marker sits right after the star's cell, keeping the star column's
// trailing cell (a space, or the conversation chevron) before the sender.
func TestAttachmentMarkerSitsAfterStar(t *testing.T) {
	for _, c := range []struct{ star, marker, want string }{
		{"★ ", "@", "★@ "},
		{"  ", "@", " @ "},
		{"★▸", "@", "★@▸"},
		{"* ", " ", "*  "},
		{"★ ", "\uf0c6", "★\uf0c6 "},
	} {
		if got := withAttachmentMarker(c.star, c.marker); got != c.want {
			t.Errorf("withAttachmentMarker(%q, %q) = %q, want %q", c.star, c.marker, got, c.want)
		}
	}
}

package mailapp

import (
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/allisonhere/tidemail/internal/config"
	"github.com/allisonhere/tidemail/internal/db"
	"github.com/allisonhere/tidemail/internal/smtp"
)

func TestPrepareComposeUsesTheIdentitySignatures(t *testing.T) {
	accountHTML := writeSig(t, "<p>Atlas HTML</p>")
	identityHTML := writeSig(t, "<p>Ambers HTML</p>")
	account := config.AccountConfig{
		User: "james@atlas.example", From: "james@atlas.example",
		Signature: "Atlas text", SignatureHTMLFile: accountHTML,
		Identities: []config.IdentityConfig{
			{From: "James <james@ambers.example>", Signature: "Ambers text", SignatureHTMLFile: identityHTML},
			{From: "html@ambers.example", SignatureHTMLFile: identityHTML},
		},
	}
	tests := []struct {
		name, from, wantText, wantHTML, notText, notHTML string
	}{
		{"account", "", "Atlas text", "Atlas HTML", "Ambers text", "Ambers HTML"},
		{"identity", "James <james@ambers.example>", "Ambers text", "Ambers HTML", "Atlas text", "Atlas HTML"},
		{"identity text falls back", "html@ambers.example", "Atlas text", "Ambers HTML", "Ambers text", "Atlas HTML"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			m, err := PrepareCompose(account.ForSender(tt.from), db.Draft{To: "r@example.com", BodyText: "Hi\n\n⁂\n\n> quoted\n"})
			if err != nil {
				t.Fatal(err)
			}
			if !strings.Contains(m.Body, "-- \n"+tt.wantText) || strings.Contains(m.Body, tt.notText) {
				t.Fatalf("plain part = %q, want the %q signature only", m.Body, tt.wantText)
			}
			if !strings.Contains(m.HTMLBody, tt.wantHTML) || strings.Contains(m.HTMLBody, tt.notHTML) {
				t.Fatalf("HTML part = %q, want the %q signature only", m.HTMLBody, tt.wantHTML)
			}
			if at, quote := strings.Index(m.Body, tt.wantText), strings.Index(m.Body, "> quoted"); at < 0 || at > quote {
				t.Fatalf("signature not placed at the marker, above the quote: %q", m.Body)
			}
		})
	}
}

func TestQueuedIdentityResolves(t *testing.T) {
	database, err := db.OpenPath(filepath.Join(t.TempDir(), "mail.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = database.Close() })
	account := config.AccountConfig{ID: "atlas", Name: "Atlas", User: "james@atlas.example", From: "james@atlas.example",
		Identities: []config.IdentityConfig{{From: "James <james@ambers.example>"}}}

	enqueue := func(sender string) db.OutboxItem {
		t.Helper()
		draft := db.Draft{SenderFrom: sender, To: "person@example.com"}
		id, err := Enqueue(database, config.Config{}, account, smtp.OutgoingMessage{From: sender, To: []string{draft.To}}, draft, time.Now())
		if err != nil {
			t.Fatal(err)
		}
		item, err := database.GetOutbox(id)
		if err != nil {
			t.Fatal(err)
		}
		return item
	}

	identity := enqueue("James <JAMES@ambers.example>")
	resolved, err := OutboxMessage(identity, account)
	if err != nil || resolved.From != "James <JAMES@ambers.example>" {
		t.Fatalf("identity: From = %q, err = %v", resolved.From, err)
	}
	if _, err := OutboxMessage(enqueue("stranger@example.com"), account); err == nil {
		t.Fatal("an address that is neither an alias nor an identity was accepted")
	}
	account.Identities = nil
	if _, err := OutboxMessage(identity, account); err == nil {
		t.Fatal("a removed identity was still accepted")
	}
}

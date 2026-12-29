package mailapp

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/allisonhere/tidemail/internal/config"
	"github.com/allisonhere/tidemail/internal/db"
	"github.com/allisonhere/tidemail/internal/smtp"
)

func TestFormatFor(t *testing.T) {
	html, text := &db.Message{BodyHTML: "<p>x</p>", BodyText: "x"}, &db.Message{BodyText: "x"}
	for _, tc := range []struct {
		setting  string
		original *db.Message
		want     string
	}{
		{"", nil, FormatHTML}, {"", text, FormatHTML}, {"typo", nil, FormatHTML},
		{config.MailFormatPlain, nil, FormatPlain}, {config.MailFormatPlain, html, FormatPlain},
		{config.MailFormatMatch, nil, FormatPlain}, {config.MailFormatMatch, text, FormatPlain}, {config.MailFormatMatch, html, FormatHTML},
	} {
		if got := FormatFor(config.AccountConfig{MailFormat: tc.setting}, tc.original); got != tc.want {
			t.Errorf("%q answering %+v = %q, want %q", tc.setting, tc.original, got, tc.want)
		}
	}
}

func TestWrapPlain(t *testing.T) {
	words := strings.TrimSpace(strings.Repeat("word ", 20)) // 99 columns
	link := "https://example.com/" + strings.Repeat("x", 90)
	for name, tc := range map[string]struct{ in, want string }{
		"short":            {"one\n\ntwo", "one\n\ntwo"},
		"paragraph":        {words, words[:69] + "\n" + words[70:]},
		"quote":            {"> " + words, "> " + words},
		"indented code":    {"    " + words, "    " + words},
		"fenced code":      {"```\n" + words + "\n```", "```\n" + words + "\n```"},
		"table":            {"| " + words, "| " + words},
		"list item":        {"- " + words, "- " + words[:69] + "\n  " + words[70:]},
		"numbered item":    {"12. " + words, "12. " + words[:64] + "\n    " + words[65:]},
		"link stays whole": {"See " + link + " now", "See\n" + link + "\nnow"},
		"no false quote":   {words[:69] + " > more", words[:69] + " >\nmore"},
	} {
		if got := wrapPlain(tc.in); got != tc.want {
			t.Errorf("%s:\n%q\nwant\n%q", name, got, tc.want)
		}
	}
}

func TestPlainTextMailHasNoHTML(t *testing.T) {
	page := filepath.Join(t.TempDir(), "sig.html")
	if err := os.WriteFile(page, []byte("<b>Alex</b>"), 0o600); err != nil {
		t.Fatal(err)
	}
	long := strings.TrimSpace(strings.Repeat("ports ", 20))
	sig := "Alex " + strings.Repeat("x", 80) + " Rivera"
	account := config.AccountConfig{User: "alex@example.com", MailFormat: config.MailFormatPlain, Signature: sig, SignatureHTMLFile: page}
	draft := db.Draft{To: "list@example.org", Subject: "s", BodyText: "**Hi** " + long + "\n\n" + SignatureMarker + "\n"}

	msg, err := PrepareCompose(account, draft)
	if err != nil {
		t.Fatal(err)
	}
	if msg.HTMLBody != "" || msg.InlineImages != nil {
		t.Fatalf("plain text mail carries HTML: %q", msg.HTMLBody)
	}
	if !strings.HasPrefix(msg.Body, "**Hi** ports") || !strings.HasSuffix(msg.Body, "-- \n"+sig+"\n") {
		t.Fatalf("body = %q", msg.Body)
	}
	msg.Attachments = []smtp.Attachment{{Name: "a.txt", Data: []byte("x")}}
	msg.EnsureIdentity(msg.From)
	if raw := string(smtp.BuildRaw(account, msg)); strings.Contains(raw, "text/html") || !strings.Contains(raw, "text/plain") {
		t.Fatalf("raw message:\n%s", raw)
	}

	// The message's own format wins over the account's.
	draft.Format = FormatHTML
	if msg, err = PrepareCompose(account, draft); err != nil || !strings.Contains(msg.HTMLBody, "<strong>Hi</strong>") || !strings.Contains(msg.HTMLBody, "<b>Alex</b>") {
		t.Fatalf("html = %q, err = %v", msg.HTMLBody, err)
	}
	draft.BodyText, draft.Format = "Hi", FormatPlain
	if msg, err = Prepare(config.AccountConfig{User: "a@example.com", Signature: "A"}, draft, true); err != nil || msg.HTMLBody != "" || msg.Body != "Hi\n\n-- \nA\n" {
		t.Fatalf("CLI message = %+v, err = %v", msg, err)
	}
	// A broken HTML signature can't stop mail that would not use it.
	account.SignatureHTMLFile = page + ".missing.html"
	if _, err := PrepareCompose(account, db.Draft{To: "a@example.org", BodyText: SignatureMarker}); err != nil {
		t.Fatal(err)
	}
	if raw := string(smtpRaw(account, db.Draft{To: "a@example.org", BodyText: "x"})); strings.Contains(raw, "text/html") {
		t.Fatal("the synced draft of a plain text message has an HTML part")
	}
}

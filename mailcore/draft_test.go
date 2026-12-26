package mailcore

import (
	"bytes"
	"io"
	"net/mail"
	"strings"
	"testing"
)

func TestBuildDraftCarriesMessageIDAndAllowsNoRecipients(t *testing.T) {
	account := Account{User: "me@example.com", From: "me@example.com"}
	raw, id := BuildDraft(account, OutgoingMessage{From: "me@example.com", Subject: "Hello", Body: "Body text"})
	text := string(raw)
	if id == "" || !strings.Contains(text, "Message-ID: "+id) {
		t.Fatalf("draft should carry its Message-ID %q:\n%s", id, text)
	}
	for _, want := range []string{"From: me@example.com", "Subject: Hello", "Body text"} {
		if !strings.Contains(text, want) {
			t.Errorf("draft missing %q:\n%s", want, text)
		}
	}
}

// A reply copies the original's Message-ID and References. A line break in one
// must not become a header of its own.
func TestReplyHeadersCannotAddHeaders(t *testing.T) {
	raw, _ := BuildDraft(Account{User: "me@example.com"}, OutgoingMessage{
		From: "me@example.com", To: []string{"a@x.com"}, BCC: []string{"hidden@x.com"}, Subject: "S", Body: "B",
		InReplyTo: "<a@b>\r\nBcc: evil@example.com", References: "<a@b>\r\n <c@d>\n\r\nInjected body",
	})
	msg, err := mail.ReadMessage(bytes.NewReader(raw))
	if err != nil {
		t.Fatal(err)
	}
	if got := msg.Header["Bcc"]; len(got) != 1 || got[0] != "hidden@x.com" {
		t.Errorf("Bcc = %q, want only the draft's own", got)
	}
	if got := strings.Join(strings.Fields(msg.Header.Get("References")), " "); got != "<a@b> <c@d> Injected body" {
		t.Errorf("References = %q", got)
	}
	if body, _ := io.ReadAll(msg.Body); strings.Contains(string(body), "Injected") {
		t.Errorf("a header broke into the body: %q", body)
	}
}

func TestBuildDraftIncludesAttachmentsAndRecipients(t *testing.T) {
	account := Account{User: "me@example.com"}
	raw, _ := BuildDraft(account, OutgoingMessage{
		From: "me@example.com", To: []string{"a@x.com"}, CC: []string{"b@y.com"}, Subject: "S", Body: "B",
		Attachments: []OutgoingAttachment{{Name: "note.txt", Data: []byte("hi")}},
	})
	text := string(raw)
	for _, want := range []string{"To: a@x.com", "Cc: b@y.com", "note.txt", "multipart/mixed"} {
		if !strings.Contains(text, want) {
			t.Errorf("draft missing %q", want)
		}
	}
}

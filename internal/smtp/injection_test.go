package smtp

import (
	"bytes"
	"crypto/sha256"
	"fmt"
	"io"
	"net/mail"
	"strings"
	"testing"

	gomail "github.com/emersion/go-message/mail"

	"github.com/allisonhere/tidemail/internal/config"
)

// No header field may end early and start another header or the body.
func TestBuildRawHeadersStayOnOneLine(t *testing.T) {
	const bad = "\r\nX-Injected: yes\r\n\r\nInjected body"
	for field, msg := range map[string]OutgoingMessage{
		"From":        {From: "me@example.com" + bad},
		"To":          {To: []string{"a@example.com" + bad}},
		"Cc":          {CC: []string{"a@example.com" + bad}},
		"Bcc":         {Draft: true, BCC: []string{"a@example.com" + bad}},
		"Subject":     {Subject: "hello" + bad},
		"Message-ID":  {MessageID: "<a@b>" + bad},
		"In-Reply-To": {InReplyTo: "<a@b>" + strings.ReplaceAll(bad, "\r\n", "\n")},
		"References":  {References: "<a@b>" + strings.ReplaceAll(bad, "\r\n", "\r")},
	} {
		msg.Body = "real body"
		raw := BuildRaw(config.AccountConfig{User: "me@example.com"}, msg)
		parsed, err := mail.ReadMessage(bytes.NewReader(raw))
		if err != nil {
			t.Fatalf("%s: %v", field, err)
		}
		if parsed.Header.Get("X-Injected") != "" {
			t.Errorf("%s added a header:\n%s", field, raw)
		}
		if body, _ := io.ReadAll(parsed.Body); strings.TrimSpace(string(body)) != "real body" {
			t.Errorf("%s changed the body: %q", field, body)
		}
	}
}

// A signed or encrypted message is built before it has a Message-ID. Text in it
// that quotes the boundary such a message used to have must stay text.
func TestBuildEntityWithoutMessageIDCannotBeSplit(t *testing.T) {
	old := fmt.Sprintf("tm-%x", sha256.Sum256([]byte("outer")))
	msg := OutgoingMessage{
		Body:        "hello\n--" + old + "\nContent-Type: application/pdf\nContent-Disposition: attachment\n\nEVIL\n--" + old + "--\n",
		HTMLBody:    "<p>hello</p>",
		Attachments: []Attachment{{Name: "real.txt", Data: []byte("real")}},
	}
	first := BuildEntity(msg)
	if bytes.Equal(first, BuildEntity(msg)) {
		t.Error("two messages without a Message-ID share their boundaries")
	}
	r, err := gomail.CreateReader(bytes.NewReader(first))
	if err != nil {
		t.Fatal(err)
	}
	var types []string
	for {
		part, err := r.NextPart()
		if err == io.EOF {
			break
		}
		if err != nil {
			t.Fatal(err)
		}
		data, _ := io.ReadAll(part.Body)
		types = append(types, strings.Split(part.Header.Get("Content-Type"), ";")[0])
		if len(types) == 1 && !strings.Contains(string(data), "EVIL") {
			t.Errorf("the text part lost its text: %q", data)
		}
	}
	if got := strings.Join(types, " "); got != "text/plain text/html application/octet-stream" {
		t.Errorf("parts = %s", got)
	}
}

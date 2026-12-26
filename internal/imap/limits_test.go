package imap

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"testing"
	"time"
	"unicode/utf8"
)

func lowerLimits(t *testing.T, message, page int64) {
	t.Helper()
	m, p := maxMessageBytes, maxPageBytes
	maxMessageBytes, maxPageBytes = message, page
	t.Cleanup(func() { maxMessageBytes, maxPageBytes = m, p })
}

// sizedMail is a message with one attachment of n bytes.
func sizedMail(subject string, n int) string {
	return strings.ReplaceAll("From: Ann <ann@example.com>\nTo: me@example.com\nSubject: "+subject+
		"\nDate: "+time.Now().UTC().Format(time.RFC1123Z)+"\nMIME-Version: 1.0\nContent-Type: multipart/mixed; boundary=B\n\n--B\nContent-Type: text/plain\n\nwords of "+subject+
		"\n--B\nContent-Type: application/octet-stream\nContent-Disposition: attachment; filename=data.bin\n\n", "\n", "\r\n") +
		strings.Repeat("x", n) + "\r\n--B--\r\n"
}

func TestAPageOfLargeMessagesIsSplitWithoutLosingAny(t *testing.T) {
	port, cleanup := startTestServer(t)
	defer cleanup()
	appendMails(t, port, sizedMail("one", 3000), sizedMail("two", 3000), sizedMail("three", 3000), sizedMail("four", 3000), sizedMail("five", 3000))
	lowerLimits(t, 100_000, 8_000) // two messages a page
	client := backfillTestClient(t, port)
	ctx := context.Background()

	// A new mailbox: the newest page, then older ones until none is left.
	msgs, more, err := client.FetchSincePage(ctx, "INBOX", time.Time{}, 50, nil)
	if err != nil || more || len(msgs) != 2 || msgs[0].UID != 4 || msgs[1].UID != 5 {
		t.Fatalf("first page: %d messages, more=%v, %v", len(msgs), more, err)
	}
	got := 2
	oldest := msgs[0].UID
	for more = true; more; {
		if msgs, more, err = client.FetchOlderThan(ctx, "INBOX", oldest, 50); err != nil || len(msgs) == 0 {
			t.Fatalf("older page below %d: %d messages, %v", oldest, len(msgs), err)
		}
		got += len(msgs)
		if msgs[len(msgs)-1].UID != oldest-1 {
			t.Fatalf("page below %d starts at %d, leaving a gap", oldest, msgs[len(msgs)-1].UID)
		}
		oldest = msgs[0].UID
	}
	if got != 5 || oldest != 1 {
		t.Fatalf("paging back found %d messages down to UID %d, want all 5", got, oldest)
	}

	// New mail in a known mailbox: more is true until every message is in.
	known := map[uint32]bool{}
	for more = true; more; {
		if msgs, more, err = client.FetchSincePage(ctx, "INBOX", time.Now().Add(-48*time.Hour), 50, known); err != nil {
			t.Fatal(err)
		}
		for _, m := range msgs {
			known[m.UID] = true
		}
	}
	if len(known) != 5 {
		t.Fatalf("incremental sync found %d messages, want 5", len(known))
	}
}

func TestAnOversizedMessageIsListedButNotDownloaded(t *testing.T) {
	port, cleanup := startTestServer(t)
	defer cleanup()
	appendMails(t, port, sizedMail("small", 100), sizedMail("huge", 300_000), sizedMail("last", 100))
	lowerLimits(t, 200_000, 1<<20)
	client := backfillTestClient(t, port)
	ctx := context.Background()

	msgs, _, err := client.FetchSincePage(ctx, "INBOX", time.Time{}, 50, nil)
	if err != nil || len(msgs) != 3 {
		t.Fatalf("got %d messages, %v", len(msgs), err)
	}
	huge := msgs[1]
	if huge.Subject != "huge" || !strings.Contains(huge.From, "ann@example.com") {
		t.Errorf("oversized message lost its header: %+v", huge)
	}
	if !strings.HasPrefix(huge.BodyText, "words of huge") || !strings.Contains(huge.BodyText, "too large for TideMail to download") {
		t.Errorf("oversized body = %q", huge.BodyText)
	}
	if len(huge.AttachmentData) != 0 {
		t.Error("an attachment cut short must not be stored as if it were whole")
	}
	for _, i := range []int{0, 2} {
		if len(msgs[i].AttachmentData) != 1 || len(msgs[i].AttachmentData[0].Data) != 100 {
			t.Errorf("message %d beside it was not downloaded whole", i)
		}
	}

	if _, err := client.FetchRaw(ctx, "INBOX", 2); !errors.Is(err, ErrMessageTooLarge) {
		t.Errorf("FetchRaw: %v, want ErrMessageTooLarge", err)
	}
	if raw, err := client.FetchRaw(ctx, "INBOX", 1); err != nil || !strings.Contains(string(raw), "words of small") {
		t.Errorf("FetchRaw of a normal message: %d bytes, %v", len(raw), err)
	}
	if _, err := client.FetchAttachment(ctx, "INBOX", 2, "2"); !errors.Is(err, ErrMessageTooLarge) {
		t.Errorf("FetchAttachment: %v, want ErrMessageTooLarge", err)
	}
	if data, err := client.FetchAttachment(ctx, "INBOX", 1, "2"); err != nil || len(data) != 100 {
		t.Errorf("FetchAttachment of a normal one: %d bytes, %v", len(data), err)
	}
	// Reading leaves the attachment on the server, so the text still opens.
	if m, err := client.FetchReadable(ctx, "INBOX", 2); err != nil || m.BodyText != "words of huge" {
		t.Errorf("FetchReadable: %q, %v", m.BodyText, err)
	}
}

func TestParseBodyBoundsTextAndParts(t *testing.T) {
	old := maxBodyTextBytes
	maxBodyTextBytes = 1001
	t.Cleanup(func() { maxBodyTextBytes = old })
	text, _, _ := parseBody([]byte("Content-Type: text/plain; charset=utf-8\r\n\r\n" + strings.Repeat("é", 5000)))
	if len(text) != 1000 || !utf8.ValidString(text) {
		t.Errorf("text is %d bytes, valid %v; want 1000 whole characters", len(text), utf8.ValidString(text))
	}
	// A text file that was attached is a file: never cut.
	_, _, atts := parseBody([]byte("Content-Type: text/plain\r\nContent-Disposition: attachment; filename=a.txt\r\n\r\n" + strings.Repeat("x", 5000)))
	if len(atts) != 1 || len(atts[0].Data) != 5000 {
		t.Errorf("attached text file was cut: %d attachments", len(atts))
	}

	var raw strings.Builder
	raw.WriteString("Content-Type: multipart/mixed; boundary=B\r\n\r\n")
	for i := range 5000 {
		fmt.Fprintf(&raw, "--B\r\nContent-Type: application/octet-stream\r\n\r\n%d\r\n", i)
	}
	raw.WriteString("--B--\r\n")
	if _, _, atts := parseBody([]byte(raw.String())); len(atts) == 0 || len(atts) > maxBodyParts {
		t.Errorf("parsed %d parts, want at most %d", len(atts), maxBodyParts)
	}
}

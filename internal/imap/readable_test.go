package imap

import (
	"bytes"
	"context"
	"encoding/base64"
	"strings"
	"testing"
	"time"

	"github.com/allisonhere/tidemail/internal/config"
	"github.com/emersion/go-imap/v2"
)

// wrapBase64 encodes data the way mail does: lines of 76 characters.
func wrapBase64(data []byte) string {
	s := base64.StdEncoding.EncodeToString(data)
	var b strings.Builder
	for len(s) > 76 {
		b.WriteString(s[:76] + "\r\n")
		s = s[76:]
	}
	return b.String() + s
}

// A letter with an HTML alternative, an image the HTML embeds, and two files.
func bigMessage(report, photo, logo []byte) string {
	return "From: Alice <alice@example.test>\r\nTo: bob@example.test\r\nSubject: Quarterly report\r\n" +
		"Message-ID: <report@example.test>\r\nMIME-Version: 1.0\r\n" +
		"Content-Type: multipart/mixed; boundary=outer\r\n\r\n" +
		"--outer\r\nContent-Type: multipart/related; boundary=related\r\n\r\n" +
		"--related\r\nContent-Type: multipart/alternative; boundary=alt\r\n\r\n" +
		"--alt\r\nContent-Type: text/plain; charset=utf-8\r\n\r\nThe numbers are attached.\r\n" +
		"--alt\r\nContent-Type: text/html; charset=utf-8\r\n\r\n<p>The numbers are <b>attached</b>.</p><img src=\"cid:logo@example.test\">\r\n" +
		"--alt--\r\n" +
		"--related\r\nContent-Type: image/png\r\nContent-ID: <logo@example.test>\r\nContent-Disposition: inline\r\n" +
		"Content-Transfer-Encoding: base64\r\n\r\n" + wrapBase64(logo) + "\r\n" +
		"--related--\r\n" +
		"--outer\r\nContent-Type: application/pdf; name=\"report.pdf\"\r\nContent-Disposition: attachment; filename=\"report.pdf\"\r\n" +
		"Content-Transfer-Encoding: base64\r\n\r\n" + wrapBase64(report) + "\r\n" +
		"--outer\r\nContent-Type: image/jpeg\r\nContent-Disposition: attachment; filename=\"photo.jpg\"\r\n" +
		"Content-Transfer-Encoding: base64\r\n\r\n" + wrapBase64(photo) + "\r\n" +
		"--outer--\r\n"
}

// binary makes n bytes that are different at every offset a part boundary could fall on.
func binary(seed byte, n int) []byte {
	out := make([]byte, n)
	for i := range out {
		out[i] = byte(i*31+i/251) ^ seed
	}
	return out
}

func appendRaw(t *testing.T, client *Client, raw string) uint32 {
	t.Helper()
	ctx := context.Background()
	if err := client.AppendWithFlags(ctx, "INBOX", []byte(raw), time.Now()); err != nil {
		t.Fatal(err)
	}
	msgs, err := client.FetchSummaries(ctx, "INBOX", 1)
	if err != nil || len(msgs) != 1 {
		t.Fatalf("newest message: %v, %v", msgs, err)
	}
	return msgs[0].UID
}

func TestFetchReadableLeavesFilesOnTheServerAndFetchesThemByPart(t *testing.T) {
	client, log := summaryTestClient(t)
	ctx := context.Background()
	report, photo, logo := binary(1, 300_000), binary(2, 200_000), binary(3, 4_000)
	uid := appendRaw(t, client, bigMessage(report, photo, logo))
	log.mu.Lock()
	log.sections = nil
	log.mu.Unlock()

	m, err := client.FetchReadable(ctx, "INBOX", uid)
	if err != nil {
		t.Fatal(err)
	}
	if m.Subject != "Quarterly report" || m.BodyText != "The numbers are attached." || !strings.Contains(m.BodyHTML, "<b>attached</b>") {
		t.Fatalf("envelope or body wrong: subject %q text %q html %q", m.Subject, m.BodyText, m.BodyHTML)
	}
	if !strings.Contains(m.RawHeaders, "Message-ID: <report@example.test>") {
		t.Errorf("the header block is missing: %q", m.RawHeaders)
	}
	if len(m.AttachmentData) != 3 {
		t.Fatalf("got %d attachments, want the inline image and two files: %+v", len(m.AttachmentData), m.AttachmentData)
	}
	inline, pdf, jpg := m.AttachmentData[0], m.AttachmentData[1], m.AttachmentData[2]
	if !inline.Inline || inline.ContentID != "logo@example.test" || !bytes.Equal(inline.Data, logo) || inline.Part != "" {
		t.Errorf("the embedded image should arrive with the text: inline %v cid %q part %q, %d bytes", inline.Inline, inline.ContentID, inline.Part, len(inline.Data))
	}
	for _, c := range []struct {
		got  string
		name string
		kind string
		part string
		data []byte
	}{{pdf.Filename, "report.pdf", "application/pdf", pdf.Part, report}, {jpg.Filename, "photo.jpg", "image/jpeg", jpg.Part, photo}} {
		if c.got != c.name {
			t.Errorf("attachment name = %q, want %q", c.got, c.name)
		}
		if c.part == "" {
			t.Fatalf("%s should have been left on the server with a part number", c.name)
		}
		data, err := client.FetchAttachment(ctx, "INBOX", uid, c.part)
		if err != nil {
			t.Fatalf("fetch %s: %v", c.name, err)
		}
		if !bytes.Equal(data, c.data) {
			t.Errorf("%s came back as %d bytes that differ from the %d sent", c.name, len(data), len(c.data))
		}
	}
	if len(pdf.Data) != 0 || len(jpg.Data) != 0 || pdf.Inline || jpg.Inline {
		t.Errorf("the files should carry no data yet: pdf %d bytes, jpg %d bytes", len(pdf.Data), len(jpg.Data))
	}
	for _, c := range []struct {
		name string
		size int64
		want int
	}{{"report.pdf", pdf.Size, len(report)}, {"photo.jpg", jpg.Size, len(photo)}} {
		if c.size < int64(c.want)*95/100 || c.size > int64(c.want)*105/100 {
			t.Errorf("%s is listed as %d bytes, want about %d", c.name, c.size, c.want)
		}
	}

	// Nothing but the first slice of the body, the parts' headers and the parts a reader shows may be asked for.
	log.mu.Lock()
	defer log.mu.Unlock()
	wanted := map[string]bool{"1.1.1": true, "1.1.2": true, "1.2": true}
	for _, fetch := range log.sections[:3] {
		for _, section := range fetch {
			path := formatPartPath(section.Part)
			switch {
			case section.Specifier == imap.PartSpecifierHeader, section.Specifier == imap.PartSpecifierMIME:
			case section.Specifier == imap.PartSpecifierText && section.Partial != nil && section.Partial.Offset == 0:
			case section.Specifier == imap.PartSpecifierNone && wanted[path]:
			default:
				t.Errorf("reading the message asked for %q %q %+v", path, section.Specifier, section.Partial)
			}
		}
	}
}

func TestFetchReadableMatchesAWholeFetch(t *testing.T) {
	client, _ := summaryTestClient(t)
	ctx := context.Background()
	uid := appendRaw(t, client, bigMessage(binary(1, 300_000), binary(2, 200_000), binary(3, 4_000)))

	whole, err := client.FetchByUID(ctx, "INBOX", uid)
	if err != nil {
		t.Fatal(err)
	}
	readable, err := client.FetchReadable(ctx, "INBOX", uid)
	if err != nil {
		t.Fatal(err)
	}
	if readable.BodyText != whole.BodyText || readable.BodyHTML != whole.BodyHTML || readable.RawHeaders != whole.RawHeaders {
		t.Errorf("the body differs from a whole fetch")
	}
	if len(readable.AttachmentData) != len(whole.AttachmentData) {
		t.Fatalf("%d attachments, a whole fetch has %d", len(readable.AttachmentData), len(whole.AttachmentData))
	}
	for i, w := range whole.AttachmentData {
		r := readable.AttachmentData[i]
		if r.Filename != w.Filename || r.ContentType != w.ContentType || r.ContentID != w.ContentID || r.Inline != w.Inline || r.Disposition != w.Disposition {
			t.Errorf("attachment %d: %+v, a whole fetch has %+v", i, r.Filename, w.Filename)
		}
	}
}

func TestFetchReadableTakesSmallAndUnsplittableMessagesWhole(t *testing.T) {
	client, log := summaryTestClient(t)
	ctx := context.Background()
	note := binary(4, 2_000)
	small := "Subject: small\r\nMIME-Version: 1.0\r\nContent-Type: multipart/mixed; boundary=b1\r\n\r\n" +
		"--b1\r\nContent-Type: text/plain\r\n\r\nSee the note.\r\n" +
		"--b1\r\nContent-Type: application/octet-stream\r\nContent-Disposition: attachment; filename=note.bin\r\n" +
		"Content-Transfer-Encoding: base64\r\n\r\n" + wrapBase64(note) + "\r\n--b1--\r\n"
	// Large, but all of it is what the reader shows.
	long := "Subject: long\r\nMIME-Version: 1.0\r\nContent-Type: multipart/alternative; boundary=b1\r\n\r\n" +
		"--b1\r\nContent-Type: text/plain\r\n\r\nA long letter.\r\n" +
		"--b1\r\nContent-Type: text/html\r\n\r\n<html><body>" + strings.Repeat("<p>A paragraph of a very long newsletter.</p>\r\n", 8_000) +
		"<p>The end.</p></body></html>\r\n--b1--\r\n"

	uid := appendRaw(t, client, small)
	log.mu.Lock()
	log.sections = nil
	log.mu.Unlock()
	m, err := client.FetchReadable(ctx, "INBOX", uid)
	if err != nil {
		t.Fatal(err)
	}
	if m.BodyText != "See the note." || len(m.AttachmentData) != 1 || !bytes.Equal(m.AttachmentData[0].Data, note) || m.AttachmentData[0].Part != "" {
		t.Fatalf("a small message should come back whole: %q, %+v", m.BodyText, m.AttachmentData)
	}
	log.mu.Lock()
	fetches := len(log.sections)
	log.mu.Unlock()
	if fetches != 1 {
		t.Errorf("a small message took %d FETCHes, want 1", fetches)
	}

	uid = appendRaw(t, client, long)
	m, err = client.FetchReadable(ctx, "INBOX", uid)
	if err != nil {
		t.Fatal(err)
	}
	if m.BodyText != "A long letter." || !strings.HasSuffix(strings.TrimSpace(m.BodyHTML), "<p>The end.</p></body></html>") {
		t.Fatalf("a long letter should arrive complete: text %q, html ends %q", m.BodyText, m.BodyHTML[max(0, len(m.BodyHTML)-40):])
	}
}

func TestFetchAttachmentRejectsABadPart(t *testing.T) {
	client := New(config.AccountConfig{})
	for _, part := range []string{"", "0", "1..2", "a", "1.-2", strings.Repeat("1.", 20) + "1"} {
		if _, err := client.FetchAttachment(context.Background(), "INBOX", 1, part); err == nil || !strings.Contains(err.Error(), "invalid attachment part") {
			t.Errorf("part %q: got %v, want it refused", part, err)
		}
	}
}

func TestFetchSummariesExceptDownloadsOnlyWhatTheCallerLacks(t *testing.T) {
	client, log := summaryTestClient(t)
	ctx := context.Background()
	for _, subject := range []string{"one", "two", "three"} {
		appendRaw(t, client, "Subject: "+subject+"\r\nContent-Type: text/plain\r\n\r\nBody of "+subject)
	}
	first, validity, err := client.FetchSummariesExcept(ctx, "INBOX", 10, nil, 0)
	if err != nil || len(first) != 3 || validity == 0 {
		t.Fatalf("first fetch: %d messages, validity %d, %v", len(first), validity, err)
	}
	known := []uint32{first[0].UID, first[1].UID, first[2].UID}

	// Nothing new: the flags are read, and a change made elsewhere shows.
	if err := client.MarkSeenUIDs(ctx, "INBOX", []uint32{first[1].UID}, true); err != nil {
		t.Fatal(err)
	}
	log.mu.Lock()
	log.sections = nil
	log.mu.Unlock()
	same, again, err := client.FetchSummariesExcept(ctx, "INBOX", 10, known, validity)
	if err != nil || again != validity || len(same) != 3 {
		t.Fatalf("refresh: %d messages, validity %d, %v", len(same), again, err)
	}
	for i, m := range same {
		if m.UID != known[i] || m.Subject != "" || m.BodyText != "" {
			t.Errorf("a held message should come back as UID and flags only: %+v", m)
		}
		if m.Read != (i == 1) {
			t.Errorf("uid %d read = %v", m.UID, m.Read)
		}
	}
	log.mu.Lock()
	for _, fetch := range log.sections {
		if len(fetch) != 0 {
			t.Errorf("a refresh with nothing new asked for message content: %+v", fetch[0])
		}
	}
	log.mu.Unlock()

	// One new message: only it is downloaded.
	appendRaw(t, client, "Subject: four\r\nContent-Type: text/plain\r\n\r\nBody of four")
	more, _, err := client.FetchSummariesExcept(ctx, "INBOX", 10, known, validity)
	if err != nil || len(more) != 4 {
		t.Fatalf("refresh with new mail: %d messages, %v", len(more), err)
	}
	if more[3].Subject != "four" || more[3].BodyText != "Body of four" || more[0].Subject != "" {
		t.Errorf("want the new message complete and the held ones bare: %+v", more)
	}

	// UIDs stored under another UIDVALIDITY name other messages: none of them is trusted.
	renumbered, _, err := client.FetchSummariesExcept(ctx, "INBOX", 10, known, validity+1)
	if err != nil || len(renumbered) != 4 {
		t.Fatalf("refresh after renumbering: %d messages, %v", len(renumbered), err)
	}
	for _, m := range renumbered {
		if m.Subject == "" {
			t.Errorf("uid %d came back bare although its stored copy cannot be trusted", m.UID)
		}
	}
}

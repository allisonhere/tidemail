package imap

import (
	"context"
	"encoding/base64"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/allisonhere/tidemail/internal/config"
	"github.com/emersion/go-imap/v2"
	"github.com/emersion/go-imap/v2/imapserver"
)

func TestPreviewTextReadsTheOpeningOfACutBody(t *testing.T) {
	wrapped := func(s string) string {
		var b strings.Builder
		for len(s) > 76 {
			b.WriteString(s[:76] + "\r\n")
			s = s[76:]
		}
		return b.String() + s
	}
	encoded := wrapped(base64.StdEncoding.EncodeToString([]byte("Grüße aus Köln. " + strings.Repeat("Mehr Text folgt. ", 40))))

	cases := []struct {
		name   string
		header string
		body   string
		want   string // the preview must start with this; "" means no preview
	}{
		{
			name:   "plain text",
			header: "Content-Type: text/plain; charset=utf-8\r\n\r\n",
			body:   "Hello Bob,\r\nthe report is attached and the rest of this is cut o",
			want:   "Hello Bob,",
		},
		{
			name: "no body headers at all",
			body: "Just text from a message without MIME headers",
			want: "Just text from a message",
		},
		{
			name:   "the text part is cut before its boundary",
			header: "Content-Type: multipart/alternative; boundary=b1\r\n\r\n",
			body:   "--b1\r\nContent-Type: text/plain; charset=utf-8\r\n\r\nA long letter that goes on past the cu",
			want:   "A long letter that goes on",
		},
		{
			name:   "the cut falls in the HTML alternative",
			header: "Content-Type: multipart/alternative; boundary=b1\r\n\r\n",
			body:   "--b1\r\nContent-Type: text/plain\r\n\r\nSee you at noon.\r\n--b1\r\nContent-Type: text/html\r\n\r\n<html><body><p>See you at",
			want:   "See you at noon.",
		},
		{
			name:   "an attachment comes first",
			header: "Content-Type: multipart/mixed; boundary=b1\r\n\r\n",
			body:   "--b1\r\nContent-Type: text/plain\r\nContent-Disposition: attachment; filename=notes.txt\r\n\r\nnot the body\r\n--b1\r\nContent-Type: text/plain\r\n\r\nThe real message",
			want:   "The real message",
		},
		{
			name:   "base64 text cut inside a group",
			header: "Content-Type: text/plain; charset=utf-8\r\nContent-Transfer-Encoding: base64\r\n\r\n",
			body:   encoded[:len(encoded)-7],
			want:   "Grüße aus Köln. Mehr Text folgt.",
		},
		{
			name:   "quoted-printable text in another charset",
			header: "Content-Type: text/plain; charset=iso-8859-1\r\nContent-Transfer-Encoding: quoted-printable\r\n\r\n",
			body:   "Caf=E9 um vier, und dann geht es weiter mit einem Satz der abgeschnitten wi=",
			want:   "Café um vier",
		},
		{
			name:   "HTML only",
			header: "Content-Type: text/html; charset=utf-8\r\n\r\n",
			body:   "<html><head><style>p { color: red }</style></head><body><p>Your order has shipped</p><p>Track it he",
			want:   "Your order has shipped",
		},
		{
			name:   "HTML cut inside its stylesheet has no words yet",
			header: "Content-Type: text/html; charset=utf-8\r\n\r\n",
			body:   "<html><head><style>" + strings.Repeat("td { padding: 0 } ", 50),
			want:   "",
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got, _ := previewText([]byte(tc.header), []byte(tc.body))
			if tc.want == "" {
				if got != "" {
					t.Fatalf("preview = %q, want none", got)
				}
				return
			}
			if !strings.HasPrefix(got, tc.want) {
				t.Fatalf("preview = %q, want it to start with %q", got, tc.want)
			}
		})
	}
}

// fetchRecorder notes every FETCH the server is sent.
type fetchRecorder struct {
	imapserver.Session
	log *fetchLog
}

type fetchLog struct {
	mu       sync.Mutex
	sections [][]*imap.FetchItemBodySection
}

func (s fetchRecorder) Fetch(w *imapserver.FetchWriter, numSet imap.NumSet, options *imap.FetchOptions) error {
	s.log.mu.Lock()
	s.log.sections = append(s.log.sections, options.BodySection)
	s.log.mu.Unlock()
	return s.Session.Fetch(w, numSet, options)
}

func summaryTestClient(t *testing.T) (*Client, *fetchLog) {
	t.Helper()
	log := &fetchLog{}
	port, cleanup := startTestServerWithSession(t, func(s imapserver.Session, _ *imapserver.Conn) imapserver.Session {
		return fetchRecorder{Session: s, log: log}
	})
	t.Cleanup(cleanup)
	client := New(config.AccountConfig{IMAPHost: "127.0.0.1", IMAPPort: port, User: "testuser", Password: "testpass"})
	if err := client.Connect(context.Background()); err != nil {
		t.Fatalf("Connect failed: %v", err)
	}
	t.Cleanup(func() { client.Close() })
	return client, log
}

// A list page must cost the same however large its messages are: the summary
// fetch may ask for header fields and a bounded slice of the body, never the
// body itself.
func TestFetchSummariesLeavesBodiesAndAttachmentsOnTheServer(t *testing.T) {
	client, log := summaryTestClient(t)
	ctx := context.Background()

	attachment := base64.StdEncoding.EncodeToString([]byte(strings.Repeat("\x00binary\xff", 40_000)))
	raw := "From: Alice <alice@example.test>\r\nTo: bob@example.test\r\nSubject: Quarterly report\r\n" +
		"Message-ID: <report@example.test>\r\nMIME-Version: 1.0\r\n" +
		"Content-Type: multipart/mixed; boundary=frontier\r\n\r\n" +
		"--frontier\r\nContent-Type: text/plain; charset=utf-8\r\n\r\nThe numbers are attached.\r\n" +
		"--frontier\r\nContent-Type: application/pdf\r\nContent-Disposition: attachment; filename=report.pdf\r\n" +
		"Content-Transfer-Encoding: base64\r\n\r\n" + attachment + "\r\n--frontier--\r\n"
	if err := client.AppendWithFlags(ctx, "INBOX", []byte(raw), time.Now(), imap.FlagSeen); err != nil {
		t.Fatal(err)
	}

	msgs, err := client.FetchSummaries(ctx, "INBOX", 10)
	if err != nil {
		t.Fatal(err)
	}
	if len(msgs) != 1 {
		t.Fatalf("got %d messages, want 1", len(msgs))
	}
	m := msgs[0]
	if m.Subject != "Quarterly report" || !strings.Contains(m.From, "alice@example.test") || !m.Read || m.MessageID == "" {
		t.Errorf("envelope or flags not filled: %+v", m)
	}
	if m.BodyText != "The numbers are attached." {
		t.Errorf("preview = %q", m.BodyText)
	}
	if m.BodyHTML != "" || len(m.AttachmentData) != 0 {
		t.Errorf("a summary carries no HTML or attachments, got html %d bytes and %d attachments", len(m.BodyHTML), len(m.AttachmentData))
	}

	log.mu.Lock()
	defer log.mu.Unlock()
	if len(log.sections) != 1 {
		t.Fatalf("a page whose previews are in reach takes one FETCH, got %d", len(log.sections))
	}
	for _, section := range log.sections[0] {
		bounded := section.Partial != nil && section.Partial.Size <= summaryDeepTextBytes
		if len(section.HeaderFields) == 0 && !bounded {
			t.Errorf("the summary fetch asked for an unbounded section: %+v", section)
		}
	}
}

func TestFetchSummariesReadsFurtherWhenTheOpeningHasNoWords(t *testing.T) {
	client, log := summaryTestClient(t)
	ctx := context.Background()

	plain := "Subject: plain\r\nContent-Type: text/plain\r\n\r\nShort and sweet."
	styled := "Subject: styled\r\nContent-Type: text/html; charset=utf-8\r\n\r\n<html><head><style>" +
		strings.Repeat("td.cell { padding: 0; margin: 0 }\r\n", 300) +
		"</style></head><body><p>Your order has shipped</p></body></html>"
	// The first slice of this one holds a word, but only the page title.
	titled := "Subject: titled\r\nContent-Type: text/html; charset=utf-8\r\n\r\n<html><head><title>UPS</title><style>" +
		strings.Repeat("td.cell { padding: 0; margin: 0 }\r\n", 300) +
		"</style></head><body><p>Your package is on the way and arrives Tuesday.</p></body></html>"
	for _, raw := range []string{plain, styled, titled} {
		if err := client.AppendWithFlags(ctx, "INBOX", []byte(raw), time.Now()); err != nil {
			t.Fatal(err)
		}
	}

	msgs, err := client.FetchSummaries(ctx, "INBOX", 10)
	if err != nil {
		t.Fatal(err)
	}
	previews := map[string]string{}
	for _, m := range msgs {
		previews[m.Subject] = m.BodyText
	}
	if previews["plain"] != "Short and sweet." {
		t.Errorf("plain preview = %q", previews["plain"])
	}
	if previews["styled"] != "Your order has shipped" {
		t.Errorf("styled preview = %q, want the words after the stylesheet", previews["styled"])
	}
	if !strings.Contains(previews["titled"], "Your package is on the way") {
		t.Errorf("titled preview = %q, want the words after the title and stylesheet", previews["titled"])
	}

	log.mu.Lock()
	defer log.mu.Unlock()
	if len(log.sections) != 2 {
		t.Fatalf("want the page and one deeper read, got %d FETCHes", len(log.sections))
	}
}

// A short plain-text part is the whole of what the sender wrote there. Reading
// further would fetch the HTML after it and return the same text.
func TestFetchSummariesTakesShortPlainTextAsItIs(t *testing.T) {
	client, log := summaryTestClient(t)
	ctx := context.Background()

	raw := "Subject: stub\r\nContent-Type: multipart/alternative; boundary=b1\r\n\r\n" +
		"--b1\r\nContent-Type: text/plain\r\n\r\nOpen this message in an app that shows HTML.\r\n" +
		"--b1\r\nContent-Type: text/html\r\n\r\n<html><body>" + strings.Repeat("<p>A long newsletter paragraph.</p>\r\n", 300) +
		"</body></html>\r\n--b1--\r\n"
	if err := client.AppendWithFlags(ctx, "INBOX", []byte(raw), time.Now()); err != nil {
		t.Fatal(err)
	}

	msgs, err := client.FetchSummaries(ctx, "INBOX", 10)
	if err != nil {
		t.Fatal(err)
	}
	if len(msgs) != 1 || msgs[0].BodyText != "Open this message in an app that shows HTML." {
		t.Fatalf("summaries = %+v", msgs)
	}
	log.mu.Lock()
	defer log.mu.Unlock()
	if len(log.sections) != 1 {
		t.Fatalf("a short plain-text part needs no deeper read, got %d FETCHes", len(log.sections))
	}
}

func TestFetchOlderAndSearchSummariesCarryPreviews(t *testing.T) {
	client, _ := summaryTestClient(t)
	ctx := context.Background()
	for _, subject := range []string{"first invoice", "lunch", "second invoice"} {
		raw := "Subject: " + subject + "\r\nContent-Type: text/plain\r\n\r\nBody of " + subject
		if err := client.AppendWithFlags(ctx, "INBOX", []byte(raw), time.Now()); err != nil {
			t.Fatal(err)
		}
	}
	newest, err := client.FetchSummaries(ctx, "INBOX", 1)
	if err != nil || len(newest) != 1 || newest[0].Subject != "second invoice" {
		t.Fatalf("newest page = %+v, %v", newest, err)
	}

	older, err := client.FetchOlderSummaries(ctx, "INBOX", newest[0].UID, 10)
	if err != nil {
		t.Fatal(err)
	}
	if len(older) != 2 || older[0].BodyText != "Body of first invoice" || older[1].BodyText != "Body of lunch" {
		t.Fatalf("older page = %+v", older)
	}

	found, err := client.SearchTextSummaries(ctx, "INBOX", "invoice", 10)
	if err != nil {
		t.Fatal(err)
	}
	if len(found) != 2 || found[0].BodyText != "Body of second invoice" || found[1].BodyText != "Body of first invoice" {
		t.Fatalf("search = %+v", found)
	}
}

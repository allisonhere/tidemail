package imap

import (
	"bufio"
	"context"
	"errors"
	"fmt"
	"io"
	"net"
	"reflect"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/allisonhere/tidemail/internal/config"
	"github.com/allisonhere/tidemail/internal/db"
	"github.com/emersion/go-imap/v2/imapclient"
)

const (
	goodMail = "Date: Tue, 22 Dec 2026 10:00:00 +0100\r\n" +
		"From: =?utf-8?q?J=C3=A1n?= <jan@example.org>\r\n" +
		"Reply-To: Desk <desk@example.org>\r\n" +
		"To: Ann <ann@example.org>, bob@example.org\r\n" +
		"Cc: carl@example.org\r\n" +
		"Subject: =?iso-8859-2?Q?=BElt=FD?=\r\n" +
		"Message-ID: <good@example.org>\r\n" +
		"In-Reply-To: <first@example.org>\r\n" +
		"Content-Type: text/plain; charset=utf-8\r\n\r\nGood body\r\n"
	shortMail = "Date: Tue, 22 Dec 2026 11:00:00 +0100\r\n" +
		"From: short@example.org\r\n" +
		"To: ann@example.org\r\n" +
		"Subject: Short\r\n" +
		"Message-ID: <short@example.org>\r\n" +
		"Content-Type: text/plain; charset=utf-8\r\n\r\nShort body\r\n"
)

// shortAddressProxy forwards IMAP traffic to port but drops the host from
// short@example.org in envelopes, which go-imap rejects with the error in
// #310. accept limits how many connections it takes (0 for no limit).
func shortAddressProxy(t *testing.T, port int, accept int32) (int, *atomic.Int32) {
	t.Helper()
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { ln.Close() })
	var conns atomic.Int32
	go func() {
		for {
			client, err := ln.Accept()
			if err != nil {
				return
			}
			if n := conns.Add(1); accept > 0 && n > accept {
				client.Close()
				continue
			}
			server, err := net.Dial("tcp", fmt.Sprintf("127.0.0.1:%d", port))
			if err != nil {
				client.Close()
				return
			}
			go func() {
				defer server.Close()
				_, _ = io.Copy(server, client)
			}()
			go func() {
				defer client.Close()
				r := bufio.NewReader(server)
				for {
					line, err := r.ReadString('\n')
					line = strings.ReplaceAll(line, `NIL "short" "example.org")`, `NIL "short")`)
					if _, werr := io.WriteString(client, line); werr != nil || err != nil {
						return
					}
				}
			}()
		}
	}()
	return ln.Addr().(*net.TCPAddr).Port, &conns
}

func appendMails(t *testing.T, port int, raws ...string) {
	t.Helper()
	c := imapclient.New(mustDial(t, port), nil)
	defer c.Close()
	if err := c.Login("testuser", "testpass").Wait(); err != nil {
		t.Fatal(err)
	}
	for _, raw := range raws {
		cmd := c.Append("INBOX", int64(len(raw)), nil)
		_, _ = io.WriteString(cmd, raw)
		_ = cmd.Close()
		if _, err := cmd.Wait(); err != nil {
			t.Fatal(err)
		}
	}
}

func envelopeTestConfig(port int) config.AccountConfig {
	return config.AccountConfig{Name: "short", IMAPHost: "127.0.0.1", IMAPPort: port, User: "testuser", Password: "testpass"}
}

func TestUnreadableEnvelopeDoesNotFailTheFetch(t *testing.T) {
	port, cleanup := startTestServer(t)
	defer cleanup()
	appendMails(t, port, goodMail, shortMail)

	fetches := map[string]func(context.Context, *Client) ([]db.Message, error){
		"first sync": func(ctx context.Context, c *Client) ([]db.Message, error) {
			msgs, _, err := c.FetchSincePage(ctx, "INBOX", time.Time{}, 50, nil)
			return msgs, err
		},
		"incremental sync": func(ctx context.Context, c *Client) ([]db.Message, error) {
			msgs, _, err := c.FetchSincePage(ctx, "INBOX", time.Now().Add(-48*time.Hour), 50, map[uint32]bool{})
			return msgs, err
		},
		"older mail": func(ctx context.Context, c *Client) ([]db.Message, error) {
			msgs, _, err := c.FetchOlderThan(ctx, "INBOX", 100, 50)
			return msgs, err
		},
		"summaries": func(ctx context.Context, c *Client) ([]db.Message, error) {
			return c.FetchSummaries(ctx, "INBOX", 50)
		},
		"search": func(ctx context.Context, c *Client) ([]db.Message, error) {
			msgs, _, err := c.SearchTextWithValidity(ctx, "INBOX", "body", 50)
			return msgs, err
		},
		"reading": func(ctx context.Context, c *Client) ([]db.Message, error) {
			short, err := c.FetchReadable(ctx, "INBOX", 2)
			if err != nil {
				return nil, err
			}
			good, err := c.FetchReadable(ctx, "INBOX", 1)
			return []db.Message{good, short}, err
		},
	}
	for name, fetch := range fetches {
		t.Run(name, func(t *testing.T) {
			ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
			defer cancel()
			proxy, conns := shortAddressProxy(t, port, 0)
			c := New(envelopeTestConfig(proxy))
			if err := c.Connect(ctx); err != nil {
				t.Fatal(err)
			}
			defer c.Close()
			byUID := func() map[uint32]db.Message {
				t.Helper()
				msgs, err := fetch(ctx, c)
				if err != nil {
					t.Fatal(err)
				}
				out := map[uint32]db.Message{}
				for _, m := range msgs {
					out[m.UID] = m
				}
				if len(out) != 2 {
					t.Fatalf("got %d messages, want 2", len(out))
				}
				return out
			}
			got := byUID()
			if m := got[2]; m.From != "short@example.org" || m.Subject != "Short" || m.MessageID != "short@example.org" || !strings.Contains(m.BodyText, "Short body") {
				t.Errorf("unreadable envelope: %+v", m)
			}

			// Every other message must come back as it does from its envelope.
			direct := New(envelopeTestConfig(port))
			if err := direct.Connect(ctx); err != nil {
				t.Fatal(err)
			}
			defer direct.Close()
			want, err := fetch(ctx, direct)
			if err != nil {
				t.Fatal(err)
			}
			for _, m := range want {
				if m.UID == 1 {
					if m.From != "Ján <jan@example.org>" || m.Subject != "žltý" {
						t.Fatalf("test message: %+v", m)
					}
					if !m.Date.Equal(got[1].Date) {
						t.Errorf("date %v, want %v", got[1].Date, m.Date)
					}
					other := got[1]
					other.Date = m.Date
					if !reflect.DeepEqual(other, m) {
						t.Errorf("from headers:\n%+v\nfrom the envelope:\n%+v", other, m)
					}
				}
			}

			// The rest of the connection asks for headers straight away.
			byUID()
			if n := conns.Load(); n != 2 {
				t.Errorf("%d connections, want 2", n)
			}
		})
	}
}

// A reconnect that fails must report an error and leave a client the pool can
// replace.
func TestUnreadableEnvelopeWhenReconnectFails(t *testing.T) {
	port, cleanup := startTestServer(t)
	defer cleanup()
	appendMails(t, port, shortMail)
	proxy, _ := shortAddressProxy(t, port, 1)

	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	c := New(envelopeTestConfig(proxy))
	if err := c.Connect(ctx); err != nil {
		t.Fatal(err)
	}
	if _, _, err := c.FetchSincePage(ctx, "INBOX", time.Time{}, 50, nil); err == nil || !strings.Contains(err.Error(), "reconnect") {
		t.Fatalf("err = %v, want a failed reconnect", err)
	}
	if err := c.Noop(ctx); err == nil {
		t.Fatal("the client still claims a connection")
	}
}

// Quitting while a fetch is between connections must stop it there.
func TestInterruptedClientDoesNotReconnect(t *testing.T) {
	port, cleanup := startTestServer(t)
	defer cleanup()
	c := New(envelopeTestConfig(port))
	c.interrupt()
	if err := c.Connect(context.Background()); !errors.Is(err, net.ErrClosed) {
		t.Fatalf("err = %v, want net.ErrClosed", err)
	}
}

func TestIsEnvelopeParseError(t *testing.T) {
	for text, want := range map[string]bool{
		`in response-data: in envelope: in env-from: in address: imapwire: expected SP, got ")"`:              true,
		"in response-data: in envelope: in env-from: in address: read tcp 10.0.0.2:5000: i/o timeout":         false,
		`in response-data: in body-type-mpart: in body-ext-mpart: in body-fld-param: imapwire: expected (, x`: false,
	} {
		if got := isEnvelopeParseError(errors.New(text)); got != want {
			t.Errorf("%q: %v, want %v", text, got, want)
		}
	}
	if isEnvelopeParseError(nil) {
		t.Error("nil is not an error")
	}
}

func TestApplyEnvelopeHeaderKeepsBrokenAddresses(t *testing.T) {
	for _, tc := range []struct{ name, header, from, to, replyTo string }{
		{"name only", "From: Newsletter\r\n", "Newsletter", "", "Newsletter"},
		{"no host", "From: Shop <shop>\r\n", "Shop <shop>", "", "Shop <shop>"},
		{"empty", "From:\r\nTo: ann@example.org\r\n", "", "ann@example.org", ""},
		{"encoded name", "From: =?utf-8?q?J=C3=A1n?= <jan>\r\n", "Ján <jan>", "", "Ján <jan>"},
		{"empty group", "From: a@example.org\r\nTo: undisclosed-recipients:;\r\n", "a@example.org", "", "a@example.org"},
		{"escape codes", "From: Evil\x1b[31m <x>\r\n", "Evil[31m <x>", "", "Evil[31m <x>"},
		{"bad line after", "From: a@example.org\r\nnot a header\r\n", "a@example.org", "", "a@example.org"},
	} {
		var m db.Message
		applyEnvelopeHeader(&m, []byte(tc.header+"\r\n"))
		if m.From != tc.from || m.To != tc.to || m.ReplyTo != tc.replyTo {
			t.Errorf("%s: from %q to %q reply-to %q", tc.name, m.From, m.To, m.ReplyTo)
		}
	}
}

package imap

import (
	"bufio"
	"context"
	"errors"
	"fmt"
	"io"
	"net"
	"strings"
	"testing"
	"time"

	"github.com/allisonhere/tidemail/internal/config"
	"github.com/emersion/go-imap/v2"
)

// nestedMail opens levels multiparts, one inside the other, and puts inner in
// the deepest. The first holds beforeNest ahead of the next level.
func nestedMail(levels int, beforeNest, inner string) string {
	var b strings.Builder
	b.WriteString("Content-Type: multipart/mixed; boundary=b0\r\n\r\n")
	if beforeNest != "" {
		b.WriteString("--b0\r\nContent-Type: text/plain\r\n\r\n" + beforeNest + "\r\n")
	}
	for i := range levels - 1 {
		fmt.Fprintf(&b, "--b%d\r\nContent-Type: multipart/mixed; boundary=b%d\r\n\r\n", i, i+1)
	}
	fmt.Fprintf(&b, "--b%d\r\nContent-Type: text/plain\r\n\r\n%s\r\n", levels-1, inner)
	for i := levels - 1; i >= 0; i-- {
		fmt.Fprintf(&b, "--b%d--\r\n", i)
	}
	return b.String()
}

// countingReader counts what a parser reads, which is a bound on its work that
// does not depend on the speed of the machine.
type countingReader struct {
	r io.Reader
	n int
}

func (c *countingReader) Read(p []byte) (int, error) {
	n, err := c.r.Read(p)
	c.n += n
	return n, err
}

func TestDeeplyNestedMailStopsAtTheDepthLimit(t *testing.T) {
	raw := nestedMail(100_000, "", "deep")
	counted := &countingReader{r: strings.NewReader(raw)}
	w, err := newPartWalker(counted)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := w.next(); !errors.Is(err, errTooNested) {
		t.Fatalf("next: %v, want errTooNested", err)
	}
	// Each level buffers 4 KB, so the walk may have read that much ahead for
	// each, but no more of the 6 MB.
	if len(w.readers) != maxMIMEDepth || counted.n > (maxMIMEDepth+2)*4096 {
		t.Errorf("opened %d levels and read %d of %d bytes", len(w.readers), counted.n, len(raw))
	}

	start := time.Now()
	text, html, atts := parseBody([]byte(raw))
	header, body, _ := strings.Cut(raw, "\r\n\r\n")
	preview, _ := previewText([]byte(header), []byte(body))
	// The old parser needed minutes and gigabytes for this.
	if took := time.Since(start); took > 20*time.Second {
		t.Errorf("parsing took %s", took)
	}
	if !strings.HasPrefix(text, "Content-Type: multipart/mixed") || html != "" || len(atts) != 0 {
		t.Errorf("parseBody = %.60q, %q, %d attachments; want the message's source", text, html, len(atts))
	}
	if !strings.HasPrefix(preview, "--b0") {
		t.Errorf("preview = %.60q, want the body's source", preview)
	}
}

// Multiparts that hold nothing are never returned as parts, so the limit on
// parts alone does not bound them.
func TestManyEmptyMultipartsAreBounded(t *testing.T) {
	var b strings.Builder
	b.WriteString("Content-Type: multipart/mixed; boundary=B\r\n\r\n--B\r\nContent-Type: text/plain\r\n\r\nwords\r\n")
	for range 20_000 {
		b.WriteString("--B\r\nContent-Type: multipart/mixed; boundary=C\r\n\r\n--C--\r\n\r\n")
	}
	b.WriteString("--B--\r\n")
	w, err := newPartWalker(strings.NewReader(b.String()))
	for err == nil {
		_, err = w.next()
	}
	if !errors.Is(err, errTooNested) || w.opened != maxBodyParts {
		t.Errorf("stopped with %v after %d multiparts", err, w.opened)
	}
	if text, _, _ := parseBody([]byte(b.String())); text != "words" {
		t.Errorf("text = %.60q", text)
	}
}

func TestTextBeforeTooDeepNestingIsKept(t *testing.T) {
	raw := nestedMail(maxMIMEDepth+1, "readable words", "deep")
	if text, _, _ := parseBody([]byte(raw)); text != "readable words" {
		t.Errorf("text = %.60q", text)
	}
	header, body, _ := strings.Cut(raw, "\r\n\r\n")
	if text, _ := previewText([]byte(header), []byte(body)); text != "readable words" {
		t.Errorf("preview = %.60q", text)
	}
}

func TestNestingUpToTheLimitIsRead(t *testing.T) {
	raw := nestedMail(maxMIMEDepth, "", "deep")
	if text, _, _ := parseBody([]byte(raw)); text != "deep" {
		t.Errorf("text = %.60q", text)
	}
	header, body, _ := strings.Cut(raw, "\r\n\r\n")
	if text, _ := previewText([]byte(header), []byte(body)); text != "deep" {
		t.Errorf("preview = %.60q", text)
	}
}

func TestSourceShownForAnUnreadableMessageIsBounded(t *testing.T) {
	old := maxBodyTextBytes
	maxBodyTextBytes = 1001
	t.Cleanup(func() { maxBodyTextBytes = old })
	for _, raw := range []string{
		"no header line here\r\n\r\n" + strings.Repeat("x", 5000),
		nestedMail(1000, "", "deep"),
	} {
		if text, _, _ := parseBody([]byte(raw)); text == "" || len(text) > 1001 {
			t.Errorf("text of %.20q is %d bytes, want 1 to 1001", raw, len(text))
		}
	}
}

func TestAMalformedHeaderLineDoesNotHideTheOthers(t *testing.T) {
	const spf = "Authentication-Results: mx;\r\n dmarc=fail\r\n"
	for name, raw := range map[string]string{
		"control byte":       spf + "X-A: \x01\r\nReferences: <a@b>\r\n <c@d>\r\nX-Spam-Status: Yes\r\n\r\n",
		"no colon":           spf + "garbage\r\nReferences: <a@b>\r\n <c@d>\r\nX-Spam-Status: Yes\r\n\r\n",
		"its continuation":   spf + "garbage\r\n more: garbage\r\nReferences: <a@b>\r\n <c@d>\r\nX-Spam-Status: Yes\r\n\r\n",
		"space in the name":  spf + "Bad Name: x\r\nReferences: <a@b>\r\n <c@d>\r\nX-Spam-Status: Yes\r\n\r\n",
		"empty name":         spf + ": x\r\nReferences: <a@b>\r\n <c@d>\r\nX-Spam-Status: Yes\r\n\r\n",
		"before all others":  "garbage\r\n" + spf + "References: <a@b>\r\n <c@d>\r\nX-Spam-Status: Yes\r\n\r\n",
		"leading space":      " garbage: x\r\n" + spf + "References: <a@b>\r\n <c@d>\r\nX-Spam-Status: Yes\r\n\r\n",
		"no blank line":      spf + "garbage\r\nReferences: <a@b>\r\n <c@d>\r\nX-Spam-Status: Yes",
		"line feeds only":    strings.ReplaceAll(spf+"garbage\r\nReferences: <a@b>\r\n <c@d>\r\nX-Spam-Status: Yes\r\n\r\n", "\r\n", "\n"),
		"well formed":        spf + "References: <a@b>\r\n <c@d>\r\nX-Spam-Status: Yes\r\n\r\n",
		"body is not header": spf + "References: <a@b>\r\n <c@d>\r\nX-Spam-Status: Yes\r\n\r\nReturn-Path: <body@evil.example>\r\n",
	} {
		if got, want := parseAuthHeaders([]byte(raw)), "Authentication-Results\nmx; dmarc=fail\nX-Spam-Status\nYes\n"; got != want {
			t.Errorf("%s: parseAuthHeaders = %q, want %q", name, got, want)
		}
		if got := parseHeaderValue([]byte(raw), "References"); got != "<a@b> <c@d>" {
			t.Errorf("%s: References = %q", name, got)
		}
	}
}

// A sender who gets a control byte into the server's own header must not have
// it passed over for a forged one further down.
func TestAControlByteDoesNotPromoteALaterHeader(t *testing.T) {
	got := parseAuthHeaders([]byte("Authentication-Results: mx; spf=none (\x01); dmarc=fail\r\n" +
		"Authentication-Results: x; dmarc=pass\r\n\r\n"))
	if !strings.Contains(got, "dmarc=fail") || strings.Contains(got, "dmarc=pass") {
		t.Errorf("parseAuthHeaders = %q, want the first header", got)
	}
}

func TestSearchUIDsIsBounded(t *testing.T) {
	for _, set := range []imap.UIDSet{
		{{Start: 1, Stop: 4294967295}},
		{{Start: 1, Stop: 4294967294}},
		{{Start: 1, Stop: maxSearchUIDs + 1}},
		{{Start: 1, Stop: maxSearchUIDs}, {Start: maxSearchUIDs + 2, Stop: maxSearchUIDs + 2}},
		{{Start: 5, Stop: 4}},
		{{Start: 0, Stop: 0}},
		{{Start: 1, Stop: 0}},
	} {
		if uids, err := searchUIDs(&imap.SearchData{All: set}); err == nil {
			t.Errorf("%v: got %d UIDs, want an error", set, len(uids))
		}
	}
	uids, err := searchUIDs(&imap.SearchData{All: imap.UIDSet{{Start: 2, Stop: 4}, {Start: 4294967295, Stop: 4294967295}}})
	if err != nil || fmt.Sprint(uids) != "[2 3 4 4294967295]" {
		t.Errorf("got %v, %v", uids, err)
	}
	if uids, err := searchUIDs(&imap.SearchData{}); err != nil || len(uids) != 0 {
		t.Errorf("empty search: %v, %v", uids, err)
	}
}

// hostileSearchServer answers every search with reply, in which %s is the
// command's tag, and says each mailbox holds as many messages as one can.
func hostileSearchServer(t *testing.T, reply string) *Client {
	t.Helper()
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { ln.Close() })
	serve := func(conn net.Conn) {
		defer conn.Close()
		reader := bufio.NewReader(conn)
		write := func(s string) { _, _ = io.WriteString(conn, s) }
		write("* OK [CAPABILITY IMAP4rev1] ready\r\n")
		for {
			line, err := reader.ReadString('\n')
			if err != nil {
				return
			}
			fields := strings.Fields(line)
			if len(fields) < 2 {
				continue
			}
			tag := fields[0]
			switch cmd := strings.ToUpper(strings.Join(fields[1:min(len(fields), 3)], " ")); {
			case strings.HasPrefix(cmd, "CAPABILITY"):
				write("* CAPABILITY IMAP4rev1\r\n")
			case strings.HasPrefix(cmd, "SELECT"), strings.HasPrefix(cmd, "EXAMINE"):
				write("* 4294967295 EXISTS\r\n* OK [UIDVALIDITY 1] .\r\n")
			case cmd == "UID SEARCH":
				write(strings.ReplaceAll(reply, "%s", tag) + "\r\n")
			case strings.HasPrefix(cmd, "EXPUNGE"):
				t.Error("the mailbox was expunged although the search failed")
			}
			write(tag + " OK done\r\n")
		}
	}
	go func() {
		for {
			conn, err := ln.Accept()
			if err != nil {
				return
			}
			go serve(conn)
		}
	}()
	client := New(config.AccountConfig{IMAPHost: "127.0.0.1", IMAPPort: ln.Addr().(*net.TCPAddr).Port, User: "u", Password: "p"})
	if err := client.Connect(context.Background()); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { client.Close() })
	return client
}

func TestAHostileSearchReplyIsAnError(t *testing.T) {
	for name, reply := range map[string]string{
		"every UID": `* ESEARCH (TAG "%s") UID ALL 1:4294967295`,
		"zero UID":  "* SEARCH 0",
	} {
		t.Run(name, func(t *testing.T) {
			c := hostileSearchServer(t, reply)
			ctx := context.Background()
			now := time.Now()
			for call, run := range map[string]func() error{
				"FetchSincePage":      func() error { _, _, err := c.FetchSincePage(ctx, "INBOX", now, 50, nil); return err },
				"FetchOlderThan":      func() error { _, _, err := c.FetchOlderThan(ctx, "INBOX", 9, 50); return err },
				"SearchTextSummaries": func() error { _, err := c.SearchTextSummaries(ctx, "INBOX", "x", 50); return err },
				"FolderUIDs":          func() error { _, err := c.FolderUIDs(ctx, "INBOX"); return err },
				"SearchOlder":         func() error { _, err := c.SearchOlder(ctx, "INBOX", now, false, false); return err },
				"FindUIDByMessageID":  func() error { _, err := c.FindUIDByMessageID(ctx, "INBOX", "<a@b>"); return err },
				"MarkAllSeen":         func() error { return c.MarkAllSeen(ctx, "INBOX") },
				"DeleteMessages":      func() error { return c.DeleteMessages(ctx, "INBOX", []uint32{1}) },
				"trashUIDsByMessageID": func() error {
					_, err := c.trashUIDsByMessageID(ctx, "Trash", []string{"<a@b>"})
					return err
				},
				"remainingUIDs": func() error { _, err := c.remainingUIDs(imap.UIDSetNum(1)); return err },
			} {
				if err := run(); err == nil || !strings.Contains(err.Error(), "uid search returned") {
					t.Errorf("%s: %v, want the search refused", call, err)
				}
			}
		})
	}
}

// Counting up to the highest sequence number one by one never ends.
func TestFirstPageOfAMailboxClaimingEveryMessage(t *testing.T) {
	c := hostileSearchServer(t, "* SEARCH")
	if msgs, _, err := c.FetchSincePage(context.Background(), "INBOX", time.Time{}, 50, nil); err != nil || len(msgs) != 0 {
		t.Fatalf("got %d messages, %v", len(msgs), err)
	}
}

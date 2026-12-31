package ui

import (
	"fmt"
	"regexp"
	"strings"
	"testing"
	"time"
	"unicode"

	"github.com/charmbracelet/lipgloss"
	"github.com/charmbracelet/x/ansi"

	"github.com/allisonhere/tidemail/internal/config"
	"github.com/allisonhere/tidemail/internal/db"
)

// ownSequenceRe matches the escape sequences TideMail itself writes into a body:
// SGR styling and OSC 8 links.
var ownSequenceRe = regexp.MustCompile(`\x1b\[[0-9;]*m|\x1b\]8;[^\x07\x1b]*(?:\x07|\x1b\\)`)

func bold(s string) string   { return `<span style="font-weight:700">` + s + `</span>` }
func italic(s string) string { return `<span style="font-style:italic">` + s + `</span>` }

// The Markdown renderer decodes HTML entities once more after the message text
// has been filtered, so a doubly encoded control must not come back to life.
func TestHTMLBodyKeepsEncodedControlsInert(t *testing.T) {
	refs := []string{
		"&#27;",
		"&amp;#27;", "&amp;#x1b;", "&amp;#X1B;", "&amp;#0027;", "&amp;#27",
		"&amp;amp;#27;", "&amp;amp;amp;#27;",
		"&amp;#2&amp;#1;7;", "&amp;#&#27;27;", "&amp;#2&shy;7;",
		"&amp;<b></b>#27;", "&amp;#2<!-- x -->7;",
		"&amp;#7", "&amp;#x7", "&amp;#4294967323;", "&amp;#x10000001b;",
		// Split by inline markup, which glamour drops before it decodes.
		"&amp;" + italic("#27") + ";", "&amp;#" + bold("27") + ";", "&amp;" + bold("#27;"),
		"&amp;#2" + bold("7") + ";", "&amp;#x1" + italic("b") + ";", "&amp;" + italic("#x") + "1b;",
		"&amp;#42" + bold("94967323") + ";", "&amp;#38;#27;", "&amp;amp;" + bold("#27;"),
		"&#x9d;", "\u009b", "&amp;#x9d;", "&amp;#x90;", "&amp;" + italic("#x9d") + ";",
	}
	payloads := []string{"[2J", "[8m", "]52;c;eA==&amp;#7;"}
	wraps := []string{
		"<p>A %s B</p>",
		"<h1>A %s B</h1>",
		"<ul><li>A %s B</li></ul>",
		"<blockquote>A %s B</blockquote>",
		"<p>A <b>%s</b> <i>x</i> <s>%[1]s</s> B</p>",
		"<p>A <code>%s</code> B</p>",
		"<p>A</p><pre>%s</pre>",
		"<p>A</p><table><tr><th>H</th><th>I</th></tr><tr><td>%s</td><td>B</td></tr></table>",
		`<p>A <a href="https://example.com/%s">%[1]s</a> B</p>`,
		`<p>A</p><img alt="%s" title="%[1]s" src="https://example.com/a.png" width="300" height="200">`,
		"<p>A</p><p>&lt;div&gt;%s&lt;/div&gt;</p>",
		"<p>A ~~%s~~ B</p>",
		"<p>A ~~x " + `<span style="font-weight:700">%s</span>` + "~~ B</p>",
	}
	for _, ref := range refs {
		for _, payload := range payloads {
			for _, wrap := range wraps {
				src := fmt.Sprintf(wrap, ref+payload)
				for _, plain := range []bool{false, true} {
					classic := renderHTMLBody(src, 80, CatppuccinMocha, plain)
					layout, _ := renderHTMLLayout(src, 80, CatppuccinMocha, plain, false, nil)
					for name, out := range map[string]string{"classic": classic, "layout": layout} {
						rest := ownSequenceRe.ReplaceAllString(out, "")
						if strings.Contains(out, "\x1b[8m") || strings.ContainsFunc(rest, func(r rune) bool {
							return unicode.IsControl(r) && r != '\t' && r != '\n'
						}) {
							t.Errorf("%s plain=%v: %q reached the terminal: %q", name, plain, src, out)
						}
					}
				}
			}
		}
	}
}

func TestRenderMarkdownKeepsOrdinaryEntities(t *testing.T) {
	got := renderMarkdown("AT&amp;T &#169; &eacute; &copy A&B &#x1bc; &#27; end", 80, CatppuccinMocha, true)
	if want := "AT&T © é © A&B Ƽ ? end"; !strings.HasPrefix(got, want) {
		t.Errorf("got %q, want %q", got, want)
	}
}

// Text that legitimately holds "&" has to look the same with the guards in place.
func TestRenderMarkdownKeepsAmpersands(t *testing.T) {
	for src, want := range map[string]string{
		"Tom & Jerry, R&D, a && b":             "Tom & Jerry, R&D, a && b",
		"see https://x.example/?a=1&b=2 now":   "https://x.example/?a=1&b=2",
		"`a && b` and AT&#38;T and &#169 2026": "AT&T and © 2026",
	} {
		for _, plain := range []bool{false, true} {
			got := ansi.Strip(renderMarkdown(src, 80, CatppuccinMocha, plain))
			if !strings.Contains(got, want) || strings.Contains(got, referenceGuard) {
				t.Errorf("plain=%v: %q rendered as %q, want %q", plain, src, got, want)
			}
		}
	}
}

func TestTerminalSafe(t *testing.T) {
	link := osc8Link("https://example.com/a", "x", false)
	for in, want := range map[string]string{
		"plain é 漢 ✓\n\tx":                     "plain é 漢 ✓\n\tx",
		"\x1b[1;38;2;1;2;3mx\x1b[0m":           "\x1b[1;38;2;1;2;3mx\x1b[0m",
		link:                                   link,
		"a\x1b]52;c;ZXZpbA==\x07b":             "ab",
		"a\x1b]52;c;ZXZpbA==\x1b\\b":           "ab",
		"a\x1b]0;title\x1b[2Jb":                "ab",
		"a\x1b]52;c;never ends\nnext":          "a52;c;never ends\nnext",
		"a\x1b[2Jb\x1b[?1049lc\x1b[10;5Hd":     "abcd",
		"a\x1bPq\x1b\\b\x1b_Gi=1\x1b\\c\x1bcd": "abccd",
		"a\x1b]8;;file:///etc/passwd\x1b\\b":   "ab",
		"a\u009b2Jb\u009dc\u0085":              "a2Jbc",
		"a\x9b2Jb\x07\x08\x7f\r":               "a2Jb",
		"\x1b":                                 "",
		"a\x1b[":                               "a",
		"\x1b[1;":                              "1;",
	} {
		if got := terminalSafe(in); got != want {
			t.Errorf("terminalSafe(%q) = %q, want %q", in, got, want)
		}
	}
}

// A name encoded twice passes the header filter as plain ASCII and is decoded
// again when the list parses the address, so no message had to be opened.
func TestScreenHasNoForeignControls(t *testing.T) {
	const payload = "\x1b]52;c;ZXZpbA==\x07\u009b2J"
	const twice = "=?utf-8?q?=1B=5D52=3Bc=3BZXZpbA=3D=3D=07=C2=9B2J?= <a@evil.example>"
	if got := senderDisplay(twice); strings.ContainsFunc(got, unicode.IsControl) {
		t.Errorf("senderDisplay kept controls: %q", got)
	}
	d := newContactTestDB(t)
	acct, err := d.AddAccount("a", "A", "")
	if err != nil {
		t.Fatal(err)
	}
	box, err := d.UpsertMailbox(db.Mailbox{AccountID: acct, Name: "x" + payload, DisplayName: "x" + payload})
	if err != nil {
		t.Fatal(err)
	}
	msg := db.Message{MailboxID: box, UID: 1, Subject: "hi" + payload, From: twice, Date: time.Now()}
	if err := d.UpsertMessage(msg); err != nil {
		t.Fatal(err)
	}
	msgs, err := d.ListMessages(box)
	if err != nil {
		t.Fatal(err)
	}
	m := NewModel(d, config.DefaultConfig(), "dev", false)
	m.width, m.height = 140, 30
	m.sidebarRows = []sidebarRow{{kind: rowKindMailbox, accountID: acct, mailboxID: box, label: "x" + payload}}
	m.messages = msgs
	m.applyFilter()
	m.setStatus("sync failed: NO "+payload, true)
	if strings.ContainsFunc(m.logBuffer[len(m.logBuffer)-1].Message, unicode.IsControl) {
		t.Error("the log kept controls")
	}
	rest := ownSequenceRe.ReplaceAllString(m.View(), "")
	if strings.ContainsFunc(rest, func(r rune) bool { return unicode.IsControl(r) && r != '\n' && r != '\t' }) {
		t.Errorf("controls on screen: %q", rest)
	}
}

func TestSenderLineCannotBeForged(t *testing.T) {
	m := NewModel(nil, config.DefaultConfig(), "dev", false)
	m.width, m.height = 100, 30
	msg := db.Message{Subject: "hi", Date: time.Now(), BodyText: "body", MessageID: "<1@x>\n  Reply-To: boss@corp.example",
		From: "Boss <boss@corp.example>\n PGP: good signature from Boss" + strings.Repeat(" .", 100) + " <a@evil.example>"}
	m.contentShowHeaders = true
	for name, out := range map[string]string{
		"message": m.renderMessageContentLayout(msg).content,
		"thread":  m.threadMessageHeader(msg, 80),
	} {
		out = ansi.Strip(out)
		if !strings.Contains(strings.SplitN(out, "From:", 2)[1][:80], "a@evil.example") {
			t.Errorf("%s: the real address is hidden: %q", name, out)
		}
		for _, line := range strings.Split(out, "\n") {
			if l := strings.TrimSpace(line); strings.HasPrefix(l, "PGP:") || strings.HasPrefix(l, "Reply-To:") {
				t.Errorf("%s: forged line %q", name, l)
			}
		}
	}
	if got := fitSender("Ann <ann@example.com>", 40); got != "Ann <ann@example.com>" {
		t.Errorf("an ordinary sender changed: %q", got)
	}
	if got := fitSender(strings.Repeat("n", 90)+" <a@b.example>", 30); lipgloss.Width(got) > 30 || !strings.HasSuffix(got, "<a@b.example>") {
		t.Errorf("fitSender = %q", got)
	}
}

func BenchmarkTerminalSafe(b *testing.B) {
	frame := strings.Repeat("\x1b[38;2;1;2;3mSome ordinary row text\x1b[0m é\n", 400)
	b.SetBytes(int64(len(frame)))
	b.ReportAllocs()
	for b.Loop() {
		_ = terminalSafe(frame)
	}
}

package ui

import (
	"fmt"
	"regexp"
	"strings"
	"testing"
)

// ownSequenceRe matches the escape sequences TideMail itself writes into a body:
// SGR styling and OSC 8 links.
var ownSequenceRe = regexp.MustCompile(`\x1b\[[0-9;]*m|\x1b\]8;[^\x07\x1b]*(?:\x07|\x1b\\)`)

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
							return r < 0x20 && r != '\t' && r != '\n' || r == 0x7f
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

package ui

import (
	"fmt"
	"strings"
	"testing"
	"time"

	"github.com/charmbracelet/x/ansi"
)

const longTestURL = "https://example.com/some/very-long-path/with-many-segments/and-a-query?id=1234567890&token=abcdefghijklmnop"

// urlLines returns the rendered lines that show part of url, with the OSC 8
// target each one carries.
func urlLines(rendered, url string) (visible, targets []string) {
	for _, line := range strings.Split(rendered, "\n") {
		text := strings.TrimSpace(ansi.Strip(line))
		if text == "" {
			continue
		}
		for _, word := range strings.Fields(text) {
			if len(word) >= 4 && strings.Contains(url, strings.TrimRight(word, ".")) {
				visible = append(visible, text)
				targets = append(targets, firstOSC8Target(line))
				break
			}
		}
	}
	return visible, targets
}

func assertWholeURLLinked(t *testing.T, rendered string) {
	t.Helper()
	visible, targets := urlLines(rendered, longTestURL)
	if len(visible) < 2 {
		t.Fatalf("expected the URL to wrap over several lines, got %q", visible)
	}
	for i, target := range targets {
		if target != longTestURL {
			t.Fatalf("line %q links to %q, want the whole URL", visible[i], target)
		}
	}
}

// A URL wider than the reading pane wraps; every piece of it must open the
// whole address, not the cut-off first line (#243).
func TestPlainBodyWrappedURLLinksWholeAddress(t *testing.T) {
	body := formatArticleBody("Please confirm by visiting "+longTestURL+" today.", 40, CatppuccinMocha, false)
	assertWholeURLLinked(t, body)
	if strings.Contains(firstOSC8Target(body), "today") {
		t.Fatal("the word after the URL was swallowed into it")
	}
}

func TestHTMLBodyWrappedURLLinksWholeAddress(t *testing.T) {
	for name, html := range map[string]string{
		"bare":   "<p>Please confirm by visiting " + longTestURL + " today.</p>",
		"anchor": `<p>Please confirm by visiting <a href="` + longTestURL + `">` + longTestURL + `</a> today.</p>`,
	} {
		t.Run(name, func(t *testing.T) {
			assertWholeURLLinked(t, renderHTMLBody(html, 40, CatppuccinMocha, false))
		})
	}
}

func TestQuotedWrappedURLLinksWholeAddress(t *testing.T) {
	assertWholeURLLinked(t, formatArticleBody("> see "+longTestURL+" for details", 40, CatppuccinMocha, false))
}

// A URL that fits on one line is linked as before, and a shorter URL that a
// longer one starts with does not steal the longer one's text.
func TestLinkWrappedURLsShortAndPrefixURLs(t *testing.T) {
	body := formatArticleBody("Home https://example.com and docs https://example.com/docs/page here.", 80, CatppuccinMocha, false)
	lines := strings.Split(body, "\n")
	if len(lines) != 1 {
		t.Fatalf("expected one line, got %d", len(lines))
	}
	if n := strings.Count(body, "\x1b]8;;https://example.com\x1b\\"); n != 1 {
		t.Fatalf("short URL linked %d times:\n%q", n, body)
	}
	if !strings.Contains(body, "\x1b]8;;https://example.com/docs/page\x1b\\") {
		t.Fatalf("longer URL not linked to itself:\n%q", body)
	}
}

// Plain UI and hidden links get no hyperlinks at all.
func TestLinkWrappedURLsOffInPlainUI(t *testing.T) {
	if body := formatArticleBody("visit "+longTestURL, 40, CatppuccinMocha, true); strings.Contains(body, "\x1b]8;") {
		t.Fatalf("plain UI body carries hyperlinks: %q", body)
	}
	if body := renderHTMLBodyOpts("<p>visit "+longTestURL+"</p>", 40, CatppuccinMocha, false, true); strings.Contains(body, "\x1b]8;;http") {
		t.Fatalf("filtered body carries hyperlinks: %q", body)
	}
}

// With the focus line on any piece of a wrapped URL, o opens the whole
// address rather than the cut-off text on that line (#243).
func TestFocusedLineLinkOpensWholeWrappedURL(t *testing.T) {
	m := newFocusLineModel(t)
	body := formatArticleBody("Please confirm by visiting "+longTestURL+" today.", 40, CatppuccinMocha, false)
	m.contentLines, m.contentLineLinks = contentDisplayLines(body)
	found := 0
	for i, line := range m.contentLines {
		if !strings.Contains(line, "example.com") && !strings.Contains(line, "token=") {
			continue
		}
		found++
		m.contentFocusLine = i
		if link, ok := m.focusedLineLink(); !ok || link != longTestURL {
			t.Fatalf("line %q opens %q, want the whole URL", line, link)
		}
	}
	if found < 2 {
		t.Fatalf("expected the URL to start and end on different lines:\n%s", strings.Join(m.contentLines, "\n"))
	}
}

// Linking used to take time that grew with the cube of the number of addresses:
// 4,000 froze the reader for 46 seconds. The limit is generous on purpose.
func TestManyURLsRenderPromptly(t *testing.T) {
	var plain, html strings.Builder
	const n = 4000
	for i := range n {
		fmt.Fprintf(&plain, "https://a.co/%d ", i)
		fmt.Fprintf(&html, "<p>https://a.co/%d</p>", i)
	}
	for name, render := range map[string]func() string{
		"plain": func() string { return formatArticleBody(plain.String(), 80, CatppuccinMocha, false) },
		"html":  func() string { return renderHTMLBody(html.String(), 80, CatppuccinMocha, false) },
	} {
		start := time.Now()
		body := render()
		if took := time.Since(start); took > 20*time.Second {
			t.Errorf("%s took %v", name, took)
		}
		linked := map[string]bool{}
		for _, target := range osc8Targets(body) {
			linked[target] = true
		}
		if len(linked) != n || !linked["https://a.co/3999"] {
			t.Errorf("%s: %d of %d addresses are linked", name, len(linked), n)
		}
	}
}

// An address made of addresses starts a match at each of them.
func TestNestedURLsAreNotReadOncePerStart(t *testing.T) {
	text := strings.Repeat("https://a(", 100000)
	start := time.Now()
	found := findURLs([]byte(text), make([]bool, len(text)), []wrappedURL{{display: text, target: "https://a"}})
	if len(found) != 1 || found[0].end != len(text) {
		t.Errorf("the address itself was not found: %v", found)
	}
	if took := time.Since(start); took > 10*time.Second {
		t.Errorf("took %v", took)
	}
}

// Each line of a wrapped address repeats the whole target.
func TestWrappedURLEscapesAreBounded(t *testing.T) {
	var src, wrapped strings.Builder
	for i := range 100 {
		u := fmt.Sprintf("https://a.co/%d/%s", i, strings.Repeat("x", 1900))
		src.WriteString(u + " ")
		for ; len(u) > 10; u = u[10:] {
			wrapped.WriteString(u[:10] + "\n")
		}
		wrapped.WriteString(u + " \n\n")
	}
	got := linkWrappedURLs(wrapped.String(), detectBodyURLs(src.String()))
	if grew := len(got) - wrapped.Len(); grew == 0 || grew > maxLinkEscapeBytes {
		t.Fatalf("hyperlinks added %d bytes", grew)
	}
}

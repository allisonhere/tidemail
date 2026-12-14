package ui

import (
	"sort"
	"strings"
	"unicode/utf8"
)

// wrappedURL is a URL found in a message's source text: display is the text
// as it appears in the body, target is where the link really goes (see
// cleanDetectedURL, which also unwraps known redirectors).
type wrappedURL struct {
	display string
	target  string
}

// detectBodyURLs lists the http(s) URLs in text that can become hyperlinks,
// longest first so a URL is never claimed by a shorter one it starts with.
func detectBodyURLs(text string) []wrappedURL {
	seen := map[string]bool{}
	var urls []wrappedURL
	for _, raw := range urlRe.FindAllString(text, -1) {
		display := strings.TrimRight(raw, ".,;:!?)]}\"'")
		target := cleanDetectedURL(raw)
		if display == "" || seen[display] || !safeOSC8URI(target) {
			continue
		}
		seen[display] = true
		urls = append(urls, wrappedURL{display: display, target: target})
	}
	sort.SliceStable(urls, func(i, j int) bool { return len(urls[i].display) > len(urls[j].display) })
	return urls
}

// unescapeMarkdown removes the backslash escapes the HTML to markdown
// converter adds to text, which glamour removes again when it renders.
func unescapeMarkdown(s string) string {
	var b strings.Builder
	b.Grow(len(s))
	for i := 0; i < len(s); i++ {
		if s[i] == '\\' && i+1 < len(s) && isASCIIPunct(s[i+1]) {
			i++
		}
		b.WriteByte(s[i])
	}
	return b.String()
}

func isASCIIPunct(c byte) bool {
	return (c >= '!' && c <= '/') || (c >= ':' && c <= '@') || (c >= '[' && c <= '`') || (c >= '{' && c <= '~')
}

// renderedLine is one rendered line with its escape sequences removed: text
// holds the visible bytes, raw[i] is where text[i] sits in the original line,
// and linked[i] reports whether that byte is already inside an OSC 8 link.
type renderedLine struct {
	orig   string
	text   []byte
	raw    []int
	linked []bool
}

func scanRenderedLine(line string) renderedLine {
	rl := renderedLine{orig: line}
	inLink := false
	for i := 0; i < len(line); {
		if line[i] != 0x1b || i+1 >= len(line) {
			rl.text = append(rl.text, line[i])
			rl.raw = append(rl.raw, i)
			rl.linked = append(rl.linked, inLink)
			i++
			continue
		}
		switch line[i+1] {
		case '[': // CSI: parameters, then a final byte in 0x40–0x7e
			j := i + 2
			for j < len(line) && (line[j] < 0x40 || line[j] > 0x7e) {
				j++
			}
			i = min(len(line), j+1)
		case ']': // OSC: runs to BEL or ESC \
			end, term := len(line), 0
			if j := strings.Index(line[i:], "\x1b\\"); j >= 0 {
				end, term = i+j, 2
			}
			if j := strings.IndexByte(line[i:], '\x07'); j >= 0 && i+j < end {
				end, term = i+j, 1
			}
			body := line[i+2 : end]
			if strings.HasPrefix(body, "8;") {
				if semi := strings.IndexByte(body[2:], ';'); semi >= 0 {
					inLink = body[2+semi+1:] != ""
				}
			}
			i = end + term
		default:
			i += 2
		}
	}
	return rl
}

// wrapIndentLen reports how many bytes at the start of s are something a
// renderer puts at the start of a continuation line rather than inside a
// URL: indentation and quote bars.
func wrapIndentLen(s []byte) int {
	n := 0
	for n < len(s) {
		switch {
		case s[n] == ' ' || s[n] == '|' || s[n] == '>':
			n++
		case strings.HasPrefix(string(s[n:min(len(s), n+3)]), "│"):
			n += len("│")
		default:
			return n
		}
	}
	return n
}

// isURLByte reports whether c can continue a URL in body text (urlRe's class).
func isURLByte(c byte) bool {
	return c > ' ' && c != '<' && c != '>' && c != '"' && c != '\''
}

// linkWrappedURLs makes every URL in rendered text one hyperlink to its full
// target, even when wrapping split it across lines. Link detection on the
// wrapped lines only sees fragments: the first would open a cut-off address
// and the rest nothing at all. Each URL is matched against the rendered text
// with line breaks (plus trailing padding and the next line's indent or quote
// bar) allowed between its characters, and every piece gets an OSC 8 escape
// pointing at the whole URL. Text that is already inside a hyperlink is left
// alone.
func linkWrappedURLs(rendered string, urls []wrappedURL) string {
	if len(urls) == 0 || rendered == "" {
		return rendered
	}
	lines := strings.Split(rendered, "\n")
	scanned := make([]renderedLine, len(lines))
	var text []byte
	var linked []bool
	lineStart := make([]int, len(lines))
	for i, line := range lines {
		if i > 0 {
			text = append(text, '\n')
			linked = append(linked, false)
		}
		scanned[i] = scanRenderedLine(line)
		lineStart[i] = len(text)
		text = append(text, scanned[i].text...)
		linked = append(linked, scanned[i].linked...)
	}
	claimed := make([]bool, len(text))

	type span struct {
		start, end int // in text
		target     string
	}
	var spans []span
	for _, u := range urls {
		probe := u.display[:min(len(u.display), 8)]
		for from := 0; from < len(text); {
			k := strings.Index(string(text[from:]), probe)
			if k < 0 {
				break
			}
			p := from + k
			from = p + 1
			if p > 0 && isURLByte(text[p-1]) && text[p-1] != '(' && text[p-1] != '[' {
				continue
			}
			pieces, end, ok := matchAcrossLines(text, p, u.display)
			if !ok {
				continue
			}
			if end < len(text) && isURLByte(text[end]) && !strings.ContainsRune(".,;:!?)]}", rune(text[end])) {
				continue // a longer URL that merely starts the same way
			}
			free := true
			for _, pc := range pieces {
				for i := pc[0]; i < pc[1]; i++ {
					if claimed[i] || linked[i] {
						free = false
					}
				}
			}
			if !free {
				continue
			}
			for _, pc := range pieces {
				for i := pc[0]; i < pc[1]; i++ {
					claimed[i] = true
				}
				spans = append(spans, span{pc[0], pc[1], u.target})
			}
			from = end
		}
	}
	if len(spans) == 0 {
		return rendered
	}

	// Insert the escapes line by line, back to front so earlier offsets stay
	// valid.
	sort.Slice(spans, func(i, j int) bool { return spans[i].start > spans[j].start })
	for _, sp := range spans {
		l := sort.Search(len(lineStart), func(i int) bool { return lineStart[i] > sp.start }) - 1
		rl := scanned[l]
		a, b := sp.start-lineStart[l], sp.end-lineStart[l]
		rawA := rl.raw[a]
		rawB := rl.raw[b-1] + 1
		lines[l] = lines[l][:rawA] + "\x1b]8;;" + sp.target + "\x1b\\" + lines[l][rawA:rawB] + "\x1b]8;;\x1b\\" + lines[l][rawB:]
	}
	return strings.Join(lines, "\n")
}

// matchAcrossLines matches url in text from p, allowing a line break between
// any two of its characters. It returns the matched pieces, one per line, as
// [start, end) offsets, and where the match ends.
func matchAcrossLines(text []byte, p int, url string) (pieces [][2]int, end int, ok bool) {
	i, j, start := 0, p, p
	for i < len(url) {
		if j < len(text) && text[j] == url[i] {
			i++
			j++
			continue
		}
		// Only a line break may interrupt the URL: trailing padding, the
		// newline, then the next line's indent.
		q := j
		for q < len(text) && text[q] == ' ' {
			q++
		}
		if q >= len(text) || text[q] != '\n' || j == start {
			return nil, 0, false
		}
		pieces = append(pieces, [2]int{start, j})
		q++
		q += wrapIndentLen(text[q:])
		if q >= len(text) || !utf8.RuneStart(text[q]) {
			return nil, 0, false
		}
		start, j = q, q
	}
	pieces = append(pieces, [2]int{start, j})
	return pieces, j, true
}

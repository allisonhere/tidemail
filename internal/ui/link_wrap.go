package ui

import (
	"bytes"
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
			// Only up to the terminator already found, so a line with many
			// links is not searched to its end for each one.
			if j := strings.IndexByte(line[i:end], '\x07'); j >= 0 {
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

// maxLinkEscapeBytes bounds the hyperlink escapes added to one body. Every line
// a URL wraps over repeats its whole target, so a message full of very long
// addresses would otherwise grow to hundreds of times its size.
const maxLinkEscapeBytes = 8 << 20

// urlMatch is one place in the text that shows the URL urls[url].
type urlMatch struct {
	url, start, end int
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

	type span struct {
		start, end int // in text
		target     string
	}
	var spans []span
	escapes := 0
	claimed := make([]bool, len(text))
	for _, m := range findURLs(text, linked, urls) {
		// Longer URLs come first, so whatever overlaps this match is at least
		// as long and covers its first or last byte.
		if claimed[m.start] || claimed[m.end-1] {
			continue
		}
		target := urls[m.url].target
		pieces := matchPieces(text, m.start, len(urls[m.url].display))
		cost := len(pieces) * len("\x1b]8;;"+target+"\x1b\\\x1b]8;;\x1b\\")
		fits := escapes+cost <= maxLinkEscapeBytes
		if fits {
			escapes += cost
		}
		for _, pc := range pieces {
			// Claimed even when it does not fit, or a shorter URL that this one
			// starts with would link it to a cut-off address.
			for i := pc[0]; i < pc[1]; i++ {
				claimed[i] = true
			}
			if fits {
				spans = append(spans, span{pc[0], pc[1], target})
			}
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

// findURLs finds where text shows any of urls, in the order they may claim it:
// by position in urls, then by position in text. The text is read once, and
// each address in it is looked up among all the URLs at the same time, because
// a message can hold thousands of them.
func findURLs(text []byte, linked []bool, urls []wrappedURL) []urlMatch {
	// Sorted, the URLs that share a prefix are neighbors, so the ones that still
	// match after each character are always one range.
	sorted := make([]int, len(urls))
	for i := range sorted {
		sorted[i] = i
	}
	sort.Slice(sorted, func(i, j int) bool { return urls[sorted[i]].display < urls[sorted[j]].display })

	// Addresses in ordinary mail do not overlap, so this is never reached there.
	// Text built from addresses inside addresses would be read once for each.
	budget := 4*len(text) + 1024
	var found []urlMatch
	for p := 0; budget > 0; p++ {
		k := bytes.Index(text[p:], []byte("http"))
		if k < 0 {
			break
		}
		p += k
		if !bytes.HasPrefix(text[p:], []byte("http://")) && !bytes.HasPrefix(text[p:], []byte("https://")) {
			continue
		}
		if p > 0 && isURLByte(text[p-1]) && text[p-1] != '(' && text[p-1] != '[' {
			continue
		}
		lo, hi := 0, len(sorted)
		i, j, lineAt := 0, p, p
		for ; budget > 0; budget-- {
			if len(urls[sorted[lo]].display) == i {
				// Followed by more address, it is a longer URL that merely
				// starts the same way.
				if j >= len(text) || !isURLByte(text[j]) || strings.IndexByte(".,;:!?)]}", text[j]) >= 0 {
					found = append(found, urlMatch{sorted[lo], p, j})
				}
				lo++
			}
			if lo == hi || j >= len(text) {
				break
			}
			c := text[j]
			if c == ' ' || c == '\n' {
				// The start of an address must be on one line to count as one.
				next, ok := nextLineText(text, j)
				if !ok || j == lineAt || i < len("https://") {
					break
				}
				budget -= next - j
				j, lineAt = next, next
				continue
			}
			if linked[j] {
				break
			}
			if urls[sorted[hi-1]].display[i] != c {
				hi = lo + sort.Search(hi-lo, func(k int) bool { return urls[sorted[lo+k]].display[i] > c })
			}
			if lo < hi && urls[sorted[lo]].display[i] != c {
				lo += sort.Search(hi-lo, func(k int) bool { return urls[sorted[lo+k]].display[i] >= c })
			}
			if lo == hi {
				break
			}
			i++
			j++
		}
	}
	sort.Slice(found, func(i, j int) bool {
		if found[i].url != found[j].url {
			return found[i].url < found[j].url
		}
		return found[i].start < found[j].start
	})
	return found
}

// nextLineText returns where a URL interrupted at j continues, if only a line
// break interrupts it: trailing padding, the newline, then the next line's
// indent.
func nextLineText(text []byte, j int) (int, bool) {
	for j < len(text) && text[j] == ' ' {
		j++
	}
	if j >= len(text) || text[j] != '\n' {
		return 0, false
	}
	j++
	j += wrapIndentLen(text[j:])
	return j, j < len(text) && utf8.RuneStart(text[j])
}

// matchPieces returns the pieces of the size byte long URL that findURLs found
// at p, one per line, as [start, end) offsets.
func matchPieces(text []byte, p, size int) [][2]int {
	var pieces [][2]int
	start, j := p, p
	for ; size > 0; size-- {
		if text[j] == ' ' || text[j] == '\n' {
			pieces = append(pieces, [2]int{start, j})
			j, _ = nextLineText(text, j)
			start = j
		}
		j++
	}
	return append(pieces, [2]int{start, j})
}

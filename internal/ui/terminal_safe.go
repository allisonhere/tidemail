package ui

import (
	"strings"
	"unicode"
	"unicode/utf8"
)

// terminalSafe removes every control sequence TideMail does not draw itself.
// SGR styling and OSC 8 links to safe addresses stay; any other escape
// sequence, C0 or C1 control goes. It runs on each finished frame, so text that
// a decoder brought back to life after it was filtered still never reaches the
// terminal. Whole sequences are removed, not only their ESC: layout measured
// them as zero cells, so their text must not appear either.
func terminalSafe(s string) string {
	var b strings.Builder
	kept := 0 // start of the text not yet copied to b
	drop := func(from, to int) {
		if b.Cap() == 0 {
			b.Grow(len(s))
		}
		b.WriteString(s[kept:from])
		kept = to
	}
	for i := 0; i < len(s); {
		c := s[i]
		switch {
		case c == 0x1b:
			n, ok := escapeSequence(s[i:])
			if !ok {
				drop(i, i+n)
			}
			i += n
		case c < 0x20 && c != '\n' && c != '\t', c == 0x7f:
			drop(i, i+1)
			i++
		case c < utf8.RuneSelf:
			i++
		case c == 0xc2 && i+1 < len(s) && s[i+1] >= 0x80 && s[i+1] <= 0x9f: // U+0080–U+009F
			drop(i, i+2)
			i += 2
		default:
			_, n := utf8.DecodeRuneInString(s[i:])
			if n == 1 && c <= 0x9f { // a raw C1 byte, not part of a character
				drop(i, i+1)
			}
			i += n
		}
	}
	if kept == 0 {
		return s
	}
	b.WriteString(s[kept:])
	return b.String()
}

// escapeSequence returns the length of the escape sequence s starts with and
// whether it is one TideMail draws. A sequence that does not end on its own
// line counts as its introducer alone, so it can't swallow the rest of a frame.
func escapeSequence(s string) (n int, ok bool) {
	if len(s) < 2 {
		return 1, false
	}
	switch s[1] {
	case '[':
		sgr := true
		for i := 2; i < len(s); i++ {
			switch c := s[i]; {
			case c >= '0' && c <= '9', c == ';', c == ':':
			case c >= 0x20 && c <= 0x3f:
				sgr = false
			case c >= 0x40 && c <= 0x7e:
				return i + 1, sgr && c == 'm'
			default:
				return 2, false
			}
		}
		return 2, false
	case ']', 'P', 'X', '^', '_': // OSC, DCS, SOS, PM, APC: text up to ST or BEL
		for i := 2; i < len(s); i++ {
			switch s[i] {
			case '\n':
				return 2, false
			case 0x07:
				return i + 1, s[1] == ']' && safeOSC8Body(s[2:i])
			case 0x1b:
				if i+1 < len(s) && s[i+1] == '\\' {
					return i + 2, s[1] == ']' && safeOSC8Body(s[2:i])
				}
				return i, false
			}
		}
		return 2, false
	}
	return 1, false
}

// safeOSC8Body reports whether an OSC body closes a link or opens one that
// osc8Link would have written.
func safeOSC8Body(body string) bool {
	rest, ok := strings.CutPrefix(body, "8;")
	if !ok {
		return false
	}
	params, uri, ok := strings.Cut(rest, ";")
	return ok && !strings.ContainsFunc(params, unicode.IsControl) && (uri == "" || safeOSC8URI(uri))
}

// stripControls removes C0 and C1 controls from text of any origin, keeping
// line breaks and tabs.
func stripControls(s string) string {
	return strings.Map(func(r rune) rune {
		if unicode.IsControl(r) && r != '\n' && r != '\t' {
			return -1
		}
		return r
	}, s)
}

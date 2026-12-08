package ecosystem

import (
	"strings"
	"unicode"
	"unicode/utf8"
)

// Clean makes untrusted text safe to draw on one line: invalid UTF-8 becomes
// "?", control characters (including escape sequences), bidirectional
// overrides and other format characters are dropped, line breaks and tabs
// become single spaces, and runs of spaces collapse. It is cut to max runes
// (0 means no cut) with an ellipsis.
func Clean(s string, max int) string {
	return clean(s, max, false)
}

// CleanBlock is Clean for text that may span lines: newlines and tabs stay,
// everything else is filtered the same way.
func CleanBlock(s string, max int) string {
	return clean(s, max, true)
}

func clean(s string, max int, block bool) string {
	if max > 0 && len(s) > 4*max+64 {
		s = s[:4*max+64] // enough for max runes after filtering; cut again below
	}
	s = strings.ToValidUTF8(s, "?")
	var b strings.Builder
	b.Grow(len(s))
	space := false
	for _, r := range s {
		switch {
		case r == '\r':
		case block && (r == '\n' || r == '\t'):
			b.WriteRune(r)
			space = false
		case r == '\n' || r == '\t' || r == '\u2028' || r == '\u2029' || r == ' ':
			if !space && b.Len() > 0 {
				b.WriteByte(' ')
				space = true
			}
		case unicode.Is(unicode.Cc, r), unicode.Is(unicode.Cf, r), r == '\uFFFE', r == '\uFFFF':
		default:
			b.WriteRune(r)
			space = false
		}
	}
	out := strings.TrimRight(b.String(), " ")
	if block {
		out = strings.TrimRight(out, " \n\t")
	}
	if max > 0 && utf8.RuneCountInString(out) > max {
		r := []rune(out)
		out = strings.TrimRight(string(r[:max-1]), " ") + "…"
	}
	return out
}

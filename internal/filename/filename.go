// Package filename makes attachment names safe to create in a directory.
package filename

import (
	"path/filepath"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"
)

// Message names a saved email: its date and subject cleaned like Safe, with an
// .eml extension, such as "2026-12-20-your-order-1234.eml". A zero date is
// left out, and a message with neither date nor usable subject is
// "message.eml".
func Message(date time.Time, subject string) string {
	// Safe keeps only the last path element; a subject such as "Invoice
	// 12/2026" is words, not a path.
	stem := strings.NewReplacer("/", " ", `\`, " ").Replace(subject)
	if !date.IsZero() {
		stem = date.Local().Format("2006-01-02") + " " + stem
	}
	if !strings.ContainsFunc(stem, func(r rune) bool { return unicode.IsLetter(r) || unicode.IsDigit(r) }) {
		return "message.eml"
	}
	// Safe keeps the extension when it shortens a long subject.
	return strings.TrimRight(strings.TrimSuffix(Safe(stem+".eml"), ".eml"), ".-_") + ".eml"
}

// Safe reduces an attachment name to a lowercase filename of letters, digits,
// '.', '_' and '-', keeping non-ASCII letters, digits and marks. Only the last
// element of a path is kept, under either slash convention. Whitespace runs
// become one '-'; other characters are dropped, and so are leading dots, so a
// name never creates a hidden file. Trailing dots go too, and a name Windows
// reserves for a device, such as "con.txt", gets a leading "_": the file may end
// up on a Windows disk whatever system saved it. It never returns "", and cuts
// long names to 100 bytes on a UTF-8 boundary, keeping an extension of up to 10
// bytes.
func Safe(name string) string {
	name = name[strings.LastIndexAny(name, `/\`)+1:]
	var b strings.Builder
	sep := func() {
		if b.Len() > 0 {
			s := b.String()
			if s[len(s)-1] != '-' {
				b.WriteByte('-')
			}
		}
	}
	for _, r := range name {
		switch {
		case (r >= 'a' && r <= 'z') || (r >= '0' && r <= '9') || r == '.' || r == '_':
			b.WriteRune(r)
		case r >= 'A' && r <= 'Z':
			b.WriteRune(r + 'a' - 'A')
		case unicode.IsSpace(r) || r == '-':
			sep()
		case r >= utf8.RuneSelf && (unicode.IsLetter(r) || unicode.IsDigit(r) || unicode.IsMark(r)):
			// Keep non-ASCII names (Chinese, accented, ...) readable.
			b.WriteRune(unicode.ToLower(r))
		}
	}
	s := strings.Trim(b.String(), ".-")
	if s == "" {
		s = "attachment"
	}
	if len(s) > 100 {
		// Cut on a rune boundary, keeping a short extension.
		ext := filepath.Ext(s)
		if len(ext) > 10 {
			ext = ""
		}
		stem := s[:len(s)-len(ext)]
		limit := 100 - len(ext)
		for limit > 0 && !utf8.RuneStart(stem[limit]) {
			limit--
		}
		s = strings.TrimRight(stem[:limit]+ext, ".-")
	}
	if stem, _, _ := strings.Cut(s, "."); isWindowsDevice(stem) {
		s = "_" + s
	}
	return s
}

// isWindowsDevice reports whether Windows takes the lowercase name stem to mean
// a device, with any extension.
func isWindowsDevice(stem string) bool {
	switch stem {
	case "con", "prn", "aux", "nul":
		return true
	}
	return len(stem) == 4 && (strings.HasPrefix(stem, "com") || strings.HasPrefix(stem, "lpt")) && stem[3] >= '1' && stem[3] <= '9'
}

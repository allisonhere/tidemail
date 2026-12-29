package mailapp

import (
	"strings"

	"github.com/rivo/uniseg"

	"github.com/allisonhere/tidemail/internal/config"
	"github.com/allisonhere/tidemail/internal/db"
)

// Formats a message can be written in, as stored on a draft. A draft with no
// format takes its account's.
const (
	FormatHTML  = "html"
	FormatPlain = "plain"
)

// FormatFor is the format a new message from account starts in. original is the
// message it answers or forwards, or nil.
func FormatFor(account config.AccountConfig, original *db.Message) string {
	switch account.MailFormat {
	case config.MailFormatPlain:
		return FormatPlain
	case config.MailFormatMatch:
		if original == nil || strings.TrimSpace(original.BodyHTML) == "" {
			return FormatPlain
		}
	}
	return FormatHTML
}

// sendsPlain reports whether a draft goes out as plain text only.
func sendsPlain(account config.AccountConfig, draft db.Draft) bool {
	format := draft.Format
	if format == "" {
		format = FormatFor(account, nil)
	}
	return format == FormatPlain
}

// plainWidth is where plain text wraps, so it still fits 80 columns after being
// quoted a few times.
const plainWidth = 72

// wrapPlain breaks long lines at spaces. Lines whose layout means something are
// left alone: quotes, indented or fenced code and tables. A list item continues
// under its own text, and a word longer than the line, such as a link, stays
// whole.
func wrapPlain(body string) string {
	lines := strings.Split(strings.ReplaceAll(body, "\r\n", "\n"), "\n")
	out := make([]string, 0, len(lines))
	fenced := false
	for _, line := range lines {
		fence := strings.HasPrefix(strings.TrimSpace(line), "```")
		if fence {
			fenced = !fenced
		}
		if fence || fenced || uniseg.StringWidth(line) <= plainWidth || keepsLayout(line) {
			out = append(out, line)
			continue
		}
		out = append(out, wrapLine(line)...)
	}
	return strings.Join(out, "\n")
}

func keepsLayout(line string) bool {
	return strings.HasPrefix(line, ">") || strings.HasPrefix(line, "|") ||
		strings.HasPrefix(line, "\t") || strings.HasPrefix(line, "    ") && listMarker(line) == ""
}

// listMarker returns a list item's indentation and marker, or "".
func listMarker(line string) string {
	rest := strings.TrimLeft(line, " ")
	indent := line[:len(line)-len(rest)]
	for _, bullet := range []string{"- ", "* ", "+ "} {
		if strings.HasPrefix(rest, bullet) {
			return indent + bullet
		}
	}
	digits := len(rest) - len(strings.TrimLeft(rest, "0123456789"))
	if digits > 0 && digits < 4 && (strings.HasPrefix(rest[digits:], ". ") || strings.HasPrefix(rest[digits:], ") ")) {
		return indent + rest[:digits+2]
	}
	return ""
}

func wrapLine(line string) []string {
	first := listMarker(line)
	if first == "" {
		first = line[:len(line)-len(strings.TrimLeft(line, " "))]
	}
	hang := strings.Repeat(" ", len(first))
	var out []string
	current, width, empty := first, len(first), true
	for _, word := range strings.Fields(line[len(first):]) {
		w := uniseg.StringWidth(word)
		// A word that would read as a quote or a signature mark at the start of
		// a line stays on this one.
		if !empty && width+1+w > plainWidth && !strings.HasPrefix(word, ">") && word != "--" {
			out = append(out, current)
			current, width, empty = hang, len(hang), true
		}
		if !empty {
			current += " "
			width++
		}
		current += word
		width += w
		empty = false
	}
	return append(out, current)
}

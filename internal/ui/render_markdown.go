package ui

import (
	"html"
	"regexp"
	"strings"
	"unicode"

	"github.com/charmbracelet/glamour"
	"github.com/charmbracelet/glamour/styles"
)

// tidemailDarkStyle is a glamour JSON theme that matches TideMail's terminal
// colors. It uses the current theme's accent (BorderFocus) for headings/links,
// dimmed text for blockquotes/code, and the pane background for document surface.
func tidemailDarkStyle(th Theme) string {
	bg := string(th.Bg)
	fg := string(th.Fg)
	accent := string(accentReadableOn(th.BorderFocus, th.Bg, 4.5))
	muted := string(readableText(th.Dimmed, th.Bg, 3.0))
	codeBg := string(messageCodeBg(th))
	codeFg := string(messageCodeFg(th))
	border := string(th.Border)

	// Glamour's theme format uses lipgloss adaptive colors.
	// We build a JSON document with our computed colors.
	// Using lipgloss.Color as-is works because glamour passes them through
	// to the underlying term renderer.
	return `{
	"document": {
		"style": "",
		"margin": 0,
		"background_color": "` + bg + `"
	},
	"block_quote": {
		"indent": 1,
		"indent_token": "│",
		"prefix": " ",
		"color": "` + muted + `",
		"background_color": "` + bg + `"
	},
	"paragraph": {
		"background_color": "` + bg + `"
	},
	"list": {
		"level_indent": 2,
		"background_color": "` + bg + `"
	},
	"heading": {
		"color": "` + accent + `",
		"bold": true,
		"background_color": "` + bg + `"
	},
	"h1": {
		"color": "` + accent + `",
		"bold": true,
		"background_color": "` + bg + `"
	},
	"h2": {
		"color": "` + accent + `",
		"bold": true,
		"background_color": "` + bg + `"
	},
	"h3": {
		"color": "` + accent + `",
		"bold": true,
		"background_color": "` + bg + `"
	},
	"h4": {
		"color": "` + accent + `",
		"bold": true,
		"background_color": "` + bg + `"
	},
	"h5": {
		"color": "` + accent + `",
		"bold": true,
		"background_color": "` + bg + `"
	},
	"h6": {
		"color": "` + accent + `",
		"bold": true,
		"background_color": "` + bg + `"
	},
	"text": {
		"color": "` + fg + `",
		"background_color": "` + bg + `"
	},
	"bold": {
		"bold": true,
		"background_color": "` + bg + `"
	},
	"italic": {
		"italic": true,
		"background_color": "` + bg + `"
	},
	"strikethrough": {
		"crossed_out": true,
		"background_color": "` + bg + `"
	},
	"link": {
		"color": "` + accent + `",
		"underline": true,
		"background_color": "` + bg + `"
	},
	"link_text": {
		"color": "` + accent + `",
		"underline": true,
		"background_color": "` + bg + `"
	},
	"code": {
		"color": "` + codeFg + `",
		"background_color": "` + codeBg + `"
	},
	"code_block": {
		"color": "` + fg + `",
		"background_color": "` + bg + `",
		"margin": 0,
		"chroma": {
			"text": {
				"color": "` + fg + `",
				"background_color": "` + bg + `"
			},
			"background": {
				"background_color": "` + bg + `"
			}
		}
	},
	"table": {
		"style": "color:` + muted + `",
		"background_color": "` + bg + `"
	},
	"table_separator": {
		"style": "color:` + muted + `",
		"background_color": "` + bg + `"
	},
	"hr": {
		"color": "` + border + `",
		"background_color": "` + bg + `"
	},
	"item": {
		"block_prefix": "• ",
		"block_suffix": "",
		"background_color": "` + bg + `"
	},
	"enumeration": {
		"block_prefix": ". ",
		"block_suffix": "",
		"background_color": "` + bg + `"
	},
	"task": {
		"ticked": "[x]",
		"unticked": "[ ]",
		"background_color": "` + bg + `"
	},
	"image": {
		"color": "` + muted + `",
		"background_color": "` + bg + `"
	},
	"image_text": {
		"color": "` + muted + `",
		"background_color": "` + bg + `"
	}
}` + "\n"
}

// entityRefRe matches HTML character references. The semicolon is optional
// because html.UnescapeString, which glamour uses, accepts "&#27" too.
var entityRefRe = regexp.MustCompile(`&(?:#[0-9]+|#[xX][0-9a-fA-F]+|[A-Za-z][A-Za-z0-9]*);?`)

// numericRefRe matches the rest of a complete numeric reference after its "&".
var numericRefRe = regexp.MustCompile(`^#(?:[0-9]+|[xX][0-9a-fA-F]+);`)

// neutralizeControlEntities replaces every reference that decodes to a control
// character with "?". Replacing instead of deleting keeps the text on either
// side from joining into a new reference. Decoders disagree on whether a
// one-digit reference such as "&#7" needs its semicolon, so it is always added
// before the check.
func neutralizeControlEntities(s string) string {
	return entityRefRe.ReplaceAllStringFunc(s, func(ref string) string {
		for _, r := range html.UnescapeString(strings.TrimSuffix(ref, ";") + ";") {
			if unicode.IsControl(r) && r != '\t' && r != '\n' {
				return "?"
			}
		}
		if ref[1] == '#' && !strings.HasSuffix(ref, ";") {
			return ref + ";" // or digits joined to it later would change it
		}
		return ref
	})
}

// referenceGuard is a zero-width word joiner. stripEmailInvisibles removes any
// from the message, so every one in the rendered text is ours.
const referenceGuard = "\u2060"

// guardReferences keeps an "&" from starting a character reference that is not
// complete in the source. glamour drops inline markup before it decodes, so
// "~~&_#27_;~~" would become "&#27;" and then a real ESC. Only an "&" followed
// by a letter or digit is left alone: that can't become a numeric reference,
// and no named one stands for a control other than a tab or line break.
func guardReferences(s string) string {
	if !strings.Contains(s, "&") {
		return s
	}
	var b strings.Builder
	b.Grow(len(s) + 16)
	for i := 0; i < len(s); i++ {
		b.WriteByte(s[i])
		if s[i] != '&' {
			continue
		}
		if rest := s[i+1:]; rest != "" {
			c := rest[0]
			if c >= '0' && c <= '9' || c >= 'A' && c <= 'Z' || c >= 'a' && c <= 'z' || numericRefRe.MatchString(rest) {
				continue
			}
		}
		b.WriteString(referenceGuard)
	}
	return b.String()
}

// finishMarkdown removes the guards and anything glamour's own decoding could
// still have let through.
func finishMarkdown(out string) string {
	return terminalSafe(strings.ReplaceAll(out, referenceGuard, ""))
}

func renderMarkdown(src string, width int, th Theme, plainUI bool, opts ...glamour.TermRendererOption) string {
	if strings.TrimSpace(src) == "" {
		return ""
	}
	// glamour decodes entities itself, after the message text was filtered, and
	// its output goes to the terminal. A doubly encoded &#27; would become a real
	// ESC there.
	src = guardReferences(neutralizeControlEntities(src))
	if plainUI {
		// Plain UI: render without ANSI styles.
		r, err := glamour.NewTermRenderer(append([]glamour.TermRendererOption{
			glamour.WithStyles(styles.NoTTYStyleConfig),
			glamour.WithWordWrap(width),
		}, opts...)...)
		if err != nil {
			return src
		}
		out, err := r.Render(src)
		if err != nil {
			return src
		}
		return strings.TrimSpace(finishMarkdown(out))
	}

	r, err := glamour.NewTermRenderer(append([]glamour.TermRendererOption{
		glamour.WithStylesFromJSONBytes([]byte(tidemailDarkStyle(th))),
		// terminal256 would quantize theme colors and leave code-block text
		// off the palette the rest of the message uses.
		glamour.WithChromaFormatter("terminal16m"),
		glamour.WithWordWrap(width),
	}, opts...)...)
	if err != nil {
		return src
	}
	out, err := r.Render(src)
	if err != nil {
		return src
	}
	return strings.TrimSpace(finishMarkdown(out))
}

package ui

// Monochrome themes: the "Omarchy Mono" family (Noir, Graphite, Paper) and any
// custom theme whose palette is made only of neutral grays.
//
// Monochrome is a capability of a palette, not a list of theme names:
// isMonochromeTheme looks at the colors, so a copy of Noir saved in Theme
// Studio, or a hand-written gray theme, behaves exactly like the built-in
// without any new setting. A theme stops being monochrome the moment one of its
// core colors gains a hue, which is how a user opts out.
//
// What a monochrome theme changes, and only for such themes:
//   - success, warning, error, link, quote, match, tag and cursor roles are
//     tones of the theme's own gray ramp (withMonoRoles);
//   - status bar pills are tonal fills with a glyph, because green/yellow/red
//     cannot carry the meaning (monoAlertPill);
//   - the selected row is an inverse-video bar (monoSelection);
//   - the default tag colors are a tonal scale (monoTagColor);
//   - search matches are inverse, bold and underlined.
//
// Meaning never depends on tone alone: every state keeps a glyph, a label or a
// text attribute (bold, underline, inverse) that survives a screenshot taken
// in grayscale.

import (
	"fmt"
	"math"
	"regexp"
	"strconv"
	"strings"

	"github.com/charmbracelet/lipgloss"

	"github.com/allisonhere/tidemail/internal/config"
	"github.com/allisonhere/tidemail/internal/monotheme"
)

// ThemeFamilyOmarchyMono is the picker family of the three fixed variants.
const ThemeFamilyOmarchyMono = monotheme.Family

// Names of the fixed monochrome variants, as written in config.toml. The
// palettes themselves are in package monotheme, shared with Theme Studio.
const (
	ThemeNameOmarchyNoir     = monotheme.Noir
	ThemeNameOmarchyGraphite = monotheme.Graphite
	ThemeNameOmarchyPaper    = monotheme.Paper
)

// omarchyMonoThemes builds the fixed variants. Roles that follow from the ramp
// (success, warning, link and so on) are added by withMonoRoles.
func omarchyMonoThemes() []Theme {
	out := make([]Theme, len(monotheme.Variants))
	for i, p := range monotheme.Variants {
		c := func(v string) lipgloss.Color { return lipgloss.Color(v) }
		th := withMonoRoles(Theme{
			Name: p.Name, Family: monotheme.Family, Variant: p.Variant,
			Bg: c(p.Background), Fg: c(p.Foreground),
			Border: c(p.Border), BorderFocus: c(p.BorderFocus),
			Selected: c(p.Selected), Unread: c(p.Unread), Dimmed: c(p.Muted),
			StatusBar: c(p.Surface), StatusFg: c(p.Foreground),
			Overlay: c(p.Surface), OverlayBorder: c(p.BorderFocus),
		})
		// The accent colors links and the text cursor; the focus border keeps its
		// own, usually identical, value.
		th.Link, th.Cursor = c(p.Accent), c(p.Accent)
		out[i] = th
	}
	return out
}

// isNeutral reports whether c is a #rrggbb gray (equal channels).
func isNeutral(c lipgloss.Color) bool {
	r, g, b, ok := hexToRGB(c)
	return ok && r == g && g == b
}

// isMonochromeTheme reports whether every core color of t is a neutral gray.
// Empty optional colors do not count against it; the background and text color
// are required, since a theme without them has no palette to judge.
//
// match-omarchy is never monochrome, even on a desktop theme made of grays: it
// takes its roles from the desktop and keeps its existing look.
func isMonochromeTheme(t Theme) bool {
	if isMatchOmarchy(t.Name) || !isNeutral(t.Bg) || !isNeutral(t.Fg) {
		return false
	}
	for _, c := range []lipgloss.Color{
		t.Border, t.BorderFocus, t.Selected, t.Unread, t.Dimmed,
		t.StatusBar, t.StatusFg, t.Overlay, t.OverlayBorder,
	} {
		if c != "" && !isNeutral(c) {
			return false
		}
	}
	return true
}

// monoHi is the theme's strongest ink: whichever of text, accent and unread
// contrasts most with the background.
func monoHi(t Theme) lipgloss.Color {
	hi := t.Fg
	for _, c := range []lipgloss.Color{t.BorderFocus, t.Unread} {
		if c != "" && contrastRatio(c, t.Bg) > contrastRatio(hi, t.Bg) {
			hi = c
		}
	}
	return hi
}

// monoTone is the gray x of the way from the background to the strongest ink.
func monoTone(t Theme, x float64) lipgloss.Color { return mixColors(t.Bg, monoHi(t), x) }

// monoText is a tone that is guaranteed readable as text on the background.
func monoText(t Theme, x float64) lipgloss.Color {
	return accentReadableOn(monoTone(t, x), t.Bg, 4.5)
}

// withMonoRoles fills the semantic roles of a monochrome theme from its own
// ramp. Success, warning and error are three steps of one scale (calm, raised,
// strongest); the pills and glyphs, not these tones, say which is which.
func withMonoRoles(t Theme) Theme {
	hi := monoHi(t)
	t.Error = hi
	t.Warning = monoText(t, 0.82)
	t.Success = monoText(t, 0.64)
	t.Link = hi
	t.Quote = monoText(t, 0.55)
	t.Match = hi
	t.Tag = monoText(t, 0.70)
	t.Cursor = hi
	return t
}

// monoSelectionFg is the text drawn on an inverse selection bar: the page
// background when that reads, otherwise pure white or black.
func monoSelectionFg(t Theme, bar lipgloss.Color) (lipgloss.Color, bool) {
	for _, c := range []lipgloss.Color{t.Bg, "#ffffff", "#000000"} {
		if contrastRatio(c, bar) >= 4.5 {
			return c, true
		}
	}
	return "", false
}

// monoSelection returns the selected-row bar and its text for a monochrome
// theme: the theme's own Selected color when it separates from the page by
// selectedBgMinContrast and carries readable text. ok is false when it does
// not, and the caller keeps the derived selection.
func monoSelection(t Theme) (bg, fg lipgloss.Color, ok bool) {
	if t.Selected == "" || contrastRatio(t.Selected, t.Bg) < selectedBgMinContrast {
		return "", "", false
	}
	fg, ok = monoSelectionFg(t, t.Selected)
	return t.Selected, fg, ok
}

// ── Alerts ───────────────────────────────────────────────────────────────────

// alertKind is the meaning of a status pill.
type alertKind int

const (
	alertOK alertKind = iota
	alertWarn
	alertErr
)

// alertPillFor is the pill for kind on theme t: the fixed green, yellow or red
// pair on every colored theme, and a tonal pair with a glyph on a monochrome
// one.
func alertPillFor(t Theme, kind alertKind) alertPill {
	if isMonochromeTheme(t) {
		return monoAlertPill(t, kind)
	}
	switch kind {
	case alertErr:
		return alertPillRed
	case alertWarn:
		return alertPillYellow
	}
	return alertPillGreen
}

// monoAlertPill draws the three alerts as a loudness scale a grayscale
// screenshot still reads: an error is the strongest ink as a fill, a warning or
// pending action a mid-tone fill, and a confirmation a quiet raised chip. The
// glyphs repeat the meaning for anyone who cannot rely on the tones. A tone
// moves along the ramp only as far as the pill text needs to reach 4.5:1.
func monoAlertPill(t Theme, kind alertKind) alertPill {
	switch kind {
	case alertErr:
		hi := monoHi(t)
		return alertPill{fill: hi, text: monoPillText(hi, t), glyph: "✗"}
	case alertWarn:
		fill, text := monoPillTones(t, 0.62, 0.04)
		return alertPill{fill: fill, text: text, glyph: "!"}
	}
	fill, text := monoPillTones(t, 0.24, -0.03)
	return alertPill{fill: fill, text: text, glyph: "✓"}
}

// monoPillTones starts a pill's fill at tone and steps it along the ramp until
// the text on it reads at 4.5:1, or the ramp ends.
func monoPillTones(t Theme, tone, step float64) (fill, text lipgloss.Color) {
	for {
		fill = monoTone(t, tone)
		text = monoPillText(fill, t)
		next := tone + step
		if contrastRatio(text, fill) >= 4.5 || next < 0 || next > 1 {
			return fill, text
		}
		tone = next
	}
}

// monoPillText is the text on a pill fill: the page background or the ink,
// whichever reads better on it.
func monoPillText(fill lipgloss.Color, t Theme) lipgloss.Color {
	if contrastRatio(t.Bg, fill) >= contrastRatio(monoHi(t), fill) {
		return t.Bg
	}
	return monoHi(t)
}

// ── Tags ─────────────────────────────────────────────────────────────────────

// monoTagTones sets how loud each tag key is, from 1 (the strongest ink) down
// to a quiet raised chip. Importance is the scale: security and suspicious
// mail and the attention kinds are loudest, routine categories quietest. Each
// tag also keeps its own label or glyph, so the tone is a hint and never the
// only signal.
var monoTagTones = map[string]float64{
	tagKeyUrgent:            1.00,
	tagKeyReply:             0.88,
	tagKeyImportant:         0.74,
	tagKeyCategory:          0.40,
	"category.suspicious":   1.00,
	"category.security":     0.90,
	"category.billing":      0.66,
	"category.shipping":     0.60,
	"category.github":       0.56,
	"category.support":      0.56,
	"category.calendar":     0.52,
	"category.personal":     0.48,
	"category.receipt":      0.40,
	"category.newsletter":   0.34,
	"category.social":       0.34,
	"category.notification": 0.28,
}

// monoTagColor is the default color of tag key on a monochrome theme: a
// background tone. The foreground is left unset so resolveTagColor picks black
// or white for contrast, and so a user who sets only a background still gets
// readable text. A key with no entry of its own (an unknown category) takes
// the category default.
func monoTagColor(t Theme, key string) config.TagColor {
	tone, ok := monoTagTones[key]
	if !ok {
		tone = monoTagTones[tagKeyCategory]
	}
	return config.TagColor{Bg: string(monoTone(t, tone))}
}

// ── Omarchy ──────────────────────────────────────────────────────────────────

// grayOf is the gray with the same relative luminance as c.
func grayOf(c lipgloss.Color) lipgloss.Color {
	y := luminance(c)
	v := 12.92 * y
	if y > 0.0031308 {
		v = 1.055*math.Pow(y, 1/2.4) - 0.055
	}
	b := int(math.Round(math.Max(0, math.Min(1, v)) * 255))
	return lipgloss.Color(fmt.Sprintf("#%02x%02x%02x", b, b, b))
}

// ── Decorative scenes ────────────────────────────────────────────────────────

var sgrPattern = regexp.MustCompile("\x1b\\[([0-9;:]*)m")

// xterm256Gray is the luminance gray of a 256-color palette index in the 6x6x6
// cube or the gray ramp. Indexes below 16 depend on the user's terminal palette
// and are returned unchanged by the caller.
func xterm256Gray(n int) lipgloss.Color {
	if n >= 232 {
		v := 8 + (n-232)*10
		return lipgloss.Color(fmt.Sprintf("#%02x%02x%02x", v, v, v))
	}
	n -= 16
	lv := [6]int{0, 95, 135, 175, 215, 255}
	return grayOf(lipgloss.Color(fmt.Sprintf("#%02x%02x%02x", lv[n/36], lv[(n/6)%6], lv[n%6])))
}

// grayscaleANSI rewrites every color in s's SGR sequences to the gray of equal
// luminance. The About and Support pages are full-screen illustrations with
// their own fixed palettes; on a monochrome theme they are drawn through this so
// nothing on screen has a hue. Text, attributes and layout are untouched.
func grayscaleANSI(s string) string {
	if !strings.Contains(s, "\x1b[") {
		return s
	}
	return sgrPattern.ReplaceAllStringFunc(s, func(seq string) string {
		parts := strings.Split(seq[2:len(seq)-1], ";")
		changed := false
		for i := 0; i < len(parts); i++ {
			if parts[i] != "38" && parts[i] != "48" {
				continue
			}
			switch {
			case i+4 < len(parts) && parts[i+1] == "2":
				r, e1 := strconv.Atoi(parts[i+2])
				g, e2 := strconv.Atoi(parts[i+3])
				b, e3 := strconv.Atoi(parts[i+4])
				if e1 == nil && e2 == nil && e3 == nil {
					gray := string(grayOf(lipgloss.Color(fmt.Sprintf("#%02x%02x%02x", r&255, g&255, b&255))))
					v, _ := strconv.ParseUint(gray[1:3], 16, 8)
					parts[i+2], parts[i+3], parts[i+4] = strconv.Itoa(int(v)), strconv.Itoa(int(v)), strconv.Itoa(int(v))
					changed = true
				}
				i += 4
			case i+2 < len(parts) && parts[i+1] == "5":
				if n, err := strconv.Atoi(parts[i+2]); err == nil && n >= 16 && n < 256 {
					gray := string(xterm256Gray(n))
					v, _ := strconv.ParseUint(gray[1:3], 16, 8)
					parts[i+1], parts[i+2] = "2", strconv.Itoa(int(v))
					parts = append(parts[:i+3], append([]string{strconv.Itoa(int(v)), strconv.Itoa(int(v))}, parts[i+3:]...)...)
					changed = true
					i += 4
				} else {
					i += 2
				}
			}
		}
		if !changed {
			return seq
		}
		return "\x1b[" + strings.Join(parts, ";") + "m"
	})
}

// grayscale returns b with every line passed through grayscaleANSI.
func (b settingsSectionBody) grayscale() settingsSectionBody {
	lines := make([]string, len(b.lines))
	for i, l := range b.lines {
		lines[i] = grayscaleANSI(l)
	}
	return settingsSectionBody{lines: lines, anchors: b.anchors}
}

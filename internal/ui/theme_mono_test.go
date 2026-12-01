package ui

import (
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/allisonhere/tideui"
	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"
	"github.com/charmbracelet/x/ansi"

	"github.com/allisonhere/tidemail/internal/config"
	"github.com/allisonhere/tidemail/internal/db"
	"github.com/allisonhere/tidemail/internal/mailtag"
	"github.com/allisonhere/tidemail/internal/monotheme"
	"github.com/allisonhere/tidemail/internal/plugin"
	"github.com/allisonhere/tidemail/internal/themefile"
)

var monoThemeNames = []string{ThemeNameOmarchyNoir, ThemeNameOmarchyGraphite, ThemeNameOmarchyPaper}

func monoTheme(t *testing.T, name string) Theme {
	t.Helper()
	th, _ := ThemeByName(name)
	if th.Name != name {
		t.Fatalf("theme %q is not registered (got %q)", name, th.Name)
	}
	return th
}

// chromaticColors lists every color in the SGR sequences of s that is not a
// gray: any 38/48 truecolor or 256-color value with unequal channels, and any
// of the 16 palette colors (whose hue is up to the terminal).
func chromaticColors(s string) []string {
	var out []string
	seen := map[string]bool{}
	add := func(c string) {
		if !seen[c] {
			seen[c] = true
			out = append(out, c)
		}
	}
	for _, m := range sgrPattern.FindAllStringSubmatch(s, -1) {
		p := strings.Split(m[1], ";")
		for i := 0; i < len(p); i++ {
			n, _ := strconv.Atoi(p[i])
			switch {
			case (n == 38 || n == 48) && i+4 < len(p) && p[i+1] == "2":
				if p[i+2] != p[i+3] || p[i+3] != p[i+4] {
					add(fmt.Sprintf("%d;2;%s;%s;%s", n, p[i+2], p[i+3], p[i+4]))
				}
				i += 4
			case (n == 38 || n == 48) && i+2 < len(p) && p[i+1] == "5":
				if v, _ := strconv.Atoi(p[i+2]); v < 16 || (v < 232 && !isNeutral(xtermCube(v))) {
					add(fmt.Sprintf("%d;5;%d", n, v))
				}
				i += 2
			case (n >= 30 && n <= 37) || (n >= 40 && n <= 47) || (n >= 90 && n <= 97) || (n >= 100 && n <= 107):
				add(strconv.Itoa(n))
			}
		}
	}
	return out
}

func xtermCube(n int) lipgloss.Color {
	n -= 16
	lv := [6]int{0, 95, 135, 175, 215, 255}
	return lipgloss.Color(fmt.Sprintf("#%02x%02x%02x", lv[n/36], lv[(n/6)%6], lv[n%6]))
}

// ── Registration, lookup, grouping ───────────────────────────────────────────

func TestMonoThemesAreRegisteredAndGrouped(t *testing.T) {
	want := map[string]string{
		ThemeNameOmarchyNoir: "Noir", ThemeNameOmarchyGraphite: "Graphite", ThemeNameOmarchyPaper: "Paper",
	}
	for name, variant := range want {
		th, idx := ThemeByName(name)
		if th.Name != name || th.Family != "Omarchy Mono" || th.Variant != variant {
			t.Errorf("%s resolved to %q / %q / %q", name, th.Name, th.Family, th.Variant)
		}
		if got := pickableThemeNameAt(idx); got != name {
			t.Errorf("%s: index %d maps back to %q", name, idx, got)
		}
		if !themeKnown(name) || !ThemeKnownForConfig(name) {
			t.Errorf("%s is not known to the config validator", name)
		}
	}

	// The three variants are one consecutive family run, so the grouped picker
	// shows them under a single "Omarchy Mono" header.
	first, count := -1, 0
	for i, th := range PickableThemes() {
		if th.Family == "Omarchy Mono" {
			if first < 0 {
				first = i
			}
			if i != first+count {
				t.Fatalf("Omarchy Mono family is not contiguous at %d", i)
			}
			count++
		}
	}
	if count != 3 {
		t.Fatalf("Omarchy Mono family has %d themes, want 3", count)
	}
}

func TestMonoThemesShowInThePickerAndSearch(t *testing.T) {
	m := typeThemeSearch(openedThemePickerModel(t), "/mono")
	m.width, m.height = 100, 40
	out := ansi.Strip(m.View())
	if !strings.Contains(out, "Omarchy Mono") {
		t.Fatalf("picker has no Omarchy Mono header:\n%s", out)
	}
	for _, variant := range []string{"Noir", "Graphite", "Paper"} {
		if !strings.Contains(out, variant) {
			t.Errorf("picker does not list %s", variant)
		}
	}

	for _, query := range []string{"noir", "omarchy mono", "mono"} {
		m := typeThemeSearch(openedThemePickerModel(t), "/"+query)
		got := m.themePicker.PreviewTheme().Name
		if query == "noir" && got != ThemeNameOmarchyNoir {
			t.Errorf("search %q selected %q, want %q", query, got, ThemeNameOmarchyNoir)
		}
		if !strings.HasPrefix(got, "omarchy-") {
			t.Errorf("search %q selected %q", query, got)
		}
	}
	// light / dark are searchable polarity words.
	m = typeThemeSearch(openedThemePickerModel(t), "/omarchy light")
	if got := m.themePicker.PreviewTheme().Name; got != ThemeNameOmarchyPaper {
		t.Errorf("search %q selected %q, want %q", "omarchy light", got, ThemeNameOmarchyPaper)
	}
}

func TestMonoThemePickerPreviewConfirmAndRevert(t *testing.T) {
	m := openedThemePickerModel(t)
	m = typeThemeSearch(m, "/graphite")
	if m.activeThemeName != ThemeNameOmarchyGraphite || !m.styles.Mono {
		t.Fatalf("previewing graphite: active %q mono %v", m.activeThemeName, m.styles.Mono)
	}
	if m.cfg.Theme != "catppuccin-mocha" {
		t.Fatalf("previewing persisted %q", m.cfg.Theme)
	}
	// Esc clears the search, leaves the search box, then closes the picker.
	for range 3 {
		m = pickerKey(m, tea.KeyMsg{Type: tea.KeyEsc})
	}
	if m.activeThemeName != "catppuccin-mocha" || m.styles.Mono {
		t.Fatalf("esc did not restore the colored theme: %q mono %v", m.activeThemeName, m.styles.Mono)
	}

	m = openedThemePickerModel(t)
	m = typeThemeSearch(m, "/noir")
	m = pickerKey(m, tea.KeyMsg{Type: tea.KeyEnter})
	m = pickerKey(m, tea.KeyMsg{Type: tea.KeyEnter})
	if m.cfg.Theme != ThemeNameOmarchyNoir || m.confirmedThemeName != ThemeNameOmarchyNoir {
		t.Fatalf("confirm: cfg %q confirmed %q", m.cfg.Theme, m.confirmedThemeName)
	}
}

func TestMonoThemeNamesSurviveConfigRoundTrip(t *testing.T) {
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	for _, name := range monoThemeNames {
		cfg := config.DefaultConfig()
		cfg.Theme = name
		cfg.Display.TagColors = map[string]config.TagColor{"reply": {Bg: "#3b82f6"}}
		if err := config.Save(cfg); err != nil {
			t.Fatal(err)
		}
		got, err := config.Load()
		if err != nil {
			t.Fatal(err)
		}
		if got.Theme != name {
			t.Errorf("saved %q, loaded %q", name, got.Theme)
		}
		if got.Display.TagColors["reply"].Bg != "#3b82f6" {
			t.Errorf("%s: tag color override changed on save: %+v", name, got.Display.TagColors)
		}
		if th, _ := MergedThemeFromConfig(got); th.Name != name {
			t.Errorf("config %q merged to %q", name, th.Name)
		}
	}
}

// ── Capability ───────────────────────────────────────────────────────────────

func TestMonochromeCapabilityResolution(t *testing.T) {
	for _, name := range monoThemeNames {
		if th := monoTheme(t, name); !isMonochromeTheme(th) || !BuildStyles(th, "comfortable", "square").Mono {
			t.Errorf("%s is not monochrome", name)
		}
	}
	// No other built-in is: the capability must never change an existing theme.
	for _, th := range BuiltinThemes {
		if strings.HasPrefix(th.Name, "omarchy-") {
			continue
		}
		if isMonochromeTheme(th) || BuildStyles(th, "comfortable", "square").Mono {
			t.Errorf("existing theme %s was classified monochrome", th.Name)
		}
	}
	for _, th := range tideui.BuiltinThemes {
		if isMonochromeTheme(th) {
			t.Errorf("tideui theme %s is neutral gray; it would pick up the monochrome look", th.Name)
		}
	}

	// A single hue in any core color opts out.
	for _, mutate := range []func(*Theme){
		func(t *Theme) { t.BorderFocus = "#ffffff" }, // control: still mono
		func(t *Theme) { t.Bg = "#080a08" },
		func(t *Theme) { t.Fg = "#ededf0" },
		func(t *Theme) { t.Border = "#606070" },
		func(t *Theme) { t.Selected = "#eeeeff" },
		func(t *Theme) { t.StatusBar = "#202024" },
		func(t *Theme) { t.OverlayBorder = "#ff0000" },
	} {
		th := monoTheme(t, ThemeNameOmarchyNoir)
		mutate(&th)
		controlOnly := th.Bg == "#080808" && th.Fg == "#ededed" && th.Border == "#606060" &&
			th.Selected == "#eeeeee" && th.StatusBar == "#202020" && th.OverlayBorder == "#ffffff"
		if got := isMonochromeTheme(th); got != controlOnly {
			t.Errorf("isMonochromeTheme = %v for %+v", got, th)
		}
	}
}

// match-omarchy keeps its existing look even when the desktop theme is all grays.
func TestMatchOmarchyStaysColoredOnAGrayDesktop(t *testing.T) {
	stageOmarchy(t, "mono-desktop", "mode = \"dark\"\nbackground = \"#101010\"\nforeground = \"#e0e0e0\"\naccent = \"#c0c0c0\"\nselection = \"#404040\"\nred = \"#ff5555\"\n")
	cfg := config.Config{Theme: ThemeNameMatchOmarchy, Display: config.DefaultConfig().Display}
	if th := mergedTheme(t, cfg); isMonochromeTheme(th) || BuildStyles(th, "comfortable", "square").Mono {
		t.Errorf("match-omarchy became monochrome on a gray desktop: %+v", th)
	}
}

func mergedTheme(t *testing.T, cfg config.Config) Theme {
	t.Helper()
	th, _ := MergedThemeFromConfig(cfg)
	return th
}

func TestMonoRolesAreNeutralAndReadable(t *testing.T) {
	for _, name := range monoThemeNames {
		th := monoTheme(t, name)
		roles := map[string]lipgloss.Color{
			"error": th.Error, "warning": th.Warning, "success": th.Success,
			"link": th.Link, "quote": th.Quote, "match": th.MatchColor(), "tag": th.Tag, "cursor": th.Cursor,
		}
		for role, c := range roles {
			if !isNeutral(c) {
				t.Errorf("%s: %s %s has a hue", name, role, c)
			}
			if ratio := contrastRatio(c, th.Bg); ratio < 4.5 {
				t.Errorf("%s: %s %s contrast %.2f:1 < 4.5:1", name, role, c, ratio)
			}
		}
		// Error is the strongest ink; warning and success step down from it.
		if !(contrastRatio(th.Error, th.Bg) >= contrastRatio(th.Warning, th.Bg) &&
			contrastRatio(th.Warning, th.Bg) > contrastRatio(th.Success, th.Bg)) {
			t.Errorf("%s: error/warning/success are not a descending loudness scale", name)
		}
	}
}

// ── Contrast ─────────────────────────────────────────────────────────────────

func TestMonoThemesMeetEveryContrastFloor(t *testing.T) {
	for _, name := range monoThemeNames {
		th := monoTheme(t, name)
		styles := BuildStyles(th, "comfortable", "square")
		t.Run(name, func(t *testing.T) {
			for _, check := range contrastChecks {
				if ratio := contrastRatio(check.fg(styles), check.bg(styles)); ratio < check.minRatio {
					t.Errorf("%s: %.2f:1 < %.1f:1", check.name, ratio, check.minRatio)
				}
			}
			if r := contrastRatio(th.Border, th.Bg); r < 3.0 {
				t.Errorf("inactive border %.2f:1 < 3:1", r)
			}
			focus := styleColor(styles.PaneFrame(true).GetBorderTopForeground())
			if r := contrastRatio(focus, th.Bg); r < paneFocusMinContrast {
				t.Errorf("focused border %.2f:1 < %.1f:1", r, paneFocusMinContrast)
			}
			// Focus must read apart from "unfocused" by more than hue.
			if f, u := contrastRatio(focus, th.Bg), contrastRatio(th.Border, th.Bg); f < u*1.6 {
				t.Errorf("focused border (%.2f:1) is not clearly stronger than unfocused (%.2f:1)", f, u)
			}
			if r := contrastRatio(th.StatusBar, th.Bg); r < 1.15 {
				t.Errorf("surface %s does not separate from the page %s (%.2f:1)", th.StatusBar, th.Bg, r)
			}
			if r := contrastRatio(th.Dimmed, th.Bg); r < 4.5 {
				t.Errorf("muted text %.2f:1 < 4.5:1", r)
			}
		})
	}
}

func TestMonoSelectedRowIsInverseAndReadable(t *testing.T) {
	for _, name := range monoThemeNames {
		th := monoTheme(t, name)
		st := BuildStyles(th, "comfortable", "square")
		for label, style := range map[string]lipgloss.Style{
			"ArticleSelected": st.ArticleSelected, "FeedItemSelected": st.FeedItemSelected, "FeedItemSelectedFocused": st.FeedItemSelectedFocused,
		} {
			bg, fg := styleColor(style.GetBackground()), styleColor(style.GetForeground())
			if bg != th.Selected {
				t.Errorf("%s %s: bar %s is not the theme's Selected %s", name, label, bg, th.Selected)
			}
			if r := contrastRatio(fg, bg); r < 4.5 {
				t.Errorf("%s %s: text %.2f:1 < 4.5:1", name, label, r)
			}
			if r := contrastRatio(bg, th.Bg); r < selectedBgMinContrast {
				t.Errorf("%s %s: bar vs page %.2f:1", name, label, r)
			}
			if !style.GetBold() {
				t.Errorf("%s %s: selection must also be bold", name, label)
			}
		}
		// Unfocused selection is one step quieter, so the focused pane is clear.
		soft := styleColor(st.FeedItemSelectedUnfocused.GetBackground())
		if contrastRatio(soft, th.Bg) >= contrastRatio(th.Selected, th.Bg) {
			t.Errorf("%s: unfocused selection is not quieter than focused", name)
		}
	}
}

func TestMonoReadUnreadAndFocusAreDistinctWithoutColor(t *testing.T) {
	for _, name := range monoThemeNames {
		st := BuildStyles(monoTheme(t, name), "comfortable", "square")
		if !st.ArticleUnread.GetBold() || st.ArticleRead.GetBold() {
			t.Errorf("%s: unread must be bold and read must not", name)
		}
		if st.ArticleUnread.GetBackground() == st.ArticleRead.GetBackground() {
			t.Errorf("%s: unread and read rows share a background", name)
		}
		if !st.SearchMatch.GetBold() || !st.SearchMatch.GetUnderline() {
			t.Errorf("%s: search matches need bold and underline, not just a fill", name)
		}
		if !st.PaneHeaderActive.GetBold() || st.PaneHeaderInactive.GetBold() {
			t.Errorf("%s: active header must be bold, inactive not", name)
		}
	}
}

// ── Alerts ───────────────────────────────────────────────────────────────────

func TestMonoAlertPillsReadAsALoudnessScaleWithGlyphs(t *testing.T) {
	glyphs := map[alertKind]string{alertOK: "✓", alertWarn: "!", alertErr: "✗"}
	for _, name := range monoThemeNames {
		th := monoTheme(t, name)
		var loudness []float64
		for _, kind := range []alertKind{alertOK, alertWarn, alertErr} {
			p := alertPillFor(th, kind)
			if !isNeutral(p.fill) || !isNeutral(p.text) {
				t.Errorf("%s: pill %d is colored (%s on %s)", name, kind, p.text, p.fill)
			}
			if r := contrastRatio(p.text, p.fill); r < 4.5 {
				t.Errorf("%s: pill %d text %.2f:1 < 4.5:1", name, kind, r)
			}
			if p.glyph != glyphs[kind] {
				t.Errorf("%s: pill %d glyph %q, want %q", name, kind, p.glyph, glyphs[kind])
			}
			loudness = append(loudness, contrastRatio(p.fill, th.StatusBar))
		}
		if !(loudness[0] < loudness[1] && loudness[1] < loudness[2]) {
			t.Errorf("%s: pills do not get louder ok < warning < error: %v", name, loudness)
		}
		if r := contrastRatio(alertPillFor(th, alertOK).fill, th.StatusBar); r < 1.3 {
			t.Errorf("%s: the success pill disappears into the status bar (%.2f:1)", name, r)
		}
	}
	// Colored themes keep the fixed pairs.
	for _, name := range []string{"catppuccin-mocha", "gruvbox-light", "vt100"} {
		th, _ := ThemeByName(name)
		if alertPillFor(th, alertErr) != alertPillRed || alertPillFor(th, alertWarn) != alertPillYellow || alertPillFor(th, alertOK) != alertPillGreen {
			t.Errorf("%s: pills changed", name)
		}
	}
}

func TestMonoStatusBarShowsAlertsWithoutHue(t *testing.T) {
	trueColor(t)
	for _, name := range monoThemeNames {
		m := NewModel(nil, config.Config{Theme: name, Display: config.DefaultConfig().Display}, "dev", false)
		m.width, m.height = 120, 30
		for _, tc := range []struct {
			glyph string
			set   func(*Model)
		}{
			{"✓", func(m *Model) { m.setStatus("Message archived", false) }},
			{"✗", func(m *Model) { m.setStatus("Could not reach the server", true) }},
		} {
			tc.set(&m)
			bar := m.renderStatusBar()
			if !strings.Contains(ansi.Strip(bar), tc.glyph) {
				t.Errorf("%s: status bar %q has no %s glyph", name, ansi.Strip(bar), tc.glyph)
			}
			if c := chromaticColors(bar); len(c) > 0 {
				t.Errorf("%s: status bar uses colors %v", name, c)
			}
		}
		warn := m.pillTextWith("Deleting 1 message", m.pill(alertWarn))
		if !strings.Contains(ansi.Strip(warn), "! Deleting") || len(chromaticColors(warn)) > 0 {
			t.Errorf("%s: warning pill %q", name, ansi.Strip(warn))
		}
		// The undo countdown drains tonally: bold fill and drained share.
		gauge := m.gaugePillText("Deleted", 2*time.Second)
		if len(chromaticColors(gauge)) > 0 {
			t.Errorf("%s: undo gauge is colored: %v", name, chromaticColors(gauge))
		}
	}
}

func TestMonoFadePreservesGlyph(t *testing.T) {
	m := NewModel(nil, config.Config{Theme: ThemeNameOmarchyNoir, Display: config.DefaultConfig().Display}, "dev", false)
	m.pillFadeFrom = m.pill(alertWarn)
	start := time.Now()
	m.pillFadeStart = start
	mid := m.fadedPill(m.pill(alertErr), start.Add(pillFadeDuration/2))
	if mid.glyph != "✗" || !isNeutral(mid.fill) || !isNeutral(mid.text) {
		t.Fatalf("faded pill %+v", mid)
	}
}

// ── Tags ─────────────────────────────────────────────────────────────────────

func TestMonoDefaultTagsCoverEveryKeyInGray(t *testing.T) {
	for _, name := range monoThemeNames {
		th := monoTheme(t, name)
		bgs := map[string]lipgloss.Color{}
		for _, key := range tagColorKeys() {
			c := resolveTagColor(key, nil, th)
			if !isNeutral(c.bg) || !isNeutral(c.fg) {
				t.Errorf("%s %s: default tag is colored (%s on %s)", name, key, c.fg, c.bg)
			}
			if r := contrastRatio(c.fg, c.bg); r < 4.5 {
				t.Errorf("%s %s: tag text %.2f:1 < 4.5:1", name, key, r)
			}
			if r := contrastRatio(c.bg, th.Bg); r < 1.3 {
				t.Errorf("%s %s: tag chip %.2f:1 vs the page disappears", name, key, r)
			}
			bgs[key] = c.bg
		}
		ratio := func(key string) float64 { return contrastRatio(bgs[key], th.Bg) }
		// Importance is the scale: attention kinds outrank routine categories.
		if !(ratio(tagKeyUrgent) >= ratio(tagKeyReply) && ratio(tagKeyReply) > ratio(tagKeyImportant) &&
			ratio(tagKeyImportant) > ratio(tagKeyCategory) && ratio("category.suspicious") >= ratio("category.security") &&
			ratio("category.security") > ratio("category.notification")) {
			t.Errorf("%s: tag tones are not ordered by importance: %v", name, bgs)
		}
		// An unknown category uses the category default.
		if got := resolveTagColor("category.made-up", nil, th); got != resolveTagColor(tagKeyCategory, nil, th) {
			t.Errorf("%s: unknown category %+v", name, got)
		}
	}
}

func TestMonoTagsKeepGlyphsAndLabelsWhenToneIsLost(t *testing.T) {
	seen := map[string]string{}
	for _, tag := range []annotationTag{
		{kind: tagReply}, {kind: tagUrgent}, {kind: tagImportant},
		{kind: tagCategory, category: "github"}, {kind: tagCategory, category: "security"},
	} {
		c := chipFor(tag, config.TagStylePills, tagWide, true)
		if prev, dup := seen[c.text]; dup {
			t.Errorf("tags %s and %s have the same label %q", prev, tag.colorKey(), c.text)
		}
		seen[c.text] = tag.colorKey()
	}
}

func TestUserTagColorsWinOverMonochromeDefaultsAsGray(t *testing.T) {
	trueColor(t)
	user := map[string]config.TagColor{
		"reply":           {Bg: "#3b82f6"},
		"category.github": {Bg: "#8250df", Fg: "#ffffff"},
		"urgent":          {Fg: "#ff0000"},
	}
	for _, name := range monoThemeNames {
		th := monoTheme(t, name)
		if c := resolveTagColor("reply", user, th); c.bg != "#3b82f6" || c.fg != contrastFg("#3b82f6") {
			t.Errorf("%s: reply override = %+v", name, c)
		}
		if c := resolveTagColor("category.github", user, th); c.bg != "#8250df" || c.fg != "#ffffff" {
			t.Errorf("%s: github override = %+v", name, c)
		}
		// A foreground-only override keeps the theme's tone behind it.
		c := resolveTagColor("urgent", user, th)
		if c.fg != "#ff0000" || c.bg != resolveTagColor("urgent", nil, th).bg {
			t.Errorf("%s: urgent override = %+v", name, c)
		}
		// Keys the user did not touch stay monochrome.
		if c := resolveTagColor("important", user, th); !isNeutral(c.bg) {
			t.Errorf("%s: untouched key became %+v", name, c)
		}
	}

	// In a rendered row, including the selected one, the chosen color is drawn as
	// the gray of the same lightness: it still differs from other tags, but the
	// theme stays monochrome, and the selection flip does not recolor it.
	m, msgs := newMailboxListModel(7, 3)
	m.cfg.Theme = ThemeNameOmarchyNoir
	m.setStyles(BuildStyles(monoTheme(t, ThemeNameOmarchyNoir), "comfortable", "square"))
	m.cfg.Display.TagColors = map[string]config.TagColor{"reply": {Bg: "#3b82f6"}}
	m.plugins.annotations = map[int64][]db.PluginAnnotation{
		msgs[0].ID: {cacheAnn("a", "needs_reply", "true")},
		msgs[1].ID: {cacheAnn("a", "needs_reply", "true")},
	}
	m.messageCursor = 0
	for _, subject := range []string{"msg 1", "msg 2"} { // the first is the selected row
		line := rowLine(t, m, subject)
		if strings.Contains(line, background(t, "#3b82f6")) {
			t.Errorf("%s: user's blue reached a monochrome row: %q", subject, line)
		}
		if !strings.Contains(line, background(t, grayOf("#3b82f6"))) {
			t.Errorf("%s: gray of the user's reply color missing from %q", subject, line)
		}
	}
}

func TestMonoTagChipFlipsOnTheSelectedRow(t *testing.T) {
	trueColor(t)
	m, msgs := newMailboxListModel(7, 2)
	m.cfg.Theme = ThemeNameOmarchyNoir
	th := monoTheme(t, ThemeNameOmarchyNoir)
	m.setStyles(BuildStyles(th, "comfortable", "square"))
	m.plugins.annotations = map[int64][]db.PluginAnnotation{
		msgs[0].ID: {cacheAnn("a", "needs_reply", "true")},
		msgs[1].ID: {cacheAnn("a", "needs_reply", "true")},
	}
	m.messageCursor = 0
	selected, plain := rowLine(t, m, "msg 1"), rowLine(t, m, "msg 2")
	tone := resolveTagColor("reply", nil, th)
	if strings.Contains(selected, background(t, tone.bg)) {
		t.Errorf("reply chip kept its tone %s on the inverse selection bar: %q", tone.bg, selected)
	}
	if !strings.Contains(selected, background(t, th.Bg)) && !strings.Contains(selected, foreground(t, th.Selected)) {
		t.Errorf("selected-row chip is not inverted: %q", selected)
	}
	if !strings.Contains(plain, background(t, tone.bg)) {
		t.Errorf("unselected row lost the reply tone: %q", plain)
	}
}

func TestSeededMailTagColorsFollowTheThemeAndUserColorsTurnGray(t *testing.T) {
	m := NewModel(nil, config.Config{Theme: ThemeNameOmarchyNoir, Display: config.DefaultConfig().Display}, "dev", false)
	seeded := mailtag.Default(1, "$label1") // the Thunderbird "Important" red
	custom := mailtag.Definition{AccountID: 1, Keyword: "$label2", Name: "Work", Color: "#123456"}
	if got := m.mailTagColor(seeded); got != "" {
		t.Errorf("seeded default color %q still colors a monochrome tag", got)
	}
	if got := m.mailTagColor(custom); got != string(grayOf("#123456")) || !isNeutral(lipgloss.Color(got)) {
		t.Errorf("user's tag color on a monochrome theme = %q, want its gray", got)
	}
	colored := NewModel(nil, config.Config{Theme: "catppuccin-mocha", Display: config.DefaultConfig().Display}, "dev", false)
	if got := colored.mailTagColor(seeded); got != seeded.Color {
		t.Errorf("a colored theme changed the stored color to %q", got)
	}
}

func TestGrayOfPreservesLuminance(t *testing.T) {
	for _, c := range []lipgloss.Color{"#faa968", "#134e5a", "#d20f39", "#ffffff", "#000000", "#4c4f69"} {
		g := grayOf(c)
		if !isNeutral(g) {
			t.Errorf("grayOf(%s) = %s is not neutral", c, g)
		}
		if d := luminance(g) - luminance(c); d > 0.01 || d < -0.01 {
			t.Errorf("grayOf(%s) = %s changed luminance by %.3f", c, g, d)
		}
	}
}

// ── Live synchronisation and fallback ────────────────────────────────────────

func stageOmarchy(t *testing.T, name, colors string) (themeDir, namePath string) {
	t.Helper()
	dir := t.TempDir()
	t.Setenv("HOME", dir)
	t.Setenv("XDG_STATE_HOME", dir)
	t.Setenv("PATH", filepath.Join(dir, "no-bin"))
	themeDir = filepath.Join(dir, "omarchy", "current", "theme")
	if err := os.MkdirAll(themeDir, 0o755); err != nil {
		t.Fatal(err)
	}
	namePath = filepath.Join(dir, "omarchy", "current", "theme.name")
	writeOmarchy(t, themeDir, namePath, name, colors)
	return themeDir, namePath
}

func writeOmarchy(t *testing.T, themeDir, namePath, name, colors string) {
	t.Helper()
	if err := os.WriteFile(namePath, []byte(name+"\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(themeDir, "colors.toml"), []byte(colors), 0o644); err != nil {
		t.Fatal(err)
	}
}

// ── Theme Studio and custom themes ───────────────────────────────────────────

func monoSpec(p monotheme.Palette) themefile.Spec {
	return themefile.Spec{
		Name: p.Name, Label: p.Label(),
		Background: p.Background, Foreground: p.Foreground, Accent: p.BorderFocus,
		Muted: p.Muted, Selection: p.Selected, Surface: p.Surface, Unread: p.Unread,
	}
}

func TestDuplicatedMonoThemeStaysMonochromeAndFaithful(t *testing.T) {
	for _, p := range monotheme.Variants {
		spec := monoSpec(p)
		if err := themefile.ValidateSpec(spec); err != nil {
			t.Fatalf("%s: a built-in variant is not a valid theme file: %v", p.Name, err)
		}
		// The theme file round-trips through its own TOML.
		data, err := themefile.Marshal(spec)
		if err != nil {
			t.Fatal(err)
		}
		parsed, err := themefile.Parse(spec.Name, data)
		if err != nil {
			t.Fatal(err)
		}
		custom := customTheme(parsed)
		orig, _ := ThemeByName(p.Name)
		if !isMonochromeTheme(custom) || !BuildStyles(custom, "comfortable", "square").Mono {
			t.Errorf("%s: the copy is not monochrome", p.Name)
		}
		for what, pair := range map[string][2]lipgloss.Color{
			"background": {custom.Bg, orig.Bg}, "selected": {custom.Selected, orig.Selected},
			"status bar": {custom.StatusBar, orig.StatusBar}, "unread": {custom.Unread, orig.Unread},
			"focus": {custom.BorderFocus, orig.BorderFocus},
		} {
			if pair[0] != pair[1] {
				t.Errorf("%s: copy's %s is %s, original %s", p.Name, what, pair[0], pair[1])
			}
		}
		// Pills and tags are the family's, not the colored fixed ones.
		if alertPillFor(custom, alertErr).glyph != "✗" {
			t.Errorf("%s: the copy lost its alert pills", p.Name)
		}
		if c := resolveTagColor("urgent", nil, custom); !isNeutral(c.bg) {
			t.Errorf("%s: the copy's urgent tag is %s", p.Name, c.bg)
		}
		styles := BuildStyles(custom, "comfortable", "square")
		for _, check := range contrastChecks {
			if r := contrastRatio(check.fg(styles), check.bg(styles)); r < check.minRatio {
				t.Errorf("%s copy: %s %.2f:1 < %.1f:1", p.Name, check.name, r, check.minRatio)
			}
		}
		if r := contrastRatio(custom.Border, custom.Bg); r < 3 {
			t.Errorf("%s copy: border %.2f:1", p.Name, r)
		}
		if custom.Border == custom.Dimmed {
			t.Errorf("%s copy: the inactive border reuses the muted text color", p.Name)
		}
	}
}

func TestCustomThemeLeavesMonochromeWhenAHueIsAdded(t *testing.T) {
	spec := monoSpec(monotheme.Variants[0])
	spec.Accent = "#4fb3d9"
	custom := customTheme(spec)
	if isMonochromeTheme(custom) || BuildStyles(custom, "comfortable", "square").Mono {
		t.Fatal("a theme with a colored accent is still monochrome")
	}
	if custom.Error != alertRedDark || alertPillFor(custom, alertErr) != alertPillRed {
		t.Errorf("colored custom theme lost the fixed alert colors: %s", custom.Error)
	}
	// A near-gray with a hint of hue is colored, not gray.
	spec = monoSpec(monotheme.Variants[0])
	spec.Surface = "#202024"
	if isMonochromeTheme(customTheme(spec)) {
		t.Fatal("a tinted surface should not count as monochrome")
	}
}

func TestScreenPreviewOfAMonoPaletteIsMonochrome(t *testing.T) {
	trueColor(t)
	m := NewModel(nil, config.Config{Theme: "catppuccin-mocha", Display: config.DefaultConfig().Display}, "dev", false)
	m.width, m.height = 100, 30
	for _, p := range monotheme.Variants {
		pv := newScreenPreview(&plugin.ScreenPreview{ID: "user/" + p.Name, Label: p.Label(), Palette: monoSpec(p)})
		if !isMonochromeTheme(pv.theme) {
			t.Errorf("%s: preview theme is colored", p.Name)
		}
		sample := strings.Join(m.previewSample(pv.theme, 60), "\n")
		if c := chromaticColors(sample); len(c) > 0 {
			t.Errorf("%s: the preview sample draws colors %v", p.Name, c)
		}
	}
}

// ── Whole-screen audit ───────────────────────────────────────────────────────

// monoShowcase is a populated inbox in the given theme: unread, read, starred,
// attachment and every kind of annotation tag.
func monoShowcase(t *testing.T, theme string, w, h int, transparent bool) Model {
	t.Helper()
	m, msgs := newMailboxListModel(7, 9)
	m.cfg.Theme = theme
	m.cfg.Display.Transparent = transparent
	m.cfg.Display.Icons = true
	m.cfg.Display.TagEnds = config.TagEndsRound
	m.setStyles(BuildStyles(MergedThemeByName(m.cfg, theme), "comfortable", "round"))
	m.width, m.height = w, h
	for i := range msgs {
		msgs[i].Read = i >= 4
		msgs[i].Starred = i == 1 || i == 3
		msgs[i].HasAttachment = i == 5
		msgs[i].From = "Alex Rivera <alex@example.com>"
		msgs[i].BodyText = "Hello,\n\n> quoted line\n\nSee https://example.com/a for details.\n"
	}
	m.messages = msgs
	m.plugins.annotations = map[int64][]db.PluginAnnotation{
		msgs[0].ID: {cacheAnn("a", "needs_reply", "true"), cacheAnn("a", "category", "personal")},
		msgs[1].ID: {cacheAnn("a", "needs_reply", "true"), cacheAnn("a", "importance", "high")},
		msgs[2].ID: {cacheAnn("a", "urgency", "high"), cacheAnn("a", "category", "suspicious")},
		msgs[3].ID: {cacheAnn("a", "category", "newsletter")},
		msgs[4].ID: {cacheAnn("a", "category", "github"), cacheAnn("a", "category", "shipping")},
	}
	m.applyFilter()
	m.setViewportForCurrentRow()
	return m
}

func TestMonoWholeScreenHasNoHueAtEverySizeAndBackground(t *testing.T) {
	trueColor(t)
	// Control: the same screen in a colored theme is full of hue, so an empty
	// result below means something.
	if c := chromaticColors(monoShowcase(t, "catppuccin-mocha", 120, 35, false).View()); len(c) < 3 {
		t.Fatalf("the detector found only %v on a colored theme", c)
	}
	sizes := [][2]int{{80, 24}, {120, 35}, {160, 45}, {200, 55}}
	for _, theme := range monoThemeNames {
		for _, sz := range sizes {
			for _, transparent := range []bool{false, true} {
				name := fmt.Sprintf("%s/%dx%d/transparent=%v", theme, sz[0], sz[1], transparent)
				t.Run(name, func(t *testing.T) {
					m := monoShowcase(t, theme, sz[0], sz[1], transparent)
					view := m.View()
					if got := strings.Count(view, "\n") + 1; got != sz[1] {
						t.Errorf("rendered %d lines, want %d", got, sz[1])
					}
					if c := chromaticColors(view); len(c) > 0 {
						t.Errorf("colors on screen: %v", c)
					}
					plain := ansi.Strip(view)
					if !strings.Contains(plain, "msg 1") {
						t.Errorf("message list missing from the view")
					}
					if !strings.Contains(plain, "↩") {
						t.Errorf("annotation tags missing from the view")
					}
				})
			}
		}
	}
}

func TestMonoOverlaysAndEditorsHaveNoHue(t *testing.T) {
	trueColor(t)
	for _, theme := range monoThemeNames {
		m := monoShowcase(t, theme, 120, 35, false)
		for name, open := range map[string]func(Model) Model{
			"help":       func(m Model) Model { m.overlay = overlayHelp; return m },
			"quit":       func(m Model) Model { m.overlay = overlayQuitConfirm; return m },
			"tag colors": func(m Model) Model { m.overlay = overlayTagColors; return m },
		} {
			view := open(m).View()
			if c := chromaticColors(view); len(c) > 0 {
				t.Errorf("%s / %s: colors on screen: %v", theme, name, c)
			}
		}
	}
}

func TestMonoPickerRowsOfTheFamilyAreGray(t *testing.T) {
	trueColor(t)
	m := openedThemePickerModel(t)
	m.width, m.height = 100, 60
	m = typeThemeSearch(m, "/omarchy mono")
	view := m.View()
	// A narrowed picker lists only the Omarchy Mono family :
	// its swatches and sample show the monochrome roles, with no hue.
	lines := strings.Split(view, "\n")
	for _, line := range lines {
		plain := ansi.Strip(line)
		if strings.Contains(plain, "Noir") || strings.Contains(plain, "Graphite") || strings.Contains(plain, "Paper") {
			if c := chromaticColors(line); len(c) > 0 {
				t.Errorf("picker row %q draws colors %v", strings.TrimSpace(plain), c)
			}
		}
	}
}

func TestMonoUnicodeIconsAndRoundedBordersSurvive(t *testing.T) {
	m := monoShowcase(t, ThemeNameOmarchyNoir, 120, 35, false)
	plain := ansi.Strip(m.View())
	for _, want := range []string{"╭", "╯", "↩", "◆", "★", "⬤"} {
		if !strings.Contains(plain, want) {
			t.Errorf("monochrome view lost %q", want)
		}
	}
}

// ── Existing themes ──────────────────────────────────────────────────────────

func TestExistingThemesAreUnchangedByTheMonochromeWork(t *testing.T) {
	trueColor(t)
	for _, name := range []string{"catppuccin-mocha", "gruvbox-light", "tokyo-night", "vt100", "vt52"} {
		th, _ := ThemeByName(name)
		st := BuildStyles(th, "comfortable", "square")
		if st.Mono {
			t.Errorf("%s: Mono set", name)
		}
		// The selected row is still derived from the page, not from Selected.
		wantBg := selectionBgForRatio(th.Bg, selectedBgMinContrast)
		if got := styleColor(st.ArticleSelected.GetBackground()); got != wantBg {
			t.Errorf("%s: selected bar %s, want derived %s", name, got, wantBg)
		}
		// Header bars keep the accent fill.
		if got := styleColor(st.PaneHeaderActive.GetBackground()); got != th.BorderFocus {
			t.Errorf("%s: active header %s, want the accent %s", name, got, th.BorderFocus)
		}
		if st.SearchMatch.GetUnderline() {
			t.Errorf("%s: search matches gained an underline", name)
		}
		if th.Name != ThemeNameVT52 && th.Name != ThemeNameVT100 {
			if th.Error != alertRedDark && th.Error != alertRedLight {
				t.Errorf("%s: error color %s is not a fixed alert red", name, th.Error)
			}
		}
	}
	// Account accent colors still apply on colored themes.
	m, _ := newMailboxListModel(7, 1)
	m.accounts = []db.Account{{ID: 1, Name: "Personal", Color: "#89b4fa"}}
	if got := m.accountColor(1); got != "#89b4fa" {
		t.Errorf("account color on a colored theme = %q", got)
	}
	m.setStyles(BuildStyles(monoTheme(t, ThemeNameOmarchyNoir), "comfortable", "square"))
	if got := m.accountColor(1); got != "" {
		t.Errorf("a monochrome theme drew the account color %q", got)
	}
}

func TestGrayscaleANSIKeepsTextAndTurnsEveryColorGray(t *testing.T) {
	in := "\x1b[38;2;250;169;104;48;2;5;24;46mhi\x1b[0m \x1b[38;5;208mx\x1b[48;5;21my\x1b[1;4mz\x1b[0m"
	if len(chromaticColors(in)) == 0 {
		t.Fatal("the detector does not see the colors in the input")
	}
	out := grayscaleANSI(in)
	if ansi.Strip(out) != ansi.Strip(in) {
		t.Fatalf("text changed: %q", ansi.Strip(out))
	}
	if c := chromaticColors(out); len(c) > 0 {
		t.Fatalf("colors left after grayscale: %v in %q", c, out)
	}
	if !strings.Contains(out, "\x1b[1;4m") {
		t.Fatalf("attributes changed: %q", out)
	}
}

func TestMonoAboutAndSupportPagesAreGray(t *testing.T) {
	trueColor(t)
	m := NewModel(nil, config.Config{Theme: ThemeNameOmarchyNoir, Display: config.DefaultConfig().Display}, "dev", false)
	m.width, m.height = 120, 40
	chrome := newManagerChrome(100, m.styles.Theme, false)
	for _, section := range []settingsSection{ssAbout, ssSupport} {
		s := newSettings(m.cfg, settingsUpdateState{})
		s.activeSection = section
		body := s.viewSectionBody(100, chrome)
		if c := chromaticColors(strings.Join(body.lines, "\n")); len(c) > 0 {
			t.Errorf("section %v draws colors %v", section, c)
		}
	}
}

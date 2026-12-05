package ui

import (
	"fmt"
	"sync/atomic"

	tea "github.com/charmbracelet/bubbletea"

	"github.com/allisonhere/tidemail/internal/config"
	"github.com/allisonhere/tidemail/internal/omarchy"
	"github.com/allisonhere/tidemail/internal/themefile"
)

// Custom themes: validated palettes from <config dir>/tidemail/themes/*.toml
// (see internal/themefile). They are listed after "match-omarchy" in the
// pickers and selected in config as "user/<file stem>".
//
// The registry is a snapshot replaced as a whole, so a reader (the picker, the
// terminal color sink, a render) never sees a half-built list. Selection state
// elsewhere is kept by theme name, never by position, because a custom theme
// appearing or disappearing shifts every index after it.

// customThemePrefix is the config/ID prefix of a custom theme.
const customThemePrefix = "user/"

type themeSnapshot struct {
	themes []Theme
	byName map[string]int
}

var customRegistry atomic.Pointer[themeSnapshot]

func customSnapshot() *themeSnapshot {
	if s := customRegistry.Load(); s != nil {
		return s
	}
	return &themeSnapshot{}
}

// LoadCustomThemes reads the themes directory and publishes the result. The
// problems are the files that were rejected; the caller decides where to show
// them. When the configuration directory cannot be determined the registry is
// left as it was.
func LoadCustomThemes() []themefile.Problem {
	dir, err := config.ThemesDir()
	if err != nil {
		return nil
	}
	specs, problems := themefile.Load(dir)
	SetCustomThemes(specs)
	return problems
}

// SetCustomThemes replaces the custom theme registry.
func SetCustomThemes(specs []themefile.Spec) {
	snap := &themeSnapshot{
		themes: make([]Theme, 0, len(specs)),
		byName: make(map[string]int, len(specs)),
	}
	for _, s := range specs {
		t := customTheme(s)
		if _, dup := snap.byName[t.Name]; dup {
			continue
		}
		snap.byName[t.Name] = len(snap.themes)
		snap.themes = append(snap.themes, t)
	}
	customRegistry.Store(snap)
}

// customTheme builds the effective theme for a validated spec. It reuses the
// Omarchy palette mapping, then applies the same readability floors and the
// same fixed alert colors every built-in theme has, so no palette can make the
// interface unreadable. Link, quote, match, tag and cursor colors are not
// user-settable and use the toolkit's fallbacks.
//
// A palette made only of neutral grays is a monochrome theme (see
// isMonochromeTheme): it gets the tonal roles, pills and tags of the Omarchy
// Mono family, and its inactive border sits on the background-to-text ramp
// instead of reusing the muted text color.
func customTheme(s themefile.Spec) Theme {
	t := omarchyTheme(customPalette(s))
	if isMonochromeTheme(t) {
		t.Border = mixColors(t.Bg, t.Fg, 0.40)
	}
	t.Name = customThemePrefix + s.Name
	t.Family = "Custom"
	t.Variant = s.Label
	return withAlertColors(contrastCorrectTheme(t))
}

// customPalette maps a theme file's colors onto the Omarchy palette fields the
// shared theme builder understands.
func customPalette(s themefile.Spec) omarchy.Palette {
	return omarchy.Palette{
		Background: s.Background,
		Foreground: s.Foreground,
		Accent:     s.Accent,
		Selection:  s.Selection,
		Muted:      s.Muted,
		StatusBg:   s.Surface,
		Ok:         s.Unread,
	}
}

// customThemeByName looks a custom theme up by its "user/<stem>" name and
// returns its index in PickableThemes.
func customThemeByName(name string) (Theme, int, bool) {
	snap := customSnapshot()
	i, ok := snap.byName[name]
	if !ok {
		return Theme{}, 0, false
	}
	return snap.themes[i], customThemeBase + i, true
}

// themeKnown reports whether name selects a built-in, match-omarchy,
// match-system or loaded custom theme.
func themeKnown(name string) bool {
	if isPseudoTheme(name) {
		return true
	}
	for _, t := range BuiltinThemes {
		if t.Name == name {
			return true
		}
	}
	_, _, ok := customThemeByName(name)
	return ok
}

// ThemeKnownForConfig reports whether a configured theme name resolves to a
// theme in the current registry.
func ThemeKnownForConfig(name string) bool { return themeKnown(name) }

// canonicalThemeName is the Name of the pickable theme that name selects
// (the default theme when it is unknown).
func canonicalThemeName(name string) string {
	t, _ := ThemeByName(name)
	return t.Name
}

// pickableIndexByName is name's position in PickableThemes.
func pickableIndexByName(name string) (int, bool) {
	for i, t := range PickableThemes() {
		if t.Name == name {
			return i, true
		}
	}
	return 0, false
}

// rescanCustomThemes re-reads the themes directory so a file added, edited or
// removed since the last scan is picked up without a restart. It reads at most
// themefile.MaxScanned directory entries and themefile.MaxFileBytes per file
// and cannot block on a special file, so it is cheap enough to run when the
// theme picker or Settings opens.
//
// The configured theme is never rewritten here. A configured theme that is not
// in the registry keeps its saved name, the app shows the fallback with a
// visible note, and the theme comes back on the next scan that finds it. When
// the configured theme is present but its colors changed, the new colors are
// applied (a deliberate reapply on refresh, not during picker navigation).
func (m *Model) rescanCustomThemes() tea.Cmd {
	LoadCustomThemes()
	if idx, ok := pickableIndexByName(m.settings.themeName); ok {
		m.settings.themeIdx = idx
	}
	id := m.cfg.Theme
	if !themeKnown(id) {
		if m.themeMissing == id {
			return nil
		}
		m.themeMissing = id
		fallback, _ := ThemeByName(id)
		m.setStatus(fmt.Sprintf("Theme %s not found; using %s. Your setting is kept.", sanitizePluginLine(id), fallback.Name), true)
		return m.clearStatusCmd()
	}
	var cmd tea.Cmd
	if m.themeMissing != "" {
		m.themeMissing = ""
		m.setStatus("Theme "+sanitizePluginLine(id)+" restored", false)
		cmd = m.clearStatusCmd()
	}
	if m.overlay == overlayThemePicker {
		return cmd
	}
	name := canonicalThemeName(id)
	m.confirmedThemeName = name
	if want := MergedThemeByName(m.cfg, name); want != m.styles.Theme {
		m.previewTheme(name)
		return tea.Batch(cmd, m.termColorsCmd(m.styles.Theme.Fg, m.styles.Theme.Bg))
	}
	m.activeThemeName = name
	return cmd
}

package ui

import (
	"os"
	"path/filepath"
	"reflect"
	"regexp"
	"strings"
	"testing"

	"github.com/charmbracelet/lipgloss"

	tea "github.com/charmbracelet/bubbletea"

	"github.com/allisonhere/tidemail/internal/config"
	"github.com/allisonhere/tidemail/internal/themefile"
)

// useThemesDir points the config directory at a fresh temp dir and returns the
// themes directory inside it. The registry is cleared afterwards so a custom
// theme cannot leak into another test.
func useThemesDir(t *testing.T) string {
	t.Helper()
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	dir, err := config.ThemesDir()
	if err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	SetCustomThemes(nil)
	t.Cleanup(func() { SetCustomThemes(nil) })
	return dir
}

func themeSpec(name, accent string) themefile.Spec {
	return themefile.Spec{Name: name, Label: strings.ToUpper(name[:1]) + name[1:], Background: "#0b1d2a", Foreground: "#d7e3ee", Accent: accent}
}

func writeThemeFile(t *testing.T, dir string, s themefile.Spec) {
	t.Helper()
	data, err := themefile.Marshal(s)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, s.Name+themefile.Ext), data, 0o644); err != nil {
		t.Fatal(err)
	}
}

func TestCustomThemesAreListedAfterOmarchyByName(t *testing.T) {
	useThemesDir(t)
	SetCustomThemes([]themefile.Spec{themeSpec("alpha", "#4fb3d9"), themeSpec("beta", "#e4b675")})

	th, idx := ThemeByName("user/beta")
	if th.Name != "user/beta" || idx != customThemeBase+1 {
		t.Fatalf("user/beta resolved to %q at %d, want index %d", th.Name, idx, customThemeBase+1)
	}
	pt := PickableThemes()
	if len(pt) != len(BuiltinThemes)+2+2 || pt[len(pt)-1].Name != "user/beta" || pt[len(pt)-2].Name != "user/alpha" {
		t.Fatalf("custom themes must follow the pseudo-themes: tail %q", pt[len(pt)-3:])
	}
	if pt[omarchyIndex].Name != ThemeNameMatchOmarchy || pt[systemIndex].Name != ThemeNameMatchSystem {
		t.Fatal("a pseudo-theme moved")
	}
	if th.Family != "Custom" || th.Variant != "Beta" {
		t.Fatalf("family/variant %q/%q", th.Family, th.Variant)
	}

	// Removing a theme shifts positions but not names.
	before := canonicalThemeName("user/beta")
	SetCustomThemes([]themefile.Spec{themeSpec("beta", "#e4b675")})
	if _, idx := ThemeByName("user/beta"); idx != customThemeBase {
		t.Fatalf("index after removal %d", idx)
	}
	if after := canonicalThemeName("user/beta"); after != before {
		t.Fatalf("name changed: %q -> %q", before, after)
	}
	if _, idx := ThemeByName("user/alpha"); idx != 0 {
		t.Fatal("a removed theme must fall back to the default")
	}
	if themeKnown("user/alpha") || !themeKnown("user/beta") || !themeKnown(BuiltinThemes[3].Name) || !themeKnown(ThemeNameMatchOmarchy) || !themeKnown(ThemeNameMatchSystem) {
		t.Fatal("themeKnown disagrees with the registry")
	}
}

// The same hostile palettes the Omarchy theme is held to: a custom theme can
// never be less readable than a built-in, and always carries the fixed alert
// colors.
func TestCustomThemePassesContrastChecks(t *testing.T) {
	for name, p := range hostilePalettes {
		t.Run(name, func(t *testing.T) {
			spec := themefile.Spec{
				Name: "hostile", Background: p.Background, Foreground: p.Foreground, Accent: p.Accent,
				Selection: p.Selection, Muted: p.Muted, Surface: p.StatusBg, Unread: p.Ok,
			}
			if err := themefile.ValidateSpec(spec); err != nil {
				t.Fatal(err)
			}
			theme := customTheme(spec)
			styles := BuildStyles(theme, "comfortable", "square")
			for _, check := range contrastChecks {
				fg, bg := check.fg(styles), check.bg(styles)
				if fg == "" || bg == "" {
					t.Errorf("%s: fg=%q bg=%q unset", check.name, fg, bg)
					continue
				}
				if ratio := contrastRatio(fg, bg); ratio < check.minRatio {
					t.Errorf("%s: contrast %.2f:1 < %.1f:1 (fg=%s bg=%s)", check.name, ratio, check.minRatio, fg, bg)
				}
			}
			wantErr := alertRedLight
			if isDark(theme.Bg) {
				wantErr = alertRedDark
			}
			if theme.Error != wantErr {
				t.Errorf("error color %s, want the fixed alert red %s", theme.Error, wantErr)
			}
		})
	}
}

var oscPair = regexp.MustCompile(`^\x1b\]10;#[0-9a-fA-F]{6}\x07\x1b\]11;#[0-9a-fA-F]{6}\x07$`)

func TestTerminalSinkEmitsOnlyPlainHexColors(t *testing.T) {
	for _, th := range BuiltinThemes {
		set, reset := themeColorSequences(th, false)
		if !oscPair.MatchString(set) || reset != "\x1b]110\x07\x1b]111\x07" {
			t.Errorf("%s: built-in theme lost its terminal colors: %q %q", th.Name, set, reset)
		}
	}

	useThemesDir(t)
	SetCustomThemes([]themefile.Spec{themeSpec("ocean", "#4fb3d9")})
	if set, _ := TerminalColorSequences("user/ocean", false); !oscPair.MatchString(set) {
		t.Fatalf("custom theme sequences %q", set)
	}

	hostile := Theme{Fg: "red\x07\x1b]52;c;AAAA\x07", Bg: "#fff"}
	if set, reset := themeColorSequences(hostile, false); set != "" || reset != "" {
		t.Fatalf("a non-hex color reached the terminal: %q %q", set, reset)
	}
	hostile.Fg, hostile.Bg = "#12345\x07", "#00000g"
	if set, _ := themeColorSequences(hostile, true); set != "" {
		t.Fatalf("a malformed color reached the terminal: %q", set)
	}

	for c, want := range map[lipgloss.Color]bool{
		"#000000": true, "#FfAa09": true, "": false, "#fff": false, "#00000": false,
		"#0000000": false, "000000": false, "#00000g": false, "#000000\n": false, "\x1b]52;c": false,
	} {
		if got := safeTermColor(c); got != want {
			t.Errorf("safeTermColor(%q) = %v, want %v", c, got, want)
		}
	}
}

func TestSettingsKeepsAnUnresolvedCustomTheme(t *testing.T) {
	useThemesDir(t)
	cfg := config.DefaultConfig()
	cfg.Theme = "user/gone"
	cfg.Display.Icons = !cfg.Display.Icons // an unrelated change

	s := newSettings(cfg, settingsUpdateState{})
	if !s.themeUnresolved {
		t.Fatal("a missing custom theme must be flagged")
	}
	if got := s.ApplyTo(cfg).Theme; got != "user/gone" {
		t.Fatalf("an unrelated save erased the saved theme: %q", got)
	}

	s.setActiveSection(ssDisplay)
	s.setFocusedPane(settingsPaneDetail)
	s.setFocusedField(sfTheme)
	next, _, _ := s.Update(tea.KeyMsg{Type: tea.KeyRight}, DefaultKeys)
	if !next.themeTouched {
		t.Fatal("cycling the theme must mark it touched")
	}
	if got := next.ApplyTo(cfg).Theme; got == "user/gone" || !themeKnown(got) {
		t.Fatalf("an explicit choice must replace the missing theme, got %q", got)
	}

	// A theme that resolves is written normally.
	cfg.Theme = BuiltinThemes[2].Name
	if got := newSettings(cfg, settingsUpdateState{}).ApplyTo(cfg).Theme; got != cfg.Theme {
		t.Fatalf("built-in theme changed on save: %q", got)
	}
}

func TestRescanPicksUpThemeFilesWithoutRestart(t *testing.T) {
	dir := useThemesDir(t)
	m, _ := newNeedsYouModel(t)
	for _, pt := range PickableThemes() {
		if strings.HasPrefix(pt.Name, "user/") {
			t.Fatal("no custom themes expected yet")
		}
	}

	writeThemeFile(t, dir, themeSpec("ocean", "#4fb3d9"))
	m.openThemePicker()
	found := false
	for _, pt := range PickableThemes() {
		found = found || pt.Name == "user/ocean"
	}
	if !found {
		t.Fatal("a theme file written after startup is not listed when the picker opens")
	}
	if m.overlay != overlayThemePicker {
		t.Fatalf("overlay %v", m.overlay)
	}
}

func TestRescanKeepsMissingThemeAndRestoresIt(t *testing.T) {
	dir := useThemesDir(t)
	configSaveOrig := configSave
	configSave = func(config.Config) error { return nil }
	t.Cleanup(func() { configSave = configSaveOrig })

	writeThemeFile(t, dir, themeSpec("ocean", "#4fb3d9"))
	SetCustomThemes([]themefile.Spec{themeSpec("ocean", "#4fb3d9")})
	m, _ := newNeedsYouModel(t)
	m.cfg.Theme = "user/ocean"
	m.rescanCustomThemes()
	if m.styles.Theme.Name != "user/ocean" || m.confirmedThemeName != "user/ocean" || m.activeThemeName != "user/ocean" {
		t.Fatalf("configured custom theme not applied: styles %q confirmed %q active %q", m.styles.Theme.Name, m.confirmedThemeName, m.activeThemeName)
	}
	before := m.cfg

	// The file disappears: the setting survives, a note says so, the look stays.
	if err := os.Remove(filepath.Join(dir, "ocean.toml")); err != nil {
		t.Fatal(err)
	}
	m.rescanCustomThemes()
	if m.cfg.Theme != "user/ocean" || !reflect.DeepEqual(before, m.cfg) {
		t.Fatalf("a missing theme file changed the saved configuration: %q", m.cfg.Theme)
	}
	if m.themeMissing != "user/ocean" || !m.statusErr || !strings.Contains(m.statusMsg, "not found") || !strings.Contains(m.statusMsg, "kept") {
		t.Fatalf("no visible warning: missing %q status %q", m.themeMissing, m.statusMsg)
	}
	gen := m.statusGeneration
	m.rescanCustomThemes()
	if m.statusGeneration != gen {
		t.Fatal("the warning repeats on every rescan")
	}

	// It comes back, with changed colors, and is applied deliberately.
	writeThemeFile(t, dir, themeSpec("ocean", "#e4b675"))
	m.rescanCustomThemes()
	if m.themeMissing != "" || !strings.Contains(m.statusMsg, "restored") {
		t.Fatalf("theme not restored: missing %q status %q", m.themeMissing, m.statusMsg)
	}
	if m.styles.Theme.Name != "user/ocean" {
		t.Fatalf("restored theme not applied: %q", m.styles.Theme.Name)
	}
	if m.cfg.Theme != "user/ocean" {
		t.Fatal("config changed")
	}
}

func TestSelectionSurvivesRegistryChanges(t *testing.T) {
	dir := useThemesDir(t)
	writeThemeFile(t, dir, themeSpec("alpha", "#4fb3d9"))
	writeThemeFile(t, dir, themeSpec("beta", "#e4b675"))
	LoadCustomThemes()
	m, _ := newNeedsYouModel(t)
	m.cfg.Theme = "user/beta"
	m.rescanCustomThemes()
	idxBefore, _ := pickableIndexByName("user/beta")

	if err := os.Remove(filepath.Join(dir, "alpha.toml")); err != nil {
		t.Fatal(err)
	}
	m.rescanCustomThemes()
	idxAfter, _ := pickableIndexByName("user/beta")
	if idxAfter != idxBefore-1 {
		t.Fatalf("expected the index to shift (%d -> %d) to make this test meaningful", idxBefore, idxAfter)
	}
	if m.confirmedThemeName != "user/beta" || m.activeThemeName != "user/beta" || m.styles.Theme.Name != "user/beta" {
		t.Fatalf("selection drifted: confirmed %q active %q styles %q", m.confirmedThemeName, m.activeThemeName, m.styles.Theme.Name)
	}
}

package ui

import (
	"slices"
	"testing"

	"github.com/allisonhere/tidemail/internal/appearance"
	"github.com/allisonhere/tidemail/internal/config"
)

// stubSystemScheme makes the desktop report scheme and forgets any cached
// answer, restoring the real portal reader when the test ends.
func stubSystemScheme(t *testing.T, scheme appearance.Scheme) {
	t.Helper()
	prevRead, prevOpen := readSystemScheme, openSystemWatcher
	readSystemScheme = func() appearance.Scheme { return scheme }
	resetSystemScheme()
	t.Cleanup(func() {
		readSystemScheme, openSystemWatcher = prevRead, prevOpen
		resetSystemScheme()
	})
}

func resetSystemScheme() {
	systemSchemeState.Lock()
	systemSchemeState.read = false
	systemSchemeState.scheme = appearance.Unknown
	systemSchemeState.Unlock()
}

type fakeSystemWatcher struct {
	initial appearance.Scheme
	changes chan appearance.Scheme
	closed  bool
}

func newFakeSystemWatcher(initial appearance.Scheme) *fakeSystemWatcher {
	return &fakeSystemWatcher{initial: initial, changes: make(chan appearance.Scheme, 4)}
}

func (f *fakeSystemWatcher) Initial() appearance.Scheme        { return f.initial }
func (f *fakeSystemWatcher) Changes() <-chan appearance.Scheme { return f.changes }
func (f *fakeSystemWatcher) Close() error                      { f.closed = true; return nil }

func systemConfig() config.Config {
	cfg := config.DefaultConfig()
	cfg.Theme = ThemeNameMatchSystem
	cfg.ThemeLight = "gruvbox-light"
	cfg.ThemeDark = "nord"
	return cfg
}

func TestMatchSystemFollowsDesktopPreference(t *testing.T) {
	cases := []struct {
		scheme appearance.Scheme
		want   string
	}{
		{appearance.Light, "gruvbox-light"},
		{appearance.NoPreference, "gruvbox-light"}, // GNOME's Light style
		{appearance.Dark, "nord"},
		{appearance.Unknown, "nord"}, // no portal: keep the dark theme
	}
	for _, tc := range cases {
		t.Run(tc.scheme.String(), func(t *testing.T) {
			stubSystemScheme(t, tc.scheme)
			cfg := systemConfig()
			if got, _ := MergedThemeFromConfig(cfg); got.Name != tc.want {
				t.Fatalf("merged theme = %q, want %q", got.Name, tc.want)
			}
			if got := ResolvedThemeName(cfg); got != tc.want {
				t.Fatalf("ResolvedThemeName = %q, want %q", got, tc.want)
			}
		})
	}
}

func TestMatchSystemSlotsFallBackToDefaults(t *testing.T) {
	stubSystemScheme(t, appearance.Light)
	for _, slot := range []string{"", "no-such-theme", ThemeNameMatchSystem, ThemeNameMatchOmarchy} {
		cfg := systemConfig()
		cfg.ThemeLight = slot
		if got := ResolvedThemeName(cfg); got != config.DefaultLightTheme {
			t.Errorf("theme_light %q resolved to %q, want %q", slot, got, config.DefaultLightTheme)
		}
	}
	if got := ResolvedThemeName(config.Config{Theme: "nord"}); got != "nord" {
		t.Errorf("a plain theme resolved to %q", got)
	}
}

func TestSystemWatcherSwitchesThemeLive(t *testing.T) {
	stubSystemScheme(t, appearance.Dark)
	m := NewModel(nil, systemConfig(), "dev", false)
	if m.styles.Theme.Name != "nord" {
		t.Fatalf("startup theme = %q, want nord", m.styles.Theme.Name)
	}

	w := newFakeSystemWatcher(appearance.Dark)
	next, cmd := m.handleSystemWatcherOpened(systemWatcherOpenedMsg{generation: m.systemWatchGeneration, watcher: w})
	m = next.(Model)
	if m.systemWatcher == nil || cmd == nil {
		t.Fatal("opened watcher was not kept and listened to")
	}

	next, cmd = m.handleSystemSchemeChanged(systemSchemeChangedMsg{generation: m.systemWatchGeneration, scheme: appearance.Light})
	m = next.(Model)
	if m.styles.Theme.Name != "gruvbox-light" {
		t.Fatalf("after switching to light the theme is %q", m.styles.Theme.Name)
	}
	if cmd == nil {
		t.Fatal("expected the listener to re-arm and the terminal colors to update")
	}

	// A message from an earlier watcher changes nothing.
	next, cmd = m.handleSystemSchemeChanged(systemSchemeChangedMsg{generation: m.systemWatchGeneration - 1, scheme: appearance.Dark})
	m = next.(Model)
	if cmd != nil || m.styles.Theme.Name != "gruvbox-light" {
		t.Fatal("a stale watcher message was applied")
	}

	// Choosing another theme closes the watcher.
	m.cfg.Theme = "nord"
	if cmd := m.startSystemWatchIfNeeded(); cmd != nil {
		t.Fatal("no watcher should start for a plain theme")
	}
	if !w.closed || m.systemWatcher != nil {
		t.Fatal("the watcher was not closed when leaving match-system")
	}
}

func TestSystemWatcherOpenedForStaleSelectionIsClosed(t *testing.T) {
	stubSystemScheme(t, appearance.Dark)
	cfg := systemConfig()
	cfg.Theme = "nord"
	m := NewModel(nil, cfg, "dev", false)
	w := newFakeSystemWatcher(appearance.Light)
	next, cmd := m.handleSystemWatcherOpened(systemWatcherOpenedMsg{generation: m.systemWatchGeneration, watcher: w})
	if cmd != nil || next.(Model).systemWatcher != nil || !w.closed {
		t.Fatal("a watcher opened after leaving match-system must be closed")
	}
}

func TestSettingsLightDarkRowsFollowMatchSystem(t *testing.T) {
	stubSystemScheme(t, appearance.Dark)
	cfg := systemConfig()
	s := newSettings(cfg, settingsUpdateState{})
	fields := s.sectionFields(ssDisplay)
	if !slices.Contains(fields, sfThemeLight) || !slices.Contains(fields, sfThemeDark) {
		t.Fatalf("match-system must show Light and Dark theme rows: %v", fields)
	}

	s.stepSystemSlot(sfThemeDark, 1)
	if s.themeDark == "nord" || isPseudoTheme(s.themeDark) || !themeKnown(s.themeDark) {
		t.Fatalf("stepping the dark theme gave %q", s.themeDark)
	}
	if got := s.ApplyTo(cfg); got.ThemeDark != s.themeDark || got.ThemeLight != "gruvbox-light" {
		t.Fatalf("ApplyTo wrote light=%q dark=%q", got.ThemeLight, got.ThemeDark)
	}
	for _, th := range systemSlotThemes() {
		if isPseudoTheme(th.Name) {
			t.Fatalf("%q offered as a light/dark theme", th.Name)
		}
	}

	cfg.Theme = "nord"
	plain := newSettings(cfg, settingsUpdateState{})
	if slices.Contains(plain.sectionFields(ssDisplay), sfThemeLight) {
		t.Fatal("Light/Dark rows must be hidden for a plain theme")
	}
}

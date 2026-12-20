package ui

import (
	"context"
	"runtime"
	"strings"
	"sync"
	"time"

	"github.com/allisonhere/tidemail/internal/appearance"
	"github.com/allisonhere/tidemail/internal/config"
	"github.com/charmbracelet/bubbles/spinner"
	tea "github.com/charmbracelet/bubbletea"
)

// ThemeNameMatchSystem is the pseudo-theme that follows the desktop's light or
// dark preference (GNOME Settings → Appearance, read from the freedesktop
// Settings portal). It shows the theme_light theme while the desktop is light
// and the theme_dark theme while it is dark, switching live.
const ThemeNameMatchSystem = "match-system"

// systemIndex is the virtual picker index for "match-system": right after
// "match-omarchy".
var systemIndex = omarchyIndex + 1

// customThemeBase is the picker index of the first custom theme.
var customThemeBase = systemIndex + 1

// systemPlaceholderTheme stands in for match-system in the theme registry; the
// colors that are shown come from theme_light or theme_dark.
var systemPlaceholderTheme = func() Theme {
	t := CatppuccinMocha
	t.Name = ThemeNameMatchSystem
	t.Family, t.Variant = "", ""
	return t
}()

// isMatchSystem reports whether name selects the desktop-following theme.
func isMatchSystem(name string) bool {
	return strings.EqualFold(strings.TrimSpace(name), ThemeNameMatchSystem)
}

// isPseudoTheme reports whether name is a theme whose colors are resolved at
// runtime rather than a palette of its own.
func isPseudoTheme(name string) bool { return isMatchOmarchy(name) || isMatchSystem(name) }

// systemAppearanceSupported reports whether the desktop portal can exist here.
func systemAppearanceSupported() bool {
	return runtime.GOOS != "darwin" && runtime.GOOS != "windows"
}

const systemSchemeReadTimeout = 500 * time.Millisecond

// systemSchemeState caches the desktop preference. It is read once, on first
// use, and then kept current by the portal watcher while match-system is on.
var systemSchemeState struct {
	sync.Mutex
	read   bool
	scheme appearance.Scheme
}

// readSystemScheme asks the portal for the current preference; tests replace it.
var readSystemScheme = func() appearance.Scheme {
	if !systemAppearanceSupported() {
		return appearance.Unknown
	}
	ctx, cancel := context.WithTimeout(context.Background(), systemSchemeReadTimeout)
	defer cancel()
	scheme, err := appearance.Read(ctx)
	if err != nil {
		logNotify("appearance\terror=%q", err)
		return appearance.Unknown
	}
	return scheme
}

// currentSystemScheme is the cached desktop preference, read on first use.
func currentSystemScheme() appearance.Scheme {
	systemSchemeState.Lock()
	defer systemSchemeState.Unlock()
	if !systemSchemeState.read {
		systemSchemeState.scheme = readSystemScheme()
		systemSchemeState.read = true
	}
	return systemSchemeState.scheme
}

// setSystemScheme records a preference reported by the watcher and reports
// whether it changed which theme match-system shows.
func setSystemScheme(s appearance.Scheme) bool {
	systemSchemeState.Lock()
	defer systemSchemeState.Unlock()
	changed := !systemSchemeState.read || systemSchemeState.scheme.PrefersLight() != s.PrefersLight()
	systemSchemeState.scheme = s
	systemSchemeState.read = true
	return changed
}

// systemSlotTheme is the theme a theme_light or theme_dark value selects: the
// fallback when it is blank, unknown, or itself a pseudo-theme.
func systemSlotTheme(name, fallback string) string {
	if name = strings.TrimSpace(name); name == "" || isPseudoTheme(name) || !themeKnown(name) {
		return fallback
	}
	return name
}

// systemThemeName is the theme match-system shows for cfg right now.
func systemThemeName(cfg config.Config) string {
	if currentSystemScheme().PrefersLight() {
		return systemSlotTheme(cfg.ThemeLight, config.DefaultLightTheme)
	}
	return systemSlotTheme(cfg.ThemeDark, config.DefaultDarkTheme)
}

// ResolvedThemeName is the concrete theme cfg.Theme shows: the current light
// or dark theme for match-system, cfg.Theme otherwise.
func ResolvedThemeName(cfg config.Config) string {
	if isMatchSystem(cfg.Theme) {
		return systemThemeName(cfg)
	}
	return cfg.Theme
}

// systemSlotThemes are the themes offered for theme_light and theme_dark:
// every built-in and custom theme, without the pseudo-themes.
func systemSlotThemes() []Theme {
	out := make([]Theme, 0, len(PickableThemes()))
	for _, t := range PickableThemes() {
		if !isPseudoTheme(t.Name) {
			out = append(out, t)
		}
	}
	return out
}

// systemWatcher is the part of *appearance.Watcher the model uses.
type systemWatcher interface {
	Initial() appearance.Scheme
	Changes() <-chan appearance.Scheme
	Close() error
}

// openSystemWatcher subscribes to the portal; tests replace it.
var openSystemWatcher = func() (systemWatcher, error) {
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()
	w, err := appearance.Open(ctx)
	if err != nil {
		return nil, err
	}
	return w, nil
}

type systemWatcherOpenedMsg struct {
	generation uint64
	watcher    systemWatcher
}

type systemSchemeChangedMsg struct {
	generation uint64
	scheme     appearance.Scheme
	closed     bool
}

// openSystemWatchCmd opens the portal watcher off the UI goroutine.
func openSystemWatchCmd(generation uint64) tea.Cmd {
	if !systemAppearanceSupported() {
		return nil
	}
	return func() tea.Msg {
		w, err := openSystemWatcher()
		if err != nil {
			logNotify("appearance\terror=%q", err)
			return systemWatcherOpenedMsg{generation: generation}
		}
		return systemWatcherOpenedMsg{generation: generation, watcher: w}
	}
}

// listenSystemSchemeCmd waits for the next preference change.
func listenSystemSchemeCmd(generation uint64, w systemWatcher) tea.Cmd {
	changes := w.Changes()
	return func() tea.Msg {
		scheme, ok := <-changes
		return systemSchemeChangedMsg{generation: generation, scheme: scheme, closed: !ok}
	}
}

// stopSystemWatch closes the portal watcher, if one is open.
func (m *Model) stopSystemWatch() {
	if m.systemWatcher != nil {
		_ = m.systemWatcher.Close()
		m.systemWatcher = nil
	}
}

// startSystemWatchIfNeeded drops any running watcher and, when the active
// theme is match-system, opens a new one. The generation makes messages from
// an earlier watcher harmless.
func (m *Model) startSystemWatchIfNeeded() tea.Cmd {
	m.systemWatchGeneration++
	m.stopSystemWatch()
	if !isMatchSystem(m.cfg.Theme) {
		return nil
	}
	return m.backgroundCommand(openSystemWatchCmd(m.systemWatchGeneration))
}

func (m Model) handleSystemWatcherOpened(msg systemWatcherOpenedMsg) (tea.Model, tea.Cmd) {
	if msg.watcher == nil {
		return m, nil
	}
	if msg.generation != m.systemWatchGeneration || !isMatchSystem(m.cfg.Theme) {
		_ = msg.watcher.Close()
		return m, nil
	}
	m.stopSystemWatch()
	m.systemWatcher = msg.watcher
	listen := m.backgroundCommand(listenSystemSchemeCmd(msg.generation, msg.watcher))
	if setSystemScheme(msg.watcher.Initial()) {
		return m, tea.Batch(listen, m.reapplySystemTheme())
	}
	return m, listen
}

func (m Model) handleSystemSchemeChanged(msg systemSchemeChangedMsg) (tea.Model, tea.Cmd) {
	if msg.generation != m.systemWatchGeneration || m.systemWatcher == nil {
		return m, nil
	}
	if msg.closed {
		// Logged so a watcher that stops (bus restart, portal gone) is visible
		// in Settings → Advanced → View Logs rather than silently not switching.
		logNotify("appearance\twatcher closed; match-system stops switching until the theme is reselected or TideMail restarts")
		m.systemWatcher = nil
		return m, nil
	}
	listen := m.backgroundCommand(listenSystemSchemeCmd(msg.generation, m.systemWatcher))
	if setSystemScheme(msg.scheme) {
		return m, tea.Batch(listen, m.reapplySystemTheme())
	}
	return m, listen
}

// reapplySystemTheme restyles the app after the desktop switched between
// light and dark, when what is on screen is match-system: the saved theme, or
// the theme being previewed in Settings or the T picker. A preview of some
// other theme is left alone; leaving it puts the current colors back.
func (m *Model) reapplySystemTheme() tea.Cmd {
	cfg, name := m.cfg, m.activeThemeName
	if m.overlay == overlaySettings {
		cfg, name = m.settings.previewConfig(m.cfg), pickableThemeNameAt(m.settings.themeIdx)
	}
	if !isMatchSystem(name) {
		return nil
	}
	merged := MergedThemeByName(cfg, name)
	m.setStyles(BuildStyles(merged, cfg.Display.Density, cfg.Display.PaneCorners))
	if ThemeUsesASCII(merged.Name) {
		m.spinner.Spinner = spinner.Line
	} else {
		m.spinner.Spinner = spinner.Dot
	}
	if m.activeMessageRowCount() > 0 {
		m.setViewportForCurrentRow()
	}
	return m.termColorsCmd(merged.Fg, merged.Bg)
}

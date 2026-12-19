package ui

// The theme picker (T). The list, search, swatches and sample are tideui's
// ThemePicker; this file is the part that belongs to TideMail: translating
// TideMail's configurable key bindings into the keys the picker understands,
// previewing the highlighted theme across the whole app, and saving the one
// that is kept. Moving the cursor previews the theme; Enter keeps it and
// writes it to config, Esc puts the confirmed theme back.

import (
	"github.com/allisonhere/tideui"
	tea "github.com/charmbracelet/bubbletea"
)

// themePickerSize is the picker's width and the height it may use on a screen
// of the given size.
func themePickerSize(screenW, screenH int) (w, h int) {
	return min(screenW-4, 46), min(screenH-4, 26)
}

// newThemePicker builds the picker over every pickable theme, opened on name.
// match-omarchy and match-system take their colors from the desktop at
// runtime, so the placeholder palette's swatch would be misleading and is left
// off.
func newThemePicker(name string) tideui.ThemePicker {
	picker := tideui.NewThemePicker(tideui.ThemePickerOptions{
		Themes:       PickableThemes(),
		InitialTheme: name,
		HideSwatch:   func(t Theme) bool { return isPseudoTheme(t.Name) },
	})
	picker.Open(name)
	return picker
}

// openThemePicker shows the picker on the confirmed theme with no filter. It
// rescans the themes directory first so the list is current.
func (m *Model) openThemePicker() tea.Cmd {
	cmd := m.rescanCustomThemes()
	m.overlay = overlayThemePicker
	m.themePicker = newThemePicker(m.confirmedThemeName)
	return cmd
}

// renderThemePicker draws the picker as a finished panel.
func (m Model) renderThemePicker(width, height int) string {
	// Plain key glyphs, not tideui's emoji default: its Enter is "↩️", a narrow
	// arrow made wide by a variation selector. tideui counts it as two cells,
	// but terminals that ignore the selector draw one, which pulls the rest of
	// the hint row, the modal's right border included, one column left.
	renderer := tideui.NewRenderer(m.styles.Theme, tideui.StyleOptions{IconStyle: tideui.IconPlain})
	return m.themePicker.SoftModal(renderer, width, height, "tidemail").Content
}

// themePickerKey turns a key press into the key the picker understands. While
// the search has focus every key is typed text and passes through untouched.
// Otherwise only TideMail's own bindings for up, down, confirm and cancel are
// forwarded, so a remapped binding works here and an unbound key does nothing.
// "/" starts the search.
func (m Model) themePickerKey(msg tea.KeyMsg) (tea.KeyMsg, bool) {
	if m.themePicker.Filtering() {
		return msg, true
	}
	switch {
	case msg.String() == "/":
		return msg, true
	case keyMatches(msg, m.keys.Up):
		return tea.KeyMsg{Type: tea.KeyUp}, true
	case keyMatches(msg, m.keys.Down):
		return tea.KeyMsg{Type: tea.KeyDown}, true
	case keyMatches(msg, m.keys.Confirm):
		return tea.KeyMsg{Type: tea.KeyEnter}, true
	case keyMatches(msg, m.keys.Cancel):
		return tea.KeyMsg{Type: tea.KeyEsc}, true
	}
	return msg, false
}

// previewTheme applies the theme called name across the app without saving it.
func (m *Model) previewTheme(name string) {
	m.activeThemeName = name
	m.setStyles(BuildStyles(MergedThemeByName(m.cfg, name), m.cfg.Display.Density, m.cfg.Display.PaneCorners))
	if m.activeMessageRowCount() > 0 {
		m.setViewportForCurrentRow()
	}
}

func (m Model) handleThemePickerKey(msg tea.KeyMsg) (tea.Model, tea.Cmd) {
	key, ok := m.themePickerKey(msg)
	if !ok {
		return m, nil
	}
	prevTheme := m.activeThemeName
	var themeCmd tea.Cmd

	switch m.themePicker.Update(key) {
	case tideui.ThemePickerConfirm:
		if name := m.themePicker.ConfirmedTheme().Name; themeKnown(name) {
			m.confirmedThemeName = name
			m.cfg.Theme = name
			m.themeMissing = ""
			_ = m.saveConfig()
		}
		m.overlay = overlayNone
		themeCmd = tea.Batch(m.startOmarchyWatchIfNeeded(), m.startSystemWatchIfNeeded())
	case tideui.ThemePickerCancel:
		m.overlay = overlayNone
		m.previewTheme(m.confirmedThemeName)
	default:
		// Navigation and search move the highlighted theme: preview it.
		if name := m.themePicker.PreviewTheme().Name; name != m.activeThemeName && themeKnown(name) {
			m.previewTheme(name)
		}
	}
	if m.activeThemeName != prevTheme {
		return m, tea.Batch(themeCmd, m.termColorsCmd(m.styles.Theme.Fg, m.styles.Theme.Bg))
	}
	return m, themeCmd
}

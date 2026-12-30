package ui

// Host-owned theme preview and apply, for plugins that declare theme_preview
// (Theme Studio). A plugin sends a palette; TideMail validates it, builds the
// same corrected theme a saved file would get, and draws a small sample inside
// the plugin overlay. Nothing outside the sample changes while it is shown. The
// only way to keep a theme is the "a" key and a TideMail confirmation, and only
// for a theme that is saved in the themes folder and unchanged since the
// preview. The plugin never sets, and never learns, the configured theme beyond
// the name it is sent in its context.

import (
	"fmt"
	"strings"

	"github.com/charmbracelet/lipgloss"

	tea "github.com/charmbracelet/bubbletea"

	"github.com/allisonhere/tidemail/internal/plugin"
	"github.com/allisonhere/tidemail/internal/themefile"
)

// screenPreview is the preview showing over a plugin screen.
type screenPreview struct {
	// id is "user/<stem>" for a saved theme, "" for a draft.
	id    string
	label string
	spec  themefile.Spec
	// theme is what the palette becomes in TideMail: the file's colors after the
	// readability floors.
	theme Theme
	fixes []string
	// confirm is true while the apply confirmation is showing; cursor is its
	// focused button (0 cancel, 1 apply).
	confirm bool
	cursor  int
	note    string
}

// newScreenPreview builds a preview from a validated plugin palette.
func newScreenPreview(p *plugin.ScreenPreview) *screenPreview {
	spec := p.Palette
	spec.Name = strings.TrimPrefix(p.ID, customThemePrefix)
	if p.ID == "" {
		spec.Name = "preview"
	}
	spec.Label = p.Label
	return &screenPreview{
		id: p.ID, label: p.Label, spec: spec,
		theme: customTheme(spec), fixes: themeCorrections(spec),
	}
}

// themeCorrections lists the colors the readability floors changed, so a
// palette that looks different from its file is explained rather than a
// surprise.
func themeCorrections(s themefile.Spec) []string {
	raw := omarchyTheme(customPalette(s))
	fixed := contrastCorrectTheme(raw)
	var out []string
	add := func(name string, before, after lipgloss.Color) {
		if before != after {
			out = append(out, fmt.Sprintf("%s %s → %s", name, before, after))
		}
	}
	add("Foreground", raw.Fg, fixed.Fg)
	add("Accent", raw.BorderFocus, fixed.BorderFocus)
	// Colors the file left out are derived; only colors the user wrote are
	// reported as changed.
	if s.Selection != "" {
		add("Selection", raw.Selected, fixed.Selected)
	}
	if s.Unread != "" {
		add("Unread", raw.Unread, fixed.Unread)
	}
	if s.Surface != "" {
		add("Surface", raw.StatusBar, fixed.StatusBar)
	}
	return out
}

// applyBlocked says why the theme cannot be applied now, or "" when it can. A
// preview applies only when its theme is saved and the file on disk still gives
// exactly these colors, so the confirmed theme is the one the user looked at.
func (p *screenPreview) applyBlocked() string {
	if p.id == "" {
		return "This is a draft. Save it, then preview the saved theme to apply it."
	}
	reg, _, ok := customThemeByName(p.id)
	if !ok {
		return "That theme is no longer in your themes folder."
	}
	want := p.theme
	want.Variant = reg.Variant
	if want != reg {
		return "The theme file changed after this preview. Preview it again."
	}
	return ""
}

func (m Model) handleScreenPreviewKey(msg tea.KeyMsg) (tea.Model, tea.Cmd) {
	s := m.plugins.screen
	p := s.preview
	if p.confirm {
		switch {
		case keyMatches(msg, m.keys.Cancel, m.keys.Back, m.keys.No):
			p.confirm = false
		case keyMatches(msg, m.keys.Left, m.keys.Right) || msg.Type == tea.KeyTab || msg.Type == tea.KeyShiftTab:
			p.cursor = 1 - p.cursor
		case keyMatches(msg, m.keys.Yes), keyMatches(msg, m.keys.Confirm) && p.cursor == 1:
			return m.applyScreenPreview()
		case keyMatches(msg, m.keys.Confirm):
			p.confirm = false
		}
		return m, nil
	}
	switch {
	case keyMatches(msg, m.keys.Cancel, m.keys.Back, m.keys.Confirm):
		s.preview = nil
	case msg.String() == "a":
		// Look at the folder again: what is applied is what is on disk now.
		cmd := m.rescanCustomThemes()
		if reason := p.applyBlocked(); reason != "" {
			p.note = reason
			return m, cmd
		}
		p.note, p.confirm, p.cursor = "", true, 1
		return m, cmd
	}
	return m, nil
}

// applyScreenPreview makes the previewed theme the configured one, as the theme
// picker does, and touches nothing else.
func (m Model) applyScreenPreview() (tea.Model, tea.Cmd) {
	s := m.plugins.screen
	p := s.preview
	cmd := m.rescanCustomThemes()
	if reason := p.applyBlocked(); reason != "" {
		p.confirm, p.note = false, reason
		return m, cmd
	}
	s.preview = nil
	name := canonicalThemeName(p.id)
	m.cfg.Theme = name
	m.confirmedThemeName = name
	m.themeMissing = ""
	// An open Settings form must not write the old theme back when it is saved.
	m.settings.themeName = name
	m.settings.themeUnresolved, m.settings.themeTouched = false, false
	if idx, ok := pickableIndexByName(name); ok {
		m.settings.themeIdx = idx
	}
	if err := m.saveConfig(); err != nil {
		m.setStatus("Theme applied but not saved: "+sanitizePluginLine(err.Error()), true)
	} else {
		m.setStatus("Theme set to "+sanitizePluginLine(p.label), false)
	}
	m.previewTheme(name)
	return m, tea.Batch(cmd, m.startOmarchyWatchIfNeeded(), m.termColorsCmd(m.styles.Theme.Fg, m.styles.Theme.Bg), m.clearStatusCmd())
}

// ── Rendering ────────────────────────────────────────────────────────────────

func (m Model) renderScreenPreview(s *pluginScreen) string {
	p := s.preview
	winW := max(1, min(m.width-4, 64))
	chrome := newManagerChrome(winW, m.styles.Theme, m.styles.PlainUI)
	base := lipgloss.NewStyle().Background(chrome.baseBg)
	if p.confirm {
		return m.renderPreviewConfirm(p, winW, chrome)
	}
	sw := max(1, winW-4)
	rows := []string{base.Width(winW).Render("")}
	for _, line := range m.previewSample(p.theme, sw) {
		rows = append(rows, padStyled(base.Padding(0, 2).Render(line), winW, chrome.baseBg))
	}
	text := func(color lipgloss.Color, s string) string {
		return padStyled(base.Padding(0, 2).Foreground(color).Render(truncate(sanitizePluginLine(s), sw)), winW, chrome.baseBg)
	}
	rows = append(rows, base.Width(winW).Render(""))
	title := sanitizePluginLine(p.label)
	if p.id == "" {
		rows = append(rows, text(chrome.text, title+"  (draft, not saved)"))
	} else {
		rows = append(rows, text(chrome.text, title+"  ("+sanitizePluginLine(p.id)+")"))
	}
	if len(p.fixes) > 0 {
		rows = append(rows, text(chrome.muted, "Adjusted so the interface stays readable:"))
		for _, f := range p.fixes {
			rows = append(rows, text(chrome.muted, "  "+f))
		}
	} else {
		rows = append(rows, text(chrome.muted, "No color needed adjusting."))
	}
	if p.note != "" {
		rows = append(rows, text(chrome.accent, p.note))
	}
	rows = append(rows, base.Width(winW).Render(""))
	hints := renderSoftHints(winW, chrome, "a", "apply", "esc", "back")
	inner := lipgloss.JoinVertical(lipgloss.Left, lipgloss.JoinVertical(lipgloss.Left, rows...), hints)
	inner = clampView(inner, winW, strings.Count(inner, "\n")+1, chrome.baseBg)
	return renderSoftPanelBox(inner, winW, "tidemail", "theme preview", chrome)
}

// previewSample draws a small mailbox with the candidate theme's own styles. It
// builds styles for the candidate only; the running app's styles are untouched.
func (m Model) previewSample(t Theme, w int) []string {
	st := BuildStyles(t, m.cfg.Display.Density, m.cfg.Display.PaneCorners)
	fit := func(s string) string { return truncate(s, max(1, w-4)) }
	dot := st.UnreadDot.Render("● ")
	return []string{
		st.PaneHeaderActive.Width(w).MaxWidth(w).Render(" " + fit("Inbox")),
		dot + st.ArticleUnread.Width(max(1, w-2)).MaxWidth(max(1, w-2)).Render(fit("Alice Park   Quarterly report")),
		st.ArticleRead.Width(w).MaxWidth(w).Render(fit("  Bob Lee      Re: lunch on Friday")),
		st.ArticleSelected.Width(w).MaxWidth(w).Render(fit("  Carol Wu     Invoice 1042")),
		st.ContentBody.Width(w).MaxWidth(w).Render(" " + fit("Thanks, that works for me.")),
		st.ContentMeta.Width(w).MaxWidth(w).Render(" " + fit("Sent yesterday at 09:41")),
		st.StatusError.Width(w).MaxWidth(w).Render(fit("Could not reach the server")),
		st.StatusBar.Width(w).MaxWidth(w).Render(fit("INBOX   3 unread")),
	}
}

func (m Model) renderPreviewConfirm(p *screenPreview, winW int, chrome managerChrome) string {
	winW = max(1, min(winW, 58))
	base := lipgloss.NewStyle().Background(chrome.baseBg)
	button := func(label string, focused bool) string {
		switch {
		case chrome.plainUI && focused:
			return "[>" + label + "<]"
		case chrome.plainUI:
			return "[" + label + "]"
		case focused:
			return lipgloss.NewStyle().Background(chrome.accent).Foreground(chrome.accentFg).Bold(true).Render(" " + label + " ")
		}
		return base.Foreground(chrome.text).Render(" " + label + " ")
	}
	body := "Use " + sanitizePluginLine(p.label) + " as your TideMail theme? You can change it again in the theme picker" + inParens(" ", shownKeys.ThemePicker) + "."
	buttons := button("Cancel", p.cursor == 0) + base.Render("  ") + button("Apply", p.cursor == 1)
	content := lipgloss.NewStyle().Background(chrome.baseBg).Foreground(chrome.text).Width(winW).Padding(1, 2).
		Render(base.Foreground(chrome.text).Render(body) + "\n\n" + buttons)
	hints := renderSoftHints(winW, chrome, "←→", "choose", "enter", "select", "y", "apply", "esc", "cancel")
	inner := lipgloss.JoinVertical(lipgloss.Left, content, hints)
	inner = clampView(inner, winW, strings.Count(inner, "\n")+1, chrome.baseBg)
	return renderSoftPanelBox(inner, winW, "tidemail", "apply theme", chrome)
}

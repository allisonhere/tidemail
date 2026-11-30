package ui

import (
	"fmt"
	"strings"

	"github.com/charmbracelet/lipgloss"

	"github.com/allisonhere/tidemail/internal/plugin"
)

// screenPanelSize is the size of the screen overlay's panel.
func (m Model) screenPanelSize() (int, int) {
	return max(1, min(m.width-4, 84)), max(1, min(m.height-4, 32))
}

// screenBodyRows is how many rows of the panel the scrolling body gets; the
// notice and the action bar always keep their own rows below it.
func screenBodyRows(winH int) int { return max(1, pluginScrollHeight(winH)-2) }

// screenMaxScroll is the largest scroll offset of a view-only screen.
func (m Model) screenMaxScroll(s *pluginScreen) int {
	winW, winH := m.screenPanelSize()
	chrome := newManagerChrome(winW, m.styles.Theme, m.styles.PlainUI)
	lines, _ := m.screenBodyLines(s, winW-4, chrome)
	return max(0, len(lines)-screenBodyRows(winH))
}

func (m Model) renderPluginScreen() string {
	s := m.plugins.screen
	winW, winH := m.screenPanelSize()
	chrome := newManagerChrome(winW, m.styles.Theme, m.styles.PlainUI)
	title := "plugin"
	if s != nil {
		title = m.pluginDisplayName(s.pluginID)
	}
	if s != nil && s.preview != nil {
		return m.renderScreenPreview(s)
	}
	if s != nil && s.confirm != nil {
		return m.renderScreenConfirm(s, winW, chrome)
	}
	base := lipgloss.NewStyle().Background(chrome.baseBg)
	blank := base.Width(winW).Render("")
	bodyW := max(1, winW-4)
	row := func(line string) string {
		return padStyled(base.Padding(0, 2).Render(line), winW, chrome.baseBg)
	}

	var body []string
	focusLine := -1
	if s == nil || s.screen == nil {
		body = []string{base.Foreground(chrome.muted).Render("opening…")}
	} else {
		body, focusLine = m.screenBodyLines(s, bodyW, chrome)
	}
	bodyH := screenBodyRows(winH)
	scroll := 0
	if s != nil {
		scroll = s.scroll
	}
	if focusLine >= 0 {
		// Keep the focused row on screen with one row of context after it.
		scroll = max(0, focusLine-bodyH+2)
	}
	scroll = clamp(scroll, 0, max(0, len(body)-bodyH))

	rows := []string{blank}
	for _, line := range body[scroll:min(len(body), scroll+bodyH)] {
		rows = append(rows, row(line))
	}
	for len(rows) < bodyH+1 {
		rows = append(rows, blank)
	}
	rows = append(rows, row(m.screenNoticeLine(s, chrome)), row(m.screenActionBar(s, bodyW, chrome)))
	hints := renderSoftHints(winW, chrome, m.screenHintPairs(s)...)
	inner := lipgloss.JoinVertical(lipgloss.Left, lipgloss.JoinVertical(lipgloss.Left, rows...), hints)
	inner = clampView(inner, winW, strings.Count(inner, "\n")+1, chrome.baseBg)
	return renderSoftPanelBox(inner, winW, "tidemail", title, chrome)
}

// screenToneMarker is a two-cell text marker so a tone never relies on color.
func screenToneMarker(tone string) string {
	switch tone {
	case plugin.ToneCritical:
		return "! "
	case plugin.ToneAttention:
		return "~ "
	case plugin.TonePositive:
		return "+ "
	}
	return "  "
}

// screenBodyLines lays the screen's body out as panel lines of at most w cells
// and returns the index of the focused row (-1 when the body has none).
func (m Model) screenBodyLines(s *pluginScreen, w int, chrome managerChrome) ([]string, int) {
	sc := s.screen
	p := viewPainter{m: m, chrome: chrome, width: max(20, w), plain: chrome.plainUI}
	base := lipgloss.NewStyle().Background(chrome.baseBg)
	text := p.text()
	muted := p.muted()
	var lines []string
	focus := -1

	head := p.style(p.accent()).Bold(true).Render(truncate(sanitizePluginLine(sc.Title), w))
	if sc.Subtitle != "" {
		head = truncateStyled(head+muted.Render("  "+sanitizePluginLine(sc.Subtitle)), w, chrome.baseBg)
	}
	lines = append(lines, head, "")
	if sc.View != nil {
		lines = append(lines, m.pluginViewLines(sc.View, w, chrome)...)
	}

	if l := sc.List; l != nil {
		heading := sanitizePluginLine(l.Label)
		if l.Page != nil {
			heading = strings.TrimSpace(fmt.Sprintf("%s  page %d/%d", heading, l.Page.Number, l.Page.Total))
		}
		if heading != "" {
			lines = append(lines, muted.Render(truncate(heading, w)))
		}
		if s.filtering || s.filterText != "" {
			in := s.filter
			in.Width = max(1, w-4)
			in.TextStyle = text
			in.PlaceholderStyle = muted
			lines = append(lines, muted.Render("/ ")+in.View())
		}
		items := s.visibleItems()
		if len(items) == 0 {
			empty := sanitizePluginLine(l.Empty)
			switch {
			case s.filterText != "":
				empty = "No matches on this page"
			case empty == "":
				empty = "Nothing here"
			}
			lines = append(lines, muted.Render(truncate(empty, w)))
		}
		labelW := 10
		for _, it := range items {
			labelW = max(labelW, lipgloss.Width(sanitizePluginLine(it.Label)))
		}
		labelW = min(labelW, max(10, w*55/100))
		for i, it := range items {
			if i == s.cursor {
				focus = len(lines)
			}
			label := sanitizePluginLine(it.Label)
			style := text
			if it.Tone != plugin.ToneNeutral && it.Tone != "" && !chrome.plainUI {
				style = p.style(p.toneColor(it.Tone))
			}
			line := softRail(chrome, i == s.cursor && s.focus == screenFocusBody, chrome.baseBg) +
				style.Render(screenToneMarker(it.Tone)+padRight(truncate(label, labelW-2), labelW-2))
			if detail := sanitizePluginLine(it.Detail); detail != "" {
				line += muted.Render("  " + truncate(detail, max(1, w-2-labelW-2)))
			}
			lines = append(lines, truncateStyled(line, w, chrome.baseBg))
		}
	}

	if len(sc.Form) > 0 {
		labelW := 8
		for _, f := range sc.Form {
			labelW = max(labelW, lipgloss.Width(sanitizePluginLine(f.Label)))
		}
		labelW = min(labelW, max(8, w/3))
		for i, f := range sc.Form {
			active := i == s.cursor && s.focus == screenFocusBody
			if active {
				focus = len(lines)
			}
			label := padRight(truncate(sanitizePluginLine(f.Label), labelW), labelW)
			line := softRail(chrome, active, chrome.baseBg) + text.Render(label) + base.Render("  ") +
				m.screenFieldValue(s, i, active, max(1, w-2-labelW-2), chrome)
			lines = append(lines, truncateStyled(line, w, chrome.baseBg))
		}
	}
	return lines, focus
}

// screenFieldValue draws one field's value.
func (m Model) screenFieldValue(s *pluginScreen, i int, active bool, w int, chrome managerChrome) string {
	p := viewPainter{m: m, chrome: chrome, width: w, plain: chrome.plainUI}
	f, st := s.screen.Form[i], s.fields[i]
	switch f.Type {
	case plugin.FieldText:
		in := st.input
		in.Width = max(1, w-1)
		in.TextStyle = p.text()
		in.PlaceholderStyle = p.muted()
		in.PromptStyle = p.text()
		if !active {
			in.Blur()
		}
		return in.View()
	case plugin.FieldBool:
		if st.on {
			return p.text().Render("[on]")
		}
		return p.muted().Render("[off]")
	case plugin.FieldSelect:
		return p.text().Render("‹ " + truncate(sanitizePluginLine(f.Options[st.option].Label), max(1, w-4)) + " ›")
	case plugin.FieldColor:
		if st.color == "" {
			return p.muted().Render("unset")
		}
		swatch := ""
		if !chrome.plainUI {
			// The color is #rrggbb: it came from the validated screen or the
			// color picker.
			swatch = lipgloss.NewStyle().Background(lipgloss.Color(st.color)).Render("  ") + p.text().Render(" ")
		}
		return swatch + p.text().Render(st.color)
	}
	return ""
}

// screenNoticeLine is the row above the action bar: a working indicator, the
// last notice, or nothing.
func (m Model) screenNoticeLine(s *pluginScreen, chrome managerChrome) string {
	base := lipgloss.NewStyle().Background(chrome.baseBg)
	if s == nil {
		return ""
	}
	if s.busy {
		return base.Foreground(chrome.muted).Render("working…")
	}
	n := s.notice
	if n == nil {
		return ""
	}
	color := chrome.muted
	switch n.Tone {
	case plugin.ToneCritical:
		color = chrome.errorFg
	case plugin.TonePositive:
		color = chrome.successFg
	case plugin.ToneAttention:
		color = chrome.pendingFg
	}
	if chrome.plainUI {
		return truncate(screenToneMarker(n.Tone)+sanitizePluginLine(n.Text), 80)
	}
	return base.Foreground(color).Render(truncate(screenToneMarker(n.Tone)+sanitizePluginLine(n.Text), 120))
}

// screenActionBar draws the actions as pills; the focused one is highlighted
// and a disabled one is dimmed. Accelerators are shown only where they work.
func (m Model) screenActionBar(s *pluginScreen, w int, chrome managerChrome) string {
	if s == nil || s.screen == nil || len(s.screen.Actions) == 0 {
		return ""
	}
	base := lipgloss.NewStyle().Background(chrome.baseBg)
	var parts []string
	for i, a := range s.screen.Actions {
		label := sanitizePluginLine(a.Label)
		if m.screenKeyActive(a) {
			label += " (" + a.Key + ")"
		}
		blocked := screenActionBlocked(s, a) != ""
		focused := s.focus == screenFocusActions && i == s.actionIx
		switch {
		case chrome.plainUI && focused:
			parts = append(parts, "[>"+label+"<]")
		case chrome.plainUI && blocked:
			parts = append(parts, "["+label+" -]")
		case chrome.plainUI:
			parts = append(parts, "["+label+"]")
		case focused:
			parts = append(parts, lipgloss.NewStyle().Background(chrome.accent).Foreground(chrome.accentFg).Bold(true).Render(" "+label+" "))
		case blocked:
			parts = append(parts, base.Foreground(chrome.muted).Faint(true).Render(" "+label+" "))
		default:
			parts = append(parts, base.Foreground(chrome.text).Render(" "+label+" "))
		}
	}
	return truncateStyled(strings.Join(parts, base.Render(" ")), w, chrome.baseBg)
}

// screenHintPairs are the footer hints for the current state.
func (m Model) screenHintPairs(s *pluginScreen) []string {
	if s == nil || s.screen == nil || s.busy {
		return []string{"esc", "cancel"}
	}
	sc := s.screen
	var pairs []string
	switch {
	case s.focus == screenFocusActions:
		pairs = []string{"←→", "choose", "enter", "run", "tab", "back"}
	case len(sc.Form) > 0:
		pairs = []string{"↑↓/tab", "field"}
		switch sc.Form[s.cursor].Type {
		case plugin.FieldBool:
			pairs = append(pairs, "space", "toggle")
		case plugin.FieldSelect:
			pairs = append(pairs, "←→", "change")
		case plugin.FieldColor:
			pairs = append(pairs, "enter", "pick color")
			if sc.Form[s.cursor].Optional {
				pairs = append(pairs, "x", "clear")
			}
		}
		if a, ok := screenDefaultAction(sc); ok && sc.Form[s.cursor].Type != plugin.FieldColor {
			pairs = append(pairs, "enter", strings.ToLower(sanitizePluginLine(a.Label)))
		}
	case sc.List != nil:
		pairs = []string{"↑↓", "select"}
		if a, ok := screenDefaultAction(sc); ok {
			pairs = append(pairs, "enter", strings.ToLower(sanitizePluginLine(a.Label)))
		}
		if len(sc.Actions) > 0 {
			pairs = append(pairs, "tab", "actions")
		}
		if sc.List.Filterable {
			pairs = append(pairs, "/", "filter")
		}
		if sc.List.Page != nil {
			pairs = append(pairs, "[ ]", "page")
		}
	default:
		pairs = []string{"↑↓", "scroll"}
		if len(sc.Actions) > 0 {
			pairs = append(pairs, "tab", "actions")
		}
	}
	if s.filtering {
		pairs = []string{"enter", "keep", "esc", "clear"}
	}
	if s.focus == screenFocusBody && len(sc.Form) == 0 {
		for _, a := range sc.Actions {
			if m.screenKeyActive(a) {
				pairs = append(pairs, a.Key, strings.ToLower(sanitizePluginLine(a.Label)))
			}
		}
	}
	return append(pairs, "esc", "close")
}

// renderScreenConfirm draws a host-owned confirmation. The title and text are
// the plugin's words, sanitized; the buttons and the choice are TideMail's.
func (m Model) renderScreenConfirm(s *pluginScreen, winW int, chrome managerChrome) string {
	c := s.confirm
	winW = max(1, min(winW, 58))
	base := lipgloss.NewStyle().Background(chrome.baseBg)
	text := base.Foreground(chrome.text)
	body := sanitizePluginLine(c.action.Confirmation.Text)
	if body == "" {
		body = "Run " + sanitizePluginLine(c.action.Label) + "?"
	}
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
	buttons := button("Cancel", c.cursor == 0) + base.Render("  ") + button(sanitizePluginLine(c.action.Label), c.cursor == 1)
	content := lipgloss.NewStyle().Background(chrome.baseBg).Foreground(chrome.text).Width(winW).Padding(1, 2).
		Render(text.Render(body) + "\n\n" + buttons)
	hints := renderSoftHints(winW, chrome, "←→", "choose", "enter", "select", "y", "confirm", "esc", "cancel")
	inner := lipgloss.JoinVertical(lipgloss.Left, content, hints)
	inner = clampView(inner, winW, strings.Count(inner, "\n")+1, chrome.baseBg)
	return renderSoftPanelBox(inner, winW, "tidemail", strings.ToLower(truncate(sanitizePluginLine(c.action.Confirmation.Title), 40)), chrome)
}

// renderPluginMenu draws the launch menu.
func (m Model) renderPluginMenu() string {
	menu := m.plugins.menu
	winW := max(1, min(m.width-4, 50))
	chrome := newManagerChrome(winW, m.styles.Theme, m.styles.PlainUI)
	base := lipgloss.NewStyle().Background(chrome.baseBg)
	var lines []string
	name := ""
	if menu != nil {
		name = m.pluginDisplayName(menu.pluginID)
		for i, c := range m.menuItems(menu.pluginID) {
			label := launchLabel(c)
			if i == 0 {
				label += " (default)"
			}
			lines = append(lines, softRail(chrome, i == menu.cursor, chrome.baseBg)+base.Foreground(chrome.text).Render(label))
		}
	}
	body := lipgloss.NewStyle().Background(chrome.baseBg).Width(winW).Padding(1, 2).Render(strings.Join(lines, "\n"))
	hints := renderSoftHints(winW, chrome, "↑↓", "select", "enter", "launch", "esc", "back")
	inner := lipgloss.JoinVertical(lipgloss.Left, body, hints)
	inner = clampView(inner, winW, strings.Count(inner, "\n")+1, chrome.baseBg)
	return renderSoftPanelBox(inner, winW, "tidemail", strings.ToLower(truncate(name, 30)), chrome)
}

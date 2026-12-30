package ui

import (
	"fmt"
	"slices"
	"strings"

	"github.com/charmbracelet/lipgloss"
)

type scLayer struct{ name, prefix string }

var scLayers = []scLayer{{"Plain", ""}, {"Shift", ""}, {"Ctrl", "ctrl+"}, {"Alt", "alt+"}}

var scBoard = [][2]string{{"1234567890-=", "!@#$%^&*()_+"}, {"qwertyuiop[]", "QWERTYUIOP{}"}, {"asdfghjkl;'", "ASDFGHJKL:\""}, {"zxcvbnm,./", "ZXCVBNM<>?"}}

func keyLayer(k string) int {
	switch {
	case strings.HasPrefix(k, "ctrl+"):
		return 2
	case strings.HasPrefix(k, "alt+"):
		return 3
	case len(k) == 1 && slices.ContainsFunc(scBoard, func(r [2]string) bool { return strings.Contains(r[1], k) }):
		return 1
	}
	return 0
}

// scPen builds a line of styled cells on one background.
type scPen struct {
	sb strings.Builder
	bg lipgloss.Color
	w  int
}

func (p *scPen) put(fg lipgloss.Color, text string) *scPen { return p.cell(fg, p.bg, false, text) }

func (p *scPen) bold(fg lipgloss.Color, text string) *scPen { return p.cell(fg, p.bg, true, text) }

func (p *scPen) cell(fg, bg lipgloss.Color, bold bool, text string) *scPen {
	p.sb.WriteString(lipgloss.NewStyle().Inline(true).Foreground(fg).Background(bg).Bold(bold).Render(text))
	p.w += lipgloss.Width(text)
	return p
}

// struck crosses text out, so color isn't the only sign.
func (p *scPen) struck(fg lipgloss.Color, text string) *scPen {
	p.sb.WriteString(lipgloss.NewStyle().Inline(true).Foreground(fg).Background(p.bg).Strikethrough(true).StrikethroughSpaces(false).Render(text))
	p.w += lipgloss.Width(text)
	return p
}

func (p *scPen) to(col int) *scPen {
	if col > p.w {
		p.put(p.bg, strings.Repeat(" ", col-p.w))
	}
	return p
}

func (p *scPen) String() string { return p.sb.String() }

const scPanelWidth = 53

func (m shortcutEditor) card() (w, h int) {
	return clamp(m.width-4, 40, 122), clamp(m.height-2, 14, 40)
}

func (m shortcutEditor) wide() bool {
	w, h := m.card()
	return w >= 104 && h >= 24
}

func (m shortcutEditor) listHeight() int {
	_, h := m.card()
	if m.wide() {
		return h - 10
	}
	return h - 12
}

// box draws the screen for a window of m.width by m.height, which centers it.
func (m shortcutEditor) box() string {
	c := m.chrome
	w, h := m.card()
	*m.hits = (*m.hits)[:0]
	left, top := max(0, (m.width-w)/2), max(0, (m.height-h)/2)
	inner := w - 2

	body := m.header(inner, left+1, top+1)
	listW := inner
	if m.wide() {
		listW = inner - scPanelWidth
	}
	list := m.list(listW, m.listHeight(), left+1, top+1+len(body))
	if m.wide() {
		panel := m.panel(scPanelWidth, len(list), left+1+listW, top+1+len(body))
		for i := range list {
			list[i] += panel[i]
		}
	}
	body = append(body, list...)
	if !m.wide() {
		body = append(body, m.brief(inner)...)
	}
	body = append(body, m.footer(inner)...)

	edge := lipgloss.NewStyle().Foreground(c.border).Background(c.baseBg)
	n, without := m.changes()
	title := " Shortcuts "
	right := fmt.Sprintf(" %d shortcuts ", len(m.all))
	if n > 0 {
		right = fmt.Sprintf(" %d changed ", n)
		if u := m.unsaved(); u > 0 {
			right = fmt.Sprintf(" %d changed, %d not saved ", n, u)
		}
	}
	if u := m.unsaved(); n == 0 && u > 0 {
		right = fmt.Sprintf(" %d not saved ", u)
	}
	if without > 0 {
		right = fmt.Sprintf("%s, %d without a key ", strings.TrimRight(right, " "), without)
	}
	fill := max(0, inner-2-lipgloss.Width(title)-lipgloss.Width(right))
	out := []string{edge.Render("╭─") + lipgloss.NewStyle().Foreground(c.accent).Background(c.baseBg).Bold(true).Render(title) +
		edge.Render(strings.Repeat("─", fill)) + lipgloss.NewStyle().Foreground(c.muted).Background(c.baseBg).Render(right) + edge.Render("─╮")}
	for _, line := range strings.Split(clampView(strings.Join(body, "\n"), inner, h-2, c.baseBg), "\n") {
		out = append(out, edge.Render("│")+line+edge.Render("│"))
	}
	out = append(out, edge.Render("╰"+strings.Repeat("─", inner)+"╯"))

	view := strings.Join(out, "\n")
	if box := m.dialog(min(60, w-6)); box != "" {
		// Beside the keyboard when there is room, so it can light up.
		area := w
		if m.wide() {
			area = listW
		}
		bw, bh := lipgloss.Width(box), lipgloss.Height(box)
		view = overlayAt(view, box, max(1, (area-bw)/2), max(1, (h-bh)/2), w, h, c.baseBg, true)
	}
	return view
}

// guide says what to do now.
func (m shortcutEditor) guide() string {
	s := m.current()
	switch {
	case m.mode == scSearch:
		return "Type what you want to do, such as reply or attach. Then press Enter."
	case m.mode == scFind:
		return "Press any key on your keyboard to see what it does in TideMail."
	case m.first != "" && m.mode == scCapture:
		return "Now press the second key."
	case m.first != "":
		return "Now press the second key, or Esc to stop."
	case m.two && m.mode == scCapture:
		return "Press the first of the two keys."
	case m.mode == scCapture && m.wide():
		if m.reportsHeld {
			return "Press the key you want. Hold Shift, Ctrl or Alt to see which of those are free."
		}
		return "Press the key you want. Click Shift, Ctrl or Alt to see which of those are free."
	case m.mode == scCapture:
		return "Press the key you want."
	case m.mode == scHelp:
		return "Everything else you can do here."
	case m.mode != scBrowse:
		return "Answer the question in the box."
	case s == nil:
		return "Press Esc to see every shortcut again."
	case s.fixed != "":
		return "This one can't be changed. Use ↑ and ↓ to pick another, or press any shortcut."
	}
	return "Press any shortcut to find it, or use ↑ and ↓. Then press Enter to change it."
}

func (m shortcutEditor) header(width, x, y int) []string {
	c := m.chrome
	tabs := &scPen{bg: c.baseBg}
	tabs.put(c.text, "  ")
	n, _ := m.changes()
	for i, t := range scTabs {
		name := " " + t.name + " "
		if t.name == "My changes" && n > 0 {
			name = fmt.Sprintf(" My changes %d ", n)
		}
		*m.hits = append(*m.hits, scHit{x + tabs.w, x + tabs.w + lipgloss.Width(name), y + 2, "tab", "", i})
		if i == m.tab {
			tabs.cell(c.accentFg, c.accent, true, name)
		} else {
			tabs.put(c.muted, name)
		}
	}
	find := &scPen{bg: c.baseBg}
	find.put(c.muted, "   ")
	switch {
	case m.mode == scSearch:
		find.put(c.accent, "/ ").put(c.text, m.query).cell(c.baseBg, c.cursor, false, " ")
	case m.mode == scFind:
		find.bold(c.accent, "Waiting for a key…").put(c.muted, "   esc cancels")
	case m.query != "":
		find.put(c.accent, "/ ").put(c.text, m.query).put(c.muted, "   esc clears")
	default:
		find.put(c.muted, "Press / to search")
	}
	guide := (&scPen{bg: c.baseBg}).put(c.text, "   "+truncate(m.guide(), width-5))
	return []string{guide.String(), "", tabs.String(), find.String(), ""}
}

// changedColor marks what you changed. Red means can't use here, and green free.
func (m shortcutEditor) changedColor() lipgloss.Color {
	return accentReadableOn("#ff9e3b", m.chrome.fieldBg, 4.5)
}

func (m shortcutEditor) caps(p *scPen, s shortcut, selected bool) {
	c := m.chrome
	if len(s.keys) == 0 {
		if len(s.def) == 0 {
			p.put(c.muted, "not set")
		} else {
			p.put(c.errorFg, "no key")
		}
	}
	for i, k := range s.keys {
		if i > 0 {
			p.put(p.bg, " ")
		}
		fg, bg, bold := c.text, c.fieldBg, false
		switch {
		case s.fixed != "":
			fg = c.muted
		case selected && i == m.slot && len(s.keys) > 1:
			fg, bg = c.accentFg, c.accent
		case !slices.Contains(s.def, k):
			fg, bold = m.changedColor(), true
		}
		p.cell(fg, bg, bold, " "+prettyKey(k)+" ")
	}
}

func (m *shortcutEditor) list(width, height, x, y int) []string {
	c := m.chrome
	type line struct {
		row   int
		group string
	}
	var lines []line
	at, group := 0, ""
	for i, r := range m.rows {
		if g := m.all[r].group; g != group {
			if group != "" {
				lines = append(lines, line{-1, ""})
			}
			lines, group = append(lines, line{-1, g}), g
		}
		if i == m.cursor {
			at = len(lines)
		}
		lines = append(lines, line{i, ""})
	}
	top := clamp(at-height/2, 0, max(0, len(lines)-height))
	keyCol := clamp(width*48/100, 24, 34)
	out := make([]string, height)
	for i := range out {
		p := &scPen{bg: c.baseBg}
		if n := top + i; n < len(lines) {
			l := lines[n]
			switch {
			case l.row < 0:
				p.put(c.muted, "   ").bold(c.accent, l.group)
			default:
				s := m.all[m.rows[l.row]]
				selected := l.row == m.cursor
				mark, fg := "   ", c.text
				if selected {
					p.bg = c.surfaceBg
					mark = " ▸ "
				}
				if s.fixed != "" {
					fg = c.muted
				}
				p.put(c.accent, mark)
				name := truncate(s.name, keyCol-4)
				if selected {
					p.bold(fg, name)
				} else {
					p.put(fg, name)
				}
				p.to(keyCol)
				m.caps(p, s, selected)
				if s.changed() {
					p.put(m.changedColor(), " ●")
				}
				*m.hits = append(*m.hits, scHit{x, x + width - 1, y + i, "row", "", l.row})
			}
		} else if len(m.rows) == 0 && i == 1 {
			text := "   No shortcut has that name. Press esc to see them all."
			if scTabs[m.tab].name == "My changes" && m.query == "" {
				text = "   You haven't changed any shortcuts."
			}
			p.put(c.muted, truncate(text, width))
		}
		if p.w >= width {
			out[i] = clampView(p.String(), width, 1, c.baseBg)
			continue
		}
		// A quiet scroll bar.
		p.to(width - 2)
		p.bg = c.baseBg
		bar := " "
		if len(lines) > height {
			size := max(1, height*height/len(lines))
			if pos := top * (height - size) / (len(lines) - height); i >= pos && i < pos+size {
				bar = "▐"
			}
		}
		out[i] = p.put(c.border, bar).put(c.baseBg, " ").String()
	}
	return out
}

// facts are the lines about the highlighted shortcut.
func (m shortcutEditor) facts(width int) []string {
	c := m.chrome
	s := m.current()
	if s == nil {
		return nil
	}
	pen := func() *scPen { return (&scPen{bg: c.baseBg}).put(c.baseBg, "  ") }
	out := []string{pen().bold(c.text, s.name).String()}
	for _, l := range strings.Split(lipgloss.NewStyle().Width(width-4).Render(s.help), "\n") {
		out = append(out, pen().put(c.muted, strings.TrimRight(l, " ")).String())
	}
	out = append(out, "")
	p := pen()
	m.caps(p, *s, true)
	if s.changed() {
		p.put(c.muted, "   was "+keyList(s.def, " or "))
	} else if s.fixed != "" {
		p.put(c.muted, "   "+s.fixed)
	}
	out = append(out, p.String(), pen().put(c.muted, truncate("Works in "+screenNames(s.screens), width-4)).String())
	return out
}

func (m shortcutEditor) brief(width int) []string {
	facts := m.facts(width)
	if len(facts) > 1 {
		return []string{"", facts[1]}
	}
	return []string{"", ""}
}

func (m shortcutEditor) panel(width, height, x, y int) []string {
	c := m.chrome
	board := m.board(x, y+height-9)
	lines := append(m.facts(width), m.actions()...)
	if m.mode == scBrowse && m.pressed != "" && len(m.users(m.pressed)) > 1 {
		lines = m.several()
	}
	for len(lines) < height-9 {
		lines = append(lines, "")
	}
	lines = append(lines[:height-9], board...)
	for i, l := range lines {
		lines[i] = clampView(l, width, 1, c.baseBg)
	}
	return lines
}

// several lists the shortcuts a pressed key has in different places, so that it
// is plain which one Enter would change.
func (m shortcutEditor) several() []string {
	c := m.chrome
	s := m.current()
	pen := func() *scPen { return (&scPen{bg: c.baseBg}).put(c.baseBg, "  ") }
	users := m.users(m.pressed)
	out := []string{pen().cell(c.text, c.fieldBg, true, " "+prettyKey(m.pressed)+" ").put(c.text, fmt.Sprintf(" does %d things", len(users))).String(), ""}
	for _, i := range users {
		o := m.all[i]
		if o.id == s.id {
			out = append(out, pen().put(c.accent, "▸ ").bold(c.text, o.name).to(30).put(c.text, o.group).String())
		} else {
			out = append(out, pen().put(c.muted, "  "+o.name).to(30).put(c.muted, o.group).String())
		}
	}
	out = append(out, "", pen().bold(c.accent, prettyKey(m.pressed)+" again").to(16).put(c.text, "next one").String())
	if s.fixed != "" {
		return append(out, pen().put(c.muted, s.name+" can't be changed").String())
	}
	return append(out, pen().bold(c.accent, "Enter").to(16).put(c.text, "change "+s.name).String())
}

// actions lists what is worth doing with the highlighted shortcut now. The
// rest is behind ?.
func (m shortcutEditor) actions() []string {
	c := m.chrome
	s := m.current()
	if s == nil || s.fixed != "" || m.mode != scBrowse {
		return nil
	}
	out := []string{""}
	add := func(k, text string) {
		out = append(out, (&scPen{bg: c.baseBg}).put(c.baseBg, "  ").bold(c.accent, k).to(14).put(c.text, text).String())
	}
	switch len(s.keys) {
	case 0:
		add("Enter", "give it a key")
	case 1:
		add("Enter", "change key")
	default:
		add("Enter", "change "+prettyKey(s.keys[m.slot]))
		add("← →", "pick the other key")
		add("Delete", "remove "+prettyKey(s.keys[m.slot]))
	}
	if s.changed() {
		if len(s.def) == 0 {
			add("Backspace", "take the key away")
		} else {
			add("Backspace", "go back to "+keyList(s.def, " or "))
		}
	}
	return out
}

// board draws the keyboard: what is taken where the highlighted shortcut works.
func (m shortcutEditor) board(x, y int) []string {
	c := m.chrome
	s := m.current()
	head := (&scPen{bg: c.baseBg}).put(c.muted, "  Keyboard")
	switch {
	case m.reportsHeld:
		head.put(c.muted, "   Hold Shift, Ctrl or Alt to see theirs")
	case m.mode == scBrowse:
		head.put(c.muted, "   Space flips to Shift, Ctrl and Alt")
	}
	out := []string{head.String()}
	refused := accentReadableOn(mixColors(c.baseBg, c.errorFg, 0.6), c.baseBg, 3)
	anyRefused := false
	changed := func(k string) bool {
		return slices.ContainsFunc(m.takers(*s, k), func(i int) bool {
			return !slices.ContainsFunc(m.all[i].def, func(have string) bool { return sameStart(have, k) })
		})
	}
	draw := func(p *scPen, k, label string, row int) {
		if k != "" {
			*m.hits = append(*m.hits, scHit{x + p.w, x + p.w + 3, y + row, "key", k, 0})
		}
		// The highlighted shortcut lights up both of its keys; while the second
		// is awaited the board shows what each would be behind the first.
		own := s != nil && k != "" && slices.ContainsFunc(s.keys, func(have string) bool {
			return have == k || isSequence(have) && slices.Contains(strings.Fields(have), k)
		})
		if m.first != "" && k != "" {
			k = m.first + " " + k
			own = s != nil && slices.Contains(s.keys, k)
		}
		fg, bg, bold := c.successFg, c.baseBg, false // free
		switch {
		case own:
			fg, bg, bold = c.accentFg, c.accent, true // a pair with its Shift, Ctrl or Alt
		case k == "" || m.refuses(s, k):
			anyRefused = true
			p.struck(refused, label).put(c.baseBg, " ")
			return
		case k == m.pressed && k != "" && (s == nil || len(m.takers(*s, k)) == 0):
			fg, bg, bold = contrastFg(c.successFg), c.successFg, true // you pressed it, and it's free
		case s == nil:
			fg = c.muted
		case s != nil && (len(m.takers(*s, k)) > 0 || textBoxUse(*s, k) != ""):
			fg, bg = c.text, c.fieldBg
			if changed(k) {
				fg, bold = m.changedColor(), true
			}
		}
		p.cell(fg, bg, bold, label).put(c.baseBg, " ")
	}
	p := (&scPen{bg: c.baseBg}).put(c.baseBg, "  ")
	for i := 1; i <= 12; i++ {
		draw(p, fmt.Sprintf("f%d", i), fmt.Sprintf("%-3s", fmt.Sprintf("F%d", i)), 1)
	}
	out = append(out, p.String())
	for r, keys := range scBoard {
		p := (&scPen{bg: c.baseBg}).put(c.baseBg, strings.Repeat(" ", 2+[]int{0, 1, 2, 3}[r]))
		row := keys[0]
		if m.layer == 1 {
			row = keys[1]
		}
		for _, ch := range row {
			k := scLayers[m.layer].prefix + string(ch)
			// Terminals can't send Ctrl with a digit or most punctuation, and
			// Ctrl+I and Ctrl+M arrive as Tab and Enter.
			if m.layer == 2 && (ch < 'a' || ch > 'z' || ch == 'i' || ch == 'm') {
				k = ""
			}
			draw(p, k, " "+string(ch)+" ", 2+r)
		}
		out = append(out, p.String())
	}
	mods := (&scPen{bg: c.baseBg}).put(c.baseBg, "      ")
	for i, l := range scLayers[1:] {
		name := " " + l.name + " "
		*m.hits = append(*m.hits, scHit{x + mods.w, x + mods.w + len(name), y + 6, "layer", "", i + 1})
		if i+1 == m.layer {
			mods.cell(c.accentFg, c.accent, true, name)
		} else {
			mods.put(c.muted, name)
		}
		mods.put(c.baseBg, "  ")
	}
	out = append(out, mods.String())
	legend := (&scPen{bg: c.baseBg}).put(c.baseBg, "  ")
	// Each word looks like the keys it describes.
	if s != nil && len(s.keys) > 0 {
		legend.cell(c.accentFg, c.accent, true, " "+prettyKey(s.keys[clamp(m.slot, 0, len(s.keys)-1)])+" ").put(c.muted, " current   ")
	}
	legend.cell(c.text, c.fieldBg, false, " in use ").put(c.muted, "  ").put(c.successFg, "free")
	if anyRefused {
		legend.put(c.muted, "  ").struck(refused, "can't use")
	}
	return append(out, "", legend.String())
}

func (m shortcutEditor) footer(width int) []string {
	c := m.chrome
	line := func(pairs ...string) string {
		p := (&scPen{bg: c.baseBg}).put(c.baseBg, "  ")
		for i := 0; i < len(pairs); i += 2 {
			if p.w+len(pairs[i])+len(pairs[i+1])+4 > width {
				break
			}
			p.put(c.text, pairs[i]).put(c.muted, " "+pairs[i+1]+"   ")
		}
		return p.String()
	}
	toast := (&scPen{bg: c.baseBg}).put(c.successFg, "   "+truncate(m.toast, width-6))
	if m.mode != scBrowse && m.mode != scSearch {
		return []string{"", "", ""} // the dialog has its own
	}
	hints := []string{"enter", "change", "/", "search", "?", "more", "esc", "finish"}
	if m.unsaved() > 0 {
		hints = slices.Insert(hints, 2, "ctrl+s", "save")
	}
	return []string{"", toast.String(),
		line(hints...)}
}

func (m shortcutEditor) dialog(width int) string {
	c := m.chrome
	s := m.current()
	var title string
	var lines []string
	inner := width - 6
	pen := func() *scPen { return &scPen{bg: c.surfaceBg} }
	say := func(fg lipgloss.Color, text string) {
		for _, l := range strings.Split(lipgloss.NewStyle().Width(inner).Render(text), "\n") {
			lines = append(lines, pen().put(fg, strings.TrimRight(l, " ")).String())
		}
	}
	switch m.mode {
	case scCapture:
		title = s.name
		dots := strings.Repeat(".", m.beats%4)
		ask := "Press the new key"
		if m.two {
			ask = "Press the first key"
		}
		if m.first != "" {
			ask = "Now the second key"
		}
		p := pen().bold(c.accent, ask+dots).to(24)
		if m.first != "" {
			p.put(c.muted, "after ").cell(c.text, c.fieldBg, false, " "+prettyKey(m.first)+" ")
		} else if len(s.keys) > 0 && !m.adding {
			p.put(c.muted, "current ").cell(c.text, c.fieldBg, false, " "+prettyKey(s.keys[m.slot])+" ")
		} else if m.adding && len(s.keys) > 0 {
			p.put(c.muted, "as well as ").cell(c.text, c.fieldBg, false, " "+prettyKey(s.keys[0])+" ")
		}
		lines = append(lines, p.String(), "")
		fixed := len(lines) + 3
		switch {
		case m.problem != "":
			say(c.errorFg, m.problem)
		case m.first != "":
			say(c.muted, prettyKey(m.first)+" is the first key. Press the one that comes after it.")
		case m.two:
			say(c.muted, "You will press two keys, one after the other. The first can begin several shortcuts.")
		case m.beats >= 6:
			say(c.text, "Pressed something and nothing happened? Your terminal or window manager is keeping that key. Try another.")
		default:
			say(c.muted, "Press it now, the way you want to use it. For example, hold Ctrl and press E.")
		}
		for len(lines) < fixed {
			lines = append(lines, "")
		}
		if keys := m.suggest(*s); len(keys) > 0 && (!m.two || m.first != "") {
			p := pen().put(c.muted, "Ideas: ")
			for _, k := range keys {
				if _, second, ok := splitKeys(k); ok {
					k = second
				}
				p.cell(c.text, c.fieldBg, false, " "+prettyKey(k)+" ").put(c.muted, " ")
			}
			lines = append(lines, "", p.String())
		}
		lines = append(lines, "", pen().put(c.text, "esc").put(c.muted, " cancel").String())
	case scClash:
		p := m.pending
		first := m.all[p.others[0]]
		title = prettyKey(p.key) + " is taken"
		if start, _, ok := splitKeys(p.key); ok && slices.Contains(first.keys, start) {
			title = prettyKey(start) + " is taken"
			say(c.text, prettyKey(start)+" already means \""+first.name+"\", so it can't also begin a two-key shortcut. What should happen?")
		} else {
			say(c.text, prettyKey(p.key)+" already means \""+first.name+"\" in "+screenNames(clashOn(*s, first, p.key))+". What should happen?")
		}
		if n := len(p.others) - 1; n == 1 {
			say(c.muted, "And "+m.all[p.others[1]].name+".")
		} else if n > 1 {
			say(c.muted, fmt.Sprintf("And %d more.", n))
		}
		lines = append(lines, "")
		for i, ch := range m.choices() {
			mark, fg := "  ", c.text
			if i == p.cursor {
				mark, fg = "▸ ", c.accent
			}
			lines = append(lines, pen().put(c.accent, mark).bold(fg, ch.label).to(13).put(c.muted, truncate(ch.result, inner-13)).String())
		}
		lines = append(lines, "", pen().put(c.text, "enter").put(c.muted, " choose   ").put(c.text, "esc").put(c.muted, " leave it as it was").String())
	case scHelp:
		title = "More"
		for _, row := range scMore {
			lines = append(lines, pen().bold(c.accent, row.key).to(4).put(c.text, row.label).String())
		}
		lines = append(lines, "", pen().put(c.muted, "Tab changes group. Space flips the keyboard.").String(),
			"", pen().put(c.text, "esc").put(c.muted, " close").String())
	case scRestore:
		title = "Restore"
		n, _ := m.changes()
		count := func(n int, some string) string {
			if n == 0 {
				return "nothing to change"
			}
			return fmt.Sprintf(some, n)
		}
		for i, row := range [][2]string{
			{"Last save", count(m.unsaved(), "undoes %d since then")},
			{"Defaults", count(n, "resets all %d you've changed")},
		} {
			mark, fg := "  ", c.text
			if i == m.choice {
				mark, fg = "▸ ", c.accent
			}
			lines = append(lines, pen().put(c.accent, mark).bold(fg, row[0]).to(15).put(c.muted, row[1]).String())
		}
		lines = append(lines, "", pen().put(c.muted, "You can undo this. Nothing is saved until you save.").String(),
			"", pen().put(c.text, "enter").put(c.muted, " restore   ").put(c.text, "esc").put(c.muted, " cancel").String())
	case scReview:
		title = "Save your changes?"
		shown := 0
		for i, a := range m.all {
			if slices.Equal(a.keys, m.saved[i]) {
				continue
			}
			if shown++; shown > 8 {
				continue
			}
			fg := m.changedColor()
			if len(a.keys) == 0 && len(a.def) > 0 {
				fg = c.errorFg
			}
			p := pen().put(c.text, truncate(a.name, 23)).to(24).put(c.muted, keyList(m.saved[i], "/")+" → ").bold(fg, keyList(a.keys, "/"))
			lines = append(lines, clampView(p.String(), inner, 1, c.surfaceBg))
		}
		if shown > 8 {
			say(c.muted, fmt.Sprintf("and %d more", shown-8))
		}
		p := pen().put(c.text, "enter")
		if m.leaving {
			p.put(c.muted, " save and finish   ").put(c.text, "d").put(c.muted, " don't save   ").put(c.text, "esc").put(c.muted, " go back")
		} else {
			p.put(c.muted, " save   ").put(c.text, "esc").put(c.muted, " go back")
		}
		lines = append(lines, "", p.String())
	default:
		return ""
	}
	edge := lipgloss.NewStyle().Foreground(c.accent).Background(c.surfaceBg)
	title = truncate(title, width-6)
	out := []string{edge.Render("╭─ ") + edge.Bold(true).Render(title) + edge.Render(" "+strings.Repeat("─", max(0, width-5-lipgloss.Width(title)))+"╮")}
	for _, l := range slices.Concat([]string{""}, lines, []string{""}) {
		out = append(out, edge.Render("│  ")+clampView(l, inner, 1, c.surfaceBg)+edge.Render("  │"))
	}
	return strings.Join(append(out, edge.Render("╰"+strings.Repeat("─", width-2)+"╯")), "\n")
}

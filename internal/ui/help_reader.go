package ui

import (
	"fmt"
	"regexp"
	"slices"
	"sort"
	"strconv"
	"strings"

	"github.com/charmbracelet/bubbles/viewport"
	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"
	"github.com/charmbracelet/x/ansi"
)

type guideReader struct {
	sections []helpSection
	query    string
	rows     []guideRow
	links    []guideLink
	matches  []int // first screen row of each matching passage
	anchors  map[string]int
	link     int
	match    int
	history  []guideLocation
}

type guideLocation struct {
	query    string
	category int
	position guidePosition
}

// A row number points to different text after a resize. Bookmark the first
// visible byte instead, including for guides on the Backspace stack.
type guidePosition struct {
	offset, match, link int
	bottom              bool
}

func (g *guideReader) position(vp viewport.Model) guidePosition {
	return guidePosition{g.rows[vp.YOffset].offset, g.match, g.link, !vp.AtTop() && vp.AtBottom()}
}

func (g *guideReader) restore(vp *viewport.Model, pos guidePosition) {
	g.match = min(pos.match, max(0, len(g.matches)-1))
	g.link = pos.link
	if pos.bottom {
		vp.GotoBottom()
	} else {
		i := sort.Search(len(g.rows), func(i int) bool { return g.rows[i].offset > pos.offset })
		vp.SetYOffset(max(0, i-1))
	}
	if g.link >= 0 {
		g.revealLink(vp)
	}
}

func (g *guideReader) revealLink(vp *viewport.Model) {
	if row := g.links[g.link].row; row < vp.YOffset || row >= vp.YOffset+vp.Height {
		vp.SetYOffset(row - vp.Height/3)
	}
}

type guideLink struct {
	row           int
	label, target string
}

type guideRow struct {
	text          string
	offset        int
	heading, code bool
	spans         []guideSpan
}

type guideSpan struct {
	start, end int
	link       int // -1 for emphasis
	match      bool
}

// The shared help viewport owns scrolling. Keep formatting separate so we
// style only visible rows, including the current link and mouse hit targets.
func (g *guideReader) layout(vp *viewport.Model, cat int) {
	g.link, g.match = -1, 0
	g.links, g.matches, g.rows = nil, nil, nil
	g.anchors = make(map[string]int)
	width := max(1, vp.Width-4)
	if len(g.sections) == 0 {
		for line := range strings.SplitSeq(ansi.Wrap("No guides match. Try a shorter phrase or press Esc to clear the search.", width, ""), "\n") {
			g.rows = append(g.rows, guideRow{text: line})
		}
	} else {
		var search *regexp.Regexp
		if g.query != "" {
			search = regexp.MustCompile("(?i)" + regexp.QuoteMeta(g.query))
		}
		offset := 0
		for _, block := range g.sections[cat].guide.blocks {
			g.wrap(block, width, offset, search)
			offset += len(block.text) + 2 // leave room for a paragraph break
		}
	}
	var content strings.Builder
	for i, row := range g.rows {
		if i > 0 {
			content.WriteByte('\n')
		}
		content.WriteString(row.text)
	}
	vp.SetContent(content.String())
	if len(g.matches) > 0 {
		vp.SetYOffset(g.matches[0] - min(2, vp.Height/3))
	}
}

func (g *guideReader) wrap(block guideBlock, width, offset int, search *regexp.Regexp) {
	if block.gap && len(g.rows) > 0 {
		g.rows = append(g.rows, guideRow{offset: offset - 1})
	}
	if block.anchor != "" {
		g.anchors[block.anchor] = len(g.rows)
	}
	var hits [][]int
	if search != nil && strings.Contains(block.folded, g.query) {
		hits = search.FindAllStringIndex(block.text, -1)
	}
	wrapped := block.text
	if !block.code {
		wrapped = ansi.Wordwrap(wrapped, width, "")
	}
	// Long URLs and runs of hyphens (notably CLI flags) may exceed the
	// limit even after word wrapping. Keep all their cells in the pane.
	wrapped = ansi.Hardwrap(wrapped, width, true)
	pos := 0
	for line := range strings.SplitSeq(wrapped, "\n") {
		// Wrapping can drop whitespace between two lines or split a word.
		pos += strings.Index(block.text[pos:], line)
		end := pos + len(line)
		row := guideRow{text: line, offset: offset + pos, heading: block.anchor != "", code: block.code}
		for _, mark := range block.marks {
			if mark.start >= end || mark.end <= pos {
				continue
			}
			idx := -1
			if mark.target != "" {
				if mark.start >= pos {
					g.links = append(g.links, guideLink{len(g.rows), block.text[mark.start:mark.end], mark.target})
				}
				idx = len(g.links) - 1
			}
			row.spans = append(row.spans, guideSpan{max(0, mark.start-pos), min(len(line), mark.end-pos), idx, false})
		}
		for _, hit := range hits {
			if hit[0] >= end || hit[1] <= pos {
				continue
			}
			if hit[0] >= pos && (len(g.matches) == 0 || g.matches[len(g.matches)-1] != len(g.rows)) {
				g.matches = append(g.matches, len(g.rows))
			}
			row.spans = append(row.spans, guideSpan{max(0, hit[0]-pos), min(len(line), hit[1]-pos), -1, true})
		}
		g.rows = append(g.rows, row)
		pos = end
	}
}

func (g *guideReader) view(vp viewport.Model, c managerChrome) string {
	base := lipgloss.NewStyle().Background(c.baseBg).Foreground(c.text)
	accent := base.Foreground(c.accent).Bold(true)
	rows := make([]string, vp.Height)
	for i := range rows {
		var buf strings.Builder
		if n := i + vp.YOffset; n < len(g.rows) {
			row := g.rows[n]
			style := base
			if row.heading {
				style = accent
			} else if row.code {
				style = base.Background(c.fieldBg)
			}
			buf.WriteString(base.Render("  "))
			for pos := 0; pos < len(row.text); {
				next, ink, link := len(row.text), style, -1
				for _, span := range row.spans {
					switch {
					case span.start > pos:
						next = min(next, span.start)
					case span.end > pos:
						next = min(next, span.end)
						switch {
						case span.match:
							ink = accent.Reverse(true)
						case span.link >= 0:
							link = span.link
							ink = base.Foreground(c.accent).Underline(true).Reverse(link == g.link)
						default:
							ink = style.Bold(true)
						}
					}
				}
				part := ink.Render(row.text[pos:next])
				if link >= 0 {
					part = markHit("guidelink:"+strconv.Itoa(link), part)
				}
				buf.WriteString(part)
				pos = next
			}
		}
		rows[i] = padStyled(buf.String(), vp.Width, c.baseBg)
	}
	return strings.Join(rows, "\n")
}

func (m *Model) followGuideLink(i int) tea.Cmd {
	g := m.helpGuides
	link := g.links[i]
	if strings.HasPrefix(link.target, "https://") || strings.HasPrefix(link.target, "http://") {
		return m.openBrowserCmd(link.target)
	}
	file, anchor, _ := strings.Cut(link.target, "#")
	slug := strings.TrimSuffix(file, ".md")
	if slug == "" {
		slug = g.sections[m.helpCat].guide.slug
	}
	for cat, s := range guideLibrary() {
		if s.guide.slug == slug {
			g.history = append(g.history, guideLocation{m.helpSearchInput.Value(), m.helpCat, g.position(m.helpVP)})
			m.helpSearchInput.SetValue("")
			m.helpCat, m.helpRight = cat, true
			m.resetHelpVP()
			m.helpVP.SetYOffset(g.anchors[anchor])
			break
		}
	}
	return nil
}

func (m *Model) guideKey(msg tea.KeyMsg) (tea.Cmd, bool) {
	g := m.helpGuides
	vp := &m.helpVP
	switch key := msg.String(); {
	case key == "backspace" && len(g.history) > 0:
		last := len(g.history) - 1
		loc := g.history[last]
		g.history = g.history[:last]
		m.helpSearchInput.SetValue(loc.query)
		m.helpCat, m.helpRight = loc.category, true
		m.resetHelpVP()
		g.restore(vp, loc.position)
	case key == "o" && len(g.sections) > 0:
		return m.openBrowserCmd(g.sections[m.helpCat].guide.onlineURL()), true
	case (key == "n" || key == "N") && len(g.matches) > 0:
		step := 1
		if key == "N" {
			step = -1
		}
		g.link = -1
		g.match = (g.match + step + len(g.matches)) % len(g.matches)
		vp.SetYOffset(g.matches[g.match] - min(2, vp.Height/3))
	case m.helpRight && (key == "tab" || key == "shift+tab") && len(g.links) > 0:
		step := 1
		if key == "shift+tab" {
			step = -1
		}
		if g.link < 0 {
			g.link = slices.IndexFunc(g.links, func(l guideLink) bool { return l.row >= vp.YOffset })
			if g.link < 0 {
				g.link = 0
			}
			if step < 0 {
				g.link = (g.link + len(g.links) - 1) % len(g.links)
			}
		} else {
			g.link = (g.link + step + len(g.links)) % len(g.links)
		}
		g.revealLink(vp)
	case m.helpRight && key == "enter" && g.link >= 0:
		return m.followGuideLink(g.link), true
	case key == "home" || key == "end":
		g.link = -1
		if key == "home" {
			vp.GotoTop()
		} else {
			vp.GotoBottom()
		}
	default:
		g.link = -1
		return nil, false
	}
	return nil, true
}

func (m Model) guideStatus(width int, c managerChrome) string {
	g := m.helpGuides
	var status string
	switch {
	case g.link >= 0:
		l := g.links[g.link]
		status = fmt.Sprintf("Link %d/%d · %s → %s", g.link+1, len(g.links), l.label, l.target)
	case len(g.sections) == 0:
		status = "No results"
	default:
		status = fmt.Sprintf("Guide %d/%d", m.helpCat+1, len(g.sections))
		if len(g.matches) > 0 {
			status += fmt.Sprintf(" · Match %d/%d for %q", g.match+1, len(g.matches), g.query)
		}
		status += fmt.Sprintf(" · %.0f%% · %s", 100*m.helpVP.ScrollPercent(), g.sections[m.helpCat].name)
	}
	return renderSoftGroupTitle(status, width, c)
}

func (m Model) guideHints(width int, c managerChrome) string {
	g := m.helpGuides
	var hints []string
	if g.link >= 0 {
		hints = append(hints, "enter", "open", "tab", "next link")
	} else if g.query != "" {
		hints = append(hints, "esc", "clear", "/", "edit")
		if len(g.matches) > 1 {
			hints = append(hints, "n", "next")
		}
	} else if m.helpRight {
		hints = append(hints, "g", "shortcuts", "/", "search")
	} else {
		hints = append(hints, "/", "search")
	}
	if len(g.history) > 0 {
		hints = append(hints, "bksp", "back")
	}
	if m.helpRight {
		hints = append(hints, "←", "list", "↑↓", "scroll")
		if len(g.links) > 0 && g.link < 0 {
			hints = append(hints, "tab", "links")
		}
	} else {
		hints = append(hints, "↑↓", "choose", "→", "read", "←", "shortcuts")
	}
	if len(g.sections) != 0 {
		hints = append(hints, "o", "online")
	}
	// Keep a complete close hint even in a small terminal; don't cut a
	// key combination or a clickable hint in half at the right border.
	used := 2 + len("q close")
	for i := 0; i < len(hints); i += 2 {
		used += lipgloss.Width(hints[i]) + len(hints[i+1]) + 4
		if used > width {
			hints = hints[:i]
			break
		}
	}
	return renderSoftHints(width, c, append(hints, "q", "close")...)
}

package ui

import (
	"slices"
	"strings"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"
)

// A shortcut can be two keys in a row, written with a space: "g i". They work in
// the main panes. The first key does nothing but show what can come next, so on
// those screens it can't be a shortcut by itself.

// sequenceScreens are where two keys in a row work.
const sequenceScreens = "mrf"

// splitKeys returns the two keys of a sequence.
func splitKeys(k string) (first, second string, ok bool) {
	if printableKey(k) {
		return "", "", false
	}
	return strings.Cut(k, " ")
}

func isSequence(k string) bool {
	_, _, ok := splitKeys(k)
	return ok
}

// sameStart reports keys that can't both work on one screen: the same key, or a
// key and a sequence it begins.
func sameStart(a, b string) bool {
	if a == b {
		return true
	}
	if first, _, ok := splitKeys(a); ok && first == b {
		return true
	}
	first, _, ok := splitKeys(b)
	return ok && first == a
}

// keysClash reports a key of a and a key of b that can't both work.
func keysClash(a shortcut, k string, b shortcut, have string) bool {
	if !sameStart(k, have) {
		return false
	}
	on := clashOn(a, b, k)
	if isSequence(k) || isSequence(have) {
		return strings.ContainsAny(on, sequenceScreens)
	}
	return on != ""
}

func beginsSequence(list []shortcut, screens, k string) bool {
	return slices.ContainsFunc(list, func(s shortcut) bool {
		return strings.ContainsAny(s.screens, screens) && slices.ContainsFunc(s.keys, func(have string) bool {
			first, _, ok := splitKeys(have)
			return ok && first == k
		})
	})
}

func (m Model) paneScreen() string {
	return map[pane]string{paneAccounts: "f", paneMessages: "m", paneContent: "r"}[m.focused]
}

// sequenceChoices are the second keys that can follow the pending first one.
func (m Model) sequenceChoices() (keys, names []string) {
	for _, s := range m.shortcutList() {
		if !strings.Contains(s.screens, m.paneScreen()) {
			continue
		}
		for _, k := range s.keys {
			if first, second, ok := splitKeys(k); ok && first == m.pendingKey {
				keys, names = append(keys, prettyKey(second)), append(names, s.name)
			}
		}
	}
	return keys, names
}

// renderPendingKey lists what can follow the first key, over the bottom of view.
func (m Model) renderPendingKey(view string) string {
	keys, names := m.sequenceChoices()
	if len(keys) == 0 || m.width < 24 || m.height < 8 {
		return view
	}
	c := newManagerChrome(m.width, m.styles.Theme, m.styles.PlainUI)
	keyW, nameW := 0, 0
	for i := range keys {
		keyW, nameW = max(keyW, lipgloss.Width(keys[i])), max(nameW, lipgloss.Width(names[i]))
	}
	cell := keyW + 2 + nameW + 3
	inner := min(m.width-6, 3*cell)
	cols := max(1, inner/cell)
	inner = max(min(inner, cols*cell), lipgloss.Width(prettyKey(m.pendingKey))+20)
	rows := (len(keys) + cols - 1) / cols
	edge := lipgloss.NewStyle().Foreground(c.accent).Background(c.baseBg)
	title := " " + prettyKey(m.pendingKey) + " … "
	out := []string{edge.Render("╭─") + edge.Bold(true).Render(title) + edge.Render(strings.Repeat("─", max(0, inner+1-lipgloss.Width(title)))+"╮")}
	line := func(p *scPen) {
		out = append(out, edge.Render("│")+padStyled(p.String(), inner+2, c.baseBg)+edge.Render("│"))
	}
	for r := range rows {
		p := (&scPen{bg: c.baseBg}).put(c.baseBg, "  ")
		for col := range cols {
			if i := col*rows + r; i < len(keys) {
				p.to(2+col*cell).bold(c.accent, keys[i]).to(2+col*cell+keyW+2).put(c.text, names[i])
			}
		}
		line(p)
	}
	line((&scPen{bg: c.baseBg}).put(c.muted, "  esc cancels"))
	out = append(out, edge.Render("╰"+strings.Repeat("─", inner+2)+"╯"))
	if len(out) > m.height-1 {
		return view
	}
	box := strings.Join(out, "\n")
	return overlayAt(view, box, max(0, (m.width-inner-4)/2), max(0, m.height-1-len(out)), m.width, m.height, m.styles.Theme.Bg, m.cfg.Display.Shadow)
}

// pressPaneKey turns a key press in the main panes into the shortcut it is. done
// means the press is used up: it was the first of two, or ended a pair that is
// no shortcut.
func (m *Model) pressPaneKey(msg tea.KeyMsg) (act string, done bool, cmd tea.Cmd) {
	k := msg.String()
	if first := m.pendingKey; first != "" {
		m.pendingKey = ""
		if k == "esc" || k == "backspace" {
			return "", true, nil
		}
		if act := m.paneShortcut(first + " " + k); act != "" {
			return act, false, nil
		}
		m.setStatus(prettyKey(first)+" "+prettyKey(k)+" isn't a shortcut", false)
		return "", true, m.clearStatusCmd()
	}
	if act := m.paneShortcut(k); act != "" {
		return act, false, nil
	}
	if beginsSequence(m.shortcutList(), m.paneScreen(), k) {
		m.pendingKey = k
		return "", true, nil
	}
	return "", false, nil
}

// vimStyle is the set the shortcut editor turns on in one go. Suggested in #335.
var vimStyle = []struct {
	id   string
	keys []string
}{
	{"GoTop", []string{"home", "g g"}}, {"GoBottom", []string{"end", "G"}},
	{"GoFolders", []string{"g f"}}, {"GoMessages", []string{"g l"}}, {"GoReader", []string{"g m"}},
	{"GoInbox", []string{"g i"}}, {"GoUnified", []string{"g u"}}, {"GoWaiting", []string{"g w"}}, {"GoTrash", []string{"g d"}},
	{"GoFolder", []string{"g t"}}, {"ToggleThreads", []string{"g r"}},
}

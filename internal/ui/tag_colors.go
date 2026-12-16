package ui

// The annotation tag color editor (Settings → Appearance → Annotation Tags →
// Tag colors). Each semantic key has an optional user foreground and
// background; anything unset follows the theme. Changes are validated,
// saved to config at once, and apply to the message list immediately.

import (
	"fmt"
	"maps"
	"strings"

	"github.com/allisonhere/tidemail/internal/config"
	"github.com/allisonhere/tidemail/internal/mailtag"
	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"
)

// tagColorEditor is the editor's state on the Model.
type tagColorEditor struct {
	cursor int
	origin overlayMode
	note   string // why the last key did nothing, or what failed
}

// tagColorLabel names a key for people.
func tagColorLabel(key string) string {
	switch key {
	case tagKeyReply:
		return "Needs reply"
	case tagKeyUrgent:
		return "Urgency"
	case tagKeyImportant:
		return "Importance"
	case tagKeyCategory:
		return "Category default"
	}
	return "Category: " + strings.TrimPrefix(key, tagKeyCategory+".")
}

// sampleTag is the tag previewed for a key.
func sampleTag(key string) annotationTag {
	switch key {
	case tagKeyReply:
		return annotationTag{kind: tagReply}
	case tagKeyUrgent:
		return annotationTag{kind: tagUrgent}
	case tagKeyImportant:
		return annotationTag{kind: tagImportant}
	case tagKeyCategory:
		return annotationTag{kind: tagCategory, category: "other"}
	}
	return annotationTag{kind: tagCategory, category: strings.TrimPrefix(key, tagKeyCategory+".")}
}

// mailTagKeyPrefix marks a row of the editor that is a server (IMAP) tag: the
// rest of the key is its keyword. Their color is stored with the tag, not in
// the config, and is a background only.
const mailTagKeyPrefix = "mail:"

// mailTagForKey is the server tag a row stands for. Accounts that share a keyword
// share the row, which shows the first one's name and color.
func (m Model) mailTagForKey(key string) (mailtag.Definition, bool) {
	keyword, ok := strings.CutPrefix(key, mailTagKeyPrefix)
	if !ok {
		return mailtag.Definition{}, false
	}
	for _, d := range m.mailTags.definitions {
		if strings.EqualFold(d.Keyword, keyword) {
			return d, true
		}
	}
	return mailtag.Definition{Keyword: keyword, Name: keyword}, true
}

// tagColorRows lists the editor's rows: the built-in and plugin tags, then every
// server tag once, whichever accounts have it.
func (m Model) tagColorRows() []string {
	keys := tagColorKeys()
	seen := map[string]bool{}
	for _, d := range m.mailTags.definitions {
		if k := strings.ToLower(d.Keyword); !seen[k] {
			seen[k] = true
			keys = append(keys, mailTagKeyPrefix+d.Keyword)
		}
	}
	return keys
}

// tagColorRowLabel names a row for people.
func (m Model) tagColorRowLabel(key string) string {
	if d, ok := m.mailTagForKey(key); ok {
		return "Server tag: " + sanitizePluginLine(d.Name)
	}
	return tagColorLabel(key)
}

// setMailTagColor colors a server tag in every account that has it ("" follows
// the theme).
func (m *Model) setMailTagColor(keyword, color string) error {
	if m.db == nil {
		return fmt.Errorf("no database is open")
	}
	defer m.reloadMailTags()
	found := false
	for _, d := range m.mailTags.definitions {
		if !strings.EqualFold(d.Keyword, keyword) {
			continue
		}
		found = true
		d.Color = color
		if err := m.db.SaveMailTag(d); err != nil {
			return err
		}
	}
	if !found {
		return fmt.Errorf("this tag no longer exists")
	}
	return nil
}

func (m Model) openTagColors(origin overlayMode) (tea.Model, tea.Cmd) {
	m.reloadMailTags()
	m.tagColors = tagColorEditor{origin: origin}
	m.overlay = overlayTagColors
	return m, nil
}

// setTagColor stores one override field (value "" removes it) and saves.
func (m *Model) setTagColor(key, field, value string) {
	colors := maps.Clone(m.cfg.Display.TagColors)
	if colors == nil {
		colors = map[string]config.TagColor{}
	}
	c := colors[key]
	switch field {
	case "fg":
		c.Fg = value
	case "bg":
		c.Bg = value
	}
	if c == (config.TagColor{}) {
		delete(colors, key)
	} else {
		colors[key] = c
	}
	if len(colors) == 0 {
		colors = nil
	}
	m.cfg.Display.TagColors = colors
	_ = m.saveConfig()
}

func (m Model) handleTagColorsKey(msg tea.KeyMsg) (tea.Model, tea.Cmd) {
	e := &m.tagColors
	e.note = ""
	keys := m.tagColorRows()
	key := keys[clamp(e.cursor, 0, len(keys)-1)]
	mailTag, isMailTag := m.mailTagForKey(key)
	switch {
	case keyMatches(msg, m.keys.Cancel, m.keys.Back):
		m.overlay = e.origin
	case keyMatches(msg, m.keys.Up):
		e.cursor = max(0, e.cursor-1)
	case keyMatches(msg, m.keys.Down):
		e.cursor = min(len(keys)-1, e.cursor+1)
	case msg.String() == "b", msg.String() == "f", keyMatches(msg, m.keys.Confirm):
		field := "bg"
		if msg.String() == "f" {
			field = "fg"
		}
		if isMailTag {
			if field == "fg" {
				e.note = "The text color of a server tag is picked to suit its background."
				return m, nil
			}
			color := mailTag.Color
			if color == "" {
				color = string(m.tagColorFor(tagKeyCategory).bg)
			}
			r, g, b, _ := parseHexRGB(color)
			return m.openColorPicker(overlayTagColors, key, field, r, g, b)
		}
		resolved := m.tagColorFor(key)
		hex := string(resolved.bg)
		if field == "fg" {
			hex = string(resolved.fg)
		}
		r, g, b, _ := parseHexRGB(hex)
		return m.openColorPicker(overlayTagColors, key, field, r, g, b)
	case msg.String() == "r" && isMailTag:
		if err := m.setMailTagColor(mailTag.Keyword, ""); err != nil {
			e.note = err.Error()
		}
	case msg.String() == "r":
		m.setTagColor(key, "fg", "")
		m.setTagColor(key, "bg", "")
	}
	return m, nil
}

func (m Model) renderTagColors() string {
	winW := max(1, min(m.width-4, 72))
	chrome := newManagerChrome(winW, m.styles.Theme, m.styles.PlainUI)
	e := m.tagColors
	base := lipgloss.NewStyle().Background(chrome.baseBg)
	text := base.Foreground(chrome.text)
	muted := base.Foreground(chrome.muted)
	bodyW := max(1, winW-4)

	style := tagStyleLabels[max(0, indexOf(tagStyleValues, m.tagStyle()))]
	lines := []string{
		muted.Render(truncate("Plugins supply meaning; these colors are yours, adjusted to read on each theme. Unset colors follow the theme.", bodyW)),
		muted.Render(truncate("Tag style: "+style+" (change under Appearance)", bodyW)),
		"",
	}
	keys := m.tagColorRows()
	// Everything but the rows takes 12 lines; the list scrolls in what is left.
	visible := max(3, m.height-12)
	start := min(max(0, e.cursor-visible+1), max(0, len(keys)-visible))
	end := min(len(keys), start+visible)
	userColors := m.cfg.Display.TagColors
	icons := m.iconsEnabled() && !m.styles.PlainUI
	for i := start; i < end; i++ {
		key := keys[i]
		label := padRight(truncate(m.tagColorRowLabel(key), 22), 22)
		if d, ok := m.mailTagForKey(key); ok {
			color := m.mailTagColor(d)
			chip := chipFor(annotationTag{kind: tagMail, category: sanitizePluginLine(d.Name), color: color}, config.TagStylePills, tagWide, icons)
			chip.ends = m.tagEnds()
			chip.text = truncate(chip.text, 20)
			source := "custom"
			if color == "" {
				color, source = string(m.tagColorFor(tagKeyCategory).bg), "theme"
			} else if strings.EqualFold(d.Color, mailtag.Default(d.AccountID, d.Keyword).Color) {
				source = "default"
			}
			row := text.Render(label) + base.Render(" ") + m.renderChips([]tagChip{chip}, base) + base.Render(" ")
			row += muted.Render(truncate("bg "+color+"  "+source, max(1, bodyW-2-lipgloss.Width(row))))
			lines = append(lines, listRowHit(i, e.cursor, softRail(chrome, i == e.cursor, chrome.baseBg)+row))
			continue
		}
		user := userColors[key]
		resolved := m.tagColorFor(key)
		chip := chipFor(sampleTag(key), config.TagStylePills, tagWide, icons)
		chip.ends = m.tagEnds()
		preview := m.renderChips([]tagChip{chip}, base)
		source := "theme"
		if _, ok := config.NormalizeTagHex(user.Bg); ok {
			source = "custom"
		} else if _, ok := config.NormalizeTagHex(user.Fg); ok {
			source = "custom"
		}
		detail := "bg " + string(resolved.bg) + "  fg " + string(resolved.fg) + "  " + source
		row := text.Render(label) + base.Render(" ") + preview + base.Render(" ")
		row += muted.Render(truncate(detail, max(1, bodyW-2-lipgloss.Width(row))))
		lines = append(lines, listRowHit(i, e.cursor, softRail(chrome, i == e.cursor, chrome.baseBg)+row))
	}
	status := e.note
	if status == "" && end < len(keys) {
		status = fmt.Sprintf("↓ %d more", len(keys)-end)
	}
	lines = append(lines, muted.Render(truncate(status, bodyW)))
	pairs := []string{"↑↓", "choose", "b", "background", "f", "foreground", "r", "reset", "esc", "back"}
	body := lipgloss.NewStyle().Background(chrome.baseBg).Width(winW).Padding(1, 2).Render(strings.Join(lines, "\n"))
	hints := renderSoftHints(winW, chrome, pairs...)
	inner := lipgloss.JoinVertical(lipgloss.Left, body, hints)
	inner = clampView(inner, winW, strings.Count(inner, "\n")+1, chrome.baseBg)
	return renderSoftPanelBox(inner, winW, "tidemail", "tag colors", chrome)
}

func indexOf(list []string, v string) int {
	for i, x := range list {
		if x == v {
			return i
		}
	}
	return -1
}

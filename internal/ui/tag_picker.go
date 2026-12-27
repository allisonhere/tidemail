package ui

import (
	"cmp"
	"fmt"
	"slices"
	"strings"
	"time"

	"github.com/charmbracelet/bubbles/textinput"
	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"

	"github.com/allisonhere/tidemail/internal/config"
	"github.com/allisonhere/tidemail/internal/db"
	"github.com/allisonhere/tidemail/internal/filter"
	"github.com/allisonhere/tidemail/internal/mailtag"
)

// tagPickerRows caps how many tags the quick tag list shows at once.
const tagPickerRows = 12

// tagPicker is the quick tag list (#): type part of a tag's name and add it to
// the messages, or take it off when they all have it. Accounts can use different
// keywords for a tag of the same name, so tags are matched by name here and by
// keyword only when saved.
type tagPicker struct {
	messages []db.Message
	accounts map[int64]int64 // message ID → account ID
	choices  []tagChoice     // in the order set when the list opened
	matches  []tagChoice
	cursor   int
	input    textinput.Model
	// keywords holds what each account calls a tag, by lowercase tag name. The
	// first is the one to add; the others share its name.
	keywords map[string]map[int64][]string
	// tagged holds the messages that have a tag, by lowercase tag name, counting
	// changes that are still being saved.
	tagged map[string]map[int64]bool
}

func tagKey(name string) string { return strings.ToLower(name) }

// hasAll reports whether every message has the tag, so that choosing it takes it
// off.
func (p tagPicker) hasAll(name string) bool {
	return len(p.messages) > 0 && len(p.tagged[tagKey(name)]) == len(p.messages)
}

// openTagPicker opens the list for messages, which may be in several accounts.
func (m *Model) openTagPicker(messages []db.Message) tea.Cmd {
	if m.db == nil {
		return nil
	}
	input := textinput.New()
	input.Prompt = "# "
	input.Placeholder = "type part of a tag name"
	input.CharLimit = 80
	input.Focus()
	p := tagPicker{
		input:    input,
		accounts: make(map[int64]int64, len(messages)),
		keywords: map[string]map[int64][]string{},
		tagged:   map[string]map[int64]bool{},
	}
	for _, msg := range messages {
		if mailbox := m.mailboxByID(msg.MailboxID); mailbox != nil {
			p.messages = append(p.messages, msg)
			p.accounts[msg.ID] = mailbox.AccountID
		}
	}
	if len(p.messages) == 0 {
		return nil
	}
	// The rows on screen can be older than the last tag saved.
	if err := m.db.RefreshMailFlags(p.messages); err != nil {
		m.setStatus("mail tags: "+err.Error(), true)
		return m.clearStatusCmd()
	}
	m.reloadMailTags()
	p.loadChoices(m)
	for _, msg := range p.messages {
		for key, byAccount := range p.keywords {
			has := slices.ContainsFunc(byAccount[p.accounts[msg.ID]], func(k string) bool { return mailtag.Has(msg.Flags, k) })
			p.setTagged(key, msg.ID, has)
		}
	}
	for _, save := range m.mailTags.saves.pending {
		for _, msg := range p.messages {
			if save.messages[msg.ID] {
				p.setTagged(tagKey(save.name), msg.ID, save.enabled)
			}
		}
	}
	p.refresh()
	m.tagPicker = p
	m.overlay = overlayQuickTag
	return nil
}

func (p *tagPicker) setTagged(key string, messageID int64, has bool) {
	if !has {
		delete(p.tagged[key], messageID)
		return
	}
	if p.tagged[key] == nil {
		p.tagged[key] = map[int64]bool{}
	}
	p.tagged[key][messageID] = true
}

// loadChoices lists the tags of every account, and Thunderbird's five standard
// ones, with the tag used last first, then those used most of late, then the rest
// by name. A tag another account has is offered too, so the tag used last is on
// top wherever the next message is; choosing it adds it to this account.
func (p *tagPicker) loadChoices(m *Model) {
	type use struct {
		last  int64
		count float64
	}
	now := time.Now().Unix()
	uses := map[string]use{}
	for _, account := range m.accounts {
		accountID := account.ID
		definitions := m.accountMailTags(accountID)
		for _, d := range mailtag.Defaults(accountID) {
			if !hasKeyword(definitions, d.Keyword) {
				definitions = append(definitions, d)
			}
		}
		for _, d := range definitions {
			key := tagKey(d.Name)
			if p.keywords[key] == nil {
				p.keywords[key] = map[int64][]string{}
				p.choices = append(p.choices, tagChoice{
					tag:  filter.Tag{Name: d.Name, Keyword: d.Keyword, Kind: filter.TagMail},
					chip: annotationTag{kind: tagMail, category: sanitizePluginLine(d.Name), color: m.mailTagColor(d)},
				})
			}
			p.keywords[key][accountID] = append(p.keywords[key][accountID], d.Keyword)
			u := uses[key]
			uses[key] = use{last: max(u.last, d.LastUsed), count: u.count + d.UsesAt(now)}
		}
	}
	var last int64
	for _, u := range uses {
		last = max(last, u.last)
	}
	slices.SortStableFunc(p.choices, func(a, b tagChoice) int {
		x, y := uses[tagKey(a.tag.Name)], uses[tagKey(b.tag.Name)]
		if xLast, yLast := last > 0 && x.last == last, last > 0 && y.last == last; xLast != yLast {
			if xLast {
				return -1
			}
			return 1
		}
		return cmp.Or(cmp.Compare(y.count, x.count), cmp.Compare(tagKey(a.tag.Name), tagKey(b.tag.Name)))
	})
}

func hasKeyword(definitions []mailtag.Definition, keyword string) bool {
	return slices.ContainsFunc(definitions, func(d mailtag.Definition) bool { return strings.EqualFold(d.Keyword, keyword) })
}

// typed is the tag name in the text box. A # typed out of habit is not part of it.
func (p tagPicker) typed() string {
	return strings.TrimSpace(strings.TrimLeft(strings.TrimSpace(p.input.Value()), "#"))
}

// refresh recomputes the matches for the text, offering to create a tag when no
// tag has the name typed.
func (p *tagPicker) refresh() {
	name := p.typed()
	p.matches = rankTagChoices(p.choices, name)
	if mailtag.ValidateName(name) == nil && !hasTagChoice(p.choices, name) {
		row := newTagChoice(name)
		row.create = true
		// Last, but within the rows that show without scrolling.
		p.matches = slices.Insert(p.matches, min(len(p.matches), tagPickerRows-1), row)
	}
	p.cursor = clamp(p.cursor, 0, max(0, len(p.matches)-1))
}

func (m Model) handleTagPicker(msg tea.KeyMsg) (tea.Model, tea.Cmd) {
	p := &m.tagPicker
	switch {
	case keyMatches(msg, m.keys.Cancel):
		m.closeTagPicker()
		return m, nil
	case keyMatches(msg, m.keys.Confirm), msg.Type == tea.KeyTab:
		if len(p.matches) == 0 {
			return m, nil
		}
		choice := p.matches[p.cursor]
		cmd := m.toggleTag(choice)
		if msg.Type != tea.KeyTab {
			m.closeTagPicker()
			return m, cmd
		}
		// Start over for the next tag, with this one still highlighted.
		p.input.SetValue("")
		p.refresh()
		p.cursor = max(0, slices.IndexFunc(p.matches, func(c tagChoice) bool { return strings.EqualFold(c.tag.Name, choice.tag.Name) }))
		return m, cmd
	case msg.Type == tea.KeyUp, msg.String() == "ctrl+p":
		p.cursor = max(0, p.cursor-1)
		return m, nil
	case msg.Type == tea.KeyDown, msg.String() == "ctrl+n":
		p.cursor = min(max(0, len(p.matches)-1), p.cursor+1)
		return m, nil
	}
	before := p.input.Value()
	var cmd tea.Cmd
	p.input, cmd = p.input.Update(msg)
	if p.input.Value() != before {
		p.cursor = 0
		p.refresh()
	}
	return m, cmd
}

func (m *Model) closeTagPicker() {
	m.tagPicker = tagPicker{}
	m.overlay = overlayNone
}

// toggleTag adds the tag to the messages that lack it, or removes it when they
// all have it.
func (m *Model) toggleTag(choice tagChoice) tea.Cmd {
	p := &m.tagPicker
	name, key := choice.tag.Name, tagKey(choice.tag.Name)
	enabled := !p.hasAll(name)
	byAccount := map[int64][]db.Message{}
	var accountIDs []int64
	for _, msg := range p.messages {
		if p.tagged[key][msg.ID] == enabled {
			continue
		}
		accountID := p.accounts[msg.ID]
		if byAccount[accountID] == nil {
			accountIDs = append(accountIDs, accountID)
		}
		byAccount[accountID] = append(byAccount[accountID], msg)
	}
	if p.keywords[key] == nil {
		p.keywords[key] = map[int64][]string{}
	}
	if enabled {
		now := time.Now()
		for _, accountID := range accountIDs {
			// Recorded now, not once saved: the next # may come first.
			keyword, err := m.defineTag(name, accountID, p.keywords[key][accountID])
			if err == nil {
				err = m.db.NoteMailTagUse(accountID, keyword, now)
			}
			if err != nil {
				m.setStatus("tag: "+err.Error(), true)
				return m.clearStatusCmd()
			}
			if len(p.keywords[key][accountID]) == 0 {
				p.keywords[key][accountID] = []string{keyword}
			}
		}
	}
	save := &tagSave{name: name, enabled: enabled, messages: map[int64]bool{}}
	for _, accountID := range accountIDs {
		keywords := p.keywords[key][accountID]
		if enabled {
			keywords = keywords[:1]
		}
		save.parts = append(save.parts, m.tagSavePart(accountID, byAccount[accountID], keywords, enabled))
		for _, msg := range byAccount[accountID] {
			save.messages[msg.ID] = true
			p.setTagged(key, msg.ID, enabled)
		}
	}
	m.reloadMailTags()
	if choice.create {
		choice.create = false
		p.choices = append(p.choices, choice)
	}
	return m.startTagSave(save)
}

// defineTag returns the keyword an account uses for the tag called name, saving a
// definition when it has none. known holds the account's keywords for that name. A
// tag new to the account takes the keyword another account has for it when that is
// free.
func (m *Model) defineTag(name string, accountID int64, known []string) (string, error) {
	definitions := m.accountMailTags(accountID)
	var keyword, color string
	if len(known) > 0 {
		keyword = known[0]
		if hasKeyword(definitions, keyword) {
			return keyword, nil
		}
	} else {
		taken := func(k string) bool {
			// Thunderbird's own keywords keep their meaning, used or not.
			return hasKeyword(definitions, k) || hasKeyword(mailtag.Defaults(accountID), k)
		}
		for _, d := range m.mailTags.definitions {
			if strings.EqualFold(d.Name, name) && !taken(d.Keyword) {
				keyword, color = d.Keyword, d.Color
				break
			}
		}
		if keyword == "" {
			keyword = mailtag.KeywordFor(name, taken)
		}
	}
	d := mailtag.Default(accountID, keyword)
	d.Name = name
	d.Color = cmp.Or(color, d.Color)
	return keyword, m.db.SaveMailTag(d)
}

func (m Model) renderTagPicker() string {
	p := m.tagPicker
	width := max(1, min(m.width-4, 60))
	chrome := newManagerChrome(width, m.styles.Theme, m.styles.PlainUI)
	base := lipgloss.NewStyle().Background(chrome.baseBg).Foreground(chrome.text)
	muted := base.Foreground(chrome.muted)

	in := p.input
	in.Width = max(1, width-8)
	in.PromptStyle = base.Foreground(chrome.accent)
	in.TextStyle = base
	in.PlaceholderStyle = muted
	prompt := base.Width(width).Padding(0, 2).Render(clampView(in.View(), max(1, width-4), 1, chrome.baseBg))

	// The height stays put while typing narrows the list.
	listH := max(1, min(tagPickerRows, len(p.choices)+1, m.height-8))
	start := clamp(p.cursor-listH+1, 0, max(0, len(p.matches)-listH))
	style := m.tagStyle()
	if style == config.TagStyleGlyphPills || style == config.TagStyleIcons {
		style = config.TagStylePills
	}
	labelW := max(1, width-2) // minus the 2-cell rail
	rows := make([]string, 0, listH)
	for i := start; i < min(start+listH, len(p.matches)); i++ {
		c := p.matches[i]
		var row string
		if c.create {
			row = base.Render(" " + truncate(fmt.Sprintf("+ create tag %q", c.chip.category), max(1, labelW-1)))
		} else {
			mark, note := m.tagPickerMark(c, i == p.cursor)
			chip := chipFor(c.chip, style, tagWide, m.iconsEnabled())
			chip.ends = m.tagEnds()
			chip.text = truncate(chip.text, max(1, labelW-8-lipgloss.Width(note)))
			row = base.Render(" "+mark+" ") + m.renderChips([]tagChip{chip}, base) + muted.Render(note)
		}
		rows = append(rows, listRowHit(i, p.cursor, softRail(chrome, i == p.cursor, chrome.baseBg)+padStyled(row, labelW, chrome.baseBg)))
	}
	if len(p.matches) == 0 {
		rows = append(rows, muted.Width(width).Padding(0, 2).Render(truncate("a tag can't have this name", max(1, width-4))))
	}
	for len(rows) < listH {
		rows = append(rows, base.Width(width).Render(""))
	}

	action := "add"
	if p.cursor < len(p.matches) {
		switch c := p.matches[p.cursor]; {
		case c.create:
			action = "create"
		case p.hasAll(c.tag.Name):
			action = "remove"
		}
	}
	hints := renderSoftHints(width, chrome, "enter", action, "tab", action+", keep open", "esc", "close")
	title := "tag email"
	if n := len(p.messages); n > 1 {
		title = "tag " + countOf(n, "email")
	}
	blank := base.Width(width).Render("")
	inner := lipgloss.JoinVertical(lipgloss.Left, prompt, blank, lipgloss.JoinVertical(lipgloss.Left, rows...), blank, hints)
	inner = clampView(inner, width, strings.Count(inner, "\n")+1, chrome.baseBg)
	return renderSoftPanelBox(inner, width, "tidemail", title, chrome)
}

// tagPickerMark is the checkbox of a tag, and for the highlighted row a note on
// what choosing it does when that is not simply adding it.
func (m Model) tagPickerMark(c tagChoice, highlighted bool) (mark, note string) {
	n, total := len(m.tagPicker.tagged[tagKey(c.tag.Name)]), len(m.tagPicker.messages)
	switch {
	case n == 0:
		return "[ ]", ""
	case n < total:
		return "[-]", fmt.Sprintf("  on %d of %d", n, total)
	}
	if highlighted {
		note = "  enter removes"
	}
	if m.styles.PlainUI || !m.iconsEnabled() {
		return "[x]", note
	}
	return "[✓]", note
}

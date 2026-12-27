package ui

import (
	"fmt"
	"regexp"
	"slices"
	"strings"
	"unicode/utf8"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"

	"github.com/allisonhere/tidemail/internal/config"
	"github.com/allisonhere/tidemail/internal/db"
	"github.com/allisonhere/tidemail/internal/filter"
	"github.com/allisonhere/tidemail/internal/mailtag"
)

// Autocomplete lists: typing # in the filter description or the search box opens
// a list of the tags that can follow, drawn as the same colored chips message
// rows use, and typing ! in the filter description opens a list of folders.
// Up/Down move, Tab or Enter insert the choice, Esc closes the list.

// maxTagRows caps how many suggestions show at once; the list scrolls.
const maxTagRows = 6

// tagChoice is one tag the list can offer: what a rule tests for, and the chip
// that shows it.
type tagChoice struct {
	tag  filter.Tag
	chip annotationTag
	// folder marks a folder choice: tag.Name is the folder name, drawn as plain
	// text, and alt is its display name, which also matches what is typed.
	folder bool
	alt    string
	// create marks the row that offers to make a new tag of what is typed, and
	// isNew a tag made that way, which exists once its rule is saved.
	create bool
	isNew  bool
}

// filterTags is the filter package's view of a list of choices.
func filterTags(choices []tagChoice) []filter.Tag {
	tags := make([]filter.Tag, len(choices))
	for i, c := range choices {
		tags[i] = c.tag
	}
	return tags
}

// tagChoices lists the tags in use for an account (0 = every account): the
// built-in attention tags, the account's IMAP tags, then the categories seen on
// mail. A name is offered once; a tag that exists in several forms keeps the
// first, which is the form that matches the others by name.
func (m *Model) tagChoices(accountID int64) []tagChoice {
	var out []tagChoice
	seen := map[string]bool{}
	add := func(c tagChoice) {
		key := strings.ToLower(c.tag.Name)
		if key == "" || seen[key] {
			return
		}
		seen[key] = true
		out = append(out, c)
	}
	add(tagChoice{tag: filter.Tag{Name: filter.TagNameReply, Kind: filter.TagAttention}, chip: annotationTag{kind: tagReply}})
	add(tagChoice{tag: filter.Tag{Name: filter.TagNameUrgent, Kind: filter.TagAttention}, chip: annotationTag{kind: tagUrgent}})
	add(tagChoice{tag: filter.Tag{Name: filter.TagNameImportant, Kind: filter.TagAttention}, chip: annotationTag{kind: tagImportant}})
	if m.db == nil {
		return out
	}
	m.reloadMailTags()
	for _, d := range m.mailTags.definitions {
		if accountID != 0 && d.AccountID != accountID {
			continue
		}
		add(tagChoice{
			tag:  filter.Tag{Name: d.Name, Keyword: d.Keyword, Kind: filter.TagMail},
			chip: annotationTag{kind: tagMail, category: sanitizePluginLine(d.Name), color: m.mailTagColor(d)},
		})
	}
	categories, err := m.db.TagCategories()
	if err != nil {
		return out
	}
	for _, c := range categories {
		// Rows only show categories of this shape, so only these can be seen.
		if categoryTagPattern.MatchString(c) {
			add(tagChoice{tag: filter.Tag{Name: c, Kind: filter.TagCategory}, chip: annotationTag{kind: tagCategory, category: c}})
		}
	}
	return out
}

// tagTargets lists the tags a rule can add for an account (0 = every account): its
// IMAP tags, then those of Thunderbird's five standard ones it has not used yet.
// The other tags come from plugins, so a rule cannot set them.
func (m *Model) tagTargets(accountID int64) []tagChoice {
	m.reloadMailTags()
	var out []tagChoice
	seen := map[string]bool{}
	add := func(d mailtag.Definition) {
		name, keyword := strings.ToLower(d.Name), keywordSeenPrefix+strings.ToLower(d.Keyword)
		if seen[name] || seen[keyword] {
			return
		}
		seen[name], seen[keyword] = true, true
		out = append(out, tagChoice{
			tag:  filter.Tag{Name: d.Name, Keyword: d.Keyword, Kind: filter.TagMail},
			chip: annotationTag{kind: tagMail, category: sanitizePluginLine(d.Name), color: m.mailTagColor(d)},
		})
	}
	for _, d := range m.mailTags.definitions {
		if accountID == 0 || d.AccountID == accountID {
			add(d)
		}
	}
	for _, d := range mailtag.Defaults(accountID) {
		add(d)
	}
	return out
}

// keywordSeenPrefix keeps keywords apart from names, which have no control
// characters.
const keywordSeenPrefix = "\x00"

// newTagChoice is a tag being created along with a rule.
func newTagChoice(name string) tagChoice {
	return tagChoice{
		tag:   filter.Tag{Name: name, Kind: filter.TagMail},
		chip:  annotationTag{kind: tagMail, category: sanitizePluginLine(name)},
		isNew: true,
	}
}

// withNewTags adds the tags being created in from to choices.
func withNewTags(choices, from []tagChoice) []tagChoice {
	for _, c := range from {
		if c.isNew && !hasTagChoice(choices, c.tag.Name) {
			choices = append(choices, c)
		}
	}
	return choices
}

func hasTagChoice(choices []tagChoice, name string) bool {
	return slices.ContainsFunc(choices, func(c tagChoice) bool { return strings.EqualFold(c.tag.Name, name) })
}

// tagComplete is the state of the suggestion list for one kind of token in one
// text box: #tags, or !folders.
type tagComplete struct {
	sigil      byte // '#' or '!'; 0 completes the whole text box
	creatable  bool // offer to create a tag that is not in choices
	choices    []tagChoice
	matches    []tagChoice
	cursor     int
	dismissed  bool
	start, end int    // byte range of the #token an accepted tag replaces
	prefix     string // what was typed after the #
	value      string // the text the matches were computed for
}

func newTagComplete(choices []tagChoice) tagComplete {
	return tagComplete{sigil: '#', choices: choices}
}

// newBareComplete completes a whole text box, not a marked token inside it: the
// tag or folder cell of the rule form.
func newBareComplete(choices []tagChoice) tagComplete {
	return tagComplete{choices: choices}
}

func newFolderComplete(choices []tagChoice) tagComplete {
	return tagComplete{sigil: '!', choices: choices}
}

// visible reports whether the list is showing, and so owns its keys.
func (t tagComplete) visible() bool {
	return !t.dismissed && len(t.matches) > 0
}

// refresh recomputes the list after the text, or the cursor (a rune index),
// changed. A dismissal lasts until the text changes.
func (t *tagComplete) refresh(value string, cursor int) {
	if value != t.value {
		t.dismissed = false
	}
	t.value = value
	prev := t.prefix
	start, end, prefix, ok := activeToken(value, byteOffset(value, cursor), t.sigil)
	t.matches, t.prefix = nil, ""
	if !ok {
		return
	}
	t.start, t.end, t.prefix = start, end, prefix
	t.matches = matchTagChoices(t.choices, prefix)
	if name := strings.TrimRight(strings.TrimSpace(strings.TrimLeft(prefix, "#")), ".,;:!?"); t.creatable &&
		mailtag.ValidateName(name) == nil && !hasTagChoice(t.choices, name) {
		// Last, but within the rows that show without scrolling.
		row := newTagChoice(name)
		row.create = true
		t.matches = slices.Insert(t.matches, min(len(t.matches), maxTagRows-1), row)
	}
	if prefix != prev || t.cursor >= len(t.matches) {
		t.cursor = 0
	}
}

// move shifts the highlight, wrapping at the ends.
func (t *tagComplete) move(delta int) {
	if n := len(t.matches); n > 0 {
		t.cursor = ((t.cursor+delta)%n + n) % n
	}
}

// rememberNew adds the highlighted tag to the choices if it is being created, so
// the list treats it as known from here on. It reports the tag's choice.
func (t *tagComplete) rememberNew() (tagChoice, bool) {
	if t.cursor >= len(t.matches) || !t.matches[t.cursor].create {
		return tagChoice{}, false
	}
	c := t.matches[t.cursor]
	c.create = false
	t.choices = append(slices.Clip(t.choices), c)
	return c, true
}

// accept replaces the #token with the highlighted tag and returns the new text
// and the rune index the cursor belongs at, after the tag and a space.
func (t tagComplete) accept(value string) (string, int) {
	if t.sigil == 0 {
		name := t.matches[t.cursor].tag.Name
		return name, utf8.RuneCountInString(name)
	}
	insert := tokenInsertion(t.sigil, t.matches[t.cursor].tag.Name)
	tail := value[t.end:]
	cursor := utf8.RuneCountInString(value[:t.start]+insert) + 1 // past the space
	if !strings.HasPrefix(tail, " ") {
		insert += " "
	}
	return value[:t.start] + insert + tail, cursor
}

// folderTokenPattern splits text into !folder tokens, a quoted name being one
// token, and other words.
var folderTokenPattern = regexp.MustCompile(`!"(?:[^"\\\n]|\\.)*(?:"|$)|\S+`)

// activeToken finds the token starting with sigil that the cursor (a byte
// offset) is in or at the end of. # tokens use the search tokenizer so quoting
// agrees with search. It returns the token's byte range and what has been typed
// of the name. A token whose closing quote is already typed is complete, so
// nothing is offered.
func activeToken(value string, cursor int, sigil byte) (start, end int, prefix string, ok bool) {
	if sigil == 0 { // a bare box: the whole text is the name being typed
		return 0, len(value), value[:min(cursor, len(value))], true
	}
	spans := folderTokenPattern.FindAllStringIndex(value, -1)
	if sigil == '#' {
		spans = db.SearchTokenSpans(value)
	}
	for _, span := range spans {
		a, b := span[0], span[1]
		if cursor <= a || cursor > b {
			continue
		}
		if value[a] != sigil {
			return 0, 0, "", false
		}
		typed := strings.TrimLeft(value[a:cursor], string(sigil))
		if rest, quoted := strings.CutPrefix(typed, `"`); quoted {
			if closedQuote(rest) {
				return 0, 0, "", false
			}
			typed = strings.NewReplacer(`\"`, `"`, `\\`, `\`).Replace(rest)
		}
		return a, b, typed, true
	}
	return 0, 0, "", false
}

// closedQuote reports whether s ends in an unescaped double quote.
func closedQuote(s string) bool {
	if !strings.HasSuffix(s, `"`) {
		return false
	}
	slashes := 0
	for i := len(s) - 2; i >= 0 && s[i] == '\\'; i-- {
		slashes++
	}
	return slashes%2 == 0
}

// matchTagChoices returns the choices whose name starts with prefix, then those
// that contain it, ignoring case. A list that would only offer the tag already
// typed in full is empty, so Enter goes on to do its usual job.
func matchTagChoices(choices []tagChoice, prefix string) []tagChoice {
	out := rankTagChoices(choices, prefix)
	if len(out) == 1 && (strings.EqualFold(out[0].tag.Name, prefix) || strings.EqualFold(out[0].alt, prefix)) {
		return nil
	}
	return out
}

// rankTagChoices returns the choices whose name starts with prefix, then those
// that contain it, ignoring case, each group in the order given.
func rankTagChoices(choices []tagChoice, prefix string) []tagChoice {
	needle := strings.ToLower(prefix)
	var starts, contains []tagChoice
	for _, c := range choices {
		name, alt := strings.ToLower(c.tag.Name), strings.ToLower(c.alt)
		switch {
		case strings.HasPrefix(name, needle) || (alt != "" && strings.HasPrefix(alt, needle)):
			starts = append(starts, c)
		case strings.Contains(name, needle) || (alt != "" && strings.Contains(alt, needle)):
			contains = append(contains, c)
		}
	}
	return append(starts, contains...)
}

var (
	plainTagName    = regexp.MustCompile(`^[A-Za-z0-9_.$+-]+$`)
	plainFolderName = regexp.MustCompile(`^[A-Za-z0-9_$+-]+(?:[./][A-Za-z0-9_$+-]+)*$`)
)

// tokenInsertion is how a tag or folder is written in text: #name, or #"name"
// when the name has characters a bare token cannot hold (for tags, as search
// reads it). A folder path such as Work/Receipts needs no quotes; a trailing
// dot would be read as the end of a sentence, so that is quoted.
func tokenInsertion(sigil byte, name string) string {
	plain := plainTagName
	if sigil == '!' {
		plain = plainFolderName
	}
	if plain.MatchString(name) {
		return string(sigil) + name
	}
	return string(sigil) + `"` + strings.NewReplacer(`\`, `\\`, `"`, `\"`).Replace(name) + `"`
}

// byteOffset converts a rune index in s to a byte offset.
func byteOffset(s string, runeIndex int) int {
	i := 0
	for offset := range s {
		if i == runeIndex {
			return offset
		}
		i++
	}
	return len(s)
}

// renderTagComplete draws the visible rows of the list, each width cells wide,
// with the chip of each tag in its own colors on the row's background.
func (m Model) renderTagComplete(t tagComplete, width int, normal, selected lipgloss.Style) []string {
	first, last := tagWindow(t.cursor, len(t.matches))
	style := m.tagStyle()
	if style == config.TagStyleGlyphPills || style == config.TagStyleIcons {
		style = config.TagStylePills
	}
	rows := make([]string, 0, last-first)
	for i := first; i < last; i++ {
		row, marker := normal, "  "
		if i == t.cursor {
			row, marker = selected, "→ "
		}
		var line string
		if c := t.matches[i]; c.folder {
			label := c.tag.Name
			if c.alt != "" && c.alt != c.tag.Name {
				label += "  (" + c.alt + ")"
			}
			line = row.Render(marker + truncate(label, max(1, width-4)))
		} else if c.create {
			line = row.Render(marker + truncate(fmt.Sprintf("+ create tag %q", c.chip.category), max(1, width-4)))
		} else {
			chip := chipFor(c.chip, style, tagWide, m.iconsEnabled())
			chip.ends = m.tagEnds()
			chip.text = truncate(chip.text, max(1, width-4))
			line = row.Render(marker) + m.renderChips([]tagChip{chip}, row)
		}
		rows = append(rows, padStyled(line, width, terminalColorAsColor(row.GetBackground())))
	}
	return rows
}

// tagWindow is the range of matches a list of n rows shows with cursor
// highlighted: the cursor row is always inside it.
func tagWindow(cursor, n int) (first, last int) {
	first = min(max(0, cursor-maxTagRows+1), max(0, n-maxTagRows))
	return first, min(first+maxTagRows, n)
}

// searchTagsVisible reports whether the search box's tag list is showing. It
// yields to the history list, which is the other thing Up and Down move in.
func (m Model) searchTagsVisible() bool {
	return m.searchMode && m.searchEditing && !m.searchHistoryOpen && m.searchTags.visible()
}

// handleSearchTagClick inserts the tag under a click on the search tag list,
// which is drawn over the first rows of the message list. It reports whether
// the click landed on a tag.
func (m Model) handleSearchTagClick(y int) (tea.Model, tea.Cmd, bool) {
	first, last := tagWindow(m.searchTags.cursor, len(m.searchTags.matches))
	idx := y - (1 + m.paneHeaderHeight() + m.messageSearchRowHeight())
	if idx < 0 || first+idx >= last {
		return m, nil, false
	}
	m.searchTags.cursor = first + idx
	text, _ := m.searchTags.accept(m.searchInput.Value())
	next, cmd := m.handleSearchCharacter(text)
	return next, cmd, true
}

// folderChoices lists the folders a rule can move mail to: those of the account,
// or of every account (0), each name once. Names are what the move target uses.
func (m Model) folderChoices(accountID int64) []tagChoice {
	var out []tagChoice
	seen := map[string]bool{}
	for _, mb := range m.mailboxes {
		key := strings.ToLower(mb.Name)
		if mb.Name == "" || seen[key] || (accountID != 0 && mb.AccountID != accountID) {
			continue
		}
		seen[key] = true
		out = append(out, tagChoice{tag: filter.Tag{Name: mb.Name}, folder: true, alt: mb.DisplayName})
	}
	return out
}

package ui

import (
	"encoding/json"
	"fmt"
	"strconv"
	"strings"
	"time"

	"github.com/charmbracelet/bubbles/textinput"
	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"

	"github.com/allisonhere/tidemail/internal/db"
	"github.com/allisonhere/tidemail/internal/filter"
)

// The manual rule form: build or edit a filter by choosing a field, an
// operator and a value for each condition, then an action, with no AI. It
// edits a filter.Rule directly and hands the result to the same review screen
// the AI flow ends in.

// maxFormConditions caps the conditions a form adds.
const maxFormConditions = 8

// formHitPrefix marks a clickable cell: "fform:<row>.<col>".
const formHitPrefix = "fform:"

// formCountDelay is how long the form waits after a change before counting
// the cached messages the rule would match.
const formCountDelay = 400 * time.Millisecond

type formRowKind int

const (
	rowAccount formRowKind = iota
	rowMatch
	rowCond
	rowAdd
	rowAction
	rowTarget
	rowTag
	rowName
	rowReview
)

type formRow struct {
	kind formRowKind
	cond int // rowCond: index into conds
}

type formCond struct {
	field, op int // indexes into filter.Fields() and that field's Operators
	value     textinput.Model
}

type ruleForm struct {
	acct     int // 0 = all accounts, i = m.accounts[i-1]
	anyMatch bool
	conds    []formCond
	action   int // index into filter.Actions()
	target   textinput.Model
	tag      textinput.Model // the tag an "add tag" action sets
	name     textinput.Model

	row, col int // focused cell; col is the cell within a condition row

	tagChoices    []tagChoice // tags the account can use, for a tag value
	tagTargets    []tagChoice // tags a rule can add
	folderChoices []tagChoice // folders of the account, for a move target
	picker        tagComplete // list under the focused tag or folder cell

	count    string // the preview's match count, or "" until it is known
	countSeq int
}

type filterFormTickMsg struct{ seq int }

type filterFormCountMsg struct {
	seq  int
	text string
}

func newFormInput(placeholder string) textinput.Model {
	in := textinput.New()
	in.Prompt = ""
	in.Placeholder = placeholder
	in.CharLimit = 200
	return in
}

func newFormCond() formCond {
	return formCond{value: newFormInput("value")}
}

// ── State ─────────────────────────────────────────────────────────────────────

func (f *ruleForm) rows() []formRow {
	rows := []formRow{{kind: rowAccount}, {kind: rowMatch}}
	for i := range f.conds {
		rows = append(rows, formRow{kind: rowCond, cond: i})
	}
	rows = append(rows, formRow{kind: rowAdd}, formRow{kind: rowAction})
	if filter.Actions()[f.action].NeedsTarget {
		rows = append(rows, formRow{kind: rowTarget})
	}
	if filter.Actions()[f.action].NeedsTag {
		rows = append(rows, formRow{kind: rowTag})
	}
	return append(rows, formRow{kind: rowName}, formRow{kind: rowReview})
}

// cellsIn is how many cells the row has: a condition is field, operator and,
// unless the operator implies it, value.
func (f *ruleForm) cellsIn(r formRow) int {
	if r.kind != rowCond {
		return 1
	}
	if filter.Fields()[f.conds[r.cond].field].Kind == filter.ValueBool {
		return 2
	}
	return 3
}

func (f *ruleForm) clamp() {
	rows := f.rows()
	f.row = min(max(f.row, 0), len(rows)-1)
	f.col = min(max(f.col, 0), f.cellsIn(rows[f.row])-1)
}

func (f *ruleForm) current() formRow {
	f.clamp()
	return f.rows()[f.row]
}

// activeInput is the text box the focus is in, if any.
func (f *ruleForm) activeInput() *textinput.Model {
	r := f.current()
	switch {
	case r.kind == rowCond && f.col == 2:
		return &f.conds[r.cond].value
	case r.kind == rowTarget:
		return &f.target
	case r.kind == rowTag:
		return &f.tag
	case r.kind == rowName:
		return &f.name
	}
	return nil
}

// pickerChoices is what the focused cell completes from: tags for a tag
// value or a tag to add, folders for a move target, nothing elsewhere.
func (f *ruleForm) pickerChoices() ([]tagChoice, bool) {
	r := f.current()
	switch {
	case r.kind == rowCond && f.col == 2 && filter.Fields()[f.conds[r.cond].field].Kind == filter.ValueTag:
		return f.tagChoices, true
	case r.kind == rowTarget:
		return f.folderChoices, true
	case r.kind == rowTag:
		return f.tagTargets, true
	}
	return nil, false
}

// syncFocus focuses the active text box, blurs the rest, and rebuilds the
// list under the focused cell.
func (f *ruleForm) syncFocus() {
	f.target.Blur()
	f.tag.Blur()
	f.name.Blur()
	for i := range f.conds {
		f.conds[i].value.Blur()
	}
	in := f.activeInput()
	f.picker = tagComplete{}
	if in == nil {
		return
	}
	in.Focus()
	if choices, ok := f.pickerChoices(); ok {
		f.picker = newBareComplete(choices)
		f.picker.creatable = f.current().kind == rowTag
		f.picker.refresh(in.Value(), in.Position())
	}
}

// moveRow moves the focus up or down a row, keeping the column where it fits.
func (f *ruleForm) moveRow(delta int) {
	f.clamp()
	f.row = min(max(f.row+delta, 0), len(f.rows())-1)
	f.clamp()
	f.syncFocus()
}

// moveCell moves the focus to the next or previous cell, row by row.
func (f *ruleForm) moveCell(delta int) {
	f.clamp()
	type cell struct{ row, col int }
	var cells []cell
	at := 0
	for i, r := range f.rows() {
		for c := range f.cellsIn(r) {
			if i == f.row && c == f.col {
				at = len(cells)
			}
			cells = append(cells, cell{i, c})
		}
	}
	next := cells[((at+delta)%len(cells)+len(cells))%len(cells)]
	f.row, f.col = next.row, next.col
	f.syncFocus()
}

// signature identifies the rule being built, so a change can be noticed.
func (f *ruleForm) signature() string {
	var b strings.Builder
	fmt.Fprintf(&b, "%d|%v|%d|%s|%s", f.acct, f.anyMatch, f.action, f.target.Value(), f.tag.Value())
	for _, c := range f.conds {
		fmt.Fprintf(&b, "|%d.%d.%s", c.field, c.op, c.value.Value())
	}
	return b.String()
}

// ── Building and loading rules ────────────────────────────────────────────────

func (m Model) formAccountID() int64 {
	return m.acctCursorToID(m.filterManager.form.acct)
}

// refreshFormChoices reloads the tags and folders the form completes from, for
// the chosen account.
func (m *Model) refreshFormChoices() {
	f := &m.filterManager.form
	id := m.formAccountID()
	f.tagChoices = m.tagChoices(id)
	f.tagTargets = withNewTags(m.tagTargets(id), f.tagTargets)
	f.folderChoices = m.folderChoices(id)
}

// formRule is the rule the form describes, checked the way a saved rule is. The
// error says what is missing or wrong, for the preview.
func (m Model) formRule() (filter.Rule, error) {
	f := m.filterManager.form
	rule := filter.Rule{Match: filter.MatchAll}
	if f.anyMatch {
		rule.Match = filter.MatchAny
	}
	fields := filter.Fields()
	for i, c := range f.conds {
		spec := fields[c.field]
		value := strings.TrimSpace(c.value.Value())
		if spec.Operators[c.op].Value == "" && value == "" {
			return rule, fmt.Errorf("fill in a value for condition %d", i+1)
		}
		rule.Conditions = append(rule.Conditions, spec.Condition(c.op, value))
	}
	action := filter.Actions()[f.action]
	rule.Action = filter.Action{Type: action.Type}
	if action.NeedsTarget {
		rule.Action.Target = strings.TrimSpace(f.target.Value())
		if rule.Action.Target == "" {
			return rule, fmt.Errorf("choose a folder to move mail to")
		}
	}
	if action.NeedsTag {
		rule.Action.Target = strings.TrimSpace(f.tag.Value())
		if rule.Action.Target == "" {
			return rule, fmt.Errorf("choose a tag to add, or type a new one")
		}
	}
	if err := filter.Validate(rule, nil); err != nil {
		return rule, err
	}
	if err := filter.ResolveTags(&rule, filterTags(f.tagChoices)); err != nil {
		return rule, err
	}
	if err := filter.ResolveActionTag(&rule, filterTags(f.tagTargets)); err != nil {
		return rule, err
	}
	return rule, nil
}

// newRuleForm is an empty form for a new rule, on the account the sidebar
// points at.
func (m Model) newRuleForm() ruleForm {
	return ruleForm{
		acct:   m.defaultAcctCursor(),
		conds:  []formCond{newFormCond()},
		target: newFormInput("folder, existing or new"),
		tag:    newFormInput("tag, existing or new"),
		name:   newFormInput("optional label"),
	}
}

// loadRuleForm fills the form from a saved or drafted rule. A tag shows under
// its current name, so a renamed IMAP tag still reads correctly.
func (m Model) loadRuleForm(rule filter.Rule, accountID int64, name string) Model {
	f := m.newRuleForm()
	f.acct = 0
	for i, a := range m.accounts {
		if a.ID == accountID {
			f.acct = i + 1
		}
	}
	f.anyMatch = rule.Match == filter.MatchAny
	f.conds = nil
	for _, c := range rule.Conditions {
		cond := newFormCond()
		for i, spec := range filter.Fields() {
			if spec.Name == c.Field {
				cond.field, cond.op = i, spec.OperatorIndex(c)
				cond.value.SetValue(c.Value)
			}
		}
		f.conds = append(f.conds, cond)
	}
	if len(f.conds) == 0 {
		f.conds = []formCond{newFormCond()}
	}
	for i, a := range filter.Actions() {
		if a.Type == rule.Action.Type {
			f.action = i
		}
	}
	if rule.Action.Type != filter.ActionTag {
		f.target.SetValue(rule.Action.Target)
	}
	f.name.SetValue(name)
	m.filterManager.form = f
	m.refreshFormChoices()
	f = m.filterManager.form
	if rule.Action.Type == filter.ActionTag {
		action := rule
		if err := filter.ResolveActionTag(&action, filterTags(f.tagTargets)); err == nil && action.Action.Key == "" {
			f.tagTargets = withNewTags(f.tagTargets, []tagChoice{newTagChoice(action.Action.Target)})
		}
		f.tag.SetValue(action.Action.Target)
	}
	for i, c := range rule.Conditions {
		if c.Field != filter.FieldTag {
			continue
		}
		ref := c.Value
		if c.Key != "" {
			ref = c.Key
		}
		if t, err := filter.FindTag(filterTags(f.tagChoices), ref, false); err == nil {
			f.conds[i].value.SetValue(t.Name)
		}
	}
	f.syncFocus()
	m.filterManager.form = f
	m.filterManager.mode = fmForm
	return m
}

// startFilterForm opens an empty form for a new rule.
func (m Model) startFilterForm() Model {
	m.filterManager.editID = 0
	m.filterManager.status = ""
	m.filterManager.form = m.newRuleForm()
	m.refreshFormChoices()
	m.filterManager.form.syncFocus()
	m.filterManager.mode = fmForm
	return m
}

// editFilterForm opens a saved rule in the form.
func (m Model) editFilterForm(rec db.RuleRecord) Model {
	var rule filter.Rule
	if err := json.Unmarshal([]byte(rec.JSON), &rule); err != nil {
		m.filterManager.status = "this rule cannot be read: " + err.Error()
		return m
	}
	m = m.loadRuleForm(rule, rec.AccountID, rec.Name)
	m.filterManager.editID = rec.ID
	m.filterManager.status = ""
	return m
}

// finishFilterForm checks the form and moves on to review.
func (m Model) finishFilterForm() Model {
	rule, err := m.formRule()
	if err != nil {
		m.filterManager.status = "cannot review yet: " + err.Error()
		return m
	}
	f := m.filterManager.form
	name := strings.TrimSpace(f.name.Value())
	if name == "" {
		name = rule.Summary()
	}
	m.filterManager.draft = rule
	m.filterManager.draftAcct = m.formAccountID()
	m.filterManager.draftEn = name
	m.filterManager.draftFromForm = true
	m.filterManager.status = ""
	m.filterManager.mode = fmReview
	return m
}

// ── Keys ──────────────────────────────────────────────────────────────────────

func (m Model) handleFilterForm(key tea.KeyMsg) (tea.Model, tea.Cmd) {
	f := &m.filterManager.form
	before := f.signature()
	m.filterManager.status = ""
	f.clamp()
	in := f.activeInput()
	list := &f.picker
	row := f.current()

	switch {
	case keyMatches(key, m.keys.Cancel):
		if list.visible() {
			list.dismissed = true
			return m, nil
		}
		m.filterManager.mode = fmList
		return m, nil
	case keyMatches(key, m.keys.Save):
		return m.finishFilterForm(), nil
	// With a list open, only the raw arrow keys move in it: Up and Down are
	// also bound to j and k, which are ordinary text here.
	case list.visible() && (key.String() == "down" || key.String() == "ctrl+n"):
		list.move(1)
		return m, nil
	case list.visible() && (key.String() == "up" || key.String() == "ctrl+p"):
		list.move(-1)
		return m, nil
	case list.visible() && (key.Type == tea.KeyTab || keyMatches(key, m.keys.Confirm)):
		text, cursor := list.accept(in.Value())
		if c, ok := list.rememberNew(); ok {
			f.tagTargets = withNewTags(f.tagTargets, []tagChoice{c})
		}
		in.SetValue(text)
		in.SetCursor(cursor)
		list.refresh(in.Value(), in.Position())
		return m, m.formChanged(before)
	case key.Type == tea.KeyUp || key.String() == "ctrl+p":
		f.moveRow(-1)
	case key.Type == tea.KeyDown || key.String() == "ctrl+n":
		f.moveRow(1)
	case key.Type == tea.KeyTab:
		f.moveCell(1)
	case key.Type == tea.KeyShiftTab:
		f.moveCell(-1)
	case key.String() == "ctrl+d":
		if row.kind == rowCond && len(f.conds) > 1 {
			f.conds = append(f.conds[:row.cond], f.conds[row.cond+1:]...)
			f.moveRow(0)
		}
	case in == nil && (key.Type == tea.KeyLeft):
		m.cycleFormCell(-1)
	case in == nil && (key.Type == tea.KeyRight || key.Type == tea.KeySpace):
		m.cycleFormCell(1)
	case keyMatches(key, m.keys.Confirm):
		switch {
		case in != nil:
			f.moveCell(1)
		case row.kind == rowAdd:
			if len(f.conds) < maxFormConditions {
				f.conds = append(f.conds, newFormCond())
				f.row, f.col = len(f.conds)+1, 0 // the new condition's field
				f.syncFocus()
			}
		case row.kind == rowReview:
			return m.finishFilterForm(), nil
		default:
			m.cycleFormCell(1)
		}
	default:
		if in != nil {
			*in, _ = in.Update(key)
			f.picker.refresh(in.Value(), in.Position())
		}
	}
	return m, m.formChanged(before)
}

// cycleFormCell changes the choice in the focused cell.
func (m *Model) cycleFormCell(delta int) {
	f := &m.filterManager.form
	row := f.current()
	wrap := func(i, n int) int { return ((i+delta)%n + n) % n }
	switch row.kind {
	case rowAccount:
		f.acct = wrap(f.acct, 1+len(m.accounts))
		m.refreshFormChoices()
	case rowMatch:
		f.anyMatch = !f.anyMatch
	case rowAction:
		f.action = wrap(f.action, len(filter.Actions()))
	case rowCond:
		c := &f.conds[row.cond]
		fields := filter.Fields()
		switch f.col {
		case 0:
			kind := fields[c.field].Kind
			c.field = wrap(c.field, len(fields))
			c.op = 0
			if fields[c.field].Kind != kind {
				c.value.SetValue("")
			}
		case 1:
			c.op = wrap(c.op, len(fields[c.field].Operators))
		}
	}
	f.clamp()
	f.syncFocus()
}

// formChanged schedules a fresh match count when the rule changed.
func (m *Model) formChanged(before string) tea.Cmd {
	f := &m.filterManager.form
	if f.signature() == before {
		return nil
	}
	return m.scheduleFormCount()
}

// scheduleFormCount counts after a short pause, so typing does not rescan the
// mailbox on every key.
func (m *Model) scheduleFormCount() tea.Cmd {
	f := &m.filterManager.form
	f.countSeq++
	f.count = ""
	seq := f.countSeq
	return m.backgroundBuilder(func() tea.Cmd {
		return tea.Tick(formCountDelay, func(time.Time) tea.Msg { return filterFormTickMsg{seq: seq} })
	})
}

func (m Model) handleFilterFormTick(msg filterFormTickMsg) (tea.Model, tea.Cmd) {
	if m.filterManager.mode != fmForm || msg.seq != m.filterManager.form.countSeq || m.db == nil {
		return m, nil
	}
	rule, err := m.formRule()
	if err != nil {
		return m, nil
	}
	var mailboxes []db.Mailbox
	for _, id := range m.filterRunMailboxIDs(&db.RuleRecord{AccountID: m.formAccountID()}) {
		if mb := m.mailboxByID(id); mb != nil {
			mailboxes = append(mailboxes, *mb)
		}
	}
	database, seq := m.db, msg.seq
	return m, func() tea.Msg {
		matched, total := 0, 0
		for _, mb := range mailboxes {
			msgs, err := database.ListMessages(mb.ID)
			if err == nil && rule.UsesTags() {
				err = filter.LoadTags(database, mb.AccountID, msgs)
			}
			if err != nil {
				return filterFormCountMsg{seq: seq}
			}
			total += len(msgs)
			for _, msg := range msgs {
				if rule.Matches(msg) {
					matched++
				}
			}
		}
		place := "the inbox"
		if len(mailboxes) != 1 {
			place = fmt.Sprintf("%d inboxes", len(mailboxes))
		}
		return filterFormCountMsg{seq: seq, text: fmt.Sprintf("Matches %d of %d cached messages in %s", matched, total, place)}
	}
}

func (m Model) handleFilterFormCount(msg filterFormCountMsg) (tea.Model, tea.Cmd) {
	if m.filterManager.mode == fmForm && msg.seq == m.filterManager.form.countSeq {
		m.filterManager.form.count = msg.text
	}
	return m, nil
}

// clickFormCell focuses the cell a click landed on; a second click on a choice
// cell changes it.
func (m Model) clickFormCell(id string) (tea.Model, tea.Cmd) {
	rowStr, colStr, ok := strings.Cut(strings.TrimPrefix(id, formHitPrefix), ".")
	if !ok || m.filterManager.mode != fmForm {
		return m, nil
	}
	r, err1 := strconv.Atoi(rowStr)
	c, err2 := strconv.Atoi(colStr)
	if err1 != nil || err2 != nil {
		return m, nil
	}
	f := &m.filterManager.form
	before := f.signature()
	if f.row == r && f.col == c && f.activeInput() == nil {
		if row := f.current(); row.kind == rowReview {
			return m.finishFilterForm(), nil
		} else if row.kind == rowAdd {
			return m.handleFilterForm(tea.KeyMsg{Type: tea.KeyEnter})
		}
		m.cycleFormCell(1)
		return m, m.formChanged(before)
	}
	f.row, f.col = r, c
	f.clamp()
	f.syncFocus()
	return m, nil
}

// ── Rendering ─────────────────────────────────────────────────────────────────

// filterFormLines draws the form into exactly height lines: the rows, scrolled
// to keep the focus in view, with the rule's preview pinned under them.
func (m Model) filterFormLines(width, height int, chrome managerChrome) []string {
	f := m.filterManager.form
	f.clamp()
	bg := chrome.baseBg
	base := lipgloss.NewStyle().Background(bg).Foreground(chrome.text)
	muted := lipgloss.NewStyle().Background(bg).Foreground(chrome.muted)
	focusStyle := lipgloss.NewStyle().Background(chrome.highlight).Foreground(chrome.highlightFg).Bold(true)
	open, shut := "‹ ", " ›"
	if chrome.plainUI {
		open, shut = "< ", " >"
	}

	const labelW = 11
	fields := filter.Fields()
	choice := func(rowIdx, col int, text string, w int) string {
		focused := f.row == rowIdx && f.col == col
		cell := open + text + shut
		var s string
		if focused {
			s = focusStyle.Render(cell)
		} else {
			s = base.Render(cell)
		}
		return markHit(fmt.Sprintf("%s%d.%d", formHitPrefix, rowIdx, col), padStyled(s, w, bg))
	}
	textCell := func(rowIdx, col int, in textinput.Model, w int) string {
		focused := f.row == rowIdx && f.col == col
		return markHit(fmt.Sprintf("%s%d.%d", formHitPrefix, rowIdx, col), renderTextInput(in, w, focused, false, chrome))
	}
	line := func(rowIdx int, label, rest string) string {
		focused := f.row == rowIdx
		lab := muted.Render(padRight(label, labelW))
		return softRail(chrome, focused, bg) + padStyled(lab+rest, max(1, width-2), bg)
	}

	accountName := "All accounts"
	if f.acct > 0 && f.acct <= len(m.accounts) {
		accountName = m.accounts[f.acct-1].Name
	}
	var lines []string
	focusLine, pickerLines := 0, 0
	rows := f.rows()
	restW := max(1, width-2-labelW)
	for i, r := range rows {
		if i == f.row {
			focusLine = len(lines)
		}
		switch r.kind {
		case rowAccount:
			lines = append(lines, line(i, "Applies to", choice(i, 0, accountName, restW)))
		case rowMatch:
			text := "all of these"
			if f.anyMatch {
				text = "any of these"
			}
			lines = append(lines, line(i, "Match", choice(i, 0, text, restW)))
		case rowCond:
			c := f.conds[r.cond]
			spec := fields[c.field]
			label := "When"
			if r.cond > 0 {
				label = "and"
				if f.anyMatch {
					label = "or"
				}
			}
			const fieldW, opW = 14, 20
			rest := choice(i, 0, spec.Label, fieldW) + choice(i, 1, spec.Operators[c.op].Label, opW)
			if f.cellsIn(r) == 3 {
				rest += textCell(i, 2, c.value, max(1, restW-fieldW-opW))
			}
			lines = append(lines, line(i, label, rest))
		case rowAdd:
			text := "+ add a condition"
			if len(f.conds) >= maxFormConditions {
				text = fmt.Sprintf("(at most %d conditions)", maxFormConditions)
			}
			style := muted
			if f.row == i {
				style = focusStyle
			}
			lines = append(lines, line(i, "", markHit(fmt.Sprintf("%s%d.0", formHitPrefix, i), style.Render(text))))
		case rowAction:
			lines = append(lines, line(i, "Then", choice(i, 0, filter.Actions()[f.action].Label, restW)))
		case rowTarget:
			lines = append(lines, line(i, "Folder", textCell(i, 0, f.target, restW)))
		case rowTag:
			lines = append(lines, line(i, "Tag", textCell(i, 0, f.tag, restW)))
		case rowName:
			lines = append(lines, line(i, "Name", textCell(i, 0, f.name, restW)))
		case rowReview:
			text := "Review the rule ▸"
			if chrome.plainUI {
				text = "Review the rule >"
			}
			style := base
			if f.row == i {
				style = focusStyle
			}
			lines = append(lines, line(i, "", markHit(fmt.Sprintf("%s%d.0", formHitPrefix, i), style.Render(text))))
		}
		if i == f.row && f.picker.visible() {
			normal := base
			selected := lipgloss.NewStyle().Background(chrome.highlight).Foreground(chrome.highlightFg)
			indent := base.Render(strings.Repeat(" ", 2+labelW))
			for _, row := range m.renderTagComplete(f.picker, max(1, restW), normal, selected) {
				lines = append(lines, indent+row)
				pickerLines++
			}
		}
	}

	preview := m.formPreview(width, chrome)
	blank := lipgloss.NewStyle().Background(bg).Width(width).Render("")
	room := max(1, height-len(preview))
	if len(lines) <= room {
		// Everything fits: the preview follows the rows.
		lines = append(lines, blank)
		lines = append(lines, preview...)
		for len(lines) < height {
			lines = append(lines, blank)
		}
		return lines[:height]
	}
	// Keep the focused row, and the list under it, in view, with the preview
	// pinned under them.
	start := min(max(0, focusLine+1+pickerLines-room), len(lines)-room)
	return append(lines[start:start+room], preview...)
}

// formPreview is the pinned summary: the rule in words, or what stops it being
// ready, and how many cached messages it would match.
func (m Model) formPreview(width int, chrome managerChrome) []string {
	bg := chrome.baseBg
	muted := lipgloss.NewStyle().Background(bg).Foreground(chrome.muted)
	text := lipgloss.NewStyle().Background(bg).Foreground(chrome.text)
	row := func(s lipgloss.Style, content string) string {
		return padStyled(s.Render("  "+truncate(content, max(1, width-4))), width, bg)
	}
	rule, err := m.formRule()
	lines := []string{row(muted, strings.Repeat("─", max(1, width-4)))}
	if err != nil {
		return append(lines, row(muted, "Not ready: "+err.Error()), row(muted, ""))
	}
	lines = append(lines, row(text, rule.Summary()))
	count := m.filterManager.form.count
	if count == "" {
		count = "Counting matches…"
	}
	if rule.Action.Type == filter.ActionDelete {
		count += ". Delete removes the mail from the folder."
	}
	return append(lines, row(muted, count))
}

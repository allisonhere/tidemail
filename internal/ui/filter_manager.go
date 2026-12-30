package ui

import (
	"encoding/json"
	"fmt"
	"slices"
	"strings"

	"github.com/allisonhere/tidemail/internal/db"
	"github.com/allisonhere/tidemail/internal/filter"
	"github.com/allisonhere/tidemail/internal/mailtag"
	"github.com/charmbracelet/bubbles/textinput"
	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"
)

type filterMode int

const (
	fmList        filterMode = iota
	fmPickAccount            // choosing which account (or All) the new rule applies to
	fmInput                  // typing an English description
	fmReview                 // reviewing a drafted rule before saving
	fmForm                   // building or editing a rule by hand
	fmChoose                 // choosing how to write a new rule
	fmRetList                // the retention policies
	fmRetForm                // building or editing a retention policy
	fmRetPreview             // what a retention policy would move, and the go-ahead
	fmRetLog                 // what retention has done
)

type filterSaveIntent int

const (
	filterSaveOnly filterSaveIntent = iota
	filterSaveRunScope
	filterSaveRunAll
)

type filterManager struct {
	mode       filterMode
	rules      []db.RuleRecord
	cursor     int
	input      textinput.Model
	draft      filter.Rule // generated rule under review
	draftEn    string      // the English that produced the draft
	draftAcct  int64       // account the draft was generated/validated against (0 = all)
	acctCursor int         // cursor within the account picker (0 = All accounts)
	status     string
	saving     bool        // waiting for move-target folders to be prepared
	tags       tagComplete // # suggestions in the description box
	folders    tagComplete // ! suggestions in the description box
	// editID is the rule being edited (0 when writing a new one): saving then
	// updates it in place, keeping its position and on/off state.
	editID int64
	// form is the manual rule form; draftFromForm says the draft under review
	// came from it, so editing goes back there rather than to a description.
	form          ruleForm
	ret           retentionUI
	draftFromForm bool
	choiceCursor  int // fmChoose: 0 = build by hand, 1 = describe in English
	// origin is the overlay the manager was opened from; Esc returns there.
	origin overlayMode
	// deleteArmed is the rule the first press of delete is waiting to confirm.
	deleteArmed int64
	// runAllArmed says the first press of "a" is waiting for a second press
	// before every enabled rule runs on all cached mail outside Trash.
	runAllArmed bool
}

func (m *Model) newFilterManager() filterManager {
	fmgr := filterManager{}
	if rules, err := m.db.ListRules(); err == nil {
		fmgr.rules = rules
	}
	return fmgr
}

func (m *Model) reloadFilterRules() error {
	rules, err := m.db.ListRules()
	if err != nil {
		return err
	}
	m.filterManager.rules = rules
	m.filterManager.cursor = clamp(m.filterManager.cursor, 0, max(0, len(m.filterManager.rules)-1))
	return nil
}

func (m Model) handleFilterManager(msg tea.Msg) (tea.Model, tea.Cmd) {
	key, ok := msg.(tea.KeyMsg)
	if !ok {
		return m, nil
	}
	switch m.filterManager.mode {
	case fmPickAccount:
		return m.handleFilterPickAccount(key)
	case fmInput:
		return m.handleFilterInput(key)
	case fmReview:
		return m.handleFilterReview(key)
	case fmForm:
		return m.handleFilterForm(key)
	case fmChoose:
		return m.handleFilterChoose(key)
	case fmRetList:
		return m.handleRetentionList(key)
	case fmRetForm:
		return m.handleRetentionForm(key)
	case fmRetPreview:
		return m.handleRetentionPreview(key)
	case fmRetLog:
		return m.handleRetentionLog(key)
	default:
		return m.handleFilterList(key)
	}
}

func (m Model) handleFilterList(key tea.KeyMsg) (tea.Model, tea.Cmd) {
	// Delete needs a second press on the same rule; any other key withdraws it.
	armed := m.filterManager.deleteArmed
	m.filterManager.deleteArmed = 0
	if armed != 0 && !keyMatches(key, DefaultKeys.Delete) {
		m.filterManager.status = ""
	}
	// Run all also needs a second press; any other key withdraws it.
	runAllArmed := m.filterManager.runAllArmed
	m.filterManager.runAllArmed = false
	if runAllArmed && key.String() != "a" {
		m.filterManager.status = ""
		if keyMatches(key, m.keys.Cancel) {
			return m, nil // Esc only withdraws the question
		}
	}
	switch {
	case keyMatches(key, m.keys.Cancel):
		m.overlay = overlayNone
		if m.filterManager.origin == overlaySettings {
			m.overlay = overlaySettings
			m.loadSettingsFilters() // the rules may have changed
		}
		return m, nil
	case keyMatches(key, m.keys.Up):
		if m.filterManager.cursor > 0 {
			m.filterManager.cursor--
		}
		return m, nil
	case keyMatches(key, m.keys.Down):
		if m.filterManager.cursor < len(m.filterManager.rules)-1 {
			m.filterManager.cursor++
		}
		return m, nil
	case key.String() == "n":
		// First choose which account (or All) the rule applies to; the chosen
		// account's folders validate any move target.
		return m.startFilterNew(), nil
	case key.String() == "e":
		// Edit the rule in the form; saving replaces it in place.
		r := m.selectedRule()
		if r == nil {
			return m, nil
		}
		m = m.editFilterForm(*r)
		if m.filterManager.mode != fmForm {
			return m, nil // the rule could not be read; the status says why
		}
		return m, m.scheduleFormCount()
	case key.String() == "E":
		// Reword the rule: its description reopens, Enter has the AI rebuild the
		// rule from it, and saving replaces the rule in place.
		r := m.selectedRule()
		if r == nil {
			return m, nil
		}
		in := newFilterInput()
		in.SetValue(r.Name)
		in.CursorEnd()
		m.filterManager.input = in
		m.filterManager.editID = r.ID
		m.filterManager.draftAcct = r.AccountID
		m.filterManager.status = ""
		m.filterManager.mode = fmInput
		m.filterManager.tags = tagComplete{}
		m.openFilterCompletion()
		m.filterManager.refreshCompletion()
		return m, nil
	case keyMatches(key, DefaultKeys.Space):
		if r := m.selectedRule(); r != nil {
			if err := m.db.SetRuleEnabled(r.ID, !r.Enabled); err != nil {
				m.filterManager.status = "update failed: " + err.Error()
				return m, nil
			}
			if err := m.reloadFilterRules(); err != nil {
				m.filterManager.status = "reload failed: " + err.Error()
				return m, nil
			}
			m.filterManager.status = ""
		}
		return m, nil
	case keyMatches(key, DefaultKeys.Delete):
		if r := m.selectedRule(); r != nil {
			if armed != r.ID {
				m.filterManager.deleteArmed = r.ID
				m.filterManager.status = "press d again to delete this rule; any other key cancels"
				return m, nil
			}
			if err := m.db.DeleteRule(r.ID); err != nil {
				m.filterManager.status = "delete failed: " + err.Error()
				return m, nil
			}
			if err := m.reloadFilterRules(); err != nil {
				m.filterManager.status = "reload failed: " + err.Error()
				return m, nil
			}
			m.filterManager.status = ""
		}
		return m, nil
	case key.Type == tea.KeyTab:
		return m.startRetentionList(), nil
	case key.String() == "K":
		return m.reorderRule(-1), nil
	case key.String() == "J":
		return m.reorderRule(1), nil
	case key.String() == "t":
		return m.runSelectedRule(true)
	case key.String() == "r":
		return m.runSelectedRule(false)
	case key.String() == "a":
		enabled := 0
		for _, r := range m.filterManager.rules {
			if r.Enabled {
				enabled++
			}
		}
		if enabled == 0 {
			m.filterManager.status = "no enabled rules to run"
			return m, nil
		}
		if !runAllArmed {
			m.filterManager.runAllArmed = true
			noun := "rules"
			if enabled == 1 {
				noun = "rule"
			}
			m.filterManager.status = fmt.Sprintf("press a again to run %d enabled %s on all cached mail outside Trash; any other key cancels", enabled, noun)
			return m, nil
		}
		m.filterManager.status = "running all rules on mail outside Trash…"
		return m, m.applyRulesCmd(m.runAllMailboxIDs(), false, 0)
	}
	return m, nil
}

// startFilterNew begins a new rule. With an AI provider set up it asks how to
// write it; without one there is only the form.
func (m Model) startFilterNew() Model {
	m.filterManager.editID = 0
	m.filterManager.status = ""
	if strings.TrimSpace(m.cfg.AI.Provider) == "" {
		return m.startFilterForm()
	}
	m.filterManager.choiceCursor = 0
	m.filterManager.mode = fmChoose
	return m
}

func (m Model) handleFilterChoose(key tea.KeyMsg) (tea.Model, tea.Cmd) {
	switch {
	case keyMatches(key, m.keys.Cancel):
		m.filterManager.mode = fmList
	case keyMatches(key, m.keys.Up), keyMatches(key, m.keys.Down):
		m.filterManager.choiceCursor = 1 - m.filterManager.choiceCursor
	case key.String() == "b":
		return m.startFilterForm(), nil
	case key.String() == "d":
		return m.startFilterDescribe(), nil
	case keyMatches(key, m.keys.Confirm):
		if m.filterManager.choiceCursor == 0 {
			return m.startFilterForm(), nil
		}
		return m.startFilterDescribe(), nil
	}
	return m, nil
}

func (m Model) filterChooseRows(width int, chrome managerChrome) []string {
	options := [][2]string{
		{"Build by hand", "choose fields, tags and folders from lists"},
		{"Describe in English", "the AI drafts the rule for you to review"},
	}
	labelW := max(1, width-2)
	rows := make([]string, 0, len(options))
	for i, o := range options {
		selected := i == m.filterManager.choiceCursor
		text := lipgloss.NewStyle().Background(chrome.baseBg).Foreground(chrome.text).Render(" " + o[0])
		hint := lipgloss.NewStyle().Background(chrome.baseBg).Foreground(chrome.muted).Render("  " + o[1])
		rows = append(rows, listRowHit(i, m.filterManager.choiceCursor, softRail(chrome, selected, chrome.baseBg)+padStyled(truncateStyled(text+hint, labelW, chrome.baseBg), labelW, chrome.baseBg)))
	}
	return rows
}

// startFilterDescribe begins a new rule written in English: the account is
// chosen first, since its folders and tags are what the description may name.
func (m Model) startFilterDescribe() Model {
	m.filterManager.mode = fmPickAccount
	m.filterManager.acctCursor = m.defaultAcctCursor()
	m.filterManager.status = ""
	m.filterManager.editID = 0
	return m
}

// acctOptionCount is the number of rows in the account picker: "All" + accounts.
func (m Model) acctOptionCount() int { return len(m.accounts) + 1 }

// defaultAcctCursor highlights the inferred account (selected mailbox's, else
// first) when the picker opens; index 0 is "All accounts".
func (m Model) defaultAcctCursor() int {
	want := m.filterScopeAccountID()
	for i, a := range m.accounts {
		if a.ID == want {
			return i + 1
		}
	}
	return 0
}

// acctCursorToID maps a picker cursor to an account ID (0 = all accounts).
func (m Model) acctCursorToID(cursor int) int64 {
	if cursor <= 0 || cursor > len(m.accounts) {
		return 0
	}
	return m.accounts[cursor-1].ID
}

// newFilterInput is the focused description box.
func newFilterInput() textinput.Model {
	in := textinput.New()
	in.Placeholder = "e.g. move newsletters from substack to Reading"
	in.Focus()
	// No fixed Width: it would pad the field with unstyled spaces that show the
	// terminal background through. lipgloss fills the row instead.
	return in
}

func (m Model) handleFilterPickAccount(key tea.KeyMsg) (tea.Model, tea.Cmd) {
	switch {
	case keyMatches(key, m.keys.Cancel):
		m.filterManager.mode = fmList
		return m, nil
	case keyMatches(key, m.keys.Up):
		if m.filterManager.acctCursor > 0 {
			m.filterManager.acctCursor--
		}
		return m, nil
	case keyMatches(key, m.keys.Down):
		if m.filterManager.acctCursor < m.acctOptionCount()-1 {
			m.filterManager.acctCursor++
		}
		return m, nil
	case keyMatches(key, m.keys.Confirm):
		m.filterManager.draftAcct = m.acctCursorToID(m.filterManager.acctCursor)
		m.filterManager.input = newFilterInput()
		m.filterManager.mode = fmInput
		m.filterManager.tags = tagComplete{}
		m.openFilterCompletion()
		return m, nil
	}
	return m, nil
}

// openFilterCompletion loads the tags and folders the description box can offer
// for the rule's account. Tags being created with the rule under review stay.
func (m *Model) openFilterCompletion() {
	choices := withNewTags(m.tagChoices(m.filterManager.draftAcct), m.filterManager.tags.choices)
	m.filterManager.tags = newTagComplete(choices)
	m.filterManager.tags.creatable = true
	m.filterManager.folders = newFolderComplete(m.folderChoices(m.filterManager.draftAcct))
}

// activeCompletion is the list showing under the description box, if any. A
// cursor is in one token, so at most one of the lists has matches.
func (f *filterManager) activeCompletion() *tagComplete {
	switch {
	case f.tags.visible():
		return &f.tags
	case f.folders.visible():
		return &f.folders
	}
	return nil
}

// refreshCompletion recomputes both lists for the box's text and cursor.
func (f *filterManager) refreshCompletion() {
	f.tags.refresh(f.input.Value(), f.input.Position())
	f.folders.refresh(f.input.Value(), f.input.Position())
}

func (m Model) handleFilterInput(key tea.KeyMsg) (tea.Model, tea.Cmd) {
	fm := &m.filterManager
	input := &fm.input
	list := fm.activeCompletion()
	switch {
	case keyMatches(key, m.keys.Cancel):
		if list != nil {
			list.dismissed = true
			return m, nil
		}
		fm.mode = fmList
		input.Blur()
		return m, nil
	// With a list open, only the raw arrow keys move in it: the Up/Down
	// bindings also include j and k, which are ordinary text here.
	case list != nil && (key.String() == "down" || key.String() == "ctrl+n"):
		list.move(1)
		return m, nil
	case list != nil && (key.String() == "up" || key.String() == "ctrl+p"):
		list.move(-1)
		return m, nil
	case list != nil && (key.Type == tea.KeyTab || keyMatches(key, m.keys.Confirm)):
		text, cursor := list.accept(input.Value())
		list.rememberNew()
		input.SetValue(text)
		input.SetCursor(cursor)
		fm.refreshCompletion()
		return m, nil
	case keyMatches(key, m.keys.Confirm):
		text := input.Value()
		if text == "" {
			return m, nil
		}
		fm.draftEn = text
		// draftAcct was chosen in the pick-account step; its folders validate the
		// move target and scope the saved rule (0 = all accounts).
		fm.status = "generating…"
		input.Blur()
		return m, m.generateFilterCmd(text, fm.draftAcct)
	default:
		var cmd tea.Cmd
		*input, cmd = input.Update(key)
		fm.refreshCompletion()
		return m, cmd
	}
}

func (m Model) handleFilterReview(key tea.KeyMsg) (tea.Model, tea.Cmd) {
	if m.filterManager.saving {
		return m, nil
	}
	switch {
	case keyMatches(key, m.keys.Cancel):
		m.filterManager.mode = fmList
		m.filterManager.status = "discarded"
		return m, nil
	case key.String() == "e":
		if m.filterManager.draftFromForm {
			m.filterManager.mode = fmForm
			m.filterManager.form.syncFocus()
			return m, nil
		}
		m.filterManager.input.Focus()
		m.filterManager.mode = fmInput
		m.openFilterCompletion()
		m.filterManager.refreshCompletion()
		return m, nil
	case key.String() == "f":
		m = m.loadRuleForm(m.filterManager.draft, m.filterManager.draftAcct, m.filterManager.draftEn)
		return m, m.scheduleFormCount()
	// ctrl+s saves here as it does in settings and the account manager; enter
	// stays as the plain confirm.
	case keyMatches(key, m.keys.Confirm), keyMatches(key, DefaultKeys.Save):
		return m.beginSaveDraftRule(filterSaveOnly)
	case key.String() == "r":
		return m.beginSaveDraftRule(filterSaveRunScope)
	case key.String() == "a":
		return m.beginSaveDraftRule(filterSaveRunAll)
	}
	return m, nil
}

// beginSaveDraftRule prepares a move rule's destination folders before the
// rule is persisted. Other action types retain the existing synchronous save.
func (m Model) beginSaveDraftRule(intent filterSaveIntent) (tea.Model, tea.Cmd) {
	if m.filterManager.draft.Action.Type == filter.ActionMove {
		m.filterManager.saving = true
		m.filterManager.status = "creating destination folder…"
		return m, m.prepareFilterFoldersCmd(intent)
	}
	return m.finishSaveDraftRule(intent)
}

func (m Model) finishSaveDraftRule(intent filterSaveIntent) (tea.Model, tea.Cmd) {
	id, err := m.saveDraftRule()
	if err != nil {
		return m, nil
	}
	m.filterManager.mode = fmList
	switch intent {
	case filterSaveRunScope:
		// Run the rule we just saved over the scope it was saved with, not
		// whatever the sidebar is pointing at.
		if saved := m.ruleByID(id); saved != nil {
			if ids := m.filterRunMailboxIDs(saved); len(ids) > 0 {
				m.filterManager.status = "saved, running…"
				return m, m.applyRulesCmd(ids, false, id)
			}
		}
		m.filterManager.status = "saved"
	case filterSaveRunAll:
		m.filterManager.status = "saved, running on mail outside Trash…"
		return m, m.applyRulesCmd(m.runAllMailboxIDs(), false, 0)
	default:
		m.filterManager.status = "saved"
	}
	return m, nil
}

// saveDraftRule persists the rule under review and returns its id. On failure it
// sets an error status and returns the error so callers do not falsely report
// "saved" or run a rule that was never stored.
func (m *Model) saveDraftRule() (int64, error) {
	if err := m.createRuleTag(); err != nil {
		m.filterManager.status = "save failed: " + err.Error()
		return 0, err
	}
	blob, err := json.Marshal(m.filterManager.draft)
	if err != nil {
		m.filterManager.status = "save failed: " + err.Error()
		return 0, err
	}
	rec := db.RuleRecord{
		AccountID: m.filterManager.draftAcct,
		Priority:  len(m.filterManager.rules),
		Enabled:   true,
		Name:      m.filterManager.draftEn,
		JSON:      string(blob),
	}
	if old := m.ruleByID(m.filterManager.editID); old != nil {
		rec.ID, rec.Priority, rec.Enabled = old.ID, old.Priority, old.Enabled
	}
	id, err := m.db.UpsertRule(rec)
	if err != nil {
		m.filterManager.status = "save failed: " + err.Error()
		return 0, err
	}
	m.filterManager.editID = 0
	if err := m.reloadFilterRules(); err != nil {
		m.filterManager.status = "reload failed: " + err.Error()
		return 0, err
	}
	return id, nil
}

// createRuleTag makes sure the tag the draft adds is defined in every account the
// rule covers, giving a new one its keyword. Names and colors already chosen for
// the keyword stay.
func (m *Model) createRuleTag() error {
	action := &m.filterManager.draft.Action
	if action.Type != filter.ActionTag {
		return nil
	}
	definitions, err := m.db.ListMailTags()
	if err != nil {
		return err
	}
	inScope := func(accountID int64) bool {
		return m.filterManager.draftAcct == 0 || accountID == m.filterManager.draftAcct
	}
	if action.Key == "" {
		action.Key = mailtag.KeywordFor(action.Target, func(keyword string) bool {
			return slices.ContainsFunc(definitions, func(d mailtag.Definition) bool {
				return inScope(d.AccountID) && strings.EqualFold(d.Keyword, keyword)
			})
		})
	}
	for _, account := range m.accounts {
		if !inScope(account.ID) || slices.ContainsFunc(definitions, func(d mailtag.Definition) bool {
			return d.AccountID == account.ID && strings.EqualFold(d.Keyword, action.Key)
		}) {
			continue
		}
		d := mailtag.Default(account.ID, action.Key)
		d.Name = action.Target
		if err := m.db.SaveMailTag(d); err != nil {
			return err
		}
	}
	m.reloadMailTags()
	return nil
}

// filterTagNotice explains what saving an add-tag rule does.
func (m Model) filterTagNotice() string {
	action := m.filterManager.draft.Action
	if action.Type != filter.ActionTag {
		return ""
	}
	notice := "The tag is saved on the mail server. Filters after this one still run on the same mail."
	if action.Key == "" {
		notice = fmt.Sprintf("Saving will create the tag %q. ", action.Target) + notice
	}
	return notice
}

func (m Model) reorderRule(delta int) Model {
	i := m.filterManager.cursor
	j := i + delta
	if i < 0 || i >= len(m.filterManager.rules) || j < 0 || j >= len(m.filterManager.rules) {
		return m
	}
	a := m.filterManager.rules[i]
	b := m.filterManager.rules[j]
	if err := m.db.SwapRulePriorities(a.ID, b.Priority, b.ID, a.Priority); err != nil {
		m.filterManager.status = "reorder failed: " + err.Error()
		return m
	}
	if err := m.reloadFilterRules(); err != nil {
		m.filterManager.status = "reload failed: " + err.Error()
		return m
	}
	m.filterManager.cursor = j
	m.filterManager.status = ""
	return m
}

func (m Model) ruleByID(id int64) *db.RuleRecord {
	for i := range m.filterManager.rules {
		if m.filterManager.rules[i].ID == id {
			return &m.filterManager.rules[i]
		}
	}
	return nil
}

func (m Model) selectedRule() *db.RuleRecord {
	if m.filterManager.cursor < 0 || m.filterManager.cursor >= len(m.filterManager.rules) {
		return nil
	}
	return &m.filterManager.rules[m.filterManager.cursor]
}

// runSelectedRule tests or applies the highlighted rule over its own account
// scope. Only that rule runs, so the reported match count answers the question
// the user asked ("what does *this* rule do?") rather than folding in every
// other enabled rule.
func (m Model) runSelectedRule(dryRun bool) (tea.Model, tea.Cmd) {
	rule := m.selectedRule()
	if rule == nil {
		m.filterManager.status = "no rule selected"
		return m, nil
	}
	if !rule.Enabled {
		m.filterManager.status = "rule is disabled — press space to enable"
		return m, nil
	}
	ids := m.filterRunMailboxIDs(rule)
	if len(ids) == 0 {
		m.filterManager.status = "no inbox found for this rule's accounts"
		return m, nil
	}
	if dryRun {
		m.filterManager.status = "testing…"
	} else {
		m.filterManager.status = "running…"
	}
	return m, m.applyRulesCmd(ids, dryRun, rule.ID)
}

// filterRunMailboxIDs returns the mailboxes a rule-triggered run ("t"/"r")
// covers. The scope comes from the rule itself — the account picked when it was
// created, or every account for an "All accounts" rule — not from whatever the
// sidebar happens to be pointing at.
//
// Within each in-scope account we run the inboxes only. That is what a filter
// means: it processes arriving mail. Sweeping every folder would drag messages
// back out of Sent, Archive, and Trash into the rule's target. "a" remains the
// deliberate escape hatch that covers the other folders too.
func (m Model) filterRunMailboxIDs(rule *db.RuleRecord) []int64 {
	if rule == nil {
		return nil
	}
	ids := make([]int64, 0, len(m.accounts))
	for _, mb := range m.mailboxes {
		if rule.AccountID != 0 && mb.AccountID != rule.AccountID {
			continue
		}
		if strings.EqualFold(mb.Name, "INBOX") {
			ids = append(ids, mb.ID)
		}
	}
	return ids
}

// runAllMailboxIDs returns the mailboxes "a" covers: every one except Trash,
// so mail the reader threw away stays there.
func (m Model) runAllMailboxIDs() []int64 {
	ids := make([]int64, 0, len(m.mailboxes))
	for _, mb := range m.mailboxes {
		if !db.InTrash(mb) {
			ids = append(ids, mb.ID)
		}
	}
	return ids
}

func (m Model) filterFolderCreationNotice() string {
	if m.filterManager.draft.Action.Type != filter.ActionMove {
		return ""
	}
	target := strings.TrimSpace(m.filterManager.draft.Action.Target)
	if target == "" {
		return ""
	}
	missing := false
	for _, account := range m.accounts {
		if m.filterManager.draftAcct != 0 && account.ID != m.filterManager.draftAcct {
			continue
		}
		found := false
		for _, mailbox := range m.mailboxes {
			if mailbox.AccountID == account.ID && (strings.EqualFold(mailbox.Name, target) || strings.EqualFold(mailbox.DisplayName, target)) {
				found = true
				break
			}
		}
		if !found {
			missing = true
			break
		}
	}
	if !missing {
		return ""
	}
	if m.filterManager.draftAcct == 0 {
		return "Saving will create folder " + target + " in all accounts."
	}
	return "Saving will create folder " + target + " in " + m.accountName(m.filterManager.draftAcct) + "."
}

// filterScopeAccountID picks the account whose folders are offered to the AI for
// "move" targets: the selected mailbox's account, else the default account,
// else the first one.
func (m Model) filterScopeAccountID() int64 {
	if mb := m.selectedMailbox(); mb != nil {
		return mb.AccountID
	}
	if acc, ok := m.defaultAccountRow(); ok {
		return acc.ID
	}
	if len(m.accounts) > 0 {
		return m.accounts[0].ID
	}
	return 0
}

func (m Model) renderFilterManager(width, height int, chrome managerChrome) string {
	// Build the footer first so the body can fill the remaining height exactly.
	// Two-line hint groups keep every shortcut visible (a single line would be
	// truncated) and give the modal a stable height.
	var actions string
	switch m.filterManager.mode {
	case fmPickAccount:
		actions = renderSoftHints(width, chrome, "enter", "choose", "esc", "back")
	case fmInput:
		if m.filterManager.activeCompletion() != nil {
			actions = renderSoftHints(width, chrome, "↑↓", "choose", "tab/enter", "insert", "esc", "close list")
		} else {
			actions = renderSoftHints(width, chrome, "enter", "generate", "esc", "back")
		}
	case fmChoose:
		actions = renderSoftHints(width, chrome, "enter", "choose", "b", "by hand", "d", "describe", "esc", "back")
	case fmRetList:
		actions = lipgloss.JoinVertical(lipgloss.Left,
			renderSoftHints(width, chrome, "n", "new", "e", "edit", "space", "on/off", "p", "preview/run", "esc", "close"),
			renderSoftHints(width, chrome, "l", "history", "d d", "delete", "tab", "filters"))
	case fmRetForm:
		if m.filterManager.ret.form.picker.visible() {
			actions = renderSoftHints(width, chrome, "↑↓", "choose", "tab/enter", "insert", "esc", "close list")
		} else {
			actions = renderSoftHints(width, chrome, "↑↓", "row", "←→", "change", "enter", "next", "^s", "save", "esc", "back")
		}
	case fmRetPreview:
		actions = renderSoftHints(width, chrome, "enter/y", "go ahead", "n/esc", "not yet")
	case fmRetLog:
		actions = renderSoftHints(width, chrome, "↑↓", "scroll", "esc", "back")
	case fmForm:
		if m.filterManager.form.picker.visible() {
			actions = renderSoftHints(width, chrome, "↑↓", "choose", "tab/enter", "insert", "esc", "close list")
		} else {
			actions = lipgloss.JoinVertical(lipgloss.Left,
				renderSoftHints(width, chrome, "tab", "next", "↑↓", "row", "←→", "change", "enter", "select"),
				renderSoftHints(width, chrome, "^d", "remove condition", "^s", "review", "esc", "back"))
		}
	case fmReview:
		more := renderSoftHints(width, chrome, "a", "run all", "e", "edit text", "f", "edit in form")
		if m.filterManager.draftFromForm {
			more = renderSoftHints(width, chrome, "a", "run all", "e", "edit")
		}
		actions = lipgloss.JoinVertical(lipgloss.Left,
			renderSoftHints(width, chrome, "^s/enter", "save", "r", "run", "esc", "discard"),
			more)
	default:
		if m.filterManager.runAllArmed {
			actions = lipgloss.JoinVertical(lipgloss.Left,
				renderSoftHints(width, chrome, "a", "run all rules now", "esc", "cancel"),
				renderSoftHints(width, chrome, "any other key", "cancel"))
			break
		}
		// renderSoftHints lowercases keys, so the shifted keys are spelled out.
		actions = lipgloss.JoinVertical(lipgloss.Left,
			renderSoftHints(width, chrome, "n", "new", "e", "edit", "space", "on/off", "t", "test", "esc", "close"),
			renderSoftHints(width, chrome, "r", "run", "a a", "run all", "shift+j/k", "reorder", "d d", "delete", "shift+e", "reword", "tab", "retention"))
	}

	// Reserve exactly one status line (blank when empty) so the modal never
	// changes height as status text appears/clears.
	statusText := m.filterManager.status
	if statusText == "" && !m.cfg.Display.FiltersEnabled {
		statusText = "Filters are paused: new mail is not filtered (Settings → Filters)."
	}
	status := lipgloss.NewStyle().Background(chrome.baseBg).Foreground(chrome.muted).Width(width).Padding(0, 2).
		Render(clampView(statusText, max(1, width-4), 1, chrome.baseBg))

	// Blank spacer at the top for breathing room (the title lives in the border).
	headerGap := lipgloss.NewStyle().Background(chrome.baseBg).Width(width).Render("")

	bodyH := max(1, height-lipgloss.Height(headerGap)-lipgloss.Height(actions)-1)

	var bodyLines []string
	switch m.filterManager.mode {
	case fmPickAccount:
		bodyLines = m.filterAccountRows(width, chrome)
	case fmInput:
		// Paint the input's prompt/text/placeholder/cursor with the modal
		// background; otherwise the textinput emits foreground-only styling and
		// the terminal background shows through behind the hint text.
		in := m.filterManager.input
		bg := lipgloss.NewStyle().Background(chrome.baseBg)
		in.PromptStyle = bg.Foreground(chrome.text)
		in.TextStyle = bg.Foreground(chrome.text)
		in.PlaceholderStyle = bg.Foreground(chrome.muted)
		in.Cursor.Style = bg
		in.Cursor.TextStyle = bg.Foreground(chrome.text)
		title := "Describe a filter in plain English:"
		if m.filterManager.editID != 0 {
			title = "Edit the filter, then press enter to rebuild the rule from it:"
		}
		bodyLines = wrapBodyBlock(title+"\n\n"+in.View(), width, chrome)
		if tc := m.filterManager.activeCompletion(); tc != nil {
			// The list sits right under the input, in place of the block's blank
			// bottom padding line.
			bodyLines = bodyLines[:len(bodyLines)-1]
			normal := lipgloss.NewStyle().Background(chrome.baseBg).Foreground(chrome.text)
			selected := lipgloss.NewStyle().Background(chrome.highlight).Foreground(chrome.highlightFg)
			gap := lipgloss.NewStyle().Background(chrome.baseBg).Render("  ")
			for _, row := range m.renderTagComplete(*tc, max(1, width-4), normal, selected) {
				bodyLines = append(bodyLines, gap+row+gap)
			}
		}
	case fmRetList:
		bodyLines = append([]string{m.filterTabsLine(width, chrome, true)}, m.retentionListRows(width, chrome)...)
	case fmRetForm:
		bodyLines = m.retentionFormLines(width, bodyH, chrome)
	case fmRetPreview:
		bodyLines = m.retentionPreviewLines(width, chrome)
	case fmRetLog:
		bodyLines = m.retentionLogLines(width, chrome)
	case fmForm:
		bodyLines = m.filterFormLines(width, bodyH, chrome)
	case fmChoose:
		bodyLines = m.filterChooseRows(width, chrome)
	case fmReview:
		heading := "Generated rule:"
		if m.filterManager.editID != 0 {
			heading = "Updated rule (saving replaces the old one):"
		}
		review := heading + "\n\n" + m.filterManager.draft.Summary()
		if notice := m.filterFolderCreationNotice(); notice != "" {
			review += "\n\n" + notice
		}
		if notice := m.filterTagNotice(); notice != "" {
			review += "\n\n" + notice
		}
		if m.filterManager.draft.WaitsForPluginTags() {
			review += "\n\nThis rule tests for a missing plugin tag, so on new mail it waits for plugins to run first when they run automatically."
		}
		if m.filterManager.draftFromForm {
			review += "\n\nName: " + m.filterManager.draftEn
		} else {
			review += "\n\nFrom: " + m.filterManager.draftEn
		}
		bodyLines = wrapBodyBlock(review, width, chrome)
	default:
		bodyLines = append([]string{m.filterTabsLine(width, chrome, false)}, m.filterListRows(width, chrome)...)
	}
	body := padBlock(bodyLines, bodyH, width, chrome.baseBg)
	if m.filterManager.mode == fmInput && bodyH > 3 {
		// A reminder pinned to the bottom of the body, under any open list.
		blurb := lipgloss.NewStyle().Background(chrome.baseBg).Foreground(chrome.muted).Width(width).Padding(0, 2).
			Render(clampView("Type # for a tag or ! for a folder. A new name creates one.", max(1, width-4), 1, chrome.baseBg))
		body = padBlock(bodyLines, bodyH-1, width, chrome.baseBg) + "\n" + blurb
	}

	return lipgloss.JoinVertical(lipgloss.Left, headerGap, body, status, actions)
}

// wrapBodyBlock renders a text block at the modal width with consistent bg and
// returns its lines (each padded to width).
func wrapBodyBlock(text string, width int, chrome managerChrome) []string {
	block := lipgloss.NewStyle().Background(chrome.baseBg).Foreground(chrome.text).Width(width).Padding(1, 2).
		Render(text)
	return strings.Split(clampView(block, width, lipgloss.Height(block), chrome.baseBg), "\n")
}

// padBlock clamps/pads a slice of lines to exactly h rows, each width wide with
// the modal background, so the body never leaves transparent gaps.
func padBlock(lines []string, h, width int, bg lipgloss.Color) string {
	blank := lipgloss.NewStyle().Background(bg).Width(width).Render("")
	if len(lines) > h {
		lines = lines[:h]
	}
	out := make([]string, 0, h)
	out = append(out, lines...)
	for len(out) < h {
		out = append(out, blank)
	}
	return strings.Join(out, "\n")
}

func (m Model) filterListRows(width int, chrome managerChrome) []string {
	if len(m.filterManager.rules) == 0 {
		return []string{lipgloss.NewStyle().Background(chrome.baseBg).Foreground(chrome.muted).Width(width).Padding(0, 2).
			Render(clampView("No filters yet. Press n to build one by hand or describe it in English.", max(1, width-4), 1, chrome.baseBg))}
	}
	labelW := max(1, width-2) // minus the 2-cell rail
	rows := make([]string, 0, len(m.filterManager.rules))
	for i, rec := range m.filterManager.rules {
		selected := i == m.filterManager.cursor
		mark := "○ "
		if rec.Enabled {
			mark = "● "
		}
		scope := "[all]"
		if rec.AccountID != 0 {
			scope = "[" + m.accountName(rec.AccountID) + "]"
		}
		fg := chrome.text
		if !rec.Enabled {
			fg = chrome.muted // dim disabled rules; the ○ glyph also signals off
		}
		cell := lipgloss.NewStyle().Background(chrome.baseBg).Foreground(fg).Render(" " + truncate(mark+scope+" "+ruleLabel(rec), max(1, labelW-1)))
		rows = append(rows, listRowHit(i, m.filterManager.cursor, softRail(chrome, selected, chrome.baseBg)+padStyled(cell, labelW, chrome.baseBg)))
	}
	return rows
}

func (m Model) filterAccountRows(width int, chrome managerChrome) []string {
	labels := make([]string, 0, m.acctOptionCount())
	labels = append(labels, "All accounts")
	for _, a := range m.accounts {
		labels = append(labels, a.Name)
	}
	labelW := max(1, width-2) // minus the 2-cell rail
	rows := make([]string, 0, len(labels))
	for i, label := range labels {
		selected := i == m.filterManager.acctCursor
		cell := lipgloss.NewStyle().Background(chrome.baseBg).Foreground(chrome.text).Render(" " + truncate("Apply to: "+label, max(1, labelW-1)))
		rows = append(rows, listRowHit(i, m.filterManager.acctCursor, softRail(chrome, selected, chrome.baseBg)+padStyled(cell, labelW, chrome.baseBg)))
	}
	return rows
}

func ruleLabel(rec db.RuleRecord) string {
	var r filter.Rule
	if err := json.Unmarshal([]byte(rec.JSON), &r); err == nil {
		return r.Summary()
	}
	if rec.Name != "" {
		return rec.Name
	}
	return "(invalid rule)"
}

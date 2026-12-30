package ui

import (
	"context"
	"fmt"
	"strings"
	"time"

	"github.com/charmbracelet/bubbles/textinput"
	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"

	"github.com/allisonhere/tidemail/internal/config"
	"github.com/allisonhere/tidemail/internal/db"
	imapClient "github.com/allisonhere/tidemail/internal/imap"
	"github.com/allisonhere/tidemail/internal/retention"
)

// Retention in the filter manager: a second list beside the filters, for
// policies that move mail out of a folder once it is old. A policy never
// deletes; it moves, and the user decides what happens to it there.

// retentionTickEvery is how often the scheduler looks for a policy that is due.
const retentionTickEvery = 2 * time.Minute

// retentionFirstTick delays the first look so startup is not also a sweep.
const retentionFirstTick = 45 * time.Second

// retHitPrefix marks a clickable form row: "retform:<row>".
const retHitPrefix = "retform:"

type retentionUI struct {
	policies  []db.RetentionPolicy
	cursor    int
	armed     int64 // the policy a first press of delete is waiting on
	form      retentionForm
	editID    int64
	preview   retentionPreview
	runs      []db.RetentionRun
	logOffset int
}

type retRowKind int

const (
	retAcct retRowKind = iota
	retSource
	retAge
	retAction
	retTarget
	retStarred
	retUnread
	retSave
)

type retentionForm struct {
	acct    int // index into m.accounts
	source  textinput.Model
	age     textinput.Model
	target  textinput.Model
	action  int // 0 Trash, 1 Archive, 2 a folder
	starred bool
	unread  bool
	row     int
	picker  tagComplete
	choices []tagChoice
}

var retActions = []struct{ kind, label string }{
	{db.RetentionTrash, "Move to Trash"},
	{db.RetentionArchive, "Move to Archive"},
	{db.RetentionMove, "Move to a folder"},
}

type retPhase int

const (
	retLoading retPhase = iota
	retReady
	retRunning
	retDone
	retFailed
)

type retentionPreview struct {
	policy db.RetentionPolicy
	phase  retPhase
	pv     retention.Preview
	result retention.Result
	err    string
}

type retentionPreviewMsg struct {
	policyID int64
	pv       retention.Preview
	err      error
}

type retentionRunMsg struct {
	policy    db.RetentionPolicy
	res       retention.Result
	err       error
	scheduled bool
}

type retentionTickMsg struct{}

func retentionTickCmd(after time.Duration) tea.Cmd {
	return tea.Tick(after, func(time.Time) tea.Msg { return retentionTickMsg{} })
}

// ── Policies in words ─────────────────────────────────────────────────────────

func (m Model) retentionLine(p db.RetentionPolicy) string {
	s := retention.Describe(p)
	var keeps []string
	if p.ProtectStarred {
		keeps = append(keeps, "starred")
	}
	if p.ProtectUnread {
		keeps = append(keeps, "unread")
	}
	if len(keeps) > 0 {
		s += " · keeps " + strings.Join(keeps, ", ")
	}
	switch {
	case !p.Confirmed:
		s += " · waiting for you to preview it"
	case !p.LastRun.IsZero():
		s += " · ran " + m.formatTime(p.LastRun)
	}
	return s
}

func (m Model) retentionScope(p db.RetentionPolicy) string {
	return "[" + m.accountName(p.AccountID) + "]"
}

func mailboxLabel(mb db.Mailbox) string {
	if mb.DisplayName != "" {
		return mb.DisplayName
	}
	return mb.Name
}

// ── Loading ───────────────────────────────────────────────────────────────────

func (m *Model) loadRetention() {
	r := &m.filterManager.ret
	r.policies = nil
	if m.db == nil {
		return
	}
	if policies, err := m.db.ListRetentionPolicies(); err == nil {
		r.policies = policies
	}
	r.cursor = min(max(r.cursor, 0), max(0, len(r.policies)-1))
}

func (m Model) startRetentionList() Model {
	m.loadRetention()
	m.filterManager.status = ""
	m.filterManager.mode = fmRetList
	return m
}

func (m Model) selectedRetention() *db.RetentionPolicy {
	r := m.filterManager.ret
	if r.cursor < 0 || r.cursor >= len(r.policies) {
		return nil
	}
	return &m.filterManager.ret.policies[r.cursor]
}

// ── The list ──────────────────────────────────────────────────────────────────

func (m Model) handleRetentionList(key tea.KeyMsg) (tea.Model, tea.Cmd) {
	r := &m.filterManager.ret
	armed := r.armed
	r.armed = 0
	if armed != 0 && !keyMatches(key, DefaultKeys.Delete) {
		m.filterManager.status = ""
	}
	switch {
	case keyMatches(key, m.keys.Cancel):
		m.overlay = overlayNone
		if m.filterManager.origin == overlaySettings {
			m.overlay = overlaySettings
			m.loadSettingsFilters()
		}
		return m, nil
	case key.Type == tea.KeyTab:
		m.filterManager.status = ""
		m.filterManager.mode = fmList
		return m, nil
	case keyMatches(key, m.keys.Up):
		r.cursor = max(0, r.cursor-1)
	case keyMatches(key, m.keys.Down):
		r.cursor = min(len(r.policies)-1, r.cursor+1)
		r.cursor = max(0, r.cursor)
	case key.String() == "n":
		return m.startRetentionForm(db.RetentionPolicy{}), nil
	case key.String() == "e":
		if p := m.selectedRetention(); p != nil {
			return m.startRetentionForm(*p), nil
		}
	case keyMatches(key, DefaultKeys.Space):
		if p := m.selectedRetention(); p != nil {
			if err := m.db.SetRetentionEnabled(p.ID, !p.Enabled); err != nil {
				m.filterManager.status = "update failed: " + err.Error()
				return m, nil
			}
			m.loadRetention()
			m.filterManager.status = ""
		}
	case key.String() == "p" || key.String() == "r":
		if p := m.selectedRetention(); p != nil {
			return m.openRetentionPreview(*p)
		}
	case key.String() == "l":
		m.loadRetentionLog()
		m.filterManager.mode = fmRetLog
	case keyMatches(key, DefaultKeys.Delete):
		if p := m.selectedRetention(); p != nil {
			if armed != p.ID {
				r.armed = p.ID
				m.filterManager.status = "press d again to delete this policy (its history stays); any other key cancels"
				return m, nil
			}
			if err := m.db.DeleteRetentionPolicy(p.ID); err != nil {
				m.filterManager.status = "delete failed: " + err.Error()
				return m, nil
			}
			m.loadRetention()
			m.filterManager.status = ""
		}
	}
	return m, nil
}

func (m Model) retentionListRows(width int, chrome managerChrome) []string {
	r := m.filterManager.ret
	if len(r.policies) == 0 {
		text := "No retention policies yet. A policy moves mail out of a folder once it is older than a number of days, for example Alerts → Trash after 2 weeks. It never deletes mail. Press n to make one."
		block := lipgloss.NewStyle().Background(chrome.baseBg).Foreground(chrome.muted).Width(width).Padding(0, 2).Render(text)
		return strings.Split(clampView(block, width, lipgloss.Height(block), chrome.baseBg), "\n")
	}
	labelW := max(1, width-2)
	rows := make([]string, 0, len(r.policies))
	for i, p := range r.policies {
		mark := "○ "
		if p.Enabled {
			mark = "● "
		}
		fg := chrome.text
		if !p.Enabled {
			fg = chrome.muted
		}
		cell := lipgloss.NewStyle().Background(chrome.baseBg).Foreground(fg).Render(" " + truncate(mark+m.retentionScope(p)+" "+m.retentionLine(p), max(1, labelW-1)))
		rows = append(rows, listRowHit(i, r.cursor, softRail(chrome, i == r.cursor, chrome.baseBg)+padStyled(cell, labelW, chrome.baseBg)))
	}
	return rows
}

// filterTabsLine is the Filters | Retention switch above both lists.
func (m Model) filterTabsLine(width int, chrome managerChrome, onRetention bool) string {
	on := lipgloss.NewStyle().Background(chrome.highlight).Foreground(chrome.highlightFg).Bold(true)
	off := lipgloss.NewStyle().Background(chrome.baseBg).Foreground(chrome.muted)
	gap := lipgloss.NewStyle().Background(chrome.baseBg).Render("  ")
	filters, ret := off.Render(" Filters "), off.Render(" Retention ")
	if onRetention {
		ret = on.Render(" Retention ")
	} else {
		filters = on.Render(" Filters ")
	}
	hint := off.Render("  tab switches")
	return padStyled(gap+filters+gap+ret+hint, width, chrome.baseBg)
}

// ── The form ──────────────────────────────────────────────────────────────────

func (f *retentionForm) rows() []retRowKind {
	rows := []retRowKind{retAcct, retSource, retAge, retAction}
	if retActions[f.action].kind == db.RetentionMove {
		rows = append(rows, retTarget)
	}
	return append(rows, retStarred, retUnread, retSave)
}

func (f *retentionForm) current() retRowKind {
	rows := f.rows()
	f.row = min(max(f.row, 0), len(rows)-1)
	return rows[f.row]
}

func (f *retentionForm) activeInput() *textinput.Model {
	switch f.current() {
	case retSource:
		return &f.source
	case retAge:
		return &f.age
	case retTarget:
		return &f.target
	}
	return nil
}

func (f *retentionForm) syncFocus() {
	f.source.Blur()
	f.age.Blur()
	f.target.Blur()
	f.picker = tagComplete{}
	in := f.activeInput()
	if in == nil {
		return
	}
	in.Focus()
	if k := f.current(); k == retSource || k == retTarget {
		f.picker = newBareComplete(f.choices)
		f.picker.refresh(in.Value(), in.Position())
	}
}

func (f *retentionForm) moveRow(delta int) {
	f.current()
	f.row = min(max(f.row+delta, 0), len(f.rows())-1)
	f.syncFocus()
}

func (m Model) retentionAccountID(f retentionForm) int64 {
	if f.acct < 0 || f.acct >= len(m.accounts) {
		return 0
	}
	return m.accounts[f.acct].ID
}

func (m *Model) refreshRetentionChoices() {
	f := &m.filterManager.ret.form
	f.choices = m.folderChoices(m.retentionAccountID(*f))
}

// startRetentionForm opens the form for a new policy (zero value) or to edit one.
func (m Model) startRetentionForm(p db.RetentionPolicy) Model {
	f := retentionForm{
		source:  newFormInput("folder to clear out"),
		age:     newFormInput("14d, 4w, 6m"),
		target:  newFormInput("folder to move mail to"),
		starred: true,
		unread:  true,
	}
	f.acct = max(0, m.defaultAcctCursor()-1)
	if p.ID != 0 {
		for i, a := range m.accounts {
			if a.ID == p.AccountID {
				f.acct = i
			}
		}
		f.source.SetValue(p.Mailbox)
		f.age.SetValue(retention.PolicyAge(p).String())
		for i, a := range retActions {
			if a.kind == p.Action {
				f.action = i
			}
		}
		f.target.SetValue(p.Target)
		f.starred, f.unread = p.ProtectStarred, p.ProtectUnread
	}
	m.filterManager.ret.form = f
	m.filterManager.ret.editID = p.ID
	m.refreshRetentionChoices()
	m.filterManager.ret.form.syncFocus()
	m.filterManager.status = ""
	m.filterManager.mode = fmRetForm
	return m
}

func (m *Model) cycleRetentionCell(delta int) {
	f := &m.filterManager.ret.form
	wrap := func(i, n int) int { return ((i+delta)%n + n) % n }
	switch f.current() {
	case retAcct:
		if len(m.accounts) > 0 {
			f.acct = wrap(f.acct, len(m.accounts))
			m.refreshRetentionChoices()
		}
	case retAction:
		f.action = wrap(f.action, len(retActions))
	case retStarred:
		f.starred = !f.starred
	case retUnread:
		f.unread = !f.unread
	}
	f.current()
	f.syncFocus()
}

// retentionFolder finds the folder the user typed or picked, by name or display
// name. Retention only acts on folders that exist.
func (m Model) retentionFolder(accountID int64, typed string) (db.Mailbox, error) {
	typed = strings.TrimSpace(typed)
	if typed == "" {
		return db.Mailbox{}, fmt.Errorf("choose a folder")
	}
	mailboxes, err := m.db.ListMailboxes(accountID)
	if err != nil {
		return db.Mailbox{}, err
	}
	for _, mb := range mailboxes {
		if strings.EqualFold(mb.Name, typed) || strings.EqualFold(mb.DisplayName, typed) {
			return mb, nil
		}
	}
	return db.Mailbox{}, fmt.Errorf("folder %q was not found in this account", typed)
}

// retentionPolicyFromForm checks the form and builds the policy it describes.
func (m Model) retentionPolicyFromForm() (db.RetentionPolicy, error) {
	f := m.filterManager.ret.form
	accountID := m.retentionAccountID(f)
	if accountID == 0 {
		return db.RetentionPolicy{}, fmt.Errorf("choose an account")
	}
	source, err := m.retentionFolder(accountID, f.source.Value())
	if err != nil {
		return db.RetentionPolicy{}, err
	}
	age, err := retention.ParseAge(f.age.Value())
	if err != nil {
		return db.RetentionPolicy{}, err
	}
	p := db.RetentionPolicy{
		ID: m.filterManager.ret.editID, AccountID: accountID, Mailbox: source.Name,
		Action: retActions[f.action].kind, ProtectStarred: f.starred, ProtectUnread: f.unread, Enabled: true,
	}
	age.Set(&p)
	if p.Action == db.RetentionMove {
		target, err := m.retentionFolder(accountID, f.target.Value())
		if err != nil {
			return db.RetentionPolicy{}, err
		}
		p.Target = target.Name
	}
	if old := m.retentionByID(p.ID); old != nil {
		p.Enabled = old.Enabled
	}
	if _, err := retention.Resolve(m.db, p); err != nil {
		return db.RetentionPolicy{}, err
	}
	return p, nil
}

func (m Model) retentionByID(id int64) *db.RetentionPolicy {
	for i := range m.filterManager.ret.policies {
		if m.filterManager.ret.policies[i].ID == id {
			return &m.filterManager.ret.policies[i]
		}
	}
	return nil
}

// saveRetentionForm stores the policy and goes straight to its preview: a new
// or changed policy has to be seen working before it runs on its own.
func (m Model) saveRetentionForm() (tea.Model, tea.Cmd) {
	p, err := m.retentionPolicyFromForm()
	if err != nil {
		m.filterManager.status = "cannot save yet: " + err.Error()
		return m, nil
	}
	id, err := m.db.UpsertRetentionPolicy(p)
	if err != nil {
		m.filterManager.status = "save failed: " + err.Error()
		return m, nil
	}
	m.loadRetention()
	m.filterManager.ret.editID = 0
	saved := m.retentionByID(id)
	if saved == nil {
		m.filterManager.mode = fmRetList
		return m, nil
	}
	return m.openRetentionPreview(*saved)
}

func (m Model) handleRetentionForm(key tea.KeyMsg) (tea.Model, tea.Cmd) {
	f := &m.filterManager.ret.form
	m.filterManager.status = ""
	f.current()
	in := f.activeInput()
	list := &f.picker
	row := f.current()
	switch {
	case keyMatches(key, m.keys.Cancel):
		if list.visible() {
			list.dismissed = true
			return m, nil
		}
		m.filterManager.mode = fmRetList
		return m, nil
	case keyMatches(key, DefaultKeys.Save):
		return m.saveRetentionForm()
	case list.visible() && (key.String() == "down" || key.String() == "ctrl+n"):
		list.move(1)
	case list.visible() && (key.String() == "up" || key.String() == "ctrl+p"):
		list.move(-1)
	case list.visible() && (key.Type == tea.KeyTab || keyMatches(key, m.keys.Confirm)):
		text, cursor := list.accept(in.Value())
		in.SetValue(text)
		in.SetCursor(cursor)
		list.refresh(in.Value(), in.Position())
	case key.Type == tea.KeyUp || key.String() == "ctrl+p":
		f.moveRow(-1)
	case key.Type == tea.KeyDown || key.String() == "ctrl+n" || key.Type == tea.KeyTab:
		f.moveRow(1)
	case key.Type == tea.KeyShiftTab:
		f.moveRow(-1)
	case in == nil && key.Type == tea.KeyLeft:
		m.cycleRetentionCell(-1)
	case in == nil && (key.Type == tea.KeyRight || key.Type == tea.KeySpace):
		m.cycleRetentionCell(1)
	case keyMatches(key, m.keys.Confirm):
		switch {
		case in != nil:
			f.moveRow(1)
		case row == retSave:
			return m.saveRetentionForm()
		default:
			m.cycleRetentionCell(1)
		}
	default:
		if in != nil {
			*in, _ = in.Update(key)
			f.picker.refresh(in.Value(), in.Position())
		}
	}
	return m, nil
}

func (m Model) clickRetentionRow(id string) (tea.Model, tea.Cmd) {
	var row int
	if _, err := fmt.Sscanf(strings.TrimPrefix(id, retHitPrefix), "%d", &row); err != nil || m.filterManager.mode != fmRetForm {
		return m, nil
	}
	f := &m.filterManager.ret.form
	if f.row == row && f.activeInput() == nil {
		switch f.current() {
		case retSave:
			return m.saveRetentionForm()
		default:
			m.cycleRetentionCell(1)
		}
		return m, nil
	}
	f.row = row
	f.current()
	f.syncFocus()
	return m, nil
}

func (m Model) retentionFormLines(width, height int, chrome managerChrome) []string {
	f := m.filterManager.ret.form
	f.current()
	bg := chrome.baseBg
	base := lipgloss.NewStyle().Background(bg).Foreground(chrome.text)
	muted := lipgloss.NewStyle().Background(bg).Foreground(chrome.muted)
	focus := lipgloss.NewStyle().Background(chrome.highlight).Foreground(chrome.highlightFg).Bold(true)
	open, shut := "‹ ", " ›"
	if chrome.plainUI {
		open, shut = "< ", " >"
	}
	const labelW = 13
	restW := max(1, width-2-labelW)
	line := func(i int, label, rest string) string {
		return softRail(chrome, f.row == i, bg) + padStyled(muted.Render(padRight(label, labelW))+rest, max(1, width-2), bg)
	}
	hit := func(i int, s string) string { return markHit(fmt.Sprintf("%s%d", retHitPrefix, i), s) }
	choice := func(i int, text string) string {
		s := base.Render(open + text + shut)
		if f.row == i {
			s = focus.Render(open + text + shut)
		}
		return hit(i, padStyled(s, restW, bg))
	}
	textCell := func(i int, in textinput.Model) string {
		return hit(i, renderTextInput(in, restW, f.row == i, false, chrome))
	}
	toggle := func(i int, on bool, text string) string {
		box := "[ ] "
		if on {
			box = "[x] "
		}
		s := base.Render(box + text)
		if f.row == i {
			s = focus.Render(box + text)
		}
		return hit(i, padStyled(s, restW, bg))
	}

	account := "(no accounts)"
	if f.acct < len(m.accounts) {
		account = m.accounts[f.acct].Name
	}
	var lines []string
	focusLine, pickerLines := 0, 0
	for i, k := range f.rows() {
		if i == f.row {
			focusLine = len(lines)
		}
		switch k {
		case retAcct:
			lines = append(lines, line(i, "Account", choice(i, account)))
		case retSource:
			lines = append(lines, line(i, "Folder", textCell(i, f.source)))
		case retAge:
			text := textCell(i, f.age)
			lines = append(lines, line(i, "Older than", text))
		case retAction:
			lines = append(lines, line(i, "Then", choice(i, retActions[f.action].label)))
		case retTarget:
			lines = append(lines, line(i, "Destination", textCell(i, f.target)))
		case retStarred:
			lines = append(lines, line(i, "Keep", toggle(i, f.starred, "starred mail where it is")))
		case retUnread:
			lines = append(lines, line(i, "", toggle(i, f.unread, "unread mail where it is")))
		case retSave:
			style := base
			if f.row == i {
				style = focus
			}
			lines = append(lines, line(i, "", hit(i, style.Render("Save and preview ▸"))))
		}
		if i == f.row && f.picker.visible() {
			selected := lipgloss.NewStyle().Background(chrome.highlight).Foreground(chrome.highlightFg)
			indent := base.Render(strings.Repeat(" ", 2+labelW))
			for _, row := range m.renderTagComplete(f.picker, restW, base, selected) {
				lines = append(lines, indent+row)
				pickerLines++
			}
		}
	}

	notes := m.retentionFormNotes(width, chrome)
	room := max(1, height-len(notes))
	blank := lipgloss.NewStyle().Background(bg).Width(width).Render("")
	if len(lines) <= room {
		lines = append(lines, blank)
		lines = append(lines, notes...)
		for len(lines) < height {
			lines = append(lines, blank)
		}
		return lines[:height]
	}
	start := min(max(0, focusLine+1+pickerLines-room), len(lines)-room)
	return append(lines[start:start+room], notes...)
}

// retentionFormNotes explains the form's choices in plain words under it.
func (m Model) retentionFormNotes(width int, chrome managerChrome) []string {
	f := m.filterManager.ret.form
	muted := lipgloss.NewStyle().Background(chrome.baseBg).Foreground(chrome.muted)
	row := func(s string) string {
		return padStyled(muted.Render("  "+truncate(s, max(1, width-4))), width, chrome.baseBg)
	}
	notes := []string{row(strings.Repeat("─", max(1, width-4)))}
	if age, err := retention.ParseAge(f.age.Value()); err == nil {
		cutoff := retention.CutoffDate(retention.Cutoff(time.Now(), age))
		notes = append(notes, row(fmt.Sprintf("Mail received more than %s ago (before %s, by today's date) moves; it is measured from the day the server received it.", age.Words(), cutoff)))
	} else {
		notes = append(notes, row("Age: "+err.Error()))
	}
	notes = append(notes, row("Nothing is deleted. A new policy runs only after you preview it and agree."))
	return notes
}

// ── Preview and run ───────────────────────────────────────────────────────────

func (m Model) retentionAccountConfig(accountID int64) (config.AccountConfig, error) {
	acc, err := m.db.GetAccount(accountID)
	if err != nil {
		return config.AccountConfig{}, err
	}
	return m.accountConfigFor(acc)
}

// retentionMailDo runs fn with the policy's IMAP session, or with no session
// for an account that has no server.
func retentionMailDo(ctx context.Context, sessions *imapClient.SessionPool, acfg config.AccountConfig, fn func(retention.Mail) error) error {
	if acfg.IMAPHost == "" || sessions == nil {
		return fn(nil)
	}
	return sessions.Do(ctx, acfg, func(client *imapClient.Client) error { return fn(client) })
}

func (m *Model) retentionCheckCmd(p db.RetentionPolicy) tea.Cmd {
	database, sessions := m.db, m.sessions
	acfg, err := m.retentionAccountConfig(p.AccountID)
	if err != nil {
		return func() tea.Msg { return retentionPreviewMsg{policyID: p.ID, err: err} }
	}
	return func() tea.Msg {
		ctx, cancel := context.WithTimeout(context.Background(), 2*time.Minute)
		defer cancel()
		var pv retention.Preview
		err := retentionMailDo(ctx, sessions, acfg, func(mail retention.Mail) error {
			var e error
			pv, e = retention.Check(ctx, database, mail, p, time.Now())
			return e
		})
		return retentionPreviewMsg{policyID: p.ID, pv: pv, err: err}
	}
}

func (m *Model) retentionRunCmd(p db.RetentionPolicy, limit int, scheduled bool) tea.Cmd {
	database, sessions := m.db, m.sessions
	acfg, err := m.retentionAccountConfig(p.AccountID)
	if err != nil {
		return func() tea.Msg { return retentionRunMsg{policy: p, err: err, scheduled: scheduled} }
	}
	return func() tea.Msg {
		ctx, cancel := context.WithTimeout(context.Background(), 10*time.Minute)
		defer cancel()
		var res retention.Result
		err := retentionMailDo(ctx, sessions, acfg, func(mail retention.Mail) error {
			var e error
			res, e = retention.Run(ctx, database, mail, p, time.Now(), limit)
			return e
		})
		return retentionRunMsg{policy: p, res: res, err: err, scheduled: scheduled}
	}
}

func (m Model) openRetentionPreview(p db.RetentionPolicy) (tea.Model, tea.Cmd) {
	m.filterManager.ret.preview = retentionPreview{policy: p, phase: retLoading}
	m.filterManager.mode = fmRetPreview
	m.filterManager.status = ""
	return m, m.retentionCheckCmd(p)
}

func (m Model) handleRetentionPreviewMsg(msg retentionPreviewMsg) (tea.Model, tea.Cmd) {
	pr := &m.filterManager.ret.preview
	if m.filterManager.mode != fmRetPreview || pr.policy.ID != msg.policyID || pr.phase != retLoading {
		return m, nil
	}
	if msg.err != nil {
		pr.phase, pr.err = retFailed, msg.err.Error()
		return m, nil
	}
	pr.phase, pr.pv = retReady, msg.pv
	return m, nil
}

func (m Model) handleRetentionPreview(key tea.KeyMsg) (tea.Model, tea.Cmd) {
	pr := &m.filterManager.ret.preview
	back := func() (tea.Model, tea.Cmd) {
		m.loadRetention()
		m.filterManager.mode = fmRetList
		return m, nil
	}
	switch pr.phase {
	case retRunning:
		return m, nil
	case retReady:
		switch {
		case key.String() == "y" || keyMatches(key, m.keys.Confirm):
			// Agreeing is what lets the policy run on its own from now on.
			if err := m.db.ConfirmRetentionPolicy(pr.policy.ID); err != nil {
				pr.phase, pr.err = retFailed, err.Error()
				return m, nil
			}
			pr.policy.Confirmed = true
			if pr.pv.Eligible == 0 {
				pr.phase = retDone
				return m, nil
			}
			pr.phase = retRunning
			m.retentionBusy = true
			return m, m.retentionRunCmd(pr.policy, retention.ManualCap, false)
		case key.String() == "n" || keyMatches(key, m.keys.Cancel):
			return back()
		}
	default:
		if keyMatches(key, m.keys.Cancel) || keyMatches(key, m.keys.Confirm) {
			return back()
		}
	}
	return m, nil
}

func (m Model) handleRetentionRun(msg retentionRunMsg) (tea.Model, tea.Cmd) {
	m.retentionBusy = false
	cmds := []tea.Cmd{}
	if msg.res.Moved > 0 {
		cmds = append(cmds, m.loadAccountsCmd())
	}
	if msg.scheduled {
		switch {
		case msg.err != nil:
			m.setStatus("retention: "+msg.err.Error(), true)
			cmds = append(cmds, m.clearStatusCmd())
		case msg.res.Moved > 0:
			m.setStatus(fmt.Sprintf("retention: moved %d from %s", msg.res.Moved, msg.policy.Mailbox), false)
			cmds = append(cmds, m.clearStatusCmd())
		}
		return m, tea.Batch(cmds...)
	}
	pr := &m.filterManager.ret.preview
	if m.filterManager.mode == fmRetPreview && pr.policy.ID == msg.policy.ID {
		pr.result = msg.res
		if msg.err != nil {
			pr.phase, pr.err = retFailed, msg.err.Error()
		} else {
			pr.phase = retDone
		}
	}
	return m, tea.Batch(cmds...)
}

func (m Model) retentionPreviewLines(width int, chrome managerChrome) []string {
	pr := m.filterManager.ret.preview
	title := m.retentionScope(pr.policy) + " " + retention.Describe(pr.policy)
	var b strings.Builder
	b.WriteString(title + "\n\n")
	age := retention.PolicyAge(pr.policy).Words()
	switch pr.phase {
	case retLoading:
		b.WriteString("Counting on the server…")
	case retReady:
		pv := pr.pv
		fmt.Fprintf(&b, "%d messages in %s are older than %s (received before %s).\n", pv.Total, mailboxLabel(pv.Source), age, retention.CutoffDate(pv.Cutoff))
		if pv.Protected > 0 {
			fmt.Fprintf(&b, "%d are starred or unread, so they stay.\n", pv.Protected)
		}
		if pv.Eligible == 0 {
			b.WriteString("\nNothing to move right now.\n")
			b.WriteString("\nenter or y  start this policy anyway; it runs on its own every few hours\nn or esc    not yet")
			break
		}
		fmt.Fprintf(&b, "\n%d would move to %s.\n", pv.Eligible, mailboxLabel(pv.Target))
		if pv.Eligible > retention.ScheduledCap {
			fmt.Fprintf(&b, "Automatic runs move at most %d at a time; this one moves up to %d.\n", retention.ScheduledCap, retention.ManualCap)
		}
		if strings.EqualFold(pv.Source.Name, "INBOX") {
			b.WriteString("\nThis is your inbox.\n")
		}
		b.WriteString("\nenter or y  move them now, and let this policy run on its own\nn or esc    not yet: the policy stays paused until you agree")
	case retRunning:
		b.WriteString("Moving mail…")
	case retDone:
		if pr.result.Moved == 0 {
			b.WriteString("This policy is on. Nothing needed moving.")
		} else {
			fmt.Fprintf(&b, "Moved %d. This policy is on and runs on its own.", pr.result.Moved)
			if pr.result.More {
				b.WriteString(" More is waiting; it moves in the next runs.")
			}
		}
		b.WriteString("\n\nesc  back")
	case retFailed:
		b.WriteString("It did not work: " + pr.err)
		if pr.result.Moved > 0 {
			fmt.Fprintf(&b, "\n%d were moved before it stopped.", pr.result.Moved)
		}
		b.WriteString("\n\nesc  back")
	}
	return wrapBodyBlock(b.String(), width, chrome)
}

// ── History ───────────────────────────────────────────────────────────────────

func (m *Model) loadRetentionLog() {
	r := &m.filterManager.ret
	r.runs, r.logOffset = nil, 0
	if m.db == nil {
		return
	}
	if runs, err := m.db.ListRetentionRuns(200); err == nil {
		r.runs = runs
	}
}

func (m Model) handleRetentionLog(key tea.KeyMsg) (tea.Model, tea.Cmd) {
	r := &m.filterManager.ret
	switch {
	case keyMatches(key, m.keys.Cancel):
		m.filterManager.mode = fmRetList
	case keyMatches(key, m.keys.Up):
		r.logOffset = max(0, r.logOffset-1)
	case keyMatches(key, m.keys.Down):
		r.logOffset = min(max(0, len(r.runs)-1), r.logOffset+1)
	}
	return m, nil
}

func (m Model) retentionLogLines(width int, chrome managerChrome) []string {
	r := m.filterManager.ret
	if len(r.runs) == 0 {
		block := lipgloss.NewStyle().Background(chrome.baseBg).Foreground(chrome.muted).Width(width).Padding(0, 2).Render("Nothing has run yet.")
		return strings.Split(clampView(block, width, lipgloss.Height(block), chrome.baseBg), "\n")
	}
	var lines []string
	for _, run := range r.runs[min(r.logOffset, len(r.runs)):] {
		fg := chrome.text
		text := fmt.Sprintf("%s  %s  moved %d", m.formatTime(run.RanAt), run.Summary, run.Moved)
		if run.Protected > 0 {
			text += fmt.Sprintf(", kept %d", run.Protected)
		}
		if run.More {
			text += ", more waiting"
		}
		if run.Error != "" {
			fg = chrome.errorFg
			text += " — " + run.Error
		}
		cell := lipgloss.NewStyle().Background(chrome.baseBg).Foreground(fg).Render("  " + truncate(text, max(1, width-4)))
		lines = append(lines, padStyled(cell, width, chrome.baseBg))
	}
	return lines
}

// ── The scheduler ─────────────────────────────────────────────────────────────

// handleRetentionTick runs at most one due policy, then looks again later. A
// policy runs on its own only after the user previewed and confirmed it.
func (m Model) handleRetentionTick() (tea.Model, tea.Cmd) {
	next := m.backgroundBuilder(func() tea.Cmd { return retentionTickCmd(retentionTickEvery) })
	if m.db == nil || !m.cfg.Display.RetentionEnabled || m.retentionBusy {
		return m, next
	}
	policies, err := m.db.ListRetentionPolicies()
	if err != nil {
		return m, next
	}
	now := time.Now()
	for _, p := range policies {
		if !retention.Due(p, now) {
			continue
		}
		if cmd := m.retentionRunCmd(p, retention.ScheduledCap, true); cmd != nil {
			m.retentionBusy = true
			return m, tea.Batch(next, cmd)
		}
	}
	return m, next
}

package ui

import (
	"strings"
	"testing"
	"time"

	"github.com/allisonhere/tidemail/internal/config"
	"github.com/allisonhere/tidemail/internal/db"
	"github.com/allisonhere/tidemail/internal/retention"
	tea "github.com/charmbracelet/bubbletea"
)

// retentionModel has account A (no server, so retention works on its cache)
// with an Alerts folder holding old and recent mail, and a Trash.
func retentionModel(t *testing.T) (Model, *db.DB, int64, int64) {
	t.Helper()
	t.Setenv("XDG_DATA_HOME", t.TempDir())
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	database, err := db.Open()
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { database.Close() })
	acc, _ := database.AddAccount("", "A", "")
	database.UpsertMailbox(db.Mailbox{AccountID: acc, Name: "INBOX", Delimiter: "/"})
	alerts, _ := database.UpsertMailbox(db.Mailbox{AccountID: acc, Name: "Alerts", Delimiter: "/"})
	trash, _ := database.UpsertMailbox(db.Mailbox{AccountID: acc, Name: "Trash", Delimiter: "/"})
	old := time.Now().AddDate(0, 0, -60)
	database.UpsertMessage(db.Message{MailboxID: alerts, UID: 1, Subject: "old", Date: old, Read: true})
	database.UpsertMessage(db.Message{MailboxID: alerts, UID: 2, Subject: "old unread", Date: old})
	database.UpsertMessage(db.Message{MailboxID: alerts, UID: 3, Subject: "new", Date: time.Now(), Read: true})

	cfg := config.DefaultConfig()
	cfg.Accounts = []config.AccountConfig{{Name: "A"}}
	m := NewModel(database, cfg, "dev", false)
	next, _ := m.Update(AccountsLoadedMsg{
		Accounts:  []db.Account{{ID: acc, Name: "A"}},
		Mailboxes: mustListMailboxes(t, database, acc),
	})
	m = next.(Model)
	m.filterManager = m.newFilterManager()
	m.overlay = overlayFilterManager
	return m, database, alerts, trash
}

func retKey(m Model, msg tea.KeyMsg) (Model, tea.Cmd) {
	next, cmd := m.Update(msg)
	return next.(Model), cmd
}

func deliverMsg(t *testing.T, m Model, cmd tea.Cmd) Model {
	t.Helper()
	if cmd == nil {
		t.Fatal("expected a command")
	}
	next, _ := m.Update(cmd())
	return next.(Model)
}

func TestTabSwitchesBetweenFiltersAndRetention(t *testing.T) {
	m, _, _, _ := retentionModel(t)
	chrome := newManagerChrome(78, m.styles.Theme, m.styles.PlainUI)
	if view := m.renderFilterManager(78, 24, chrome); !strings.Contains(view, "Retention") || !strings.Contains(view, "Filters") {
		t.Fatalf("tabs missing:\n%s", view)
	}
	m, _ = retKey(m, tea.KeyMsg{Type: tea.KeyTab})
	if m.filterManager.mode != fmRetList {
		t.Fatalf("mode = %v, want the retention list", m.filterManager.mode)
	}
	if view := m.renderFilterManager(78, 24, chrome); !strings.Contains(view, "never deletes mail") {
		t.Fatalf("empty retention list should explain itself:\n%s", view)
	}
	m, _ = retKey(m, tea.KeyMsg{Type: tea.KeyTab})
	if m.filterManager.mode != fmList {
		t.Fatalf("mode = %v, want back on the filters", m.filterManager.mode)
	}
}

func TestMakingAPolicyPreviewsThenMovesOnAgreement(t *testing.T) {
	m, database, alerts, trash := retentionModel(t)
	m, _ = retKey(m, tea.KeyMsg{Type: tea.KeyTab})
	m, _ = retKey(m, tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'n'}})
	if m.filterManager.mode != fmRetForm {
		t.Fatalf("mode = %v, want the form", m.filterManager.mode)
	}

	m.filterManager.ret.form.row = 1 // folder
	m.filterManager.ret.form.syncFocus()
	m = typeRunes(t, m, "Alerts")
	m.filterManager.ret.form.row = 2 // age
	m.filterManager.ret.form.syncFocus()
	m = typeRunes(t, m, "2w")
	m, cmd := retKey(m, tea.KeyMsg{Type: tea.KeyCtrlS})

	if m.filterManager.mode != fmRetPreview || m.filterManager.ret.preview.phase != retLoading {
		t.Fatalf("mode %v, phase %v; want a preview loading (status %q)", m.filterManager.mode, m.filterManager.ret.preview.phase, m.filterManager.status)
	}
	policies, _ := database.ListRetentionPolicies()
	if len(policies) != 1 || policies[0].Days != 14 || policies[0].Mailbox != "Alerts" || policies[0].Confirmed || !policies[0].ProtectUnread {
		t.Fatalf("saved = %+v, want an unconfirmed 14-day policy that protects unread", policies)
	}

	m = deliverMsg(t, m, cmd) // the count arrives
	pr := m.filterManager.ret.preview
	if pr.phase != retReady || pr.pv.Total != 2 || pr.pv.Eligible != 1 || pr.pv.Protected != 1 {
		t.Fatalf("preview = %+v", pr)
	}
	chrome := newManagerChrome(78, m.styles.Theme, m.styles.PlainUI)
	view := m.renderFilterManager(78, 24, chrome)
	// Issue #216: the preview names the exact day, to check against server tools.
	cutoff := retention.CutoffDate(retention.Cutoff(time.Now(), retention.Age{Days: 14}))
	for _, want := range []string{"older than 2 weeks", "(received before " + cutoff + ")", "1 are starred or unread, so they stay", "1 would move to Trash"} {
		if !strings.Contains(view, want) {
			t.Errorf("preview missing %q:\n%s", want, view)
		}
	}
	// Nothing has moved yet.
	if inTrash, _ := database.ListMessages(trash); len(inTrash) != 0 {
		t.Fatal("previewing must not move anything")
	}

	m, cmd = retKey(m, tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'y'}})
	if !m.retentionBusy {
		t.Fatal("a run in flight should block the scheduler")
	}
	m = deliverMsg(t, m, cmd)
	if m.retentionBusy || m.filterManager.ret.preview.phase != retDone || m.filterManager.ret.preview.result.Moved != 1 {
		t.Fatalf("busy %v, preview %+v", m.retentionBusy, m.filterManager.ret.preview)
	}
	if inTrash, _ := database.ListMessages(trash); len(inTrash) != 1 || inTrash[0].Subject != "old" {
		t.Fatalf("Trash = %+v, want only the old read message", inTrash)
	}
	if left, _ := database.ListMessages(alerts); len(left) != 2 {
		t.Fatalf("%d left in Alerts, want the unread and the new one", len(left))
	}
	policies, _ = database.ListRetentionPolicies()
	if !policies[0].Confirmed || policies[0].LastRun.IsZero() {
		t.Fatalf("agreeing should confirm and stamp the policy: %+v", policies[0])
	}
}

func TestPolicyFormRefusesWhatCannotRun(t *testing.T) {
	m, database, _, _ := retentionModel(t)
	m = m.startRetentionForm(db.RetentionPolicy{})
	set := func(row int, text string) {
		f := &m.filterManager.ret.form
		f.row = row
		f.syncFocus()
		f.activeInput().SetValue(text)
	}
	set(1, "Nowhere")
	set(2, "2w")
	if _, err := m.retentionPolicyFromForm(); err == nil || !strings.Contains(err.Error(), "not found") {
		t.Fatalf("err = %v, want a missing-folder error", err)
	}
	set(1, "Alerts")
	set(2, "soon")
	if _, err := m.retentionPolicyFromForm(); err == nil {
		t.Fatal("a bad age must be refused")
	}
	set(2, "2w")
	m.filterManager.ret.form.action = 2 // move to a folder
	m.filterManager.ret.form.row = 4
	m.filterManager.ret.form.syncFocus()
	m.filterManager.ret.form.activeInput().SetValue("Alerts")
	if _, err := m.retentionPolicyFromForm(); err == nil {
		t.Fatal("moving a folder into itself must be refused")
	}
	m.filterManager.ret.form.activeInput().SetValue("Trash")
	p, err := m.retentionPolicyFromForm()
	if err != nil || p.Action != db.RetentionMove || p.Target != "Trash" {
		t.Fatalf("policy = %+v, %v", p, err)
	}
	if left, _ := database.ListRetentionPolicies(); len(left) != 0 {
		t.Fatal("building the policy must not save it")
	}
}

func TestSchedulerRunsOnlyConfirmedPoliciesAndHonorsTheSwitch(t *testing.T) {
	m, database, _, _ := retentionModel(t)
	acc := m.accounts[0].ID
	id, err := database.UpsertRetentionPolicy(db.RetentionPolicy{AccountID: acc, Mailbox: "Alerts", Days: 14, Action: db.RetentionTrash, ProtectStarred: true, ProtectUnread: true, Enabled: true})
	if err != nil {
		t.Fatal(err)
	}

	tick := func(m Model) Model {
		next, _ := m.handleRetentionTick()
		return next.(Model)
	}
	if tick(m).retentionBusy {
		t.Fatal("a policy nobody has previewed must never run on its own")
	}
	database.ConfirmRetentionPolicy(id) //nolint:errcheck
	if !tick(m).retentionBusy {
		t.Fatal("a confirmed policy that has never run is due")
	}
	paused := m
	paused.cfg.Display.RetentionEnabled = false
	if tick(paused).retentionBusy {
		t.Fatal("the switch must pause policies")
	}
	busy := m
	busy.retentionBusy = true
	if next, _ := busy.handleRetentionTick(); !next.(Model).retentionBusy {
		t.Fatal("a run already in flight stays in flight")
	}
}

func TestScheduledRunReportsInTheStatusLine(t *testing.T) {
	m, database, _, trash := retentionModel(t)
	acc := m.accounts[0].ID
	p := db.RetentionPolicy{AccountID: acc, Mailbox: "Alerts", Days: 14, Action: db.RetentionTrash, ProtectStarred: true, ProtectUnread: true, Enabled: true, Confirmed: true}
	p.ID, _ = database.UpsertRetentionPolicy(p)
	database.ConfirmRetentionPolicy(p.ID) //nolint:errcheck
	cmd := m.retentionRunCmd(p, 500, true)
	m.retentionBusy = true
	m = deliverMsg(t, m, cmd)
	if m.retentionBusy {
		t.Fatal("the run finished; the scheduler should be free")
	}
	if inTrash, _ := database.ListMessages(trash); len(inTrash) != 1 {
		t.Fatalf("Trash has %d, want 1", len(inTrash))
	}
	runs, _ := database.ListRetentionRuns(5)
	if len(runs) != 1 || runs[0].Moved != 1 {
		t.Fatalf("history = %+v", runs)
	}
}

func TestRetentionListKeysAndDeleteConfirmation(t *testing.T) {
	m, database, _, _ := retentionModel(t)
	acc := m.accounts[0].ID
	id, _ := database.UpsertRetentionPolicy(db.RetentionPolicy{AccountID: acc, Mailbox: "Alerts", Days: 14, Action: db.RetentionTrash, Enabled: true})
	m = m.startRetentionList()

	chrome := newManagerChrome(78, m.styles.Theme, m.styles.PlainUI)
	if view := m.renderFilterManager(78, 24, chrome); !strings.Contains(view, "Alerts → Trash after 2w") || !strings.Contains(view, "waiting for you to preview it") {
		t.Fatalf("list should describe the policy and say it is waiting:\n%s", view)
	}

	m, _ = retKey(m, tea.KeyMsg{Type: tea.KeySpace})
	if ps, _ := database.ListRetentionPolicies(); ps[0].Enabled {
		t.Fatal("space should switch the policy off")
	}
	m, _ = retKey(m, tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'d'}})
	if ps, _ := database.ListRetentionPolicies(); len(ps) != 1 {
		t.Fatal("one press must not delete")
	}
	m, _ = retKey(m, tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'d'}})
	if ps, _ := database.ListRetentionPolicies(); len(ps) != 0 {
		t.Fatalf("the second press should delete policy %d", id)
	}

	// History.
	database.RecordRetentionRun(db.RetentionRun{Summary: "Alerts → Trash after 2w", RanAt: time.Now(), Moved: 4, Protected: 1, Error: "server said no"}) //nolint:errcheck
	m, _ = retKey(m, tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'l'}})
	if m.filterManager.mode != fmRetLog {
		t.Fatalf("mode = %v, want the history", m.filterManager.mode)
	}
	if view := m.renderFilterManager(78, 24, chrome); !strings.Contains(view, "moved 4, kept 1") || !strings.Contains(view, "server said no") {
		t.Fatalf("history not drawn:\n%s", view)
	}
}

func TestSettingsRetentionGroup(t *testing.T) {
	m, database, _, _ := retentionModel(t)
	acc := m.accounts[0].ID
	database.UpsertRetentionPolicy(db.RetentionPolicy{AccountID: acc, Mailbox: "Alerts", Days: 14, Action: db.RetentionTrash, Enabled: true}) //nolint:errcheck
	m.settings = newSettings(m.cfg, settingsUpdateState{})
	m.loadSettingsFilters()
	m.settings.setActiveSection(ssFilters)
	text := filtersSettingsText(t, m.settings)
	for _, want := range []string{"Retention", "Run retention policies", "Alerts → Trash after 2w", "Manage retention", "New policy", "never deletes"} {
		if !strings.Contains(text, want) {
			t.Errorf("section missing %q:\n%s", want, text)
		}
	}

	s := newSettings(config.DefaultConfig(), settingsUpdateState{})
	s.setActiveSection(ssFilters)
	s.setFocusedPane(settingsPaneDetail)
	s.setFocusedField(sfRetentionEnabled)
	next, _, _ := s.Update(tea.KeyMsg{Type: tea.KeyEnter}, DefaultKeys)
	if next.retentionEnabled || next.ApplyTo(config.DefaultConfig()).Display.RetentionEnabled {
		t.Fatal("enter should switch retention off and save that")
	}

	m.overlay = overlaySettings
	opened, _ := m.openFiltersFromSettings(settingsActionOpenRetention)
	if got := opened.(Model); got.filterManager.mode != fmRetList || got.filterManager.origin != overlaySettings {
		t.Fatalf("manage opened mode %v", got.filterManager.mode)
	}
	opened, _ = m.openFiltersFromSettings(settingsActionNewRetention)
	if got := opened.(Model).filterManager.mode; got != fmRetForm {
		t.Fatalf("new opened mode %v, want the form", got)
	}
}

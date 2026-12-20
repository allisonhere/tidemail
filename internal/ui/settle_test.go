package ui

import (
	"strings"
	"sync/atomic"
	"testing"
	"time"

	tea "github.com/charmbracelet/bubbletea"

	"github.com/allisonhere/tidemail/internal/appearance"
	"github.com/allisonhere/tidemail/internal/config"
	"github.com/allisonhere/tidemail/internal/db"
	"github.com/allisonhere/tidemail/internal/notify"
)

// backgroundStartMsg marks a long-lived command for settle. In tests the
// model's background policy returns it instead of running the wrapped command.
type backgroundStartMsg struct{ cmd tea.Cmd }

// withSettleBackground gives the model a policy that marks long-lived
// commands so settle skips them. The policy lives in the model copy, not in a
// package global, so parallel tests stay isolated.
func withBackgroundPolicy(m Model, policy func(tea.Cmd) tea.Cmd) Model {
	m.backgroundPolicy = policy
	m.settings.backgroundPolicy = policy
	m.accountManager.backgroundPolicy = policy
	return m
}

func withSettleBackground(m Model) Model {
	return withBackgroundPolicy(m, func(cmd tea.Cmd) tea.Cmd {
		return func() tea.Msg { return backgroundStartMsg{cmd: cmd} }
	})
}

func withCountingBackground(m Model) (Model, *int) {
	calls := new(int)
	return withBackgroundPolicy(m, func(cmd tea.Cmd) tea.Cmd {
		(*calls)++
		return func() tea.Msg { return backgroundStartMsg{cmd: cmd} }
	}), calls
}

func TestSettleRejectsUnmarkedModel(t *testing.T) {
	m := NewModel(nil, config.DefaultConfig(), "dev", true)
	if _, err := settleModel(m, nil); err == nil || !strings.Contains(err.Error(), "withSettleBackground") {
		t.Fatalf("settleModel(unmarked) error = %v, want actionable error", err)
	}
}

func TestSettleSkipsBackgroundCommand(t *testing.T) {
	m := withSettleBackground(NewModel(nil, config.DefaultConfig(), "dev", true))
	m.statusMsg = "busy"
	var called atomic.Bool
	background := m.backgroundCommand(func() tea.Msg {
		called.Store(true)
		return StatusClearMsg{Generation: m.statusGeneration}
	})
	essential := func() tea.Msg { return StatusClearMsg{Generation: m.statusGeneration} }
	batch := func() tea.Msg { return tea.BatchMsg{background, essential} }

	next, err := settleModel(m, batch)
	if err != nil {
		t.Fatal(err)
	}
	if called.Load() {
		t.Fatal("settle executed a command marked as background")
	}
	if next.statusMsg != "" {
		t.Fatalf("essential command in the same batch was not applied: status = %q", next.statusMsg)
	}
}

func TestSettleWaitsForSlowEssentialCommand(t *testing.T) {
	m := withSettleBackground(NewModel(nil, config.DefaultConfig(), "dev", true))
	m.statusMsg = "busy"
	gen := m.statusGeneration
	slow := func() tea.Msg {
		time.Sleep(250 * time.Millisecond)
		return StatusClearMsg{Generation: gen}
	}

	next, err := settleModel(m, slow)
	if err != nil {
		t.Fatal(err)
	}
	if next.statusMsg != "" {
		t.Fatalf("slow essential command was dropped: status = %q", next.statusMsg)
	}
}

func TestBackgroundCommandsAreMarked(t *testing.T) {
	m := withSettleBackground(NewModel(nil, config.DefaultConfig(), "dev", true))
	m.styles.PlainUI = false
	m.cfg.Display.SyncDrafts = true
	if cmd := m.ensureSpinner(); cmd == nil {
		t.Fatal("spinner did not start")
	} else {
		assertBackgroundStart(t, "spinner", cmd)
	}
	m.pendingReads = map[int64]pendingRead{0: {Token: 1}}
	if cmd := m.ensureReadAnimation(); cmd == nil {
		t.Fatal("read animation did not start")
	} else {
		assertBackgroundStart(t, "read animation", cmd)
	}

	fade := m.startPillFade(m.pill(alertWarn))
	fadeTick := m.pillFadeTick(pillFadeTickMsg{Generation: m.pillFadeGeneration})
	checks := map[string]tea.Cmd{
		"clear status":   m.clearStatusCmd(),
		"draft push":     m.scheduleDraftPush(7, false),
		"form count":     m.scheduleFormCount(),
		"pill fade":      fade,
		"pill fade tick": fadeTick,
	}
	for name, cmd := range checks {
		assertBackgroundStart(t, name, cmd)
	}

	s := newSettings(config.DefaultConfig(), settingsUpdateState{})
	s.backgroundPolicy = m.backgroundPolicy
	s.setActiveSection(ssAbout)
	msg := s.decorativePulseCmd()()
	batch, ok := msg.(tea.BatchMsg)
	if !ok || len(batch) != 2 {
		t.Fatalf("decorative pulse = %T %v, want 2-command batch", msg, msg)
	}
	for _, cmd := range batch {
		assertBackgroundStart(t, "settings pulse", cmd)
	}
}

func TestBackgroundBuilderRunsOnlyInProduction(t *testing.T) {
	marked := withSettleBackground(NewModel(nil, config.DefaultConfig(), "dev", true))
	built := false
	skip := marked.backgroundBuilder(func() tea.Cmd {
		built = true
		return func() tea.Msg { return nil }
	})
	if built {
		t.Fatal("marked model constructed a background command")
	}
	assertBackgroundStart(t, "builder skip", skip)

	plain := NewModel(nil, config.DefaultConfig(), "dev", true)
	raw := plain.backgroundBuilder(func() tea.Cmd {
		built = true
		return func() tea.Msg { return StatusClearMsg{} }
	})
	if !built || raw == nil {
		t.Fatal("production model did not build the background command")
	}
	if _, ok := raw().(StatusClearMsg); !ok {
		t.Fatalf("production builder returned %T, want StatusClearMsg", raw())
	}
}

func TestApplyBackgroundPolicy(t *testing.T) {
	raw := func() tea.Msg { return StatusClearMsg{} }
	if got := applyBackgroundPolicy(nil, raw); got == nil {
		t.Fatal("production policy dropped a command")
	} else if _, ok := got().(StatusClearMsg); !ok {
		t.Fatalf("production policy changed message to %T", got())
	}
	if got := applyBackgroundPolicy(nil, nil); got != nil {
		t.Fatal("production policy invented a command for nil input")
	}
	mark := func(tea.Cmd) tea.Cmd {
		return func() tea.Msg { return backgroundStartMsg{} }
	}
	if got := applyBackgroundPolicy(mark, nil); got != nil {
		t.Fatal("marked policy invented a command for nil input")
	}
	if got := applyBackgroundPolicy(mark, raw); got == nil {
		t.Fatal("marked policy dropped a command")
	} else if _, ok := got().(backgroundStartMsg); !ok {
		t.Fatalf("marked policy returned %T, want backgroundStartMsg", got())
	}
}

func TestApplyBackgroundBuilder(t *testing.T) {
	if got := applyBackgroundBuilder(nil, nil); got != nil {
		t.Fatal("shared builder invented a command for nil build")
	}
	mark := func(tea.Cmd) tea.Cmd {
		return func() tea.Msg { return backgroundStartMsg{} }
	}
	if got := applyBackgroundBuilder(mark, nil); got != nil {
		t.Fatal("shared builder invented a command for nil build with policy")
	}
	built := false
	raw := applyBackgroundBuilder(nil, func() tea.Cmd {
		built = true
		return func() tea.Msg { return StatusClearMsg{} }
	})
	if !built || raw == nil {
		t.Fatal("production shared builder did not run build")
	}
	if _, ok := raw().(StatusClearMsg); !ok {
		t.Fatalf("production shared builder returned %T, want StatusClearMsg", raw())
	}
	built = false
	skipped := applyBackgroundBuilder(mark, func() tea.Cmd {
		built = true
		return func() tea.Msg { return nil }
	})
	if built {
		t.Fatal("marked shared builder ran build")
	}
	assertBackgroundStart(t, "shared builder", skipped)
}

func TestModelSettingsPanelCarriesBackgroundPolicy(t *testing.T) {
	marked := withSettleBackground(NewModel(nil, config.DefaultConfig(), "dev", true))
	markedSettings := marked.newSettingsPanel()
	if markedSettings.backgroundPolicy == nil {
		t.Fatal("newSettingsPanel dropped the model background policy")
	}
	built := false
	cmd := markedSettings.backgroundBuilder(func() tea.Cmd {
		built = true
		return func() tea.Msg { return nil }
	})
	if built {
		t.Fatal("marked settings panel ran background build")
	}
	assertBackgroundStart(t, "settings panel builder", cmd)

	plain := NewModel(nil, config.DefaultConfig(), "dev", true)
	plainSettings := plain.newSettingsPanel()
	if plainSettings.backgroundPolicy != nil {
		t.Fatal("production newSettingsPanel invented a background policy")
	}
	built = false
	cmd = plainSettings.backgroundBuilder(func() tea.Cmd {
		built = true
		return func() tea.Msg { return StatusClearMsg{} }
	})
	if !built || cmd == nil {
		t.Fatal("production settings panel did not run background build")
	}
	if _, ok := cmd().(StatusClearMsg); !ok {
		t.Fatalf("production settings panel builder returned %T, want StatusClearMsg", cmd())
	}
}

func TestBackgroundBuilderNilAndSettingsBranches(t *testing.T) {
	marked := withSettleBackground(NewModel(nil, config.DefaultConfig(), "dev", true))
	plain := NewModel(nil, config.DefaultConfig(), "dev", true)
	if marked.backgroundBuilder(nil) != nil || plain.backgroundBuilder(nil) != nil {
		t.Fatal("backgroundBuilder(nil) was not nil")
	}
	if plain.backgroundCommand(nil) != nil || marked.backgroundCommand(nil) != nil {
		t.Fatal("backgroundCommand(nil) was not nil")
	}

	s := Settings{}
	built := false
	if got := s.backgroundBuilder(nil); got != nil {
		t.Fatal("Settings.backgroundBuilder(nil) was not nil")
	}
	if got := s.backgroundBuilder(func() tea.Cmd {
		built = true
		return func() tea.Msg { return nil }
	}); got == nil || !built {
		t.Fatal("production Settings.backgroundBuilder did not run build")
	}
	s.backgroundPolicy = marked.backgroundPolicy
	built = false
	got := s.backgroundBuilder(func() tea.Cmd {
		built = true
		return func() tea.Msg { return nil }
	})
	if built {
		t.Fatal("marked Settings.backgroundBuilder ran build")
	}
	assertBackgroundStart(t, "settings builder", got)

	am := AccountManager{backgroundPolicy: marked.backgroundPolicy, oauthCtx: t.Context()}
	assertBackgroundStart(t, "device token poll", am.pollDeviceTokenCmd(nil))
}

func TestInitMarksOptionalBackgroundCommands(t *testing.T) {
	baseCalls := countInitPolicyCalls(t, NewModel(nil, config.DefaultConfig(), "dev", true))

	omarchyCfg := config.DefaultConfig()
	omarchyCfg.Theme = ThemeNameMatchOmarchy
	if got := countInitPolicyCalls(t, NewModel(nil, omarchyCfg, "dev", true)); got != baseCalls+1 {
		t.Fatalf("omarchy Init wraps = %d, want %d", got, baseCalls+1)
	}

	updating := NewModel(nil, omarchyCfg, "dev", true)
	updating.updateState = updateStateDownloading
	if got := countInitPolicyCalls(t, updating); got != baseCalls+2 {
		t.Fatalf("omarchy+downloading Init wraps = %d, want %d", got, baseCalls+2)
	}

	stubSystemScheme(t, appearance.Dark)
	wantSystem := baseCalls
	if systemAppearanceSupported() {
		wantSystem++
	}
	if got := countInitPolicyCalls(t, NewModel(nil, systemConfig(), "dev", true)); got != wantSystem {
		t.Fatalf("match-system Init wraps = %d, want %d", got, wantSystem)
	}
}

func TestInitIncludesSupportNudgeBackgroundCommand(t *testing.T) {
	database, err := db.OpenPath(t.TempDir() + "/mail.db")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = database.Close() })
	m := NewModel(database, config.DefaultConfig(), "dev", true)
	m.initialLoading = false
	m.cfg.Display.Notifications = false
	m.cfg.Display.SupportReminder = true
	m = withSettleBackground(m)
	cmd := m.Init()
	if got := backgroundStartCount(t, cmd); got != 3 {
		t.Fatalf("Init background markers = %d, want 3 (resume, retention, support nudge)", got)
	}
}

func TestResumeGapAndThemeWatchersAreMarked(t *testing.T) {
	now := time.Date(2026, 1, 1, 12, 0, 0, 0, time.UTC)
	m, calls := withCountingBackground(NewModel(nil, config.DefaultConfig(), "dev", true))
	m.lastResumeTick = now.Add(-time.Hour)
	_, cmd := m.handleResumeTick(resumeTickMsg{at: now})
	if *calls != 1 {
		t.Fatalf("resume gap background wraps = %d, want 1", *calls)
	}
	if got := backgroundStartCount(t, cmd); got != 1 {
		t.Fatalf("resume gap background markers = %d, want 1", got)
	}

	omarchyCfg := config.Config{Theme: ThemeNameMatchOmarchy, Display: config.DefaultConfig().Display}
	om := withSettleBackground(NewModel(nil, omarchyCfg, "dev", true))
	om.omarchySig = omarchySignature()
	_, cmd = om.handleOmarchyThemeTick(omarchyThemeTickMsg{Generation: om.omarchyWatchGeneration})
	assertBackgroundStart(t, "unchanged omarchy tick", cmd)

	stubSystemScheme(t, appearance.Dark)
	sys := withSettleBackground(NewModel(nil, systemConfig(), "dev", true))
	assertBackgroundStart(t, "system watcher", sys.startSystemWatchIfNeeded())
}

func TestMoreBackgroundCommandsAreMarked(t *testing.T) {
	t.Run("keyring unlock notice", func(t *testing.T) {
		m, calls := withCountingBackground(NewModel(nil, config.DefaultConfig(), "dev", true))
		batch, ok := m.afterKeyringUnlock(func() tea.Msg { return nil })().(tea.BatchMsg)
		if !ok || len(batch) != 2 {
			t.Fatalf("afterKeyringUnlock = %v, want 2-command batch", batch)
		}
		if *calls != 1 {
			t.Fatalf("keyring unlock background wraps = %d, want 1", *calls)
		}
		assertBackgroundStart(t, "keyring notice", batch[1])
	})

	t.Run("destructive undo", func(t *testing.T) {
		f := newUndoTestFixture(t, 1)
		m, calls := withCountingBackground(f.model)
		cmd := m.scheduleDelete(f.messages)
		if cmd == nil || *calls != 2 {
			t.Fatalf("scheduleDelete cmd=%v wraps=%d, want cmd and 2 wraps", cmd, *calls)
		}
		if got := backgroundStartCount(t, cmd); got != 2 {
			t.Fatalf("destructive undo background markers = %d, want 2", got)
		}
	})

	t.Run("snooze timer", func(t *testing.T) {
		m, calls := withCountingBackground(NewModel(nil, config.DefaultConfig(), "dev", true))
		_, cmd := m.handleSnoozeMsg(snoozeLoadedMsg{Next: time.Now().Add(time.Hour), HasNext: true})
		if cmd == nil || *calls != 1 {
			t.Fatalf("snooze timer cmd=%v wraps=%d, want cmd and 1 wrap", cmd, *calls)
		}
		if got := backgroundStartCount(t, cmd); got != 1 {
			t.Fatalf("snooze timer background markers = %d, want 1", got)
		}
	})

	t.Run("next sync", func(t *testing.T) {
		cfg := config.DefaultConfig()
		cfg.Accounts = []config.AccountConfig{{Name: "Poll", SyncMinutes: 5}}
		m, calls := withCountingBackground(NewModel(nil, cfg, "dev", true))
		m.accounts = []db.Account{{ID: 1, Name: "Poll"}}
		cmd := m.scheduleNextSync(1)
		if cmd == nil || *calls != 1 {
			t.Fatalf("scheduleNextSync cmd=%v wraps=%d, want cmd and 1 wrap", cmd, *calls)
		}
		assertBackgroundStart(t, "next sync", cmd)
	})

	t.Run("folder settle", func(t *testing.T) {
		m, calls := withCountingBackground(NewModel(nil, config.DefaultConfig(), "dev", true))
		m.mailboxes = []db.Mailbox{{ID: 1, Name: "INBOX"}}
		m.sidebarRows = []sidebarRow{{kind: rowKindMailbox, mailboxID: 1}}
		m.sidebarCursor = 0
		t.Cleanup(m.cancelFolderSettle)
		cmd := m.scheduleFolderSettle()
		if cmd == nil || *calls != 1 {
			t.Fatalf("scheduleFolderSettle cmd=%v wraps=%d, want cmd and 1 wrap", cmd, *calls)
		}
		assertBackgroundStart(t, "folder settle", cmd)
	})

	t.Run("update progress", func(t *testing.T) {
		m, calls := withCountingBackground(NewModel(nil, config.DefaultConfig(), "dev", true))
		if cmd := m.beginUpdateInstall(); cmd == nil || *calls != 1 {
			t.Fatalf("beginUpdateInstall cmd=%v wraps=%d, want cmd and 1 wrap", cmd, *calls)
		}
	})

	t.Run("reader mouse autoscroll", func(t *testing.T) {
		m, calls := withCountingBackground(readerScrollModel(8192, 100, 35, false))
		x, y, _, height := m.readerMouseBounds()
		m.readerSelectionMouse(tea.MouseMsg{Action: tea.MouseActionPress, Button: tea.MouseButtonLeft, X: x + 2, Y: y + 1})
		_, cmd := m.readerSelectionMouse(tea.MouseMsg{Action: tea.MouseActionMotion, Button: tea.MouseButtonLeft, X: x + 4, Y: y + height})
		if cmd == nil || *calls != 1 {
			t.Fatalf("readerMouseScrollCmd cmd=%v wraps=%d, want cmd and 1 wrap", cmd, *calls)
		}
		assertBackgroundStart(t, "reader autoscroll", cmd)
	})
}

func TestNotifyListenersAreMarked(t *testing.T) {
	m := withSettleBackground(NewModel(nil, config.DefaultConfig(), "dev", true))
	conn := newFakeNotifyConn()
	t.Cleanup(func() { _ = conn.Close() })
	next, cmd := m.handleNotifierOpened(notifierOpenedMsg{conn: conn})
	assertBackgroundStart(t, "notifier listener", cmd)
	nextModel := next.(Model)
	_, cmd = nextModel.handleNotifyActionEvent(notifyActionEventMsg{event: notify.Event{}, rearm: true})
	if cmd == nil {
		t.Fatal("notify action rearm returned nil")
	}
	msg := cmd()
	if batch, ok := msg.(tea.BatchMsg); ok {
		if len(batch) != 1 {
			t.Fatalf("notify rearm batch = %v, want one command", msg)
		}
		assertBackgroundStart(t, "notify rearm", batch[0])
	} else if _, ok := msg.(backgroundStartMsg); !ok {
		t.Fatalf("notify rearm = %T, want background marker", msg)
	}
}

func assertBackgroundStart(t *testing.T, name string, cmd tea.Cmd) {
	t.Helper()
	if cmd == nil {
		t.Fatalf("%s command is nil", name)
	}
	if _, ok := cmd().(backgroundStartMsg); !ok {
		t.Fatalf("%s command was not marked as background", name)
	}
}

func countInitPolicyCalls(t *testing.T, m Model) int {
	t.Helper()
	m, calls := withCountingBackground(m)
	if cmd := m.Init(); cmd == nil {
		t.Fatal("Init returned nil")
	}
	return *calls
}

func backgroundStartCount(t *testing.T, cmd tea.Cmd) int {
	t.Helper()
	count := 0
	var walk func(tea.Cmd)
	walk = func(c tea.Cmd) {
		if c == nil {
			return
		}
		switch msg := c().(type) {
		case backgroundStartMsg:
			count++
		case tea.BatchMsg:
			for _, child := range msg {
				walk(child)
			}
		}
	}
	walk(cmd)
	return count
}

func TestSettleFailsOnStepBudgetExhaustion(t *testing.T) {
	m := withSettleBackground(NewModel(nil, config.DefaultConfig(), "dev", true))
	cmds := make(tea.BatchMsg, settleStepLimit+1)
	for i := range cmds {
		cmds[i] = func() tea.Msg { return nil }
	}
	start := func() tea.Msg { return cmds }

	if _, err := settleModel(m, start); err == nil || !strings.Contains(err.Error(), "still queued") {
		t.Fatalf("settleModel(over budget) error = %v, want queued diagnostics", err)
	}
}

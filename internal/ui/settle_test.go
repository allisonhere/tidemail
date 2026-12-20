package ui

import (
	"strings"
	"sync/atomic"
	"testing"
	"time"

	tea "github.com/charmbracelet/bubbletea"

	"github.com/allisonhere/tidemail/internal/appearance"
	"github.com/allisonhere/tidemail/internal/config"
	"github.com/allisonhere/tidemail/internal/notify"
)

// backgroundStartMsg marks a long-lived command for settle. In tests the
// model's background policy returns it instead of running the wrapped command.
type backgroundStartMsg struct{ cmd tea.Cmd }

// withSettleBackground gives the model a policy that marks long-lived
// commands so settle skips them. The policy lives in the model copy, not in a
// package global, so parallel tests stay isolated.
func withSettleBackground(m Model) Model {
	mark := func(cmd tea.Cmd) tea.Cmd {
		return func() tea.Msg { return backgroundStartMsg{cmd: cmd} }
	}
	m.backgroundPolicy = mark
	m.settings.backgroundPolicy = mark
	m.accountManager.backgroundPolicy = mark
	return m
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
	omarchyCfg := config.DefaultConfig()
	omarchyCfg.Theme = ThemeNameMatchOmarchy
	omarchy := withSettleBackground(NewModel(nil, omarchyCfg, "dev", true))
	omarchy.updateState = updateStateDownloading
	if cmd := omarchy.Init(); cmd == nil {
		t.Fatal("omarchy/update Init returned nil")
	}

	stubSystemScheme(t, appearance.Dark)
	system := withSettleBackground(NewModel(nil, systemConfig(), "dev", true))
	if cmd := system.Init(); cmd == nil {
		t.Fatal("match-system Init returned nil")
	}

	plain := NewModel(nil, config.DefaultConfig(), "dev", true)
	if cmd := plain.Init(); cmd == nil {
		t.Fatal("plain Init returned nil")
	}
}

func TestResumeGapAndThemeWatchersAreMarked(t *testing.T) {
	now := time.Date(2026, 1, 1, 12, 0, 0, 0, time.UTC)
	m := withSettleBackground(NewModel(nil, config.DefaultConfig(), "dev", true))
	m.lastResumeTick = now.Add(-time.Hour)
	if _, cmd := m.handleResumeTick(resumeTickMsg{at: now}); cmd == nil {
		t.Fatal("resume gap did not re-arm background commands")
	}

	omarchyCfg := config.Config{Theme: ThemeNameMatchOmarchy, Display: config.DefaultConfig().Display}
	om := withSettleBackground(NewModel(nil, omarchyCfg, "dev", true))
	om.omarchySig = omarchySignature()
	_, cmd := om.handleOmarchyThemeTick(omarchyThemeTickMsg{Generation: om.omarchyWatchGeneration})
	assertBackgroundStart(t, "unchanged omarchy tick", cmd)

	stubSystemScheme(t, appearance.Dark)
	sys := withSettleBackground(NewModel(nil, systemConfig(), "dev", true))
	assertBackgroundStart(t, "system watcher", sys.startSystemWatchIfNeeded())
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

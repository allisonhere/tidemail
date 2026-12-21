package ui

import (
	"errors"
	"reflect"
	"slices"
	"strings"
	"testing"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"
	"github.com/charmbracelet/x/ansi"
	"github.com/muesli/termenv"

	"github.com/allisonhere/tidemail/internal/config"
)

func TestSettingsFieldNavigationClampsAtEnds(t *testing.T) {
	s := newSettings(config.DefaultConfig(), settingsUpdateState{})
	s.setActiveSection(ssGeneral)
	s.setFocusedPane(settingsPaneDetail)
	s.setFocusedField(sfMouseSupport)
	if got := s.nextField(); got != sfMouseSupport {
		t.Fatalf("nextField at last visible field: got %v want sfMouseSupport", got)
	}
	s.setFocusedField(sfBackToSections)
	if got := s.prevField(); got != sfBackToSections {
		t.Fatalf("prevField at first visible field: got %v want sfBackToSections", got)
	}
}

func TestSettingsTextInputsAcceptMovementRunes(t *testing.T) {
	s := newSettings(config.DefaultConfig(), settingsUpdateState{})
	s.setFocusedPane(settingsPaneDetail)
	s.focusedField = sfBrowser
	s.browserInput.SetValue("")
	s.startTextEdit() // a text row takes typing once enter opens it

	next, _, _ := s.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'k'}}, DefaultKeys)

	if next.focusedField != sfBrowser {
		t.Fatalf("expected browser field to keep focus, got %v", next.focusedField)
	}
	if got := next.browserInput.Value(); got != "k" {
		t.Fatalf("expected browser input to receive typed rune, got %q", got)
	}
}

func TestSettingsTextInputsAcceptHAtCursorStart(t *testing.T) {
	s := newSettings(config.DefaultConfig(), settingsUpdateState{})
	s.setFocusedPane(settingsPaneDetail)
	s.focusedField = sfBrowser
	s.browserInput.SetValue("")
	s.startTextEdit() // a text row takes typing once enter opens it
	s.browserInput.CursorStart()

	next, _, _ := s.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'h'}}, DefaultKeys)

	if next.focusedPane != settingsPaneDetail {
		t.Fatalf("expected browser field to keep detail focus when typing h, got %v", next.focusedPane)
	}
	if got := next.browserInput.Value(); got != "h" {
		t.Fatalf("expected browser input to receive typed h, got %q", got)
	}
}

func TestSettingsTextInputsAcceptOpenBracket(t *testing.T) {
	s := newSettings(config.DefaultConfig(), settingsUpdateState{})
	s.setFocusedPane(settingsPaneDetail)
	s.focusedField = sfBrowser
	s.browserInput.SetValue("")
	s.startTextEdit() // a text row takes typing once enter opens it

	next, _, _ := s.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'['}}, DefaultKeys)

	if next.focusedField != sfBrowser {
		t.Fatalf("expected browser field to keep focus, got %v", next.focusedField)
	}
	if got := next.browserInput.Value(); got != "[" {
		t.Fatalf("expected browser input to receive typed rune, got %q", got)
	}
}

func TestSettingsBadgeWidthStaysStableAcrossFocus(t *testing.T) {
	s := newSettings(config.DefaultConfig(), settingsUpdateState{})
	chrome := newManagerChrome(62, CatppuccinMocha, false)

	focused := s.renderBadge("ON", true, chrome)
	unfocused := s.renderBadge("ON", false, chrome)

	if lipgloss.Width(focused) != lipgloss.Width(unfocused) {
		t.Fatalf("expected focused and unfocused badges to have equal width, got %d and %d", lipgloss.Width(focused), lipgloss.Width(unfocused))
	}
}

func TestSettingsUpdateActionBadgeUsesFocusedStyle(t *testing.T) {
	lipgloss.SetColorProfile(termenv.TrueColor)
	t.Cleanup(func() { lipgloss.SetColorProfile(termenv.Ascii) })

	s := newSettings(config.DefaultConfig(), settingsUpdateState{})
	chrome := newManagerChrome(80, CatppuccinMocha, false)

	focused := s.renderActionRow("Check now", "", true, 60, chrome)
	unfocused := s.renderActionRow("Check now", "", false, 60, chrome)
	focusedBadge := s.renderBadge("ENTER", true, chrome)
	unfocusedBadge := s.renderBadge("ENTER", false, chrome)

	if !strings.Contains(focused, focusedBadge) {
		t.Fatalf("expected focused action row to include focused ENTER badge\nrow: %q\nbadge: %q", focused, focusedBadge)
	}
	if strings.Contains(focused, unfocusedBadge) {
		t.Fatalf("expected focused action row not to include unfocused ENTER badge\nrow: %q\nbadge: %q", focused, unfocusedBadge)
	}
	if !strings.Contains(unfocused, unfocusedBadge) {
		t.Fatalf("expected unfocused action row to include unfocused ENTER badge\nrow: %q\nbadge: %q", unfocused, unfocusedBadge)
	}
}

func TestSettingsAITestBadgeColorMatchesResultState(t *testing.T) {
	cfg := config.DefaultConfig()
	cfg.AI.Provider = "openai"
	chrome := newManagerChrome(62, CatppuccinMocha, false)

	tests := []struct {
		name      string
		configure func(*Settings)
		wantBg    lipgloss.Color
	}{
		{
			name:      "pending",
			configure: func(s *Settings) { s.aiValidatePending = true },
			wantBg:    chrome.pendingFg,
		},
		{
			name:      "success",
			configure: func(s *Settings) { s.aiTestOk = true },
			wantBg:    chrome.successFg,
		},
		{
			name:      "error",
			configure: func(s *Settings) { s.aiTestError = "bad key" },
			wantBg:    chrome.errorFg,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			s := newSettings(cfg, settingsUpdateState{})
			tt.configure(&s)

			bg, _, bold := s.aiTestBadgeColors(false, chrome)
			if bg != tt.wantBg {
				t.Fatalf("expected AI test badge background %s, got %s", tt.wantBg, bg)
			}
			if !bold {
				t.Fatal("expected result badge to render bold")
			}
			if got := lipgloss.Width(s.renderAITestBadge(false, chrome)); got != 7 {
				t.Fatalf("expected stable TEST badge width 7, got %d", got)
			}
		})
	}
}

func TestSettingsApplyToLayoutDensity(t *testing.T) {
	s := newSettings(config.DefaultConfig(), settingsUpdateState{})
	s.layoutDensityIdx = 1
	cfg := s.ApplyTo(config.DefaultConfig())
	if cfg.Display.Density != "compact" {
		t.Fatalf("ApplyTo: expected compact, got %q", cfg.Display.Density)
	}
	s.layoutDensityIdx = 0
	cfg = s.ApplyTo(config.DefaultConfig())
	if cfg.Display.Density != "comfortable" {
		t.Fatalf("ApplyTo: expected comfortable, got %q", cfg.Display.Density)
	}
}

func TestSettingsLoadsAndAppliesMarkReadOnFocus(t *testing.T) {
	cfg := config.DefaultConfig()
	cfg.Display.MarkReadOnFocus = true

	s := newSettings(cfg, settingsUpdateState{})
	if !s.markReadOnFocus {
		t.Fatal("expected settings to load mark-read-on-focus from config")
	}

	s.markReadOnFocus = false
	next := s.ApplyTo(cfg)
	if next.Display.MarkReadOnFocus {
		t.Fatal("expected ApplyTo to save disabled mark-read-on-focus")
	}
}

func TestSettingsLoadsAndAppliesNotifications(t *testing.T) {
	if !config.DefaultConfig().Display.Notifications {
		t.Fatal("expected notifications to default on")
	}

	cfg := config.DefaultConfig()
	cfg.Display.Notifications = false

	s := newSettings(cfg, settingsUpdateState{})
	if s.notifications {
		t.Fatal("expected settings to load disabled notifications from config")
	}

	s.notifications = true
	next := s.ApplyTo(cfg)
	if !next.Display.Notifications {
		t.Fatal("expected ApplyTo to save enabled notifications")
	}
}

func TestSettingsLoadsAndAppliesFocusLine(t *testing.T) {
	cfg := config.DefaultConfig()
	cfg.Display.FocusLine = false

	s := newSettings(cfg, settingsUpdateState{})
	if s.focusLine {
		t.Fatal("expected settings to load disabled focus line from config")
	}

	s.focusLine = true
	next := s.ApplyTo(cfg)
	if !next.Display.FocusLine {
		t.Fatal("expected ApplyTo to save enabled focus line")
	}
}

func TestSettingsLoadsAndAppliesPaneHeaders(t *testing.T) {
	cfg := config.DefaultConfig()
	if !cfg.Display.ShowPaneHeaders {
		t.Fatal("expected pane header bars to default on")
	}

	s := newSettings(cfg, settingsUpdateState{})
	if !s.showPaneHeaders {
		t.Fatal("expected settings to load enabled pane header bars")
	}
	s.showPaneHeaders = false
	if next := s.ApplyTo(cfg); next.Display.ShowPaneHeaders {
		t.Fatal("expected ApplyTo to save disabled pane header bars")
	}
}

func TestSettingsLoadsAndAppliesMessageTagsInHeader(t *testing.T) {
	cfg := config.DefaultConfig()
	if !cfg.Display.ShowMessageTagsInHeader {
		t.Fatal("expected content-header tags to default on")
	}

	s := newSettings(cfg, settingsUpdateState{})
	if !s.showMessageTagsInHeader {
		t.Fatal("expected settings to load enabled content-header tags")
	}
	s.showMessageTagsInHeader = false
	if next := s.ApplyTo(cfg); next.Display.ShowMessageTagsInHeader {
		t.Fatal("expected ApplyTo to save disabled content-header tags")
	}
}

func TestSettingsLoadsAndAppliesUnreadFirst(t *testing.T) {
	cfg := config.DefaultConfig()
	cfg.Display.UnreadFirst = true

	s := newSettings(cfg, settingsUpdateState{})
	if !s.unreadFirst {
		t.Fatal("expected settings to load unread-first from config")
	}

	s.unreadFirst = false
	next := s.ApplyTo(cfg)
	if next.Display.UnreadFirst {
		t.Fatal("expected ApplyTo to save disabled unread-first")
	}
}

func TestSettingsLoadsAndAppliesThreadedConversations(t *testing.T) {
	cfg := config.DefaultConfig()
	cfg.Display.ThreadedConversations = true

	s := newSettings(cfg, settingsUpdateState{})
	if !s.threadedConversations {
		t.Fatal("expected settings to load threaded conversations from config")
	}

	s.threadedConversations = false
	next := s.ApplyTo(cfg)
	if next.Display.ThreadedConversations {
		t.Fatal("expected ApplyTo to save disabled threaded conversations")
	}
}

func TestSettingsViewIncludesFocusLineToggle(t *testing.T) {
	s := newSettings(config.DefaultConfig(), settingsUpdateState{})
	s.setFocusedPane(settingsPaneDetail)
	s.setFocusedField(sfFocusLine)
	v := s.View(62, 24, newManagerChrome(62, CatppuccinMocha, false))
	if !strings.Contains(v, "Focus line") {
		t.Fatal("expected settings view to contain focus line toggle")
	}
}

func TestSettingsViewIncludesPaneHeadersToggle(t *testing.T) {
	s := newSettings(config.DefaultConfig(), settingsUpdateState{})
	s.setFocusedPane(settingsPaneDetail)
	s.setFocusedField(sfShowPaneHeaders)
	v := s.View(62, 24, newManagerChrome(62, CatppuccinMocha, false))
	if !strings.Contains(v, "Pane header bars") {
		t.Fatal("expected settings view to contain pane header bars toggle")
	}
}

func TestSettingsViewIncludesUnreadFirstToggle(t *testing.T) {
	s := newSettings(config.DefaultConfig(), settingsUpdateState{})
	s.setFocusedPane(settingsPaneDetail)
	s.setFocusedField(sfUnreadFirst)
	v := s.View(62, 24, newManagerChrome(62, CatppuccinMocha, false))
	if !strings.Contains(v, "Unread first") {
		t.Fatal("expected settings view to contain unread-first toggle")
	}
}

func TestSettingsViewIncludesLayoutDensity(t *testing.T) {
	s := newSettings(config.DefaultConfig(), settingsUpdateState{})
	s.setFocusedPane(settingsPaneDetail)
	s.setFocusedField(sfDisplayDensity)
	v := s.View(62, 32, newManagerChrome(62, CatppuccinMocha, false))
	if !strings.Contains(v, "Layout density") {
		t.Fatal("expected settings view to contain layout density label")
	}
}

func TestSettingsStartsFocusedOnSidebar(t *testing.T) {
	s := newSettings(config.DefaultConfig(), settingsUpdateState{})

	if s.focusedPane != settingsPaneSidebar {
		t.Fatalf("expected settings to start focused on sidebar, got %v", s.focusedPane)
	}
	if s.activeSection != ssDisplay {
		t.Fatalf("expected settings to start on DISPLAY section, got %v", s.activeSection)
	}
}

func TestSettingsLeftKeyMovesFocusToSidebar(t *testing.T) {
	s := newSettings(config.DefaultConfig(), settingsUpdateState{})

	next, _, _ := s.Update(tea.KeyMsg{Type: tea.KeyLeft}, DefaultKeys)

	if next.focusedPane != settingsPaneSidebar {
		t.Fatalf("expected left key to move focus to sidebar, got %v", next.focusedPane)
	}
	if next.activeSection != ssDisplay {
		t.Fatalf("expected active section to remain DISPLAY, got %v", next.activeSection)
	}
}

func TestSettingsSidebarDownChangesSection(t *testing.T) {
	s := newSettings(config.DefaultConfig(), settingsUpdateState{})
	s.setFocusedPane(settingsPaneSidebar)

	next, _, _ := s.Update(tea.KeyMsg{Type: tea.KeyDown}, DefaultKeys)

	if next.activeSection != ssGeneral {
		t.Fatalf("expected active section to move to GENERAL, got %v", next.activeSection)
	}
	if next.focusedField != sfBackToSections {
		t.Fatalf("expected sidebar navigation to keep back-link focus within detail pane, got %v", next.focusedField)
	}
}

func TestSettingsSidebarRightEntersDetail(t *testing.T) {
	s := newSettings(config.DefaultConfig(), settingsUpdateState{})
	s.setFocusedPane(settingsPaneSidebar)
	s.setActiveSection(ssEditor)

	next, _, _ := s.Update(tea.KeyMsg{Type: tea.KeyRight}, DefaultKeys)

	if next.focusedPane != settingsPaneDetail {
		t.Fatalf("expected right key to enter detail pane, got %v", next.focusedPane)
	}
	if next.focusedField != sfBackToSections {
		t.Fatalf("expected entry into detail pane to land on back-link (not a text input), got %v", next.focusedField)
	}
}

func TestSettingsAISidebarRightEntersDetailOnAPIKey(t *testing.T) {
	cfg := config.DefaultConfig()
	cfg.AI.Provider = "openai"
	s := newSettings(cfg, settingsUpdateState{})
	s.setFocusedPane(settingsPaneSidebar)
	s.setActiveSection(ssAI)

	next, _, _ := s.Update(tea.KeyMsg{Type: tea.KeyRight}, DefaultKeys)

	if next.focusedPane != settingsPaneDetail {
		t.Fatalf("expected right key to enter detail pane, got %v", next.focusedPane)
	}
	if next.focusedField != sfAPIKey {
		t.Fatalf("expected AI detail pane to land on API key, got %v", next.focusedField)
	}
}

func TestSettingsEscMovesToSidebarThenAsksFromSidebar(t *testing.T) {
	s := newSettings(config.DefaultConfig(), settingsUpdateState{})
	s.setFocusedPane(settingsPaneDetail)
	s.setActiveSection(ssAdvanced)
	s.feedMaxBodyInput.SetValue("20")

	next, _, done := s.Update(tea.KeyMsg{Type: tea.KeyEsc}, DefaultKeys)
	if done {
		t.Fatal("expected first esc from detail not to exit")
	}
	if next.focusedPane != settingsPaneSidebar {
		t.Fatalf("expected first esc to focus sidebar, got %v", next.focusedPane)
	}
	if next.shouldSave {
		t.Fatal("expected first esc from detail not to save yet")
	}
	if got := next.feedMaxBodyInput.Value(); got != "20" {
		t.Fatalf("expected first esc to keep pending edit, got %q", got)
	}

	next, _, done = next.Update(tea.KeyMsg{Type: tea.KeyEsc}, DefaultKeys)
	if done || !next.discardConfirm {
		t.Fatal("expected second esc from sidebar to ask before discarding the edit")
	}
	next, _, done = next.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'y'}}, DefaultKeys)
	if !done || next.shouldSave {
		t.Fatal("expected y to close without saving")
	}
}

func TestSettingsRestoresLastFocusedFieldPerSection(t *testing.T) {
	s := newSettings(config.DefaultConfig(), settingsUpdateState{})
	s.setActiveSection(ssGeneral)
	s.setFocusedField(sfBrowser)
	s.setActiveSection(ssAI)
	s.setFocusedField(sfSavePath)

	s.setActiveSection(ssGeneral)
	if s.focusedField != sfBrowser {
		t.Fatalf("expected GENERAL section to restore browser focus, got %v", s.focusedField)
	}

	s.setActiveSection(ssAI)
	if s.focusedField != sfSavePath {
		t.Fatalf("expected AI section to restore save path focus, got %v", s.focusedField)
	}
}

func TestSettingsTextInputLeftArrowMovesToSidebarAtCursorStart(t *testing.T) {
	s := newSettings(config.DefaultConfig(), settingsUpdateState{})
	s.setActiveSection(ssDisplay)
	s.setFocusedPane(settingsPaneDetail)
	s.setFocusedField(sfBrowser)
	s.browserInput.SetValue("abc")
	s.browserInput.CursorStart()

	next, _, _ := s.Update(tea.KeyMsg{Type: tea.KeyLeft}, DefaultKeys)

	if next.focusedPane != settingsPaneSidebar {
		t.Fatalf("expected text input to move focus to sidebar at cursor start, got %v", next.focusedPane)
	}
	if next.activeSection != ssDisplay {
		t.Fatalf("expected active section to remain DISPLAY, got %v", next.activeSection)
	}
}

func TestSettingsTextInputLeftArrowStaysInDetailWhenCursorCanMoveLeft(t *testing.T) {
	s := newSettings(config.DefaultConfig(), settingsUpdateState{})
	s.setActiveSection(ssDisplay)
	s.setFocusedPane(settingsPaneDetail)
	s.setFocusedField(sfBrowser)
	s.browserInput.SetValue("abc")
	s.startTextEdit() // a text row takes typing once enter opens it

	next, _, _ := s.Update(tea.KeyMsg{Type: tea.KeyLeft}, DefaultKeys)

	if next.focusedPane != settingsPaneDetail {
		t.Fatalf("expected text input to keep detail focus, got %v", next.focusedPane)
	}
	if got := next.browserInput.Position(); got != 2 {
		t.Fatalf("expected browser cursor to move left to position 2, got %d", got)
	}
}

func TestSettingsAPIKeyLeftArrowMovesToSidebarAtCursorStart(t *testing.T) {
	cfg := config.DefaultConfig()
	cfg.AI.Provider = "openai"
	cfg.AI.OpenAIKey = "sk-test"

	s := newSettings(cfg, settingsUpdateState{})
	s.setActiveSection(ssAI)
	s.setFocusedPane(settingsPaneDetail)
	s.setFocusedField(sfAPIKey)
	s.openaiInput.CursorStart()

	next, _, _ := s.Update(tea.KeyMsg{Type: tea.KeyLeft}, DefaultKeys)

	if next.focusedPane != settingsPaneSidebar {
		t.Fatalf("expected API key field to move focus to sidebar at cursor start, got %v", next.focusedPane)
	}
	if next.activeSection != ssAI {
		t.Fatalf("expected active section to remain AI, got %v", next.activeSection)
	}
}

func TestSettingsSavedAPIKeyTypingEditsExistingValue(t *testing.T) {
	cfg := config.DefaultConfig()
	cfg.AI.Provider = "openai"
	cfg.AI.OpenAIKey = "sk-old"

	s := newSettings(cfg, settingsUpdateState{})
	s.setActiveSection(ssAI)
	s.setFocusedPane(settingsPaneDetail)
	s.setFocusedField(sfAPIKey)
	s.startTextEdit() // a text row takes typing once enter opens it

	next, _, _ := s.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'n'}}, DefaultKeys)

	if got := next.openaiInput.Value(); got != "sk-oldn" {
		t.Fatalf("expected typed rune to edit saved key normally, got %q", got)
	}
}

func TestSettingsSavedAPIKeyPasteEditsExistingValue(t *testing.T) {
	cfg := config.DefaultConfig()
	cfg.AI.Provider = "openai"
	cfg.AI.OpenAIKey = "sk-old"

	s := newSettings(cfg, settingsUpdateState{})
	s.setActiveSection(ssAI)
	s.setFocusedPane(settingsPaneDetail)
	s.setFocusedField(sfAPIKey)
	s.startTextEdit() // a text row takes typing once enter opens it

	next, _, _ := s.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune("sk-new"), Paste: true}, DefaultKeys)

	if got := next.openaiInput.Value(); got != "sk-oldsk-new" {
		t.Fatalf("expected pasted key to edit saved key normally, got %q", got)
	}
}

func TestSettingsSavedAPIKeyNavigationPreservesExistingValue(t *testing.T) {
	cfg := config.DefaultConfig()
	cfg.AI.Provider = "openai"
	cfg.AI.OpenAIKey = "sk-old"

	s := newSettings(cfg, settingsUpdateState{})
	s.setActiveSection(ssAI)
	s.setFocusedPane(settingsPaneDetail)
	s.setFocusedField(sfAPIKey)
	s.startTextEdit() // a text row takes typing once enter opens it
	s.openaiInput.CursorStart()

	next, _, _ := s.Update(tea.KeyMsg{Type: tea.KeyRight}, DefaultKeys)

	if got := next.openaiInput.Value(); got != "sk-old" {
		t.Fatalf("expected navigation to preserve saved key, got %q", got)
	}
	if got := next.openaiInput.Position(); got != 1 {
		t.Fatalf("expected right arrow to move within saved key, got cursor %d", got)
	}
}

func TestSettingsProviderLeftArrowCyclesBackwardAndKeepsDetailFocus(t *testing.T) {
	s := newSettings(config.DefaultConfig(), settingsUpdateState{})
	s.setActiveSection(ssAI)
	s.setFocusedPane(settingsPaneDetail)
	s.setFocusedField(sfProvider)
	s.providerIdx = providerIndex("openai")

	next, _, _ := s.Update(tea.KeyMsg{Type: tea.KeyLeft}, DefaultKeys)

	if next.focusedPane != settingsPaneDetail {
		t.Fatalf("expected provider picker to keep detail focus, got %v", next.focusedPane)
	}
	if got := aiProviderIDs[next.providerIdx]; got != "" {
		t.Fatalf("expected left arrow to move provider backward to none, got %q", got)
	}
}

func TestSettingsProviderRightArrowCyclesForward(t *testing.T) {
	s := newSettings(config.DefaultConfig(), settingsUpdateState{})
	s.setActiveSection(ssAI)
	s.setFocusedPane(settingsPaneDetail)
	s.setFocusedField(sfProvider)

	next, _, _ := s.Update(tea.KeyMsg{Type: tea.KeyRight}, DefaultKeys)

	if got := aiProviderIDs[next.providerIdx]; got != "openai" {
		t.Fatalf("expected right arrow to move provider forward to openai, got %q", got)
	}
}

func TestSettingsAPIKeyHintFlagsProviderMismatch(t *testing.T) {
	cfg := config.DefaultConfig()
	cfg.AI.Provider = "claude"
	cfg.AI.ClaudeKey = "sk-proj-test123"

	s := newSettings(cfg, settingsUpdateState{})

	if got := s.fieldHint(sfAPIKey); !strings.Contains(got, "Looks like OpenAI, but Claude is selected") {
		t.Fatalf("expected mismatch hint, got %q", got)
	}
}

func TestSettingsAPIKeyHintConfirmsMatchingFormat(t *testing.T) {
	cfg := config.DefaultConfig()
	cfg.AI.Provider = "gemini"
	cfg.AI.GeminiKey = "AIzaTestKey"

	s := newSettings(cfg, settingsUpdateState{})

	if got := s.fieldHint(sfAPIKey); !strings.Contains(got, "Format looks like Gemini") {
		t.Fatalf("expected matching format hint, got %q", got)
	}
}

func TestSettingsCtrlSSavesWithSuspiciousSelectedProviderKey(t *testing.T) {
	cfg := config.DefaultConfig()
	cfg.AI.Provider = "claude"
	cfg.AI.ClaudeKey = "sk-proj-test123"

	s := newSettings(cfg, settingsUpdateState{})
	s.setActiveSection(ssAI)
	s.setFocusedPane(settingsPaneDetail)
	s.setFocusedField(sfSavePath)

	next, _, done := s.Update(tea.KeyMsg{Type: tea.KeyCtrlS}, DefaultKeys)

	if !done {
		t.Fatal("expected ctrl+s to finish settings")
	}
	if !next.shouldSave {
		t.Fatal("expected suspicious key format not to block save")
	}
}

func TestSettingsCtrlSFromSidebarSavesWithSuspiciousSelectedProviderKey(t *testing.T) {
	cfg := config.DefaultConfig()
	cfg.AI.Provider = "claude"
	cfg.AI.ClaudeKey = "sk-proj-test123"

	s := newSettings(cfg, settingsUpdateState{})
	s.setActiveSection(ssAI)
	s.setFocusedPane(settingsPaneSidebar)
	s.setFocusedField(sfSavePath)

	next, _, done := s.Update(tea.KeyMsg{Type: tea.KeyCtrlS}, DefaultKeys)

	if !done {
		t.Fatal("expected ctrl+s from sidebar to finish settings")
	}
	if !next.shouldSave {
		t.Fatal("expected suspicious key format not to block ctrl+s save")
	}
}

func TestSettingsEscFromSidebarDiscardsWithSuspiciousSelectedProviderKey(t *testing.T) {
	cfg := config.DefaultConfig()
	cfg.AI.Provider = "claude"
	cfg.AI.ClaudeKey = "sk-proj-test123"

	s := newSettings(cfg, settingsUpdateState{})
	s.setActiveSection(ssAI)
	s.setFocusedPane(settingsPaneSidebar)
	s.setFocusedField(sfSavePath)

	next, _, done := s.Update(tea.KeyMsg{Type: tea.KeyEsc}, DefaultKeys)

	if !done {
		t.Fatal("expected esc from sidebar to finish settings")
	}
	if next.shouldSave {
		t.Fatal("expected esc from sidebar to discard without saving")
	}
}

func TestSettingsQDiscardsWithSuspiciousSelectedProviderKey(t *testing.T) {
	cfg := config.DefaultConfig()
	cfg.AI.Provider = "openai"
	cfg.AI.OpenAIKey = "bad"

	s := newSettings(cfg, settingsUpdateState{})
	s.setActiveSection(ssAI)
	s.setFocusedPane(settingsPaneSidebar)

	next, _, done := s.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'q'}}, DefaultKeys)
	if !done {
		t.Fatal("expected q to exit settings")
	}
	if next.shouldSave {
		t.Fatal("expected q to discard without saving")
	}
}

func TestSettingsTestConnectionEmptyActiveProviderShowsInlineFeedback(t *testing.T) {
	cfg := config.DefaultConfig()
	cfg.AI.Provider = "openai"

	s := newSettings(cfg, settingsUpdateState{})
	s.setActiveSection(ssAI)
	s.setFocusedPane(settingsPaneDetail)
	s.setFocusedField(sfTestAIConnection)

	next, cmd, done := s.Update(tea.KeyMsg{Type: tea.KeyEnter}, DefaultKeys)

	if done {
		t.Fatal("expected test connection to keep settings open")
	}
	if cmd != nil {
		t.Fatal("expected empty key to avoid live validation command")
	}
	if next.aiValidatePending {
		t.Fatal("expected empty key not to enter pending validation state")
	}
	if !strings.Contains(next.aiTestError, "OpenAI key is empty") {
		t.Fatalf("expected inline empty-key feedback, got %q", next.aiTestError)
	}
}

func TestSettingsTestConnectionDispatchesValidationForDraftConfig(t *testing.T) {
	cfg := config.DefaultConfig()
	cfg.AI.Provider = "openai"
	cfg.AI.OpenAIKey = "sk-test"

	s := newSettings(cfg, settingsUpdateState{})
	s.setActiveSection(ssAI)
	s.setFocusedPane(settingsPaneDetail)
	s.setFocusedField(sfTestAIConnection)

	next, cmd, done := s.Update(tea.KeyMsg{Type: tea.KeyEnter}, DefaultKeys)

	if done {
		t.Fatal("expected test connection to keep settings open")
	}
	if cmd == nil {
		t.Fatal("expected valid-looking key to dispatch validation command")
	}
	if !next.aiValidatePending {
		t.Fatal("expected validation to enter pending state")
	}
}

func TestSettingsAIValidateDoneUpdatesFeedbackWithoutClosing(t *testing.T) {
	s := newSettings(config.DefaultConfig(), settingsUpdateState{})
	s.aiValidatePending = true

	next, cmd, done := s.Update(AIValidateDoneMsg{Err: nil}, DefaultKeys)
	if done {
		t.Fatal("expected validation success to keep settings open")
	}
	if cmd != nil {
		t.Fatal("expected validation result not to dispatch another command")
	}
	if next.aiValidatePending || !next.aiTestOk || next.aiTestError != "" {
		t.Fatalf("expected success feedback, pending=%v ok=%v err=%q", next.aiValidatePending, next.aiTestOk, next.aiTestError)
	}

	next.aiValidatePending = true
	next, cmd, done = next.Update(AIValidateDoneMsg{Err: errors.New("openai: HTTP 401: bad key")}, DefaultKeys)
	if done {
		t.Fatal("expected validation error to keep settings open")
	}
	if cmd != nil {
		t.Fatal("expected validation error not to dispatch another command")
	}
	if next.aiValidatePending || next.aiTestOk || !strings.Contains(next.aiTestError, "bad key") {
		t.Fatalf("expected error feedback, pending=%v ok=%v err=%q", next.aiValidatePending, next.aiTestOk, next.aiTestError)
	}
}

func TestSettingsDetailHintsUseCtrlSSaveAndEscCategories(t *testing.T) {
	s := newSettings(config.DefaultConfig(), settingsUpdateState{})
	s.setFocusedPane(settingsPaneDetail)
	s.setFocusedField(sfIcons)

	view := s.View(80, 24, newManagerChrome(80, CatppuccinMocha, false))
	text := strings.ToLower(ansi.Strip(view))

	if !strings.Contains(text, "^s save") {
		t.Fatalf("expected settings detail hints to reference ^s save, got %q", view)
	}
	if !strings.Contains(text, "esc sections") {
		t.Fatalf("expected settings detail hints to mention esc sections, got %q", view)
	}
}

func TestSettingsSidebarHintsUseCtrlSSaveAndEscClose(t *testing.T) {
	s := newSettings(config.DefaultConfig(), settingsUpdateState{})
	s.setFocusedPane(settingsPaneSidebar)
	s.setFocusedField(sfIcons)

	view := s.View(80, 24, newManagerChrome(80, CatppuccinMocha, false))
	text := strings.ToLower(ansi.Strip(view))

	if !strings.Contains(text, "^s save") {
		t.Fatalf("expected settings sidebar hints to reference ^s save, got %q", view)
	}
	if !strings.Contains(text, "esc/q close") {
		t.Fatalf("expected settings sidebar hints to reference esc/q close, got %q", view)
	}
	if strings.Contains(text, "esc save") || strings.Contains(text, "save & close") {
		t.Fatalf("expected settings sidebar hints not to describe esc as save, got %q", view)
	}
}

func TestSettingsAboutViewShowsLinksAndTagline(t *testing.T) {
	s := newSettings(config.DefaultConfig(), settingsUpdateState{})
	s.setActiveSection(ssAbout)

	view := s.View(100, 30, newManagerChrome(100, CatppuccinMocha, false))

	for _, want := range []string{
		"ABOUT",
		"Repository",
		"Thanks for taking a look -allie",
		"your mail, your rules",
		"terminal information delivery engine",
	} {
		if !strings.Contains(view, want) {
			t.Fatalf("expected about view to contain %q, got %q", want, view)
		}
	}
}

func TestSettingsAboutActions(t *testing.T) {
	tests := []struct {
		name       string
		field      settingsField
		wantAction settingsAction
	}{
		{name: "repo", field: sfAboutRepo, wantAction: settingsActionOpenRepo},
		{name: "issues", field: sfAboutIssues, wantAction: settingsActionOpenIssues},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			s := newSettings(config.DefaultConfig(), settingsUpdateState{})
			s.setActiveSection(ssAbout)
			s.setFocusedPane(settingsPaneDetail)
			s.setFocusedField(tt.field)

			next, _, _ := s.Update(tea.KeyMsg{Type: tea.KeyEnter}, DefaultKeys)

			if got := next.takeAction(); got != tt.wantAction {
				t.Fatalf("expected action %v, got %v", tt.wantAction, got)
			}
		})
	}
}

func TestSettingsAboutHeartActivatesReveal(t *testing.T) {
	for _, key := range []tea.KeyMsg{{Type: tea.KeyEnter}, {Type: tea.KeySpace}} {
		s := newSettings(config.DefaultConfig(), settingsUpdateState{})
		s.setActiveSection(ssAbout)
		s.setFocusedPane(settingsPaneDetail)
		s.setFocusedField(sfAboutHeart)

		next, _, _ := s.Update(key, DefaultKeys)
		if !next.aboutRevealActive || next.aboutRevealFrame != 0 {
			t.Fatalf("expected heart activation to start reveal at frame 0, got active=%t frame=%d", next.aboutRevealActive, next.aboutRevealFrame)
		}
	}
}

func TestModelRoutesAboutHeartActivationThroughSettingsOverlay(t *testing.T) {
	m := NewModel(nil, config.DefaultConfig(), "dev", false)
	m.overlay = overlaySettings
	m.settings.setActiveSection(ssAbout)
	m.settings.setFocusedPane(settingsPaneDetail)
	m.settings.setFocusedField(sfAboutHeart)

	nextModel, _ := m.handleSettings(tea.KeyMsg{Type: tea.KeyEnter})
	next := nextModel.(Model)
	if !next.settings.aboutRevealActive || next.settings.aboutRevealFrame != 0 {
		t.Fatalf("expected overlay-routed Enter to activate heart, got active=%t frame=%d", next.settings.aboutRevealActive, next.settings.aboutRevealFrame)
	}
	for range settingsAboutRevealStart {
		nextModel, _ = next.handleSettings(settingsAboutPulseMsg{})
		next = nextModel.(Model)
	}
	view := ansi.Strip(next.settings.View(80, 24, newManagerChrome(80, CatppuccinMocha, false)))
	if !strings.Contains(view, "LOVE IS LOVE") || !strings.Contains(view, "✦ ♥ ✦") {
		t.Fatalf("expected routed reveal and active heart halo, got %q", view)
	}
}

func TestSettingsAboutHeartRestartsReveal(t *testing.T) {
	s := newSettings(config.DefaultConfig(), settingsUpdateState{})
	s.setActiveSection(ssAbout)
	s.setFocusedPane(settingsPaneDetail)
	s.setFocusedField(sfAboutHeart)
	s.aboutRevealActive = true
	s.aboutRevealFrame = 19

	next, _, _ := s.Update(tea.KeyMsg{Type: tea.KeyEnter}, DefaultKeys)
	if !next.aboutRevealActive || next.aboutRevealFrame != 0 {
		t.Fatalf("expected repeated heart activation to restart reveal, got active=%t frame=%d", next.aboutRevealActive, next.aboutRevealFrame)
	}
}

func TestSettingsAboutHeartFocusOrder(t *testing.T) {
	s := newSettings(config.DefaultConfig(), settingsUpdateState{})
	want := []settingsField{sfBackToSections, sfAboutHeart, sfAboutSupport, sfAboutRepo, sfAboutIssues}
	if got := s.sectionFields(ssAbout); !reflect.DeepEqual(got, want) {
		t.Fatalf("expected About focus order %#v, got %#v", want, got)
	}
}

func TestSettingsAboutAnimationTicksOnlyWhenVisible(t *testing.T) {
	s := newSettings(config.DefaultConfig(), settingsUpdateState{})
	s.setActiveSection(ssAbout)

	next, cmd, _ := s.Update(settingsAboutPulseMsg{}, DefaultKeys)
	if next.aboutGradientFrame != 1 {
		t.Fatalf("expected about gradient frame to advance to 1, got %d", next.aboutGradientFrame)
	}
	if cmd == nil {
		t.Fatal("expected about animation tick to schedule another tick")
	}

	next.setActiveSection(ssDisplay)
	after, cmd, _ := next.Update(settingsAboutPulseMsg{}, DefaultKeys)
	if after.aboutGradientFrame != 0 {
		t.Fatalf("expected about gradient frame to reset outside ABOUT, got %d", after.aboutGradientFrame)
	}
	if after.aboutRevealActive || after.aboutRevealFrame != 0 {
		t.Fatalf("expected reveal state reset outside ABOUT, got active=%t frame=%d", after.aboutRevealActive, after.aboutRevealFrame)
	}
	if cmd != nil {
		t.Fatal("expected no follow-up tick when ABOUT is not visible")
	}
}

func TestSettingsAboutAnimationDoesNotWrapEarly(t *testing.T) {
	s := newSettings(config.DefaultConfig(), settingsUpdateState{})
	s.setActiveSection(ssAbout)

	for i := 0; i < 30; i++ {
		next, _, _ := s.Update(settingsAboutPulseMsg{}, DefaultKeys)
		s = next
	}

	if s.aboutGradientFrame != 30 {
		t.Fatalf("expected about gradient frame to continue smoothly past 24 ticks, got %d", s.aboutGradientFrame)
	}
}

func TestAboutHeroBackgroundStaysStaticAcrossFrames(t *testing.T) {
	for _, col := range []int{4, 11, 19} {
		if got, want := aboutHeroBackground(0, 2, col, 24), aboutHeroBackground(8, 2, col, 24); got != want {
			t.Fatalf("expected static hero background at col %d, got %q want %q", col, got, want)
		}
	}
}

func TestAboutHeroBackgroundIsPureBlack(t *testing.T) {
	for _, row := range []int{0, 1, 2, 3} {
		if got := aboutHeroBackground(0, row, 4, 24); got != lipgloss.Color("#000000") {
			t.Fatalf("expected pure black background on row %d, got %q", row, got)
		}
	}
}

func TestSettingsSectionDetailBgUsesBlackForAbout(t *testing.T) {
	s := newSettings(config.DefaultConfig(), settingsUpdateState{})
	s.setActiveSection(ssAbout)
	chrome := newManagerChrome(84, CatppuccinMocha, false)

	if got := s.sectionDetailBg(chrome); got != lipgloss.Color("#000000") {
		t.Fatalf("expected about detail background black, got %q", got)
	}
}

func TestSettingsAboutTaglineStaysOnOneLine(t *testing.T) {
	s := newSettings(config.DefaultConfig(), settingsUpdateState{})
	s.setActiveSection(ssAbout)
	s.aboutGradientFrame = 18
	view := s.renderAboutHero(56, newManagerChrome(84, CatppuccinMocha, false))
	if strings.Count(ansi.Strip(view), "your mail, your rules") != 1 {
		t.Fatalf("expected tagline to render once on a single line, got %q", ansi.Strip(view))
	}
}

func TestSettingsAboutHeroPlacesTitleAboveDNA(t *testing.T) {
	s := newSettings(config.DefaultConfig(), settingsUpdateState{})
	s.setActiveSection(ssAbout)
	view := ansi.Strip(s.renderAboutHero(56, newManagerChrome(84, CatppuccinMocha, false)))
	lines := strings.Split(view, "\n")

	for i, line := range lines {
		if !strings.Contains(line, "TIDEMAIL") {
			continue
		}
		if i+1 >= len(lines) || !strings.ContainsAny(lines[i+1], "╱╲●◆│") {
			t.Fatalf("expected animated DNA immediately below title, got %q", view)
		}
		return
	}
	t.Fatalf("expected about hero title in %q", view)
}

func TestSettingsAboutHeroUsesFullHelixHeight(t *testing.T) {
	s := newSettings(config.DefaultConfig(), settingsUpdateState{})
	s.setActiveSection(ssAbout)
	view := s.renderAboutHero(56, newManagerChrome(84, CatppuccinMocha, false))
	if got := lipgloss.Height(view); got != 9 {
		t.Fatalf("expected full about hero height 9, got %d", got)
	}
}

func TestSettingsAboutHeroUsesCompactHelixInShortPane(t *testing.T) {
	s := newSettings(config.DefaultConfig(), settingsUpdateState{})
	s.setActiveSection(ssAbout)
	s.detailHeight = 22
	view := s.renderAboutHero(56, newManagerChrome(84, CatppuccinMocha, false))
	if got := lipgloss.Height(view); got != 7 {
		t.Fatalf("expected compact about hero height 7, got %d", got)
	}
}

func TestSettingsAboutGradientDoesNotShiftHeroLayout(t *testing.T) {
	s := newSettings(config.DefaultConfig(), settingsUpdateState{})
	s.setActiveSection(ssAbout)
	chrome := newManagerChrome(84, CatppuccinMocha, false)

	before := s.renderAboutHero(56, chrome)
	s.aboutGradientFrame = 7
	after := s.renderAboutHero(56, chrome)

	beforeLines := strings.Split(before, "\n")
	afterLines := strings.Split(after, "\n")
	if len(beforeLines) != len(afterLines) {
		t.Fatalf("line count changed across about animation frames: before=%d after=%d", len(beforeLines), len(afterLines))
	}
	for i := range beforeLines {
		if lipgloss.Width(beforeLines[i]) != lipgloss.Width(afterLines[i]) {
			t.Fatalf("line %d width changed across about animation frames: before=%d after=%d", i+1, lipgloss.Width(beforeLines[i]), lipgloss.Width(afterLines[i]))
		}
	}
}

func TestRenderPrideDNAUsesTwoMovingStrandsAndRungs(t *testing.T) {
	first := renderPrideDNA(40, 5, 0, false, 0, false)
	next := renderPrideDNA(40, 5, 1, false, 0, false)
	if len(first) != 5 || len(next) != 5 {
		t.Fatalf("expected five helix rows, got %d and %d", len(first), len(next))
	}
	for i, line := range first {
		if got := lipgloss.Width(line); got != 40 {
			t.Fatalf("expected row %d width 40, got %d", i, got)
		}
	}
	firstText := ansi.Strip(strings.Join(first, "\n"))
	if !strings.ContainsAny(firstText, "╱╲") || !strings.Contains(firstText, "●") || !strings.Contains(firstText, "│") {
		t.Fatalf("expected curves, bases, and rungs in helix, got %q", firstText)
	}
	if firstText == ansi.Strip(strings.Join(next, "\n")) {
		t.Fatalf("expected helix geometry to move between frames, got %q", firstText)
	}
	if strings.Contains(firstText, "◆◆") {
		t.Fatalf("expected compact strand crossings not to form diamond clusters, got %q", firstText)
	}
}

func TestRenderPrideDNAHasPlainASCIIFallback(t *testing.T) {
	lines := renderPrideDNA(24, 3, 3, false, 0, true)
	if len(lines) != 3 {
		t.Fatalf("expected three plain helix rows, got %d", len(lines))
	}
	text := strings.Join(lines, "\n")
	if !strings.ContainsAny(text, "/\\") || !strings.Contains(text, "o") || !strings.Contains(text, "|") {
		t.Fatalf("expected ASCII curves, bases, and rungs, got %q", text)
	}
	if strings.Contains(text, "\x1b[") {
		t.Fatalf("expected plain helix without ANSI styling, got %q", text)
	}
}

func TestRenderPrideDNAPlainRevealKeepsPhraseReadable(t *testing.T) {
	lines := renderPrideDNA(24, 3, 8, true, settingsAboutRevealStart, true)
	if got := strings.Join(lines, "\n"); !strings.Contains(got, "LOVE IS LOVE") {
		t.Fatalf("expected readable plain reveal phrase, got %q", got)
	}
}

func TestAboutPridePaletteUsesClassicSixColors(t *testing.T) {
	want := []lipgloss.Color{"#E40303", "#FF8C00", "#FFED00", "#008026", "#004DFF", "#750787"}
	if got := aboutPrideColors[:]; !reflect.DeepEqual(got, want) {
		t.Fatalf("expected classic Pride palette %#v, got %#v", want, got)
	}
}

func TestAboutRestingDNAUsesVioletPalette(t *testing.T) {
	want := []lipgloss.Color{"#24163A", "#6D4AA2", "#B79AF4", "#E2D6FF"}
	if got := aboutDNARestColors[:]; !reflect.DeepEqual(got, want) {
		t.Fatalf("expected resting DNA palette %#v, got %#v", want, got)
	}
	for role, wantColor := range want {
		if got := aboutDNAColor(aboutDNAColorRole(role), 60, 10, 0, false, 0); got != wantColor {
			t.Fatalf("expected resting role %d color %q, got %q", role, wantColor, got)
		}
	}
	if aboutDNAPulseColor != lipgloss.Color("#F7F1FF") {
		t.Fatalf("expected pale-violet pulse, got %q", aboutDNAPulseColor)
	}
}

func TestAboutDNAUsesPrideColorOnlyDuringReveal(t *testing.T) {
	resting := aboutDNAColor(aboutDNAColorStrandA, 60, 10, 0, false, 1)
	for _, pride := range aboutPrideColors {
		if resting == pride {
			t.Fatalf("expected resting DNA color outside Pride palette, got %q", resting)
		}
	}
	want := prideDNAColor(60, 10, 0)
	if got := aboutDNAColor(aboutDNAColorStrandA, 60, 10, 0, true, 1); got != want {
		t.Fatalf("expected reveal DNA color %q, got %q", want, got)
	}
}

func TestSettingsAboutRevealFramesLoveIsLoveInsideHelix(t *testing.T) {
	s := newSettings(config.DefaultConfig(), settingsUpdateState{})
	s.setActiveSection(ssAbout)
	s.aboutRevealActive = true
	chrome := newManagerChrome(84, CatppuccinMocha, false)

	for _, frame := range []int{0, 7, 28, 39} {
		s.aboutRevealFrame = frame
		if got := ansi.Strip(s.renderAboutHero(56, chrome)); strings.Contains(got, "LOVE IS LOVE") {
			t.Fatalf("expected phrase hidden at reveal frame %d, got %q", frame, got)
		}
	}
	for _, frame := range []int{8, 17, 27} {
		s.aboutRevealFrame = frame
		if got := ansi.Strip(s.renderAboutHero(56, chrome)); !strings.Contains(got, "LOVE IS LOVE") {
			t.Fatalf("expected phrase visible at reveal frame %d, got %q", frame, got)
		}
	}
}

func TestSettingsAboutRevealCompletesAfterFortyTicks(t *testing.T) {
	s := newSettings(config.DefaultConfig(), settingsUpdateState{})
	s.setActiveSection(ssAbout)
	s.aboutRevealActive = true
	for range settingsAboutRevealTotal {
		next, _, _ := s.Update(settingsAboutPulseMsg{}, DefaultKeys)
		s = next
	}
	if s.aboutRevealActive || s.aboutRevealFrame != 0 {
		t.Fatalf("expected reveal to finish and reset, got active=%t frame=%d", s.aboutRevealActive, s.aboutRevealFrame)
	}
}

func TestSettingsAboutHeartHaloKeepsWidthStable(t *testing.T) {
	s := newSettings(config.DefaultConfig(), settingsUpdateState{})
	chrome := newManagerChrome(84, CatppuccinMocha, false)
	before := s.renderAboutClosingNote(52, chrome)
	s.focusedField = sfAboutHeart
	after := s.renderAboutClosingNote(52, chrome)
	beforeLines := strings.Split(before, "\n")
	afterLines := strings.Split(after, "\n")
	if len(beforeLines) != len(afterLines) {
		t.Fatalf("expected stable heart block height, got %d and %d", len(beforeLines), len(afterLines))
	}
	for i := range beforeLines {
		if lipgloss.Width(beforeLines[i]) != lipgloss.Width(afterLines[i]) {
			t.Fatalf("expected stable heart row %d width, got %d and %d", i, lipgloss.Width(beforeLines[i]), lipgloss.Width(afterLines[i]))
		}
	}
	if !strings.Contains(ansi.Strip(after), "· ❤ ·") {
		t.Fatalf("expected focused heart halo, got %q", ansi.Strip(after))
	}
}

func TestSettingsAboutActiveHeartShowsCelebrationHalo(t *testing.T) {
	s := newSettings(config.DefaultConfig(), settingsUpdateState{})
	s.focusedField = sfAboutHeart
	s.aboutRevealActive = true
	view := ansi.Strip(s.renderAboutClosingNote(52, newManagerChrome(84, CatppuccinMocha, false)))
	if !strings.Contains(view, "✦ ❤ ✦") {
		t.Fatalf("expected active heart celebration halo, got %q", view)
	}
}

func TestSettingsAboutLinksCompactLayout(t *testing.T) {
	s := newSettings(config.DefaultConfig(), settingsUpdateState{})
	s.setActiveSection(ssAbout)
	chrome := newManagerChrome(96, CatppuccinMocha, false)

	view := s.renderAboutLinks(60, chrome)
	if !strings.Contains(view, "Repository") || !strings.Contains(view, "Issues") {
		t.Fatalf("expected compact about links to contain Repository and Issues, got %q", view)
	}
}

// The ocean scene (renderAboutOceanSection) puts the tide below the links,
// so the links are no longer the pane's literal last content. This checks
// the links are in view when focused and that, once the tide has rolled in,
// the bottom row is water rather than blank or cut off.
func TestSettingsAboutLinksSitOnBottomRow(t *testing.T) {
	s := newSettings(config.DefaultConfig(), settingsUpdateState{})
	s.setActiveSection(ssAbout)
	s.setFocusedField(sfAboutRepo)
	s.aboutWaveFrame = 120 // past the intro, tide fully in
	chrome := newManagerChrome(96, CatppuccinMocha, false)
	bodyHeight := 22
	s.detailHeight = bodyHeight

	body := s.viewSectionBody(60, chrome)
	view := ansi.Strip(s.scrollSectionBody(body, 60, bodyHeight, lipgloss.Color("#000000")))
	lines := strings.Split(view, "\n")
	if len(lines) != bodyHeight {
		t.Fatalf("expected %d rendered lines, got %d: %q", bodyHeight, len(lines), view)
	}
	if !strings.Contains(view, "Repository") || !strings.Contains(view, "Issues") {
		t.Fatalf("expected the link buttons to scroll into view when focused, got %q", view)
	}
	if strings.TrimSpace(lines[len(lines)-1]) == "" {
		t.Fatalf("expected the bottom row to be the wave footer, got blank in view %q", view)
	}
}

func TestSettingsActionURLMapping(t *testing.T) {
	if got := settingsActionURL(settingsActionOpenRepo); got != tideRepoURL {
		t.Fatalf("expected repo action URL %q, got %q", tideRepoURL, got)
	}
	if got := settingsActionURL(settingsActionOpenIssues); got != tideIssuesURL {
		t.Fatalf("expected issues action URL %q, got %q", tideIssuesURL, got)
	}
}

func TestSettingsScrollOffsetCentersFocusedLineWhenNeeded(t *testing.T) {
	if got := settingsScrollOffset(5, 1, 8); got != 0 {
		t.Fatalf("expected no scroll when content fits, got %d", got)
	}
	if got := settingsScrollOffset(20, 12, 6); got != 9 {
		t.Fatalf("expected centered scroll offset 9, got %d", got)
	}
	if got := settingsScrollOffset(20, 19, 6); got != 14 {
		t.Fatalf("expected scroll to clamp at end, got %d", got)
	}
}

func TestSettingsRightPaneScrollsToFocusedFieldOnShortView(t *testing.T) {
	s := newSettings(config.DefaultConfig(), settingsUpdateState{})
	s.setActiveSection(ssAI)
	s.providerIdx = 4
	s.ensureSectionFieldVisible(ssAI)
	s.setFocusedField(sfSavePath)

	chrome := newManagerChrome(62, CatppuccinMocha, false)
	view := ansi.Strip(s.View(62, 12, chrome))

	if !strings.Contains(view, "~/") {
		t.Fatalf("expected short settings view to scroll save path into view, got %q", view)
	}
	if strings.Contains(view, "Provider") {
		t.Fatalf("expected provider row to scroll out of the short detail pane, got %q", view)
	}
}

func TestSettingsSectionsUseSharedRightPaneGroupHeaders(t *testing.T) {
	tests := []struct {
		section settingsSection
		want    string
	}{
		{section: ssDisplay, want: "  Appearance"},
		{section: ssDisplay, want: "  Message list"},
		{section: ssDisplay, want: "  Reading"},
		{section: ssGeneral, want: "  Files and links"},
		{section: ssGeneral, want: "  Behavior"},
		{section: ssEditor, want: "  Compose"},
		{section: ssUpdates, want: "  Updates"},
		{section: ssAI, want: "  Provider credentials"},
	}

	for _, tt := range tests {
		t.Run(tt.want, func(t *testing.T) {
			s := newSettings(config.DefaultConfig(), settingsUpdateState{})
			s.setActiveSection(tt.section)

			body := s.viewSectionBody(60, newManagerChrome(72, CatppuccinMocha, false))
			text := ansi.Strip(strings.Join(body.lines, "\n"))
			if !strings.Contains(text, tt.want) {
				t.Fatalf("expected shared group header %q, got %q", tt.want, text)
			}
		})
	}
}

// TestSettingsNavOrderMatchesRenderOrder guards the hand-maintained duplication
// between sectionFields (keyboard order) and viewSectionBody (render order): every
// focusable field's scroll anchor must appear top-to-bottom in nav order, or
// tab/arrow focus would jump around the screen.
func TestSettingsNavOrderMatchesRenderOrder(t *testing.T) {
	cfg := config.DefaultConfig()
	cfg.AI.Provider = "openai"
	retroCfg := config.DefaultConfig()
	retroCfg.Theme = "vt52"

	cases := []struct {
		name    string
		cfg     config.Config
		section settingsSection
	}{
		{"display", cfg, ssDisplay},
		{"display-retro", retroCfg, ssDisplay},
		{"editor", cfg, ssEditor},
		{"updates", cfg, ssUpdates},
		{"ai", cfg, ssAI},
		{"advanced", cfg, ssAdvanced},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			s := newSettings(tc.cfg, settingsUpdateState{})
			s.setActiveSection(tc.section)

			body := s.viewSectionBody(60, newManagerChrome(72, CatppuccinMocha, false))
			prev := -1
			for _, f := range s.sectionFields(tc.section) {
				anchor, ok := body.anchors[f]
				if !ok {
					t.Fatalf("nav field %v has no render anchor in section %v", f, tc.section)
				}
				if anchor <= prev {
					t.Fatalf("nav field %v renders at line %d, before the previous nav field (line %d) — sectionFields and viewSectionBody are out of sync", f, anchor, prev)
				}
				prev = anchor
			}
		})
	}
}

func TestSettingsAPIKeyInputAlwaysVisibleAndMasked(t *testing.T) {
	cfg := config.DefaultConfig()
	cfg.AI.Provider = "openai"
	cfg.AI.OpenAIKey = "sk-abcdefghijklmnopqrstuvwxyz123456"

	s := newSettings(cfg, settingsUpdateState{})
	s.setActiveSection(ssAI)
	s.setFocusedField(sfSavePath)

	view := ansi.Strip(s.View(84, 22, newManagerChrome(84, CatppuccinMocha, false)))

	if strings.Contains(view, "abcdefghijklmnopqrstuvwxyz") {
		t.Fatalf("expected API key input to hide the raw key, got %q", view)
	}
	if !strings.Contains(view, "> ●") {
		t.Fatalf("expected always-visible masked API key input, got %q", view)
	}
}

func TestSettingsAPIKeyFocusKeepsStableMaskedInput(t *testing.T) {
	cfg := config.DefaultConfig()
	cfg.AI.Provider = "openai"

	s := newSettings(cfg, settingsUpdateState{})
	s.setActiveSection(ssAI)
	s.setFocusedField(sfAPIKey)

	view := ansi.Strip(s.View(84, 22, newManagerChrome(84, CatppuccinMocha, false)))

	if strings.Contains(view, "OpenAI key") || strings.Contains(strings.ToLower(view), "empty") {
		t.Fatalf("expected focused API key row to omit header/status text, got %q", view)
	}
	if !strings.Contains(view, "sk-...") {
		t.Fatalf("expected stable key input to show placeholder, got %q", view)
	}
}

func TestSettingsAPIKeyInputHeightStaysStableAcrossFocus(t *testing.T) {
	cfg := config.DefaultConfig()
	cfg.AI.Provider = "openai"
	cfg.AI.OpenAIKey = "sk-abcdefghijklmnopqrstuvwxyz123456"

	unfocused := newSettings(cfg, settingsUpdateState{})
	unfocused.setActiveSection(ssAI)
	unfocused.setFocusedField(sfSavePath)

	focused := newSettings(cfg, settingsUpdateState{})
	focused.setActiveSection(ssAI)
	focused.setFocusedField(sfAPIKey)

	unfocusedBody := unfocused.viewSectionBody(48, newManagerChrome(64, CatppuccinMocha, false))
	focusedBody := focused.viewSectionBody(48, newManagerChrome(64, CatppuccinMocha, false))

	if len(unfocusedBody.lines) != len(focusedBody.lines) {
		t.Fatalf("expected AI section line count to stay stable, unfocused=%d focused=%d", len(unfocusedBody.lines), len(focusedBody.lines))
	}
	if strings.Contains(ansi.Strip(strings.Join(focusedBody.lines, "\n")), "OpenAI key") {
		t.Fatalf("expected focused body to omit API key header")
	}
}

func TestSettingsProviderSelectorStaysSingleLineInNarrowPane(t *testing.T) {
	cfg := config.DefaultConfig()
	cfg.AI.Provider = "openai"

	s := newSettings(cfg, settingsUpdateState{})
	s.setActiveSection(ssAI)

	row := s.renderProviderSelector(42, newManagerChrome(62, CatppuccinMocha, false))
	if got := lipgloss.Height(row); got != 1 {
		t.Fatalf("expected provider selector to stay on one line, got height %d", got)
	}
	stripped := ansi.Strip(row)
	if !strings.Contains(stripped, "‹›") {
		t.Fatalf("expected provider selector to render the ‹› affordance, got %q", stripped)
	}
	if got := lipgloss.Width(row); got != 42 {
		t.Fatalf("expected provider selector to fill the stable form row width 42, got width %d", got)
	}
}

func TestSettingsFocusedAPIKeyInputStaysSingleLine(t *testing.T) {
	cfg := config.DefaultConfig()
	cfg.AI.Provider = "openai"

	s := newSettings(cfg, settingsUpdateState{})
	s.setActiveSection(ssAI)
	s.setFocusedField(sfAPIKey)

	body := s.viewSectionBody(48, newManagerChrome(64, CatppuccinMocha, false))
	for _, line := range body.lines {
		if strings.Contains(ansi.Strip(line), "sk-...") {
			if got := lipgloss.Height(line); got != 1 {
				t.Fatalf("expected API key input to stay on one line, got height %d in %q", got, ansi.Strip(line))
			}
			return
		}
	}
	t.Fatal("expected focused API key input to be present")
}

func TestSettingsAITestConnectionRowStaysCompactInNarrowPane(t *testing.T) {
	cfg := config.DefaultConfig()
	cfg.AI.Provider = "openai"

	s := newSettings(cfg, settingsUpdateState{})
	s.setActiveSection(ssAI)

	body := s.viewSectionBody(48, newManagerChrome(64, CatppuccinMocha, false))
	stripped := ansi.Strip(strings.Join(body.lines, "\n"))

	if strings.Contains(stripped, "Checks the current draft") {
		t.Fatalf("expected compact test connection status, got %q", stripped)
	}
	if strings.Contains(stripped, "Test connection") || !strings.Contains(strings.ToLower(stripped), "ready") || !strings.Contains(strings.ToLower(stripped), "test") {
		t.Fatalf("expected compact test connection row, got %q", stripped)
	}
	for _, line := range body.lines {
		if strings.Contains(strings.ToLower(ansi.Strip(line)), "ready") && strings.Contains(strings.ToLower(ansi.Strip(line)), "test") {
			if got := lipgloss.Height(line); got != 1 {
				t.Fatalf("expected test connection row to stay on one line, got height %d in %q", got, ansi.Strip(line))
			}
			return
		}
	}
	t.Fatal("expected test connection row to be present")
}

func TestSettingsHintsWrapWithoutEllipsis(t *testing.T) {
	s := newSettings(config.DefaultConfig(), settingsUpdateState{})
	s.setActiveSection(ssDisplay)
	s.setFocusedField(sfDisplayDensity)

	width := 44
	body := s.viewSectionBody(width, newManagerChrome(64, CatppuccinMocha, false))
	var hintLines []string
	collecting := false
	for _, line := range body.lines {
		stripped := ansi.Strip(line)
		if strings.Contains(stripped, "comfortable") {
			collecting = true
		}
		if collecting {
			if strings.TrimSpace(stripped) == "" {
				break
			}
			hintLines = append(hintLines, stripped)
		}
	}
	text := strings.Join(hintLines, "\n")

	if len(hintLines) == 0 || !strings.HasPrefix(hintLines[0], "  · ") {
		t.Fatalf("expected hint to start at label column, got %q", text)
	}
	if strings.Contains(text, "...") || strings.Contains(text, "…") {
		t.Fatalf("expected wrapped hints without ellipsis, got %q", text)
	}
	for _, want := range []string{
		"comfortable",
		"adds vertical",
		"compact",
		"small",
		"terminals",
	} {
		if !strings.Contains(text, want) {
			t.Fatalf("expected wrapped hint to contain %q, got %q", want, text)
		}
	}
	for _, line := range body.lines {
		if got := lipgloss.Width(line); got > width {
			t.Fatalf("expected settings line width <= %d, got %d in %q", width, got, ansi.Strip(line))
		}
	}
}

func TestSettingsAITestConnectionStatusStatesRender(t *testing.T) {
	cfg := config.DefaultConfig()
	cfg.AI.Provider = "openai"

	tests := []struct {
		name      string
		configure func(*Settings)
		want      string
	}{
		{
			name:      "idle",
			configure: func(s *Settings) {},
			want:      "○ ready",
		},
		{
			name:      "pending",
			configure: func(s *Settings) { s.aiValidatePending = true },
			want:      "◔ checking",
		},
		{
			name:      "success",
			configure: func(s *Settings) { s.aiTestOk = true },
			want:      "● ok",
		},
		{
			name:      "error",
			configure: func(s *Settings) { s.aiTestError = "bad key" },
			want:      "● failed",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			s := newSettings(cfg, settingsUpdateState{})
			s.setActiveSection(ssAI)
			tt.configure(&s)

			body := s.viewSectionBody(56, newManagerChrome(72, CatppuccinMocha, false))
			text := ansi.Strip(strings.Join(body.lines, "\n"))
			if !strings.Contains(text, tt.want) {
				t.Fatalf("expected status %q, got %q", tt.want, text)
			}
		})
	}
}

func TestSettingsAITestConnectionStatusUsesASCIIFallbacks(t *testing.T) {
	cfg := config.DefaultConfig()
	cfg.AI.Provider = "openai"

	s := newSettings(cfg, settingsUpdateState{})
	s.setActiveSection(ssAI)
	s.aiValidatePending = true

	body := s.viewSectionBody(56, newManagerChrome(72, CatppuccinMocha, true))
	text := ansi.Strip(strings.Join(body.lines, "\n"))
	if !strings.Contains(text, "... checking") {
		t.Fatalf("expected ASCII pending indicator, got %q", text)
	}

	s.aiValidatePending = false
	s.aiTestOk = true
	body = s.viewSectionBody(56, newManagerChrome(72, CatppuccinMocha, true))
	text = ansi.Strip(strings.Join(body.lines, "\n"))
	if !strings.Contains(text, "OK ok") {
		t.Fatalf("expected ASCII success indicator, got %q", text)
	}
}

func TestSettingsSavePathRowStaysSingleLineInNarrowPane(t *testing.T) {
	cfg := config.DefaultConfig()
	cfg.AI.Provider = "openai"
	cfg.AI.SavePath = "~/summaries/export"

	s := newSettings(cfg, settingsUpdateState{})
	s.setActiveSection(ssAI)
	s.setFocusedField(sfSavePath)

	body := s.viewSectionBody(48, newManagerChrome(64, CatppuccinMocha, false))
	for _, line := range body.lines {
		if strings.Contains(ansi.Strip(line), "~/summaries/export") {
			if got := lipgloss.Height(line); got != 1 {
				t.Fatalf("expected save path row to stay on one line, got height %d in %q", got, ansi.Strip(line))
			}
			return
		}
	}
	t.Fatal("expected save path row to be present")
}

func TestSettingsAIMarkReadRowStaysSingleLineInNarrowPane(t *testing.T) {
	cfg := config.DefaultConfig()
	cfg.AI.Provider = "openai"

	s := newSettings(cfg, settingsUpdateState{})
	s.setActiveSection(ssAI)
	s.setFocusedField(sfMarkReadOnSummarize)

	body := s.viewSectionBody(48, newManagerChrome(64, CatppuccinMocha, false))
	stripped := ansi.Strip(strings.Join(body.lines, "\n"))
	if strings.Contains(stripped, "Mark read on\n") || strings.Contains(stripped, "\nsummarize") {
		t.Fatalf("expected mark-read label not to split across lines, got %q", stripped)
	}
	for _, line := range body.lines {
		if strings.Contains(ansi.Strip(line), "Mark read on summarize") {
			if got := lipgloss.Height(line); got != 1 {
				t.Fatalf("expected mark-read row to stay on one line, got height %d in %q", got, ansi.Strip(line))
			}
			return
		}
	}
	t.Fatal("expected mark-read row to be present")
}

func TestSettingsAdvancedSectionShowsFeedMaxSizeField(t *testing.T) {
	cfg := config.DefaultConfig()

	s := newSettings(cfg, settingsUpdateState{})
	s.setActiveSection(ssAdvanced)

	view := ansi.Strip(s.View(96, 24, newManagerChrome(96, CatppuccinMocha, false)))

	if !strings.Contains(view, "Max body size (MiB)") {
		t.Fatalf("expected advanced settings view to contain feed max size, got %q", view)
	}
	for _, unwanted := range []string{"GReader API URL", "Login", "Password", "Source"} {
		if strings.Contains(view, unwanted) {
			t.Fatalf("expected feeds settings view to hide %q, got %q", unwanted, view)
		}
	}
}

func TestSettingsApplyToPreservesAccountConfig(t *testing.T) {
	cfg := config.DefaultConfig()
	cfg.Accounts = []config.AccountConfig{{
		Name:     "Personal",
		IMAPHost: "imap.example.com",
		IMAPPort: 993,
		IMAPTLS:  true,
		SMTPHost: "smtp.example.com",
		SMTPPort: 587,
		SMTPTLS:  true,
		User:     "alice",
		Password: "secret",
		From:     "alice@example.com",
	}}

	s := newSettings(cfg, settingsUpdateState{})
	got := s.ApplyTo(cfg)

	if len(got.Accounts) != len(cfg.Accounts) || !got.Accounts[0].Equal(cfg.Accounts[0]) {
		t.Fatalf("expected settings save to preserve account config, got %#v want %#v", got.Accounts, cfg.Accounts)
	}
}

func TestSettingsApplyToPreservesSavedAIKeysWhenDraftsAreEmpty(t *testing.T) {
	cfg := config.DefaultConfig()
	cfg.AI.OpenAIKey = "sk-old-openai"
	cfg.AI.ClaudeKey = "sk-ant-old"
	cfg.AI.GeminiKey = "AIzaOld"

	s := newSettings(cfg, settingsUpdateState{})
	s.openaiInput.SetValue("")
	s.claudeInput.SetValue("")
	s.geminiInput.SetValue("")

	got := s.ApplyTo(cfg)

	if got.AI.OpenAIKey != cfg.AI.OpenAIKey {
		t.Fatalf("expected empty OpenAI draft to preserve saved key, got %q", got.AI.OpenAIKey)
	}
	if got.AI.ClaudeKey != cfg.AI.ClaudeKey {
		t.Fatalf("expected empty Claude draft to preserve saved key, got %q", got.AI.ClaudeKey)
	}
	if got.AI.GeminiKey != cfg.AI.GeminiKey {
		t.Fatalf("expected empty Gemini draft to preserve saved key, got %q", got.AI.GeminiKey)
	}
}

func TestSettingsManualInstallCommandRendersBlock(t *testing.T) {
	cfg := config.DefaultConfig()
	s := newSettings(cfg, settingsUpdateState{
		currentVersion: "v1.0.0",
		latestVersion:  "v1.1.0",
		state:          updateStateNeedsElevation,
		manualCommand:  "sudo install -m 0755 /tmp/tide /usr/local/bin/tide",
	})
	s.setActiveSection(ssUpdates)
	s.setFocusedPane(settingsPaneDetail)
	s.setFocusedField(sfUpdateManualCommand)

	view := ansi.Strip(s.View(80, 40, newManagerChrome(80, CatppuccinMocha, false)))
	if !strings.Contains(view, "Copy Command") {
		t.Fatalf("expected Copy Command label, got %q", view)
	}
	if !strings.Contains(view, "sudo install") {
		t.Fatalf("expected command text in view, got %q", view)
	}
	if !strings.Contains(view, "│") {
		t.Fatalf("expected bordered code block in view, got %q", view)
	}
	if !strings.Contains(view, "Ignore") {
		t.Fatalf("expected Ignore when update is available with manual install, got %q", view)
	}
	if strings.Contains(view, "Update now") {
		t.Fatalf("did not expect Update now when manual install is required, got %q", view)
	}
}

func TestSettingsManualInstallCopyKeySetsAction(t *testing.T) {
	cfg := config.DefaultConfig()
	s := newSettings(cfg, settingsUpdateState{
		manualCommand: "echo hello",
	})
	s.setFocusedPane(settingsPaneDetail)
	s.setActiveSection(ssUpdates)
	s.setFocusedField(sfUpdateManualCommand)

	next, _, _ := s.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'c'}}, DefaultKeys)
	if got := next.takeAction(); got != settingsActionCopyManualInstall {
		t.Fatalf("expected copy manual install action, got %v", got)
	}
}

// settingsOverlayWidth returns the outer width of the Settings box in a
// rendered screen, measured along its top border.
func settingsOverlayWidth(t *testing.T, screen string) int {
	t.Helper()
	for _, line := range strings.Split(ansi.Strip(screen), "\n") {
		if !strings.Contains(line, "tidemail · settings") {
			continue
		}
		start := strings.Index(line, "╭")
		end := strings.LastIndex(line, "╮")
		if start < 0 || end < start {
			break
		}
		return lipgloss.Width(line[start : end+len("╮")])
	}
	t.Fatalf("settings overlay not found in:\n%s", ansi.Strip(screen))
	return 0
}

// Issue #30: on a wide terminal Settings stayed 62 columns wide, leaving
// controls so little room that theme names and hints were cut off.
func TestSettingsOverlayGrowsWithTerminal(t *testing.T) {
	cases := []struct {
		termW, want int
	}{
		{termW: 200, want: 96 + 2}, // + the panel border
		{termW: 70, want: 70 - 4 + 2},
	}
	for _, tc := range cases {
		m := NewModel(nil, config.DefaultConfig(), "dev", false)
		m.width, m.height = tc.termW, 50
		m.overlay = overlaySettings
		if got := settingsOverlayWidth(t, m.View()); got != tc.want {
			t.Errorf("terminal %d cols: settings box is %d wide, want %d", tc.termW, got, tc.want)
		}
	}
}

func TestSettingsAtMaxWidthDoesNotTruncate(t *testing.T) {
	cfg := config.DefaultConfig()
	cfg.Theme = "catppuccin-mocha"
	w := settingsOverlayMaxW
	chrome := newManagerChrome(w, CatppuccinMocha, false)
	for _, section := range []settingsSection{ssDisplay, ssAdvanced, ssAbout} {
		s := newSettings(cfg, settingsUpdateState{})
		s.setActiveSection(section)
		s.setFocusedPane(settingsPaneDetail)
		view := ansi.Strip(s.View(w, 40, chrome))
		if strings.Contains(view, "…") {
			t.Errorf("section %d truncated at width %d:\n%s", section, w, view)
		}
	}
}

func TestSettingsImagesPicker(t *testing.T) {
	for _, initial := range []string{"", "auto", "off"} {
		t.Run(initial, func(t *testing.T) {
			cfg := config.DefaultConfig()
			cfg.Display.Images = initial
			s := newSettings(cfg, settingsUpdateState{})
			s.setFocusedPane(settingsPaneDetail)
			s.setFocusedField(sfImages)
			view := s.View(80, 30, newManagerChrome(80, CatppuccinMocha, false))
			if !strings.Contains(view, "Images") {
				t.Fatal("Images picker missing")
			}
			s, _, _ = s.Update(tea.KeyMsg{Type: tea.KeyRight}, DefaultKeys)
			want := "off"
			if initial == "off" {
				want = "auto"
			}
			if got := s.ApplyTo(cfg).Display.Images; got != want {
				t.Fatalf("got %q, want %q", got, want)
			}
		})
	}
}

func TestSettingsImagesCapabilityMarker(t *testing.T) {
	lipgloss.SetColorProfile(termenv.TrueColor)
	t.Cleanup(func() { lipgloss.SetColorProfile(termenv.Ascii) })

	render := func(supported bool, chrome managerChrome) string {
		s := newSettings(config.DefaultConfig(), settingsUpdateState{})
		s.setFocusedPane(settingsPaneDetail)
		s.setFocusedField(sfImages)
		s.imagesSupported = supported
		return s.View(80, 40, chrome)
	}

	chrome := newManagerChrome(80, CatppuccinMocha, false)
	supported := lineContaining(t, render(true, chrome), "Terminal: inline images supported.")
	if !strings.Contains(supported, foreground(t, chrome.successFg)) {
		t.Fatalf("expected a green marker on the supported line, got %q", supported)
	}

	unsupported := lineContaining(t, render(false, chrome), "Terminal: inline images unsupported")
	if !strings.Contains(unsupported, foreground(t, chrome.errorFg)) {
		t.Fatalf("expected a red marker on the unsupported line, got %q", unsupported)
	}
	if !strings.Contains(unsupported, foreground(t, chrome.text)) {
		t.Fatalf("expected the focused capability hint body to use normal text, got %q", unsupported)
	}

	s := newSettings(config.DefaultConfig(), settingsUpdateState{})
	s.setActiveSection(ssDisplay)
	s.setFocusedField(sfBrowser)
	s.imagesSupported = false
	unfocused := lineContaining(t, strings.Join(s.viewSectionBody(80, chrome).lines, "\n"), "Terminal: inline images unsupported")
	if !strings.Contains(unfocused, foreground(t, chrome.errorFg)) {
		t.Fatalf("expected the unfocused capability marker to stay red, got %q", unfocused)
	}
	if !strings.Contains(unfocused, foreground(t, chrome.muted)) {
		t.Fatalf("expected the unfocused capability hint body to stay muted, got %q", unfocused)
	}

	plain := newManagerChrome(80, CatppuccinMocha, true)
	plainLine := lineContaining(t, render(true, plain), "Terminal: inline images supported.")
	if !strings.Contains(plainLine, "OK") {
		t.Fatalf("expected an ASCII marker in plain UI, got %q", plainLine)
	}
}

func TestSettingsFieldHelpBrightensOnlyWithOwningFocus(t *testing.T) {
	trueColor(t)

	s := newSettings(config.DefaultConfig(), settingsUpdateState{})
	s.setActiveSection(ssEditor)
	chrome := newManagerChrome(80, CatppuccinMocha, false)
	const hint = "Wraps compose text between words"

	s.setFocusedField(sfComposeWordWrap)
	focused := lineContaining(t, strings.Join(s.viewSectionBody(80, chrome).lines, "\n"), hint)
	if !strings.Contains(focused, foreground(t, chrome.text)) {
		t.Fatalf("expected focused field help to use normal text, got %q", focused)
	}
	if textIsFaint(t, focused, hint) {
		t.Fatalf("expected focused field help not to be faint, got %q", focused)
	}

	s.setFocusedField(sfComposeSearchRegex)
	unfocused := lineContaining(t, strings.Join(s.viewSectionBody(80, chrome).lines, "\n"), hint)
	if !strings.Contains(unfocused, foreground(t, chrome.muted)) {
		t.Fatalf("expected unfocused field help to use muted text, got %q", unfocused)
	}
	if !textIsFaint(t, unfocused, hint) {
		t.Fatalf("expected unfocused field help to be faint, got %q", unfocused)
	}
}

func TestImageSupportMarker(t *testing.T) {
	if got := imageSupportMarker(true, aiConnectionSuccess); got != "OK" {
		t.Fatalf("plain success marker = %q, want OK", got)
	}
	if got := imageSupportMarker(true, aiConnectionError); got != "ERR" {
		t.Fatalf("plain error marker = %q, want ERR", got)
	}
	if got := imageSupportMarker(false, aiConnectionSuccess); got != "●" {
		t.Fatalf("unicode success marker = %q, want ●", got)
	}
	if got := imageSupportMarker(false, aiConnectionIdle); got != "○" {
		t.Fatalf("unicode neutral marker = %q, want ○", got)
	}
}

func TestSettingsCLISwitchesToggleAndApply(t *testing.T) {
	cfg := config.DefaultConfig()
	s := newSettings(cfg, settingsUpdateState{})
	if s.cliQuitAfterSend || s.cliSkipReview || !s.cliSignature {
		t.Fatal("settings should start from the config defaults")
	}
	s.setActiveSection(ssCLI)
	s.setFocusedPane(settingsPaneDetail)
	for _, field := range []settingsField{sfCLIQuitAfterSend, sfCLISkipReview, sfCLISignature} {
		s.setFocusedField(field)
		s, _, _ = s.Update(tea.KeyMsg{Type: tea.KeySpace}, DefaultKeys)
	}
	got := s.ApplyTo(cfg).Display
	if !got.CLIQuitAfterSend || !got.CLISkipReview || got.CLISignature {
		t.Fatalf("toggles not applied: %+v", got)
	}
}

func TestSettingsDownloadDirIsTypedAndSaved(t *testing.T) {
	s := newSettings(config.DefaultConfig(), settingsUpdateState{})
	s.setFocusedPane(settingsPaneDetail)
	s.focusedField = sfDownloadDir
	s.downloadDirInput.SetValue("")
	s.startTextEdit() // a text row takes typing once enter opens it

	for _, r := range "~/mail" {
		s, _, _ = s.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{r}}, DefaultKeys)
	}
	if s.focusedField != sfDownloadDir {
		t.Fatalf("the Downloads folder field should keep focus while typing, got %v", s.focusedField)
	}
	if got := s.ApplyTo(config.DefaultConfig()).DownloadDir; got != "~/mail" {
		t.Fatalf("saved download_dir = %q, want %q", got, "~/mail")
	}
}

func TestSettingsDownloadDirLoadsAndBlankMeansAutomatic(t *testing.T) {
	cfg := config.DefaultConfig()
	cfg.DownloadDir = "/data/incoming"
	s := newSettings(cfg, settingsUpdateState{})
	if got := s.downloadDirInput.Value(); got != "/data/incoming" {
		t.Fatalf("field should show the saved folder, got %q", got)
	}

	// Clearing the field returns to following the system folder, and the
	// placeholder shows what that is.
	s.downloadDirInput.SetValue("   ")
	if got := s.ApplyTo(cfg).DownloadDir; got != "" {
		t.Fatalf("a blank field should clear download_dir, got %q", got)
	}
	blank := newSettings(config.DefaultConfig(), settingsUpdateState{})
	if want := config.ResolveDownloadDir(""); blank.downloadDirInput.Placeholder != want {
		t.Fatalf("placeholder = %q, want the automatic folder %q", blank.downloadDirInput.Placeholder, want)
	}
}

func TestSettingsGeneralHoldsDownloadDirAndTheBehaviorRows(t *testing.T) {
	s := newSettings(config.DefaultConfig(), settingsUpdateState{})
	general := s.sectionFields(ssGeneral)
	b := slices.Index(general, sfBrowser)
	d := slices.Index(general, sfDownloadDir)
	if b < 0 || d != b+1 {
		t.Fatalf("Downloads folder should follow Browser command in General, got browser=%d downloads=%d", b, d)
	}
	for _, f := range []settingsField{sfConfirmQuit, sfNotifications, sfMouseSupport} {
		if !slices.Contains(general, f) {
			t.Errorf("General should hold field %v", f)
		}
	}
	// These are not about how things look, so Display no longer lists them.
	display := s.sectionFields(ssDisplay)
	for _, f := range []settingsField{sfBrowser, sfDownloadDir, sfConfirmQuit, sfNotifications, sfMouseSupport} {
		if slices.Contains(display, f) {
			t.Errorf("Display should no longer hold field %v", f)
		}
	}
}

// A highlighted text row does not take typing: j and k move past it like any
// other row (issue #225). Enter opens it, enter again keeps the edit, esc
// puts the old value back, and moving on keeps what was typed.
func TestSettingsTextRowsOpenWithEnter(t *testing.T) {
	cfg := config.DefaultConfig()
	cfg.AI.Provider = "ollama"
	cfg.AI.OllamaURL = "http://localhost:11434"
	s := newSettings(cfg, settingsUpdateState{})
	s.setActiveSection(ssAI)
	s.setFocusedPane(settingsPaneDetail)
	s.setFocusedField(sfOllamaURL)
	key := func(k tea.KeyMsg) { s, _, _ = s.Update(k, DefaultKeys) }
	runes := func(r string) tea.KeyMsg { return tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune(r)} }

	key(runes("j"))
	if s.ollamaURLInput.Value() != "http://localhost:11434" || s.focusedField == sfOllamaURL {
		t.Fatalf("j typed into the closed row or did not move: %q, field %v", s.ollamaURLInput.Value(), s.focusedField)
	}
	key(runes("k"))
	if s.focusedField != sfOllamaURL || s.ollamaURLInput.Value() != "http://localhost:11434" {
		t.Fatalf("k did not move back: field %v, %q", s.focusedField, s.ollamaURLInput.Value())
	}
	if !s.focusedTextRow() || s.isTextInput() {
		t.Fatal("the row should be highlighted, not open")
	}

	key(tea.KeyMsg{Type: tea.KeyEnter})
	if !s.isTextInput() {
		t.Fatal("enter should open the row")
	}
	key(runes("x"))
	key(tea.KeyMsg{Type: tea.KeyEsc})
	if s.isTextInput() || s.ollamaURLInput.Value() != "http://localhost:11434" || s.focusedPane != settingsPaneDetail {
		t.Fatalf("esc should undo and stay on the row: %q open=%v pane %v", s.ollamaURLInput.Value(), s.isTextInput(), s.focusedPane)
	}

	key(tea.KeyMsg{Type: tea.KeyEnter})
	key(tea.KeyMsg{Type: tea.KeyBackspace})
	key(runes("9"))
	key(tea.KeyMsg{Type: tea.KeyEnter})
	if s.isTextInput() || s.ollamaURLInput.Value() != "http://localhost:11439" {
		t.Fatalf("enter should keep the edit: %q open=%v", s.ollamaURLInput.Value(), s.isTextInput())
	}

	key(tea.KeyMsg{Type: tea.KeyEnter})
	key(runes("0"))
	key(tea.KeyMsg{Type: tea.KeyDown})
	if s.isTextInput() || s.ollamaURLInput.Value() != "http://localhost:114390" {
		t.Fatalf("moving on should keep the edit and close the row: %q open=%v", s.ollamaURLInput.Value(), s.isTextInput())
	}
	if got := s.ApplyTo(cfg).AI.OllamaURL; got != "http://localhost:114390" {
		t.Fatalf("saved URL %q", got)
	}
}

func TestSettingsTextRowHints(t *testing.T) {
	chrome := newManagerChrome(120, CatppuccinMocha, false)
	s := newSettings(config.DefaultConfig(), settingsUpdateState{})
	s.setActiveSection(ssGeneral)
	s.setFocusedPane(settingsPaneDetail)
	s.setFocusedField(sfBrowser)
	if h := ansi.Strip(s.viewHints(120, chrome)); !strings.Contains(h, "enter") || !strings.Contains(h, "edit") {
		t.Fatalf("closed text row hints: %q", h)
	}
	s.startTextEdit()
	if h := ansi.Strip(s.viewHints(120, chrome)); !strings.Contains(h, "done") || !strings.Contains(h, "undo") {
		t.Fatalf("open text row hints: %q", h)
	}
}

package ui

import (
	"strings"
	"testing"

	"github.com/allisonhere/tidemail/internal/config"
	"github.com/allisonhere/tidemail/internal/filter"
	tea "github.com/charmbracelet/bubbletea"
)

func TestFiltersSectionFollowsAI(t *testing.T) {
	if ssFilters != ssAI+1 {
		t.Fatalf("Filters section is %d, want right after AI (%d)", ssFilters, ssAI+1)
	}
	if settingsSectionLabels[ssFilters] != "FILTERS" {
		t.Fatalf("label = %q", settingsSectionLabels[ssFilters])
	}
}

func filtersSettingsText(t *testing.T, s Settings) string {
	t.Helper()
	chrome := newManagerChrome(80, CatppuccinMocha, false)
	return strings.Join(s.viewSectionBody(80, chrome).lines, "\n")
}

func TestFiltersSectionListsRulesAndStates(t *testing.T) {
	m, database := filterListModel(t)
	rules, _ := database.ListRules()
	rules[1].Enabled = false
	if _, err := database.UpsertRule(rules[1]); err != nil {
		t.Fatal(err)
	}
	m.settings = newSettings(m.cfg, settingsUpdateState{})
	m.loadSettingsFilters()
	m.settings.setActiveSection(ssFilters)

	text := filtersSettingsText(t, m.settings)
	for _, want := range []string{"Run filters on new mail", "2 filters, 1 on", "from contains \"substack.com\"", "Manage filters", "Build by hand", "Describe in English", "needs an AI provider"} {
		if !strings.Contains(text, want) {
			t.Errorf("section missing %q:\n%s", want, text)
		}
	}

	m.settings.providerIdx = 4
	if text := filtersSettingsText(t, m.settings); strings.Contains(text, "needs an AI provider") {
		t.Errorf("with a provider the describe row should not say it needs one:\n%s", text)
	}

	empty := newSettings(config.DefaultConfig(), settingsUpdateState{})
	empty.setActiveSection(ssFilters)
	if text := filtersSettingsText(t, empty); !strings.Contains(text, "No filters yet") {
		t.Errorf("empty section should explain itself:\n%s", text)
	}
}

func TestMasterSwitchSavesToConfig(t *testing.T) {
	s := newSettings(config.DefaultConfig(), settingsUpdateState{})
	if !s.filtersEnabled {
		t.Fatal("filters should be on by default")
	}
	s.setActiveSection(ssFilters)
	s.setFocusedPane(settingsPaneDetail)
	s.setFocusedField(sfFiltersEnabled)
	next, _, _ := s.Update(tea.KeyMsg{Type: tea.KeyEnter}, DefaultKeys)
	if next.filtersEnabled || next.ApplyTo(config.DefaultConfig()).Display.FiltersEnabled {
		t.Fatal("enter should switch filters off and save that")
	}
}

func TestFiltersSectionActions(t *testing.T) {
	for field, want := range map[settingsField]settingsAction{
		sfFiltersManage:   settingsActionOpenFilters,
		sfFiltersBuild:    settingsActionBuildFilter,
		sfFiltersDescribe: settingsActionDescribeFilter,
	} {
		s := newSettings(config.DefaultConfig(), settingsUpdateState{})
		s.setActiveSection(ssFilters)
		s.setFocusedPane(settingsPaneDetail)
		s.setFocusedField(field)
		next, _, _ := s.Update(tea.KeyMsg{Type: tea.KeyEnter}, DefaultKeys)
		if got := next.takeAction(); got != want {
			t.Errorf("field %d: action %v, want %v", field, got, want)
		}
	}
}

func TestOpeningFiltersFromSettingsReturnsThere(t *testing.T) {
	m, _ := filterListModel(t)
	m.overlay = overlaySettings
	m.settings = newSettings(m.cfg, settingsUpdateState{})

	next, _ := m.openFiltersFromSettings(settingsActionOpenFilters)
	m = next.(Model)
	if m.overlay != overlayFilterManager || m.filterManager.origin != overlaySettings {
		t.Fatalf("overlay %v, origin %v", m.overlay, m.filterManager.origin)
	}
	m, _ = sendFormKey(t, m, tea.KeyMsg{Type: tea.KeyEsc})
	if m.overlay != overlaySettings {
		t.Fatalf("esc went to overlay %v, want Settings", m.overlay)
	}

	// Build by hand opens the form directly.
	next, _ = m.openFiltersFromSettings(settingsActionBuildFilter)
	if got := next.(Model).filterManager.mode; got != fmForm {
		t.Fatalf("build opened mode %v, want the form", got)
	}
	// Describe without an AI provider goes to AI settings instead of failing later.
	next, _ = m.openFiltersFromSettings(settingsActionDescribeFilter)
	m2 := next.(Model)
	if m2.overlay != overlaySettings || m2.settings.activeSection != ssAI {
		t.Fatalf("describe without AI: overlay %v, section %v", m2.overlay, m2.settings.activeSection)
	}
	// With one, it starts the description flow.
	m.settings.providerIdx = 4
	next, _ = m.openFiltersFromSettings(settingsActionDescribeFilter)
	if got := next.(Model).filterManager.mode; got != fmPickAccount {
		t.Fatalf("describe opened mode %v, want the account picker", got)
	}
}

func TestPausedFiltersDoNotRerunOnAnnotations(t *testing.T) {
	m, database, inboxID, msgID := taggedInboxModel(t)
	accountID := m.mailboxByID(inboxID).AccountID
	saveTagRule(t, database, accountID, filterCondition("reply"))
	if err := database.ReplacePluginAnnotations("smart", msgID, nil); err != nil {
		t.Fatal(err)
	}
	m.cfg.Display.FiltersEnabled = false
	if cmd := m.applyTagRulesToMessageCmd(msgID); cmd != nil {
		t.Fatal("paused filters must not act when annotations arrive")
	}
}

func filterCondition(tag string) filter.Condition {
	return filter.Condition{Field: filter.FieldTag, Op: filter.OpHas, Value: tag}
}

// The hint on an action row must not touch its ENTER badge.
func TestActionRowHasASpaceAfterTheBadge(t *testing.T) {
	s := newSettings(config.DefaultConfig(), settingsUpdateState{})
	chrome := newManagerChrome(80, CatppuccinMocha, false)
	row := s.renderActionRow("Manage filters", "edit, turn on or off", false, 80, chrome)
	badge := s.renderBadge("ENTER", false, chrome)
	plain := ansiEscapes.ReplaceAllString(row, "")
	plainBadge := ansiEscapes.ReplaceAllString(badge, "")
	i := strings.Index(plain, plainBadge)
	if i < 0 {
		t.Fatalf("badge not found in %q", plain)
	}
	after := plain[i+len(plainBadge):]
	if !strings.HasPrefix(after, " edit") {
		t.Fatalf("hint should follow the badge after one space, got %q", after)
	}
}

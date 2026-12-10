package ui

import (
	"fmt"

	tea "github.com/charmbracelet/bubbletea"
)

// Settings → Filters: a place to find filters, see what is set up, and start a
// new one. Editing happens in the filter manager, which this opens.

// settingsFilterLimit caps the rules the section lists; the manager has them all.
const settingsFilterLimit = 6

// settingsFilterRule is one saved filter as the section shows it.
type settingsFilterRule struct {
	enabled bool
	scope   string
	summary string
}

// loadSettingsFilters reads the saved rules for the Filters section. Settings
// itself has no database, so the model fills this in whenever it opens.
func (m *Model) loadSettingsFilters() {
	m.settings.filterRules = nil
	if m.db == nil {
		return
	}
	records, err := m.db.ListRules()
	if err != nil {
		return
	}
	for _, rec := range records {
		scope := "all"
		if rec.AccountID != 0 {
			scope = m.accountName(rec.AccountID)
		}
		m.settings.filterRules = append(m.settings.filterRules, settingsFilterRule{enabled: rec.Enabled, scope: scope, summary: ruleLabel(rec)})
	}
}

func (b *settingsFormBuilder) addFiltersSection() {
	s := b.s
	b.addHint("Filters move, archive, mark read, or delete mail as it arrives. They run on your computer; AI is only used to help write them.")
	b.addBlank()
	b.addToggle("Run filters on new mail", s.filtersEnabled, sfFiltersEnabled)
	b.addFieldHint(sfFiltersEnabled, "Off pauses every filter on arriving mail. Testing and running a filter by hand in Manage filters still work.")
	b.addBlank()

	b.addGroup("Your filters")
	if len(s.filterRules) == 0 {
		b.addHint("No filters yet. For example: move newsletters from substack to Reading.")
		b.addBlank()
	} else {
		on := 0
		for _, r := range s.filterRules {
			if r.enabled {
				on++
			}
		}
		noun := "filters"
		if len(s.filterRules) == 1 {
			noun = "filter"
		}
		b.addHint(fmt.Sprintf("%d %s, %d on", len(s.filterRules), noun, on))
		for i, r := range s.filterRules {
			if i == settingsFilterLimit {
				b.addHint(fmt.Sprintf("+%d more in Manage filters", len(s.filterRules)-settingsFilterLimit))
				break
			}
			mark := "○ "
			if r.enabled {
				mark = "● "
			}
			// One line each: a long rule is cut, not wrapped under its neighbor.
			summary := truncate(r.summary, max(10, b.width-formLabelWidth(b.width)-6))
			b.addLine(s.renderValueRow(mark+r.scope, summary, false, b.width, b.chrome))
		}
		b.addBlank()
	}
	b.addAction("Manage filters", "edit, turn on or off, test, run, reorder, delete", sfFiltersManage)

	b.addGroup("Create a filter")
	b.addAction("Build by hand", "pick fields, tags and folders from lists; no AI needed", sfFiltersBuild)
	describeHint := "write it in plain English; the AI drafts the rule for you to review"
	if s.providerIdx == 0 {
		describeHint = "needs an AI provider; this takes you to AI settings"
	}
	b.addAction("Describe in English", describeHint, sfFiltersDescribe)
}

// openFiltersFromSettings opens the filter manager from Settings, at the step
// the chosen row names. Esc comes back to Settings.
func (m Model) openFiltersFromSettings(action settingsAction) (tea.Model, tea.Cmd) {
	if action == settingsActionDescribeFilter && m.settings.providerIdx == 0 {
		m.settings.setActiveSection(ssAI)
		m.setStatus("Set up an AI provider to describe filters in English", false)
		return m, m.clearStatusCmd()
	}
	m.filterManager = m.newFilterManager()
	m.filterManager.origin = overlaySettings
	m.overlay = overlayFilterManager
	switch action {
	case settingsActionDescribeFilter:
		m = m.startFilterDescribe()
	case settingsActionBuildFilter:
		m = m.startFilterForm()
	}
	return m, nil
}

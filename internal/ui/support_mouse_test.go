package ui

import (
	"github.com/allisonhere/tidemail/internal/config"
	"strconv"
	"testing"
)

// withSupportPage lists the hidden Support page for one test.
func withSupportPage(t *testing.T) {
	t.Helper()
	was := showSupportPage
	showSupportPage = true
	t.Cleanup(func() { showSupportPage = was })
}

func supportMouseModel(t *testing.T) Model {
	t.Helper()
	withSupportPage(t)
	m := mouseTestModel(t)
	next, _ := m.executeCommand("support")
	m = next.(Model)
	if m.overlay != overlaySettings || m.settings.activeSection != ssSupport {
		t.Fatalf("Support did not open: overlay=%v section=%v", m.overlay, m.settings.activeSection)
	}
	return m
}

// Each Support button, and each About button, is clickable over all three of
// its rows, and one click presses it: no focus-first click.
func TestSettingsButtonsClickInOneGo(t *testing.T) {
	m := supportMouseModel(t)
	_ = m.View()
	for _, field := range []settingsField{supportOpenField(0), supportCopyField(0), supportOpenField(1)} {
		id := settingsHitButton + strconv.Itoa(int(field))
		rows := map[int]bool{}
		for _, h := range m.overlayHits.hits {
			if h.id == id {
				rows[h.row] = true
			}
		}
		if len(rows) != 3 {
			t.Errorf("button %v is clickable on %d rows, want its 3", field, len(rows))
			continue
		}
		next, cmd := m.Update(clickOverlayHit(t, m, id))
		got := next.(Model)
		if got.settings.focusedField != field || cmd == nil {
			t.Errorf("click on %v: focused %v, cmd nil=%v; want it focused and pressed", field, got.settings.focusedField, cmd == nil)
		}
	}
}

func TestAboutButtonsClick(t *testing.T) {
	m := supportMouseModel(t)
	m.settings.setActiveSection(ssAbout)
	_ = m.View()
	for _, field := range []settingsField{sfAboutSupport, sfAboutRepo, sfAboutIssues} {
		next, cmd := m.Update(clickOverlayHit(t, m, settingsHitButton+strconv.Itoa(int(field))))
		got := next.(Model)
		if field == sfAboutSupport {
			if got.settings.activeSection != ssSupport {
				t.Errorf("About Support click opened section %v, want Support", got.settings.activeSection)
			}
			continue
		}
		if cmd == nil {
			t.Errorf("click on %v did nothing", field)
		}
	}
}

// The plain Support page builds its buttons with lipgloss; each row of each
// must still resolve to its button after joining and centering.
func TestPlainSupportButtonsAreMarked(t *testing.T) {
	s := newSettings(config.DefaultConfig(), settingsUpdateState{})
	chrome := newManagerChrome(100, CatppuccinMocha, false)
	for _, width := range []int{80, 20} { // side by side, then stacked
		hitMarking = true
		out, _ := s.renderSupportButtons(supportLinks[0], 0, width, chrome)
		hitMarking = false
		_, hits := extractHits(out)
		rows := map[string]map[int]bool{}
		for _, h := range hits {
			if rows[h.id] == nil {
				rows[h.id] = map[int]bool{}
			}
			rows[h.id][h.row] = true
		}
		for _, field := range []settingsField{supportOpenField(0), supportCopyField(0)} {
			if got := len(rows[settingsHitButton+strconv.Itoa(int(field))]); got != 3 {
				t.Errorf("width %d: button %v marked on %d rows, want 3", width, field, got)
			}
		}
	}
}

// About and Support animate on a tick chain started by switching to them.
// Clicking the section in the list must start it, as the arrow keys do, or the
// page sits frozen on its first frame.
func TestSectionClickStartsAnimation(t *testing.T) {
	withSupportPage(t)
	for _, section := range []settingsSection{ssAbout, ssSupport} {
		m := settingsMouseModel(t)
		next, cmd := m.Update(clickOverlayHit(t, m, settingsHitSection+strconv.Itoa(int(section))))
		if next.(Model).settings.activeSection != section {
			t.Fatalf("click did not open section %v", section)
		}
		if cmd == nil {
			t.Fatalf("clicking section %v started no animation", section)
		}
		// Clicking the page that is already open must not start a second chain,
		// which would double the animation speed.
		m = next.(Model)
		if _, again := m.Update(clickOverlayHit(t, m, settingsHitSection+strconv.Itoa(int(section)))); again != nil {
			t.Fatalf("re-clicking section %v started another tick chain", section)
		}
	}
}

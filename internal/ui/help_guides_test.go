package ui

import (
	"strings"
	"testing"

	"github.com/charmbracelet/bubbles/viewport"
	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/x/ansi"
)

func guideType(m Model, s string) Model {
	return helpPress(m, tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune(s)})
}

func TestHelpGuideSearchAndScroll(t *testing.T) {
	m := guideType(helpModel(t, 70, 22), "g")
	m = guideType(guideType(m, "/"), "StOp WaItInG")
	m = helpPress(m, tea.KeyMsg{Type: tea.KeyEnter})
	if got := m.helpVP.View(); !strings.Contains(got, "Stop waiting") || m.helpVP.AtTop() {
		t.Fatalf("expected a jump to the Stop waiting passage, got %q", got)
	}
	first := m.helpVP.YOffset
	m = guideType(m, "n")
	if m.helpVP.YOffset <= first {
		t.Error("next match didn't reveal the following passage")
	}
	m = guideType(m, "N")
	if m.helpVP.YOffset != first {
		t.Error("previous match didn't return to the same passage")
	}
	m = helpPress(m, tea.KeyMsg{Type: tea.KeyRight})
	m = helpPress(m, tea.KeyMsg{Type: tea.KeyPgDown})
	if m.helpVP.YOffset < first+m.helpVP.Height-1 {
		t.Error("Page Down didn't advance a page")
	}
	m = helpPress(m, tea.KeyMsg{Type: tea.KeyEnd})
	next, _ := m.Update(tea.WindowSizeMsg{Width: 104, Height: 30})
	m = next.(Model)
	if !m.helpVP.AtBottom() {
		t.Error("resize lost the end of the guide")
	}
	m = helpPress(m, tea.KeyMsg{Type: tea.KeyEsc})
	m = guideType(guideType(m, "/"), "zzzzzxyzzy")
	if !strings.Contains(m.helpVP.View(), "No guides match") {
		t.Fatalf("missing empty state: %q", m.helpVP.View())
	}
	m = helpPress(m, tea.KeyMsg{Type: tea.KeyEsc})
	m = guideType(m, "g")
	if m.helpGuides != nil || m.helpSearchInput.Value() != "" || !m.helpOnGuidesRow() {
		t.Error("switching back should show the shortcuts, unfiltered, on the Guides row")
	}
}

func TestHelpGuideLinksAndBack(t *testing.T) {
	m := guideType(helpModel(t, 110, 40), "g")
	m.cfg.Display.MouseSupport = true
	next, _ := m.Update(clickOverlayHit(t, m, "guidelink:0"))
	m = next.(Model)
	if got := m.helpVP.View(); !strings.Contains(got, "Getting started") || strings.Contains(got, "images/") {
		t.Fatalf("expected a readable first guide without image paths: %q", got)
	}
	m = helpPress(m, tea.KeyMsg{Type: tea.KeyTab})
	m = helpPress(m, tea.KeyMsg{Type: tea.KeyEnter})
	if !strings.Contains(m.helpVP.View(), "Windows (experimental)") || m.helpVP.AtTop() {
		t.Fatalf("local link didn't navigate to a section: %q", m.helpVP.View())
	}
	next, _ = m.Update(tea.WindowSizeMsg{Width: 74, Height: 29})
	m = helpPress(next.(Model), tea.KeyMsg{Type: tea.KeyBackspace})
	if !strings.Contains(m.helpVP.View(), "Installation") {
		t.Fatalf("back lost the source link: %q", m.helpVP.View())
	}
	m = guideType(m, "q")
	if m.overlay != overlayNone {
		t.Error("q did not dismiss Help")
	}
}

func TestHelpGuideReflowAndDestinations(t *testing.T) {
	g := guideReader{sections: guideLibrary()}
	anchors := map[string]map[string]int{}
	var links []guideLink
	for i, section := range g.sections {
		vp := viewport.New(39, 16)
		g.layout(&vp, i)
		anchors[section.guide.slug+".md"] = g.anchors
		links = append(links, g.links...)
		for _, row := range g.rows {
			if ansi.StringWidth(row.text) > vp.Width-2 {
				t.Errorf("%s clips text at narrow widths: %q", section.name, row.text)
			}
		}
	}
	for _, l := range links {
		if strings.HasPrefix(l.target, "https://") || strings.HasPrefix(l.target, "http://") {
			continue
		}
		file, anchor, _ := strings.Cut(l.target, "#")
		if file == "" {
			continue
		}
		_, found := anchors[file][anchor]
		if anchors[file] == nil || (anchor != "" && !found) {
			t.Errorf("%q doesn't lead to an offline section: %s", l.label, l.target)
		}
	}
}

package ui

import (
	"strings"
	"testing"
	"time"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"

	"github.com/allisonhere/tidemail/internal/config"
	"github.com/allisonhere/tidemail/internal/db"
)

// highlightModel has one message per colored account and the setting on.
func highlightModel(t *testing.T) Model {
	t.Helper()
	trueColor(t)
	m := mixedAccountModel(t)
	m.focused = paneMessages
	m.cfg.Display.AccountColorHighlight = true
	m.filteredMessages = []db.Message{
		{ID: 1, MailboxID: 20, Subject: "From personal", Date: time.Now()},
		{ID: 2, MailboxID: 21, Subject: "From work", Date: time.Now()},
	}
	return m
}

func highlightBg(m Model, accent string) lipgloss.Color {
	return accentReadableOn(lipgloss.Color(accent), m.styles.Theme.Bg, selectedBgMinContrast)
}

func TestAccountColorHighlightFollowsTheCursor(t *testing.T) {
	m := highlightModel(t)
	personal, work := background(t, highlightBg(m, "#c41e3a")), background(t, highlightBg(m, "#1e90ff"))
	theme := background(t, styleColor(m.styles.ArticleSelected.GetBackground()))

	for _, kind := range []sidebarRowKind{rowKindUnified, rowKindNeedsYou, rowKindWaiting, rowKindSnoozed} {
		m.sidebarRows = []sidebarRow{{kind: kind}}
		m.messageCursor = 0
		if row := lineContaining(t, m.renderMessagesPane(), "From personal"); !strings.Contains(row, personal) || strings.Contains(row, theme) {
			t.Errorf("view %v: personal row is not in its account color: %q", kind, row)
		}
		if row := lineContaining(t, m.renderMessagesPane(), "From work"); strings.Contains(row, work) {
			t.Errorf("view %v: a row without the cursor is highlighted: %q", kind, row)
		}
		m.messageCursor = 1
		if row := lineContaining(t, m.renderMessagesPane(), "From work"); !strings.Contains(row, work) {
			t.Errorf("view %v: work row is not in its account color: %q", kind, row)
		}
	}
}

func TestAccountColorHighlightKeepsTheThemeHighlight(t *testing.T) {
	cases := map[string]func(*Model){
		"setting off":          func(m *Model) { m.cfg.Display.AccountColorHighlight = false },
		"account has no color": func(m *Model) { m.accounts[0].Color = "" },
		"one folder": func(m *Model) {
			m.sidebarRows = []sidebarRow{{kind: rowKindMailbox, mailboxID: 20, accountID: 10}}
		},
		"retro theme": func(m *Model) {
			th, _ := ThemeByName("vt100")
			m.setStyles(BuildStyles(th, "comfortable", "square"))
		},
		"monochrome theme": func(m *Model) {
			for _, th := range BuiltinThemes {
				if isMonochromeTheme(th) {
					m.setStyles(BuildStyles(th, "comfortable", "square"))
				}
			}
		},
	}
	for name, change := range cases {
		t.Run(name, func(t *testing.T) {
			m := highlightModel(t)
			change(&m)
			row := lineContaining(t, m.renderMessagesPane(), "From personal")
			want := background(t, styleColor(m.styles.ArticleSelected.GetBackground()))
			if !strings.Contains(row, want) {
				t.Fatalf("cursor row lost the theme's highlight: %q", row)
			}
		})
	}
}

// Search covers every account, whichever folder it was started from.
func TestAccountColorHighlightInSearchResults(t *testing.T) {
	m := highlightModel(t)
	m.sidebarRows = []sidebarRow{{kind: rowKindMailbox, mailboxID: 20, accountID: 10}}
	m.searchMode, m.searchQuery = true, "from"
	m.messageCursor = 1
	row := lineContaining(t, m.renderMessagesPane(), "From work")
	if want := background(t, highlightBg(m, "#1e90ff")); !strings.Contains(row, want) {
		t.Fatalf("search result is not in its account color: %q", row)
	}
}

// The row flashes on a pane change as the theme's highlight does.
func TestAccountColorHighlightFlashes(t *testing.T) {
	m := highlightModel(t)
	still, _ := m.accountSelectedStyle(m.styles.ArticleSelected, m.filteredMessages[0])
	m.focused = paneAccounts
	next, _ := m.Update(tea.KeyMsg{Type: tea.KeyTab})
	m = next.(Model)
	if m.focused != paneMessages || !m.flashing() {
		t.Fatalf("Tab did not flash the message list (pane %v)", m.focused)
	}
	flashed, _ := m.accountSelectedStyle(m.styles.ArticleSelected, m.filteredMessages[0])
	if styleColor(flashed.GetBackground()) == styleColor(still.GetBackground()) {
		t.Fatal("the highlighted row did not flash")
	}
}

// Every account color on every theme: the row stands out, and its text, tree
// lines and tags can be read on it.
func TestAccountColorHighlightIsReadableOnEveryTheme(t *testing.T) {
	trueColor(t)
	keys := []string{tagKeyReply, tagKeyUrgent, tagKeyImportant, tagKeyCategory, "category.github", "category.social", "category.billing"}
	for _, th := range BuiltinThemes {
		if isMonochromeTheme(th) || config.IsRetroTerminalTheme(th.Name) {
			continue
		}
		m := mixedAccountModel(t)
		m.setStyles(BuildStyles(th, "comfortable", "square"))
		for _, c := range accountColorList {
			if c.Hex == "" {
				continue
			}
			m.accounts[0].Color = c.Hex
			style, ok := m.accountSelectedStyle(m.styles.ArticleSelected, db.Message{MailboxID: 20})
			if !ok {
				t.Fatalf("%s on %s: no account style", c.Name, th.Name)
			}
			bg, fg := styleColor(style.GetBackground()), styleColor(style.GetForeground())
			if r := contrastRatio(bg, th.Bg); r < selectedBgMinContrast {
				t.Errorf("%s on %s: row stands out only %.2f:1", c.Name, th.Name, r)
			}
			if r := contrastRatio(fg, bg); r < 4.5 {
				t.Errorf("%s on %s: text %.2f:1", c.Name, th.Name, r)
			}
			line := m.renderMessageRow(style, "→ ", "★ ", "", false, 0, "Subject", nil, "2h", 60, "└─ ", true)
			muted := accentReadableOn(messageMutedColor(th), bg, 3)
			if r := contrastRatio(muted, bg); r < 3 || !strings.Contains(line, renderedForeground(t, muted)) {
				t.Errorf("%s on %s: tree line %.2f:1 in %q", c.Name, th.Name, r, line)
			}
			for _, key := range keys {
				out := m.renderRowChips([]tagChip{{text: "TAG", colorKey: key, filled: true, colored: true}}, style.UnsetPadding(), true)
				if r := contrastRatio(pillBackground(t, out), bg); r < tagFillMinContrast-0.05 {
					t.Errorf("%s on %s: %s tag stands out only %.2f:1", c.Name, th.Name, key, r)
				}
			}
		}
	}
}

func TestAccountColorHighlightSettingIsSaved(t *testing.T) {
	cfg := config.DefaultConfig()
	if cfg.Display.AccountColorHighlight {
		t.Fatal("the account color highlight must be off by default")
	}
	s := newSettings(cfg, settingsUpdateState{})
	s.setActiveSection(ssDisplay)
	s.setFocusedPane(settingsPaneDetail)
	s.setFocusedField(sfAccountColorHighlight)
	s, _, _ = s.Update(tea.KeyMsg{Type: tea.KeySpace, Runes: []rune{' '}}, DefaultKeys)
	cfg = s.ApplyTo(cfg)
	if !cfg.Display.AccountColorHighlight {
		t.Fatal("turning the setting on was not saved")
	}
}

package ui

import (
	"reflect"
	"strings"
	"testing"

	"github.com/allisonhere/tidemail/internal/config"
	"github.com/allisonhere/tidemail/internal/db"
	tea "github.com/charmbracelet/bubbletea"
)

func TestConversationsOpenByDefault(t *testing.T) {
	m := expandableModel(t)
	enter := tea.KeyMsg{Type: tea.KeyEnter}
	m.cfg.Display.ConversationsOpen = true
	m.applyFilter()
	all := []int64{4, 5, 6, 1, 2, 3}
	if got := visibleMessageIDs(&m); !reflect.DeepEqual(got, all) {
		t.Fatalf("rows = %v, want every message", got)
	}
	m.messageCursor = 0
	m = conversationKey(m, enter)
	closed := []int64{4, 1, 2, 3}
	if got := visibleMessageIDs(&m); !reflect.DeepEqual(got, closed) {
		t.Fatalf("after enter rows = %v, want the first one closed", got)
	}
	// A new reply keeps it closed, and other conversations stay open.
	m.messages = append(m.messages, db.Message{ID: 7, MailboxID: 1, MessageID: "<7>", InReplyTo: "<b>", Date: m.messages[5].Date.Add(1), Subject: "Subject7"})
	m.applyFilter()
	if got := visibleMessageIDs(&m); !reflect.DeepEqual(got, closed) {
		t.Fatalf("after a reply rows = %v", got)
	}
	// Going to a message inside a closed conversation opens it.
	if idx := m.indexOfFilteredMessage(5); idx != 1 {
		t.Fatalf("message 5 is at %d, want 1", idx)
	}
	m = conversationKey(m, enter)
	m = conversationKey(m, enter)
	if got := visibleMessageIDs(&m); len(got) != 7 {
		t.Fatalf("closing and opening again gave %v", got)
	}
	// Turning the setting off starts over with everything closed.
	m = conversationKey(m, enter)
	m.cfg.Display.ConversationsOpen = false
	m.applyFilter()
	if got := visibleMessageIDs(&m); !reflect.DeepEqual(got, []int64{4, 1}) {
		t.Fatalf("setting off: rows = %v", got)
	}
}

func TestConversationsOpenSettingRoundTrips(t *testing.T) {
	cfg := config.DefaultConfig()
	if cfg.Display.ConversationsOpen {
		t.Fatal("conversations should start closed by default")
	}
	cfg.Display.ConversationsOpen = true
	s := newSettings(cfg, settingsUpdateState{})
	s.setFocusedPane(settingsPaneDetail)
	s.setFocusedField(sfConversationsOpen)
	if view := s.View(62, 24, newManagerChrome(62, CatppuccinMocha, false)); !strings.Contains(view, "Conversations start open") {
		t.Fatalf("setting is not shown:\n%s", view)
	}
	s, _, _ = s.Update(tea.KeyMsg{Type: tea.KeySpace}, DefaultKeys)
	if s.ApplyTo(cfg).Display.ConversationsOpen {
		t.Fatal("space did not turn the setting off")
	}
}

func TestConversationIconNeedsANerdFont(t *testing.T) {
	m := expandableModel(t)
	m.cfg.Display.Icons = true
	m.cfg.Display.TagStyle = config.TagStyleIcons
	if list := m.renderMessagesPane(); strings.Count(list, conversationIcon) != 2 {
		t.Fatalf("want one icon per conversation:\n%s", list)
	}
	m.cfg.Display.Icons = false
	if list := m.renderMessagesPane(); strings.Contains(list, conversationIcon) || !strings.Contains(list, "▸") {
		t.Fatal("without icons only the arrow marks a conversation")
	}
}

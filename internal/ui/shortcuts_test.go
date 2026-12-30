package ui

import (
	"fmt"
	"os"
	"slices"
	"strings"
	"testing"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/x/ansi"

	"github.com/allisonhere/tidemail/internal/config"
	"github.com/allisonhere/tidemail/internal/db"
)

// useShortcuts gives a model the [keys] table and puts the defaults back after.
func useShortcuts(t *testing.T, m *Model, keys config.KeyOverrides) {
	t.Helper()
	t.Cleanup(func() { shownKeys = DefaultKeys })
	m.cfg.Keys = keys
	if problems := m.applyShortcuts(); len(problems) > 0 {
		t.Fatal(problems)
	}
}

// keyPress is the message a key sends.
func keyPress(t *testing.T, k string) tea.KeyMsg {
	t.Helper()
	msg, ok := map[string]tea.KeyMsg{
		" ": {Type: tea.KeySpace, Runes: []rune{' '}}, "shift+left": {Type: tea.KeyShiftLeft}, "shift+right": {Type: tea.KeyShiftRight},
		"home": {Type: tea.KeyHome}, "end": {Type: tea.KeyEnd}, "shift+up": {Type: tea.KeyShiftUp}, "shift+down": {Type: tea.KeyShiftDown}, "f12": {Type: tea.KeyF12},
	}[k]
	if !ok {
		if r := []rune(k); len(r) == 1 {
			msg = tea.KeyMsg{Type: tea.KeyRunes, Runes: r}
		} else if msg, ok = keyMsgForHint(k); !ok {
			t.Fatalf("no message for %q", k)
		}
	}
	if msg.String() != k {
		t.Fatalf("%q sends %q", k, msg.String())
	}
	return msg
}

// paneState is what a shortcut in the main panes can change.
func paneState(m Model, cmd tea.Cmd) string {
	return fmt.Sprint("overlay ", m.overlay, " focus ", m.focused, " cursor ", m.messageCursor, m.sidebarCursor, " search ", m.searchMode, m.searchEditing,
		" view ", m.showUnreadOnly, m.starredFirst, m.cfg.Display.ThreadedConversations, m.readerMaximized, m.contentShowHeaders, m.contentQuotesCollapsed, m.contentSelectionActive,
		" panes ", m.accountsWidthPercent(), m.messagesHeightPercent(), " link ", m.contentLinkIdx, " scroll ", m.viewport.YOffset, " selected ", len(m.selectedMessages),
		" pending ", len(m.pendingDestructiveActions), " prompt ", m.folderPrompt.active, " hidden ", len(m.mailboxPrefs), " trusted ", len(m.cfg.Display.TrustedImageSenders),
		" status ", m.statusErr, m.statusMsg != "", " cmd ", cmd != nil, " compose ", m.compose.subjectInput.Value())
}

func shortcutTestModel(t *testing.T, screen rune) Model {
	t.Helper()
	f := newUndoTestFixture(t, 3)
	m := f.model
	m.width, m.height = 160, 44
	for i := range m.messages {
		m.messages[i].From = "Ann <ann@example.com>"
		m.messages[i].BodyText = strings.Repeat("Some words to scroll past.\n\n", 60) + "https://example.com/a\n\n> quoted\n> text\n> here\n> more\n"
		m.messages[i].Headers = "List-Unsubscribe: <https://example.com/u>\n"
	}
	m.rebuildSidebar()
	m.applyFilter()
	m.messageCursor = 1
	m.focused = paneMessages
	m.packagedBuild = true
	m.cfg.Display.ActionableLinks = true
	m.setViewportForCurrentRow()
	m.viewport.Height = m.contentBodyHeight()
	m.viewport.SetYOffset(5)
	m.contentAttachments = []db.Attachment{{ID: 1, Filename: "a.txt", ContentType: "text/plain"}}
	switch screen {
	case 'r':
		m.focused = paneContent
	case 'f':
		m.focused = paneAccounts
		for i, row := range m.sidebarRows {
			if row.kind == rowKindMailbox && row.mailboxID == f.target.ID {
				m.sidebarCursor = i
			}
		}
	}
	return m
}

// Every shortcut that can be changed does on its new key what it did on the old
// one, on every screen the table says it works, and the old key does nothing.
func TestEveryPaneShortcutMovesToItsNewKey(t *testing.T) {
	const newKey = "f12"
	inert := []string{}
	nothingOn := map[rune]string{}
	for _, s := range defaultShortcuts {
		for _, screen := range s.screens {
			if s.fixed != "" || len(s.def) == 0 || !strings.ContainsRune("mrf", screen) || s.id == "ServerSearch" {
				continue
			}
			t.Run(s.id+"/"+string(screen), func(t *testing.T) {
				press := func(keys config.KeyOverrides, k string) string {
					m := shortcutTestModel(t, screen)
					useShortcuts(t, &m, keys)
					if s.id == "Undo" {
						m.scheduleArchive(m.messages[2:])
					}
					if s.id == "OpenBrowser" {
						m.stepContentLink(1)
						m.setViewportForCurrentRow()
						m.revealContentLink()
					}
					next, cmd := m.handleKey(keyPress(t, k))
					return paneState(next.(Model), cmd)
				}
				moved := config.KeyOverrides{s.id: {newKey}}
				if nothingOn[screen] == "" {
					nothingOn[screen] = press(nil, newKey)
				}
				nothing := nothingOn[screen]
				if s.id == "Undo" || s.id == "OpenBrowser" { // set up differently
					nothing = press(nil, newKey)
				}
				was := press(nil, s.def[0])
				if now := press(moved, newKey); now != was {
					t.Errorf("on its new key:\n%s\non its old one:\n%s", now, was)
				}
				for _, old := range s.def {
					m := Model{focused: map[rune]pane{'m': paneMessages, 'r': paneContent, 'f': paneAccounts}[screen]}
					useShortcuts(t, &m, moved)
					if act := m.paneAction(keyPress(t, old)); act == s.id {
						t.Errorf("%q still works", old)
					} else if act == "" {
						if after := press(moved, old); after != nothing {
							t.Errorf("%q still does something:\n%s\nnothing is:\n%s", old, after, nothing)
						}
					}
				}
				if was == nothing {
					inert = append(inert, s.id+"/"+string(screen))
				}
			})
		}
	}
	// These need an update, a plugin, a waiting reply or terminal graphics to do
	// anything; their own tests cover that on the default keys.
	for _, id := range inert {
		switch name, _, _ := strings.Cut(id, "/"); name {
		case "UpdateIgnore", "NeedsYouDismiss", "RunPlugin", "ToggleImages":
		default:
			t.Errorf("%s did nothing, so nothing was compared", id)
		}
	}
}

func TestComposeShortcutsMoveToTheirNewKeys(t *testing.T) {
	state := func(m Model, cmd tea.Cmd) string {
		c := m.compose
		return fmt.Sprint("overlay ", m.overlay, " max ", c.maximized, " picker ", c.picker.active, " tmpl ", c.tmplOpen, " spell ", c.spellOpen, " files ", len(c.attachments),
			" from ", c.selectedSenderChoice(), " plain ", c.plainText(), " pgp ", c.pgpSign, c.pgpEncrypt, " status ", c.statusMsg, " err ", c.isErr, " busy ", c.busy, " cmd ", cmd != nil, " to ", c.toInput.Value(), " body ", c.bodyInput.Value())
	}
	model := func(t *testing.T, id string) Model {
		m := NewModel(nil, config.Config{Accounts: []config.AccountConfig{{ID: "a", Name: "A", User: "a@example.com"}, {ID: "b", Name: "B", User: "b@example.com"}}, Display: config.DefaultConfig().Display}, "dev", false)
		m.width, m.height = 120, 40
		m.compose = NewCompose(m.cfg.Accounts[0], m.cfg.Accounts, nil)
		m.compose.focusedField = composeFieldTo
		m.compose.attachments = []attachmentFile{{Name: "a.txt"}}
		m.overlay = overlayCompose
		return m
	}
	for _, s := range defaultShortcuts {
		if s.fixed != "" || !strings.Contains(s.screens, "w") {
			continue
		}
		t.Run(s.id, func(t *testing.T) {
			old := s.def[0]
			if printableKey(old) {
				old = s.def[1]
			}
			press := func(keys config.KeyOverrides, k string) string {
				m := model(t, s.id)
				useShortcuts(t, &m, keys)
				next, cmd := m.handleKey(keyPress(t, k))
				return state(next.(Model), cmd)
			}
			moved := config.KeyOverrides{s.id: {"f12"}}
			was, nothing := press(nil, old), press(nil, "f12")
			// Status lines name the key they were pressed with.
			clean := func(s string) string { return strings.NewReplacer("ctrl+t", "KEY", "f12", "KEY").Replace(s) }
			if now := press(moved, "f12"); clean(now) != clean(was) {
				t.Errorf("on its new key:\n%s\non its old one:\n%s", now, was)
			}
			if after := press(moved, old); after == was && was != nothing {
				t.Errorf("%q still works", old)
			}
			if was == nothing && s.id != "PGPSign" && s.id != "PGPEncrypt" {
				t.Errorf("%q does nothing to compare", old)
			}
		})
	}
}

func TestAccountShortcutsMoveToTheirNewKeys(t *testing.T) {
	for _, s := range defaultShortcuts {
		if s.fixed != "" || !strings.ContainsAny(s.screens, "aA") {
			continue
		}
		for _, screen := range s.screens {
			if screen != 'a' && screen != 'A' {
				continue
			}
			t.Run(s.id+"/"+string(screen), func(t *testing.T) {
				press := func(keys config.KeyOverrides, k string) string {
					m := NewModel(nil, config.DefaultConfig(), "dev", false)
					useShortcuts(t, &m, keys)
					am := NewAccountManager(nil)
					am.accounts = []db.Account{{ID: 1, Name: "One"}, {ID: 2, Name: "Two"}, {ID: 3, Name: "Three"}}
					am.cursor = 1
					if screen == 'A' {
						am.mode = amAdd
						am.setProvider("Gmail")
						am.focusField(amFieldSignatureHTML)
						if s.id == "PasswordDialog" || s.id == "DiscoverServers" {
							am.focusField(amFieldPass)
						}
					}
					am, cmd, exit := am.Update(keyPress(t, k), m.keys)
					return fmt.Sprint(am.mode, am.cursor, am.focusedField, am.statusMsg, am.busy, exit, cmd != nil)
				}
				moved := config.KeyOverrides{s.id: {"f12"}}
				was, nothing := press(nil, s.def[0]), press(nil, "f12")
				if now := press(moved, "f12"); now != was {
					t.Errorf("new key %s, old key %s", now, was)
				}
				if was == nothing {
					t.Logf("%q does nothing visible here", s.def[0])
				} else if after := press(moved, s.def[0]); after == was {
					t.Errorf("%q still works", s.def[0])
				}
			})
		}
	}
}

func TestKeysTableProblemsAreReportedAndSkipped(t *testing.T) {
	for name, tc := range map[string]struct {
		keys config.KeyOverrides
		want string // part of the only problem, or "" for none
		id   string
		got  string
	}{
		"as people write it":      {config.KeyOverrides{"AttachFile": {"Ctrl+B"}}, "", "AttachFile", "ctrl+b"},
		"shifted letter":          {config.KeyOverrides{"Archive": {"shift+e"}}, "", "Archive", "E"},
		"two keys":                {config.KeyOverrides{"Archive": {"E", "f4"}}, "", "Archive", "E,f4"},
		"Home stays with the top": {config.KeyOverrides{"GoTop": {"home", "f4"}}, "", "GoTop", "home,f4"},
		"Home for something else": {config.KeyOverrides{"Archive": {"home"}}, "Home and End", "Archive", "a"},
		"a jump":                  {config.KeyOverrides{"GoInbox": {"f4"}}, "", "GoInbox", "f4"},
		"no key":                  {config.KeyOverrides{"Archive": {}}, "", "Archive", ""},
		"swapped":                 {config.KeyOverrides{"Archive": {"m"}, "Move": {"a"}}, "", "Archive", "m"},
		"same key, other screen":  {config.KeyOverrides{"PrevLink": {"n"}}, "", "PrevLink", "n"},
		"unknown name":            {config.KeyOverrides{"Atach": {"f4"}}, "no shortcut with that name", "AttachFile", "alt+f"},
		"not a key":               {config.KeyOverrides{"Archive": {"hyper+x"}}, "not a key", "Archive", "a"},
		"letter where one types":  {config.KeyOverrides{"AttachFile": {"w"}}, "You type w there", "AttachFile", "alt+f"},
		"key that always moves":   {config.KeyOverrides{"Archive": {"up"}}, "arrow keys", "Archive", "a"},
		"fixed shortcut":          {config.KeyOverrides{"Up": {"w"}}, "can't be changed", "Up", "k,up"},
		"key already used":        {config.KeyOverrides{"Archive": {"m"}}, "already Move to a folder", "Archive", "a"},
		"text editor's key":       {config.KeyOverrides{"AttachFile": {"ctrl+x"}}, "already Cut", "AttachFile", "alt+f"},
		"two asking for the same": {config.KeyOverrides{"Archive": {"f4"}, "Move": {"f4"}}, "already Archive", "Archive", "f4"},
	} {
		t.Run(name, func(t *testing.T) {
			_, list, problems := buildShortcuts(tc.keys)
			if tc.want == "" && len(problems) > 0 || tc.want != "" && (len(problems) != 1 || !strings.Contains(problems[0], tc.want)) {
				t.Errorf("problems %q, want %q", problems, tc.want)
			}
			i := slices.IndexFunc(list, func(s shortcut) bool { return s.id == tc.id })
			if got := strings.Join(list[i].keys, ","); got != tc.got {
				t.Errorf("keys %q, want %q", got, tc.got)
			}
			if a, _, k := findClash(list); a >= 0 {
				t.Errorf("%s still clashes on %q", list[a].id, k)
			}
		})
	}
}

func TestHintsFollowTheKeys(t *testing.T) {
	m := shortcutTestModel(t, 'm')
	useShortcuts(t, &m, config.KeyOverrides{"Archive": {"f4"}, "Move": {}, "AccountManager": {"f5"}, "AttachFile": {"ctrl+b"}, "RemoveAttach": {"alt+x"}, "ComposeSend": {"f9"}, "PGPEncrypt": {"f10"}, "MaximizeCompose": {}})
	hint := m.renderPaneHint(paneMessages)
	if !strings.Contains(hint, "f4 archive") || strings.Contains(hint, "move  m") || strings.Contains(hint, noKeyLabel) || strings.Contains(hint, " move  "+"d") {
		t.Errorf("pane hint: %s", hint)
	}
	if help := ansi.Strip(renderHelp(200, m.styles, m.keys, "archive selected")); !strings.Contains(help, "f4") {
		t.Errorf("help doesn't name the new key:\n%s", help)
	}
	m.compose = NewCompose(config.AccountConfig{User: "a@example.com"}, nil, nil)
	m.compose.attachments = []attachmentFile{{Name: "a.txt"}}
	footer := ansi.Strip(m.compose.composeHints(110, newManagerChrome(110, m.styles.Theme, false)))
	for _, want := range []string{"F9", "Send", "ALT+X", "Remove"} {
		if !strings.Contains(footer, want) {
			t.Errorf("compose footer lacks %q:\n%s", want, footer)
		}
	}
	for _, gone := range []string{"^S", "Maximize", "ALT+M"} {
		if strings.Contains(footer, gone) {
			t.Errorf("compose footer still shows %q:\n%s", gone, footer)
		}
	}
	// The palette works whatever the keys are.
	m.overlay = overlayCompose
	for id, open := range map[string]func(Model) bool{
		"compose-attach":        func(m Model) bool { return m.compose.picker.active },
		"compose-remove-attach": func(m Model) bool { return len(m.compose.attachments) == 0 },
	} {
		if next, _ := m.executeCommand(id); !open(next.(Model)) {
			t.Errorf("%s from the palette did nothing", id)
		}
	}
}

func TestShortcutEditorSavesAndTakesEffect(t *testing.T) {
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	m := shortcutTestModel(t, 'm')
	t.Cleanup(func() { shownKeys = DefaultKeys })
	enter := tea.KeyMsg{Type: tea.KeyEnter}
	press := func(keys ...tea.KeyMsg) {
		for _, k := range keys {
			next, _ := m.update(k)
			m = next.(Model)
		}
	}
	next, _ := m.executeCommand("shortcuts")
	m = next.(Model)
	press(scRune('a'), enter, tea.KeyMsg{Type: tea.KeyF4}) // press a to find Archive, then give it F4
	if view := ansi.Strip(m.View()); !strings.Contains(view, "Archive is now F4") {
		t.Fatalf("the editor doesn't show the change:\n%s", view)
	}
	press(tea.KeyMsg{Type: tea.KeyEsc}, enter)
	if m.overlay != overlayNone {
		t.Fatalf("overlay %v after saving", m.overlay)
	}
	saved, err := config.Load()
	if err != nil || !slices.Equal(saved.Keys["Archive"], config.KeyList{"f4"}) || len(saved.Keys) != 1 {
		t.Fatalf("config.toml has %v (%v)", saved.Keys, err)
	}
	press(tea.KeyMsg{Type: tea.KeyF4})
	if len(m.pendingDestructiveActions) != 1 {
		t.Fatal("F4 doesn't archive")
	}
	// A new start reads it back.
	again := NewModel(nil, saved, "dev", false)
	if got := again.keys.Archive.Keys(); !slices.Equal(got, []string{"f4"}) || again.statusMsg != "" {
		t.Fatalf("after a restart: %v, %q", got, again.statusMsg)
	}
	// From Settings it goes back to Settings, and leaving unsaved keeps the keys.
	next, _ = again.openShortcuts(overlaySettings)
	m = next.(Model)
	press(scRune('T'), enter, tea.KeyMsg{Type: tea.KeyF5}, tea.KeyMsg{Type: tea.KeyEsc}, scRune('d'))
	if m.overlay != overlaySettings || !slices.Equal(m.keys.ThemePicker.Keys(), []string{"T"}) {
		t.Fatalf("overlay %v, theme picker on %v", m.overlay, m.keys.ThemePicker.Keys())
	}
}

// Clicking a footer hint presses the key it names.
func TestHintKeysPressWhatTheySay(t *testing.T) {
	for _, k := range []string{"f1", "f6", "f12", "ctrl+b", "alt+m", "alt+M", "E", "z", "?", "/", " "} {
		label := hintKey(newBinding([]string{k}, ""))
		token, ok := hintClickKey(label)
		if !ok {
			t.Errorf("%q is written %q, which can't be clicked", k, label)
			continue
		}
		if msg, _ := keyMsgForHint(token); msg.String() != k {
			t.Errorf("%q is written %q, and a click on that presses %q", k, label, msg.String())
		}
	}
}

// The guide sends people to keybindings.csv for the names to use in [keys].
func TestEveryChangeableShortcutIsInKeybindingsCSV(t *testing.T) {
	data, err := os.ReadFile("../../keybindings.csv")
	if err != nil {
		t.Fatal(err)
	}
	for _, s := range defaultShortcuts {
		if s.fixed == "" && !strings.Contains(string(data), "\n"+s.id+",") {
			t.Errorf("%s is missing", s.id)
		}
	}
}

package ui

import (
	"strings"
	"testing"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"
	"github.com/charmbracelet/x/ansi"
	"github.com/muesli/termenv"

	"github.com/allisonhere/tidemail/internal/config"
	"github.com/allisonhere/tidemail/internal/db"
	"github.com/allisonhere/tidemail/internal/mailapp"
)

var altT = tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'t'}, Alt: true}

func sentMessage(t *testing.T, c ComposeModel) SendQueuedMsg {
	t.Helper()
	c.toInput.SetValue("list@example.org")
	c.bodyInput.SetValue("hello")
	c, cmd, _ := c.send()
	if cmd == nil {
		t.Fatalf("not sent: %s", c.statusMsg)
	}
	return cmd().(SendQueuedMsg)
}

func TestComposeFormatFollowsAccountUntilChosen(t *testing.T) {
	accounts := []config.AccountConfig{
		{ID: "a", Name: "Home", User: "me@example.com"},
		{ID: "b", Name: "Lists", User: "me@lists.example", MailFormat: config.MailFormatPlain},
		{ID: "c", Name: "Match", User: "me@match.example", MailFormat: config.MailFormatMatch},
	}
	html := db.Message{From: "x@example.org", MessageID: "<1>", BodyHTML: "<p>hi</p>", BodyText: "hi"}
	text := db.Message{From: "x@example.org", MessageID: "<2>", BodyText: "hi"}
	for name, tc := range map[string]struct {
		c     ComposeModel
		plain bool
	}{
		"html account":         {NewCompose(accounts[0], accounts, nil), false},
		"plain account":        {NewCompose(accounts[1], accounts, nil), true},
		"plain answers html":   {NewReply(html, accounts[1], accounts, nil), true},
		"match, new message":   {NewCompose(accounts[2], accounts, nil), true},
		"match, answers html":  {NewReplyAll(html, accounts[2], accounts, nil), false},
		"match, answers text":  {NewReply(text, accounts[2], accounts, nil), true},
		"match, forwards html": {NewForward(html, accounts[2], accounts, nil), false},
	} {
		if got := sentMessage(t, tc.c).Msg.HTMLBody == ""; got != tc.plain {
			t.Errorf("%s: plain = %v, want %v", name, got, tc.plain)
		}
	}

	c := NewReply(html, accounts[0], accounts, nil)
	pick := func(id string) {
		for i, choice := range c.senderChoices() {
			if accounts[choice.accountIndex].ID == id {
				c.chooseSender(i)
			}
		}
	}
	pick("b")
	if !c.plainText() {
		t.Fatal("changing sender should follow the new account's format")
	}
	pick("c")
	if c.plainText() {
		t.Fatal("the matching account should still know it answers HTML")
	}
	c, _, _ = c.Update(altT, DefaultKeys)
	if !c.plainText() || c.isErr {
		t.Fatal("alt+t should switch to plain text")
	}
	pick("a")
	if !c.plainText() {
		t.Fatal("a format the user chose must survive a change of sender")
	}
}

func TestComposeFormatSurvivesDraftsAndEditingQueuedMail(t *testing.T) {
	database, err := db.Open()
	if err != nil {
		t.Fatal(err)
	}
	defer database.Close()
	accounts := []config.AccountConfig{{ID: "a", Name: "Home", User: "me@example.com"}}
	c := NewCompose(accounts[0], accounts, nil)
	before := c
	c, _, _ = c.Update(altT, DefaultKeys)
	if !composeChanged(before, c) {
		t.Fatal("changing the format should save the draft")
	}
	c.bodyInput.SetValue("hello")
	id, err := database.SaveDraft(c.toDraftRecord())
	if err != nil {
		t.Fatal(err)
	}
	// A save that knows no format, such as one from an older path, keeps it.
	if _, err := database.SaveDraft(db.Draft{ID: id, AccountConfigID: "a", BodyText: "hello again"}); err != nil {
		t.Fatal(err)
	}
	draft, err := database.GetDraft(id)
	if err != nil || draft.Format != mailapp.FormatPlain || draft.BodyText != "hello again" {
		t.Fatalf("draft = %+v, err = %v", draft, err)
	}
	if !NewComposeFromDraft(draft, accounts, nil).plainText() {
		t.Fatal("the reopened draft lost its format")
	}
	// A draft from before formats were stored takes its account's.
	accounts[0].MailFormat = config.MailFormatPlain
	if !NewComposeFromDraft(db.Draft{AccountConfigID: "a"}, accounts, nil).plainText() {
		t.Fatal("an old draft should take the account's format")
	}
}

func TestComposeShowsFormatOnlyWhereItMatters(t *testing.T) {
	m := NewModel(nil, config.DefaultConfig(), "dev", false)
	line := func(c ComposeModel) string { return ansi.Strip(c.View(100, 34, m.styles)) }
	account := config.AccountConfig{ID: "a", User: "me@example.com", SignatureHTMLFile: "/x.html"}
	c := NewCompose(account, []config.AccountConfig{account}, nil)
	if strings.Contains(line(c), "plain text") {
		t.Fatal("ordinary HTML mail should not mention formats")
	}
	c, _, _ = c.Update(altT, DefaultKeys)
	if got := line(c); !strings.Contains(got, "plain text") || !strings.Contains(got, "no text signature") {
		t.Fatalf("missing format or signature note:\n%s", got)
	}
	m.compose, m.overlay = c, overlayCompose
	found := false
	for _, item := range m.composeCommandItems() {
		found = found || item.id == "compose-format" && item.label == "Send as HTML"
	}
	next, _ := m.executeCommand("compose-format")
	if !found || next.(Model).compose.plainText() {
		t.Fatal("the palette should offer and make the switch back to HTML")
	}
}

func TestAccountFormKeepsMailFormat(t *testing.T) {
	am := NewAccountManager(nil)
	for _, format := range []string{"", config.MailFormatPlain, config.MailFormatMatch} {
		am.populateFormFrom(config.AccountConfig{MailFormat: format})
		if got := am.buildCfg().MailFormat; got != format {
			t.Errorf("format %q saved as %q", format, got)
		}
	}
	am.resetForm()
	am.mode = amAdd
	am.focusField(amFieldFormat)
	am, _, _ = am.Update(tea.KeyMsg{Type: tea.KeyRight}, DefaultKeys)
	if got := am.buildCfg().MailFormat; got != config.MailFormatPlain {
		t.Fatalf("right arrow chose %q", got)
	}
}

func TestComposeUnderlinesLinksOnlyInHTML(t *testing.T) {
	old := lipgloss.ColorProfile()
	lipgloss.SetColorProfile(termenv.TrueColor)
	t.Cleanup(func() { lipgloss.SetColorProfile(old) })
	setEditorSpell(false, "", nil)
	m := NewModel(nil, config.DefaultConfig(), "dev", false)
	account := config.AccountConfig{ID: "a", User: "me@example.com"}
	c := NewCompose(account, []config.AccountConfig{account}, nil)
	c.bodyInput.SetValue("日本 see https://example.com/a now `https://code.example`")
	// underlined collects the body text drawn with an underline.
	underlined := func(c ComposeModel) string {
		var sb strings.Builder
		on := false
		var state byte
		view := c.View(100, 34, m.styles)
		for len(view) > 0 {
			seq, width, n, next := ansi.DecodeSequence(view, state, nil)
			state, view = next, view[n:]
			switch {
			case width > 0 && on:
				sb.WriteString(seq)
			case strings.HasPrefix(seq, "\x1b[") && strings.HasSuffix(seq, "m"):
				params := ";" + strings.TrimSuffix(strings.TrimPrefix(seq, "\x1b["), "m") + ";"
				if strings.HasPrefix(params, ";4;") || strings.HasPrefix(params, ";1;4;") {
					on = true
				} else if params == ";0;" || params == ";;" {
					on = false
				}
			}
		}
		return sb.String()
	}
	if got := underlined(c); got != "https://example.com/a" {
		t.Fatalf("underlined %q in HTML", got)
	}
	c, _, _ = c.Update(altT, DefaultKeys)
	if got := underlined(c); got != "" {
		t.Fatalf("underlined %q in plain text", got)
	}
	c, _, _ = c.Update(altT, DefaultKeys)
	c.bodyInput.SetValue("no links here")
	if got := underlined(c); got != "" {
		t.Fatalf("underlined %q after the link was removed", got)
	}
}

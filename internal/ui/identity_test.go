package ui

import (
	"slices"
	"strings"
	"testing"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/x/ansi"

	"github.com/allisonhere/tidemail/internal/config"
	"github.com/allisonhere/tidemail/internal/db"
)

// identityAccounts is one mailbox (Atlas) that also sends as an alias and as
// an Ambers identity with its own signature, plus a second account.
func identityAccounts() []config.AccountConfig {
	return []config.AccountConfig{
		{
			ID: "atlas", Name: "Atlas", User: "james@atlas.example", From: "James <james@atlas.example>",
			Aliases:    "other@atlas.example",
			Signature:  "Atlas sig",
			Identities: []config.IdentityConfig{{From: "James <james@ambers.example>", Signature: "Ambers sig"}},
		},
		{ID: "home", Name: "Home", User: "me@home.example", From: "me@home.example", Signature: "Home sig"},
	}
}

func TestSenderPickerListsIdentitiesAfterAliases(t *testing.T) {
	accounts := identityAccounts()
	c := NewCompose(accounts[0], accounts, nil)

	var got []string
	for _, choice := range c.senderChoices() {
		got = append(got, accounts[choice.accountIndex].Name+"|"+choice.from)
	}
	want := []string{"Atlas|", "Atlas|other@atlas.example", "Atlas|James <james@ambers.example>", "Home|"}
	if !slices.Equal(got, want) {
		t.Fatalf("sender choices = %q, want %q", got, want)
	}

	c.focusedField = composeFieldFrom
	c.openSenderPicker()
	view := ansi.Strip(c.View(90, 30, BuildStyles(CatppuccinMocha, "compact", "square")))
	if !strings.Contains(view, "james@ambers.example") {
		t.Fatalf("sender picker does not show the identity: %q", view)
	}
}

func TestSendingAsIdentityUsesItsSignature(t *testing.T) {
	accounts := identityAccounts()
	for _, tt := range []struct {
		name, from, wantSig, notSig string
	}{
		{"account", "", "Atlas sig", "Ambers sig"},
		{"alias keeps the account signature", "other@atlas.example", "Atlas sig", "Ambers sig"},
		{"identity", "James <james@ambers.example>", "Ambers sig", "Atlas sig"},
	} {
		t.Run(tt.name, func(t *testing.T) {
			c := NewCompose(accounts[0], accounts, nil)
			c.senderFrom = tt.from
			c.toInput.SetValue("reader@example.com")
			c.bodyInput.SetValue("Hello\n\n⁂\n")
			_, cmd, _ := c.send()
			queued := cmd().(SendQueuedMsg)
			if !strings.Contains(queued.Msg.Body, "-- \n"+tt.wantSig) || strings.Contains(queued.Msg.Body, tt.notSig) {
				t.Fatalf("body = %q, want the %q signature", queued.Msg.Body, tt.wantSig)
			}
			if tt.from != "" && queued.Msg.From != tt.from {
				t.Fatalf("From = %q, want %q", queued.Msg.From, tt.from)
			}
			if queued.Account.User != "james@atlas.example" {
				t.Fatalf("queued on account %q, want the Atlas login", queued.Account.User)
			}
		})
	}
}

func TestReplyToIdentityAddressSelectsIt(t *testing.T) {
	accounts := identityAccounts()
	original := db.Message{From: "client@example.com", To: "JAMES@ambers.example", Subject: "Quote", BodyText: "Hi"}

	c := NewReply(original, accounts[0], accounts, nil)
	if c.senderFrom != "James <james@ambers.example>" {
		t.Fatalf("reply sender = %q, want the Ambers identity", c.senderFrom)
	}
	if got := c.selectedAccount().Signature; got != "Ambers sig" {
		t.Fatalf("reply signature = %q, want the identity's", got)
	}
}

func TestReplyAllLeavesIdentityAddressesOut(t *testing.T) {
	accounts := identityAccounts()
	original := db.Message{
		From:    "client@example.com",
		To:      "james@ambers.example, colleague@example.com",
		CC:      "James <JAMES@AMBERS.example>",
		Subject: "Quote",
	}
	c := NewReplyAll(original, accounts[0], accounts, nil)
	if cc := c.ccInput.Value(); strings.Contains(strings.ToLower(cc), "ambers") || !strings.Contains(cc, "colleague@example.com") {
		t.Fatalf("Cc = %q: the identity must be left out and the colleague kept", cc)
	}
}

func TestReopenedDraftKeepsIdentity(t *testing.T) {
	accounts := identityAccounts()
	draft := db.Draft{AccountConfigID: "atlas", AccountName: "Atlas", AccountUser: "james@atlas.example", SenderFrom: "james@AMBERS.example"}

	c := NewComposeFromDraft(draft, accounts, nil)
	if c.senderFrom != "James <james@ambers.example>" || c.isErr {
		t.Fatalf("reopened sender = %q (err %v), want the identity", c.senderFrom, c.isErr)
	}

	accounts[0].Identities = nil
	c = NewComposeFromDraft(draft, accounts, nil)
	if c.senderFrom != "" || !c.isErr {
		t.Fatalf("draft from a removed identity: sender = %q, err %v; want the account default and a warning", c.senderFrom, c.isErr)
	}
}

func TestAccountFormSaveKeepsIdentities(t *testing.T) {
	acfg := identityAccounts()[0]
	acfg.IMAPHost, acfg.SMTPHost = "imap.atlas.example", "smtp.atlas.example"
	am := NewAccountManager(nil)
	am.setData([]db.Account{{ID: 1, Name: "Atlas"}}, nil, []config.AccountConfig{acfg}, config.OAuthConfig{}, "")

	am, _, _ = am.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'e'}}, DefaultKeys)
	if am.mode != amEdit {
		t.Fatalf("mode = %v, want edit", am.mode)
	}
	am.nameInput.SetValue("Atlas Renamed")
	got := am.buildCfg()
	if !slices.Equal(got.Identities, acfg.Identities) {
		t.Fatalf("saving the account dropped its identities: %#v", got.Identities)
	}
	got.Identities[0].Signature = "changed"
	if am.identities[0].Signature != "Ambers sig" {
		t.Fatal("buildCfg shares the form's identity slice")
	}

	am, _, _ = am.Update(tea.KeyMsg{Type: tea.KeyEsc}, DefaultKeys)
	am, _, _ = am.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'a'}}, DefaultKeys)
	if am.mode != amAdd || len(am.buildCfg().Identities) != 0 {
		t.Fatalf("a new account starts with identities from the last one edited: %#v", am.buildCfg().Identities)
	}
}

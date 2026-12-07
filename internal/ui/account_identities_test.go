package ui

import (
	"net"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/x/ansi"
	"github.com/emersion/go-imap/v2/imapserver"
	"github.com/emersion/go-imap/v2/imapserver/imapmemserver"

	"github.com/allisonhere/tidemail/internal/config"
	"github.com/allisonhere/tidemail/internal/db"
)

func runesKey(s string) tea.KeyMsg { return tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune(s)} }

var (
	keyEnter = tea.KeyMsg{Type: tea.KeyEnter}
	keyEsc   = tea.KeyMsg{Type: tea.KeyEsc}
	keyTab   = tea.KeyMsg{Type: tea.KeyTab}
	keyCtrlS = tea.KeyMsg{Type: tea.KeyCtrlS}
	keyAltF  = tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'f'}, Alt: true}
)

func pressAM(t *testing.T, am AccountManager, msgs ...tea.Msg) AccountManager {
	t.Helper()
	for _, msg := range msgs {
		am, _, _ = am.Update(msg, DefaultKeys)
	}
	return am
}

// identityFormConfig is an account with two identities, set up so that every
// field the form edits has a value.
func identityFormConfig() config.AccountConfig {
	return config.AccountConfig{
		ID: "atlas", Name: "Atlas", Provider: "Custom", AuthMethod: config.AuthPassword,
		IMAPHost: "imap.atlas.example", IMAPPort: 993, IMAPTLS: true,
		SMTPHost: "smtp.atlas.example", SMTPPort: 587, SMTPTLS: true,
		User: "james@atlas.example", Password: "secret", From: "James <james@atlas.example>",
		Aliases: "other@atlas.example", Signature: "Atlas sig", SyncMinutes: 0,
		Identities: []config.IdentityConfig{
			{From: "James <james@ambers.example>", Signature: "Ambers sig"},
			{From: "help@ambers.example"},
		},
	}
}

// identityForm opens the account form on identityFormConfig in edit mode.
func identityForm(t *testing.T) AccountManager {
	t.Helper()
	am := NewAccountManager(nil)
	am.setData([]db.Account{{ID: 1, Name: "Atlas", ConfigID: "atlas"}}, nil, []config.AccountConfig{identityFormConfig()}, config.OAuthConfig{}, "")
	am = pressAM(t, am, runesKey("e"))
	if am.mode != amEdit {
		t.Fatalf("mode = %v, want edit", am.mode)
	}
	return am
}

// openIdentityList focuses the Identities row and presses Enter.
func openIdentityList(t *testing.T, am AccountManager) AccountManager {
	t.Helper()
	am.focusField(amFieldIdentities)
	am = pressAM(t, am, keyEnter)
	if am.mode != amIdentities {
		t.Fatalf("enter on the Identities row: mode = %v, want the identity list", am.mode)
	}
	return am
}

func identityFroms(am AccountManager) []string {
	var froms []string
	for _, identity := range am.identities {
		froms = append(froms, identity.From)
	}
	return froms
}

func TestIdentitiesRowWorksInAddAndEditModes(t *testing.T) {
	for _, mode := range []amMode{amAdd, amEdit} {
		am := NewAccountManager(nil)
		if mode == amAdd {
			am = pressAM(t, am, runesKey("a"))
		} else {
			am = identityForm(t)
		}
		view := ansi.Strip(am.View(90, 80, BuildStyles(CatppuccinMocha, "compact", "square")))
		if !strings.Contains(view, "Identities") {
			t.Fatalf("mode %v: the form has no Identities row:\n%s", mode, view)
		}
		am = openIdentityList(t, am)
		am = pressAM(t, am, keyEsc)
		if am.mode != mode || am.focusedField != amFieldIdentities {
			t.Fatalf("esc from the list: mode %v focus %v, want mode %v on the Identities row", am.mode, am.focusedField, mode)
		}
	}
}

func TestIdentitiesRowSummarizesTheList(t *testing.T) {
	am := identityForm(t)
	view := ansi.Strip(am.View(90, 80, BuildStyles(CatppuccinMocha, "compact", "square")))
	if !strings.Contains(view, "2 identities") {
		t.Fatalf("form does not count the identities:\n%s", view)
	}
	am = openIdentityList(t, am)
	view = ansi.Strip(am.View(90, 30, BuildStyles(CatppuccinMocha, "compact", "square")))
	for _, want := range []string{"James <james@ambers.example>", "own text signature", "help@ambers.example", "account signatures"} {
		if !strings.Contains(view, want) {
			t.Fatalf("identity list lacks %q:\n%s", want, view)
		}
	}
}

func TestAddIdentityIsSavedWithTheAccount(t *testing.T) {
	am := openIdentityList(t, identityForm(t))
	am = pressAM(t, am, runesKey("a"))
	if am.mode != amIdentityEdit || am.identityEditIndex != -1 || am.idFromInput.Value() != "" {
		t.Fatalf("add: mode %v index %d from %q", am.mode, am.identityEditIndex, am.idFromInput.Value())
	}
	am = pressAM(t, am, runesKey("Sales <SALES@ambers.example>"), keyTab, runesKey("Sales team"), keyEnter, runesKey("Ambers"), keyCtrlS)
	if am.mode != amIdentities {
		t.Fatalf("ctrl+s in the editor: mode %v status %q", am.mode, am.statusMsg)
	}
	want := config.IdentityConfig{From: "Sales <SALES@ambers.example>", Signature: "Sales team\nAmbers"}
	if len(am.identities) != 3 || am.identities[2] != want || am.identityCursor != 2 {
		t.Fatalf("identities = %#v, cursor %d", am.identities, am.identityCursor)
	}
	am = pressAM(t, am, keyEsc)
	if f := am.validateForm(am.buildCfg()); !f.ok() {
		t.Fatalf("account form rejects the new identity: %s", f.msg)
	}
	if got := am.buildCfg().Identities; len(got) != 3 || got[2] != want {
		t.Fatalf("saved identities = %#v", got)
	}
}

func TestEditIdentity(t *testing.T) {
	am := openIdentityList(t, identityForm(t))
	am = pressAM(t, am, runesKey("e"))
	if am.mode != amIdentityEdit || am.identityEditIndex != 0 || am.idFromInput.Value() != "James <james@ambers.example>" || am.idSigArea.Value() != "Ambers sig" {
		t.Fatalf("edit did not load the identity: index %d from %q sig %q", am.identityEditIndex, am.idFromInput.Value(), am.idSigArea.Value())
	}
	am.idFromInput.SetValue("Jim <jim@ambers.example>")
	am.idSigArea.SetValue("Jim\nAmbers")
	am = pressAM(t, am, keyCtrlS)
	want := []config.IdentityConfig{{From: "Jim <jim@ambers.example>", Signature: "Jim\nAmbers"}, {From: "help@ambers.example"}}
	if am.mode != amIdentities || !slices.Equal(am.identities, want) {
		t.Fatalf("after edit: mode %v identities %#v", am.mode, am.identities)
	}
	// Enter on a row also edits it.
	am = pressAM(t, am, tea.KeyMsg{Type: tea.KeyDown}, keyEnter)
	if am.mode != amIdentityEdit || am.identityEditIndex != 1 {
		t.Fatalf("enter: mode %v index %d", am.mode, am.identityEditIndex)
	}
}

func TestDeleteIdentityAsksFirst(t *testing.T) {
	am := openIdentityList(t, identityForm(t))
	am = pressAM(t, am, runesKey("d"))
	if am.mode != amIdentityConfirmDelete {
		t.Fatalf("d: mode %v, want the delete prompt", am.mode)
	}
	am = pressAM(t, am, runesKey("n"))
	if am.mode != amIdentities || len(am.identities) != 2 {
		t.Fatalf("n: mode %v, %d identities", am.mode, len(am.identities))
	}
	am = pressAM(t, am, runesKey("d"), runesKey("y"))
	if am.mode != amIdentities || !slices.Equal(identityFroms(am), []string{"help@ambers.example"}) {
		t.Fatalf("y: mode %v identities %q", am.mode, identityFroms(am))
	}
}

func TestReorderIdentities(t *testing.T) {
	am := openIdentityList(t, identityForm(t))
	before := am
	am = pressAM(t, am, runesKey("J"))
	if !slices.Equal(identityFroms(am), []string{"help@ambers.example", "James <james@ambers.example>"}) || am.identityCursor != 1 {
		t.Fatalf("shift+j: %q cursor %d", identityFroms(am), am.identityCursor)
	}
	if !slices.Equal(identityFroms(before), []string{"James <james@ambers.example>", "help@ambers.example"}) {
		t.Fatal("reordering changed an earlier copy of the form")
	}
	am = pressAM(t, am, runesKey("J"))
	if am.identityCursor != 1 {
		t.Fatalf("shift+j past the end moved the cursor to %d", am.identityCursor)
	}
	am = pressAM(t, am, runesKey("K"))
	if !slices.Equal(identityFroms(am), identityFroms(before)) || am.identityCursor != 0 {
		t.Fatalf("shift+k: %q cursor %d", identityFroms(am), am.identityCursor)
	}
	// The order is the From picker's order.
	am = pressAM(t, am, runesKey("J"), keyEsc)
	if got := am.buildCfg().SendingAddresses(); !slices.Equal(got, []string{"other@atlas.example", "help@ambers.example", "James <james@ambers.example>"}) {
		t.Fatalf("sending addresses = %q", got)
	}
}

func TestEscDiscardsIdentityEdits(t *testing.T) {
	am := openIdentityList(t, identityForm(t))
	am = pressAM(t, am, runesKey("e"))
	am.idSigArea.SetValue("changed")
	am = pressAM(t, am, keyEsc)
	if am.mode != amIdentities || am.identities[0].Signature != "Ambers sig" {
		t.Fatalf("esc in the editor kept the edit: mode %v %#v", am.mode, am.identities[0])
	}

	// Esc on the account form drops every identity change with the rest.
	am = pressAM(t, am, runesKey("d"), runesKey("y"), keyEsc, keyEsc)
	if am.mode != amList {
		t.Fatalf("esc on the form: mode %v", am.mode)
	}
	am = pressAM(t, am, runesKey("e"))
	if !slices.Equal(am.identities, identityFormConfig().Identities) {
		t.Fatalf("reopened form shows discarded changes: %#v", am.identities)
	}
}

func TestIdentityEditorValidation(t *testing.T) {
	dir := t.TempDir()
	script := filepath.Join(dir, "script.html")
	if err := os.WriteFile(script, []byte(`<p>hi</p><script>alert(1)</script>`), 0o600); err != nil {
		t.Fatal(err)
	}
	tests := []struct {
		name, from, html string
		field            idField
		want             string
	}{
		{"empty from", "", "", idFieldFrom, "FROM IS REQUIRED"},
		{"not an address", "James", "", idFieldFrom, "FROM NEEDS AN EMAIL ADDRESS"},
		{"hash for at", "james#ambers.example", "", idFieldFrom, "HAS # WHERE @ BELONGS"},
		{"two addresses", "a@ambers.example, b@ambers.example", "", idFieldFrom, "FROM NEEDS AN EMAIL ADDRESS"},
		{"account from", "JAMES@atlas.example", "", idFieldFrom, "ACCOUNT'S OWN FROM"},
		{"an alias", "Other <other@ATLAS.example>", "", idFieldFrom, "ALREADY AN EMAIL ALIAS"},
		{"another identity", "help@AMBERS.example", "", idFieldFrom, "ANOTHER IDENTITY"},
		{"script in the HTML file", "new@ambers.example", script, idFieldSignatureHTML, "HTML SIGNATURE"},
		{"missing HTML file", "new@ambers.example", filepath.Join(dir, "gone.html"), idFieldSignatureHTML, "HTML SIGNATURE"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			am := pressAM(t, openIdentityList(t, identityForm(t)), runesKey("a"))
			am.idFromInput.SetValue(tt.from)
			am.idSigHTMLInput.SetValue(tt.html)
			am = pressAM(t, am, keyCtrlS)
			if am.mode != amIdentityEdit || !am.hasIdentityInvalid || am.identityInvalid != tt.field || am.identityField != tt.field {
				t.Fatalf("mode %v invalid %v/%v focus %v, want the editor with %v marked", am.mode, am.hasIdentityInvalid, am.identityInvalid, am.identityField, tt.field)
			}
			if !strings.Contains(am.statusMsg, tt.want) {
				t.Fatalf("status %q lacks %q", am.statusMsg, tt.want)
			}
			if len(am.identities) != 2 {
				t.Fatalf("a rejected identity was added: %#v", am.identities)
			}
		})
	}

	// Editing an identity may keep its own address.
	am := pressAM(t, openIdentityList(t, identityForm(t)), runesKey("e"), keyCtrlS)
	if am.mode != amIdentities {
		t.Fatalf("re-saving an unchanged identity failed: %q", am.statusMsg)
	}
}

func TestAccountSaveRechecksIdentities(t *testing.T) {
	am := identityForm(t)
	// The alias now covers an identity's address.
	am.aliasesInput.SetValue("other@atlas.example, help@ambers.example")
	f := am.validateForm(am.buildCfg())
	if f.field != amFieldIdentities || !strings.Contains(f.msg, "IDENTITY 2: THAT ADDRESS IS ALREADY AN EMAIL ALIAS") {
		t.Fatalf("validateForm = %v %q", f.field, f.msg)
	}

	// A hand-edited config can carry an identity the editor never checked.
	am = identityForm(t)
	am.identities = append(slices.Clone(am.identities), config.IdentityConfig{From: "broken"})
	if f := am.validateForm(am.buildCfg()); f.field != amFieldIdentities || !strings.Contains(f.msg, "IDENTITY 3") {
		t.Fatalf("validateForm = %v %q", f.field, f.msg)
	}
}

func TestAltFFromIdentityEditorReturnsThere(t *testing.T) {
	dir := t.TempDir()
	picked := filepath.Join(dir, "ambers.html")
	if err := os.WriteFile(picked, []byte("<p>Ambers</p>"), 0o600); err != nil {
		t.Fatal(err)
	}
	am := pressAM(t, openIdentityList(t, identityForm(t)), runesKey("e"))
	am.focusIdentityField(idFieldSignatureHTML)
	am.idSigHTMLInput.SetValue(filepath.Join(dir, "missing.html"))
	am = pressAM(t, am, keyAltF)
	if am.mode != amPickSigHTML {
		t.Fatalf("alt+f: mode %v status %q", am.mode, am.statusMsg)
	}
	// The list starts with "..": jump to the file by its first letter.
	am = pressAM(t, am, runesKey("a"), keyEnter)
	if am.mode != amIdentityEdit || am.idSigHTMLInput.Value() != picked {
		t.Fatalf("after picking: mode %v identity file %q", am.mode, am.idSigHTMLInput.Value())
	}
	if am.sigHTMLInput.Value() != "" {
		t.Fatalf("the pick also changed the account's HTML signature: %q", am.sigHTMLInput.Value())
	}
	am = pressAM(t, am, keyCtrlS)
	if am.identities[0].SignatureHTMLFile != picked {
		t.Fatalf("identity file = %q", am.identities[0].SignatureHTMLFile)
	}

	// From the account form, alt+f still fills the account's field.
	am = pressAM(t, am, keyEsc)
	am.focusField(amFieldSignatureHTML)
	am.sigHTMLInput.SetValue(filepath.Join(dir, "missing.html"))
	am = pressAM(t, am, keyAltF, runesKey("a"), keyEnter)
	if am.mode != amEdit || am.sigHTMLInput.Value() != picked {
		t.Fatalf("account alt+f: mode %v file %q", am.mode, am.sigHTMLInput.Value())
	}
}

func TestServerLookupStillAppliesWhileInTheIdentityList(t *testing.T) {
	am := NewAccountManager(nil)
	am = pressAM(t, am, runesKey("a"))
	am.userInput.SetValue("alice@example.org")
	am = openIdentityList(t, am)
	am = am.applyDiscovery(ServersDiscoveredMsg{Email: "alice@example.org", Result: srvResult})
	if am.imapHostInput.Value() != "mail.example.org" {
		t.Fatalf("discovery result dropped while the identity list was open: %q", am.imapHostInput.Value())
	}
}

// Loading an account with identities into the form and saving it again must
// lose nothing: the whole account, identities included, comes back identical
// from config.toml. This runs the real save path, from Ctrl+S through the IMAP
// check, the model's config update and config.Save, to config.Load.
func TestAccountFormRoundTripKeepsIdentities(t *testing.T) {
	backend := imapmemserver.New()
	user := imapmemserver.NewUser("james@atlas.example", "password")
	backend.AddUser(user)
	if err := user.Create("INBOX", nil); err != nil {
		t.Fatal(err)
	}
	server := imapserver.New(&imapserver.Options{InsecureAuth: true, NewSession: func(*imapserver.Conn) (imapserver.Session, *imapserver.GreetingData, error) {
		return backend.NewSession(), nil, nil
	}})
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	go func() { _ = server.Serve(listener) }()
	t.Cleanup(func() { _ = server.Close(); _ = listener.Close() })

	sigDir := t.TempDir()
	writeHTML := func(name, body string) string {
		path := filepath.Join(sigDir, name)
		if err := os.WriteFile(path, []byte(body), 0o600); err != nil {
			t.Fatal(err)
		}
		return path
	}
	original := identityFormConfig()
	original.IMAPHost, original.IMAPPort, original.IMAPTLS = "127.0.0.1", listener.Addr().(*net.TCPAddr).Port, false
	original.SMTPHost, original.SMTPTLS = "127.0.0.1", false
	original.Password = "password"
	original.SignatureHTMLFile = writeHTML("atlas.html", "<p>Atlas</p>")
	original.Identities = []config.IdentityConfig{
		{From: "James <james@ambers.example>", Signature: "James\nAmbers", SignatureHTMLFile: writeHTML("ambers.html", "<p>Ambers</p>")},
		{From: "help@ambers.example", SignatureHTMLFile: writeHTML("help.html", "<p>Help</p>")},
		{From: "orders@ambers.example"},
	}

	m, saved, called := newIdentityModel(t, original)
	t.Cleanup(m.sessions.Close)
	m.accountManager = m.newAccountManager()
	m.overlay = overlayAccountManager
	press := func(msg tea.Msg) tea.Cmd {
		t.Helper()
		next, cmd := m.Update(msg)
		m = next.(Model)
		return cmd
	}

	press(runesKey("e"))
	m.accountManager.focusField(amFieldIdentities)
	press(keyEnter)
	press(runesKey("e")) // open the first identity and leave it as it is
	press(keyCtrlS)
	press(keyEsc)
	if m.accountManager.mode != amEdit {
		t.Fatalf("back on the form: mode %v status %q", m.accountManager.mode, m.accountManager.statusMsg)
	}
	save := press(keyCtrlS)
	if save == nil {
		t.Fatalf("ctrl+s gave no save command; status %q", m.accountManager.statusMsg)
	}
	savedMsg, ok := save().(AccountSavedMsg)
	if !ok || savedMsg.Err != nil {
		t.Fatalf("save command returned %#v", savedMsg)
	}
	m = runAccountPersistence(t, m, savedMsg)
	if !*called {
		t.Fatal("the config was never saved")
	}

	if got, ok := m.cfg.AccountByID(original.ID); !ok || !got.Equal(original) {
		t.Fatalf("account in memory after save:\n got %#v\nwant %#v", got, original)
	}

	// Through the file itself, the way the next start reads it.
	if err := config.Save(*saved); err != nil {
		t.Fatal(err)
	}
	raw, err := os.ReadFile(filepath.Join(os.Getenv("XDG_CONFIG_HOME"), "tidemail", "config.toml"))
	if err != nil {
		t.Fatal(err)
	}
	if n := strings.Count(string(raw), "[[account.identity]]"); n != 3 {
		t.Fatalf("config.toml has %d identity tables, want 3:\n%s", n, raw)
	}
	loaded, err := config.Load()
	if err != nil {
		t.Fatal(err)
	}
	got, ok := loaded.AccountByID(original.ID)
	if !ok || !got.Equal(original) {
		t.Fatalf("account after reloading config.toml:\n got %#v\nwant %#v", got, original)
	}
}

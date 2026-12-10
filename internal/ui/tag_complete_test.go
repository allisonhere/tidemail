package ui

import (
	"context"
	"encoding/json"
	"strings"
	"testing"

	"github.com/allisonhere/tidemail/internal/db"
	"github.com/allisonhere/tidemail/internal/filter"
	"github.com/allisonhere/tidemail/internal/mailtag"
	tea "github.com/charmbracelet/bubbletea"
)

func choice(name string) tagChoice {
	return tagChoice{tag: filter.Tag{Name: name, Kind: filter.TagCategory}, chip: annotationTag{kind: tagCategory, category: strings.ToLower(name)}}
}

func TestActiveTagToken(t *testing.T) {
	cases := []struct {
		value  string
		cursor int // rune index
		prefix string
		ok     bool
	}{
		{"invoice #bi", 11, "bi", true},
		{"#", 1, "", true},
		{`archive #"To D`, 14, "To D", true},
		{`archive #"To Do" x`, 16, "", false}, // closing quote typed: the tag is complete
		{"from:bob", 8, "", false},
		{"plain words", 11, "", false},
		{"ünï #bé", 7, "bé", true},
		{"a #b c", 4, "b", true}, // cursor inside the text, not at its end
	}
	for _, c := range cases {
		_, _, prefix, ok := activeToken(c.value, byteOffset(c.value, c.cursor), '#')
		if ok != c.ok || prefix != c.prefix {
			t.Errorf("activeToken(%q, %d) = %q, %v; want %q, %v", c.value, c.cursor, prefix, ok, c.prefix, c.ok)
		}
	}
}

func TestAcceptReplacesTokenAndQuotesNames(t *testing.T) {
	tc := newTagComplete([]tagChoice{choice("billing"), choice("To Do")})

	tc.refresh("invoice #bi", 11)
	got, cursor := tc.accept("invoice #bi")
	if got != "invoice #billing " || cursor != len([]rune(got)) {
		t.Fatalf("accept = %q, %d", got, cursor)
	}

	// Mid-text: the rest of the token is replaced and the existing space reused.
	tc.refresh("a #b c", 4)
	if got, cursor = tc.accept("a #b c"); got != "a #billing c" || cursor != len("a #billing ") {
		t.Fatalf("mid-text accept = %q, %d", got, cursor)
	}

	// A name with a space is written the way search reads it.
	tc.refresh("#to", 3)
	if got, _ = tc.accept("#to"); got != `#"To Do" ` {
		t.Fatalf("quoted accept = %q", got)
	}
}

func TestTagMatchesOrderAndExactHiding(t *testing.T) {
	choices := []tagChoice{choice("newsletter"), choice("github"), choice("git-hub-mirror")}
	names := func(prefix string) []string {
		var out []string
		for _, c := range matchTagChoices(choices, prefix) {
			out = append(out, c.tag.Name)
		}
		return out
	}
	if got := strings.Join(names("git"), ","); got != "github,git-hub-mirror" {
		t.Fatalf("prefix matches = %s", got)
	}
	if got := strings.Join(names("sl"), ","); got != "newsletter" {
		t.Fatalf("contains fallback = %s", got)
	}
	if got := names("github"); len(got) != 0 {
		t.Fatalf("a tag typed in full should not keep the list open, got %v", got)
	}
}

func TestTagListLifecycle(t *testing.T) {
	tc := newTagComplete([]tagChoice{choice("billing"), choice("bills")})
	tc.refresh("#b", 2)
	if !tc.visible() {
		t.Fatal("list should open on #b")
	}
	tc.dismissed = true
	tc.refresh("#b", 2) // the cursor moving is not a text change
	if tc.visible() {
		t.Fatal("a dismissed list must stay closed until the text changes")
	}
	tc.refresh("#bi", 3)
	if !tc.visible() {
		t.Fatal("typing should reopen a dismissed list")
	}
	tc.refresh("#bi ", 4)
	if tc.visible() {
		t.Fatal("a space ends the tag")
	}
}

// taggedInboxModel has one inbox message per account A, tagged by a plugin
// ("billing" category), plus a Thunderbird-style IMAP tag on the account.
func taggedInboxModel(t *testing.T) (Model, *db.DB, int64, int64) {
	t.Helper()
	m, database, accA, _ := modelWithTwoAccounts(t)
	if err := database.SaveMailTag(mailtag.Definition{AccountID: accA, Keyword: "$label4", Name: "To Do", Color: "#3333ff"}); err != nil {
		t.Fatal(err)
	}
	var inbox int64
	for _, mb := range m.mailboxes {
		if mb.AccountID == accA && mb.Name == "INBOX" {
			inbox = mb.ID
		}
	}
	msgs, err := database.ListMessages(inbox)
	if err != nil || len(msgs) != 1 {
		t.Fatalf("messages = %v, %v", msgs, err)
	}
	return m, database, inbox, msgs[0].ID
}

func TestTagChoicesListsEveryKindOnce(t *testing.T) {
	m, database, _, msgID := taggedInboxModel(t)
	for plugin, category := range map[string]string{"smart": "billing", "other": "Not A Valid Row Tag!"} {
		anns := []db.PluginAnnotation{{PluginID: plugin, MessageID: msgID, Key: db.ClassificationCategory, Value: category}}
		if err := database.ReplacePluginAnnotations(plugin, msgID, anns); err != nil {
			t.Fatal(err)
		}
	}
	var names []string
	for _, c := range m.tagChoices(m.accounts[0].ID) {
		names = append(names, c.tag.Name)
	}
	got := strings.Join(names, ",")
	if got != "reply,urgent,important,To Do,billing" {
		t.Fatalf("choices = %s", got)
	}
	// The other account has no IMAP tags: its list is the built-ins and categories.
	names = nil
	for _, c := range m.tagChoices(m.accounts[1].ID) {
		names = append(names, c.tag.Name)
	}
	if got := strings.Join(names, ","); got != "reply,urgent,important,billing" {
		t.Fatalf("account B choices = %s", got)
	}
}

func typeRunes(t *testing.T, m Model, text string) Model {
	t.Helper()
	for _, r := range text {
		next, _ := m.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{r}})
		m = next.(Model)
	}
	return m
}

func TestFilterInputTagDropdown(t *testing.T) {
	m, database, _, msgID := taggedInboxModel(t)
	if err := database.ReplacePluginAnnotations("smart", msgID, []db.PluginAnnotation{{PluginID: "smart", MessageID: msgID, Key: db.ClassificationCategory, Value: "billing"}}); err != nil {
		t.Fatal(err)
	}
	m.filterManager = m.newFilterManager()
	m.overlay = overlayFilterManager
	m.cfg.AI.Provider = "ollama" // with a provider, n asks how to write the rule
	m = typeRunes(t, m, "nd")
	m.filterManager.acctCursor = 1 // account A
	next, _ := m.Update(tea.KeyMsg{Type: tea.KeyEnter})
	m = next.(Model)
	if m.filterManager.mode != fmInput {
		t.Fatalf("mode = %v, want input", m.filterManager.mode)
	}

	m = typeRunes(t, m, "archive #b")
	if !m.filterManager.tags.visible() {
		t.Fatal("typing #b should open the tag list")
	}
	// The list is drawn under the input.
	view := m.renderFilterManager(70, 24, newManagerChrome(70, m.styles.Theme, m.styles.PlainUI))
	if !strings.Contains(strings.ToUpper(view), "BILLING") {
		t.Fatalf("list not rendered:\n%s", view)
	}

	// Esc closes the list only; the second Esc leaves the box.
	next, _ = m.Update(tea.KeyMsg{Type: tea.KeyEsc})
	m = next.(Model)
	if m.filterManager.mode != fmInput || m.filterManager.tags.visible() {
		t.Fatalf("first esc should only close the list (mode %v)", m.filterManager.mode)
	}
	// More typing reopens it; Tab inserts the tag instead of generating.
	m = typeRunes(t, m, "i")
	next, cmd := m.Update(tea.KeyMsg{Type: tea.KeyTab})
	m = next.(Model)
	if cmd != nil && m.filterManager.status == "generating…" {
		t.Fatal("tab must not start generating")
	}
	if got := m.filterManager.input.Value(); got != "archive #billing " {
		t.Fatalf("input = %q", got)
	}
	if m.filterManager.tags.visible() {
		t.Fatal("the list should close once the tag is in")
	}
}

func TestSearchBoxTagDropdown(t *testing.T) {
	m, database, _, msgID := taggedInboxModel(t)
	if err := database.ReplacePluginAnnotations("smart", msgID, []db.PluginAnnotation{{PluginID: "smart", MessageID: msgID, Key: db.ClassificationCategory, Value: "billing"}}); err != nil {
		t.Fatal(err)
	}
	m.searchMode, m.searchEditing = true, true
	m.searchInput.Focus()
	m.beginSearchEditing()

	m = typeRunes(t, m, "invoice #b")
	if !m.searchTagsVisible() {
		t.Fatal("typing #b in search should open the tag list")
	}
	next, _ := m.Update(tea.KeyMsg{Type: tea.KeyEnter})
	m = next.(Model)
	if !m.searchEditing {
		t.Fatal("enter with the list open should insert the tag, not commit the search")
	}
	if got := m.searchInput.Value(); got != "invoice #billing " {
		t.Fatalf("search = %q", got)
	}
	if m.searchQuery != "invoice #billing" {
		t.Fatalf("live query = %q, want the tag searched as soon as it is inserted", m.searchQuery)
	}
}

func saveTagRule(t *testing.T, database *db.DB, accountID int64, c filter.Condition) {
	t.Helper()
	rule := filter.Rule{Match: filter.MatchAll, Conditions: []filter.Condition{c}, Action: filter.Action{Type: filter.ActionMove, Target: "Reading"}}
	blob, _ := json.Marshal(rule)
	if _, err := database.UpsertRule(db.RuleRecord{AccountID: accountID, Enabled: true, Name: "tag", JSON: string(blob)}); err != nil {
		t.Fatal(err)
	}
}

func TestArrivalTagRules(t *testing.T) {
	m, database, inboxID, _ := taggedInboxModel(t)
	_ = m
	mailbox, _ := database.GetMailbox(inboxID)
	arrived := func() []db.Message {
		msgs, _ := database.ListMessages(inboxID)
		return msgs
	}

	// "Not tagged reply" is true of mail no plugin has seen yet, so while plugins
	// run on new mail it waits instead of acting on arrival.
	saveTagRule(t, database, mailbox.AccountID, filter.Condition{Field: filter.FieldTag, Op: filter.OpNotHas, Value: "reply"})
	survivors, err := applyRulesOnArrival(context.Background(), database, nil, mailbox, arrived(), true)
	if err != nil || len(survivors) != 1 {
		t.Fatalf("deferred: survivors %d, err %v; the rule should not have acted", len(survivors), err)
	}
	// With no plugin running, no tag is coming, so the rule applies.
	survivors, err = applyRulesOnArrival(context.Background(), database, nil, mailbox, arrived(), false)
	if err != nil || len(survivors) != 0 {
		t.Fatalf("not deferred: survivors %d, err %v; the rule should have moved the message", len(survivors), err)
	}
}

func TestAnnotationsArrivingRunTagRules(t *testing.T) {
	m, database, inboxID, msgID := taggedInboxModel(t)
	accountID := m.mailboxByID(inboxID).AccountID
	saveTagRule(t, database, accountID, filter.Condition{Field: filter.FieldTag, Op: filter.OpHas, Value: "reply"})

	if cmd := m.applyTagRulesToMessageCmd(msgID); cmd != nil {
		if msg := cmd(); msg != nil {
			t.Fatalf("an untagged message should not match: %#v", msg)
		}
	}
	if err := database.ReplacePluginAnnotations("smart", msgID, []db.PluginAnnotation{{PluginID: "smart", MessageID: msgID, Key: db.ClassificationNeedsReply, Value: "true"}}); err != nil {
		t.Fatal(err)
	}
	cmd := m.applyTagRulesToMessageCmd(msgID)
	if cmd == nil {
		t.Fatal("expected a command for a message the plugin just tagged")
	}
	run, ok := cmd().(FilterRunMsg)
	if !ok || run.Err != nil || run.Applied != 1 {
		t.Fatalf("run = %#v", run)
	}
	if left, _ := database.ListMessages(inboxID); len(left) != 0 {
		t.Fatalf("message should have moved out of the inbox, %d left", len(left))
	}

	// Rules that do not test a tag are not re-run by an annotation.
	m2, database2, inbox2, msg2 := taggedInboxModel(t)
	saveSubstackRule(t, database2, 0)
	if cmd := m2.applyTagRulesToMessageCmd(msg2); cmd != nil {
		t.Fatalf("a non-tag rule must not be run on annotation arrival (inbox %d)", inbox2)
	}
}

func TestFolderTokensAndInsertion(t *testing.T) {
	_, _, prefix, ok := activeToken(`move to !"My Fo`, byteOffset(`move to !"My Fo`, 15), '!')
	if !ok || prefix != "My Fo" {
		t.Fatalf("quoted folder prefix = %q, %v", prefix, ok)
	}
	// A # list does not open inside a ! token and vice versa.
	if _, _, _, ok := activeToken("move to !rec", 12, '#'); ok {
		t.Fatal("a !token must not open the tag list")
	}
	if _, _, _, ok := activeToken("tagged #rec", 11, '!'); ok {
		t.Fatal("a #token must not open the folder list")
	}
	for name, want := range map[string]string{
		"Receipts":      "!Receipts",
		"Work/2024":     "!Work/2024",
		"INBOX.Reading": "!INBOX.Reading",
		"My Folder":     `!"My Folder"`,
		"Old.":          `!"Old."`,
	} {
		if got := tokenInsertion('!', name); got != want {
			t.Errorf("tokenInsertion(%q) = %q, want %q", name, got, want)
		}
	}
}

func TestFolderListMatchesDisplayName(t *testing.T) {
	folders := []tagChoice{
		{tag: filter.Tag{Name: "INBOX.Receipts"}, folder: true, alt: "Receipts"},
		{tag: filter.Tag{Name: "INBOX.Work"}, folder: true, alt: "Work"},
	}
	fc := newFolderComplete(folders)
	fc.refresh("move to !rec", 12)
	if !fc.visible() || fc.matches[0].tag.Name != "INBOX.Receipts" {
		t.Fatalf("matches = %+v", fc.matches)
	}
	text, _ := fc.accept("move to !rec")
	if text != "move to !INBOX.Receipts " {
		t.Fatalf("accept = %q", text)
	}
}

func TestFilterInputFolderDropdownAndBlurb(t *testing.T) {
	m, _, _, _ := taggedInboxModel(t)
	m.filterManager = m.newFilterManager()
	m.overlay = overlayFilterManager
	m.cfg.AI.Provider = "ollama"
	m = typeRunes(t, m, "nd")
	m.filterManager.acctCursor = 1
	next, _ := m.Update(tea.KeyMsg{Type: tea.KeyEnter})
	m = next.(Model)

	chrome := newManagerChrome(70, m.styles.Theme, m.styles.PlainUI)
	if view := m.renderFilterManager(70, 24, chrome); !strings.Contains(view, "Type #tag or !folder to bring up a list") {
		t.Fatalf("blurb missing:\n%s", view)
	}

	m = typeRunes(t, m, "move to !")
	if !m.filterManager.folders.visible() || m.filterManager.tags.visible() {
		t.Fatal("typing ! should open the folder list only")
	}
	view := m.renderFilterManager(70, 24, chrome)
	if !strings.Contains(view, "INBOX") || !strings.Contains(view, "Type #tag or !folder") {
		t.Fatalf("folder list or blurb not rendered:\n%s", view)
	}
	next, _ = m.Update(tea.KeyMsg{Type: tea.KeyDown})
	m = next.(Model)
	next, _ = m.Update(tea.KeyMsg{Type: tea.KeyTab})
	m = next.(Model)
	if got := m.filterManager.input.Value(); !strings.HasPrefix(got, "move to !INBOX") || m.filterManager.status == "generating…" {
		t.Fatalf("input = %q", got)
	}
}

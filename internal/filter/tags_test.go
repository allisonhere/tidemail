package filter

import (
	"slices"
	"strings"
	"testing"

	"github.com/allisonhere/tidemail/internal/db"
	"github.com/allisonhere/tidemail/internal/mailtag"
)

var testTags = []Tag{
	{Name: "reply", Kind: TagAttention},
	{Name: "important", Kind: TagAttention},
	{Name: "To Do", Keyword: "$label4", Kind: TagMail},
	{Name: "github", Kind: TagCategory},
	{Name: "billing", Kind: TagCategory},
}

func tagRule(op, value, key string) Rule {
	return Rule{Match: MatchAll, Conditions: []Condition{{Field: FieldTag, Op: op, Value: value, Key: key}}, Action: Action{Type: ActionArchive}}
}

func TestTagMatchIsExactNotPrefix(t *testing.T) {
	m := db.Message{Tags: []string{"github"}}
	if !tagRule(OpHas, "GitHub", "").Matches(m) {
		t.Fatal("has github should match a github tag, ignoring case")
	}
	// Search matches #git against github while typing; a rule that moves or
	// deletes mail must not widen like that.
	if tagRule(OpHas, "git", "").Matches(m) {
		t.Fatal("has git must not match the github tag")
	}
	if tagRule(OpNotHas, "github", "").Matches(m) {
		t.Fatal("not_has github must not match a message with the tag")
	}
	if !tagRule(OpNotHas, "billing", "").Matches(m) {
		t.Fatal("not_has billing should match a message without it")
	}
}

func TestTagKeyMatchesKeywordNotName(t *testing.T) {
	renamed := db.Message{Tags: []string{keywordIdentity + "$label4", "errands"}}
	if !tagRule(OpHas, "To Do", "$label4").Matches(renamed) {
		t.Fatal("a rule keyed on the keyword should survive the tag being renamed")
	}
	// Another tag that happens to be called "To Do" is not this keyword.
	lookalike := db.Message{Tags: []string{"to do"}}
	if tagRule(OpHas, "To Do", "$label4").Matches(lookalike) {
		t.Fatal("a keyed rule must not match by name")
	}
}

func TestResolveTagsNormalizesAndRejectsUnknown(t *testing.T) {
	r := tagRule(OpContains, "to do", "")
	r.Conditions = append(r.Conditions, Condition{Field: FieldTag, Op: OpNotContains, Value: "BILLING"})
	if err := ResolveTags(&r, testTags); err != nil {
		t.Fatalf("ResolveTags: %v", err)
	}
	got := r.Conditions
	if got[0].Op != OpHas || got[0].Value != "To Do" || got[0].Key != "$label4" {
		t.Fatalf("keyword tag resolved to %+v", got[0])
	}
	if got[1].Op != OpNotHas || got[1].Value != "billing" || got[1].Key != "" {
		t.Fatalf("category tag resolved to %+v", got[1])
	}

	for _, bad := range []Rule{tagRule(OpHas, "invoices", ""), tagRule(OpHas, "bill", "")} {
		err := ResolveTags(&bad, testTags)
		if err == nil || !strings.Contains(err.Error(), "unknown tag") {
			t.Fatalf("ResolveTags(%q) = %v, want unknown tag error (no prefix guessing for rules)", bad.Conditions[0].Value, err)
		}
	}
}

func TestValidateTagOps(t *testing.T) {
	if err := Validate(tagRule(OpHas, "github", ""), nil); err != nil {
		t.Fatalf("has: %v", err)
	}
	if err := Validate(tagRule(OpStartsWith, "git", ""), nil); err == nil {
		t.Fatal("starts_with on a tag should be rejected")
	}
	bad := Rule{Match: MatchAll, Conditions: []Condition{{Field: FieldFrom, Op: OpHas, Value: "x"}}, Action: Action{Type: ActionArchive}}
	if err := Validate(bad, nil); err == nil {
		t.Fatal("has on a header field should be rejected")
	}
}

func TestReferencedTags(t *testing.T) {
	cases := []struct {
		english string
		want    []string
	}{
		{`archive #github mail`, []string{"github"}},
		{`move #"to do" and #reply to Work`, []string{"To Do", "reply"}},
		{`#gith #github`, []string{"github"}},          // a unique prefix resolves; no duplicates
		{`issue #3 and #nothing here`, nil},            // not tags: left to the model as text
		{`#b names only billing`, []string{"billing"}}, // unique prefix
	}
	for _, c := range cases {
		var got []string
		for _, tag := range ReferencedTags(c.english, testTags) {
			got = append(got, tag.Name)
		}
		if !slices.Equal(got, c.want) {
			t.Errorf("ReferencedTags(%q) = %v, want %v", c.english, got, c.want)
		}
	}
}

func TestPromptListsTags(t *testing.T) {
	prompt := Prompt("archive #github", []string{"INBOX"}, testTags, nil)
	for _, want := range []string{"Existing tags: reply, important, To Do, github, billing", "use these exact values: github", "has, not_has"} {
		if !strings.Contains(prompt, want) {
			t.Fatalf("prompt missing %q:\n%s", want, prompt)
		}
	}
}

func TestLoadTagsMatchesWhatSearchShows(t *testing.T) {
	t.Setenv("XDG_DATA_HOME", t.TempDir())
	database, err := db.Open()
	if err != nil {
		t.Fatalf("Open: %v", err)
	}
	defer database.Close()
	account, _ := database.AddAccount("", "Personal", "")
	inbox, _ := database.UpsertMailbox(db.Mailbox{AccountID: account, Name: "INBOX", Delimiter: "/"})
	if err := database.SaveMailTag(mailtag.Definition{AccountID: account, Keyword: "$label4", Name: "Errands"}); err != nil {
		t.Fatal(err)
	}
	for uid, flags := range map[uint32][]string{1: {"$label4"}, 2: nil, 3: nil} {
		if err := database.UpsertMessage(db.Message{MailboxID: inbox, UID: uid, Subject: "m", Flags: flags}); err != nil {
			t.Fatal(err)
		}
	}
	msgs, _ := database.ListMessages(inbox)
	byUID := map[uint32]int64{}
	for _, m := range msgs {
		byUID[m.UID] = m.ID
	}
	anns := func(id int64, kv ...string) {
		var list []db.PluginAnnotation
		for i := 0; i < len(kv); i += 2 {
			list = append(list, db.PluginAnnotation{PluginID: "smart", MessageID: id, Key: kv[i], Value: kv[i+1]})
		}
		if err := database.ReplacePluginAnnotations("smart", id, list); err != nil {
			t.Fatal(err)
		}
	}
	anns(byUID[2], db.ClassificationCategory, "billing", db.ClassificationNeedsReply, "true")
	anns(byUID[3], db.ClassificationCategory, "billing")
	// The user's correction wins over the plugin's category.
	if err := database.SetClassificationOverride(byUID[3], db.ClassificationCategory, "github"); err != nil {
		t.Fatal(err)
	}

	if err := LoadTags(database, account, msgs); err != nil {
		t.Fatalf("LoadTags: %v", err)
	}
	has := func(uid uint32, r Rule) bool {
		for _, m := range msgs {
			if m.UID == uid {
				return r.Matches(m)
			}
		}
		t.Fatalf("no message %d", uid)
		return false
	}
	if !has(1, tagRule(OpHas, "To Do", "$label4")) || !has(1, tagRule(OpHas, "Errands", "")) {
		t.Fatal("keyword tag should match by keyword and by its local name")
	}
	if has(1, tagRule(OpHas, "To Do", "")) {
		t.Fatal("the old name must not match once the tag is renamed")
	}
	if !has(2, tagRule(OpHas, "billing", "")) || !has(2, tagRule(OpHas, "reply", "")) {
		t.Fatal("plugin category and attention tag should match")
	}
	if has(3, tagRule(OpHas, "billing", "")) || !has(3, tagRule(OpHas, "github", "")) {
		t.Fatal("the user's category correction should replace the plugin's")
	}
	if !has(1, tagRule(OpNotHas, "reply", "")) {
		t.Fatal("an untagged message should match not_has")
	}
}

func TestWaitsForPluginTags(t *testing.T) {
	cases := []struct {
		rule Rule
		want bool
	}{
		{tagRule(OpHas, "reply", ""), false},
		{tagRule(OpNotHas, "reply", ""), true},
		{tagRule(OpNotHas, "To Do", "$label4"), false}, // keywords are on the message at arrival
	}
	for _, c := range cases {
		if got := c.rule.WaitsForPluginTags(); got != c.want {
			t.Errorf("%+v: WaitsForPluginTags = %v, want %v", c.rule.Conditions, got, c.want)
		}
	}
}

func TestFolderRefs(t *testing.T) {
	got := FolderRefs(`move #billing to !Receipts, then !"My Folder" and !Work/2024. Wow!`)
	want := []string{"Receipts", "My Folder", "Work/2024"}
	if !slices.Equal(got, want) {
		t.Fatalf("FolderRefs = %q, want %q", got, want)
	}
}

func TestReferencedFoldersResolveExistingOnly(t *testing.T) {
	folders := []string{"INBOX", "Receipts", "Receipts/Old", "Work"}
	cases := []struct {
		english string
		want    []string
	}{
		{"move to !receipts", []string{"Receipts"}}, // exact beats the longer prefix match
		{"move to !wo", []string{"Work"}},           // unique prefix
		{"move to !Rec", nil},                       // ambiguous: left as written
		{"move to !Brand New", nil},                 // a new folder to create
	}
	for _, c := range cases {
		if got := ReferencedFolders(c.english, folders); !slices.Equal(got, c.want) {
			t.Errorf("ReferencedFolders(%q) = %q, want %q", c.english, got, c.want)
		}
	}
	prompt := Prompt("move to !wo", folders, nil, nil)
	for _, want := range []string{"use these exact names as the move target: Work", "otherwise it is the name of a new folder"} {
		if !strings.Contains(prompt, want) {
			t.Fatalf("prompt missing %q:\n%s", want, prompt)
		}
	}
}

func TestRuleUsesTags(t *testing.T) {
	if !tagRule(OpHas, "github", "").UsesTags() {
		t.Fatal("a tag condition must report UsesTags true")
	}
	header := Rule{Conditions: []Condition{{Field: FieldFrom, Op: OpContains, Value: "x"}}}
	if header.UsesTags() {
		t.Fatal("a header-only rule must report UsesTags false")
	}
}

func TestFindTagPrefixAmbiguity(t *testing.T) {
	known := []Tag{{Name: "github"}, {Name: "gitlab"}}
	if got, err := FindTag(known, "gith", true); err != nil || got.Name != "github" {
		t.Fatalf("unique prefix = %+v, %v", got, err)
	}
	if _, err := FindTag(known, "git", true); err == nil || !strings.Contains(err.Error(), "ambiguous") {
		t.Fatalf("ambiguous prefix error = %v", err)
	}
	if _, err := FindTag(known, "nope", true); err == nil || !strings.Contains(err.Error(), "unknown") {
		t.Fatalf("unknown prefix error = %v", err)
	}
}

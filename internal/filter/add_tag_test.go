package filter

import (
	"strings"
	"testing"

	"github.com/allisonhere/tidemail/internal/db"
)

func TestAddTagActionResolvesOrStaysNew(t *testing.T) {
	targets := []Tag{{Name: "Servers", Keyword: "srv", Kind: TagMail}, {Name: "fresh", Kind: TagMail}}
	for _, test := range []struct{ target, key, wantName, wantKey string }{
		{"servers", "", "Servers", "srv"},
		{"#servers", "", "Servers", "srv"},
		{"old name", "srv", "Servers", "srv"}, // renamed since the rule was saved
		{"serv", "", "serv", ""},              // never widened to a longer name
		{`#"Home Lab"`, "", "Home Lab", ""},
		{"FRESH", "", "fresh", ""},
	} {
		r := Rule{Action: Action{Type: ActionTag, Target: test.target, Key: test.key}}
		if err := ResolveActionTag(&r, targets); err != nil || r.Action.Target != test.wantName || r.Action.Key != test.wantKey {
			t.Errorf("%q/%q = %+v, %v", test.target, test.key, r.Action, err)
		}
	}
}

func TestParseAddTag(t *testing.T) {
	const rule = `{"match":"all","conditions":[{"field":"from","op":"contains","value":"x"}],"action":{"type":"add_tag","target":"%","key":"\\Deleted"}}`
	r, err := Parse(strings.Replace(rule, "%", "#servers", 1), nil)
	if err != nil || r.Action.Target != "servers" || r.Action.Key != "" {
		t.Fatalf("rule = %+v, %v", r, err)
	}
	if !strings.HasSuffix(r.Summary(), `add tag "servers"`) {
		t.Fatalf("summary = %s", r.Summary())
	}
	if _, err := Parse(strings.Replace(rule, "%", "", 1), nil); err == nil {
		t.Fatal("accepted an add_tag action without a tag")
	}
}

func TestPromptSeparatesNewTags(t *testing.T) {
	known := []Tag{{Name: "servers", Keyword: "servers", Kind: TagMail}}
	prompt := Prompt("tag x with #serv", nil, known, append(known, Tag{Name: "serv", Kind: TagMail}))
	if !strings.Contains(prompt, "use these exact values: serv\n") || strings.Contains(prompt, "The description names these tags") {
		t.Fatalf("a created tag was read as the existing one it starts:\n%s", prompt)
	}
}

func TestWithAddedTagSatisfiesLaterConditions(t *testing.T) {
	m := WithAddedTag(db.Message{}, Action{Type: ActionTag, Target: "Home Lab", Key: "Home_Lab"})
	for _, c := range []Condition{{Field: FieldTag, Op: OpHas, Value: "home lab"}, {Field: FieldTag, Op: OpHas, Value: "renamed", Key: "home_lab"}} {
		if !(Rule{Match: MatchAll, Conditions: []Condition{c}}).Matches(m) {
			t.Errorf("%+v does not match", c)
		}
	}
}

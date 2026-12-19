package helpsearch

import (
	"strings"
	"testing"
)

var topics = []Topic{
	{"Mail", "Content Pane", "ctrl+d", "save all attachments to folder"},
	{"Mail", "Content Pane", "alt+o", "open one attachment with the default application; programs, macros, web pages and archives ask first"},
	{"Mail", "Compose Modal", "ctrl+t", "attach file"},
	{"Mail", "Compose Modal", "ctrl+x", "remove last attachment"},
	{"Mail", "Messages", "d", "delete selected message(s): hidden at once, 6s undo window (ctrl+z), then server confirmation; on failure the message returns"},
	{"Mail", "Accounts Pane", "d", "delete folder"},
	{"Mail", "Compose Modal", "ctrl+d", "send message"},
	{"Mail", "Accounts", "Email Alias", "comma-separated extra sending addresses; they use the signature of the account"},
	{"Mail", "Accounts", "Trash or Junk", "right-click the folder: counts every message on the server and deletes exactly those for good"},
	{"Mail", "Pickers", "Attach file", "enter opens the folder or attaches the file; letters jump"},
	{"Tasks", "In a new task", "#project", "file it"},
	{"Mail", "Messages", "r", "reply"},
	{"Mail", "Messages", "a", "archive"},
	{"Mail", "Messages", "A", "archive everything older"},
	{"Mail", "Settings Modal", "ctrl+s", "save and close"},
	{"Mail", "Settings Modal", "Appearance", "theme, density and icons"},
	{"Calendar", "Event", "n", "New event"},
	{"Tasks", "Tasks", "space", "Complete or reopen"},
	{"Tasks", "Tasks", "y / ctrl+c", "Copy the title"},
}

func TestFindHelpPutsTheAnswerFirst(t *testing.T) {
	for query, want := range map[string]string{
		"attach":                      "attach file",
		"atta":                        "attach file",
		"ATTACH":                      "attach file",
		"file attachment":             "attach file",
		"attach a file":               "attach file",
		"how do I attach a file?":     "attach file",
		"attatch":                     "attach file",
		"atach file":                  "attach file",
		"attahcment save":             "save all attachments to folder",
		"download attachments":        "save all attachments to folder",
		"how do I send an email":      "send message",
		"delete email":                "delete selected message(s): hidden at once, 6s undo window (ctrl+z), then server confirmation; on failure the message returns",
		"answer":                      "reply",
		"dark mode":                   "theme, density and icons",
		"create meeting":              "New event",
		"finish a to do":              "Complete or reopen",
		"finish task":                 "Complete or reopen",
		"ctrl+s":                      "save and close",
		"control s":                   "save and close",
		"Ctrl-S":                      "save and close",
		"ctrl+c":                      "Copy the title",
		"a":                           "archive",
		"A":                           "archive everything older",
		"how do i":                    "save all attachments to folder", // nothing to look for yet: all of it
		"remove attachment xylophone": "remove last attachment",
		"zzzz":                        "",
		"":                            "",
	} {
		found, _ := Find(topics, query)
		got := ""
		if len(found) > 0 {
			got = topics[found[0]].Text
		}
		if got != want {
			t.Errorf("%q found %q, want %q", query, got, want)
		}
	}
}

func TestFindHelpSaysWhenWordsAreMissing(t *testing.T) {
	if _, all := Find(topics, "attach file"); !all {
		t.Error("attach file is there in full")
	}
	if found, all := Find(topics, "attach xylophone"); all || len(found) == 0 {
		t.Errorf("want the closest topics, marked as such: %v %v", found, all)
	}
}

func TestStemsAgree(t *testing.T) {
	for _, group := range []string{"attach attached attaching attachment attachments", "reply replies replied replying", "delete deletes deleted deleting", "tag tags tagged tagging", "move moved moving"} {
		words := strings.Fields(group)
		for _, w := range words[1:] {
			if helpStem(w) != helpStem(words[0]) {
				t.Errorf("%s: %s, %s: %s", words[0], helpStem(words[0]), w, helpStem(w))
			}
		}
	}
}

// "trash message" may mean the Trash folder or deleting, so both come first.
func TestFindHelpKeepsSynonymsNearTheTop(t *testing.T) {
	found, _ := Find(topics, "trash message")
	if len(found) < 2 || !strings.HasPrefix(topics[found[0]].Text, "delete selected") && !strings.HasPrefix(topics[found[1]].Text, "delete selected") {
		t.Errorf("deleting a message is not among the first two of %v", found)
	}
}

func TestPagesPutTheAnswersFirst(t *testing.T) {
	help := []Topic{
		{Section: "Messages", Key: "d", Text: "delete message"},
		{Section: "Messages", Key: "r", Text: "reply"},
		{Section: "Folders", Key: "D", Text: "delete folder"},
	}
	names := func(query string) (out []string) {
		for _, p := range Pages(help, query) {
			out = append(out, p.Name)
		}
		return out
	}
	for query, want := range map[string]string{
		"":       "Messages,Folders",
		"delete": "Best matches,Messages,Folders",
		"reply":  "Best matches", // one heading says nothing more
		"zzzzzz": "",
	} {
		if got := strings.Join(names(query), ","); got != want {
			t.Errorf("%q shows %q, want %q", query, got, want)
		}
	}
	if best := Pages(help, "delete")[0].Topics; len(best) != 2 || !strings.HasSuffix(best[0].Text, "· Messages") {
		t.Errorf("the first page does not say where each line is from: %+v", best)
	}
}

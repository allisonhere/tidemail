package plugin

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// screenExample is the list screen documented in docs/plugins/ui.md.
const screenExample = `{"screen": {"title": "Theme files", "subtitle": "installed",
  "view": {"title": "Folder", "blocks": [{"type": "text", "text": "Your themes live in ~/.config/tidemail/themes."}]},
  "list": {"label": "Installed themes", "empty": "No theme files yet", "filterable": true,
    "page": {"number": 1, "total": 2},
    "items": [{"id": "ocean", "label": "Ocean", "detail": "bg #0b1d2a accent #4fb3d9", "tone": "neutral"}]},
  "actions": [
    {"id": "edit", "label": "Edit", "default": true},
    {"id": "new", "label": "New", "scope": "screen", "key": "n"},
    {"id": "delete", "label": "Delete", "key": "d", "confirmation": {"title": "Delete theme?", "text": "Remove the selected theme file.", "destructive": true}}
  ],
  "message": {"text": "Loaded 1 theme", "tone": "positive"}},
 "state": {"screen": "library"}}`

// screenFormExample is the form screen documented in docs/plugins/ui.md.
const screenFormExample = `{"screen": {"title": "Edit Ocean", "form": {"fields": [
   {"id": "label", "label": "Label", "type": "text", "value": "Ocean", "max": 40, "placeholder": "Ocean"},
   {"id": "accent", "label": "Accent", "type": "color", "value": "#4FB3D9"},
   {"id": "muted", "label": "Muted", "type": "color", "optional": true, "value": ""},
   {"id": "dark", "label": "Dark theme", "type": "bool", "value": true},
   {"id": "style", "label": "Style", "type": "select", "value": "bold", "options": [{"id": "soft", "label": "Soft"}, {"id": "bold", "label": "Bold"}]}]},
  "actions": [{"id": "save", "label": "Save", "default": true}, {"id": "preview", "label": "Preview", "preview": true}, {"id": "cancel", "label": "Cancel"}]},
 "preview": {"id": "user/ocean", "label": "Ocean", "palette": {"background": "#0b1d2a", "foreground": "#d7e3ee", "accent": "#4fb3d9"}},
 "state": {"screen": "edit", "item": "ocean"}}`

func TestParseScreenListExample(t *testing.T) {
	res, err := ParseScreenResponse(json.RawMessage(screenExample))
	if err != nil {
		t.Fatal(err)
	}
	s := res.Screen
	if s == nil || res.Close != nil || res.Preview != nil {
		t.Fatalf("result %+v", res)
	}
	if s.Title != "Theme files" || s.View == nil || s.List == nil || len(s.List.Items) != 1 || !s.List.Filterable || s.List.Page.Total != 2 {
		t.Fatalf("screen %+v list %+v", s, s.List)
	}
	if s.Message == nil || s.Message.Tone != TonePositive {
		t.Fatalf("message %+v", s.Message)
	}
	edit, add, del := s.Actions[0], s.Actions[1], s.Actions[2]
	if !edit.Default || !edit.Enabled || edit.Scope != ScopeItem {
		t.Fatalf("a list action defaults to item scope and enabled: %+v", edit)
	}
	if add.Scope != ScopeScreen || add.Key != "n" {
		t.Fatalf("explicit scope/key lost: %+v", add)
	}
	if del.Confirmation == nil || !del.Confirmation.Destructive || del.Confirmation.Title != "Delete theme?" {
		t.Fatalf("confirmation lost: %+v", del)
	}
	if string(res.State) != `{"screen": "library"}` {
		t.Fatalf("state %q must be kept verbatim", res.State)
	}
	if s.List.Items[0].Tone != ToneNeutral {
		t.Fatal("tone default")
	}
}

func TestParseScreenFormExample(t *testing.T) {
	res, err := ParseScreenResponse(json.RawMessage(screenFormExample))
	if err != nil {
		t.Fatal(err)
	}
	f := res.Screen.Form
	if len(f) != 5 {
		t.Fatalf("fields %+v", f)
	}
	if f[0].Text != "Ocean" || f[0].Max != 40 || f[0].Placeholder != "Ocean" {
		t.Fatalf("text field %+v", f[0])
	}
	if f[1].Text != "#4fb3d9" || f[1].Optional {
		t.Fatalf("a color is stored canonical lower-case: %+v", f[1])
	}
	if f[2].Text != "" || !f[2].Optional {
		t.Fatalf("optional color %+v", f[2])
	}
	if !f[3].Bool {
		t.Fatalf("bool %+v", f[3])
	}
	if f[4].Text != "bold" || len(f[4].Options) != 2 || f[4].Options[1].Label != "Bold" {
		t.Fatalf("select %+v", f[4])
	}
	for _, a := range res.Screen.Actions {
		if a.Scope != ScopeForm {
			t.Fatalf("a form action defaults to form scope: %+v", a)
		}
	}
	if !res.Screen.Actions[1].Preview {
		t.Fatal("preview flag lost")
	}
	p := res.Preview
	if p == nil || p.ID != "user/ocean" || p.Palette.Name != "ocean" || p.Palette.Accent != "#4fb3d9" {
		t.Fatalf("preview %+v", p)
	}
}

func TestParseScreenDefaults(t *testing.T) {
	res, err := ParseScreenResponse(json.RawMessage(`{"screen":{"title":"T","form":{"fields":[
		{"id":"a","label":"A","type":"text"},
		{"id":"s","label":"S","type":"select","options":[{"id":"x","label":"X"},{"id":"y","label":"Y"}]},
		{"id":"b","label":"B","type":"bool"}]},
		"actions":[{"id":"ok","label":"OK","default":true}]}}`))
	if err != nil {
		t.Fatal(err)
	}
	f := res.Screen.Form
	if f[0].Max != MaxScreenTextValueLen || f[0].Text != "" || f[1].Text != "x" || f[2].Bool {
		t.Fatalf("defaults %+v", f)
	}
	if res.State != nil {
		t.Fatalf("absent state must stay nil, got %q", res.State)
	}
	res, err = ParseScreenResponse(json.RawMessage(`{"screen":{"title":"T","view":{"title":"V","blocks":[{"type":"text","text":"x"}]},"actions":[{"id":"go","label":"Go"}]},"state":null}`))
	if err != nil || res.State != nil || res.Screen.Actions[0].Scope != ScopeScreen {
		t.Fatalf("view-only screen: %+v %v", res, err)
	}
}

func TestParseScreenClose(t *testing.T) {
	for raw, wantText := range map[string]string{
		`{"close":{}}`: "",
		`{"close":{"message":{"text":"Done","tone":"positive"}},"state":{"x":1}}`: "Done",
	} {
		res, err := ParseScreenResponse(json.RawMessage(raw))
		if err != nil || res.Screen != nil || res.Close == nil || res.Close.Text != wantText {
			t.Fatalf("%s: %+v %v", raw, res, err)
		}
	}
}

func repeatItems(n int) string {
	parts := make([]string, n)
	for i := range parts {
		parts[i] = fmt.Sprintf(`{"id":"i%d","label":"L"}`, i)
	}
	return strings.Join(parts, ",")
}

func TestParseScreenRejects(t *testing.T) {
	scr := func(body string) string { return `{"screen":{"title":"T",` + body + `}}` }
	form := `"form":{"fields":[{"id":"a","label":"A","type":"text"}]}`
	okAct := `{"id":"ok","label":"OK","default":true}`
	deep := strings.Repeat("[", MaxScreenDepth+1) + strings.Repeat("]", MaxScreenDepth+1)
	cases := []struct{ name, raw, want string }{
		{"neither screen nor close", `{}`, "exactly one of screen or close"},
		{"both", `{"screen":{"title":"T","list":{}},"close":{}}`, "exactly one of screen or close"},
		{"preview with close", `{"close":{},"preview":{"label":"x","palette":{}}}`, "only allowed with a screen"},
		{"unknown field", scr(`"list":{},"extra":1`), "unknown field"},
		{"unknown field in item", scr(`"list":{"items":[{"id":"a","label":"A","color":"red"}]}`), "unknown field"},
		{"missing title", `{"screen":{"list":{}}}`, "screen.title is required"},
		{"neither view list nor form", `{"screen":{"title":"T"}}`, "at least one of view, list or form"},
		{"list and form", scr(`"list":{},` + form + `,"actions":[` + okAct + `]`), "mutually exclusive"},
		{"201 items", scr(`"list":{"items":[` + repeatItems(MaxScreenItems+1) + `]}`), "set page"},
		{"page out of range", scr(`"list":{"page":{"number":3,"total":2}}`), "screen.list.page"},
		{"page zero", scr(`"list":{"page":{"number":0,"total":2}}`), "screen.list.page"},
		{"too many pages", scr(`"list":{"page":{"number":1,"total":1001}}`), "screen.list.page"},
		{"duplicate item id", scr(`"list":{"items":[{"id":"a","label":"A"},{"id":"a","label":"B"}]}`), "repeats an earlier item"},
		{"empty item id", scr(`"list":{"items":[{"id":"","label":"A"}]}`), "items[0].id"},
		{"long item id", scr(`"list":{"items":[{"id":"` + strings.Repeat("a", MaxScreenItemIDBytes+1) + `","label":"A"}]}`), "items[0].id"},
		{"escape in item id", scr(`"list":{"items":[{"id":"a\u001b","label":"A"}]}`), "items[0].id"},
		{"escape in label", scr(`"list":{"items":[{"id":"a","label":"a\u001b[31m"}]}`), "plain text"},
		{"bidi in detail", scr(`"list":{"items":[{"id":"a","label":"A","detail":"a\u202eb"}]}`), "plain text"},
		{"missing label", scr(`"list":{"items":[{"id":"a"}]}`), "label is required"},
		{"bad tone", scr(`"list":{"items":[{"id":"a","label":"A","tone":"red"}]}`), "tone is not one of"},
		{"form field id uppercase", scr(`"form":{"fields":[{"id":"A","label":"A","type":"text"}]},"actions":[` + okAct + `]`), "fields[0].id"},
		{"duplicate field id", scr(`"form":{"fields":[{"id":"a","label":"A","type":"text"},{"id":"a","label":"B","type":"text"}]},"actions":[` + okAct + `]`), "repeats an earlier field"},
		{"no fields", scr(`"form":{"fields":[]},"actions":[` + okAct + `]`), "1 to 12 fields"},
		{"13 fields", scr(`"form":{"fields":[` + strings.TrimSuffix(strings.Repeat(`{"id":"a","label":"A","type":"bool"},`, 13), ",") + `]},"actions":[` + okAct + `]`), "1 to 12 fields"},
		{"unknown field type", scr(`"form":{"fields":[{"id":"a","label":"A","type":"slider"}]},"actions":[` + okAct + `]`), "must be text, bool, select or color"},
		{"text with options", scr(`"form":{"fields":[{"id":"a","label":"A","type":"text","options":[]}]},"actions":[` + okAct + `]`), "options is not valid for a text field"},
		{"bool with max", scr(`"form":{"fields":[{"id":"a","label":"A","type":"bool","max":3}]},"actions":[` + okAct + `]`), "max is not valid for a bool field"},
		{"bool value string", scr(`"form":{"fields":[{"id":"a","label":"A","type":"bool","value":"yes"}]},"actions":[` + okAct + `]`), "true or false"},
		{"text value number", scr(`"form":{"fields":[{"id":"a","label":"A","type":"text","value":5}]},"actions":[` + okAct + `]`), "must be a string"},
		{"text value too long", scr(`"form":{"fields":[{"id":"a","label":"A","type":"text","max":3,"value":"abcd"}]},"actions":[` + okAct + `]`), "value longer than 3"},
		{"text max too big", scr(`"form":{"fields":[{"id":"a","label":"A","type":"text","max":201}]},"actions":[` + okAct + `]`), ".max must be"},
		{"text value escape", scr(`"form":{"fields":[{"id":"a","label":"A","type":"text","value":"a\u001bb"}]},"actions":[` + okAct + `]`), "plain text"},
		{"select one option", scr(`"form":{"fields":[{"id":"a","label":"A","type":"select","options":[{"id":"x","label":"X"}]}]},"actions":[` + okAct + `]`), "2 to 12 options"},
		{"select duplicate option", scr(`"form":{"fields":[{"id":"a","label":"A","type":"select","options":[{"id":"x","label":"X"},{"id":"x","label":"Y"}]}]},"actions":[` + okAct + `]`), "repeats an earlier option"},
		{"select value is a label", scr(`"form":{"fields":[{"id":"a","label":"A","type":"select","value":"Soft","options":[{"id":"soft","label":"Soft"},{"id":"bold","label":"Bold"}]}]},"actions":[` + okAct + `]`), "one of the option ids"},
		{"color name", scr(`"form":{"fields":[{"id":"a","label":"A","type":"color","value":"red"}]},"actions":[` + okAct + `]`), "must be #rrggbb"},
		{"color with escape", scr(`"form":{"fields":[{"id":"a","label":"A","type":"color","value":"#00000\u0007"}]},"actions":[` + okAct + `]`), "must be #rrggbb"},
		{"required color empty", scr(`"form":{"fields":[{"id":"a","label":"A","type":"color","value":""}]},"actions":[` + okAct + `]`), "must be #rrggbb"},
		{"required color absent", scr(`"form":{"fields":[{"id":"a","label":"A","type":"color"}]},"actions":[` + okAct + `]`), "must be #rrggbb"},
		{"form without default", scr(form + `,"actions":[{"id":"ok","label":"OK"}]`), "needs a default action"},
		{"form without actions", scr(form), "needs a default action"},
		{"7 actions", scr(`"list":{},"actions":[` + strings.TrimSuffix(strings.Repeat(`{"id":"a","label":"A"},`, 7), ",") + `]`), "more than 6 actions"},
		{"duplicate action id", scr(`"list":{},"actions":[{"id":"a","label":"A"},{"id":"a","label":"B"}]`), "repeats an earlier action"},
		{"dotted action id", scr(`"list":{},"actions":[{"id":"page.next","label":"A"}]`), "actions[0].id"},
		{"reserved key", scr(`"list":{},"actions":[{"id":"a","label":"A","key":"k"}]`), "reserved"},
		{"uppercase key", scr(`"list":{},"actions":[{"id":"a","label":"A","key":"N"}]`), "one lower-case letter"},
		{"key on form", scr(form + `,"actions":[{"id":"ok","label":"OK","default":true,"key":"n"}]`), "not allowed on a screen with a form"},
		{"duplicate key", scr(`"list":{},"actions":[{"id":"a","label":"A","key":"n"},{"id":"b","label":"B","key":"n"}]`), "key repeats"},
		{"two defaults", scr(`"list":{},"actions":[{"id":"a","label":"A","default":true},{"id":"b","label":"B","default":true}]`), "more than one default"},
		{"disabled default", scr(`"list":{},"actions":[{"id":"a","label":"A","default":true,"enabled":false,"disabled_reason":"no"}]`), "cannot be disabled"},
		{"disabled without reason", scr(`"list":{},"actions":[{"id":"a","label":"A","enabled":false}]`), "disabled_reason is required"},
		{"reason without disabled", scr(`"list":{},"actions":[{"id":"a","label":"A","disabled_reason":"no"}]`), "only for a disabled action"},
		{"item scope without list", scr(form + `,"actions":[{"id":"a","label":"A","scope":"item","default":true}]`), "needs a list"},
		{"form scope without form", scr(`"list":{},"actions":[{"id":"a","label":"A","scope":"form"}]`), "needs a form"},
		{"unknown scope", scr(`"list":{},"actions":[{"id":"a","label":"A","scope":"global"}]`), "scope must be"},
		{"confirmation without title", scr(`"list":{},"actions":[{"id":"a","label":"A","confirmation":{"text":"sure?"}}]`), "confirmation.title is required"},
		{"action label too long", scr(`"list":{},"actions":[{"id":"a","label":"` + strings.Repeat("x", 25) + `"}]`), "longer than 24"},
		{"message without text", scr(`"list":{},"message":{"tone":"positive"}`), "message.text is required"},
		{"state too large", scr(`"list":{}`)[:len(scr(`"list":{}`))-1] + `,"state":"` + strings.Repeat("x", MaxScreenStateBytes) + `"}`, "state exceeds"},
		{"state too deep", `{"screen":{"title":"T","list":{}},"state":` + deep + `}`, "nested deeper than 32"},
		{"repeated key", `{"screen":{"title":"A","title":"B","list":{}}}`, "repeats a JSON key"},
		{"repeated key other case", `{"screen":{"title":"A","Title":"B","list":{}}}`, "repeats a JSON key"},
		{"invalid UTF-8", "{\"screen\":{\"title\":\"a\xffb\",\"list\":{}}}", "not valid UTF-8"},
		{"trailing data", `{"close":{}} {"close":{}}`, "unexpected data"},
		{"not json", `nope`, "not valid JSON"},
		{"bad view", scr(`"view":{"title":"V","blocks":[{"type":"bars","color":"#fff","items":[]}]}`), "screen.view"},
		{"preview bad id", scr(`"list":{}`)[:len(scr(`"list":{}`))-1] + `,"preview":{"id":"user/Ocean","label":"x","palette":{"background":"#000000","foreground":"#ffffff","accent":"#112233"}}}`, "user/<name>"},
		{"preview bad color", scr(`"list":{}`)[:len(scr(`"list":{}`))-1] + `,"preview":{"label":"x","palette":{"background":"red","foreground":"#ffffff","accent":"#112233"}}}`, "preview.palette"},
		{"preview no palette", scr(`"list":{}`)[:len(scr(`"list":{}`))-1] + `,"preview":{"label":"x"}}`, "palette is required"},
		{"preview no label", scr(`"list":{}`)[:len(scr(`"list":{}`))-1] + `,"preview":{"palette":{"background":"#000000","foreground":"#ffffff","accent":"#112233"}}}`, "preview.label is required"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			_, err := ParseScreenResponse(json.RawMessage(c.raw))
			if err == nil {
				t.Fatalf("accepted %s", c.raw)
			}
			if !strings.Contains(err.Error(), c.want) {
				t.Fatalf("error %q does not contain %q", err, c.want)
			}
			for _, r := range err.Error() {
				if r < ' ' {
					t.Fatalf("error contains a control character: %q", err)
				}
			}
		})
	}
}

func TestParseScreenAcceptsLimits(t *testing.T) {
	raw := `{"screen":{"title":"T","list":{"items":[` + repeatItems(MaxScreenItems) + `],"page":{"number":1000,"total":1000}}}}`
	if res, err := ParseScreenResponse(json.RawMessage(raw)); err != nil || len(res.Screen.List.Items) != MaxScreenItems {
		t.Fatalf("200 items and page 1000/1000: %v", err)
	}
	state := strings.Repeat("x", MaxScreenStateBytes-2)
	if _, err := ParseScreenResponse(json.RawMessage(`{"close":{},"state":"` + state + `"}`)); err != nil {
		t.Fatalf("a state of exactly the limit must pass: %v", err)
	}
	nested := strings.Repeat("[", MaxScreenDepth-2) + strings.Repeat("]", MaxScreenDepth-2)
	if _, err := ParseScreenResponse(json.RawMessage(`{"close":{},"state":` + nested + `}`)); err != nil {
		t.Fatalf("nesting within the limit must pass: %v", err)
	}
}

func TestScreenErrorsDoNotEchoPluginKeys(t *testing.T) {
	key := strings.Repeat("A", 500) + "\x1b[31m"
	_, err := ParseScreenResponse(json.RawMessage(`{"screen":{"title":"T","list":{},"` + strings.ReplaceAll(key, "\x1b", `\u001b`) + `":1}}`))
	if err == nil {
		t.Fatal("unknown field accepted")
	}
	if len(err.Error()) > 400 || strings.ContainsRune(err.Error(), 0x1b) {
		t.Fatalf("a hostile field name reached the error text unbounded or unescaped: %d bytes %q", len(err.Error()), err)
	}
}

func FuzzParseScreenResponse(f *testing.F) {
	for _, s := range []string{screenExample, screenFormExample, `{"close":{}}`, `{}`, `{"screen":{"title":"T","list":{"items":[{"id":"a","label":"A"}]}}}`} {
		f.Add([]byte(s))
	}
	f.Fuzz(func(t *testing.T, data []byte) {
		res, err := ParseScreenResponse(json.RawMessage(data))
		if err != nil {
			for _, r := range err.Error() {
				if r < ' ' || r == 0x7f {
					t.Fatalf("error has a control character: %q", err)
				}
			}
			return
		}
		if (res.Screen == nil) == (res.Close == nil) {
			t.Fatal("exactly one of screen/close must be set")
		}
		if res.Screen != nil {
			for _, a := range res.Screen.Actions {
				if a.Default && !a.Enabled {
					t.Fatal("accepted a disabled default action")
				}
			}
			if res.Screen.List != nil && len(res.Screen.List.Items) > MaxScreenItems {
				t.Fatal("accepted an oversized list")
			}
			for _, f := range res.Screen.Form {
				if f.Type == FieldColor && f.Text != "" && !swatchColor.MatchString(f.Text) {
					t.Fatalf("accepted color %q", f.Text)
				}
			}
		}
		if res.Preview != nil && res.Screen == nil {
			t.Fatal("preview without a screen")
		}
	})
}

// ── Events and Manager.Screen ───────────────────────────────────────────────

func TestScreenEventValidation(t *testing.T) {
	good := []ScreenEvent{
		{Type: EventOpen},
		{Type: EventAction, Action: "go"},
		{Type: EventAction, Action: ActionPageNext, Item: "a"},
		{Type: EventAction, Action: "save", Values: map[string]any{"label": "Ocean", "dark": true}},
	}
	for _, e := range good {
		if err := e.Validate(); err != nil {
			t.Errorf("%+v: %v", e, err)
		}
	}
	bad := []ScreenEvent{
		{},
		{Type: "close"},
		{Type: EventOpen, Action: "go"},
		{Type: EventOpen, Values: map[string]any{"a": "b"}},
		{Type: EventAction},
		{Type: EventAction, Action: "Go"},
		{Type: EventAction, Action: "page.sideways"},
		{Type: EventAction, Action: "go", Item: "a\x1b"},
		{Type: EventAction, Action: "go", Values: map[string]any{"A": "x"}},
		{Type: EventAction, Action: "go", Values: map[string]any{"a": 5}},
		{Type: EventAction, Action: "go", Values: map[string]any{"a": strings.Repeat("x", MaxScreenTextValueLen+1)}},
		{Type: EventAction, Action: "go", Values: map[string]any{"a": "x\x07"}},
	}
	for _, e := range bad {
		if err := e.Validate(); err == nil {
			t.Errorf("accepted %+v", e)
		}
	}
}

func init() {
	helpers["tidemail-plugin-screen"] = helperScreenEcho(nil)
	helpers["tidemail-plugin-screen-preview"] = helperScreenEcho(map[string]any{
		"label": "Ocean", "palette": map[string]any{"background": "#0b1d2a", "foreground": "#d7e3ee", "accent": "#4fb3d9"},
	})
	helpers["tidemail-plugin-screen-bad"] = func() {
		req := readRequest()
		respond(req, map[string]any{"screen": map[string]any{"title": "T"}})
	}
}

// helperScreenEcho answers ui.screen with a list screen whose state echoes the
// request it received, so tests can see exactly what a plugin is sent. With a
// preview it also returns that preview and a preview action.
func helperScreenEcho(preview map[string]any) func() {
	return func() {
		req := readRequest()
		var sr struct {
			State json.RawMessage `json:"state"`
		}
		_ = json.Unmarshal(req.Data, &sr)
		actions := []map[string]any{{"id": "go", "label": "Go", "default": true}}
		if preview != nil {
			actions = append(actions, map[string]any{"id": "look", "label": "Look", "preview": true})
		}
		out := map[string]any{
			"screen": map[string]any{
				"title":   "S",
				"list":    map[string]any{"items": []map[string]any{{"id": "a", "label": "A"}}},
				"actions": actions,
			},
			"state": map[string]any{"request": json.RawMessage(req.Data), "prev": sr.State},
		}
		if preview != nil {
			out["preview"] = preview
		}
		respond(req, out)
	}
}

func screenManager(t *testing.T, command string, extra ...string) *Manager {
	t.Helper()
	root := t.TempDir()
	installPlugin(t, root, "p", "p", command, append([]string{`capabilities = ["ui.screen"]`}, extra...)...)
	m, err := Discover(root)
	if err != nil {
		t.Fatal(err)
	}
	if _, ok := m.Plugin("p"); !ok {
		t.Fatalf("plugin not discovered: %v", m.Errors())
	}
	return m
}

type echoedState struct {
	Request struct {
		Event   ScreenEvent     `json:"event"`
		State   json.RawMessage `json:"state"`
		Context map[string]any  `json:"context"`
		Allow   *bool           `json:"AllowPreview"`
	} `json:"request"`
	Prev json.RawMessage `json:"prev"`
}

func decodeEcho(t *testing.T, state json.RawMessage) echoedState {
	t.Helper()
	var e echoedState
	if err := json.Unmarshal(state, &e); err != nil {
		t.Fatalf("state %s: %v", state, err)
	}
	return e
}

func TestScreenRoundTripsStateVerbatim(t *testing.T) {
	m := screenManager(t, "tidemail-plugin-screen")
	first, err := m.Screen(context.Background(), "p", ScreenRequest{Event: ScreenEvent{Type: EventOpen}})
	if err != nil {
		t.Fatal(err)
	}
	if first.Screen == nil || first.Screen.Title != "S" {
		t.Fatalf("first %+v", first)
	}
	e1 := decodeEcho(t, first.State)
	if e1.Request.Event.Type != EventOpen || len(e1.Request.State) != 0 {
		t.Fatalf("an open event must carry no state: %+v", e1.Request)
	}

	second, err := m.Screen(context.Background(), "p", ScreenRequest{
		Event: ScreenEvent{Type: EventAction, Action: "go", Item: "a", Values: map[string]any{"x": "y"}},
		State: first.State,
	})
	if err != nil {
		t.Fatal(err)
	}
	e2 := decodeEcho(t, second.State)
	if e2.Request.Event.Action != "go" || e2.Request.Event.Item != "a" || e2.Request.Event.Values["x"] != "y" {
		t.Fatalf("event not delivered: %+v", e2.Request.Event)
	}
	if string(e2.Request.State) != string(first.State) {
		t.Fatalf("state changed in transit:\n sent %s\n got  %s", first.State, e2.Request.State)
	}
}

func TestScreenWithholdsContextAndAllowPreviewFromPlugin(t *testing.T) {
	ctxReq := ScreenRequest{Event: ScreenEvent{Type: EventOpen}, Context: &ScreenContext{ActiveTheme: "user/ocean"}, AllowPreview: true}

	plain := screenManager(t, "tidemail-plugin-screen")
	res, err := plain.Screen(context.Background(), "p", ctxReq)
	if err != nil {
		t.Fatal(err)
	}
	if e := decodeEcho(t, res.State); e.Request.Context != nil || e.Request.Allow != nil {
		t.Fatalf("a plugin without theme_preview was sent host context: %+v", e.Request)
	}

	themed := screenManager(t, "tidemail-plugin-screen", "[permissions]\ntheme_preview = true")
	res, err = themed.Screen(context.Background(), "p", ctxReq)
	if err != nil {
		t.Fatal(err)
	}
	e := decodeEcho(t, res.State)
	if e.Request.Context["active_theme"] != "user/ocean" {
		t.Fatalf("a theme_preview plugin must receive the active theme: %+v", e.Request.Context)
	}
	if e.Request.Allow != nil {
		t.Fatal("AllowPreview is host-only and must never be sent")
	}
}

func TestScreenRequiresCapabilityBeforeStarting(t *testing.T) {
	root := t.TempDir()
	dir := installPlugin(t, root, "p", "p", "tidemail-plugin-marker")
	m, err := Discover(root)
	if err != nil {
		t.Fatal(err)
	}
	_, err = m.Screen(context.Background(), "p", ScreenRequest{Event: ScreenEvent{Type: EventOpen}})
	if !errors.Is(err, ErrPermissionDenied) {
		t.Fatalf("got %v", err)
	}
	if _, statErr := os.Stat(filepath.Join(dir, markerFile)); statErr == nil {
		t.Fatal("the plugin was started without declaring ui.screen")
	}
	if _, err := m.Call(context.Background(), "p", MethodScreen, nil); err == nil || !strings.Contains(err.Error(), "permission-checked entry point") {
		t.Fatalf("Call must refuse ui.screen: %v", err)
	}
	if _, statErr := os.Stat(filepath.Join(dir, markerFile)); statErr == nil {
		t.Fatal("Call started the plugin")
	}
	if _, err := m.Screen(context.Background(), "nope", ScreenRequest{Event: ScreenEvent{Type: EventOpen}}); !errors.Is(err, ErrUnknownPlugin) {
		t.Fatalf("unknown plugin: %v", err)
	}
}

func TestScreenRejectsBadEventsBeforeStarting(t *testing.T) {
	root := t.TempDir()
	dir := installPlugin(t, root, "p", "p", "tidemail-plugin-marker", `capabilities = ["ui.screen"]`)
	m, _ := Discover(root)
	for _, req := range []ScreenRequest{
		{Event: ScreenEvent{Type: "bogus"}},
		{Event: ScreenEvent{Type: EventAction}},
		{Event: ScreenEvent{Type: EventOpen}, State: json.RawMessage(strings.Repeat("1", MaxScreenStateBytes+1))},
	} {
		if _, err := m.Screen(context.Background(), "p", req); err == nil {
			t.Fatalf("accepted %+v", req.Event)
		}
	}
	if _, statErr := os.Stat(filepath.Join(dir, markerFile)); statErr == nil {
		t.Fatal("the plugin was started for an invalid request")
	}
}

func TestScreenPreviewNeedsPermissionAndUserAction(t *testing.T) {
	open := ScreenRequest{Event: ScreenEvent{Type: EventOpen}}
	fire := ScreenRequest{Event: ScreenEvent{Type: EventAction, Action: "look"}, AllowPreview: true}

	// Without theme_preview a preview action is refused outright.
	noPerm := screenManager(t, "tidemail-plugin-screen-preview")
	if _, err := noPerm.Screen(context.Background(), "p", open); !errors.Is(err, ErrPermissionDenied) {
		t.Fatalf("a preview action without theme_preview: %v", err)
	}

	m := screenManager(t, "tidemail-plugin-screen-preview", "[permissions]\ntheme_preview = true")
	// Opening the screen with a preview in the response, with no user action.
	if _, err := m.Screen(context.Background(), "p", open); !errors.Is(err, ErrPermissionDenied) {
		t.Fatalf("a preview nobody asked for: %v", err)
	}
	// The same response is fine when the user fired the preview action.
	res, err := m.Screen(context.Background(), "p", fire)
	if err != nil {
		t.Fatal(err)
	}
	if res.Preview == nil || res.Preview.Palette.Accent != "#4fb3d9" || res.Preview.Label != "Ocean" {
		t.Fatalf("preview %+v", res.Preview)
	}
}

func TestScreenInvalidResponseIsAnError(t *testing.T) {
	m := screenManager(t, "tidemail-plugin-screen-bad")
	if _, err := m.Screen(context.Background(), "p", ScreenRequest{Event: ScreenEvent{Type: EventOpen}}); err == nil || !strings.Contains(err.Error(), "at least one of view, list or form") {
		t.Fatalf("got %v", err)
	}
}

func TestScreenCancelledContextStopsThePlugin(t *testing.T) {
	m := screenManager(t, "tidemail-plugin-hang")
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan error, 1)
	go func() {
		_, err := m.Screen(ctx, "p", ScreenRequest{Event: ScreenEvent{Type: EventOpen}})
		done <- err
	}()
	time.Sleep(200 * time.Millisecond)
	cancel()
	select {
	case err := <-done:
		if err == nil || !errors.Is(err, context.Canceled) {
			t.Fatalf("got %v", err)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("cancelling did not stop the plugin call")
	}
	// The per-plugin slot must be free again.
	m2 := screenManager(t, "tidemail-plugin-screen")
	if _, err := m2.Screen(context.Background(), "p", ScreenRequest{Event: ScreenEvent{Type: EventOpen}}); err != nil {
		t.Fatal(err)
	}
}

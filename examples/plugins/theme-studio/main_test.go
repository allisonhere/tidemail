package main

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/allisonhere/tideui"

	"github.com/allisonhere/tidemail/internal/config"
	"github.com/allisonhere/tidemail/internal/monotheme"
	"github.com/allisonhere/tidemail/internal/plugin"
	"github.com/allisonhere/tidemail/internal/themefile"
)

// harness plays TideMail: it sends events, validates every response with the
// real screen parser, and threads the opaque state through.
type harness struct {
	t      *testing.T
	state  json.RawMessage
	active string
	res    plugin.ScreenResult
}

func newHarness(t *testing.T) (*harness, string, string) {
	t.Helper()
	cfg, home := t.TempDir(), t.TempDir()
	t.Setenv("XDG_CONFIG_HOME", cfg)
	t.Setenv("HOME", home)
	dir, err := config.ThemesDir()
	if err != nil {
		t.Fatal(err)
	}
	h := &harness{t: t}
	h.send(event{Type: "open"})
	return h, dir, home
}

func (h *harness) send(ev event) plugin.ScreenResult {
	h.t.Helper()
	var sr screenRequest
	sr.Event, sr.State = ev, h.state
	sr.Context.ActiveTheme = h.active
	r, err := handle(sr)
	if err != nil {
		h.t.Fatalf("%s %s: %v", ev.Type, ev.Action, err)
	}
	raw, err := json.Marshal(r)
	if err != nil {
		h.t.Fatal(err)
	}
	res, err := plugin.ParseScreenResponse(raw)
	if err != nil {
		h.t.Fatalf("response does not parse (%s %s): %v\n%s", ev.Type, ev.Action, err, raw)
	}
	h.state, h.res = res.State, res
	return res
}

func (h *harness) act(action, item string, values map[string]any) plugin.ScreenResult {
	h.t.Helper()
	return h.send(event{Type: "action", Action: action, Item: item, Values: values})
}

func (h *harness) message() string {
	if h.res.Screen == nil || h.res.Screen.Message == nil {
		return ""
	}
	return h.res.Screen.Message.Text
}

func (h *harness) itemIDs() []string {
	var ids []string
	if h.res.Screen != nil && h.res.Screen.List != nil {
		for _, it := range h.res.Screen.List.Items {
			ids = append(ids, it.ID)
		}
	}
	return ids
}

func (h *harness) itemLabels() []string {
	var labels []string
	if h.res.Screen != nil && h.res.Screen.List != nil {
		for _, it := range h.res.Screen.List.Items {
			labels = append(labels, it.Label)
		}
	}
	return labels
}

func oceanValues(name string) map[string]any {
	return map[string]any{
		"name": name, "label": "Ocean", "background": "#102030", "foreground": "#e0e8f0",
		"accent": "#40a0d0", "muted": "#708090", "selection": "", "surface": "", "unread": "#f0c040",
	}
}

// saveOcean creates ocean.toml through the blank-theme flow and returns to the
// library.
func saveOcean(h *harness) {
	h.t.Helper()
	h.act("new", "", nil)
	h.act("choose", "blank", nil)
	if h.res.Screen.Form == nil {
		h.t.Fatalf("blank did not open the editor: %+v", h.res.Screen)
	}
	h.act("save", "", oceanValues("ocean"))
	if h.message() != "Saved Ocean" {
		h.t.Fatalf("save message = %q", h.message())
	}
}

func contains(ids []string, id string) bool {
	for _, x := range ids {
		if x == id {
			return true
		}
	}
	return false
}

func TestManifestIsAValidScreenPlugin(t *testing.T) {
	m, err := plugin.LoadManifest("plugin.toml")
	if err != nil {
		t.Fatal(err)
	}
	if l := m.DefaultLaunch(); l != plugin.CapabilityScreen {
		t.Fatalf("default launch = %q", l)
	}
	if !m.Permissions.ThemePreview {
		t.Fatal("Theme Studio must declare theme_preview")
	}
}

func TestEmptyLibraryOffersNewAndImport(t *testing.T) {
	h, _, _ := newHarness(t)
	if len(h.itemIDs()) != 0 {
		t.Fatalf("items = %v", h.itemIDs())
	}
	ids := map[string]bool{}
	for _, a := range h.res.Screen.Actions {
		ids[a.ID] = true
	}
	for _, want := range []string{"preview", "edit", "delete", "new", "import", "more"} {
		if !ids[want] {
			t.Errorf("missing action %s", want)
		}
	}
}

func TestCreateListPreviewAndActiveMarker(t *testing.T) {
	h, dir, _ := newHarness(t)
	saveOcean(h)
	if !contains(h.itemIDs(), "ocean") {
		t.Fatalf("items = %v", h.itemIDs())
	}
	data, err := os.ReadFile(filepath.Join(dir, "ocean.toml"))
	if err != nil || !bytes.Contains(data, []byte("#102030")) {
		t.Fatalf("file = %q, %v", data, err)
	}
	h.active = "user/ocean"
	h.send(event{Type: "open"})
	if d := h.res.Screen.List.Items[0].Detail; !strings.HasPrefix(d, "● active") {
		t.Fatalf("detail = %q", d)
	}
	res := h.act("preview", "ocean", nil)
	if res.Preview == nil || res.Preview.ID != "user/ocean" || res.Preview.Palette.Background != "#102030" {
		t.Fatalf("preview = %+v", res.Preview)
	}
	if res.Screen == nil || res.Screen.List == nil {
		t.Fatal("a preview keeps the screen")
	}
}

func TestSaveRefusesToOverwriteAndKeepsTheForm(t *testing.T) {
	h, dir, _ := newHarness(t)
	saveOcean(h)
	h.act("new", "", nil)
	h.act("choose", "blank", nil)
	h.act("save", "", oceanValues("ocean"))
	if h.res.Screen.Form == nil || !strings.Contains(h.message(), "already exists") {
		t.Fatalf("want the form with an error, got %q", h.message())
	}
	for _, f := range h.res.Screen.Form {
		if f.ID == "label" && f.Text != "Ocean" {
			t.Fatalf("form values lost: %+v", f)
		}
	}
	before, _ := os.ReadFile(filepath.Join(dir, "ocean.toml"))
	if !bytes.Contains(before, []byte("Ocean")) {
		t.Fatal("original changed")
	}
}

func TestInvalidNameIsReportedWithoutWriting(t *testing.T) {
	h, dir, _ := newHarness(t)
	h.act("new", "", nil)
	h.act("choose", "blank", nil)
	h.act("save", "", oceanValues("Bad Name!"))
	if h.res.Screen.Form == nil || h.message() == "" {
		t.Fatal("expected the form with an error")
	}
	if ents, _ := os.ReadDir(dir); len(ents) != 0 {
		t.Fatalf("wrote %v", ents)
	}
}

func TestEditReplacesAndNoticesConcurrentChange(t *testing.T) {
	h, dir, _ := newHarness(t)
	saveOcean(h)
	h.act("edit", "ocean", nil)
	if h.res.Screen.Form == nil {
		t.Fatal("edit must open the form")
	}
	vals := oceanValues("")
	vals["accent"] = "#50b0e0"
	h.act("save", "", vals)
	if h.message() != "Saved Ocean" {
		t.Fatalf("message = %q", h.message())
	}
	data, _ := os.ReadFile(filepath.Join(dir, "ocean.toml"))
	if !bytes.Contains(data, []byte("#50b0e0")) {
		t.Fatalf("not replaced: %s", data)
	}

	// Open, change the file behind the studio's back, then save.
	h.act("edit", "ocean", nil)
	os.WriteFile(filepath.Join(dir, "ocean.toml"), append(data, []byte("\n# touched\n")...), 0o600)
	h.act("save", "", vals)
	if !strings.Contains(h.message(), "changed since you opened it") {
		t.Fatalf("message = %q", h.message())
	}
	after, _ := os.ReadFile(filepath.Join(dir, "ocean.toml"))
	if !bytes.Contains(after, []byte("# touched")) {
		t.Fatal("the conflicting save overwrote the file")
	}
}

func TestEditNoticesChangeSinceListed(t *testing.T) {
	h, dir, _ := newHarness(t)
	saveOcean(h)
	data, _ := os.ReadFile(filepath.Join(dir, "ocean.toml"))
	os.WriteFile(filepath.Join(dir, "ocean.toml"), append(data, '\n', '#', '\n'), 0o600)
	h.act("edit", "ocean", nil)
	if h.res.Screen.Form != nil || !strings.Contains(h.message(), "changed since it was listed") {
		t.Fatalf("got %q", h.message())
	}
}

func TestEditorPreviewIDOnlyWhenSaved(t *testing.T) {
	h, _, _ := newHarness(t)
	saveOcean(h)
	h.act("edit", "ocean", nil)
	same := oceanValues("")
	if res := h.act("preview", "", same); res.Preview == nil || res.Preview.ID != "user/ocean" {
		t.Fatalf("unchanged preview = %+v", res.Preview)
	}
	changed := oceanValues("")
	changed["background"] = "#000010"
	res := h.act("preview", "", changed)
	if res.Preview == nil || res.Preview.ID != "" || res.Preview.Palette.Background != "#000010" {
		t.Fatalf("draft preview = %+v", res.Preview)
	}
	if res.Screen.Form == nil {
		t.Fatal("a preview keeps the editor")
	}
}

func TestDeleteChecksIdentity(t *testing.T) {
	h, dir, _ := newHarness(t)
	saveOcean(h)
	path := filepath.Join(dir, "ocean.toml")
	data, _ := os.ReadFile(path)
	os.WriteFile(path, append(data, '\n', '#', '\n'), 0o600)
	h.act("delete", "ocean", nil)
	if !strings.Contains(h.message(), "nothing was deleted") {
		t.Fatalf("message = %q", h.message())
	}
	if _, err := os.Stat(path); err != nil {
		t.Fatal("a stale delete removed the file")
	}
	h.act("delete", "ocean", nil)
	if h.message() != "Deleted ocean" || contains(h.itemIDs(), "ocean") {
		t.Fatalf("message = %q items %v", h.message(), h.itemIDs())
	}
}

func TestInvalidFilesAreListedAndDeletable(t *testing.T) {
	h, dir, _ := newHarness(t)
	os.MkdirAll(dir, 0o700)
	os.WriteFile(filepath.Join(dir, "bad.toml"), []byte("background = \"red\"\n"), 0o600)
	os.WriteFile(filepath.Join(dir, "we\nird.toml"), []byte("x"), 0o600)
	h.send(event{Type: "open"})
	ids := h.itemIDs()
	if !contains(ids, "x:bad") || len(ids) != 2 {
		t.Fatalf("items = %v", ids)
	}
	h.act("preview", "x:bad", nil)
	if h.res.Preview != nil || !strings.Contains(h.message(), "not a valid theme") {
		t.Fatalf("message = %q", h.message())
	}
	h.act("delete", "x:bad", nil)
	if h.message() != "Deleted bad" {
		t.Fatalf("message = %q", h.message())
	}
}

func TestDuplicateSuggestsACopy(t *testing.T) {
	h, dir, _ := newHarness(t)
	saveOcean(h)
	h.act("more", "ocean", nil)
	h.act("choose", "duplicate", nil)
	var name string
	for _, f := range h.res.Screen.Form {
		if f.ID == "name" {
			name = f.Text
		}
	}
	if name != "ocean-copy" {
		t.Fatalf("name = %q", name)
	}
	h.act("save", "", oceanValues("ocean-copy"))
	if _, err := os.Stat(filepath.Join(dir, "ocean-copy.toml")); err != nil {
		t.Fatal(err)
	}
}

func TestEveryBuiltinCanBeCopiedAndSaved(t *testing.T) {
	h, dir, _ := newHarness(t)
	for i, bt := range tideui.BuiltinThemes {
		h.send(event{Type: "open"})
		h.act("new", "", nil)
		h.act("choose", "builtin", nil)
		h.act("choose", "b"+itoa(i), nil)
		if h.res.Screen.Form == nil {
			t.Fatalf("%s: no editor: %q", bt.Name, h.message())
		}
		vals := map[string]any{}
		for _, f := range h.res.Screen.Form {
			vals[f.ID] = f.Text
		}
		h.act("save", "", vals)
		if !strings.HasPrefix(h.message(), "Saved") {
			t.Fatalf("%s: %q", bt.Name, h.message())
		}
	}
	if ents, _ := os.ReadDir(dir); len(ents) < len(tideui.BuiltinThemes)/2 {
		t.Fatalf("only %d files for %d built-ins", len(ents), len(tideui.BuiltinThemes))
	}
}

// The Omarchy Mono variants are offered after tideui's themes, and a copy saves
// the exact palette: the same neutral colors the built-in uses, as a valid file.
func TestOmarchyMonoVariantsCanBeCopiedAndSaved(t *testing.T) {
	h, dir, _ := newHarness(t)
	choices := builtinChoices()
	if want := len(tideui.BuiltinThemes) + len(monotheme.Variants); len(choices) != want {
		t.Fatalf("%d choices, want %d", len(choices), want)
	}
	for i, p := range monotheme.Variants {
		n := len(tideui.BuiltinThemes) + i
		h.send(event{Type: "open"})
		h.act("new", "", nil)
		h.act("choose", "builtin", nil)
		if !strings.Contains(strings.Join(h.itemLabels(), "|"), p.Label()) {
			t.Fatalf("%s is not listed in the built-in chooser", p.Label())
		}
		h.act("choose", "b"+itoa(n), nil)
		if h.res.Screen.Form == nil {
			t.Fatalf("%s: no editor: %q", p.Name, h.message())
		}
		vals := map[string]any{}
		for _, f := range h.res.Screen.Form {
			vals[f.ID] = f.Text
		}
		h.act("save", "", vals)
		if !strings.HasPrefix(h.message(), "Saved") {
			t.Fatalf("%s: %q", p.Name, h.message())
		}
		data, err := os.ReadFile(filepath.Join(dir, p.Name+".toml"))
		if err != nil {
			t.Fatal(err)
		}
		spec, err := themefile.Parse(p.Name, data)
		if err != nil {
			t.Fatalf("%s: saved file is invalid: %v", p.Name, err)
		}
		if spec.Background != p.Background || spec.Foreground != p.Foreground || spec.Selection != p.Selected ||
			spec.Surface != p.Surface || spec.Unread != p.Unread || spec.Muted != p.Muted || spec.Accent != p.BorderFocus {
			t.Errorf("%s: saved palette %+v differs from the built-in %+v", p.Name, spec, p)
		}
	}
}

func itoa(i int) string {
	b, _ := json.Marshal(i)
	return string(b)
}

func TestImportFlow(t *testing.T) {
	h, dir, home := newHarness(t)
	good := "label = \"Dusk\"\nbackground = \"#101018\"\nforeground = \"#dddddd\"\naccent = \"#aa66cc\"\n"
	os.WriteFile(filepath.Join(home, "My Dusk.toml"), []byte(good), 0o600)
	os.WriteFile(filepath.Join(home, "broken.toml"), []byte("background = \"nope\"\n"), 0o600)
	os.WriteFile(filepath.Join(home, "notes.txt"), []byte("x"), 0o600)
	os.Symlink(filepath.Join(home, "My Dusk.toml"), filepath.Join(home, "link.toml"))
	os.Mkdir(filepath.Join(home, "sub"), 0o700)

	h.act("import", "", nil)
	ids := h.itemIDs()
	for _, want := range []string{"..", "d:sub", "f:My Dusk.toml", "f:broken.toml"} {
		if !contains(ids, want) {
			t.Errorf("browse missing %q in %v", want, ids)
		}
	}
	if contains(ids, "f:link.toml") || contains(ids, "f:notes.txt") {
		t.Fatalf("symlinks and non-theme files must not be offered: %v", ids)
	}

	h.act("open", "f:broken.toml", nil)
	if h.res.Screen.Form != nil || !strings.Contains(h.message(), "broken.toml") {
		t.Fatalf("a broken file must stay in the browser with the reason, got %q", h.message())
	}

	h.act("open", "f:My Dusk.toml", nil)
	var name string
	for _, f := range h.res.Screen.Form {
		if f.ID == "name" {
			name = f.Text
		}
	}
	if name != "my-dusk" {
		t.Fatalf("suggested name %q", name)
	}
	if _, err := os.Stat(filepath.Join(dir, "my-dusk.toml")); err == nil {
		t.Fatal("import wrote before the user saved")
	}
	vals := map[string]any{}
	for _, f := range h.res.Screen.Form {
		vals[f.ID] = f.Text
	}
	h.act("save", "", vals)
	if !strings.HasPrefix(h.message(), "Saved Dusk") {
		t.Fatalf("message = %q", h.message())
	}
}

func TestBrowserRefusesEscapesAndStaleEntries(t *testing.T) {
	h, _, home := newHarness(t)
	h.act("import", "", nil)
	h.act("open", "d:../../etc", nil)
	if !strings.Contains(h.message(), "no longer there") {
		t.Fatalf("message = %q", h.message())
	}
	h.act("open", "f:../x.toml", nil)
	if !strings.Contains(h.message(), "no longer there") {
		t.Fatalf("message = %q", h.message())
	}
	os.Mkdir(filepath.Join(home, "a"), 0o700)
	h.act("import", "", nil)
	os.Remove(filepath.Join(home, "a"))
	h.act("open", "d:a", nil)
	if !strings.Contains(h.message(), "no longer there") {
		t.Fatalf("message = %q", h.message())
	}
}

func TestBrowserPagesLongFolders(t *testing.T) {
	h, _, home := newHarness(t)
	for i := range 230 {
		os.WriteFile(filepath.Join(home, "t"+itoa(i)+".toml"), []byte("x"), 0o600)
	}
	h.act("import", "", nil)
	if p := h.res.Screen.List.Page; p == nil || p.Total != 3 || len(h.res.Screen.List.Items) != 100 {
		t.Fatalf("page = %+v, items %d", p, len(h.res.Screen.List.Items))
	}
	h.act("page.next", "", nil)
	h.act("page.next", "", nil)
	if p := h.res.Screen.List.Page; p.Number != 3 || len(h.res.Screen.List.Items) != 231-200 {
		t.Fatalf("page = %+v, items %d", p, len(h.res.Screen.List.Items))
	}
}

func TestExportDoesNotClobber(t *testing.T) {
	h, _, home := newHarness(t)
	saveOcean(h)
	out := filepath.Join(home, "out")
	os.Mkdir(out, 0o700)
	h.act("more", "ocean", nil)
	h.act("choose", "export", nil)
	h.act("open", "d:out", nil)
	h.act("here", "", nil)
	if h.res.Screen.Form == nil {
		t.Fatalf("want the name form, got %q", h.message())
	}
	h.act("export", "", map[string]any{"name": "ocean-export"})
	if !strings.HasPrefix(h.message(), "Exported ocean-export.toml") {
		t.Fatalf("message = %q", h.message())
	}
	got, err := os.ReadFile(filepath.Join(out, "ocean-export.toml"))
	if err != nil || !bytes.Contains(got, []byte("#102030")) {
		t.Fatalf("export = %q, %v", got, err)
	}

	os.WriteFile(filepath.Join(out, "taken.toml"), []byte("keep"), 0o600)
	h.act("more", "ocean", nil)
	h.act("choose", "export", nil)
	h.act("open", "d:out", nil)
	h.act("here", "", nil)
	h.act("export", "", map[string]any{"name": "taken"})
	if !strings.Contains(h.message(), "already exists") {
		t.Fatalf("message = %q", h.message())
	}
	if b, _ := os.ReadFile(filepath.Join(out, "taken.toml")); string(b) != "keep" {
		t.Fatal("export clobbered an existing file")
	}
}

func TestLibraryPagesAtOneHundred(t *testing.T) {
	h, dir, _ := newHarness(t)
	os.MkdirAll(dir, 0o700)
	for i := range 130 {
		name := "t" + itoa(1000+i)
		os.WriteFile(filepath.Join(dir, name+".toml"), []byte("label = \"T\"\nbackground = \"#101010\"\nforeground = \"#eeeeee\"\naccent = \"#3366cc\"\n"), 0o600)
	}
	h.send(event{Type: "open"})
	if p := h.res.Screen.List.Page; p == nil || p.Total != 2 || len(h.res.Screen.List.Items) != 100 {
		t.Fatalf("page = %+v", p)
	}
	h.act("page.next", "", nil)
	if len(h.res.Screen.List.Items) != 30 {
		t.Fatalf("second page has %d", len(h.res.Screen.List.Items))
	}
}

func TestBadStateFallsBackToTheLibrary(t *testing.T) {
	h, _, _ := newHarness(t)
	h.state = json.RawMessage(`{"screen":"nope"}`)
	h.act("whatever", "", nil)
	if h.res.Screen.List == nil || !strings.Contains(h.message(), "Unknown screen") {
		t.Fatalf("message = %q", h.message())
	}
	h.state = json.RawMessage(`not json`)
	h.act("whatever", "", nil)
	if h.res.Screen.List == nil {
		t.Fatal("garbage state must reopen the library")
	}
}

func TestRunAnswersOneRequest(t *testing.T) {
	newHarness(t)
	var out, errOut bytes.Buffer
	in := `{"api":1,"type":"request","request_id":"r1","method":"ui.screen","data":{"event":{"type":"open"}}}`
	if code := run(strings.NewReader(in), &out, &errOut); code != 0 {
		t.Fatalf("exit %d: %s", code, errOut.String())
	}
	var resp struct {
		OK   bool            `json:"ok"`
		Data json.RawMessage `json:"data"`
		ID   string          `json:"request_id"`
	}
	if err := json.Unmarshal(out.Bytes(), &resp); err != nil || !resp.OK || resp.ID != "r1" {
		t.Fatalf("response = %s, %v", out.Bytes(), err)
	}
	if _, err := plugin.ParseScreenResponse(resp.Data); err != nil {
		t.Fatal(err)
	}
	out.Reset()
	run(strings.NewReader(`{"api":1,"type":"request","request_id":"r2","method":"nope"}`), &out, &errOut)
	if !strings.Contains(out.String(), `"ok":false`) {
		t.Fatalf("unknown method answered %s", out.String())
	}
}

func TestPlainStripsControlAndClips(t *testing.T) {
	if got := plain("a\x1b[31m\nb\u202e", 40); strings.ContainsAny(got, "\x1b\n\u202e") {
		t.Fatalf("plain left control characters in %q", got)
	}
	if got := plain(strings.Repeat("é", 50), 10); len([]rune(got)) != 10 || !strings.HasSuffix(got, "…") {
		t.Fatalf("clip = %q", got)
	}
	if got := slug("My  Dusk!! Theme", "x"); got != "my-dusk-theme" {
		t.Fatalf("slug = %q", got)
	}
	if got := slug("!!!", "fallback"); got != "fallback" {
		t.Fatalf("slug = %q", got)
	}
}

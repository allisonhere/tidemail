package main

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"

	"github.com/allisonhere/tideui"

	"github.com/allisonhere/tidemail/internal/monotheme"
	"github.com/allisonhere/tidemail/internal/themefile"
)

const (
	perPage    = 100
	maxBrowse  = 5000
	defaultBg  = "#1e1e2e"
	defaultFg  = "#cdd6f4"
	defaultAcc = "#89b4fa"
)

// state is everything the plugin remembers between calls. TideMail stores it
// verbatim and sends it back; the plugin has no other memory.
type state struct {
	Screen string `json:"screen"` // library|more|start|builtin|browse|editor|exportname
	Page   int    `json:"page,omitempty"`
	Dir    string `json:"dir,omitempty"`  // browse and export target directory
	Mode   string `json:"mode,omitempty"` // browse: import|export
	Item   string `json:"item,omitempty"` // theme acted on by more/export
	Edit   string `json:"edit,omitempty"` // editor: new|edit|duplicate|builtin|import
	Stem   string `json:"stem,omitempty"` // editor, edit mode: the theme being edited
	// ID is the identity of the file the editor was opened on, so a save notices
	// that it changed meanwhile.
	ID *themefile.Identity `json:"id,omitempty"`
	// Ident holds the identity of every library row on the current page, taken
	// when the page was drawn; edit and delete act only on that version.
	Ident map[string]themefile.Identity `json:"ident,omitempty"`
}

func decodeState(raw json.RawMessage) state {
	var st state
	if len(raw) == 0 || json.Unmarshal(raw, &st) != nil {
		return state{Screen: "library"}
	}
	if st.Screen == "" {
		st.Screen = "library"
	}
	return st
}

type studio struct {
	active string // configured theme name, e.g. "user/ocean"
}

// handle answers one ui.screen request.
func handle(sr screenRequest) (reply, error) {
	s := &studio{active: sr.Context.ActiveTheme}
	if sr.Event.Type == "open" {
		return s.library(1, nil)
	}
	st := decodeState(sr.State)
	ev := sr.Event
	switch st.Screen {
	case "library":
		return s.onLibrary(ev, st)
	case "more":
		return s.onMore(ev, st)
	case "start":
		return s.onStart(ev, st)
	case "builtin":
		return s.onBuiltin(ev, st)
	case "browse":
		return s.onBrowse(ev, st)
	case "editor":
		return s.onEditor(ev, st)
	case "exportname":
		return s.onExportName(ev, st)
	}
	return s.library(1, msg("critical", "Unknown screen; back to the library"))
}

// ── Library ──────────────────────────────────────────────────────────────────

type row struct {
	file    string
	stem    string // set when the stem is a safe name (the file can be acted on)
	valid   bool
	spec    themefile.Spec
	id      themefile.Identity
	problem string
}

func loadRows() ([]row, error) {
	dir, err := themesDir()
	if err != nil {
		return nil, err
	}
	store, err := themefile.OpenStore(dir, false)
	if err != nil {
		if errors.Is(err, fs.ErrNotExist) {
			return nil, nil
		}
		return nil, errors.New("cannot open the themes folder")
	}
	defer store.Close()
	entries, problems := store.List()
	var rows []row
	for _, e := range entries {
		rows = append(rows, row{file: e.Spec.Name + themefile.Ext, stem: e.Spec.Name, valid: true, spec: e.Spec, id: e.ID})
	}
	for _, p := range problems {
		rows = append(rows, row{file: p.File, stem: p.Name, id: p.ID, problem: p.Err.Error()})
	}
	sort.SliceStable(rows, func(i, j int) bool { return rows[i].file < rows[j].file })
	return rows, nil
}

func (s *studio) library(pg int, m *message) (reply, error) {
	rows, err := loadRows()
	if err != nil && m == nil {
		m = msg("critical", "%s", err.Error())
	}
	total := max(1, (len(rows)+perPage-1)/perPage)
	pg = min(max(pg, 1), total)
	lo := min((pg-1)*perPage, len(rows))
	hi := min(lo+perPage, len(rows))
	st := state{Screen: "library", Page: pg, Ident: map[string]themefile.Identity{}}
	l := &list{Label: "Custom themes", Empty: "No theme files yet. Choose New or Import.", Filterable: true}
	if total > 1 {
		l.Page = &page{Number: pg, Total: total}
	}
	for i, r := range rows[lo:hi] {
		switch {
		case r.valid:
			detail := fmt.Sprintf("bg %s  fg %s  accent %s", r.spec.Background, r.spec.Foreground, r.spec.Accent)
			if s.active == customName(r.stem) {
				detail = "● active  " + detail
			}
			l.Items = append(l.Items, item{ID: r.stem, Label: plain(r.spec.Label, 80), Detail: plain(detail, 120)})
			st.Ident[r.stem] = r.id
		case r.stem != "":
			id := "x:" + r.stem
			l.Items = append(l.Items, item{ID: id, Label: plain(fmt.Sprintf("%q", r.file), 80), Detail: plain(r.problem, 120), Tone: "critical"})
			st.Ident[id] = r.id
		default:
			l.Items = append(l.Items, item{ID: "n" + strconv.Itoa(lo+i), Label: plain(fmt.Sprintf("%q", r.file), 80), Detail: plain(r.problem, 120), Tone: "attention"})
		}
	}
	sc := &screen{
		Title: "Theme Studio", Subtitle: "custom themes in ~/.config/tidemail/themes", List: l, Message: m,
		Actions: []action{
			{ID: "preview", Label: "Preview", Key: "p", Default: true, Preview: true},
			{ID: "edit", Label: "Edit", Key: "e"},
			{ID: "delete", Label: "Delete", Key: "x", Confirmation: &confirmation{
				Title: "Delete theme?", Text: "Remove the selected theme file. If it is the active theme, its saved setting is kept.", Destructive: true}},
			{ID: "new", Label: "New", Key: "n", Scope: "screen"},
			{ID: "import", Label: "Import", Key: "i", Scope: "screen"},
			{ID: "more", Label: "More", Key: "m"},
		},
	}
	return reply{Screen: sc, State: st}, nil
}

func customName(stem string) string { return "user/" + stem }

// actionable returns the theme name an item id stands for, if the row is a file
// that can be acted on.
func actionable(id string) (name string, valid bool, ok bool) {
	if strings.HasPrefix(id, "x:") {
		n := strings.TrimPrefix(id, "x:")
		return n, false, themefile.ValidateName(n) == nil
	}
	return id, true, themefile.ValidateName(id) == nil
}

func (s *studio) onLibrary(ev event, st state) (reply, error) {
	switch ev.Action {
	case "page.prev":
		return s.library(st.Page-1, nil)
	case "page.next":
		return s.library(st.Page+1, nil)
	case "new":
		return s.startMenu(), nil
	case "import":
		return s.browse(homeDir(), "import", 1, nil)
	}
	name, valid, ok := actionable(ev.Item)
	if !ok {
		return s.library(st.Page, msg("attention", "That row cannot be changed from here"))
	}
	switch ev.Action {
	case "delete":
		return s.deleteTheme(name, ev.Item, st)
	case "more":
		if !valid {
			return s.library(st.Page, msg("attention", "Only valid themes have more actions"))
		}
		return s.moreMenu(name), nil
	case "preview", "edit":
		if !valid {
			return s.library(st.Page, msg("attention", "That file is not a valid theme; delete it or fix it by hand"))
		}
		return s.readForAction(ev.Action, name, st)
	}
	return s.library(st.Page, msg("critical", "Unknown action"))
}

func (s *studio) readForAction(act, name string, st state) (reply, error) {
	dir, err := themesDir()
	if err != nil {
		return reply{}, err
	}
	store, err := themefile.OpenStore(dir, false)
	if err != nil {
		return s.library(st.Page, msg("critical", "Cannot open the themes folder"))
	}
	defer store.Close()
	spec, id, err := store.Read(name)
	if err != nil {
		return s.library(st.Page, msg("critical", "%s", err.Error()))
	}
	if shown, ok := st.Ident[name]; ok && shown != id {
		return s.library(st.Page, msg("attention", "%s changed since it was listed; the list is refreshed", spec.Label))
	}
	if act == "preview" {
		r, _ := s.library(st.Page, msg("neutral", "Previewing %s", spec.Label))
		r.Preview = previewOf(customName(name), spec)
		return r, nil
	}
	return s.editor(editorState{mode: "edit", stem: name, id: &id}, specVals(spec), nil, nil), nil
}

func (s *studio) deleteTheme(name, itemID string, st state) (reply, error) {
	dir, err := themesDir()
	if err != nil {
		return reply{}, err
	}
	store, err := themefile.OpenStore(dir, false)
	if err != nil {
		return s.library(st.Page, msg("critical", "Cannot open the themes folder"))
	}
	defer store.Close()
	shown, known := st.Ident[itemID]
	if !known {
		return s.library(st.Page, msg("attention", "Select the theme again before deleting it"))
	}
	switch err := store.Delete(name, shown); {
	case errors.Is(err, themefile.ErrConflict):
		return s.library(st.Page, msg("attention", "%s changed or is already gone; nothing was deleted", name))
	case err != nil:
		return s.library(st.Page, msg("critical", "%s", err.Error()))
	}
	return s.library(st.Page, msg("positive", "Deleted %s", name))
}

func previewOf(id string, spec themefile.Spec) *preview {
	return &preview{ID: id, Label: plain(spec.Label, 40), Palette: previewPalette{
		Background: spec.Background, Foreground: spec.Foreground, Accent: spec.Accent,
		Muted: spec.Muted, Selection: spec.Selection, Surface: spec.Surface, Unread: spec.Unread,
	}}
}

// ── Small menus ──────────────────────────────────────────────────────────────

func (s *studio) menu(st state, title, subtitle string, items []item) reply {
	return reply{State: st, Screen: &screen{
		Title: title, Subtitle: subtitle,
		List: &list{Items: items},
		Actions: []action{
			{ID: "choose", Label: "Choose", Default: true},
			{ID: "back", Label: "Back", Scope: "screen"},
		},
	}}
}

func (s *studio) moreMenu(name string) reply {
	return s.menu(state{Screen: "more", Item: name}, "More", "for "+plain(name, 40), []item{
		{ID: "duplicate", Label: "Duplicate", Detail: "edit a copy under a new name"},
		{ID: "export", Label: "Export to a folder…", Detail: "write a copy of the file somewhere else"},
	})
}

func (s *studio) onMore(ev event, st state) (reply, error) {
	if ev.Action == "back" {
		return s.library(1, nil)
	}
	dir, err := themesDir()
	if err != nil {
		return reply{}, err
	}
	store, err := themefile.OpenStore(dir, false)
	if err != nil {
		return s.library(1, msg("critical", "Cannot open the themes folder"))
	}
	spec, _, err := store.Read(st.Item)
	store.Close()
	if err != nil {
		return s.library(1, msg("critical", "%s", err.Error()))
	}
	switch ev.Item {
	case "duplicate":
		vals := specVals(spec)
		vals.name = slug(spec.Name+"-copy", "copy")
		vals.label = plain(spec.Label+" copy", 40)
		return s.editor(editorState{mode: "duplicate"}, vals, nil, nil), nil
	case "export":
		return s.browse(homeDir(), "export", 1, nil, st.Item)
	}
	return s.moreMenu(st.Item), nil
}

func (s *studio) startMenu() reply {
	return s.menu(state{Screen: "start"}, "New theme", "start from", []item{
		{ID: "blank", Label: "A blank theme", Detail: "set every color yourself"},
		{ID: "builtin", Label: "A built-in theme…", Detail: "copy one of TideMail's themes and change it"},
	})
}

func (s *studio) onStart(ev event, st state) (reply, error) {
	switch {
	case ev.Action == "back":
		return s.library(1, nil)
	case ev.Item == "blank":
		return s.editor(editorState{mode: "new"}, formVals{
			label: "", bg: defaultBg, fg: defaultFg, accent: defaultAcc,
		}, nil, nil), nil
	case ev.Item == "builtin":
		return s.builtinScreen(), nil
	}
	return s.startMenu(), nil
}

// ── Built-in chooser ─────────────────────────────────────────────────────────

// builtinChoice is one theme Studio can copy: a tideui built-in or a variant of
// the Omarchy Mono family.
type builtinChoice struct {
	name, label string
	light       bool
	vals        formVals
}

// builtinChoices lists tideui's themes, then the Omarchy Mono variants. The IDs
// of the chooser rows are positions in this list.
func builtinChoices() []builtinChoice {
	out := make([]builtinChoice, 0, len(tideui.BuiltinThemes)+len(monotheme.Variants))
	for _, t := range tideui.BuiltinThemes {
		out = append(out, builtinChoice{
			name: t.Name, label: t.Label(), light: t.IsLight(),
			vals: formVals{
				bg: string(t.Bg), fg: string(t.Fg), accent: string(t.BorderFocus),
				muted: string(t.Dimmed), selection: string(t.Selected), surface: string(t.StatusBar), unread: string(t.Unread),
			},
		})
	}
	for _, p := range monotheme.Variants {
		out = append(out, builtinChoice{
			name: p.Name, label: p.Label(), light: p.Name == monotheme.Paper,
			vals: formVals{
				bg: p.Background, fg: p.Foreground, accent: p.BorderFocus,
				muted: p.Muted, selection: p.Selected, surface: p.Surface, unread: p.Unread,
			},
		})
	}
	return out
}

func (s *studio) builtinScreen() reply {
	l := &list{Label: "Built-in themes", Filterable: true}
	for i, t := range builtinChoices() {
		kind := "dark"
		if t.light {
			kind = "light"
		}
		l.Items = append(l.Items, item{ID: "b" + strconv.Itoa(i), Label: plain(t.label, 80), Detail: kind})
	}
	return reply{State: state{Screen: "builtin"}, Screen: &screen{
		Title: "Built-in themes", Subtitle: "built-ins are copied, never changed", List: l,
		Actions: []action{
			{ID: "choose", Label: "Copy", Default: true},
			{ID: "back", Label: "Back", Scope: "screen"},
		},
	}}
}

func (s *studio) onBuiltin(ev event, st state) (reply, error) {
	if ev.Action == "back" {
		return s.startMenu(), nil
	}
	choices := builtinChoices()
	n, err := strconv.Atoi(strings.TrimPrefix(ev.Item, "b"))
	if err != nil || n < 0 || n >= len(choices) || !strings.HasPrefix(ev.Item, "b") {
		return s.builtinScreen(), nil
	}
	t := choices[n]
	vals := t.vals
	vals.name, vals.label = slug(t.name, "theme"), plain(t.label, 40)
	return s.editor(editorState{mode: "builtin"}, vals.clean(), nil, nil), nil
}

// ── Browser ──────────────────────────────────────────────────────────────────

func homeDir() string {
	if h, err := os.UserHomeDir(); err == nil && h != "" {
		return h
	}
	return string(filepath.Separator)
}

// browse lists directories and .toml files in dir. In export mode only
// directories are shown. A path outside the user's choices is never opened:
// every step starts from a directory the plugin listed itself.
func (s *studio) browse(dir, mode string, pg int, m *message, exportItem ...string) (reply, error) {
	dir = filepath.Clean(dir)
	st := state{Screen: "browse", Dir: dir, Mode: mode, Page: 1}
	if len(exportItem) > 0 {
		st.Item = exportItem[0]
	}
	rows, truncated, err := browseRows(dir, mode == "export")
	if err != nil {
		if m == nil {
			m = msg("critical", "Cannot read that folder")
		}
		if dir != homeDir() {
			return s.browse(homeDir(), mode, 1, m, exportItem...)
		}
	}
	total := max(1, (len(rows)+perPage-1)/perPage)
	pg = min(max(pg, 1), total)
	st.Page = pg
	lo := min((pg-1)*perPage, len(rows))
	hi := min(lo+perPage, len(rows))
	l := &list{Empty: "Nothing to show here", Items: rows[lo:hi]}
	if total > 1 {
		l.Page = &page{Number: pg, Total: total}
	}
	title, sub := "Import a theme file", tail(dir, 70)
	acts := []action{{ID: "open", Label: "Open", Default: true}}
	if mode == "export" {
		title = "Export to a folder"
		acts = append(acts, action{ID: "here", Label: "Export here", Scope: "screen", Key: "t"})
	}
	acts = append(acts, action{ID: "back", Label: "Back", Scope: "screen"})
	if truncated && m == nil {
		m = msg("attention", "Showing the first %d entries", maxBrowse)
	}
	return reply{State: st, Screen: &screen{Title: title, Subtitle: sub, List: l, Actions: acts, Message: m}}, nil
}

func browseRows(dir string, dirsOnly bool) (rows []item, truncated bool, err error) {
	f, err := os.Open(dir)
	if err != nil {
		return nil, false, err
	}
	defer f.Close()
	entries, err := f.ReadDir(maxBrowse + 1)
	if err != nil && len(entries) == 0 && !errors.Is(err, io.EOF) {
		return nil, false, err
	}
	if len(entries) > maxBrowse {
		entries, truncated = entries[:maxBrowse], true
	}
	sort.Slice(entries, func(i, j int) bool {
		if entries[i].IsDir() != entries[j].IsDir() {
			return entries[i].IsDir()
		}
		return entries[i].Name() < entries[j].Name()
	})
	if parent := filepath.Dir(dir); parent != dir {
		rows = append(rows, item{ID: "..", Label: "..", Detail: "up one folder"})
	}
	for _, e := range entries {
		name := e.Name()
		if !safeEntryName(name) || e.Type()&fs.ModeSymlink != 0 {
			continue
		}
		switch {
		case e.IsDir():
			rows = append(rows, item{ID: "d:" + name, Label: plain(name+"/", 80), Detail: "folder"})
		case !dirsOnly && e.Type().IsRegular() && strings.HasSuffix(name, themefile.Ext):
			detail := "theme file"
			if info, ierr := e.Info(); ierr == nil {
				detail = fmt.Sprintf("%d bytes", info.Size())
			}
			rows = append(rows, item{ID: "f:" + name, Label: plain(name, 80), Detail: detail})
		}
	}
	return rows, truncated, nil
}

// safeEntryName is true for names that can be a screen id and a single path
// element.
func safeEntryName(name string) bool {
	return name != "" && name != "." && name != ".." && len(name)+2 <= 128 &&
		!strings.ContainsAny(name, "/\\") && plain(name, 1<<10) == name
}

func (s *studio) onBrowse(ev event, st state) (reply, error) {
	switch ev.Action {
	case "page.prev":
		return s.browse(st.Dir, st.Mode, st.Page-1, nil, st.Item)
	case "page.next":
		return s.browse(st.Dir, st.Mode, st.Page+1, nil, st.Item)
	case "back":
		return s.library(1, nil)
	case "here":
		if st.Mode != "export" || st.Item == "" {
			return s.library(1, msg("critical", "Nothing to export"))
		}
		return s.exportNameScreen(st.Item, st.Dir, nil), nil
	case "open":
	default:
		return s.browse(st.Dir, st.Mode, st.Page, msg("critical", "Unknown action"), st.Item)
	}
	switch {
	case ev.Item == "..":
		return s.browse(filepath.Dir(st.Dir), st.Mode, 1, nil, st.Item)
	case strings.HasPrefix(ev.Item, "d:"):
		name := strings.TrimPrefix(ev.Item, "d:")
		child := filepath.Join(st.Dir, name)
		if info, err := os.Lstat(child); !safeEntryName(name) || err != nil || !info.IsDir() {
			return s.browse(st.Dir, st.Mode, st.Page, msg("attention", "That folder is no longer there"), st.Item)
		}
		return s.browse(child, st.Mode, 1, nil, st.Item)
	case strings.HasPrefix(ev.Item, "f:") && st.Mode == "import":
		name := strings.TrimPrefix(ev.Item, "f:")
		if !safeEntryName(name) {
			return s.browse(st.Dir, st.Mode, st.Page, msg("attention", "That file is no longer there"), st.Item)
		}
		return s.importFile(filepath.Join(st.Dir, name), name, st)
	}
	return s.browse(st.Dir, st.Mode, st.Page, nil, st.Item)
}

// importFile reads and validates a theme file once and hands its values to the
// editor. What is saved later comes from the editor's values (written in the
// canonical form), never from the source file again, so a file changed after
// this point cannot reach the themes folder.
func (s *studio) importFile(path, name string, st state) (reply, error) {
	data, _, err := themefile.ReadSource(path)
	if err != nil {
		return s.browse(st.Dir, st.Mode, st.Page, msg("critical", "%s", err.Error()))
	}
	stem := slug(strings.TrimSuffix(name, themefile.Ext), "imported")
	spec, err := themefile.Parse(stem, data)
	if err != nil {
		return s.browse(st.Dir, st.Mode, st.Page, msg("critical", "%s: %s", plain(name, 40), err.Error()))
	}
	vals := specVals(spec)
	vals.name = stem
	return s.editor(editorState{mode: "import"}, vals, msg("positive", "The file is valid. Review it and save."), nil), nil
}

// ── Export ───────────────────────────────────────────────────────────────────

func (s *studio) exportNameScreen(stem, dir string, m *message) reply {
	return reply{State: state{Screen: "exportname", Item: stem, Dir: dir}, Screen: &screen{
		Title: "Export " + plain(stem, 40), Subtitle: tail(dir, 70),
		Form: &form{Fields: []field{{ID: "name", Label: "File name", Type: "text", Value: stem, Max: 40, Placeholder: "my-theme"}}},
		Actions: []action{
			{ID: "export", Label: "Export", Default: true},
			{ID: "cancel", Label: "Cancel"},
		},
		Message: m,
	}}
}

func (s *studio) onExportName(ev event, st state) (reply, error) {
	if ev.Action == "cancel" {
		return s.library(1, nil)
	}
	name, _ := ev.Values["name"].(string)
	dir, err := themesDir()
	if err != nil {
		return reply{}, err
	}
	src, err := themefile.OpenStore(dir, false)
	if err != nil {
		return s.library(1, msg("critical", "Cannot open the themes folder"))
	}
	spec, _, err := src.Read(st.Item)
	src.Close()
	if err != nil {
		return s.library(1, msg("critical", "%s", err.Error()))
	}
	spec.Name = name
	if err := themefile.ValidateSpec(spec); err != nil {
		return s.exportNameScreen(st.Item, st.Dir, msg("critical", "%s", err.Error())), nil
	}
	dst, err := themefile.OpenStore(st.Dir, false)
	if err != nil {
		return s.library(1, msg("critical", "Cannot open that folder"))
	}
	defer dst.Close()
	switch err := dst.Create(spec); {
	case errors.Is(err, themefile.ErrExists):
		return s.exportNameScreen(st.Item, st.Dir, msg("critical", "%s%s already exists there; choose another name", name, themefile.Ext)), nil
	case err != nil:
		return s.exportNameScreen(st.Item, st.Dir, msg("critical", "%s", err.Error())), nil
	}
	return s.library(1, msg("positive", "Exported %s%s to %s", name, themefile.Ext, tail(st.Dir, 40)))
}

// ── Editor ───────────────────────────────────────────────────────────────────

// formVals are the editor's field values as strings, exactly as typed or
// picked. Required colors fall back to defaults only when drawn, so a failed
// save shows what the user had.
type formVals struct {
	name, label                       string
	bg, fg, accent                    string
	muted, selection, surface, unread string
}

func specVals(s themefile.Spec) formVals {
	return formVals{
		name: s.Name, label: s.Label, bg: s.Background, fg: s.Foreground, accent: s.Accent,
		muted: s.Muted, selection: s.Selection, surface: s.Surface, unread: s.Unread,
	}
}

// clean drops optional colors that are not valid #rrggbb (a built-in may carry
// a name or a short form) instead of failing the whole copy.
func (v formVals) clean() formVals {
	for _, p := range []*string{&v.bg, &v.fg, &v.accent} {
		if themefile.ValidatePalette(themefile.Spec{Background: "#000000", Foreground: "#000000", Accent: *p}) != nil {
			*p = defaultAcc
		}
	}
	for _, p := range []*string{&v.muted, &v.selection, &v.surface, &v.unread} {
		if *p != "" && themefile.ValidatePalette(themefile.Spec{Background: "#000000", Foreground: "#000000", Accent: *p}) != nil {
			*p = ""
		}
	}
	return v
}

func valuesFrom(m map[string]any) formVals {
	str := func(k string) string { s, _ := m[k].(string); return s }
	return formVals{
		name: str("name"), label: str("label"), bg: str("background"), fg: str("foreground"), accent: str("accent"),
		muted: str("muted"), selection: str("selection"), surface: str("surface"), unread: str("unread"),
	}
}

func (v formVals) spec(name string) themefile.Spec {
	return themefile.Spec{
		Name: name, Label: v.label, Background: v.bg, Foreground: v.fg, Accent: v.accent,
		Muted: v.muted, Selection: v.selection, Surface: v.surface, Unread: v.unread,
	}
}

type editorState struct {
	mode string
	stem string
	id   *themefile.Identity
}

func colorOr(c, fallback string) string {
	if themefile.ValidatePalette(themefile.Spec{Background: "#000000", Foreground: "#000000", Accent: c}) == nil {
		return strings.ToLower(c)
	}
	return fallback
}

func optionalColor(c string) string {
	if c == "" || themefile.ValidatePalette(themefile.Spec{Background: "#000000", Foreground: "#000000", Accent: c}) != nil {
		return ""
	}
	return strings.ToLower(c)
}

func (s *studio) editor(es editorState, v formVals, m *message, pv *preview) reply {
	title := map[string]string{
		"new": "New theme", "duplicate": "Duplicate theme", "builtin": "Theme from a built-in", "import": "Imported theme",
	}[es.mode]
	if es.mode == "edit" {
		title = "Edit " + plain(es.stem, 40)
	}
	var fields []field
	if es.mode != "edit" {
		fields = append(fields, field{ID: "name", Label: "File name", Type: "text", Value: plain(v.name, 40), Max: 40, Placeholder: "my-theme"})
	}
	fields = append(fields,
		field{ID: "label", Label: "Label", Type: "text", Value: plain(v.label, 40), Max: 40, Placeholder: "My theme"},
		field{ID: "background", Label: "Background", Type: "color", Value: colorOr(v.bg, defaultBg)},
		field{ID: "foreground", Label: "Foreground", Type: "color", Value: colorOr(v.fg, defaultFg)},
		field{ID: "accent", Label: "Accent", Type: "color", Value: colorOr(v.accent, defaultAcc)},
		field{ID: "muted", Label: "Muted", Type: "color", Optional: true, Value: optionalColor(v.muted)},
		field{ID: "selection", Label: "Selection", Type: "color", Optional: true, Value: optionalColor(v.selection)},
		field{ID: "surface", Label: "Surface", Type: "color", Optional: true, Value: optionalColor(v.surface)},
		field{ID: "unread", Label: "Unread", Type: "color", Optional: true, Value: optionalColor(v.unread)},
	)
	st := state{Screen: "editor", Edit: es.mode, Stem: es.stem, ID: es.id}
	return reply{State: st, Preview: pv, Screen: &screen{
		Title: title, Subtitle: "pick colors with enter; x clears an optional one",
		Form: &form{Fields: fields},
		Actions: []action{
			{ID: "save", Label: "Save", Default: true},
			{ID: "preview", Label: "Preview", Preview: true},
			{ID: "cancel", Label: "Cancel"},
		},
		Message: m,
	}}
}

func (s *studio) onEditor(ev event, st state) (reply, error) {
	es := editorState{mode: st.Edit, stem: st.Stem, id: st.ID}
	if ev.Action == "cancel" {
		return s.library(1, nil)
	}
	v := valuesFrom(ev.Values)
	name := v.name
	if es.mode == "edit" {
		name = es.stem
	}
	spec := v.spec(name)
	switch ev.Action {
	case "preview":
		norm, err := themefile.NormalizePalette(themefile.Spec{
			Name: name, Label: v.label, Background: v.bg, Foreground: v.fg, Accent: v.accent,
			Muted: v.muted, Selection: v.selection, Surface: v.surface, Unread: v.unread,
		})
		if err != nil {
			return s.editor(es, v, msg("critical", "%s", err.Error()), nil), nil
		}
		pv := &preview{Label: plain(norm.Label, 40), Palette: previewOf("", norm).Palette}
		note := "Previewing the draft. Save it before applying."
		if es.mode == "edit" && s.sameAsSaved(es.stem, norm) {
			pv.ID, note = customName(es.stem), "Previewing the saved theme."
		}
		return s.editor(es, v, msg("neutral", "%s", note), pv), nil
	case "save":
		if err := themefile.ValidateSpec(spec); err != nil {
			return s.editor(es, v, msg("critical", "%s", err.Error()), nil), nil
		}
		return s.save(es, v, spec)
	}
	return s.editor(es, v, msg("critical", "Unknown action"), nil), nil
}

// sameAsSaved reports whether the draft palette equals what is on disk for
// stem, so a preview of it may be applied by name.
func (s *studio) sameAsSaved(stem string, draft themefile.Spec) bool {
	dir, err := themesDir()
	if err != nil {
		return false
	}
	store, err := themefile.OpenStore(dir, false)
	if err != nil {
		return false
	}
	defer store.Close()
	saved, _, err := store.Read(stem)
	if err != nil {
		return false
	}
	draft.Name = saved.Name
	return saved == draft
}

func (s *studio) save(es editorState, v formVals, spec themefile.Spec) (reply, error) {
	dir, err := themesDir()
	if err != nil {
		return reply{}, err
	}
	store, err := themefile.OpenStore(dir, es.mode != "edit")
	if err != nil {
		return s.editor(es, v, msg("critical", "Cannot open the themes folder"), nil), nil
	}
	defer store.Close()
	if es.mode == "edit" {
		if es.id == nil {
			return s.library(1, msg("attention", "Open the theme again to edit it"))
		}
		switch err := store.Replace(spec, *es.id); {
		case errors.Is(err, themefile.ErrConflict):
			return s.library(1, msg("attention", "%s changed since you opened it; nothing was saved. Edit it again.", spec.Name))
		case err != nil:
			return s.editor(es, v, msg("critical", "%s", err.Error()), nil), nil
		}
	} else {
		switch err := store.Create(spec); {
		case errors.Is(err, themefile.ErrExists):
			return s.editor(es, v, msg("critical", "%s already exists; choose another file name or delete it first", spec.Name), nil), nil
		case err != nil:
			return s.editor(es, v, msg("critical", "%s", err.Error()), nil), nil
		}
	}
	return s.library(1, msg("positive", "Saved %s", plain(labelOf(spec), 40)))
}

func labelOf(s themefile.Spec) string {
	if s.Label != "" {
		return s.Label
	}
	return s.Name
}

// slug turns arbitrary text into a valid theme file name stem.
func slug(s, fallback string) string {
	var b strings.Builder
	dash := false
	for _, r := range strings.ToLower(s) {
		switch {
		case r >= 'a' && r <= 'z', r >= '0' && r <= '9':
			b.WriteRune(r)
			dash = false
		case b.Len() > 0 && !dash:
			b.WriteByte('-')
			dash = true
		}
	}
	out := strings.Trim(b.String(), "-")
	if len(out) > themefile.MaxStemLen {
		out = strings.Trim(out[:themefile.MaxStemLen], "-")
	}
	if themefile.ValidateName(out) != nil {
		return fallback
	}
	return out
}

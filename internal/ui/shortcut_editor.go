package ui

import (
	"fmt"
	"slices"
	"strings"
	"time"

	tea "github.com/charmbracelet/bubbletea"
)

// The shortcut editor: Settings → General → Keyboard shortcuts. It works on a
// copy of the shortcuts; saving hands them to the model (shortcut_overlay.go).

type scMode int

const (
	scBrowse scMode = iota
	scSearch
	scCapture
	scClash
	scFind
	scReview
	scRestore
	scHelp
)

type scTab struct{ name, screens string }

var scTabs = []scTab{{"All", ""}, {"Messages", "m"}, {"Reading", "r"}, {"Folders", "f"}, {"Writing", "wq"}, {"Accounts", "aA"}, {"My changes", ""}}

// scPending is a change that needs an answer first.
type scPending struct {
	keys   []string // what the shortcut would have
	key    string   // the key in dispute
	others []int
	freed  string // the key it gives up, for a swap
	cursor int
}

type scHit struct {
	x0, x1, y int
	kind      string
	value     string
	index     int
}

// scMore is the ? menu. Its letters work only while it is open, so that outside
// it every letter can be looked up.
var scMore = []struct{ key, id, label string }{
	{"a", "add", "add a second key to this shortcut"},
	{"r", "remove", "remove a key from it"},
	{"t", "two", "give it two keys in a row, like g then i"},
	{"v", "vim", "Vim style on or off: gg, G, gi and more"},
	{"u", "undo", "undo your last change"},
	{"o", "restore", "restore your last save, or the defaults"},
	{"s", "save", "save your changes"},
	{"c", "check", "check what / ? or Space does"},
}

type scUndo struct {
	keys [][]string
	what string
}

type scTick struct{ gen int }

type shortcutEditor struct {
	chrome        managerChrome
	width, height int
	all           []shortcut
	mode          scMode
	tab           int
	query         string
	pressed       string // the last key looked up, lit on the keyboard
	fresh         bool   // a change was just made, so Backspace undoes it
	rows          []int  // indexes into all
	cursor        int
	slot          int // which of the shortcut's keys
	adding        bool
	two           bool   // the new shortcut is to be two keys in a row
	first         string // the first of two keys, waiting for the second
	held          int    // the layer whose key is down
	reportsHeld   bool   // the terminal says when Shift, Ctrl or Alt is down
	layer         int
	problem       string
	toast         string
	pending       scPending
	undo          []scUndo
	saved         [][]string // every shortcut's keys at the last save
	leaving       bool       // the save question was asked on the way out
	choice        int        // in the restore box
	gen, beats    int
	hits          *[]scHit
	origin        overlayMode // what to go back to
	save, done    bool        // set for the model to act on
}

func newShortcutEditor(list []shortcut, chrome managerChrome, origin overlayMode) shortcutEditor {
	m := shortcutEditor{chrome: chrome, all: cloneShortcuts(list), origin: origin, hits: new([]scHit)}
	m.saved = m.allKeys()
	m.refresh()
	return m
}

func (m *shortcutEditor) current() *shortcut {
	if len(m.rows) == 0 {
		return nil
	}
	return &m.all[m.rows[clamp(m.cursor, 0, len(m.rows)-1)]]
}

// searchWords splits a query, ignoring stray punctuation around words. A mark
// on its own is a key to look for.
func searchWords(query string) []string {
	fields := strings.Fields(strings.ToLower(query))
	var words []string
	for _, f := range fields {
		if w := strings.Trim(f, "/-.,:;\"'?"); w != "" {
			words = append(words, w)
		}
	}
	if len(words) == 0 {
		return fields
	}
	return words
}

// refresh rebuilds the visible rows, keeping the highlighted shortcut.
func (m *shortcutEditor) refresh() {
	keep := ""
	if s := m.current(); s != nil {
		keep = s.id
	}
	m.rows = nil
	tab := scTabs[m.tab]
	words := searchWords(m.query)
	for i, s := range m.all {
		if tab.name == "My changes" && !s.changed() || tab.screens != "" && !strings.ContainsAny(s.screens, tab.screens) {
			continue
		}
		text := strings.ToLower(s.name + " " + s.help + " " + s.group)
		for _, k := range s.keys {
			text += " " + strings.ToLower(prettyKey(k))
		}
		if slices.ContainsFunc(words, func(w string) bool { return !strings.Contains(text, w) }) {
			continue
		}
		m.rows = append(m.rows, i)
	}
	m.cursor = clamp(m.cursor, 0, max(0, len(m.rows)-1))
	for i, r := range m.rows {
		if m.all[r].id == keep {
			m.cursor = i
		}
	}
	m.followLayer()
}

// restLayer is the keyboard's view when no key is held.
func (m *shortcutEditor) restLayer() {
	if m.pressed != "" {
		m.layer = keyLayer(m.pressed)
		return
	}
	m.followLayer()
}

func (m *shortcutEditor) followLayer() {
	s := m.current()
	if s == nil {
		return
	}
	m.slot = clamp(m.slot, 0, max(0, len(s.keys)-1))
	if len(s.keys) > 0 {
		m.layer = keyLayer(s.keys[m.slot])
	}
}

func (m *shortcutEditor) move(by int) {
	m.cursor = clamp(m.cursor+by, 0, max(0, len(m.rows)-1))
	m.slot = 0
	m.toast, m.pressed, m.fresh = "", "", false
	m.followLayer()
}

func (m shortcutEditor) allKeys() [][]string {
	var out [][]string
	for _, s := range m.all {
		out = append(out, slices.Clone(s.keys))
	}
	return out
}

func (m *shortcutEditor) snapshot(what string) {
	m.undo = append(m.undo, scUndo{what: what, keys: m.allKeys()})
}

// unsaved counts the shortcuts that differ from the last save.
func (m shortcutEditor) unsaved() (n int) {
	for i, s := range m.all {
		if !slices.Equal(s.keys, m.saved[i]) {
			n++
		}
	}
	return n
}

// users are the shortcuts that answer to a key, in list order.
func (m shortcutEditor) users(k string) (out []int) {
	for i, s := range m.all {
		if slices.Contains(s.keys, k) {
			out = append(out, i)
		}
	}
	return out
}

func (m shortcutEditor) changes() (n, without int) {
	for _, s := range m.all {
		if s.changed() {
			n++
		}
		if len(s.keys) == 0 && len(s.def) > 0 {
			without++
		}
	}
	return n, without
}

// takers are the other shortcuts that already answer to k somewhere s works.
func (m shortcutEditor) takers(s shortcut, k string) (out []int) {
	for i, o := range m.all {
		if o.id != s.id && slices.ContainsFunc(o.keys, func(have string) bool { return keysClash(s, k, o, have) }) {
			out = append(out, i)
		}
	}
	return out
}

func (m shortcutEditor) free(s shortcut, k string) bool {
	return refusal(s, k) == "" && textBoxUse(s, k) == "" && len(m.takers(s, k)) == 0
}

// refuses reports a key s can never have. s may be nil.
func (m shortcutEditor) refuses(s *shortcut, k string) bool {
	if s == nil {
		return reservedKeys[k] != ""
	}
	return refusal(*s, k) != "" ||
		slices.ContainsFunc(m.takers(*s, k), func(i int) bool { return m.all[i].fixed != "" })
}

// suggest offers free keys, from the shortcut's own name where it can.
func (m shortcutEditor) suggest(s shortcut) []string {
	letters := ""
	for _, r := range strings.ToLower(s.name + "etaonrlupdgwbykvxf") {
		if r >= 'a' && r <= 'z' && !strings.ContainsRune(letters, r) {
			letters += string(r)
		}
	}
	var out []string
	add := func(limit int, keys ...string) {
		for _, k := range keys {
			if limit > 0 && m.free(s, k) && !slices.Contains(s.keys, k) && !slices.Contains(out, k) {
				out = append(out, k)
				limit--
			}
		}
	}
	if m.first != "" { // the second of two
		for _, r := range letters + "abcdefghijklmnopqrstuvwxyz" {
			add(6-len(out), m.first+" "+string(r))
		}
		return out
	}
	var plain, ctrl, fkeys []string
	for _, r := range letters {
		plain = append(plain, string(r), strings.ToUpper(string(r)))
		if !strings.ContainsRune("chijmqsz", r) { // terminals keep or confuse these
			ctrl = append(ctrl, "ctrl+"+string(r))
		}
	}
	for i := 2; i <= 10; i++ {
		fkeys = append(fkeys, fmt.Sprintf("f%d", i))
	}
	add(2, plain...)
	add(2, ctrl...)
	add(4-len(out), fkeys...)
	return out
}

func (m shortcutEditor) tick() tea.Cmd {
	gen := m.gen
	return tea.Tick(500*time.Millisecond, func(time.Time) tea.Msg { return scTick{gen} })
}

func (m shortcutEditor) Update(msg tea.Msg) (shortcutEditor, tea.Cmd) {
	switch msg := msg.(type) {
	case scReportsHeld:
		m.reportsHeld = true
	case scHeld:
		m.held = msg.layer
		if m.layer = msg.layer; msg.layer == 0 {
			m.restLayer()
		}
	case scTick:
		if msg.gen != m.gen {
			return m, nil
		}
		m.beats++
		if m.mode == scCapture {
			return m, m.tick()
		}
		return m, nil
	case tea.MouseMsg:
		return m.mouse(msg)
	case tea.KeyMsg:
		if msg.Paste {
			return m, nil
		}
		k := msg.String()
		if k == "ctrl+c" && m.mode != scCapture && m.mode != scFind {
			k = "esc"
		}
		switch m.mode {
		case scBrowse:
			return m.browse(k)
		case scSearch:
			return m.search(msg, k), nil
		case scCapture:
			return m.capture(k)
		case scClash:
			return m.clash(k)
		case scFind:
			return m.find(k), nil
		case scReview:
			switch k {
			case "enter", "y":
				m.save, m.done, m.mode = true, m.leaving, scBrowse
			case "d":
				m.done = m.leaving
			case "esc":
				m.mode = scBrowse
			}
		case scRestore:
			return m.restore(k)
		case scHelp:
			for _, c := range scMore {
				if k == c.key {
					return m.command(c.id)
				}
			}
			m.mode = scBrowse
		}
	}
	return m, nil
}

func (m shortcutEditor) browse(k string) (shortcutEditor, tea.Cmd) {
	if m.first != "" {
		return m.look(k), nil
	}
	page := max(1, m.listHeight()-3)
	switch k {
	case "up":
		m.move(-1)
	case "down":
		m.move(1)
	case "pgup":
		m.move(-page)
	case "pgdown":
		m.move(page)
	case "home":
		m.move(-len(m.all))
	case "end":
		m.move(len(m.all))
	case "tab", "shift+tab":
		by := 1
		if k == "shift+tab" {
			by = len(scTabs) - 1
		}
		m.tab = (m.tab + by) % len(scTabs)
		m.pressed = ""
		m.refresh()
	case "left", "right":
		m.slot--
		if k == "right" {
			m.slot += 2
		}
		m.pressed = ""
		m.followLayer()
	case " ":
		m.layer = (m.layer + 1) % len(scLayers)
	case "/":
		// Search looks everywhere.
		m.mode, m.toast, m.pressed, m.fresh, m.tab = scSearch, "", "", false, 0
		m.refresh()
	case "?":
		m.mode, m.toast, m.fresh = scHelp, "", false
	case "ctrl+s":
		if m.unsaved() == 0 {
			return m.look(k), nil
		}
		m.save = true
	case "enter":
		return m.command("change")
	case "delete":
		return m.command("remove")
	case "backspace":
		if m.fresh {
			return m.command("undo")
		}
		return m.command("reset")
	case "esc":
		if m.query != "" {
			m.query = ""
			m.refresh()
			break
		}
		if m.unsaved() == 0 {
			m.done = true
			return m, nil
		}
		m.mode, m.leaving = scReview, true
	default:
		return m.look(k), nil
	}
	return m, nil
}

// look shows what a key does: it goes to the shortcut and lights up its keys.
// Pressing the key again goes to the next one that uses it.
func (m shortcutEditor) look(k string) shortcutEditor {
	if first := m.first; first != "" {
		m.first = ""
		if reservedKeys[k] != "" {
			m.toast, m.pressed = "", ""
			return m
		}
		k = first + " " + k
	}
	users := m.users(k)
	if len(users) == 0 && beginsSequence(m.all, sequenceScreens, k) {
		m.first, m.pressed, m.fresh, m.layer = k, k, false, 0
		m.toast = prettyKey(k) + " begins two-key shortcuts. Now press the second key."
		return m
	}
	if slices.ContainsFunc(users, func(i int) bool { return !slices.Contains(m.rows, i) }) {
		m.tab, m.query = 0, ""
		m.refresh()
	}
	var at []int
	for row, i := range m.rows {
		if slices.Contains(users, i) {
			at = append(at, row)
		}
	}
	m.fresh = false
	if len(at) == 0 {
		m.pressed, m.layer = k, keyLayer(k)
		m.toast = prettyKey(k) + " is free. Nothing uses it."
		if does := textBoxKeys[k]; does != "" {
			m.toast = prettyKey(k) + " has no shortcut. In text boxes it " + does + "."
		}
		if why := reservedKeys[k]; why != "" {
			m.toast = why
		}
		return m
	}
	next := slices.IndexFunc(at, func(row int) bool { return row > m.cursor })
	if again := m.pressed == k; !again || next < 0 {
		next = 0
	}
	m.move(at[next] - m.cursor)
	s := m.current()
	m.slot = slices.Index(s.keys, k)
	m.followLayer()
	m.pressed = k
	m.toast = prettyKey(k) + " is " + s.name + "."
	if len(at) > 1 {
		m.toast += fmt.Sprintf(" It does %d things: press it again for the next one.", len(at))
	}
	return m
}

// restore answers the restore box.
func (m shortcutEditor) restore(k string) (shortcutEditor, tea.Cmd) {
	switch k {
	case "up", "down", "tab":
		m.choice = 1 - m.choice
		return m, nil
	case "enter":
	case "esc":
		m.mode = scBrowse
		return m, nil
	default:
		return m, nil
	}
	n, _ := m.changes()
	if m.choice == 0 {
		n = m.unsaved()
	}
	if n == 0 {
		return m, nil
	}
	m.snapshot("restore")
	for i := range m.all {
		if m.choice == 0 {
			m.all[i].keys = slices.Clone(m.saved[i])
		} else {
			m.all[i].keys = slices.Clone(m.all[i].def)
		}
	}
	m.mode = scBrowse
	m.refresh()
	m.toast = "Back to your last save."
	if m.choice == 1 {
		m.toast = "Back to the defaults."
	}
	m.toast += " Press Backspace to undo."
	m.fresh = true
	return m, nil
}

// toggleVimStyle turns the Vim set on, or back to the defaults when it is on.
func (m shortcutEditor) toggleVimStyle() shortcutEditor {
	on := true
	set := map[string][]string{}
	for _, v := range vimStyle {
		set[v.id] = v.keys
		i := slices.IndexFunc(m.all, func(s shortcut) bool { return s.id == v.id })
		on = on && slices.Equal(m.all[i].keys, v.keys)
	}
	m.toast = "Vim style is on. In the main window, press g to see what comes next."
	if on {
		m.toast = "Vim style is off."
	}
	m.snapshot("turn Vim style on or off")
	for i := range m.all {
		if keys, ok := set[m.all[i].id]; ok {
			if on {
				keys = m.all[i].def
			}
			m.all[i].keys = slices.Clone(keys)
		}
	}
	// Whatever else you put on those keys gives them up.
	lost := 0
	for i := range m.all {
		s := &m.all[i]
		if _, ok := set[s.id]; ok || s.fixed != "" {
			continue
		}
		var keep []string
		for _, k := range s.keys {
			if !slices.ContainsFunc(m.takers(*s, k), func(o int) bool { _, ok := set[m.all[o].id]; return ok }) {
				keep = append(keep, k)
			}
		}
		if len(keep) < len(s.keys) {
			s.keys = keep
			lost++
		}
	}
	if lost > 0 {
		m.toast += fmt.Sprintf(" %d of your own keys gave way.", lost)
	}
	m.toast += " Press Backspace to undo."
	m.refresh()
	m.fresh = true
	return m
}

// command runs one of the screen's own actions.
func (m shortcutEditor) command(id string) (shortcutEditor, tea.Cmd) {
	s := m.current()
	m.mode, m.pressed, m.fresh = scBrowse, "", false
	switch id {
	case "vim":
		return m.toggleVimStyle(), nil
	case "change", "add", "two":
		if s == nil {
			break
		}
		if s.fixed != "" {
			m.toast = s.name + " can't be changed: it's " + s.fixed + "."
			break
		}
		m.adding = id == "add" || len(s.keys) == 0
		m.two = id == "two"
		return m.startCapture()
	case "remove":
		if s == nil || s.fixed != "" || len(s.keys) == 0 {
			break
		}
		gone := s.keys[m.slot]
		m.snapshot("remove " + prettyKey(gone))
		s.keys = slices.Delete(slices.Clone(s.keys), m.slot, m.slot+1)
		m.toast = prettyKey(gone) + " no longer does anything for " + s.name + ". Press Backspace to undo."
		m.refresh()
		m.fresh = true
	case "reset":
		if s == nil || !s.changed() {
			m.toast = "This one is already the default."
			break
		}
		return m.propose(slices.Clone(s.def), "", "")
	case "restore":
		m.mode, m.toast, m.choice = scRestore, "", 0
		if m.unsaved() == 0 {
			m.choice = 1
		}
		if n, _ := m.changes(); n == 0 && m.unsaved() == 0 {
			m.mode, m.toast = scBrowse, "Nothing to restore: everything is the default, and saved."
		}
	case "undo":
		if len(m.undo) == 0 {
			m.toast = "Nothing to undo."
			break
		}
		last := m.undo[len(m.undo)-1]
		m.undo = m.undo[:len(m.undo)-1]
		for i := range m.all {
			m.all[i].keys = last.keys[i]
		}
		m.toast = "Undid: " + last.what + "."
		m.refresh()
	case "save":
		if m.unsaved() == 0 {
			m.toast = "Nothing new to save."
			break
		}
		m.mode, m.leaving = scReview, false
	case "check":
		m.mode, m.toast = scFind, ""
	}
	return m, nil
}

func (m shortcutEditor) search(msg tea.KeyMsg, k string) shortcutEditor {
	switch k {
	case "esc":
		m.query, m.mode = "", scBrowse
	case "enter":
		m.mode = scBrowse
		return m
	case "up":
		m.move(-1)
		return m
	case "down":
		m.move(1)
		return m
	case "backspace":
		if r := []rune(m.query); len(r) > 0 {
			m.query = string(r[:len(r)-1])
		}
	case "ctrl+u":
		m.query = ""
	default:
		if !msg.Alt && (msg.Type == tea.KeyRunes || msg.Type == tea.KeySpace) {
			m.query += string(msg.Runes)
		}
	}
	m.refresh()
	// Highlight the first shortcut whose name matches, not one that only
	// mentions the words.
	words := searchWords(m.query)
	m.cursor = max(0, slices.IndexFunc(m.rows, func(i int) bool {
		name := strings.ToLower(m.all[i].name)
		return !slices.ContainsFunc(words, func(w string) bool { return !strings.Contains(name, w) })
	}))
	m.slot = 0
	m.followLayer()
	return m
}

func (m shortcutEditor) find(k string) shortcutEditor {
	m.mode = scBrowse
	if k == "esc" {
		return m
	}
	return m.look(k)
}

func (m shortcutEditor) startCapture() (shortcutEditor, tea.Cmd) {
	m.mode, m.problem, m.toast, m.first = scCapture, "", "", ""
	m.gen++
	m.beats = 0
	return m, m.tick()
}

func (m shortcutEditor) capture(k string) (shortcutEditor, tea.Cmd) {
	s := m.current()
	if k == "esc" {
		m.mode, m.first = scBrowse, ""
		return m, nil
	}
	m.layer, m.problem = keyLayer(k), ""
	switch first := m.first; {
	case first != "":
		m.first = ""
		k = first + " " + k
	case m.two || strings.ContainsAny(s.screens, sequenceScreens) && m.beginsOther(*s, k):
		// Any second key will do to see whether the first can begin a pair.
		if why := refusal(*s, k+" x"); why != "" {
			m.problem = why
			return m, nil
		}
		for _, o := range m.takers(*s, k+" x") {
			if m.all[o].fixed != "" {
				m.problem = prettyKey(k) + " is " + m.all[o].name + ", which is " + m.all[o].fixed + "."
				return m, nil
			}
		}
		m.first, m.layer = k, 0
		return m, nil
	}
	switch {
	case refusal(*s, k) != "":
		m.problem = refusal(*s, k)
	case slices.Contains(s.keys, k):
		m.problem = prettyKey(k) + " already does this. It reached TideMail, so it works."
	default:
		keys := slices.Clone(s.keys)
		freed := ""
		if m.adding || len(keys) == 0 {
			keys = append(keys, k)
		} else {
			freed = keys[m.slot]
			keys[m.slot] = k
		}
		return m.propose(keys, k, freed)
	}
	return m, nil
}

// beginsOther reports a key that begins another shortcut's two.
func (m shortcutEditor) beginsOther(s shortcut, k string) bool {
	return beginsSequence(slices.DeleteFunc(slices.Clone(m.all), func(o shortcut) bool { return o.id == s.id }), sequenceScreens, k)
}

// moveBehind is where a shortcut on the first key of a new pair can go: behind
// the same key, on a letter of its name. The doubled letter is left for the top,
// where Vim has it.
func (m shortcutEditor) moveBehind(o shortcut, sequence string) string {
	first, _, ok := splitKeys(sequence)
	if !ok || !slices.Contains(o.keys, first) || !strings.ContainsAny(o.screens, sequenceScreens) {
		return ""
	}
	for _, r := range strings.ToLower(o.name) + "abcdefghijklmnopqrstuvwxyz" {
		k := first + " " + string(r)
		if r < 'a' || r > 'z' || string(r) == first || k == sequence || refusal(o, k) != "" {
			continue
		}
		if !slices.ContainsFunc(m.takers(o, k), func(i int) bool { return m.all[i].id != m.current().id }) {
			return k
		}
	}
	return ""
}

// propose sets the highlighted shortcut's keys, asking first if any are taken.
func (m shortcutEditor) propose(keys []string, k, freed string) (shortcutEditor, tea.Cmd) {
	s := m.current()
	p := scPending{keys: keys, key: k, freed: freed}
	for _, want := range keys {
		if slices.Contains(s.keys, want) {
			continue
		}
		for _, o := range m.takers(*s, want) {
			if m.all[o].fixed != "" {
				m.problem = prettyKey(want) + " is " + m.all[o].name + ", which is " + m.all[o].fixed + "."
				return m, nil
			}
			if p.key == "" {
				p.key = want
			}
			if !slices.Contains(p.others, o) {
				p.others = append(p.others, o)
			}
		}
	}
	if len(p.others) > 0 {
		m.pending, m.mode = p, scClash
		return m, nil
	}
	return m.commit(keys, "")
}

func (m shortcutEditor) commit(keys []string, extra string) (shortcutEditor, tea.Cmd) {
	s := m.current()
	if extra == "" {
		m.snapshot("change " + s.name)
	}
	m.mode = scBrowse
	for _, k := range keys {
		if does := textBoxUse(*s, k); does != "" && !slices.Contains(s.keys, k) {
			extra += " In text boxes it no longer " + does + "."
		}
	}
	s.keys = keys
	m.toast = s.name + " is now " + keyList(keys, " or ") + "." + extra + " Press Backspace to undo."
	m.refresh()
	m.fresh = true
	return m, nil
}

type scChoice struct{ id, label, result string }

func (m shortcutEditor) choices() []scChoice {
	p := m.pending
	var out []scChoice
	first := m.all[p.others[0]]
	if len(p.others) == 1 && p.freed != "" && refusal(first, p.freed) == "" &&
		!slices.ContainsFunc(m.takers(first, p.freed), func(i int) bool { return m.all[i].id != m.current().id }) {
		out = append(out, scChoice{"swap", "Swap them", first.name + " becomes " + prettyKey(p.freed)})
	}
	if k := m.moveBehind(first, p.key); len(p.others) == 1 && k != "" {
		out = append(out, scChoice{"behind", "Move it", first.name + " becomes " + prettyKey(k)})
	}
	result := first.name + " has no key"
	if len(p.others) > 1 {
		result = "the others lose this key"
	} else if len(first.keys) > 1 {
		result = first.name + " keeps its other key"
	}
	return append(out, scChoice{"take", "Take it", result}, scChoice{"again", "Try another key", ""})
}

func (m shortcutEditor) clash(k string) (shortcutEditor, tea.Cmd) {
	choices := m.choices()
	switch k {
	case "esc":
		m.mode = scBrowse
		return m, nil
	case "up", "k":
		m.pending.cursor = (m.pending.cursor + len(choices) - 1) % len(choices)
		return m, nil
	case "down", "j", "tab":
		m.pending.cursor = (m.pending.cursor + 1) % len(choices)
		return m, nil
	case "enter":
	default:
		return m, nil
	}
	p := m.pending
	choice := choices[p.cursor].id
	if choice == "again" {
		return m.startCapture()
	}
	to := p.freed
	if choice == "behind" {
		to, choice = m.moveBehind(m.all[p.others[0]], p.key), "swap"
	}
	m.snapshot("change " + m.current().name)
	extra := ""
	for _, o := range p.others {
		other := &m.all[o]
		var keys []string
		for _, have := range other.keys {
			switch {
			case !slices.ContainsFunc(p.keys, func(k string) bool { return keysClash(*m.current(), k, *other, have) }):
				keys = append(keys, have)
			case choice == "swap":
				keys = append(keys, to)
			}
		}
		other.keys = keys
		if choice == "swap" {
			extra = " " + other.name + " is now " + prettyKey(to) + "."
		} else if len(keys) == 0 {
			extra += " " + other.name + " has no key now."
		} else {
			extra += " " + other.name + " kept " + prettyKey(keys[0]) + "."
		}
	}
	return m.commit(p.keys, extra)
}

func (m shortcutEditor) mouse(msg tea.MouseMsg) (shortcutEditor, tea.Cmd) {
	if m.mode == scCapture && msg.Button == tea.MouseButtonLeft && msg.Action == tea.MouseActionPress {
		// Only look at another set of keys: a click doesn't show a key works.
		for _, h := range *m.hits {
			if h.kind == "layer" && msg.Y == h.y && msg.X >= h.x0 && msg.X < h.x1 {
				m.layer = h.index
			}
		}
		return m, nil
	}
	if m.mode != scBrowse && m.mode != scSearch {
		return m, nil
	}
	switch {
	case msg.Button == tea.MouseButtonWheelUp:
		m.move(-3)
	case msg.Button == tea.MouseButtonWheelDown:
		m.move(3)
	case msg.Button == tea.MouseButtonLeft && msg.Action == tea.MouseActionPress:
		for _, h := range *m.hits {
			if msg.Y != h.y || msg.X < h.x0 || msg.X >= h.x1 {
				continue
			}
			m.mode = scBrowse
			switch h.kind {
			case "tab":
				m.tab = h.index
				m.refresh()
			case "layer":
				if m.layer == h.index {
					m.layer = 0 // let go of it
				} else {
					m.layer = h.index
				}
			case "key":
				return m.look(h.value), nil
			case "row":
				if h.index == m.cursor {
					return m.browse("enter")
				}
				m.move(h.index - m.cursor)
			}
			return m, nil
		}
	}
	return m, nil
}

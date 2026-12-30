package ui

import (
	"fmt"
	"reflect"
	"slices"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/charmbracelet/bubbles/key"
	tea "github.com/charmbracelet/bubbletea"

	"github.com/allisonhere/tidemail/internal/config"
)

// shortcut is one row of shortcutTable with the keys it has now.
type shortcut struct {
	id, name, group, screens, fixed, help string
	keys, def                             []string
	left                                  []string // default keys given up to one of the user's own
}

// changed reports keys the user set. Giving a key up is not a change.
func (s shortcut) changed() bool {
	if slices.Equal(s.keys, s.def) {
		return false
	}
	return len(s.left) == 0 || !slices.Equal(s.keys, slices.DeleteFunc(slices.Clone(s.def), func(k string) bool { return slices.Contains(s.left, k) }))
}

// shortcutScreens names the places a key can act. A key may do different
// things in different places; it clashes only within one.
var shortcutScreens = map[rune]string{
	'm': "the message list", 'r': "reading", 'f': "folders", 'w': "writing", 'q': "finding text", 'a': "the account list",
	'A': "the account form", 's': "searching", 'u': "the AI summary", 'd': "questions",
}

// typingScreens are where a plain letter types itself.
const typingScreens = "wqAs"

// defaultShortcuts is the table with every shortcut on its default keys.
var defaultShortcuts = loadShortcuts()

func loadShortcuts() []shortcut {
	keymap := reflect.ValueOf(DefaultKeys)
	var out []shortcut
	for _, line := range strings.Split(strings.TrimSpace(shortcutTable), "\n") {
		f := strings.SplitN(line, "|", 6)
		s := shortcut{id: f[0], name: f[1], group: f[2], screens: f[3], fixed: f[4], help: f[5]}
		s.def = shortcutExtraKeys[s.id]
		if v := keymap.FieldByName(s.id); v.IsValid() {
			s.def = v.Interface().(key.Binding).Keys()
		}
		s.keys = slices.Clone(s.def)
		out = append(out, s)
	}
	return out
}

func cloneShortcuts(list []shortcut) []shortcut {
	out := slices.Clone(list)
	for i := range out {
		out[i].keys = slices.Clone(out[i].keys)
	}
	return out
}

// printableKey reports a key that types a character.
func printableKey(k string) bool { return k == " " || utf8.RuneCountInString(k) == 1 }

// reservedKeys can never be given away.
var reservedKeys = map[string]string{
	"esc":       "Esc always goes back.",
	"enter":     "Enter always opens or confirms. Ctrl+M looks the same as Enter to a terminal.",
	"tab":       "Tab always moves between parts of the window. Ctrl+I looks the same as Tab to a terminal.",
	"shift+tab": "Shift+Tab always moves between parts of the window.",
	"up":        "The arrow keys always move.", "down": "The arrow keys always move.",
	"left": "The arrow keys always move.", "right": "The arrow keys always move.",
	"pgup": "Page Up and Page Down always move.", "pgdown": "Page Up and Page Down always move.",
	"home": "Home and End always move.", "end": "Home and End always move.",
	"backspace": "Backspace always deletes a character.",
	"delete":    "Delete always deletes a character.",
	"ctrl+c":    "Ctrl+C always copies or quits.",
}

// typesText reports a shortcut that works where letters are typed, so it can't
// be a letter. The command palette is the exception: its ":" works only outside.
func typesText(s shortcut) bool {
	return s.id != "Command" && strings.ContainsAny(s.screens, typingScreens)
}

// refusal says why a key can never be s's, or "".
func refusal(s shortcut, k string) string {
	if slices.Contains(s.def, k) { // Home and End go to the top and bottom
		return ""
	}
	if first, second, ok := splitKeys(k); ok {
		switch {
		case !strings.ContainsAny(s.screens, sequenceScreens):
			return "Two keys in a row work only in the message list, folders and reading."
		case reservedKeys[first] != "":
			return reservedKeys[first]
		case reservedKeys[second] != "":
			return reservedKeys[second]
		case strings.HasPrefix(k, " ") || strings.HasSuffix(k, " "):
			return "Space can't be one of two keys."
		}
		return ""
	}
	if why := reservedKeys[k]; why != "" {
		return why
	}
	if !typesText(s) {
		return ""
	}
	if printableKey(k) {
		return "You type " + prettyKey(k) + " there. Add Ctrl or Alt, or use an F-key."
	}
	switch k[strings.LastIndex(k, "+")+1:] {
	case "up", "down", "left", "right", "home", "end", "pgup", "pgdown", "backspace", "delete":
		return prettyKey(k) + " moves or deletes text there."
	}
	return ""
}

// textBoxKeys are what the one-line text boxes (To, Subject, the account form)
// do with keys no shortcut has. A shortcut may take one; the box then loses it.
var textBoxKeys = map[string]string{
	"ctrl+a": "goes to the start", "ctrl+e": "goes to the end", "ctrl+f": "moves a letter on", "ctrl+b": "moves a letter back",
	"alt+f": "moves a word on", "alt+b": "moves a word back", "ctrl+w": "deletes the word before", "alt+d": "deletes the word after",
	"ctrl+k": "deletes to the end", "ctrl+u": "deletes to the start", "ctrl+d": "deletes the next letter", "ctrl+h": "deletes the letter before",
}

// textBoxUse says what k does in the text boxes where s works, or "".
func textBoxUse(s shortcut, k string) string {
	if !strings.ContainsAny(s.screens, "wA") || slices.Contains(s.def, k) {
		return ""
	}
	return textBoxKeys[k]
}

// keyList names a shortcut's keys: "Shift+F or Ctrl+S".
func keyList(keys []string, or string) string {
	if len(keys) == 0 {
		return "not set"
	}
	names := make([]string, len(keys))
	for i, k := range keys {
		names[i] = prettyKey(k)
	}
	return strings.Join(names, or)
}

func screenNames(screens string) string {
	var names []string
	for _, r := range screens {
		names = append(names, shortcutScreens[r])
	}
	if len(names) > 1 {
		return strings.Join(names[:len(names)-1], ", ") + " and " + names[len(names)-1]
	}
	return strings.Join(names, "")
}

// clashOn returns the screens where both shortcuts would answer to k.
func clashOn(a, b shortcut, k string) string {
	var out strings.Builder
	for _, r := range a.screens {
		if strings.ContainsRune(b.screens, r) && (!printableKey(k) || !strings.ContainsRune(typingScreens, r)) {
			out.WriteRune(r)
		}
	}
	return out.String()
}

var keyNames = map[string]string{" ": "Space", "up": "↑", "down": "↓", "left": "←", "right": "→", "pgup": "PgUp", "pgdown": "PgDn", "esc": "Esc",
	"enter": "Enter", "tab": "Tab", "backspace": "Backspace", "delete": "Delete", "home": "Home", "end": "End"}

// prettyKey writes a key the way a keyboard labels it: Ctrl+O, Shift+K, F7.
func prettyKey(k string) string {
	if first, second, ok := splitKeys(k); ok {
		return prettyKey(first) + " " + prettyKey(second)
	}
	if printableKey(k) || !strings.Contains(k, "+") {
		return prettyBase(k)
	}
	at := strings.LastIndex(strings.TrimSuffix(k, "+"), "+")
	if strings.HasSuffix(k, "++") {
		at = len(k) - 2
	}
	mods, base := k[:at], k[at+1:]
	var out strings.Builder
	for _, mod := range strings.Split(mods, "+") {
		out.WriteString(strings.ToUpper(mod[:1]) + mod[1:] + "+")
	}
	if r, _ := utf8.DecodeRuneInString(base); utf8.RuneCountInString(base) == 1 && unicode.IsLower(r) {
		return out.String() + strings.ToUpper(base)
	}
	return out.String() + prettyBase(base)
}

func prettyBase(k string) string {
	if n, ok := keyNames[k]; ok {
		return n
	}
	if r, size := utf8.DecodeRuneInString(k); size == len(k) {
		if unicode.IsUpper(r) {
			return "Shift+" + k
		}
		return k
	}
	return strings.ToUpper(k)
}

// parseKey reads a key as people write it in config.toml ("Ctrl+O", "shift+k",
// "Space") and returns the form key presses have, or "" for none.
func parseKey(text string) string {
	if printableKey(text) {
		return text
	}
	text = strings.TrimSpace(text)
	if printableKey(text) || text == "" {
		return text
	}
	if parts := strings.Fields(text); len(parts) > 1 {
		first, second := parseKey(parts[0]), parseKey(parts[1])
		if len(parts) > 2 || first == "" || second == "" || first == " " || second == " " {
			return ""
		}
		return first + " " + second
	}
	mods := map[string]bool{}
	base := text
	for {
		at := strings.Index(base, "+")
		if at <= 0 || at == len(base)-1 {
			break
		}
		mod := strings.ToLower(base[:at])
		if mod != "ctrl" && mod != "alt" && mod != "shift" {
			return ""
		}
		mods[mod], base = true, base[at+1:]
	}
	if printableKey(base) {
		switch {
		case mods["ctrl"]:
			if mods["shift"] { // a terminal can't tell it from Ctrl alone
				return ""
			}
			base = strings.ToLower(base)
			if base < "a" || base > "z" {
				return ""
			}
		case mods["shift"]:
			upper := strings.ToUpper(base)
			if upper == strings.ToLower(base) {
				return ""
			}
			base = upper
		}
		mods["shift"] = false
	} else {
		base = strings.ToLower(base)
		if name, ok := map[string]string{"space": " ", "pageup": "pgup", "pagedown": "pgdown", "pgdn": "pgdown", "del": "delete", "return": "enter", "escape": "esc"}[base]; ok {
			base = name
		}
		if _, ok := keyNames[base]; !ok && !isFunctionKey(base) {
			return ""
		}
	}
	out := ""
	for _, mod := range []string{"alt", "ctrl", "shift"} { // the order Bubble Tea writes them
		if mods[mod] {
			out += mod + "+"
		}
	}
	return out + base
}

func isFunctionKey(k string) bool {
	var n int
	_, err := fmt.Sscanf(k, "f%d", &n)
	return err == nil && n >= 1 && n <= 20 && k == fmt.Sprintf("f%d", n)
}

// noKeyLabel is a binding's help key when the user left it without one.
const noKeyLabel = "no key"

// buildShortcuts applies [keys] over a keymap. An entry it can't use is left out
// and reported; it never disables the others.
func buildShortcuts(overrides config.KeyOverrides, keymapID string) (KeyMap, []shortcut, []string) {
	at, known := keymapIndex(keymapID)
	list := keymapShortcuts(keymaps[at])
	index := map[string]int{}
	for i, s := range list {
		index[s.id] = i
	}
	names := make([]string, 0, len(overrides))
	for name := range overrides {
		names = append(names, name)
	}
	slices.Sort(names)
	var problems []string
	if !known {
		problems = append(problems, fmt.Sprintf("keymap = %q: there is no keymap with that name", keymapID))
	}
	own := map[string]bool{}
	report := func(name, why string) { problems = append(problems, "[keys] "+name+": "+why) }
	for _, name := range names {
		i, ok := index[name]
		if !ok {
			report(name, "there is no shortcut with that name")
			continue
		}
		s := &list[i]
		if s.fixed != "" {
			report(name, "can't be changed")
			continue
		}
		var keys []string
		bad := ""
		for _, text := range overrides[name] {
			k := parseKey(text)
			if k == "" {
				bad = fmt.Sprintf("%q is not a key", text)
			} else if why := refusal(*s, k); why != "" {
				bad = why
			}
			if bad != "" {
				break
			}
			if !slices.Contains(keys, k) {
				keys = append(keys, k)
			}
		}
		if bad != "" {
			report(name, bad)
			continue
		}
		s.keys = keys
		own[name] = true
	}
	// Two shortcuts can't share a key in one place. The user's own wins over one
	// from the keymap, except over a fixed one; between two of the user's, the
	// first in the table does. Each round takes a key or an entry away.
	for {
		a, b, k := findClash(list)
		if a < 0 {
			break
		}
		if own[list[b].id] && !own[list[a].id] {
			a, b = b, a
		}
		winner, loser := &list[a], &list[b]
		if own[winner.id] && loser.fixed == "" && !own[loser.id] {
			loser.keys = slices.DeleteFunc(loser.keys, func(have string) bool {
				gone := slices.ContainsFunc(winner.keys, func(k string) bool { return keysClash(*winner, k, *loser, have) })
				if gone {
					loser.left = append(loser.left, have)
				}
				return gone
			})
			continue
		}
		if !own[loser.id] { // a fixed shortcut stays
			winner, loser = loser, winner
		}
		report(loser.id, prettyKey(k)+" is already "+winner.name)
		loser.keys = slices.Clone(loser.def)
		delete(own, loser.id)
	}
	keys := DefaultKeys
	fields := reflect.ValueOf(&keys).Elem()
	for _, s := range list {
		if v := fields.FieldByName(s.id); v.IsValid() {
			if b := v.Interface().(key.Binding); !slices.Equal(b.Keys(), s.keys) {
				v.Set(reflect.ValueOf(newBinding(s.keys, b.Help().Desc)))
			}
		}
	}
	return keys, list, problems
}

func findClash(list []shortcut) (a, b int, k string) {
	for i, s := range list {
		for j := i + 1; j < len(list); j++ {
			for _, k := range s.keys {
				if slices.ContainsFunc(list[j].keys, func(have string) bool { return keysClash(s, k, list[j], have) }) {
					return i, j, k
				}
			}
		}
	}
	return -1, -1, ""
}

func newBinding(keys []string, desc string) key.Binding {
	if len(keys) == 0 {
		return key.NewBinding(key.WithHelp(noKeyLabel, desc))
	}
	labels := make([]string, len(keys))
	for i, k := range keys {
		labels[i] = plainKey(k)
	}
	return key.NewBinding(key.WithKeys(keys...), key.WithHelp(strings.Join(labels, "/"), desc))
}

// overridesOf is the [keys] table for a list: only what differs from the keymap,
// so that can still change in later versions.
func overridesOf(list []shortcut) config.KeyOverrides {
	out := config.KeyOverrides{}
	for _, s := range list {
		if !s.changed() {
			continue
		}
		keys := config.KeyList{}
		for _, k := range s.keys {
			keys = append(keys, plainKey(k))
		}
		out[s.id] = keys
	}
	if len(out) == 0 {
		return nil
	}
	return out
}

// shownKeys are the bindings that hints name. Forms and message bodies are drawn
// without the model at hand, so applyShortcuts keeps this in step with m.keys.
var shownKeys = DefaultKeys

// applyShortcuts puts the keymap and the [keys] table into effect.
func (m *Model) applyShortcuts() []string {
	keys, list, problems := buildShortcuts(m.cfg.Keys, m.cfg.Keymap)
	m.keys, m.shortcuts = keys, list
	shownKeys = keys
	return problems
}

func (m Model) shortcutList() []shortcut {
	if m.shortcuts == nil {
		return defaultShortcuts
	}
	return m.shortcuts
}

// paneAction returns the shortcut a key is in the focused pane, or "".
func (m Model) paneAction(msg tea.KeyMsg) string { return m.paneShortcut(msg.String()) }

func (m Model) paneShortcut(k string) string {
	screen := m.paneScreen()
	for _, s := range m.shortcutList() {
		if strings.Contains(s.screens, screen) && slices.Contains(s.keys, k) {
			return s.id
		}
	}
	return ""
}

// isDefaultKey reports a key that some shortcut has by default. Once moved away
// it does nothing, rather than what a widget underneath makes of it.
func isDefaultKey(k string) bool {
	return slices.ContainsFunc(defaultShortcuts, func(s shortcut) bool { return slices.Contains(s.def, k) })
}

// plainKey is a key as text names it: "ctrl+s", "M", "space".
func plainKey(k string) string {
	if k == " " {
		return "space"
	}
	return k
}

// keyText names a binding's first key in a sentence.
func keyText(b key.Binding) string {
	if keys := b.Keys(); len(keys) > 0 {
		return plainKey(keys[0])
	}
	return noKeyLabel
}

// pressText is "press M", or where to go when the shortcut has no key.
func pressText(b key.Binding) string {
	if len(b.Keys()) == 0 {
		return "use the command palette"
	}
	return "press " + keyText(b)
}

// hintKey is a binding's first key as footers write it: ^s, shift+k, alt+m. It
// is "" when there is no key, and footers leave such hints out.
func hintKey(b key.Binding) string {
	keys := b.Keys()
	if len(keys) == 0 {
		return ""
	}
	if isSequence(keys[0]) {
		return prettyKey(keys[0])
	}
	k := plainKey(keys[0])
	if rest, ok := strings.CutPrefix(k, "ctrl+"); ok && len(rest) == 1 {
		return "^" + rest
	}
	mods, base := "", k
	if at := strings.LastIndex(k, "+"); at > 0 && at < len(k)-1 {
		mods, base = k[:at+1], k[at+1:]
	}
	if r, size := utf8.DecodeRuneInString(base); size == len(base) && unicode.IsUpper(r) {
		return mods + "shift+" + strings.ToLower(base)
	}
	return k
}

// hintKeys joins the keys of two related shortcuts, as "shift+j/k".
func hintKeys(a, b key.Binding) string {
	x, y := hintKey(a), hintKey(b)
	switch {
	case x == "" || y == "":
		return x + y
	case strings.HasPrefix(x, "shift+") && strings.HasPrefix(y, "shift+"):
		return x + "/" + strings.TrimPrefix(y, "shift+")
	}
	return x + "/" + y
}

// paletteKey is the command palette's key where text is typed.
func paletteKey(keys KeyMap) string {
	for _, k := range keys.Command.Keys() {
		if !printableKey(k) {
			return k
		}
	}
	return ""
}

// dropKeylessHints removes "no key archive" pairs from a hint line.
func dropKeylessHints(hint string) string {
	if !strings.Contains(hint, noKeyLabel) {
		return hint
	}
	return strings.Join(slices.DeleteFunc(strings.Split(hint, "  "), func(part string) bool {
		return strings.Contains(part, noKeyLabel)
	}), "  ")
}

// sentence capitalizes the first letter.
func sentence(s string) string { return strings.ToUpper(s[:1]) + s[1:] }

// inParens is a key in brackets after some text, or nothing without one.
func inParens(gap string, b key.Binding) string {
	if len(b.Keys()) == 0 {
		return ""
	}
	return gap + "(" + keyText(b) + ")"
}

func withKey(b key.Binding) string {
	if len(b.Keys()) == 0 {
		return ""
	}
	return " with " + keyText(b)
}

func enterOr(b key.Binding) string {
	if len(b.Keys()) == 0 {
		return "Enter"
	}
	return "Enter or " + keyText(b)
}

func htmlSignatureHint() string {
	hint := "Optional .html file for the HTML part"
	if key := keyText(shownKeys.AttachFile); key != noKeyLabel {
		hint += " · " + key + " browses"
	}
	return hint
}

func undoHint(keys KeyMap, gap string) string {
	if len(keys.Undo.Keys()) == 0 {
		return ""
	}
	return gap + keyText(keys.Undo) + " undo"
}

func outboxHint(keys KeyMap) string {
	if len(keys.Outbox.Keys()) == 0 {
		return ""
	}
	return " · " + keyText(keys.Outbox) + " opens Outbox"
}

func turnsOff(b key.Binding, what string) string {
	if len(b.Keys()) == 0 {
		return ""
	}
	return " (" + keyText(b) + " turns " + what + " off)"
}

// accountSteps says how to reach the form of the selected account.
func accountSteps() string {
	if len(shownKeys.Edit.Keys()) == 0 {
		return sentence(pressText(shownKeys.AccountManager))
	}
	return sentence(pressText(shownKeys.AccountManager)) + ", then " + keyText(shownKeys.Edit)
}

func paletteHintKey() string {
	k := paletteKey(shownKeys)
	if k == "" {
		return ""
	}
	return hintKey(key.NewBinding(key.WithKeys(k)))
}

// toggleKey is the key of a compose toggle. The ⌥ form matches the Find pills;
// plain themes spell it out.
func toggleKey(b key.Binding, chrome managerChrome) string {
	k := hintKey(b)
	if rest, ok := strings.CutPrefix(k, "alt+"); ok && !chrome.plainUI && !strings.HasPrefix(rest, "shift+") {
		return "⌥" + rest
	}
	return k
}

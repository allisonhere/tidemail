package ui

import (
	"slices"
	"strings"
)

// A keymap is a ready-made set of keys over the defaults. config.toml names the
// one in use; the user's own [keys] go on top of it.
type keymap struct {
	id, label, hint string
	keys            []keymapEntry
}

type keymapEntry struct {
	id   string // the shortcut's name
	keys []string
}

// keymaps are what Settings → Keyboard offers. The first is the default.
var keymaps = []keymap{
	{label: "Standard", hint: "TideMail's own shortcuts."},
	{
		// Suggested in #335.
		id: "vim", label: "Vim style",
		hint: "gg top, G bottom, gi Inbox, and 8 more. Press g in the main window to see them.",
		keys: []keymapEntry{
			{"GoTop", []string{"home", "g g"}}, {"GoBottom", []string{"end", "G"}},
			{"GoFolders", []string{"g f"}}, {"GoMessages", []string{"g l"}}, {"GoReader", []string{"g m"}},
			{"GoInbox", []string{"g i"}}, {"GoUnified", []string{"g u"}}, {"GoWaiting", []string{"g w"}}, {"GoTrash", []string{"g d"}},
			{"GoFolder", []string{"g t"}}, {"ToggleThreads", []string{"g r"}},
		},
	},
}

// keymapIndex finds a keymap by id. An unknown one is the standard one.
func keymapIndex(id string) (int, bool) {
	i := slices.IndexFunc(keymaps, func(k keymap) bool { return k.id == id })
	return max(i, 0), i >= 0
}

// keymapShortcuts is the table with a keymap's keys as the defaults.
func keymapShortcuts(k keymap) []shortcut {
	list := cloneShortcuts(defaultShortcuts)
	for _, entry := range k.keys {
		for i := range list {
			if list[i].id == entry.id {
				list[i].def, list[i].keys = entry.keys, slices.Clone(entry.keys)
			}
		}
	}
	return list
}

// leftOut names the shortcuts that gave a key up to one of the user's own.
func leftOut(list []shortcut) string {
	var parts []string
	for _, s := range list {
		if len(s.left) > 0 {
			parts = append(parts, s.name+" ("+keyList(s.left, ", ")+")")
		}
	}
	return strings.Join(parts, ", ")
}

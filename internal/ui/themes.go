package ui

import (
	"slices"

	"github.com/allisonhere/tideui"
	"github.com/charmbracelet/lipgloss"
)

// Theme is an alias for tideui.Theme. TideMail's UI is a fork of the shared
// tideui toolkit; aliasing the type (rather than redeclaring an identical
// struct) keeps the two from silently drifting and lets TideMail hand its
// themes straight to any tideui API. The field set is identical: the twelve
// core colors, the Family and Variant labels, and the optional Success,
// Warning, Link, Quote, Match, Tag and Cursor roles.
type Theme = tideui.Theme

// Most palettes come from tideui (see docs/themes.md). TideMail adds Flatland
// and uses its own copies of VT52 and VT100 with dimmer focus/selection accents.
var CatppuccinMocha = tideui.CatppuccinMocha

// retroAccent returns t with its focus, selection and modal-border accent
// replaced by a dimmer one.
func retroAccent(t Theme, accent string) Theme {
	t.BorderFocus = lipgloss.Color(accent)
	t.Selected = lipgloss.Color(accent)
	t.OverlayBorder = lipgloss.Color(accent)
	return t
}

var (
	// VT100: accent dimmed from tideui's #00ff00 so the focused-pane border
	// clears TideMail's 7:1 contrast floor.
	VT100 = retroAccent(tideui.VT100, "#116611")
	// VT52: accent dimmed from tideui's #ffb020 for the same reason.
	VT52 = retroBlack(retroAccent(tideui.VT52, "#664400"))
)

// retroBlack makes the theme's page background pure black, as VT100's is.
// tideui's VT52 uses a charcoal #14110d that reads as grey next to it.
func retroBlack(t Theme) Theme {
	t.Bg = "#000000"
	return t
}

// flatland adapts the Flatland Dark color scheme to TideMail's color roles.
// TideMail supplies its standard alert colors when registering it.
var flatland = Theme{
	Name:          "flatland",
	Family:        "Flatland",
	Variant:       "Dark",
	Bg:            "#26292c",
	Fg:            "#f8f8f8",
	Border:        "#2e3235",
	BorderFocus:   "#72aaca",
	Selected:      "#3c3f42",
	Unread:        "#b9d977",
	Dimmed:        "#798188",
	StatusBar:     "#2e303a",
	StatusFg:      "#f8f8f8",
	Overlay:       "#353a3d",
	OverlayBorder: "#72aaca",
	Link:          "#cfe2f2",
	Quote:         "#afc4db",
	Match:         "#f6f080",
	Tag:           "#dc8cc3",
	Cursor:        "#bbbcbd",
}

// BuiltinThemes extends tideui's collection and replaces its retro variants
// with TideMail's own.
var BuiltinThemes = func() []Theme {
	themes := append(slices.Clone(tideui.BuiltinThemes), flatland)
	for i, t := range themes {
		switch t.Name {
		case ThemeNameVT100:
			themes[i] = VT100
		case ThemeNameVT52:
			themes[i] = VT52
		default:
			themes[i] = withAlertColors(t)
		}
	}
	return themes
}()

func ThemeByName(name string) (Theme, int) {
	if isMatchOmarchy(name) {
		return omarchyPlaceholderTheme, omarchyIndex
	}
	for i, t := range BuiltinThemes {
		if t.Name == name {
			return t, i
		}
	}
	return BuiltinThemes[0], 0
}

// PickableThemes is BuiltinThemes plus the runtime-resolved "match-omarchy"
// pseudo-theme. The theme pickers (Settings screen and the T overlay) iterate
// this; contrast tests keep iterating BuiltinThemes only.
func PickableThemes() []Theme {
	out := make([]Theme, 0, len(BuiltinThemes)+1)
	out = append(out, BuiltinThemes...)
	out = append(out, omarchyPlaceholderTheme)
	return out
}

// pickableThemeNameAt returns the theme name at idx into PickableThemes(),
// clamping an out-of-range index to the first theme.
func pickableThemeNameAt(idx int) string {
	pt := PickableThemes()
	if idx < 0 || idx >= len(pt) {
		idx = 0
	}
	return pt[idx].Name
}

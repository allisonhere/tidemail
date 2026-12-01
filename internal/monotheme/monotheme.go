// Package monotheme holds the fixed palettes of the Omarchy Mono theme family.
//
// They live in their own small package so that TideMail's interface and the
// Theme Studio plugin read one definition: the plugin lists the variants as
// built-in starting points without importing the interface package.
package monotheme

// Family is the picker family the variants are grouped under.
const Family = "Omarchy Mono"

// Names of the variants, as written in config.toml.
const (
	Noir     = "omarchy-noir"
	Graphite = "omarchy-graphite"
	Paper    = "omarchy-paper"
)

// Palette is one variant's core colors, all neutral #rrggbb grays. The roles
// that follow from the ramp (success, warning, link and so on) are derived by
// the interface from these.
type Palette struct {
	Name, Variant string

	Background, Foreground, Accent string
	Border, BorderFocus, Selected  string
	Muted, Surface, Unread         string
}

// Label is the name a picker shows: "Omarchy Mono Noir".
func (p Palette) Label() string { return Family + " " + p.Variant }

// Variants are the three fixed palettes. They are the design targets, adjusted
// only where TideMail's contrast floors require it: Graphite's selection is
// #666666 (not #555555) to clear the 3:1 selected-row floor, and the Graphite
// and Paper surfaces step slightly further from the background to clear the
// 1.2:1 surface separation the Omarchy and custom pipelines enforce.
var Variants = []Palette{
	{
		Name: Noir, Variant: "Noir",
		Background: "#080808", Foreground: "#ededed", Accent: "#ffffff",
		Border: "#606060", BorderFocus: "#ffffff", Selected: "#eeeeee",
		Muted: "#999999", Surface: "#202020", Unread: "#ffffff",
	},
	{
		Name: Graphite, Variant: "Graphite",
		Background: "#181818", Foreground: "#dddddd", Accent: "#e0e0e0",
		Border: "#707070", BorderFocus: "#d4d4d4", Selected: "#666666",
		Muted: "#a0a0a0", Surface: "#282828", Unread: "#f5f5f5",
	},
	{
		Name: Paper, Variant: "Paper",
		Background: "#f5f5f5", Foreground: "#151515", Accent: "#222222",
		Border: "#888888", BorderFocus: "#222222", Selected: "#222222",
		Muted: "#626262", Surface: "#e0e0e0", Unread: "#000000",
	},
}

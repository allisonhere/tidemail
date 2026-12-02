package monotheme

import (
	"regexp"
	"testing"
)

var hexGray = regexp.MustCompile(`^#[0-9a-f]{6}$`)

func neutral(c string) bool {
	return hexGray.MatchString(c) && c[1:3] == c[3:5] && c[3:5] == c[5:7]
}

// Every color of every variant is a lower-case neutral gray, so isMonochromeTheme
// in the interface classifies the family without a name list.
func TestVariantsAreNeutralGraysWithUniqueNames(t *testing.T) {
	if len(Variants) != 3 {
		t.Fatalf("%d variants, want Noir, Graphite and Paper", len(Variants))
	}
	names := map[string]bool{}
	for _, p := range Variants {
		if names[p.Name] {
			t.Errorf("duplicate name %q", p.Name)
		}
		names[p.Name] = true
		for what, c := range map[string]string{
			"background": p.Background, "foreground": p.Foreground, "accent": p.Accent,
			"border": p.Border, "focus border": p.BorderFocus, "selected": p.Selected,
			"muted": p.Muted, "surface": p.Surface, "unread": p.Unread,
		} {
			if !neutral(c) {
				t.Errorf("%s %s = %q is not a lower-case neutral gray", p.Name, what, c)
			}
		}
		if p.Label() != "Omarchy Mono "+p.Variant {
			t.Errorf("label %q", p.Label())
		}
	}
	for _, want := range []string{Noir, Graphite, Paper} {
		if !names[want] {
			t.Errorf("missing variant %q", want)
		}
	}
}

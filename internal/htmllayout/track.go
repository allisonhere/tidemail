package htmllayout

import (
	"slices"
	"strings"
)

// track is a table row that draws a line through one short thing: a step of a
// delivery tracker, or a divider with a word in it.
type track struct {
	middle *box
	// dot replaces a middle that is only a small icon on a colored disc, which
	// is too small to make out in a cell or two.
	dot         bool
	color       Color // of the dot
	left, right []strip
}

// strip is a part of the line. One that isn't drawn still takes its share, as
// before the first step and after the last.
type strip struct {
	drawn bool
	color Color
}

// maxIconPx is the widest image that is drawn as a dot on a track.
const maxIconPx = 32

func newTrack(x *box, g *grid) (track, bool) {
	var t track
	if x.data || len(g.captions) > 0 || len(g.rows) != 1 {
		return t, false
	}
	drawn := false
	for _, c := range g.rows[0] {
		var s strip
		switch {
		case onlyRules(c.box):
			s = strip{true, ruleColor(c.box, Color{})}
			drawn = true
		case hasContent(c.box):
			if t.middle != nil || !singleLine(c.box) && !containsImage(c.box) {
				return t, false
			}
			t.middle = c.box
			continue
		case c.share < 0.25:
			continue // a spacer
		}
		if t.middle == nil {
			t.left = append(t.left, s)
		} else {
			t.right = append(t.right, s)
		}
	}
	if t.middle == nil || !drawn {
		return t, false
	}
	t.color, t.dot = iconDisc(t.middle)
	return t, true
}

// onlyRules reports a box that shows nothing but rules.
func onlyRules(x *box) bool {
	found := false
	var walk func(*box) bool
	walk = func(x *box) bool {
		if x.kind == kindRule {
			found = true
			return true
		}
		if x.kind == kindImage || x.kind == kindText && hasContent(x) {
			return false
		}
		for _, c := range x.children {
			if !walk(c) {
				return false
			}
		}
		return true
	}
	return walk(x) && found
}

// ruleColor is the background painted on the first rule or closest around it.
func ruleColor(x *box, around Color) Color {
	if x.fill.Set {
		around = x.fill
	}
	if x.kind == kindRule {
		return around
	}
	for _, c := range x.children {
		if onlyRules(c) {
			return ruleColor(c, around)
		}
	}
	return around
}

// iconDisc reports a box that holds only a small image on a background, and
// that background if it is a color.
func iconDisc(x *box) (Color, bool) {
	var color Color
	painted := false
	for {
		if x.fill.Set || x.clear {
			color, painted = x.fill, true
		}
		if x.kind == kindImage {
			return color, painted && x.widthPx > 0 && x.widthPx <= maxIconPx
		}
		var only *box
		for _, c := range x.children {
			if !hasContent(c) {
				continue
			}
			if only != nil {
				return Color{}, false
			}
			only = c
		}
		if only == nil {
			return Color{}, false
		}
		x = only
	}
}

func (l *layouter) measureTrack(t track) (lo, hi int) {
	lo, hi = 1, 1
	if !t.dot {
		lo, hi = l.measure(t.middle)
	}
	strips := len(t.left) + len(t.right)
	return lo + 2*strips, max(lo, hi) + 4*strips
}

// track draws the row across width, or reports that it doesn't fit.
func (l *layouter) track(t track, width int, out *output) bool {
	strips := len(t.left) + len(t.right)
	middle := l.child(out, width)
	used := 1
	padLeft, padRight := 0, 0 // between the words and the line
	if t.dot {
		dot := "○"
		switch {
		case l.opts.Plain && t.color.Set:
			dot = "*"
		case l.opts.Plain:
			dot = "o"
		case t.color.Set:
			dot = "●"
		}
		middle.add(Line{{Text: dot, Style: Style{FG: t.color, Muted: !t.color.Set}}})
	} else {
		_, hi := l.measure(t.middle)
		padLeft, padRight = min(len(t.left), 1), min(len(t.right), 1)
		if used = padLeft + hi + padRight; used+2*strips > width {
			return false
		}
		middle.width = hi
		l.block(t.middle, hi, middle)
	}
	free := width - used
	if free < 2*strips || len(middle.lines) == 0 {
		return false
	}
	// Equal strips, with an odd cell going to the last.
	draw := func(strips []strip, free int) (line Line, w int) {
		for i, s := range strips {
			n := free / (len(strips) - i)
			free -= n
			w += n
			if s.drawn {
				line = append(line, trackLine(s.color, n, l.opts.Plain))
			} else {
				line = append(line, Span{Text: strings.Repeat(" ", n)})
			}
		}
		return line, w
	}
	before := free * len(t.left) / strips
	left, indent := draw(t.left, before)
	right, _ := draw(t.right, free-before)
	blank := func(n int) Span { return Span{Text: strings.Repeat(" ", n)} }
	for i, line := range middle.lines {
		if i != (len(middle.lines)-1)/2 {
			middle.lines[i] = append(Line{blank(indent + padLeft)}, line...)
			continue
		}
		row := slices.Concat(left, Line{blank(padLeft)}, line, Line{blank(max(0, used-padLeft-lineWidth(line)))})
		middle.lines[i] = append(row, right...)
	}
	for i := range middle.images {
		middle.images[i].Col += indent + padLeft
	}
	middle.lead, middle.pending = sepNone, sepNone
	out.append(middle, nil, 0)
	return true
}

// trackLine draws colored strips heavier, so progress shows without color.
func trackLine(c Color, width int, plain bool) Span {
	char := "─"
	switch {
	case plain && c.Set:
		char = "="
	case plain:
		char = "-"
	case c.Set:
		char = "━"
	}
	return Span{Text: strings.Repeat(char, width), Style: Style{FG: c, Muted: !c.Set, track: true}}
}

package htmllayout

import (
	"cmp"
	"slices"
	"strconv"
	"strings"

	"github.com/andybalholm/cascadia"
	"golang.org/x/net/html"
)

const (
	// maxStylesheetBytes bounds how much CSS one message can make us read.
	maxStylesheetBytes = 512 << 10
	// viewportPx is the screen width media queries are answered for: a desktop
	// reading pane, so a newsletter's phone rules stay off.
	viewportPx = 800
)

// Decls maps lower-case CSS property names to values. Shorthands that matter
// here (background, padding, margin, border, font) are expanded.
type Decls map[string]string

type declaration struct {
	name, value string
	important   bool
}

type styleRule struct {
	sel   cascadia.Sel
	order int
	decls []declaration
}

// Cascade resolves the document's <style> blocks and style attributes for every
// element that has any declaration keep accepts. Precedence follows CSS: normal
// rules by specificity and order, then the style attribute, then the same again
// for !important.
func Cascade(root *html.Node, keep func(property string) bool) map[*html.Node]Decls {
	index := newRuleIndex(stylesheetRules(root, keep))
	out := make(map[*html.Node]Decls)
	var walk func(*html.Node)
	walk = func(n *html.Node) {
		if n.Type == html.ElementNode {
			if d := index.resolve(n, keep); len(d) > 0 {
				out[n] = d
			}
		}
		for c := n.FirstChild; c != nil; c = c.NextSibling {
			walk(c)
		}
	}
	walk(root)
	return out
}

// ruleIndex buckets rules by the last simple selector they require, so an
// element is only tested against rules that could match it.
type ruleIndex struct {
	byID, byClass, byTag map[string][]*styleRule
	rest                 []*styleRule
}

func newRuleIndex(rules []*styleRule) *ruleIndex {
	ix := &ruleIndex{byID: map[string][]*styleRule{}, byClass: map[string][]*styleRule{}, byTag: map[string][]*styleRule{}}
	for _, r := range rules {
		kind, key := selectorKey(r.sel.String())
		switch kind {
		case '#':
			ix.byID[key] = append(ix.byID[key], r)
		case '.':
			ix.byClass[key] = append(ix.byClass[key], r)
		case 't':
			ix.byTag[key] = append(ix.byTag[key], r)
		default:
			ix.rest = append(ix.rest, r)
		}
	}
	return ix
}

// selectorKey reads the id, class or tag the selector's last compound needs.
// Anything it is not sure about returns kind 0, which means "test every element".
func selectorKey(sel string) (kind byte, key string) {
	if strings.ContainsAny(sel, `[]():\"'`) {
		return 0, ""
	}
	last := sel[strings.LastIndexAny(sel, " >+~")+1:]
	if i := strings.IndexByte(last, '#'); i >= 0 {
		id, _, _ := strings.Cut(last[i+1:], ".")
		return '#', id
	}
	if i := strings.LastIndexByte(last, '.'); i >= 0 {
		return '.', last[i+1:]
	}
	if last == "" || last == "*" {
		return 0, ""
	}
	return 't', strings.ToLower(last)
}

func (ix *ruleIndex) resolve(n *html.Node, keep func(string) bool) Decls {
	var matched []*styleRule
	test := func(rules []*styleRule) {
		for _, r := range rules {
			if r.sel.Match(n) {
				matched = append(matched, r)
			}
		}
	}
	var inline []declaration
	test(ix.rest)
	test(ix.byTag[n.Data])
	for _, a := range n.Attr {
		switch a.Key {
		case "id":
			test(ix.byID[a.Val])
		case "class":
			seen := strings.Fields(a.Val)
			for i, class := range seen {
				if !slices.Contains(seen[:i], class) {
					test(ix.byClass[class])
				}
			}
		case "style":
			inline = parseDeclarations(a.Val, keep)
		}
	}
	if len(matched) == 0 && len(inline) == 0 {
		return nil
	}
	slices.SortFunc(matched, func(a, b *styleRule) int {
		sa, sb := a.sel.Specificity(), b.sel.Specificity()
		for i := range sa {
			if c := cmp.Compare(sa[i], sb[i]); c != 0 {
				return c
			}
		}
		return cmp.Compare(a.order, b.order)
	})
	d := Decls{}
	apply := func(decls []declaration, important bool) {
		for _, x := range decls {
			if x.important == important {
				d[x.name] = x.value
			}
		}
	}
	for _, important := range []bool{false, true} {
		for _, r := range matched {
			apply(r.decls, important)
		}
		apply(inline, important)
	}
	return d
}

func stylesheetRules(root *html.Node, keep func(string) bool) []*styleRule {
	var css strings.Builder
	var walk func(*html.Node)
	walk = func(n *html.Node) {
		if n.Type == html.ElementNode && n.Data == "style" {
			for c := n.FirstChild; c != nil; c = c.NextSibling {
				if c.Type == html.TextNode && css.Len()+len(c.Data) <= maxStylesheetBytes {
					css.WriteString(c.Data)
					css.WriteByte('\n')
				}
			}
			return
		}
		for c := n.FirstChild; c != nil; c = c.NextSibling {
			walk(c)
		}
	}
	walk(root)
	var rules []*styleRule
	parseStylesheet(stripComments(css.String()), keep, &rules, 0)
	return rules
}

func stripComments(css string) string {
	css = strings.NewReplacer("<!--", " ", "-->", " ").Replace(css)
	var b strings.Builder
	for {
		before, after, found := strings.Cut(css, "/*")
		b.WriteString(before)
		if !found {
			return b.String()
		}
		if _, css, found = strings.Cut(after, "*/"); !found {
			return b.String()
		}
		b.WriteByte(' ')
	}
}

func parseStylesheet(css string, keep func(string) bool, rules *[]*styleRule, depth int) {
	for {
		css = strings.TrimLeft(css, " \t\r\n\f;}")
		if css == "" {
			return
		}
		open := strings.IndexByte(css, '{')
		if css[0] == '@' {
			if semi := strings.IndexByte(css, ';'); semi >= 0 && (open < 0 || semi < open) {
				css = css[semi+1:] // @import, @charset
				continue
			}
		}
		if open < 0 {
			return
		}
		prelude := strings.TrimSpace(css[:open])
		body, rest := cutBlock(css[open+1:])
		css = rest
		if prelude != "" && prelude[0] == '@' {
			if query, ok := cutPrefixFold(prelude, "@media"); ok && depth < 4 && mediaApplies(query) {
				parseStylesheet(body, keep, rules, depth+1)
			}
			continue
		}
		decls := parseDeclarations(body, keep)
		if len(decls) == 0 {
			continue
		}
		group, err := cascadia.ParseGroup(prelude)
		if err != nil {
			// One selector we don't know (":hover", "u + #body") must not
			// lose the others in its list.
			group = nil
			for _, s := range strings.Split(prelude, ",") {
				if sel, err := cascadia.Parse(strings.TrimSpace(s)); err == nil {
					group = append(group, sel)
				}
			}
		}
		for _, sel := range group {
			if sel.PseudoElement() == "" {
				*rules = append(*rules, &styleRule{sel: sel, order: len(*rules), decls: decls})
			}
		}
	}
}

// cutBlock splits css after the brace that closes an already open block.
func cutBlock(css string) (body, rest string) {
	depth := 1
	for i := range len(css) {
		switch css[i] {
		case '{':
			depth++
		case '}':
			if depth--; depth == 0 {
				return css[:i], css[i+1:]
			}
		}
	}
	return css, ""
}

func cutPrefixFold(s, prefix string) (string, bool) {
	if len(s) < len(prefix) || !strings.EqualFold(s[:len(prefix)], prefix) {
		return s, false
	}
	return s[len(prefix):], true
}

// mediaApplies answers a media query list for a desktop screen. A feature other
// than the width (dark mode, resolution, a vendor hack) counts as not matching.
func mediaApplies(list string) bool {
	for _, query := range strings.Split(strings.ToLower(list), ",") {
		applies := strings.TrimSpace(query) != ""
		for _, part := range strings.Split(query, " and ") {
			switch part = strings.TrimSpace(part); part {
			case "all", "screen", "only screen", "only all", "":
				continue
			}
			name, value, ok := strings.Cut(strings.Trim(part, "() "), ":")
			px, isPx := lengthPx(value)
			switch {
			case ok && isPx && strings.TrimSpace(name) == "min-width":
				applies = applies && viewportPx >= px
			case ok && isPx && strings.TrimSpace(name) == "max-width":
				applies = applies && viewportPx <= px
			default:
				applies = false
			}
		}
		if applies {
			return true
		}
	}
	return false
}

func parseDeclarations(raw string, keep func(string) bool) []declaration {
	var out []declaration
	for _, part := range strings.Split(raw, ";") {
		name, value, ok := strings.Cut(part, ":")
		if !ok {
			continue
		}
		name = strings.ToLower(strings.TrimSpace(name))
		value = strings.ToLower(strings.TrimSpace(value))
		important := false
		if i := strings.LastIndexByte(value, '!'); i >= 0 && strings.TrimSpace(value[i+1:]) == "important" {
			value, important = strings.TrimSpace(value[:i]), true
		}
		if name == "" || value == "" {
			continue
		}
		expandShorthand(name, value, func(name, value string) {
			if keep(name) {
				out = append(out, declaration{name, value, important})
			}
		})
	}
	return out
}

func expandShorthand(name, value string, emit func(name, value string)) {
	switch name {
	case "background":
		for _, f := range cssFields(value) {
			if _, ok := ParseColor(f); ok || f == "transparent" || f == "none" {
				emit("background-color", f)
				return
			}
		}
	case "padding", "margin":
		f := cssFields(value)
		if len(f) == 0 {
			return
		}
		side := func(i int) string {
			for i >= len(f) {
				i -= 2
			}
			return f[max(i, 0)]
		}
		for i, edge := range []string{"-top", "-right", "-bottom", "-left"} {
			emit(name+edge, side(i))
		}
	case "border":
		emit("border-top", value)
		emit("border-bottom", value)
		emit("border-left", value)
	case "font":
		for _, f := range cssFields(value) {
			size, _, _ := strings.Cut(f, "/")
			switch {
			case f == "bold" || f == "bolder" || len(f) == 3 && strings.HasSuffix(f, "00"):
				emit("font-weight", f)
			case f == "italic" || f == "oblique":
				emit("font-style", f)
			default:
				if _, ok := lengthPx(size); ok {
					emit("font-size", size)
				}
			}
		}
	default:
		emit(name, value)
	}
}

// cssFields splits a value on spaces outside parentheses.
func cssFields(value string) []string {
	depth := 0
	return strings.FieldsFunc(value, func(r rune) bool {
		switch r {
		case '(':
			depth++
		case ')':
			depth--
		}
		return depth == 0 && (r == ' ' || r == '\t' || r == '\n' || r == '\r')
	})
}

// lengthPx reads an absolute CSS length, or a bare number as HTML attributes
// write it, in pixels. Relative units have no meaning here.
func lengthPx(value string) (float64, bool) {
	value = strings.TrimSpace(value)
	scale := 1.0
	for unit, s := range map[string]float64{"px": 1, "pt": 4.0 / 3, "em": 16, "rem": 16} {
		if v, ok := strings.CutSuffix(value, unit); ok && (unit != "em" || !strings.HasSuffix(value, "rem")) {
			value, scale = v, s
			break
		}
	}
	n, err := strconv.ParseFloat(strings.TrimSpace(value), 64)
	return n * scale, err == nil
}

// Color is an sRGB color; the zero value means none was set.
type Color struct {
	R, G, B uint8
	Set     bool
}

var namedColors = map[string]uint32{
	"black": 0x000000, "silver": 0xc0c0c0, "gray": 0x808080, "grey": 0x808080, "white": 0xffffff,
	"maroon": 0x800000, "red": 0xff0000, "purple": 0x800080, "fuchsia": 0xff00ff, "magenta": 0xff00ff,
	"green": 0x008000, "lime": 0x00ff00, "olive": 0x808000, "yellow": 0xffff00, "navy": 0x000080,
	"blue": 0x0000ff, "teal": 0x008080, "aqua": 0x00ffff, "cyan": 0x00ffff, "orange": 0xffa500,
	"pink": 0xffc0cb, "brown": 0xa52a2a, "gold": 0xffd700, "crimson": 0xdc143c, "tomato": 0xff6347,
	"coral": 0xff7f50, "salmon": 0xfa8072, "indigo": 0x4b0082, "violet": 0xee82ee, "darkblue": 0x00008b,
	"darkred": 0x8b0000, "darkgreen": 0x006400, "darkorange": 0xff8c00, "royalblue": 0x4169e1,
	"steelblue": 0x4682b4, "dodgerblue": 0x1e90ff, "whitesmoke": 0xf5f5f5, "lightgray": 0xd3d3d3,
	"lightgrey": 0xd3d3d3, "darkgray": 0xa9a9a9, "darkgrey": 0xa9a9a9, "dimgray": 0x696969, "dimgrey": 0x696969,
}

// ParseColor reads a hex, rgb(), rgba() or common named color. A color that is
// mostly transparent is reported as not a color.
func ParseColor(v string) (Color, bool) {
	v = strings.ToLower(strings.TrimSpace(v))
	if n, ok := namedColors[v]; ok {
		return Color{uint8(n >> 16), uint8(n >> 8), uint8(n), true}, true
	}
	if h, ok := strings.CutPrefix(v, "#"); ok {
		if len(h) == 3 || len(h) == 4 {
			h = string([]byte{h[0], h[0], h[1], h[1], h[2], h[2]})
		}
		if len(h) != 6 && len(h) != 8 {
			return Color{}, false
		}
		n, err := strconv.ParseUint(h[:6], 16, 32)
		return Color{uint8(n >> 16), uint8(n >> 8), uint8(n), true}, err == nil
	}
	args, ok := strings.CutPrefix(v, "rgb")
	if !ok {
		return Color{}, false
	}
	args = strings.TrimPrefix(args, "a")
	if !strings.HasPrefix(args, "(") || !strings.HasSuffix(args, ")") {
		return Color{}, false
	}
	f := strings.FieldsFunc(args[1:len(args)-1], func(r rune) bool { return r == ',' || r == ' ' || r == '/' })
	if len(f) < 3 {
		return Color{}, false
	}
	var c [3]uint8
	for i := range c {
		pct, isPct := strings.CutSuffix(f[i], "%")
		n, err := strconv.ParseFloat(pct, 64)
		if err != nil {
			return Color{}, false
		}
		if isPct {
			n *= 2.55
		}
		c[i] = uint8(min(255, max(0, n)))
	}
	if len(f) > 3 {
		pct, isPct := strings.CutSuffix(f[3], "%")
		alpha, err := strconv.ParseFloat(pct, 64)
		if isPct {
			alpha /= 100
		}
		if err == nil && alpha < 0.5 {
			return Color{}, false
		}
	}
	return Color{c[0], c[1], c[2], true}, true
}

// satLight returns the color's saturation and lightness, 0 to 1.
func (c Color) satLight() (sat, light float64) {
	hi := float64(max(c.R, c.G, c.B)) / 255
	lo := float64(min(c.R, c.G, c.B)) / 255
	light = (hi + lo) / 2
	if hi == lo {
		return 0, light
	}
	if light > 0.5 {
		return (hi - lo) / (2 - hi - lo), light
	}
	return (hi - lo) / (hi + lo), light
}

// Neutral reports a black, white or gray: a color chosen for the sender's own
// page rather than to stand out.
func (c Color) Neutral() bool {
	sat, light := c.satLight()
	return sat < 0.18 || light > 0.96 || light < 0.06
}

// Lightness returns the color's HSL lightness, 0 to 1.
func (c Color) Lightness() float64 {
	_, light := c.satLight()
	return light
}

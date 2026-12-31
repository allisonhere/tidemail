package htmllayout

import (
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
	// maxStylesheetRules and maxCascadeWork bound the cascade, which tests rules
	// against elements: a few hundred kilobytes of mail can ask for a billion
	// tests. A large newsletter has a thousand rules and needs well under a
	// million units of work (see cost); the limit is about half a second's worth.
	maxStylesheetRules = 20_000
	maxCascadeWork     = 16_000_000
)

// Decls maps lower-case CSS property names to values. Shorthands that matter
// here (background, padding, margin, border, font) are expanded.
type Decls map[string]string

type declaration struct {
	name, value string
	important   bool
}

type styleRule struct {
	sel   *selector
	decls []declaration
}

// Cascade resolves the document's <style> blocks and style attributes for every
// element that has any declaration keep accepts. Precedence follows CSS: normal
// rules by specificity and order, then the style attribute, then the same again
// for !important.
//
// A stylesheet past maxStylesheetRules or maxCascadeWork is ignored as a whole,
// for the whole document, and only style attributes count. Applying the part of
// it that fits could hide text that a later rule shows again. Ignoring all of it
// can only show text the sender meant to hide.
func Cascade(root *html.Node, keep func(property string) bool) map[*html.Node]Decls {
	if rules, ok := stylesheetRules(root, keep); ok {
		if out, ok := newRuleIndex(rules).cascade(root, keep); ok {
			return out
		}
	}
	out, _ := newRuleIndex(nil).cascade(root, keep)
	return out
}

// ruleIndex buckets rules by the last simple selector they require, so an
// element is only tested against rules that could match it.
type ruleIndex struct {
	rules                []*styleRule // in the order they apply
	byID, byClass, byTag map[string][]int
	rest                 []int
	matched              []int // reused by resolve

	work      int // left of maxCascadeWork
	childWork map[*html.Node]int
}

func newRuleIndex(rules []*styleRule) *ruleIndex {
	slices.SortStableFunc(rules, func(a, b *styleRule) int {
		return slices.Compare(a.sel.specificity[:], b.sel.specificity[:])
	})
	ix := &ruleIndex{
		rules: rules, byID: map[string][]int{}, byClass: map[string][]int{}, byTag: map[string][]int{},
		work: maxCascadeWork, childWork: map[*html.Node]int{},
	}
	for i, r := range rules {
		kind, key := selectorKey(r.sel.last)
		switch kind {
		case '#':
			ix.byID[key] = append(ix.byID[key], i)
		case '.':
			ix.byClass[key] = append(ix.byClass[key], i)
		case 't':
			ix.byTag[key] = append(ix.byTag[key], i)
		default:
			ix.rest = append(ix.rest, i)
		}
	}
	return ix
}

// selectorKey reads the id, class or tag that a selector's last compound needs.
// Anything it is not sure about returns kind 0, which means "test every element".
func selectorKey(last string) (kind byte, key string) {
	if i := strings.IndexAny(last, "[:"); i >= 0 {
		last = last[:i] // the rest only narrows it further
	}
	if last == "" || last == "*" || strings.ContainsAny(last, `\|`) {
		return 0, ""
	}
	if i := strings.IndexByte(last, '#'); i >= 0 {
		id := last[i+1:]
		if end := strings.IndexAny(id, ".#"); end >= 0 {
			id = id[:end]
		}
		return '#', id
	}
	if i := strings.LastIndexByte(last, '.'); i >= 0 {
		return '.', last[i+1:]
	}
	return 't', strings.ToLower(last)
}

// cascade resolves every element, or reports false when that takes more work
// than one message may cause.
func (ix *ruleIndex) cascade(root *html.Node, keep func(string) bool) (map[*html.Node]Decls, bool) {
	out := make(map[*html.Node]Decls)
	var walk func(*html.Node)
	walk = func(n *html.Node) {
		if n.Type == html.ElementNode {
			if d := ix.resolve(n, keep); len(d) > 0 {
				out[n] = d
			}
		}
		for c := n.FirstChild; c != nil && ix.work >= 0; c = c.NextSibling {
			walk(c)
		}
	}
	walk(root)
	return out, ix.work >= 0
}

func (ix *ruleIndex) resolve(n *html.Node, keep func(string) bool) Decls {
	matched := ix.matched[:0]
	test := func(rules []int) {
		for _, i := range rules {
			if ix.work < 0 {
				return
			}
			if sel := ix.rules[i].sel; ix.matches(sel, len(sel.parts)-1, n) {
				ix.work -= len(ix.rules[i].decls)
				matched = append(matched, i)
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
			for class := range strings.FieldsSeq(a.Val) {
				test(ix.byClass[class])
			}
		case "style":
			inline = parseDeclarations(a.Val, keep)
		}
	}
	ix.matched = matched
	if ix.work < 0 || len(matched) == 0 && len(inline) == 0 {
		return nil
	}
	slices.Sort(matched)
	matched = slices.Compact(matched) // a class written twice
	d := Decls{}
	apply := func(decls []declaration, important bool) {
		for _, x := range decls {
			if x.important == important {
				d[x.name] = x.value
			}
		}
	}
	for _, important := range []bool{false, true} {
		for _, i := range matched {
			apply(ix.rules[i].decls, important)
		}
		apply(inline, important)
	}
	return d
}

// matches reports whether n matches sel's compounds up to parts[i]. cascadia
// could match a whole selector itself, but one like "a b b b b b b b" takes it
// astronomically many steps in deeply nested mail and it cannot be stopped, so
// the walk between compounds is done, and counted, here.
func (ix *ruleIndex) matches(sel *selector, i int, n *html.Node) bool {
	if n.Type != html.ElementNode {
		ix.work--
		return false
	}
	p := &sel.parts[i]
	ix.work -= ix.cost(p, n)
	if ix.work < 0 || p.sel != nil && !p.sel.Match(n) {
		return false
	}
	for _, group := range p.not {
		for _, not := range group {
			if ix.matches(not, len(not.parts)-1, n) {
				return false
			}
		}
	}
	if i == 0 {
		return true
	}
	switch p.combinator {
	case ' ':
		for a := n.Parent; a != nil && ix.work >= 0; a = a.Parent {
			if ix.matches(sel, i-1, a) {
				return true
			}
		}
	case '>':
		return n.Parent != nil && ix.matches(sel, i-1, n.Parent)
	case '+':
		for c := n.PrevSibling; c != nil && ix.work >= 0; c = c.PrevSibling {
			if c.Type != html.TextNode && c.Type != html.CommentNode {
				return ix.matches(sel, i-1, c)
			}
			ix.work--
		}
	case '~':
		for c := n.PrevSibling; c != nil && ix.work >= 0; c = c.PrevSibling {
			if ix.matches(sel, i-1, c) {
				return true
			}
		}
	}
	return false
}

// cost estimates the work of testing one compound against n: one unit for a
// plain tag, more where the test reads long attributes or counts siblings.
func (ix *ruleIndex) cost(p *compound, n *html.Node) int {
	cost := p.weight
	if p.attributes {
		cost += len(n.Attr) / 8
		for _, a := range n.Attr {
			cost += len(a.Val) / 16
		}
	}
	if p.children {
		cost += ix.childrenCost(n)
		if n.Parent != nil {
			cost += ix.childrenCost(n.Parent)
		}
	}
	return cost
}

func (ix *ruleIndex) childrenCost(n *html.Node) int {
	cost, ok := ix.childWork[n]
	if !ok {
		count, size := 0, 0
		for c := n.FirstChild; c != nil; c = c.NextSibling {
			count++
			if c.Type == html.TextNode {
				size += len(c.Data)
			}
		}
		cost = count/8 + size/256
		ix.childWork[n] = cost
	}
	return cost
}

// selector is one complex selector split at its combinators.
type selector struct {
	parts       []compound
	last        string // source of the last compound
	specificity cascadia.Specificity
}

type compound struct {
	sel         cascadia.Sel  // nil when only :not() is left
	not         [][]*selector // the selectors of each :not()
	specificity cascadia.Specificity
	combinator  byte // between the previous compound and this one
	weight      int
	attributes  bool // reads attributes
	children    bool // reads a list of children or siblings
}

// maxNotDepth bounds :not() inside :not(), each level of which is read again.
const maxNotDepth = 4

// parseCompound reads one compound selector. Pseudo-classes whose cost has no
// useful bound, because they read whole subtrees or every ancestor, are refused.
// No mail depends on them: most clients drop them, and some are not CSS at all.
// The selectors in :not() are taken out, so that ruleIndex counts their work.
func parseCompound(src string, depth int) (compound, bool) {
	c := compound{attributes: strings.ContainsAny(src, ".#[:")}
	var plain strings.Builder // src without its :not()s
	copied := 0
	for i := 0; i < len(src); {
		if src[i] == '[' {
			end := blockEnd(src, i)
			if hasRegexOperator(src[i:end]) {
				return c, false
			}
			i = end
			continue
		}
		if src[i] != ':' {
			i += tokenLen(src[i:])
			continue
		}
		start := i
		i++
		for i < len(src) && (src[i] == '-' || src[i] >= '0' && src[i] <= '9' || src[i]|0x20 >= 'a' && src[i]|0x20 <= 'z') {
			i++
		}
		if i < len(src) && src[i] == '\\' {
			return c, false // a name spelled with escapes hides which one it is
		}
		name := strings.ToLower(src[start+1 : i])
		argStart := i
		if i < len(src) && src[i] == '(' {
			i = blockEnd(src, i)
		}
		switch name {
		case "has", "haschild", "contains", "containsown", "matches", "matchesown", "lang", "enabled", "disabled":
			return c, false
		case "not":
			if i-argStart < 2 || src[i-1] != ')' || depth == maxNotDepth ||
				i < len(src) && strings.IndexByte("#.[:", src[i]) < 0 {
				return c, false
			}
			group, ok := parseSelectors(src[argStart+1:i-1], depth+1)
			if !ok {
				return c, false
			}
			c.not = append(c.not, group)
			plain.WriteString(src[copied:start])
			copied = i
		case "empty":
			c.children = true
		default:
			c.children = c.children || strings.HasSuffix(name, "-child") || strings.HasSuffix(name, "-of-type")
		}
	}
	plain.WriteString(src[copied:])
	rest := plain.String()
	c.weight = 1 + len(rest)/16
	if rest != "" {
		sel, err := cascadia.Parse(rest)
		if err != nil {
			return c, false
		}
		c.sel = sel
		c.specificity = sel.Specificity()
	}
	for _, group := range c.not {
		var most cascadia.Specificity
		for _, sel := range group {
			if most.Less(sel.specificity) {
				most = sel.specificity
			}
		}
		c.specificity = c.specificity.Add(most)
	}
	return c, true
}

// tokenLen returns the length of the escape, quoted string or single byte that
// s starts with.
func tokenLen(s string) int {
	switch s[0] {
	case '\\':
		return 1 + escapeLen(s[1:])
	case '"', '\'':
		for i := 1; i < len(s); {
			if s[i] == s[0] {
				return i + 1
			}
			if s[i] == '\\' {
				i += 1 + escapeLen(s[i+1:])
			} else {
				i++
			}
		}
		return len(s)
	}
	return 1
}

// blockEnd returns the offset after the bracket that closes the one at s[i].
func blockEnd(s string, i int) int {
	depth := 0
	for i < len(s) {
		switch s[i] {
		case '(', '[':
			depth++
		case ')', ']':
			if depth--; depth == 0 {
				return i + 1
			}
		}
		i += tokenLen(s[i:])
	}
	return len(s)
}

// hasRegexOperator reports cascadia's own [name#=pattern] attribute test.
func hasRegexOperator(attribute string) bool {
	for i := 0; i+1 < len(attribute); i += tokenLen(attribute[i:]) {
		if attribute[i] == '#' && attribute[i+1] == '=' {
			return true
		}
	}
	return false
}

// parseSelectors reads a selector list and reports whether all of it was
// understood. A selector we don't know ("u + #body", ":focus-within") must not
// lose the others in a rule's list.
func parseSelectors(list string, depth int) (selectors []*selector, all bool) {
	all = true
	cur, valid := &selector{}, true
	var combinator byte
	start := 0
	endCompound := func(end int) {
		if src := list[start:end]; src != "" && valid {
			var c compound
			c, valid = parseCompound(src, depth)
			c.combinator = combinator
			valid = valid && (combinator == 0) == (len(cur.parts) == 0)
			cur.parts = append(cur.parts, c)
			cur.last = src
			cur.specificity = cur.specificity.Add(c.specificity)
			combinator = 0
		}
	}
	endSelector := func(end int) {
		endCompound(end)
		if valid && len(cur.parts) > 0 && (combinator == 0 || combinator == ' ') {
			selectors = append(selectors, cur)
		} else {
			all = false
		}
		cur, valid, combinator = &selector{}, true, 0
	}
	for i := 0; i < len(list); {
		next := i + tokenLen(list[i:])
		switch c := list[i]; c {
		case '(', '[':
			next = blockEnd(list, i)
		case ',':
			endSelector(i)
			start = next
		case ' ', '\t', '\r', '\n', '\f':
			endCompound(i)
			start = next
			if combinator == 0 && len(cur.parts) > 0 {
				combinator = ' '
			}
		case '>', '+', '~':
			endCompound(i)
			start = next
			valid = valid && (combinator == 0 || combinator == ' ')
			combinator = c
		}
		i = next
	}
	endSelector(len(list))
	return selectors, all
}

// escapeLen returns how much of s, the text after a backslash, belongs to the
// escape: one character, or up to six hex digits and the space that ends them.
func escapeLen(s string) int {
	n := 0
	for n < len(s) && n < 6 && strings.IndexByte("0123456789abcdefABCDEF", s[n]) >= 0 {
		n++
	}
	if n == 0 {
		return min(1, len(s))
	}
	if n < len(s) && strings.IndexByte(" \t\r\n\f", s[n]) >= 0 {
		n++
	}
	return n
}

// stylesheetRules reads the document's <style> blocks, or reports false when
// they hold more rules than one message may use.
func stylesheetRules(root *html.Node, keep func(string) bool) ([]*styleRule, bool) {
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
	return rules, len(rules) <= maxStylesheetRules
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
	for len(*rules) <= maxStylesheetRules {
		css = strings.TrimLeft(css, " \t\r\n\f;}")
		if css == "" {
			return
		}
		if css[0] == '@' {
			if end := strings.IndexAny(css, ";{"); end >= 0 && css[end] == ';' {
				css = css[end+1:] // @import, @charset
				continue
			}
		}
		open := strings.IndexByte(css, '{')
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
		selectors, _ := parseSelectors(prelude, 0)
		for _, sel := range selectors {
			*rules = append(*rules, &styleRule{sel: sel, decls: decls})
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

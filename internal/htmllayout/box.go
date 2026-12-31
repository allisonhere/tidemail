package htmllayout

import (
	"strconv"
	"strings"

	"golang.org/x/net/html"
)

type boxKind int

const (
	kindBlock boxKind = iota
	kindInline
	kindText
	kindBreak
	kindRule
	kindImage
	kindQuote
	kindList
	kindItem
	kindTable
	kindRowGroup
	kindRow
	kindCell
)

// Align is a horizontal alignment.
type Align int

// Alignments.
const (
	AlignLeft Align = iota
	AlignCenter
	AlignRight
)

type box struct {
	kind     boxKind
	style    Style // text style, already inherited
	align    Align
	pre      bool
	block    bool // lays out as a block, itself or through a descendant
	children []*box
	text     string

	// before and after ask for a blank line around the block.
	before, after bool
	// fill is a background worth painting behind the whole block; clear marks
	// a plain background that sits on top of an ancestor's fill.
	fill  Color
	clear bool
	group bool // one story of a newsletter, set off by a rule when stacked

	image  int // index of an <img>
	marker string

	// Tables.
	data      bool // a real table, not page layout
	centered  bool
	span      int // colspan
	rowspan   int
	valign    string
	share     float64 // width as a fraction of the row; 0 when not given
	widthPx   float64
	columnish bool // a block the sender floats beside its siblings

	measured           bool
	minWidth, maxWidth int
}

type inherited struct {
	style    Style
	align    Align
	pre      bool
	tiny     bool // font-size too small to see
	noMarker bool
	depth    int // list nesting
	button   Color
}

type builder struct {
	opts   *Options
	styles map[*html.Node]Decls
	quirks bool
}

// layoutProperties are the declarations the builder reads.
var layoutProperties = map[string]bool{
	"display": true, "visibility": true, "opacity": true, "color": true, "background-color": true,
	"font-weight": true, "font-style": true, "font-size": true, "text-decoration": true, "text-decoration-line": true,
	"text-align": true, "text-transform": true, "white-space": true, "vertical-align": true, "width": true, "max-width": true,
	"height": true, "float": true, "flex-direction": true, "list-style": true, "list-style-type": true, "mso-hide": true,
	"max-height": true, "overflow": true, "padding-top": true, "padding-bottom": true, "padding-left": true,
	"margin-top": true, "margin-bottom": true, "margin-left": true, "margin-right": true,
	"border-top": true, "border-bottom": true, "border-left": true, "font-family": true,
}

// Hidden reports whether resolved declarations hide an element.
func Hidden(d Decls) bool {
	if d["display"] == "none" || d["visibility"] == "hidden" || d["visibility"] == "collapse" ||
		strings.Contains(d["mso-hide"], "all") {
		return true
	}
	if px, ok := lengthPx(d["opacity"]); ok && px == 0 {
		return true
	}
	if px, ok := lengthPx(d["max-height"]); ok && px == 0 && d["overflow"] == "hidden" {
		return true
	}
	return false
}

// HidingProperty reports whether Hidden reads a property.
func HidingProperty(name string) bool {
	switch name {
	case "display", "visibility", "opacity", "mso-hide", "max-height", "overflow":
		return true
	}
	return false
}

func attr(n *html.Node, name string) string {
	for _, a := range n.Attr {
		if a.Key == name {
			return strings.TrimSpace(a.Val)
		}
	}
	return ""
}

func hasAttr(n *html.Node, name string) bool {
	for _, a := range n.Attr {
		if a.Key == name {
			return true
		}
	}
	return false
}

// spaced reports a vertical edge wide enough to read as a gap.
func spaced(d Decls, edge string) bool {
	total := 0.0
	for _, p := range []string{"padding-", "margin-"} {
		if px, ok := lengthPx(d[p+edge]); ok {
			total += px
		}
	}
	return total >= 10
}

func (b *builder) build(n *html.Node, in inherited) *box {
	if n.Type == html.TextNode {
		if in.tiny || n.Data == "" {
			return nil
		}
		text := b.opts.text(n.Data)
		if in.style.upper {
			text = strings.ToUpper(text)
		}
		return &box{kind: kindText, style: in.style, text: text, pre: in.pre}
	}
	if n.Type != html.ElementNode {
		return nil
	}
	d := b.styles[n]
	if Hidden(d) || hasAttr(n, "hidden") {
		return nil
	}

	x := &box{kind: kindInline, align: in.align}
	next := in
	next.button = Color{}
	st := &next.style
	switch n.Data {
	case "head", "script", "style", "title", "meta", "link", "template", "noscript", "svg", "object", "iframe",
		"input", "select", "textarea", "map", "area", "base", "video", "audio", "canvas":
		return nil
	case "br":
		return &box{kind: kindBreak, style: in.style}
	case "hr":
		return &box{kind: kindRule, block: true, before: true, after: true}
	case "img":
		i, err := strconv.Atoi(attr(n, ImageAttr))
		if err != nil {
			return nil
		}
		x := &box{kind: kindImage, image: i, style: in.style, align: in.align}
		b.applyWidth(n, d, x)
		return x
	case "p", "dl", "figure", "fieldset":
		x.kind, x.before, x.after = kindBlock, true, true
	case "div", "center", "section", "article", "header", "footer", "nav", "aside", "main", "body", "html", "form",
		"address", "dd", "dt", "caption", "figcaption", "details", "summary", "legend":
		x.kind = kindBlock
	case "h1", "h2", "h3", "h4", "h5", "h6":
		x.kind, x.before, x.after = kindBlock, true, true
		st.Bold, st.Heading = true, true
	case "pre", "listing", "xmp", "plaintext":
		x.kind, x.before, x.after = kindBlock, true, true
		next.pre = true
	case "blockquote":
		x.kind, x.before, x.after = kindQuote, true, true
		st.Quote = true
	case "ul", "ol", "menu", "dir":
		x.kind = kindList
		x.before, x.after = in.depth == 0, in.depth == 0
		next.depth++
		next.noMarker = false
	case "li":
		x.kind = kindItem
	case "table":
		x.kind = kindTable
		border, _ := strconv.Atoi(attr(n, "border"))
		x.data = border > 0 || b.opts.DataTable != nil && b.opts.DataTable(n)
		if b.quirks {
			next.align = AlignLeft
		}
		a := strings.ToLower(attr(n, "align"))
		x.centered = a == "center" || a == "" && in.align == AlignCenter ||
			d["margin-left"] == "auto" && d["margin-right"] == "auto"
		x.columnish = a == "left" || a == "right"
	case "thead", "tbody", "tfoot":
		x.kind = kindRowGroup
	case "tr":
		x.kind = kindRow
	case "td", "th":
		x.kind = kindCell
		x.span, x.rowspan = spanAttr(n, "colspan"), spanAttr(n, "rowspan")
		x.valign = strings.ToLower(attr(n, "valign"))
		if n.Data == "th" {
			st.Bold = true
		}
	case "b", "strong":
		st.Bold = true
	case "i", "em", "cite", "var", "dfn":
		st.Italic = true
	case "u", "ins":
		st.Underline = true
	case "s", "strike", "del":
		st.Strike = true
	case "code", "kbd", "samp", "tt":
		st.Code = true
	case "a":
		if href := b.opts.link(n); href != "" {
			st.Link = href
		}
	}

	if c, ok := ParseColor(attr(n, "color")); ok && n.Data == "font" {
		st.FG = c
	}
	b.applyDecls(n, d, x, &next, in)
	b.applyWidth(n, d, x)
	if n.Data == "a" && b.isButton(n, d, in) {
		return b.button(n, d, x, next, in)
	}
	bg := backgroundOf(n, d)
	if bg.Set && x.kind != kindInline {
		if fillable(bg) {
			x.fill = bg
			st.OnFill = true
		} else {
			x.clear = true
			st.OnFill = false
		}
		if x.kind == kindCell || x.kind == kindBlock {
			next.button = bg
		}
	}

	for c := n.FirstChild; c != nil; c = c.NextSibling {
		child := b.build(c, next)
		if child == nil {
			continue
		}
		x.children = append(x.children, child)
	}
	x.style, x.align, x.pre = next.style, next.align, next.pre
	x.group = hasAttr(n, GroupAttr)

	// A button drawn by its cell has the cell's color; don't paint it twice.
	if x.fill.Set && onlyButton(x) {
		x.fill = Color{}
	}
	if x.kind == kindInline {
		for _, c := range x.children {
			if c.block {
				x.block = true
			}
		}
	} else {
		x.block = true
	}
	if x.kind == kindList {
		b.numberItems(n, x, in.depth, next.noMarker)
	}
	if x.kind == kindBlock || x.kind == kindCell || x.kind == kindInline && x.block {
		b.edges(n, d, x)
		x.children = columns(x.children)
	}
	return x
}

func spanAttr(n *html.Node, name string) int {
	v, err := strconv.Atoi(attr(n, name))
	if err != nil {
		return 1
	}
	return min(max(v, 1), 64)
}

func backgroundOf(n *html.Node, d Decls) Color {
	if v, ok := d["background-color"]; ok {
		c, _ := ParseColor(v)
		return c
	}
	c, _ := ParseColor(attr(n, "bgcolor"))
	return c
}

// fillable reports a background that carries meaning on any theme. Page whites
// and grays, and pastels meant for black text, are left to the theme.
func fillable(c Color) bool {
	return !c.Neutral() && c.Lightness() <= 0.62
}

func (b *builder) applyDecls(n *html.Node, d Decls, x *box, next *inherited, in inherited) {
	st := &next.style
	switch v := d["display"]; {
	case x.kind == kindInline && (v == "block" || v == "flex" || v == "table"):
		x.kind = kindBlock
	case x.kind == kindBlock && v == "inline":
		x.kind = kindInline
	}
	switch d["float"] {
	case "left", "right":
		x.columnish = true
	}
	if v := d["display"]; v == "inline-block" || v == "table-cell" || v == "inline-table" {
		x.columnish = true
	}
	if c, ok := ParseColor(d["color"]); ok {
		st.FG = c
	}
	switch v := d["font-weight"]; v {
	case "":
	case "bold", "bolder", "600", "700", "800", "900":
		st.Bold = true
	default:
		st.Bold = false
	}
	switch d["font-style"] {
	case "italic", "oblique":
		st.Italic = true
	case "normal":
		st.Italic = false
	}
	deco := d["text-decoration"] + " " + d["text-decoration-line"]
	if strings.Contains(deco, "underline") {
		st.Underline = true
	}
	if strings.Contains(deco, "line-through") {
		st.Strike = true
	}
	if v := d["font-size"]; v != "" {
		if px, ok := lengthPx(v); ok {
			next.tiny = px <= 1
			if x.kind != kindInline || st.Link == "" {
				st.Heading = px >= 22 || st.Heading && px >= 16
			}
		} else {
			next.tiny = strings.HasPrefix(v, "0")
		}
	}
	switch d["text-transform"] {
	case "uppercase":
		st.upper = true
	case "none", "capitalize", "lowercase":
		st.upper = false
	}
	if ws := d["white-space"]; ws == "pre" || ws == "pre-wrap" || ws == "pre-line" || ws == "break-spaces" {
		next.pre = true
	} else if ws == "normal" {
		next.pre = false
	}
	if strings.Contains(d["font-family"], "monospace") && x.kind == kindInline {
		st.Code = true
	}
	if ls := d["list-style-type"] + " " + d["list-style"]; strings.Contains(ls, "none") {
		next.noMarker = true
	}
	if v := d["vertical-align"]; v != "" && x.kind == kindCell {
		x.valign = v
	}

	align := strings.ToLower(attr(n, "align"))
	if n.Data == "table" || n.Data == "img" {
		align = "" // places the element, not its text
	}
	if n.Data == "center" {
		align = "center"
	}
	if v := d["text-align"]; v != "" && v != "inherit" {
		align = v
	}
	switch align {
	case "left", "start", "justify":
		next.align = AlignLeft
	case "center", "-webkit-center", "middle":
		next.align = AlignCenter
	case "right", "end":
		next.align = AlignRight
	}
}

// contentPx is the usual width of an email's content column, which senders'
// pixel widths are fractions of.
const contentPx = 600

func (b *builder) applyWidth(n *html.Node, d Decls, x *box) {
	for _, v := range []string{d["width"], attr(n, "width"), d["max-width"]} {
		if pct, ok := strings.CutSuffix(strings.TrimSpace(v), "%"); ok {
			if f, err := strconv.ParseFloat(strings.TrimSpace(pct), 64); err == nil && f > 0 && f < 100 {
				x.share = f / 100
				return
			}
			continue
		}
		if px, ok := lengthPx(v); ok && px > 0 {
			x.widthPx = px
			return
		}
	}
}

// edges turns the sender's vertical spacing into blank lines, and empty blocks
// with a border into rules.
func (b *builder) edges(n *html.Node, d Decls, x *box) {
	x.before = x.before && d["margin-top"] != "0" && d["margin-top"] != "0px" || spaced(d, "top")
	x.after = x.after || spaced(d, "bottom")
	if x.kind == kindBlock && zeroLength(d["margin-top"]) && zeroLength(d["margin-bottom"]) && !spaced(d, "top") && !spaced(d, "bottom") {
		x.before, x.after = false, false
	}
	if hasContent(x) {
		return
	}
	for _, side := range []string{"border-top", "border-bottom"} {
		if v := d[side]; v != "" && !strings.HasPrefix(v, "0") && !strings.Contains(v, "none") {
			*x = box{kind: kindRule, block: true, before: true, after: true, span: x.span, rowspan: x.rowspan, fill: x.fill, share: x.share}
			return
		}
	}
	for _, v := range []string{d["height"], attr(n, "height"), d["font-size"]} {
		if px, ok := lengthPx(v); ok && px >= 8 {
			x.before = true
		}
	}
}

func zeroLength(v string) bool {
	px, ok := lengthPx(v)
	return ok && px == 0
}

func hasContent(x *box) bool {
	switch x.kind {
	case kindImage, kindRule:
		return true
	case kindText:
		return strings.Trim(x.text, " \t\r\n\u00a0") != ""
	}
	for _, c := range x.children {
		if hasContent(c) {
			return true
		}
	}
	return false
}

func (b *builder) numberItems(n *html.Node, list *box, depth int, noMarker bool) {
	number := 1
	if v, err := strconv.Atoi(attr(n, "start")); err == nil {
		number = v
	}
	bullets := []string{"• ", "◦ ", "▪ "}
	for _, c := range list.children {
		if c.kind != kindItem {
			continue
		}
		switch {
		case noMarker:
		case n.Data == "ol":
			c.marker = strconv.Itoa(number) + ". "
			number++
		default:
			c.marker = bullets[min(depth, len(bullets)-1)]
		}
	}
}

const maxButtonLabel = 60

// isButton reports a link the sender drew as a button: a colored or bordered
// box around a short label, on the link itself or on the cell it fills.
func (b *builder) isButton(n *html.Node, d Decls, in inherited) bool {
	if in.style.Link != "" || in.tiny && lengthOrZero(d["font-size"]) <= 1 || b.opts.link(n) == "" {
		return false
	}
	label := strings.Join(strings.Fields(b.opts.text(nodeText(n))), " ")
	if label == "" || len([]rune(label)) > maxButtonLabel || hasBlockOrImage(n) {
		return false
	}
	if strings.EqualFold(attr(n, "role"), "button") {
		return true
	}
	for _, class := range strings.Fields(strings.ToLower(attr(n, "class"))) {
		if strings.Contains(class, "button") || strings.Contains(class, "btn") || class == "cta" {
			return true
		}
	}
	boxed := d["display"] == "inline-block" || d["display"] == "block" || lengthOrZero(d["padding-top"]) >= 4 ||
		lengthOrZero(d["padding-left"]) >= 8
	bg := backgroundOf(n, d)
	if boxed && bg.Set && bg.Lightness() < 0.93 {
		return true
	}
	if border := d["border-top"]; boxed && border != "" && !strings.HasPrefix(border, "0") && !strings.Contains(border, "none") &&
		d["border-left"] != "" {
		return true
	}
	// The cell carries the color and holds nothing but this link.
	return in.button.Set && in.button.Lightness() < 0.93 && n.Parent != nil &&
		strings.Join(strings.Fields(b.opts.text(nodeText(n.Parent))), " ") == label && (boxed || fillable(in.button))
}

func lengthOrZero(v string) float64 {
	px, _ := lengthPx(v)
	return px
}

func (b *builder) button(n *html.Node, d Decls, x *box, next, in inherited) *box {
	st := next.style
	st.Button, st.Underline, st.Heading, st.Bold = true, false, false, true
	st.BG = backgroundOf(n, d)
	if !st.BG.Set {
		st.BG = in.button
	}
	label := strings.Join(strings.Fields(b.opts.text(nodeText(n))), " ")
	if st.upper {
		label = strings.ToUpper(label)
	}
	return &box{kind: kindText, style: st, align: x.align, text: label}
}

func onlyButton(x *box) bool {
	found := false
	var walk func(*box) bool
	walk = func(x *box) bool {
		if x.kind == kindText {
			if x.style.Button {
				found = true
				return true
			}
			return strings.TrimSpace(x.text) == ""
		}
		if x.kind == kindImage {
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

func nodeText(n *html.Node) string {
	if n.Type == html.TextNode {
		return n.Data
	}
	var sb strings.Builder
	for c := n.FirstChild; c != nil; c = c.NextSibling {
		sb.WriteString(nodeText(c))
	}
	return sb.String()
}

func hasBlockOrImage(n *html.Node) bool {
	for c := n.FirstChild; c != nil; c = c.NextSibling {
		if c.Type == html.ElementNode {
			switch c.Data {
			case "img", "table", "p", "ul", "ol", "blockquote", "h1", "h2", "h3":
				return true
			}
			if hasBlockOrImage(c) {
				return true
			}
		}
	}
	return false
}

// columns turns runs of blocks the sender placed side by side (floated,
// inline-block or left-aligned tables, as responsive templates do) into a row.
func columns(children []*box) []*box {
	var out, run []*box
	total := 0.0
	flush := func() {
		if len(run) < 2 {
			out = append(out, run...)
		} else {
			row := &box{kind: kindRow, block: true}
			for _, c := range run {
				c.columnish = false
				row.children = append(row.children, &box{kind: kindCell, block: true, span: 1, rowspan: 1, valign: "top",
					share: columnShare(c), children: []*box{c}, align: c.align, style: c.style})
			}
			out = append(out, &box{kind: kindTable, block: true, children: []*box{row}})
		}
		run, total = nil, 0
	}
	for _, c := range children {
		if len(run) > 0 && c.kind == kindText && strings.TrimSpace(c.text) == "" {
			continue // whitespace between columns
		}
		share := columnShare(c)
		if !c.columnish || !c.block || share == 0 {
			flush()
			out = append(out, c)
			continue
		}
		if total+share > 1.02 {
			flush()
		}
		run = append(run, c)
		total += share
	}
	flush()
	return out
}

func columnShare(c *box) float64 {
	if c.share > 0 {
		return c.share
	}
	if c.widthPx > 0 && c.widthPx < contentPx*0.85 {
		return c.widthPx / contentPx
	}
	return 0
}

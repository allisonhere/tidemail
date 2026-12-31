// Package htmllayout lays out an email's HTML for a terminal: it resolves the
// sender's CSS, builds a tree of boxes and places text, tables, columns, lists,
// quotes and images in character cells. It knows nothing about themes or escape
// codes; the caller draws the styled lines it returns.
package htmllayout

import (
	"slices"
	"strings"
	"unicode"

	"github.com/charmbracelet/x/ansi"
	"github.com/rivo/uniseg"
	"golang.org/x/net/html"
)

const (
	// ImageAttr carries an <img>'s index in the caller's image list. Images
	// without it are ignored.
	ImageAttr = "data-tidemail-image"
	// GroupAttr marks a story that gets a rule between it and its neighbors.
	GroupAttr = "data-tidemail-group"

	columnGap = 3
	// minColumn is the narrowest a column of prose may get before the columns
	// are stacked instead.
	minColumn = 20
)

// Style is how a run of text looks. Colors are the sender's; the caller decides
// what to do with them on its theme.
type Style struct {
	FG, BG    Color
	Bold      bool
	Italic    bool
	Underline bool
	Strike    bool
	Heading   bool
	Quote     bool
	Code      bool
	Muted     bool   // decoration: rules, bullets, image descriptions
	Button    bool   // the label of a button, drawn over BG
	OnFill    bool   // sits on a background the sender painted
	Link      string // destination

	upper bool
	track bool // a line that joins the one in the next column
}

// Span is text in one style.
type Span struct {
	Text  string
	Style Style
}

// Line is one row of cells.
type Line []Span

// Placement is where an image goes.
type Placement struct {
	Image           int
	Line, Col, Cols int
	Rows            int
}

// Result is a laid-out document. Cells under a placement are blank.
type Result struct {
	Lines  []Line
	Images []Placement
}

// Options connects the layout to its caller. Only Width is required.
type Options struct {
	Width int
	// Plain draws with ASCII and brackets buttons, for output without styling.
	Plain bool
	// BracketButtons writes "[Label]" where color can't show a button.
	BracketButtons bool
	// Text cleans text before it is laid out.
	Text func(string) string
	// Link returns the destination to show for an <a>, or "".
	Link func(*html.Node) string
	// DataTable reports a table whose rows and columns mean something.
	DataTable func(*html.Node) bool
	// ImageSize returns the cells an image takes in at most avail columns.
	ImageSize func(index, avail int) (cols, rows int, ok bool)
	// ImageText describes an image that isn't drawn; "" leaves it out.
	ImageText func(index int) string
}

func (o *Options) text(s string) string {
	if o.Text != nil {
		s = o.Text(s)
	}
	return strings.Map(func(r rune) rune {
		if r != '\n' && r != '\t' && unicode.IsControl(r) || r == '\u2028' || r == '\u2029' || unicode.Is(unicode.Co, r) || unicode.Is(unicode.Bidi_Control, r) {
			return -1
		}
		return r
	}, s)
}

func (o *Options) link(n *html.Node) string {
	if o.Link == nil {
		return ""
	}
	return o.Link(n)
}

// Render lays out a parsed document.
func Render(root *html.Node, opts Options) Result {
	opts.Width = max(opts.Width, 1)
	b := &builder{opts: &opts, quirks: true, styles: Cascade(root, func(p string) bool { return layoutProperties[p] })}
	body := root
	var find func(*html.Node)
	find = func(n *html.Node) {
		for c := n.FirstChild; c != nil; c = c.NextSibling {
			switch {
			case c.Type == html.DoctypeNode:
				b.quirks = false
			case c.Type == html.ElementNode && c.Data == "body":
				body = c
			case c.Type == html.ElementNode && c.Data == "html":
				find(c)
			}
		}
	}
	find(root)
	if body.Type == html.DocumentNode {
		return Result{}
	}
	tree := b.build(body, inherited{})
	if tree == nil {
		return Result{}
	}
	tree.fill = Color{} // the page itself takes the theme's background
	l := &layouter{opts: &opts}
	out := &output{width: opts.Width, plain: opts.Plain}
	l.block(tree, opts.Width, out)
	return Result{Lines: out.lines, Images: out.images}
}

type separator int

const (
	sepNone separator = iota
	sepBlank
	sepRule
)

// output collects lines. Separators are requests: they collapse, and one at
// either end of the document or cell is dropped.
type output struct {
	lines   []Line
	images  []Placement
	pending separator
	lead    separator // requested before the first line
	fillEnd int       // len(lines) just after a painted block, which needs no rule
	cell    bool      // inside a column, where story rules would look like cells
	width   int
	plain   bool
}

func (o *output) separate(s separator) {
	if s == sepRule && (o.cell || o.fillEnd > 0 && o.fillEnd == len(o.lines)) {
		s = sepBlank
	}
	if len(o.lines) == 0 {
		o.lead = max(o.lead, s)
		return
	}
	o.pending = max(o.pending, s)
}

func (o *output) flushSeparator() {
	switch o.pending {
	case sepBlank:
		o.lines = append(o.lines, nil)
	case sepRule:
		o.lines = append(o.lines, nil, rule(o.width, o.plain), nil)
	}
	o.pending = sepNone
}

func (o *output) add(line Line) {
	o.flushSeparator()
	o.lines = append(o.lines, line)
}

// append adds another output's lines, indented by prefix.
func (o *output) append(sub *output, prefix func(i int) Line, prefixWidth int) {
	o.separate(sub.lead)
	if len(sub.lines) > 0 {
		o.flushSeparator()
		base := len(o.lines)
		for i, line := range sub.lines {
			if prefix != nil {
				line = append(prefix(i), line...)
			}
			o.lines = append(o.lines, line)
		}
		for _, p := range sub.images {
			p.Line += base
			p.Col += prefixWidth
			o.images = append(o.images, p)
		}
	}
	o.separate(sub.pending)
}

func rule(width int, plain bool) Line {
	if plain {
		return Line{{Text: strings.Repeat("-", min(8, width)), Style: Style{Muted: true}}}
	}
	return Line{{Text: strings.Repeat("─", width), Style: Style{Muted: true}}}
}

func lineWidth(line Line) int {
	w := 0
	for _, s := range line {
		w += ansi.StringWidth(s.Text)
	}
	return w
}

type layouter struct{ opts *Options }

func (l *layouter) child(parent *output, width int) *output {
	return &output{cell: parent.cell, width: width, plain: l.opts.Plain}
}

func (l *layouter) block(x *box, width int, out *output) {
	if x.group {
		out.separate(sepRule)
		defer out.separate(sepRule)
	}
	if x.before {
		out.separate(sepBlank)
	}
	if x.after {
		defer out.separate(sepBlank)
	}
	switch x.kind {
	case kindRule:
		if out.cell {
			out.add(rule(width, l.opts.Plain))
		} else {
			out.separate(sepRule)
		}
	case kindTable:
		l.table(x, width, out)
	case kindQuote:
		bar := "│ "
		if l.opts.Plain {
			bar = "| "
		}
		l.indented(x, width, out, func(int) Line { return Line{{Text: bar, Style: Style{Quote: true}}} }, 2)
	case kindItem:
		w := ansi.StringWidth(x.marker)
		l.indented(x, width, out, func(i int) Line {
			if i > 0 || x.marker == "" {
				return Line{{Text: strings.Repeat(" ", w)}}
			}
			return Line{{Text: x.marker, Style: Style{Muted: true}}}
		}, w)
	default:
		if x.fill.Set && width > 8 && !onlyRules(x) {
			l.filled(x, width, out)
			return
		}
		l.children(x, width, out)
	}
}

func (l *layouter) indented(x *box, width int, out *output, prefix func(int) Line, w int) {
	if width-w < 10 {
		prefix, w = nil, 0
	}
	sub := l.child(out, width-w)
	l.children(x, width-w, sub)
	out.append(sub, prefix, w)
}

// maxFillLines keeps a page-wide brand color from flooding the reader; past it
// the block is ordinary text.
const maxFillLines = 14

// filled paints the sender's background behind a banner or callout.
func (l *layouter) filled(x *box, width int, out *output) {
	if len(boxText(x)) > maxFillLines*width || hasPlainBackground(x) {
		sub := l.child(out, width)
		l.children(x, width, sub)
		unfill(sub.lines)
		out.append(sub, nil, 0)
		return
	}
	sub := l.child(out, width-4)
	l.children(x, width-4, sub)
	if len(sub.lines) == 0 {
		out.separate(sub.lead)
		return
	}
	if len(sub.lines) > maxFillLines {
		// Laying it out again at full width would double the work at every
		// level of nesting.
		unfill(sub.lines)
		out.append(sub, nil, 0)
		return
	}
	bg := Style{BG: x.fill, OnFill: true}
	for i, line := range sub.lines {
		for j := range line {
			if !line[j].Style.BG.Set {
				line[j].Style.BG = x.fill
			}
		}
		pad := width - 2 - lineWidth(line)
		sub.lines[i] = slices.Concat(Line{{Text: "  ", Style: bg}}, line, Line{{Text: strings.Repeat(" ", max(0, pad)), Style: bg}})
	}
	for i := range sub.images {
		sub.images[i].Col += 2
	}
	out.pending = min(out.pending, sepBlank)
	sub.lead, sub.pending = sepBlank, sepNone
	out.append(sub, nil, 0)
	out.fillEnd = len(out.lines)
	out.separate(sepBlank)
}

func hasPlainBackground(x *box) bool {
	for _, c := range x.children {
		if c.clear && hasContent(c) || hasPlainBackground(c) {
			return true
		}
	}
	return false
}

func unfill(lines []Line) {
	for _, line := range lines {
		for i := range line {
			if !line[i].Style.BG.Set {
				line[i].Style.OnFill = false
			}
		}
	}
}

func (l *layouter) children(x *box, width int, out *output) {
	var run []*box
	flush := func() {
		if len(run) > 0 {
			l.inline(run, x.align, width, out)
			run = nil
		}
	}
	for _, c := range x.children {
		if c.block {
			flush()
			l.block(c, width, out)
			continue
		}
		run = append(run, c)
	}
	flush()
}

// chunk is a piece of text that is never broken unless it is wider than a line.
type chunk struct {
	spans Line
	width int
	space bool  // a space separates it from the previous chunk
	gap   Style // that space's style
	brk   bool  // forced line break before
	image int   // 1-based; an image on its own
	solid bool  // a button
}

func (l *layouter) collect(run []*box, chunks []chunk, space *bool) []chunk {
	for _, x := range run {
		switch x.kind {
		case kindBreak:
			chunks = append(chunks, chunk{brk: true})
			*space = false
		case kindImage:
			if _, _, ok := l.imageSize(x.image, l.opts.Width); ok {
				chunks = append(chunks, chunk{image: x.image + 1})
				*space = false
			} else if text := l.imageText(x.image); text != "" {
				st := x.style
				st.Muted, st.Underline = true, false
				chunks = append(chunks, chunk{brk: true})
				*space = false
				chunks = l.words(text, st, chunks, space)
				chunks = append(chunks, chunk{brk: true})
			}
		case kindText:
			switch {
			case x.style.Button:
				label := "  " + x.text + "  "
				if l.opts.Plain || l.opts.BracketButtons {
					label = "[" + x.text + "]"
				}
				chunks = append(chunks, chunk{spans: Line{{Text: label, Style: x.style}}, width: ansi.StringWidth(label), space: true, solid: true})
				*space = true
			case x.pre:
				for i, line := range strings.Split(strings.ReplaceAll(x.text, "\t", "    "), "\n") {
					if i > 0 {
						chunks = append(chunks, chunk{brk: true})
					}
					if line = strings.TrimSuffix(line, "\r"); line != "" {
						chunks = append(chunks, chunk{spans: Line{{Text: line, Style: x.style}}, width: ansi.StringWidth(line)})
					}
				}
				*space = false
			default:
				chunks = l.words(x.text, x.style, chunks, space)
			}
		default:
			chunks = l.collect(x.children, chunks, space)
		}
	}
	return chunks
}

// noLineStart are closing marks that must stay with the character before them.
const noLineStart = "、。，．・：；？！）］｝」』】〉》ー々"

// words splits text at spaces, and around each wide character, which Chinese
// and Japanese break between. space carries a trailing space to the next run.
func (l *layouter) words(text string, st Style, chunks []chunk, space *bool) []chunk {
	add := func(s string, w int, glue bool) {
		if n := len(chunks); glue && n > 0 && !*space && !chunks[n-1].brk && chunks[n-1].image == 0 && !chunks[n-1].solid {
			c := &chunks[n-1]
			c.width += w
			if last := len(c.spans) - 1; last >= 0 && c.spans[last].Style == st {
				c.spans[last].Text += s
			} else {
				c.spans = append(c.spans, Span{s, st})
			}
			return
		}
		chunks = append(chunks, chunk{spans: Line{{s, st}}, width: w, space: *space, gap: st})
		*space = false
	}
	wideBefore := false
	state := -1
	start, width := -1, 0
	flush := func(end int) {
		if start >= 0 {
			add(text[start:end], width, !wideBefore)
			start, width, wideBefore = -1, 0, false
		}
	}
	for i := 0; i < len(text); {
		seq, _, _, next := uniseg.FirstGraphemeClusterInString(text[i:], state)
		w := ansi.StringWidth(seq)
		state = next
		switch {
		case seq == " " || seq == "\n" || seq == "\t" || seq == "\r" || seq == "\r\n":
			flush(i)
			*space, wideBefore = true, false
		case w == 2 && !isEmoji(seq):
			flush(i)
			add(seq, w, strings.Contains(noLineStart, seq))
			wideBefore = true
		default:
			if start < 0 {
				start = i
			}
			width += w
		}
		i += len(seq)
	}
	flush(len(text))
	return chunks
}

func isEmoji(s string) bool {
	for _, r := range s {
		return r >= 0x1f000 || r >= 0x2300 && r < 0x2e80
	}
	return false
}

func (l *layouter) imageSize(index, avail int) (cols, rows int, ok bool) {
	if l.opts.ImageSize == nil {
		return 0, 0, false
	}
	return l.opts.ImageSize(index, avail)
}

func (l *layouter) imageText(index int) string {
	if l.opts.ImageText == nil {
		return ""
	}
	return l.opts.text(l.opts.ImageText(index))
}

func offset(align Align, width, used int) int {
	switch align {
	case AlignCenter:
		return max(0, (width-used)/2)
	case AlignRight:
		return max(0, width-used)
	}
	return 0
}

// inline wraps a run of text, buttons and images.
func (l *layouter) inline(run []*box, align Align, width int, out *output) {
	space := false
	chunks := l.collect(run, nil, &space)
	// A button on its own line stands clear of the text around it.
	if len(chunks) > 0 && !slices.ContainsFunc(chunks, func(c chunk) bool { return !c.solid }) {
		out.separate(sepBlank)
		defer out.separate(sepBlank)
	}
	var line Line
	used, blanks := 0, 0
	emitted := false
	end := func() {
		if len(line) == 0 {
			return
		}
		if blanks > 0 && emitted {
			out.separate(sepBlank)
		}
		blanks, emitted = 0, true
		if pad := offset(align, width, used); pad > 0 {
			line = append(Line{{Text: strings.Repeat(" ", pad)}}, line...)
		}
		for i := range line {
			line[i].Text = strings.ReplaceAll(line[i].Text, "\u00a0", " ")
		}
		if strings.TrimSpace(lineText(line)) == "" {
			line, used = nil, 0
			out.separate(sepBlank)
			return
		}
		out.add(line)
		line, used = nil, 0
	}
	push := func(spans Line, w int) {
		for _, s := range spans {
			if n := len(line); n > 0 && line[n-1].Style == s.Style {
				line[n-1].Text += s.Text
			} else {
				line = append(line, s)
			}
		}
		used += w
	}
	for i := 0; i < len(chunks); i++ {
		c := chunks[i]
		switch {
		case c.brk:
			if len(line) == 0 {
				blanks++
			}
			end()
			continue
		case c.image > 0:
			end()
			j := i
			for j < len(chunks) && chunks[j].image > 0 {
				j++
			}
			l.placeImages(chunks[i:j], align, width, out)
			emitted, blanks = true, 0
			i = j - 1
			continue
		}
		gap := 0
		if c.space && len(line) > 0 {
			gap = 1
			if c.solid || i > 0 && chunks[i-1].solid {
				gap = 2
			}
		}
		if len(line) > 0 && used+gap+c.width > width {
			end()
			gap = 0
		}
		if gap > 0 {
			st := Style{OnFill: c.gap.OnFill}
			if prev := line[len(line)-1].Style; prev == c.gap && !prev.Button {
				st = prev
			}
			push(Line{{strings.Repeat(" ", gap), st}}, gap)
		}
		if c.width <= width {
			push(c.spans, c.width)
			continue
		}
		for _, s := range c.spans {
			for rest := s.Text; rest != ""; {
				if used >= width {
					end()
				}
				head := cut(rest, width-used)
				if head == "" {
					if used > 0 {
						end()
						continue
					}
					break // a wide character in a one-cell column
				}
				push(Line{{head, s.Style}}, ansi.StringWidth(head))
				rest = rest[len(head):]
			}
		}
	}
	end()
	if blanks > 1 {
		out.separate(sepBlank)
	}
}

// cut returns the start of s that fits in width cells, in whole characters.
func cut(s string, width int) string {
	end, state := 0, -1
	for end < len(s) {
		char, _, _, next := uniseg.FirstGraphemeClusterInString(s[end:], state)
		w := ansi.StringWidth(char)
		if w > width {
			break
		}
		width -= w
		end += len(char)
		state = next
	}
	return s[:end]
}

func lineText(line Line) string {
	var sb strings.Builder
	for _, s := range line {
		sb.WriteString(s.Text)
	}
	return sb.String()
}

// placeImages puts consecutive images on one row while they fit.
func (l *layouter) placeImages(chunks []chunk, align Align, width int, out *output) {
	type sized struct{ index, cols, rows int }
	var row []sized
	used := 0
	flush := func() {
		if len(row) == 0 {
			return
		}
		out.flushSeparator()
		base, height := len(out.lines), 0
		col := offset(align, width, used)
		for _, im := range row {
			out.images = append(out.images, Placement{Image: im.index, Line: base, Col: col, Cols: im.cols, Rows: im.rows})
			col += im.cols + 1
			height = max(height, im.rows)
		}
		for range height {
			out.lines = append(out.lines, Line{{Text: strings.Repeat(" ", col-1)}})
		}
		row, used = nil, 0
	}
	for _, c := range chunks {
		cols, rows, ok := l.imageSize(c.image-1, width)
		if !ok || cols < 1 || rows < 1 {
			continue
		}
		if used > 0 && used+1+cols > width {
			flush()
		}
		if used > 0 {
			used++
		}
		used += cols
		row = append(row, sized{c.image - 1, cols, rows})
	}
	flush()
}

// measure returns the narrowest and the natural width of a box's content.
func (l *layouter) measure(x *box) (lo, hi int) {
	if x.measured {
		return x.minWidth, x.maxWidth
	}
	defer func() { x.measured, x.minWidth, x.maxWidth = true, lo, max(lo, hi) }()
	switch x.kind {
	case kindRule:
		return 1, 1
	case kindTable:
		g := newGrid(x)
		if t, ok := newTrack(x, g); ok {
			return l.measureTrack(t)
		}
		mins, maxs := l.measureGrid(g)
		for i := range mins {
			lo += mins[i]
			hi += maxs[i]
		}
		if n := visible(maxs); n > 1 {
			hi += (n - 1) * columnGap
			if !x.data { // may be stacked
				lo = slices.Max(mins)
			} else {
				lo += (n - 1) * columnGap
			}
		}
		return lo, hi
	}
	var run []*box
	flush := func() {
		space := false
		line := 0
		for _, c := range l.collect(run, nil, &space) {
			switch {
			case c.brk:
				line = 0
				continue
			case c.image > 0:
				cols, _, _ := l.imageSize(c.image-1, l.opts.Width)
				lo, hi, line = max(lo, min(cols, 8)), max(hi, cols), 0
				continue
			}
			if c.space && line > 0 {
				line++
			}
			line += c.width
			lo, hi = max(lo, c.width), max(hi, line)
		}
		run = nil
	}
	for _, c := range x.children {
		if c.block {
			flush()
			a, b := l.measure(c)
			lo, hi = max(lo, a), max(hi, b)
			continue
		}
		run = append(run, c)
	}
	flush()
	extra := 0
	switch x.kind {
	case kindQuote:
		extra = 2
	case kindItem:
		extra = ansi.StringWidth(x.marker)
	}
	if x.fill.Set {
		extra += 4
	}
	return lo + extra, hi + extra
}

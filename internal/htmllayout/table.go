package htmllayout

import (
	"slices"
	"strings"
)

// gridCell is a table cell at its row and column.
type gridCell struct {
	*box
	row, col int
}

type grid struct {
	captions []*box
	rows     [][]gridCell
	cols     int
}

func newGrid(table *box) *grid {
	g := &grid{}
	var rows []*box
	var gather func(*box)
	gather = func(x *box) {
		for _, c := range x.children {
			switch c.kind {
			case kindRowGroup:
				gather(c)
			case kindRow:
				rows = append(rows, c)
			case kindText, kindBreak:
			default:
				g.captions = append(g.captions, c)
			}
		}
	}
	gather(table)
	var busy []int // rows each column is still taken by a rowspan
	for _, row := range rows {
		var cells []gridCell
		col := 0
		for _, c := range row.children {
			// An empty bordered cell became a rule and still holds its place.
			if c.kind != kindCell && (c.kind != kindRule || c.span == 0) {
				continue
			}
			for col < len(busy) && busy[col] > 0 {
				col++
			}
			c.group = c.group || row.group
			cells = append(cells, gridCell{c, len(g.rows), col})
			for i := col; i < col+c.span; i++ {
				for i >= len(busy) {
					busy = append(busy, 0)
				}
				busy[i] = max(busy[i], c.rowspan)
			}
			col += c.span
		}
		for i := range busy {
			busy[i] = max(0, busy[i]-1)
		}
		if len(cells) > 0 {
			g.rows = append(g.rows, cells)
		}
	}
	g.cols = len(busy)
	return g
}

func visible(widths []int) int {
	n := 0
	for _, w := range widths {
		if w > 0 {
			n++
		}
	}
	return n
}

func (l *layouter) measureGrid(g *grid) (mins, maxs []int) {
	mins, maxs = make([]int, g.cols), make([]int, g.cols)
	for spanning := range 2 {
		for _, row := range g.rows {
			for _, c := range row {
				if (c.span > 1) != (spanning == 1) || c.kind == kindRule {
					continue
				}
				lo, hi := l.measure(c.box)
				if c.span == 1 {
					mins[c.col], maxs[c.col] = max(mins[c.col], lo), max(maxs[c.col], hi)
					continue
				}
				spread(mins[c.col:c.col+c.span], lo)
				spread(maxs[c.col:c.col+c.span], hi)
			}
		}
	}
	for i := range maxs {
		maxs[i] = max(maxs[i], mins[i])
	}
	return mins, maxs
}

// spread widens the columns a cell spans until its content fits, using columns
// that already hold something first.
func spread(cols []int, want int) {
	have := (visible(cols) - 1) * columnGap
	for _, w := range cols {
		have += w
	}
	missing := want - max(have, 0)
	if missing <= 0 {
		return
	}
	used := visible(cols)
	if used == 0 {
		cols[0] = missing
		return
	}
	for i, w := range cols {
		if w > 0 {
			share := (missing + used - 1) / used
			cols[i] += share
			missing -= share
			used--
		}
		if used == 0 {
			return
		}
	}
}

func (l *layouter) table(x *box, width int, out *output) {
	g := newGrid(x)
	for _, c := range g.captions {
		l.children(&box{children: []*box{c}, align: c.align, style: c.style}, width, out)
	}
	if len(g.rows) == 0 {
		return
	}
	if t, ok := newTrack(x, g); ok && l.track(t, width, out) {
		return
	}
	mins, maxs := l.measureGrid(g)
	if visible(maxs) <= 1 {
		l.stack(g, width, out)
		return
	}
	avail := width - (visible(maxs)-1)*columnGap
	compact := x.data || oneLineCells(l, g)
	widths, roomy := columnWidths(g, mins, maxs, avail, compact)
	if !roomy {
		if x.data {
			l.records(g, width, out)
		} else {
			l.stack(g, width, out)
		}
		return
	}
	l.compose(x, g, widths, width, out)
}

// oneLineCells reports a table of short values, such as an order summary, which
// reads best at its natural width.
func oneLineCells(l *layouter, g *grid) bool {
	for _, row := range g.rows {
		for _, c := range row {
			if c.kind != kindRule && (!singleLine(c.box) || containsImage(c.box)) {
				return false
			}
		}
	}
	return len(g.rows) > 1
}

func singleLine(x *box) bool {
	blocks := 0
	for _, c := range x.children {
		if c.kind == kindBreak || c.kind == kindTable || c.kind == kindList || !singleLine(c) {
			return false
		}
		if hasContent(c) && c.block {
			blocks++
		}
	}
	return blocks <= 1
}

func containsImage(x *box) bool {
	return x.kind == kindImage || slices.ContainsFunc(x.children, containsImage)
}

// columnWidths divides the row. roomy is false when some column would be too
// narrow to read, so the caller should not place them side by side.
func columnWidths(g *grid, mins, maxs []int, avail int, compact bool) (widths []int, roomy bool) {
	shares := make([]float64, g.cols)
	px, known := 0.0, 0.0
	for _, row := range g.rows {
		for _, c := range row {
			if c.span == 1 && maxs[c.col] > 0 {
				shares[c.col] = max(shares[c.col], c.share)
			}
		}
	}
	for _, row := range g.rows {
		for _, c := range row {
			if c.span == 1 && maxs[c.col] > 0 && shares[c.col] == 0 && c.widthPx > 0 {
				px += c.widthPx
			}
		}
		if px > 0 {
			for _, c := range row {
				if c.span == 1 && maxs[c.col] > 0 && shares[c.col] == 0 && c.widthPx > 0 {
					shares[c.col] = c.widthPx / max(px, contentPx)
				}
			}
			break
		}
	}
	missing := 0
	for i, s := range shares {
		known += s
		if s == 0 && maxs[i] > 0 {
			missing++
		}
	}
	total := 0
	for _, w := range maxs {
		total += w
	}
	if total <= avail && (compact || known == 0) {
		return maxs, true
	}
	// The sender's own proportions, when every column can live with them.
	if !compact && known > 0 && known < 1.05 && (missing == 0 || known < 0.95) {
		widths = make([]int, g.cols)
		fits := true
		for i, s := range shares {
			if maxs[i] == 0 {
				continue
			}
			if s == 0 {
				s = (1 - known) / float64(missing)
			} else if missing == 0 {
				s /= known
			}
			widths[i] = int(s * float64(avail))
			fits = fits && widths[i] >= mins[i] && !cramped(widths[i], maxs[i])
		}
		if fits {
			return widths, true
		}
	}
	widths = distribute(mins, maxs, avail)
	for i, w := range widths {
		if w < mins[i] || !compact && cramped(w, maxs[i]) {
			return widths, false
		}
	}
	return widths, true
}

func cramped(width, natural int) bool {
	return width < minColumn && natural > width*2
}

// distribute gives columns that fit in an equal share their natural width and
// divides what is left among the rest by how much more they want.
func distribute(mins, maxs []int, avail int) []int {
	widths := make([]int, len(maxs))
	open := make([]int, 0, len(maxs))
	for i, w := range maxs {
		if w > 0 {
			open = append(open, i)
		}
	}
	for len(open) > 0 {
		share := avail / len(open)
		rest := open[:0:0]
		for _, i := range open {
			if maxs[i] <= share {
				widths[i] = maxs[i]
				avail -= maxs[i]
			} else {
				rest = append(rest, i)
			}
		}
		if len(rest) == len(open) {
			break
		}
		open = rest
	}
	want := 0
	for _, i := range open {
		widths[i] = mins[i]
		avail -= mins[i]
		want += maxs[i] - mins[i]
	}
	for _, i := range open {
		if want > 0 && avail > 0 {
			extra := avail * (maxs[i] - mins[i]) / want
			avail -= extra
			want -= maxs[i] - mins[i]
			widths[i] += extra
		} else if avail < 0 {
			widths[i] = 0 // reported as too narrow
		}
	}
	return widths
}

func (l *layouter) stack(g *grid, width int, out *output) {
	for _, row := range g.rows {
		filled := 0
		for _, c := range row {
			if hasContent(c.box) {
				filled++
			}
		}
		for _, c := range row {
			if filled > 1 {
				out.separate(sepBlank)
			}
			l.block(c.box, width, out)
			if filled > 1 {
				out.separate(sepBlank)
			}
		}
	}
}

// records writes a table that is too wide as one "Heading  value" list per row.
func (l *layouter) records(g *grid, width int, out *output) {
	var header []gridCell
	rows := g.rows
	if g.hasHeader() {
		header, rows = rows[0], rows[1:]
	}
	labels := make([]Line, g.cols)
	labelWidth := 0
	for _, h := range header {
		sub := &output{cell: true, plain: l.opts.Plain}
		l.children(h.box, width, sub)
		if len(sub.lines) > 0 {
			line := sub.lines[0]
			for len(line) > 0 && strings.TrimSpace(line[0].Text) == "" {
				line = line[1:] // centered heading
			}
			labels[h.col] = line
			labelWidth = max(labelWidth, lineWidth(line))
		}
	}
	if labelWidth+2+10 > width {
		labelWidth = 0
	}
	for _, row := range rows {
		out.separate(sepBlank)
		for _, c := range row {
			if !hasContent(c.box) {
				continue
			}
			if labelWidth == 0 {
				l.children(c.box, width, out)
				continue
			}
			cell := *c.box
			cell.align = AlignLeft
			sub := &output{cell: true, plain: l.opts.Plain}
			l.children(&cell, width-labelWidth-2, sub)
			sub.lead, sub.pending = sepNone, sepNone
			out.append(sub, func(i int) Line {
				var label Line
				if i == 0 {
					label = slices.Clone(labels[c.col])
				}
				return append(label, Span{Text: strings.Repeat(" ", labelWidth+2-lineWidth(label))})
			}, labelWidth+2)
		}
		out.separate(sepBlank)
	}
}

// hasHeader reports a first row of headings: all bold over rows that aren't, or
// words over at least one column of numbers.
func (g *grid) hasHeader() bool {
	if len(g.rows) < 2 {
		return false
	}
	first := g.rows[0]
	if headerRow(first) && !headerRow(g.rows[1]) {
		return true
	}
	words := make([]bool, g.cols)
	for _, c := range first {
		text := boxText(c.box)
		if c.span > 1 || strings.ContainsAny(text, "0123456789") {
			return false
		}
		words[c.col] = strings.TrimSpace(text) != ""
	}
	for i, numeric := range (&grid{rows: g.rows[1:], cols: g.cols}).numericValues() {
		if numeric && words[i] {
			return true
		}
	}
	return false
}

func headerRow(row []gridCell) bool {
	for _, c := range row {
		if hasContent(c.box) && !c.style.Bold && !allBold(c.box) {
			return false
		}
	}
	return true
}

func allBold(x *box) bool {
	if x.kind == kindText {
		return x.style.Bold || strings.TrimSpace(x.text) == ""
	}
	for _, c := range x.children {
		if !allBold(c) {
			return false
		}
	}
	return true
}

// numericColumns finds columns of amounts and counts, whose digits line up only
// when they are set to the right.
func numericColumns(g *grid) []bool {
	if g.hasHeader() {
		return (&grid{rows: g.rows[1:], cols: g.cols}).numericValues()
	}
	return g.numericValues()
}

func (g *grid) numericValues() []bool {
	numeric := make([]bool, g.cols)
	other := make([]bool, g.cols)
	for _, row := range g.rows {
		for _, c := range row {
			text := strings.TrimSpace(boxText(c.box))
			switch {
			case c.span > 1 || text == "":
			case strings.ContainsAny(text, "0123456789") && strings.Trim(text, "0123456789.,'+-−()%$€£¥₹ \u00a0") == "":
				numeric[c.col] = true
			default:
				other[c.col] = true
			}
		}
	}
	for i := range numeric {
		numeric[i] = numeric[i] && !other[i]
	}
	return numeric
}

func boxText(x *box) string {
	if x.kind == kindText {
		return x.text
	}
	var sb strings.Builder
	for _, c := range x.children {
		sb.WriteString(boxText(c))
	}
	return sb.String()
}

// compose lays every cell out in its columns and joins them line by line.
func (l *layouter) compose(x *box, g *grid, widths []int, width int, out *output) {
	type drawn struct {
		gridCell
		out        *output
		left, wide int
		top        int
	}
	lefts := make([]int, g.cols+1)
	at := 0
	for i, w := range widths {
		lefts[i] = at
		if w > 0 {
			at += w + columnGap
		}
	}
	total := max(0, at-columnGap)
	numeric := numericColumns(g)
	var cells []*drawn
	heights := make([]int, len(g.rows))
	images := make([]bool, len(g.rows))
	for r, row := range g.rows {
		for _, c := range row {
			d := &drawn{gridCell: c, left: lefts[c.col]}
			for i := c.col; i < min(c.col+c.span, g.cols); i++ {
				if widths[i] > 0 {
					d.wide = lefts[i] + widths[i] - d.left
				}
			}
			if d.wide <= 0 {
				continue
			}
			d.out = &output{cell: true, width: d.wide, plain: l.opts.Plain}
			cell := *c.box
			cell.group, cell.before, cell.after = false, false, false
			if x.data && c.span == 1 && numeric[c.col] {
				cell.align = AlignRight
			}
			l.block(&cell, d.wide, d.out)
			images[r] = images[r] || len(d.out.images) > 0
			if c.rowspan == 1 {
				heights[r] = max(heights[r], len(d.out.lines))
			}
			cells = append(cells, d)
		}
	}
	// Rows of prose get a blank line between them; rows of values stay tight.
	gaps := make([]int, len(g.rows))
	for r := 1; r < len(g.rows); r++ {
		if !x.data && heights[r] > 0 && heights[r-1] > 0 && (heights[r] > 1 || heights[r-1] > 1) {
			gaps[r] = 1
		}
	}
	header := -1
	if x.data && g.hasHeader() {
		header = 0
		gaps[1]++ // room for the rule
	}
	for _, d := range cells {
		if d.rowspan == 1 {
			continue
		}
		last := min(d.row+d.rowspan, len(g.rows)) - 1
		have := heights[d.row]
		for r := d.row + 1; r <= last; r++ {
			have += gaps[r] + heights[r]
		}
		heights[last] += max(0, len(d.out.lines)-have)
	}
	tops := make([]int, len(g.rows)+1)
	for r := range g.rows {
		tops[r+1] = tops[r] + heights[r]
		if r+1 < len(g.rows) {
			tops[r+1] += gaps[r+1]
		}
	}
	bottom := tops[len(g.rows)]
	for _, d := range cells {
		d.top = tops[d.row]
		if d.rowspan == 1 {
			free := heights[d.row] - len(d.out.lines)
			switch {
			case d.valign == "bottom":
				d.top += free
			case d.valign == "middle" || d.valign == "center", d.valign == "" && images[d.row] && len(d.out.images) == 0:
				d.top += free / 2
			}
		}
	}
	if bottom == 0 {
		return
	}
	slices.SortStableFunc(cells, func(a, b *drawn) int { return a.left - b.left })

	if slices.Max(heights) > 1 || x.data {
		out.separate(sepBlank)
		defer out.separate(sepBlank)
	}
	out.flushSeparator()
	base := len(out.lines)
	indent := 0
	if x.centered {
		indent = offset(AlignCenter, width, total)
	}
	for y := range bottom {
		if header == 0 && y == heights[0] {
			line := rule(total, l.opts.Plain)
			if indent > 0 {
				line = append(Line{{Text: strings.Repeat(" ", indent)}}, line...)
			}
			out.lines = append(out.lines, line)
			continue
		}
		var line Line
		used := 0
		for _, d := range cells {
			i := y - d.top
			if i < 0 || i >= len(d.out.lines) || len(d.out.lines[i]) == 0 {
				continue
			}
			if pad := indent + d.left - used; pad > 0 {
				fill := Span{Text: strings.Repeat(" ", pad)}
				if n := len(line); n > 0 && pad == columnGap && line[n-1].Style.track && d.out.lines[i][0].Style.track {
					fill = trackLine(line[n-1].Style.FG, pad, l.opts.Plain)
				}
				line = append(line, fill)
				used += pad
			}
			line = append(line, d.out.lines[i]...)
			used += lineWidth(d.out.lines[i])
		}
		out.lines = append(out.lines, line)
	}
	for _, d := range cells {
		for _, p := range d.out.images {
			p.Line += base + d.top
			p.Col += indent + d.left
			out.images = append(out.images, p)
		}
	}
}

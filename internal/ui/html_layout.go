package ui

import (
	"fmt"
	"strings"

	"github.com/PuerkitoBio/goquery"
	"github.com/charmbracelet/lipgloss"
	"github.com/charmbracelet/x/ansi"
	"github.com/muesli/termenv"
	xhtml "golang.org/x/net/html"
	"golang.org/x/net/html/atom"

	"github.com/allisonhere/tidemail/internal/htmllayout"
	"github.com/allisonhere/tidemail/internal/richmail"
)

// maxLayoutWidth keeps lines readable, and centered content near the text it
// belongs to, in a very wide pane.
const maxLayoutWidth = 100

// renderHTMLLayout draws an HTML body with the layout engine: the sender's
// columns, alignment, buttons and readable colors, in the current theme. It
// returns "" when the message has nothing to show, like renderHTMLBodyWithImages.
func renderHTMLLayout(raw string, width int, th Theme, plainUI, filterLinks bool, ictx *imageRenderContext) (string, []renderImage) {
	doc, err := visibleEmailDocument(raw)
	if err != nil || len(doc.Nodes) == 0 {
		return "", nil
	}
	normalizeEmailQuotes(doc)
	markNewsletterGroups(doc)
	linkifyBareURLs(doc, filterLinks)
	manifest := richmail.ExtractImages(doc)
	width = min(max(width, 1), maxLayoutWidth)
	images := newLayoutImages(manifest, ictx, width)

	res := htmllayout.Render(doc.Nodes[0], htmllayout.Options{
		Width:          width,
		Plain:          plainUI,
		BracketButtons: lipgloss.ColorProfile() == termenv.Ascii,
		Text:           stripEmailInvisibles,
		Link: func(n *xhtml.Node) string {
			return cleanAnchorDestination(attrFirst(goquery.NewDocumentFromNode(n).Selection, "href"))
		},
		DataTable: func(n *xhtml.Node) bool { return isDataTable(doc.FindNodes(n)) },
		ImageSize: images.size,
		ImageText: images.text,
	})
	return drawHTMLLayout(res, th, plainUI, filterLinks, images)
}

// layoutImages answers the engine's questions about images from the same plans
// the Markdown reader uses.
type layoutImages struct {
	manifest *richmail.Manifest
	plans    map[int]imagePlan
	ictx     *imageRenderContext
	hinted   int // the blocked image that says how to load them all, or -1
}

func newLayoutImages(manifest *richmail.Manifest, ictx *imageRenderContext, width int) *layoutImages {
	im := &layoutImages{manifest: manifest, ictx: ictx, hinted: -1}
	if ictx == nil {
		return im
	}
	fitted := *ictx
	fitted.availCols = width
	im.plans = buildImagePlans(manifest, &fitted)
	for _, img := range manifest.Images {
		if im.plans[img.Index].blocked {
			im.hinted = img.Index
			break
		}
	}
	return im
}

func (im *layoutImages) place(index, avail int) (richmail.Placement, bool) {
	plan, ok := im.plans[index]
	if !ok || !plan.emit {
		return richmail.Placement{}, false
	}
	d := plan.resolved.Decoded
	return richmail.Layout(richmail.Intrinsic{
		PixelWidth: d.Width, PixelHeight: d.Height,
		HintWidth: plan.image.HintWidth, HintHeight: plan.image.HintHeight, MaxWidth: plan.image.MaxWidth,
	}, avail, im.ictx.cellGeom)
}

func (im *layoutImages) size(index, avail int) (cols, rows int, ok bool) {
	p, ok := im.place(index, avail)
	return p.Cols, p.Rows, ok
}

func (im *layoutImages) text(index int) string {
	img, ok := im.manifest.Lookup(index)
	if !ok {
		return ""
	}
	label := normalizeInlineSpacing(img.Label())
	small := func(px int) bool { return px > 0 && px < minGroupImagePx*3/2 }
	if isDecorativeImageLabel(label) || small(img.HintWidth) && small(img.HintHeight) {
		label = ""
	}
	plan := im.plans[index]
	switch {
	case plan.loading:
		return loadingImageText(label)
	case plan.blocked && index == im.hinted:
		// One reminder is enough; i loads every image in the message.
		return blockImageText(label)
	case label == "":
		return ""
	}
	return fallbackImageText(label)
}

// linkifyBareURLs turns addresses written out in the text into links, or drops
// them when links are filtered. A link whose text names another site gets its
// real host after it.
func linkifyBareURLs(doc *goquery.Document, drop bool) {
	var texts []*xhtml.Node
	var walk func(*xhtml.Node)
	walk = func(n *xhtml.Node) {
		if n.Type == xhtml.ElementNode && (n.DataAtom == atom.A || n.DataAtom == atom.Style || n.DataAtom == atom.Head) {
			return
		}
		if n.Type == xhtml.TextNode && strings.Contains(n.Data, "://") {
			texts = append(texts, n)
		}
		for c := n.FirstChild; c != nil; c = c.NextSibling {
			walk(c)
		}
	}
	for _, n := range doc.Nodes {
		walk(n)
	}
	for _, n := range texts {
		if drop {
			n.Data = filterLinksFromContent(n.Data)
			continue
		}
		rest := n.Data
		for {
			at := httpURLPattern.FindStringIndex(rest)
			if at == nil {
				break
			}
			raw := rest[at[0]:at[1]]
			target := cleanDetectedURL(raw)
			if i := strings.Index(raw, target); i == 0 && target != "" {
				raw = target // leave trailing punctuation out of the link
			}
			n.Parent.InsertBefore(&xhtml.Node{Type: xhtml.TextNode, Data: rest[:at[0]]}, n)
			a := &xhtml.Node{Type: xhtml.ElementNode, Data: "a", DataAtom: atom.A, Attr: []xhtml.Attribute{{Key: "href", Val: target}}}
			a.AppendChild(&xhtml.Node{Type: xhtml.TextNode, Data: raw})
			n.Parent.InsertBefore(a, n)
			rest = rest[at[0]+len(raw):]
		}
		n.Data = rest
	}
	doc.Find("a[href]").Each(func(_ int, a *goquery.Selection) {
		if drop && a.Find("img").Length() == 0 {
			if text := a.Text(); httpURLPattern.MatchString(text) {
				a.SetText(filterLinksFromContent(text))
			}
			return
		}
		target := cleanAnchorDestination(attrFirst(a, "href"))
		if linkLabelMismatch(a.Text(), target) {
			for _, n := range a.Nodes {
				if n.Parent != nil {
					n.Parent.InsertBefore(&xhtml.Node{Type: xhtml.TextNode, Data: linkDestinationSuffix(target)}, n.NextSibling)
				}
			}
		}
	})
}

func drawHTMLLayout(res htmllayout.Result, th Theme, plainUI, filterLinks bool, images *layoutImages) (string, []renderImage) {
	pen := &layoutPen{th: th, plain: plainUI, links: !plainUI && !filterLinks, styles: map[htmllayout.Style]lipgloss.Style{}}
	lines := make([]string, len(res.Lines))
	for i, line := range res.Lines {
		lines[i] = pen.line(line)
	}
	var placed []renderImage
	for _, p := range res.Images {
		plan := images.plans[p.Image]
		place, ok := images.place(p.Image, p.Cols)
		if !ok {
			continue
		}
		rows := images.ictx.store.backend.PlaceholderRows(plan.id, p.Cols, p.Rows)
		if len(rows) == 0 {
			if label := fallbackImageText(plan.label); p.Line < len(lines) {
				lines[p.Line] = overlay(lines[p.Line], ansi.Truncate(label, p.Cols, "…"), p.Col)
			}
			continue
		}
		for i, row := range rows {
			if p.Line+i < len(lines) {
				lines[p.Line+i] = overlay(lines[p.Line+i], row, p.Col)
			}
		}
		place.OffsetCols = p.Col
		placed = append(placed, renderImage{
			id:        plan.id,
			messageID: images.ictx.messageID,
			sourceCID: plan.image.Source.CID,
			sourceLoc: richmail.LocationKey(plan.image.Source.Raw),
			image:     plan.resolved.Decoded,
			placement: place,
			label:     plan.label,
			link:      plan.image.Link,
		})
	}
	body := strings.Join(lines, "\n")
	if len(placed) == 0 && !hasMeaningfulRenderedHTML(body) {
		if images.ictx == nil || len(images.plans) == 0 || !images.manifest.HasMeaningfulImageContent() {
			return "", nil
		}
	}
	return body, placed
}

// overlay writes cells over a line at column col.
func overlay(line, cells string, col int) string {
	width := ansi.StringWidth(cells)
	left := ansi.Truncate(line, col, "")
	left += strings.Repeat(" ", max(0, col-ansi.StringWidth(left)))
	return left + cells + ansi.TruncateLeft(line, col+width, "")
}

// layoutPen turns the engine's styles into terminal styles for one theme.
type layoutPen struct {
	th     Theme
	plain  bool
	links  bool
	styles map[htmllayout.Style]lipgloss.Style
}

func (p *layoutPen) line(line htmllayout.Line) string {
	var sb strings.Builder
	for _, span := range line {
		if p.plain {
			sb.WriteString(span.Text)
			continue
		}
		key := span.Style
		key.Link = ""
		if span.Style.Link != "" {
			key.Link = "link"
		}
		style, ok := p.styles[key]
		if !ok {
			style = p.style(key)
			p.styles[key] = style
		}
		text := style.Render(span.Text)
		if p.links && span.Style.Link != "" {
			text = osc8Link(span.Style.Link, text, false)
		}
		sb.WriteString(text)
	}
	return sb.String()
}

func (p *layoutPen) style(st htmllayout.Style) lipgloss.Style {
	th := p.th
	out := lipgloss.NewStyle().Inline(true).Background(th.Bg).
		Bold(st.Bold).Italic(st.Italic).Strikethrough(st.Strike).Underline(st.Underline || st.Link != "" && !st.Button)
	if st.Button && (!st.BG.Set || contrastRatio(hexColor(st.BG), th.Bg) < 1.5) {
		// No color of its own, or one that would vanish into this theme.
		bg := messageHeadingColor(th)
		return out.Background(bg).Foreground(contrastFg(bg))
	}
	if st.BG.Set {
		bg := hexColor(st.BG)
		fg := contrastFg(bg)
		if st.FG.Set && contrastRatio(hexColor(st.FG), bg) >= 4.5 {
			fg = hexColor(st.FG)
		}
		return out.Background(bg).Foreground(fg)
	}
	fg := lipgloss.Color(th.Fg)
	switch {
	case st.Muted:
		fg = messageMutedColor(th)
	case st.Code:
		return out.Background(messageCodeBg(th)).Foreground(messageCodeFg(th))
	case st.Link != "":
		fg = messageLinkColor(th)
	case st.FG.Set && !st.FG.Neutral():
		fg = accentReadableOn(hexColor(st.FG), th.Bg, 4.5)
	case st.Quote:
		fg = messageQuoteColor(th)
	case st.Heading:
		fg = messageHeadingColor(th)
	case st.FG.Set && st.FG.Lightness() >= 0.42 && st.FG.Lightness() <= 0.82:
		fg = messageMutedColor(th) // the sender's gray: small print
	}
	return out.Foreground(fg)
}

func hexColor(c htmllayout.Color) lipgloss.Color {
	return lipgloss.Color(fmt.Sprintf("#%02x%02x%02x", c.R, c.G, c.B))
}

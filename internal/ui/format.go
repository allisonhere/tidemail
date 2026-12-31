package ui

import (
	"fmt"
	htmlstd "html"
	"regexp"
	"strconv"
	"strings"
	"unicode"

	md "github.com/JohannesKaufmann/html-to-markdown"
	"github.com/PuerkitoBio/goquery"
	"github.com/charmbracelet/glamour"
	"github.com/charmbracelet/lipgloss"
	"github.com/charmbracelet/x/ansi"
	xhtml "golang.org/x/net/html"
	"golang.org/x/net/html/atom"

	"github.com/allisonhere/tidemail/internal/richmail"
)

var (
	urlRe          = regexp.MustCompile(`https?://[^\s<>"']+`)
	emailRe        = regexp.MustCompile(`[a-zA-Z0-9._%+\-]+@[a-zA-Z0-9.\-]+\.[a-zA-Z]{2,}`)
	imageLabelRe   = regexp.MustCompile(`\[image: [^\]\n]+\]`)
	sgrRe          = regexp.MustCompile(`\x1b\[[0-9;]*m`)
	imageIDLabelRe = regexp.MustCompile(`^[a-fA-F0-9]{8}(-[a-fA-F0-9]{4}){3}-[a-fA-F0-9]{12}$`)
	dimensionRe    = regexp.MustCompile(`^([0-9]+(?:\.[0-9]+)?)(?:px|pt|pc|in|cm|mm|q|em|rem|ex|ch|%|vw|vh|vmin|vmax)?$`)
)

func formatArticleBody(content string, width int, th Theme, plainUI bool) string {
	content = stripEmailInvisibles(content)
	content = strings.ReplaceAll(content, "\r\n", "\n")
	paras := splitArticleParagraphs(content)
	out := make([]string, 0, len(paras))
	for _, p := range paras {
		if p == "" {
			continue
		}
		out = append(out, formatArticleParagraph(p, width, th, plainUI))
	}
	if len(out) == 0 {
		return ""
	}
	body := strings.Join(out, "\n\n")
	if !plainUI {
		body = linkWrappedURLs(body, detectBodyURLs(content))
	}
	return body
}

func formatSummaryBody(content string, width int, plainUI bool) string {
	content = stripEmailInvisibles(content)
	content = strings.ReplaceAll(content, "\r\n", "\n")
	paras := splitArticleParagraphs(content)
	if len(paras) == 1 {
		paras = splitDenseSummaryParagraph(paras[0])
	}
	out := make([]string, 0, len(paras))
	for _, p := range paras {
		if p == "" {
			continue
		}
		out = append(out, formatSummaryParagraph(p, width, plainUI))
	}
	if len(out) == 0 {
		return ""
	}
	return strings.Join(out, "\n\n")
}

func splitArticleParagraphs(content string) []string {
	raw := strings.Split(content, "\n\n")
	out := make([]string, 0, len(raw))
	for _, part := range raw {
		// Trim only blank lines, not leading whitespace: the first line's
		// indentation is the primary signal for code and hanging layout.
		part = strings.Trim(part, "\n")
		if strings.TrimSpace(part) == "" {
			continue
		}
		out = append(out, part)
	}
	return out
}

// paragraphLines normalizes a paragraph into lines, trimming trailing
// whitespace per line and dropping leading/trailing blank lines while
// preserving each line's leading indentation.
func paragraphLines(p string) []string {
	lines := strings.Split(p, "\n")
	for i := range lines {
		lines[i] = strings.TrimRight(lines[i], " \t\r")
	}
	for len(lines) > 0 && lines[0] == "" {
		lines = lines[1:]
	}
	for len(lines) > 0 && lines[len(lines)-1] == "" {
		lines = lines[:len(lines)-1]
	}
	return lines
}

// formatArticleParagraph renders one paragraph of a plain-text body.
//
// It scans runs of like-shaped lines, consuming every line exactly once. The
// previous implementation switched on lines[0] and, in the quote and heading
// branches, rendered only that line — silently discarding the rest of the
// paragraph.
func formatArticleParagraph(p string, width int, th Theme, plainUI bool) string {
	lines := paragraphLines(p)
	if len(lines) == 0 {
		return ""
	}
	if looksPreformatted(lines, width) {
		return renderPreformattedBlock(lines, width, th, plainUI)
	}

	var out []string
	for i := 0; i < len(lines); {
		switch {
		case strings.TrimSpace(lines[i]) == "":
			i++
		case isQuoteLine(lines[i]):
			j := i
			for j < len(lines) && isQuoteLine(lines[j]) {
				j++
			}
			out = append(out, renderQuoteRun(lines[i:j], width, th, plainUI))
			i = j
		case isHeadingLine(lines[i]):
			out = append(out, renderHeadingLine(lines[i], width, th, plainUI))
			i++
		case isListLine(lines[i]):
			j := i + 1
			for j < len(lines) && (isListLine(lines[j]) || isListContinuation(lines[j])) {
				j++
			}
			out = append(out, renderListRun(lines[i:j], width, th, plainUI))
			i = j
		default:
			j := i
			for j < len(lines) && isProseLine(lines[j]) {
				j++
			}
			out = append(out, renderProseRun(lines[i:j], width, th, plainUI))
			i = j
		}
	}
	return strings.Join(out, "\n")
}

func renderProseRun(lines []string, width int, th Theme, plainUI bool) string {
	base := lipgloss.NewStyle().Background(th.Bg)
	text := normalizeInlineSpacing(strings.Join(lines, " "))
	return styleBlockWithLinks(wrapWords(text, width), base, th, plainUI)
}

func renderHeadingLine(line string, width int, th Theme, plainUI bool) string {
	text, _, ok := splitATXHeading(line)
	if !ok {
		return renderProseRun([]string{line}, width, th, plainUI)
	}
	base := lipgloss.NewStyle().Background(th.Bg).Bold(true).Foreground(messageHeadingColor(th))
	return styleBlockWithLinks(wrapWords(text, width), base, th, plainUI)
}

// maxQuoteDepth caps how many quote bars are drawn, so a deeply nested thread
// cannot consume the whole pane width with indentation.
const maxQuoteDepth = 5

// renderQuoteRun groups consecutive quoted lines by nesting depth and applies
// the quote bar AFTER wrapping, so every continuation line stays barred and
// indented rather than merging into the surrounding body text.
func renderQuoteRun(lines []string, width int, th Theme, plainUI bool) string {
	bar := "│ "
	if plainUI {
		bar = "| "
	}
	base := lipgloss.NewStyle().Background(th.Bg).Foreground(messageQuoteColor(th))

	var out []string
	for i := 0; i < len(lines); {
		depth, _, _ := splitQuotePrefix(lines[i])
		j := i
		var bodies []string
		for j < len(lines) {
			d, b, ok := splitQuotePrefix(lines[j])
			if !ok || d != depth {
				break
			}
			bodies = append(bodies, b)
			j++
		}
		i = j

		prefix := strings.Repeat(bar, min(depth, maxQuoteDepth))
		avail := max(4, width-lipgloss.Width(prefix))

		var wrapped string
		if looksPreformatted(bodies, avail) {
			// A forwarded table or address block inside a reply keeps its shape.
			var kept []string
			for _, b := range bodies {
				kept = append(kept, ansi.Hardwrap(expandTabs(b, 8), avail, true))
			}
			wrapped = strings.Join(kept, "\n")
		} else {
			wrapped = wrapWords(strings.Join(bodies, " "), avail)
		}
		for _, ln := range strings.Split(wrapped, "\n") {
			out = append(out, base.Render(prefix)+styleWithLinks(ln, base, th, plainUI))
		}
	}
	return strings.Join(out, "\n")
}

// renderListRun renders a run of list items, folding each item's wrapped
// continuation lines back into the item they belong to.
func renderListRun(lines []string, width int, th Theme, plainUI bool) string {
	var items []string
	var cur string
	flush := func() {
		if cur == "" {
			return
		}
		items = append(items, cur)
		cur = ""
	}
	for _, line := range lines {
		switch {
		case isListContinuation(line) && cur != "":
			cur += " " + strings.TrimSpace(line)
		default:
			flush()
			if body, ok := splitBulletMarker(line); ok {
				cur = body
				continue
			}
			if _, body, ok := splitNumberedListItem(strings.TrimLeft(line, " \t")); ok {
				cur = body
				continue
			}
			// Routed here but parses as neither: render verbatim, never drop.
			cur = strings.TrimSpace(line)
		}
	}
	flush()

	base := lipgloss.NewStyle().Background(th.Bg)
	out := make([]string, 0, len(items))
	for _, item := range items {
		out = append(out, styleBlockWithLinks(wrapBullet(item, width, plainUI), base, th, plainUI))
	}
	return strings.Join(out, "\n")
}

// renderPreformattedBlock preserves the sender's line breaks, expanding tabs so
// column alignment survives and hard-wrapping only lines that overflow.
func renderPreformattedBlock(lines []string, width int, th Theme, plainUI bool) string {
	base := lipgloss.NewStyle().Background(th.Bg)
	out := make([]string, 0, len(lines))
	for _, ln := range lines {
		ln = expandTabs(ln, 8)
		for _, seg := range strings.Split(ansi.Hardwrap(ln, max(1, width), true), "\n") {
			out = append(out, styleWithLinks(seg, base, th, plainUI))
		}
	}
	return strings.Join(out, "\n")
}

func formatSummaryParagraph(p string, width int, plainUI bool) string {
	lines := strings.Split(strings.TrimSpace(p), "\n")
	if len(lines) == 0 {
		return ""
	}

	trimmed := strings.TrimSpace(lines[0])
	switch {
	case strings.HasPrefix(trimmed, "- "), strings.HasPrefix(trimmed, "* "):
		items := make([]string, 0, len(lines))
		for _, line := range lines {
			// splitBulletMarker, not a greedy TrimLeft: "- -5 degrees" must
			// keep its minus sign and "--- separator" must not become empty.
			body, ok := splitBulletMarker(line)
			if !ok {
				body = strings.TrimSpace(line)
			}
			if body == "" {
				continue
			}
			items = append(items, wrapBullet(body, width, plainUI))
		}
		return strings.Join(items, "\n")
	case isNumberedListItem(trimmed):
		items := make([]string, 0, len(lines))
		for _, line := range lines {
			line = strings.TrimSpace(line)
			if line == "" {
				continue
			}
			num, body, ok := splitNumberedListItem(line)
			if !ok {
				items = append(items, wrapWords(normalizeInlineSpacing(line), width))
				continue
			}
			items = append(items, wrapNumberedBullet(num, body, width))
		}
		return strings.Join(items, "\n")
	default:
		return wrapWords(normalizeInlineSpacing(strings.Join(lines, " ")), width)
	}
}

func splitDenseSummaryParagraph(p string) []string {
	p = normalizeInlineSpacing(p)
	if p == "" {
		return nil
	}
	if strings.Contains(p, "\n") || strings.HasPrefix(p, "- ") || strings.HasPrefix(p, "* ") || isNumberedListItem(p) {
		return []string{p}
	}

	sentences := splitSentences(p)
	if len(sentences) < 3 {
		return []string{p}
	}

	paras := make([]string, 0, (len(sentences)+1)/2)
	for i := 0; i < len(sentences); i += 2 {
		end := min(i+2, len(sentences))
		paras = append(paras, strings.Join(sentences[i:end], " "))
	}
	return paras
}

func wrapBullet(text string, width int, plainUI bool) string {
	prefix := "• "
	indent := "  "
	if plainUI {
		prefix = "* "
		indent = "  "
	}
	if width <= 2 {
		return prefix + text
	}
	wrapped := wrapWords(text, width-2)
	lines := strings.Split(wrapped, "\n")
	for i := range lines {
		if i == 0 {
			lines[i] = prefix + lines[i]
		} else {
			lines[i] = indent + lines[i]
		}
	}
	return strings.Join(lines, "\n")
}

func wrapNumberedBullet(num, text string, width int) string {
	prefix := fmt.Sprintf("%s. ", num)
	if width <= lipgloss.Width(prefix) {
		return prefix + text
	}
	wrapped := wrapWords(text, width-lipgloss.Width(prefix))
	lines := strings.Split(wrapped, "\n")
	indent := strings.Repeat(" ", lipgloss.Width(prefix))
	for i := range lines {
		if i == 0 {
			lines[i] = prefix + lines[i]
		} else {
			lines[i] = indent + lines[i]
		}
	}
	return strings.Join(lines, "\n")
}

func wrapWords(text string, width int) string {
	text = normalizeInlineSpacing(text)
	if text == "" || width <= 1 {
		return text
	}
	words := strings.Fields(text)
	if len(words) == 0 {
		return ""
	}

	lines := make([]string, 0, len(words))
	first := splitLongWord(words[0], width)
	lines = append(lines, first...)
	for _, word := range words[1:] {
		wordParts := splitLongWord(word, width)
		current := lines[len(lines)-1]
		if len(wordParts) == 1 && lipgloss.Width(current)+1+lipgloss.Width(word) <= width {
			lines[len(lines)-1] = current + " " + word
			continue
		}
		lines = append(lines, wordParts...)
	}
	return strings.Join(lines, "\n")
}

func splitLongWord(word string, width int) []string {
	if width <= 1 || lipgloss.Width(word) <= width {
		return []string{word}
	}
	var parts []string
	var b strings.Builder
	currentW := 0
	for _, r := range word {
		rw := lipgloss.Width(string(r))
		if currentW > 0 && currentW+rw > width {
			parts = append(parts, b.String())
			b.Reset()
			currentW = 0
		}
		b.WriteRune(r)
		currentW += rw
	}
	if b.Len() > 0 {
		parts = append(parts, b.String())
	}
	if len(parts) == 0 {
		return []string{word}
	}
	return parts
}

func normalizeInlineSpacing(s string) string {
	s = stripEmailInvisibles(s)
	return strings.Join(strings.Fields(strings.TrimSpace(s)), " ")
}

func stripEmailInvisibles(s string) string {
	return strings.Map(func(r rune) rune {
		// Strip C0 control bytes (and DEL) that the terminal would interpret as
		// escape sequences. This runs after HTML entities are decoded but before
		// lipgloss styling is applied, so it neutralizes both raw and
		// entity-encoded (e.g. &#27;) escapes in message content without touching
		// the app's own styling codes. Tab/newline are preserved for layout.
		// C1 controls go too: xterm and others act on them in UTF-8. NEL is a
		// line break.
		if r == 0x85 {
			return '\n'
		}
		if unicode.IsControl(r) && r != '\t' && r != '\n' {
			return -1
		}
		switch r {
		case '\u00ad', // soft hyphen
			'\u034f', // combining grapheme joiner
			'\u061c', // Arabic letter mark
			'\u180e', // Mongolian vowel separator
			'\u200b', // zero-width space
			'\u200c', // zero-width non-joiner
			'\u200d', // zero-width joiner
			'\u200e', // left-to-right mark
			'\u200f', // right-to-left mark
			'\u2060', // word joiner
			'\ufeff': // zero-width no-break space
			return -1
		default:
			return r
		}
	}, s)
}

func splitSentences(s string) []string {
	s = normalizeInlineSpacing(s)
	if s == "" {
		return nil
	}

	var sentences []string
	start := 0
	for i := 0; i < len(s); i++ {
		switch s[i] {
		case '.', '!', '?':
			j := i + 1
			for j < len(s) && (s[j] == '"' || s[j] == '\'' || s[j] == ')' || s[j] == ']') {
				j++
			}
			if j == len(s) || s[j] == ' ' {
				part := strings.TrimSpace(s[start:j])
				if part != "" {
					sentences = append(sentences, part)
				}
				for j < len(s) && s[j] == ' ' {
					j++
				}
				start = j
				i = j - 1
			}
		}
	}
	if start < len(s) {
		tail := strings.TrimSpace(s[start:])
		if tail != "" {
			sentences = append(sentences, tail)
		}
	}
	if len(sentences) == 0 {
		return []string{s}
	}
	return sentences
}

func renderHTMLBody(html string, width int, th Theme, plainUI bool) string {
	return renderHTMLBodyOpts(html, width, th, plainUI, false)
}

// renderHTMLBodyOpts renders an HTML body, optionally stripping link targets.
// Filtering happens on the intermediate markdown — plain text, before glamour
// styling and before any OSC 8 hyperlink is emitted. Running a URL regex over
// the finished output would gut the URI out of its own escape sequence.
func renderHTMLBodyOpts(html string, width int, th Theme, plainUI, filterLinks bool) string {
	rendered, _ := renderHTMLBodyWithImages(html, width, th, plainUI, filterLinks, nil)
	return rendered
}

// renderHTMLBodyWithImages is renderHTMLBodyOpts extended with rich raster
// images. When ictx is non-nil, images that resolve and fit are replaced with
// raster placeholder rows reserved in the text, and the returned slice carries
// what the caller must upload to the terminal. When ictx is nil the function is
// byte-for-byte the historic text renderer, which keeps the fallback path and
// every existing regression test intact.
func renderHTMLBodyWithImages(html string, width int, th Theme, plainUI, filterLinks bool, ictx *imageRenderContext) (string, []renderImage) {
	html = normalizeHTMLForRendering(html)

	var plans map[int]imagePlan
	var manifest *richmail.Manifest
	// Skip the second DOM parse entirely for documents with no images, which is
	// the overwhelming majority of mail.
	if ictx != nil && strings.Contains(strings.ToLower(html), "<img") {
		if doc, err := goquery.NewDocumentFromReader(strings.NewReader(html)); err == nil {
			manifest = richmail.ExtractImages(doc)
			plans = buildImagePlans(manifest, ictx)
			if out, err := doc.Find("body").Html(); err == nil {
				html = out
			}
		}
	}

	var buttons []buttonLink
	markdown := convertEmailHTMLToMarkdown(html, width, nil, plans, &buttons)
	if strings.TrimSpace(markdown) == "" {
		return "", nil
	}
	if filterLinks {
		markdown = filterLinksFromMarkdown(markdown)
	}
	// foldSourceNewlines left no line ends but the ones <br> asked for.
	rendered := renderMarkdown(markdown, width, th, plainUI, glamour.WithPreservedNewLines())
	rendered = expandGroupSeparators(rendered, width, th, plainUI)

	var images []renderImage
	if len(plans) > 0 {
		rendered, images = expandImageMarkers(rendered, plans, ictx)
	}
	rendered = styleImagePlaceholders(rendered, th, plainUI)
	if width > 0 {
		rendered = ansi.Hardwrap(rendered, width, false)
	}
	rendered = hyperlinkButtonLabels(rendered, buttons, plainUI || filterLinks)
	if !plainUI && !filterLinks {
		// glamour wraps long URLs at hyphens and slashes; link every piece to
		// the whole address.
		rendered = linkWrappedURLs(rendered, detectBodyURLs(unescapeMarkdown(markdown)))
	}
	if len(images) > 0 {
		return rendered, images
	}
	if manifest != nil && manifest.HasMeaningfulImageContent() && len(plans) > 0 {
		return rendered, images
	}
	if !hasMeaningfulRenderedHTML(rendered) {
		return "", nil
	}
	return rendered, nil
}

// convertEmailHTMLToMarkdown takes normalized HTML and preserves its structure
// before the terminal renderer adds visual formatting. Pass nil for opts to get
// the converter defaults, and nil for buttons when the Markdown will not be
// rendered in the reader.
func convertEmailHTMLToMarkdown(html string, width int, opts *md.Options, plans map[int]imagePlan, buttons *[]buttonLink) string {
	converter := md.NewConverter("", true, opts)
	converter.Before(stripButtonMarkersFromDocument, foldSourceNewlines)
	converter.AddRules(lineBreakRule(), spanStyleRule())
	converter.AddRules(buttonLinkRuleWithPlans(plans, buttons))
	converter.AddRules(imagePlaceholderRuleWithPlans(plans))
	converter.AddRules(preformattedRule(width))
	converter.AddRules(tableTextRule(width, plans))
	markdown, err := converter.ConvertString(html)
	if err != nil {
		return ""
	}
	return stripEmailInvisibles(markdown)
}

// foldSourceNewlines replaces the line ends of the HTML source, which mean no
// more than a space, everywhere but in preformatted text.
func foldSourceNewlines(selec *goquery.Selection) {
	fold := strings.NewReplacer("\r\n", " ", "\n", " ", "\r", " ")
	var walk func(*xhtml.Node)
	walk = func(n *xhtml.Node) {
		if n.Type == xhtml.ElementNode && (n.DataAtom == atom.Pre || n.DataAtom == atom.Textarea) {
			return
		}
		if n.Type == xhtml.TextNode {
			n.Data = fold.Replace(n.Data)
		}
		for c := n.FirstChild; c != nil; c = c.NextSibling {
			walk(c)
		}
	}
	for _, n := range selec.Nodes {
		walk(n)
	}
}

// lineBreakRule keeps a single <br> a line break; the converter's own rule makes
// a paragraph of it, which put a blank line between every line of an address.
func lineBreakRule() md.Rule {
	return md.Rule{
		Filter: []string{"br"},
		Replacement: func(_ string, selec *goquery.Selection, _ *md.Options) *string {
			prev, next := inlineNeighbor(selec.Get(0), false), inlineNeighbor(selec.Get(0), true)
			if prev && next {
				return md.String("  \n")
			}
			return md.String("\n\n")
		},
	}
}

// inlineNeighbor reports whether text or inline markup sits directly before or
// after a line break, so the break falls inside a paragraph.
func inlineNeighbor(n *xhtml.Node, forward bool) bool {
	for {
		if forward {
			n = n.NextSibling
		} else {
			n = n.PrevSibling
		}
		switch {
		case n == nil:
			return false
		case n.Type == xhtml.TextNode:
			if strings.TrimSpace(n.Data) != "" {
				return true
			}
		case n.Type == xhtml.ElementNode:
			switch n.DataAtom {
			case atom.A, atom.B, atom.Strong, atom.I, atom.Em, atom.U, atom.Span, atom.Font, atom.Small, atom.Code:
				return goquery.NewDocumentFromNode(n).Find("img,div,p,table,br").Length() == 0 && strings.TrimSpace(goquery.NewDocumentFromNode(n).Text()) != ""
			}
			return false
		}
	}
}

func messageHeadingColor(th Theme) lipgloss.Color {
	return accentReadableOn(th.BorderFocus, th.Bg, 4.5)
}

func messageLinkColor(th Theme) lipgloss.Color {
	return th.LinkColor()
}

// messageQuoteColor is the color of quoted text and its bars.
func messageQuoteColor(th Theme) lipgloss.Color {
	return th.QuoteColor()
}

func messageMutedColor(th Theme) lipgloss.Color {
	return readableText(th.Dimmed, th.Bg, 3.0)
}

func messageImageColor(th Theme) lipgloss.Color {
	accent := accentReadableOn(th.BorderFocus, th.Bg, 3.0)
	if contrastRatio(accent, th.Bg) >= 3 {
		return accent
	}
	return readableText(th.Dimmed, th.Bg, 3.0)
}

func messageCodeBg(th Theme) lipgloss.Color {
	bg := focusLineBg(th)
	if bg == "" || contrastRatio(bg, th.Bg) < 1.2 {
		if isDark(th.Bg) {
			return adjustLightness(th.Bg, 0.08)
		}
		return adjustLightness(th.Bg, -0.08)
	}
	return bg
}

func messageCodeFg(th Theme) lipgloss.Color {
	return readableText(th.Fg, messageCodeBg(th), 4.5)
}

func styleImagePlaceholders(rendered string, th Theme, plainUI bool) string {
	if plainUI || rendered == "" {
		return rendered
	}
	style := lipgloss.NewStyle().
		Background(th.Bg).
		Foreground(messageImageColor(th)).
		Italic(true)
	lines := strings.Split(rendered, "\n")
	for i, line := range lines {
		matches := imageLabelRe.FindAllStringIndex(line, -1)
		if len(matches) == 0 {
			continue
		}
		var b strings.Builder
		last := 0
		for _, m := range matches {
			b.WriteString(line[last:m[0]])
			// The label's closing reset would otherwise strip the surrounding
			// run's styling (e.g. a table row's background) for the rest of
			// the line, so re-enter it after the label.
			b.WriteString(style.Render(line[m[0]:m[1]]))
			b.WriteString(activeSGR(line[:m[0]]))
			last = m[1]
		}
		b.WriteString(line[last:])
		lines[i] = b.String()
	}
	return strings.Join(lines, "\n")
}

// activeSGR returns the SGR sequences still in effect at the end of s: every
// one since the last full reset.
func activeSGR(s string) string {
	seqs := sgrRe.FindAllString(s, -1)
	for i := len(seqs) - 1; i >= 0; i-- {
		if seqs[i] == "\x1b[0m" || seqs[i] == "\x1b[m" {
			seqs = seqs[i+1:]
			break
		}
	}
	return strings.Join(seqs, "")
}

func hasMeaningfulRenderedHTML(rendered string) bool {
	text := normalizeInlineSpacing(ansi.Strip(rendered))
	if text == "" {
		return false
	}
	lower := strings.ToLower(text)
	phrase := strings.TrimSpace(strings.NewReplacer("[", "", "]", "").Replace(lower))
	switch phrase {
	case "view in browser", "open in browser", "view this email in your browser", "unsubscribe", "manage preferences":
		return false
	}
	boilerplate := strings.NewReplacer(
		"[", " ",
		"]", " ",
		":", " ",
		"|", " ",
		"•", " ",
		"*", " ",
		"-", " ",
		"_", " ",
	).Replace(lower)
	words := strings.Fields(boilerplate)
	if len(words) == 0 {
		return false
	}
	contentWords := 0
	for _, word := range words {
		switch word {
		case "image", "logo", "icon", "spacer", "pixel", "tracking", "open", "view", "browser":
			continue
		default:
			contentWords++
		}
	}
	return contentWords > 0
}

func parseInlineStyle(raw string) map[string]string {
	declarations := make(map[string]string)
	for _, declaration := range strings.Split(raw, ";") {
		name, value, ok := strings.Cut(declaration, ":")
		if !ok {
			continue
		}
		name = strings.ToLower(strings.TrimSpace(name))
		value = strings.ToLower(strings.TrimSpace(value))
		value = strings.TrimSpace(strings.TrimSuffix(value, "!important"))
		if name != "" {
			declarations[name] = value
		}
	}
	return declarations
}

func hiddenByInlineStyle(style map[string]string) bool {
	if style["display"] == "none" {
		return true
	}
	if visibility := style["visibility"]; visibility == "hidden" || visibility == "collapse" {
		return true
	}
	if strings.Contains(style["mso-hide"], "all") {
		return true
	}
	return isZeroDimension(style["opacity"])
}

func isTrackingImage(selec *goquery.Selection) bool {
	style := parseInlineStyle(attrFirst(selec, "style"))
	width, widthOK := cssDimension(attrFirst(selec, "width"))
	if styled, ok := cssDimension(style["width"]); ok {
		width, widthOK = styled, true
	}
	height, heightOK := cssDimension(attrFirst(selec, "height"))
	if styled, ok := cssDimension(style["height"]); ok {
		height, heightOK = styled, true
	}
	return widthOK && heightOK && width <= 1 && height <= 1
}

func isZeroDimension(value string) bool {
	dimension, ok := cssDimension(value)
	return ok && dimension == 0
}

func cssDimension(value string) (float64, bool) {
	value = strings.ToLower(strings.TrimSpace(value))
	match := dimensionRe.FindStringSubmatch(value)
	if len(match) != 2 {
		return 0, false
	}
	dimension, err := strconv.ParseFloat(match[1], 64)
	return dimension, err == nil
}

func removeEmailSpacerElements(doc *goquery.Document) {
	doc.Find("td,th,div,p,span").Each(func(_ int, selec *goquery.Selection) {
		if !isEmailSpacerElement(selec) {
			return
		}
		selec.Remove()
	})
}

func isEmailSpacerElement(selec *goquery.Selection) bool {
	if selec.Children().Length() > 0 {
		onlySpacerImages := true
		selec.Children().EachWithBreak(func(_ int, child *goquery.Selection) bool {
			if child.Is("img") && isTrackingImage(child) {
				return true
			}
			onlySpacerImages = false
			return false
		})
		if !onlySpacerImages {
			return false
		}
	}
	text := strings.TrimSpace(strings.ReplaceAll(selec.Text(), "\u00a0", " "))
	if text != "" {
		return false
	}
	style := parseInlineStyle(attrFirst(selec, "style"))
	width, widthOK := cssDimension(attrFirst(selec, "width"))
	if styled, ok := cssDimension(style["width"]); ok {
		width, widthOK = styled, true
	}
	height, heightOK := cssDimension(attrFirst(selec, "height"))
	if styled, ok := cssDimension(style["height"]); ok {
		height, heightOK = styled, true
	}
	lineHeight, lineHeightOK := cssDimension(style["line-height"])
	if widthOK && width <= 1 {
		return true
	}
	if heightOK && height <= 1 {
		return true
	}
	if lineHeightOK && lineHeight <= 1 {
		return true
	}
	return false
}

func normalizeEmailQuotes(doc *goquery.Document) {
	doc.Find("div,section").Each(func(_ int, selec *goquery.Selection) {
		if selec.ParentsFiltered("blockquote").Length() > 0 || selec.Find("blockquote").Length() > 0 {
			return
		}
		identity := strings.ToLower(attrFirst(selec, "class") + " " + attrFirst(selec, "id"))
		quoted := false
		for _, marker := range []string{
			"gmail_quote", "yahoo_quoted", "protonmail_quote", "moz-cite-prefix",
			"divrplyfwdmsg", "appendonsend", "replyforwardmessage",
		} {
			if strings.Contains(identity, marker) {
				quoted = true
				break
			}
		}
		if !quoted {
			return
		}
		for _, node := range selec.Nodes {
			node.Data = "blockquote"
			node.DataAtom = atom.Blockquote
		}
	})
}

func normalizeEmailTables(doc *goquery.Document) {
	var tables []*goquery.Selection
	doc.Find("table").Each(func(_ int, table *goquery.Selection) {
		tables = append(tables, table)
	})
	for i := len(tables) - 1; i >= 0; i-- {
		if isRenderedDataTable(tables[i]) {
			continue
		}
		flattenLayoutTable(tables[i])
	}
}

// isRenderedDataTable reports whether the table survives normalization as a
// data table rather than being flattened as layout.
func isRenderedDataTable(table *goquery.Selection) bool {
	if !isDataTable(table) {
		return false
	}
	_, ok := emailTableRows(table)
	return ok
}

func isDataTable(table *goquery.Selection) bool {
	if strings.EqualFold(strings.TrimSpace(attrFirst(table, "role")), "table") {
		return true
	}
	if strings.TrimSpace(table.ChildrenFiltered("caption").Text()) != "" {
		return true
	}
	foundHeader := false
	table.Find("th").EachWithBreak(func(_ int, header *goquery.Selection) bool {
		foundHeader = selectionBelongsToTable(header, table)
		return !foundHeader
	})
	return foundHeader || isReceiptTable(table)
}

func flattenLayoutTable(table *goquery.Selection) {
	_ = table.SetAttr("data-tidemail-layout-table", "true")
	table.Find("td,th").Each(func(_ int, cell *goquery.Selection) {
		if selectionBelongsToTable(cell, table) {
			_ = cell.SetAttr("data-tidemail-layout-cell", "true")
		}
	})
	table.Find("thead,tbody,tfoot,tr,td,th").AddSelection(table).Each(func(_ int, selec *goquery.Selection) {
		if !selectionBelongsToTable(selec, table) {
			return
		}
		for _, node := range selec.Nodes {
			if node.DataAtom == atom.Td || node.DataAtom == atom.Th {
				node.AppendChild(&xhtml.Node{Type: xhtml.ElementNode, Data: "br", DataAtom: atom.Br})
			}
			node.Data = "div"
			node.DataAtom = atom.Div
		}
	})
}

func selectionBelongsToTable(selec, table *goquery.Selection) bool {
	owner := selec.Closest("table")
	return owner.Length() > 0 && table.Length() > 0 && owner.Get(0) == table.Get(0)
}

func tableTextRule(width int, plans map[int]imagePlan) md.Rule {
	return md.Rule{
		Filter: []string{"table"},
		Replacement: func(content string, selec *goquery.Selection, _ *md.Options) *string {
			if selec.Find("table").Length() > 0 || !isDataTable(selec) {
				return &content
			}
			// A table with a real resolved image (a marketing "card" or hero
			// banner laid out as a table, not genuine tabular data) keeps
			// normal recursive rendering, which already shows the image
			// correctly; the compact text-table layout has no way to place a
			// raster image and would otherwise silently collapse it to
			// "[image: alt text]".
			if tableHasEmittableImage(selec, plans) {
				return &content
			}

			rows, ok := emailTableRows(selec)
			if !ok {
				return &content
			}
			if len(rows) == 0 {
				return md.String("")
			}

			// Plain Markdown rendering reserves document padding as well as
			// code-block indentation. Leave room for both so it cannot wrap
			// already aligned columns a second time.
			tableWidth := max(1, width-6)
			lines := renderTextTable(rows, tableWidth, emailTableHasHeader(selec, rows))
			fence := "```"
			for strings.Contains(strings.Join(lines, "\n"), fence) {
				fence += "`"
			}
			lines = append([]string{fence}, lines...)
			lines = append(lines, fence)
			caption := normalizeInlineSpacing(selec.ChildrenFiltered("caption").Text())
			if caption != "" {
				lines = append([]string{"**" + caption + "**", ""}, lines...)
			}
			return md.String("\n\n" + strings.Join(lines, "\n") + "\n\n")
		},
	}
}

// tableHasEmittableImage reports whether a table contains an image whose
// plan resolved to a real picture, keyed by the data-tidemail-image index
// richmail.ExtractImages stamped on it.
func tableHasEmittableImage(table *goquery.Selection, plans map[int]imagePlan) bool {
	if len(plans) == 0 {
		return false
	}
	found := false
	table.Find("img").EachWithBreak(func(_ int, img *goquery.Selection) bool {
		idxStr, ok := img.Attr("data-tidemail-image")
		if !ok {
			return true
		}
		idx, err := strconv.Atoi(idxStr)
		if err != nil {
			return true
		}
		if plan, ok := plans[idx]; ok && plan.emit {
			found = true
			return false
		}
		return true
	})
	return found
}

// Keep block boundaries and image descriptions in their original cell order.
func tableCellText(cell *goquery.Selection) string {
	var out strings.Builder
	var walk func(*xhtml.Node)
	walk = func(n *xhtml.Node) {
		if n.Type == xhtml.TextNode {
			out.WriteString(n.Data)
			return
		}
		block := false
		switch n.Data {
		case "p", "div", "li", "ul", "ol", "br", "pre", "blockquote":
			block = true
		}
		if block {
			out.WriteByte('\n')
		}
		if n.Data == "img" {
			image := goquery.NewDocumentFromNode(n).Selection
			label := normalizeInlineSpacing(attrFirst(image, "alt", "title", "aria-label"))
			if label != "" && !isDecorativeImageLabel(label) {
				out.WriteString("[image: " + label + "]")
			}
		}
		for c := n.FirstChild; c != nil; c = c.NextSibling {
			walk(c)
		}
		if block {
			out.WriteByte('\n')
		}
	}
	for _, n := range cell.Nodes {
		walk(n)
	}
	var lines []string
	for _, line := range strings.Split(out.String(), "\n") {
		if line = normalizeInlineSpacing(line); line != "" {
			lines = append(lines, line)
		}
	}
	return strings.Join(lines, "\n")
}

func renderTextTable(rows [][]string, width int, header bool) []string {
	cols := 0
	for _, row := range rows {
		cols = max(cols, len(row))
	}
	if cols == 0 {
		return nil
	}

	separatorWidth := 3 * (cols - 1)
	desired := make([]int, cols)
	numeric := tableNumericColumns(rows, cols, header)
	for _, row := range rows {
		for col, cell := range row {
			desired[col] = max(desired[col], lipgloss.Width(cell))
		}
	}
	minimum := make([]int, cols)
	needed := separatorWidth
	for col := range desired {
		minimum[col] = max(1, min(12, desired[col]))
		if numeric[col] {
			minimum[col] = max(1, desired[col])
		}
		needed += minimum[col]
	}
	if width < needed {
		return renderStackedTable(rows, max(1, width), header)
	}
	// Reserve enough room for complete amounts and readable descriptions,
	// then distribute spare columns without expanding beyond the content.
	remaining := make([]int, cols)
	for col := range desired {
		remaining[col] = desired[col] - minimum[col] + 1
	}
	extra := allocateColumnWidths(remaining, width-needed+cols)
	columnWidths := make([]int, cols)
	for col := range desired {
		columnWidths[col] = minimum[col] + extra[col] - 1
	}
	var lines []string
	for rowIdx, row := range rows {
		wrapped := make([][]string, cols)
		rowHeight := 1
		for col := 0; col < cols; col++ {
			cell := ""
			if col < len(row) {
				cell = row[col]
			}
			for _, line := range strings.Split(cell, "\n") {
				wrapped[col] = append(wrapped[col], strings.Split(ansi.Hardwrap(ansi.Wordwrap(line, columnWidths[col], ""), columnWidths[col], true), "\n")...)
			}
			rowHeight = max(rowHeight, len(wrapped[col]))
		}
		for lineIdx := 0; lineIdx < rowHeight; lineIdx++ {
			cells := make([]string, cols)
			for col := 0; col < cols; col++ {
				cell := ""
				if lineIdx < len(wrapped[col]) {
					cell = wrapped[col][lineIdx]
				}
				pad := strings.Repeat(" ", max(0, columnWidths[col]-lipgloss.Width(cell)))
				cells[col] = cell + pad
				if numeric[col] {
					cells[col] = pad + cell
				}
			}
			lines = append(lines, strings.TrimRight(strings.Join(cells, " | "), " "))
		}
		if header && rowIdx == 0 {
			separators := make([]string, cols)
			for col := range separators {
				separators[col] = strings.Repeat("-", columnWidths[col])
			}
			lines = append(lines, strings.Join(separators, "-+-"))
		}
	}
	return lines
}

func allocateColumnWidths(desired []int, available int) []int {
	widths := make([]int, len(desired))
	for i := range widths {
		widths[i] = 1
		desired[i] = max(1, desired[i])
	}
	remaining := max(0, available-len(widths))
	for remaining > 0 {
		grew := false
		for i := range widths {
			if widths[i] >= desired[i] || remaining == 0 {
				continue
			}
			widths[i]++
			remaining--
			grew = true
		}
		if !grew {
			break
		}
	}
	return widths
}

func preformattedRule(width int) md.Rule {
	return md.Rule{
		Filter: []string{"pre"},
		Replacement: func(_ string, selec *goquery.Selection, _ *md.Options) *string {
			text := stripEmailInvisibles(strings.ReplaceAll(selec.Text(), "\r\n", "\n"))
			text = strings.Trim(text, "\n")
			if text == "" {
				return md.String("")
			}
			codeWidth := max(1, width-4)
			lines := strings.Split(text, "\n")
			for i, line := range lines {
				lines[i] = ansi.Hardwrap(line, codeWidth, true)
			}
			fence := "```"
			if strings.Contains(text, fence) {
				fence = "````"
			}
			return md.String("\n\n" + fence + "\n" + strings.Join(lines, "\n") + "\n" + fence + "\n\n")
		},
	}
}

// imagePlaceholderRuleWithPlans turns <img> elements into either a rich-image// marker (consumed by expandImageMarkers) or the historic alt-text placeholder.
// The marker path is only taken for images the plan decided to show, so a
// decorated or tracking image still disappears exactly as before.
func imagePlaceholderRuleWithPlans(plans map[int]imagePlan) md.Rule {
	return md.Rule{
		Filter: []string{"img"},
		Replacement: func(_ string, selec *goquery.Selection, _ *md.Options) *string {
			if marker, ok := planMarkerForImage(selec, plans); ok {
				return md.String("\n\n" + marker + "\n\n")
			}
			label := strings.TrimSpace(attrFirst(selec, "alt", "title", "aria-label"))
			if label == "" {
				return md.String(" ")
			}
			label = normalizeInlineSpacing(label)
			if isDecorativeImageLabel(label) {
				return md.String(" ")
			}
			placeholder := "[image: " + label + "]"
			return md.String("\n\n" + placeholder + "\n\n")
		},
	}
}

// planMarkerForImage returns the marker for an image the plan accepted. The
// data-tidemail-image attribute was stamped by richmail.ExtractImages, so the
// index addresses the matching plan exactly.
func planMarkerForImage(selec *goquery.Selection, plans map[int]imagePlan) (string, bool) {
	if len(plans) == 0 {
		return "", false
	}
	idxStr, ok := selec.Attr("data-tidemail-image")
	if !ok {
		return "", false
	}
	idx, err := strconv.Atoi(idxStr)
	if err != nil {
		return "", false
	}
	plan, ok := plans[idx]
	if !ok {
		return "", false
	}
	switch {
	case plan.emit:
		return imageMarker(imageMarkerImage, idx), true
	case plan.blocked:
		return imageMarker(imageMarkerBlock, idx), true
	case plan.loading:
		return imageMarker(imageMarkerLoad, idx), true
	}
	return "", false
}

func isDecorativeImageLabel(label string) bool {
	lower := strings.ToLower(strings.TrimSpace(label))
	if lower == "" || lower == "image" {
		return true
	}
	if imageIDLabelRe.MatchString(label) {
		return true
	}
	if strings.HasPrefix(lower, "commentor") {
		return true
	}
	for _, token := range []string{
		"avatar",
		"badge",
		"comment icon",
		"icon",
		"logo",
		"profile photo",
		"reaction",
		"share icon",
	} {
		if strings.Contains(lower, token) {
			return true
		}
	}
	return false
}

// buttonLink is a button-style anchor rendered as "[label]". The markdown stage
// keeps only the label, so the destination is carried alongside it and
// re-attached as an OSC 8 hyperlink once the body is fully rendered.
type buttonLink struct {
	href string // normalized like the LINKS list; "" when not linkable
}

// Each button label is bracketed by these two invisible, zero-width characters
// in the markdown, so the rendered output says exactly where every button
// starts and ends. Matching by label text instead would attach a link to an
// identical label in ordinary text (e.g. "[Open]" in a sentence before an Open
// button). Message content can never contain them: they are removed from the
// document before conversion, and the renderer removes every marker it emits.
const (
	buttonStartMarker = '\u2063' // INVISIBLE SEPARATOR
	buttonEndMarker   = '\u2064' // INVISIBLE PLUS
)

func buttonLinkRuleWithPlans(plans map[int]imagePlan, buttons *[]buttonLink) md.Rule {
	return md.Rule{
		Filter: []string{"a"},
		Replacement: func(content string, selec *goquery.Selection, _ *md.Options) *string {
			// A linked image with no text of its own is a hero/CTA banner.
			// Emit its block marker rather than collapsing it to "alt text".
			if marker, ok := anchorImageMarker(selec, plans); ok {
				return md.String("\n\n" + marker + "\n\n")
			}
			href := strings.TrimSpace(attrFirst(selec, "href"))
			text := normalizeInlineSpacing(htmlstd.UnescapeString(selec.Text()))
			imageLabel := firstUsefulImageLabel(selec)
			if text == "" {
				text = imageLabel
			}
			if text == "" {
				text = normalizeInlineSpacing(content)
			}
			if text == "" {
				text = normalizeInlineSpacing(attrFirst(selec, "aria-label", "title"))
			}
			if href == "" {
				return &content
			}
			if selec.Find("table,[data-tidemail-layout-table],div,p,ul,ol,blockquote,h1,h2,h3,h4,h5,h6").Length() > 0 {
				return md.String("\n\n" + content + "\n\n")
			}
			if !looksLikeButtonLink(selec) {
				if text == "" {
					return md.String(" ")
				}
				if imageLabel != "" && text == imageLabel {
					return md.String("\n\n[image: " + imageLabel + "]\n\n")
				}
				if isVisualOnlyLinkText(text, selec) {
					return md.String(" ")
				}
				return md.String(" " + text + " ")
			}
			if text == "" {
				return md.String(" ")
			}
			if isVisualOnlyLinkText(text, selec) {
				return md.String(" ")
			}
			label := "[" + removeButtonMarkers(text) + "]"
			if buttons == nil {
				return md.String(label)
			}
			*buttons = append(*buttons, buttonLink{href: cleanDetectedURL(href)})
			return md.String(string(buttonStartMarker) + label + string(buttonEndMarker))
		},
	}
}

// hyperlinkButtonLabels removes the button markers from rendered and, unless
// links are disabled, wraps the text between each pair in an OSC 8 hyperlink to
// that button's destination. The n-th start marker is the n-th button, so
// repeated labels always pair with their own target. A label that wrapped across
// lines is linked on every line it occupies. Like body URLs, this only gives the
// terminal a Ctrl+click target; TideMail itself never opens links from body
// clicks. Buttons without a safe http(s) target, or on an image placeholder row,
// stay plain text. OSC 8 and the markers are zero-width, so display width and
// wrapping are unchanged.
func hyperlinkButtonLabels(rendered string, buttons []buttonLink, noLinks bool) string {
	if !strings.ContainsRune(rendered, buttonStartMarker) && !strings.ContainsRune(rendered, buttonEndMarker) {
		return rendered
	}
	// Every marker comes from the button rule, one pair per recorded button.
	// Any other count means message text smuggled one in past the document
	// cleanup (e.g. a double-encoded entity); don't trust the boundaries then.
	if strings.Count(rendered, string(buttonStartMarker)) != len(buttons) ||
		strings.Count(rendered, string(buttonEndMarker)) != len(buttons) {
		noLinks = true
	}
	lines := strings.Split(rendered, "\n")
	next := 0     // index of the next button start marker
	current := -1 // button whose label is open across lines, or -1
	for r, line := range lines {
		var b strings.Builder
		b.Grow(len(line))
		segStart := -1 // byte offset in line where the open label's text began
		href := func() string {
			if noLinks || current < 0 || current >= len(buttons) || lineHasImagePlaceholder(line) {
				return ""
			}
			return buttons[current].href
		}
		flush := func(end int) {
			if segStart < 0 {
				return
			}
			seg := line[segStart:end]
			if u := href(); safeOSC8URI(u) && strings.TrimSpace(ansi.Strip(seg)) != "" {
				lead, body, trail := splitOuterSpace(seg)
				b.WriteString(lead + osc8Link(u, body, false) + trail)
			} else {
				b.WriteString(seg)
			}
			segStart = -1
		}
		if current >= 0 {
			segStart = 0
		}
		last := 0
		for i, ch := range line {
			switch ch {
			case buttonStartMarker:
				if segStart >= 0 {
					flush(i)
				} else {
					b.WriteString(line[last:i])
				}
				current = next
				next++
				segStart = i + len(string(ch))
				last = segStart
			case buttonEndMarker:
				if segStart >= 0 {
					flush(i)
				} else {
					b.WriteString(line[last:i])
				}
				current = -1
				last = i + len(string(ch))
			}
		}
		if segStart >= 0 {
			flush(len(line))
		} else {
			b.WriteString(line[last:])
		}
		lines[r] = b.String()
	}
	return strings.Join(lines, "\n")
}

// splitOuterSpace separates leading and trailing blank cells (and the escape
// codes around them) from a styled segment, so a hyperlink covers only the
// visible label, not indentation or line padding.
func splitOuterSpace(seg string) (lead, body, trail string) {
	start, end := -1, -1
	var state byte
	for i := 0; i < len(seg); {
		_, width, n, newState := ansi.DecodeSequence(seg[i:], state, nil)
		state = newState
		if n <= 0 {
			break
		}
		if width > 0 && strings.TrimSpace(seg[i:i+n]) != "" {
			if start < 0 {
				start = i
			}
			end = i + n
		}
		i += n
	}
	if start < 0 {
		return seg, "", ""
	}
	return seg[:start], seg[start:end], seg[end:]
}

func removeButtonMarkers(s string) string {
	if !strings.ContainsRune(s, buttonStartMarker) && !strings.ContainsRune(s, buttonEndMarker) {
		return s
	}
	return strings.Map(func(r rune) rune {
		if r == buttonStartMarker || r == buttonEndMarker {
			return -1
		}
		return r
	}, s)
}

// stripButtonMarkersFromDocument removes the button marker characters from all
// message text and attribute values before conversion, so a message cannot
// forge or shift button boundaries.
func stripButtonMarkersFromDocument(selec *goquery.Selection) {
	strip := removeButtonMarkers
	var walk func(*xhtml.Node)
	walk = func(n *xhtml.Node) {
		if n.Type == xhtml.TextNode {
			n.Data = strip(n.Data)
		}
		for i := range n.Attr {
			n.Attr[i].Val = strip(n.Attr[i].Val)
		}
		for c := n.FirstChild; c != nil; c = c.NextSibling {
			walk(c)
		}
	}
	for _, n := range selec.Nodes {
		walk(n)
	}
}

// anchorImageMarker returns a block marker for a linked image whose plan
// resolved, so a hero banner (or a banner-with-caption "card", common in
// marketing mail) stays a real image rather than collapsing to alt text or
// to the caption alone. A caption alongside the image is kept, appended after
// the marker, instead of replacing it.
func anchorImageMarker(selec *goquery.Selection, plans map[int]imagePlan) (string, bool) {
	if len(plans) == 0 {
		return "", false
	}
	var marker string
	selec.Find("img").EachWithBreak(func(_ int, img *goquery.Selection) bool {
		m, ok := planMarkerForImage(img, plans)
		if !ok {
			return true
		}
		marker = m
		return false
	})
	if marker == "" {
		return "", false
	}
	caption := normalizeInlineSpacing(strings.TrimSpace(htmlstd.UnescapeString(selec.Text())))
	if caption == "" {
		return marker, true
	}
	return marker + "\n\n" + caption, true
}

func firstUsefulImageLabel(selec *goquery.Selection) string {
	label := ""
	selec.Find("img").EachWithBreak(func(_ int, image *goquery.Selection) bool {
		candidate := normalizeInlineSpacing(attrFirst(image, "alt", "title", "aria-label"))
		if candidate == "" || isDecorativeImageLabel(candidate) {
			return true
		}
		label = candidate
		return false
	})
	return label
}

func isVisualOnlyLinkText(text string, selec *goquery.Selection) bool {
	text = strings.TrimSpace(text)
	if len([]rune(text)) != 1 {
		return false
	}
	style := strings.ToLower(attrFirst(selec, "style"))
	return strings.Contains(style, "display:inline-block") ||
		strings.Contains(style, "display: inline-block")
}

func attrFirst(selec *goquery.Selection, names ...string) string {
	for _, name := range names {
		if v, ok := selec.Attr(name); ok && strings.TrimSpace(v) != "" {
			return v
		}
	}
	return ""
}

func looksLikeButtonLink(selec *goquery.Selection) bool {
	style := strings.ToLower(attrFirst(selec, "style"))
	className := strings.ToLower(attrFirst(selec, "class"))
	role := strings.ToLower(attrFirst(selec, "role"))
	return strings.Contains(className, "button") ||
		strings.Contains(className, "btn") ||
		strings.Contains(className, "cta") ||
		role == "button" ||
		strings.Contains(style, "display:inline-block") ||
		strings.Contains(style, "display: inline-block") ||
		strings.Contains(style, "background") && strings.Contains(style, "padding") ||
		hasArrowCTAText(selec) ||
		isBlockLinkInColoredCell(selec, style)
}

// hasArrowCTAText reports a text link styled as a call to action by a trailing
// arrow, such as a newsletter's "Read the story →". A lone arrow is a
// decoration, not a label, and a linked image is handled by the image rules.
func hasArrowCTAText(selec *goquery.Selection) bool {
	if selec.Find("img").Length() > 0 {
		return false
	}
	text := strings.TrimSpace(normalizeInlineSpacing(htmlstd.UnescapeString(selec.Text())))
	for _, arrow := range []string{"→", "›", "»", ">"} {
		if label, ok := strings.CutSuffix(text, arrow); ok {
			return strings.IndexFunc(label, unicode.IsLetter) >= 0
		}
	}
	return false
}

// isBlockLinkInColoredCell reports a button drawn by its table cell: the
// anchor fills the cell with padding, and the cell carries the colour. Email
// builders often use it because Outlook ignores backgrounds on anchors.
func isBlockLinkInColoredCell(selec *goquery.Selection, style string) bool {
	if !strings.Contains(style, "display:block") && !strings.Contains(style, "display: block") {
		return false
	}
	if !strings.Contains(style, "padding") {
		return false
	}
	// Layout normalization turns table cells into marked divs that keep their
	// attributes, so accept either form.
	cell := selec.Parent()
	if cell.Length() == 0 || !cell.Is("td,th,[data-tidemail-layout-cell]") {
		return false
	}
	if strings.TrimSpace(attrFirst(cell, "bgcolor")) != "" {
		return true
	}
	return strings.Contains(strings.ToLower(attrFirst(cell, "style")), "background")
}

// spanStyleRule returns a Rule that converts <span style="..."> CSS properties
// into markdown formatting. Handles font-weight (bold), font-style (italic),
// and their combination. Always returns content (styled or plain) since span
// has no default fallback rule in the library.
func spanStyleRule() md.Rule {
	return md.Rule{
		Filter: []string{"span"},
		Replacement: func(content string, selec *goquery.Selection, _ *md.Options) *string {
			style, ok := selec.Attr("style")
			if !ok || style == "" {
				return &content
			}
			style = strings.ToLower(style)

			isBold := strings.Contains(style, "font-weight:bold") ||
				strings.Contains(style, "font-weight: 700") ||
				strings.Contains(style, "font-weight:700") ||
				strings.Contains(style, "font-weight:bold ") ||
				func() bool {
					// Check for font-weight: 600, 800, 900 etc.
					for _, w := range []string{"600", "700", "800", "900"} {
						if strings.Contains(style, "font-weight:"+w) ||
							strings.Contains(style, "font-weight: "+w) {
							return true
						}
					}
					return false
				}()

			isItalic := strings.Contains(style, "font-style:italic") ||
				strings.Contains(style, "font-style:italic ") ||
				strings.Contains(style, "font-style:oblique") ||
				strings.Contains(style, "font-style:oblique ") ||
				strings.Contains(style, "font-style: italic") ||
				strings.Contains(style, "font-style: oblique")

			if isBold && isItalic {
				return md.String("**_" + content + "_**")
			}
			if isBold {
				return md.String("**" + content + "**")
			}
			if isItalic {
				return md.String("_" + content + "_")
			}
			return &content
		},
	}
}

func isNumberedListItem(s string) bool {
	_, _, ok := splitNumberedListItem(s)
	return ok
}

func splitNumberedListItem(s string) (num, body string, ok bool) {
	s = strings.TrimSpace(s)
	if s == "" {
		return "", "", false
	}
	i := 0
	for i < len(s) && s[i] >= '0' && s[i] <= '9' {
		i++
	}
	if i == 0 || i+1 >= len(s) || s[i] != '.' || s[i+1] != ' ' {
		return "", "", false
	}
	body = strings.TrimSpace(s[i+2:])
	if body == "" {
		return "", "", false
	}
	return s[:i], body, true
}

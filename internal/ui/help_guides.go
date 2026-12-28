package ui

import (
	"embed"
	"html"
	"slices"
	"strconv"
	"strings"
	"sync"
	"unicode"

	"github.com/yuin/goldmark"
	"github.com/yuin/goldmark/ast"
	"github.com/yuin/goldmark/extension"
	table "github.com/yuin/goldmark/extension/ast"
	"github.com/yuin/goldmark/text"
)

// Only the articles ship in the binary. Screenshots and diagrams have text
// descriptions here; the online edition has the pictures.
//
//go:embed guides/*.md
var guideFiles embed.FS

const guideRoot = "https://mylivelab.com/tide/tidemail/help/"

type guidePage struct {
	slug   string
	blocks []guideBlock
}

func (p *guidePage) onlineURL() string {
	if p.slug == "index" {
		return guideRoot
	}
	return guideRoot + p.slug + "/"
}

// A block is a paragraph, heading, list item, table row or code block. Search
// the unwrapped text so a phrase can span source lines and terminal rows.
type guideBlock struct {
	text, folded string
	anchor       string
	code, gap    bool
	marks        []guideMark
}

type guideMark struct {
	start, end int // byte range in the block
	target     string
}

// Parse once, only when someone first opens Guides. Keep the everyday tasks
// in reading order, then include all remaining reference pages by filename.
var guideLibrary = sync.OnceValue(func() []helpSection {
	order := strings.Fields(`index getting-started installation first-run accounts-and-authentication
		reading-mail searching-mail conversations folders tags deleting-and-undo
		needs-you-and-waiting-on-them filters retention writing-mail attachments
		sending-and-the-outbox sending-identities contacts keyboard-shortcuts settings themes
		configuration-files troubleshooting screenshots plugins plugin-catalog
		pgp-encryption-and-signing cli-reference architecture
		plugin-overview plugin-getting-started plugin-api plugin-ui`)
	entries, err := guideFiles.ReadDir("guides")
	if err != nil {
		panic(err)
	}
	parser := goldmark.New(goldmark.WithExtensions(extension.Table)).Parser()
	sections := make([]helpSection, 0, len(entries))
	for _, file := range entries {
		source, err := guideFiles.ReadFile("guides/" + file.Name())
		if err != nil {
			panic(err)
		}
		page := &guidePage{slug: strings.TrimSuffix(file.Name(), ".md")}
		page.parse(parser.Parse(text.NewReader(source)), source)
		name := page.blocks[0].text
		if page.slug == "index" {
			name = "Guide home"
		}
		sections = append(sections, helpSection{name: name, guide: page})
	}
	rank := func(s helpSection) int {
		if i := slices.Index(order, s.guide.slug); i >= 0 {
			return i
		}
		return len(order)
	}
	slices.SortStableFunc(sections, func(a, b helpSection) int { return rank(a) - rank(b) })
	return sections
})

func guideSections(query string) []helpSection {
	if query == "" {
		return guideLibrary()
	}
	// Prefer titles and headings over mentions in the body of another guide.
	var titles, headings, mentions []helpSection
	for _, section := range guideLibrary() {
		if strings.Contains(section.guide.blocks[0].folded, query) {
			titles = append(titles, section)
			continue
		}
		body := false
		for _, block := range section.guide.blocks[1:] {
			if !strings.Contains(block.folded, query) {
				continue
			}
			if block.anchor != "" {
				headings = append(headings, section)
				body = false
				break
			}
			body = true
		}
		if body {
			mentions = append(mentions, section)
		}
	}
	return append(append(titles, headings...), mentions...)
}

func guideAnchor(title string) string {
	return strings.Map(func(r rune) rune {
		switch {
		case r == ' ':
			return '-'
		case r == '-' || r == '_' || unicode.IsLetter(r) || unicode.IsDigit(r):
			return unicode.ToLower(r)
		}
		return -1
	}, title)
}

// Flatten Markdown into reflowable text, retaining the locations of emphasis
// and links. In particular, a wide table becomes a series of wrapping rows,
// rather than losing its last columns off the edge of a terminal.
func (p *guidePage) parse(root ast.Node, src []byte) {
	// The walker never returns an error.
	ast.Walk(root, func(n ast.Node, entering bool) (ast.WalkStatus, error) { //nolint:errcheck
		if !entering {
			return ast.WalkContinue, nil
		}
		block := guideBlock{gap: n.HasBlankPreviousLines()}
		switch node := n.(type) {
		case *ast.CodeBlock, *ast.FencedCodeBlock:
			block.code = true
			block.text = expandTabs(strings.TrimSuffix(string(n.Lines().Value(src)), "\n"), 4)
		case *ast.Heading, *ast.Paragraph, *ast.TextBlock, *table.TableHeader, *table.TableRow:
			var buf strings.Builder
			if item, ok := n.Parent().(*ast.ListItem); ok && item.FirstChild() == n {
				list := item.Parent().(*ast.List)
				if list.IsOrdered() {
					num := list.Start
					for s := item.PreviousSibling(); s != nil; s = s.PreviousSibling() {
						num++
					}
					buf.WriteString(strconv.Itoa(num) + ". ")
				} else {
					buf.WriteString("• ")
				}
			}
			block.inline(&buf, n, src)
			block.text = buf.String()
			switch node.(type) {
			case *ast.Heading:
				block.anchor = guideAnchor(block.text)
				block.gap = true
			case *table.TableHeader:
				block.gap = true
				block.marks = []guideMark{{0, len(block.text), ""}}
			}
		default:
			return ast.WalkContinue, nil
		}
		if block.text != "" {
			block.folded = strings.ToLower(block.text)
			p.blocks = append(p.blocks, block)
		}
		return ast.WalkSkipChildren, nil
	})
}

func (b *guideBlock) inline(buf *strings.Builder, parent ast.Node, src []byte) {
	for child := parent.FirstChild(); child != nil; child = child.NextSibling() {
		start := buf.Len()
		switch n := child.(type) {
		case *ast.Text:
			s := string(n.Segment.Value(src))
			if !n.IsRaw() {
				s = html.UnescapeString(unescapeMarkdown(s))
			}
			buf.WriteString(s)
			if n.SoftLineBreak() || n.HardLineBreak() {
				buf.WriteByte(' ')
			}
		case *ast.String:
			buf.Write(n.Value)
		case *ast.AutoLink:
			buf.Write(n.Label(src))
			b.marks = append(b.marks, guideMark{start, buf.Len(), string(n.URL(src))})
		case *ast.Image:
			buf.WriteString("Image: ")
			b.inline(buf, child, src)
		case *table.TableCell:
			if n.PreviousSibling() != nil {
				buf.WriteString("  │  ")
			}
			b.inline(buf, child, src)
		case *ast.Link:
			before := len(b.marks)
			b.inline(buf, child, src)
			b.marks = append(b.marks[:before], guideMark{start, buf.Len(), string(n.Destination)})
		case *ast.Emphasis, *ast.CodeSpan:
			before := len(b.marks)
			b.inline(buf, child, src)
			if before == len(b.marks) {
				b.marks = append(b.marks, guideMark{start, buf.Len(), ""})
			}
		default:
			b.inline(buf, child, src)
		}
	}
}

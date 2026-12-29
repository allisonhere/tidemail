package smtp

import (
	"bytes"

	"github.com/yuin/goldmark/ast"
	"github.com/yuin/goldmark/text"
)

// Span is a byte range of a message's source text.
type Span struct{ Start, End int }

// LinkSpans returns the parts of Markdown text that MarkdownToHTML turns into
// links, in order: bare addresses and the labels of [label](address) links. It
// parses with the same converter, so code and escaped text are left out exactly
// when they are in the sent message.
func LinkSpans(md string) []Span {
	source := []byte(md)
	var spans []Span
	add := func(part []byte) {
		// The parser hands back slices of source; what is left of its capacity
		// tells where one starts.
		start := cap(source) - cap(part)
		if len(part) == 0 || start < 0 || start+len(part) > len(source) || !bytes.Equal(source[start:start+len(part)], part) {
			return
		}
		spans = append(spans, Span{start, start + len(part)})
	}
	doc := markdownConverter.Parser().Parse(text.NewReader(source))
	inLink := 0
	_ = ast.Walk(doc, func(n ast.Node, entering bool) (ast.WalkStatus, error) {
		switch n := n.(type) {
		case *ast.Link:
			if entering {
				inLink++
			} else {
				inLink--
			}
		case *ast.AutoLink:
			if entering {
				add(n.Label(source))
			}
		case *ast.Text:
			if entering && inLink > 0 {
				add(n.Segment.Value(source))
			}
		}
		return ast.WalkContinue, nil
	})
	return spans
}

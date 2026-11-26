package smtp

import (
	"bytes"

	"github.com/yuin/goldmark/ast"
	"github.com/yuin/goldmark/renderer"
	"github.com/yuin/goldmark/util"
)

// rawHTMLAsText sends anything goldmark reads as raw HTML as the literal text
// the writer typed. Its default is to replace it with a comment, so "<name>"
// vanished from the HTML part while staying in the plain one. Escaping keeps
// the words without ever passing markup through.
type rawHTMLAsText struct{}

func (rawHTMLAsText) RegisterFuncs(reg renderer.NodeRendererFuncRegisterer) {
	reg.Register(ast.KindRawHTML, renderInlineRawHTML)
	reg.Register(ast.KindHTMLBlock, renderRawHTMLBlock)
}

func renderInlineRawHTML(w util.BufWriter, source []byte, node ast.Node, entering bool) (ast.WalkStatus, error) {
	if !entering {
		return ast.WalkContinue, nil
	}
	segments := node.(*ast.RawHTML).Segments
	for i := 0; i < segments.Len(); i++ {
		segment := segments.At(i)
		_, _ = w.Write(util.EscapeHTML(segment.Value(source)))
	}
	return ast.WalkSkipChildren, nil
}

// renderRawHTMLBlock writes the block as one paragraph, keeping its line breaks.
func renderRawHTMLBlock(w util.BufWriter, source []byte, node ast.Node, entering bool) (ast.WalkStatus, error) {
	if !entering {
		return ast.WalkContinue, nil
	}
	block := node.(*ast.HTMLBlock)
	var text bytes.Buffer
	lines := block.Lines()
	for i := 0; i < lines.Len(); i++ {
		line := lines.At(i)
		text.Write(line.Value(source))
	}
	if block.HasClosure() {
		text.Write(block.ClosureLine.Value(source))
	}
	escaped := util.EscapeHTML(bytes.TrimRight(text.Bytes(), "\r\n"))
	_, _ = w.WriteString("<p>")
	_, _ = w.Write(bytes.ReplaceAll(escaped, []byte("\n"), []byte("<br>\n")))
	_, _ = w.WriteString("</p>\n")
	return ast.WalkContinue, nil
}

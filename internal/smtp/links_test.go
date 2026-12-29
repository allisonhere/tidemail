package smtp

import (
	"slices"
	"strings"
	"testing"
)

func TestLinkSpansMatchTheSentHTML(t *testing.T) {
	for md, want := range map[string][]string{
		"See https://example.com/a, ok.":                        {"https://example.com/a"},
		"日本 www.example.com x":                                  {"www.example.com"},
		"mail me@example.com":                                   {"me@example.com"},
		"<https://example.com/b>":                               {"https://example.com/b"},
		"[the **docs**](https://example.com) https://e.org":     {"the ", "docs", "https://e.org"},
		"`https://example.com` and example.com":                 nil,
		"```\nhttps://example.com\n```":                         nil,
		"    https://example.com":                               nil,
		"> quoted https://example.com/q\n\n- https://a.example": {"https://example.com/q", "https://a.example"},
		"": nil,
	} {
		var got []string
		for _, s := range LinkSpans(md) {
			got = append(got, md[s.Start:s.End])
		}
		if !slices.Equal(got, want) {
			t.Errorf("%q: links = %q, want %q", md, got, want)
		}
		if linked := strings.Contains(MarkdownToHTML(md), "<a href"); linked != (len(want) > 0) {
			t.Errorf("%q: the sent HTML disagrees: %s", md, MarkdownToHTML(md))
		}
	}
}

package htmllayout

import (
	"strings"
	"testing"

	"golang.org/x/net/html"
)

// shownText returns the text of a document's body that its CSS does not hide.
func shownText(root *html.Node) string {
	styles := Cascade(root, HidingProperty)
	var sb strings.Builder
	var walk func(*html.Node)
	walk = func(n *html.Node) {
		if Hidden(styles[n]) || n.Data == "style" {
			return
		}
		if n.Type == html.TextNode {
			sb.WriteString(n.Data)
		}
		for c := n.FirstChild; c != nil; c = c.NextSibling {
			walk(c)
		}
	}
	walk(root)
	return sb.String()
}

func TestSelectors(t *testing.T) {
	const body = `<div class="x y"><p id="i">one</p><!-- c --><p class="sm:hidden x" title="a, b">two</p><b>three</b></div>`
	for sel, want := range map[string]string{
		"p":                                 "three",
		"div > p, u + #body":                "three",
		"u:bogus, .y b":                     "onetwo",
		"p+p":                               "onethree",
		"p ~ b":                             "onetwo",
		"b ~ p":                             "onetwothree",
		"#i#i:not(.x)":                      "twothree",
		`.sm\:hidden`:                       "onethree",
		`p[title="a, b"]`:                   "onethree",
		"p:nth-child(2n + 1)":               "twothree",
		"> p":                               "onetwothree",
		"p >":                               "onetwothree",
		"p > > b":                           "onetwothree",
		"p:hover":                           "onetwothree",
		"p:has(b), p:not(div p), b":         "onetwo",
		"p:not(), p:not(.x, ), b":           "onetwo",
		".x.y .x":                           "onethree",
		"div p:first-of-type, p:last-child": "twothree",
		`p:not([title="New order"])`:        "three",
		`p:not([title="a, b"])`:             "twothree",
		"p:not(.y > .x)":                    "twothree",
		"p:not(.z .x):not(.x)":              "twothree",
		`p[title=":has("], p[title="a, b"]`: "onethree",
	} {
		if got := shownText(parse(t, "<style>"+sel+"{display:none}</style>"+body)); got != want {
			t.Errorf("%s hides all but %q, want %q", sel, got, want)
		}
	}
}

// A stylesheet over a limit is dropped whole: with only its first rules applied,
// text that a later rule shows again would stay hidden.
func TestOversizedStylesheetIsIgnoredWhole(t *testing.T) {
	const hide, show = ".a{display:none}", ".a{display:block}"
	text := `<p class="a">shown</p><p class="b">hidden</p><p style="display:none">inline</p>`
	for name, src := range map[string]string{
		"rules":     "<style>" + hide + strings.Repeat("*{opacity:1}", 43000) + show + "</style>" + strings.Repeat("<b></b>", 25000),
		"work":      "<style>" + hide + strings.Repeat("*{opacity:1}", 10000) + show + "</style>" + strings.Repeat("<b></b>", 25000),
		"selector":  "<style>.b{display:none} i" + strings.Repeat(" b", 12) + "{opacity:1}</style>" + strings.Repeat("<b>", 100) + strings.Repeat("</b>", 100),
		"negation":  "<style>.b{display:none} b:not(i" + strings.Repeat(" b", 12) + "){opacity:1}</style>" + strings.Repeat("<b>", 100) + strings.Repeat("</b>", 100),
		"unlimited": "<style>" + hide + show + ".b{display:none}</style>",
	} {
		want := "shownhidden"
		if name == "unlimited" {
			want = "shown"
		}
		if got := shownText(parse(t, src+text)); got != want {
			t.Errorf("%s: shows %q, want %q", name, got, want)
		}
	}
}

func TestCascadeWorkIsBounded(t *testing.T) {
	rules := strings.Repeat("*{opacity:1}", 10000)
	root := parse(t, "<style>"+rules+"</style>"+strings.Repeat("<b>x</b>", 25000))
	parsed, ok := stylesheetRules(root, HidingProperty)
	if !ok {
		t.Fatal("10,000 rules should be accepted")
	}
	ix := newRuleIndex(parsed)
	if _, ok := ix.cascade(root, HidingProperty); ok || ix.work < -100 {
		t.Fatalf("cascade did not stop at its limit: complete=%t, work left %d", ok, ix.work)
	}
}

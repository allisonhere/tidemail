package htmllayout

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"golang.org/x/net/html"
)

func parse(t testing.TB, src string) *html.Node {
	t.Helper()
	doc, err := html.Parse(strings.NewReader(src))
	if err != nil {
		t.Fatal(err)
	}
	return doc
}

func testOptions(width int) Options {
	return Options{
		Width: width, BracketButtons: true,
		Link: func(n *html.Node) string { return attr(n, "href") },
	}
}

func text(res Result) string {
	lines := make([]string, len(res.Lines))
	for i, line := range res.Lines {
		lines[i] = strings.TrimRight(lineText(line), " ")
	}
	return strings.Join(lines, "\n")
}

func TestRender(t *testing.T) {
	const words = "Some words that are long enough to wrap inside a narrow column of text."
	for name, tc := range map[string]struct {
		width     int
		src, want string
	}{
		"line breaks and paragraphs": {40, `<p>One<br>two</p><p>Three
			four</p>`, "One\ntwo\n\nThree four"},
		"hidden by class, id and inline override": {40,
			`<style>.pre{display:none} #x{visibility:hidden} .back{display:none}</style><div class="pre">secret</div><p id="x">secret</p><p class="back" style="display:block">shown</p>`,
			"shown"},
		"phone rules stay off, desktop rules apply": {40,
			`<style>@media (max-width:600px){.a{display:none}} @media screen and (min-width:480px){.b{display:none}} @media (prefers-color-scheme:dark){.a{display:none}}</style><p class="a">desktop</p><p class="b">phone</p>`,
			"desktop"},
		"important beats inline":             {40, `<style>.m{display:none!important}</style><p class="m" style="display:block">phone copy</p><p>body</p>`, "body"},
		"zero font is hidden until restored": {40, `<div style="font-size:0">gone<span style="font-size:14px">kept</span></div>`, "kept"},
		"centered and right aligned":         {20, `<p align="center">mid</p><p style="text-align:right">end</p>`, "        mid\n\n                 end"},
		"cells side by side": {60,
			`<table width="100%"><tr><td width="50%"><b>Left</b><br>one</td><td width="50%"><b>Right</b><br>two</td></tr></table>`,
			"Left                           Right\none                            two"},
		"narrow cells stack": {30,
			`<table><tr><td><b>Left</b><br>` + words + `</td><td><b>Right</b><br>` + words + `</td></tr></table>`,
			"Left\nSome words that are long\nenough to wrap inside a narrow\ncolumn of text.\n\nRight\nSome words that are long\nenough to wrap inside a narrow\ncolumn of text."},
		"responsive columns": {60,
			`<style>@media (min-width:480px){.half{width:50%!important}}</style><div><div class="half" style="display:inline-block;width:100%"><p>Left</p></div> <div class="half" style="display:inline-block;width:100%"><p>Right</p></div></div>`,
			"Left                           Right"},
		"floated tables": {60, `<table align="left" width="290"><tr><td>Left</td></tr></table><table align="right" width="290"><tr><td>Right</td></tr></table>`,
			"Left                           Right"},
		"amounts line up under their heading": {40,
			`<table border="1"><tr><th>Item</th><th>Price</th></tr><tr><td>Tea</td><td>$4.50</td></tr><tr><td>Cake</td><td>$12.00</td></tr></table>`,
			"Item    Price\n─────────────\nTea     $4.50\nCake   $12.00"},
		"a wide table becomes records": {30,
			`<table border="1"><tr><th>Reference</th><th>Description</th><th>Destination</th></tr><tr><td>AB1234567</td><td>Refrigerator</td><td>Johannesburg</td></tr></table>`,
			"Reference    AB1234567\nDescription  Refrigerator\nDestination  Johannesburg"},
		"rowspan keeps its neighbors beside it": {40,
			`<table><tr><td rowspan="2">Side</td><td>One</td></tr><tr><td>Two</td></tr></table>`, "Side   One\n       Two"},
		"nested lists": {40, `<ol start="3"><li>Third<ul><li>inner</ul><li>Fourth wraps under its own text, not the number</ol>`,
			"3. Third\n   ◦ inner\n4. Fourth wraps under its own text, not\n   the number"},
		"nested quotes": {30, `<blockquote>Outer<blockquote>Inner words that wrap around</blockquote></blockquote>`,
			"│ Outer\n│\n│ │ Inner words that wrap\n│ │ around"},
		"preformatted":               {40, "<pre>if x {\n\ty()\n}</pre>", "if x {\n    y()\n}"},
		"button from its cell":       {40, `<table><tr><td bgcolor="#e01e5a"><a href="https://e.com" style="display:block;padding:12px">Buy</a></td></tr></table>`, "[Buy]"},
		"plain link is not a button": {40, `<p><a href="https://e.com">Read</a> it</p>`, "Read it"},
		"Japanese breaks between characters, not before a full stop": {10, `<p>日本語です。次</p>`, "日本語で\nす。次"},
		"a word wider than the line":                                 {8, `<p>abcdefghijkl</p>`, "abcdefgh\nijkl"},
		"divider from an empty bordered block":                       {10, `<p>a</p><p style="border-top:1px solid #ddd"></p><p>b</p>`, "a\n\n──────────\n\nb"},
		"a banner needs no divider":                                  {12, `<p>a</p><hr><div style="background:#1a5fb4">Sale</div><hr><p>b</p>`, "a\n\n  Sale\n\nb"},
		"a word in a divider": {20,
			`<table width="100%"><tr><td><div style="border-top:1px solid #ddd"></div></td><td>or</td><td><div style="border-top:1px solid #ddd"></div></td></tr></table>`,
			"──────── or ────────"},
		"a line beside a heading": {20,
			`<table width="100%"><tr><td>Details</td><td><div style="border-top:1px solid #ddd"></div></td></tr></table>`,
			"Details ────────────"},
		"no divider at either end": {10, `<hr><p>a</p><hr>`, "a"},
	} {
		t.Run(name, func(t *testing.T) {
			if got := text(Render(parse(t, tc.src), testOptions(tc.width))); got != tc.want {
				t.Errorf("got\n%s\n\nwant\n%s", got, tc.want)
			}
		})
	}
}

// trackerMail is a delivery tracker: each step is a small icon on a disc
// between two thin strips, which are blank at either end.
func trackerMail() string {
	strip := func(bg string) string {
		if bg == "" {
			return `<td width="50%"><table width="100%"><tr><td height="4"></td></tr></table></td>`
		}
		return `<td width="50%"><table width="100%"><tr><td height="7"></td></tr><tr><td height="4" style="background:` + bg +
			`"><div style="height:0;background:` + bg + `;border-bottom:4px solid ` + bg + `"></div></td></tr></table></td>`
	}
	step := func(left, disc, right, label string) string {
		return `<td width="25%" valign="top"><table width="100%"><tr><td><table width="100%"><tr>` + strip(left) +
			`<td><div style="background:` + disc + `"><img ` + ImageAttr + `="0" width="19" alt="Step"></div></td>` + strip(right) +
			`</tr></table></td></tr><tr><td style="text-align:center">` + label + `</td></tr></table></td>`
	}
	const done, todo = "#1196AB", "#E9E7E7"
	return `<table width="100%"><tr>` + step("", done, done, "Ordered") + step(done, done, done, "Shipped") +
		step(todo, todo, todo, "Out") + step(todo, todo, "", "Delivered") + `</tr></table>`
}

func TestRenderDrawsATrackerAsOneLine(t *testing.T) {
	for name, tc := range map[string]struct {
		plain bool
		want  string
	}{
		"styled": {false, "     ●━━━━━━━━━━━━━●━━━━━━━━─────○─────────────○\n  Ordered       Shipped         Out        Delivered"},
		"plain":  {true, "     *=============*========-----o-------------o\n  Ordered       Shipped         Out        Delivered"},
	} {
		t.Run(name, func(t *testing.T) {
			opts := testOptions(56)
			opts.Plain = tc.plain
			opts.ImageText = func(int) string { return "Step" }
			res := Render(parse(t, trackerMail()), opts)
			if got := text(res); got != tc.want {
				t.Errorf("got\n%s\n\nwant\n%s", got, tc.want)
			}
			for _, line := range res.Lines {
				for _, s := range line {
					if s.Style.BG.Set {
						t.Errorf("%q is painted", s.Text)
					}
				}
			}
			for _, s := range res.Lines[0] {
				finished := strings.ContainsAny(s.Text, "●━*=")
				if finished != (s.Style.FG == Color{R: 0x11, G: 0x96, B: 0xab, Set: true}) {
					t.Errorf("%q has the wrong color: %+v", s.Text, s.Style)
				}
			}
		})
	}
	for width := 1; width < 90; width++ {
		checkFits(t, trackerMail(), width)
	}
}

func TestRenderKeepsColorsAndLinks(t *testing.T) {
	src := `<style>.price{color:#c01c28}</style><table><tr><td bgcolor="#1a5fb4" style="color:#fff">Sale</td></tr></table>
		<p><span class="price">$5</span> <a href="https://e.com/a">Shop <b>now</b></a></p>`
	found := map[string]Style{}
	for _, line := range Render(parse(t, src), testOptions(40)).Lines {
		for _, s := range line {
			found[strings.TrimSpace(s.Text)] = s.Style
		}
	}
	if bg := found["Sale"].BG; bg != (Color{0x1a, 0x5f, 0xb4, true}) {
		t.Errorf("banner background = %+v", bg)
	}
	if fg := found["$5"].FG; fg != (Color{0xc0, 0x1c, 0x28, true}) {
		t.Errorf("price color = %+v", fg)
	}
	if found["Shop"].Link != "https://e.com/a" || found["now"].Link != "https://e.com/a" || !found["now"].Bold {
		t.Errorf("link styles = %+v", found)
	}
}

func TestRenderPlacesImagesInTheirColumns(t *testing.T) {
	opts := testOptions(40)
	opts.ImageSize = func(index, avail int) (int, int, bool) { return min(10, avail), 4, index < 2 }
	opts.ImageText = func(int) string { return "[image: map]" }
	res := Render(parse(t, `<table><tr><td><img data-tidemail-image="0"></td><td>Beside</td></tr></table>
		<p align="center"><img data-tidemail-image="1"></p><p><img data-tidemail-image="2"></p>`), opts)
	want := []Placement{{Image: 0, Line: 0, Col: 0, Cols: 10, Rows: 4}, {Image: 1, Line: 5, Col: 15, Cols: 10, Rows: 4}}
	if fmt.Sprint(res.Images) != fmt.Sprint(want) {
		t.Errorf("placements = %+v, want %+v", res.Images, want)
	}
	if got := text(res); !strings.Contains(got, "             Beside") || !strings.HasSuffix(got, "[image: map]") {
		t.Errorf("text around images:\n%s", got)
	}
}

func checkFits(t testing.TB, src string, width int) {
	t.Helper()
	res := Render(parse(t, src), testOptions(width))
	for _, line := range res.Lines {
		if w := lineWidth(line); w > width {
			t.Fatalf("width %d: line is %d cells: %q", width, w, lineText(line))
		}
		for _, s := range line {
			if strings.ContainsFunc(s.Text, func(r rune) bool { return r < 0x20 || r >= 0x7f && r < 0xa0 }) {
				t.Fatalf("control character reached the output: %q", s.Text)
			}
		}
	}
}

func TestRenderNeverOverflows(t *testing.T) {
	files, err := filepath.Glob("../ui/testdata/mail/*.html")
	if err != nil || len(files) == 0 {
		t.Fatalf("no sample mail: %v", err)
	}
	for _, file := range files {
		src, err := os.ReadFile(file)
		if err != nil {
			t.Fatal(err)
		}
		for width := 2; width <= 120; width++ {
			checkFits(t, string(src), width)
		}
	}
}

func TestRenderSurvivesHostileMail(t *testing.T) {
	for name, src := range map[string]string{
		"escape codes":  "<p>a&#27;]8;;https://evil&#7;b&#155;31m \x1b[2J</p><pre>&#27;[31mred</pre>",
		"deep nesting":  strings.Repeat("<div><blockquote><ul><li>", 120) + "x",
		"nested fills":  strings.Repeat(`<div style="background:#e01e5a">a<br><br>`, 200) + "x",
		"nested tables": strings.Repeat(`<table><tr><td>a</td><td>`, 60) + "x",
		"wide table":    "<table border=1>" + strings.Repeat("<tr>"+strings.Repeat("<td colspan=64>x</td>", 60)+"</tr>", 20) + "</table>",
		"many rules":    "<style>" + strings.Repeat(".a .b>.c:nth-child(2){color:red}", 3000) + "</style>" + strings.Repeat(`<p class="c">x</p>`, 2000),
		"broken css":    "<style>@media{{{.a{color:</style><p class=a>x</p>",
	} {
		t.Run(name, func(t *testing.T) {
			start := time.Now()
			checkFits(t, src, 60)
			if took := time.Since(start); took > 5*time.Second {
				t.Errorf("took %v", took)
			}
		})
	}
}

func FuzzRender(f *testing.F) {
	f.Add(`<table><tr><td width=50%>a<td colspan=3 rowspan=9>b<tr><td><img data-tidemail-image=0></table>`, 20)
	f.Add(`<style>.a{display:inline-block;width:50%}</style><div class=a><p>日本</p></div><div class=a><ul><li>x</div>`, 7)
	f.Fuzz(func(t *testing.T, src string, width int) {
		checkFits(t, src, 2+(width&0x7f))
	})
}

func BenchmarkRenderNewsletter(b *testing.B) {
	src, err := os.ReadFile("../ui/testdata/mail/newsletter.html")
	if err != nil {
		b.Fatal(err)
	}
	for b.Loop() {
		Render(parse(b, string(src)), testOptions(90))
	}
}

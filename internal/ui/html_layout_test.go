package ui

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"
	"github.com/charmbracelet/x/ansi"
	"github.com/muesli/termenv"

	"github.com/allisonhere/tidemail/internal/config"
	"github.com/allisonhere/tidemail/internal/db"
	"github.com/allisonhere/tidemail/internal/htmllayout"
)

func layoutText(html string, width int) string {
	body, _ := renderHTMLLayout(html, width, CatppuccinMocha, false, false, nil)
	lines := strings.Split(ansi.Strip(body), "\n")
	for i := range lines {
		lines[i] = strings.TrimRight(lines[i], " ")
	}
	return strings.Join(lines, "\n")
}

func TestHTMLLayoutSettingSwitchesTheReader(t *testing.T) {
	cfg := config.DefaultConfig()
	if cfg.Display.HTMLLayout {
		t.Fatal("the new layout must be off by default")
	}
	s := newSettings(cfg, settingsUpdateState{})
	s.setActiveSection(ssDisplay)
	s.setFocusedPane(settingsPaneDetail)
	s.setFocusedField(sfHTMLLayout)
	s, _, _ = s.Update(tea.KeyMsg{Type: tea.KeySpace, Runes: []rune{' '}}, DefaultKeys)
	if cfg = s.ApplyTo(cfg); !cfg.Display.HTMLLayout {
		t.Fatal("turning the setting on was not saved")
	}

	msg := db.Message{ID: 7, BodyHTML: `<table><tr><td><b>Left</b><br>one two</td><td><b>Right</b><br>three four</td></tr></table>`}
	m := NewModel(nil, config.DefaultConfig(), "dev", false)
	beside := func() bool {
		for _, line := range strings.Split(ansi.Strip(m.renderMessageForDisplay(msg, 70).body), "\n") {
			if strings.Contains(line, "Left") && strings.Contains(line, "Right") {
				return true
			}
		}
		return false
	}
	if beside() {
		t.Fatal("the classic reader stacks cells")
	}
	// The same message must not come back from the cache in the old layout.
	m.cfg.Display.HTMLLayout = true
	if !beside() {
		t.Fatal("the new layout should keep the columns")
	}
}

func TestHTMLLayoutSampleMailFitsEveryTheme(t *testing.T) {
	files, _ := filepath.Glob("testdata/mail/*.html")
	if len(files) == 0 {
		t.Fatal("no sample mail")
	}
	for _, file := range files {
		src, err := os.ReadFile(file)
		if err != nil {
			t.Fatal(err)
		}
		for _, plain := range []bool{false, true} {
			for _, width := range []int{1, 20, 60, 200} {
				body, _ := renderHTMLLayout(string(src), width, CatppuccinMocha, plain, false, nil)
				if body == "" {
					t.Errorf("%s: nothing rendered at width %d", file, width)
				}
				if plain && strings.ContainsRune(body, '\x1b') {
					t.Errorf("%s: the plain UI must not contain escape codes", file)
				}
				for _, line := range strings.Split(body, "\n") {
					if w := ansi.StringWidth(line); w > max(width, 2) {
						t.Fatalf("%s: %d cells at width %d: %q", file, w, width, ansi.Strip(line))
					}
				}
			}
		}
	}
}

func TestHTMLLayoutLinks(t *testing.T) {
	src := `<p><a href="https://shop.example/a">Shop</a> and https://bare.example/x, or
		<a href="https://evil.example/login">paypal.com</a> <a href="javascript:alert(1)">bad</a></p>`
	body, _ := renderHTMLLayout(src, 80, CatppuccinMocha, false, false, nil)
	for _, want := range []string{"\x1b]8;;https://shop.example/a\x1b", "\x1b]8;;https://bare.example/x\x1b"} {
		if !strings.Contains(body, want) {
			t.Errorf("missing link %q in %q", want, body)
		}
	}
	if strings.Contains(body, "javascript:") {
		t.Error("a script link reached the terminal")
	}
	if got := layoutText(src, 80); got != "Shop and https://bare.example/x, or paypal.com (evil.example) bad" {
		t.Errorf("text = %q", got)
	}
	filtered, _ := renderHTMLLayout(src, 80, CatppuccinMocha, false, true, nil)
	if strings.Contains(filtered, "\x1b]8;") || strings.Contains(filtered, "bare.example") || !strings.Contains(ansi.Strip(filtered), "Shop") {
		t.Errorf("filtered links = %q", filtered)
	}
}

func TestHTMLLayoutImagesShareARow(t *testing.T) {
	m, _ := graphicsModel(t)
	m.cfg.Display.HTMLLayout = true
	img := func(alt string) string {
		return `<img src="` + pngDataURI(t, 160, 64) + `" width="160" height="64" alt="` + alt + `">`
	}
	res := m.renderMessageForDisplay(db.Message{ID: 3, BodyHTML: `<table><tr><td width="50%">` + img("Scarf") + `<br>Scarf</td><td width="50%">` + img("Tote") + `<br>Tote</td></tr></table>`}, 81)
	if len(res.images) != 2 {
		t.Fatalf("placed %d images, want 2", len(res.images))
	}
	lines := strings.Split(res.body, "\n")
	a, b := res.images[0].placement, res.images[1].placement
	if got := strings.Count(lines[0], string(placeholderRune)); got != a.Cols+b.Cols {
		t.Fatalf("first row holds %d image cells, want %d", got, a.Cols+b.Cols)
	}
	if got := strings.Count(res.body, string(placeholderRune)); got != a.Cols*a.Rows+b.Cols*b.Rows {
		t.Fatalf("%d image cells in all, want %d", got, a.Cols*a.Rows+b.Cols*b.Rows)
	}
	for _, line := range lines {
		if w := ansi.StringWidth(line); w > 81 {
			t.Fatalf("line is %d cells wide", w)
		}
	}
}

func TestHTMLLayoutColorsAreReadableOnEveryTheme(t *testing.T) {
	old := lipgloss.ColorProfile()
	lipgloss.SetColorProfile(termenv.TrueColor)
	t.Cleanup(func() { lipgloss.SetColorProfile(old) })
	for _, th := range BuiltinThemes {
		pen := &layoutPen{th: th}
		for _, hex := range []string{"#c01c28", "#ffff00", "#0000aa", "#33d17a"} {
			c, _ := htmllayout.ParseColor(hex)
			for name, st := range map[string]htmllayout.Style{"text": {FG: c}, "button": {Button: true, BG: c}, "banner": {BG: c, FG: c}} {
				style := pen.style(st)
				fg, bg := style.GetForeground().(lipgloss.Color), style.GetBackground().(lipgloss.Color)
				if ratio := contrastRatio(fg, bg); ratio < 4.4 {
					t.Errorf("%s: %s in %s has contrast %.1f", th.Name, name, hex, ratio)
				}
			}
		}
	}
}

func TestClassicReaderHonorsStyleBlocksAndLineBreaks(t *testing.T) {
	got := ansi.Strip(renderHTMLBody(`<style>.pre{display:none}</style><div class="pre">Hidden preview</div>
		<p>12 Pier Road<br>Harbor
		Town</p><ul><li>one<br>two</li></ul>`, 60, CatppuccinMocha, false))
	var lines []string
	for _, line := range strings.Split(got, "\n") {
		lines = append(lines, strings.TrimSpace(line))
	}
	if text := strings.Join(lines, "\n"); text != "12 Pier Road\nHarbor Town\n\n• one\ntwo" {
		t.Errorf("got %q", text)
	}
	if links := extractActionableLinksFromHTML(`<style>.h{display:none}</style><a class="h" href="https://hidden.example/">x</a>`, ""); len(links) != 0 {
		t.Errorf("a hidden link was listed: %v", links)
	}
}

func BenchmarkHTMLReaders(b *testing.B) {
	src := benchHTMLBody(21 * 1024)
	b.Run("classic", func(b *testing.B) {
		for b.Loop() {
			renderHTMLBody(src, 90, CatppuccinMocha, false)
		}
	})
	b.Run("layout", func(b *testing.B) {
		for b.Loop() {
			renderHTMLLayout(src, 90, CatppuccinMocha, false, false, nil)
		}
	})
}

func TestOpenListsEveryLinkOnAColumnLine(t *testing.T) {
	m := NewModel(nil, config.DefaultConfig(), "dev", false)
	m.width, m.height = 100, 40
	m.cfg.Display.HTMLLayout, m.cfg.Display.ActionableLinks = true, true
	msg := db.Message{ID: 5, BodyHTML: `<table><tr><td width="50%"><b>Tea</b><br><a href="https://shop.example/tea">Shop tea</a></td>
		<td width="50%"><b>Bank</b><br><a href="https://evil.example/x">paypal.com ` + strings.Repeat("account ", 12) + `</a></td></tr></table>`}
	m.filteredMessages = []db.Message{msg}
	m.focused = paneContent
	m.viewport.Width, m.viewport.Height = m.contentBodyWidth(), m.contentBodyHeight()
	m.setViewportMessage(msg)
	line := -1
	for i, text := range m.contentLines {
		if strings.Contains(text, "Shop tea") && strings.Contains(text, "paypal") {
			line = i
			break
		}
	}
	if line < 0 {
		t.Fatalf("no line holds both links:\n%s", strings.Join(m.contentLines, "\n"))
	}
	m.contentFocusLine, m.contentFocusPending = line, false
	m.contentFocusedLink, _ = m.focusedLineLink()
	next, cmd := m.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'o'}})
	m = next.(Model)
	if cmd != nil || m.overlay != overlayCommandPalette {
		t.Fatalf("o should list the links, overlay=%v", m.overlay)
	}
	items := m.commandItems()
	if len(items) != 2 || items[0].label != "Open Shop tea (shop.example)" {
		t.Fatalf("items = %+v", items)
	}
	if l := items[1].label; !strings.HasPrefix(l, "Open ! paypal.com") || !strings.HasSuffix(l, "(evil.example)") || lipgloss.Width(l) > 65 {
		t.Fatalf("a misleading label must be marked and keep its host in view: %q", l)
	}
	next, _ = m.Update(tea.KeyMsg{Type: tea.KeyEsc})
	if next.(Model).overlay != overlayNone {
		t.Fatal("Esc should close the list")
	}
	m.commandCursor = 1
	next, cmd = m.Update(tea.KeyMsg{Type: tea.KeyEnter})
	if cmd == nil || next.(Model).overlay != overlayNone {
		t.Fatal("Enter should open the chosen link and close the list")
	}
}

func TestPaletteSwitchesTheEmailLayout(t *testing.T) {
	m := NewModel(nil, config.DefaultConfig(), "dev", false)
	next, _ := m.executeCommand("email-layout")
	if m = next.(Model); !m.cfg.Display.HTMLLayout {
		t.Fatal("the palette should turn the new layout on")
	}
	if saved, err := config.Load(); err != nil || !saved.Display.HTMLLayout {
		t.Fatalf("the choice was not saved: %v", err)
	}
	next, _ = m.executeCommand("email-layout")
	if m = next.(Model); m.cfg.Display.HTMLLayout {
		t.Fatal("and off again")
	}
}

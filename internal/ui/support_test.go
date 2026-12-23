package ui

import (
	"errors"
	"math"
	"slices"
	"strconv"
	"strings"
	"testing"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"
	"github.com/charmbracelet/x/ansi"

	"github.com/allisonhere/tidemail/internal/config"
)

func TestSupportMetadataUsesConfirmedProviders(t *testing.T) {
	// Sponsors is the only place money can go. The second entry is a free
	// GitHub star for people who do not sponsor; it points at the repository.
	if len(supportLinks) != 2 {
		t.Fatalf("supportLinks has %d entries; want GitHub Sponsors and the GitHub star", len(supportLinks))
	}
	if star := supportLinks[1]; star.URL != tideRepoURL || !star.NoCopy || star.Button == "" || star.Pitch == "" {
		t.Fatalf("unexpected star link: %+v", star)
	}
	link := supportLinks[0]
	if link.Name != "GitHub Sponsors" || link.URL != githubSponsorsURL {
		t.Fatalf("unexpected GitHub Sponsors metadata: %+v", link)
	}
	if githubSponsorsURL != "https://github.com/sponsors/allisonhere" {
		t.Fatalf("GitHub Sponsors URL = %q", githubSponsorsURL)
	}
	for _, link := range supportLinks {
		if strings.Contains(strings.ToLower(link.URL), "ko-fi") {
			t.Fatalf("retired Ko-fi provider should not be registered: %+v", link)
		}
	}
}

func TestSupportSettingsSectionRegistrationAndRendering(t *testing.T) {
	s := newSettings(config.DefaultConfig(), settingsUpdateState{})
	if got := settingsSectionLabels[ssSupport]; got != "SUPPORT" {
		t.Fatalf("Support section label = %q", got)
	}
	// The star has an open button only: there is nothing to paste.
	wantFields := []settingsField{supportOpenField(0), supportCopyField(0), supportOpenField(1)}
	gotFields := s.sectionFields(ssSupport)
	if len(gotFields) != len(wantFields) {
		t.Fatalf("Support fields = %#v; want %#v", gotFields, wantFields)
	}
	for i := range wantFields {
		if gotFields[i] != wantFields[i] {
			t.Fatalf("Support fields = %#v; want %#v", gotFields, wantFields)
		}
	}

	s.setActiveSection(ssSupport)
	view := ansi.Strip(s.View(120, 24, newManagerChrome(120, CatppuccinMocha, false)))
	for _, want := range []string{"free and open source", "Buy me a coffee", "Copy link", githubSponsorsURL, "Thank you"} {
		if !strings.Contains(view, want) {
			t.Fatalf("Support view missing %q: %q", want, view)
		}
	}
	if strings.Count(view, "Support Tidemail") != 1 || strings.Contains(view, "Back to sections") {
		t.Fatalf("Support page has a duplicate header or back control: %q", view)
	}
}

func TestSupportKeyboardNavigationAndActions(t *testing.T) {
	s := newSettings(config.DefaultConfig(), settingsUpdateState{})
	s.setActiveSection(ssSupport)
	s.setFocusedPane(settingsPaneDetail)
	s.setFocusedField(supportOpenField(0))

	next, _, _ := s.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'j'}}, DefaultKeys)
	if next.focusedField != supportCopyField(0) {
		t.Fatalf("j focused %v; want copy action", next.focusedField)
	}
	next, _, _ = next.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'k'}}, DefaultKeys)
	if next.focusedField != supportOpenField(0) {
		t.Fatalf("k focused %v; want open action", next.focusedField)
	}
	next.setFocusedField(supportOpenField(0))
	next, _, _ = next.Update(tea.KeyMsg{Type: tea.KeyEnter}, DefaultKeys)
	if got := next.takeAction(); got != settingsActionOpenSupport {
		t.Fatalf("Enter action = %v; want open support", got)
	}
	next.setFocusedField(supportCopyField(0))
	next, _, _ = next.Update(tea.KeyMsg{Type: tea.KeyEnter}, DefaultKeys)
	if got := next.takeAction(); got != settingsActionCopySupport {
		t.Fatalf("copy Enter action = %v; want copy support", got)
	}

	next, _, _ = next.Update(tea.KeyMsg{Type: tea.KeyCtrlC}, DefaultKeys)
	if got := next.takeAction(); got != settingsActionCopySupport {
		t.Fatalf("Ctrl+C action = %v; want copy support", got)
	}
	next, _, _ = next.Update(tea.KeyMsg{Type: tea.KeyEsc}, DefaultKeys)
	if next.focusedPane != settingsPaneSidebar {
		t.Fatalf("Esc left focus in pane %v; want Settings sections", next.focusedPane)
	}
}

// Support is not in the list, and the arrows pass it in both directions.
func TestSupportPageIsHidden(t *testing.T) {
	s := newSettings(config.DefaultConfig(), settingsUpdateState{})
	for name, step := range map[string]func() settingsSection{"down": s.nextSection, "up": s.prevSection} {
		seen := map[settingsSection]bool{}
		for range settingsSectionCount {
			s.setActiveSection(step())
			seen[s.activeSection] = true
		}
		if seen[ssSupport] || len(seen) != int(settingsSectionCount)-1 {
			t.Errorf("%s reaches %v", name, seen)
		}
	}
	m := settingsMouseModel(t)
	_ = m.View()
	listed := map[string]bool{}
	for _, h := range m.overlayHits.hits {
		listed[h.id] = true
	}
	if listed[settingsHitSection+strconv.Itoa(int(ssSupport))] || !listed[settingsHitSection+strconv.Itoa(int(ssAbout))] {
		t.Errorf("sections listed: %v", listed)
	}
}

// About's link opens the sponsor page by key and by mouse, and so does the
// command. About stays open behind the browser.
func TestSupportOpensSponsorPage(t *testing.T) {
	const want = "https://github.com/sponsors/allisonhere?frequency=one-time&sponsor=allisonhere"
	var opened []string
	was := browserOpen
	browserOpen = func(_, url string) error { opened = append(opened, url); return nil }
	t.Cleanup(func() { browserOpen = was })
	run := func(cmd tea.Cmd) {
		t.Helper()
		if cmd == nil {
			t.Fatal("nothing opened")
		}
		if batch, ok := cmd().(tea.BatchMsg); ok {
			for _, c := range batch {
				if c != nil {
					c()
				}
			}
		}
	}
	m := settingsMouseModel(t)
	m.settings.setActiveSection(ssAbout)
	m.settings.setFocusedPane(settingsPaneDetail)
	m.settings.setFocusedField(sfAboutSupport)
	_ = m.View()
	for _, msg := range []tea.Msg{tea.KeyMsg{Type: tea.KeyEnter}, clickOverlayHit(t, m, settingsHitButton+strconv.Itoa(int(sfAboutSupport)))} {
		next, cmd := m.Update(msg)
		run(cmd)
		if got := next.(Model); got.overlay != overlaySettings || got.settings.activeSection != ssAbout {
			t.Errorf("%v left the About page", msg)
		}
	}
	_, cmd := NewModel(nil, config.DefaultConfig(), "dev", false).executeCommand("support")
	run(cmd)
	if !slices.Equal(opened, []string{want, want, want}) {
		t.Errorf("opened %q", opened)
	}
}

func TestAboutSupportEntryNavigatesToUnifiedPage(t *testing.T) {
	withSupportPage(t)
	s := newSettings(config.DefaultConfig(), settingsUpdateState{})
	s.setActiveSection(ssAbout)
	s.setFocusedPane(settingsPaneDetail)
	s.setFocusedField(sfAboutSupport)

	next, _, _ := s.Update(tea.KeyMsg{Type: tea.KeyEnter}, DefaultKeys)
	if next.activeSection != ssSupport || next.focusedField != supportOpenField(0) {
		t.Fatalf("About Support navigated to section=%v field=%v", next.activeSection, next.focusedField)
	}
}

func TestSupportCommandRegistrationAndNavigation(t *testing.T) {
	withSupportPage(t)
	m := NewModel(nil, config.DefaultConfig(), "dev", false)
	found := false
	for _, item := range m.mainCommandItems() {
		if item.id == "support" && item.enabled {
			found = true
		}
	}
	if !found {
		t.Fatal("support command is not registered")
	}

	nextModel, cmd := m.executeCommand("support")
	next := nextModel.(Model)
	if next.overlay != overlaySettings || next.settings.activeSection != ssSupport || next.settings.focusedField != supportOpenField(0) {
		t.Fatalf("support command did not open Support page: overlay=%v section=%v field=%v", next.overlay, next.settings.activeSection, next.settings.focusedField)
	}
	if cmd == nil {
		t.Fatal("support command did not start the heart animation")
	}
}

func TestSupportHeartbeatOnlyTicksWhileVisible(t *testing.T) {
	s := newSettings(config.DefaultConfig(), settingsUpdateState{})
	s.setActiveSection(ssSupport)
	chrome := newManagerChrome(80, CatppuccinMocha, false)
	before := s.renderSupportHeart(40, chrome)

	next, cmd, _ := s.Update(settingsSupportPulseMsg{}, DefaultKeys)
	if next.supportPulseFrame != 1 || cmd == nil {
		t.Fatalf("heartbeat did not advance while Support was visible: frame=%d cmd=%v", next.supportPulseFrame, cmd)
	}
	if after := next.renderSupportHeart(40, chrome); after == before {
		t.Fatal("heartbeat frame did not change the rendered heart")
	}

	next.setActiveSection(ssDisplay)
	if next.supportPulseFrame != 0 {
		t.Fatalf("heartbeat frame was not reset after leaving Support: %d", next.supportPulseFrame)
	}
	after, cmd, _ := next.Update(settingsSupportPulseMsg{}, DefaultKeys)
	if after.supportPulseFrame != 0 || cmd != nil {
		t.Fatal("heartbeat continued after leaving Support")
	}
}

// The plain (VT52) theme keeps the original dotted-frame Support page with
// its ASCII Pac-Man chase and original tick, rather than the café.
func TestSupportPlainThemeKeepsDottedFrame(t *testing.T) {
	s := newSettings(config.DefaultConfig(), settingsUpdateState{})
	s.themeName = ThemeNameVT52
	s.setActiveSection(ssSupport)
	view := ansi.Strip(s.View(80, 24, newManagerChrome(80, CatppuccinMocha, true)))
	if !strings.Contains(view, strings.Repeat(".", 12)) || strings.Contains(view, "▔") {
		t.Fatalf("plain Support page should keep its dotted frame, not the café: %q", view)
	}
	if got := s.supportPulsePeriod(); got != settingsSupportPulsePeriod {
		t.Fatalf("plain chase tick = %v; want %v", got, settingsSupportPulsePeriod)
	}
}

func TestSupportChaseCirclesAllSidesWithoutCatchingCoffee(t *testing.T) {
	s := newSettings(config.DefaultConfig(), settingsUpdateState{})
	chrome := newManagerChrome(40, CatppuccinMocha, false)
	const width, height, sideW = 25, 18, 2
	period := 2 * (width - sideW + 1 + height - 2)
	seen := make(map[int]bool)
	for frame := 0; frame <= period; frame++ {
		s.supportPulseFrame = frame
		pac := supportBorderPointAt(frame%period, width, height, sideW)
		cup := supportBorderPointAt((frame+8)%period, width, height, sideW)
		if pac == cup {
			t.Fatalf("Pac-Man caught the coffee at frame %d", frame)
		}
		seen[pac.direction] = true
		var frameText strings.Builder
		for row := range height {
			line := ansi.Strip(s.renderSupportFrameRow(width, height, sideW, row, "", "·", false, chrome))
			if got := ansi.StringWidth(line); got != width {
				t.Fatalf("frame %d row %d has width %d: %q", frame, row, got, line)
			}
			frameText.WriteString(line)
		}
		if strings.Count(frameText.String(), "☕") != 1 {
			t.Fatalf("frame %d does not show one coffee cup", frame)
		}
		pacCount := 0
		for _, glyph := range []string{"𜱭", "𜱮", "𜱫", "𜱬"} {
			pacCount += strings.Count(frameText.String(), glyph)
		}
		if pacCount != 1 {
			t.Fatalf("frame %d does not show one filled Pac-Man", frame)
		}
	}
	if len(seen) != 4 {
		t.Fatalf("chase visited %d of four sides", len(seen))
	}
}

func TestSupportContentFillsAvailableHeight(t *testing.T) {
	s := newSettings(config.DefaultConfig(), settingsUpdateState{})
	s.setActiveSection(ssSupport)
	chrome := newManagerChrome(80, CatppuccinMocha, false)
	_ = s.View(80, 30, chrome)
	body := s.viewSectionBody(61, chrome)
	if len(body.lines) != s.detailHeight {
		t.Fatalf("Support body uses %d of %d available rows", len(body.lines), s.detailHeight)
	}
	for _, field := range []settingsField{supportOpenField(0), supportCopyField(0)} {
		if body.anchors[field] <= 0 || body.anchors[field] >= len(body.lines)-1 {
			t.Fatalf("support action %d anchor is outside its full-height frame: %d", field, body.anchors[field])
		}
	}
}

func TestSupportContentFollowsCenteredSpacingMockup(t *testing.T) {
	s := newSettings(config.DefaultConfig(), settingsUpdateState{})
	s.setActiveSection(ssSupport)
	chrome := newManagerChrome(100, CatppuccinMocha, false)
	_ = s.View(100, 34, chrome)
	body := s.viewSectionBody(70, chrome)
	labels := []string{
		"Support Tidemail",
		"Tidemail is free and open source.",
		"If it makes email a little better for you,",
		"you can support continued development.",
		"☕ GitHub Sponsors",
		"Buy me a coffee",
		githubSponsorsURL,
		"Thank you for supporting Tidemail -allie",
		"♥",
	}
	last := -1
	for _, label := range labels {
		found := -1
		for row := last + 1; row < len(body.lines); row++ {
			if strings.Contains(ansi.Strip(body.lines[row]), label) {
				found = row
				break
			}
		}
		if found <= last {
			t.Fatalf("support content %q is out of order or missing (row %d after %d)", label, found, last)
		}
		line := ansi.Strip(body.lines[found])
		start := strings.Index(line, label)
		delta := start - (ansi.StringWidth(line)-lipgloss.Width(label))/2
		if label != "Buy me a coffee" && (start < 0 || delta < -4 || delta > 4) {
			t.Fatalf("support content %q is not centered in %q", label, line)
		}
		last = found
	}
	if !strings.Contains(ansi.Strip(strings.Join(body.lines, "\n")), "Copy link") {
		t.Fatal("copy button is not visible")
	}
	for _, label := range []string{"One-time or recurring support", "Browser / ctrl-c"} {
		if strings.Contains(ansi.Strip(strings.Join(body.lines, "\n")), label) {
			t.Fatalf("old support row %q is still visible", label)
		}
	}
}

func TestSupportButtonsMatchAboutAndStackWhenNarrow(t *testing.T) {
	s := newSettings(config.DefaultConfig(), settingsUpdateState{})
	s.setActiveSection(ssSupport)
	s.setFocusedField(supportOpenField(0))
	chrome := newManagerChrome(80, CatppuccinMocha, false)
	wide, wideCopyRow := s.renderSupportButtons(supportLinks[0], 0, 60, chrome)
	if wideCopyRow != 0 || lipgloss.Height(wide) != 3 {
		t.Fatalf("wide support buttons should share one About-style row: offset=%d height=%d", wideCopyRow, lipgloss.Height(wide))
	}
	if !strings.Contains(ansi.Strip(wide), "╭") || !strings.Contains(ansi.Strip(wide), "Buy me a coffee") || !strings.Contains(ansi.Strip(wide), "Copy link") {
		t.Fatalf("wide support buttons lost About-style rounded controls: %q", ansi.Strip(wide))
	}
	narrow, narrowCopyRow := s.renderSupportButtons(supportLinks[0], 0, 24, chrome)
	if narrowCopyRow <= 0 || lipgloss.Height(narrow) <= lipgloss.Height(wide) {
		t.Fatalf("narrow support buttons did not stack: offset=%d height=%d", narrowCopyRow, lipgloss.Height(narrow))
	}
	for i, line := range strings.Split(narrow, "\n") {
		if got := ansi.StringWidth(line); got > 24 {
			t.Fatalf("narrow support button row %d is %d columns wide", i, got)
		}
	}
}

func TestSupportHeartUsesPlainThemeFallback(t *testing.T) {
	s := newSettings(config.DefaultConfig(), settingsUpdateState{})
	s.setActiveSection(ssSupport)
	s.themeName = ThemeNameVT52
	view := ansi.Strip(s.renderSupportHeart(30, newManagerChrome(30, CatppuccinMocha, true)))
	if !strings.Contains(view, "<3") || strings.Contains(view, "♥") {
		t.Fatalf("plain theme heart = %q", view)
	}
	if cmd := s.supportPulseCmd(); cmd == nil {
		t.Fatal("plain theme should animate the ASCII chase")
	}
	chase := ansi.Strip(s.renderSupportFrameRow(25, 18, 3, 0, "", ".", true, newManagerChrome(25, CatppuccinMocha, true)))
	if !strings.Contains(chase, "C") || !strings.Contains(chase, "[_]") || strings.Contains(chase, "☕") {
		t.Fatalf("plain theme chase = %q", chase)
	}
}

func TestSupportBrowserFailureShowsURL(t *testing.T) {
	original := browserOpen
	t.Cleanup(func() { browserOpen = original })
	browserOpen = func(configured, target string) error {
		if target != githubSponsorsURL {
			t.Fatalf("browser target = %q; want %q", target, githubSponsorsURL)
		}
		return errors.New("no launcher")
	}

	m := NewModel(nil, config.DefaultConfig(), "dev", false)
	m.overlay = overlaySettings
	m.settings.setActiveSection(ssSupport)
	m.settings.setFocusedPane(settingsPaneDetail)
	m.settings.setFocusedField(supportOpenField(0))
	nextModel, cmd := m.handleSettings(tea.KeyMsg{Type: tea.KeyEnter})
	if cmd == nil {
		t.Fatal("expected browser command")
	}
	msg := cmd()
	nextModel, _ = nextModel.(Model).Update(msg)
	next := nextModel.(Model)
	if !next.statusErr || !strings.Contains(next.statusMsg, "Could not open your browser") || !strings.Contains(next.statusMsg, githubSponsorsURL) {
		t.Fatalf("browser failure status = %q, error=%t", next.statusMsg, next.statusErr)
	}
}

func TestSupportPageFitsNarrowTerminal(t *testing.T) {
	s := newSettings(config.DefaultConfig(), settingsUpdateState{})
	s.setActiveSection(ssSupport)
	view := ansi.Strip(s.View(40, 18, newManagerChrome(40, CatppuccinMocha, false)))
	for i, line := range strings.Split(view, "\n") {
		if width := ansi.StringWidth(line); width > 40 {
			t.Fatalf("narrow Support line %d is %d columns: %q", i, width, line)
		}
	}
}

func TestSupportCafeGravityBouncesAndFits(t *testing.T) {
	trueColor(t)
	for _, size := range [][2]int{{24, 24}, {60, 28}, {100, 36}, {1, 1}} {
		w, h := size[0], size[1]
		bounces := 0
		last := cafeHopAt(0, w, h)
		var previousImpact float64
		for f := 1; f < cafeHopFrames; f++ {
			state := cafeHopAt(f, w, h)
			if state.x < 0 || state.x > float64(w-1) || state.y < 0 || state.y > float64(h-1) {
				t.Fatalf("frame %d outside %dx%d: %+v", f, w, h, state)
			}
			if last.vy > 0 && state.vy < 0 {
				impact := -state.vy
				if previousImpact > 0 && impact >= previousImpact {
					t.Fatal("bounces must lose energy")
				}
				previousImpact = impact
				bounces++
			}
			last = state
		}
		if h > 1 && bounces < 2 {
			t.Fatalf("%dx%d: only %d bounces", w, h, bounces)
		}
		if !last.grounded || last.vx != 0 || last.vy != 0 {
			t.Fatalf("did not settle: %+v", last)
		}
		if h > 1 {
			initial := cafeHopAt(0, w, h)
			next := cafeHopAt(1, w, h)
			if next.y >= initial.y || next.vy <= initial.vy {
				t.Fatal("launch must rise while gravity slows it")
			}
		}
	}
	s := newSettings(config.DefaultConfig(), settingsUpdateState{})
	s.setActiveSection(ssSupport)
	for _, w := range []int{24, 60, 100} {
		s.detailHeight = 28
		chase := cafeChaseFrames(w)
		end := cafeSequenceFrames(w)
		for f := chase - 1; f <= end+5; f++ {
			s.supportPulseFrame = f
			body := s.renderSupportCafeSection(w)
			for _, line := range body.lines {
				if got := ansi.StringWidth(line); got != w {
					t.Fatalf("width %d frame %d: rendered width %d", w, f, got)
				}
			}
		}
	}
}

func TestSupportCafeCatchBurstAndEnd(t *testing.T) {
	const w, h = 60, 28
	chase := cafeChaseFrames(w)
	render := func(frame int) string {
		c := newSceneCanvas(w, h)
		for y := range h {
			for x := range w {
				c.set(x, y, ' ', cafeText, cafeBgTop)
			}
		}
		cafeChase(c, frame, h-2)
		return ansi.Strip(strings.Join(c.lines(), "\n"))
	}
	if !strings.Contains(render(chase), "☕") {
		t.Fatal("coffee missing during catch")
	}
	burst := chase + cafeCatchFrames
	if got := render(burst); strings.Contains(got, "☕") || !strings.Contains(render(burst+1), "✦") {
		t.Fatal("catch must replace coffee with sparks")
	}
	pause := burst + cafeBurstFrames + cafeHopFrames
	if got := render(pause); strings.ContainsAny(got, "☕✦*") || !strings.Contains(got, "𜱭") {
		t.Fatal("Pac-Man must rest on the floor during the pause")
	}
	// The sequence plays once: after the broom, the counter stays empty for good.
	end := cafeSequenceFrames(w)
	if end != pause+cafePauseFrames+cafeSweepFrames {
		t.Fatalf("sequence ends at %d, want %d", end, pause+cafePauseFrames+cafeSweepFrames)
	}
	done := render(end)
	if strings.ContainsAny(done, "☕✦*𜱭●🧹·") || !strings.Contains(done, "▔") {
		t.Fatalf("Pac-Man animation still showing after it ended:\n%s", done)
	}
	for _, later := range []int{end + 1, end + 500, end + 100000} {
		if render(later) != done {
			t.Fatalf("frame %d differs from the finished counter", later)
		}
	}
}

// Once Pac-Man has left, the lane he ran in is the panel's own background, not
// the darker floor color that framed him.
func TestSupportCafeLaneTakesThePanelBackgroundAfterTheChase(t *testing.T) {
	const w, h = 60, 28
	lane := func(frame int) sceneRGB {
		c := newSceneCanvas(w, h)
		for y := range h {
			for x := range w {
				c.set(x, y, ' ', cafeText, cafeBgTop)
			}
		}
		cafeChase(c, frame, h-2)
		return c.at(w-1, h-1).bg
	}
	if got := lane(0); got != cafeFloor {
		t.Fatalf("lane during the chase is %v, want the floor color %v", got, cafeFloor)
	}
	if got := lane(cafeSequenceFrames(w)); got != cafeBgTop {
		t.Fatalf("lane after the chase is %v, want the panel background %v", got, cafeBgTop)
	}
}

// The catch happens on the first pass: the cup is on screen only once, running
// from the left edge to the middle of the counter, never lapping the page.
func TestSupportCafeCatchesOnTheFirstPass(t *testing.T) {
	for _, w := range []int{24, 60, 100} {
		if _, cup := cafeChaseAt(0, w); cup >= 0 {
			t.Fatalf("width %d: the chase does not start off the left edge (cup at %d)", w, cup)
		}
		prev := -1 << 30
		for f := 0; f <= cafeChaseFrames(w); f++ {
			pac, cup := cafeChaseAt(f, w)
			if cup < prev || cup > cafeCatchX(w) || pac >= cup {
				t.Fatalf("width %d frame %d: pac %d cup %d", w, f, pac, cup)
			}
			prev = cup
		}
	}
}

func TestSupportCafeCatchCenteredAndContinuous(t *testing.T) {
	for _, w := range []int{24, 60, 100} {
		frame := cafeChaseFrames(w)
		pac, cup := cafeChaseAt(frame, w)
		if cup != cafeCatchX(w) || pac != cup-cafeChaseGap {
			t.Fatalf("width %d: catch approach jumps: %d,%d", w, pac, cup)
		}
		if cup < w/2-1 || cup > w/2+1 {
			t.Fatalf("width %d: catch off center: %d", w, cup)
		}
		launch := cafeHopAt(0, w, 28)
		if launch.x != float64(cup) {
			t.Fatal("hop must start at the explosion")
		}
	}
}

func TestSupportCafeBroomSweepsPacManAway(t *testing.T) {
	trueColor(t)
	for _, w := range []int{1, 24, 60, 100} {
		const h = 28
		resting := int(math.Round(cafeHopAt(cafeHopFrames-1, w, h).x))
		last := resting
		contact := false
		for frame := 0; frame < cafeSweepFrames; frame++ {
			broom, pac := cafeSweepAt(frame, w, h)
			if pac < last || pac < resting {
				t.Fatal("sweep moved Pac-Man backwards")
			}
			if broom+2 < resting && pac != resting {
				t.Fatal("Pac-Man moved before broom contact")
			}
			if broom+2 >= resting {
				contact = true
				if pac != broom+2 {
					t.Fatal("Pac-Man must stay ahead of the broom")
				}
			}
			c := newSceneCanvas(w, h)
			for y := range h {
				for x := range w {
					c.set(x, y, ' ', cafeText, cafeBgTop)
				}
			}
			cafeSweep(c, frame)
			row := c.lines()[h-1]
			if ansi.StringWidth(row) != w {
				t.Fatalf("width %d frame %d: broken broom row", w, frame)
			}
			if frame == cafeSweepFrames-1 && strings.ContainsAny(ansi.Strip(row), "🧹𜱭●") {
				t.Fatal("broom and Pac-Man must exit before restart")
			}
			last = pac
		}
		if !contact {
			t.Fatal("broom never reached Pac-Man")
		}
	}
}

func TestSupportStarLink(t *testing.T) {
	// Keyboard: down from Copy link reaches the star, which opens the repository.
	s := newSettings(config.DefaultConfig(), settingsUpdateState{})
	s.setActiveSection(ssSupport)
	s.setFocusedPane(settingsPaneDetail)
	s.setFocusedField(supportCopyField(0))
	next, _, _ := s.Update(tea.KeyMsg{Type: tea.KeyDown}, DefaultKeys)
	if next.focusedField != supportOpenField(1) {
		t.Fatalf("down from Copy link focused %v; want the star button", next.focusedField)
	}
	next, _, _ = next.Update(tea.KeyMsg{Type: tea.KeyEnter}, DefaultKeys)
	if got := next.takeAction(); got != settingsActionOpenSupport || next.supportLinkIndex != 1 {
		t.Fatalf("Enter on the star: action %v, link %d; want open link 1", got, next.supportLinkIndex)
	}
	if supportLinks[next.supportLinkIndex].URL != tideRepoURL {
		t.Fatal("the star must open the repository")
	}

	// The animated page and the plain page both show it, with its pitch.
	for name, themed := range map[string]string{"animated": s.themeName, "plain": "vt52"} {
		view := newSettings(config.DefaultConfig(), settingsUpdateState{})
		view.themeName = themed
		view.setActiveSection(ssSupport)
		view.detailHeight = 40
		text := ansi.Strip(view.View(100, 40, newManagerChrome(100, CatppuccinMocha, false)))
		for _, want := range []string{"Star on GitHub", "Not able to sponsor?", "Buy me a coffee", "Thank you"} {
			if !strings.Contains(text, want) {
				t.Errorf("%s Support page missing %q:\n%s", name, want, text)
			}
		}
	}
}

package ui

import (
	"os"
	"path/filepath"
	"reflect"
	"runtime"
	"strings"
	"testing"
	"time"

	"github.com/charmbracelet/bubbles/key"
	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"
	"github.com/charmbracelet/x/ansi"

	"github.com/allisonhere/tidemail/internal/config"
	"github.com/allisonhere/tidemail/internal/plugin"
)

// screenPluginScript answers ui.screen from reply.json in its directory and
// appends every request it receives to requests.log, so tests can see exactly
// what TideMail sent. A sleep.flag file makes it hang; a fail.flag file makes
// it answer with an error.
const screenPluginScript = `#!/bin/sh
read -r line
id=$(printf '%s' "$line" | sed -n 's/.*"request_id":"\([^"]*\)".*/\1/p')
printf '%s\n' "$line" >> requests.log
if [ -f sleep.flag ]; then sleep 30; fi
if [ -f fail.flag ]; then
  printf '{"api":1,"type":"response","request_id":"%s","ok":false,"error":{"code":"boom","message":"it broke"}}\n' "$id"
  exit 0
fi
data=$(cat reply.json)
printf '{"api":1,"type":"response","request_id":"%s","ok":true,"data":%s}\n' "$id" "$data"
`

const listReply = `{"screen":{"title":"Themes","list":{"label":"Installed","filterable":true,"items":[
  {"id":"alpha","label":"Alpha","detail":"first"},
  {"id":"beta","label":"Beta","detail":"second"},
  {"id":"gamma","label":"Gamma","detail":"third"}]},
 "actions":[{"id":"edit","label":"Edit","default":true},
            {"id":"remove","label":"Remove","key":"d","confirmation":{"title":"Remove theme?","text":"Remove the selected theme.","destructive":true}},
            {"id":"locked","label":"Locked","enabled":false,"disabled_reason":"nothing to lock"}]},
 "state":{"screen":"library"}}`

func installScreenPlugin(t *testing.T, root, id, manifestExtra, reply string) string {
	t.Helper()
	if runtime.GOOS == "windows" {
		t.Skip("shell-script test plugins need a Unix shell")
	}
	dir := filepath.Join(root, id)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	manifest := "id = \"" + id + "\"\nname = \"Screen " + id + "\"\napi = 1\ncommand = \"run\"\n" + manifestExtra
	for name, content := range map[string]string{plugin.ManifestFile: manifest, "reply.json": reply} {
		if err := os.WriteFile(filepath.Join(dir, name), []byte(content), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.WriteFile(filepath.Join(dir, "run"), []byte(screenPluginScript), 0o755); err != nil {
		t.Fatal(err)
	}
	return dir
}

func setReply(t *testing.T, dir, reply string) {
	t.Helper()
	if err := os.WriteFile(filepath.Join(dir, "reply.json"), []byte(reply), 0o644); err != nil {
		t.Fatal(err)
	}
}

func sentRequests(t *testing.T, dir string) []string {
	t.Helper()
	data, err := os.ReadFile(filepath.Join(dir, "requests.log"))
	if os.IsNotExist(err) {
		return nil
	}
	if err != nil {
		t.Fatal(err)
	}
	return strings.Split(strings.TrimSpace(string(data)), "\n")
}

// screenFixture is a model on the plugin list with one ui.screen plugin.
func screenFixture(t *testing.T, manifestExtra, reply string) (Model, string) {
	t.Helper()
	root := t.TempDir()
	dir := installScreenPlugin(t, root, "themes", manifestExtra, reply)
	m := newPluginModel(t, root)
	m.width, m.height = 100, 34
	m.overlay = overlayPlugins
	return m, dir
}

func updateKey(t *testing.T, m Model, k tea.KeyMsg) (Model, tea.Cmd) {
	t.Helper()
	next, cmd := m.Update(k)
	return next.(Model), cmd
}

func runes(s string) tea.KeyMsg { return tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune(s)} }

// deliver runs a plugin call command and feeds its reply to the model.
func deliver(t *testing.T, m Model, cmd tea.Cmd) Model {
	t.Helper()
	if cmd == nil {
		t.Fatal("expected a plugin call, got no command")
	}
	msg, ok := cmd().(pluginScreenMsg)
	if !ok {
		t.Fatalf("command produced %T, want pluginScreenMsg", cmd())
	}
	next, _ := m.Update(msg)
	return next.(Model)
}

// openScreen presses Enter on the plugin and delivers the open reply.
func openScreen(t *testing.T, m Model) Model {
	t.Helper()
	m, cmd := updateKey(t, m, tea.KeyMsg{Type: tea.KeyEnter})
	if m.overlay != overlayPluginScreen || m.plugins.screen == nil || !m.plugins.screen.busy {
		t.Fatalf("enter did not open a screen: overlay %v", m.overlay)
	}
	m = deliver(t, m, cmd)
	if m.plugins.screen == nil || m.plugins.screen.screen == nil || m.plugins.screen.busy {
		t.Fatal("the open reply was not applied")
	}
	return m
}

func lastRequest(t *testing.T, dir string) string {
	t.Helper()
	reqs := sentRequests(t, dir)
	if len(reqs) == 0 {
		t.Fatal("the plugin received no request")
	}
	return reqs[len(reqs)-1]
}

func TestScreenOpensFromPluginListAndRendersList(t *testing.T) {
	m, dir := screenFixture(t, "capabilities = [\"ui.screen\"]\n", listReply)
	if !strings.Contains(ansi.Strip(m.renderPluginOverlay()), "enter open") {
		t.Fatalf("the plugin list must offer enter open:\n%s", ansi.Strip(m.renderPluginOverlay()))
	}
	m = openScreen(t, m)
	view := ansi.Strip(m.renderPluginScreen())
	for _, want := range []string{"Themes", "Alpha", "Beta", "Gamma", "first", "Edit", "Remove (d)", "Locked", "enter edit"} {
		if !strings.Contains(view, want) {
			t.Errorf("screen is missing %q:\n%s", want, view)
		}
	}
	if reqs := sentRequests(t, dir); len(reqs) != 1 || !strings.Contains(reqs[0], `"type":"open"`) {
		t.Fatalf("requests %v", reqs)
	}
	if strings.Contains(lastRequest(t, dir), `"state"`) {
		t.Fatal("an open request must carry no state")
	}

	// Esc closes the screen and returns to the plugin list; the plugin is not told.
	m, cmd := updateKey(t, m, tea.KeyMsg{Type: tea.KeyEsc})
	if cmd != nil || m.overlay != overlayPlugins || m.plugins.screen != nil {
		t.Fatalf("esc: overlay %v screen %v", m.overlay, m.plugins.screen)
	}
	if n := len(sentRequests(t, dir)); n != 1 {
		t.Fatalf("closing sent a request (%d total)", n)
	}
}

func TestScreenActionSendsItemAndEchoesState(t *testing.T) {
	m, dir := screenFixture(t, "capabilities = [\"ui.screen\"]\n", listReply)
	m = openScreen(t, m)
	m, _ = updateKey(t, m, tea.KeyMsg{Type: tea.KeyDown})
	m, cmd := updateKey(t, m, tea.KeyMsg{Type: tea.KeyEnter})
	if !m.plugins.screen.busy || m.plugins.running != "themes" {
		t.Fatal("enter on a list must fire the default action")
	}
	req := lastRequest(t, dir) // the script logs when started; run the command first
	_ = req
	m = deliver(t, m, cmd)
	got := lastRequest(t, dir)
	for _, want := range []string{`"type":"action"`, `"action":"edit"`, `"item":"beta"`, `"state":{"screen":"library"}`} {
		if !strings.Contains(got, want) {
			t.Errorf("request %s is missing %s", got, want)
		}
	}
	if m.plugins.running != "" || m.plugins.screen.busy {
		t.Fatal("still busy after the reply")
	}
}

func TestScreenKeepsSelectionByIDAcrossRefresh(t *testing.T) {
	m, dir := screenFixture(t, "capabilities = [\"ui.screen\"]\n", listReply)
	m = openScreen(t, m)
	m, _ = updateKey(t, m, tea.KeyMsg{Type: tea.KeyDown})
	m, _ = updateKey(t, m, tea.KeyMsg{Type: tea.KeyDown}) // gamma
	if m.plugins.screen.selectedID != "gamma" {
		t.Fatalf("selected %q", m.plugins.screen.selectedID)
	}
	// The plugin reorders and adds rows; gamma moves to the top.
	setReply(t, dir, `{"screen":{"title":"Themes","list":{"items":[
		{"id":"gamma","label":"Gamma"},{"id":"new","label":"New"},{"id":"alpha","label":"Alpha"}]},
		"actions":[{"id":"edit","label":"Edit","default":true}]}}`)
	m, cmd := updateKey(t, m, tea.KeyMsg{Type: tea.KeyEnter})
	m = deliver(t, m, cmd)
	if it, ok := m.plugins.screen.selectedItem(); !ok || it.ID != "gamma" || m.plugins.screen.cursor != 0 {
		t.Fatalf("selection followed the row, not the id: cursor %d item %+v", m.plugins.screen.cursor, it)
	}
}

func TestScreenFilterIsLocalAndCoversTheCurrentPage(t *testing.T) {
	m, dir := screenFixture(t, "capabilities = [\"ui.screen\"]\n", listReply)
	m = openScreen(t, m)
	before := len(sentRequests(t, dir))
	m, _ = updateKey(t, m, runes("/"))
	if !m.plugins.screen.filtering {
		t.Fatal("/ must start the filter")
	}
	for _, r := range "amm" {
		m, _ = updateKey(t, m, runes(string(r)))
	}
	if items := m.plugins.screen.visibleItems(); len(items) != 1 || items[0].ID != "gamma" {
		t.Fatalf("filter result %+v", items)
	}
	if m.plugins.screen.selectedID != "gamma" {
		t.Fatalf("selected %q", m.plugins.screen.selectedID)
	}
	if got := len(sentRequests(t, dir)); got != before {
		t.Fatalf("filtering called the plugin (%d -> %d requests)", before, got)
	}
	// Esc clears the filter first, then leaves it, and only then closes.
	m, _ = updateKey(t, m, tea.KeyMsg{Type: tea.KeyEsc})
	if m.plugins.screen.filterText != "" || !m.plugins.screen.filtering || m.overlay != overlayPluginScreen {
		t.Fatal("first esc must clear the filter text and keep typing")
	}
	m, _ = updateKey(t, m, tea.KeyMsg{Type: tea.KeyEsc})
	if m.plugins.screen.filtering || m.overlay != overlayPluginScreen {
		t.Fatal("second esc must leave the filter, not the screen")
	}
	m, _ = updateKey(t, m, tea.KeyMsg{Type: tea.KeyEsc})
	if m.overlay != overlayPlugins {
		t.Fatalf("third esc must close the screen, overlay %v", m.overlay)
	}
}

func TestScreenPagingKeysFireReservedActions(t *testing.T) {
	m, dir := screenFixture(t, "capabilities = [\"ui.screen\"]\n", `{"screen":{"title":"T","list":{"page":{"number":1,"total":2},"items":[{"id":"a","label":"A"}]},"actions":[]}}`)
	m = openScreen(t, m)
	n := len(sentRequests(t, dir))
	m, cmd := updateKey(t, m, runes("["))
	if cmd != nil || len(sentRequests(t, dir)) != n {
		t.Fatal("[ on the first page must do nothing")
	}
	m, cmd = updateKey(t, m, runes("]"))
	setReply(t, dir, `{"screen":{"title":"T","list":{"page":{"number":2,"total":2},"items":[{"id":"b","label":"B"}]},"actions":[]}}`)
	m = deliver(t, m, cmd)
	if got := lastRequest(t, dir); !strings.Contains(got, `"action":"page.next"`) {
		t.Fatalf("request %s", got)
	}
	if view := ansi.Strip(m.renderPluginScreen()); !strings.Contains(view, "page 2/2") {
		t.Fatalf("page marker missing:\n%s", view)
	}
	_, cmd = updateKey(t, m, runes("]"))
	if cmd != nil {
		t.Fatal("] on the last page must do nothing")
	}
}

func TestScreenDisabledActionShowsReasonAndSendsNothing(t *testing.T) {
	m, dir := screenFixture(t, "capabilities = [\"ui.screen\"]\n", listReply)
	m = openScreen(t, m)
	n := len(sentRequests(t, dir))
	m, _ = updateKey(t, m, tea.KeyMsg{Type: tea.KeyTab})
	if m.plugins.screen.focus != screenFocusActions {
		t.Fatal("tab must reach the action bar")
	}
	m, _ = updateKey(t, m, tea.KeyMsg{Type: tea.KeyRight})
	m, _ = updateKey(t, m, tea.KeyMsg{Type: tea.KeyRight}) // Locked
	m, cmd := updateKey(t, m, tea.KeyMsg{Type: tea.KeyEnter})
	if cmd != nil || len(sentRequests(t, dir)) != n {
		t.Fatal("a disabled action must not call the plugin")
	}
	if view := ansi.Strip(m.renderPluginScreen()); !strings.Contains(view, "nothing to lock") {
		t.Fatalf("the reason is not shown:\n%s", view)
	}
}

func TestScreenItemActionsAreUnavailableOnAnEmptyList(t *testing.T) {
	m, dir := screenFixture(t, "capabilities = [\"ui.screen\"]\n", `{"screen":{"title":"T","list":{"empty":"No themes yet","items":[]},
		"actions":[{"id":"edit","label":"Edit","default":true},{"id":"new","label":"New","scope":"screen"}]}}`)
	m = openScreen(t, m)
	if view := ansi.Strip(m.renderPluginScreen()); !strings.Contains(view, "No themes yet") {
		t.Fatalf("empty text missing:\n%s", view)
	}
	n := len(sentRequests(t, dir))
	m, cmd := updateKey(t, m, tea.KeyMsg{Type: tea.KeyEnter})
	if cmd != nil || len(sentRequests(t, dir)) != n || !strings.Contains(m.plugins.screen.notice.Text, "no item selected") {
		t.Fatalf("an item action on an empty list must be refused: notice %+v", m.plugins.screen.notice)
	}
}

func TestScreenDestructiveConfirmationDefaultsToCancel(t *testing.T) {
	m, dir := screenFixture(t, "capabilities = [\"ui.screen\"]\n", listReply)
	m = openScreen(t, m)
	n := len(sentRequests(t, dir))

	m, cmd := updateKey(t, m, runes("d")) // the Remove accelerator
	if cmd != nil || m.plugins.screen.confirm == nil || m.plugins.screen.confirm.cursor != 0 {
		t.Fatalf("a destructive action must open a confirmation focused on Cancel: %+v", m.plugins.screen.confirm)
	}
	if view := ansi.Strip(m.renderPluginScreen()); !strings.Contains(view, "Remove the selected theme.") || !strings.Contains(view, "Cancel") {
		t.Fatalf("confirmation not drawn:\n%s", view)
	}
	m, cmd = updateKey(t, m, tea.KeyMsg{Type: tea.KeyEnter})
	if cmd != nil || m.plugins.screen.confirm != nil || len(sentRequests(t, dir)) != n {
		t.Fatal("enter on the default (Cancel) must not run the action")
	}

	m, _ = updateKey(t, m, runes("d"))
	m, _ = updateKey(t, m, tea.KeyMsg{Type: tea.KeyEsc})
	if m.plugins.screen.confirm != nil || m.overlay != overlayPluginScreen {
		t.Fatal("esc must cancel the confirmation only")
	}

	m, _ = updateKey(t, m, runes("d"))
	m, _ = updateKey(t, m, tea.KeyMsg{Type: tea.KeyRight})
	m, cmd = updateKey(t, m, tea.KeyMsg{Type: tea.KeyEnter})
	m = deliver(t, m, cmd)
	if got := lastRequest(t, dir); !strings.Contains(got, `"action":"remove"`) || !strings.Contains(got, `"item":"alpha"`) {
		t.Fatalf("the confirmed event was not sent: %s", got)
	}
}

func TestScreenNewScreenDropsPendingConfirmation(t *testing.T) {
	m, _ := screenFixture(t, "capabilities = [\"ui.screen\"]\n", listReply)
	m = openScreen(t, m)
	m, _ = updateKey(t, m, runes("d"))
	if m.plugins.screen.confirm == nil {
		t.Fatal("no confirmation")
	}
	m.plugins.screen.applyScreen(m.plugins.screen.screen)
	if m.plugins.screen.confirm != nil {
		t.Fatal("a new screen must drop a pending confirmation")
	}
}

const formReply = `{"screen":{"title":"Edit","form":{"fields":[
  {"id":"label","label":"Label","type":"text","value":"Ocean","max":20},
  {"id":"accent","label":"Accent","type":"color","value":"#4fb3d9"},
  {"id":"muted","label":"Muted","type":"color","optional":true,"value":"#819aa9"},
  {"id":"dark","label":"Dark","type":"bool","value":false},
  {"id":"style","label":"Style","type":"select","value":"soft","options":[{"id":"soft","label":"Soft"},{"id":"bold","label":"Bold"}]}]},
 "actions":[{"id":"save","label":"Save","default":true},{"id":"cancel","label":"Cancel"}]},"state":{"screen":"edit"}}`

func TestScreenFormKeepsTypedValuesAcrossAnError(t *testing.T) {
	m, dir := screenFixture(t, "capabilities = [\"ui.screen\"]\n", formReply)
	m = openScreen(t, m)
	// A focused text field takes j, k and q as text.
	for _, r := range "jkq" {
		m, _ = updateKey(t, m, runes(string(r)))
	}
	if got := m.plugins.screen.fields[0].input.Value(); got != "Oceanjkq" || m.plugins.screen.cursor != 0 {
		t.Fatalf("typing moved focus or was lost: %q cursor %d", got, m.plugins.screen.cursor)
	}
	// Move through the other fields: bool toggles, select cycles.
	for range 3 {
		m, _ = updateKey(t, m, tea.KeyMsg{Type: tea.KeyDown})
	}
	m, _ = updateKey(t, m, runes(" "))
	m, _ = updateKey(t, m, tea.KeyMsg{Type: tea.KeyDown})
	m, _ = updateKey(t, m, tea.KeyMsg{Type: tea.KeyRight})
	vals := m.plugins.screen.formValues()
	if vals["label"] != "Oceanjkq" || vals["dark"] != true || vals["style"] != "bold" || vals["accent"] != "#4fb3d9" {
		t.Fatalf("values %v", vals)
	}

	// The save fails; the screen and everything typed stay.
	if err := os.WriteFile(filepath.Join(dir, "fail.flag"), nil, 0o644); err != nil {
		t.Fatal(err)
	}
	m, cmd := updateKey(t, m, tea.KeyMsg{Type: tea.KeyEnter})
	m = deliver(t, m, cmd)
	if got := lastRequest(t, dir); !strings.Contains(got, `"label":"Oceanjkq"`) || !strings.Contains(got, `"style":"bold"`) || !strings.Contains(got, `"dark":true`) {
		t.Fatalf("form values not sent: %s", got)
	}
	s := m.plugins.screen
	if s.notice == nil || s.notice.Tone != plugin.ToneCritical || !strings.Contains(s.notice.Text, "it broke") {
		t.Fatalf("notice %+v", s.notice)
	}
	if v := s.formValues(); v["label"] != "Oceanjkq" || v["dark"] != true || v["style"] != "bold" {
		t.Fatalf("typed values were lost after the error: %v", v)
	}
	if m.overlay != overlayPluginScreen {
		t.Fatal("a later error must keep the screen")
	}
}

func TestScreenColorFieldUsesTheSharedPickerWithoutTouchingTagColors(t *testing.T) {
	m, _ := screenFixture(t, "capabilities = [\"ui.screen\"]\n", formReply)
	m = openScreen(t, m)
	m, _ = updateKey(t, m, tea.KeyMsg{Type: tea.KeyDown}) // accent
	cfgBefore := m.cfg
	m, _ = updateKey(t, m, tea.KeyMsg{Type: tea.KeyEnter})
	if m.overlay != overlayColorPicker || m.colorPicker.target != colorTargetField {
		t.Fatalf("the color field must open the shared picker: overlay %v target %v", m.overlay, m.colorPicker.target)
	}
	if m.colorPicker.hex() != "#4fb3d9" {
		t.Fatalf("picker starts at %s", m.colorPicker.hex())
	}
	if view := ansi.Strip(m.renderColorPicker()); !strings.Contains(view, "Accent") {
		t.Fatalf("picker title missing the field label:\n%s", view)
	}
	// Nudge the first slider, then confirm.
	m, _ = updateKey(t, m, tea.KeyMsg{Type: tea.KeyRight})
	picked := m.colorPicker.hex()
	if picked == "#4fb3d9" {
		t.Fatal("the slider did not move")
	}
	m, _ = updateKey(t, m, tea.KeyMsg{Type: tea.KeyEnter})
	if m.overlay != overlayPluginScreen || m.plugins.screen.fields[1].color != picked {
		t.Fatalf("color not stored: overlay %v field %q want %q", m.overlay, m.plugins.screen.fields[1].color, picked)
	}
	if !reflect.DeepEqual(cfgBefore, m.cfg) {
		t.Fatal("picking a plugin color changed the configuration (tag colors)")
	}

	// Esc leaves the field as it was.
	m, _ = updateKey(t, m, tea.KeyMsg{Type: tea.KeyEnter})
	m, _ = updateKey(t, m, tea.KeyMsg{Type: tea.KeyRight})
	m, _ = updateKey(t, m, tea.KeyMsg{Type: tea.KeyEsc})
	if m.plugins.screen.fields[1].color != picked || m.overlay != overlayPluginScreen {
		t.Fatal("esc in the picker must not change the field")
	}

	// An optional color clears with x; a required one does not.
	m, _ = updateKey(t, m, runes("x"))
	if m.plugins.screen.fields[1].color != picked {
		t.Fatal("x cleared a required color")
	}
	m, _ = updateKey(t, m, tea.KeyMsg{Type: tea.KeyDown})
	m, _ = updateKey(t, m, runes("x"))
	if m.plugins.screen.fields[2].color != "" {
		t.Fatal("x did not clear the optional color")
	}
}

func TestScreenStaleRepliesAreIgnored(t *testing.T) {
	m, _ := screenFixture(t, "capabilities = [\"ui.screen\"]\n", listReply)
	m, cmd1 := updateKey(t, m, tea.KeyMsg{Type: tea.KeyEnter})
	stale, ok := cmd1().(pluginScreenMsg)
	if !ok {
		t.Fatal("no reply")
	}
	// Close and reopen: a new session is in flight when the old reply lands.
	m, _ = updateKey(t, m, tea.KeyMsg{Type: tea.KeyEsc})
	if m.plugins.running != "" {
		t.Fatal("closing must clear the running plugin")
	}
	m, _ = updateKey(t, m, tea.KeyMsg{Type: tea.KeyEnter})
	if m.plugins.running != "themes" || m.plugins.screen.session == stale.Session {
		t.Fatal("reopening must start a new session")
	}
	next, _ := m.Update(stale)
	m = next.(Model)
	if m.plugins.running != "themes" || !m.plugins.screen.busy || m.plugins.screen.screen != nil {
		t.Fatalf("a stale reply changed the new session: running %q busy %v screen %v", m.plugins.running, m.plugins.screen.busy, m.plugins.screen.screen)
	}

	// An older request of the same session is ignored too.
	older := pluginScreenMsg{PluginID: "themes", Session: m.plugins.screen.session, Request: m.plugins.screen.request - 1}
	next, _ = m.Update(older)
	m = next.(Model)
	if !m.plugins.screen.busy {
		t.Fatal("a superseded request cleared the busy state")
	}

	// A reply with no session at all is dropped silently.
	m, _ = updateKey(t, m, tea.KeyMsg{Type: tea.KeyEsc})
	next, cmd := m.Update(stale)
	m = next.(Model)
	if cmd != nil || m.overlay != overlayPlugins {
		t.Fatalf("a reply for a closed session did something: overlay %v", m.overlay)
	}
}

func TestScreenEscCancelsTheCallInFlight(t *testing.T) {
	m, dir := screenFixture(t, "capabilities = [\"ui.screen\"]\n", listReply)
	if err := os.WriteFile(filepath.Join(dir, "sleep.flag"), nil, 0o644); err != nil {
		t.Fatal(err)
	}
	m, cmd := updateKey(t, m, tea.KeyMsg{Type: tea.KeyEnter})
	done := make(chan pluginScreenMsg, 1)
	go func() { done <- cmd().(pluginScreenMsg) }()
	time.Sleep(300 * time.Millisecond) // let the plugin start
	started := time.Now()
	m, _ = updateKey(t, m, tea.KeyMsg{Type: tea.KeyEsc})
	if m.overlay != overlayPlugins || m.plugins.screen != nil || m.plugins.running != "" {
		t.Fatalf("esc while busy: overlay %v running %q", m.overlay, m.plugins.running)
	}
	select {
	case msg := <-done:
		if msg.Err == nil {
			t.Fatal("a cancelled call must report an error")
		}
		if time.Since(started) > 3*time.Second {
			t.Fatal("cancelling did not stop the plugin promptly")
		}
	case <-time.After(4 * time.Second):
		t.Fatal("the plugin process was not stopped by esc")
	}
}

func TestScreenNothingIsDispatchedByFocusOrReceipt(t *testing.T) {
	m, dir := screenFixture(t, "capabilities = [\"ui.screen\"]\n", listReply)
	m = openScreen(t, m)
	for _, k := range []tea.KeyMsg{{Type: tea.KeyTab}, {Type: tea.KeyRight}, {Type: tea.KeyLeft}, {Type: tea.KeyShiftTab}, {Type: tea.KeyDown}, {Type: tea.KeyUp}, {Type: tea.KeyPgDown}} {
		var cmd tea.Cmd
		m, cmd = updateKey(t, m, k)
		if cmd != nil {
			t.Fatalf("%v produced a command", k)
		}
	}
	if n := len(sentRequests(t, dir)); n != 1 {
		t.Fatalf("%d requests after navigation, want only the open", n)
	}
}

func TestScreenIgnoresDuplicateDispatchWhileBusy(t *testing.T) {
	m, dir := screenFixture(t, "capabilities = [\"ui.screen\"]\n", listReply)
	m = openScreen(t, m)
	m, cmd := updateKey(t, m, tea.KeyMsg{Type: tea.KeyEnter})
	if cmd == nil || !m.plugins.screen.busy {
		t.Fatal("first enter must dispatch")
	}
	_, again := updateKey(t, m, tea.KeyMsg{Type: tea.KeyEnter})
	if again != nil {
		t.Fatal("a second enter while busy must not dispatch")
	}
	_ = dir
}

func TestScreenAcceleratorsRespectRemappedNavigation(t *testing.T) {
	m, _ := screenFixture(t, "capabilities = [\"ui.screen\"]\n", listReply)
	m = openScreen(t, m)
	if !strings.Contains(ansi.Strip(m.screenActionBar(m.plugins.screen, 80, newManagerChrome(80, m.styles.Theme, false))), "Remove (d)") {
		t.Fatal("the d accelerator must show by default")
	}
	m.keys.Down = key.NewBinding(key.WithKeys("d"))
	m.keys.Up = key.NewBinding(key.WithKeys("x"))
	bar := ansi.Strip(m.screenActionBar(m.plugins.screen, 80, newManagerChrome(80, m.styles.Theme, false)))
	if strings.Contains(bar, "(d)") {
		t.Fatalf("an accelerator shadowed by a navigation binding is still shown: %s", bar)
	}
	m, cmd := updateKey(t, m, runes("d"))
	if cmd != nil || m.plugins.screen.confirm != nil || m.plugins.screen.cursor != 1 {
		t.Fatalf("d must navigate, not fire the action: cursor %d", m.plugins.screen.cursor)
	}
}

func TestScreenRendersWithinThePanelAtEverySize(t *testing.T) {
	reply := `{"screen":{"title":"日本語のテーマ管理","subtitle":"サブタイトル","view":{"title":"Palette","blocks":[{"type":"swatch","items":[{"label":"Accent","color":"#4fb3d9"}]}]},
		"list":{"label":"一覧","items":[{"id":"a","label":"日本語のとても長いテーマの名前をここに書きます","detail":"日本語の説明文がここに入ります、長いです"},
		{"id":"b","label":"Beta","detail":"x"}]},"actions":[{"id":"edit","label":"編集","default":true},{"id":"new","label":"New","scope":"screen"}]}}`
	m, _ := screenFixture(t, "capabilities = [\"ui.screen\"]\n", reply)
	m = openScreen(t, m)
	for _, size := range [][2]int{{60, 20}, {80, 24}, {120, 40}, {40, 12}} {
		m.width, m.height = size[0], size[1]
		out := m.renderPluginScreen()
		plain := ansi.Strip(out)
		panelW, panelH := m.screenPanelSize()
		for i, line := range strings.Split(plain, "\n") {
			if w := lipgloss.Width(line); w > panelW+2 { // the box adds a border cell each side
				t.Fatalf("%dx%d: line %d is %d cells, panel is %d:\n%s", size[0], size[1], i, w, panelW, plain)
			}
		}
		if h := strings.Count(plain, "\n") + 1; h > panelH+2 {
			t.Fatalf("%dx%d: panel is %d rows tall for %d", size[0], size[1], h, panelH)
		}
		if size[0] >= 60 && !strings.Contains(plain, "esc close") {
			t.Errorf("%dx%d: footer missing:\n%s", size[0], size[1], plain)
		}
	}
	// The selected row stays visible when the list is longer than the panel.
	var items []string
	for i := range 40 {
		items = append(items, `{"id":"i`+string(rune('a'+i%26))+string(rune('a'+i/26))+`","label":"Row `+string(rune('A'+i%26))+string(rune('A'+i/26))+`"}`)
	}
	m, dir := screenFixture(t, "capabilities = [\"ui.screen\"]\n", `{"screen":{"title":"Long","list":{"items":[`+strings.Join(items, ",")+`]},"actions":[{"id":"go","label":"Go","default":true}]}}`)
	_ = dir
	m.width, m.height = 60, 20
	m = openScreen(t, m)
	for range 30 {
		m, _ = updateKey(t, m, tea.KeyMsg{Type: tea.KeyDown})
	}
	if view := ansi.Strip(m.renderPluginScreen()); !strings.Contains(view, "Row EB") || !strings.Contains(view, "Go") {
		t.Fatalf("the selected row or the action bar scrolled out of view:\n%s", view)
	}
}

func TestScreenPlainThemeNeverReliesOnColor(t *testing.T) {
	m, _ := screenFixture(t, "capabilities = [\"ui.screen\"]\n", listReply)
	m = openScreen(t, m)
	vt52, _ := ThemeByName(ThemeNameVT52)
	m.setStyles(BuildStyles(vt52, "compact", "square"))
	view := ansi.Strip(m.renderPluginScreen())
	for _, want := range []string{"[Edit]", "> ", "+- "} {
		if !strings.Contains(view, want) {
			t.Errorf("plain screen is missing %q:\n%s", want, view)
		}
	}
	m, _ = updateKey(t, m, tea.KeyMsg{Type: tea.KeyTab})
	if view := ansi.Strip(m.renderPluginScreen()); !strings.Contains(view, "[>Edit<]") {
		t.Fatalf("the focused action needs a text marker:\n%s", view)
	}
}

// Plugin text is validated when it is parsed; the renderer sanitizes it again
// as defense in depth, so a Screen built without the parser still cannot put an
// escape sequence on the terminal.
func TestScreenRendererSanitizesPluginText(t *testing.T) {
	m, _ := screenFixture(t, "capabilities = [\"ui.screen\"]\n", listReply)
	m = openScreen(t, m)
	hostile := "evil\x1b]0;pwned\x07\x1b[31m"
	m.plugins.screen.screen = &plugin.Screen{
		Title: hostile, Subtitle: hostile,
		List:    &plugin.ScreenList{Label: hostile, Items: []plugin.ScreenItem{{ID: "a", Label: hostile, Detail: hostile, Tone: plugin.ToneNeutral}}},
		Actions: []plugin.ScreenAction{{ID: "go", Label: hostile, Scope: plugin.ScopeItem, Enabled: true, Default: true}},
		Message: &plugin.ScreenMessage{Text: hostile},
	}
	m.plugins.screen.notice = m.plugins.screen.screen.Message
	m.plugins.screen.syncSelection()
	out := m.renderPluginScreen()
	if strings.Contains(out, "\x1b]") || strings.Contains(out, "\x07") || strings.Contains(ansi.Strip(out), "\x1b") {
		t.Fatalf("plugin text put a control sequence on the screen: %q", out)
	}
	if !strings.Contains(ansi.Strip(out), "evil") {
		t.Fatal("the text itself should still be shown")
	}
}

func TestScreenErrorOnOpenClosesWithStatus(t *testing.T) {
	m, dir := screenFixture(t, "capabilities = [\"ui.screen\"]\n", listReply)
	if err := os.WriteFile(filepath.Join(dir, "fail.flag"), nil, 0o644); err != nil {
		t.Fatal(err)
	}
	m, cmd := updateKey(t, m, tea.KeyMsg{Type: tea.KeyEnter})
	m = deliver(t, m, cmd)
	if m.overlay != overlayPlugins || m.plugins.screen != nil || !m.statusErr || !strings.Contains(m.statusMsg, "it broke") {
		t.Fatalf("overlay %v status %q err %v", m.overlay, m.statusMsg, m.statusErr)
	}
}

func TestScreenCloseResponseEndsTheSession(t *testing.T) {
	m, dir := screenFixture(t, "capabilities = [\"ui.screen\"]\n", listReply)
	m = openScreen(t, m)
	setReply(t, dir, `{"close":{"message":{"text":"All done","tone":"positive"}}}`)
	m, cmd := updateKey(t, m, tea.KeyMsg{Type: tea.KeyEnter})
	m = deliver(t, m, cmd)
	if m.overlay != overlayPlugins || m.plugins.screen != nil || m.statusMsg != "All done" || m.statusErr {
		t.Fatalf("overlay %v status %q", m.overlay, m.statusMsg)
	}
}

func TestScreenRefusesToStartWhilePluginRuns(t *testing.T) {
	m, _ := screenFixture(t, "capabilities = [\"ui.screen\"]\n", listReply)
	m.plugins.running = "other"
	m, cmd := updateKey(t, m, tea.KeyMsg{Type: tea.KeyEnter})
	if cmd == nil { // the status-clear tick
		t.Fatal("expected only the status tick")
	}
	if m.overlay != overlayPlugins || m.plugins.screen != nil || !strings.Contains(m.statusMsg, "already running") {
		t.Fatalf("overlay %v status %q", m.overlay, m.statusMsg)
	}
}

// ── Launch menu ──────────────────────────────────────────────────────────────

func TestLaunchMenuListsEveryCapabilityDefaultFirst(t *testing.T) {
	m, _ := screenFixture(t, "capabilities = [\"report.run\", \"ui.screen\"]\ndefault_action = \"ui.screen\"\n\n[permissions]\nanalytics_read = true\n", listReply)
	view := ansi.Strip(m.renderPluginOverlay())
	if !strings.Contains(view, "enter open") || !strings.Contains(view, "o more") {
		t.Fatalf("hints for a plugin with two launches:\n%s", view)
	}
	m, cmd := updateKey(t, m, runes("o"))
	if cmd != nil || m.overlay != overlayPluginMenu {
		t.Fatalf("o must open the menu: overlay %v", m.overlay)
	}
	menu := ansi.Strip(m.renderPluginMenu())
	if i, j := strings.Index(menu, "open (default)"), strings.Index(menu, "run report"); i < 0 || j < 0 || i > j {
		t.Fatalf("the default must come first:\n%s", menu)
	}
	// Esc returns to the list; the menu launches the other capability.
	m, _ = updateKey(t, m, tea.KeyMsg{Type: tea.KeyEsc})
	if m.overlay != overlayPlugins {
		t.Fatal("esc must return to the plugin list")
	}
	m, _ = updateKey(t, m, runes("o"))
	m, _ = updateKey(t, m, tea.KeyMsg{Type: tea.KeyDown})
	m, cmd = updateKey(t, m, tea.KeyMsg{Type: tea.KeyEnter})
	if cmd == nil || m.plugins.running != "themes" {
		t.Fatalf("the report did not start from the menu: running %q", m.plugins.running)
	}
	if m.overlay == overlayPluginMenu {
		t.Fatal("the menu stayed open")
	}
}

func TestEnterRunsTheDefaultLaunch(t *testing.T) {
	m, _ := screenFixture(t, "capabilities = [\"report.run\", \"ui.screen\"]\ndefault_action = \"ui.screen\"\n\n[permissions]\nanalytics_read = true\n", listReply)
	m, _ = updateKey(t, m, tea.KeyMsg{Type: tea.KeyEnter})
	if m.overlay != overlayPluginScreen {
		t.Fatalf("the default is ui.screen, overlay %v", m.overlay)
	}
	if m.plugins.screen.origin != overlayPlugins {
		t.Fatalf("origin %v", m.plugins.screen.origin)
	}
}

func TestMenuNotOfferedForSingleCapabilityPlugin(t *testing.T) {
	m, _ := screenFixture(t, "capabilities = [\"ui.screen\"]\n", listReply)
	if strings.Contains(ansi.Strip(m.renderPluginOverlay()), "o more") {
		t.Fatal("a plugin with one launch capability has nothing to choose")
	}
	m, _ = updateKey(t, m, runes("o"))
	if m.overlay != overlayPlugins {
		t.Fatal("o opened a menu for a single capability")
	}
}

// ── Terminal ─────────────────────────────────────────────────────────────────

func terminalFixture(t *testing.T) (Model, string) {
	t.Helper()
	if runtime.GOOS == "windows" {
		t.Skip("shell-script test plugins need a Unix shell")
	}
	orig := configSave
	configSave = func(config.Config) error { return nil }
	t.Cleanup(func() { configSave = orig })
	root := t.TempDir()
	dir := installScreenPlugin(t, root, "term", "capabilities = [\"ui.terminal\"]\nterminal_command = \"tool\"\n", listReply)
	if err := os.WriteFile(filepath.Join(dir, "tool"), []byte("#!/bin/sh\nexit 0\n"), 0o755); err != nil {
		t.Fatal(err)
	}
	m := newPluginModel(t, root)
	m.width, m.height = 100, 34
	m.overlay = overlayPlugins
	return m, dir
}

func TestTerminalNeedsApprovalBoundToTheProgram(t *testing.T) {
	m, dir := terminalFixture(t)
	if !strings.Contains(ansi.Strip(m.renderPluginOverlay()), "enter open terminal") {
		t.Fatalf("hint missing:\n%s", ansi.Strip(m.renderPluginOverlay()))
	}
	m, cmd := updateKey(t, m, tea.KeyMsg{Type: tea.KeyEnter})
	if cmd != nil || m.overlay != overlayPluginConfirm || m.plugins.confirm == nil || m.plugins.confirm.kind != trustTerminal {
		t.Fatalf("the first launch must ask: overlay %v cmd %v", m.overlay, cmd != nil)
	}
	view := ansi.Strip(m.renderPluginConfirm())
	for _, want := range []string{"your user privileges", "cannot filter", "tool", "SHA-256"} {
		if !strings.Contains(view, want) {
			t.Errorf("trust prompt is missing %q:\n%s", want, view)
		}
	}
	// No: nothing is remembered and nothing launches.
	m, cmd = updateKey(t, m, runes("n"))
	if cmd != nil || m.cfg.PluginTerminalConsent("term") != "" || m.overlay != overlayPlugins {
		t.Fatal("declining must change nothing")
	}

	m, _ = updateKey(t, m, tea.KeyMsg{Type: tea.KeyEnter})
	fp := m.plugins.confirm.fingerprint
	m, cmd = updateKey(t, m, runes("y"))
	if cmd == nil || m.cfg.PluginTerminalConsent("term") != fp {
		t.Fatalf("approval must be saved and the program launched: consent %q want %q", m.cfg.PluginTerminalConsent("term"), fp)
	}

	// Approved and unchanged: no prompt.
	m.overlay = overlayPlugins
	m, cmd = updateKey(t, m, tea.KeyMsg{Type: tea.KeyEnter})
	if cmd == nil || m.overlay != overlayPlugins || m.plugins.confirm != nil && m.overlay == overlayPluginConfirm {
		t.Fatalf("an approved, unchanged program must launch without asking: overlay %v", m.overlay)
	}

	// The program changes: asks again.
	if err := os.WriteFile(filepath.Join(dir, "tool"), []byte("#!/bin/sh\necho changed\n"), 0o755); err != nil {
		t.Fatal(err)
	}
	m, cmd = updateKey(t, m, tea.KeyMsg{Type: tea.KeyEnter})
	if cmd != nil || m.overlay != overlayPluginConfirm {
		t.Fatalf("a changed program must ask again: overlay %v", m.overlay)
	}
}

func TestTerminalRevokeClearsApproval(t *testing.T) {
	m, _ := terminalFixture(t)
	fp, err := m.plugins.manager.TerminalFingerprint("term")
	if err != nil {
		t.Fatal(err)
	}
	if m.hasPluginSettingsPage("term") {
		t.Fatal("no settings page is needed before the program is approved")
	}
	m.cfg.SetPluginTerminalConsent("term", fp)
	rows := m.pluginSettingsRows("term")
	if len(rows) != 1 || rows[0].kind != rowRevokeTerminal {
		t.Fatalf("rows %+v", rows)
	}
	m, _ = m.openPluginSettings("term")
	m, _ = updateKey(t, m, tea.KeyMsg{Type: tea.KeyEnter})
	if m.cfg.PluginTerminalConsent("term") != "" || !strings.Contains(m.statusMsg, "revoked") {
		t.Fatalf("consent %q status %q", m.cfg.PluginTerminalConsent("term"), m.statusMsg)
	}
}

func TestTerminalClosedReportsOutcome(t *testing.T) {
	m, _ := terminalFixture(t)
	next, _ := m.Update(pluginTerminalClosedMsg{PluginID: "term"})
	m = next.(Model)
	if m.statusErr || !strings.Contains(m.statusMsg, "closed") {
		t.Fatalf("status %q", m.statusMsg)
	}
	next, _ = m.Update(pluginTerminalClosedMsg{PluginID: "term", Err: os.ErrPermission})
	m = next.(Model)
	if !m.statusErr {
		t.Fatalf("a failed program must be an error status: %q", m.statusMsg)
	}
}

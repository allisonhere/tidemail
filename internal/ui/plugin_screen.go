package ui

import (
	"context"
	"encoding/json"
	"strings"
	"time"

	"github.com/charmbracelet/bubbles/textinput"
	tea "github.com/charmbracelet/bubbletea"

	"github.com/allisonhere/tidemail/internal/plugin"
)

// Declarative plugin screens (ui.screen). A plugin answers each event with a
// screen: an optional structured view, then a selectable list or a form, and
// up to six actions. TideMail draws it with the same chrome as every other
// overlay and sends the plugin a new event only when the user presses a key:
// nothing is dispatched by rendering, by focus or selection changes, or by a
// response. Every id sent back comes from the last screen TideMail accepted.
//
// Each call is one short-lived process. A session owns a monotonically
// increasing request id and the cancel function of the call in flight, so a
// late reply for a closed session or a superseded request is dropped without
// touching the state of the current one.

// screenFocus says where the keyboard is on a screen.
type screenFocus int

const (
	// screenFocusBody is the list, the form field under the cursor, or the
	// scrolling view.
	screenFocusBody screenFocus = iota
	// screenFocusActions is the action bar.
	screenFocusActions
)

// screenPageStep is how many rows PageUp and PageDown move a list.
const screenPageStep = 10

// screenFieldState is the editable state of one form field.
type screenFieldState struct {
	input  textinput.Model // text
	on     bool            // bool
	option int             // select: index into the field's options
	color  string          // color: "#rrggbb", or "" when an optional color is unset
}

// screenConfirm is a host-drawn confirmation waiting for the user. It is bound
// to the session and request whose screen declared the action, and is dropped
// when any new screen arrives.
type screenConfirm struct {
	session, request int
	action           plugin.ScreenAction
	event            plugin.ScreenEvent
	// cursor is the focused button: 0 cancel, 1 confirm.
	cursor int
}

// pluginScreen is one open screen session.
type pluginScreen struct {
	pluginID string
	session  int
	request  int
	cancel   context.CancelFunc
	origin   overlayMode

	screen *plugin.Screen
	state  json.RawMessage
	busy   bool
	// previewAction is true while the request in flight fired an action the
	// last screen declared with preview, so a preview in the reply is expected.
	previewAction bool

	focus screenFocus
	// cursor is the selected row of the visible list, or the focused form
	// field.
	cursor int
	// selectedID is the selected list item, kept by id across refreshes.
	selectedID string
	actionIx   int
	scroll     int

	filter     textinput.Model
	filtering  bool
	filterText string

	fields  []screenFieldState
	confirm *screenConfirm
	notice  *plugin.ScreenMessage
	// preview is the host-drawn theme preview over the screen, if any.
	preview *screenPreview
}

// pluginScreenMsg carries one finished ui.screen call back to Update.
type pluginScreenMsg struct {
	PluginID string
	Session  int
	Request  int
	Result   plugin.ScreenResult
	Err      error
}

// pluginMenu is the host-owned menu of a plugin's launch capabilities.
type pluginMenu struct {
	pluginID string
	cursor   int
	origin   overlayMode
}

// ── Launching ────────────────────────────────────────────────────────────────

// pluginHasScreen reports whether the plugin declares ui.screen.
func (m Model) pluginHasScreen(pluginID string) bool {
	p, ok := m.plugins.manager.Plugin(pluginID)
	return ok && p.Manifest.HasCapability(plugin.CapabilityScreen)
}

// pluginHasTerminal reports whether the plugin declares ui.terminal.
func (m Model) pluginHasTerminal(pluginID string) bool {
	p, ok := m.plugins.manager.Plugin(pluginID)
	return ok && p.Manifest.HasCapability(plugin.CapabilityTerminal)
}

// pluginLaunches lists the launch capabilities the plugin declares.
func (m Model) pluginLaunches(pluginID string) []string {
	if p, ok := m.plugins.manager.Plugin(pluginID); ok {
		return p.Manifest.Launches()
	}
	return nil
}

// launchPlugin runs one launch capability of a plugin.
func (m Model) launchPlugin(pluginID, capability string) (tea.Model, tea.Cmd) {
	switch capability {
	case plugin.CapabilityReport:
		return m.startPluginReport(pluginID)
	case plugin.CapabilityScreen:
		return m.startPluginScreen(pluginID)
	case plugin.CapabilityTerminal:
		return m.startPluginTerminal(pluginID)
	}
	return m, nil
}

// launchDefault is what Enter does on a plugin in the plugin list.
func (m Model) launchDefault(pluginID string) (tea.Model, tea.Cmd) {
	if p, ok := m.plugins.manager.Plugin(pluginID); ok {
		if c := p.Manifest.DefaultLaunch(); c != "" {
			return m.launchPlugin(pluginID, c)
		}
	}
	return m, nil
}

// launchLabel is how a launch capability reads in hints and the menu.
func launchLabel(capability string) string {
	switch capability {
	case plugin.CapabilityScreen:
		return "open"
	case plugin.CapabilityTerminal:
		return "open terminal"
	}
	return "run report"
}

// startPluginScreen opens a screen session and sends the open event.
func (m Model) startPluginScreen(pluginID string) (tea.Model, tea.Cmd) {
	if m.plugins.running != "" {
		m.setStatus("a plugin is already running", true)
		return m, m.clearStatusCmd()
	}
	m.plugins.sessionSeq++
	m.plugins.screen = &pluginScreen{pluginID: pluginID, session: m.plugins.sessionSeq, origin: m.overlay}
	m.overlay = overlayPluginScreen
	cmd := m.screenCall(plugin.ScreenEvent{Type: plugin.EventOpen}, false)
	return m, cmd
}

// closePluginScreen ends the session. A call in flight is cancelled (the
// runner kills and reaps the plugin process); a side effect it already
// completed is not undone, and reopening starts from fresh state.
func (m *Model) closePluginScreen() {
	s := m.plugins.screen
	if s == nil {
		return
	}
	if s.cancel != nil {
		s.cancel()
	}
	if m.plugins.running == s.pluginID {
		m.plugins.running = ""
	}
	m.overlay = s.origin
	m.plugins.screen = nil
}

// screenCall starts one ui.screen call for the open session.
func (m *Model) screenCall(ev plugin.ScreenEvent, allowPreview bool) tea.Cmd {
	s := m.plugins.screen
	if s.cancel != nil {
		s.cancel()
	}
	parent := m.plugins.ctx
	if parent == nil {
		parent = context.Background()
	}
	ctx, cancel := context.WithTimeout(parent, plugin.DefaultTimeout+time.Second)
	s.cancel = cancel
	s.request++
	s.busy = true
	s.previewAction = allowPreview
	m.plugins.running = s.pluginID

	req := plugin.ScreenRequest{
		Event:        ev,
		State:        s.state,
		Context:      &plugin.ScreenContext{ActiveTheme: m.cfg.Theme},
		AllowPreview: allowPreview,
	}
	mgr, id, session, request := m.plugins.manager, s.pluginID, s.session, s.request
	return func() tea.Msg {
		res, err := mgr.Screen(ctx, id, req)
		return pluginScreenMsg{PluginID: id, Session: session, Request: request, Result: res, Err: err}
	}
}

// handlePluginScreenMsg applies a finished call. A reply for a session that is
// gone, or for a request that has since been superseded, is ignored entirely,
// so it cannot clear the busy state of the call that replaced it.
func (m Model) handlePluginScreenMsg(msg pluginScreenMsg) (tea.Model, tea.Cmd) {
	s := m.plugins.screen
	if s == nil || msg.Session != s.session || msg.Request != s.request {
		return m, nil
	}
	if s.cancel != nil {
		s.cancel()
		s.cancel = nil
	}
	s.busy = false
	if m.plugins.running == s.pluginID {
		m.plugins.running = ""
	}
	if msg.Err != nil {
		text := m.displayPluginError(msg.Err)
		if s.screen == nil {
			m.closePluginScreen()
			m.setStatus(text, true)
			return m, m.clearStatusCmd()
		}
		// The screen stays and so does everything typed on it.
		s.notice = &plugin.ScreenMessage{Text: text, Tone: plugin.ToneCritical}
		return m, nil
	}
	res := msg.Result
	if res.Close != nil {
		text, tone := res.Close.Text, res.Close.Tone
		m.closePluginScreen()
		if text == "" {
			return m, nil
		}
		m.setStatus(sanitizePluginLine(text), tone == plugin.ToneCritical)
		return m, m.clearStatusCmd()
	}
	s.state = res.State
	s.applyScreen(res.Screen)
	var cmds []tea.Cmd
	if p, ok := m.plugins.manager.Plugin(s.pluginID); ok && p.Manifest.Permissions.ThemePreview {
		// A theme tool may have changed the themes folder.
		cmds = append(cmds, m.rescanCustomThemes())
		if res.Preview != nil {
			s.preview = newScreenPreview(res.Preview)
		}
	}
	return m, tea.Batch(cmds...)
}

// applyScreen installs a new screen. The selection is kept by id, form fields
// start from the plugin's values (this is how a failed save hands the draft
// back), and any pending confirmation is dropped.
func (s *pluginScreen) applyScreen(sc *plugin.Screen) {
	prev := s.selectedID
	s.screen = sc
	s.fields = newScreenFields(sc.Form)
	s.filter = textinput.New()
	s.filter.Prompt = ""
	s.filter.CharLimit = 60
	s.filterText, s.filtering = "", false
	s.confirm = nil
	s.preview = nil
	s.notice = sc.Message
	s.scroll = 0
	s.focus = screenFocusBody
	s.cursor = 0
	s.actionIx = 0
	for i, a := range sc.Actions {
		if a.Default {
			s.actionIx = i
			break
		}
	}
	s.selectedID = ""
	if sc.List != nil {
		for i, it := range sc.List.Items {
			if it.ID == prev {
				s.cursor = i
				break
			}
		}
		s.syncSelection()
	}
	s.syncFieldFocus()
}

func newScreenFields(form []plugin.ScreenField) []screenFieldState {
	out := make([]screenFieldState, len(form))
	for i, f := range form {
		st := screenFieldState{}
		switch f.Type {
		case plugin.FieldText:
			in := textinput.New()
			in.Prompt = ""
			in.CharLimit = f.Max
			in.Placeholder = f.Placeholder
			in.SetValue(f.Text)
			in.CursorEnd()
			st.input = in
		case plugin.FieldBool:
			st.on = f.Bool
		case plugin.FieldSelect:
			for j, o := range f.Options {
				if o.ID == f.Text {
					st.option = j
				}
			}
		case plugin.FieldColor:
			st.color = f.Text
		}
		out[i] = st
	}
	return out
}

// syncFieldFocus focuses the text input under the cursor and blurs the rest.
func (s *pluginScreen) syncFieldFocus() {
	if s.screen == nil {
		return
	}
	for i, f := range s.screen.Form {
		if f.Type != plugin.FieldText || i >= len(s.fields) {
			continue
		}
		if i == s.cursor && s.focus == screenFocusBody {
			s.fields[i].input.Focus()
		} else {
			s.fields[i].input.Blur()
		}
	}
}

// formValues are the current field values by id: strings for text, select
// (the option id) and color fields, booleans for bool fields.
func (s *pluginScreen) formValues() map[string]any {
	if s.screen == nil || len(s.screen.Form) == 0 {
		return nil
	}
	out := make(map[string]any, len(s.screen.Form))
	for i, f := range s.screen.Form {
		st := s.fields[i]
		switch f.Type {
		case plugin.FieldText:
			out[f.ID] = st.input.Value()
		case plugin.FieldBool:
			out[f.ID] = st.on
		case plugin.FieldSelect:
			out[f.ID] = f.Options[st.option].ID
		case plugin.FieldColor:
			out[f.ID] = st.color
		}
	}
	return out
}

// setScreenFieldColor stores a color chosen in the color picker. It does
// nothing when the screen has since changed under it.
func (m *Model) setScreenFieldColor(index int, hex string) {
	s := m.plugins.screen
	if s == nil || s.screen == nil || index < 0 || index >= len(s.fields) || s.screen.Form[index].Type != plugin.FieldColor {
		return
	}
	s.fields[index].color = hex
}

// visibleItems are the list rows that pass the local filter. Filtering never
// calls the plugin and covers only the rows of the current page.
func (s *pluginScreen) visibleItems() []plugin.ScreenItem {
	if s.screen == nil || s.screen.List == nil {
		return nil
	}
	items := s.screen.List.Items
	if s.filterText == "" {
		return items
	}
	needle := strings.ToLower(s.filterText)
	var out []plugin.ScreenItem
	for _, it := range items {
		if strings.Contains(strings.ToLower(it.Label+" "+it.Detail), needle) {
			out = append(out, it)
		}
	}
	return out
}

func (s *pluginScreen) selectedItem() (plugin.ScreenItem, bool) {
	items := s.visibleItems()
	if s.cursor < 0 || s.cursor >= len(items) {
		return plugin.ScreenItem{}, false
	}
	return items[s.cursor], true
}

// syncSelection clamps the cursor to the visible rows and records the id of the
// selected one.
func (s *pluginScreen) syncSelection() {
	items := s.visibleItems()
	s.cursor = clamp(s.cursor, 0, max(0, len(items)-1))
	s.selectedID = ""
	if s.cursor < len(items) {
		s.selectedID = items[s.cursor].ID
	}
}

func (s *pluginScreen) moveCursor(delta int) {
	s.cursor += delta
	s.syncSelection()
}

// ── Keys ─────────────────────────────────────────────────────────────────────

// screenNavigationKeys are the bindings an action accelerator may never shadow.
func (m Model) screenKeyActive(a plugin.ScreenAction) bool {
	if a.Key == "" {
		return false
	}
	k := tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune(a.Key)}
	return !keyMatches(k, m.keys.Up, m.keys.Down, m.keys.Left, m.keys.Right, m.keys.Confirm,
		m.keys.Cancel, m.keys.Back, m.keys.Space, m.keys.PageUp, m.keys.PageDown)
}

// screenActionBlocked says why an action cannot run now, or "" when it can.
func screenActionBlocked(s *pluginScreen, a plugin.ScreenAction) string {
	if !a.Enabled {
		return a.DisabledReason
	}
	if a.Scope == plugin.ScopeItem {
		if _, ok := s.selectedItem(); !ok {
			return "no item selected"
		}
	}
	return ""
}

func (m Model) handlePluginScreenKey(msg tea.KeyMsg) (tea.Model, tea.Cmd) {
	s := m.plugins.screen
	if s == nil {
		m.overlay = overlayPlugins
		return m, nil
	}
	if s.preview != nil {
		return m.handleScreenPreviewKey(msg)
	}
	if s.confirm != nil {
		return m.handleScreenConfirmKey(msg)
	}
	if s.filtering {
		return m.handleScreenFilterKey(msg)
	}
	if keyMatches(msg, m.keys.Cancel, m.keys.Back) {
		m.closePluginScreen()
		return m, nil
	}
	if s.screen == nil || s.busy {
		return m, nil
	}
	sc := s.screen
	if sc.Form != nil {
		return m.handleScreenFormKey(msg)
	}

	if s.focus == screenFocusActions {
		return m.handleScreenActionBarKey(msg)
	}
	// List or view-only body.
	switch {
	case msg.Type == tea.KeyTab || msg.Type == tea.KeyShiftTab:
		if len(sc.Actions) > 0 {
			s.focus = screenFocusActions
		}
		return m, nil
	case sc.List != nil && keyMatches(msg, m.keys.Up):
		s.moveCursor(-1)
		return m, nil
	case sc.List != nil && keyMatches(msg, m.keys.Down):
		s.moveCursor(1)
		return m, nil
	case sc.List != nil && keyMatches(msg, m.keys.PageUp):
		s.moveCursor(-screenPageStep)
		return m, nil
	case sc.List != nil && keyMatches(msg, m.keys.PageDown):
		s.moveCursor(screenPageStep)
		return m, nil
	case sc.List == nil && keyMatches(msg, m.keys.Up):
		s.scroll = max(0, s.scroll-1)
		return m, nil
	case sc.List == nil && keyMatches(msg, m.keys.Down):
		s.scroll = min(s.scroll+1, m.screenMaxScroll(s))
		return m, nil
	case sc.List != nil && sc.List.Filterable && msg.String() == "/":
		s.filtering = true
		s.filter.Focus()
		return m, textinput.Blink
	case sc.List != nil && sc.List.Page != nil && msg.String() == "[" && sc.List.Page.Number > 1:
		return m.dispatchScreen(plugin.ScreenEvent{Type: plugin.EventAction, Action: plugin.ActionPagePrev}, false)
	case sc.List != nil && sc.List.Page != nil && msg.String() == "]" && sc.List.Page.Number < sc.List.Page.Total:
		return m.dispatchScreen(plugin.ScreenEvent{Type: plugin.EventAction, Action: plugin.ActionPageNext}, false)
	case keyMatches(msg, m.keys.Confirm):
		if a, ok := screenDefaultAction(sc); ok {
			return m.fireScreenAction(a)
		}
		return m, nil
	}
	for _, a := range sc.Actions {
		if m.screenKeyActive(a) && msg.String() == a.Key {
			return m.fireScreenAction(a)
		}
	}
	return m, nil
}

func screenDefaultAction(sc *plugin.Screen) (plugin.ScreenAction, bool) {
	for _, a := range sc.Actions {
		if a.Default {
			return a, true
		}
	}
	return plugin.ScreenAction{}, false
}

func (m Model) handleScreenActionBarKey(msg tea.KeyMsg) (tea.Model, tea.Cmd) {
	s := m.plugins.screen
	n := len(s.screen.Actions)
	switch {
	case msg.Type == tea.KeyTab || msg.Type == tea.KeyShiftTab || keyMatches(msg, m.keys.Up):
		s.focus = screenFocusBody
		s.syncFieldFocus()
	case keyMatches(msg, m.keys.Left):
		s.actionIx = (s.actionIx + n - 1) % n
	case keyMatches(msg, m.keys.Right):
		s.actionIx = (s.actionIx + 1) % n
	case keyMatches(msg, m.keys.Confirm):
		return m.fireScreenAction(s.screen.Actions[clamp(s.actionIx, 0, n-1)])
	default:
		if len(s.screen.Form) == 0 {
			for _, a := range s.screen.Actions {
				if m.screenKeyActive(a) && msg.String() == a.Key {
					return m.fireScreenAction(a)
				}
			}
		}
	}
	return m, nil
}

// handleScreenFormKey drives a form. A focused text field takes every key
// except the arrows, Tab and Enter, so typing j or k edits the text instead of
// moving focus.
func (m Model) handleScreenFormKey(msg tea.KeyMsg) (tea.Model, tea.Cmd) {
	s := m.plugins.screen
	if s.focus == screenFocusActions {
		return m.handleScreenActionBarKey(msg)
	}
	n := len(s.screen.Form)
	field := s.screen.Form[s.cursor]
	st := &s.fields[s.cursor]
	isText := field.Type == plugin.FieldText
	move := func(delta int) {
		pos := s.cursor + delta
		switch {
		case pos >= n:
			if len(s.screen.Actions) > 0 {
				s.focus = screenFocusActions
			} else {
				pos = 0
			}
			s.cursor = clamp(pos, 0, n-1)
		case pos < 0:
			if len(s.screen.Actions) > 0 {
				s.focus = screenFocusActions
			}
			s.cursor = n - 1
		default:
			s.cursor = pos
		}
		s.syncFieldFocus()
	}
	switch {
	case msg.Type == tea.KeyTab:
		move(1)
	case msg.Type == tea.KeyShiftTab:
		move(-1)
	case msg.Type == tea.KeyUp || (!isText && keyMatches(msg, m.keys.Up)):
		if s.cursor > 0 {
			move(-1)
		}
	case msg.Type == tea.KeyDown || (!isText && keyMatches(msg, m.keys.Down)):
		move(1)
	case keyMatches(msg, m.keys.Confirm):
		if field.Type == plugin.FieldColor {
			return m.openFieldColorPicker(overlayPluginScreen, sanitizePluginLine(field.Label), st.color, s.cursor)
		}
		if a, ok := screenDefaultAction(s.screen); ok {
			return m.fireScreenAction(a)
		}
	default:
		switch field.Type {
		case plugin.FieldText:
			var cmd tea.Cmd
			st.input, cmd = st.input.Update(msg)
			return m, cmd
		case plugin.FieldBool:
			if keyMatches(msg, m.keys.Space, m.keys.Left, m.keys.Right) {
				st.on = !st.on
			}
		case plugin.FieldSelect:
			count := len(field.Options)
			switch {
			case keyMatches(msg, m.keys.Left):
				st.option = (st.option + count - 1) % count
			case keyMatches(msg, m.keys.Right, m.keys.Space):
				st.option = (st.option + 1) % count
			}
		case plugin.FieldColor:
			if msg.String() == "x" && field.Optional {
				st.color = ""
			}
		}
	}
	return m, nil
}

func (m Model) handleScreenFilterKey(msg tea.KeyMsg) (tea.Model, tea.Cmd) {
	s := m.plugins.screen
	switch {
	case keyMatches(msg, m.keys.Cancel, m.keys.Back):
		if s.filter.Value() != "" {
			s.filter.Reset()
			s.filterText = ""
			s.cursor = 0
			s.syncSelection()
		} else {
			s.filtering = false
			s.filter.Blur()
		}
	case keyMatches(msg, m.keys.Confirm):
		s.filtering = false
		s.filter.Blur()
	case msg.Type == tea.KeyUp:
		s.moveCursor(-1)
	case msg.Type == tea.KeyDown:
		s.moveCursor(1)
	default:
		var cmd tea.Cmd
		s.filter, cmd = s.filter.Update(msg)
		if s.filterText != s.filter.Value() {
			s.filterText = s.filter.Value()
			s.cursor = 0
			s.syncSelection()
		}
		return m, cmd
	}
	return m, nil
}

// fireScreenAction runs an action the user chose: it checks the action against
// the last accepted screen, asks for confirmation when the action declares one,
// and otherwise sends the event.
func (m Model) fireScreenAction(a plugin.ScreenAction) (tea.Model, tea.Cmd) {
	s := m.plugins.screen
	if s.busy || s.screen == nil {
		return m, nil
	}
	if reason := screenActionBlocked(s, a); reason != "" {
		s.notice = &plugin.ScreenMessage{Text: reason, Tone: plugin.ToneAttention}
		return m, nil
	}
	ev := plugin.ScreenEvent{Type: plugin.EventAction, Action: a.ID}
	switch a.Scope {
	case plugin.ScopeItem:
		it, _ := s.selectedItem()
		ev.Item = it.ID
	case plugin.ScopeForm:
		ev.Values = s.formValues()
	}
	if a.Confirmation != nil {
		cursor := 1
		if a.Confirmation.Destructive {
			cursor = 0 // Enter must not confirm a destructive action by default
		}
		s.confirm = &screenConfirm{session: s.session, request: s.request, action: a, event: ev, cursor: cursor}
		return m, nil
	}
	return m.dispatchScreen(ev, a.Preview)
}

// dispatchScreen sends an event and marks the session busy.
func (m Model) dispatchScreen(ev plugin.ScreenEvent, allowPreview bool) (tea.Model, tea.Cmd) {
	s := m.plugins.screen
	if s.busy {
		return m, nil
	}
	s.confirm = nil
	s.notice = nil
	cmd := m.screenCall(ev, allowPreview)
	return m, cmd
}

func (m Model) handleScreenConfirmKey(msg tea.KeyMsg) (tea.Model, tea.Cmd) {
	s := m.plugins.screen
	c := s.confirm
	switch {
	case keyMatches(msg, m.keys.Cancel, m.keys.Back, m.keys.No):
		s.confirm = nil
	case keyMatches(msg, m.keys.Left, m.keys.Right) || msg.Type == tea.KeyTab || msg.Type == tea.KeyShiftTab:
		c.cursor = 1 - c.cursor
	case keyMatches(msg, m.keys.Yes), keyMatches(msg, m.keys.Confirm) && c.cursor == 1:
		s.confirm = nil
		if c.session != s.session || c.request != s.request {
			return m, nil // the screen changed under the dialog
		}
		return m.dispatchScreen(c.event, c.action.Preview)
	case keyMatches(msg, m.keys.Confirm):
		s.confirm = nil
	}
	return m, nil
}

// ── Launch menu ──────────────────────────────────────────────────────────────

// openPluginMenu shows the host-owned menu of a plugin's launch capabilities,
// the default first.
func (m Model) openPluginMenu(pluginID string) (tea.Model, tea.Cmd) {
	if len(m.pluginLaunches(pluginID)) < 2 {
		return m, nil
	}
	m.plugins.menu = &pluginMenu{pluginID: pluginID, origin: m.overlay}
	m.overlay = overlayPluginMenu
	return m, nil
}

// menuItems are the launch capabilities with the default first.
func (m Model) menuItems(pluginID string) []string {
	p, ok := m.plugins.manager.Plugin(pluginID)
	if !ok {
		return nil
	}
	def := p.Manifest.DefaultLaunch()
	items := []string{def}
	for _, c := range p.Manifest.Launches() {
		if c != def {
			items = append(items, c)
		}
	}
	return items
}

func (m Model) handlePluginMenuKey(msg tea.KeyMsg) (tea.Model, tea.Cmd) {
	menu := m.plugins.menu
	if menu == nil {
		m.overlay = overlayPlugins
		return m, nil
	}
	items := m.menuItems(menu.pluginID)
	switch {
	case keyMatches(msg, m.keys.Cancel, m.keys.Back):
		m.overlay = menu.origin
		m.plugins.menu = nil
	case keyMatches(msg, m.keys.Up):
		menu.cursor = max(0, menu.cursor-1)
	case keyMatches(msg, m.keys.Down):
		menu.cursor = min(len(items)-1, menu.cursor+1)
	case keyMatches(msg, m.keys.Confirm):
		if len(items) == 0 {
			return m, nil
		}
		id, capability := menu.pluginID, items[clamp(menu.cursor, 0, len(items)-1)]
		m.overlay = menu.origin
		m.plugins.menu = nil
		return m.launchPlugin(id, capability)
	}
	return m, nil
}

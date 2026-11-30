package plugin

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"regexp"
	"slices"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/allisonhere/tidemail/internal/themefile"
)

// Declarative screens: a plugin with the ui.screen capability is opened with
// Enter in the plugin list. TideMail sends an "open" event, the plugin answers
// with a screen (a list or a form, an optional structured view, and a few
// actions) or asks to close, and every user action is one more call carrying
// the same opaque state back. The plugin never draws, chooses colors or widths,
// or runs between calls; TideMail validates the whole response, draws it in the
// user's theme, and acts only on a key the user pressed.

// MethodScreen is the request method for CapabilityScreen.
const MethodScreen = "ui.screen"

// Screen limits. docs/plugins/ui.md lists them and TestDocsScreens keeps the
// two in step.
const (
	MaxScreenStateBytes     = 64 << 10
	MaxScreenTitleLen       = 80
	MaxScreenItems          = 200
	MaxScreenPages          = 1000
	MaxScreenItemIDBytes    = 128
	MaxScreenItemLabelLen   = 80
	MaxScreenDetailLen      = 120
	MaxScreenListLabelLen   = 40
	MaxScreenEmptyLen       = 80
	MaxScreenFields         = 12
	MaxScreenFieldLabelLen  = 40
	MaxScreenTextValueLen   = 200
	MaxScreenPlaceholderLen = 80
	MinScreenOptions        = 2
	MaxScreenOptions        = 12
	MaxScreenOptionLabelLen = 40
	MaxScreenActions        = 6
	MaxScreenActionLabelLen = 24
	MaxScreenReasonLen      = 80
	MaxScreenConfirmTitle   = 40
	MaxScreenConfirmText    = 120
	MaxScreenMessageLen     = 120
	MaxScreenPreviewLabel   = 40
)

// Event types.
const (
	// EventOpen is the first call of a session; it carries no state.
	EventOpen = "open"
	// EventAction is a user action on the last screen the plugin returned.
	EventAction = "action"
)

// Reserved action ids the host fires itself when a list has pages.
const (
	ActionPagePrev = "page.prev"
	ActionPageNext = "page.next"
)

// Field types.
const (
	FieldText   = "text"
	FieldBool   = "bool"
	FieldSelect = "select"
	FieldColor  = "color"
)

// Action scopes say what an action acts on.
const (
	ScopeScreen = "screen"
	ScopeItem   = "item"
	ScopeForm   = "form"
)

var (
	screenIDPattern = regexp.MustCompile(`^[a-z][a-z0-9_-]{0,31}$`)
	previewID       = regexp.MustCompile(`^user/[a-z0-9][a-z0-9-]{0,39}$`)
	// screenKeyReserved are letters the host keeps for navigation, quit and
	// the plugin list, so a plugin cannot take them over.
	screenKeyReserved = set("h", "j", "k", "l", "q", "o", "a", "s", "c", "b", "r")
)

// ScreenEvent is what the user did.
type ScreenEvent struct {
	Type string `json:"type"`
	// Action is the id of the action fired (EventAction only).
	Action string `json:"action,omitempty"`
	// Item is the selected list item's id, for an item-scope action.
	Item string `json:"item,omitempty"`
	// Values holds the form's field values by field id: strings for text,
	// select (the option id) and color fields, booleans for bool fields.
	Values map[string]any `json:"values,omitempty"`
}

// ScreenContext is host state a theme tool may use. It is sent only to a
// plugin that declares the theme_preview permission.
type ScreenContext struct {
	// ActiveTheme is the configured theme name, for example "user/ocean".
	ActiveTheme string `json:"active_theme,omitempty"`
}

// ScreenRequest is the data of a ui.screen request.
type ScreenRequest struct {
	Event ScreenEvent `json:"event"`
	// State is the previous response's state, verbatim. It is opaque to
	// TideMail.
	State   json.RawMessage `json:"state,omitempty"`
	Context *ScreenContext  `json:"context,omitempty"`
	// AllowPreview is set by the host when the action just fired was declared
	// with preview: true on the last accepted screen. It is never sent.
	AllowPreview bool `json:"-"`
}

// ScreenMessage is a short notice.
type ScreenMessage struct {
	Text string
	Tone string
}

// ScreenItem is one row of a list.
type ScreenItem struct {
	ID     string
	Label  string
	Detail string
	Tone   string
}

// ScreenPage says which page of a long list this is.
type ScreenPage struct {
	Number int
	Total  int
}

// ScreenList is a selectable list of at most MaxScreenItems rows.
type ScreenList struct {
	Label      string
	Empty      string
	Items      []ScreenItem
	Filterable bool
	Page       *ScreenPage
}

// ScreenOption is one choice of a select field. The id, not the label, is what
// is stored and sent back.
type ScreenOption struct {
	ID    string
	Label string
}

// ScreenField is one form field. Text holds the value of a text field, the
// selected option id of a select field, or the canonical #rrggbb of a color
// field ("" when an optional color is unset); Bool holds a bool field's value.
type ScreenField struct {
	ID          string
	Label       string
	Type        string
	Text        string
	Bool        bool
	Placeholder string
	Max         int
	Options     []ScreenOption
	Optional    bool
}

// ScreenConfirmation asks the user to confirm an action in a host-drawn modal.
// It is a guardrail for people, not a restriction on the plugin.
type ScreenConfirmation struct {
	Title       string
	Text        string
	Destructive bool
}

// ScreenAction is something the user can do on a screen.
type ScreenAction struct {
	ID             string
	Label          string
	Key            string
	Scope          string
	Default        bool
	Enabled        bool
	DisabledReason string
	Confirmation   *ScreenConfirmation
	Preview        bool
}

// Screen is one validated screen.
type Screen struct {
	Title    string
	Subtitle string
	View     *View
	List     *ScreenList
	Form     []ScreenField
	Actions  []ScreenAction
	Message  *ScreenMessage
}

// ScreenPreview asks the host to show a candidate theme in an isolated
// preview. The host draws it; only the user can apply it.
type ScreenPreview struct {
	// ID is "user/<name>" when the candidate is a saved theme, "" for a draft.
	ID      string
	Label   string
	Palette themefile.Spec
}

// ScreenResult is a validated ui.screen response: exactly one of Screen and
// Close is set.
type ScreenResult struct {
	Screen  *Screen
	Close   *ScreenMessage
	Preview *ScreenPreview
	// State is the opaque state to send back with the next event.
	State json.RawMessage
}

// ── Wire format ──────────────────────────────────────────────────────────────

type wireResponse struct {
	Screen  *wireScreen     `json:"screen"`
	Close   *wireClose      `json:"close"`
	Preview *wirePreview    `json:"preview"`
	State   json.RawMessage `json:"state"`
}

type wireClose struct {
	Message *wireMessage `json:"message"`
}

type wireMessage struct {
	Text string `json:"text"`
	Tone string `json:"tone"`
}

type wireScreen struct {
	Title    string          `json:"title"`
	Subtitle string          `json:"subtitle"`
	View     json.RawMessage `json:"view"`
	List     *wireList       `json:"list"`
	Form     *wireForm       `json:"form"`
	Actions  []wireAction    `json:"actions"`
	Message  *wireMessage    `json:"message"`
}

type wireList struct {
	Label      string     `json:"label"`
	Empty      string     `json:"empty"`
	Items      []wireItem `json:"items"`
	Filterable bool       `json:"filterable"`
	Page       *wirePage  `json:"page"`
}

type wireItem struct {
	ID     string `json:"id"`
	Label  string `json:"label"`
	Detail string `json:"detail"`
	Tone   string `json:"tone"`
}

type wirePage struct {
	Number int `json:"number"`
	Total  int `json:"total"`
}

type wireForm struct {
	Fields []wireField `json:"fields"`
}

type wireField struct {
	ID          string          `json:"id"`
	Label       string          `json:"label"`
	Type        string          `json:"type"`
	Value       json.RawMessage `json:"value"`
	Placeholder *string         `json:"placeholder"`
	Max         *int            `json:"max"`
	Options     []wireOption    `json:"options"`
	Optional    *bool           `json:"optional"`
}

type wireOption struct {
	ID    string `json:"id"`
	Label string `json:"label"`
}

type wireAction struct {
	ID             string            `json:"id"`
	Label          string            `json:"label"`
	Key            string            `json:"key"`
	Scope          string            `json:"scope"`
	Default        bool              `json:"default"`
	Enabled        *bool             `json:"enabled"`
	DisabledReason string            `json:"disabled_reason"`
	Confirmation   *wireConfirmation `json:"confirmation"`
	Preview        bool              `json:"preview"`
}

type wireConfirmation struct {
	Title       string `json:"title"`
	Text        string `json:"text"`
	Destructive bool   `json:"destructive"`
}

type wirePreview struct {
	ID      string       `json:"id"`
	Label   string       `json:"label"`
	Palette *wirePalette `json:"palette"`
}

type wirePalette struct {
	Background string `json:"background"`
	Foreground string `json:"foreground"`
	Accent     string `json:"accent"`
	Muted      string `json:"muted"`
	Selection  string `json:"selection"`
	Surface    string `json:"surface"`
	Unread     string `json:"unread"`
}

// ── Parsing ──────────────────────────────────────────────────────────────────

// ParseScreenResponse validates the data of a ui.screen response. Plugin output
// is untrusted: invalid UTF-8, deep nesting, repeated keys, unknown fields,
// control or escape characters and every limit are errors that name the field.
func ParseScreenResponse(data json.RawMessage) (ScreenResult, error) {
	if err := checkJSON(data); err != nil {
		return ScreenResult{}, err
	}
	var w wireResponse
	if err := strictDecode(data, &w); err != nil {
		return ScreenResult{}, fmt.Errorf("ui.screen response: %w", scrubbed(err))
	}
	if (w.Screen == nil) == (w.Close == nil) {
		return ScreenResult{}, errors.New("ui.screen response needs exactly one of screen or close")
	}
	res := ScreenResult{}
	if state := bytes.TrimSpace(w.State); len(state) > 0 && !isJSONNull(state) {
		if len(state) > MaxScreenStateBytes {
			return ScreenResult{}, fmt.Errorf("state exceeds %d bytes", MaxScreenStateBytes)
		}
		res.State = append(json.RawMessage(nil), state...)
	}
	if w.Preview != nil && w.Screen == nil {
		return ScreenResult{}, errors.New("preview is only allowed with a screen")
	}
	if w.Close != nil {
		msg := &ScreenMessage{}
		if w.Close.Message != nil {
			m, err := parseScreenMessage("close.message", w.Close.Message)
			if err != nil {
				return ScreenResult{}, err
			}
			msg = m
		}
		res.Close = msg
		return res, nil
	}
	screen, err := parseScreen(w.Screen)
	if err != nil {
		return ScreenResult{}, err
	}
	res.Screen = screen
	if w.Preview != nil {
		if res.Preview, err = parseScreenPreview(w.Preview); err != nil {
			return ScreenResult{}, err
		}
	}
	return res, nil
}

// scrubbed shortens a decoder error and drops control characters, since its
// text can include plugin-supplied field names.
func scrubbed(err error) error {
	msg := strings.Map(func(r rune) rune {
		if unicode.IsControl(r) {
			return -1
		}
		return r
	}, err.Error())
	if utf8.RuneCountInString(msg) > 160 {
		msg = string([]rune(msg)[:160]) + "…"
	}
	return errors.New(msg)
}

func parseTone(path, tone string) (string, error) {
	if tone == "" {
		return ToneNeutral, nil
	}
	if !slices.Contains(Tones, tone) {
		return "", fmt.Errorf("%s tone is not one of %s", path, strings.Join(Tones, ", "))
	}
	return tone, nil
}

func parseScreenMessage(path string, w *wireMessage) (*ScreenMessage, error) {
	if err := viewText(path+".text", w.Text, MaxScreenMessageLen, true); err != nil {
		return nil, err
	}
	tone, err := parseTone(path, w.Tone)
	if err != nil {
		return nil, err
	}
	return &ScreenMessage{Text: w.Text, Tone: tone}, nil
}

func parseScreen(w *wireScreen) (*Screen, error) {
	if err := viewText("screen.title", w.Title, MaxScreenTitleLen, true); err != nil {
		return nil, err
	}
	if err := viewText("screen.subtitle", w.Subtitle, MaxScreenTitleLen, false); err != nil {
		return nil, err
	}
	s := &Screen{Title: w.Title, Subtitle: w.Subtitle}
	if view := bytes.TrimSpace(w.View); len(view) > 0 && !isJSONNull(view) {
		v, err := ParseView(view)
		if err != nil {
			return nil, fmt.Errorf("screen.view: %w", err)
		}
		s.View = &v
	}
	switch {
	case w.List != nil && w.Form != nil:
		return nil, errors.New("screen.list and screen.form are mutually exclusive")
	case s.View == nil && w.List == nil && w.Form == nil:
		return nil, errors.New("screen needs at least one of view, list or form")
	}
	var err error
	if w.List != nil {
		if s.List, err = parseScreenList(w.List); err != nil {
			return nil, err
		}
	}
	if w.Form != nil {
		if s.Form, err = parseScreenForm(w.Form); err != nil {
			return nil, err
		}
	}
	if s.Actions, err = parseScreenActions(w.Actions, s.List != nil, s.Form != nil); err != nil {
		return nil, err
	}
	if w.Message != nil {
		if s.Message, err = parseScreenMessage("screen.message", w.Message); err != nil {
			return nil, err
		}
	}
	return s, nil
}

func parseScreenList(w *wireList) (*ScreenList, error) {
	if err := viewText("screen.list.label", w.Label, MaxScreenListLabelLen, false); err != nil {
		return nil, err
	}
	if err := viewText("screen.list.empty", w.Empty, MaxScreenEmptyLen, false); err != nil {
		return nil, err
	}
	if len(w.Items) > MaxScreenItems {
		return nil, fmt.Errorf("screen.list.items has more than %d rows; send one page and set page", MaxScreenItems)
	}
	l := &ScreenList{Label: w.Label, Empty: w.Empty, Filterable: w.Filterable}
	seen := make(map[string]bool, len(w.Items))
	for i, it := range w.Items {
		path := fmt.Sprintf("screen.list.items[%d]", i)
		if it.ID == "" || len(it.ID) > MaxScreenItemIDBytes || !utf8.ValidString(it.ID) || hasHiddenRunes(it.ID) {
			return nil, fmt.Errorf("%s.id must be 1 to %d bytes of plain text", path, MaxScreenItemIDBytes)
		}
		if seen[it.ID] {
			return nil, fmt.Errorf("%s.id repeats an earlier item", path)
		}
		seen[it.ID] = true
		if err := viewText(path+".label", it.Label, MaxScreenItemLabelLen, true); err != nil {
			return nil, err
		}
		if err := viewText(path+".detail", it.Detail, MaxScreenDetailLen, false); err != nil {
			return nil, err
		}
		tone, err := parseTone(path, it.Tone)
		if err != nil {
			return nil, err
		}
		l.Items = append(l.Items, ScreenItem{ID: it.ID, Label: it.Label, Detail: it.Detail, Tone: tone})
	}
	if w.Page != nil {
		p := w.Page
		if p.Number < 1 || p.Total < p.Number || p.Total > MaxScreenPages {
			return nil, fmt.Errorf("screen.list.page needs 1 <= number <= total <= %d", MaxScreenPages)
		}
		l.Page = &ScreenPage{Number: p.Number, Total: p.Total}
	}
	return l, nil
}

func parseScreenForm(w *wireForm) ([]ScreenField, error) {
	if len(w.Fields) == 0 || len(w.Fields) > MaxScreenFields {
		return nil, fmt.Errorf("screen.form.fields must list 1 to %d fields", MaxScreenFields)
	}
	var fields []ScreenField
	seen := map[string]bool{}
	for i, f := range w.Fields {
		path := fmt.Sprintf("screen.form.fields[%d]", i)
		if !screenIDPattern.MatchString(f.ID) {
			return nil, fmt.Errorf("%s.id must match %s", path, screenIDPattern)
		}
		if seen[f.ID] {
			return nil, fmt.Errorf("%s.id repeats an earlier field", path)
		}
		seen[f.ID] = true
		if err := viewText(path+".label", f.Label, MaxScreenFieldLabelLen, true); err != nil {
			return nil, err
		}
		field, err := parseScreenField(path, f)
		if err != nil {
			return nil, err
		}
		fields = append(fields, field)
	}
	return fields, nil
}

func parseScreenField(path string, f wireField) (ScreenField, error) {
	out := ScreenField{ID: f.ID, Label: f.Label, Type: f.Type}
	reject := func(name string, present bool) error {
		if present {
			return fmt.Errorf("%s: %s is not valid for a %s field", path, name, f.Type)
		}
		return nil
	}
	hasValue := len(bytes.TrimSpace(f.Value)) > 0 && !isJSONNull(f.Value)
	var str string
	if hasValue && f.Type != FieldBool {
		if err := json.Unmarshal(f.Value, &str); err != nil {
			return ScreenField{}, fmt.Errorf("%s.value must be a string", path)
		}
	}
	switch f.Type {
	case FieldText:
		for _, err := range []error{reject("options", f.Options != nil), reject("optional", f.Optional != nil)} {
			if err != nil {
				return ScreenField{}, err
			}
		}
		out.Max = MaxScreenTextValueLen
		if f.Max != nil {
			if *f.Max < 1 || *f.Max > MaxScreenTextValueLen {
				return ScreenField{}, fmt.Errorf("%s.max must be 1 to %d", path, MaxScreenTextValueLen)
			}
			out.Max = *f.Max
		}
		if f.Placeholder != nil {
			if err := viewText(path+".placeholder", *f.Placeholder, MaxScreenPlaceholderLen, false); err != nil {
				return ScreenField{}, err
			}
			out.Placeholder = *f.Placeholder
		}
		if err := viewText(path+".value", str, out.Max, false); err != nil {
			return ScreenField{}, err
		}
		out.Text = str
	case FieldBool:
		for _, err := range []error{
			reject("placeholder", f.Placeholder != nil), reject("max", f.Max != nil),
			reject("options", f.Options != nil), reject("optional", f.Optional != nil),
		} {
			if err != nil {
				return ScreenField{}, err
			}
		}
		if hasValue {
			if err := json.Unmarshal(f.Value, &out.Bool); err != nil {
				return ScreenField{}, fmt.Errorf("%s.value must be true or false", path)
			}
		}
	case FieldSelect:
		for _, err := range []error{
			reject("placeholder", f.Placeholder != nil), reject("max", f.Max != nil), reject("optional", f.Optional != nil),
		} {
			if err != nil {
				return ScreenField{}, err
			}
		}
		if len(f.Options) < MinScreenOptions || len(f.Options) > MaxScreenOptions {
			return ScreenField{}, fmt.Errorf("%s.options must list %d to %d options", path, MinScreenOptions, MaxScreenOptions)
		}
		ids := map[string]bool{}
		for j, o := range f.Options {
			opath := fmt.Sprintf("%s.options[%d]", path, j)
			if !screenIDPattern.MatchString(o.ID) {
				return ScreenField{}, fmt.Errorf("%s.id must match %s", opath, screenIDPattern)
			}
			if ids[o.ID] {
				return ScreenField{}, fmt.Errorf("%s.id repeats an earlier option", opath)
			}
			ids[o.ID] = true
			if err := viewText(opath+".label", o.Label, MaxScreenOptionLabelLen, true); err != nil {
				return ScreenField{}, err
			}
			out.Options = append(out.Options, ScreenOption{ID: o.ID, Label: o.Label})
		}
		out.Text = f.Options[0].ID
		if hasValue {
			if !ids[str] {
				return ScreenField{}, fmt.Errorf("%s.value must be one of the option ids", path)
			}
			out.Text = str
		}
	case FieldColor:
		for _, err := range []error{
			reject("placeholder", f.Placeholder != nil), reject("max", f.Max != nil), reject("options", f.Options != nil),
		} {
			if err != nil {
				return ScreenField{}, err
			}
		}
		out.Optional = f.Optional != nil && *f.Optional
		switch {
		case str == "" && out.Optional:
		case !swatchColor.MatchString(str):
			return ScreenField{}, fmt.Errorf("%s.value must be #rrggbb", path)
		default:
			out.Text = strings.ToLower(str)
		}
	default:
		return ScreenField{}, fmt.Errorf("%s.type must be text, bool, select or color", path)
	}
	return out, nil
}

func parseScreenActions(ws []wireAction, hasList, hasForm bool) ([]ScreenAction, error) {
	if len(ws) > MaxScreenActions {
		return nil, fmt.Errorf("screen.actions lists more than %d actions", MaxScreenActions)
	}
	var out []ScreenAction
	ids, keys := map[string]bool{}, map[string]bool{}
	defaults := 0
	for i, w := range ws {
		path := fmt.Sprintf("screen.actions[%d]", i)
		if !screenIDPattern.MatchString(w.ID) {
			return nil, fmt.Errorf("%s.id must match %s", path, screenIDPattern)
		}
		if ids[w.ID] {
			return nil, fmt.Errorf("%s.id repeats an earlier action", path)
		}
		ids[w.ID] = true
		if err := viewText(path+".label", w.Label, MaxScreenActionLabelLen, true); err != nil {
			return nil, err
		}
		a := ScreenAction{ID: w.ID, Label: w.Label, Default: w.Default, Enabled: true, Preview: w.Preview}
		if w.Key != "" {
			switch {
			case hasForm:
				return nil, fmt.Errorf("%s.key is not allowed on a screen with a form", path)
			case len(w.Key) != 1 || w.Key[0] < 'a' || w.Key[0] > 'z':
				return nil, fmt.Errorf("%s.key must be one lower-case letter", path)
			case screenKeyReserved[w.Key]:
				return nil, fmt.Errorf("%s.key %q is reserved by TideMail", path, w.Key)
			case keys[w.Key]:
				return nil, fmt.Errorf("%s.key repeats an earlier action", path)
			}
			keys[w.Key] = true
			a.Key = w.Key
		}
		switch w.Scope {
		case "":
			switch {
			case hasList:
				a.Scope = ScopeItem
			case hasForm:
				a.Scope = ScopeForm
			default:
				a.Scope = ScopeScreen
			}
		case ScopeScreen:
			a.Scope = ScopeScreen
		case ScopeItem:
			if !hasList {
				return nil, fmt.Errorf("%s.scope item needs a list", path)
			}
			a.Scope = ScopeItem
		case ScopeForm:
			if !hasForm {
				return nil, fmt.Errorf("%s.scope form needs a form", path)
			}
			a.Scope = ScopeForm
		default:
			return nil, fmt.Errorf("%s.scope must be screen, item or form", path)
		}
		if w.Enabled != nil && !*w.Enabled {
			a.Enabled = false
			if err := viewText(path+".disabled_reason", w.DisabledReason, MaxScreenReasonLen, true); err != nil {
				return nil, err
			}
			a.DisabledReason = w.DisabledReason
		} else if w.DisabledReason != "" {
			return nil, fmt.Errorf("%s.disabled_reason is only for a disabled action", path)
		}
		if w.Default {
			if defaults++; defaults > 1 {
				return nil, errors.New("screen.actions has more than one default action")
			}
			if !a.Enabled {
				return nil, fmt.Errorf("%s is the default action and cannot be disabled", path)
			}
		}
		if c := w.Confirmation; c != nil {
			if err := viewText(path+".confirmation.title", c.Title, MaxScreenConfirmTitle, true); err != nil {
				return nil, err
			}
			if err := viewText(path+".confirmation.text", c.Text, MaxScreenConfirmText, false); err != nil {
				return nil, err
			}
			a.Confirmation = &ScreenConfirmation{Title: c.Title, Text: c.Text, Destructive: c.Destructive}
		}
		out = append(out, a)
	}
	if hasForm && defaults == 0 {
		return nil, errors.New("a screen with a form needs a default action to submit it")
	}
	return out, nil
}

func parseScreenPreview(w *wirePreview) (*ScreenPreview, error) {
	if w.ID != "" && !previewID.MatchString(w.ID) {
		return nil, errors.New("preview.id must be user/<name>")
	}
	if err := viewText("preview.label", w.Label, MaxScreenPreviewLabel, true); err != nil {
		return nil, err
	}
	if w.Palette == nil {
		return nil, errors.New("preview.palette is required")
	}
	p := w.Palette
	spec, err := themefile.NormalizePalette(themefile.Spec{
		Label: w.Label, Background: p.Background, Foreground: p.Foreground, Accent: p.Accent,
		Muted: p.Muted, Selection: p.Selection, Surface: p.Surface, Unread: p.Unread,
	})
	if err != nil {
		return nil, fmt.Errorf("preview.palette: %w", err)
	}
	spec.Name = strings.TrimPrefix(w.ID, "user/")
	return &ScreenPreview{ID: w.ID, Label: spec.Label, Palette: spec}, nil
}

// ── Requests ─────────────────────────────────────────────────────────────────

// Validate checks an event before it is sent, so a plugin is never started
// with a malformed request.
func (e ScreenEvent) Validate() error {
	switch e.Type {
	case EventOpen:
		if e.Action != "" || e.Item != "" || len(e.Values) > 0 {
			return errors.New("an open event carries no action, item or values")
		}
		return nil
	case EventAction:
	default:
		return fmt.Errorf("unknown event type %q", e.Type)
	}
	if !screenIDPattern.MatchString(e.Action) && e.Action != ActionPagePrev && e.Action != ActionPageNext {
		return errors.New("an action event needs a valid action id")
	}
	if len(e.Item) > MaxScreenItemIDBytes || !utf8.ValidString(e.Item) || hasHiddenRunes(e.Item) {
		return errors.New("item id is not valid")
	}
	if len(e.Values) > MaxScreenFields {
		return fmt.Errorf("an event carries at most %d values", MaxScreenFields)
	}
	for k, v := range e.Values {
		if !screenIDPattern.MatchString(k) {
			return errors.New("a value has an invalid field id")
		}
		switch x := v.(type) {
		case bool:
		case string:
			if utf8.RuneCountInString(x) > MaxScreenTextValueLen || !utf8.ValidString(x) || hasHiddenRunes(x) {
				return fmt.Errorf("value %q is not valid", k)
			}
		default:
			return fmt.Errorf("value %q must be a string or boolean", k)
		}
	}
	return nil
}

// Screen sends one event to a plugin that declares ui.screen and returns the
// validated response. It refuses, without starting the plugin, unless the
// manifest declares the capability and the event is well formed.
//
// Two things in a response are only honored with the right declaration: an
// action marked preview, and a preview itself, both need the theme_preview
// permission, and a preview additionally needs req.AllowPreview (the host sets
// it only when the user fired an action the last screen declared with
// preview). A plugin without theme_preview also never receives req.Context.
func (m *Manager) Screen(ctx context.Context, pluginID string, req ScreenRequest) (ScreenResult, error) {
	p, ok := m.Plugin(pluginID)
	if !ok {
		return ScreenResult{}, fmt.Errorf("%w %q", ErrUnknownPlugin, pluginID)
	}
	if !p.Manifest.HasCapability(CapabilityScreen) {
		return ScreenResult{}, fmt.Errorf("plugin %q: %w: %s is not declared", pluginID, ErrPermissionDenied, CapabilityScreen)
	}
	if err := req.Event.Validate(); err != nil {
		return ScreenResult{}, fmt.Errorf("plugin %q: %w", pluginID, err)
	}
	if len(req.State) > MaxScreenStateBytes {
		return ScreenResult{}, fmt.Errorf("plugin %q: state exceeds %d bytes", pluginID, MaxScreenStateBytes)
	}
	preview := p.Manifest.Permissions.ThemePreview
	if !preview {
		req.Context = nil
	}
	data, err := json.Marshal(req)
	if err != nil {
		return ScreenResult{}, fmt.Errorf("plugin %q: encode request: %w", pluginID, err)
	}
	release, err := m.acquire(ctx, pluginID)
	if err != nil {
		return ScreenResult{}, fmt.Errorf("plugin %q: %w", pluginID, err)
	}
	resp, err := m.callTimeout(ctx, p, MethodScreen, data, m.timeout())
	release()
	if err != nil {
		return ScreenResult{}, err
	}
	res, err := ParseScreenResponse(resp.Data)
	if err != nil {
		return ScreenResult{}, fmt.Errorf("plugin %q: %w", pluginID, err)
	}
	if err := CheckScreenResult(p.Manifest, req, res); err != nil {
		return ScreenResult{}, fmt.Errorf("plugin %q: %w", pluginID, err)
	}
	return res, nil
}

// CheckScreenResult enforces what a manifest allows in a response: an action
// marked preview, and a preview itself, need the theme_preview permission, and a
// preview additionally needs req.AllowPreview.
func CheckScreenResult(m Manifest, req ScreenRequest, res ScreenResult) error {
	preview := m.Permissions.ThemePreview
	if res.Screen != nil && !preview {
		for _, a := range res.Screen.Actions {
			if a.Preview {
				return fmt.Errorf("%w: preview actions need the theme_preview permission", ErrPermissionDenied)
			}
		}
	}
	if res.Preview != nil && (!preview || !req.AllowPreview) {
		return fmt.Errorf("%w: a preview was not requested by the user or is not permitted", ErrPermissionDenied)
	}
	return nil
}

// CheckEvent reports why the host would not send ev for this screen: the
// action must be on it and enabled, and an item action needs an item that is in
// the list. It is what `tidemail plugin test --screen-fixture` uses to replay a
// session the way a user could have produced it.
func (s *Screen) CheckEvent(ev ScreenEvent) error {
	if ev.Type == EventOpen {
		return nil
	}
	if ev.Action == ActionPagePrev || ev.Action == ActionPageNext {
		if s.List == nil || s.List.Page == nil {
			return fmt.Errorf("%s is only sent for a paged list", ev.Action)
		}
		return nil
	}
	for _, a := range s.Actions {
		if a.ID != ev.Action {
			continue
		}
		if !a.Enabled {
			return fmt.Errorf("action %q is disabled on this screen", a.ID)
		}
		if a.Scope == ScopeItem {
			if s.List == nil {
				return fmt.Errorf("action %q needs a list item but the screen has no list", a.ID)
			}
			for _, it := range s.List.Items {
				if it.ID == ev.Item {
					return nil
				}
			}
			return fmt.Errorf("action %q names item %q, which is not on this screen", a.ID, ev.Item)
		}
		return nil
	}
	return fmt.Errorf("action %q is not on this screen", ev.Action)
}

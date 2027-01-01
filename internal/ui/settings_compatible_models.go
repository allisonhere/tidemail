package ui

import (
	"context"
	"fmt"
	"slices"
	"strings"
	"time"

	tea "github.com/charmbracelet/bubbletea"

	"github.com/allisonhere/tidemail/internal/ai"
)

// Settings → AI → OpenAI-compatible: the Model row lists what the server
// reports, as the local server's does. Gateways such as OpenRouter offer
// hundreds of models, too many to step through, so a long list leaves the row
// a text field. Enter opens the picker for typing, for a name the server
// accepts but does not list.

// maxCompatPickerModels is the longest list shown as a picker.
const maxCompatPickerModels = 30

// compatModelLookup is the Model row's view of one server.
type compatModelLookup struct {
	url, key string // address and key the lookup was made with
	seq      int    // number of the latest lookup; older answers are dropped
	started  bool
	refresh  bool // ask again although the address and key are the same
	pending  bool
	failed   bool
	listed   []string // every model the server reported
	choices  []string // picker entries; empty means type a name
}

func compatModelsCmd(seq int, url, key string) tea.Cmd {
	return func() tea.Msg {
		ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer cancel()
		models, err := ai.CompatModels(ctx, url, key)
		return CompatModelsMsg{Seq: seq, URL: url, Models: models, Err: err}
	}
}

// compatLookupCurrent reports whether the last lookup was for the address and
// key now in the form.
func (s Settings) compatLookupCurrent() bool {
	l := s.compatLookup
	return l.started && l.url == strings.TrimSpace(s.compatURLInput.Value()) && l.key == s.compatKeyValue()
}

// compatPicker reports whether the Model row is a picker (true) or a text
// field (false). A row open for typing stays a text field when a list arrives.
func (s Settings) compatPicker() bool {
	return s.providerIdx == compatProviderIdx && len(s.compatLookup.choices) > 0 && s.compatLookupCurrent() &&
		(!s.textEditing || s.focusedField != sfCompatModel)
}

// startCompatLookupIfNeeded asks the server for its models when the AI section
// shows this provider and the address or key has changed. It waits while either
// is being typed, while presets are being stepped through, and while Test
// connection is asking the same server.
func (s *Settings) startCompatLookupIfNeeded() tea.Cmd {
	same := s.compatLookupCurrent()
	if s.activeSection != ssAI || s.providerIdx != compatProviderIdx || same && !s.compatLookup.refresh || s.aiValidatePending {
		return nil
	}
	if s.focusedPane == settingsPaneDetail &&
		(s.focusedField == sfCompatPreset || s.textEditing && (s.focusedField == sfCompatURL || s.focusedField == sfCompatKey)) {
		return nil
	}
	url := strings.TrimSpace(s.compatURLInput.Value())
	if _, err := ai.CheckCompatURL(url); err != nil {
		return nil
	}
	next := compatModelLookup{url: url, key: s.compatKeyValue(), seq: s.compatLookup.seq + 1, started: true, pending: true}
	if same {
		// The same server's list stays up until the new one arrives.
		next.listed, next.choices = s.compatLookup.listed, s.compatLookup.choices
	}
	s.compatLookup = next
	return compatModelsCmd(next.seq, url, next.key)
}

func (s *Settings) applyCompatModels(res CompatModelsMsg) {
	if res.Seq != s.compatLookup.seq || res.URL != s.compatLookup.url {
		return // a later lookup replaced this one
	}
	s.compatLookup.pending = false
	s.compatLookup.failed = res.Err != nil
	s.compatLookup.listed, s.compatLookup.choices = res.Models, nil
	if n := len(res.Models); n > 0 && n <= maxCompatPickerModels {
		s.compatLookup.choices = slices.Clone(res.Models)
	}
}

// settleCompatModel keeps the picker and the model in step: nothing chosen yet
// takes the server's first model, and a name it doesn't list stays a choice, so
// saving Settings never drops it.
func (s *Settings) settleCompatModel() {
	if !s.compatPicker() {
		return
	}
	current := strings.TrimSpace(s.compatModelInput.Value())
	switch i := s.compatModelIndex(); {
	case current == "":
		s.compatModelInput.SetValue(s.compatLookup.choices[0])
	case i < 0:
		s.compatLookup.choices = append(s.compatLookup.choices, current)
	}
}

// compatModelIndex is the chosen model's place in the picker, or -1.
func (s Settings) compatModelIndex() int {
	current := strings.TrimSpace(s.compatModelInput.Value())
	return slices.IndexFunc(s.compatLookup.choices, func(m string) bool { return strings.EqualFold(m, current) })
}

// stepCompatModel moves the picker by delta, wrapping around.
func (s *Settings) stepCompatModel(delta int) {
	n := len(s.compatLookup.choices)
	s.clearAITestFeedback()
	s.compatModelInput.SetValue(s.compatLookup.choices[(max(s.compatModelIndex(), 0)+delta+n)%n])
}

func (s Settings) compatModelHint() string {
	l := s.compatLookup
	switch {
	case !s.compatLookupCurrent():
	case l.pending:
		return "Asking the server for its models…"
	case s.compatPicker():
		hint := modelCount(len(l.listed)) + " on this server. ← → or space to pick, enter to type a name."
		if cur := strings.TrimSpace(s.compatModelInput.Value()); !slices.ContainsFunc(l.listed, func(m string) bool { return strings.EqualFold(m, cur) }) {
			hint = cur + " is not in the server's list. " + hint
		}
		return hint
	case l.failed:
		return "Couldn't list the server's models. Type a name; Test connection shows what is wrong."
	case len(l.listed) > maxCompatPickerModels:
		return fmt.Sprintf("The server has %s. Type a name, such as %s.", modelCount(len(l.listed)), l.listed[0])
	}
	return "As the server names it, such as openai/gpt-4o-mini on OpenRouter."
}

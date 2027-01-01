package ui

import (
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/x/ansi"

	"github.com/allisonhere/tidemail/internal/ai"
	"github.com/allisonhere/tidemail/internal/config"
)

const compatLAN = "http://192.168.1.5:8080/v1"

var (
	pressLeft  = tea.KeyMsg{Type: tea.KeyLeft}
	pressRight = tea.KeyMsg{Type: tea.KeyRight}
	pressDown  = tea.KeyMsg{Type: tea.KeyDown}
	pressEnter = tea.KeyMsg{Type: tea.KeyEnter}
	pressEsc   = tea.KeyMsg{Type: tea.KeyEsc}
)

// compatModelSettings is Settings on the Model row with its lookup started.
func compatModelSettings(t *testing.T, url, key, model string) (config.Config, Settings) {
	t.Helper()
	cfg := config.DefaultConfig()
	cfg.AI.Provider, cfg.AI.CompatURL, cfg.AI.CompatKey, cfg.AI.CompatModel = ai.ProviderCompatible, url, key, model
	s := compatSettings(cfg)
	s.setFocusedField(sfCompatKey)
	s, cmd, _ := s.Update(pressDown, DefaultKeys)
	if cmd == nil || !s.compatLookup.pending || s.focusedField != sfCompatModel {
		t.Fatal("showing the provider should ask the server for its models")
	}
	return cfg, s
}

func answer(s Settings, models ...string) Settings {
	s, _, _ = s.Update(CompatModelsMsg{Seq: s.compatLookup.seq, URL: s.compatLookup.url, Models: models}, DefaultKeys)
	return s
}

func typeSetting(s Settings, text string) Settings {
	for _, r := range text {
		s, _, _ = s.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{r}}, DefaultKeys)
	}
	return s
}

func TestCompatModelsFillThePicker(t *testing.T) {
	cfg, s := compatModelSettings(t, compatLAN, "", "")
	s = answer(s, "qwen4", "gemma")
	if !s.compatPicker() || s.isTextField(sfCompatModel) || !s.isPickerField() {
		t.Fatal("with models from the server the Model row should be a picker")
	}
	for i, step := range []struct {
		key  tea.KeyMsg
		want string
	}{{tea.KeyMsg{}, "qwen4"}, {pressRight, "gemma"}, {pressRight, "qwen4"}, {pressLeft, "gemma"}} {
		if i > 0 {
			s, _, _ = s.Update(step.key, DefaultKeys)
		}
		if got := s.ApplyTo(cfg).AI.CompatModel; got != step.want {
			t.Fatalf("step %d: model = %q, want %q", i, got, step.want)
		}
	}
	view := ansi.Strip(s.View(120, 40, newManagerChrome(120, CatppuccinMocha, false)))
	if !strings.Contains(view, "gemma") || !strings.Contains(view, "2 models on this server") {
		t.Errorf("the picker and its hint are not drawn:\n%s", view)
	}
}

func TestCompatModelsKeepTheSavedModel(t *testing.T) {
	cfg, s := compatModelSettings(t, compatLAN, "", "my-alias")
	s = answer(s, "qwen4", "gemma")
	if got := s.ApplyTo(cfg).AI.CompatModel; got != "my-alias" {
		t.Fatalf("the saved model became %q", got)
	}
	if h := s.fieldHint(sfCompatModel); !strings.Contains(h, "my-alias is not in the server's list") {
		t.Errorf("hint = %q", h)
	}
	// Stepping all the way around comes back to it.
	for range 3 {
		s, _, _ = s.Update(pressRight, DefaultKeys)
	}
	if got := s.ApplyTo(cfg).AI.CompatModel; got != "my-alias" {
		t.Fatalf("the unlisted model left the picker: %q", got)
	}
}

func TestCompatModelsLongOrMissingListStaysATextField(t *testing.T) {
	long := make([]string, maxCompatPickerModels+1)
	for i := range long {
		long[i] = fmt.Sprintf("vendor/model-%d", i)
	}
	cfg, s := compatModelSettings(t, compatLAN, "", "")
	s = answer(s, long...)
	if s.compatPicker() || s.ApplyTo(cfg).AI.CompatModel != "" || !strings.Contains(s.fieldHint(sfCompatModel), "31 models") {
		t.Fatalf("a long list: picker=%v hint=%q", s.compatPicker(), s.fieldHint(sfCompatModel))
	}
	_, s = compatModelSettings(t, compatLAN, "", "")
	if s = answer(s, long[:maxCompatPickerModels]...); !s.compatPicker() {
		t.Fatal("30 models should be a picker")
	}
	_, s = compatModelSettings(t, compatLAN, "", "m")
	s, _, _ = s.Update(CompatModelsMsg{Seq: s.compatLookup.seq, URL: compatLAN, Err: errors.New("refused")}, DefaultKeys)
	if s.compatPicker() || !strings.Contains(s.fieldHint(sfCompatModel), "Test connection") {
		t.Fatalf("no list: picker=%v hint=%q", s.compatPicker(), s.fieldHint(sfCompatModel))
	}
	if s = answer(s); s.compatPicker() {
		t.Fatal("an empty list should leave the text field")
	}
}

// A list that arrives while a name is being typed must not take the row away.
func TestCompatModelsDoNotInterruptTyping(t *testing.T) {
	cfg, s := compatModelSettings(t, compatLAN, "", "")
	s, _, _ = s.Update(pressEnter, DefaultKeys)
	s = answer(typeSetting(s, "my-"), "qwen4", "gemma")
	s = typeSetting(s, "own")
	if !s.isTextInput() || s.compatModelInput.Value() != "my-own" {
		t.Fatalf("typing was interrupted: %q", s.compatModelInput.Value())
	}
	s, _, _ = s.Update(pressEnter, DefaultKeys)
	if !s.compatPicker() || s.ApplyTo(cfg).AI.CompatModel != "my-own" {
		t.Fatalf("after typing: picker=%v model=%q", s.compatPicker(), s.ApplyTo(cfg).AI.CompatModel)
	}
	// Enter opens the picker for typing too, and esc puts the choice back.
	s, _, _ = s.Update(pressEnter, DefaultKeys)
	s = typeSetting(s, "x")
	s, _, _ = s.Update(pressEsc, DefaultKeys)
	if got := s.ApplyTo(cfg).AI.CompatModel; got != "my-own" {
		t.Fatalf("esc left %q", got)
	}
}

// The key belongs to one address: a lookup for another never carries it, and
// nothing is asked while the address, the key or the preset is being changed.
func TestCompatModelLookupFollowsAddressAndKey(t *testing.T) {
	_, s := compatModelSettings(t, compatLAN, "sk-lan", "m")
	if s.compatLookup.key != "sk-lan" {
		t.Fatal("the lookup should use this address's key")
	}
	first := s.compatLookup.seq

	s.setFocusedField(sfCompatURL)
	s, _, _ = s.Update(pressEnter, DefaultKeys)
	s, _, _ = s.Update(tea.KeyMsg{Type: tea.KeyCtrlU}, DefaultKeys)
	s = typeSetting(s, "http://10.0.0.9:1/v1")
	if s.compatLookup.seq != first {
		t.Fatal("a lookup started while the address was being typed")
	}
	s, _, _ = s.Update(CompatModelsMsg{Seq: first, URL: compatLAN, Models: []string{"old"}}, DefaultKeys)
	s, cmd, _ := s.Update(pressEnter, DefaultKeys)
	if cmd == nil || s.compatLookup.url != "http://10.0.0.9:1/v1" || s.compatLookup.key != "" {
		t.Fatalf("new address: lookup %q with key %q", s.compatLookup.url, s.compatLookup.key)
	}
	s, _, _ = s.Update(CompatModelsMsg{Seq: first, URL: compatLAN, Models: []string{"old"}}, DefaultKeys)
	if s.compatPicker() {
		t.Fatal("another server's models were shown")
	}

	second := s.compatLookup.seq
	s.setFocusedField(sfCompatKey)
	s, _, _ = s.Update(pressEnter, DefaultKeys)
	if s = typeSetting(s, "sk-2"); s.compatLookup.seq != second {
		t.Fatal("a lookup started while the key was being typed")
	}
	if s, _, _ = s.Update(pressEnter, DefaultKeys); s.compatLookup.key != "sk-2" {
		t.Fatal("a new key should ask again")
	}

	third := s.compatLookup.seq
	s.setFocusedField(sfCompatPreset)
	for range 3 {
		s, _, _ = s.Update(pressRight, DefaultKeys)
	}
	if s.compatLookup.seq != third {
		t.Fatal("stepping through presets should contact none of them")
	}
	if s, _, _ = s.Update(pressDown, DefaultKeys); s.compatLookup.seq == third || s.compatLookup.key != "" {
		t.Fatal("leaving the preset row should ask the chosen server, without the old key")
	}

	// An address that isn't allowed is never contacted.
	cfg := config.DefaultConfig()
	cfg.AI.Provider, cfg.AI.CompatURL = ai.ProviderCompatible, "http://openrouter.ai/api/v1"
	bad := compatSettings(cfg)
	if bad, _, _ = bad.Update(pressDown, DefaultKeys); bad.compatLookup.started {
		t.Fatal("a plain http address on the internet was asked for models")
	}
}

// Test connection asks for the list again, keeping the old one until then.
func TestCompatTestConnectionRefreshesTheModels(t *testing.T) {
	models := `{"data":[{"id":"one"}]}`
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Authorization") != "Bearer sk-1" {
			w.WriteHeader(http.StatusUnauthorized)
			return
		}
		_, _ = w.Write([]byte(models))
	}))
	defer srv.Close()
	_, s := compatModelSettings(t, srv.URL+"/v1", "sk-1", "one")
	s, _, _ = s.Update(compatModelsCmd(s.compatLookup.seq, s.compatLookup.url, s.compatLookup.key)(), DefaultKeys)
	if !s.compatPicker() {
		t.Fatal("the server's list should fill the picker")
	}
	models = `{"data":[{"id":"one"},{"id":"two"}]}`
	s.setFocusedField(sfTestAIConnection)
	s, test, _ := s.Update(pressEnter, DefaultKeys)
	s, lookup, _ := s.Update(test(), DefaultKeys)
	if !s.aiTestOk || lookup == nil || !s.compatPicker() {
		t.Fatalf("after the test: ok=%v lookup=%v picker=%v", s.aiTestOk, lookup != nil, s.compatPicker())
	}
	s, again, _ := s.Update(lookup(), DefaultKeys)
	if len(s.compatLookup.listed) != 2 || again != nil {
		t.Fatalf("listed %v, another lookup: %v", s.compatLookup.listed, again != nil)
	}
}

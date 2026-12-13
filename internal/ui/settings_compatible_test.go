package ui

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/x/ansi"

	"github.com/allisonhere/tidemail/internal/ai"
	"github.com/allisonhere/tidemail/internal/config"
)

func compatSettings(cfg config.Config) Settings {
	s := newSettings(cfg, settingsUpdateState{})
	s.setActiveSection(ssAI)
	s.setFocusedPane(settingsPaneDetail)
	return s
}

// Issue #188: an OpenAI-compatible provider with presets, an optional key and
// a model, saved to config.
func TestCompatibleProviderRowsAndSave(t *testing.T) {
	s := compatSettings(config.DefaultConfig())
	s.setFocusedField(sfProvider)
	for s.providerIdx != compatProviderIdx {
		s, _, _ = s.Update(tea.KeyMsg{Type: tea.KeyRight}, DefaultKeys)
	}
	want := []settingsField{sfBackToSections, sfProvider, sfCompatPreset, sfCompatURL, sfCompatKey, sfCompatModel, sfTestAIConnection}
	got := s.visibleFields()
	for i, f := range want {
		if got[i] != f {
			t.Fatalf("rows = %v, want %v first", got, want)
		}
	}

	s.setFocusedField(sfCompatPreset)
	s, _, _ = s.Update(tea.KeyMsg{Type: tea.KeyRight}, DefaultKeys) // OpenRouter
	if ai.CompatPresets[s.compatPresetIdx].Name != "OpenRouter" || s.compatURLInput.Value() != "https://openrouter.ai/api/v1" {
		t.Fatalf("preset = %d, url %q", s.compatPresetIdx, s.compatURLInput.Value())
	}

	type1 := func(field settingsField, text string) {
		s.setFocusedField(field)
		s, _, _ = s.Update(tea.KeyMsg{Type: tea.KeyEnter}, DefaultKeys)
		for _, r := range text {
			s, _, _ = s.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{r}}, DefaultKeys)
		}
		s, _, _ = s.Update(tea.KeyMsg{Type: tea.KeyEnter}, DefaultKeys)
	}
	type1(sfCompatKey, "sk-or-v1-abc")
	type1(sfCompatModel, "openai/gpt-4o-mini")

	out := s.ApplyTo(config.DefaultConfig()).AI
	if out.Provider != ai.ProviderCompatible || out.CompatURL != "https://openrouter.ai/api/v1" || out.CompatKey != "sk-or-v1-abc" || out.CompatModel != "openai/gpt-4o-mini" {
		t.Fatalf("saved %+v", out)
	}

	// Another address: OpenRouter's key is not carried over.
	s.setFocusedField(sfCompatPreset)
	s, _, _ = s.Update(tea.KeyMsg{Type: tea.KeyRight}, DefaultKeys) // 9Router
	if s.compatKeyInput.Value() != "" || s.ApplyTo(config.DefaultConfig()).AI.CompatKey != "" {
		t.Fatalf("the key went with the address change: %q", s.compatKeyInput.Value())
	}

	// Typing a URL by hand: the preset follows, and Custom for anything else.
	s.setFocusedField(sfCompatURL)
	s, _, _ = s.Update(tea.KeyMsg{Type: tea.KeyEnter}, DefaultKeys)
	s, _, _ = s.Update(tea.KeyMsg{Type: tea.KeyCtrlU}, DefaultKeys)
	for _, r := range "https://llm.example.com/v1" {
		s, _, _ = s.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{r}}, DefaultKeys)
	}
	s, _, _ = s.Update(tea.KeyMsg{Type: tea.KeyEnter}, DefaultKeys)
	if s.compatPresetIdx != 0 {
		t.Fatalf("a custom URL should show Custom, got %q", ai.CompatPresets[s.compatPresetIdx].Name)
	}
}

func TestCompatibleKeyFromConfigStaysWithItsAddress(t *testing.T) {
	cfg := config.DefaultConfig()
	cfg.AI.Provider, cfg.AI.CompatURL, cfg.AI.CompatKey, cfg.AI.CompatModel = ai.ProviderCompatible, "https://openrouter.ai/api/v1", "sk-saved", "m"
	s := compatSettings(cfg)
	if s.ApplyTo(cfg).AI.CompatKey != "sk-saved" || ai.CompatPresets[s.compatPresetIdx].Name != "OpenRouter" {
		t.Fatal("a saved key and preset should load")
	}
	// Editing the URL to another host drops the key from what is saved and tested.
	s.compatURLInput.SetValue("https://other.example.com/v1")
	if s.draftAIConfig().CompatKey != "" || s.ApplyTo(cfg).AI.CompatKey != "" {
		t.Fatal("the key must not be used with another address")
	}
}

func TestCompatibleTestConnection(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Authorization") != "Bearer sk-1" {
			w.WriteHeader(http.StatusUnauthorized)
			return
		}
		_, _ = w.Write([]byte(`{"data":[{"id":"a/one"},{"id":"b/two"}]}`))
	}))
	defer srv.Close()
	cfg := config.DefaultConfig()
	cfg.AI.Provider, cfg.AI.CompatURL, cfg.AI.CompatKey, cfg.AI.CompatModel = ai.ProviderCompatible, srv.URL+"/v1", "sk-1", "b/two"
	s := compatSettings(cfg)
	s.setFocusedField(sfTestAIConnection)
	s, cmd, _ := s.Update(tea.KeyMsg{Type: tea.KeyEnter}, DefaultKeys)
	if cmd == nil || !s.aiValidatePending {
		t.Fatal("Test connection should start a check")
	}
	s, _, _ = s.Update(cmd(), DefaultKeys)
	if !s.aiTestOk || s.aiTestError != "" {
		t.Fatalf("test result ok=%v err=%q", s.aiTestOk, s.aiTestError)
	}
}

func TestCompatibleHintsExplainTheRules(t *testing.T) {
	cfg := config.DefaultConfig()
	cfg.AI.Provider = ai.ProviderCompatible
	s := compatSettings(cfg)
	s.compatURLInput.SetValue("http://openrouter.ai/api/v1")
	if h := s.fieldHint(sfCompatURL); !strings.Contains(h, "https://") {
		t.Fatalf("URL hint = %q", h)
	}
	if h := s.fieldHint(sfCompatKey); !strings.Contains(h, "this address only") {
		t.Fatalf("key hint = %q", h)
	}
	chrome := newManagerChrome(120, CatppuccinMocha, false)
	s.setFocusedField(sfCompatPreset)
	view := ansi.Strip(s.View(120, 40, chrome))
	for _, want := range []string{"Preset", "Base URL", "API key", "Model"} {
		if !strings.Contains(view, want) {
			t.Errorf("view missing %q", want)
		}
	}
}

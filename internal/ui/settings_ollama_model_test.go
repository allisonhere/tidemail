package ui

import (
	"errors"
	"strings"
	"testing"

	tea "github.com/charmbracelet/bubbletea"

	"github.com/allisonhere/tidemail/internal/ai"
	"github.com/allisonhere/tidemail/internal/config"
)

func ollamaSettings(model string) (config.Config, Settings) {
	cfg := config.DefaultConfig()
	cfg.AI.Provider = "ollama"
	cfg.AI.OllamaModel = model
	s := newSettings(cfg, settingsUpdateState{})
	s.setActiveSection(ssAI)
	s.setFocusedPane(settingsPaneDetail)
	s.setFocusedField(sfOllamaModel)
	s.startLocalLookupIfNeeded() // as showing the section does; the answer comes as a LocalModelsMsg
	return cfg, s
}

// Issue #225: Ollama models are whatever the user has pulled, so the Model row
// is a text field. A model set in config.toml shows in Settings and survives a
// save; the old fixed picker replaced it with llama3.2.
func TestOllamaModelFromConfigSurvivesSettingsSave(t *testing.T) {
	cfg, s := ollamaSettings("qwen3:8b")
	if got := s.ApplyTo(cfg).AI.OllamaModel; got != "qwen3:8b" {
		t.Fatalf("saving Settings changed the model to %q", got)
	}
	if got := s.draftAIConfig().OllamaModel; got != "qwen3:8b" {
		t.Fatalf("Test connection would check %q", got)
	}
}

func TestOllamaModelCanBeTyped(t *testing.T) {
	cfg, s := ollamaSettings("")
	if !s.focusedTextRow() {
		t.Fatal("the Ollama Model row should be a text row")
	}
	s.startTextEdit() // enter opens it
	for _, r := range "deepseek-r1:14b" {
		s, _, _ = s.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{r}}, DefaultKeys)
	}
	if got := s.ApplyTo(cfg).AI.OllamaModel; got != "deepseek-r1:14b" {
		t.Fatalf("typed model saved as %q", got)
	}
	if got := s.draftAIConfig().OllamaModel; got != "deepseek-r1:14b" {
		t.Fatalf("Test connection would check %q, not the typed model", got)
	}
}

const stockLocalURL = "http://localhost:11434"

func localServerMsg(key string, kind string, loaded string, models ...string) LocalModelsMsg {
	return LocalModelsMsg{Key: key, Server: ai.LocalServer{URL: key, Kind: kind, Models: models, Loaded: loaded}}
}

// The Model row lists what the server has, with the running model chosen for
// someone who has not picked one (the stock llama3.2 they never pulled).
func TestLocalModelsFillThePickerWithTheLoadedModelChosen(t *testing.T) {
	cfg, s := ollamaSettings("llama3.2")
	s, _, _ = s.Update(localServerMsg(stockLocalURL, ai.LocalKindOllama, "qwen3:8b", "gemma3:4b", "qwen3:8b"), DefaultKeys)
	if !s.localPicker() || s.isTextInput() || !s.isPickerField() {
		t.Fatal("with models from the server the Model row should be a picker")
	}
	if got := s.ApplyTo(cfg).AI.OllamaModel; got != "qwen3:8b" {
		t.Fatalf("expected the loaded model to be chosen, got %q", got)
	}
	if hint := s.fieldHint(sfOllamaModel); !strings.Contains(hint, "2 models from Ollama at localhost:11434") {
		t.Errorf("hint = %q", hint)
	}

	s, _, _ = s.Update(tea.KeyMsg{Type: tea.KeyRight}, DefaultKeys)
	if got := s.ApplyTo(cfg).AI.OllamaModel; got != "gemma3:4b" {
		t.Fatalf("→ should pick the next model, got %q", got)
	}
	if got := s.draftAIConfig().OllamaModel; got != "gemma3:4b" {
		t.Fatalf("Test connection would check %q", got)
	}
}

func TestLocalModelsKeepAConfiguredModelTheServerLacks(t *testing.T) {
	cfg, s := ollamaSettings("deepseek-r1:14b")
	s, _, _ = s.Update(localServerMsg(stockLocalURL, ai.LocalKindOllama, "qwen3:8b", "qwen3:8b"), DefaultKeys)
	if got := s.ApplyTo(cfg).AI.OllamaModel; got != "deepseek-r1:14b" {
		t.Fatalf("saving Settings changed a configured model to %q", got)
	}
	if hint := s.fieldHint(sfOllamaModel); !strings.Contains(hint, "deepseek-r1:14b is not on this server") {
		t.Errorf("hint = %q", hint)
	}
}

func TestLocalModelsMatchTheLatestTag(t *testing.T) {
	cfg, s := ollamaSettings("llama3.2")
	s, _, _ = s.Update(localServerMsg(stockLocalURL, ai.LocalKindOllama, "qwen3:8b", "qwen3:8b", "llama3.2:latest"), DefaultKeys)
	if got := s.ApplyTo(cfg).AI.OllamaModel; got != "llama3.2:latest" {
		t.Fatalf("llama3.2 is the server's llama3.2:latest, got %q", got)
	}
	if len(s.localModels) != 2 {
		t.Fatalf("the configured model should not be listed twice: %v", s.localModels)
	}
}

func TestLocalModelsRowIsATextFieldWithoutAServer(t *testing.T) {
	cfg, s := ollamaSettings("qwen3:8b")
	s, _, _ = s.Update(LocalModelsMsg{Key: stockLocalURL, Err: errors.New("connection refused")}, DefaultKeys)
	if s.localPicker() || !s.isTextField(sfOllamaModel) {
		t.Fatal("with no server the Model row should take typed text")
	}
	if got := s.ApplyTo(cfg).AI.OllamaModel; got != "qwen3:8b" {
		t.Fatalf("model changed to %q", got)
	}
	if hint := s.fieldHint(sfOllamaModel); !strings.Contains(hint, "No server found") {
		t.Errorf("hint = %q", hint)
	}

	// A server with nothing pulled is also a text field.
	s, _, _ = s.Update(localServerMsg(stockLocalURL, ai.LocalKindOllama, ""), DefaultKeys)
	if s.localPicker() || !strings.Contains(s.fieldHint(sfOllamaModel), "no models yet") {
		t.Fatalf("an empty server: picker=%v hint=%q", s.localPicker(), s.fieldHint(sfOllamaModel))
	}
}

func TestLocalModelsIgnoreAnAnswerForAnotherURL(t *testing.T) {
	_, s := ollamaSettings("qwen3:8b")
	s, _, _ = s.Update(localServerMsg("http://elsewhere:9999", ai.LocalKindOllama, "x", "x"), DefaultKeys)
	if s.localPicker() {
		t.Fatal("an answer for a different server URL must be ignored")
	}
}

// A llama.cpp server found on its own port: the URL row takes its address so
// the saved config points at it.
func TestLocalServerFoundOnAnotherPortFillsTheURL(t *testing.T) {
	cfg, s := ollamaSettings("llama3.2")
	msg := localServerMsg(stockLocalURL, ai.LocalKindOpenAI, "m.gguf", "m.gguf")
	msg.Server.URL = "http://localhost:8080"
	s, cmd, _ := s.Update(msg, DefaultKeys)
	next := s.ApplyTo(cfg)
	if next.AI.OllamaURL != "http://localhost:8080" || next.AI.OllamaModel != "m.gguf" {
		t.Fatalf("saved %q / %q", next.AI.OllamaURL, next.AI.OllamaModel)
	}
	if cmd != nil {
		t.Fatal("filling in the found URL must not start another lookup")
	}
	if hint := s.fieldHint(sfOllamaModel); !strings.Contains(hint, "an OpenAI-compatible server at localhost:8080") {
		t.Errorf("hint = %q", hint)
	}
}

func TestLocalLookupStartsOnceWhenTheSectionShows(t *testing.T) {
	cfg := config.DefaultConfig()
	cfg.AI.Provider = "ollama"
	s := newSettings(cfg, settingsUpdateState{})
	s.setActiveSection(ssAI)
	s.setFocusedPane(settingsPaneDetail)
	s.setFocusedField(sfProvider)
	s, cmd, _ := s.Update(tea.KeyMsg{Type: tea.KeyDown}, DefaultKeys)
	if cmd == nil || !s.localPending || s.localProbeKey != stockLocalURL {
		t.Fatal("showing the local provider should look for the server")
	}
	if !strings.Contains(s.fieldHint(sfOllamaModel), "Looking for a local server") {
		t.Errorf("hint = %q", s.fieldHint(sfOllamaModel))
	}
	s.localPending = false
	if s, _, _ = s.Update(tea.KeyMsg{Type: tea.KeyDown}, DefaultKeys); s.localPending {
		t.Fatal("the lookup should not repeat on every key")
	}

	// Not while the URL is being typed, and again once it has changed.
	s.setFocusedField(sfOllamaURL)
	s.startTextEdit() // enter opens it
	s, _, _ = s.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'1'}}, DefaultKeys)
	if s.localPending || s.localProbeKey != stockLocalURL {
		t.Fatal("no lookup while the URL is being edited")
	}
	s, _, _ = s.Update(tea.KeyMsg{Type: tea.KeyDown}, DefaultKeys)
	if s.localProbeKey != stockLocalURL+"1" || !s.localPending {
		t.Fatalf("leaving the URL row should look up the new address, key=%q", s.localProbeKey)
	}

	// Other providers never look.
	other := newSettings(config.DefaultConfig(), settingsUpdateState{})
	other.setActiveSection(ssAI)
	if other, _, _ = other.Update(tea.KeyMsg{Type: tea.KeyDown}, DefaultKeys); other.localPending || other.localProbed {
		t.Fatal("no lookup without the local provider")
	}
}

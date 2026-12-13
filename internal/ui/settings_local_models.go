package ui

import (
	"context"
	"fmt"
	"strings"
	"time"

	tea "github.com/charmbracelet/bubbletea"

	"github.com/allisonhere/tidemail/internal/ai"
)

// Settings → AI → Local server. The Model row lists what the server reports
// (Ollama's installed models, or an OpenAI-compatible server's such as
// llama.cpp), so nobody has to type a model name. When no server answers, or
// it has no models, the row is a text field instead, and a name set in
// config.toml is kept either way.

// localProviderIdx is "Local server" in aiProviderIDs (config id "ollama").
const localProviderIdx = 4

// builtinLocalModel is the model name a fresh config starts with. It counts
// as "not chosen yet" when the server doesn't have it.
const builtinLocalModel = "llama3.2"

func discoverLocalModelsCmd(key string) tea.Cmd {
	return func() tea.Msg {
		ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer cancel()
		srv, err := ai.DiscoverLocal(ctx, key)
		return LocalModelsMsg{Key: key, Server: srv, Err: err}
	}
}

// localPicker reports whether the Model row is a picker over the server's
// models (true) or a text field (false).
func (s Settings) localPicker() bool {
	return s.providerIdx == localProviderIdx && len(s.localModels) > 0
}

func (s Settings) localURLKey() string {
	return strings.TrimRight(strings.TrimSpace(s.ollamaURLInput.Value()), "/")
}

// startLocalLookupIfNeeded asks the server for its models when the AI section
// is showing the local provider and the URL has not been looked up yet. After
// the first lookup it waits while the URL is being typed.
func (s *Settings) startLocalLookupIfNeeded() tea.Cmd {
	if s.activeSection != ssAI || s.providerIdx != localProviderIdx {
		return nil
	}
	key := s.localURLKey()
	if s.localProbed && s.focusedPane == settingsPaneDetail && s.focusedField == sfOllamaURL {
		return nil // wait until the address is finished
	}
	if s.localProbed && key == s.localProbeKey {
		return nil
	}
	if key != s.localProbeKey {
		// A different server: its models are not this one's.
		s.localModels, s.localFound, s.localErr = nil, false, ""
	}
	s.localProbeKey, s.localProbed, s.localPending = key, true, true
	return discoverLocalModelsCmd(key)
}

func (s *Settings) applyLocalModels(res LocalModelsMsg) {
	if res.Key != s.localProbeKey || res.Key != s.localURLKey() {
		return // the URL changed while this lookup was running
	}
	s.localPending = false
	s.localModels, s.localModelIdx = nil, 0
	if res.Err != nil {
		s.localFound, s.localErr = false, res.Err.Error()
		return
	}
	s.localServer, s.localFound, s.localErr = res.Server, true, ""
	if res.Server.URL != res.Key {
		// Found on another of the usual ports: record which, so the saved
		// config points at it.
		s.ollamaURLInput.SetValue(res.Server.URL)
		s.localProbeKey = s.localURLKey()
	}
	if len(res.Server.Models) == 0 {
		return
	}

	models := append([]string(nil), res.Server.Models...)
	current := strings.TrimSpace(s.ollamaModelInput.Value())
	pick := ""
	switch match, ok := res.Server.Match(current); {
	case ok:
		pick = match
	case current == "" || strings.EqualFold(current, builtinLocalModel):
		pick = res.Server.Loaded
		if !res.Server.Has(pick) {
			pick = models[0]
		} else {
			pick, _ = res.Server.Match(pick)
		}
	default:
		// A model from config.toml the server doesn't list: keep it as a
		// choice so saving Settings never drops it.
		models = append(models, current)
		pick = current
	}
	s.localModels = models
	for i, m := range models {
		if m == pick {
			s.selectLocalModel(i)
			return
		}
	}
	s.selectLocalModel(0)
}

func (s *Settings) selectLocalModel(i int) {
	s.clearAITestFeedback()
	s.localModelIdx = i
	s.ollamaModelInput.SetValue(s.localModels[i])
}

func (s Settings) localModelHint() string {
	switch {
	case s.localPending:
		return "Looking for a local server…"
	case s.localPicker():
		where := strings.TrimPrefix(strings.TrimPrefix(s.localServer.URL, "http://"), "https://")
		n := len(s.localServer.Models)
		hint := fmt.Sprintf("%s from %s at %s. ← → or space to pick.", modelCount(n), s.localServer.KindLabel(), where)
		if cur := s.localModels[s.localModelIdx]; !s.localServer.Has(cur) {
			hint = fmt.Sprintf("%s is not on this server. ", cur) + hint
		}
		return hint
	case s.localFound:
		return "The server has no models yet. Pull one (ollama pull llama3.2), or type a name."
	case s.localErr != "":
		return "No server found. Type a model name, or start Ollama or llama.cpp."
	}
	return "Any model the server has, such as llama3.2 or qwen3:8b."
}

func modelCount(n int) string {
	if n == 1 {
		return "1 model"
	}
	return fmt.Sprintf("%d models", n)
}

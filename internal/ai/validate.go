package ai

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"

	"github.com/allisonhere/tidemail/internal/config"
)

// Endpoints are package-level for tests (httptest override).
var (
	openAIModelsURL      = "https://api.openai.com/v1/models"
	anthropicMessagesURL = "https://api.anthropic.com/v1/messages"
	geminiListModelsURL  = "https://generativelanguage.googleapis.com/v1beta/models"
)

// ValidateCredentials checks that the configured provider accepts the current
// credentials (one lightweight HTTP call per backend).
func ValidateCredentials(ctx context.Context, cfg config.AIConfig) error {
	switch cfg.Provider {
	case "openai":
		return validateOpenAI(ctx, cfg.OpenAIKey)
	case "claude":
		return validateClaude(ctx, cfg.ClaudeKey, cfg.ClaudeModel)
	case "gemini":
		return validateGemini(ctx, cfg.GeminiKey)
	case "ollama":
		return validateOllama(ctx, cfg.OllamaURL, cfg.OllamaModel)
	case ProviderCompatible:
		return validateCompatible(ctx, cfg.CompatURL, cfg.CompatKey, cfg.CompatModel)
	case "":
		return fmt.Errorf("no AI provider selected")
	default:
		return fmt.Errorf("unknown AI provider %q", cfg.Provider)
	}
}

func validateOpenAI(ctx context.Context, key string) error {
	key = strings.TrimSpace(key)
	if key == "" {
		return fmt.Errorf("OpenAI API key is empty")
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, openAIModelsURL, nil)
	if err != nil {
		return err
	}
	req.Header.Set("Authorization", "Bearer "+key)
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		return providerRequestError("openai", err)
	}
	defer resp.Body.Close()
	if resp.StatusCode == http.StatusOK {
		return nil
	}
	b, _ := io.ReadAll(io.LimitReader(resp.Body, 2048))
	return fmt.Errorf("openai: %s", openAIErrorBody(resp.StatusCode, b))
}

func openAIErrorBody(code int, body []byte) string {
	var wrap struct {
		Error *struct {
			Message string `json:"message"`
		} `json:"error"`
	}
	if json.Unmarshal(body, &wrap) == nil && wrap.Error != nil && wrap.Error.Message != "" {
		return fmt.Sprintf("HTTP %d: %s", code, wrap.Error.Message)
	}
	if s := strings.TrimSpace(string(body)); s != "" {
		return fmt.Sprintf("HTTP %d: %s", code, s)
	}
	return fmt.Sprintf("HTTP %d", code)
}

// validateClaude sends a one-token request to the configured model, so a
// model the API doesn't know fails the test the way it would fail later.
func validateClaude(ctx context.Context, key, model string) error {
	key = strings.TrimSpace(key)
	if key == "" {
		return fmt.Errorf("empty Claude API key")
	}
	body, _ := json.Marshal(map[string]any{
		"model":      ClaudeModel(model),
		"max_tokens": 1,
		"messages": []map[string]string{
			{"role": "user", "content": "ping"},
		},
	})
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, anthropicMessagesURL, bytes.NewReader(body))
	if err != nil {
		return err
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("x-api-key", key)
	req.Header.Set("anthropic-version", "2023-06-01")
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		return fmt.Errorf("claude: %w", err)
	}
	defer resp.Body.Close()
	if resp.StatusCode == http.StatusOK {
		return nil
	}
	b, _ := io.ReadAll(io.LimitReader(resp.Body, 2048))
	return fmt.Errorf("claude: %s", anthropicErrorBody(resp.StatusCode, b))
}

func anthropicErrorBody(code int, body []byte) string {
	var wrap struct {
		Error *struct {
			Message string `json:"message"`
		} `json:"error"`
	}
	if json.Unmarshal(body, &wrap) == nil && wrap.Error != nil && wrap.Error.Message != "" {
		return fmt.Sprintf("HTTP %d: %s", code, wrap.Error.Message)
	}
	if s := strings.TrimSpace(string(body)); s != "" {
		return fmt.Sprintf("HTTP %d: %s", code, s)
	}
	return fmt.Sprintf("HTTP %d", code)
}

func validateGemini(ctx context.Context, key string) error {
	key = strings.TrimSpace(key)
	if key == "" {
		return fmt.Errorf("empty Gemini API key")
	}
	u, err := url.Parse(geminiListModelsURL)
	if err != nil {
		return err
	}
	q := u.Query()
	q.Set("key", key)
	q.Set("pageSize", "1")
	u.RawQuery = q.Encode()
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, u.String(), nil)
	if err != nil {
		return err
	}
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		return fmt.Errorf("gemini: %w", err)
	}
	defer resp.Body.Close()
	if resp.StatusCode == http.StatusOK {
		return nil
	}
	b, _ := io.ReadAll(io.LimitReader(resp.Body, 2048))
	return fmt.Errorf("gemini: %s", geminiErrorBody(resp.StatusCode, b))
}

func geminiErrorBody(code int, body []byte) string {
	var wrap struct {
		Error *struct {
			Message string `json:"message"`
		} `json:"error"`
	}
	if json.Unmarshal(body, &wrap) == nil && wrap.Error != nil && wrap.Error.Message != "" {
		return fmt.Sprintf("HTTP %d: %s", code, wrap.Error.Message)
	}
	if s := strings.TrimSpace(string(body)); s != "" {
		return fmt.Sprintf("HTTP %d: %s", code, s)
	}
	return fmt.Sprintf("HTTP %d", code)
}

func validateOllama(ctx context.Context, baseURL, model string) error {
	base := normalizeLocalURL(baseURL)
	if base == "" {
		base = defaultLocalURL
	}
	model = strings.TrimSpace(model)
	if model == "" {
		model = "llama3.2"
	}
	srv, err := probeLocal(ctx, base)
	if err != nil {
		return fmt.Errorf("local model server at %s: %w", base, err)
	}
	if srv.Has(model) {
		return nil
	}
	// A llama.cpp server runs the one model it was started with and ignores
	// the name in the request.
	if srv.Kind == LocalKindOpenAI && len(srv.Models) <= 1 {
		return nil
	}
	if len(srv.Models) == 0 {
		return fmt.Errorf("%s at %s has no models; pull one first, for example: ollama pull %s", srv.KindLabel(), base, model)
	}
	return fmt.Errorf("model %q not found on the server; it has: %s", model, strings.Join(srv.Models, ", "))
}

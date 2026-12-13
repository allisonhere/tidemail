package ai

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strings"
	"sync/atomic"
)

// ollama is the local-server provider. It speaks Ollama's API, and falls back
// to the OpenAI-compatible one for servers that don't have it (llama.cpp,
// LM Studio and others). See local.go.
type ollama struct {
	url   string
	model string
	// openAICompat is set once the server has answered 404 to /api/generate,
	// so later calls go straight to /v1/chat/completions.
	openAICompat atomic.Bool
}

func (o *ollama) ProviderName() string {
	if o.openAICompat.Load() {
		return "Local (" + o.model + ")"
	}
	return "Ollama (" + o.model + ")"
}

func (o *ollama) Summarize(ctx context.Context, title, content string) (string, error) {
	return o.generate(ctx, fmt.Sprintf(summaryPrompt, title, truncateContent(content, 4000)), 300)
}

func (o *ollama) Complete(ctx context.Context, prompt string) (string, error) {
	return o.generate(ctx, prompt, completeMaxTokens)
}

func (o *ollama) CheckGrammar(ctx context.Context, text string) (string, error) {
	return o.generate(ctx, fmt.Sprintf(grammarPrompt, truncateContent(text, 4000)), 2000)
}

func (o *ollama) generate(ctx context.Context, prompt string, numPredict int) (string, error) {
	base := normalizeLocalURL(o.url)
	if !o.openAICompat.Load() {
		out, err := o.ollamaGenerate(ctx, base, prompt, numPredict)
		if !errors.Is(err, errNoSuchEndpoint) {
			return out, err
		}
		o.openAICompat.Store(true)
	}
	return localChat(ctx, base, o.model, prompt, numPredict)
}

func (o *ollama) ollamaGenerate(ctx context.Context, base, prompt string, numPredict int) (string, error) {
	body, _ := json.Marshal(map[string]any{
		"model":   o.model,
		"prompt":  prompt,
		"stream":  false,
		"options": map[string]int{"num_predict": numPredict},
	})
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, base+"/api/generate", bytes.NewReader(body))
	if err != nil {
		return "", err
	}
	req.Header.Set("Content-Type", "application/json")
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		return "", fmt.Errorf("ollama: %w", err)
	}
	defer resp.Body.Close()
	raw, _ := io.ReadAll(io.LimitReader(resp.Body, 8<<20))
	var result struct {
		Response string `json:"response"`
		Error    string `json:"error"`
	}
	decodeErr := json.Unmarshal(raw, &result)
	if result.Error != "" {
		// Ollama also answers 404 for a model it doesn't have, with its own
		// error text; that is not a missing endpoint.
		return "", fmt.Errorf("ollama: %s", result.Error)
	}
	if resp.StatusCode == http.StatusNotFound {
		return "", errNoSuchEndpoint
	}
	if decodeErr != nil {
		return "", fmt.Errorf("ollama: HTTP %d: %s", resp.StatusCode, truncateContent(strings.TrimSpace(string(raw)), 200))
	}
	return result.Response, nil
}

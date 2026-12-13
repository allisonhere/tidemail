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
	"time"
)

// Local model servers come in two kinds. Ollama has its own API (/api/tags,
// /api/generate). llama.cpp's llama-server, LM Studio, vLLM and others speak
// the OpenAI-compatible one (/v1/models, /v1/chat/completions). The "ollama"
// provider handles both, so one Settings entry covers any local server.
const (
	LocalKindOllama = "ollama"
	LocalKindOpenAI = "openai"

	defaultLocalURL = "http://localhost:11434"
)

// localDefaultURLs are tried in order when no server URL is set: Ollama,
// llama.cpp, LM Studio. A var so tests can point it at httptest servers.
var localDefaultURLs = []string{defaultLocalURL, "http://localhost:8080", "http://localhost:1234"}

// localProbeTimeout bounds one request while looking for a server.
var localProbeTimeout = 1500 * time.Millisecond

// LocalServer is what a local model server reports about itself.
type LocalServer struct {
	URL    string   // base URL, no trailing slash
	Kind   string   // LocalKindOllama or LocalKindOpenAI
	Models []string // models it can run
	Loaded string   // the model in memory now, or "" when it doesn't say
}

// KindLabel names the server for status lines.
func (s LocalServer) KindLabel() string {
	if s.Kind == LocalKindOllama {
		return "Ollama"
	}
	return "an OpenAI-compatible server"
}

// Has reports whether the server lists model, treating "name" and
// "name:latest" as the same: Ollama lists the tag even when it was pulled
// without one.
func (s LocalServer) Has(model string) bool {
	_, ok := s.Match(model)
	return ok
}

// Match returns the server's own spelling of model.
func (s LocalServer) Match(model string) (string, bool) {
	want := strings.TrimSuffix(strings.TrimSpace(model), ":latest")
	if want == "" {
		return "", false
	}
	for _, m := range s.Models {
		if strings.EqualFold(strings.TrimSuffix(m, ":latest"), want) {
			return m, true
		}
	}
	return "", false
}

func normalizeLocalURL(raw string) string {
	return strings.TrimRight(strings.TrimSpace(raw), "/")
}

// DiscoverLocal asks the server at baseURL which models it has. With an empty
// baseURL, or the default one, it tries the usual local ports and returns the
// first server found.
func DiscoverLocal(ctx context.Context, baseURL string) (LocalServer, error) {
	// The stock config names Ollama's address, so that counts as "not set":
	// someone running llama.cpp has not been asked for a URL yet.
	if base := normalizeLocalURL(baseURL); base != "" && base != defaultLocalURL {
		return probeLocal(ctx, base)
	}
	for _, base := range localDefaultURLs {
		if srv, err := probeLocal(ctx, base); err == nil {
			return srv, nil
		}
		if ctx.Err() != nil {
			return LocalServer{}, ctx.Err()
		}
	}
	return LocalServer{}, errors.New("no local model server found on ports 11434, 8080 or 1234")
}

func probeLocal(ctx context.Context, base string) (LocalServer, error) {
	srv := LocalServer{URL: base}

	var tags struct {
		Models []struct {
			Name string `json:"name"`
		} `json:"models"`
	}
	ollamaErr := localGetJSON(ctx, base+"/api/tags", &tags)
	if ollamaErr == nil && tags.Models != nil {
		srv.Kind = LocalKindOllama
		for _, m := range tags.Models {
			if m.Name != "" {
				srv.Models = append(srv.Models, m.Name)
			}
		}
		var ps struct {
			Models []struct {
				Name string `json:"name"`
			} `json:"models"`
		}
		if localGetJSON(ctx, base+"/api/ps", &ps) == nil && len(ps.Models) > 0 {
			srv.Loaded = ps.Models[0].Name
		}
		return srv, nil
	}

	var list struct {
		Data []struct {
			ID string `json:"id"`
		} `json:"data"`
	}
	if err := localGetJSON(ctx, base+"/v1/models", &list); err != nil {
		// Report the first failure: for a server that is down both are the
		// same connection error, and the Ollama one is the default port's.
		if ollamaErr != nil {
			return srv, ollamaErr
		}
		return srv, err
	}
	srv.Kind = LocalKindOpenAI
	for _, m := range list.Data {
		if m.ID != "" {
			srv.Models = append(srv.Models, m.ID)
		}
	}
	// llama.cpp serves the one model it was started with; other servers list
	// what they can load, and the first is as good a default as any.
	if len(srv.Models) > 0 {
		srv.Loaded = srv.Models[0]
	}
	return srv, nil
}

func localGetJSON(ctx context.Context, url string, out any) error {
	ctx, cancel := context.WithTimeout(ctx, localProbeTimeout)
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	if err != nil {
		return err
	}
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		b, _ := io.ReadAll(io.LimitReader(resp.Body, 512))
		return fmt.Errorf("HTTP %d: %s", resp.StatusCode, strings.TrimSpace(string(b)))
	}
	return json.NewDecoder(io.LimitReader(resp.Body, 4<<20)).Decode(out)
}

// errNoSuchEndpoint means the server answered 404 for the route itself, so it
// does not speak that API.
var errNoSuchEndpoint = errors.New("endpoint not found")

// localChat sends prompt to an OpenAI-compatible /v1/chat/completions.
func localChat(ctx context.Context, base, model, prompt string, maxTokens int) (string, error) {
	return chatCompletion(ctx, base+"/v1/chat/completions", "", model, prompt, maxTokens, "local model server")
}

// chatCompletion sends prompt to an OpenAI-style chat completions endpoint.
// key, when set, goes in a Bearer header; it never appears in errors. label
// names the server in errors.
func chatCompletion(ctx context.Context, endpoint, key, model, prompt string, maxTokens int, label string) (string, error) {
	body, _ := json.Marshal(map[string]any{
		"model":      model,
		"messages":   []map[string]string{{"role": "user", "content": prompt}},
		"max_tokens": maxTokens,
		"stream":     false,
	})
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, endpoint, bytes.NewReader(body))
	if err != nil {
		return "", err
	}
	req.Header.Set("Content-Type", "application/json")
	setBearer(req, key)
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		return "", fmt.Errorf("%s: %w", label, err)
	}
	defer resp.Body.Close()
	raw, _ := io.ReadAll(io.LimitReader(resp.Body, 8<<20))
	var result struct {
		Choices []struct {
			Message struct {
				Content string `json:"content"`
			} `json:"message"`
		} `json:"choices"`
		Error json.RawMessage `json:"error"`
	}
	if err := json.Unmarshal(raw, &result); err != nil {
		return "", fmt.Errorf("%s: HTTP %d: %s", label, resp.StatusCode, truncateContent(strings.TrimSpace(string(raw)), 200))
	}
	if msg := localErrorText(result.Error); msg != "" {
		return "", fmt.Errorf("%s: %s", label, msg)
	}
	if len(result.Choices) == 0 {
		return "", fmt.Errorf("%s: empty response (HTTP %d)", label, resp.StatusCode)
	}
	return result.Choices[0].Message.Content, nil
}

// localErrorText reads an error field that is either a string or an object
// with a message, since servers differ.
func localErrorText(raw json.RawMessage) string {
	if len(raw) == 0 || string(raw) == "null" {
		return ""
	}
	var s string
	if json.Unmarshal(raw, &s) == nil {
		return s
	}
	var obj struct {
		Message string `json:"message"`
	}
	if json.Unmarshal(raw, &obj) == nil && obj.Message != "" {
		return obj.Message
	}
	return string(raw)
}

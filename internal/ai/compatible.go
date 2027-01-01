package ai

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/url"
	"strings"
)

// The "openai-compatible" provider talks to any server with the OpenAI Chat
// Completions API at a base URL the user gives: OpenRouter, 9Router, LiteLLM,
// vLLM, LM Studio, llama.cpp and company gateways (issue #188). The API key
// is optional, since local servers usually want none. The key is only ever
// sent to the address it was saved for (see config.CompatKeySlot), and a
// remote address must use HTTPS so the key and mail never cross the network
// in the clear.
const ProviderCompatible = "openai-compatible"

// CompatPreset is a well-known server, to fill in the base URL.
type CompatPreset struct {
	Name string
	URL  string
}

// CompatPresets are offered in Settings. "Custom" keeps whatever was typed.
var CompatPresets = []CompatPreset{
	{"Custom", ""},
	{"OpenRouter", "https://openrouter.ai/api/v1"},
	{"9Router", "http://localhost:20128/v1"},
	{"LiteLLM", "http://localhost:4000/v1"},
	{"vLLM", "http://localhost:8000/v1"},
	{"LM Studio", "http://localhost:1234/v1"},
	{"llama.cpp", "http://localhost:8080/v1"},
}

// CompatPresetIndex is the preset whose URL is raw, or 0 (Custom).
func CompatPresetIndex(raw string) int {
	base, err := CheckCompatURL(raw)
	if err != nil {
		return 0
	}
	for i, p := range CompatPresets {
		if p.URL != "" && strings.EqualFold(p.URL, base) {
			return i
		}
	}
	return 0
}

// CheckCompatURL checks a base URL and returns it without a trailing slash.
// It must be http or https with a host, and plain http is allowed only for
// this computer or the local network (see isLocalHost). A URL with no path
// gets /v1, where these servers keep the API.
func CheckCompatURL(raw string) (string, error) {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return "", errors.New("enter the server's base URL, such as https://openrouter.ai/api/v1")
	}
	u, err := url.Parse(raw)
	if err != nil || u.Host == "" || (u.Scheme != "http" && u.Scheme != "https") {
		return "", fmt.Errorf("%q is not a web address; it should start with https://", raw)
	}
	if u.User != nil {
		return "", errors.New("put the key in the API key row, not in the URL")
	}
	if u.Scheme == "http" && !isLocalHost(u.Hostname()) {
		return "", fmt.Errorf("use https:// for %s; plain http is only allowed for this computer or your local network", u.Hostname())
	}
	u.RawQuery, u.Fragment = "", ""
	u.Path = strings.TrimRight(u.Path, "/")
	if u.Path == "" {
		u.Path = "/v1"
	}
	return u.String(), nil
}

// isLocalHost reports a host on this computer or the local network: a loopback,
// private or link-local address, or a name under a suffix that public DNS never
// serves.
func isLocalHost(host string) bool {
	host = strings.ToLower(strings.TrimSuffix(host, "."))
	if host == "localhost" {
		return true
	}
	for _, suffix := range []string{".localhost", ".lan", ".local", ".home.arpa", ".internal"} {
		if strings.HasSuffix(host, suffix) {
			return true
		}
	}
	ip := net.ParseIP(host)
	return ip != nil && (ip.IsLoopback() || ip.IsPrivate() || ip.IsLinkLocalUnicast())
}

// compatHostLabel names the server for status lines: its host.
func compatHostLabel(base string) string {
	if u, err := url.Parse(base); err == nil && u.Host != "" {
		return u.Host
	}
	return "AI server"
}

type compatible struct {
	base  string // checked by CheckCompatURL
	key   string
	model string
}

func newCompatible(rawURL, key, model string) (*compatible, error) {
	base, err := CheckCompatURL(rawURL)
	if err != nil {
		return nil, err
	}
	model = strings.TrimSpace(model)
	if model == "" {
		return nil, errors.New("no model set for the OpenAI-compatible server")
	}
	return &compatible{base: base, key: strings.TrimSpace(key), model: model}, nil
}

func (c *compatible) ProviderName() string {
	return compatHostLabel(c.base) + " (" + c.model + ")"
}

func (c *compatible) Summarize(ctx context.Context, title, content string) (string, error) {
	return c.generate(ctx, fmt.Sprintf(summaryPrompt, title, truncateContent(content, 4000)), 300)
}

func (c *compatible) Complete(ctx context.Context, prompt string) (string, error) {
	return c.generate(ctx, prompt, completeMaxTokens)
}

func (c *compatible) CheckGrammar(ctx context.Context, text string) (string, error) {
	return c.generate(ctx, fmt.Sprintf(grammarPrompt, truncateContent(text, 4000)), 2000)
}

func (c *compatible) generate(ctx context.Context, prompt string, maxTokens int) (string, error) {
	return chatCompletion(ctx, c.base+"/chat/completions", c.key, c.model, prompt, maxTokens, compatHostLabel(c.base))
}

// CompatModels lists the models a server offers at GET {base}/models. It
// returns errNoSuchEndpoint when the server has no model list.
func CompatModels(ctx context.Context, rawURL, key string) ([]string, error) {
	base, err := CheckCompatURL(rawURL)
	if err != nil {
		return nil, err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, base+"/models", nil)
	if err != nil {
		return nil, err
	}
	setBearer(req, key)
	resp, err := httpClient.Do(req)
	if err != nil {
		return nil, fmt.Errorf("%s: %w", compatHostLabel(base), err)
	}
	defer resp.Body.Close()
	raw, _ := io.ReadAll(io.LimitReader(resp.Body, 8<<20))
	switch resp.StatusCode {
	case http.StatusOK:
	case http.StatusUnauthorized, http.StatusForbidden:
		if strings.TrimSpace(key) == "" {
			return nil, fmt.Errorf("%s needs an API key (HTTP %d)", compatHostLabel(base), resp.StatusCode)
		}
		return nil, fmt.Errorf("%s rejected the API key: %s", compatHostLabel(base), openAIErrorBody(resp.StatusCode, raw))
	case http.StatusNotFound:
		return nil, errNoSuchEndpoint
	default:
		return nil, fmt.Errorf("%s: %s", compatHostLabel(base), openAIErrorBody(resp.StatusCode, raw))
	}
	var list struct {
		Data []struct {
			ID string `json:"id"`
		} `json:"data"`
	}
	if err := json.Unmarshal(raw, &list); err != nil {
		return nil, fmt.Errorf("%s: the model list is not OpenAI-style JSON", compatHostLabel(base))
	}
	var out []string
	for _, m := range list.Data {
		if m.ID != "" {
			out = append(out, m.ID)
		}
	}
	return out, nil
}

// validateCompatible checks the address, the key and the model. It reads the
// server's model list; a server without one gets a one-token request instead.
func validateCompatible(ctx context.Context, rawURL, key, model string) error {
	c, err := newCompatible(rawURL, key, model)
	if err != nil {
		if _, urlErr := CheckCompatURL(rawURL); urlErr == nil && strings.TrimSpace(model) == "" {
			// Say which models there are, when the server will tell us.
			if models, listErr := CompatModels(ctx, rawURL, key); listErr == nil && len(models) > 0 {
				return fmt.Errorf("enter a model; the server has %s", modelExamples(models))
			}
		}
		return err
	}
	models, err := CompatModels(ctx, rawURL, key)
	if errors.Is(err, errNoSuchEndpoint) {
		_, err = chatCompletion(ctx, c.base+"/chat/completions", c.key, c.model, "ping", 1, compatHostLabel(c.base))
		return err
	}
	if err != nil {
		return err
	}
	// A single-model server (llama.cpp) runs what it was started with and
	// ignores the name; elsewhere the name must be one the server has.
	if len(models) <= 1 {
		return nil
	}
	for _, m := range models {
		if strings.EqualFold(m, c.model) {
			return nil
		}
	}
	return fmt.Errorf("model %q is not on %s; it has %s", c.model, compatHostLabel(c.base), modelExamples(models))
}

// modelExamples names a few models: "3 models: a, b, c" or "312 models, such as a, b, c".
func modelExamples(models []string) string {
	const show = 5
	if len(models) <= show {
		return fmt.Sprintf("%s: %s", pluralModels(len(models)), strings.Join(models, ", "))
	}
	return fmt.Sprintf("%s, such as %s", pluralModels(len(models)), strings.Join(models[:show], ", "))
}

func pluralModels(n int) string {
	if n == 1 {
		return "1 model"
	}
	return fmt.Sprintf("%d models", n)
}

func setBearer(req *http.Request, key string) {
	if key = strings.TrimSpace(key); key != "" {
		req.Header.Set("Authorization", "Bearer "+key)
	}
}

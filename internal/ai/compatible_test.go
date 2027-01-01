package ai

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/allisonhere/tidemail/internal/config"
)

func TestCheckCompatURL(t *testing.T) {
	ok := map[string]string{
		"https://openrouter.ai/api/v1/":  "https://openrouter.ai/api/v1",
		"http://localhost:20128/v1":      "http://localhost:20128/v1",
		"http://127.0.0.1:8080":          "http://127.0.0.1:8080/v1",
		"http://[::1]:1234/v1":           "http://[::1]:1234/v1",
		"http://gpu.localhost:8000/v1":   "http://gpu.localhost:8000/v1",
		"http://192.168.1.5:8080/v1":     "http://192.168.1.5:8080/v1",
		"http://10.0.0.7:8080":           "http://10.0.0.7:8080/v1",
		"http://[fd00::5]:8080/v1":       "http://[fd00::5]:8080/v1",
		"http://gpu.lan:8080/v1":         "http://gpu.lan:8080/v1",
		" https://proxy.example.com/ ":   "https://proxy.example.com/v1",
		"https://x.example.com/v1?a=b#c": "https://x.example.com/v1",
	}
	for in, want := range ok {
		if got, err := CheckCompatURL(in); err != nil || got != want {
			t.Errorf("CheckCompatURL(%q) = %q, %v; want %q", in, got, err, want)
		}
	}
	for _, bad := range []string{"", "openrouter.ai", "ftp://x.com", "http://8.8.8.8:8080/v1", "http://172.32.0.1/v1", "http://192.168.1.5.example.com/v1", "http://lan/v1", "http://openrouter.ai/api/v1", "https://user:pw@x.com/v1"} {
		if _, err := CheckCompatURL(bad); err == nil {
			t.Errorf("CheckCompatURL(%q) should fail", bad)
		}
	}
	if i := CompatPresetIndex("https://openrouter.ai/api/v1/"); CompatPresets[i].Name != "OpenRouter" {
		t.Errorf("preset for OpenRouter URL = %q", CompatPresets[i].Name)
	}
	if CompatPresetIndex("https://mine.example.com/v1") != 0 {
		t.Error("an unknown URL is Custom")
	}
}

// fakeCompat is an OpenAI-compatible server that wants key (or none when key
// is "") and lists models.
func fakeCompat(t *testing.T, key string, models []string, gotAuth *string) *httptest.Server {
	t.Helper()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		auth := r.Header.Get("Authorization")
		if gotAuth != nil {
			*gotAuth = auth
		}
		if key != "" && auth != "Bearer "+key {
			w.WriteHeader(http.StatusUnauthorized)
			_, _ = w.Write([]byte(`{"error":{"message":"invalid api key"}}`))
			return
		}
		switch r.URL.Path {
		case "/api/v1/models":
			var data []map[string]string
			for _, m := range models {
				data = append(data, map[string]string{"id": m})
			}
			_ = json.NewEncoder(w).Encode(map[string]any{"data": data})
		case "/api/v1/chat/completions":
			var req struct {
				Model string `json:"model"`
			}
			_ = json.NewDecoder(r.Body).Decode(&req)
			_, _ = w.Write([]byte(`{"choices":[{"message":{"content":"summary from ` + req.Model + `"}}]}`))
		default:
			http.NotFound(w, r)
		}
	}))
	t.Cleanup(srv.Close)
	return srv
}

func TestCompatibleSendsTheKeyAndChats(t *testing.T) {
	var auth string
	srv := fakeCompat(t, "sk-or-1", []string{"openai/gpt-4o-mini", "meta/llama-3"}, &auth)
	base := srv.URL + "/api/v1" // httptest is on 127.0.0.1, so http is allowed
	cfg := config.AIConfig{Provider: ProviderCompatible, CompatURL: base, CompatKey: "sk-or-1", CompatModel: "meta/llama-3"}

	s, err := New(cfg)
	if err != nil {
		t.Fatal(err)
	}
	out, err := s.Summarize(context.Background(), "t", "body")
	if err != nil || out != "summary from meta/llama-3" || auth != "Bearer sk-or-1" {
		t.Fatalf("Summarize = %q, %v; auth %q", out, err, auth)
	}
	if err := ValidateCredentials(context.Background(), cfg); err != nil {
		t.Fatalf("validate: %v", err)
	}

	bad := cfg
	bad.CompatKey = "wrong"
	if err := ValidateCredentials(context.Background(), bad); err == nil || !strings.Contains(err.Error(), "rejected the API key") || strings.Contains(err.Error(), "wrong") {
		t.Fatalf("bad key error = %v (must not echo the key)", err)
	}
	none := cfg
	none.CompatKey = ""
	if err := ValidateCredentials(context.Background(), none); err == nil || !strings.Contains(err.Error(), "needs an API key") {
		t.Fatalf("missing key error = %v", err)
	}
	missing := cfg
	missing.CompatModel = "nope"
	if err := ValidateCredentials(context.Background(), missing); err == nil || !strings.Contains(err.Error(), "2 models: openai/gpt-4o-mini, meta/llama-3") {
		t.Fatalf("unknown model error = %v", err)
	}
	empty := cfg
	empty.CompatModel = ""
	if err := ValidateCredentials(context.Background(), empty); err == nil || !strings.Contains(err.Error(), "enter a model") {
		t.Fatalf("empty model error = %v", err)
	}
}

func TestCompatibleWithoutKeyOrModelList(t *testing.T) {
	var auth string
	srv := fakeCompat(t, "", []string{"only-model"}, &auth)
	cfg := config.AIConfig{Provider: ProviderCompatible, CompatURL: srv.URL + "/api/v1", CompatModel: "anything"}
	if err := ValidateCredentials(context.Background(), cfg); err != nil {
		t.Fatalf("a single-model server takes any name: %v", err)
	}
	if auth != "" {
		t.Fatalf("no key means no Authorization header, got %q", auth)
	}

	// No /models at all: a one-token request checks it instead.
	chatOnly := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/v1/chat/completions" {
			http.NotFound(w, r)
			return
		}
		_, _ = w.Write([]byte(`{"choices":[{"message":{"content":"p"}}]}`))
	}))
	defer chatOnly.Close()
	cfg = config.AIConfig{Provider: ProviderCompatible, CompatURL: chatOnly.URL, CompatModel: "m"}
	if err := ValidateCredentials(context.Background(), cfg); err != nil {
		t.Fatalf("chat-only server: %v", err)
	}
}

func TestCompatibleRefusesPlainHTTPToARemoteHost(t *testing.T) {
	if _, err := New(config.AIConfig{Provider: ProviderCompatible, CompatURL: "http://openrouter.ai/api/v1", CompatKey: "k", CompatModel: "m"}); err == nil || !strings.Contains(err.Error(), "https") {
		t.Fatalf("New = %v; want an https error", err)
	}
}

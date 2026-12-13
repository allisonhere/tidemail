package ai

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

// ollamaServer imitates Ollama: installed models, one loaded, /api/generate.
func ollamaServer(t *testing.T, installed []string, loaded string) *httptest.Server {
	t.Helper()
	names := func(list []string) []map[string]string {
		out := []map[string]string{}
		for _, n := range list {
			out = append(out, map[string]string{"name": n})
		}
		return out
	}
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/api/tags":
			_ = json.NewEncoder(w).Encode(map[string]any{"models": names(installed)})
		case "/api/ps":
			var l []string
			if loaded != "" {
				l = []string{loaded}
			}
			_ = json.NewEncoder(w).Encode(map[string]any{"models": names(l)})
		case "/api/generate":
			_ = json.NewEncoder(w).Encode(map[string]any{"response": "from ollama"})
		default:
			http.NotFound(w, r)
		}
	}))
	t.Cleanup(srv.Close)
	return srv
}

// llamaCppServer imitates llama.cpp's llama-server: the OpenAI-compatible API
// only, and 404 for Ollama's routes.
func llamaCppServer(t *testing.T, models []string, gotModel *string) *httptest.Server {
	t.Helper()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/v1/models":
			data := []map[string]string{}
			for _, m := range models {
				data = append(data, map[string]string{"id": m})
			}
			_ = json.NewEncoder(w).Encode(map[string]any{"object": "list", "data": data})
		case "/v1/chat/completions":
			var req struct {
				Model string `json:"model"`
			}
			_ = json.NewDecoder(r.Body).Decode(&req)
			if gotModel != nil {
				*gotModel = req.Model
			}
			_ = json.NewEncoder(w).Encode(map[string]any{
				"choices": []map[string]any{{"message": map[string]string{"role": "assistant", "content": "from llama.cpp"}}},
			})
		default:
			w.WriteHeader(http.StatusNotFound)
			_, _ = w.Write([]byte(`{"error":{"code":404,"message":"File Not Found","type":"not_found_error"}}`))
		}
	}))
	t.Cleanup(srv.Close)
	return srv
}

func TestDiscoverLocalOllama(t *testing.T) {
	srv := ollamaServer(t, []string{"llama3.2:latest", "qwen3:8b"}, "qwen3:8b")
	got, err := DiscoverLocal(context.Background(), srv.URL+"/")
	if err != nil {
		t.Fatal(err)
	}
	if got.Kind != LocalKindOllama || got.URL != srv.URL || strings.Join(got.Models, ",") != "llama3.2:latest,qwen3:8b" || got.Loaded != "qwen3:8b" {
		t.Fatalf("got %+v", got)
	}
}

func TestDiscoverLocalOllamaWithNothingPulled(t *testing.T) {
	srv := ollamaServer(t, nil, "")
	got, err := DiscoverLocal(context.Background(), srv.URL)
	if err != nil || got.Kind != LocalKindOllama || len(got.Models) != 0 {
		t.Fatalf("an Ollama with no models is still Ollama: %+v, %v", got, err)
	}
}

func TestDiscoverLocalOpenAICompatible(t *testing.T) {
	srv := llamaCppServer(t, []string{"qwen2.5-7b-instruct-q4_k_m.gguf"}, nil)
	got, err := DiscoverLocal(context.Background(), srv.URL)
	if err != nil {
		t.Fatal(err)
	}
	if got.Kind != LocalKindOpenAI || len(got.Models) != 1 || got.Loaded != "qwen2.5-7b-instruct-q4_k_m.gguf" {
		t.Fatalf("got %+v", got)
	}
}

func TestDiscoverLocalTriesTheDefaultPorts(t *testing.T) {
	srv := llamaCppServer(t, []string{"m.gguf"}, nil)
	old := localDefaultURLs
	localDefaultURLs = []string{"http://127.0.0.1:1", srv.URL}
	defer func() { localDefaultURLs = old }()

	got, err := DiscoverLocal(context.Background(), "")
	if err != nil || got.URL != srv.URL {
		t.Fatalf("expected the second default to be found, got %+v, %v", got, err)
	}

	localDefaultURLs = []string{"http://127.0.0.1:1"}
	if _, err := DiscoverLocal(context.Background(), ""); err == nil {
		t.Fatal("expected an error when nothing is listening")
	}
}

func TestLocalServerMatchesWithOrWithoutLatestTag(t *testing.T) {
	srv := LocalServer{Models: []string{"llama3.2:latest", "qwen3:8b"}}
	for model, want := range map[string]bool{
		"llama3.2": true, "llama3.2:latest": true, "qwen3:8b": true,
		"qwen3": false, "llama3.2:1b": false, "": false,
	} {
		if got := srv.Has(model); got != want {
			t.Errorf("Has(%q) = %v, want %v", model, got, want)
		}
	}
}

// Test connection used to compare names exactly, so "llama3.2" failed against
// the "llama3.2:latest" that Ollama lists.
func TestValidateOllamaAcceptsImplicitLatestTag(t *testing.T) {
	srv := ollamaServer(t, []string{"llama3.2:latest"}, "")
	if err := validateOllama(context.Background(), srv.URL, "llama3.2"); err != nil {
		t.Fatal(err)
	}
	err := validateOllama(context.Background(), srv.URL, "qwen3:8b")
	if err == nil || !strings.Contains(err.Error(), "llama3.2:latest") {
		t.Fatalf("a missing model should list what the server has, got %v", err)
	}
}

func TestValidateOllamaAcceptsALlamaCppServer(t *testing.T) {
	srv := llamaCppServer(t, []string{"m.gguf"}, nil)
	if err := validateOllama(context.Background(), srv.URL, "anything"); err != nil {
		t.Fatalf("a single-model server ignores the model name: %v", err)
	}
}

func TestLocalProviderFallsBackToOpenAICompatibleAPI(t *testing.T) {
	var gotModel string
	srv := llamaCppServer(t, []string{"m.gguf"}, &gotModel)
	o := &ollama{url: srv.URL + "/", model: "m.gguf"}
	for i := 0; i < 2; i++ { // the second call skips /api/generate
		got, err := o.Summarize(context.Background(), "T", "C")
		if err != nil || got != "from llama.cpp" {
			t.Fatalf("call %d: got %q, %v", i, got, err)
		}
	}
	if gotModel != "m.gguf" {
		t.Fatalf("model sent = %q", gotModel)
	}
	if !o.openAICompat.Load() {
		t.Fatal("the provider should remember the server is OpenAI-compatible")
	}
}

// Ollama answers 404 with its own error for a model it doesn't have. That
// must be shown, not taken for a missing endpoint.
func TestOllamaMissingModelIsNotAMissingEndpoint(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusNotFound)
		_, _ = w.Write([]byte(`{"error":"model 'nope' not found"}`))
	}))
	defer srv.Close()
	o := &ollama{url: srv.URL, model: "nope"}
	_, err := o.Complete(context.Background(), "hi")
	if err == nil || !strings.Contains(err.Error(), "model 'nope' not found") || o.openAICompat.Load() {
		t.Fatalf("got %v (compat=%v)", err, o.openAICompat.Load())
	}
}

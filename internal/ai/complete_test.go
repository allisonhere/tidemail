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

func TestOpenAIComplete_OK(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var reqBody map[string]any
		json.NewDecoder(r.Body).Decode(&reqBody)
		msgs, _ := reqBody["messages"].([]any)
		if len(msgs) == 0 {
			t.Fatalf("expected a user message in request")
		}
		w.WriteHeader(http.StatusOK)
		json.NewEncoder(w).Encode(map[string]any{
			"choices": []map[string]any{
				{"message": map[string]string{"content": `{"match":"all"}`}},
			},
		})
	}))
	defer srv.Close()

	old := openAIChatURL
	openAIChatURL = srv.URL
	defer func() { openAIChatURL = old }()

	o := &openAI{key: "sk-test"}
	got, err := o.Complete(context.Background(), "make a filter")
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(got, "match") {
		t.Fatalf("unexpected completion: %q", got)
	}
}

func TestOpenAIBaseURLRoutesRequestsAndRejectsBadOnes(t *testing.T) {
	var paths []string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		paths = append(paths, r.Method+" "+r.URL.Path)
		if r.Header.Get("Authorization") != "Bearer sk-test" {
			t.Errorf("the key must go to the configured server")
		}
		if r.URL.Path == "/gw/v1/models" {
			_, _ = w.Write([]byte(`{"data":[]}`))
			return
		}
		_ = json.NewEncoder(w).Encode(map[string]any{"choices": []map[string]any{{"message": map[string]string{"content": "hi"}}}})
	}))
	defer srv.Close()

	cfg := config.AIConfig{Provider: "openai", OpenAIKey: "sk-test", OpenAIBaseURL: srv.URL + "/gw/"}
	s, err := New(cfg)
	if err != nil {
		t.Fatal(err)
	}
	if out, err := s.Complete(context.Background(), "x"); err != nil || out != "hi" {
		t.Fatalf("complete: %q %v", out, err)
	}
	if out, err := s.CheckGrammar(context.Background(), "x"); err != nil || out != "hi" {
		t.Fatalf("grammar: %q %v", out, err)
	}
	if err := ValidateCredentials(context.Background(), cfg); err != nil {
		t.Fatalf("validate: %v", err)
	}
	if strings.Join(paths, ",") != "POST /gw/v1/chat/completions,POST /gw/v1/chat/completions,GET /gw/v1/models" {
		t.Fatalf("paths: %v", paths)
	}

	// A bad URL is an error, never a silent fallback that sends the key to OpenAI.
	for _, bad := range []string{"localhost:8080", "ftp://x", "http://u:p@x"} {
		cfg := config.AIConfig{Provider: "openai", OpenAIKey: "sk-test", OpenAIBaseURL: bad}
		if _, err := New(cfg); err == nil {
			t.Errorf("New accepted %q", bad)
		}
		if err := ValidateCredentials(context.Background(), cfg); err == nil || !strings.Contains(err.Error(), "openai_base_url") {
			t.Errorf("ValidateCredentials(%q) = %v", bad, err)
		}
	}
	// Unset keeps the documented default endpoints.
	d, _ := New(config.AIConfig{Provider: "openai", OpenAIKey: "k"})
	if o := d.(*openAI); o.endpoint() != "https://api.openai.com/v1/chat/completions" {
		t.Fatalf("default endpoint %q", o.endpoint())
	}
}

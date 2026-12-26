package ai

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

const secretKey = "AIzaSECRET"

func TestValidateGeminiErrorHidesKey(t *testing.T) {
	old := geminiListModelsURL
	geminiListModelsURL = "http://127.0.0.1:1"
	defer func() { geminiListModelsURL = old }()
	err := validateGemini(context.Background(), secretKey)
	if err == nil {
		t.Fatal("expected a connection error")
	}
	if strings.Contains(err.Error(), secretKey) {
		t.Fatalf("the key is in the error: %v", err)
	}
}

// Go keeps x-api-key and x-goog-api-key when a redirect changes host.
func TestKeysDoNotFollowRedirectsToAnotherHost(t *testing.T) {
	leaked := false
	other := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { leaked = true }))
	defer other.Close()
	elsewhere := strings.Replace(other.URL, "127.0.0.1", "localhost", 1)
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		http.Redirect(w, r, elsewhere, http.StatusTemporaryRedirect)
	}))
	defer srv.Close()

	oldGemini, oldClaude := geminiListModelsURL, anthropicMessagesURL
	geminiListModelsURL, anthropicMessagesURL = srv.URL, srv.URL
	defer func() { geminiListModelsURL, anthropicMessagesURL = oldGemini, oldClaude }()

	_, summarize := (&gemini{key: secretKey, apiURL: srv.URL}).Summarize(context.Background(), "T", "C")
	for name, err := range map[string]error{
		"gemini test":    validateGemini(context.Background(), secretKey),
		"claude test":    validateClaude(context.Background(), secretKey, ""),
		"gemini summary": summarize,
	} {
		if err == nil || !strings.Contains(err.Error(), "refusing redirect") || strings.Contains(err.Error(), secretKey) {
			t.Errorf("%s: err = %v", name, err)
		}
	}
	if leaked {
		t.Error("another host received the request")
	}
}

func TestRedirectOnTheSameHostIsFollowed(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/moved" {
			http.Redirect(w, r, "/moved", http.StatusTemporaryRedirect)
		}
	}))
	defer srv.Close()
	old := geminiListModelsURL
	geminiListModelsURL = srv.URL
	defer func() { geminiListModelsURL = old }()
	if err := validateGemini(context.Background(), secretKey); err != nil {
		t.Fatal(err)
	}
}

package config

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestEcosystemTableStaysOutOfTheFileUntilUsed(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("XDG_CONFIG_HOME", dir)
	path := filepath.Join(dir, "tidemail", "config.toml")

	if err := Save(DefaultConfig()); err != nil {
		t.Fatal(err)
	}
	b, _ := os.ReadFile(path)
	if strings.Contains(string(b), "ecosystem") || strings.Contains(string(b), "openai_base_url") {
		t.Fatalf("an untouched config must not grow an [ecosystem] table or a base URL:\n%s", b)
	}
	cfg, err := Load()
	if err != nil || !cfg.Ecosystem.CalendarEnabled() || cfg.Ecosystem.Serve {
		t.Fatalf("defaults: %+v %v", cfg.Ecosystem, err)
	}

	cfg.Ecosystem.Serve = true
	if err := Save(cfg); err != nil {
		t.Fatal(err)
	}
	b, _ = os.ReadFile(path)
	if !strings.Contains(string(b), "[ecosystem]") || !strings.Contains(string(b), "serve = true") || strings.Contains(string(b), "calendar =") {
		t.Fatalf("only what was set is written:\n%s", b)
	}
}

func TestEcosystemSettingsParse(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("XDG_CONFIG_HOME", dir)
	path := filepath.Join(dir, "tidemail", "config.toml")
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		t.Fatal(err)
	}
	body := "[ecosystem]\nserve = true\ncalendar = false\ncalendar_command = \"/usr/bin/tidecal\"\nattachments = \"all\"\n"
	if err := os.WriteFile(path, []byte(body), 0o600); err != nil {
		t.Fatal(err)
	}
	cfg, err := Load()
	if err != nil {
		t.Fatal(err)
	}
	e := cfg.Ecosystem
	if !e.Serve || e.CalendarEnabled() || e.CalendarCommand != "/usr/bin/tidecal" || e.Attachments != "all" {
		t.Fatalf("%+v", e)
	}
}

func TestOpenAIBaseURLValidation(t *testing.T) {
	for _, ok := range []string{"", "  ", "https://api.openai.com", "http://localhost:8080", "https://gateway.example.com/openai/", "http://127.0.0.1:11434/v1x"} {
		if err := ValidateOpenAIBaseURL(ok); err != nil {
			t.Errorf("%q rejected: %v", ok, err)
		}
	}
	for _, bad := range []string{"api.openai.com", "ftp://example.com", "file:///etc/passwd", "javascript:alert(1)", "https://", "http://user:pw@example.com",
		"https://example.com?x=1", "https://example.com#frag", "://", "https://exa mple.com", "//example.com"} {
		if err := ValidateOpenAIBaseURL(bad); err == nil {
			t.Errorf("%q accepted", bad)
		}
	}
	for in, want := range map[string]string{
		"": DefaultOpenAIBaseURL, "https://gw.example.com/": "https://gw.example.com", "http://localhost:8080//": "http://localhost:8080",
		"not a url": DefaultOpenAIBaseURL, "ftp://x": DefaultOpenAIBaseURL, // an invalid value never redirects the key
	} {
		if got := (AIConfig{OpenAIBaseURL: in}).OpenAIBase(); got != want {
			t.Errorf("OpenAIBase(%q) = %q, want %q", in, got, want)
		}
	}
}

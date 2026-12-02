package main

import (
	"testing"
	"time"

	"github.com/allisonhere/tidemail/internal/config"
	"github.com/allisonhere/tidemail/internal/db"
)

func TestSeedBuildsReadableSandbox(t *testing.T) {
	dir := t.TempDir()
	// seed redirects the app's config and data paths into the sandbox.
	t.Setenv("XDG_CONFIG_HOME", "")
	t.Setenv("XDG_DATA_HOME", "")
	t.Setenv("HOME", "")
	if err := seed(dir, false); err != nil {
		t.Fatal(err)
	}

	cfg, err := config.Load()
	if err != nil {
		t.Fatalf("load config: %v", err)
	}
	if len(cfg.Accounts) != 2 {
		t.Fatalf("accounts = %d, want 2", len(cfg.Accounts))
	}
	for _, a := range cfg.Accounts {
		if a.IMAPHost != "" {
			t.Fatalf("demo account %q must have no mail server", a.Name)
		}
	}

	database, err := db.Open()
	if err != nil {
		t.Fatal(err)
	}
	defer database.Close()
	accounts, err := database.ListAccounts()
	if err != nil || len(accounts) != 2 {
		t.Fatalf("db accounts = %d, err %v", len(accounts), err)
	}
	total := 0
	for _, a := range accounts {
		boxes, err := database.ListMailboxes(a.ID)
		if err != nil {
			t.Fatal(err)
		}
		for _, b := range boxes {
			msgs, err := database.ListMessages(b.ID)
			if err != nil {
				t.Fatal(err)
			}
			total += len(msgs)
		}
	}
	if want := len(personalMessages()) + len(workMessages()); total != want {
		t.Fatalf("messages = %d, want %d", total, want)
	}
}

func TestSeedSingleBuildsOneAccount(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("XDG_CONFIG_HOME", "")
	t.Setenv("XDG_DATA_HOME", "")
	t.Setenv("HOME", "")
	if err := seed(dir, true); err != nil {
		t.Fatal(err)
	}

	cfg, err := config.Load()
	if err != nil {
		t.Fatalf("load config: %v", err)
	}
	if len(cfg.Accounts) != 1 {
		t.Fatalf("accounts = %d, want 1", len(cfg.Accounts))
	}

	database, err := db.Open()
	if err != nil {
		t.Fatal(err)
	}
	defer database.Close()
	accounts, err := database.ListAccounts()
	if err != nil || len(accounts) != 1 {
		t.Fatalf("db accounts = %d, err %v", len(accounts), err)
	}
}

// The showcase mailbox carries the triage marks the screenshots show, the default
// mailbox carries none, and a fixed -now gives the same message dates every run.
func TestShowcaseSeedMarksTriageAndPinsTheClock(t *testing.T) {
	now := time.Date(2026, 12, 1, 3, 0, 0, 0, time.UTC)
	dir := t.TempDir()
	t.Setenv("XDG_CONFIG_HOME", "")
	t.Setenv("XDG_DATA_HOME", "")
	t.Setenv("HOME", "")
	if err := seedWith(dir, seedOptions{showcase: true, theme: "omarchy-noir", now: now}); err != nil {
		t.Fatal(err)
	}
	cfg, err := config.Load()
	if err != nil {
		t.Fatal(err)
	}
	if cfg.Theme != "omarchy-noir" || cfg.Display.DateFormat != "absolute" {
		t.Fatalf("config theme %q date format %q", cfg.Theme, cfg.Display.DateFormat)
	}
	database, err := db.Open()
	if err != nil {
		t.Fatal(err)
	}
	defer database.Close()

	accounts, _ := database.ListAccounts()
	marked := map[string]map[string]string{}
	for _, a := range accounts {
		boxes, _ := database.ListMailboxes(a.ID)
		for _, b := range boxes {
			msgs, _ := database.ListMessages(b.ID)
			for _, m := range msgs {
				if want := now.Add(-ageOf(m.Subject)); !m.Date.Equal(want) {
					t.Errorf("%q dated %s, want %s", m.Subject, m.Date, want)
				}
				overrides, err := database.GetClassificationOverrides(m.ID)
				if err != nil {
					t.Fatal(err)
				}
				marked[m.Subject] = map[string]string{}
				for k, v := range overrides {
					marked[m.Subject][k] = v.Value
				}
			}
		}
	}
	if got := marked["Q3 planning: your section"]; got[db.ClassificationNeedsReply] != "true" || got[db.ClassificationImportance] != "high" {
		t.Errorf("Q3 planning marks = %v", got)
	}
	if got := marked["Action needed: verify your account"]; got[db.ClassificationUrgency] != "high" || got[db.ClassificationCategory] != "suspicious" {
		t.Errorf("verify-account marks = %v", got)
	}
	if got := marked["Re: Dinner on the 14th"]; len(got) != 0 {
		t.Errorf("an unmarked message has marks %v", got)
	}
}

func ageOf(subject string) time.Duration {
	for _, m := range append(showcasePersonal(), showcaseWork()...) {
		if m.subject == subject {
			return m.ago
		}
	}
	return 0
}

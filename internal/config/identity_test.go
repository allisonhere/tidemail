package config

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

func identityAccount() AccountConfig {
	return AccountConfig{
		ID:                "atlas",
		Name:              "Atlas",
		User:              "james@atlas.example",
		From:              "James <james@atlas.example>",
		Aliases:           "other@atlas.example",
		Signature:         "Atlas sig",
		SignatureHTMLFile: "~/sigs/atlas.html",
		Identities: []IdentityConfig{
			{From: "James <james@ambers.example>", Signature: "Ambers sig", SignatureHTMLFile: "~/sigs/ambers.html"},
			{From: "html-only@ambers.example", SignatureHTMLFile: "~/sigs/html-only.html"},
			{From: "text-only@ambers.example", Signature: "Text only sig"},
			{From: "plain@ambers.example"},
		},
	}
}

func TestForSender(t *testing.T) {
	tests := []struct {
		name     string
		from     string
		wantFrom string
		wantSig  string
		wantHTML string
	}{
		{"empty from keeps the account", "", "James <james@atlas.example>", "Atlas sig", "~/sigs/atlas.html"},
		{"alias uses the account signatures", "other@atlas.example", "other@atlas.example", "Atlas sig", "~/sigs/atlas.html"},
		{"identity with both fields", "James <james@ambers.example>", "James <james@ambers.example>", "Ambers sig", "~/sigs/ambers.html"},
		{"identity with only HTML falls back to the account text", "html-only@ambers.example", "html-only@ambers.example", "Atlas sig", "~/sigs/html-only.html"},
		{"identity with only text falls back to the account HTML", "text-only@ambers.example", "text-only@ambers.example", "Text only sig", "~/sigs/atlas.html"},
		{"identity without signatures uses the account's", "plain@ambers.example", "plain@ambers.example", "Atlas sig", "~/sigs/atlas.html"},
		{"case and display name do not matter", "Someone Else <JAMES@Ambers.Example>", "Someone Else <JAMES@Ambers.Example>", "Ambers sig", "~/sigs/ambers.html"},
		{"unknown address keeps the account signatures", "stranger@example.com", "stranger@example.com", "Atlas sig", "~/sigs/atlas.html"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			account := identityAccount()
			got := account.ForSender(tt.from)
			if got.From != tt.wantFrom || got.Signature != tt.wantSig || got.SignatureHTMLFile != tt.wantHTML {
				t.Fatalf("ForSender(%q) = From %q, Signature %q, HTML %q; want %q, %q, %q",
					tt.from, got.From, got.Signature, got.SignatureHTMLFile, tt.wantFrom, tt.wantSig, tt.wantHTML)
			}
			if !account.Equal(identityAccount()) {
				t.Fatal("ForSender changed the account it was called on")
			}
		})
	}
}

func TestForSenderIgnoresWhitespaceOnlySignatures(t *testing.T) {
	account := AccountConfig{Signature: "Account", SignatureHTMLFile: "account.html", Identities: []IdentityConfig{
		{From: "id@example.com", Signature: "  \n", SignatureHTMLFile: " "},
	}}
	got := account.ForSender("id@example.com")
	if got.Signature != "Account" || got.SignatureHTMLFile != "account.html" {
		t.Fatalf("blank identity fields replaced the account's: %q, %q", got.Signature, got.SignatureHTMLFile)
	}
}

func TestSendingAddresses(t *testing.T) {
	tests := []struct {
		name    string
		account AccountConfig
		want    []string
	}{
		{"nothing configured", AccountConfig{}, nil},
		{"aliases only", AccountConfig{Aliases: `Work <work@example.com>, b@example.com`}, []string{"Work <work@example.com>", "b@example.com"}},
		{"identities only", AccountConfig{Identities: []IdentityConfig{{From: "Ambers <a@ambers.example>"}}}, []string{"Ambers <a@ambers.example>"}},
		{"aliases then identities", AccountConfig{Aliases: "a@example.com", Identities: []IdentityConfig{{From: "b@example.com"}}}, []string{"a@example.com", "b@example.com"}},
		{"duplicates keep the first", AccountConfig{Aliases: "Work <work@example.com>", Identities: []IdentityConfig{{From: "WORK@example.com"}, {From: "x@example.com"}, {From: "X <x@EXAMPLE.com>"}}}, []string{"Work <work@example.com>", "x@example.com"}},
		{"unusable identity is left out", AccountConfig{Identities: []IdentityConfig{{From: "not an address"}, {From: ""}, {From: "a@example.com, b@example.com"}, {From: "ok@example.com"}}}, []string{"ok@example.com"}},
		{"unparseable alias list yields nothing from it", AccountConfig{Aliases: "<<<", Identities: []IdentityConfig{{From: "ok@example.com"}}}, []string{"ok@example.com"}},
		{"quoted display name keeps its quoting", AccountConfig{Identities: []IdentityConfig{{From: `"Griffis, James" <j@example.com>`}}}, []string{`"Griffis, James" <j@example.com>`}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := tt.account.SendingAddresses(); !slices.Equal(got, tt.want) {
				t.Fatalf("SendingAddresses() = %q, want %q", got, tt.want)
			}
		})
	}
}

func TestSplitAddressList(t *testing.T) {
	tests := []struct {
		raw  string
		want []string
	}{
		{"", nil},
		{"  ", nil},
		{"a@example.com", []string{"a@example.com"}},
		{"Work <w@example.com>, b@example.com", []string{"Work <w@example.com>", "b@example.com"}},
		{`"Doe, Jane" <j@example.com>`, []string{`"Doe, Jane" <j@example.com>`}},
		{"not a list <", nil},
	}
	for _, tt := range tests {
		if got := SplitAddressList(tt.raw); !slices.Equal(got, tt.want) {
			t.Errorf("SplitAddressList(%q) = %q, want %q", tt.raw, got, tt.want)
		}
	}
}

func TestIdentityWarnings(t *testing.T) {
	cfg := Config{Accounts: []AccountConfig{
		{Name: "Good", Identities: []IdentityConfig{{From: "ok@example.com"}}},
		{User: "login@example.com", Identities: []IdentityConfig{{From: "ok@example.com"}, {From: "nope"}}},
	}}
	got := IdentityWarnings(cfg)
	if len(got) != 1 || !strings.Contains(got[0], `"login@example.com" identity 2`) || !strings.Contains(got[0], `"nope"`) {
		t.Fatalf("IdentityWarnings = %q", got)
	}
}

func TestAccountConfigEqual(t *testing.T) {
	base := identityAccount()
	changedIdentity := identityAccount()
	changedIdentity.Identities[1].Signature = "new"
	changedField := identityAccount()
	changedField.IMAPHost = "imap.example.com"
	noIdentities := identityAccount()
	noIdentities.Identities = nil

	if !base.Equal(identityAccount()) {
		t.Fatal("identical accounts compare unequal")
	}
	for name, other := range map[string]AccountConfig{"identity": changedIdentity, "field": changedField, "no identities": noIdentities} {
		if base.Equal(other) {
			t.Errorf("accounts differing in %s compare equal", name)
		}
	}
}

func TestSaveLoadRoundTripsIdentities(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("XDG_CONFIG_HOME", dir)

	cfg := DefaultConfig()
	cfg.Accounts = []AccountConfig{identityAccount()}
	if err := Save(cfg); err != nil {
		t.Fatalf("Save: %v", err)
	}
	raw, err := os.ReadFile(filepath.Join(dir, "tidemail", "config.toml"))
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(raw), "[[account.identity]]") {
		t.Fatalf("saved config has no [[account.identity]] table:\n%s", raw)
	}
	loaded, err := Load()
	if err != nil {
		t.Fatalf("Load: %v", err)
	}
	if len(loaded.Accounts) != 1 || !slices.Equal(loaded.Accounts[0].Identities, identityAccount().Identities) {
		t.Fatalf("identities after round trip = %#v", loaded.Accounts)
	}
}

func TestLoadReadsHandWrittenIdentities(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("XDG_CONFIG_HOME", dir)
	path := filepath.Join(dir, "tidemail", "config.toml")
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		t.Fatal(err)
	}
	const text = `
[[account]]
id = "atlas"
name = "Atlas"
user = "james@atlas.example"
from = "James <james@atlas.example>"
signature = "Atlas"

[[account.identity]]
from = "James <james@ambers.example>"
signature = """James
Ambers"""
signature_html_file = "~/sigs/ambers.html"

[[account.identity]]
from = "broken"
`
	if err := os.WriteFile(path, []byte(text), 0o600); err != nil {
		t.Fatal(err)
	}
	loaded, err := Load()
	if err != nil {
		t.Fatalf("a bad identity must not stop the config loading: %v", err)
	}
	account := loaded.Accounts[0]
	if len(account.Identities) != 2 {
		t.Fatalf("identities = %#v", account.Identities)
	}
	if got := account.SendingAddresses(); !slices.Equal(got, []string{"James <james@ambers.example>"}) {
		t.Fatalf("SendingAddresses() = %q", got)
	}
	if got := account.ForSender("james@ambers.example"); got.Signature != "James\nAmbers" || got.SignatureHTMLFile != "~/sigs/ambers.html" {
		t.Fatalf("ForSender = %q, %q", got.Signature, got.SignatureHTMLFile)
	}
	if len(IdentityWarnings(loaded)) != 1 {
		t.Fatalf("IdentityWarnings = %q", IdentityWarnings(loaded))
	}
}

package config

import (
	"os"
	"path/filepath"
	"slices"
	"testing"
)

func TestKeysSaveAndLoad(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("XDG_CONFIG_HOME", dir)
	cfg := DefaultConfig()
	cfg.Keys = KeyOverrides{"AttachFile": {"ctrl+o", "f4"}, "Move": {}}
	if err := Save(cfg); err != nil {
		t.Fatal(err)
	}
	got, err := Load()
	if err != nil {
		t.Fatal(err)
	}
	if move, ok := got.Keys["Move"]; !slices.Equal(got.Keys["AttachFile"], KeyList{"ctrl+o", "f4"}) || !ok || len(move) != 0 {
		t.Fatalf("keys = %v", got.Keys)
	}
	path := filepath.Join(dir, "tidemail", "config.toml")
	if err := os.WriteFile(path, []byte("[keys]\nArchive = \"f4\"\nMove = [\"f5\"]\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	if got, err = Load(); err != nil || !slices.Equal(got.Keys["Archive"], KeyList{"f4"}) || !slices.Equal(got.Keys["Move"], KeyList{"f5"}) {
		t.Fatalf("one key as a string: %v, %v", got.Keys, err)
	}
	if err := os.WriteFile(path, []byte("[keys]\nArchive = 4\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err = Load(); err == nil {
		t.Fatal("a number is not a key")
	}
}

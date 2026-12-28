package main

import (
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// Anything fetched from the main branch can be changed by whoever can push to
// it, and no release signature covers it. The installer and the icon ship with
// each release instead, so nothing users are told to fetch or run, and nothing
// the installer or updater fetches, may point at main.
func TestNothingFetchesFromTheMainBranch(t *testing.T) {
	const mainURL = "raw.githubusercontent.com/allisonhere/tidemail/main/"
	files := []string{"README.md", "install.sh", "internal/update/update.go"}
	for _, root := range []string{"docs", "internal/ui/guides"} {
		err := filepath.WalkDir(root, func(path string, d fs.DirEntry, err error) error {
			if err == nil && !d.IsDir() && strings.HasSuffix(path, ".md") {
				files = append(files, path)
			}
			return err
		})
		if err != nil {
			t.Fatal(err)
		}
	}
	for _, path := range files {
		data, err := os.ReadFile(path)
		if err != nil {
			t.Fatal(err)
		}
		for i, line := range strings.Split(string(data), "\n") {
			if strings.Contains(line, mainURL) {
				t.Errorf("%s:%d fetches from main: %s", path, i+1, strings.TrimSpace(line))
			}
		}
	}
}

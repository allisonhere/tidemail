package main

import (
	"os"
	"testing"

	"github.com/allisonhere/tidemail/internal/themefile"
)

// The documented example theme must stay a valid theme file.
func TestExampleThemeIsValid(t *testing.T) {
	data, err := os.ReadFile("../../themes/ocean.toml")
	if err != nil {
		t.Fatal(err)
	}
	spec, err := themefile.Parse("ocean", data)
	if err != nil {
		t.Fatal(err)
	}
	if spec.Label != "Ocean" {
		t.Fatalf("label = %q", spec.Label)
	}
}

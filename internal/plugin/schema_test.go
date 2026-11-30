package plugin

import (
	"encoding/json"
	"os"
	"path/filepath"
	"testing"
)

// The published examples are real: every one parses with the same parser the
// app uses.
func TestPublishedScreenExamplesParse(t *testing.T) {
	files, err := filepath.Glob(filepath.Join(docsDir, "examples", "ui-screen", "*.json"))
	if err != nil || len(files) < 4 {
		t.Fatalf("examples = %v, %v", files, err)
	}
	for _, f := range files {
		data, err := os.ReadFile(f)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := ParseScreenResponse(json.RawMessage(data)); err != nil {
			t.Errorf("%s: %v", filepath.Base(f), err)
		}
	}
}

// The schema's numbers are the implementation's numbers.
func TestScreenSchemaLimitsMatchTheCode(t *testing.T) {
	data, err := os.ReadFile(filepath.Join(docsDir, "schema", "ui-screen.schema.json"))
	if err != nil {
		t.Fatal(err)
	}
	var schema map[string]any
	if err := json.Unmarshal(data, &schema); err != nil {
		t.Fatalf("schema is not JSON: %v", err)
	}
	defs := schema["$defs"].(map[string]any)
	num := func(path ...string) int {
		t.Helper()
		var cur any = defs
		for _, p := range path {
			m, ok := cur.(map[string]any)
			if !ok {
				t.Fatalf("schema path %v breaks at %q", path, p)
			}
			cur = m[p]
		}
		f, ok := cur.(float64)
		if !ok {
			t.Fatalf("schema path %v is not a number: %v", path, cur)
		}
		return int(f)
	}
	for _, c := range []struct {
		name string
		got  int
		want int
	}{
		{"screen title", num("screen", "properties", "title", "maxLength"), MaxScreenTitleLen},
		{"screen actions", num("screen", "properties", "actions", "maxItems"), MaxScreenActions},
		{"list items", num("list", "properties", "items", "maxItems"), MaxScreenItems},
		{"list pages", num("list", "properties", "page", "properties", "total", "maximum"), MaxScreenPages},
		{"item id bytes", num("item", "properties", "id", "maxLength"), MaxScreenItemIDBytes},
		{"item label", num("item", "properties", "label", "maxLength"), MaxScreenItemLabelLen},
		{"item detail", num("item", "properties", "detail", "maxLength"), MaxScreenDetailLen},
		{"list label", num("list", "properties", "label", "maxLength"), MaxScreenListLabelLen},
		{"list empty", num("list", "properties", "empty", "maxLength"), MaxScreenEmptyLen},
		{"form fields", num("form", "properties", "fields", "maxItems"), MaxScreenFields},
		{"field label", num("field", "properties", "label", "maxLength"), MaxScreenFieldLabelLen},
		{"field max", num("field", "properties", "max", "maximum"), MaxScreenTextValueLen},
		{"placeholder", num("field", "properties", "placeholder", "maxLength"), MaxScreenPlaceholderLen},
		{"min options", num("field", "properties", "options", "minItems"), MinScreenOptions},
		{"max options", num("field", "properties", "options", "maxItems"), MaxScreenOptions},
		{"option label", num("option", "properties", "label", "maxLength"), MaxScreenOptionLabelLen},
		{"action label", num("action", "properties", "label", "maxLength"), MaxScreenActionLabelLen},
		{"disabled reason", num("action", "properties", "disabled_reason", "maxLength"), MaxScreenReasonLen},
		{"confirm title", num("confirmation", "properties", "title", "maxLength"), MaxScreenConfirmTitle},
		{"confirm text", num("confirmation", "properties", "text", "maxLength"), MaxScreenConfirmText},
		{"message", num("message", "properties", "text", "maxLength"), MaxScreenMessageLen},
		{"preview label", num("preview", "properties", "label", "maxLength"), MaxScreenPreviewLabel},
	} {
		if c.got != c.want {
			t.Errorf("schema %s = %d, code has %d", c.name, c.got, c.want)
		}
	}
}

package themefile

import (
	"strings"
	"testing"
)

const validFile = `label = "Ocean"
background = "#0B1D2A"
foreground = "#d7e3ee"
accent = "#4fb3d9"
`

func TestParseValid(t *testing.T) {
	spec, err := Parse("ocean", []byte(validFile))
	if err != nil {
		t.Fatal(err)
	}
	want := Spec{Name: "ocean", Label: "Ocean", Background: "#0b1d2a", Foreground: "#d7e3ee", Accent: "#4fb3d9"}
	if spec != want {
		t.Fatalf("got %+v, want %+v", spec, want)
	}

	full := validFile + "muted = \"#819AA9\"\nselection = \"#244454\"\nsurface = \"#142d3b\"\nunread = \"#82c9aa\"\n"
	spec, err = Parse("ocean", []byte(full))
	if err != nil {
		t.Fatal(err)
	}
	if spec.Muted != "#819aa9" || spec.Selection != "#244454" || spec.Surface != "#142d3b" || spec.Unread != "#82c9aa" {
		t.Fatalf("optional colors not parsed: %+v", spec)
	}
}

func TestParseLabelDefaultsToName(t *testing.T) {
	spec, err := Parse("sea-glass", []byte("background = \"#000000\"\nforeground = \"#ffffff\"\naccent = \"#112233\"\n"))
	if err != nil {
		t.Fatal(err)
	}
	if spec.Label != "sea-glass" {
		t.Fatalf("label %q, want the name", spec.Label)
	}
}

func TestParseRejects(t *testing.T) {
	const base = "background = \"#000000\"\nforeground = \"#ffffff\"\naccent = \"#112233\"\n"
	repl := func(old, new string) string { return strings.Replace(base, old, new, 1) }
	tests := []struct {
		name  string
		stem  string
		data  string
		want  string // substring of the error
		leaks string // must NOT appear in the error
	}{
		{"escape in color", "x", repl(`"#000000"`, "\"red\\u0007\\u001b]52;c;AAAA\\u0007\""), "background must be #rrggbb", "AAAA"},
		{"raw escape byte", "x", "background = \"\x1b[31m\"\n", "control or formatting", "31m"},
		{"bad hex digit", "x", repl("#112233", "#12345g"), "accent must be #rrggbb", "12345g"},
		{"trailing newline in value", "x", repl(`"#112233"`, `"#aabbcc\n"`), "accent must be #rrggbb", "aabbcc"},
		{"short hex", "x", repl("#112233", "#fff"), "accent must be #rrggbb", ""},
		{"no hash", "x", repl("#112233", "112233"), "accent must be #rrggbb", ""},
		{"unknown key", "x", base + "bg = \"#000000\"\n", `unknown keys: "bg"`, ""},
		{"unknown table", "x", base + "[extra]\nk = 1\n", "unknown keys", ""},
		{"duplicate key", "x", base + "accent = \"#445566\"\n", "invalid TOML", "445566"},
		{"missing foreground", "x", "background = \"#000000\"\naccent = \"#112233\"\n", "foreground is required", ""},
		{"empty required", "x", repl(`"#ffffff"`, `""`), "foreground is required", ""},
		{"empty optional", "x", base + "muted = \"\"\n", "muted must be #rrggbb", ""},
		{"empty label", "x", base + "label = \"\"\n", "label is blank", ""},
		{"blank label", "x", base + "label = \"   \"\n", "label is blank", ""},
		{"label with escape", "x", base + "label = \"a\\u001b[31mb\"\n", "label contains control", "31m"},
		{"label with bidi override", "x", base + "label = \"a\\u202eb\"\n", "label contains control", ""},
		{"raw bidi override", "x", base + "# \u202e\n", "control or formatting", ""},
		{"label too long", "x", base + "label = \"" + strings.Repeat("é", 41) + "\"\n", "label is longer than 40", ""},
		{"wrong type", "x", "background = 5\n", "invalid TOML", ""},
		{"not toml", "x", "this is not toml", "invalid TOML", "this is not"},
		{"invalid utf8", "x", base + "# \xff\xfe\n", "not valid UTF-8", ""},
		{"nul byte", "x", base + "# a\x00b\n", "control or formatting", ""},
		{"bom", "x", "\ufeff" + base, "control or formatting", ""},
		{"too large", "x", base + "#" + strings.Repeat("a", MaxFileBytes), "larger than 4096", ""},
		{"stem uppercase", "Ocean", base, "file name must be", ""},
		{"stem traversal", "../x", base, "file name must be", ""},
		{"stem leading dash", "-x", base, "file name must be", ""},
		{"stem too long", strings.Repeat("a", 41), base, "file name must be", ""},
		{"stem empty", "", base, "file name must be", ""},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			_, err := Parse(tt.stem, []byte(tt.data))
			if err == nil {
				t.Fatal("expected an error")
			}
			if !strings.Contains(err.Error(), tt.want) {
				t.Fatalf("error %q does not contain %q", err, tt.want)
			}
			if tt.leaks != "" && strings.Contains(err.Error(), tt.leaks) {
				t.Fatalf("error %q repeats file content %q", err, tt.leaks)
			}
			for _, r := range err.Error() {
				if r < ' ' {
					t.Fatalf("error contains a control character: %q", err)
				}
			}
		})
	}
}

func TestParseLimits(t *testing.T) {
	const base = "background = \"#000000\"\nforeground = \"#ffffff\"\naccent = \"#112233\"\n"
	if _, err := Parse("x", []byte(base+"label = \""+strings.Repeat("é", 40)+"\"\n")); err != nil {
		t.Fatalf("a 40-rune label must pass: %v", err)
	}
	pad := strings.Repeat("#", MaxFileBytes-len(base)-1) + "\n"
	if data := base + pad; len(data) != MaxFileBytes {
		t.Fatalf("test data is %d bytes", len(data))
	} else if _, err := Parse(strings.Repeat("a", 40), []byte(data)); err != nil {
		t.Fatalf("a file of exactly %d bytes and a 40-character stem must pass: %v", MaxFileBytes, err)
	}
}

func TestMarshalRoundTrip(t *testing.T) {
	in := Spec{
		Name: "ocean", Label: `Ocean "deep" \ blue é`,
		Background: "#0B1D2A", Foreground: "#D7E3EE", Accent: "#4FB3D9",
		Muted: "#819aa9", Unread: "#82c9aa",
	}
	data, err := Marshal(in)
	if err != nil {
		t.Fatal(err)
	}
	if strings.ContainsAny(string(data), "ABCDEF") && strings.Contains(string(data), "#0B") {
		t.Fatalf("marshal did not lower-case colors:\n%s", data)
	}
	got, err := Parse("ocean", data)
	if err != nil {
		t.Fatalf("canonical output does not parse: %v\n%s", err, data)
	}
	want := in
	want.Background, want.Foreground, want.Accent = "#0b1d2a", "#d7e3ee", "#4fb3d9"
	if got != want {
		t.Fatalf("round trip changed the spec:\n got %+v\nwant %+v", got, want)
	}
	again, err := Marshal(got)
	if err != nil || string(again) != string(data) {
		t.Fatalf("marshal is not canonical: %v\n%s\nvs\n%s", err, data, again)
	}
}

func TestMarshalRejectsInvalid(t *testing.T) {
	good := Spec{Name: "x", Background: "#000000", Foreground: "#ffffff", Accent: "#112233"}
	for name, mutate := range map[string]func(*Spec){
		"bad name":     func(s *Spec) { s.Name = "../x" },
		"bad color":    func(s *Spec) { s.Accent = "red\x07" },
		"missing":      func(s *Spec) { s.Background = "" },
		"escape label": func(s *Spec) { s.Label = "\x1b[31m" },
		"bad optional": func(s *Spec) { s.Muted = "nope" },
	} {
		s := good
		mutate(&s)
		if data, err := Marshal(s); err == nil {
			t.Errorf("%s: marshal accepted an invalid spec: %q", name, data)
		}
	}
	if _, err := Marshal(good); err != nil {
		t.Fatalf("good spec rejected: %v", err)
	}
}

func TestValidatePaletteIgnoresName(t *testing.T) {
	if err := ValidatePalette(Spec{Background: "#000000", Foreground: "#ffffff", Accent: "#112233"}); err != nil {
		t.Fatal(err)
	}
	if err := ValidateSpec(Spec{Background: "#000000", Foreground: "#ffffff", Accent: "#112233"}); err == nil {
		t.Fatal("ValidateSpec must require a name")
	}
}

func FuzzParse(f *testing.F) {
	f.Add("ocean", validFile)
	f.Add("x", "background = \"#000000\"\nforeground = \"#ffffff\"\naccent = \"#112233\"\nmuted = \"\"\n")
	f.Add("x", "label = \"\\u001b\"\n")
	f.Add("../x", "")
	f.Fuzz(func(t *testing.T, name, data string) {
		spec, err := Parse(name, []byte(data))
		if err != nil {
			for _, r := range err.Error() {
				if r < ' ' || r == 0x7f {
					t.Fatalf("error contains a control character: %q", err)
				}
			}
			return
		}
		// Anything accepted must be fully safe to hand to the terminal and
		// must survive a canonical round trip unchanged.
		for _, c := range []string{spec.Background, spec.Foreground, spec.Accent, spec.Muted, spec.Selection, spec.Surface, spec.Unread} {
			if c != "" && !colorPattern.MatchString(c) {
				t.Fatalf("accepted a non-hex color %q", c)
			}
			if c != strings.ToLower(c) {
				t.Fatalf("color %q is not lower-case", c)
			}
		}
		out, err := Marshal(spec)
		if err != nil {
			t.Fatalf("accepted spec does not marshal: %v", err)
		}
		again, err := Parse(name, out)
		if err != nil || again != spec {
			t.Fatalf("round trip changed the spec: %v\n%+v\n%+v", err, spec, again)
		}
	})
}

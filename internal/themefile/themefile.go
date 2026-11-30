// Package themefile reads, validates and writes TideMail's custom theme files:
// small TOML palettes in <config dir>/tidemail/themes/<stem>.toml.
//
// Theme files are untrusted input. A color that reaches the terminal as text
// could carry escape sequences, so every value is validated against a strict
// grammar before it becomes a Spec, and error messages never repeat what the
// file contained. The package does no cryptography and runs nothing; it only
// parses bounded files and, on Unix, performs descriptor-relative file
// operations that never follow symbolic links inside the themes directory.
package themefile

import (
	"errors"
	"fmt"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/BurntSushi/toml"
)

// Limits and names.
const (
	// Ext is the exact, lower-case file extension of a theme file.
	Ext = ".toml"
	// MaxFileBytes caps a theme file; larger files are rejected unread.
	MaxFileBytes = 4096
	// MaxCandidates caps how many theme-looking files one listing processes.
	MaxCandidates = 256
	// MaxScanned caps how many directory entries one listing reads at all, so a
	// directory full of unrelated files cannot make a listing slow.
	MaxScanned = 1024
	// MaxLabelRunes caps a theme label.
	MaxLabelRunes = 40
	// MaxStemLen caps a file stem (and so the theme name).
	MaxStemLen = 40
)

// Errors a caller may test with errors.Is.
var (
	// ErrExists means a create would overwrite an existing theme file.
	ErrExists = errors.New("theme file already exists")
	// ErrConflict means the file is gone, or is not the one the caller read.
	ErrConflict = errors.New("theme file changed since it was read")
	// ErrUnsupported means this platform has no safe file implementation.
	ErrUnsupported = errors.New("custom themes are not supported on this platform")
)

var (
	stemPattern  = regexp.MustCompile(`^[a-z0-9][a-z0-9-]{0,39}$`)
	colorPattern = regexp.MustCompile(`^#[0-9a-fA-F]{6}$`)
)

// Spec is one validated theme. Colors are lower-case "#rrggbb".
type Spec struct {
	// Name is the file stem; the theme's identifier is "user/" + Name.
	Name string
	// Label is the display name; it defaults to Name.
	Label string

	// Background, Foreground and Accent are required.
	Background, Foreground, Accent string
	// Muted, Selection, Surface and Unread are optional; "" means unset.
	Muted, Selection, Surface, Unread string
}

// Identity names one version of one file, taken from fstat. It lets a later
// replace or delete detect that the file was swapped or edited in between.
type Identity struct {
	Dev, Ino uint64
	Size     int64
	ModNS    int64
}

// Entry is a valid theme file together with the identity it was read at.
type Entry struct {
	Spec Spec
	ID   Identity
}

// Problem is one rejected file. Err never contains file contents.
type Problem struct {
	// File is the file name, or the directory for directory-level problems.
	File string
	// Name is the stem when it is a safe theme name (so the file can be
	// deleted), otherwise "".
	Name string
	// ID is the file's identity when it could be determined.
	ID  Identity
	Err error
}

// Error formats the problem. %q escapes any control bytes in a file name.
func (p Problem) Error() string {
	return fmt.Sprintf("theme file %q: %v", p.File, p.Err)
}

// Unwrap returns the underlying error.
func (p Problem) Unwrap() error { return p.Err }

// NormalizePalette validates the label and colors of s (ignoring Name) and
// returns them normalised: the label trimmed and defaulted to Name, the colors
// lower-cased.
func NormalizePalette(s Spec) (Spec, error) { return canonicalPalette(s) }

// ValidateName checks a file stem (a theme name).
func ValidateName(name string) error {
	if !stemPattern.MatchString(name) {
		return fmt.Errorf("file name must be 1-%d characters of a-z, 0-9 or '-', starting with a letter or digit", MaxStemLen)
	}
	return nil
}

// ValidatePalette checks the label and colors of s, ignoring Name. A Label of
// "" means "use the name". Colors may be upper or lower case.
func ValidatePalette(s Spec) error {
	_, err := canonicalPalette(s)
	return err
}

// ValidateSpec checks Name and the palette.
func ValidateSpec(s Spec) error {
	if err := ValidateName(s.Name); err != nil {
		return err
	}
	return ValidatePalette(s)
}

// canonicalPalette validates s's label and colors and returns them normalised:
// label trimmed (defaulting to Name), colors lower-cased.
func canonicalPalette(s Spec) (Spec, error) {
	out := s
	if s.Label == "" {
		out.Label = s.Name
	} else {
		out.Label = strings.TrimSpace(s.Label)
		if out.Label == "" {
			return Spec{}, errors.New("label is blank")
		}
	}
	if out.Label != "" {
		if utf8.RuneCountInString(out.Label) > MaxLabelRunes {
			return Spec{}, fmt.Errorf("label is longer than %d characters", MaxLabelRunes)
		}
		for _, r := range out.Label {
			if !unicode.IsPrint(r) {
				return Spec{}, errors.New("label contains control or non-printing characters")
			}
		}
	}
	for _, c := range []struct {
		key      string
		val      *string
		required bool
	}{
		{"background", &out.Background, true},
		{"foreground", &out.Foreground, true},
		{"accent", &out.Accent, true},
		{"muted", &out.Muted, false},
		{"selection", &out.Selection, false},
		{"surface", &out.Surface, false},
		{"unread", &out.Unread, false},
	} {
		switch {
		case *c.val == "" && c.required:
			return Spec{}, fmt.Errorf("%s is required", c.key)
		case *c.val == "":
		case !colorPattern.MatchString(*c.val):
			return Spec{}, fmt.Errorf("%s must be #rrggbb", c.key)
		default:
			*c.val = strings.ToLower(*c.val)
		}
	}
	return out, nil
}

// fileDoc is the TOML shape of a theme file.
type fileDoc struct {
	Label      string `toml:"label"`
	Background string `toml:"background"`
	Foreground string `toml:"foreground"`
	Accent     string `toml:"accent"`
	Muted      string `toml:"muted"`
	Selection  string `toml:"selection"`
	Surface    string `toml:"surface"`
	Unread     string `toml:"unread"`
}

// Parse validates one theme file. name is the file stem. The first failure is
// returned; no error text includes the offending value.
func Parse(name string, data []byte) (Spec, error) {
	if len(data) > MaxFileBytes {
		return Spec{}, fmt.Errorf("file is larger than %d bytes", MaxFileBytes)
	}
	if !utf8.Valid(data) {
		return Spec{}, errors.New("file is not valid UTF-8")
	}
	for _, r := range string(data) {
		if r == '\n' || r == '\r' || r == '\t' {
			continue
		}
		if unicode.In(r, unicode.Cc, unicode.Cf, unicode.Zl, unicode.Zp) {
			return Spec{}, errors.New("file contains control or formatting characters")
		}
	}
	if err := ValidateName(name); err != nil {
		return Spec{}, err
	}
	var doc fileDoc
	md, err := toml.Decode(string(data), &doc)
	if err != nil {
		// The library's message can quote file content; report a fixed one.
		return Spec{}, errors.New("invalid TOML")
	}
	if undecoded := md.Undecoded(); len(undecoded) > 0 {
		keys := make([]string, len(undecoded))
		for i, k := range undecoded {
			keys[i] = strconv.Quote(k.String())
		}
		sort.Strings(keys)
		return Spec{}, fmt.Errorf("unknown keys: %s", strings.Join(keys, ", "))
	}
	// A key that is present but empty is not the same as an absent one.
	if md.IsDefined("label") && strings.TrimSpace(doc.Label) == "" {
		return Spec{}, errors.New("label is blank")
	}
	for _, c := range []struct {
		key string
		val string
	}{
		{"muted", doc.Muted}, {"selection", doc.Selection}, {"surface", doc.Surface}, {"unread", doc.Unread},
	} {
		if md.IsDefined(c.key) && c.val == "" {
			return Spec{}, fmt.Errorf("%s must be #rrggbb", c.key)
		}
	}
	return canonicalPalette(Spec{
		Name: name, Label: doc.Label,
		Background: doc.Background, Foreground: doc.Foreground, Accent: doc.Accent,
		Muted: doc.Muted, Selection: doc.Selection, Surface: doc.Surface, Unread: doc.Unread,
	})
}

// Marshal returns the canonical TOML for s, or an error when s is invalid.
// Only validated specs are ever written.
func Marshal(s Spec) ([]byte, error) {
	if err := ValidateName(s.Name); err != nil {
		return nil, err
	}
	c, err := canonicalPalette(s)
	if err != nil {
		return nil, err
	}
	var b strings.Builder
	line := func(key, val string) {
		if val != "" {
			b.WriteString(key + " = " + strconv.Quote(val) + "\n")
		}
	}
	// Validated values contain only printable characters, so Go's quoting
	// produces a valid TOML basic string.
	line("label", c.Label)
	line("background", c.Background)
	line("foreground", c.Foreground)
	line("accent", c.Accent)
	line("muted", c.Muted)
	line("selection", c.Selection)
	line("surface", c.Surface)
	line("unread", c.Unread)
	return []byte(b.String()), nil
}

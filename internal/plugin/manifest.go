// Package plugin discovers and runs TideMail plugins.
//
// A plugin is an external executable plus a plugin.toml manifest in its own
// directory. TideMail talks to it with one JSON request on stdin and one JSON
// response on stdout per invocation (see protocol.go). Plugins never receive
// database handles, credentials, or the Bubble Tea model; they only see what a
// request carries. The package does not import internal/ui, so the application
// can own a *Manager without plugins depending on UI code.
//
// Plugins are experimental. The contributor-facing protocol is documented in
// docs/plugins/ (Plugin API v1); docs_test.go keeps those docs in step.
package plugin

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"

	"github.com/BurntSushi/toml"
)

// APIVersion is the plugin protocol version this build of TideMail speaks.
const APIVersion = 1

// ManifestFile is the manifest file name inside each plugin directory.
const ManifestFile = "plugin.toml"

// MaxDescription caps a manifest description.
const MaxDescription = 120

// idPattern keeps plugin IDs short, lowercase, and safe to reuse as keys in
// storage and file names.
var idPattern = regexp.MustCompile(`^[a-z0-9][a-z0-9_-]{0,63}$`)

// ValidateID checks the stable plugin identifier used in manifests and
// plugin directories.
func ValidateID(id string) error {
	if !idPattern.MatchString(id) {
		return fmt.Errorf("plugin id %q must be 1-64 characters of a-z, 0-9, '-' or '_', starting with a letter or digit", id)
	}
	return nil
}

// Manifest describes one plugin, as read from its plugin.toml.
type Manifest struct {
	// ID is the stable identifier TideMail uses for the plugin. It is not a
	// display name.
	ID      string `toml:"id"`
	Name    string `toml:"name"`
	Version string `toml:"version"`
	// API is the protocol version the plugin speaks.
	API int `toml:"api"`
	// Command is the plugin executable, relative to the plugin directory.
	// Description is a short, human sentence shown in the plugin picker and
	// plugin page; Homepage an optional https link shown on the plugin page.
	Description string `toml:"description"`
	Homepage    string `toml:"homepage"`

	Command string `toml:"command"`
	// Timeout is how many seconds message.decode and message.prepare may run
	// (they can wait on a passphrase prompt). Zero means DefaultTimeout.
	Timeout     int         `toml:"timeout"`
	Permissions Permissions `toml:"permissions"`
	// Events lists the automatic events the plugin wants. Declaring one only
	// makes the plugin eligible; the user still has to enable it.
	Events []string `toml:"events"`
	// Capabilities lists optional protocol features, e.g. plugin.test.
	Capabilities []string `toml:"capabilities"`
	// DefaultAction names the launch capability (report.run, ui.screen or
	// ui.terminal) that Enter runs in the plugin list. It is required when more
	// than one is declared and inferred when exactly one is.
	DefaultAction string `toml:"default_action"`
	// ScreenVersion is the declarative screen format the plugin speaks; 0 means
	// the default, 1.
	ScreenVersion int `toml:"screen_version"`
	// TerminalCommand is the program run on the real terminal for ui.terminal,
	// relative to the plugin directory.
	TerminalCommand string `toml:"terminal_command"`
	// Settings declares user settings TideMail renders generically.
	Settings []SettingSpec `toml:"settings"`
}

// EventMessageReceived is sent automatically for newly received mail. It is
// the only automatic event in API v1.
const EventMessageReceived = "message.received"

// knownEvents are the event names a manifest may declare.
var knownEvents = map[string]bool{EventMessageReceived: true}

// WantsEvent reports whether the manifest declares event.
func (m Manifest) WantsEvent(event string) bool {
	for _, e := range m.Events {
		if e == event {
			return true
		}
	}
	return false
}

// ParseManifest decodes and validates manifest TOML. Unknown keys are
// rejected so a typo such as [permisions] cannot silently leave a setting at
// its default.
func ParseManifest(data []byte) (Manifest, error) {
	var m Manifest
	md, err := toml.Decode(string(data), &m)
	if err != nil {
		return Manifest{}, fmt.Errorf("parse manifest: %w", err)
	}
	if undecoded := md.Undecoded(); len(undecoded) > 0 {
		keys := make([]string, len(undecoded))
		for i, k := range undecoded {
			keys[i] = k.String()
		}
		sort.Strings(keys)
		return Manifest{}, fmt.Errorf("manifest has unknown keys: %s", strings.Join(keys, ", "))
	}
	if err := m.Validate(); err != nil {
		return Manifest{}, err
	}
	return m, nil
}

// LoadManifest reads and validates the manifest at path.
func LoadManifest(path string) (Manifest, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return Manifest{}, err
	}
	return ParseManifest(data)
}

// Validate checks the fields TideMail relies on.
func (m Manifest) Validate() error {
	var errs []error
	if m.ID == "" {
		errs = append(errs, errors.New("id is required"))
	} else if err := ValidateID(m.ID); err != nil {
		errs = append(errs, err)
	}
	if strings.TrimSpace(m.Name) == "" {
		errs = append(errs, errors.New("name is required"))
	}
	if m.API != APIVersion {
		errs = append(errs, fmt.Errorf("unsupported api version %d (this TideMail supports %d)", m.API, APIVersion))
	}
	if err := presentationText("description", m.Description, MaxDescription, false); err != nil {
		errs = append(errs, fmt.Errorf("description must be at most %d characters of plain text", MaxDescription))
	}
	if m.Homepage != "" && (!strings.HasPrefix(m.Homepage, "https://") || len(m.Homepage) > 200 || hasHiddenRunes(m.Homepage) || strings.ContainsAny(m.Homepage, " \t")) {
		errs = append(errs, errors.New("homepage must be an https:// URL of at most 200 characters"))
	}
	if err := validateCommand(m.Command); err != nil {
		errs = append(errs, err)
	}
	seenEvents := map[string]bool{}
	for _, e := range m.Events {
		switch {
		case !knownEvents[e]:
			errs = append(errs, fmt.Errorf("unknown event %q (supported: %s)", e, EventMessageReceived))
		case seenEvents[e]:
			errs = append(errs, fmt.Errorf("event %q is listed twice", e))
		}
		seenEvents[e] = true
	}
	if m.Timeout < 0 || m.Timeout > MaxCryptoTimeoutSeconds {
		errs = append(errs, fmt.Errorf("timeout must be between 0 and %d seconds", MaxCryptoTimeoutSeconds))
	}
	errs = append(errs, validateCapabilities(m.Capabilities)...)
	errs = append(errs, m.validateLaunch()...)
	errs = append(errs, validateSettings(m.Settings)...)
	if len(errs) > 0 {
		return fmt.Errorf("invalid manifest: %w", errors.Join(errs...))
	}
	return nil
}

// validateCommand keeps the executable inside the plugin directory. The
// command is a file path, never a shell string, and it is never looked up on
// $PATH.
func validateCommand(command string) error {
	return validateRelativeCommand("command", command)
}

// validateRelativeCommand is validateCommand for any manifest field that names
// an executable.
func validateRelativeCommand(field, command string) error {
	if command == "" {
		return fmt.Errorf("%s is required", field)
	}
	if filepath.IsAbs(command) || !filepath.IsLocal(command) {
		return fmt.Errorf("%s %q must be a relative path inside the plugin directory", field, command)
	}
	return nil
}

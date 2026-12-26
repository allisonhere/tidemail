package ui

import (
	"os"
	"testing"

	tea "github.com/charmbracelet/bubbletea"
)

// memClipboard is an in-memory ripple.Clipboard so no test reaches wl-copy,
// xclip, xsel, pbcopy or the terminal's OSC 52 clipboard.
type memClipboard struct{ text string }

func (c *memClipboard) Read() (string, error)   { return c.text, nil }
func (c *memClipboard) Write(text string) error { c.text = text; return nil }

// TestMain redirects XDG_CONFIG_HOME / XDG_DATA_HOME / HOME to throwaway dirs
// so tests that call config.Save or touch user dirs can never clobber the
// running user's real ~/.config/tidemail/config.toml. -allie
//
// It also turns credential storage off. The system keychain is per-user and
// global — no XDG variable redirects it — so a test config whose account names
// match the real ones would read live passwords out of it (via the legacy
// name-keyed lookup) and write copies back under fresh keys.
func TestMain(m *testing.M) {
	cfgDir, err := os.MkdirTemp("", "tide-ui-xdg-config-*")
	if err != nil {
		panic(err)
	}
	dataDir, err := os.MkdirTemp("", "tide-ui-xdg-data-*")
	if err != nil {
		panic(err)
	}
	cacheDir, err := os.MkdirTemp("", "tide-ui-xdg-cache-*")
	if err != nil {
		panic(err)
	}
	homeDir, err := os.MkdirTemp("", "tide-ui-home-*")
	if err != nil {
		panic(err)
	}
	os.Setenv("XDG_CONFIG_HOME", cfgDir)
	os.Setenv("XDG_DATA_HOME", dataDir)
	os.Setenv("XDG_CACHE_HOME", cacheDir)
	os.Setenv("HOME", homeDir)
	// The downloads folder follows XDG_DOWNLOAD_DIR when it is set.
	os.Unsetenv("XDG_DOWNLOAD_DIR")
	os.Setenv("TIDEMAIL_DISABLE_KEYRING", "1")
	// Force the text-placeholder path for the whole UI suite. Terminal graphics
	// detection is deliberately environment-driven, and the CI/dev terminal may
	// advertise Kitty support; pinning it keeps rendered-output assertions
	// deterministic. Tests for the graphics path construct capabilities
	// directly.
	os.Setenv("TIDEMAIL_IMAGE_PROTOCOL", "none")

	// The system clipboard is global to the user. Every clipboard seam gets an
	// in-memory stand-in so a test run can never overwrite what the developer
	// copied. Tests that assert on clipboard traffic install their own fake
	// and restore this one.
	mem := &memClipboard{}
	editorClipboard = mem
	clipboardCopy = mem.Write
	clipboardWriteCmd = func(text string) tea.Cmd {
		return func() tea.Msg { return ClipboardCopiedMsg{Err: mem.Write(text)} }
	}
	clipboardReadCmd = func() tea.Cmd {
		return func() tea.Msg {
			text, err := mem.Read()
			return ClipboardReadMsg{Text: text, Err: err}
		}
	}

	code := m.Run()

	os.RemoveAll(cfgDir)
	os.RemoveAll(dataDir)
	os.RemoveAll(cacheDir)
	os.RemoveAll(homeDir)
	os.Exit(code)
}

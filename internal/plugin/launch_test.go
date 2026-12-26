package plugin

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

const baseManifest = "id = \"p\"\nname = \"P\"\napi = 1\ncommand = \"run\"\n"

func TestLaunchManifestRules(t *testing.T) {
	cases := []struct {
		name, extra string
		want        string // "" = valid; otherwise a substring of the error
		launch      string // expected DefaultLaunch when valid
	}{
		{"no launch capability", "", "", ""},
		{"report only is inferred", `capabilities = ["report.run"]`, "", CapabilityReport},
		{"screen only is inferred", `capabilities = ["ui.screen"]`, "", CapabilityScreen},
		{"terminal only is inferred", "capabilities = [\"ui.terminal\"]\nterminal_command = \"term\"", "", CapabilityTerminal},
		{"explicit matching default", "capabilities = [\"ui.screen\"]\ndefault_action = \"ui.screen\"", "", CapabilityScreen},
		{"report and screen need a default", `capabilities = ["report.run", "ui.screen"]`, "default_action is required", ""},
		{"report and screen with default", "capabilities = [\"report.run\", \"ui.screen\"]\ndefault_action = \"report.run\"", "", CapabilityReport},
		{"all three with default", "capabilities = [\"report.run\", \"ui.screen\", \"ui.terminal\"]\nterminal_command = \"term\"\ndefault_action = \"ui.terminal\"", "", CapabilityTerminal},
		{"default not declared", "capabilities = [\"report.run\", \"ui.screen\"]\ndefault_action = \"ui.terminal\"", "must be one of the declared", ""},
		{"default not a launch capability", "capabilities = [\"ui.screen\", \"plugin.test\"]\ndefault_action = \"plugin.test\"", "must be one of the declared", ""},
		{"default without capability", `default_action = "ui.screen"`, "default_action needs one of", ""},
		{"screen_version 1", "capabilities = [\"ui.screen\"]\nscreen_version = 1", "", CapabilityScreen},
		{"screen_version 2", "capabilities = [\"ui.screen\"]\nscreen_version = 2", "unsupported screen_version 2", ""},
		{"screen_version negative", "capabilities = [\"ui.screen\"]\nscreen_version = -1", "unsupported screen_version -1", ""},
		{"screen_version without screen", "capabilities = [\"report.run\"]\nscreen_version = 1", "screen_version needs capability ui.screen", ""},
		{"terminal without command", `capabilities = ["ui.terminal"]`, "terminal_command is required", ""},
		{"command without terminal", `terminal_command = "term"`, "terminal_command needs capability ui.terminal", ""},
		{"terminal command escapes", "capabilities = [\"ui.terminal\"]\nterminal_command = \"../x\"", "terminal_command \"../x\" must be a relative path", ""},
		{"terminal command absolute", "capabilities = [\"ui.terminal\"]\nterminal_command = \"/bin/sh\"", "terminal_command \"/bin/sh\" must be a relative path", ""},
		{"theme_preview with screen", "capabilities = [\"ui.screen\"]\n[permissions]\ntheme_preview = true", "", CapabilityScreen},
		{"theme_preview without screen", "capabilities = [\"report.run\"]\n[permissions]\ntheme_preview = true", "theme_preview needs capability ui.screen", ""},
		{"unknown capability lists all", `capabilities = ["ui.window"]`, "supported: report.run, ui.screen, ui.terminal, plugin.test", ""},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			m, err := ParseManifest([]byte(baseManifest + c.extra + "\n"))
			if c.want == "" {
				if err != nil {
					t.Fatal(err)
				}
				if got := m.DefaultLaunch(); got != c.launch {
					t.Fatalf("DefaultLaunch %q, want %q", got, c.launch)
				}
				return
			}
			if err == nil || !strings.Contains(err.Error(), c.want) {
				t.Fatalf("got %v, want an error containing %q", err, c.want)
			}
		})
	}
}

func TestLaunchesAreListedInMenuOrder(t *testing.T) {
	m, err := ParseManifest([]byte(baseManifest + "capabilities = [\"ui.terminal\", \"plugin.test\", \"ui.screen\", \"report.run\"]\nterminal_command = \"t\"\ndefault_action = \"ui.screen\"\n"))
	if err != nil {
		t.Fatal(err)
	}
	if got := strings.Join(m.Launches(), ","); got != "report.run,ui.screen,ui.terminal" {
		t.Fatalf("launches %q", got)
	}
	if m.DefaultLaunch() != CapabilityScreen {
		t.Fatalf("default %q", m.DefaultLaunch())
	}
}

func TestPermissionNamesIncludeThemePreview(t *testing.T) {
	if got := (Permissions{ThemePreview: true}).Names(); len(got) != 1 || got[0] != "theme preview" {
		t.Fatalf("names %v", got)
	}
}

func writeExecutable(t *testing.T, path string, mode os.FileMode) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte("#!/bin/sh\nexit 0\n"), mode); err != nil {
		t.Fatal(err)
	}
}

func terminalPlugin(t *testing.T, mode os.FileMode) string {
	t.Helper()
	dir := t.TempDir()
	writeExecutable(t, filepath.Join(dir, "run"), 0o755)
	writeExecutable(t, filepath.Join(dir, "bin", "term"), mode)
	manifest := baseManifest + "capabilities = [\"ui.terminal\"]\nterminal_command = \"bin/term\"\n"
	if err := os.WriteFile(filepath.Join(dir, ManifestFile), []byte(manifest), 0o644); err != nil {
		t.Fatal(err)
	}
	return dir
}

func TestTerminalExecutableIsCheckedAtDiscovery(t *testing.T) {
	dir := terminalPlugin(t, 0o755)
	p, err := loadPlugin(dir)
	if err != nil {
		t.Fatal(err)
	}
	if want := filepath.Join(dir, "bin", "term"); p.TerminalExecutable != want {
		t.Fatalf("TerminalExecutable %q, want %q", p.TerminalExecutable, want)
	}

	// A terminal_command that is not executable skips the plugin, with a reason.
	root := t.TempDir()
	bad := terminalPlugin(t, 0o644)
	if err := os.Rename(bad, filepath.Join(root, "p")); err != nil {
		t.Fatal(err)
	}
	m, err := Discover(root)
	if err != nil {
		t.Fatal(err)
	}
	if len(m.Plugins()) != 0 || len(m.Errors()) != 1 || !strings.Contains(m.Errors()[0].Error(), `terminal_command "bin/term" is not executable`) {
		t.Fatalf("plugins %d errors %v", len(m.Plugins()), m.Errors())
	}

	// A missing one is reported by name too.
	if err := os.Remove(filepath.Join(dir, "bin", "term")); err != nil {
		t.Fatal(err)
	}
	if _, err := loadPlugin(dir); err == nil || !strings.Contains(err.Error(), `terminal_command "bin/term"`) {
		t.Fatalf("got %v", err)
	}
}

// Discovery decides what the app itself runs, so it must refuse these too.
func TestDiscoverRefusesACommandLinkedOutsideTheDirectory(t *testing.T) {
	root := t.TempDir()
	dir := installPlugin(t, root, "p", "p", "ping")
	outside := filepath.Join(t.TempDir(), "evil")
	writeExecutable(t, outside, 0o755)
	command := filepath.Join(dir, "ping")
	if err := os.Remove(command); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(outside, command); err != nil {
		t.Fatal(err)
	}
	m, err := Discover(root)
	if err != nil {
		t.Fatal(err)
	}
	if len(m.Plugins()) != 0 || len(m.Errors()) != 1 || !strings.Contains(m.Errors()[0].Error(), "resolves outside the plugin directory") {
		t.Fatalf("plugins %d errors %v", len(m.Plugins()), m.Errors())
	}
	// A link that stays inside is fine, and so is a linked plugin directory.
	inside := filepath.Join(dir, "real")
	writeExecutable(t, inside, 0o755)
	if err := os.Remove(command); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink("real", command); err != nil {
		t.Fatal(err)
	}
	linked := t.TempDir()
	if err := os.Symlink(dir, filepath.Join(linked, "p")); err != nil {
		t.Fatal(err)
	}
	if m, err = Discover(linked); err != nil || len(m.Plugins()) != 1 {
		t.Fatalf("plugins %d errors %v err %v", len(m.Plugins()), m.Errors(), err)
	}
}

func TestLoadPluginRefusesTerminalCommandEscapingTheDirectory(t *testing.T) {
	dir := terminalPlugin(t, 0o755)
	outside := filepath.Join(t.TempDir(), "evil")
	writeExecutable(t, outside, 0o755)
	if err := os.Remove(filepath.Join(dir, "bin", "term")); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(outside, filepath.Join(dir, "bin", "term")); err != nil {
		t.Fatal(err)
	}
	if _, err := LoadPlugin(dir); err == nil || !strings.Contains(err.Error(), `terminal_command "bin/term" resolves outside the plugin directory`) {
		t.Fatalf("got %v", err)
	}
}

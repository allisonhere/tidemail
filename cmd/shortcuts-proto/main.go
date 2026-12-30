// Command shortcuts-proto is a clickable prototype of the shortcut editor.
// It opens no mail and saves nothing. When its own file is rebuilt it starts
// the new version in place.
package main

import (
	"fmt"
	"os"
	"path/filepath"
	"sync/atomic"
	"syscall"
	"time"

	"github.com/BurntSushi/toml"
	tea "github.com/charmbracelet/bubbletea"

	"github.com/allisonhere/tidemail/internal/ui"
)

// atEnv carries the highlighted shortcut across a reload.
const atEnv = "SHORTCUTS_PROTO_AT"

func main() {
	// Only the theme's name is read: loading the whole config could unlock the
	// keyring for passwords this has no use for.
	var cfg struct {
		Theme string `toml:"theme"`
	}
	if dir, err := os.UserConfigDir(); err == nil {
		_, _ = toml.DecodeFile(filepath.Join(dir, "tidemail", "config.toml"), &cfg)
	}
	if len(os.Args) > 1 {
		cfg.Theme = os.Args[1]
	}
	ui.LoadCustomThemes()
	theme, _ := ui.ThemeByName(cfg.Theme)
	input := &ui.ShortcutsInput{File: os.Stdin}
	p := tea.NewProgram(ui.NewShortcutsPrototype(theme, os.Getenv(atEnv)), tea.WithInput(input), tea.WithAltScreen(), tea.WithMouseCellMotion())
	input.Send = p.Send

	var rebuilt atomic.Bool
	exe, err := os.Executable()
	if err == nil {
		go func() {
			first, err := os.Stat(exe)
			if err != nil {
				return
			}
			for range time.Tick(500 * time.Millisecond) {
				if now, err := os.Stat(exe); err == nil && !os.SameFile(first, now) {
					rebuilt.Store(true)
					p.Send(ui.ShortcutsReload{})
					return
				}
			}
		}()
	}
	last, err := p.Run()
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
	if rebuilt.Load() {
		_ = os.Setenv(atEnv, ui.HighlightedShortcut(last))
		err := syscall.Exec(exe, os.Args, os.Environ())
		fmt.Fprintln(os.Stderr, "couldn't start the new version:", err)
		os.Exit(1)
	}
	fmt.Println("That was the prototype. Nothing was saved.")
}

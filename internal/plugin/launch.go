package plugin

import (
	"errors"
	"fmt"
	"slices"
	"strings"
)

// Launch capabilities decide what Enter does on a plugin in the plugin list.
// A plugin may declare any of them; with more than one, default_action names
// the one Enter runs and the rest are offered from the host-owned action menu.
const (
	// CapabilityScreen lets the user open the plugin's declarative screens
	// (ui.screen). See screen.go.
	CapabilityScreen = "ui.screen"
	// CapabilityTerminal lets the user hand the terminal to the plugin's own
	// program (terminal_command). See terminal.go.
	CapabilityTerminal = "ui.terminal"
)

// ScreenVersion is the declarative screen format this TideMail draws. A
// manifest may state it with screen_version; the default is 1.
const ScreenVersion = 1

// launchCapabilities lists the launch capabilities in menu order.
var launchCapabilities = []string{CapabilityReport, CapabilityScreen, CapabilityTerminal}

// Launches returns the launch capabilities the manifest declares, in a fixed
// order: report.run, ui.screen, ui.terminal.
func (m Manifest) Launches() []string {
	var out []string
	for _, c := range launchCapabilities {
		if m.HasCapability(c) {
			out = append(out, c)
		}
	}
	return out
}

// DefaultLaunch is the launch capability Enter runs: the only declared one, or
// default_action when there are several. It is "" for a plugin with none.
func (m Manifest) DefaultLaunch() string {
	l := m.Launches()
	switch len(l) {
	case 0:
		return ""
	case 1:
		return l[0]
	}
	return m.DefaultAction
}

// validateLaunch checks default_action, screen_version, terminal_command and
// the theme_preview permission against the declared capabilities. A manifest
// that declares none of the launch capabilities is unaffected, so every
// existing plugin loads as before.
func (m Manifest) validateLaunch() []error {
	var errs []error
	launches := m.Launches()
	names := strings.Join(launchCapabilities, ", ")
	switch {
	case m.DefaultAction == "" && len(launches) > 1:
		errs = append(errs, fmt.Errorf("default_action is required when a plugin declares more than one of %s", names))
	case m.DefaultAction != "" && len(launches) == 0:
		errs = append(errs, fmt.Errorf("default_action needs one of the capabilities %s", names))
	case m.DefaultAction != "" && !slices.Contains(launches, m.DefaultAction):
		errs = append(errs, fmt.Errorf("default_action %q must be one of the declared capabilities (%s)", m.DefaultAction, strings.Join(launches, ", ")))
	}

	if m.ScreenVersion != 0 {
		switch {
		case !m.HasCapability(CapabilityScreen):
			errs = append(errs, errors.New("screen_version needs capability "+CapabilityScreen))
		case m.ScreenVersion != ScreenVersion:
			errs = append(errs, fmt.Errorf("unsupported screen_version %d (this TideMail supports %d)", m.ScreenVersion, ScreenVersion))
		}
	}

	switch {
	case m.HasCapability(CapabilityTerminal) && m.TerminalCommand == "":
		errs = append(errs, errors.New("terminal_command is required with capability "+CapabilityTerminal))
	case m.HasCapability(CapabilityTerminal):
		if err := validateRelativeCommand("terminal_command", m.TerminalCommand); err != nil {
			errs = append(errs, err)
		}
	case m.TerminalCommand != "":
		errs = append(errs, errors.New("terminal_command needs capability "+CapabilityTerminal))
	}

	if m.Permissions.ThemePreview && !m.HasCapability(CapabilityScreen) {
		errs = append(errs, errors.New("permission theme_preview needs capability "+CapabilityScreen))
	}
	return errs
}

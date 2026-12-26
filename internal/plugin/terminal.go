package plugin

import (
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
)

// Terminal hand-over: a plugin with the ui.terminal capability names a program
// (terminal_command) that TideMail runs on the real terminal while its own
// interface is suspended. The program is not a plugin process in the protocol
// sense: it gets no request, no settings and no secrets, draws whatever it
// likes, and TideMail can neither filter nor limit it. Because of that, the
// user approves each program once, bound to a fingerprint of its content, and
// the approval lapses when the program changes.

// MaxTerminalHashBytes caps how much of a terminal program is hashed for its
// fingerprint; a larger file is refused.
const MaxTerminalHashBytes = 256 << 20

// terminalEnv is the environment a terminal program inherits: the plugin
// allowlist (no TideMail secrets) plus the variables a full-screen program
// needs to draw correctly.
func terminalEnv() []string {
	env := pluginEnv()
	for _, k := range []string{"TERM", "COLORTERM"} {
		if v, ok := os.LookupEnv(k); ok {
			env = append(env, k+"="+v)
		}
	}
	return env
}

// terminalExecutable returns the plugin and the resolved path of its
// terminal_command, re-checked now (the file may have changed since discovery):
// it must exist, be a regular file with an execute bit, and, after resolving
// symlinks, still live inside the plugin directory. Both the fingerprint and
// the launch use the resolved path, so the file that is hashed is the file
// that runs, short of a same-user race between the two steps.
func (m *Manager) terminalExecutable(pluginID string) (Plugin, string, error) {
	p, ok := m.Plugin(pluginID)
	if !ok {
		return Plugin{}, "", fmt.Errorf("%w %q", ErrUnknownPlugin, pluginID)
	}
	if !p.Manifest.HasCapability(CapabilityTerminal) || p.Manifest.TerminalCommand == "" {
		return Plugin{}, "", fmt.Errorf("plugin %q: %w: %s is not declared", pluginID, ErrPermissionDenied, CapabilityTerminal)
	}
	exe, err := resolveProgram(p.Dir, p.Manifest.TerminalCommand, "terminal_command")
	if err != nil {
		return Plugin{}, "", fmt.Errorf("plugin %q: %w", pluginID, err)
	}
	return p, exe, nil
}

// BundledProgram returns the resolved path and the fingerprint of a program
// that ships inside a plugin's directory without being declared as its
// terminal_command. It must pass the same checks, and the caller must ask the
// user to approve the fingerprint before running it.
func (m *Manager) BundledProgram(pluginID, name string) (exe, fingerprint string, err error) {
	p, ok := m.Plugin(pluginID)
	if !ok {
		return "", "", fmt.Errorf("%w %q", ErrUnknownPlugin, pluginID)
	}
	if exe, err = resolveProgram(p.Dir, name, "program"); err != nil {
		return "", "", fmt.Errorf("plugin %q: %w", pluginID, err)
	}
	if fingerprint, err = fingerprintProgram(pluginID, exe, "program"); err != nil {
		return "", "", err
	}
	return exe, fingerprint, nil
}

// TerminalCommand builds the command that runs a plugin's terminal program. It
// refuses unless the plugin declares ui.terminal and the program still passes
// the checks above. The command runs directly (no shell, no arguments) in the
// plugin directory with the terminal environment, and its standard streams are
// the process's own terminal. They are bound directly, not through TideMail's
// output wrapper, because a wrapper makes os/exec create a pipe and the program
// would not see a terminal. It deliberately gets no process group of its own:
// a separate group cannot read the terminal.
func (m *Manager) TerminalCommand(pluginID string) (*exec.Cmd, error) {
	p, exe, err := m.terminalExecutable(pluginID)
	if err != nil {
		return nil, err
	}
	cmd := exec.Command(exe)
	cmd.Dir = p.Dir
	cmd.Env = terminalEnv()
	cmd.Stdin = os.Stdin
	cmd.Stdout = os.Stdout
	cmd.Stderr = os.Stderr
	return cmd, nil
}

// TerminalFingerprint is the hex SHA-256 of the plugin's terminal program. A
// user's approval to run it is bound to this value.
func (m *Manager) TerminalFingerprint(pluginID string) (string, error) {
	_, exe, err := m.terminalExecutable(pluginID)
	if err != nil {
		return "", err
	}
	return fingerprintProgram(pluginID, exe, "terminal_command")
}

func fingerprintProgram(pluginID, exe, field string) (string, error) {
	f, err := os.Open(exe)
	if err != nil {
		return "", fmt.Errorf("plugin %q: %s: %w", pluginID, field, err)
	}
	defer f.Close()
	info, err := f.Stat()
	if err != nil {
		return "", fmt.Errorf("plugin %q: %s: %w", pluginID, field, err)
	}
	switch {
	case !info.Mode().IsRegular():
		return "", fmt.Errorf("plugin %q: %s is not a regular file", pluginID, field)
	case info.Size() > MaxTerminalHashBytes:
		return "", fmt.Errorf("plugin %q: %s is larger than %d MiB and cannot be approved", pluginID, field, MaxTerminalHashBytes>>20)
	}
	h := sha256.New()
	n, err := io.Copy(h, io.LimitReader(f, MaxTerminalHashBytes+1))
	if err != nil {
		return "", fmt.Errorf("plugin %q: %s: %w", pluginID, field, err)
	}
	if n > MaxTerminalHashBytes {
		return "", errors.New(field + " grew while being read")
	}
	return hex.EncodeToString(h.Sum(nil)), nil
}

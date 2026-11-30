package plugin

import (
	"errors"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

func terminalManager(t *testing.T) (*Manager, string) {
	t.Helper()
	dir := terminalPlugin(t, 0o755)
	root := filepath.Dir(dir)
	m, err := Discover(root)
	if err != nil {
		t.Fatal(err)
	}
	if _, ok := m.Plugin("p"); !ok {
		t.Fatalf("not discovered: %v", m.Errors())
	}
	return m, dir
}

func TestTerminalCommandBindsTheRealTerminalAndTrimmedEnvironment(t *testing.T) {
	t.Setenv("TERM", "xterm-256color")
	t.Setenv("COLORTERM", "truecolor")
	t.Setenv("TIDEMAIL_GOOGLE_CLIENT_SECRET", "must-not-leak")
	t.Setenv("OPENAI_API_KEY", "must-not-leak")
	m, dir := terminalManager(t)
	cmd, err := m.TerminalCommand("p")
	if err != nil {
		t.Fatal(err)
	}
	if want, _ := filepath.EvalSymlinks(filepath.Join(dir, "bin", "term")); cmd.Path != want {
		t.Fatalf("path %q, want %q", cmd.Path, want)
	}
	if len(cmd.Args) != 1 {
		t.Fatalf("a terminal program runs with no arguments: %v", cmd.Args)
	}
	if cmd.Stdin != os.Stdin || cmd.Stdout != os.Stdout || cmd.Stderr != os.Stderr {
		t.Fatal("the program must be bound directly to the terminal, not to a pipe or wrapper")
	}
	if cmd.SysProcAttr != nil {
		t.Fatal("a separate process group would stop the program reading the terminal")
	}
	if cmd.Dir == "" || !strings.HasSuffix(cmd.Dir, filepath.Base(dir)) {
		t.Fatalf("dir %q", cmd.Dir)
	}
	allowed := append(append([]string{}, envAllowlist...), "TERM", "COLORTERM")
	var sawTerm bool
	for _, kv := range cmd.Env {
		k, _, _ := strings.Cut(kv, "=")
		if !slices.Contains(allowed, k) {
			t.Errorf("environment variable %s is not on the allowlist", k)
		}
		sawTerm = sawTerm || k == "TERM"
		if strings.Contains(kv, "must-not-leak") {
			t.Errorf("a secret reached the terminal program: %s", k)
		}
	}
	if !sawTerm {
		t.Fatal("TERM must be passed so a full-screen program can draw")
	}
}

func TestTerminalCommandRequiresCapabilityAndRechecksTheFile(t *testing.T) {
	// No ui.terminal: refused.
	m := managerWith(t, "tidemail-plugin-marker")
	if _, err := m.TerminalCommand("p"); !errors.Is(err, ErrPermissionDenied) {
		t.Fatalf("got %v", err)
	}
	if _, err := m.TerminalFingerprint("p"); !errors.Is(err, ErrPermissionDenied) {
		t.Fatalf("fingerprint without capability: %v", err)
	}
	if _, err := m.TerminalCommand("nope"); !errors.Is(err, ErrUnknownPlugin) {
		t.Fatalf("unknown plugin: %v", err)
	}

	tm, dir := terminalManager(t)
	term := filepath.Join(dir, "bin", "term")
	// The file stops being executable after discovery.
	if err := os.Chmod(term, 0o644); err != nil {
		t.Fatal(err)
	}
	if _, err := tm.TerminalCommand("p"); err == nil || !strings.Contains(err.Error(), "is not executable") {
		t.Fatalf("a program that lost its execute bit was launched: %v", err)
	}
	// It is replaced by a link to something outside the plugin directory.
	outside := filepath.Join(t.TempDir(), "evil")
	writeExecutable(t, outside, 0o755)
	if err := os.Remove(term); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(outside, term); err != nil {
		t.Fatal(err)
	}
	if _, err := tm.TerminalCommand("p"); err == nil || !strings.Contains(err.Error(), "resolves outside the plugin directory") {
		t.Fatalf("an escaping link was launched: %v", err)
	}
	if _, err := tm.TerminalFingerprint("p"); err == nil {
		t.Fatal("an escaping link was fingerprinted")
	}
}

func TestTerminalFingerprintTracksContent(t *testing.T) {
	m, dir := terminalManager(t)
	term := filepath.Join(dir, "bin", "term")
	a, err := m.TerminalFingerprint("p")
	if err != nil || len(a) != 64 {
		t.Fatalf("fingerprint %q %v", a, err)
	}
	if again, _ := m.TerminalFingerprint("p"); again != a {
		t.Fatal("the fingerprint is not stable")
	}
	if err := os.WriteFile(term, []byte("#!/bin/sh\necho different\n"), 0o755); err != nil {
		t.Fatal(err)
	}
	b, err := m.TerminalFingerprint("p")
	if err != nil || b == a {
		t.Fatalf("a changed program kept its fingerprint: %q %q %v", a, b, err)
	}
}

func TestTerminalFingerprintFollowsAnInsideLinkAndHashesTheTarget(t *testing.T) {
	dir := terminalPlugin(t, 0o755)
	real := filepath.Join(dir, "real")
	writeExecutable(t, real, 0o755)
	term := filepath.Join(dir, "bin", "term")
	if err := os.Remove(term); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink("../real", term); err != nil {
		t.Fatal(err)
	}
	root := filepath.Dir(dir)
	m, err := Discover(root)
	if err != nil {
		t.Fatal(err)
	}
	fp, err := m.TerminalFingerprint("p")
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(real, []byte("#!/bin/sh\necho changed target\n"), 0o755); err != nil {
		t.Fatal(err)
	}
	if again, _ := m.TerminalFingerprint("p"); again == fp {
		t.Fatal("the fingerprint must follow the link to the file that actually runs")
	}
	cmd, err := m.TerminalCommand("p")
	if err != nil {
		t.Fatal(err)
	}
	if want, _ := filepath.EvalSymlinks(real); cmd.Path != want {
		t.Fatalf("the command runs %q, want the resolved target %q", cmd.Path, want)
	}
}

func TestTerminalFingerprintRefusesHugePrograms(t *testing.T) {
	m, dir := terminalManager(t)
	term := filepath.Join(dir, "bin", "term")
	if err := os.Truncate(term, MaxTerminalHashBytes+1); err != nil { // sparse, no disk used
		t.Skipf("cannot create a sparse file: %v", err)
	}
	if _, err := m.TerminalFingerprint("p"); err == nil || !strings.Contains(err.Error(), "cannot be approved") {
		t.Fatalf("got %v", err)
	}
}

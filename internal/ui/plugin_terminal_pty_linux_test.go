//go:build linux

package ui

import (
	"bytes"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync"
	"syscall"
	"testing"
	"time"

	tea "github.com/charmbracelet/bubbletea"
	"golang.org/x/sys/unix"
)

// A safe, in-process stand-in for a terminal: a pseudo-terminal pair. The
// slave plays the user's terminal; the test reads and writes the master.
func openPTY(t *testing.T) (master, slave *os.File) {
	t.Helper()
	master, err := os.OpenFile("/dev/ptmx", os.O_RDWR, 0)
	if err != nil {
		t.Skipf("no pseudo-terminal available: %v", err)
	}
	if err := unix.IoctlSetPointerInt(int(master.Fd()), unix.TIOCSPTLCK, 0); err != nil {
		t.Skipf("cannot unlock the pty: %v", err)
	}
	n, err := unix.IoctlGetInt(int(master.Fd()), unix.TIOCGPTN)
	if err != nil {
		t.Skipf("cannot name the pty: %v", err)
	}
	slave, err = os.OpenFile(fmt.Sprintf("/dev/pts/%d", n), os.O_RDWR|syscall.O_NOCTTY, 0)
	if err != nil {
		t.Skipf("cannot open the pty slave: %v", err)
	}
	t.Cleanup(func() { master.Close(); slave.Close() })
	return master, slave
}

// ptyOutput collects everything written to the terminal, so the test can wait
// for the child's markers and the pty never fills up and blocks a writer.
type ptyOutput struct {
	mu  sync.Mutex
	buf bytes.Buffer
}

func (p *ptyOutput) drain(master *os.File) {
	chunk := make([]byte, 4096)
	for {
		n, err := master.Read(chunk)
		if n > 0 {
			p.mu.Lock()
			p.buf.Write(chunk[:n])
			p.mu.Unlock()
		}
		if err != nil {
			return
		}
	}
}

func (p *ptyOutput) waitFor(t *testing.T, marker string, d time.Duration) {
	t.Helper()
	deadline := time.Now().Add(d)
	for time.Now().Before(deadline) {
		p.mu.Lock()
		found := strings.Contains(p.buf.String(), marker)
		p.mu.Unlock()
		if found {
			return
		}
		time.Sleep(10 * time.Millisecond)
	}
	p.mu.Lock()
	defer p.mu.Unlock()
	t.Fatalf("never saw %q on the terminal; output so far: %q", marker, p.buf.String())
}

// execHarness is the smallest Bubble Tea program that runs a plugin's terminal
// program with tea.ExecProcess and reports how it ended.
type execHarness struct {
	cmd    tea.Cmd
	closed chan pluginTerminalClosedMsg
}

func (h execHarness) Init() tea.Cmd { return h.cmd }
func (h execHarness) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	if r, ok := msg.(terminalReturnedMsg); ok {
		msg = r.msg // the model's wrapper for results of a terminal handoff
	}
	if c, ok := msg.(pluginTerminalClosedMsg); ok {
		h.closed <- c
		return h, tea.Quit
	}
	return h, nil
}
func (h execHarness) View() string { return "" }

func termModes(t *testing.T, f *os.File) unix.Termios {
	t.Helper()
	tio, err := unix.IoctlGetTermios(int(f.Fd()), unix.TCGETS)
	if err != nil {
		t.Fatal(err)
	}
	return *tio
}

// runTerminalOnPTY launches a stub terminal program through the real launch
// path against a pty, lets the test script its input, and returns how it ended
// plus the terminal modes before and after.
func runTerminalOnPTY(t *testing.T, script string, drive func(master *os.File, out *ptyOutput, slave *os.File)) (pluginTerminalClosedMsg, *ptyOutput, [2]unix.Termios) {
	t.Helper()
	m, dir := terminalFixture(t)
	if err := os.WriteFile(filepath.Join(dir, "tool"), []byte(script), 0o755); err != nil {
		t.Fatal(err)
	}
	master, slave := openPTY(t)
	out := &ptyOutput{}
	go out.drain(master)

	// The launch binds the process's own standard streams; point them at the
	// pty for the duration, exactly as a user's terminal would be.
	oldIn, oldOut, oldErr := os.Stdin, os.Stdout, os.Stderr
	os.Stdin, os.Stdout, os.Stderr = slave, slave, slave
	t.Cleanup(func() { os.Stdin, os.Stdout, os.Stderr = oldIn, oldOut, oldErr })

	fp, err := m.plugins.manager.TerminalFingerprint("term")
	if err != nil {
		t.Fatal(err)
	}
	_, cmd := m.runPluginTerminal("term", fp)
	if cmd == nil {
		t.Fatal("no launch command")
	}
	h := execHarness{cmd: cmd, closed: make(chan pluginTerminalClosedMsg, 1)}
	before := termModes(t, slave)

	prog := tea.NewProgram(h, tea.WithInput(slave), tea.WithOutput(slave))
	done := make(chan error, 1)
	go func() { _, err := prog.Run(); done <- err }()
	go drive(master, out, slave)

	var closed pluginTerminalClosedMsg
	select {
	case closed = <-h.closed:
	case <-time.After(15 * time.Second):
		prog.Kill()
		t.Fatalf("the terminal program never finished; output: %q", out.buf.String())
	}
	select {
	case err := <-done:
		if err != nil {
			t.Fatalf("the program exited with %v", err)
		}
	case <-time.After(10 * time.Second):
		t.Fatal("the program did not quit")
	}
	return closed, out, [2]unix.Termios{before, termModes(t, slave)}
}

func TestTerminalProgramGetsARealTerminalAndTideMailRestoresModes(t *testing.T) {
	var during unix.Termios
	closed, out, modes := runTerminalOnPTY(t, `#!/bin/sh
if [ -t 0 ] && [ -t 1 ]; then echo "READY tty"; else echo "READY notty"; fi
read line
echo "GOT:$line"
exit 0
`, func(master *os.File, out *ptyOutput, slave *os.File) {
		out.waitFor(t, "READY", 10*time.Second)
		during = termModes(t, slave)
		_, _ = master.Write([]byte("typed\n"))
	})
	if closed.Err != nil {
		t.Fatalf("a clean exit must not be an error: %v", closed.Err)
	}
	out.mu.Lock()
	text := out.buf.String()
	out.mu.Unlock()
	if !strings.Contains(text, "READY tty") {
		t.Fatalf("the program did not see a terminal on stdin and stdout: %q", text)
	}
	if !strings.Contains(text, "GOT:typed") {
		t.Fatalf("keystrokes did not reach the program (TideMail kept reading input): %q", text)
	}
	// While the program ran, the terminal was in normal (cooked, echoing) mode.
	if during.Lflag&unix.ICANON == 0 || during.Lflag&unix.ECHO == 0 {
		t.Fatalf("the terminal was still raw while the program ran: lflag %#x", during.Lflag)
	}
	// After it, TideMail put the terminal back the way it found it.
	before, after := modes[0], modes[1]
	if before.Iflag != after.Iflag || before.Oflag != after.Oflag || before.Lflag != after.Lflag || before.Cflag != after.Cflag {
		t.Fatalf("terminal modes were not restored:\n before %+v\n after  %+v", before, after)
	}
}

func TestTerminalProgramFailureIsReportedAsAnError(t *testing.T) {
	closed, _, _ := runTerminalOnPTY(t, "#!/bin/sh\necho READY\nexit 7\n", func(master *os.File, out *ptyOutput, slave *os.File) {
		out.waitFor(t, "READY", 10*time.Second)
	})
	var exit *exec.ExitError
	if !errors.As(closed.Err, &exit) || exit.ExitCode() != 7 {
		t.Fatalf("a failing program must surface its exit status, got %v", closed.Err)
	}
}

func TestTerminalProgramThatCannotStartIsReportedAsAnError(t *testing.T) {
	m, dir := terminalFixture(t)
	if err := os.Remove(filepath.Join(dir, "tool")); err != nil {
		t.Fatal(err)
	}
	next, _ := m.startPluginTerminal("term")
	mm := next.(Model)
	if !mm.statusErr || !strings.Contains(mm.statusMsg, "terminal_command") {
		t.Fatalf("a missing program must be an error status naming terminal_command: %q", mm.statusMsg)
	}
	if mm.overlay != overlayPlugins || mm.plugins.confirm != nil {
		t.Fatal("a missing program must not open the approval prompt")
	}
}

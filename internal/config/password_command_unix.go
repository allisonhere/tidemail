//go:build !windows

package config

import (
	"os/exec"
	"syscall"
)

// detachFromTerminal runs cmd in a session of its own, which has no
// controlling terminal. A command that opens /dev/tty to prompt (openssl, a
// curses pinentry, ssh-askpass's fallback) then fails at once. Left in
// TideMail's session it would print its prompt over the TUI and stop on its
// first read, as a background job does, until the timeout.
//
// The new session is also a process group of its own, and when the command's
// context ends the whole group is killed: the shell and anything it started,
// such as a gpg pinentry, which would otherwise hold the output pipe open and
// keep Wait from returning.
func detachFromTerminal(cmd *exec.Cmd) {
	cmd.SysProcAttr = &syscall.SysProcAttr{Setsid: true}
	cmd.Cancel = func() error {
		return syscall.Kill(-cmd.Process.Pid, syscall.SIGKILL)
	}
}

//go:build !windows

package config

import (
	"os/exec"
	"syscall"
)

// killProcessGroupOnCancel runs cmd in a process group of its own and, when its
// context ends, kills the whole group: the shell and anything it started, such
// as a gpg pinentry, which would otherwise hold the output pipe open and keep
// Wait from returning.
func killProcessGroupOnCancel(cmd *exec.Cmd) {
	cmd.SysProcAttr = &syscall.SysProcAttr{Setpgid: true}
	cmd.Cancel = func() error {
		return syscall.Kill(-cmd.Process.Pid, syscall.SIGKILL)
	}
}

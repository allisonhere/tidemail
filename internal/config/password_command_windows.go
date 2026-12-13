//go:build windows

package config

import "os/exec"

// detachFromTerminal leaves Windows to the default kill of cmd itself;
// WaitDelay still stops a surviving child from holding Wait open.
func detachFromTerminal(cmd *exec.Cmd) {}

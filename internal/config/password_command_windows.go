//go:build windows

package config

import "os/exec"

// killProcessGroupOnCancel leaves Windows to the default kill of cmd itself;
// WaitDelay still stops a surviving child from holding Wait open.
func killProcessGroupOnCancel(cmd *exec.Cmd) {}

package config

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"os/exec"
	"runtime"
	"strings"
	"time"
)

// passwordCommandTimeout bounds a password_command. It is generous because the
// command may wait on a person: gpg-agent showing a pinentry for pass, or a
// password manager asking to be unlocked.
var passwordCommandTimeout = 2 * time.Minute

// RunPasswordCommand runs command through the shell (sh -c, or cmd /C on
// Windows) and returns the first line of its standard output, the way msmtp's
// passwordeval and pass's own output work: "pass show mail/work" prints the
// password first and any notes after it.
//
// Standard input is empty, so the command cannot read keystrokes meant for the
// TUI. Errors never quote standard output, which carries the secret; they may
// quote a short piece of standard error to say what went wrong.
func RunPasswordCommand(command string) (string, error) {
	command = strings.TrimSpace(command)
	if command == "" {
		return "", errors.New("empty command")
	}
	ctx, cancel := context.WithTimeout(context.Background(), passwordCommandTimeout)
	defer cancel()
	var cmd *exec.Cmd
	if runtime.GOOS == "windows" {
		cmd = exec.CommandContext(ctx, "cmd", "/C", command)
	} else {
		cmd = exec.CommandContext(ctx, "sh", "-c", command)
	}
	killProcessGroupOnCancel(cmd)
	// After a kill, stop waiting for output pipes a stray child still holds.
	cmd.WaitDelay = time.Second
	var stdout, stderr bytes.Buffer
	cmd.Stdout = &stdout
	cmd.Stderr = &stderr
	err := cmd.Run()
	if ctx.Err() == context.DeadlineExceeded {
		return "", fmt.Errorf("timed out after %s", passwordCommandTimeout)
	}
	if err != nil {
		if msg := firstLine(stderr.String()); msg != "" {
			return "", fmt.Errorf("%v: %s", err, truncate(msg, 160))
		}
		return "", err
	}
	pw := firstLine(stdout.String())
	if pw == "" {
		return "", errors.New("printed no password")
	}
	return pw, nil
}

// firstLine returns s up to its first newline, without a trailing \r.
func firstLine(s string) string {
	if i := strings.IndexByte(s, '\n'); i >= 0 {
		s = s[:i]
	}
	return strings.TrimSuffix(s, "\r")
}

func truncate(s string, n int) string {
	r := []rune(s)
	if len(r) <= n {
		return s
	}
	return string(r[:n]) + "…"
}

// ResolvePasswordCommands runs an account's password commands and puts what
// they print in Password and SMTPPassword. A failed command leaves its field
// empty, never a stale value; the error names which command failed. Accounts
// without commands are left as they are.
func ResolvePasswordCommands(a *AccountConfig) error {
	var errs []string
	if a.PasswordCommand != "" {
		pw, err := RunPasswordCommand(a.PasswordCommand)
		a.Password = pw
		if err != nil {
			errs = append(errs, "password command "+err.Error())
		}
	}
	if a.SMTPPasswordCommand != "" {
		pw, err := RunPasswordCommand(a.SMTPPasswordCommand)
		a.SMTPPassword = pw
		if err != nil {
			errs = append(errs, "SMTP password command "+err.Error())
		}
	}
	if len(errs) > 0 {
		return errors.New(strings.Join(errs, "; "))
	}
	return nil
}

// fillCommandSecrets resolves an account's password commands at load,
// replacing anything the keychain or the config file held. A failure is
// recorded in CredentialCommandErr, so the account fails to connect with a
// reason rather than with a stale password.
func fillCommandSecrets(a *AccountConfig) {
	a.CredentialCommandErr = ""
	if err := ResolvePasswordCommands(a); err != nil {
		a.CredentialCommandErr = err.Error()
	}
}

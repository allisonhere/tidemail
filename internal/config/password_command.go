package config

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"runtime"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"golang.org/x/term"
)

// Password commands (password_command, smtp_password_command) print an
// account's password, the way msmtp's passwordeval does: "pass show mail/work".
//
// They run lazily, when a connection needs the password, never at config load:
// a CLI call that reads the local cache, or an agent listing accounts, does not
// wake the password manager. The result is kept in memory for the life of the
// process, and concurrent connections share one run, so a person sees at most
// one unlock prompt. A password the server rejects is forgotten, so the next
// connection asks the command again and picks up a rotated password. The
// password is never written to the keychain or config.toml.

// passwordCommandTimeout bounds a password command. It is generous because the
// command may wait on a person: gpg-agent showing a pinentry for pass, or a
// password manager asking to be unlocked.
var passwordCommandTimeout = 2 * time.Minute

// failedCommandRetryAfter keeps a failed run (a cancelled unlock prompt, a
// missing entry) as the answer for a short while, so background sync and push
// reconnects do not reopen a prompt someone just dismissed. Explicit actions
// (saving or testing the account) call ForgetPasswordCommand and run it again.
var failedCommandRetryAfter = 30 * time.Second

// commandTerminal lets password commands use the terminal: standard input and
// standard error are passed through, so a terminal pinentry or a password
// prompt works. TideMail turns it off before the TUI takes over the terminal:
// from then on a command runs with no terminal at all, so one that wants to
// prompt fails at once instead of writing over the screen and waiting for
// keys the TUI is reading. The account form, which can hand the terminal
// over for a moment, uses CommandPasswordOnTerminal.
var commandTerminal atomic.Bool

func init() { commandTerminal.Store(true) }

// SetPasswordCommandTerminal says whether password commands may use the
// terminal for prompts. It must be off while the TUI owns the screen.
func SetPasswordCommandTerminal(on bool) { commandTerminal.Store(on) }

type commandResult struct {
	done chan struct{} // closed once pw, err and at are set
	pw   string
	err  error
	at   time.Time
}

var commandCache = struct {
	sync.Mutex
	m map[string]*commandResult
}{m: map[string]*commandResult{}}

// CommandPassword returns the password command prints, running it only when
// no usable result is cached. Callers that arrive while it runs wait for that
// run instead of starting another.
func CommandPassword(command string) (string, error) {
	command = strings.TrimSpace(command)
	if command == "" {
		return "", errors.New("empty command")
	}
	commandCache.Lock()
	if r, ok := commandCache.m[command]; ok {
		select {
		case <-r.done:
			if r.err == nil || time.Since(r.at) < failedCommandRetryAfter {
				commandCache.Unlock()
				return r.pw, r.err
			}
			// An old failure: run it again below.
		default:
			commandCache.Unlock()
			<-r.done
			return r.pw, r.err
		}
	}
	r := &commandResult{done: make(chan struct{})}
	commandCache.m[command] = r
	commandCache.Unlock()

	r.pw, r.err = RunPasswordCommand(command)
	r.at = time.Now()
	close(r.done)
	return r.pw, r.err
}

// CommandPasswordOnTerminal runs command afresh with the terminal to prompt
// on, whatever SetPasswordCommandTerminal says, and caches what it prints for
// the connections that follow. The caller must own the terminal for the
// length of the call: the TUI has to have released it.
func CommandPasswordOnTerminal(command string) (string, error) {
	command = strings.TrimSpace(command)
	if command == "" {
		return "", errors.New("empty command")
	}
	r := &commandResult{done: make(chan struct{})}
	commandCache.Lock()
	commandCache.m[command] = r
	commandCache.Unlock()

	r.pw, r.err = runPasswordCommand(command, true)
	r.at = time.Now()
	close(r.done)
	return r.pw, r.err
}

// ForgetPasswordCommand drops the cached result of command, so the next
// connection runs it again: after the server rejected its password, or when a
// person saves or tests the account.
func ForgetPasswordCommand(command string) {
	command = strings.TrimSpace(command)
	commandCache.Lock()
	delete(commandCache.m, command)
	commandCache.Unlock()
}

// cachedCommandPasswords lists the passwords commands have printed, for
// redaction from error text.
func cachedCommandPasswords() []string {
	commandCache.Lock()
	defer commandCache.Unlock()
	var out []string
	for _, r := range commandCache.m {
		select {
		case <-r.done:
			if r.pw != "" {
				out = append(out, r.pw)
			}
		default:
		}
	}
	return out
}

// IMAPPassword returns the password IMAP logs in with: what PasswordCommand
// prints when it is set, otherwise Password.
func (a AccountConfig) IMAPPassword() (string, error) {
	if a.PasswordCommand != "" {
		pw, err := CommandPassword(a.PasswordCommand)
		if err != nil {
			return "", fmt.Errorf("password command: %w", err)
		}
		return pw, nil
	}
	return a.Password, nil
}

// SMTPAuthPassword returns the password SMTP authenticates with:
// SMTPPasswordCommand's output, else SMTPPassword, else the IMAP password. A
// failed SMTP password command is an error, never a fallback to the IMAP
// password, which would only hide why sending fails.
func (a AccountConfig) SMTPAuthPassword() (string, error) {
	if a.SMTPPasswordCommand != "" {
		pw, err := CommandPassword(a.SMTPPasswordCommand)
		if err != nil {
			return "", fmt.Errorf("SMTP password command: %w", err)
		}
		return pw, nil
	}
	if a.SMTPPassword != "" {
		return a.SMTPPassword, nil
	}
	return a.IMAPPassword()
}

// HasPasswordCommand reports whether the account reads a password from a
// command.
func (a AccountConfig) HasPasswordCommand() bool {
	return a.PasswordCommand != "" || a.SMTPPasswordCommand != ""
}

// ForgetIMAPPasswordCommand drops the cached result of the command IMAPPassword
// used, after the server rejected it.
func (a AccountConfig) ForgetIMAPPasswordCommand() {
	if a.PasswordCommand != "" {
		ForgetPasswordCommand(a.PasswordCommand)
	}
}

// ForgetSMTPPasswordCommand drops the cached result of the command
// SMTPAuthPassword used, after the server rejected it.
func (a AccountConfig) ForgetSMTPPasswordCommand() {
	switch {
	case a.SMTPPasswordCommand != "":
		ForgetPasswordCommand(a.SMTPPasswordCommand)
	case a.SMTPPassword == "":
		a.ForgetIMAPPasswordCommand()
	}
}

// ForgetCommandPasswords drops the cached results of all the account's
// password commands.
func (a AccountConfig) ForgetCommandPasswords() {
	if a.PasswordCommand != "" {
		ForgetPasswordCommand(a.PasswordCommand)
	}
	if a.SMTPPasswordCommand != "" {
		ForgetPasswordCommand(a.SMTPPasswordCommand)
	}
}

// RunCommandPasswordsOnTerminal runs the account's password commands afresh
// with the terminal to prompt on, and caches the results. See
// CommandPasswordOnTerminal.
func (a AccountConfig) RunCommandPasswordsOnTerminal() error {
	if a.PasswordCommand != "" {
		if _, err := CommandPasswordOnTerminal(a.PasswordCommand); err != nil {
			return fmt.Errorf("password command: %w", err)
		}
	}
	if a.SMTPPasswordCommand != "" && strings.TrimSpace(a.SMTPPasswordCommand) != strings.TrimSpace(a.PasswordCommand) {
		if _, err := CommandPasswordOnTerminal(a.SMTPPasswordCommand); err != nil {
			return fmt.Errorf("SMTP password command: %w", err)
		}
	}
	return nil
}

// RunPasswordCommand runs command through the shell (sh -c, or cmd /C on
// Windows) and returns the first line of its standard output, the way msmtp's
// passwordeval and pass's own output work: "pass show mail/work" prints the
// password first and any notes after it. It does not use the cache.
//
// Errors never quote standard output, which carries the secret; they may
// quote a short piece of standard error to say what went wrong.
func RunPasswordCommand(command string) (string, error) {
	return runPasswordCommand(command, commandTerminal.Load())
}

func runPasswordCommand(command string, terminal bool) (string, error) {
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
	var stdout, stderr bytes.Buffer
	cmd.Stdout = &stdout
	cmd.Stderr = &stderr
	if terminal && term.IsTerminal(int(os.Stdin.Fd())) {
		// A prompt on the terminal needs the terminal's input and the
		// foreground process group, so the command stays in TideMail's group.
		cmd.Stdin = os.Stdin
		cmd.Stderr = io.MultiWriter(os.Stderr, &stderr)
	} else {
		detachFromTerminal(cmd)
	}
	// After a kill, stop waiting for output pipes a stray child still holds.
	cmd.WaitDelay = time.Second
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

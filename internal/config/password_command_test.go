//go:build !windows

package config

import (
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"
)

// freshCommandCache isolates a test from results other tests cached, and keeps
// commands off the terminal.
func freshCommandCache(t *testing.T) {
	t.Helper()
	SetPasswordCommandTerminal(false)
	commandCache.Lock()
	commandCache.m = map[string]*commandResult{}
	commandCache.Unlock()
	t.Cleanup(func() {
		commandCache.Lock()
		commandCache.m = map[string]*commandResult{}
		commandCache.Unlock()
	})
}

// countingCommand returns a command that records each run in a file, then
// prints password, and a func reporting how many times it ran.
func countingCommand(t *testing.T, password string) (string, func() int) {
	t.Helper()
	runs := filepath.Join(t.TempDir(), "runs")
	cmd := "echo run >> '" + runs + "'; sleep 0.2; echo '" + password + "'"
	return cmd, func() int {
		data, _ := os.ReadFile(runs)
		return strings.Count(string(data), "run")
	}
}

func TestRunPasswordCommandReturnsFirstLine(t *testing.T) {
	freshCommandCache(t)
	// pass prints the password first and any notes on later lines.
	got, err := RunPasswordCommand(`printf 's3cret pass\r\nurl: example.com\n'`)
	if err != nil || got != "s3cret pass" {
		t.Fatalf("RunPasswordCommand = %q, %v", got, err)
	}
	got, err = RunPasswordCommand(`printf 'no-newline'`)
	if err != nil || got != "no-newline" {
		t.Fatalf("RunPasswordCommand = %q, %v", got, err)
	}
}

func TestRunPasswordCommandErrorsNeverQuoteStdout(t *testing.T) {
	freshCommandCache(t)
	_, err := RunPasswordCommand(`echo leaked-secret; echo 'Error: mail/work is not in the password store.' >&2; exit 1`)
	if err == nil {
		t.Fatal("want an error for a failing command")
	}
	if strings.Contains(err.Error(), "leaked-secret") {
		t.Fatalf("error quotes stdout: %v", err)
	}
	if !strings.Contains(err.Error(), "not in the password store") {
		t.Fatalf("error should carry stderr's reason: %v", err)
	}
	if _, err := RunPasswordCommand(`true`); err == nil {
		t.Fatal("want an error when the command prints nothing")
	}
}

func TestRunPasswordCommandTimesOut(t *testing.T) {
	freshCommandCache(t)
	old := passwordCommandTimeout
	passwordCommandTimeout = 100 * time.Millisecond
	t.Cleanup(func() { passwordCommandTimeout = old })
	// The backgrounded child keeps the output pipe open: the timeout must
	// still end the call promptly, as a pinentry left running would.
	start := time.Now()
	if _, err := RunPasswordCommand(`sleep 5 & sleep 5`); err == nil || !strings.Contains(err.Error(), "timed out") {
		t.Fatalf("want a timeout error, got %v", err)
	}
	if took := time.Since(start); took > 3*time.Second {
		t.Fatalf("timeout took %v; a child holding the pipe must not stall it", took)
	}
}

// Loading the config must not wake the password manager: a CLI call that only
// reads the local cache never needs the password.
func TestLoadDoesNotRunPasswordCommands(t *testing.T) {
	freshCommandCache(t)
	cmd, runs := countingCommand(t, "pw")
	writeTestConfig(t, `[[account]]
id = "acct-lazy"
name = "Work"
user = "me@example.com"
password_command = "`+strings.ReplaceAll(cmd, `"`, `\"`)+`"
imap_host = "imap.example.com"
smtp_host = "smtp.example.com"
`)
	cfg, err := Load()
	if err != nil {
		t.Fatalf("Load: %v", err)
	}
	if runs() != 0 {
		t.Fatal("Load ran the password command")
	}
	if cfg.Accounts[0].Password != "" {
		t.Fatalf("Password = %q, want empty: the command's output lives in its cache", cfg.Accounts[0].Password)
	}
	if pw, err := cfg.Accounts[0].IMAPPassword(); err != nil || pw != "pw" || runs() != 1 {
		t.Fatalf("IMAPPassword = %q, %v after %d runs", pw, err, runs())
	}
}

// Sync, push and folder refresh connect at the same moment at startup: they
// must share one run, or a person sees one unlock prompt per connection.
func TestConcurrentConnectionsShareOneRun(t *testing.T) {
	freshCommandCache(t)
	cmd, runs := countingCommand(t, "shared-pw")
	a := AccountConfig{PasswordCommand: cmd}
	var wg sync.WaitGroup
	for range 8 {
		wg.Add(1)
		go func() {
			defer wg.Done()
			if pw, err := a.IMAPPassword(); err != nil || pw != "shared-pw" {
				t.Errorf("IMAPPassword = %q, %v", pw, err)
			}
		}()
	}
	wg.Wait()
	if _, err := a.IMAPPassword(); err != nil {
		t.Fatal(err)
	}
	if n := runs(); n != 1 {
		t.Fatalf("command ran %d times, want 1", n)
	}
}

func TestForgettingARejectedPasswordRunsTheCommandAgain(t *testing.T) {
	freshCommandCache(t)
	cmd, runs := countingCommand(t, "pw")
	a := AccountConfig{PasswordCommand: cmd}
	_, _ = a.IMAPPassword()
	a.ForgetIMAPPasswordCommand()
	_, _ = a.IMAPPassword()
	if n := runs(); n != 2 {
		t.Fatalf("command ran %d times, want 2 after the cached result was forgotten", n)
	}
}

// A dismissed unlock prompt must not come straight back on the next background
// sync, but it is asked again once the short retry window passes.
func TestAFailedRunIsKeptBrieflyThenRetried(t *testing.T) {
	freshCommandCache(t)
	runs := filepath.Join(t.TempDir(), "runs")
	a := AccountConfig{PasswordCommand: "echo run >> '" + runs + "'; exit 1"}
	count := func() int { data, _ := os.ReadFile(runs); return strings.Count(string(data), "run") }

	if _, err := a.IMAPPassword(); err == nil || !strings.Contains(err.Error(), "password command") {
		t.Fatalf("want a password command error, got %v", err)
	}
	_, _ = a.IMAPPassword()
	if count() != 1 {
		t.Fatalf("a fresh failure was retried at once: %d runs", count())
	}
	old := failedCommandRetryAfter
	failedCommandRetryAfter = 0
	t.Cleanup(func() { failedCommandRetryAfter = old })
	_, _ = a.IMAPPassword()
	if count() != 2 {
		t.Fatalf("an old failure was not retried: %d runs", count())
	}
}

func TestSMTPAuthPasswordPrecedence(t *testing.T) {
	freshCommandCache(t)
	cases := []struct {
		name string
		a    AccountConfig
		want string
	}{
		{"plain password", AccountConfig{Password: "imap"}, "imap"},
		{"separate SMTP password", AccountConfig{Password: "imap", SMTPPassword: "smtp"}, "smtp"},
		{"IMAP command, no SMTP password", AccountConfig{PasswordCommand: "echo from-cmd"}, "from-cmd"},
		{"SMTP command wins", AccountConfig{Password: "imap", SMTPPassword: "smtp", SMTPPasswordCommand: "echo smtp-cmd"}, "smtp-cmd"},
	}
	for _, c := range cases {
		if got, err := c.a.SMTPAuthPassword(); err != nil || got != c.want {
			t.Errorf("%s: SMTPAuthPassword = %q, %v; want %q", c.name, got, err, c.want)
		}
	}
	// A failed SMTP command never falls back to the IMAP password.
	failing := AccountConfig{Password: "imap", SMTPPasswordCommand: "exit 1"}
	if got, err := failing.SMTPAuthPassword(); err == nil || got != "" || !strings.Contains(err.Error(), "SMTP password command") {
		t.Fatalf("SMTPAuthPassword = %q, %v; want an SMTP password command error", got, err)
	}
}

func TestSaveNeverStoresAPasswordForACommandAccount(t *testing.T) {
	freshCommandCache(t)
	path := writeTestConfig(t, "")
	cfg := Config{Accounts: []AccountConfig{{
		ID: "acct-save", Name: "Work", User: "me@example.com",
		Password: "typed-into-form", PasswordCommand: "pass show mail/work",
		SMTPPassword: "typed-smtp", SMTPPasswordCommand: "pass show mail/smtp",
		IMAPHost: "imap.example.com", SMTPHost: "smtp.example.com",
	}}}
	if err := Save(cfg); err != nil {
		t.Fatalf("Save: %v", err)
	}
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	saved := string(data)
	if strings.Contains(saved, "typed-into-form") || strings.Contains(saved, "typed-smtp") {
		t.Fatalf("config.toml holds a password:\n%s", saved)
	}
	if !strings.Contains(saved, `password_command = "pass show mail/work"`) ||
		!strings.Contains(saved, `smtp_password_command = "pass show mail/smtp"`) {
		t.Fatalf("commands not kept:\n%s", saved)
	}
}

func TestRedactionCoversCommandPasswords(t *testing.T) {
	freshCommandCache(t)
	a := AccountConfig{PasswordCommand: "echo cmd-secret-123"}
	if _, err := a.IMAPPassword(); err != nil {
		t.Fatal(err)
	}
	got := RedactSecrets("LOGIN failed for cmd-secret-123", Config{Accounts: []AccountConfig{a}})
	if strings.Contains(got, "cmd-secret-123") {
		t.Fatalf("a password a command printed was not redacted: %q", got)
	}
}

func TestSMTPPasswordClearedIgnoresCommandAccounts(t *testing.T) {
	prev := Config{Accounts: []AccountConfig{{ID: "a", SMTPPassword: "smtp-secret"}}}
	if SMTPPasswordCleared(prev, AccountConfig{ID: "a", SMTPPasswordCommand: "pass show smtp"}) {
		t.Fatal("an account that reads its SMTP password from a command has not cleared it")
	}
}

// Once the TUI owns the terminal, a command that wants to prompt on it must
// fail at once. With the terminal still reachable it would print its prompt
// over the screen and stop on its first read until the timeout (#223).
func TestCommandsOffTheTerminalCannotOpenIt(t *testing.T) {
	freshCommandCache(t)
	old := passwordCommandTimeout
	passwordCommandTimeout = 5 * time.Second
	t.Cleanup(func() { passwordCommandTimeout = old })
	start := time.Now()
	_, _ = RunPasswordCommand(`read answer </dev/tty; echo "got-$answer"`)
	if took := time.Since(start); took > 2*time.Second {
		t.Fatalf("a command waiting on the terminal took %v to fail", took)
	}
	if pw, err := RunPasswordCommand(`if (: </dev/tty) 2>/dev/null; then echo has-tty; else echo no-tty; fi`); err != nil || pw != "no-tty" {
		t.Fatalf("command still has a controlling terminal: %q, %v", pw, err)
	}
}

func TestCommandPasswordOnTerminalRunsAfreshAndCaches(t *testing.T) {
	freshCommandCache(t)
	cmd, runs := countingCommand(t, "s3cret")
	if _, err := CommandPassword(cmd); err != nil {
		t.Fatal(err)
	}
	if pw, err := CommandPasswordOnTerminal(cmd); err != nil || pw != "s3cret" {
		t.Fatalf("CommandPasswordOnTerminal = %q, %v", pw, err)
	}
	if got := runs(); got != 2 {
		t.Fatalf("ran %d times, want 2: the form must not reuse a cached result", got)
	}
	if pw, err := CommandPassword(cmd); err != nil || pw != "s3cret" || runs() != 2 {
		t.Fatalf("the connection must reuse the form's result: %q, %v, %d runs", pw, err, runs())
	}
}

func TestRunCommandPasswordsOnTerminalNamesTheFailingCommand(t *testing.T) {
	freshCommandCache(t)
	a := AccountConfig{PasswordCommand: "echo ok", SMTPPasswordCommand: "exit 3"}
	if err := a.RunCommandPasswordsOnTerminal(); err == nil || !strings.Contains(err.Error(), "SMTP password command") {
		t.Fatalf("want the SMTP command blamed, got %v", err)
	}
}

func TestFirstLineAndTruncateBoundaries(t *testing.T) {
	if got := firstLine("\nabc"); got != "" {
		t.Fatalf("firstLine leading newline = %q, want empty", got)
	}
	if got := truncate("abc", 3); got != "abc" {
		t.Fatalf("truncate at exact length = %q, want abc", got)
	}
}

func TestRunCommandPasswordsOnTerminalSkipsMissingCommands(t *testing.T) {
	freshCommandCache(t)
	if err := (AccountConfig{}).RunCommandPasswordsOnTerminal(); err != nil {
		t.Fatalf("no commands returned error: %v", err)
	}
	if err := (AccountConfig{PasswordCommand: "echo ok"}).RunCommandPasswordsOnTerminal(); err != nil {
		t.Fatalf("password-only account returned error: %v", err)
	}
	if err := (AccountConfig{SMTPPasswordCommand: "echo ok"}).RunCommandPasswordsOnTerminal(); err != nil {
		t.Fatalf("smtp-only account returned error: %v", err)
	}
}

func TestRunPasswordCommandTimeoutKillsProcessGroup(t *testing.T) {
	freshCommandCache(t)
	old := passwordCommandTimeout
	passwordCommandTimeout = 500 * time.Millisecond
	t.Cleanup(func() { passwordCommandTimeout = old })
	pidFile := filepath.Join(t.TempDir(), "child.pid")
	start := time.Now()
	if _, err := RunPasswordCommand(`sleep 30 & echo $! > '` + pidFile + `'; wait`); err == nil {
		t.Fatal("want a timeout error")
	}
	if took := time.Since(start); took > 3*time.Second {
		t.Fatalf("timeout waited for the background child: %v", took)
	}
	raw, err := os.ReadFile(pidFile)
	if err != nil {
		t.Fatalf("background child pid file: %v", err)
	}
	pid, err := strconv.Atoi(strings.TrimSpace(string(raw)))
	if err != nil || pid <= 0 {
		t.Fatalf("background child pid %q: %v", raw, err)
	}
	deadline := time.Now().Add(2 * time.Second)
	for {
		out, err := exec.Command("ps", "-o", "stat=", "-p", strconv.Itoa(pid)).Output()
		state := strings.TrimSpace(string(out))
		if err != nil {
			var exitErr *exec.ExitError
			if errors.As(err, &exitErr) && exitErr.ExitCode() == 1 && state == "" {
				break
			}
			t.Fatalf("check background child %d: %v (state %q)", pid, err, state)
		}
		if state == "" || strings.HasPrefix(state, "Z") {
			break
		}
		if time.Now().After(deadline) {
			t.Fatalf("background child %d survived the timeout (state %q)", pid, state)
		}
		time.Sleep(10 * time.Millisecond)
	}
}

func TestRunPasswordCommandTerminalFlagRequiresRealTerminal(t *testing.T) {
	freshCommandCache(t)
	if pw, err := runPasswordCommand(`pgid=$(ps -o pgid= -p $$ | tr -d ' '); [ "$pgid" = "$$" ] && echo detached || echo attached`, true); err != nil || pw != "detached" {
		t.Fatalf("terminal=true without a tty must still detach: %q, %v", pw, err)
	}
}

func TestHasPasswordCommandAndForgetCommands(t *testing.T) {
	for _, tc := range []struct {
		a    AccountConfig
		want bool
	}{
		{AccountConfig{}, false},
		{AccountConfig{PasswordCommand: "echo imap"}, true},
		{AccountConfig{SMTPPasswordCommand: "echo smtp"}, true},
		{AccountConfig{PasswordCommand: "echo imap", SMTPPasswordCommand: "echo smtp"}, true},
	} {
		if got := tc.a.HasPasswordCommand(); got != tc.want {
			t.Errorf("HasPasswordCommand(%+v) = %v, want %v", tc.a, got, tc.want)
		}
	}
	freshCommandCache(t)
	commandCache.Lock()
	commandCache.m["imap-cmd"] = &commandResult{}
	commandCache.m["smtp-cmd"] = &commandResult{}
	commandCache.Unlock()
	a := AccountConfig{PasswordCommand: "imap-cmd", SMTPPasswordCommand: "smtp-cmd"}
	a.ForgetSMTPPasswordCommand()
	commandCache.Lock()
	_, smtpLeft := commandCache.m["smtp-cmd"]
	_, imapLeft := commandCache.m["imap-cmd"]
	commandCache.Unlock()
	if smtpLeft || !imapLeft {
		t.Fatalf("ForgetSMTPPasswordCommand left imap=%v smtp=%v", imapLeft, smtpLeft)
	}
	commandCache.Lock()
	commandCache.m["imap-cmd"] = &commandResult{}
	commandCache.m["smtp-cmd"] = &commandResult{}
	commandCache.Unlock()
	a.ForgetCommandPasswords()
	commandCache.Lock()
	_, imapLeft = commandCache.m["imap-cmd"]
	_, smtpLeft = commandCache.m["smtp-cmd"]
	commandCache.Unlock()
	if imapLeft || smtpLeft {
		t.Fatalf("ForgetCommandPasswords left imap=%v smtp=%v", imapLeft, smtpLeft)
	}
	// Without an SMTP command, an empty SMTPPassword falls back to the IMAP command.
	commandCache.Lock()
	commandCache.m["imap-cmd"] = &commandResult{}
	commandCache.Unlock()
	(AccountConfig{PasswordCommand: "imap-cmd"}).ForgetSMTPPasswordCommand()
	commandCache.Lock()
	_, imapLeft = commandCache.m["imap-cmd"]
	commandCache.Unlock()
	if imapLeft {
		t.Fatal("ForgetSMTPPasswordCommand did not fall back to the IMAP command")
	}
}

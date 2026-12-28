package ui

import (
	"context"
	"io"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/allisonhere/tidemail/internal/auth"
	"github.com/allisonhere/tidemail/internal/config"
	tea "github.com/charmbracelet/bubbletea"
	"golang.org/x/oauth2"
)

// Browser launch tests use a copy of this test binary as a fake browser.
// init runs before TestMain, so a child started as a browser writes a marker
// and exits with the requested behavior without entering the UI test suite.
func init() {
	if os.Getenv("TIDEMAIL_TEST_BROWSER_HELPER") != "1" {
		return
	}
	base := strings.TrimSuffix(filepath.Base(os.Args[0]), ".exe")
	switch base {
	case "tidemail-test-browser", "xdg-open", "open":
	default:
		return
	}
	marker := os.Getenv("TIDEMAIL_TEST_BROWSER_MARKER")
	if marker != "" {
		_ = os.WriteFile(marker, []byte(strings.Join(os.Args[1:], "\x00")), 0o600)
		_ = os.WriteFile(marker+".pid", []byte(strconv.Itoa(os.Getpid())), 0o600)
	}
	switch os.Getenv("TIDEMAIL_TEST_BROWSER_MODE") {
	case "exit1":
		os.Exit(1)
	case "sleep":
		time.Sleep(30 * time.Second)
		os.Exit(0)
	default:
		os.Exit(0)
	}
}

func browserTestHelper(t *testing.T, name, mode string) (string, string) {
	t.Helper()
	exe, err := os.Executable()
	if err != nil {
		t.Fatalf("executable: %v", err)
	}
	dir := t.TempDir()
	if name == "" {
		name = "tidemail-test-browser"
	}
	if runtimeIsWindows() {
		name += ".exe"
	}
	path := filepath.Join(dir, name)
	if err := os.Symlink(exe, path); err != nil {
		data, readErr := os.ReadFile(exe)
		if readErr != nil {
			t.Fatalf("read test binary: %v", readErr)
		}
		if writeErr := os.WriteFile(path, data, 0o700); writeErr != nil {
			t.Fatalf("copy test binary: %v", writeErr)
		}
	}
	marker := filepath.Join(dir, "marker")
	t.Setenv("TIDEMAIL_TEST_BROWSER_HELPER", "1")
	t.Setenv("TIDEMAIL_TEST_BROWSER_MODE", mode)
	t.Setenv("TIDEMAIL_TEST_BROWSER_MARKER", marker)
	// Under -race the Go runtime sleeps ~1 s at process exit unless disabled.
	t.Setenv("GORACE", strings.TrimSpace(os.Getenv("GORACE")+" atexit_sleep_ms=0"))
	return path, marker
}

func runtimeIsWindows() bool {
	return runtime.GOOS == "windows"
}

func TestGoogleBrowserLaunchFailure(t *testing.T) {
	browser, _ := browserTestHelper(t, "", "exit1")
	if err := launchSignInBrowser(context.Background(), browser, "https://example.com"); err == nil {
		t.Fatal("launcher exit failure was ignored")
	}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if err := launchSignInBrowser(ctx, browser, "https://example.com"); err != context.Canceled {
		t.Fatal("canceled attempt tried to launch browser")
	}
}

func TestGoogleSignInBrowserRejectsDisallowedTarget(t *testing.T) {
	browser, marker := browserTestHelper(t, "", "exit0")
	invalid := []string{
		"javascript:alert(1)",
		"file:///etc/passwd",
		"-a Calculator",
		"--help",
		"ms-settings:foo",
		"mailto:a@example.com",
		"https://",
		"",
		"https://example.com/\r\nX",
		"https://example.com/\x00",
	}
	for _, target := range invalid {
		t.Run(target, func(t *testing.T) {
			_ = os.Remove(marker)
			if err := launchSignInBrowser(context.Background(), browser, target); err == nil {
				t.Errorf("launchSignInBrowser(%q) was allowed", target)
			}
			if _, err := os.Stat(marker); err == nil {
				t.Errorf("disallowed target %q reached the browser", target)
			}
		})
	}
}

func TestGoogleSignInBrowserAllowedTarget(t *testing.T) {
	browser, marker := browserTestHelper(t, "", "exit0")
	const target = "https://accounts.google.com/o/oauth2/v2/auth?state=abc"
	if err := launchSignInBrowser(context.Background(), browser, target); err != nil {
		t.Fatalf("launchSignInBrowser: %v", err)
	}
	raw, err := os.ReadFile(marker)
	if err != nil {
		t.Fatalf("browser marker: %v", err)
	}
	if string(raw) != target {
		t.Fatalf("browser args = %q, want %q", raw, target)
	}
}

func TestGoogleSignInBrowserDefaultLauncher(t *testing.T) {
	if runtimeIsWindows() {
		t.Skip("platform default test uses xdg-open/open fake")
	}
	name := "xdg-open"
	want := "https://accounts.google.com/o/oauth2/v2/auth"
	if runtime.GOOS == "darwin" {
		name = "open"
		want = "--\x00" + want
	}
	browser, marker := browserTestHelper(t, name, "exit0")
	t.Setenv("PATH", filepath.Dir(browser)+string(os.PathListSeparator)+os.Getenv("PATH"))
	if err := launchSignInBrowser(context.Background(), "", "https://accounts.google.com/o/oauth2/v2/auth"); err != nil {
		t.Fatalf("launchSignInBrowser default: %v", err)
	}
	raw, err := os.ReadFile(marker)
	if err != nil {
		t.Fatalf("default browser marker: %v", err)
	}
	if string(raw) != want {
		t.Fatalf("default browser args = %q, want %q", raw, want)
	}
}

func TestGoogleSignInBrowserLaunchOutcomes(t *testing.T) {
	browser, marker := browserTestHelper(t, "", "exit1")
	if err := launchSignInBrowser(context.Background(), browser, "https://example.com"); err == nil {
		t.Fatal("non-zero exit was ignored")
	}
	if _, err := os.Stat(marker); err != nil {
		t.Fatalf("helper did not run: %v", err)
	}
	browser, _ = browserTestHelper(t, "", "exit0")
	if err := launchSignInBrowser(context.Background(), browser, "https://example.com"); err != nil {
		t.Fatalf("zero exit: %v", err)
	}
}

func TestGoogleSignInBrowserCancellation(t *testing.T) {
	browser, marker := browserTestHelper(t, "", "exit0")
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if err := launchSignInBrowser(ctx, browser, "https://example.com"); err != context.Canceled {
		t.Fatalf("pre-canceled error = %v; want context.Canceled", err)
	}
	if _, err := os.Stat(marker); err == nil {
		t.Fatal("pre-canceled attempt launched the browser")
	}
	browser, marker = browserTestHelper(t, "", "sleep")
	ctx, cancel = context.WithTimeout(context.Background(), 100*time.Millisecond)
	defer cancel()
	start := time.Now()
	err := launchSignInBrowser(ctx, browser, "https://example.com")
	if err != context.DeadlineExceeded {
		t.Fatalf("in-flight deadline error = %v; want context.DeadlineExceeded", err)
	}
	if elapsed := time.Since(start); elapsed > 1500*time.Millisecond {
		t.Fatalf("deadline returned after %v", elapsed)
	}
	pidRaw, readErr := os.ReadFile(marker + ".pid")
	if readErr == nil {
		if pid, convErr := strconv.Atoi(strings.TrimSpace(string(pidRaw))); convErr == nil {
			if p, findErr := os.FindProcess(pid); findErr == nil {
				_ = p.Kill()
			}
		}
	}
}

type googleTokenTransport func(*http.Request) (*http.Response, error)

func (f googleTokenTransport) RoundTrip(r *http.Request) (*http.Response, error) { return f(r) }

func mockGoogleBrowser(t *testing.T, browserErr error) *string {
	t.Helper()
	oldStart, oldOpen, oldCopy := startGoogleBrowser, openSignInBrowser, clipboardCopy
	t.Cleanup(func() { startGoogleBrowser, openSignInBrowser, clipboardCopy = oldStart, oldOpen, oldCopy })
	client := &http.Client{Transport: googleTokenTransport(func(r *http.Request) (*http.Response, error) {
		return &http.Response{StatusCode: 200, Header: http.Header{"Content-Type": {"application/json"}},
			Body: io.NopCloser(strings.NewReader(`{"access_token":"access","refresh_token":"refresh","token_type":"Bearer"}`))}, nil
	})}
	startGoogleBrowser = func(ctx context.Context, id, secret string) (*auth.GoogleBrowserFlow, error) {
		return auth.StartGoogleBrowserFlow(context.WithValue(ctx, oauth2.HTTPClient, client), id, secret)
	}
	opened := new(string)
	openSignInBrowser = func(ctx context.Context, browser, u string) error {
		if browser != "test-browser" {
			t.Errorf("configured browser was not used: %q", browser)
		}
		*opened = u
		return browserErr
	}
	clipboardCopy = func(string) error { return errStub("no clipboard") }
	return opened
}

func TestGoogleAutomaticSignInAndSave(t *testing.T) {
	opened := mockGoogleBrowser(t, nil)
	am := gmailFormManager()
	am.oauthBrowser = "test-browser"
	am, start, _ := am.startOAuthSignIn()
	defer func() { am.cancelOAuth() }()
	am, wait, _ := am.updateForm(start(), DefaultKeys)
	if !am.busy || am.oauthAwaitingCode || am.oauthBrowserFlow == nil || *opened == "" {
		t.Fatal("browser attempt not armed")
	}
	u, _ := url.Parse(*opened)
	q := u.Query()
	callback := q.Get("redirect_uri") + "?" + url.Values{"state": {q.Get("state")}, "code": {"test-code"}}.Encode()
	resp, err := http.Get(callback)
	if err != nil {
		t.Fatal(err)
	}
	resp.Body.Close()
	am, _, _ = am.updateForm(wait(), DefaultKeys)
	if !am.oauthSignedIn || am.oauthActive || am.busy || am.oauthRefreshToken != "refresh" {
		t.Fatal("automatic sign-in did not finish")
	}
	cfg := am.buildCfg()
	if !cfg.UsesGoogleOAuth2() || cfg.ClientID != "cid" || cfg.ClientSecret != "secret" || cfg.RefreshToken != "refresh" || cfg.Password != "" {
		t.Fatal("signed-in credentials not carried to account save")
	}
	am, save, _ := am.updateForm(tea.KeyMsg{Type: tea.KeyCtrlS}, DefaultKeys)
	if save == nil || !am.busy {
		t.Fatalf("Ctrl+S did not initiate save: %s", am.statusMsg)
	}
}

func TestGoogleManualFallback(t *testing.T) {
	for _, automaticFallback := range []bool{true, false} {
		t.Run(map[bool]string{true: "browser unavailable", false: "SSH manual shortcut"}[automaticFallback], func(t *testing.T) {
			var browserErr error
			if automaticFallback {
				browserErr = errStub("no browser")
			}
			mockGoogleBrowser(t, browserErr)
			am := gmailFormManager()
			am.oauthBrowser = "test-browser"
			am, start, _ := am.startOAuthSignIn()
			defer func() { am.cancelOAuth() }()
			am, wait, _ := am.updateForm(start(), DefaultKeys)
			attempt := am.oauthCtx
			if !automaticFallback {
				am, _, _ = am.updateForm(tea.KeyMsg{Type: tea.KeyCtrlP}, DefaultKeys)
			}
			if am.busy || !am.oauthAwaitingCode || am.oauthCtx != attempt {
				t.Fatal("manual fallback lost attempt")
			}
			am.oauthCodeInput.SetValue("not a valid code")
			am, _, _ = am.submitOAuthCode()
			if !am.oauthActive || am.busy {
				t.Fatal("invalid paste consumed attempt")
			}
			am.oauthCodeInput.SetValue("valid-code")
			am, cmd, _ := am.submitOAuthCode()
			if cmd != nil || !am.busy {
				t.Fatal("manual submission should use existing exchange worker")
			}
			am, _, _ = am.updateForm(wait(), DefaultKeys)
			if !am.oauthSignedIn {
				t.Fatalf("manual sign-in failed: %s", am.statusMsg)
			}
		})
	}
}

func TestGoogleListenerFailureFallsBack(t *testing.T) {
	oldStart, oldCopy := startGoogleBrowser, clipboardCopy
	t.Cleanup(func() { startGoogleBrowser, clipboardCopy = oldStart, oldCopy })
	startGoogleBrowser = func(context.Context, string, string) (*auth.GoogleBrowserFlow, error) {
		return nil, errStub("listen failed")
	}
	clipboardCopy = func(string) error { return nil }
	am := gmailFormManager()
	am, start, _ := am.startOAuthSignIn()
	am, timeout, _ := am.updateForm(start(), DefaultKeys)
	defer am.cancelOAuth()
	if !am.oauthAwaitingCode || am.oauthFlow == nil || timeout == nil {
		t.Fatal("no manual fallback")
	}
}

func TestGoogleBrowserCancelAndStaleReady(t *testing.T) {
	mockGoogleBrowser(t, nil)
	am := gmailFormManager()
	am.oauthBrowser = "test-browser"
	am, start, _ := am.startOAuthSignIn()
	ready := start().(googleBrowserReadyMsg)
	am, _, _ = am.updateForm(tea.KeyMsg{Type: tea.KeyEsc}, DefaultKeys)
	am, cmd, _ := am.updateForm(ready, DefaultKeys)
	if am.oauthActive || cmd != nil || am.busy {
		t.Fatal("late browser result revived canceled attempt")
	}
	if _, err := ready.flow.Wait(); err == nil {
		t.Fatal("stale browser listener not canceled")
	}
}

func TestGoogleFailureStates(t *testing.T) {
	for _, tc := range []struct {
		err  error
		want string
	}{
		{context.DeadlineExceeded, "TIMED OUT"},
		{errStub("access denied"), "ACCESS WAS DENIED"},
		{errStub("network failure secret-token"), "CHECK YOUR CONNECTION"},
		{nil, "NO REFRESH TOKEN"},
	} {
		am := gmailFormManager()
		am, _, _ = am.startOAuthSignIn()
		am, _, _ = am.updateForm(OAuth2DoneMsg{attempt: am.oauthCtx, Err: tc.err}, DefaultKeys)
		if am.oauthActive || am.busy || !strings.Contains(am.statusMsg, tc.want) || strings.Contains(am.statusMsg, "secret-token") {
			t.Fatalf("wrong failure state: %s", am.statusMsg)
		}
	}
}

func TestGmailDefaultWithoutCustomConfig(t *testing.T) {
	am := gmailFormManager()
	am.oauthCfg = config.OAuthConfig{}
	if !am.defaultUseOAuth() {
		t.Fatal("Gmail should default to OAuth regardless of custom configuration")
	}
}

package browser

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"reflect"
	"runtime"
	"testing"
	"time"
)

func TestCommand(t *testing.T) {
	const target = "https://example.com/support"
	tests := []struct {
		name       string
		goos       string
		configured string
		wantName   string
		wantArgs   []string
	}{
		{name: "linux", goos: "linux", wantName: "xdg-open", wantArgs: []string{target}},
		{name: "macOS", goos: "darwin", wantName: "open", wantArgs: []string{"--", target}},
		{name: "Windows", goos: "windows", wantName: "rundll32", wantArgs: []string{"url.dll,FileProtocolHandler", target}},
		{name: "configured", goos: "linux", configured: "firefox", wantName: "firefox", wantArgs: []string{target}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			name, args, err := Command(tt.goos, tt.configured, target)
			if err != nil {
				t.Fatalf("Command() error: %v", err)
			}
			if name != tt.wantName || !reflect.DeepEqual(args, tt.wantArgs) {
				t.Fatalf("Command() = %q, %#v; want %q, %#v", name, args, tt.wantName, tt.wantArgs)
			}
		})
	}
}

func TestCommandRejectsUnsupportedPlatformAndEmptyTarget(t *testing.T) {
	if _, _, err := Command("plan9", "", "https://example.com"); err == nil {
		t.Fatal("expected unsupported platform error")
	}
	if _, _, err := Command("linux", "", "  "); err == nil {
		t.Fatal("expected empty target error")
	}
}

func TestOpenReturnsLauncherFailureWithoutLaunchingBrowser(t *testing.T) {
	wantErr := errors.New("launcher failed")
	original := startCommand
	t.Cleanup(func() { startCommand = original })
	startCommand = func(string, ...string) error { return wantErr }

	if err := Open("test-browser", "https://example.com"); !errors.Is(err, wantErr) {
		t.Fatalf("Open() error = %v; want %v", err, wantErr)
	}
}

func TestOpenRefusesAnythingButWebAndMailLinks(t *testing.T) {
	original := startCommand
	t.Cleanup(func() { startCommand = original })
	var started []string
	startCommand = func(_ string, args ...string) error { started = append(started, args...); return nil }

	for _, target := range []string{"file:///etc/passwd", "javascript:alert(1)", "-a Calculator", "--help", "/tmp/x.desktop", "ms-settings:", "smb://host/x", ""} {
		if err := Open("firefox", target); err == nil {
			t.Errorf("Open(%q) was allowed", target)
		}
	}
	if len(started) != 0 {
		t.Fatalf("a refused target reached the browser: %q", started)
	}
	want := []string{"https://example.com/%zz", "HTTP://EXAMPLE.COM", "mailto:a@example.com"}
	for _, target := range want {
		if err := Open("firefox", target); err != nil {
			t.Errorf("Open(%q): %v", target, err)
		}
	}
	if !reflect.DeepEqual(started, want) {
		t.Fatalf("opened %q, want %q", started, want)
	}
	if err := OpenLocalFile("firefox", "-a Calculator"); err == nil {
		t.Error("OpenLocalFile accepted an option")
	}
}

func TestCommandMacOSUsesEndOfOptions(t *testing.T) {
	const target = "https://accounts.google.com/o/oauth2/auth"
	name, args, err := Command("darwin", "", target)
	if err != nil {
		t.Fatalf("Command() error: %v", err)
	}
	if name != "open" || !reflect.DeepEqual(args, []string{"--", target}) {
		t.Fatalf("Command() = %q, %#v; want %q, %#v", name, args, "open", []string{"--", target})
	}
}

func TestCommandPlatformMatrix(t *testing.T) {
	const target = "https://example.com/auth"
	tests := []struct {
		name       string
		goos       string
		configured string
		target     string
		wantName   string
		wantArgs   []string
		wantErr    bool
	}{
		{name: "linux", goos: "linux", target: target, wantName: "xdg-open", wantArgs: []string{target}},
		{name: "windows", goos: "windows", target: target, wantName: "rundll32", wantArgs: []string{"url.dll,FileProtocolHandler", target}},
		{name: "configured", goos: "linux", configured: "firefox", target: target, wantName: "firefox", wantArgs: []string{target}},
		{name: "configured trims", goos: "linux", configured: "  firefox  ", target: "  " + target + "  ", wantName: "firefox", wantArgs: []string{target}},
		{name: "unknown OS", goos: "plan9", target: target, wantErr: true},
		{name: "empty target", goos: "linux", target: "  ", wantErr: true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			name, args, err := Command(tt.goos, tt.configured, tt.target)
			if tt.wantErr {
				if err == nil {
					t.Fatalf("Command() = %q, %#v; want error", name, args)
				}
				return
			}
			if err != nil {
				t.Fatalf("Command() error: %v", err)
			}
			if name != tt.wantName || !reflect.DeepEqual(args, tt.wantArgs) {
				t.Fatalf("Command() = %q, %#v; want %q, %#v", name, args, tt.wantName, tt.wantArgs)
			}
		})
	}
}

func TestCommandConfiguredDarwin(t *testing.T) {
	const target = "https://example.com/auth"
	name, args, err := Command("darwin", "firefox", target)
	if err != nil {
		t.Fatalf("Command() error: %v", err)
	}
	if name != "firefox" || !reflect.DeepEqual(args, []string{target}) {
		t.Fatalf("Command() = %q, %#v; want %q, %#v", name, args, "firefox", []string{target})
	}
}

func TestOpenBoundaryMatrix(t *testing.T) {
	original := startCommand
	t.Cleanup(func() { startCommand = original })
	var got [][]string
	startCommand = func(name string, args ...string) error {
		got = append(got, append([]string{name}, args...))
		return nil
	}
	invalid := []string{
		"file:///etc/passwd",
		"javascript:alert(1)",
		"-a Calculator",
		"--help",
		"ms-settings:foo",
		"",
		"https://",
		"mailto:",
		"https:///x",
		"http:///x",
		"https://example.com/\r\nX",
		"https://example.com/\x00",
	}
	for _, target := range invalid {
		t.Run("reject "+target, func(t *testing.T) {
			if err := Open("firefox", target); err == nil {
				t.Errorf("Open(%q) was allowed", target)
			}
		})
	}
	if len(got) != 0 {
		t.Fatalf("invalid target reached launcher: %q", got)
	}
	allowed := []struct {
		target string
		want   string
	}{
		{"https://example.com/%zz", "https://example.com/%zz"},
		{"HTTP://EXAMPLE.COM", "HTTP://EXAMPLE.COM"},
		{"mailto:a@example.com", "mailto:a@example.com"},
		{"  https://example.com  ", "https://example.com"},
	}
	for _, tc := range allowed {
		t.Run("allow "+tc.want, func(t *testing.T) {
			got = nil
			if err := Open("firefox", tc.target); err != nil {
				t.Fatalf("Open(%q): %v", tc.target, err)
			}
			want := [][]string{{"firefox", tc.want}}
			if !reflect.DeepEqual(got, want) {
				t.Fatalf("launched %q, want %q", got, want)
			}
		})
	}
}

func TestOpenLocalFileBoundary(t *testing.T) {
	if runtime.GOOS != "linux" {
		t.Skip("mocking the Linux platform opener")
	}
	dir := t.TempDir()
	marker := filepath.Join(dir, "marker")
	t.Setenv("TIDEMAIL_BROWSER_MARKER", marker)
	t.Setenv("PATH", dir)
	script := "#!/bin/sh\nprintf '%s' \"$1\" > \"$TIDEMAIL_BROWSER_MARKER\"\nexit 0\n"
	if err := os.WriteFile(filepath.Join(dir, "xdg-open"), []byte(script), 0700); err != nil {
		t.Fatal(err)
	}
	invalid := []string{"", "relative.html", "-a Calculator", "--help", `\\server\share\file.html`, `//server/share/file.html`, "file:///etc/passwd", "/tmp/file\rX", "/tmp/file\x00"}
	for _, target := range invalid {
		t.Run("reject "+target, func(t *testing.T) {
			_ = os.Remove(marker)
			if err := OpenLocalFile("", target); err == nil {
				t.Errorf("OpenLocalFile(%q) was allowed", target)
			}
			if _, err := os.Stat(marker); err == nil {
				t.Errorf("invalid OpenLocalFile(%q) reached the launcher", target)
			}
		})
	}
	valid := filepath.Join(dir, "mail.html")
	if err := os.WriteFile(valid, []byte("<p>hi</p>"), 0600); err != nil {
		t.Fatal(err)
	}
	if err := OpenLocalFile("", valid); err != nil {
		t.Fatalf("OpenLocalFile(%q): %v", valid, err)
	}
	raw, err := os.ReadFile(marker)
	if err != nil {
		t.Fatalf("launcher marker: %v", err)
	}
	if string(raw) != valid {
		t.Fatalf("launcher got %q, want %q", raw, valid)
	}
}

func TestOpenContextBoundary(t *testing.T) {
	original := runAndWait
	t.Cleanup(func() { runAndWait = original })
	calls := 0
	var gotName string
	var gotArgs []string
	runAndWait = func(_ context.Context, name string, args ...string) error {
		calls++
		gotName = name
		gotArgs = append([]string(nil), args...)
		return nil
	}
	var nilContext context.Context
	if err := OpenContext(nilContext, "firefox", "https://example.com"); err == nil {
		t.Error("OpenContext accepted nil context")
	}
	for _, target := range []string{"mailto:a@example.com", "javascript:alert(1)", "-a Calculator", "", "https://", "https:///x", "https://x\r\nY"} {
		if err := OpenContext(context.Background(), "firefox", target); err == nil {
			t.Errorf("OpenContext(%q) was allowed", target)
		}
	}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if err := OpenContext(ctx, "firefox", "https://example.com"); !errors.Is(err, context.Canceled) {
		t.Fatalf("canceled OpenContext error = %v; want context.Canceled", err)
	}
	if calls != 0 {
		t.Fatalf("refused or canceled target reached launcher %d times", calls)
	}
	if err := OpenContext(context.Background(), "firefox", "  https://example.com  "); err != nil {
		t.Fatalf("OpenContext(valid): %v", err)
	}
	if calls != 1 || gotName != "firefox" || !reflect.DeepEqual(gotArgs, []string{"https://example.com"}) {
		t.Fatalf("launcher calls=%d name=%q args=%q; want 1 firefox [https://example.com]", calls, gotName, gotArgs)
	}
}

func TestOpenLocalFileLauncher(t *testing.T) {
	if runtime.GOOS != "linux" {
		t.Skip("mocking the Linux platform opener")
	}
	dir := t.TempDir()
	t.Setenv("PATH", dir)
	if err := OpenLocalFile("", "/tmp/email.html"); err == nil {
		t.Fatal("missing opener must fail")
	}
	launcher := filepath.Join(dir, "xdg-open")
	if err := os.WriteFile(launcher, []byte("#!/bin/sh\nexit 7\n"), 0700); err != nil {
		t.Fatal(err)
	}
	if err := OpenLocalFile("", "/tmp/email.html"); err == nil {
		t.Fatal("opener exit failure must be reported")
	}
	if err := os.WriteFile(launcher, []byte("#!/bin/sh\nexec /bin/sleep 3\n"), 0700); err != nil {
		t.Fatal(err)
	}
	start := time.Now()
	if err := OpenLocalFile("", "/tmp/email.html"); err != nil {
		t.Fatal(err)
	}
	if elapsed := time.Since(start); elapsed >= 3*time.Second {
		t.Fatalf("waited for browser exit: %v", elapsed)
	}
}

// Package browser opens external URLs with the user's configured or platform
// default browser.
package browser

import (
	"context"
	"fmt"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"time"
)

var startCommand = func(name string, args ...string) error {
	return exec.Command(name, args...).Start()
}

var runAndWait = func(ctx context.Context, name string, args ...string) error {
	cmd := exec.Command(name, args...)
	if err := cmd.Start(); err != nil {
		return err
	}
	exited := make(chan error, 1)
	go func() { exited <- cmd.Wait() }()
	timer := time.NewTimer(2 * time.Second)
	defer timer.Stop()
	select {
	case err := <-exited:
		return err
	case <-timer.C:
		return nil
	case <-ctx.Done():
		return ctx.Err()
	}
}

// Command returns the browser command for a target on the supplied platform.
// A configured command takes precedence over the platform default. It only
// formats argv; callers validate the target at their boundary first.
func Command(goos, configured, target string) (string, []string, error) {
	target = strings.TrimSpace(target)
	if target == "" {
		return "", nil, fmt.Errorf("browser target is empty")
	}
	if configured = strings.TrimSpace(configured); configured != "" {
		return configured, []string{target}, nil
	}
	switch goos {
	case "darwin":
		return "open", []string{"--", target}, nil
	case "windows":
		return "rundll32", []string{"url.dll,FileProtocolHandler", target}, nil
	case "linux":
		return "xdg-open", []string{target}, nil
	default:
		return "", nil, fmt.Errorf("opening a browser is unsupported on %s", goos)
	}
}

// Open opens a web address or a mailto link without waiting for the browser
// process to exit. Anything else is refused: the platform opener would start
// whatever program handles it, or read a leading dash as an option.
func Open(configured, target string) error {
	target = strings.TrimSpace(target)
	if !isWebTarget(target) {
		return fmt.Errorf("refusing to open %q: only http, https and mailto links can be opened", target)
	}
	name, args, err := Command(runtime.GOOS, configured, target)
	if err != nil {
		return err
	}
	return startCommand(name, args...)
}

// OpenContext opens an http or https address and notices an early launcher
// failure, cancelling before launch when ctx is done. It is for callers that
// need to report a browser launch error rather than fire-and-forget.
func OpenContext(ctx context.Context, configured, target string) error {
	if ctx == nil {
		return fmt.Errorf("browser: nil context")
	}
	if err := ctx.Err(); err != nil {
		return err
	}
	target = strings.TrimSpace(target)
	if !isHTTPTarget(target) {
		return fmt.Errorf("refusing to open %q: only http and https links can be opened", target)
	}
	name, args, err := Command(runtime.GOOS, configured, target)
	if err != nil {
		return err
	}
	return runAndWait(ctx, name, args...)
}

func hasControl(target string) bool {
	return strings.ContainsAny(target, "\r\n\x00")
}

func isHTTPTarget(target string) bool {
	target = strings.ToLower(target)
	if hasControl(target) {
		return false
	}
	for _, prefix := range []string{"https://", "http://"} {
		if strings.HasPrefix(target, prefix) {
			rest := target[len(prefix):]
			return rest != "" && !strings.HasPrefix(rest, "/")
		}
	}
	return false
}

func isWebTarget(target string) bool {
	target = strings.ToLower(strings.TrimSpace(target))
	if hasControl(target) {
		return false
	}
	if isHTTPTarget(target) {
		return true
	}
	return strings.HasPrefix(target, "mailto:") && len(target) > len("mailto:")
}

// OpenLocalFile opens the file at the absolute path target, using the configured command when set,
// and also notices early launcher failures. It waits at most two seconds, even
// if the browser process stays open.
func OpenLocalFile(configured, target string) error {
	if hasControl(target) ||
		strings.HasPrefix(target, `\\`) || strings.HasPrefix(target, "//") ||
		!filepath.IsAbs(target) {
		return fmt.Errorf("refusing to open %q: not a safe absolute path", target)
	}
	name, args, err := Command(runtime.GOOS, configured, target)
	if err != nil {
		return err
	}
	return runAndWait(context.Background(), name, args...)
}

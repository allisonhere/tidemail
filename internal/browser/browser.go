// Package browser opens external URLs with the user's configured or platform
// default browser.
package browser

import (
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

// Command returns the browser command for a target on the supplied platform.
// A configured command takes precedence over the platform default.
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
		return "open", []string{target}, nil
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
	if !isWebTarget(target) {
		return fmt.Errorf("refusing to open %q: only http, https and mailto links can be opened", target)
	}
	name, args, err := Command(runtime.GOOS, configured, target)
	if err != nil {
		return err
	}
	return startCommand(name, args...)
}

func isWebTarget(target string) bool {
	target = strings.ToLower(strings.TrimSpace(target))
	for _, prefix := range []string{"https://", "http://", "mailto:"} {
		if strings.HasPrefix(target, prefix) {
			return true
		}
	}
	return false
}

// OpenLocalFile opens the file at the absolute path target, using the configured command when set,
// and also notices early launcher failures. It waits at most two seconds, even
// if the browser process stays open.
func OpenLocalFile(configured, target string) error {
	if !filepath.IsAbs(target) {
		return fmt.Errorf("refusing to open %q: not an absolute path", target)
	}
	name, args, err := Command(runtime.GOOS, configured, target)
	if err != nil {
		return err
	}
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
	}
}

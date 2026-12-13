//go:build !windows

package imap

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/allisonhere/tidemail/internal/config"
)

// A password command's result is reused across connections, and a password the
// server rejects is asked for again: rotating it in the password manager must
// not need a restart.
func TestPasswordCommandIsCachedAndRefreshedAfterARejection(t *testing.T) {
	config.SetPasswordCommandTerminal(false)
	port, cleanup := startTestServer(t)
	defer cleanup()

	dir := t.TempDir()
	secret := filepath.Join(dir, "secret")
	runs := filepath.Join(dir, "runs")
	if err := os.WriteFile(secret, []byte("old-password\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	cfg := config.AccountConfig{
		IMAPHost: "127.0.0.1", IMAPPort: port, User: "testuser",
		PasswordCommand: "echo run >> '" + runs + "'; cat '" + secret + "'",
	}
	t.Cleanup(cfg.ForgetCommandPasswords)
	count := func() int { data, _ := os.ReadFile(runs); return strings.Count(string(data), "run") }
	connect := func() error {
		ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		c := New(cfg)
		err := c.Connect(ctx)
		if err == nil {
			c.Close()
		}
		return err
	}

	if err := connect(); err == nil {
		t.Fatal("the old password should be rejected")
	}
	// The person updates the entry in their password manager.
	if err := os.WriteFile(secret, []byte("testpass\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := connect(); err != nil {
		t.Fatalf("after the rejection the command should run again: %v", err)
	}
	if err := connect(); err != nil {
		t.Fatalf("reconnect: %v", err)
	}
	if n := count(); n != 2 {
		t.Fatalf("command ran %d times, want 2 (once per password, cached in between)", n)
	}
}

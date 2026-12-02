package db

import (
	"os"
	"path/filepath"
	"runtime"
	"testing"
)

func TestOpenKeepsTheCachePrivate(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("Unix permission bits")
	}
	data := t.TempDir()
	t.Setenv("XDG_DATA_HOME", data)
	dir := filepath.Join(data, "tidemail")
	check := func(when string) {
		t.Helper()
		if info, err := os.Stat(dir); err != nil || info.Mode().Perm() != 0o700 {
			t.Errorf("%s: data dir = %v, %v; want 0700", when, info, err)
		}
		for _, name := range []string{"mail.db", "mail.db-wal", "mail.db-shm"} {
			info, err := os.Stat(filepath.Join(dir, name))
			if os.IsNotExist(err) {
				continue // SQLite creates -wal and -shm only while the database is open
			}
			if err != nil || info.Mode().Perm() != 0o600 {
				t.Errorf("%s: %s = %v, %v; want 0600", when, name, info, err)
			}
		}
	}

	d, err := Open()
	if err != nil {
		t.Fatal(err)
	}
	check("fresh install")
	if err := d.Close(); err != nil {
		t.Fatal(err)
	}

	// A cache made by an earlier version is world-readable; opening it fixes that.
	if err := os.Chmod(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.Chmod(filepath.Join(dir, "mail.db"), 0o644); err != nil {
		t.Fatal(err)
	}
	d, err = Open()
	if err != nil {
		t.Fatal(err)
	}
	defer d.Close()
	check("existing install")
}

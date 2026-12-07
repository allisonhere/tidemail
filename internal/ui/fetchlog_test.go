package ui

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/allisonhere/tidemail/internal/config"
)

// fetch.log is appended to forever; past the cap it is rotated to fetch.log.1
// so it can't grow without bound.
func TestFetchLogIsRotatedPastItsSizeCap(t *testing.T) {
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	path, err := config.LogPath()
	if err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, make([]byte, maxFetchLogBytes+1), 0o600); err != nil {
		t.Fatal(err)
	}

	logIdle("hello %d", 1)

	info, err := os.Stat(path)
	if err != nil || info.Size() > 1024 {
		t.Fatalf("fetch.log should have restarted small, got %v (err %v)", info, err)
	}
	if old, err := os.Stat(path + ".1"); err != nil || old.Size() <= int64(maxFetchLogBytes) {
		t.Fatalf("the old log should be kept as fetch.log.1, got %v (err %v)", old, err)
	}
}

// A sync that never finishes writes no "fetch" line, so its steps are logged
// as they happen: the log of a hung first sync ends at its last step.
func TestSyncPhasesAreLoggedAsTheyHappen(t *testing.T) {
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	path, err := config.LogPath()
	if err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		t.Fatal(err)
	}
	logSyncPhase("Work", "INBOX", "start", 0, 0, nil)
	logSyncPhase("Work", "INBOX", "state", 65000, 1500*time.Millisecond, nil)
	logSyncPhase("Work", "INBOX", "state", 0, 5*time.Second, errors.New("fetch state: i/o timeout"))

	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{
		"fetch-start\taccount=Work mailbox=INBOX\n",
		"fetch-state\taccount=Work mailbox=INBOX msgs=65000 took=1.5s\n",
		`fetch-state` + "\t" + `account=Work mailbox=INBOX msgs=0 took=5s error="fetch state: i/o timeout"`,
	} {
		if !strings.Contains(string(data), want) {
			t.Errorf("fetch.log lacks %q:\n%s", want, data)
		}
	}
}

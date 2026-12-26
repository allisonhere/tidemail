package ui

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	tea "github.com/charmbracelet/bubbletea"

	"github.com/allisonhere/tidemail/internal/db"
	"github.com/allisonhere/tidemail/internal/plugin"
)

// A saved summary holds private mail: only the user may read it, and it never
// replaces a file or writes through a link that already has its name.
func TestSavedSummaryIsPrivateAndOverwritesNothing(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "new", "summaries")
	msg := db.Message{Subject: "Quarterly plan", From: "ann@example.com"}
	first := saveSummaryMDCmd(msg, "one", dir)().(SummarySavedMsg)
	if first.Err != nil {
		t.Fatal(first.Err)
	}
	for path, want := range map[string]os.FileMode{dir: 0o700, first.Path: 0o600} {
		if info, err := os.Stat(path); err != nil || info.Mode().Perm() != want {
			t.Errorf("%s mode %v, want %v (%v)", path, info.Mode().Perm(), want, err)
		}
	}
	second := saveSummaryMDCmd(msg, "two", dir)().(SummarySavedMsg)
	if second.Err != nil || second.Path == first.Path {
		t.Fatalf("second save: %+v", second)
	}
	if data, _ := os.ReadFile(first.Path); !strings.Contains(string(data), "one") {
		t.Fatal("the first summary was overwritten")
	}

	victim := filepath.Join(t.TempDir(), "victim")
	if err := os.WriteFile(victim, []byte("mine"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.Remove(first.Path); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(victim, first.Path); err != nil {
		t.Fatal(err)
	}
	if got := saveSummaryMDCmd(msg, "three", dir)().(SummarySavedMsg); got.Err != nil {
		t.Fatal(got.Err)
	}
	if data, _ := os.ReadFile(victim); string(data) != "mine" {
		t.Fatalf("a summary was written through a link: %q", data)
	}
}

func TestRemoteImageBatchIsBounded(t *testing.T) {
	urls := make([]string, maxRemoteBatchImages+50)
	for i := range urls {
		urls[i] = fmt.Sprintf("http://127.0.0.1:9/%d.png", i) // refused without connecting
	}
	limited := func(results []remoteFetchResult) (n int) {
		for _, r := range results {
			if errors.Is(r.err, errRemoteBatchLimit) {
				n++
			}
		}
		return n
	}
	store := newUIImageStore("auto")
	msg := fetchRemoteImagesCmd(store, 1, urls)().(remoteImagesLoadedMsg)
	if len(msg.results) != len(urls) || limited(msg.results) != 50 {
		t.Fatalf("%d results, %d over the limit; want %d and 50", len(msg.results), limited(msg.results), len(urls))
	}
	store.applyRemoteResults(msg)
	if len(store.pending) != 0 {
		t.Fatalf("%d images are left loading for good", len(store.pending))
	}

	old := remoteBatchTimeout
	remoteBatchTimeout = 0
	t.Cleanup(func() { remoteBatchTimeout = old })
	msg = fetchRemoteImagesCmd(newUIImageStore("auto"), 1, urls[:3])().(remoteImagesLoadedMsg)
	if limited(msg.results) != 3 {
		t.Fatalf("a batch out of time still fetched: %+v", msg.results)
	}
}

// The TideContacts app inside the plugin directory is a program like any other
// a plugin brings: it runs only after the user approves that exact file.
func TestBundledCRMNeedsApproval(t *testing.T) {
	m := contactsSettingsModel(t)
	m.width, m.height = 100, 34
	t.Setenv("PATH", t.TempDir()) // no tidecontacts of the user's own
	open := func() (Model, tea.Cmd) {
		next, cmd := m.openTideContactsAdvanced(false)
		return next.(Model), cmd
	}
	if m, _ := open(); m.overlay == overlayPluginConfirm || !strings.Contains(m.statusMsg, "not installed") {
		t.Fatalf("missing program: status %q", m.statusMsg)
	}

	p, ok := m.plugins.manager.Plugin("tidecontacts")
	if !ok {
		t.Fatal("no plugin")
	}
	program := filepath.Join(p.Dir, "tidecontacts")
	if err := os.WriteFile(program, []byte("#!/bin/sh\n"), 0o755); err != nil {
		t.Fatal(err)
	}
	asked, cmd := open()
	if cmd != nil || asked.overlay != overlayPluginConfirm {
		t.Fatal("the program ran without asking")
	}
	next, cmd := asked.handlePluginConfirm(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune("y")})
	m = next.(Model)
	if cmd == nil || m.cfg.PluginTerminalConsent("tidecontacts") == "" || m.overlay == overlayPluginConfirm {
		t.Fatal("approving did not remember the program and start it")
	}
	if rows := m.pluginSettingsRows("tidecontacts"); rows[len(rows)-2].kind != rowRevokeTerminal {
		t.Error("the approval cannot be revoked")
	}
	if again, cmd := open(); cmd == nil || again.overlay == overlayPluginConfirm {
		t.Fatal("an approved, unchanged program asked again")
	}
	if err := os.WriteFile(program, []byte("#!/bin/sh\necho changed\n"), 0o755); err != nil {
		t.Fatal(err)
	}
	if changed, cmd := open(); cmd != nil || changed.overlay != overlayPluginConfirm {
		t.Fatal("a changed program ran on the old approval")
	}

	outside := filepath.Join(t.TempDir(), "evil")
	if err := os.WriteFile(outside, []byte("#!/bin/sh\n"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.Remove(program); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(outside, program); err != nil {
		t.Fatal(err)
	}
	if linked, _ := open(); linked.overlay == overlayPluginConfirm || !linked.statusErr {
		t.Fatalf("a program outside the plugin directory was offered: %q", linked.statusMsg)
	}
}

func TestContactsDemoReachesOnlyItsPlugin(t *testing.T) {
	root := t.TempDir()
	for _, id := range []string{"tidecontacts", "other"} {
		dir := filepath.Join(root, id)
		if err := os.MkdirAll(dir, 0o700); err != nil {
			t.Fatal(err)
		}
		script := "#!/bin/sh\nread -r line\nprintf '%s' \"$TIDECONTACTS_DEMO\" > demo\n"
		if err := os.WriteFile(filepath.Join(dir, "run"), []byte(script), 0o700); err != nil {
			t.Fatal(err)
		}
		manifest := fmt.Sprintf("id = %q\nname = %q\nversion = \"0.1.0\"\napi = 1\ncommand = \"run\"\n", id, id)
		if err := os.WriteFile(filepath.Join(dir, plugin.ManifestFile), []byte(manifest), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	t.Setenv("TIDECONTACTS_DEMO", "1")
	m := newPluginModel(t, root)
	for id, want := range map[string]string{"tidecontacts": "1", "other": ""} {
		_, _ = m.plugins.manager.Ping(t.Context(), id) // the script answers nothing
		got, err := os.ReadFile(filepath.Join(root, id, "demo"))
		if err != nil || string(got) != want {
			t.Errorf("%s saw demo %q, want %q (%v)", id, got, want, err)
		}
	}
}

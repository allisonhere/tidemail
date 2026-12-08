package ecosystem

import (
	"bytes"
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/allisonhere/tidewire"
	"github.com/allisonhere/tidewire/discovery"
	"github.com/allisonhere/tidewire/svc"

	"github.com/allisonhere/tidemail/internal/config"
	"github.com/allisonhere/tidemail/internal/db"
)

// scratchDir returns a short private directory: a Unix socket path must fit
// in about 100 bytes.
func scratchDir(t *testing.T) string {
	t.Helper()
	dir, err := os.MkdirTemp("/tmp", "tm-")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { os.RemoveAll(dir) })
	return dir
}

func TestRuntimeServesOverARealSocketAndCleansUp(t *testing.T) {
	f := newFixture(t, map[string][]string{"tidecal": allScopes})
	ref := f.add(db.Message{MessageID: "<rt@x>", Subject: "Over the wire", From: "a@x.org"})
	dir := scratchDir(t)
	rt, err := Start(context.Background(), f.svc, filepath.Join(dir, "run"))
	if err != nil {
		t.Fatal(err)
	}
	sock := filepath.Join(dir, "run", "tidemail.sock")
	if rt.Socket != sock {
		t.Fatalf("socket = %s", rt.Socket)
	}
	if fi, err := os.Stat(sock); err != nil || fi.Mode().Perm() != 0o600 {
		t.Fatalf("socket: %v %v", fi, err)
	}
	var pres discovery.Presence
	b, err := os.ReadFile(filepath.Join(dir, "run", "tidemail.json"))
	if err != nil || json.Unmarshal(b, &pres) != nil || pres.App != "tidemail" || pres.Socket != sock || pres.PID != os.Getpid() {
		t.Fatalf("presence: %s %v", b, err)
	}

	c, err := tidewire.DialUnix(context.Background(), sock, tidewire.ClientOptions{App: "tidecal"})
	if err != nil {
		t.Fatal(err)
	}
	res, err := svc.Do[svc.MailSearchResult](context.Background(), c, svc.MMailSearch, svc.MailSearchParams{Query: "wire"})
	if err != nil || len(res.Items) != 1 || res.Items[0].Ref != ref {
		t.Fatalf("search over the socket: %+v %v", res, err)
	}

	// A second service on the same socket is refused and leaves the first alone.
	if _, err := Start(context.Background(), f.svc, filepath.Join(dir, "run")); err == nil {
		t.Fatal("a live listener must not be replaced")
	}
	if _, err := svc.Do[svc.MailSearchResult](context.Background(), c, svc.MMailSearch, svc.MailSearchParams{Query: "wire"}); err != nil {
		t.Fatalf("the first service stopped serving: %v", err)
	}

	rt.Stop()
	for _, name := range []string{"tidemail.sock", "tidemail.json"} {
		if _, err := os.Stat(filepath.Join(dir, "run", name)); !os.IsNotExist(err) {
			t.Errorf("%s left behind: %v", name, err)
		}
	}
	select {
	case <-c.Done():
	case <-time.After(2 * time.Second):
		t.Fatal("stopping must end open sessions")
	}
}

func TestRuntimeRefusesAnOpenDirectory(t *testing.T) {
	f := newFixture(t, nil)
	dir := filepath.Join(scratchDir(t), "run")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.Chmod(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	if _, err := Start(context.Background(), f.svc, dir); err == nil {
		t.Fatal("a directory other users can enter must be refused")
	}
}

func TestManifestIsInstalledAtomicallyAndMatchesWhatDiscoveryReads(t *testing.T) {
	apps := filepath.Join(scratchDir(t), "apps.d")
	t.Setenv("TIDE_APPS_DIR", apps)
	exe := filepath.Join(scratchDir(t), "tidemail")
	if err := os.WriteFile(exe, []byte("#!/bin/sh\n"), 0o755); err != nil {
		t.Fatal(err)
	}
	path, err := InstallManifest(NewManifest(exe))
	if err != nil || path != filepath.Join(apps, "tidemail.json") {
		t.Fatalf("%q %v", path, err)
	}
	if fi, _ := os.Stat(path); fi.Mode().Perm() != 0o600 {
		t.Fatalf("mode %v", fi.Mode().Perm())
	}
	sts := discovery.Scan(context.Background(), discovery.Options{RuntimeDir: scratchDir(t), ManifestDir: apps, LookPath: func(string) (string, error) { return "", os.ErrNotExist }})
	var found bool
	for _, s := range sts {
		if s.App == "tidemail" {
			found = s.Installed && s.Exec == exe && s.CanStart
		}
	}
	if !found {
		t.Fatalf("discovery does not see the installed manifest: %+v", sts)
	}
	if _, err := InstallManifest(NewManifest("relative/tidemail")); err == nil {
		t.Fatal("a relative executable path must be refused")
	}
	// No partial files remain.
	ents, _ := os.ReadDir(apps)
	if len(ents) != 1 {
		t.Fatalf("%d files in apps.d", len(ents))
	}
}

func TestCLIDescribeManifestAndStatusNeedNoRunningService(t *testing.T) {
	cfgHome, dataHome, run := scratchDir(t), scratchDir(t), scratchDir(t)
	t.Setenv("XDG_CONFIG_HOME", cfgHome)
	t.Setenv("XDG_DATA_HOME", dataHome)
	t.Setenv("TIDE_RUNTIME_DIR", run)
	t.Setenv("TIDE_APPS_DIR", filepath.Join(dataHome, "apps.d"))

	var out, errOut bytes.Buffer
	if code := Run([]string{"describe", "--json"}, "v9", &out, &errOut); code != 0 {
		t.Fatalf("describe %d: %s", code, errOut.String())
	}
	var env struct {
		OK   bool        `json:"ok"`
		Data Description `json:"data"`
	}
	if err := json.Unmarshal(out.Bytes(), &env); err != nil || !env.OK || env.Data.Version != "v9" || len(env.Data.Methods) == 0 {
		t.Fatalf("describe json: %s %v", out.String(), err)
	}
	out.Reset()
	if code := Run([]string{"manifest"}, "v9", &out, &errOut); code != 0 || !strings.Contains(out.String(), `"serve_args"`) || !strings.Contains(out.String(), `"ecosystem"`) {
		t.Fatalf("manifest: %d %s", code, out.String())
	}
	out.Reset()
	if code := Run([]string{"manifest", "--install"}, "v9", &out, &errOut); code != 0 {
		t.Fatalf("manifest --install: %d %s", code, errOut.String())
	}
	if _, err := os.Stat(filepath.Join(dataHome, "apps.d", "tidemail.json")); err != nil {
		t.Fatal(err)
	}
	out.Reset()
	if code := Run([]string{"status"}, "v9", &out, &errOut); code != 0 || !strings.Contains(out.String(), "[ecosystem] serve=off calendar=on") || !strings.Contains(out.String(), "tidecal") {
		t.Fatalf("status: %d %s", code, out.String())
	}
	if _, err := os.Stat(filepath.Join(cfgHome, "tidemail", "config.toml")); !os.IsNotExist(err) {
		t.Fatalf("status must not write the configuration: %v", err)
	}
	for _, args := range [][]string{{"nope"}, {"serve", "extra"}, {"describe", "--bogus"}} {
		out.Reset()
		errOut.Reset()
		if code := Run(args, "v9", &out, &errOut); code != 2 {
			t.Errorf("%v: exit %d", args, code)
		}
	}
	out.Reset()
	if code := Run(nil, "v9", &out, &errOut); code != 0 || !strings.Contains(out.String(), "tidemail ecosystem COMMAND") {
		t.Fatalf("help: %d %s", code, out.String())
	}
}

func TestSharedThemePrecedence(t *testing.T) {
	def := config.DefaultConfig().Theme
	known := func(n string) bool { return n != "ghost" }
	for _, tc := range []struct {
		name, own, shared, want, source string
	}{
		{"own choice wins", "nord", "dracula", "nord", "application"},
		{"shared beats the default", def, "dracula", "dracula", "shared"},
		{"default when nothing shared", def, "", def, "default"},
		{"unknown shared theme is ignored", def, "ghost", def, "default"},
		{"own choice kept even if unknown to shared", "nord", "ghost", "nord", "application"},
	} {
		cfg := config.DefaultConfig()
		cfg.Theme = tc.own
		src := ApplySharedTheme(&cfg, svc.Shared{Theme: tc.shared}, known)
		if cfg.Theme != tc.want || src != tc.source {
			t.Errorf("%s: %q from %s", tc.name, cfg.Theme, src)
		}
	}
}

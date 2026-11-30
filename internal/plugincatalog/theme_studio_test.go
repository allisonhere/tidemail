package plugincatalog

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"

	"github.com/allisonhere/tidemail/internal/plugin"
)

// The release workflow publishes Theme Studio with scripts/build-theme-studio.sh.
// This runs that script for this machine and pushes its output through the real
// catalog parser and installer, so a change that would make the published
// tarball or catalog entry uninstallable fails here, not after a release.
func TestThemeStudioReleaseBuildInstalls(t *testing.T) {
	if testing.Short() {
		t.Skip("builds the plugin")
	}
	if runtime.GOOS == "windows" {
		t.Skip("the release script needs bash and the theme store is Unix-only")
	}
	bash, err := exec.LookPath("bash")
	if err != nil {
		t.Skip("bash not available")
	}
	script, err := filepath.Abs("../../scripts/build-theme-studio.sh")
	if err != nil {
		t.Fatal(err)
	}
	out := t.TempDir()
	cmd := exec.Command(bash, script, out, "--base-url", "https://github.com/allisonhere/tidemail/releases/download/v9.9.9", Platform())
	if output, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("release build failed: %v\n%s", err, output)
	}

	// The entry must pass the same validation TideMail applies to the real
	// catalog, including the trusted-host check on its download URLs.
	frag, err := os.ReadFile(filepath.Join(out, "theme-studio-catalog.json"))
	if err != nil {
		t.Fatal(err)
	}
	var entry Entry
	if err := json.Unmarshal(frag, &entry); err != nil {
		t.Fatalf("catalog entry is not JSON: %v\n%s", err, frag)
	}
	catalog, err := (&Client{}).parse([]byte(`{"schema":1,"plugins":[` + string(frag) + `]}`))
	if err != nil || len(catalog.Plugins) != 1 {
		t.Fatalf("catalog rejected the entry: %v", err)
	}
	if !entry.Permissions.ThemePreview || entry.ID != "theme-studio" || entry.API != plugin.APIVersion {
		t.Fatalf("unexpected entry: %+v", entry)
	}
	asset := entry.Assets[Platform()]
	if !strings.HasPrefix(asset.URL, "https://github.com/allisonhere/tidemail/releases/download/v9.9.9/theme-studio-"+entry.Version+"-") {
		t.Fatalf("asset URL = %q", asset.URL)
	}

	// Serve the tarball and install it exactly as the browse view would; only
	// the host differs, because the test server is not on GitHub.
	tarball, err := os.ReadFile(filepath.Join(out, filepath.Base(asset.URL)))
	if err != nil {
		t.Fatal(err)
	}
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { _, _ = w.Write(tarball) }))
	t.Cleanup(srv.Close)
	entry.Assets[Platform()] = Asset{URL: srv.URL + "/studio.tar.gz", SHA256: asset.SHA256}
	sums, _ := os.ReadFile(filepath.Join(out, "SHA256SUMS-theme-studio"))
	if !strings.Contains(string(sums), asset.SHA256+"  "+filepath.Base(asset.URL)) {
		t.Fatalf("SHA256SUMS-theme-studio does not list the tarball:\n%s", sums)
	}

	root := filepath.Join(t.TempDir(), "plugins")
	p, err := (&Client{Trusted: trustAll}).Install(context.Background(), entry, root, "")
	if err != nil {
		t.Fatalf("the published tarball does not install: %v", err)
	}
	if !p.Manifest.HasCapability(plugin.CapabilityScreen) || !p.Manifest.Permissions.ThemePreview {
		t.Fatalf("installed manifest: %+v", p.Manifest)
	}
	// The installed program really answers the protocol.
	req, err := plugin.NewRequest(plugin.MethodPing, nil)
	if err != nil {
		t.Fatal(err)
	}
	resp, err := plugin.Invoke(context.Background(), p, req, 10*time.Second, nil)
	if err != nil || !resp.OK {
		t.Fatalf("ping the installed plugin: %v %+v", err, resp)
	}
}

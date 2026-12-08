package ecosystem

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"

	"github.com/allisonhere/tidewire/discovery"
)

// ServeArgs start the headless service; other applications that are allowed to
// start TideMail run the manifest's exec with these arguments.
var ServeArgs = []string{"ecosystem", "serve"}

// NewManifest describes this installation for the apps.d directory. exe must
// be an absolute path.
func NewManifest(exe string) discovery.Manifest {
	return discovery.Manifest{App: App, Exec: exe, ServeArgs: append([]string(nil), ServeArgs...),
		Summary: "Terminal email: read-only mail view, calendar invitations and drafts for other Tide applications."}
}

// ManifestPath returns where the manifest is installed.
func ManifestPath() string { return filepath.Join(discovery.ManifestDir(), App+".json") }

// Executable returns the absolute path of the running binary with symlinks
// resolved, as the manifest records it.
func Executable() (string, error) {
	exe, err := os.Executable()
	if err != nil {
		return "", err
	}
	if r, err := filepath.EvalSymlinks(exe); err == nil {
		exe = r
	}
	return filepath.Abs(exe)
}

// InstallManifest writes the manifest atomically with mode 0600 and returns
// its path. The directory is created if needed.
func InstallManifest(m discovery.Manifest) (string, error) {
	dir := discovery.ManifestDir()
	if dir == "" {
		return "", fmt.Errorf("cannot find a data directory for apps.d")
	}
	if !filepath.IsAbs(m.Exec) {
		return "", fmt.Errorf("the executable path %q is not absolute", m.Exec)
	}
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return "", err
	}
	b, err := json.MarshalIndent(m, "", "  ")
	if err != nil {
		return "", err
	}
	tmp, err := os.CreateTemp(dir, ".tidemail-*")
	if err != nil {
		return "", err
	}
	defer func() { _ = os.Remove(tmp.Name()) }()
	if err := tmp.Chmod(0o600); err != nil {
		tmp.Close()
		return "", err
	}
	if _, err := tmp.Write(append(b, '\n')); err != nil {
		tmp.Close()
		return "", err
	}
	if err := tmp.Close(); err != nil {
		return "", err
	}
	path := ManifestPath()
	return path, os.Rename(tmp.Name(), path)
}

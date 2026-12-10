package attachopen

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestAssessOpensOnlyOrdinaryTypesWithoutAsking(t *testing.T) {
	pdf := []byte("%PDF-1.7\n")
	for _, name := range []string{"report.pdf", "REPORT.PDF", "photo.JPG", "notes.txt", "sheet.xlsx", "deck.pptx", "letter.odt", "song.mp3", "Rechnung März.pdf"} {
		if a := Assess(name, "application/octet-stream", pdf); a.Ask() {
			t.Errorf("%q should open without asking, got %+v", name, a)
		}
	}
}

func TestAssessAsksWithTheRightWarning(t *testing.T) {
	cases := []struct {
		name, contentType string
		data              []byte
		want              Kind
	}{
		{"setup.exe", "application/x-msdownload", nil, KindProgram},
		{"run.sh", "", nil, KindProgram},
		{"app.AppImage", "", nil, KindProgram},
		{"link.desktop", "", nil, KindProgram},
		{"shortcut.lnk", "", nil, KindProgram},
		{"tool.jar", "", nil, KindProgram},
		{"invoice.pdf.exe", "application/pdf", nil, KindProgram}, // the last extension decides
		{"invoice.exe .", "", nil, KindProgram},                  // trailing dots and spaces are ignored by Windows
		{"budget.xlsm", "", nil, KindMacro},
		{"contract.doc", "", nil, KindMacro},
		{"page.html", "text/html", nil, KindActive},
		{"logo.svg", "image/svg+xml", nil, KindActive},
		{"bundle.zip", "application/zip", nil, KindArchive},
		{"disk.iso", "", nil, KindArchive},
		{"mystery", "", nil, KindUnknown},
		{"thing.xyz", "", nil, KindUnknown},
		{"trailing.", "", nil, KindUnknown},
		{"photo\u202Egpj.exe", "", nil, KindProgram}, // hidden characters, and also an exe
		{"photo\u202Efdp.pdf", "", nil, KindSpoofed},
		{"resume.pdf", "", []byte("MZ\x90\x00"), KindDisguised},   // a Windows program called a PDF
		{"cat.png", "", []byte("\x7fELF\x02\x01"), KindDisguised}, // a Linux program called a picture
		{"memo.txt", "", []byte("#!/bin/sh\nrm -rf ~"), KindDisguised},
		{"memo.pdf", "application/x-sh", []byte("%PDF"), KindProgram}, // declared type says program
	}
	for _, c := range cases {
		got := Assess(c.name, c.contentType, c.data)
		if got.Kind != c.want || !got.Ask() || got.Warning == "" {
			t.Errorf("Assess(%q, %q) = %+v, want an ask of kind %d with a warning", c.name, c.contentType, got, c.want)
		}
	}
}

func TestLooksEncrypted(t *testing.T) {
	if !LooksEncrypted("-----BEGIN PGP MESSAGE-----\nhQEM...", nil) {
		t.Error("inline PGP armor is encrypted")
	}
	if !LooksEncrypted("", []string{"text/plain", "application/pgp-encrypted"}) {
		t.Error("PGP/MIME is encrypted")
	}
	if !LooksEncrypted("", []string{"application/pkcs7-mime; smime-type=enveloped-data"}) {
		t.Error("S/MIME is encrypted")
	}
	if LooksEncrypted("-----BEGIN PGP SIGNED MESSAGE-----\nHash: SHA256\n", []string{"application/pgp-signature"}) {
		t.Error("a signature alone does not hide anything, so its attachments may open")
	}
	if LooksEncrypted("hello", []string{"application/pdf"}) {
		t.Error("ordinary mail is not encrypted")
	}
}

func useCache(t *testing.T) string {
	t.Helper()
	dir := t.TempDir()
	t.Setenv("XDG_CACHE_HOME", dir)
	t.Setenv("HOME", dir)
	return dir
}

func TestStageIsPrivateSafelyNamedAndNeverReused(t *testing.T) {
	useCache(t)
	path, err := Stage("../../etc/passwd", []byte("data"))
	if err != nil {
		t.Fatal(err)
	}
	dir := filepath.Dir(path)
	if filepath.Base(path) != "passwd" {
		t.Fatalf("name = %q, want the path stripped to its last element", filepath.Base(path))
	}
	if info, _ := os.Stat(path); info.Mode().Perm() != 0o600 {
		t.Fatalf("file mode = %v, want 0600 and not executable", info.Mode().Perm())
	}
	for _, d := range []string{dir, filepath.Dir(dir)} {
		if info, _ := os.Stat(d); info.Mode().Perm() != 0o700 {
			t.Fatalf("%s mode = %v, want 0700", d, info.Mode().Perm())
		}
	}
	if got, _ := os.ReadFile(path); string(got) != "data" {
		t.Fatalf("contents = %q", got)
	}
	// The same name again lands in its own directory: nothing is overwritten.
	again, err := Stage("../../etc/passwd", []byte("other"))
	if err != nil || again == path || filepath.Dir(again) == dir {
		t.Fatalf("second stage = %q, %v; want a different directory", again, err)
	}
	if got, _ := os.ReadFile(path); string(got) != "data" {
		t.Fatal("the first file was overwritten")
	}
	// Hidden characters and a dotfile name do not survive.
	spoofed, _ := Stage("\u202Egpj.exe", []byte("x"))
	hidden, _ := Stage(".bashrc", []byte("x"))
	if strings.ContainsRune(filepath.Base(spoofed), '\u202E') || strings.HasPrefix(filepath.Base(hidden), ".") {
		t.Fatalf("names kept hidden characters or a leading dot: %q, %q", spoofed, hidden)
	}
}

func TestCleanupAndSweep(t *testing.T) {
	cache := useCache(t)
	path, err := Stage("a.pdf", []byte("x"))
	if err != nil {
		t.Fatal(err)
	}
	root := filepath.Join(cache, "tidemail", "open")
	stale := filepath.Join(root, "99999")
	fresh := filepath.Join(root, "99998")
	for _, d := range []string{stale, fresh} {
		if err := os.MkdirAll(d, 0o700); err != nil {
			t.Fatal(err)
		}
	}
	old := time.Now().Add(-48 * time.Hour)
	os.Chtimes(stale, old, old) //nolint:errcheck

	Sweep(24 * time.Hour)
	if _, err := os.Stat(stale); !os.IsNotExist(err) {
		t.Fatal("a directory older than the limit from another run should be swept")
	}
	if _, err := os.Stat(fresh); err != nil {
		t.Fatal("a recent directory (another instance may be using it) must stay")
	}
	if _, err := os.Stat(path); err != nil {
		t.Fatal("a sweep must not touch this run's own files")
	}
	if err := Cleanup(); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(path); !os.IsNotExist(err) {
		t.Fatal("cleanup should remove what this run staged")
	}
}

func TestOpenStagesThenLaunchesAndReportsFailure(t *testing.T) {
	useCache(t)
	var launched string
	defer func(prev func(string) error) { Launcher = prev }(Launcher)
	Launcher = func(p string) error { launched = p; return nil }
	path, err := Open("a.pdf", []byte("%PDF"))
	if err != nil || launched != path {
		t.Fatalf("Open = %q, %v; launched %q", path, err, launched)
	}
	want := errors.New("no opener")
	Launcher = func(string) error { return want }
	if _, err := Open("b.pdf", []byte("x")); !errors.Is(err, want) {
		t.Fatalf("err = %v, want the launcher's", err)
	}
}

func TestLaunchRefusesRelativePathsAndHeadlessLinux(t *testing.T) {
	if err := launch("relative/file.pdf"); err == nil {
		t.Fatal("a relative path must be refused: it could be read as an option")
	}
	t.Setenv("DISPLAY", "")
	t.Setenv("WAYLAND_DISPLAY", "")
	if err := launch("/tmp/x.pdf"); err == nil || !strings.Contains(err.Error(), "ctrl+d") {
		if err == nil {
			t.Skip("not Linux: the headless check does not apply")
		}
		t.Fatalf("err = %v, want advice to save instead", err)
	}
}

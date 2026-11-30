//go:build unix

package themefile

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"syscall"
	"testing"
	"time"
)

func spec(name string) Spec {
	return Spec{Name: name, Label: strings.ToUpper(name[:1]) + name[1:], Background: "#000000", Foreground: "#ffffff", Accent: "#112233"}
}

func writeTheme(t *testing.T, dir, name string) {
	t.Helper()
	data, err := Marshal(spec(name))
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, name+Ext), data, 0o644); err != nil {
		t.Fatal(err)
	}
}

// within fails the test when f does not return in time (a FIFO read would hang).
func within(t *testing.T, d time.Duration, f func()) {
	t.Helper()
	done := make(chan struct{})
	go func() { defer close(done); f() }()
	select {
	case <-done:
	case <-time.After(d):
		t.Fatal("operation blocked")
	}
}

func problemFor(problems []Problem, file string) (Problem, bool) {
	for _, p := range problems {
		if p.File == file {
			return p, true
		}
	}
	return Problem{}, false
}

func leftovers(t *testing.T, dir string) []string {
	t.Helper()
	ents, err := os.ReadDir(dir)
	if err != nil {
		t.Fatal(err)
	}
	var out []string
	for _, e := range ents {
		if strings.HasSuffix(e.Name(), ".tmp") {
			out = append(out, e.Name())
		}
	}
	return out
}

func TestLoadMissingDir(t *testing.T) {
	specs, problems := Load(filepath.Join(t.TempDir(), "nope"))
	if specs != nil || problems != nil {
		t.Fatalf("got %v, %v", specs, problems)
	}
}

func TestLoadSortedAndIgnoresNonThemes(t *testing.T) {
	dir := t.TempDir()
	for _, n := range []string{"beta", "alpha", "gamma"} {
		writeTheme(t, dir, n)
	}
	for _, n := range []string{".hidden.toml", "README.md", "x.TOML", "notes.txt", "a.toml.bak"} {
		if err := os.WriteFile(filepath.Join(dir, n), []byte("junk"), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	specs, problems := Load(dir)
	if len(problems) != 0 {
		t.Fatalf("unexpected problems: %v", problems)
	}
	var names []string
	for _, s := range specs {
		names = append(names, s.Name)
	}
	if got := strings.Join(names, ","); got != "alpha,beta,gamma" {
		t.Fatalf("names %q", got)
	}
}

func TestListRejectsSpecialFilesWithoutBlocking(t *testing.T) {
	dir := t.TempDir()
	writeTheme(t, dir, "good")
	if err := os.Mkdir(filepath.Join(dir, "d.toml"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := syscall.Mkfifo(filepath.Join(dir, "f.toml"), 0o644); err != nil {
		t.Skipf("mkfifo: %v", err)
	}
	outside := filepath.Join(t.TempDir(), "secret.toml")
	data, _ := Marshal(spec("secret"))
	if err := os.WriteFile(outside, data, 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(outside, filepath.Join(dir, "link.toml")); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "bad.toml"), []byte("background = \"red\"\n"), 0o644); err != nil {
		t.Fatal(err)
	}

	var specs []Spec
	var problems []Problem
	within(t, 2*time.Second, func() { specs, problems = Load(dir) })
	if len(specs) != 1 || specs[0].Name != "good" {
		t.Fatalf("specs %+v", specs)
	}
	for file, want := range map[string]string{
		"d.toml":    "not a regular file",
		"f.toml":    "not a regular file",
		"link.toml": "symbolic links are not allowed",
		"bad.toml":  "background must be #rrggbb",
	} {
		p, ok := problemFor(problems, file)
		if !ok {
			t.Errorf("no problem for %s in %v", file, problems)
			continue
		}
		if !strings.Contains(p.Err.Error(), want) {
			t.Errorf("%s: %v, want %q", file, p.Err, want)
		}
	}
	// The symlink target is a valid theme; it must not have been read.
	if p, _ := problemFor(problems, "link.toml"); p.Name != "link" || p.ID == (Identity{}) {
		t.Errorf("a rejected link must still be identifiable for deletion: %+v", p)
	}
}

func TestReadDoesNotFollowSwappedSymlink(t *testing.T) {
	dir := t.TempDir()
	writeTheme(t, dir, "swap")
	s, err := OpenStore(dir, false)
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	if _, _, err := s.Read("swap"); err != nil {
		t.Fatal(err)
	}
	outside := filepath.Join(t.TempDir(), "other.toml")
	data, _ := Marshal(spec("swap"))
	if err := os.WriteFile(outside, data, 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.Remove(filepath.Join(dir, "swap.toml")); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(outside, filepath.Join(dir, "swap.toml")); err != nil {
		t.Fatal(err)
	}
	if _, _, err := s.Read("swap"); err == nil || !strings.Contains(err.Error(), "symbolic links") {
		t.Fatalf("a swapped-in symlink was followed: %v", err)
	}
}

func TestListLimits(t *testing.T) {
	t.Run("candidates", func(t *testing.T) {
		dir := t.TempDir()
		for i := range MaxCandidates + 44 {
			writeTheme(t, dir, fmt.Sprintf("t%04d", i))
		}
		specs, problems := Load(dir)
		if len(specs) != MaxCandidates {
			t.Fatalf("%d specs, want %d", len(specs), MaxCandidates)
		}
		if len(problems) != 1 || !strings.Contains(problems[0].Err.Error(), "more than 256 theme files") {
			t.Fatalf("problems %v", problems)
		}
		if specs[0].Name != "t0000" || specs[MaxCandidates-1].Name != fmt.Sprintf("t%04d", MaxCandidates-1) {
			t.Fatalf("the sorted prefix must be kept: %s..%s", specs[0].Name, specs[MaxCandidates-1].Name)
		}
	})
	t.Run("scanned", func(t *testing.T) {
		dir := t.TempDir()
		for i := range MaxScanned + 10 {
			if err := os.WriteFile(filepath.Join(dir, fmt.Sprintf("f%05d.txt", i)), nil, 0o644); err != nil {
				t.Fatal(err)
			}
		}
		_, problems := Load(dir)
		if len(problems) != 1 || !strings.Contains(problems[0].Err.Error(), "more than 1024 entries") {
			t.Fatalf("problems %v", problems)
		}
	})
}

func TestCreateNoClobber(t *testing.T) {
	dir := t.TempDir()
	s, err := OpenStore(dir, false)
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	if err := s.Create(spec("one")); err != nil {
		t.Fatal(err)
	}
	if err := s.Create(spec("one")); !errors.Is(err, ErrExists) {
		t.Fatalf("second create: %v", err)
	}
	if got := leftovers(t, dir); len(got) != 0 {
		t.Fatalf("temp files left behind: %v", got)
	}
	if err := s.Create(Spec{Name: "../escape", Background: "#000000", Foreground: "#ffffff", Accent: "#112233"}); err == nil {
		t.Fatal("create accepted a path-like name")
	}
	if err := s.Create(Spec{Name: "bad", Background: "red", Foreground: "#ffffff", Accent: "#112233"}); err == nil {
		t.Fatal("create accepted an invalid color")
	}
	if got := leftovers(t, dir); len(got) != 0 {
		t.Fatalf("temp files left behind after failures: %v", got)
	}
}

func TestConcurrentCreateOneWinner(t *testing.T) {
	dir := t.TempDir()
	s, err := OpenStore(dir, false)
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	const n = 16
	var wg sync.WaitGroup
	results := make([]error, n)
	for i := range results {
		wg.Add(1)
		go func() { defer wg.Done(); results[i] = s.Create(spec("race")) }()
	}
	wg.Wait()
	wins := 0
	for _, err := range results {
		switch {
		case err == nil:
			wins++
		case !errors.Is(err, ErrExists):
			t.Fatalf("unexpected error: %v", err)
		}
	}
	if wins != 1 {
		t.Fatalf("%d creates succeeded, want exactly 1", wins)
	}
	if got := leftovers(t, dir); len(got) != 0 {
		t.Fatalf("temp files left behind: %v", got)
	}
}

func TestOpenStoreCreatesDirectory(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "a", "themes")
	s, err := OpenStore(dir, true)
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	if err := s.Create(spec("x")); err != nil {
		t.Fatal(err)
	}
	if _, err := OpenStore(filepath.Join(t.TempDir(), "missing"), false); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("got %v", err)
	}
}

func TestReplaceDetectsConflict(t *testing.T) {
	dir := t.TempDir()
	s, err := OpenStore(dir, false)
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	if err := s.Create(spec("edit")); err != nil {
		t.Fatal(err)
	}
	_, id, err := s.Read("edit")
	if err != nil {
		t.Fatal(err)
	}
	next := spec("edit")
	next.Accent = "#445566"
	if err := s.Replace(next, id); err != nil {
		t.Fatal(err)
	}
	got, newID, err := s.Read("edit")
	if err != nil || got.Accent != "#445566" {
		t.Fatalf("replace did not apply: %+v %v", got, err)
	}
	if newID == id {
		t.Fatal("identity did not change after replace")
	}
	if got := leftovers(t, dir); len(got) != 0 {
		t.Fatalf("temp files left behind: %v", got)
	}

	// The stale identity must now be refused and must not modify the file.
	stale := spec("edit")
	stale.Accent = "#778899"
	if err := s.Replace(stale, id); !errors.Is(err, ErrConflict) {
		t.Fatalf("stale replace: %v", err)
	}
	if got, _, _ := s.Read("edit"); got.Accent != "#445566" {
		t.Fatalf("a refused replace changed the file: %+v", got)
	}
	if err := s.Replace(spec("ghost"), id); !errors.Is(err, ErrConflict) {
		t.Fatalf("replace of a missing file: %v", err)
	}
	if got := leftovers(t, dir); len(got) != 0 {
		t.Fatalf("temp files left behind after conflicts: %v", got)
	}
}

func TestReplacePreservesPermissions(t *testing.T) {
	dir := t.TempDir()
	writeTheme(t, dir, "perm")
	path := filepath.Join(dir, "perm.toml")
	if err := os.Chmod(path, 0o600); err != nil {
		t.Fatal(err)
	}
	s, _ := OpenStore(dir, false)
	defer s.Close()
	_, id, _ := s.Read("perm")
	if err := s.Replace(spec("perm"), id); err != nil {
		t.Fatal(err)
	}
	info, err := os.Stat(path)
	if err != nil || info.Mode().Perm() != 0o600 {
		t.Fatalf("mode %v %v, want 0600", info.Mode().Perm(), err)
	}
}

func TestDelete(t *testing.T) {
	dir := t.TempDir()
	outside := t.TempDir()
	victim := filepath.Join(outside, "x.toml")
	if err := os.WriteFile(victim, []byte("keep"), 0o644); err != nil {
		t.Fatal(err)
	}
	s, _ := OpenStore(dir, false)
	defer s.Close()
	if err := s.Create(spec("gone")); err != nil {
		t.Fatal(err)
	}
	_, id, _ := s.Read("gone")

	for _, bad := range []string{"../x", "../../x", "a/b", "", "X", ".."} {
		if err := s.Delete(bad, id); err == nil {
			t.Errorf("delete accepted %q", bad)
		}
	}
	if _, err := os.Stat(victim); err != nil {
		t.Fatal("a file outside the themes directory was touched")
	}
	if err := s.Delete("gone", Identity{Ino: id.Ino + 1}); !errors.Is(err, ErrConflict) {
		t.Fatalf("stale delete: %v", err)
	}
	if _, err := os.Stat(filepath.Join(dir, "gone.toml")); err != nil {
		t.Fatal("a refused delete removed the file")
	}
	if err := s.Delete("gone", id); err != nil {
		t.Fatal(err)
	}
	if err := s.Delete("gone", id); !errors.Is(err, ErrConflict) {
		t.Fatalf("double delete: %v", err)
	}
}

func TestDeleteRejectedFilesRemovesLinkNotTarget(t *testing.T) {
	dir := t.TempDir()
	outside := filepath.Join(t.TempDir(), "target.toml")
	if err := os.WriteFile(outside, []byte("keep"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(outside, filepath.Join(dir, "link.toml")); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "bad.toml"), []byte("nonsense"), 0o644); err != nil {
		t.Fatal(err)
	}
	s, _ := OpenStore(dir, false)
	defer s.Close()
	_, problems := s.List()
	for _, name := range []string{"link", "bad"} {
		p, ok := problemFor(problems, name+".toml")
		if !ok || p.Name != name {
			t.Fatalf("no deletable problem for %s: %v", name, problems)
		}
		if err := s.Delete(p.Name, p.ID); err != nil {
			t.Fatalf("delete %s: %v", name, err)
		}
	}
	if data, err := os.ReadFile(outside); err != nil || string(data) != "keep" {
		t.Fatalf("the symlink target was affected: %q %v", data, err)
	}
}

func TestReadSource(t *testing.T) {
	dir := t.TempDir()
	good := filepath.Join(dir, "in.toml")
	if err := os.WriteFile(good, []byte(validFile), 0o644); err != nil {
		t.Fatal(err)
	}
	data, id, err := ReadSource(good)
	if err != nil || string(data) != validFile || id.Size != int64(len(validFile)) {
		t.Fatalf("%q %+v %v", data, id, err)
	}
	if err := os.Symlink(good, filepath.Join(dir, "link.toml")); err != nil {
		t.Fatal(err)
	}
	if _, _, err := ReadSource(filepath.Join(dir, "link.toml")); err == nil || !strings.Contains(err.Error(), "symbolic links") {
		t.Fatalf("symlink source: %v", err)
	}
	if err := syscall.Mkfifo(filepath.Join(dir, "f.toml"), 0o644); err == nil {
		within(t, 2*time.Second, func() {
			if _, _, err := ReadSource(filepath.Join(dir, "f.toml")); err == nil {
				t.Error("a FIFO source was accepted")
			}
		})
	}
	big := filepath.Join(dir, "big.toml")
	if err := os.WriteFile(big, []byte(strings.Repeat("#", 100000)), 0o644); err != nil {
		t.Fatal(err)
	}
	data, _, err = ReadSource(big)
	if err != nil || len(data) != MaxFileBytes+1 {
		t.Fatalf("a large source must be cut at the limit: %d %v", len(data), err)
	}
	if _, err := Parse("big", data); err == nil {
		t.Fatal("the truncated large source parsed")
	}
}

func TestProblemErrorEscapesFileName(t *testing.T) {
	msg := Problem{File: "a\x1b[31mb.toml", Err: errors.New("nope")}.Error()
	if strings.ContainsRune(msg, 0x1b) {
		t.Fatalf("problem text contains a raw escape: %q", msg)
	}
}

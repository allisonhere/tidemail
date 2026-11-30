//go:build unix

package themefile

import (
	"crypto/rand"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"sort"
	"strings"

	"golang.org/x/sys/unix"
)

var (
	errNotRegular = errors.New("not a regular file")
	errSymlink    = errors.New("symbolic links are not allowed")
)

// Store is a themes directory pinned by an open descriptor. Every operation on
// an entry is relative to that descriptor and refuses to follow a symbolic
// link, so a file swapped for a link (or a FIFO) after the directory was
// listed can neither redirect a read or write nor block the reader.
//
// The pinned directory itself is opened following symlinks: it is the user's
// own configuration location and may legitimately be a link.
type Store struct {
	dir  *os.File
	path string
}

// OpenStore opens dir. With create, the directory is made first.
func OpenStore(dir string, create bool) (*Store, error) {
	if create {
		if err := os.MkdirAll(dir, 0o755); err != nil {
			return nil, fmt.Errorf("create themes directory: %w", errnoOf(err))
		}
	}
	fd, err := retry(func() (int, error) {
		return unix.Open(dir, unix.O_RDONLY|unix.O_DIRECTORY|unix.O_CLOEXEC, 0)
	})
	if err != nil {
		return nil, fmt.Errorf("open themes directory: %w", err)
	}
	return &Store{dir: os.NewFile(uintptr(fd), dir), path: dir}, nil
}

// Close releases the pinned directory.
func (s *Store) Close() error { return s.dir.Close() }

func (s *Store) dirfd() int { return int(s.dir.Fd()) }

// retry repeats f while it is interrupted by a signal.
func retry(f func() (int, error)) (int, error) {
	for {
		n, err := f()
		if !errors.Is(err, unix.EINTR) {
			return n, err
		}
	}
}

func errnoOf(err error) error {
	var errno unix.Errno
	if errors.As(err, &errno) {
		return errno
	}
	var pe *fs.PathError
	if errors.As(err, &pe) {
		return pe.Err
	}
	return err
}

const (
	openRead = unix.O_RDONLY | unix.O_NOFOLLOW | unix.O_NONBLOCK | unix.O_CLOEXEC
)

func openErr(err error) error {
	switch {
	case errors.Is(err, unix.ELOOP), errors.Is(err, unix.EMLINK):
		return errSymlink
	default:
		return fmt.Errorf("cannot open: %w", err)
	}
}

func identityOf(st *unix.Stat_t) Identity {
	return Identity{Dev: uint64(st.Dev), Ino: uint64(st.Ino), Size: int64(st.Size), ModNS: st.Mtim.Nano()}
}

func isRegular(st *unix.Stat_t) bool { return uint32(st.Mode)&unix.S_IFMT == unix.S_IFREG }

// readFD reads a bounded regular file from fd, which it closes. The type is
// checked on the descriptor after the open, so a FIFO or device (opened
// non-blocking) is rejected before any read can wait on it.
func readFD(fd int, name string) ([]byte, Identity, error) {
	f := os.NewFile(uintptr(fd), name)
	defer f.Close()
	var st unix.Stat_t
	if err := unix.Fstat(fd, &st); err != nil {
		return nil, Identity{}, fmt.Errorf("cannot stat: %w", err)
	}
	id := identityOf(&st)
	if !isRegular(&st) {
		return nil, id, errNotRegular
	}
	data, err := io.ReadAll(io.LimitReader(f, MaxFileBytes+1))
	if err != nil {
		return nil, id, fmt.Errorf("cannot read: %w", errnoOf(err))
	}
	return data, id, nil
}

func (s *Store) readFile(name string) ([]byte, Identity, error) {
	fd, err := retry(func() (int, error) { return unix.Openat(s.dirfd(), name, openRead, 0) })
	if err != nil {
		return nil, Identity{}, openErr(err)
	}
	return readFD(fd, name)
}

// lstatID best-effort identifies an entry without following a link, so a
// rejected file can still be offered for deletion.
func (s *Store) lstatID(name string) (Identity, bool) {
	var st unix.Stat_t
	if err := unix.Fstatat(s.dirfd(), name, &st, unix.AT_SYMLINK_NOFOLLOW); err != nil {
		return Identity{}, false
	}
	return identityOf(&st), true
}

// List returns the valid theme files, sorted by name, and a Problem for every
// rejected one. At most MaxScanned directory entries are read and at most
// MaxCandidates theme-looking files processed; either limit being hit is
// reported as a Problem, never silently. When the directory has more than
// MaxScanned entries the scanned subset is in directory order, which is
// unspecified.
func (s *Store) List() ([]Entry, []Problem) {
	fd, err := retry(func() (int, error) {
		return unix.Openat(s.dirfd(), ".", unix.O_RDONLY|unix.O_DIRECTORY|unix.O_CLOEXEC, 0)
	})
	if err != nil {
		return nil, []Problem{{File: s.path, Err: fmt.Errorf("cannot read themes directory: %w", err)}}
	}
	d := os.NewFile(uintptr(fd), s.path)
	defer d.Close()

	var problems []Problem
	var candidates []string
	scanned := 0
	truncated := false
scan:
	for {
		names, err := d.Readdirnames(128)
		for _, n := range names {
			if scanned++; scanned > MaxScanned {
				truncated = true
				break scan
			}
			if strings.HasPrefix(n, ".") || !strings.HasSuffix(n, Ext) {
				continue
			}
			candidates = append(candidates, n)
		}
		if err != nil {
			if !errors.Is(err, io.EOF) {
				problems = append(problems, Problem{File: s.path, Err: fmt.Errorf("cannot read themes directory: %w", errnoOf(err))})
			}
			break
		}
	}
	if truncated {
		problems = append(problems, Problem{File: s.path, Err: fmt.Errorf("directory has more than %d entries; some files were not scanned", MaxScanned)})
	}
	sort.Strings(candidates)
	if len(candidates) > MaxCandidates {
		candidates = candidates[:MaxCandidates]
		problems = append(problems, Problem{File: s.path, Err: fmt.Errorf("more than %d theme files; the rest are ignored", MaxCandidates)})
	}

	var entries []Entry
	for _, n := range candidates {
		stem := strings.TrimSuffix(n, Ext)
		spec, id, err := s.readSpec(stem)
		if err != nil {
			p := Problem{File: n, ID: id, Err: err}
			if ValidateName(stem) == nil {
				p.Name = stem
			}
			if id == (Identity{}) {
				if got, ok := s.lstatID(n); ok {
					p.ID = got
				}
			}
			problems = append(problems, p)
			continue
		}
		entries = append(entries, Entry{Spec: spec, ID: id})
	}
	return entries, problems
}

// readSpec reads and parses <stem>.toml.
func (s *Store) readSpec(stem string) (Spec, Identity, error) {
	data, id, err := s.readFile(stem + Ext)
	if err != nil {
		return Spec{}, id, err
	}
	spec, err := Parse(stem, data)
	return spec, id, err
}

// Read returns one theme by stem with the identity it was read at.
func (s *Store) Read(name string) (Spec, Identity, error) {
	if err := ValidateName(name); err != nil {
		return Spec{}, Identity{}, err
	}
	return s.readSpec(name)
}

// writeTemp creates a fresh temporary file in the directory with data, mode
// perm, and returns its name. The file is removed again on any failure.
func (s *Store) writeTemp(data []byte, perm uint32) (string, error) {
	var b [8]byte
	if _, err := rand.Read(b[:]); err != nil {
		return "", err
	}
	tmp := ".new-" + hex.EncodeToString(b[:]) + ".tmp"
	fd, err := retry(func() (int, error) {
		return unix.Openat(s.dirfd(), tmp, unix.O_WRONLY|unix.O_CREAT|unix.O_EXCL|unix.O_NOFOLLOW|unix.O_CLOEXEC, perm)
	})
	if err != nil {
		return "", fmt.Errorf("cannot create file: %w", err)
	}
	f := os.NewFile(uintptr(fd), tmp)
	_, werr := f.Write(data)
	if werr == nil {
		werr = f.Sync()
	}
	cerr := f.Close()
	if werr == nil {
		werr = cerr
	}
	if werr != nil {
		_ = unix.Unlinkat(s.dirfd(), tmp, 0)
		return "", fmt.Errorf("cannot write file: %w", errnoOf(werr))
	}
	return tmp, nil
}

// Create writes a new theme file and never replaces an existing one: the
// content goes to a temporary file that is hard-linked into place, and link
// fails if the name is taken.
func (s *Store) Create(spec Spec) error {
	data, err := Marshal(spec)
	if err != nil {
		return err
	}
	tmp, err := s.writeTemp(data, 0o644)
	if err != nil {
		return err
	}
	defer func() { _ = unix.Unlinkat(s.dirfd(), tmp, 0) }()
	if err := unix.Linkat(s.dirfd(), tmp, s.dirfd(), spec.Name+Ext, 0); err != nil {
		if errors.Is(err, unix.EEXIST) {
			return ErrExists
		}
		return fmt.Errorf("cannot create file: %w", err)
	}
	return nil
}

// currentFile identifies the existing entry name without following a link,
// returning ErrConflict when it is gone or is not a regular file.
func (s *Store) currentFile(name string) (Identity, uint32, error) {
	var st unix.Stat_t
	if err := unix.Fstatat(s.dirfd(), name, &st, unix.AT_SYMLINK_NOFOLLOW); err != nil {
		if errors.Is(err, unix.ENOENT) {
			return Identity{}, 0, ErrConflict
		}
		return Identity{}, 0, fmt.Errorf("cannot stat: %w", err)
	}
	if !isRegular(&st) {
		return Identity{}, 0, ErrConflict
	}
	return identityOf(&st), uint32(st.Mode) & 0o777, nil
}

// Replace atomically replaces an existing theme file with spec, provided the
// file is still the one identified by expect. The identity is checked before
// the temporary file is written and again immediately before the rename. A
// same-user process that changes the file between that last check and the
// rename can still win; this is a conflict detector, not a lock.
func (s *Store) Replace(spec Spec, expect Identity) error {
	data, err := Marshal(spec)
	if err != nil {
		return err
	}
	name := spec.Name + Ext
	id, perm, err := s.currentFile(name)
	if err != nil {
		return err
	}
	if id != expect {
		return ErrConflict
	}
	tmp, err := s.writeTemp(data, perm)
	if err != nil {
		return err
	}
	id, _, err = s.currentFile(name)
	if err == nil && id != expect {
		err = ErrConflict
	}
	if err != nil {
		_ = unix.Unlinkat(s.dirfd(), tmp, 0)
		return err
	}
	if err := unix.Renameat(s.dirfd(), tmp, s.dirfd(), name); err != nil {
		_ = unix.Unlinkat(s.dirfd(), tmp, 0)
		return fmt.Errorf("cannot replace file: %w", err)
	}
	return nil
}

// Delete removes <name>.toml if it is still the entry identified by expect.
// It works on rejected files too (including a symbolic link or FIFO named
// like a theme: the link itself is removed, never its target).
func (s *Store) Delete(name string, expect Identity) error {
	if err := ValidateName(name); err != nil {
		return err
	}
	file := name + Ext
	var st unix.Stat_t
	if err := unix.Fstatat(s.dirfd(), file, &st, unix.AT_SYMLINK_NOFOLLOW); err != nil {
		if errors.Is(err, unix.ENOENT) {
			return ErrConflict
		}
		return fmt.Errorf("cannot stat: %w", err)
	}
	if identityOf(&st) != expect {
		return ErrConflict
	}
	if err := unix.Unlinkat(s.dirfd(), file, 0); err != nil {
		if errors.Is(err, unix.ENOENT) {
			return ErrConflict
		}
		return fmt.Errorf("cannot delete file: %w", err)
	}
	return nil
}

// ReadSource reads an import source: a regular file whose final path component
// is not a symbolic link, at most MaxFileBytes+1 bytes of it. Directories the
// user navigated through on the way are followed normally.
func ReadSource(path string) ([]byte, Identity, error) {
	fd, err := retry(func() (int, error) { return unix.Open(path, openRead, 0) })
	if err != nil {
		return nil, Identity{}, openErr(err)
	}
	return readFD(fd, path)
}

// Load reads every valid theme in dir. A missing directory is not an error.
func Load(dir string) ([]Spec, []Problem) {
	s, err := OpenStore(dir, false)
	if err != nil {
		if errors.Is(err, fs.ErrNotExist) {
			return nil, nil
		}
		return nil, []Problem{{File: dir, Err: err}}
	}
	defer s.Close()
	entries, problems := s.List()
	specs := make([]Spec, len(entries))
	for i, e := range entries {
		specs[i] = e.Spec
	}
	return specs, problems
}

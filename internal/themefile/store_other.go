//go:build !unix

package themefile

import "os"

// Store is unavailable on this platform: the safe, descriptor-relative file
// operations need Unix. Every method reports ErrUnsupported instead of falling
// back to path-based operations that could follow links.
type Store struct{}

// OpenStore always fails with ErrUnsupported.
func OpenStore(string, bool) (*Store, error) { return nil, ErrUnsupported }

// Close does nothing.
func (*Store) Close() error { return nil }

// List reports ErrUnsupported.
func (*Store) List() ([]Entry, []Problem) { return nil, []Problem{{File: "", Err: ErrUnsupported}} }

// Read reports ErrUnsupported.
func (*Store) Read(string) (Spec, Identity, error) { return Spec{}, Identity{}, ErrUnsupported }

// Create reports ErrUnsupported.
func (*Store) Create(Spec) error { return ErrUnsupported }

// Replace reports ErrUnsupported.
func (*Store) Replace(Spec, Identity) error { return ErrUnsupported }

// Delete reports ErrUnsupported.
func (*Store) Delete(string, Identity) error { return ErrUnsupported }

// ReadSource reports ErrUnsupported.
func ReadSource(string) ([]byte, Identity, error) { return nil, Identity{}, ErrUnsupported }

// Load returns a single Problem when the themes directory exists, so the
// application can still start and say why custom themes are off.
func Load(dir string) ([]Spec, []Problem) {
	if _, err := os.Stat(dir); err != nil {
		return nil, nil
	}
	return nil, []Problem{{File: dir, Err: ErrUnsupported}}
}

package ecosystem

import (
	"context"
	"fmt"
	"net"
	"os"
	"os/exec"
	"path/filepath"

	"github.com/allisonhere/tidewire"
	"github.com/allisonhere/tidewire/discovery"
)

// Runtime is a running service: the socket, the presence file and the accept
// loop. Stop removes the presence file and the socket.
type Runtime struct {
	Svc    *Service
	Socket string
	Dir    string

	ln     net.Listener
	remove func()
	cancel context.CancelFunc
	done   chan struct{}
}

// SocketPath returns where TideMail's socket lives in dir.
func SocketPath(dir string) string { return filepath.Join(dir, App+".sock") }

// Start listens on <runtime dir>/tidemail.sock, announces the service in
// <runtime dir>/tidemail.json and serves until ctx ends or Stop is called. An
// empty dir means tidewire.RuntimeDir. It fails, leaving nothing behind, when
// another process already serves the socket or the directory is not private.
func Start(parent context.Context, s *Service, dir string) (*Runtime, error) {
	if dir == "" {
		d, err := tidewire.RuntimeDir()
		if err != nil {
			return nil, err
		}
		dir = d
	}
	if err := tidewire.EnsurePrivateDir(dir); err != nil {
		return nil, err
	}
	sock := SocketPath(dir)
	ln, err := tidewire.ListenUnix(sock)
	if err != nil {
		return nil, err
	}
	caps := s.Server().Capabilities()
	remove, err := discovery.WritePresence(dir, discovery.Presence{App: App, Version: s.o.Version, Socket: sock, Features: caps.Features})
	if err != nil {
		ln.Close()
		_ = os.Remove(sock)
		return nil, err
	}
	ctx, cancel := context.WithCancel(parent)
	r := &Runtime{Svc: s, Socket: sock, Dir: dir, ln: ln, remove: remove, cancel: cancel, done: make(chan struct{})}
	go func() {
		defer close(r.done)
		_ = s.Server().Serve(ctx, ln)
	}()
	return r, nil
}

// Stop ends the service and removes its presence file and socket.
func (r *Runtime) Stop() {
	r.cancel()
	r.Svc.Server().Close()
	_ = r.ln.Close()
	<-r.done
	r.remove()
	_ = os.Remove(r.Socket)
}

// Done is closed when the accept loop has ended.
func (r *Runtime) Done() <-chan struct{} { return r.done }

// DefaultAuth returns the user's grant file as the authorizer: peers hold
// only the scopes listed there for their application name, and the file is
// reread on change, so a revoked grant applies at once.
func DefaultAuth() (tidewire.Authorizer, error) {
	path, err := tidewire.DefaultGrantsPath()
	if err != nil {
		return nil, fmt.Errorf("grants path: %w", err)
	}
	return &tidewire.GrantStore{Path: path, Expect: func(app string) string {
		p, _ := exec.LookPath(app)
		return p
	}}, nil
}

// DefaultAudit returns the access log: one line per call, naming the caller,
// method and outcome, never parameters or mail text. It lives in the user's
// state directory and is capped at two files of 1 MiB.
func DefaultAudit() tidewire.Auditor {
	base := os.Getenv("XDG_STATE_HOME")
	if base == "" {
		h, err := os.UserHomeDir()
		if err != nil {
			return nil
		}
		base = filepath.Join(h, ".local", "state")
	}
	return &tidewire.FileAudit{Path: filepath.Join(base, "tide", "tidemail-audit.log")}
}

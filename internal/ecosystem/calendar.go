package ecosystem

import (
	"context"
	"fmt"
	"path/filepath"
	"slices"
	"sync"

	"github.com/allisonhere/tidewire"
	"github.com/allisonhere/tidewire/svc"
)

// CalendarAPI is what the interface needs from a calendar: calls, a
// question about whether a feature is usable, and a signal when that answer
// may have changed.
type CalendarAPI interface {
	svc.Caller
	// Available reports whether every method is offered by the connected
	// TideCal and granted to TideMail. When not, reason says why in a
	// sentence suitable for a disabled menu entry.
	Available(methods ...string) (ok bool, reason string)
	// Changes receives a value when the connection state changes. It holds at
	// most one pending value and never blocks the sender.
	Changes() <-chan struct{}
}

// CalendarOptions configure a Calendar.
type CalendarOptions struct {
	Version string
	// Dir is the runtime directory; empty means tidewire.RuntimeDir.
	Dir string
	// Dial replaces the socket dial, for tests.
	Dial func(ctx context.Context) (*tidewire.Client, error)
}

// Calendar is the resilient connection to a running TideCal. It never starts
// TideCal. While TideCal is absent every call fails at once with
// CodeUnavailable, and the connection state changes once per outage, not once
// per retry.
type Calendar struct {
	peer    *tidewire.Peer
	changed chan struct{}
	noDir   error

	mu        sync.Mutex
	connected bool // has been connected at least once
}

// NewCalendar prepares a connection. Call Start to begin dialing.
func NewCalendar(o CalendarOptions) *Calendar {
	c := &Calendar{changed: make(chan struct{}, 1)}
	dial := o.Dial
	if dial == nil {
		dir := o.Dir
		if dir == "" {
			d, err := tidewire.RuntimeDir()
			if err != nil {
				c.noDir = err
			}
			dir = d
		}
		sock := filepath.Join(dir, "tidecal.sock")
		dial = func(ctx context.Context) (*tidewire.Client, error) {
			return tidewire.DialUnix(ctx, sock, tidewire.ClientOptions{App: App, Version: o.Version})
		}
	}
	c.peer = tidewire.NewPeer(tidewire.PeerConfig{
		Name: "TideCal",
		Dial: dial,
		OnState: func(s tidewire.State, _ error) {
			if s == tidewire.StateConnected {
				c.mu.Lock()
				c.connected = true
				c.mu.Unlock()
			}
			select {
			case c.changed <- struct{}{}:
			default:
			}
		},
	})
	return c
}

// Start begins connecting in the background. With no runtime directory (no
// XDG_RUNTIME_DIR) there is nothing to connect to, so it does nothing.
func (c *Calendar) Start(ctx context.Context) {
	if c.noDir == nil {
		c.peer.Start(ctx)
	}
}

// Stop ends the connection.
func (c *Calendar) Stop() {
	if c.noDir == nil {
		c.peer.Stop()
	}
}

// Changes implements CalendarAPI.
func (c *Calendar) Changes() <-chan struct{} { return c.changed }

// State returns the connection state.
func (c *Calendar) State() tidewire.State { return c.peer.State() }

// WasConnected reports whether TideCal has been connected at any time, so the
// interface can tell a lost connection (worth one quiet note) from a TideCal
// that was never there (worth none).
func (c *Calendar) WasConnected() bool {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.connected
}

// Call implements svc.Caller.
func (c *Calendar) Call(ctx context.Context, method string, params, result any) error {
	return c.peer.Call(ctx, method, params, result)
}

// Available implements CalendarAPI.
func (c *Calendar) Available(methods ...string) (bool, string) {
	if c.noDir != nil {
		return false, "TideCal is not reachable: no runtime directory (set XDG_RUNTIME_DIR)"
	}
	w, ok := c.peer.Welcome()
	if !ok {
		switch c.peer.State() {
		case tidewire.StateDenied:
			return false, "TideCal refused this connection"
		case tidewire.StateIncompatible:
			return false, "TideCal speaks a different protocol version"
		}
		return false, "TideCal is not running"
	}
	return capable(w, methods)
}

// capable checks a welcome against the methods a feature needs.
func capable(w tidewire.Welcome, methods []string) (bool, string) {
	for _, name := range methods {
		mi, ok := w.Capabilities.Method(name)
		if !ok {
			return false, fmt.Sprintf("this TideCal does not offer %s", name)
		}
		if mi.Scope != "" && !slices.Contains(w.Granted, mi.Scope) {
			return false, fmt.Sprintf("TideCal has not granted TideMail the %s scope", mi.Scope)
		}
	}
	return true, ""
}

// Needs lists the calendar methods each interface feature uses.
var Needs = struct {
	Invitations, Agenda, Slots, Create, Linked []string
}{
	Invitations: []string{svc.MCalInvitePreview, svc.MCalInviteRespond},
	Agenda:      []string{svc.MCalAgenda},
	Slots:       []string{svc.MCalSlotsPropose},
	Create:      []string{svc.MCalEventCreate},
	Linked:      []string{svc.MCalEventsLinked},
}

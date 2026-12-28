// Package appearance reads the desktop's light/dark preference from the
// freedesktop Settings portal (org.freedesktop.appearance color-scheme) and
// reports changes to it. GNOME, KDE and other desktops that ship
// xdg-desktop-portal publish the setting there; it is the same source GTK,
// libadwaita and terminals such as Ghostty follow.
package appearance

import (
	"context"
	"errors"
	"fmt"
	"sync"
	"time"

	"github.com/godbus/dbus/v5"
)

// Scheme is the desktop's color-scheme preference.
type Scheme uint8

const (
	// Unknown means the preference could not be read (no session bus, no
	// portal, or a portal without the setting).
	Unknown Scheme = iota
	// NoPreference is the portal's "default". GNOME reports it for its Light
	// style, and GTK/libadwaita render it light.
	NoPreference
	// Dark is the portal's "prefer-dark".
	Dark
	// Light is the portal's "prefer-light".
	Light
)

// PrefersLight reports whether a desktop with this preference looks light.
// Unknown is not light: without a desktop answer the dark theme is used.
func (s Scheme) PrefersLight() bool { return s == NoPreference || s == Light }

func (s Scheme) String() string {
	switch s {
	case NoPreference:
		return "default"
	case Dark:
		return "dark"
	case Light:
		return "light"
	}
	return "unknown"
}

const (
	portalService   = "org.freedesktop.portal.Desktop"
	portalPath      = dbus.ObjectPath("/org/freedesktop/portal/desktop")
	settingsIface   = "org.freedesktop.portal.Settings"
	appearanceNS    = "org.freedesktop.appearance"
	colorSchemeKey  = "color-scheme"
	settingChanged  = settingsIface + ".SettingChanged"
	signalBuffer    = 8
	maxVariantDepth = 4
	ownerLookupTime = time.Second
)

// schemeFromPortal maps the portal's uint32 value (0 default, 1 prefer-dark,
// 2 prefer-light) to a Scheme.
func schemeFromPortal(v uint32) Scheme {
	switch v {
	case 0:
		return NoPreference
	case 1:
		return Dark
	case 2:
		return Light
	}
	return Unknown
}

// decodeValue unwraps the variant a portal returns. ReadOne returns the value
// in one variant; the older Read wraps it in a second one.
func decodeValue(v any) (Scheme, bool) {
	for range maxVariantDepth {
		switch x := v.(type) {
		case dbus.Variant:
			v = x.Value()
		case uint32:
			s := schemeFromPortal(x)
			return s, s != Unknown
		default:
			return Unknown, false
		}
	}
	return Unknown, false
}

// decodeSignal returns the new scheme carried by a SettingChanged signal, or
// false when the signal is about some other setting.
func decodeSignal(signal *dbus.Signal) (Scheme, bool) {
	if signal == nil || signal.Name != settingChanged || len(signal.Body) < 3 {
		return Unknown, false
	}
	ns, _ := signal.Body[0].(string)
	key, _ := signal.Body[1].(string)
	if ns != appearanceNS || key != colorSchemeKey {
		return Unknown, false
	}
	return decodeValue(signal.Body[2])
}

// transport is the D-Bus side of a Watcher, replaced by a fake in tests.
type transport interface {
	Read(ctx context.Context) (Scheme, error)
	Owner(ctx context.Context, name string) (dbus.Sender, error)
	Signals() <-chan *dbus.Signal
	Close() error
}

// Watcher reports color-scheme changes. The caller owns it and must Close it.
type Watcher struct {
	t           transport
	initial     Scheme
	changes     chan Scheme
	ctx         context.Context
	cancel      context.CancelFunc
	done        chan struct{}
	forwardDone chan struct{}
	closeOnce   sync.Once
	closeErr    error
}

// Read returns the current preference over a short-lived connection.
func Read(ctx context.Context) (Scheme, error) {
	t, err := openDBusTransport(ctx, false)
	if err != nil {
		return Unknown, err
	}
	defer func() { _ = t.Close() }()
	return t.Read(ctx)
}

// Open subscribes to color-scheme changes and reads the current preference,
// available from Initial.
func Open(ctx context.Context) (*Watcher, error) {
	t, err := openDBusTransport(ctx, true)
	if err != nil {
		return nil, err
	}
	return newWatcher(ctx, t)
}

func newWatcher(ctx context.Context, t transport) (*Watcher, error) {
	initial, err := t.Read(ctx)
	if err != nil {
		_ = t.Close()
		return nil, err
	}
	wctx, cancel := context.WithCancel(context.Background())
	w := &Watcher{
		t:           t,
		initial:     initial,
		changes:     make(chan Scheme, signalBuffer),
		ctx:         wctx,
		cancel:      cancel,
		done:        make(chan struct{}),
		forwardDone: make(chan struct{}),
	}
	go w.forward()
	return w, nil
}

// Initial is the preference read when the watcher opened.
func (w *Watcher) Initial() Scheme { return w.initial }

// Changes delivers each new preference. It is closed when the watcher closes
// or the bus connection ends.
func (w *Watcher) Changes() <-chan Scheme { return w.changes }

// Close stops the watcher and its bus connection. It is safe to call twice.
func (w *Watcher) Close() error {
	w.closeOnce.Do(func() {
		w.cancel()
		close(w.done)
		<-w.forwardDone
		w.closeErr = w.t.Close()
	})
	return w.closeErr
}

func (w *Watcher) forward() {
	defer close(w.forwardDone)
	defer close(w.changes)
	for {
		select {
		case <-w.done:
			return
		case signal, ok := <-w.t.Signals():
			if !ok {
				return
			}
			scheme, ok := decodeSignal(signal)
			if !ok {
				continue
			}
			if !w.authorizedSender(signal) {
				continue
			}
			select {
			case w.changes <- scheme:
			case <-w.done:
				return
			}
		}
	}
}

// authorizedSender checks the signal comes from the current owner of the portal
// on the session bus. It looks the owner up fresh every time so a portal
// restart is followed, and fails closed on an empty sender, lookup error, or
// lookup timeout.
func (w *Watcher) authorizedSender(signal *dbus.Signal) bool {
	if signal == nil || signal.Sender == "" {
		return false
	}
	ctx, cancel := context.WithTimeout(w.ctx, ownerLookupTime)
	defer cancel()
	owner, err := w.t.Owner(ctx, portalService)
	if err != nil || owner == "" {
		return false
	}
	return signal.Sender == string(owner)
}

type dbusTransport struct {
	conn    *dbus.Conn
	object  dbus.BusObject
	signals chan *dbus.Signal
	match   []dbus.MatchOption
}

func openDBusTransport(ctx context.Context, subscribe bool) (*dbusTransport, error) {
	// ctx bounds the setup calls only. It must not be given to the connection
	// (dbus.WithContext): godbus closes the connection when that context ends,
	// which would end a watcher as soon as Open returned.
	conn, err := dbus.SessionBusPrivate()
	if err != nil {
		return nil, fmt.Errorf("appearance: connect session bus: %w", err)
	}
	fail := func(step string, cause error) (*dbusTransport, error) {
		_ = conn.Close()
		return nil, fmt.Errorf("appearance: %s: %w", step, cause)
	}
	if err := conn.Auth(nil); err != nil {
		return fail("authenticate session bus", err)
	}
	if err := conn.Hello(); err != nil {
		return fail("hello session bus", err)
	}
	t := &dbusTransport{conn: conn, object: conn.Object(portalService, portalPath)}
	if subscribe {
		t.match = portalMatchOptions()
		if err := conn.AddMatchSignalContext(ctx, t.match...); err != nil {
			return fail("subscribe to setting changes", err)
		}
		t.signals = make(chan *dbus.Signal, signalBuffer)
		conn.Signal(t.signals)
	}
	return t, nil
}

func portalMatchOptions() []dbus.MatchOption {
	return []dbus.MatchOption{
		dbus.WithMatchSender(portalService),
		dbus.WithMatchObjectPath(portalPath),
		dbus.WithMatchInterface(settingsIface),
		dbus.WithMatchMember("SettingChanged"),
		dbus.WithMatchArg(0, appearanceNS),
	}
}

var errNoColorScheme = errors.New("appearance: portal has no color-scheme setting")

func (t *dbusTransport) Read(ctx context.Context) (Scheme, error) {
	var value dbus.Variant
	err := t.object.CallWithContext(ctx, settingsIface+".ReadOne", 0, appearanceNS, colorSchemeKey).Store(&value)
	if err != nil {
		// Portals before version 2 only have the deprecated Read.
		if err2 := t.object.CallWithContext(ctx, settingsIface+".Read", 0, appearanceNS, colorSchemeKey).Store(&value); err2 != nil {
			return Unknown, fmt.Errorf("appearance: read color-scheme: %w", err)
		}
	}
	scheme, ok := decodeValue(value)
	if !ok {
		return Unknown, errNoColorScheme
	}
	return scheme, nil
}

func (t *dbusTransport) Owner(ctx context.Context, name string) (dbus.Sender, error) {
	call := t.conn.BusObject().CallWithContext(ctx, "org.freedesktop.DBus.GetNameOwner", 0, name)
	if call.Err != nil {
		return "", fmt.Errorf("appearance: get owner of %s: %w", name, call.Err)
	}
	var owner string
	if err := call.Store(&owner); err != nil {
		return "", fmt.Errorf("appearance: get owner of %s: %w", name, err)
	}
	if owner == "" {
		return "", fmt.Errorf("appearance: get owner of %s: no owner", name)
	}
	return dbus.Sender(owner), nil
}

func (t *dbusTransport) Signals() <-chan *dbus.Signal { return t.signals }

func (t *dbusTransport) Close() error {
	var removeErr error
	if t.match != nil {
		removeErr = t.conn.RemoveMatchSignal(t.match...)
	}
	closeErr := t.conn.Close()
	if removeErr != nil {
		return removeErr
	}
	return closeErr
}

package appearance

import (
	"context"
	"errors"
	"os"
	"os/exec"
	"reflect"
	"sync"
	"testing"
	"time"

	"github.com/godbus/dbus/v5"
)

const portalOwner = ":1.42"

func TestDecodeValue(t *testing.T) {
	tests := []struct {
		name string
		in   any
		want Scheme
		ok   bool
	}{
		{"default", dbus.MakeVariant(uint32(0)), NoPreference, true},
		{"prefer dark", dbus.MakeVariant(uint32(1)), Dark, true},
		{"prefer light", dbus.MakeVariant(uint32(2)), Light, true},
		{"double variant from Read", dbus.MakeVariant(dbus.MakeVariant(uint32(1))), Dark, true},
		{"out of range", dbus.MakeVariant(uint32(7)), Unknown, false},
		{"wrong type", dbus.MakeVariant("dark"), Unknown, false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, ok := decodeValue(tt.in)
			if got != tt.want || ok != tt.ok {
				t.Fatalf("decodeValue = %v, %v; want %v, %v", got, ok, tt.want, tt.ok)
			}
		})
	}
}

func TestPrefersLight(t *testing.T) {
	for s, want := range map[Scheme]bool{Unknown: false, NoPreference: true, Dark: false, Light: true} {
		if s.PrefersLight() != want {
			t.Errorf("%v.PrefersLight() = %v", s, !want)
		}
	}
}

func colorSchemeSignal(ns, key string, v uint32) *dbus.Signal {
	return &dbus.Signal{Name: settingChanged, Body: []any{ns, key, dbus.MakeVariant(v)}}
}

func colorSchemeSignalFrom(sender string, v uint32) *dbus.Signal {
	s := colorSchemeSignal(appearanceNS, colorSchemeKey, v)
	s.Sender = sender
	return s
}

func drainChanges(w *Watcher) []Scheme {
	var got []Scheme
	for s := range w.Changes() {
		got = append(got, s)
	}
	return got
}

func TestDecodeSignalIgnoresOtherSettings(t *testing.T) {
	if s, ok := decodeSignal(colorSchemeSignal(appearanceNS, colorSchemeKey, 1)); !ok || s != Dark {
		t.Fatalf("color-scheme signal decoded to %v, %v", s, ok)
	}
	if _, ok := decodeSignal(colorSchemeSignal(appearanceNS, "accent-color", 1)); ok {
		t.Fatal("another appearance key must be ignored")
	}
	if _, ok := decodeSignal(colorSchemeSignal("org.gnome.desktop.interface", colorSchemeKey, 1)); ok {
		t.Fatal("another namespace must be ignored")
	}
	if _, ok := decodeSignal(&dbus.Signal{Name: settingChanged, Body: []any{appearanceNS}}); ok {
		t.Fatal("a short body must be ignored")
	}
}

type fakeTransport struct {
	mu         sync.Mutex
	scheme     Scheme
	err        error
	signals    chan *dbus.Signal
	closed     bool
	owner      dbus.Sender
	ownerErr   error
	ownerFn    func(context.Context, string) (dbus.Sender, error)
	ownerCalls int
	ownerNames []string
}

func (f *fakeTransport) Read(context.Context) (Scheme, error) { return f.scheme, f.err }
func (f *fakeTransport) Signals() <-chan *dbus.Signal         { return f.signals }
func (f *fakeTransport) Close() error {
	f.mu.Lock()
	f.closed = true
	f.mu.Unlock()
	return nil
}

func (f *fakeTransport) Owner(ctx context.Context, name string) (dbus.Sender, error) {
	f.mu.Lock()
	f.ownerCalls++
	f.ownerNames = append(f.ownerNames, name)
	fn, owner, err := f.ownerFn, f.owner, f.ownerErr
	f.mu.Unlock()
	if fn != nil {
		return fn(ctx, name)
	}
	return owner, err
}

func (f *fakeTransport) setOwner(owner dbus.Sender) {
	f.mu.Lock()
	f.owner = owner
	f.mu.Unlock()
}

func (f *fakeTransport) ownerCallCount() int {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.ownerCalls
}

func (f *fakeTransport) ownerCallNames() []string {
	f.mu.Lock()
	defer f.mu.Unlock()
	return append([]string(nil), f.ownerNames...)
}

func TestWatcherForwardsColorSchemeChanges(t *testing.T) {
	ft := &fakeTransport{scheme: NoPreference, signals: make(chan *dbus.Signal, 4), owner: portalOwner}
	w, err := newWatcher(context.Background(), ft)
	if err != nil {
		t.Fatal(err)
	}
	defer w.Close()
	if w.Initial() != NoPreference {
		t.Fatalf("initial = %v", w.Initial())
	}
	ft.signals <- colorSchemeSignalFrom(portalOwner, 3)
	ft.signals <- colorSchemeSignalFrom(portalOwner, 1)
	select {
	case got := <-w.Changes():
		if got != Dark {
			t.Fatalf("change = %v, want dark", got)
		}
	case <-time.After(time.Second):
		t.Fatal("no change delivered")
	}
}

func TestWatcherIgnoresForeignSender(t *testing.T) {
	ft := &fakeTransport{scheme: NoPreference, signals: make(chan *dbus.Signal, 4), owner: portalOwner}
	w, err := newWatcher(context.Background(), ft)
	if err != nil {
		t.Fatal(err)
	}
	ft.signals <- colorSchemeSignalFrom(":1.99", 1)
	ft.signals <- colorSchemeSignalFrom(portalOwner, 2)
	close(ft.signals)
	got := drainChanges(w)
	if !reflect.DeepEqual(got, []Scheme{Light}) {
		t.Fatalf("changes = %v, want only the owner signal [light]", got)
	}
	_ = w.Close()
}

func TestWatcherDeliversOwnerSignal(t *testing.T) {
	var deadlineOK bool
	ft := &fakeTransport{
		scheme:  NoPreference,
		signals: make(chan *dbus.Signal, 2),
		ownerFn: func(ctx context.Context, name string) (dbus.Sender, error) {
			dl, ok := ctx.Deadline()
			remaining := time.Until(dl)
			deadlineOK = ok && remaining > 0 && remaining <= time.Second+100*time.Millisecond
			return portalOwner, nil
		},
	}
	w, err := newWatcher(context.Background(), ft)
	if err != nil {
		t.Fatal(err)
	}
	ft.signals <- colorSchemeSignalFrom(portalOwner, 1)
	close(ft.signals)
	got := drainChanges(w)
	if !reflect.DeepEqual(got, []Scheme{Dark}) {
		t.Fatalf("changes = %v, want [dark]", got)
	}
	if names := ft.ownerCallNames(); !reflect.DeepEqual(names, []string{portalService}) {
		t.Fatalf("Owner names = %q, want %q", names, []string{portalService})
	}
	if !deadlineOK {
		t.Fatal("Owner lookup context had no ~1s deadline")
	}
	_ = w.Close()
}

func TestWatcherFollowsPortalOwnerChange(t *testing.T) {
	ft := &fakeTransport{scheme: NoPreference, signals: make(chan *dbus.Signal, 4), owner: ":1.10"}
	w, err := newWatcher(context.Background(), ft)
	if err != nil {
		t.Fatal(err)
	}
	defer w.Close()
	ft.signals <- colorSchemeSignalFrom(":1.10", 1)
	select {
	case got := <-w.Changes():
		if got != Dark {
			t.Fatalf("first change = %v, want dark", got)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("first owner signal not delivered")
	}
	ft.setOwner(":1.20")
	ft.signals <- colorSchemeSignalFrom(":1.10", 1)
	ft.signals <- colorSchemeSignalFrom(":1.20", 2)
	select {
	case got := <-w.Changes():
		if got != Light {
			t.Fatalf("change after restart = %v, want light (old owner signal must be ignored)", got)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("new owner signal not delivered")
	}
}

func TestWatcherFailsClosedWhenOwnerLookupFails(t *testing.T) {
	tests := []struct {
		name string
		fn   func(call int) (dbus.Sender, error)
	}{
		{"lookup error", func(call int) (dbus.Sender, error) {
			if call == 1 {
				return "", errors.New("lookup failed")
			}
			return portalOwner, nil
		}},
		{"empty owner", func(call int) (dbus.Sender, error) {
			if call == 1 {
				return "", nil
			}
			return portalOwner, nil
		}},
		{"error with stale owner", func(call int) (dbus.Sender, error) {
			if call == 1 {
				return portalOwner, errors.New("lookup failed with stale owner")
			}
			return portalOwner, nil
		}},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			call := 0
			ft := &fakeTransport{
				scheme:  NoPreference,
				signals: make(chan *dbus.Signal, 4),
				ownerFn: func(context.Context, string) (dbus.Sender, error) {
					call++
					return tc.fn(call)
				},
			}
			w, err := newWatcher(context.Background(), ft)
			if err != nil {
				t.Fatal(err)
			}
			ft.signals <- colorSchemeSignalFrom(portalOwner, 1)
			ft.signals <- colorSchemeSignalFrom(portalOwner, 2)
			close(ft.signals)
			got := drainChanges(w)
			if !reflect.DeepEqual(got, []Scheme{Light}) {
				t.Fatalf("changes = %v, want [light] after fail-closed first lookup", got)
			}
			_ = w.Close()
		})
	}
}

func TestWatcherIgnoresEmptySender(t *testing.T) {
	ft := &fakeTransport{scheme: NoPreference, signals: make(chan *dbus.Signal, 4), owner: portalOwner}
	w, err := newWatcher(context.Background(), ft)
	if err != nil {
		t.Fatal(err)
	}
	ft.signals <- colorSchemeSignalFrom("", 1)
	ft.signals <- colorSchemeSignalFrom(portalOwner, 2)
	close(ft.signals)
	got := drainChanges(w)
	if !reflect.DeepEqual(got, []Scheme{Light}) {
		t.Fatalf("changes = %v, want [light]", got)
	}
	if calls := ft.ownerCallCount(); calls != 1 {
		t.Fatalf("Owner calls = %d, want 1 (empty sender must not trigger lookup)", calls)
	}
	_ = w.Close()
}

func TestWatcherIgnoresUnrelatedWithoutOwnerLookup(t *testing.T) {
	ft := &fakeTransport{scheme: NoPreference, signals: make(chan *dbus.Signal, 4), owner: portalOwner}
	w, err := newWatcher(context.Background(), ft)
	if err != nil {
		t.Fatal(err)
	}
	sig := colorSchemeSignal(appearanceNS, "accent-color", 1)
	sig.Sender = portalOwner
	ft.signals <- sig
	close(ft.signals)
	if got := drainChanges(w); len(got) != 0 {
		t.Fatalf("changes = %v, want none", got)
	}
	if calls := ft.ownerCallCount(); calls != 0 {
		t.Fatalf("Owner calls = %d, want 0 for unrelated signal", calls)
	}
	_ = w.Close()
}

func TestWatcherCloseCancelsBlockedOwner(t *testing.T) {
	entered := make(chan struct{})
	ownerDone := make(chan error, 1)
	ft := &fakeTransport{
		scheme:  NoPreference,
		signals: make(chan *dbus.Signal, 1),
		ownerFn: func(ctx context.Context, _ string) (dbus.Sender, error) {
			close(entered)
			<-ctx.Done()
			ownerDone <- ctx.Err()
			return "", ctx.Err()
		},
	}
	w, err := newWatcher(context.Background(), ft)
	if err != nil {
		t.Fatal(err)
	}
	ft.signals <- colorSchemeSignalFrom(portalOwner, 1)
	select {
	case <-entered:
	case <-time.After(2 * time.Second):
		t.Fatal("Owner lookup was never called")
	}
	closed := make(chan error, 1)
	go func() { closed <- w.Close() }()
	select {
	case err := <-closed:
		if err != nil {
			t.Fatalf("Close: %v", err)
		}
	case <-time.After(500 * time.Millisecond):
		t.Fatal("Close blocked on Owner lookup (waited >500ms; did Close cancel watcher ctx?)")
	}
	select {
	case err := <-ownerDone:
		if !errors.Is(err, context.Canceled) {
			t.Fatalf("blocked Owner error = %v; want context.Canceled from Close (not 1s timeout)", err)
		}
	case <-time.After(time.Second):
		t.Fatal("Owner lookup did not end after Close")
	}
	select {
	case _, ok := <-w.Changes():
		if ok {
			t.Fatal("Changes not closed after Close")
		}
	default:
		t.Fatal("Changes was not closed before Close returned")
	}
}

func TestWatcherOwnerLookupSurvivesOpenContextCancel(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	ft := &fakeTransport{
		scheme:  NoPreference,
		signals: make(chan *dbus.Signal, 2),
		ownerFn: func(ctx context.Context, _ string) (dbus.Sender, error) {
			if err := ctx.Err(); err != nil {
				return "", err
			}
			if _, ok := ctx.Deadline(); !ok {
				return "", errors.New("owner lookup has no deadline")
			}
			return portalOwner, nil
		},
	}
	w, err := newWatcher(ctx, ft)
	if err != nil {
		t.Fatal(err)
	}
	cancel()
	ft.signals <- colorSchemeSignalFrom(portalOwner, 1)
	close(ft.signals)
	got := drainChanges(w)
	if !reflect.DeepEqual(got, []Scheme{Dark}) {
		t.Fatalf("changes = %v, want [dark] after Open ctx cancel", got)
	}
	if calls := ft.ownerCallCount(); calls != 1 {
		t.Fatalf("Owner calls = %d, want 1", calls)
	}
	_ = w.Close()
}

func TestPortalMatchOptions(t *testing.T) {
	opts := portalMatchOptions()
	for _, want := range []dbus.MatchOption{
		dbus.WithMatchSender(portalService),
		dbus.WithMatchObjectPath(portalPath),
		dbus.WithMatchInterface(settingsIface),
		dbus.WithMatchMember("SettingChanged"),
		dbus.WithMatchArg(0, appearanceNS),
	} {
		found := false
		for _, got := range opts {
			if got == want {
				found = true
				break
			}
		}
		if !found {
			t.Errorf("portalMatchOptions() missing option %+v", want)
		}
	}
}

type helperOwner interface {
	Owner(context.Context, string) (dbus.Sender, error)
}

type helperTransport struct {
	tr    *dbusTransport
	owner helperOwner
}

func (h helperTransport) Read(context.Context) (Scheme, error) { return NoPreference, nil }
func (h helperTransport) Owner(ctx context.Context, name string) (dbus.Sender, error) {
	if h.owner == nil {
		return "", errors.New("transport has no Owner method")
	}
	return h.owner.Owner(ctx, name)
}
func (h helperTransport) Signals() <-chan *dbus.Signal { return h.tr.Signals() }
func (h helperTransport) Close() error                 { return nil }

func helperBusConn(t *testing.T) *dbus.Conn {
	t.Helper()
	conn, err := dbus.SessionBusPrivate()
	if err != nil {
		t.Fatal(err)
	}
	if err := conn.Auth(nil); err != nil {
		t.Fatal(err)
	}
	if err := conn.Hello(); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = conn.Close() })
	return conn
}

func helperEmit(t *testing.T, conn *dbus.Conn, value uint32) {
	t.Helper()
	if err := conn.Emit(portalPath, settingChanged, appearanceNS, colorSchemeKey, dbus.MakeVariant(value)); err != nil {
		t.Fatal(err)
	}
}

func helperNext(t *testing.T, w *Watcher) Scheme {
	t.Helper()
	select {
	case s := <-w.Changes():
		return s
	case <-time.After(2 * time.Second):
		t.Fatal("timed out waiting for change")
		return Unknown
	}
}

func TestPortalMatchRuleHelper(t *testing.T) {
	if os.Getenv("TIDEMAIL_APPEARANCE_MATCH_HELPER") != "1" {
		t.Skip("subprocess helper")
	}
	tr, err := openDBusTransport(context.Background(), true)
	if err != nil {
		t.Fatalf("openDBusTransport: %v", err)
	}
	want := dbus.WithMatchSender(portalService)
	found := false
	for _, opt := range tr.match {
		if opt == want {
			found = true
			break
		}
	}
	if !found {
		_ = tr.Close()
		t.Fatalf("match options %+v do not include sender=%s", tr.match, portalService)
	}

	ol, ok := any(tr).(helperOwner)
	if !ok {
		_ = tr.Close()
		t.Fatal("dbusTransport has no Owner method")
	}
	lookupCtx, cancel := context.WithTimeout(context.Background(), time.Second)
	defer cancel()
	if _, err := ol.Owner(lookupCtx, "org.example.NotOwned"); err == nil {
		_ = tr.Close()
		t.Fatal("Owner succeeded for a name with no owner")
	}

	ownerConn := helperBusConn(t)
	if reply, err := ownerConn.RequestName(portalService, dbus.NameFlagDoNotQueue); err != nil || reply != dbus.RequestNameReplyPrimaryOwner {
		_ = tr.Close()
		t.Fatalf("owner RequestName = %v, %v", reply, err)
	}
	t.Cleanup(func() { _, _ = ownerConn.ReleaseName(portalService) })
	owner, err := ol.Owner(lookupCtx, portalService)
	if err != nil || owner == "" || string(owner) != ownerConn.Names()[0] {
		_ = tr.Close()
		t.Fatalf("Owner(portal) = %q, %v; want %q", owner, err, ownerConn.Names()[0])
	}

	w, err := newWatcher(context.Background(), helperTransport{tr: tr, owner: ol})
	if err != nil {
		_ = tr.Close()
		t.Fatal(err)
	}
	t.Cleanup(func() {
		_ = w.Close()
		_ = tr.Close()
	})

	helperEmit(t, ownerConn, 1)
	if got := helperNext(t, w); got != Dark {
		t.Fatalf("owner signal = %v, want dark", got)
	}
	foreignConn := helperBusConn(t)
	helperEmit(t, foreignConn, 2)
	helperEmit(t, ownerConn, 0)
	if got := helperNext(t, w); got != NoPreference {
		t.Fatalf("foreign peer signal accepted: got %v, want default", got)
	}

	if _, err := ownerConn.ReleaseName(portalService); err != nil {
		t.Fatal(err)
	}
	if reply, err := foreignConn.RequestName(portalService, dbus.NameFlagDoNotQueue); err != nil || reply != dbus.RequestNameReplyPrimaryOwner {
		t.Fatalf("new owner RequestName = %v, %v", reply, err)
	}
	helperEmit(t, ownerConn, 2)
	helperEmit(t, foreignConn, 1)
	if got := helperNext(t, w); got != Dark {
		t.Fatalf("owner restart = %v, want dark from new owner", got)
	}
}

func TestPortalMatchRuleIncludesSender(t *testing.T) {
	if _, err := exec.LookPath("dbus-run-session"); err != nil {
		t.Skip("dbus-run-session not installed")
	}
	exe, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	cmd := exec.Command("dbus-run-session", "--", exe, "-test.run=^TestPortalMatchRuleHelper$")
	cmd.Env = append(os.Environ(), "TIDEMAIL_APPEARANCE_MATCH_HELPER=1")
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("match-rule helper under dbus-run-session: %v\n%s", err, out)
	}
}

func TestWatcherCloseEndsChanges(t *testing.T) {
	ft := &fakeTransport{scheme: Dark, signals: make(chan *dbus.Signal)}
	w, err := newWatcher(context.Background(), ft)
	if err != nil {
		t.Fatal(err)
	}
	_ = w.Close()
	_ = w.Close()
	select {
	case _, ok := <-w.Changes():
		if ok {
			t.Fatal("changes delivered a value after close")
		}
	case <-time.After(time.Second):
		t.Fatal("changes not closed")
	}
	if !ft.closed {
		t.Fatal("transport not closed")
	}
}

func TestWatcherOpenFailsWhenReadFails(t *testing.T) {
	ft := &fakeTransport{err: errors.New("no portal"), signals: make(chan *dbus.Signal)}
	if _, err := newWatcher(context.Background(), ft); err == nil {
		t.Fatal("expected an error")
	}
	if !ft.closed {
		t.Fatal("transport must be closed when the first read fails")
	}
}

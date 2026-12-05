package appearance

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/godbus/dbus/v5"
)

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
	scheme  Scheme
	err     error
	signals chan *dbus.Signal
	closed  bool
}

func (f *fakeTransport) Read(context.Context) (Scheme, error) { return f.scheme, f.err }
func (f *fakeTransport) Signals() <-chan *dbus.Signal         { return f.signals }
func (f *fakeTransport) Close() error                         { f.closed = true; return nil }

func TestWatcherForwardsColorSchemeChanges(t *testing.T) {
	ft := &fakeTransport{scheme: NoPreference, signals: make(chan *dbus.Signal, 4)}
	w, err := newWatcher(context.Background(), ft)
	if err != nil {
		t.Fatal(err)
	}
	defer w.Close()
	if w.Initial() != NoPreference {
		t.Fatalf("initial = %v", w.Initial())
	}
	ft.signals <- colorSchemeSignal(appearanceNS, "accent-color", 3)
	ft.signals <- colorSchemeSignal(appearanceNS, colorSchemeKey, 1)
	select {
	case got := <-w.Changes():
		if got != Dark {
			t.Fatalf("change = %v, want dark", got)
		}
	case <-time.After(time.Second):
		t.Fatal("no change delivered")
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

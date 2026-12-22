package ui

import (
	"context"
	"errors"
	"fmt"
	"os"
	"strconv"
	"sync"
	"testing"
	"time"

	"github.com/godbus/dbus/v5"
)

// authTestTransport implements kwinTransport with a configurable owner for
// org.kde.KWin. Owner may change between callback invocations.
type authTestTransport struct {
	mu        sync.Mutex
	owner     dbus.Sender
	ownerErr  error
	ownerFunc func(ctx context.Context, name string) (dbus.Sender, error)
	onRun     func(ctx context.Context, script, plugin string, listener any) error
	listener  any
}

func (f *authTestTransport) Export(v any, path dbus.ObjectPath, iface string) (string, func(), error) {
	f.listener = v
	return ":1.42", func() {}, nil
}

func (f *authTestTransport) RunScript(ctx context.Context, script, plugin string) error {
	if f.onRun != nil {
		return f.onRun(ctx, script, plugin, f.listener)
	}
	return nil
}

func (f *authTestTransport) StartScript(ctx context.Context, script, plugin string) (func(), error) {
	if err := f.RunScript(ctx, script, plugin); err != nil {
		return nil, err
	}
	return func() {}, nil
}

func (f *authTestTransport) Owner(ctx context.Context, name string) (dbus.Sender, error) {
	if f.ownerFunc != nil {
		return f.ownerFunc(ctx, name)
	}
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.owner, f.ownerErr
}

func (f *authTestTransport) setOwner(owner dbus.Sender) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.owner = owner
}

func assertAccessDenied(t *testing.T, err *dbus.Error) {
	t.Helper()
	if err == nil {
		t.Fatal("callback accepted an unauthenticated sender")
	}
	if err.Name != "org.freedesktop.DBus.Error.AccessDenied" {
		t.Fatalf("callback error = %q, want AccessDenied", err.Name)
	}
}

func TestKDEListenerAcceptsCurrentOwner(t *testing.T) {
	self := os.Getpid()
	probeData := `[{"uuid":"{w1}","pid":` + strconv.Itoa(self) + `}]`
	fake := &authTestTransport{owner: ":1.42"}
	fake.onRun = func(_ context.Context, _ string, _ string, listener any) error {
		if err := listener.(*kdeProbeListener).Candidates(":1.42", probeData); err != nil {
			return err
		}
		return nil
	}
	got, err := captureKDEWindow(context.Background(), []int{self}, fake)
	if err != nil || got != "{w1}" {
		t.Fatalf("captureKDEWindow() = (%q, %v), want ({w1}, nil)", got, err)
	}

	fake = &authTestTransport{owner: ":1.42"}
	fake.onRun = func(_ context.Context, _ string, _ string, listener any) error {
		if err := listener.(*kdeFocusListener).Result(":1.42", "focused"); err != nil {
			return err
		}
		return nil
	}
	if err := focusKDEWindow(context.Background(), "{w1}", fake); err != nil {
		t.Fatalf("focusKDEWindow() = %v, want nil", err)
	}
}

func TestKDEListenerRejectsForeignSender(t *testing.T) {
	t.Run("probe", func(t *testing.T) {
		self := os.Getpid()
		fake := &authTestTransport{owner: ":1.42"}
		fake.onRun = func(_ context.Context, _ string, _ string, listener any) error {
			assertAccessDenied(t, listener.(*kdeProbeListener).Candidates(":1.99", `[{"uuid":"{evil}","pid":`+strconv.Itoa(self)+`}]`))
			assertAccessDenied(t, listener.(*kdeProbeListener).Candidates("", `[{"uuid":"{evil}","pid":`+strconv.Itoa(self)+`}]`))
			if err := listener.(*kdeProbeListener).Candidates(":1.42", `[{"uuid":"{w1}","pid":`+strconv.Itoa(self)+`}]`); err != nil {
				return err
			}
			return nil
		}
		got, err := captureKDEWindow(context.Background(), []int{self}, fake)
		if err != nil || got != "{w1}" {
			t.Fatalf("captureKDEWindow() = (%q, %v), want ({w1}, nil)", got, err)
		}
	})

	t.Run("focus", func(t *testing.T) {
		fake := &authTestTransport{owner: ":1.42"}
		fake.onRun = func(_ context.Context, _ string, _ string, listener any) error {
			assertAccessDenied(t, listener.(*kdeFocusListener).Result(":1.99", "gone"))
			assertAccessDenied(t, listener.(*kdeFocusListener).Result("", "gone"))
			if err := listener.(*kdeFocusListener).Result(":1.42", "focused"); err != nil {
				return err
			}
			return nil
		}
		if err := focusKDEWindow(context.Background(), "{w1}", fake); err != nil {
			t.Fatalf("focusKDEWindow() = %v, want nil", err)
		}
	})
}

func TestKDEListenerFollowsOwnerChange(t *testing.T) {
	self := os.Getpid()
	fake := &authTestTransport{owner: ":1.42"}
	fake.onRun = func(_ context.Context, _ string, _ string, listener any) error {
		fake.setOwner(":1.99")
		assertAccessDenied(t, listener.(*kdeProbeListener).Candidates(":1.42", `[{"uuid":"{old}","pid":`+strconv.Itoa(self)+`}]`))
		fake.setOwner(":1.42")
		assertAccessDenied(t, listener.(*kdeProbeListener).Candidates(":1.99", `[{"uuid":"{stale}","pid":`+strconv.Itoa(self)+`}]`))
		fake.setOwner(":1.99")
		if err := listener.(*kdeProbeListener).Candidates(":1.99", `[{"uuid":"{new}","pid":`+strconv.Itoa(self)+`}]`); err != nil {
			return err
		}
		return nil
	}
	got, err := captureKDEWindow(context.Background(), []int{self}, fake)
	if err != nil || got != "{new}" {
		t.Fatalf("captureKDEWindow() = (%q, %v), want ({new}, nil)", got, err)
	}

	fake = &authTestTransport{owner: ":1.42"}
	fake.onRun = func(_ context.Context, _ string, _ string, listener any) error {
		fake.setOwner(":1.99")
		assertAccessDenied(t, listener.(*kdeFocusListener).Result(":1.42", "gone"))
		if err := listener.(*kdeFocusListener).Result(":1.99", "focused"); err != nil {
			return err
		}
		return nil
	}
	if err := focusKDEWindow(context.Background(), "{w1}", fake); err != nil {
		t.Fatalf("focusKDEWindow() = %v, want nil", err)
	}
}

func TestKDEListenerFailsClosedWithoutOwner(t *testing.T) {
	for _, tc := range []struct {
		name  string
		owner dbus.Sender
		err   error
	}{
		{name: "missing owner"},
		{name: "lookup error", err: errors.New("bus down")},
		{name: "lookup error with matching owner", owner: ":1.42", err: errors.New("bus down")},
	} {
		t.Run(tc.name, func(t *testing.T) {
			fake := &authTestTransport{owner: tc.owner, ownerErr: tc.err}
			fake.onRun = func(_ context.Context, _ string, _ string, listener any) error {
				assertAccessDenied(t, listener.(*kdeProbeListener).Candidates(":1.42", `[]`))
				return nil
			}
			ctx, cancel := context.WithTimeout(context.Background(), 30*time.Millisecond)
			defer cancel()
			if _, err := captureKDEWindow(ctx, []int{os.Getpid()}, fake); err == nil {
				t.Fatal("captureKDEWindow succeeded without an owner")
			}

			fake.onRun = func(_ context.Context, _ string, _ string, listener any) error {
				assertAccessDenied(t, listener.(*kdeFocusListener).Result(":1.42", "focused"))
				return nil
			}
			ctx2, cancel2 := context.WithTimeout(context.Background(), 30*time.Millisecond)
			defer cancel2()
			if err := focusKDEWindow(ctx2, "{w1}", fake); err == nil {
				t.Fatal("focusKDEWindow succeeded without an owner")
			}
		})
	}
}

func TestKDEListenerConcurrentSenderChecks(t *testing.T) {
	self := os.Getpid()
	fake := &authTestTransport{owner: ":1.42"}
	type result struct {
		sender dbus.Sender
		derr   *dbus.Error
	}
	fake.onRun = func(_ context.Context, _ string, _ string, listener any) error {
		const invalid = 16
		var ready sync.WaitGroup
		ready.Add(invalid + 1)
		start := make(chan struct{})
		results := make(chan result, invalid+1)
		for i := 0; i < invalid; i++ {
			go func() {
				ready.Done()
				<-start
				derr := listener.(*kdeProbeListener).Candidates(":1.99", `[{"uuid":"{evil}","pid":`+strconv.Itoa(self)+`}]`)
				results <- result{sender: ":1.99", derr: derr}
			}()
		}
		go func() {
			ready.Done()
			<-start
			derr := listener.(*kdeProbeListener).Candidates(":1.42", `[{"uuid":"{good}","pid":`+strconv.Itoa(self)+`}]`)
			results <- result{sender: ":1.42", derr: derr}
		}()
		ready.Wait()
		close(start)
		for i := 0; i < invalid+1; i++ {
			r := <-results
			if r.sender == ":1.42" {
				if r.derr != nil {
					return r.derr
				}
				continue
			}
			if r.derr == nil || r.derr.Name != "org.freedesktop.DBus.Error.AccessDenied" {
				return fmt.Errorf("invalid sender %s error = %v, want AccessDenied", r.sender, r.derr)
			}
		}
		return nil
	}
	ctx, cancel := context.WithTimeout(context.Background(), 100*time.Millisecond)
	defer cancel()
	got, err := captureKDEWindow(ctx, []int{self}, fake)
	if err != nil || got != "{good}" {
		t.Fatalf("captureKDEWindow() = (%q, %v), want ({good}, nil)", got, err)
	}
}

func TestKDEListenerOwnerLookupTimeout(t *testing.T) {
	blocked := &authTestTransport{ownerFunc: func(ctx context.Context, _ string) (dbus.Sender, error) {
		<-ctx.Done()
		return "", ctx.Err()
	}}
	t.Run("parent deadline", func(t *testing.T) {
		ctx, cancel := context.WithTimeout(context.Background(), 80*time.Millisecond)
		defer cancel()
		started := time.Now()
		assertAccessDenied(t, authorizeKDESender(ctx, blocked, ":1.42"))
		if elapsed := time.Since(started); elapsed > time.Second {
			t.Fatalf("authorizeKDESender took %v, want parent deadline", elapsed)
		}
	})
	t.Run("bounded default lookup", func(t *testing.T) {
		started := time.Now()
		assertAccessDenied(t, authorizeKDESender(context.Background(), blocked, ":1.42"))
		elapsed := time.Since(started)
		if elapsed < kdeOwnerLookupTimeout-100*time.Millisecond || elapsed > kdeOwnerLookupTimeout+500*time.Millisecond {
			t.Fatalf("authorizeKDESender took %v, want about %v", elapsed, kdeOwnerLookupTimeout)
		}
	})
}

func TestCaptureKDEWindowIgnoresForeignCandidates(t *testing.T) {
	self := os.Getpid()
	fake := &authTestTransport{owner: ":1.42"}
	fake.onRun = func(_ context.Context, _ string, _ string, listener any) error {
		assertAccessDenied(t, listener.(*kdeProbeListener).Candidates(":1.99", `[{"uuid":"{evil}","pid":`+strconv.Itoa(self)+`}]`))
		if err := listener.(*kdeProbeListener).Candidates(":1.42", `[{"uuid":"{w1}","pid":`+strconv.Itoa(self)+`}]`); err != nil {
			return err
		}
		return nil
	}
	got, err := captureKDEWindow(context.Background(), []int{self}, fake)
	if err != nil || got != "{w1}" {
		t.Fatalf("captureKDEWindow() = (%q, %v), want ({w1}, nil)", got, err)
	}
}

func TestFocusKDEWindowIgnoresForeignResult(t *testing.T) {
	fake := &authTestTransport{owner: ":1.42"}
	fake.onRun = func(_ context.Context, _ string, _ string, listener any) error {
		assertAccessDenied(t, listener.(*kdeFocusListener).Result(":1.99", "gone"))
		if err := listener.(*kdeFocusListener).Result(":1.42", "focused"); err != nil {
			return err
		}
		return nil
	}
	if err := focusKDEWindow(context.Background(), "{w1}", fake); err != nil {
		t.Fatalf("focusKDEWindow() = %v, want nil", err)
	}
}

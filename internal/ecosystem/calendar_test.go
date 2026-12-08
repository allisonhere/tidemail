package ecosystem

import (
	"context"
	"net"
	"os"
	"path/filepath"
	"sync/atomic"
	"testing"
	"time"

	"github.com/allisonhere/tidewire"
	"github.com/allisonhere/tidewire/svc"
)

// fakeCalendar serves a TideCal with the given methods, granting TideMail the
// given scopes.
func fakeCalendar(t *testing.T, scopes []string, methods ...string) func(context.Context) (*tidewire.Client, error) {
	t.Helper()
	var ms []tidewire.Method
	for _, mi := range svc.CalendarMethods() {
		for _, want := range methods {
			if mi.Name == want {
				ms = append(ms, tidewire.Method{Info: mi, Handler: func(ctx context.Context, c *tidewire.Call) (any, error) {
					return map[string]string{"ok": "yes"}, nil
				}})
			}
		}
	}
	srv, err := tidewire.NewServer(tidewire.Config{App: "tidecal", Methods: ms, Authorizer: tidewire.StaticGrants{"tidemail": scopes}})
	if err != nil {
		t.Fatal(err)
	}
	return func(ctx context.Context) (*tidewire.Client, error) {
		a, b := net.Pipe()
		go srv.ServeConn(ctx, a, tidewire.Cred{UID: -1})
		return tidewire.NewClient(ctx, b, tidewire.ClientOptions{App: App})
	}
}

func waitFor(t *testing.T, what string, cond func() bool) {
	t.Helper()
	deadline := time.Now().Add(3 * time.Second)
	for !cond() {
		if time.Now().After(deadline) {
			t.Fatalf("timed out waiting for %s", what)
		}
		time.Sleep(5 * time.Millisecond)
	}
}

func TestCalendarAbsentNeverBlocksOrSpams(t *testing.T) {
	var dials atomic.Int32
	cal := NewCalendar(CalendarOptions{Dial: func(context.Context) (*tidewire.Client, error) {
		dials.Add(1)
		return nil, tidewire.Errorf(tidewire.CodeUnavailable, "no socket")
	}})
	ctx, cancel := context.WithCancel(context.Background())
	cal.Start(ctx)
	defer func() { cancel(); cal.Stop() }()

	start := time.Now()
	err := cal.Call(context.Background(), svc.MCalAgenda, svc.AgendaParams{}, nil)
	if !tidewire.IsCode(err, tidewire.CodeUnavailable) || time.Since(start) > 200*time.Millisecond {
		t.Fatalf("a missing TideCal must fail at once: %v after %v", err, time.Since(start))
	}
	ok, why := cal.Available(Needs.Agenda...)
	if ok || why != "TideCal is not running" {
		t.Fatalf("available = %v %q", ok, why)
	}
	if cal.WasConnected() {
		t.Fatal("never connected")
	}
	time.Sleep(700 * time.Millisecond)
	if n := dials.Load(); n < 1 || n > 6 {
		t.Fatalf("%d dial attempts in 700 ms: reconnects must back off", n)
	}
	select {
	case <-cal.Changes():
	default:
		t.Fatal("the state change should have been signaled")
	}
	select {
	case <-cal.Changes():
		t.Fatal("repeated failures must not signal again")
	case <-time.After(300 * time.Millisecond):
	}
}

func TestCalendarCapabilitiesAndGrantsDecideAvailability(t *testing.T) {
	granted := []string{tidewire.ScopeCalendarRead, tidewire.ScopeCalendarInvitations}
	cal := NewCalendar(CalendarOptions{Dial: fakeCalendar(t, granted, svc.MCalAgenda, svc.MCalInvitePreview, svc.MCalInviteRespond, svc.MCalEventCreate)})
	ctx, cancel := context.WithCancel(context.Background())
	cal.Start(ctx)
	defer func() { cancel(); cal.Stop() }()
	waitFor(t, "connection", func() bool { return cal.State() == tidewire.StateConnected })
	if !cal.WasConnected() {
		t.Fatal("WasConnected")
	}

	if ok, why := cal.Available(Needs.Invitations...); !ok {
		t.Fatalf("invitations should be available: %s", why)
	}
	if ok, why := cal.Available(Needs.Agenda...); !ok {
		t.Fatalf("agenda should be available: %s", why)
	}
	// Offered by TideCal but not granted to TideMail.
	if ok, why := cal.Available(Needs.Create...); ok || why != "TideCal has not granted TideMail the calendar.write scope" {
		t.Fatalf("create: %v %q", ok, why)
	}
	// Not offered at all.
	if ok, why := cal.Available(Needs.Slots...); ok || why != "this TideCal does not offer calendar.slots.propose" {
		t.Fatalf("slots: %v %q", ok, why)
	}
	var out map[string]string
	if err := cal.Call(context.Background(), svc.MCalAgenda, svc.AgendaParams{}, &out); err != nil || out["ok"] != "yes" {
		t.Fatalf("call: %v %v", out, err)
	}
	// A scope that was not granted fails on the server too, and quietly.
	if err := cal.Call(context.Background(), svc.MCalEventCreate, svc.CreateParams{}, &out); !tidewire.IsCode(err, tidewire.CodeForbidden) {
		t.Fatalf("ungranted call: %v", err)
	}
}

func TestCalendarDialsTidecalSocketInTheRuntimeDirectory(t *testing.T) {
	dir, err := os.MkdirTemp("/tmp", "tm-")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { os.RemoveAll(dir) })
	run := filepath.Join(dir, "run")
	srv, err := tidewire.NewServer(tidewire.Config{App: "tidecal", Authorizer: tidewire.StaticGrants{"tidemail": nil}})
	if err != nil {
		t.Fatal(err)
	}
	ln, err := tidewire.ListenUnix(filepath.Join(run, "tidecal.sock"))
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	go srv.Serve(ctx, ln)

	cal := NewCalendar(CalendarOptions{Dir: run})
	cal.Start(ctx)
	defer cal.Stop()
	waitFor(t, "connection over the real socket", func() bool { return cal.State() == tidewire.StateConnected })
	// Connected, but TideCal offers nothing: features stay off with a reason.
	if ok, why := cal.Available(Needs.Agenda...); ok || why != "this TideCal does not offer calendar.agenda" {
		t.Fatalf("%v %q", ok, why)
	}
}

func TestCalendarWithoutARuntimeDirectoryDoesNothing(t *testing.T) {
	t.Setenv("TIDE_RUNTIME_DIR", "")
	t.Setenv("XDG_RUNTIME_DIR", "")
	cal := NewCalendar(CalendarOptions{})
	cal.Start(context.Background())
	defer cal.Stop()
	if ok, why := cal.Available(Needs.Agenda...); ok || why == "" {
		t.Fatalf("%v %q", ok, why)
	}
	if err := cal.Call(context.Background(), svc.MCalAgenda, nil, nil); !tidewire.IsCode(err, tidewire.CodeUnavailable) {
		t.Fatalf("%v", err)
	}
}

package ui

import (
	"context"
	"errors"
	"fmt"
	"os"
	"reflect"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/godbus/dbus/v5"
)

func TestChooseNotificationWindow(t *testing.T) {
	for _, tc := range []struct {
		name      string
		clients   []notificationClient
		ancestors []int
		want      string
	}{
		{"terminal ancestor", []notificationClient{{Address: "0xabc", PID: 20}}, []int{30, 20, 10}, "0xabc"},
		{"other app", []notificationClient{{Address: "0xabc", PID: 99}}, []int{30, 20}, ""},
		{"nearest ancestor", []notificationClient{{Address: "0xabc", PID: 20}, {Address: "0xdef", PID: 10}}, []int{30, 20, 10}, "0xabc"},
		{"terminal server focused window", []notificationClient{{Address: "0xabc", PID: 20, FocusHistoryID: 2}, {Address: "0xdef", PID: 20, FocusHistoryID: 0}}, []int{30, 20}, "0xdef"},
		{"ambiguous background server", []notificationClient{{Address: "0xabc", PID: 20, FocusHistoryID: 2}, {Address: "0xdef", PID: 20, FocusHistoryID: 1}}, []int{30, 20}, ""},
		{"invalid address", []notificationClient{{Address: "0xabc;exec bad", PID: 20}}, []int{30, 20}, ""},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if got := chooseNotificationWindow(tc.clients, tc.ancestors); got != tc.want {
				t.Fatalf("address=%q want %q", got, tc.want)
			}
		})
	}
}

func TestFocusNotificationWindowDispatchers(t *testing.T) {
	for _, legacy := range []bool{false, true} {
		var calls [][]string
		err := focusNotificationWindow(context.Background(), "0xabc", func(_ context.Context, args ...string) ([]byte, error) {
			calls = append(calls, args)
			if legacy && len(calls) == 1 {
				return []byte("Invalid dispatcher"), nil
			}
			return []byte("ok\n"), nil
		})
		if err != nil {
			t.Fatal(err)
		}
		want := [][]string{{"dispatch", `hl.dsp.focus({ window = "address:0xabc" })`}}
		if legacy {
			want = append(want, []string{"dispatch", "focuswindow", "address:0xabc"})
		}
		if !reflect.DeepEqual(calls, want) {
			t.Fatalf("calls = %#v want %#v", calls, want)
		}
	}
}

func TestRunningOnKDE(t *testing.T) {
	t.Setenv("XDG_CURRENT_DESKTOP", "KDE")
	t.Setenv("KDE_FULL_SESSION", "")
	t.Setenv("KDE_SESSION_VERSION", "6")
	if !runningOnKDE() || !runningOnKDEPlasma6() {
		t.Fatal("KDE Plasma 6 environment not recognized")
	}
	t.Setenv("KDE_SESSION_VERSION", "5")
	if !runningOnKDE() || runningOnKDEPlasma6() {
		t.Fatal("KDE Plasma 5 must not be treated as Plasma 6")
	}

	t.Setenv("XDG_CURRENT_DESKTOP", "GNOME")
	t.Setenv("KDE_FULL_SESSION", "")
	t.Setenv("KDE_SESSION_VERSION", "")
	if runningOnKDE() || runningOnKDEPlasma6() {
		t.Fatal("GNOME environment recognized as KDE")
	}
}

func TestProcessAncestors(t *testing.T) {
	got := processAncestors()
	if len(got) == 0 || got[0] != os.Getpid() {
		t.Fatalf("ancestors = %v, want current pid %d first", got, os.Getpid())
	}
	if len(got) > 64 {
		t.Fatalf("ancestors length = %d, want <= 64", len(got))
	}
	for _, pid := range got {
		if pid <= 0 {
			t.Fatalf("invalid ancestor pid in %v", got)
		}
	}
}

func TestChooseKDEWindow(t *testing.T) {
	for _, tc := range []struct {
		name       string
		candidates []kdeWindowCandidate
		ancestors  []int
		want       string
		wantErr    string
	}{
		{
			name:       "single window",
			candidates: []kdeWindowCandidate{{UUID: "{w1}", PID: 20}},
			ancestors:  []int{30, 20, 10},
			want:       "{w1}",
		},
		{
			name: "nearest ancestor wins",
			candidates: []kdeWindowCandidate{
				{UUID: "{w1}", PID: 10},
				{UUID: "{w2}", PID: 20},
			},
			ancestors: []int{30, 20, 10},
			want:      "{w2}",
		},
		{
			name: "multiple windows with one titled window still rejected",
			candidates: []kdeWindowCandidate{
				{UUID: "{w1}", PID: 20},
				{UUID: "{w2}", PID: 20},
			},
			ancestors: []int{30, 20},
			wantErr:   "multiple windows",
		},
		{
			name:       "blank uuid ignored",
			candidates: []kdeWindowCandidate{{UUID: " ", PID: 20}},
			ancestors:  []int{20},
			wantErr:    "no TideMail",
		},
		{
			name:       "no matching window",
			candidates: []kdeWindowCandidate{{UUID: "{w1}", PID: 99}},
			ancestors:  []int{30, 20},
			wantErr:    "no TideMail",
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			got, err := chooseKDEWindow(tc.candidates, tc.ancestors)
			if tc.wantErr != "" {
				if err == nil || !strings.Contains(err.Error(), tc.wantErr) {
					t.Fatalf("chooseKDEWindow() = (%q, %v), want error containing %q", got, err, tc.wantErr)
				}
				return
			}
			if err != nil || got != tc.want {
				t.Fatalf("chooseKDEWindow() = (%q, %v), want (%q, nil)", got, err, tc.want)
			}
		})
	}
}

func TestKWinProbeScript(t *testing.T) {
	got := kwinProbeScript([]int{12607, 12205}, ":1.42", "/org/tidemail/Focus/f1_2", "org.tidemail.Focus")
	want := `const pids = [12607, 12205];
const candidates = workspace.windowList()
    .filter(w => pids.indexOf(w.pid) >= 0)
    .map(w => ({
        uuid: String(w.internalId),
        pid: w.pid
    }));
callDBus(":1.42", "/org/tidemail/Focus/f1_2", "org.tidemail.Focus", "Candidates", JSON.stringify(candidates));
`
	if got != want {
		t.Fatalf("probe script mismatch:\ngot:\n%s\nwant:\n%s", got, want)
	}
}

func TestKWinFocusScript(t *testing.T) {
	got := kwinFocusScript("{107a3628-4de7-4bc8-9e2e-c285e6958f9c}", ":1.42", "/org/tidemail/Focus/f1_2", "org.tidemail.Focus", 75*time.Millisecond, time.Second)
	want := `const targetID = "{107a3628-4de7-4bc8-9e2e-c285e6958f9c}";
const pollMs = 75;
const settleMs = 1000;
const started = Date.now();
let done = false;
let timer = null;
function finish(state) {
    if (done) return;
    done = true;
    if (timer) timer.stop();
    callDBus(":1.42", "/org/tidemail/Focus/f1_2", "org.tidemail.Focus", "Result", state);
}
const target = workspace.windowList()
    .find(w => String(w.internalId) === targetID);
if (!target) {
    finish("gone");
} else {
    target.minimized = false;
    workspace.activeWindow = target;
    const check = function() {
        const current = workspace.windowList()
            .find(w => String(w.internalId) === targetID);
        if (!current) { finish("gone"); return; }
        const activeID = workspace.activeWindow ? String(workspace.activeWindow.internalId) : "";
        if (activeID === targetID) { finish("focused"); return; }
        if (Date.now() - started >= settleMs) finish("not-front");
    };
    check();
    if (!done) {
        timer = new QTimer();
        timer.timeout.connect(function() { check(); });
        timer.start(pollMs);
    }
}
`
	if got != want {
		t.Fatalf("focus script mismatch:\ngot:\n%s\nwant:\n%s", got, want)
	}
}

type fakeKWinTransport struct {
	exportErr     error
	onRun         func(ctx context.Context, script, plugin string, listener any) error
	listener      any
	lastScript    string
	lastPlugin    string
	cleanupCalled bool
	scriptStopped bool
}

func (f *fakeKWinTransport) Export(v any, path dbus.ObjectPath, iface string) (string, func(), error) {
	if f.exportErr != nil {
		return "", nil, f.exportErr
	}
	f.listener = v
	return ":1.42", func() { f.cleanupCalled = true }, nil
}

func (f *fakeKWinTransport) StartScript(ctx context.Context, script, plugin string) (func(), error) {
	f.lastScript = script
	f.lastPlugin = plugin
	if f.onRun != nil {
		if err := f.onRun(ctx, script, plugin, f.listener); err != nil {
			return nil, err
		}
	}
	return func() { f.scriptStopped = true }, nil
}

func (f *fakeKWinTransport) RunScript(ctx context.Context, script, plugin string) error {
	stop, err := f.StartScript(ctx, script, plugin)
	if err != nil {
		return err
	}
	stop()
	return nil
}

func (f *fakeKWinTransport) Owner(context.Context, string) (dbus.Sender, error) {
	return ":1.42", nil
}

func TestCaptureKDEWindow(t *testing.T) {
	t.Run("pins selected window", func(t *testing.T) {
		fake := &fakeKWinTransport{}
		fake.onRun = func(_ context.Context, script, plugin string, listener any) error {
			if !strings.HasPrefix(plugin, "tidemail-probe-") {
				t.Fatalf("plugin = %q", plugin)
			}
			if !strings.Contains(script, "const pids = [") {
				t.Fatalf("script missing pids:\n%s", script)
			}
			probe := listener.(*kdeProbeListener)
			if derr := probe.Candidates(":1.42", `[{"uuid":"{w1}","pid":12205}]`); derr != nil {
				return derr
			}
			return nil
		}
		got, err := captureKDEWindow(context.Background(), []int{12607, 12205}, fake)
		if err != nil || got != "{w1}" {
			t.Fatalf("captureKDEWindow() = (%q, %v), want ({w1}, nil)", got, err)
		}
		if !fake.cleanupCalled {
			t.Fatal("D-Bus export cleanup was not called")
		}
	})

	t.Run("no ancestors", func(t *testing.T) {
		if _, err := captureKDEWindow(context.Background(), nil, &fakeKWinTransport{}); err == nil {
			t.Fatal("captureKDEWindow(nil) succeeded")
		}
	})

	t.Run("export error", func(t *testing.T) {
		fake := &fakeKWinTransport{exportErr: errors.New("bus down")}
		if _, err := captureKDEWindow(context.Background(), []int{1}, fake); err == nil || !strings.Contains(err.Error(), "bus down") {
			t.Fatalf("err = %v, want export error", err)
		}
	})

	t.Run("run error", func(t *testing.T) {
		fake := &fakeKWinTransport{onRun: func(context.Context, string, string, any) error {
			return errors.New("kwin failed")
		}}
		if _, err := captureKDEWindow(context.Background(), []int{1}, fake); err == nil || !strings.Contains(err.Error(), "kwin failed") {
			t.Fatalf("err = %v, want run error", err)
		}
	})

	t.Run("invalid candidates JSON", func(t *testing.T) {
		fake := &fakeKWinTransport{}
		fake.onRun = func(_ context.Context, _, _ string, listener any) error {
			_ = listener.(*kdeProbeListener).Candidates(":1.42", "not-json")
			return nil
		}
		if _, err := captureKDEWindow(context.Background(), []int{1}, fake); err == nil {
			t.Fatal("captureKDEWindow() accepted invalid candidates JSON")
		}
	})

	t.Run("ambiguous windows", func(t *testing.T) {
		fake := &fakeKWinTransport{}
		fake.onRun = func(_ context.Context, _, _ string, listener any) error {
			probe := listener.(*kdeProbeListener)
			if derr := probe.Candidates(":1.42", `[{"uuid":"{a}","pid":20},{"uuid":"{b}","pid":20}]`); derr != nil {
				return derr
			}
			return nil
		}
		if _, err := captureKDEWindow(context.Background(), []int{20}, fake); err == nil || !strings.Contains(err.Error(), "multiple windows") {
			t.Fatalf("err = %v, want ambiguity error", err)
		}
	})

	t.Run("callback timeout", func(t *testing.T) {
		ctx, cancel := context.WithCancel(context.Background())
		fake := &fakeKWinTransport{onRun: func(context.Context, string, string, any) error {
			cancel()
			return nil
		}}
		if _, err := captureKDEWindow(ctx, []int{1}, fake); err == nil || !strings.Contains(err.Error(), "context canceled") {
			t.Fatalf("err = %v, want context canceled", err)
		}
	})
}

func TestFocusKDEWindow(t *testing.T) {
	for _, tc := range []struct {
		name      string
		windowID  string
		exportErr error
		runErr    error
		result    string
		cancel    bool
		wantErr   string
		wantClean bool
		wantRun   bool
		wantStop  bool
	}{
		{name: "focused", windowID: "{w1}", result: "focused", wantClean: true, wantRun: true, wantStop: true},
		{name: "not front", windowID: "{w1}", result: "not-front", wantErr: "did not come to the front", wantClean: true, wantRun: true, wantStop: true},
		{name: "window gone", windowID: "{w1}", result: "gone", wantErr: "no longer available", wantClean: true, wantRun: true, wantStop: true},
		{name: "unexpected state", windowID: "{w1}", result: "other", wantErr: `unexpected focus result "other"`, wantClean: true, wantRun: true, wantStop: true},
		{name: "no window identified", wantErr: "not identified"},
		{name: "export error", windowID: "{w1}", exportErr: errors.New("bus down"), wantErr: "bus down"},
		{name: "run error", windowID: "{w1}", runErr: errors.New("kwin failed"), wantErr: "kwin failed", wantClean: true, wantRun: true},
		{name: "callback timeout", windowID: "{w1}", cancel: true, wantErr: "context canceled", wantClean: true, wantRun: true, wantStop: true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			ctx, cancel := context.WithCancel(context.Background())
			defer cancel()
			fake := &fakeKWinTransport{exportErr: tc.exportErr}
			fake.onRun = func(_ context.Context, script, plugin string, listener any) error {
				if !strings.HasPrefix(plugin, "tidemail-focus-") {
					t.Fatalf("plugin = %q", plugin)
				}
				for _, want := range []string{"targetID", "workspace.activeWindow = target", "workspace.activeWindow.internalId", "new QTimer()", `"not-front"`} {
					if !strings.Contains(script, want) {
						t.Fatalf("focus script missing %q:\n%s", want, script)
					}
				}
				if tc.cancel {
					cancel()
					return nil
				}
				if tc.runErr != nil {
					return tc.runErr
				}
				if tc.result != "" {
					_ = listener.(*kdeFocusListener).Result(":1.42", tc.result)
				}
				return nil
			}
			err := focusKDEWindow(ctx, tc.windowID, fake)
			if tc.wantErr != "" {
				if err == nil || !strings.Contains(err.Error(), tc.wantErr) {
					t.Fatalf("focusKDEWindow() error = %v, want %q", err, tc.wantErr)
				}
			} else if err != nil {
				t.Fatalf("focusKDEWindow() error = %v", err)
			}
			if fake.cleanupCalled != tc.wantClean {
				t.Fatalf("cleanupCalled = %t, want %t", fake.cleanupCalled, tc.wantClean)
			}
			if (fake.lastScript != "") != tc.wantRun {
				t.Fatalf("lastScript = %q, want run %t", fake.lastScript, tc.wantRun)
			}
			if fake.scriptStopped != tc.wantStop {
				t.Fatalf("scriptStopped = %t, want %t", fake.scriptStopped, tc.wantStop)
			}
		})
	}
}

func withFakeKWinBackend(t *testing.T, fake kwinTransport) {
	t.Helper()
	old := kwinBackend
	kwinBackend = fake
	t.Cleanup(func() { kwinBackend = old })
}

func TestRaiseNotificationWindowKDE(t *testing.T) {
	t.Run("success", func(t *testing.T) {
		fake := &fakeKWinTransport{}
		fake.onRun = func(_ context.Context, _, _ string, listener any) error {
			_ = listener.(*kdeFocusListener).Result(":1.42", "focused")
			return nil
		}
		withFakeKWinBackend(t, fake)
		msg := raiseNotificationWindowCmd(notificationWindowTarget{kind: notificationWindowKDE, windowID: "{w1}"})()
		focus, ok := msg.(notificationFocusMsg)
		if !ok || focus.err != nil {
			t.Fatalf("raiseNotificationWindowCmd() = %#v, want success", msg)
		}
	})

	// kwin answers the focus script for each window and the probe with the
	// given candidates; it records the windows it was asked to focus.
	kwin := func(t *testing.T, focus map[string]string, candidates string) *[]string {
		t.Helper()
		var focused []string
		fake := &fakeKWinTransport{}
		fake.onRun = func(_ context.Context, script, _ string, listener any) error {
			switch l := listener.(type) {
			case *kdeProbeListener:
				_ = l.Candidates(":1.42", candidates)
			case *kdeFocusListener:
				for id, state := range focus {
					if strings.Contains(script, fmt.Sprintf("const targetID = %q;", id)) {
						focused = append(focused, id)
						_ = l.Result(":1.42", state)
					}
				}
			}
			return nil
		}
		withFakeKWinBackend(t, fake)
		return &focused
	}
	self := os.Getpid()

	t.Run("window gone, found again", func(t *testing.T) {
		focused := kwin(t, map[string]string{"{w1}": "gone", "{w2}": "focused"}, fmt.Sprintf(`[{"uuid":"{w2}","pid":%d}]`, self))
		msg := raiseNotificationWindowCmd(notificationWindowTarget{kind: notificationWindowKDE, windowID: "{w1}"})()
		focus, ok := msg.(notificationFocusMsg)
		if !ok || focus.err != nil || focus.window == nil || focus.window.windowID != "{w2}" {
			t.Fatalf("raiseNotificationWindowCmd() = %#v, want {w2} found and raised", msg)
		}
		if strings.Join(*focused, ",") != "{w1},{w2}" {
			t.Errorf("focused %v, want the pinned window, then the one found again", *focused)
		}
	})

	t.Run("window gone, none found", func(t *testing.T) {
		kwin(t, map[string]string{"{w1}": "gone"}, `[]`)
		msg := raiseNotificationWindowCmd(notificationWindowTarget{kind: notificationWindowKDE, windowID: "{w1}"})()
		focus, ok := msg.(notificationFocusMsg)
		if !ok || focus.err == nil || !strings.Contains(focus.err.Error(), "no TideMail terminal window found") || focus.window != nil {
			t.Fatalf("raiseNotificationWindowCmd() = %#v, want not-found error and no new window", msg)
		}
	})

	t.Run("not in front is not retried", func(t *testing.T) {
		focused := kwin(t, map[string]string{"{w1}": "not-front"}, fmt.Sprintf(`[{"uuid":"{w1}","pid":%d}]`, self))
		msg := raiseNotificationWindowCmd(notificationWindowTarget{kind: notificationWindowKDE, windowID: "{w1}"})()
		focus, ok := msg.(notificationFocusMsg)
		if !ok || focus.err == nil || !strings.Contains(focus.err.Error(), "did not come to the front") || len(*focused) != 1 {
			t.Fatalf("raiseNotificationWindowCmd() = %#v (focused %v), want one attempt and the not-front error", msg, *focused)
		}
	})

	t.Run("startup error, found now", func(t *testing.T) {
		kwin(t, map[string]string{"{w3}": "focused"}, fmt.Sprintf(`[{"uuid":"{w3}","pid":%d}]`, self))
		startupErr := errors.New("kwin probe: context deadline exceeded")
		msg := raiseNotificationWindowCmd(notificationWindowTarget{kind: notificationWindowKDE, startupErr: startupErr})()
		focus, ok := msg.(notificationFocusMsg)
		if !ok || focus.err != nil || focus.window == nil || focus.window.windowID != "{w3}" {
			t.Fatalf("raiseNotificationWindowCmd() = %#v, want {w3} found and raised", msg)
		}
	})

	t.Run("startup error persists", func(t *testing.T) {
		kwin(t, nil, fmt.Sprintf(`[{"uuid":"{a}","pid":%d},{"uuid":"{b}","pid":%d}]`, self, self))
		startupErr := fmt.Errorf("kwin: multiple windows for terminal process %d", self)
		msg := raiseNotificationWindowCmd(notificationWindowTarget{kind: notificationWindowKDE, startupErr: startupErr})()
		focus, ok := msg.(notificationFocusMsg)
		if !ok || focus.err == nil || focus.err.Error() != startupErr.Error() || focus.window != nil {
			t.Fatalf("raiseNotificationWindowCmd() = %#v, want startup error %v", msg, startupErr)
		}
	})

	t.Run("plasma 5", func(t *testing.T) {
		msg := raiseNotificationWindowCmd(notificationWindowTarget{kind: notificationWindowKDEUnsupported})()
		focus, ok := msg.(notificationFocusMsg)
		if !ok || focus.err == nil || !strings.Contains(focus.err.Error(), "KDE Plasma 6") {
			t.Fatalf("raiseNotificationWindowCmd() = %#v, want Plasma 6 error", msg)
		}
	})

	t.Run("unsupported desktop", func(t *testing.T) {
		msg := raiseNotificationWindowCmd(notificationWindowTarget{kind: notificationWindowUnsupported})()
		focus, ok := msg.(notificationFocusMsg)
		if !ok || focus.err == nil || !strings.Contains(focus.err.Error(), "not available") {
			t.Fatalf("raiseNotificationWindowCmd() = %#v, want unsupported error", msg)
		}
	})
}

func TestNotificationWindowKDE(t *testing.T) {
	t.Setenv("HYPRLAND_INSTANCE_SIGNATURE", "")
	t.Setenv("XDG_CURRENT_DESKTOP", "KDE")
	t.Setenv("KDE_FULL_SESSION", "true")
	t.Setenv("KDE_SESSION_VERSION", "6")

	fake := &fakeKWinTransport{}
	fake.onRun = func(ctx context.Context, _, _ string, listener any) error {
		deadline, ok := ctx.Deadline()
		if !ok {
			t.Fatal("notificationWindow context has no deadline")
		}
		if remaining := time.Until(deadline); remaining <= 0 || remaining > 2*time.Second {
			t.Fatalf("notificationWindow deadline remaining = %v, want near 2s", remaining)
		}
		data := `[{"uuid":"{pinned}","pid":` + strconv.Itoa(os.Getpid()) + `}]`
		if derr := listener.(*kdeProbeListener).Candidates(":1.42", data); derr != nil {
			return derr
		}
		return nil
	}
	withFakeKWinBackend(t, fake)
	target, err := notificationWindow()
	if err != nil || target.kind != notificationWindowKDE || target.windowID != "{pinned}" {
		t.Fatalf("notificationWindow() = (%#v, %v), want pinned KDE window", target, err)
	}

	t.Setenv("KDE_SESSION_VERSION", "5")
	target, err = notificationWindow()
	if err != nil || target.kind != notificationWindowKDEUnsupported {
		t.Fatalf("Plasma 5 notificationWindow() = (%#v, %v), want unsupported KDE", target, err)
	}

	t.Setenv("XDG_CURRENT_DESKTOP", "GNOME")
	t.Setenv("KDE_FULL_SESSION", "")
	t.Setenv("KDE_SESSION_VERSION", "")
	target, err = notificationWindow()
	if err != nil || target.kind != notificationWindowUnsupported {
		t.Fatalf("GNOME notificationWindow() = (%#v, %v), want unsupported", target, err)
	}
}

func TestNotificationWindowKDEStartupError(t *testing.T) {
	t.Setenv("HYPRLAND_INSTANCE_SIGNATURE", "")
	t.Setenv("XDG_CURRENT_DESKTOP", "KDE")
	t.Setenv("KDE_FULL_SESSION", "true")
	t.Setenv("KDE_SESSION_VERSION", "6")
	pid := strconv.Itoa(os.Getpid())
	fake := &fakeKWinTransport{}
	fake.onRun = func(_ context.Context, _, _ string, listener any) error {
		data := `[{"uuid":"{first}","pid":` + pid + `},{"uuid":"{second}","pid":` + pid + `}]`
		if derr := listener.(*kdeProbeListener).Candidates(":1.42", data); derr != nil {
			return derr
		}
		return nil
	}
	withFakeKWinBackend(t, fake)
	target, err := notificationWindow()
	if err == nil || target.startupErr != err || !strings.Contains(err.Error(), "multiple windows for terminal process "+pid) {
		t.Fatalf("notificationWindow() = (%#v, %v), want startup multiple-windows error", target, err)
	}
	// The click looks again, still finds two windows, and says so.
	msg := raiseNotificationWindowCmd(target)()
	focus, ok := msg.(notificationFocusMsg)
	if !ok || focus.err == nil || focus.err.Error() != err.Error() {
		t.Fatalf("raiseNotificationWindowCmd() = %#v, want startup error %v", msg, err)
	}
}

type fakeKWinScriptClient struct {
	order     []string
	script    string
	path      string
	plugin    string
	id        int32
	loadErr   error
	runErr    error
	unloadErr error
}

func (f *fakeKWinScriptClient) LoadScript(_ context.Context, path, plugin string) (int32, error) {
	f.order = append(f.order, "load")
	f.path = path
	f.plugin = plugin
	data, err := os.ReadFile(path)
	if err != nil {
		return 0, err
	}
	f.script = string(data)
	if f.loadErr != nil {
		return 0, f.loadErr
	}
	return f.id, nil
}

func (f *fakeKWinScriptClient) RunScript(_ context.Context, _ int32) error {
	f.order = append(f.order, "run")
	return f.runErr
}

func (f *fakeKWinScriptClient) UnloadScript(_ context.Context, plugin string) error {
	f.order = append(f.order, "unload")
	if plugin != f.plugin {
		f.order = append(f.order, "wrong-plugin")
	}
	return f.unloadErr
}

func TestRunKWinScriptWith(t *testing.T) {
	t.Run("loads runs and unloads", func(t *testing.T) {
		client := &fakeKWinScriptClient{id: 7}
		if err := runKWinScriptWith(context.Background(), "script body", "plugin-a", client); err != nil {
			t.Fatal(err)
		}
		if !reflect.DeepEqual(client.order, []string{"load", "run", "unload"}) {
			t.Fatalf("order = %v", client.order)
		}
		if client.script != "script body" || client.plugin != "plugin-a" {
			t.Fatalf("script=%q plugin=%q", client.script, client.plugin)
		}
		if _, err := os.Stat(client.path); !os.IsNotExist(err) {
			t.Fatalf("temporary script %q still exists: %v", client.path, err)
		}
	})

	t.Run("load error skips run and unload", func(t *testing.T) {
		client := &fakeKWinScriptClient{loadErr: errors.New("load failed")}
		if err := runKWinScriptWith(context.Background(), "script", "plugin", client); err == nil {
			t.Fatal("runKWinScriptWith succeeded despite load error")
		}
		if !reflect.DeepEqual(client.order, []string{"load"}) {
			t.Fatalf("order = %v, want [load]", client.order)
		}
	})

	t.Run("run error still unloads", func(t *testing.T) {
		client := &fakeKWinScriptClient{id: 3, runErr: errors.New("run failed")}
		if err := runKWinScriptWith(context.Background(), "script", "plugin", client); err == nil {
			t.Fatal("runKWinScriptWith succeeded despite run error")
		}
		if !reflect.DeepEqual(client.order, []string{"load", "run", "unload"}) {
			t.Fatalf("order = %v, want [load run unload]", client.order)
		}
	})
}

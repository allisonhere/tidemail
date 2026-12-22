package ui

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"strconv"
	"strings"
	"sync"
	"time"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/godbus/dbus/v5"
)

const kdeFocusInterface = "org.tidemail.Focus"

// notificationFocusMsg reports a window activation. window, when set, is a
// newly identified terminal window to keep for later notifications.
type notificationFocusMsg struct {
	err    error
	window *notificationWindowTarget
}

var errKDEWindowGone = errors.New("kwin: TideMail window is no longer available")

type notificationClient struct {
	Address        string `json:"address"`
	PID            int    `json:"pid"`
	FocusHistoryID int    `json:"focusHistoryID"`
}

type kdeWindowCandidate struct {
	UUID string `json:"uuid"`
	PID  int    `json:"pid"`
}

type notificationWindowKind int

const (
	notificationWindowUnsupported notificationWindowKind = iota
	notificationWindowHyprland
	notificationWindowKDE
	notificationWindowKDEUnsupported
)

type notificationWindowTarget struct {
	kind       notificationWindowKind
	address    string
	windowID   string
	startupErr error
}

// kwinTransport is the D-Bus/KWin seam used by KDE window discovery and focus.
type kwinTransport interface {
	Export(v any, path dbus.ObjectPath, iface string) (dest string, cleanup func(), err error)
	RunScript(ctx context.Context, script, plugin string) error
	StartScript(ctx context.Context, script, plugin string) (stop func(), err error)
	Owner(ctx context.Context, name string) (dbus.Sender, error)
}

const (
	kdeKWinBusName        = "org.kde.KWin"
	kdeOwnerLookupTimeout = time.Second
)

type dbusKWinTransport struct{}

var kwinBackend kwinTransport = dbusKWinTransport{}

// Pin the terminal window when the notifier starts, rather than focusing an
// arbitrary window with the same title when the notification is clicked.
func notificationWindow() (notificationWindowTarget, error) {
	ancestors := processAncestors()
	if os.Getenv("HYPRLAND_INSTANCE_SIGNATURE") != "" {
		return notificationWindowTarget{
			kind:    notificationWindowHyprland,
			address: hyprlandNotificationWindow(ancestors),
		}, nil
	}
	if runningOnKDE() {
		if !runningOnKDEPlasma6() {
			return notificationWindowTarget{kind: notificationWindowKDEUnsupported}, nil
		}
		ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
		defer cancel()
		id, err := captureKDEWindow(ctx, ancestors, kwinBackend)
		if err != nil {
			return notificationWindowTarget{kind: notificationWindowKDE, startupErr: err}, err
		}
		return notificationWindowTarget{kind: notificationWindowKDE, windowID: id}, nil
	}
	return notificationWindowTarget{kind: notificationWindowUnsupported}, nil
}

func runningOnKDE() bool {
	if strings.Contains(strings.ToUpper(os.Getenv("XDG_CURRENT_DESKTOP")), "KDE") {
		return true
	}
	if os.Getenv("KDE_FULL_SESSION") == "true" {
		return true
	}
	return os.Getenv("KDE_SESSION_VERSION") != ""
}

func runningOnKDEPlasma6() bool {
	return runningOnKDE() && os.Getenv("KDE_SESSION_VERSION") == "6"
}

func processAncestors() []int {
	var ancestors []int
	for pid := os.Getpid(); pid > 1 && len(ancestors) < 64; {
		ancestors = append(ancestors, pid)
		data, err := os.ReadFile(fmt.Sprintf("/proc/%d/status", pid))
		if err != nil {
			break
		}
		parent := 0
		for _, line := range strings.Split(string(data), "\n") {
			if strings.HasPrefix(line, "PPid:") {
				parent, _ = strconv.Atoi(strings.TrimSpace(strings.TrimPrefix(line, "PPid:")))
				break
			}
		}
		if parent == pid {
			break
		}
		pid = parent
	}
	return ancestors
}

func hyprlandNotificationWindow(ancestors []int) string {
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()
	raw, err := exec.CommandContext(ctx, "hyprctl", "clients", "-j").Output()
	if err != nil {
		return ""
	}
	var clients []notificationClient
	if json.Unmarshal(raw, &clients) != nil {
		return ""
	}
	return chooseNotificationWindow(clients, ancestors)
}

func chooseNotificationWindow(clients []notificationClient, ancestors []int) string {
	for _, pid := range ancestors {
		var matches []notificationClient
		for _, client := range clients {
			if client.PID == pid && validNotificationAddress(client.Address) {
				matches = append(matches, client)
			}
		}
		if len(matches) == 1 {
			return matches[0].Address
		}
		// A terminal server may own multiple windows. At startup only accept its
		// focused window; never guess which background terminal hosts TideMail.
		for _, client := range matches {
			if client.FocusHistoryID == 0 {
				return client.Address
			}
		}
		if len(matches) > 1 {
			return ""
		}
	}
	return ""
}

func validNotificationAddress(address string) bool {
	if !strings.HasPrefix(address, "0x") {
		return false
	}
	n, err := strconv.ParseUint(strings.TrimPrefix(address, "0x"), 16, 64)
	return err == nil && n != 0
}

func raiseNotificationWindowCmd(target notificationWindowTarget) tea.Cmd {
	return func() tea.Msg {
		ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
		defer cancel()
		switch target.kind {
		case notificationWindowHyprland:
			if !validNotificationAddress(target.address) {
				return notificationFocusMsg{err: errors.New("window activation requires a local Hyprland terminal")}
			}
			err := focusNotificationWindow(ctx, target.address, func(ctx context.Context, args ...string) ([]byte, error) {
				return exec.CommandContext(ctx, "hyprctl", args...).CombinedOutput()
			})
			return notificationFocusMsg{err: err}
		case notificationWindowKDE:
			return raiseKDEWindow(ctx, target)
		case notificationWindowKDEUnsupported:
			return notificationFocusMsg{err: errors.New("window activation requires KDE Plasma 6")}
		default:
			return notificationFocusMsg{err: errors.New("window activation is not available on this desktop")}
		}
	}
}

// raiseKDEWindow focuses the window pinned at startup. If KWin couldn't
// identify it then, or it has since closed (a replaced window, a KWin
// restart), look up TideMail's terminal window again once and keep it.
func raiseKDEWindow(ctx context.Context, target notificationWindowTarget) notificationFocusMsg {
	if target.startupErr == nil {
		err := focusKDEWindow(ctx, target.windowID, kwinBackend)
		if !errors.Is(err, errKDEWindowGone) {
			return notificationFocusMsg{err: err}
		}
	}
	retry, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()
	id, err := captureKDEWindow(retry, processAncestors(), kwinBackend)
	if err != nil {
		return notificationFocusMsg{err: err}
	}
	pinned := notificationWindowTarget{kind: notificationWindowKDE, windowID: id}
	return notificationFocusMsg{err: focusKDEWindow(retry, id, kwinBackend), window: &pinned}
}

// Current Hyprland uses Lua dispatchers; retain support for older releases.
func focusNotificationWindow(ctx context.Context, address string, run func(context.Context, ...string) ([]byte, error)) error {
	commands := [][]string{
		{"dispatch", fmt.Sprintf("hl.dsp.focus({ window = \"address:%s\" })", address)},
		{"dispatch", "focuswindow", "address:" + address},
	}
	var lastErr error
	for _, args := range commands {
		output, err := run(ctx, args...)
		if err == nil && strings.TrimSpace(string(output)) == "ok" {
			return nil
		}
		if err != nil {
			lastErr = err
		} else {
			lastErr = fmt.Errorf("hyprctl: %s", strings.TrimSpace(string(output)))
		}
		if ctx.Err() != nil {
			break
		}
	}
	return lastErr
}

func chooseKDEWindow(candidates []kdeWindowCandidate, ancestors []int) (string, error) {
	for _, pid := range ancestors {
		var matches []kdeWindowCandidate
		for _, candidate := range candidates {
			if candidate.PID == pid && strings.TrimSpace(candidate.UUID) != "" {
				matches = append(matches, candidate)
			}
		}
		if len(matches) == 0 {
			continue
		}
		if len(matches) == 1 {
			return matches[0].UUID, nil
		}
		// A terminal server can own several windows with one process id. KWin
		// exposes no per-window identity for them, so never guess.
		return "", fmt.Errorf("kwin: multiple windows for terminal process %d", pid)
	}
	return "", errors.New("kwin: no TideMail terminal window found")
}

type kdeProbeListener struct {
	ctx        context.Context
	transport  kwinTransport
	mu         sync.Mutex
	candidates []kdeWindowCandidate
	err        error
	done       chan struct{}
	once       sync.Once
}

func newKDEProbeListener(ctx context.Context, transport kwinTransport) *kdeProbeListener {
	return &kdeProbeListener{ctx: ctx, transport: transport, done: make(chan struct{})}
}

func (l *kdeProbeListener) Candidates(sender dbus.Sender, data string) *dbus.Error {
	if err := authorizeKDESender(l.ctx, l.transport, sender); err != nil {
		return err
	}
	var candidates []kdeWindowCandidate
	err := json.Unmarshal([]byte(data), &candidates)
	l.mu.Lock()
	if err != nil {
		l.err = err
	} else {
		l.candidates = candidates
	}
	l.mu.Unlock()
	l.once.Do(func() { close(l.done) })
	if err != nil {
		return dbus.MakeFailedError(err)
	}
	return nil
}

func authorizeKDESender(ctx context.Context, transport kwinTransport, sender dbus.Sender) *dbus.Error {
	lookupCtx, cancel := context.WithTimeout(ctx, kdeOwnerLookupTimeout)
	defer cancel()
	owner, err := transport.Owner(lookupCtx, kdeKWinBusName)
	if err != nil || owner == "" || sender != owner {
		return dbus.NewError("org.freedesktop.DBus.Error.AccessDenied", []any{"sender is not the owner of " + kdeKWinBusName})
	}
	return nil
}

func (l *kdeProbeListener) snapshot() ([]kdeWindowCandidate, error) {
	l.mu.Lock()
	defer l.mu.Unlock()
	return l.candidates, l.err
}

type kdeFocusListener struct {
	ctx       context.Context
	transport kwinTransport
	result    chan string
	once      sync.Once
}

func newKDEFocusListener(ctx context.Context, transport kwinTransport) *kdeFocusListener {
	return &kdeFocusListener{ctx: ctx, transport: transport, result: make(chan string, 1)}
}

func (l *kdeFocusListener) Result(sender dbus.Sender, state string) *dbus.Error {
	if err := authorizeKDESender(l.ctx, l.transport, sender); err != nil {
		return err
	}
	l.once.Do(func() { l.result <- state })
	return nil
}

func exportKDEListener(t kwinTransport, v any) (string, dbus.ObjectPath, func(), error) {
	path := dbus.ObjectPath(fmt.Sprintf("/org/tidemail/Focus/f%d_%d", os.Getpid(), time.Now().UnixNano()))
	dest, cleanup, err := t.Export(v, path, kdeFocusInterface)
	if err != nil {
		return "", "", nil, err
	}
	return dest, path, cleanup, nil
}

func captureKDEWindow(ctx context.Context, ancestors []int, t kwinTransport) (string, error) {
	if len(ancestors) == 0 {
		return "", errors.New("kwin: no terminal process ancestry")
	}
	listener := newKDEProbeListener(ctx, t)
	dest, path, cleanup, err := exportKDEListener(t, listener)
	if err != nil {
		return "", fmt.Errorf("kwin probe export: %w", err)
	}
	if cleanup != nil {
		defer cleanup()
	}
	plugin := fmt.Sprintf("tidemail-probe-%d", time.Now().UnixNano())
	if err := t.RunScript(ctx, kwinProbeScript(ancestors, dest, path, kdeFocusInterface), plugin); err != nil {
		return "", err
	}
	select {
	case <-listener.done:
	case <-ctx.Done():
		return "", fmt.Errorf("kwin probe: %w", ctx.Err())
	}
	candidates, err := listener.snapshot()
	if err != nil {
		return "", fmt.Errorf("kwin probe: %w", err)
	}
	return chooseKDEWindow(candidates, ancestors)
}

const (
	kdeFocusPollInterval  = 75 * time.Millisecond
	kdeFocusSettleTimeout = 1000 * time.Millisecond
)

func focusKDEWindow(ctx context.Context, windowID string, t kwinTransport) error {
	return focusKDEWindowWith(ctx, windowID, t, kdeFocusPollInterval, kdeFocusSettleTimeout)
}

func focusKDEWindowWith(ctx context.Context, windowID string, t kwinTransport, pollInterval, settleTimeout time.Duration) error {
	if strings.TrimSpace(windowID) == "" {
		return errors.New("kwin: TideMail window was not identified at startup")
	}
	listener := newKDEFocusListener(ctx, t)
	dest, path, cleanup, err := exportKDEListener(t, listener)
	if err != nil {
		return fmt.Errorf("kwin focus export: %w", err)
	}
	if cleanup != nil {
		defer cleanup()
	}
	plugin := fmt.Sprintf("tidemail-focus-%d", time.Now().UnixNano())
	stop, err := t.StartScript(ctx, kwinFocusScript(windowID, dest, path, kdeFocusInterface, pollInterval, settleTimeout), plugin)
	if err != nil {
		return err
	}
	defer stop()
	select {
	case state := <-listener.result:
		switch state {
		case "focused":
			return nil
		case "not-front":
			return errors.New("kwin: TideMail window did not come to the front")
		case "gone":
			return errKDEWindowGone
		default:
			return fmt.Errorf("kwin: unexpected focus result %q", state)
		}
	case <-ctx.Done():
		return fmt.Errorf("kwin focus result: %w", ctx.Err())
	}
}

func kwinPids(ancestors []int) string {
	var b strings.Builder
	b.WriteString("const pids = [")
	for i, pid := range ancestors {
		if i > 0 {
			b.WriteString(", ")
		}
		fmt.Fprintf(&b, "%d", pid)
	}
	b.WriteString("];\n")
	return b.String()
}

func kwinProbeScript(ancestors []int, dest string, path dbus.ObjectPath, iface string) string {
	var b strings.Builder
	b.WriteString(kwinPids(ancestors))
	b.WriteString("const candidates = workspace.windowList()\n")
	b.WriteString("    .filter(w => pids.indexOf(w.pid) >= 0)\n")
	b.WriteString("    .map(w => ({\n")
	b.WriteString("        uuid: String(w.internalId),\n")
	b.WriteString("        pid: w.pid\n")
	b.WriteString("    }));\n")
	fmt.Fprintf(&b, "callDBus(%q, %q, %q, \"Candidates\", JSON.stringify(candidates));\n", dest, string(path), iface)
	return b.String()
}

func kwinFocusScript(windowID, dest string, path dbus.ObjectPath, iface string, pollInterval, settleTimeout time.Duration) string {
	var b strings.Builder
	fmt.Fprintf(&b, "const targetID = %q;\n", windowID)
	fmt.Fprintf(&b, "const pollMs = %d;\nconst settleMs = %d;\n", pollInterval/time.Millisecond, settleTimeout/time.Millisecond)
	b.WriteString("const started = Date.now();\n")
	b.WriteString("let done = false;\n")
	b.WriteString("let timer = null;\n")
	fmt.Fprintf(&b, "function finish(state) {\n    if (done) return;\n    done = true;\n    if (timer) timer.stop();\n    callDBus(%q, %q, %q, \"Result\", state);\n}\n", dest, string(path), iface)
	b.WriteString("const target = workspace.windowList()\n")
	b.WriteString("    .find(w => String(w.internalId) === targetID);\n")
	b.WriteString("if (!target) {\n")
	b.WriteString("    finish(\"gone\");\n")
	b.WriteString("} else {\n")
	b.WriteString("    target.minimized = false;\n")
	b.WriteString("    workspace.activeWindow = target;\n")
	b.WriteString("    const check = function() {\n")
	b.WriteString("        const current = workspace.windowList()\n")
	b.WriteString("            .find(w => String(w.internalId) === targetID);\n")
	b.WriteString("        if (!current) { finish(\"gone\"); return; }\n")
	b.WriteString("        const activeID = workspace.activeWindow ? String(workspace.activeWindow.internalId) : \"\";\n")
	b.WriteString("        if (activeID === targetID) { finish(\"focused\"); return; }\n")
	b.WriteString("        if (Date.now() - started >= settleMs) finish(\"not-front\");\n")
	b.WriteString("    };\n")
	b.WriteString("    check();\n")
	b.WriteString("    if (!done) {\n")
	b.WriteString("        timer = new QTimer();\n")
	b.WriteString("        timer.timeout.connect(function() { check(); });\n")
	b.WriteString("        timer.start(pollMs);\n")
	b.WriteString("    }\n")
	b.WriteString("}\n")
	return b.String()
}

type kwinScriptClient interface {
	LoadScript(ctx context.Context, path, plugin string) (int32, error)
	RunScript(ctx context.Context, id int32) error
	UnloadScript(ctx context.Context, plugin string) error
}

type dbusKWinClient struct{}

func (dbusKWinClient) LoadScript(ctx context.Context, path, plugin string) (int32, error) {
	bus, err := dbus.SessionBus()
	if err != nil {
		return 0, fmt.Errorf("connect session bus: %w", err)
	}
	scripting := bus.Object("org.kde.KWin", dbus.ObjectPath("/Scripting"))
	call := scripting.CallWithContext(ctx, "org.kde.kwin.Scripting.loadScript", 0, path, plugin)
	if call.Err != nil {
		return 0, fmt.Errorf("kwin loadScript: %w", call.Err)
	}
	var id int32
	if err := call.Store(&id); err != nil {
		return 0, fmt.Errorf("kwin loadScript: %w", err)
	}
	return id, nil
}

func (dbusKWinClient) RunScript(ctx context.Context, id int32) error {
	bus, err := dbus.SessionBus()
	if err != nil {
		return fmt.Errorf("connect session bus: %w", err)
	}
	scriptObj := bus.Object("org.kde.KWin", dbus.ObjectPath(fmt.Sprintf("/Scripting/Script%d", id)))
	if err := scriptObj.CallWithContext(ctx, "org.kde.kwin.Script.run", 0).Err; err != nil {
		return fmt.Errorf("kwin run script: %w", err)
	}
	return nil
}

func (dbusKWinClient) UnloadScript(ctx context.Context, plugin string) error {
	bus, err := dbus.SessionBus()
	if err != nil {
		return fmt.Errorf("connect session bus: %w", err)
	}
	return bus.Object("org.kde.KWin", dbus.ObjectPath("/Scripting")).
		CallWithContext(ctx, "org.kde.kwin.Scripting.unloadScript", 0, plugin).Err
}

func (dbusKWinTransport) Export(v any, path dbus.ObjectPath, iface string) (string, func(), error) {
	bus, err := dbus.SessionBus()
	if err != nil {
		return "", nil, fmt.Errorf("connect session bus: %w", err)
	}
	if err := bus.Export(v, path, iface); err != nil {
		return "", nil, fmt.Errorf("export kwin callback: %w", err)
	}
	names := bus.Names()
	if len(names) == 0 {
		_ = bus.Export(nil, path, iface)
		return "", nil, errors.New("session bus has no unique name")
	}
	cleanup := func() { _ = bus.Export(nil, path, iface) }
	return names[0], cleanup, nil
}

func (t dbusKWinTransport) RunScript(ctx context.Context, script, plugin string) error {
	stop, err := t.StartScript(ctx, script, plugin)
	if err != nil {
		return err
	}
	stop()
	return nil
}

func (dbusKWinTransport) StartScript(ctx context.Context, script, plugin string) (func(), error) {
	return startKWinScriptWith(ctx, script, plugin, dbusKWinClient{})
}

func (dbusKWinTransport) Owner(ctx context.Context, name string) (dbus.Sender, error) {
	bus, err := dbus.SessionBus()
	if err != nil {
		return "", fmt.Errorf("connect session bus: %w", err)
	}
	call := bus.BusObject().CallWithContext(ctx, "org.freedesktop.DBus.GetNameOwner", 0, name)
	if call.Err != nil {
		return "", fmt.Errorf("get owner of %s: %w", name, call.Err)
	}
	var owner string
	if err := call.Store(&owner); err != nil {
		return "", fmt.Errorf("get owner of %s: %w", name, err)
	}
	if owner == "" {
		return "", fmt.Errorf("get owner of %s: no owner", name)
	}
	return dbus.Sender(owner), nil
}

func startKWinScriptWith(ctx context.Context, script, pluginName string, client kwinScriptClient) (func(), error) {
	f, err := os.CreateTemp("", "tidemail-kwin-*.js")
	if err != nil {
		return nil, fmt.Errorf("kwin script: %w", err)
	}
	path := f.Name()
	if _, err := f.WriteString(script); err != nil {
		_ = f.Close()
		_ = os.Remove(path)
		return nil, fmt.Errorf("kwin script: %w", err)
	}
	if err := f.Close(); err != nil {
		_ = os.Remove(path)
		return nil, fmt.Errorf("kwin script: %w", err)
	}
	id, err := client.LoadScript(ctx, path, pluginName)
	if err != nil {
		_ = os.Remove(path)
		return nil, err
	}
	var once sync.Once
	stop := func() {
		once.Do(func() {
			unloadCtx, cancel := context.WithTimeout(context.Background(), time.Second)
			defer cancel()
			_ = client.UnloadScript(unloadCtx, pluginName)
			_ = os.Remove(path)
		})
	}
	if err := client.RunScript(ctx, id); err != nil {
		stop()
		return nil, err
	}
	return stop, nil
}

func runKWinScriptWith(ctx context.Context, script, pluginName string, client kwinScriptClient) error {
	stop, err := startKWinScriptWith(ctx, script, pluginName, client)
	if err != nil {
		return err
	}
	stop()
	return nil
}

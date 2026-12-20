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
	"time"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/godbus/dbus/v5"
)

type notificationFocusMsg struct{ err error }

type notificationClient struct {
	Address        string `json:"address"`
	PID            int    `json:"pid"`
	FocusHistoryID int    `json:"focusHistoryID"`
}

type notificationWindowKind int

const (
	notificationWindowUnsupported notificationWindowKind = iota
	notificationWindowHyprland
	notificationWindowKDE
)

type notificationWindowTarget struct {
	kind      notificationWindowKind
	address   string
	ancestors []int
}

// Pin the terminal window when the notifier starts, rather than focusing an
// arbitrary window with the same title when the notification is clicked.
func notificationWindow() notificationWindowTarget {
	ancestors := processAncestors()
	if os.Getenv("HYPRLAND_INSTANCE_SIGNATURE") != "" {
		return notificationWindowTarget{
			kind:    notificationWindowHyprland,
			address: hyprlandNotificationWindow(ancestors),
		}
	}
	if runningOnKDE() {
		return notificationWindowTarget{kind: notificationWindowKDE, ancestors: ancestors}
	}
	return notificationWindowTarget{kind: notificationWindowUnsupported}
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
			if len(target.ancestors) == 0 {
				return notificationFocusMsg{err: errors.New("window activation could not identify the terminal process")}
			}
			return notificationFocusMsg{err: focusKDEWindow(ctx, target.ancestors, runKWinScript)}
		default:
			return notificationFocusMsg{err: errors.New("window activation is not available on this desktop")}
		}
	}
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

// focusKDEWindow runs a one-shot KWin script that restores and focuses the
// window owned by the nearest ancestor process (the terminal hosting TideMail).
func focusKDEWindow(ctx context.Context, ancestors []int, run func(context.Context, string, string) error) error {
	if len(ancestors) == 0 {
		return errors.New("kwin: no terminal process ancestry")
	}
	plugin := fmt.Sprintf("tidemail-focus-%d", time.Now().UnixNano())
	return run(ctx, kwinFocusScript(ancestors), plugin)
}

func kwinFocusScript(ancestors []int) string {
	var b strings.Builder
	b.WriteString("const pids = [")
	for i, pid := range ancestors {
		if i > 0 {
			b.WriteString(", ")
		}
		fmt.Fprintf(&b, "%d", pid)
	}
	b.WriteString("];\n")
	b.WriteString("const windows = workspace.windowList();\n")
	b.WriteString("for (const pid of pids) {\n")
	b.WriteString("    const matches = windows.filter(w => w.pid === pid);\n")
	b.WriteString("    if (matches.length === 0) continue;\n")
	b.WriteString("    const target = matches.find(w => w.active) || matches[0];\n")
	b.WriteString("    target.minimized = false;\n")
	b.WriteString("    workspace.activeWindow = target;\n")
	b.WriteString("    break;\n")
	b.WriteString("}\n")
	return b.String()
}

func runKWinScript(ctx context.Context, script, pluginName string) error {
	f, err := os.CreateTemp("", "tidemail-kwin-*.js")
	if err != nil {
		return fmt.Errorf("kwin script: %w", err)
	}
	path := f.Name()
	defer os.Remove(path)
	if _, err := f.WriteString(script); err != nil {
		_ = f.Close()
		return fmt.Errorf("kwin script: %w", err)
	}
	if err := f.Close(); err != nil {
		return fmt.Errorf("kwin script: %w", err)
	}

	bus, err := dbus.SessionBus()
	if err != nil {
		return fmt.Errorf("connect session bus: %w", err)
	}
	scripting := bus.Object("org.kde.KWin", dbus.ObjectPath("/Scripting"))
	call := scripting.CallWithContext(ctx, "org.kde.kwin.Scripting.loadScript", 0, path, pluginName)
	if call.Err != nil {
		return fmt.Errorf("kwin loadScript: %w", call.Err)
	}
	var id int32
	if err := call.Store(&id); err != nil {
		return fmt.Errorf("kwin loadScript: %w", err)
	}
	defer func() {
		unloadCtx, cancel := context.WithTimeout(context.Background(), time.Second)
		defer cancel()
		_ = bus.Object("org.kde.KWin", dbus.ObjectPath("/Scripting")).
			CallWithContext(unloadCtx, "org.kde.kwin.Scripting.unloadScript", 0, pluginName).Err
	}()

	scriptObj := bus.Object("org.kde.KWin", dbus.ObjectPath(fmt.Sprintf("/Scripting/Script%d", id)))
	if err := scriptObj.CallWithContext(ctx, "org.kde.kwin.Script.run", 0).Err; err != nil {
		return fmt.Errorf("kwin run script: %w", err)
	}
	return nil
}

package ecosystem

import (
	"context"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"os/signal"
	"sort"
	"strings"
	"syscall"
	"time"

	"github.com/allisonhere/tidewire"
	"github.com/allisonhere/tidewire/discovery"

	"github.com/allisonhere/tidemail/internal/config"
	"github.com/allisonhere/tidemail/internal/db"
)

const usage = `Usage: tidemail ecosystem COMMAND [options]

Commands:
  serve      run the headless service other Tide applications call (no interface, no sync)
  describe   print the methods, events and commands this build offers
  manifest   print the apps.d manifest; --install writes it so other applications can find and start TideMail
  status     show which Tide applications are installed and running, and TideMail's own settings

Run tidemail ecosystem COMMAND --help for options.
Exit codes: 0 success, 1 operation failed, 2 invalid usage.`

// Run executes "tidemail ecosystem ..." and returns the process exit code.
// It starts no interface and never changes the configuration.
func Run(args []string, version string, out, errOut io.Writer) int {
	if len(args) == 0 || args[0] == "--help" || args[0] == "-h" || args[0] == "help" {
		_, _ = fmt.Fprintln(out, usage)
		return 0
	}
	switch args[0] {
	case "serve":
		return runServe(args[1:], version, out, errOut)
	case "describe":
		return runDescribe(args[1:], version, out, errOut)
	case "manifest":
		return runManifest(args[1:], out, errOut)
	case "status":
		return runStatus(args[1:], version, out, errOut)
	}
	_, _ = fmt.Fprintf(errOut, "tidemail: unknown ecosystem command %q; run tidemail ecosystem --help\n", args[0])
	return 2
}

func newFlags(name string, out, errOut io.Writer, args []string, help string) (*flag.FlagSet, bool) {
	fs := flag.NewFlagSet("ecosystem "+name, flag.ContinueOnError)
	w := errOut
	for _, a := range args {
		if a == "--help" || a == "-h" {
			w = out
		}
	}
	fs.SetOutput(w)
	fs.Usage = func() {
		_, _ = fmt.Fprintln(w, "Usage: tidemail ecosystem "+name+" "+help)
		fs.PrintDefaults()
	}
	return fs, true
}

func envelope(out io.Writer, ok bool, data any, code, message string) {
	v := map[string]any{"schema_version": 1, "ok": ok}
	if ok {
		v["data"] = data
	} else {
		v["error"] = map[string]string{"code": code, "message": message}
	}
	_ = json.NewEncoder(out).Encode(v)
}

// openDB opens the cache the user's client uses, or the file named by
// --database.
func openDB(path string) (*db.DB, error) {
	if path != "" {
		return db.OpenPath(path)
	}
	return db.Open()
}

func runServe(args []string, version string, out, errOut io.Writer) int {
	fs, _ := newFlags("serve", out, errOut, args, "[--database PATH] [--runtime-dir DIR]")
	dbPath := fs.String("database", "", "mail cache file to serve (default: the client's cache)")
	dir := fs.String("runtime-dir", "", "directory for the socket and presence file (default $TIDE_RUNTIME_DIR or $XDG_RUNTIME_DIR/tide)")
	if err := fs.Parse(args); err != nil {
		if errors.Is(err, flag.ErrHelp) {
			return 0
		}
		return 2
	}
	if fs.NArg() != 0 {
		_, _ = fmt.Fprintln(errOut, "tidemail: ecosystem serve takes no arguments")
		return 2
	}
	cfg, err := config.Load()
	if err != nil {
		_, _ = fmt.Fprintln(errOut, "tidemail: cannot load the configuration; check config.toml")
		return 1
	}
	database, err := openDB(*dbPath)
	if err != nil {
		_, _ = fmt.Fprintln(errOut, "tidemail: cannot open the mail cache:", config.RedactSecrets(err.Error(), cfg))
		return 1
	}
	defer database.Close() //nolint:errcheck
	auth, err := DefaultAuth()
	if err != nil {
		_, _ = fmt.Fprintln(errOut, "tidemail:", err)
		return 1
	}
	s, err := NewService(Options{DB: database, Auth: auth, Audit: DefaultAudit(), Version: version, Attachments: cfg.Ecosystem.Attachments})
	if err != nil {
		_, _ = fmt.Fprintln(errOut, "tidemail:", err)
		return 1
	}
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	rt, err := Start(ctx, s, *dir)
	if err != nil {
		_, _ = fmt.Fprintln(errOut, "tidemail: cannot start the service:", err)
		return 1
	}
	_, _ = fmt.Fprintf(out, "tidemail ecosystem: serving on %s (read-only mail view; no sync, no sending). Stop with Ctrl+C.\n", rt.Socket)
	select {
	case <-ctx.Done():
	case <-rt.Done():
	}
	rt.Stop()
	return 0
}

// describe builds the contract from a throwaway empty cache: it needs no
// configuration, no account and no running service.
func describe(version, attachments string) (Description, error) {
	database, err := db.OpenPath(":memory:")
	if err != nil {
		return Description{}, err
	}
	defer database.Close() //nolint:errcheck
	s, err := NewService(Options{DB: database, Version: version, Attachments: attachments})
	if err != nil {
		return Description{}, err
	}
	return s.Describe(), nil
}

func runDescribe(args []string, version string, out, errOut io.Writer) int {
	fs, _ := newFlags("describe", out, errOut, args, "[--json]")
	asJSON := fs.Bool("json", false, "print the versioned JSON envelope")
	if err := fs.Parse(args); err != nil {
		if errors.Is(err, flag.ErrHelp) {
			return 0
		}
		return 2
	}
	d, err := describe(version, AttachCalendar)
	if err != nil {
		_, _ = fmt.Fprintln(errOut, "tidemail: cannot describe the service")
		return 1
	}
	if *asJSON {
		envelope(out, true, d, "", "")
		return 0
	}
	_, _ = fmt.Fprintf(out, "%s %s, protocol %d to %d\n\nMethods:\n", d.App, d.Version, d.Proto.Min, d.Proto.Max)
	for _, m := range d.Methods {
		scope := m.Scope
		if scope == "" {
			scope = "-"
		}
		_, _ = fmt.Fprintf(out, "  %-24s %-8s %-22s %s\n", m.Name, m.Effect, scope, m.Summary)
	}
	_, _ = fmt.Fprintln(out, "\nEvents (best effort, only while the interactive client serves):")
	for _, e := range d.Events {
		_, _ = fmt.Fprintf(out, "  %-28s %s\n", e.Type, e.Scope)
	}
	_, _ = fmt.Fprintln(out, "\nCommands:")
	for _, c := range d.Commands {
		_, _ = fmt.Fprintf(out, "  %-24s %s\n", c.ID, c.Title)
	}
	return 0
}

func runManifest(args []string, out, errOut io.Writer) int {
	fs, _ := newFlags("manifest", out, errOut, args, "[--install]")
	install := fs.Bool("install", false, "write the manifest to the apps.d directory")
	if err := fs.Parse(args); err != nil {
		if errors.Is(err, flag.ErrHelp) {
			return 0
		}
		return 2
	}
	exe, err := Executable()
	if err != nil {
		_, _ = fmt.Fprintln(errOut, "tidemail: cannot find this executable:", err)
		return 1
	}
	m := NewManifest(exe)
	if *install {
		path, err := InstallManifest(m)
		if err != nil {
			_, _ = fmt.Fprintln(errOut, "tidemail: cannot install the manifest:", err)
			return 1
		}
		_, _ = fmt.Fprintln(out, "installed", path)
		return 0
	}
	b, _ := json.MarshalIndent(m, "", "  ")
	_, _ = fmt.Fprintln(out, string(b))
	return 0
}

// StatusReport is the data of "ecosystem status".
type StatusReport struct {
	Serve    bool               `json:"serve"`
	Calendar bool               `json:"calendar"`
	Runtime  string             `json:"runtime_dir,omitempty"`
	Apps     []discovery.Status `json:"apps"`
}

func runStatus(args []string, version string, out, errOut io.Writer) int {
	fs, _ := newFlags("status", out, errOut, args, "[--json]")
	asJSON := fs.Bool("json", false, "print the versioned JSON envelope")
	if err := fs.Parse(args); err != nil {
		if errors.Is(err, flag.ErrHelp) {
			return 0
		}
		return 2
	}
	cfg, err := config.Load()
	if err != nil {
		_, _ = fmt.Fprintln(errOut, "tidemail: cannot load the configuration; check config.toml")
		return 1
	}
	dir, _ := tidewire.RuntimeDir()
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	apps := discovery.Scan(ctx, discovery.Options{RuntimeDir: dir, Dial: func(ctx context.Context, socket string) (*tidewire.Client, error) {
		return tidewire.DialUnix(ctx, socket, tidewire.ClientOptions{App: App, Version: version})
	}})
	have := map[string]bool{}
	for _, a := range apps {
		have[a.App] = true
	}
	for name := range discovery.Known {
		if !have[name] {
			apps = append(apps, discovery.Status{App: name})
		}
	}
	sort.Slice(apps, func(i, j int) bool { return apps[i].App < apps[j].App })
	rep := StatusReport{Serve: cfg.Ecosystem.Serve, Calendar: cfg.Ecosystem.CalendarEnabled(), Runtime: dir, Apps: apps}
	if *asJSON {
		envelope(out, true, rep, "", "")
		return 0
	}
	onoff := func(b bool) string {
		if b {
			return "on"
		}
		return "off"
	}
	_, _ = fmt.Fprintf(out, "[ecosystem] serve=%s calendar=%s\n", onoff(rep.Serve), onoff(rep.Calendar))
	if dir == "" {
		_, _ = fmt.Fprintln(out, "runtime directory: not set (set XDG_RUNTIME_DIR or TIDE_RUNTIME_DIR)")
	} else {
		_, _ = fmt.Fprintln(out, "runtime directory:", dir)
	}
	for _, a := range apps {
		state := "not installed"
		switch {
		case a.Running:
			state = "running"
			if a.Compat != "" && a.Compat != "ok" {
				state += " (" + a.Compat + ")"
			}
		case a.Installed:
			state = "installed, not running"
		}
		line := fmt.Sprintf("%-13s %s", a.App, state)
		if a.App == App {
			// Our own socket: the grants shown there are ours to give, not received.
		} else if len(a.Granted) > 0 {
			line += "; granted to TideMail: " + strings.Join(a.Granted, " ")
		} else if a.Running && a.Compat == "ok" {
			line += "; nothing granted to TideMail"
		}
		_, _ = fmt.Fprintln(out, line)
	}
	return 0
}

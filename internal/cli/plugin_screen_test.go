package cli

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

const listScreen = `{"screen":{"title":"Themes","list":{"items":[{"id":"a","label":"Alpha"},{"id":"b","label":"Beta"}]},` +
	`"actions":[{"id":"open","label":"Open","default":true},{"id":"new","label":"New","scope":"screen"},{"id":"quit","label":"Quit","scope":"screen"}%s]},"state":{"n":1}}`

// writeScreenPlugin installs a shell plugin that answers ping, and answers a
// ui.screen request with open's screen, or a close for an action named "quit".
// It records the state it received so tests can check that state is threaded.
func writeScreenPlugin(t *testing.T, manifestExtra, extraAction string) string {
	t.Helper()
	if runtime.GOOS == "windows" {
		t.Skip("test plugin uses a Unix executable")
	}
	dir := t.TempDir()
	manifest := "id = \"shower\"\nname = \"Shower\"\napi = 1\ncommand = \"./run\"\n" + manifestExtra
	if err := os.WriteFile(filepath.Join(dir, "plugin.toml"), []byte(manifest), 0o644); err != nil {
		t.Fatal(err)
	}
	screen := strings.Replace(listScreen, "%s", extraAction, 1)
	script := `#!/bin/sh
read request
id=$(printf '%s' "$request" | sed -n 's/.*"request_id":"\([^"]*\)".*/\1/p')
case "$request" in
  *'"method":"ping"'*) data='{"message":"pong"}' ;;
  *'"action":"quit"'*) data='{"close":{"message":{"text":"bye"}}}' ;;
  *) printf '%s\n' "$request" >> requests.log; data='` + screen + `' ;;
esac
printf '{"api":1,"type":"response","request_id":"%s","ok":true,"data":%s}\n' "$id" "$data"
`
	if err := os.WriteFile(filepath.Join(dir, "run"), []byte(script), 0o755); err != nil {
		t.Fatal(err)
	}
	return dir
}

func writeFixture(t *testing.T, content string) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), "events.json")
	if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
	return path
}

func runTestJSON(t *testing.T, args ...string) (int, testReport, string) {
	t.Helper()
	var out, errOut bytes.Buffer
	code := Run(append([]string{"test", "--json"}, args...), &out, &errOut)
	var rep testReport
	if err := json.Unmarshal(out.Bytes(), &rep); err != nil {
		t.Fatalf("test output is not JSON: %v\n%s\n%s", err, out.String(), errOut.String())
	}
	return code, rep, out.String()
}

func TestTestOpensAScreenAndValidatesIt(t *testing.T) {
	dir := writeScreenPlugin(t, "capabilities = [\"ui.screen\"]\n", "")
	code, rep, raw := runTestJSON(t, dir)
	if code != 0 || !rep.Valid {
		t.Fatalf("exit %d: %s", code, raw)
	}
	last := rep.Checks[len(rep.Checks)-1]
	if last.Name != "ui.screen" || last.Detail != `"Themes", 3 actions, 2 items` {
		t.Fatalf("screen check = %+v", last)
	}
}

func TestTestReplaysEventsWithStateAndOnlyOnesAUserCouldSend(t *testing.T) {
	dir := writeScreenPlugin(t, "capabilities = [\"ui.screen\"]\n", "")
	fx := writeFixture(t, `[{"action":"open","item":"a"},{"action":"new"}]`)
	code, rep, raw := runTestJSON(t, "--screen-fixture", fx, dir)
	if code != 0 || len(rep.Checks) < 3 {
		t.Fatalf("exit %d: %s", code, raw)
	}
	if got := rep.Checks[len(rep.Checks)-1].Name; got != "ui.screen step 2 (new)" {
		t.Fatalf("last check = %q", got)
	}
	log, _ := os.ReadFile(filepath.Join(dir, "requests.log"))
	reqs := strings.Split(strings.TrimSpace(string(log)), "\n")
	if len(reqs) != 3 || strings.Contains(reqs[0], `"state"`) || !strings.Contains(reqs[1], `"state":{"n":1}`) {
		t.Fatalf("state was not threaded: %q", reqs)
	}

	for name, tc := range map[string]struct{ fixture, want string }{
		"unknown action":  {`[{"action":"nope"}]`, `action "nope" is not on this screen`},
		"item not listed": {`[{"action":"open","item":"zzz"}]`, `item "zzz", which is not on this screen`},
		"open event":      {`[{"type":"open"}]`, "open event"},
		"unknown field":   {`[{"action":"open","itme":"a"}]`, "itme"},
		"after close":     {`[{"action":"quit"},{"action":"open","item":"a"}]`, "closed the screen"},
	} {
		code, rep, raw := runTestJSON(t, "--screen-fixture", writeFixture(t, tc.fixture), dir)
		if code == 0 || !strings.Contains(rep.Checks[len(rep.Checks)-1].Error, tc.want) {
			t.Errorf("%s: exit %d, want %q in:\n%s", name, code, tc.want, raw)
		}
	}
}

func TestTestRefusesUndeclaredPreview(t *testing.T) {
	dir := writeScreenPlugin(t, "capabilities = [\"ui.screen\"]\n", `,{"id":"look","label":"Look","preview":true}`)
	code, _, raw := runTestJSON(t, dir)
	if code == 0 || !strings.Contains(raw, "theme_preview") {
		t.Fatalf("exit %d: %s", code, raw)
	}
	with := writeScreenPlugin(t, "capabilities = [\"ui.screen\"]\n[permissions]\ntheme_preview = true\n", `,{"id":"look","label":"Look","preview":true}`)
	if code, _, raw := runTestJSON(t, with); code != 0 {
		t.Fatalf("a declared preview action must pass: %s", raw)
	}
}

func TestScreenFixtureNeedsTheCapability(t *testing.T) {
	dir := writeScreenPlugin(t, "", "")
	code, _, raw := runTestJSON(t, "--screen-fixture", writeFixture(t, `[]`), dir)
	if code == 0 || !strings.Contains(raw, "does not declare capability ui.screen") {
		t.Fatalf("exit %d: %s", code, raw)
	}
}

func TestTestNeverLaunchesATerminalProgram(t *testing.T) {
	dir := writeScreenPlugin(t, "capabilities = [\"ui.terminal\"]\nterminal_command = \"./term\"\n", "")
	marker := filepath.Join(dir, "launched")
	if err := os.WriteFile(filepath.Join(dir, "term"), []byte("#!/bin/sh\ntouch '"+marker+"'\n"), 0o755); err != nil {
		t.Fatal(err)
	}
	code, rep, raw := runTestJSON(t, dir)
	if code != 0 {
		t.Fatalf("exit %d: %s", code, raw)
	}
	last := rep.Checks[len(rep.Checks)-1]
	if last.Name != "ui.terminal" || !strings.Contains(last.Detail, "not launched") {
		t.Fatalf("terminal check = %+v", last)
	}
	if _, err := os.Stat(marker); err == nil {
		t.Fatal("plugin test launched the terminal program")
	}
}

# Plugin UI (declarative screens + terminal hand-over) and secure user theme files

## Context
Ask: give plugins a UI, in two styles (TideMail-drawn declarative screens, and hand-over of the terminal to the plugin's own program). Use it for a theme manager plugin that browses files and curates themes into a `themes` folder. TideMail must parse that folder securely, with its own hardened loader. Today plugins are one-shot JSON processes. They can show a read-only "view" (`internal/plugin/view.go`), cannot interact, and `docs/plugins/security.md` promises "No actions". Terminal hand-over already exists once, hard-coded for the `tidecontacts` plugin (`internal/ui/simple_contacts.go:419-455`, `tea.ExecProcess`). End state:
1. `<config dir>/tidemail/themes/*.toml` files load through one hardened parser (`internal/themefile`) into the theme picker and Settings as `user/<file-stem>`.
2. Plugin capability `ui.screen`: Enter on the plugin in the plugin list opens a TideMail-drawn screen (read-only blocks, a selectable list or a form, and actions). Each user action is one plugin call that carries opaque state back, like `report.run` rounds.
3. Plugin capability `ui.terminal`: Enter suspends TideMail and runs the manifest's `terminal_command` on the real terminal.
4. An in-repo plugin `examples/plugins/theme-manager/` uses `ui.screen` to list, browse for, import, create and delete theme files.

Principles kept (`docs/plugins/README.md`): plugins provide semantics and TideMail controls presentation; plugin output is untrusted and validated in core; nothing in a response is an instruction. A screen can only name actions the user then presses. A plugin does its own file work as a process with the user's privileges, as plugins already can.

## Approach
Order: 1 → 2 → 3 → 4 → 5 → 6 → 7 → 8. Each step builds and passes the existing tests on its own; steps 2–3 depend on nothing in step 1.

### 1. Hardened theme file loader (`internal/themefile`, config, registry)
Why in core: `TerminalColorSequences` (`internal/ui/terminal.go:56`) prints `fmt.Sprintf("\x1b]10;%s\x07", string(theme.Fg))` to the terminal, so an unvalidated "color" from a file would inject terminal escape sequences (title, OSC 52 clipboard). Every value is validated before it can become a `Theme`, and error text never echoes file contents.

**1a. New package `internal/themefile`** (pure; stdlib and `github.com/BurntSushi/toml`, already in `go.mod`; no equivalent exists):
```go
package themefile

const (
	Ext          = ".toml" // exact, lower-case
	MaxFileBytes = 4096
	MaxFiles     = 256
)

// Spec is one validated theme. Name is the file name without ".toml". Colors are lower-cased "#rrggbb".
type Spec struct {
	Name, Label                       string
	Background, Foreground, Accent    string // required
	Muted, Selection, Surface, Unread string // optional, "" when absent
}

// Problem is one rejected file. File is the file name (or dir); Err never contains file contents.
type Problem struct{ File string; Err error }
func (p Problem) Error() string // fmt.Sprintf("theme file %q: %v", p.File, p.Err)  (%q escapes control bytes in names)

func Parse(name string, data []byte) (Spec, error) // name = file stem
func Marshal(s Spec) []byte                         // canonical TOML: label, background, foreground, accent, then non-empty optionals, one `key = "value"` per line
func Load(dir string) ([]Spec, []Problem)
```
`Parse(name, data)` checks in order and returns the first failure:
1. `len(data) > MaxFileBytes`: `file is larger than 4096 bytes`.
2. `!utf8.Valid(data)`: `file is not valid UTF-8`.
3. `name` must match `^[a-z0-9][a-z0-9-]{0,39}$`: `file name must be 1-40 characters of a-z, 0-9 or '-', starting with a letter or digit`.
4. `toml.Decode` into a struct with tags `label, background, foreground, accent, muted, selection, surface, unread`. A decode error is reported as `invalid TOML` (never the library text, which can quote content). Any `md.Undecoded()` keys give `unknown keys: <sorted, %q-quoted, joined by ", ">` (same approach as `ParseManifest`, `internal/plugin/manifest.go`).
5. Label: empty means `Name`. Otherwise it must be non-blank after `strings.TrimSpace` (`label is blank`), at most 40 runes (`label is longer than 40 characters`), and every rune must satisfy `unicode.IsPrint` (`label contains control or non-printing characters`; `IsPrint` rejects control characters and bidi overrides such as U+202E). Store it trimmed.
6. Colors: `background`, `foreground`, `accent` are required (`<key> is required`). Optional keys are checked only when non-empty. Each must match `^#[0-9a-fA-F]{6}$` (`<key> must be #rrggbb`; never echo the value; Go's `$` matches only at end of text, so a trailing newline fails). Store lower-cased.

`Marshal` writes string values with `strconv.Quote`, since validated values contain no characters that need other escaping.

`Load(dir)`:
- `os.ReadDir(dir)`. A missing dir (`errors.Is(err, fs.ErrNotExist)`) returns `nil, nil`. Another error returns `nil, []Problem{{File: dir, Err: err}}`.
- Entries arrive sorted by name. Skip names starting with `.` and names whose extension is not exactly `.toml`, silently (README files and editor backups are not theme files).
- Process at most `MaxFiles` candidates. If more exist, append `Problem{File: dir, Err: errors.New("more than 256 theme files; the rest are ignored")}` and stop.
- For each: `os.Stat(path)` (follows symlinks, so a symlink to a regular file is allowed). If it is not `Mode().IsRegular()` (directory, FIFO, device), add `Problem` `not a regular file` and continue. Stat precedes Open, so a FIFO or device is never opened and cannot block.
- Open, `io.ReadAll(io.LimitReader(f, MaxFileBytes+1))`, close, then `Parse(strings.TrimSuffix(name, Ext), data)`. A failure becomes a `Problem`; otherwise append the `Spec`. Each file is independent: one bad file never hides the others.

**1b. Config dir.** `internal/config/config.go`, next to `PluginDir` (~line 905): add `ThemesDir() (string, error)` with the same body, returning `filepath.Join(filepath.Dir(cfgPath), "themes")`.

**1c. Registry (`internal/ui/theme_custom.go`, new):**
```go
const customThemePrefix = "user/"
var customThemes []Theme // package-level, replaced as a whole

func LoadCustomThemes() []themefile.Problem  // ThemesDir() -> themefile.Load -> SetCustomThemes; if ThemesDir errors, returns nil and leaves the registry unchanged
func SetCustomThemes(specs []themefile.Spec)
func customTheme(s themefile.Spec) Theme
func customThemeByName(name string) (Theme, int, bool) // idx = omarchyIndex+1+i
func themeKnown(name string) bool                      // built-in, match-omarchy, or custom
func (m *Model) rescanCustomThemes()
```
- `customTheme(s)` reuses `omarchyTheme` (`theme_omarchy.go:39`), because no other palette-to-`Theme` mapping exists:
  1. `t := omarchyTheme(omarchy.Palette{Background: s.Background, Foreground: s.Foreground, Accent: s.Accent, Muted: s.Muted, Selection: s.Selection, StatusBg: s.Surface, Ok: s.Unread})`.
  2. `t.Name = customThemePrefix + s.Name`, `t.Family = "Custom"`, `t.Variant = s.Label`.
  3. `t = contrastCorrectTheme(t)`, then `t = withAlertColors(t)`, in that order. Success, warning and error are the fixed alert colors like every built-in, and a low-contrast palette cannot make the UI unreadable. link/quote/match/tag/cursor are not user-settable; they use the `tideui` fallbacks, as `match-omarchy` does.
- `themes.go`:
  - `PickableThemes()` (line 81): after appending `omarchyPlaceholderTheme`, append `customThemes...` (update the doc comment).
  - `ThemeByName` (line 66): after the built-in loop and before `return BuiltinThemes[0], 0`, `if t, idx, ok := customThemeByName(name); ok { return t, idx }`.
- `theme_merge.go` `MergedBuiltinThemeAtIndex` (line 56): before the bounds check add `if i := idx - omarchyIndex - 1; i >= 0 && i < len(customThemes) { return ApplyDisplayOverrides(customThemes[i], cfg) }`. `MergedThemeFromConfig`, `TerminalColorSequences`, `theme_picker.go` and the Settings cycler all go through `ThemeByName` or `PickableThemes`, so they need no change. `omarchyIndex` and built-in indices are unchanged, so existing tests hold when no theme files exist.
- `rescanCustomThemes` (Model method): call `LoadCustomThemes()` and ignore its problems (the TUI owns the terminal), then `_, idx := ThemeByName(m.cfg.Theme)`. If `idx != m.confirmedTheme || idx != m.activeTheme`, set both to `idx`. It does not restyle, so the current look is unchanged. Call it as the first statement of `openThemePicker` (`theme_picker.go:~42`), and immediately before each `m.settings = newSettings(...)` (`commands.go:292`, `commands.go:297`, `model.go:2835`, `update_ui.go:215`). Theme files are therefore picked up without a restart when the picker or Settings opens.
- `main.go`: before the `ui.TerminalColorSequences` call (~line 140), after the config-permission warnings (~line 134):
  ```go
  for _, p := range ui.LoadCustomThemes() {
  	fmt.Fprintln(os.Stderr, "warning:", p)
  }
  ```

**1d. Keep a saved custom theme when its file is missing or invalid.** `ThemeByName` returns index 0 for an unknown name, and `Settings.ApplyTo` (`settings.go:562`) then rewrites `cfg.Theme` to the first built-in on any Settings save. Fix:
- `Settings` (`settings.go:~423`): add `themeUnresolved bool` and `themeTouched bool`. In `newSettings` (line 429, near line 461) set `themeUnresolved: !themeKnown(cfg.Theme)`. In the theme cycler cases (~lines 1475–1485) set `s.themeTouched = true` in both the Left and Right/Space/Enter branches.
- `ApplyTo` (line 562): write `cfg.Theme` only when `!(s.themeUnresolved && !s.themeTouched)`.
- The `T` picker writes only on explicit Confirm (`theme_picker.go:90`), so it needs no change.

### 2. Manifest: two new capabilities and `terminal_command` (`internal/plugin`)
- `settings.go:36`: `knownCapabilities` becomes `{CapabilityTest, CapabilityReport, CapabilityScreen, CapabilityTerminal}` with new constants `CapabilityScreen = "ui.screen"` and `CapabilityTerminal = "ui.terminal"`. Update the `validateCapabilities` error text (line ~128) to list all four.
- Manifest struct (`manifest.go`): add `TerminalCommand string `toml:"terminal_command"``. In `Validate`, after `validateCapabilities`:
  - If more than one of `report.run`, `ui.screen`, `ui.terminal` is declared, add `capabilities report.run, ui.screen and ui.terminal are mutually exclusive: Enter in the plugin list opens only one`. No existing plugin declares the `ui.*` ones, so none can break.
  - If `ui.terminal` is declared, `TerminalCommand` is required (`terminal_command is required with capability ui.terminal`) and goes through `validateCommand`. If it is not declared, a non-empty `TerminalCommand` is an error (`terminal_command needs capability ui.terminal`).
- `manager.go`: `Plugin` gains `TerminalExecutable string`. In `loadPlugin` (line 121), when `Manifest.TerminalCommand != ""`, apply the same three checks the `command` executable gets (exists, regular file, executable bit unless `goos == "windows"`). Factor those checks into `func checkExecutable(absDir, rel, field string) (string, error)` used for both, with errors like `terminal_command "x": …`. In `LoadPlugin` (line 151), run the existing symlink-escape check on `TerminalExecutable` too (error `terminal_command %q resolves outside the plugin directory`).

### 3. `ui.screen` protocol (`internal/plugin/screen.go`, new)
No equivalent exists (reports are read-only; `ParseView` is reused for the read-only part).
```go
const MethodScreen = "ui.screen"

type ScreenEvent struct {
	Type   string         `json:"type"`             // "open" | "action"
	Action string         `json:"action,omitempty"` // action id, for "action"
	Item   string         `json:"item,omitempty"`   // current list item id, when the screen has a list with items
	Values map[string]any `json:"values,omitempty"` // form field id -> string (text, select) or bool
}
type ScreenRequest struct {
	Event ScreenEvent     `json:"event"`
	State json.RawMessage `json:"state,omitempty"` // the previous response's state, verbatim
}
type ScreenMessage struct{ Text, Tone string } // json "text","tone"; tone in Tones, default neutral; text plain, <=120
type ScreenItem struct{ ID, Label, Detail, Tone string }
type ScreenList struct{ Label string; Items []ScreenItem; Empty string }
type ScreenField struct {
	ID, Label, Type string // type: "text" | "bool" | "select"
	Text string; Bool bool // value, by type
	Placeholder string; Max int; Options []string
}
type ScreenAction struct{ ID, Label, Key string; Default bool }
type Screen struct {
	Title, Subtitle string
	View    *View
	List    *ScreenList
	Form    []ScreenField // nil when no form
	Actions []ScreenAction
	Message *ScreenMessage
}
type ScreenResult struct {
	Screen *Screen        // exactly one of Screen / Close
	Close  *ScreenMessage // end the session; Text may be empty
	State  json.RawMessage
}
func ParseScreenResponse(data json.RawMessage) (ScreenResult, error)      // all validation; shared with the CLI
func (m *Manager) Screen(ctx context.Context, pluginID string, req ScreenRequest) (ScreenResult, error)
```
Wire format of the response `data` (JSON tags exactly):
```json
{"screen": {"title": "Theme files", "subtitle": "installed", "view": {"title": "Folder", "blocks": [{"type": "text", "text": "…"}]},
  "list": {"label": "Installed themes", "empty": "No theme files yet", "items": [{"id": "ocean.toml", "label": "Ocean", "detail": "ocean.toml", "tone": "neutral"}]},
  "form": {"fields": [{"id": "label", "label": "Label", "type": "text", "value": "", "placeholder": "Ocean", "max": 40}]},
  "actions": [{"id": "open", "label": "Open", "key": "o", "default": true}],
  "message": {"text": "Saved ocean", "tone": "positive"}},
 "state": {"any": "json"}}
```
or `{"close": {"message": {"text": "Done", "tone": "positive"}}}`. `ParseScreenResponse` decodes with `strictDecode` (`query.go:478`; unknown fields are errors) and enforces, failing with an error that names the field:
- Exactly one of `screen` and `close`. `state` is at most `MaxScreenStateBytes` (64 KiB). The `screen` object and `close.message` may contain only the fields above.
- `screen`: `title` required, at most 80 runes. `subtitle` at most 80. `view`, when present, goes through the existing `ParseView`. At least one of `view`, `list`, `form` must be present, and `list` and `form` are mutually exclusive.
- `list`: `label` at most 40. `empty` at most 80. At most `MaxScreenItems = 200` items. Item `id` is 1–128 bytes of valid UTF-8 with no `hasHiddenRunes` characters and unique within the list. Item `label` is required, at most `MaxScreenLabelLen = 80`. `detail` at most `MaxScreenDetailLen = 120`. `tone` is in `Tones`.
- `form`: 1 to `MaxScreenFields = 12` fields. Field `id` matches `^[a-z][a-z0-9_-]{0,31}$` and is unique. `label` is required, at most 40. `type` is `text`, `bool` or `select`.
  - `text`: `value` is a string of at most `MaxScreenTextValueLen = 200` runes with no hidden runes. `max` is 1–200 (default 200). `placeholder` is at most 80.
  - `bool`: `value` is a JSON bool (default false).
  - `select`: `options` has 2–12 unique plain strings of at most 40; `value` must be one of them (default the first).
  - Any field key not valid for its type is an error.
- `actions`: at most `MaxScreenActions = 6`. Action `id` uses the same pattern as field ids and is unique. `label` is required, at most 24. `key` is optional: one lowercase letter `a-z` except `h j k l q` (reserved by TideMail's default navigation and quit bindings), unique, and **not allowed when the screen has a form**. At most one `default: true`. A form screen needs a default action (`a form needs a default action to submit`).
- `message`: `text` required, at most 120, plain; `tone` is in `Tones`.
- Plain-text checks use `viewText` (`view.go:302`).
- Limits are named constants beside the types. `ScreenResult.State` is the raw `state` (empty when absent).

`Manager.Screen`:
- Refuses with `ErrPermissionDenied` (`plugin %q: permission denied: ui.screen is not declared`, same shape as `report.go:116-117`) unless the manifest declares `CapabilityScreen`. Event checks: `Type` must be `open` or `action`; `action` needs a non-empty `Action`. Failures return errors before a process starts.
- It marshals `req`, and calls `m.acquire` to take the per-plugin slot (as `RunReport`'s `acquire` does) and `m.callTimeout(ctx, p, MethodScreen, data, m.timeout())`. It releases the slot and runs `ParseScreenResponse(resp.Data)`.
- Add `|| method == MethodScreen` to the refused-methods condition in `Manager.Call` (`manager.go:~227`), so the generic path cannot bypass the capability check.

### 4. Screen overlay (`internal/ui/plugin_screen.go`, new; edits in existing files)
State on `pluginUI` (`plugins.go:36`): `screen *pluginScreen`, `screenSeq int`. The type:
```go
type pluginScreen struct {
	pluginID string
	screen   *plugin.Screen // nil until the first response
	state    json.RawMessage
	origin   overlayMode    // overlay to return to
	loading  bool
	cursor   int            // list item, or form focus: 0..len(fields)-1 = fields, len(fields) = action bar
	actionIx int            // highlighted action when the form's action bar has focus
	fields   []screenField  // per form field: textinput.Model for text, bool, select index
	notice   *plugin.ScreenMessage // last error or message shown on the screen
}
```
Wiring: mirror every place `overlayPluginSettings` is listed. New enum member `overlayPluginScreen` after `overlayPluginSettings` in `model.go:~108`. Then add it to:
- the `case overlayPlugins, …, overlayPluginSettings:` lists in `overlays.go:201` (render) and `model.go:3511` (keys);
- `renderPluginOverlay` (`plugins.go:575`): `case overlayPluginScreen: return m.renderPluginScreen()`;
- `handlePluginKey` (`plugins.go:497`): `case overlayPluginScreen: return m.handlePluginScreenKey(msg)`;
- `wheelScrolls` (`overlay_mouse.go:~253`).

Opening (`plugin_cleanup.go:~265`, `handlePluginListKey`, Enter case): before the report branch add `if e.installed && m.pluginHasScreen(e.pluginID) { return m.startPluginScreen(e.pluginID) }`. `pluginHasScreen` mirrors `pluginHasReport` (`plugin_report.go:30`), using `plugin.CapabilityScreen`. In `pluginListHintPairs` (`plugins.go:~636`), for a screen plugin add `"enter", "open"` and for a terminal plugin `"enter", "open"`.

`startPluginScreen(id)`:
- If `m.plugins.running != ""`, `setStatus("a plugin is already running", true)` and return (as `startPluginReport` does). Otherwise set `running = id`, `screen = &pluginScreen{pluginID: id, origin: m.overlay, loading: true}`, `overlay = overlayPluginScreen`.
- Return `screenCmd(seq, …)` with event `{Type: "open"}`.
- All calls run off the Update loop: `ctx, cancel := context.WithTimeout(m.plugins.ctx, plugin.DefaultTimeout+time.Second)`, `res, err := mgr.Screen(ctx, id, req)`, returning `pluginScreenMsg{PluginID, Seq, Result, Err}`. Capture only the manager and ids, never the Model. Each call increments `screenSeq`, and `handlePluginScreenMsg` ignores a message whose `Seq` differs from the latest or whose session is gone (late replies after Esc).

`handlePluginScreenMsg` (wire it in `Update` next to the `pluginReportMsg` case; grep `pluginReportMsg` in `model.go`):
- Clear `running` if it equals `PluginID`, and set `loading = false`.
- `Err != nil`: if `screen.screen == nil`, close the session (`overlay = origin`), `setStatus(sanitizePluginLine(err.Error()), true)` and return `clearStatusCmd`; otherwise keep the current screen and set `notice` to the sanitized error with tone `critical`.
- `Result.Close != nil`: `overlay = origin`, `plugins.screen = nil`. If `Close.Text != ""`, `setStatus(sanitizePluginLine(text), false)`.
- `Result.Screen`: store it, store `state`, build `fields` from the form (text inputs with `CharLimit = Max`, placeholder, value), reset `cursor` and `actionIx` to 0, and set `notice` to the screen's `message`. If the list has items, clamp the cursor.
- Sanitize every plugin string at render time with `sanitizePluginLine` (as the rest of the plugin UI does), even though it was validated.

Keys (`handlePluginScreenKey`), in this order:
1. `loading`: only `Cancel`/`Back` act (close and drop the session; the late reply is discarded by `Seq`).
2. `Cancel`/`Back` always close the session: `overlay = origin`, `plugins.screen = nil`, and the plugin gets no call (the protocol is stateless).
3. **List screen:** `Up`/`Down` move the cursor, `PageUp`/`PageDown` move by 10, with `m.keys.Up`, `Down`, `PageUp`, `PageDown`. `Confirm` fires the default action (if any and the list is non-empty). A letter matching an action's `key` fires it. Navigation bindings are tested first, so a user who remapped a nav key to a plugin's action letter cannot fire that action by key (accepted).
4. **Form screen:** focus order is the fields then one action bar stop. `Up`/`Down` and `tab`/`shift+tab` move focus. A focused text field takes all other keys (`textinput.Update`). A focused bool toggles with `Space`, `Left` or `Right`. A focused select cycles with `Left`/`Right`/`Space`. `Confirm` on a field fires the default action. On the action bar, `Left`/`Right` choose among actions and `Confirm` fires the highlighted one.
5. **View-only screen** (no list or form): `Up`/`Down` scroll, a letter matching an action `key` fires it, and `Confirm` fires the default action.

Firing an action: build `ScreenEvent{Type: "action", Action: id}`.
- For a list, set `Item` to the current item's `ID` when the list is non-empty.
- For a form, set `Values` from `fields` (text and select as strings, bool as bool).
- Set `loading = true`, `running = pluginID`, then send `Screen(...)` with `state` echoed from the last response.
- TideMail sends only ids that came from the last validated screen, never user-typed ids.

Rendering (`renderPluginScreen`): reuse `newManagerChrome`, `renderPluginScroll` (`plugins.go:899`), `renderSoftPanelBox` and `softRail`, as `renderPluginSettings` (`plugin_settings.go:422`) does. Panel size is 84 wide by `min(height-4, 32)` (same as `pluginOverlaySize` for results; add a case for `overlayPluginScreen`). Content lines:
- title (accent, bold) and subtitle (muted);
- the `view` lines from `m.pluginViewLines(view, width, chrome)` (`plugin_view.go:74`);
- the list (label muted, then rows with `softRail(chrome, i == cursor, …)`, label, and detail muted, with `tone` colored through `viewPainter.toneColor`; an empty list shows `Empty` or `Nothing here`) or the form (label and value rows, a focus rail, the text input via `in.View()`, a bool as `[on]/[off]`, a select as `‹ value ›`, then an action bar with the highlighted action reverse-styled);
- the `notice` line, colored by tone;
- footer pairs: `↑↓ select`, `enter <default action label>`, `<key> <label>` for each keyed action, `esc close`. While `loading`, show only `esc cancel` and a `working…` line.
Plain UI (`chrome.plainUI`) already degrades via these helpers. Plugins cannot supply colors, glyphs or widths.

### 5. `ui.terminal` (`internal/plugin/terminal.go`, `internal/ui/plugin_terminal.go`, both new)
- `func (m *Manager) TerminalCommand(pluginID string) (*exec.Cmd, error)`: the plugin must exist (`ErrUnknownPlugin`) and declare `CapabilityTerminal` (`ErrPermissionDenied`, same message shape). It returns `exec.Command(p.TerminalExecutable)` with `Dir = p.Dir`, `Env = terminalEnv()`, and `Stdin`/`Stdout`/`Stderr` bound to `os.Stdin`/`os.Stdout`/`os.Stderr`. The last matters: `SerializedStdout` is a wrapper writer and would make `os/exec` create a pipe, hiding the TTY (see the comment at `simple_contacts.go:445-448`). Reuse that approach; no equivalent helper exists in the `plugin` package. Do **not** call `configureProcessGroup`, because a separate process group breaks foreground terminal reads.
- `terminalEnv()` = `pluginEnv()` (`process.go:46`) plus `TERM` and `COLORTERM` when set. No secrets and no settings are passed; the program owns its own configuration.
- UI: `startPluginTerminal(id)` returns `tea.ExecProcess(cmd, func(err error) tea.Msg { return pluginTerminalClosedMsg{PluginID: id, Err: err} })`. If `TerminalCommand` errors, set an error status instead. Handler: `Err != nil` gives `setStatus(sanitizePluginLine(err.Error()), true)`; otherwise `setStatus(name + " closed", false)`. Both return `clearStatusCmd`. Wire the message in `Update` next to `pluginReportMsg`, and the Enter branch in `handlePluginListKey` next to the screen branch (`pluginHasTerminal` mirrors `pluginHasReport`).
- Leave the `tidecontacts` hard-coded launcher (`simple_contacts.go`, `plugin_settings.go:342`) unchanged. It belongs to another plugin with its own settings row.

### 6. Developer tooling (`internal/cli/plugin.go`)
In `runTest`, after the `report.run` block (~line 293–311) add: if `p.Manifest.HasCapability(plugin.CapabilityScreen)`, run `check("ui.screen", plugin.MethodScreen, <json of ScreenRequest{Event: ScreenEvent{Type: "open"}}>, validator)`. The validator calls `plugin.ParseScreenResponse(resp.Data)` and fails with `open must return a screen, not close` when `Screen == nil`. For `ui.terminal`, `LoadPlugin` has already verified the executable, so add a passing `terminal_command` check. Update `printTestHelp` text if it lists checks (read it first).

### 7. The `theme-manager` plugin (`examples/plugins/theme-manager/`: `main.go`, `main_test.go`, `plugin.toml`)
Uses the envelope types as in `examples/plugins/example/main.go`. It imports `internal/themefile` and `internal/config` (allowed: the example lives under the module root; this plugin is not meant to be copied out standalone).
- `plugin.toml`: `id = "theme-manager"`, `name = "Theme Manager"`, `version = "0.1.0"`, `description = "Browse, import, create and delete theme files"`, `api = 1`, `command = "tidemail-plugin-theme-manager"`, `capabilities = ["ui.screen"]`. No permissions.
- It answers `ping` with `{"message":"pong"}` and `ui.screen`; any other method gets `ok:false`, code `unsupported_method`. State is `{"screen": "installed"|"browse"|"confirm-import"|"confirm-delete"|"new", "dir": "<browse dir>", "pending": "<file name or path>"}`; each response carries it back.
- Themes dir: `config.ThemesDir()` (the plugin's environment keeps `HOME` and `XDG_CONFIG_HOME`).
- Screens:
  1. **installed** (the `open` event). `themefile.Load(themesDir)` gives items for valid themes (`id` = `<Name>.toml`, `label` = Label, `detail` = `<file> bg #… fg #… accent #…`) and for each problem (tone `critical`, `label` = the quoted file name, `detail` = the error text from `Problem`). Actions: `b` Browse (id `browse`), `n` New (id `new`), `d` Delete (id `delete`; only valid on a valid theme item, otherwise reply with the same screen plus a critical message `Select a theme file first`). Empty list shows `No theme files yet`.
  2. **browse**: starts at `os.UserHomeDir()`. Items: `..` (when not at `/`), then directories (detail `folder`), then files ending `.toml` (detail the size), sorted, at most 200 (subtitle `showing first 200` when truncated). Entries are read with `os.ReadDir` and non-regular files are skipped. Enter (default action `open`): a directory navigates, a file goes to **confirm-import**. Action `i` (id `import`) does the same for files. A read failure shows a critical message and stays on the same directory.
  3. **confirm-import**: reads the file with `io.LimitReader(…, themefile.MaxFileBytes+1)`, then `themefile.Parse(stem, data)`. On error it shows a `view` with a `text` block with the (sanitized) error and only a `back` action (`b`). On success it shows a `text` block with the label, colors and the target path. Actions: `y` Import (id `import`, default) and `n` Back. Import writes `themefile.Marshal(spec)` (canonical content; the source file is never copied verbatim) with a shared helper `writeNew(dir, name string, data []byte) error`: `os.MkdirAll(dir, 0o755)`, write a temp file `.new-*.tmp` in `dir`, `os.Link(tmp, filepath.Join(dir, name))`, then `os.Remove(tmp)`. `os.Link` fails atomically if the target exists, which gives the message `<name> already exists; delete it first` (tone critical) and never overwrites. Success returns to **installed** with the message `Imported <label>`, tone `positive`.
  4. **new**: a form with text fields `name` (max 40, placeholder `ocean`), `label` (40), `background`, `foreground`, `accent` (placeholder `#rrggbb`) and optional `muted`, `selection`, `surface`, `unread`; actions `save` (default, "Save") and `cancel` ("Cancel"). `save` builds a `Spec`, `themefile.Marshal`s it, round-trips through `themefile.Parse(name, data)` to validate, and writes with the same non-overwriting atomic write. A validation error returns the same form with every submitted value preserved and a critical message carrying the error text (which never contains the offending value). `cancel` returns to **installed**.
  5. **confirm-delete**: shows the file name, with `y` Delete (default) and `n` Back. The plugin validates the item id against `^[a-z0-9][a-z0-9-]{0,39}\.toml$` before touching the disk and removes only `filepath.Join(themesDir, id)`, so path traversal is impossible even if TideMail is bypassed.
- `.gitignore`: add `examples/plugins/theme-manager/tidemail-plugin-theme-manager` beside the existing `examples/plugins/example/tidemail-plugin-example` line (~line 31).
- Add `examples/themes/ocean.toml`, a valid sample (`label = "Ocean"`, `background = "#0b1d2a"`, `foreground = "#d7e3ee"`, `accent = "#4fb3d9"`), used by a `themefile` test.

### 8. Documentation (same change, per AGENTS.md)
- New `docs/plugins/ui.md`:
  - the two capabilities;
  - the screen schema above, with the JSON example (use it verbatim in a test, below);
  - the limits table inside a `<!-- drift:screen-limits -->` block, formatted like `views.md`'s `view-limits`;
  - key rules (reserved `h j k l q`, no keys on forms), the stateless open/action loop with opaque state, and that Esc closes with no call;
  - the `ui.terminal` rules: `terminal_command`, no arguments, terminal env, no filtering or masking of its output, no secrets passed.
  Link it from `docs/plugins/README.md`'s table.
- `docs/plugins/manifest.md`: update the `<!-- drift:capabilities -->` block to the sorted set `plugin.test`, `report.run`, `ui.screen`, `ui.terminal`; add bullets under `capabilities`; document `terminal_command` and the mutual-exclusion rule. The manifest example block gets a commented `# terminal_command = "…"  # required with capability "ui.terminal"` line, since the example must still parse and `report.run` and `ui.*` cannot be combined. If `TestDocsManifestExampleParses` objects, adapt only the doc text.
- `docs/plugins/protocol.md`: append `ui.screen` as the last line of the `<!-- drift:methods -->` block and of the `want` list in `TestDocsMethods` (`docs_test.go:100`); add a table row and a `### ui.screen` section.
- `docs/plugins/README.md`, `compatibility.md` ("Not supported": replace "custom plugin panes, screens, or HTML UI" with "arbitrary drawing; screens are declarative only"), `security.md` (the "No actions" bullet now says a user key press may cause a plugin call and plugin output never triggers TideMail actions; add the `ui.terminal` caveats). Edit the README line "A plugin cannot … add UI, choose colors" to match.
- `docs/themes.md`: new "Your own themes" section: folder path, file name rules, TOML format with every key, limits (4096 bytes, 256 files), the `user/<name>` config value, "Custom" group after `match-omarchy`, contrast and alert-color correction, rescan on picker/Settings open, the stderr startup warning, the Theme Manager plugin, and the rule that other tools can write these files.
- `README.md` (the "51 built-in themes" paragraph and the plugins bullet), `docs/guide.md` (theme and Plugins sections), `STATUS.md`, `CHANGELOG.md` (Unreleased), `docs/architecture.md` (`internal/plugin` row: mention screens and terminal; add an `internal/themefile` row). Update the in-app help and `keybindings.csv` for the plugin-list Enter hint: find them with `grep -rn "run report" internal/ui/help.go keybindings.csv README.md docs/guide.md` and add the "open" wording beside each hit.

## Critical files & anchors
- `internal/plugin/report.go` (`RunReport`, `runReportRound`) and `internal/plugin/view.go` (`ParseView`, `viewText`): the round-trip with opaque state and the validation patterns that `screen.go` copies and reuses.
- `internal/ui/plugin_cleanup.go:246` (`handlePluginListKey`), `plugins.go:497/575/629`: where Enter, key dispatch, overlay render and hints are wired.
- `internal/ui/plugin_settings.go` (`handlePluginSettingsKey`, `pluginSettingsContent`): the in-repo pattern for a focusable plugin form with `textinput`, chrome and footer pairs.
- `internal/ui/terminal.go:56` and `theme_omarchy.go`: the terminal-escape sink that mandates strict color validation, and the palette-to-`Theme` mapping to reuse.
- `internal/ui/simple_contacts.go:419-455`: the only existing `tea.ExecProcess` hand-over and its stdio comment.

## Verification
Work in the repo root. Build to a temp path; never touch the installed binary (AGENTS.md): `go build -o /tmp/tm-dev .`.

1. **Loader** (`go test ./internal/themefile/ ./internal/config/ ./internal/ui/ -run 'Theme|Settings|Terminal|Picker|Omarchy'`). Add:
   - `internal/themefile/themefile_test.go`, table tests. Valid minimal and full files parse with lower-cased colors, and `Marshal` then `Parse` round-trips. Each of these fails and the error text does not contain the offending value:
     - background `"red\x07\x1b]52;c;AAAA\x07"`;
     - accent `"#12345g"`;
     - accent `"#aabbcc\n"`;
     - `#fff`;
     - an unknown key;
     - a missing `foreground`;
     - a 4097-byte file;
     - invalid UTF-8;
     - stems `Ocean`, `../x`, `-x`, and a 41-character stem;
     - a label with `\x1b[31m`, with U+202E, blank, or 41 runes.
     
     A 40-rune label passes. `Load` tests in a temp dir:
     - a missing dir gives `nil, nil`;
     - files load in name order;
     - `.hidden.toml`, `README.md` and `x.TOML` are ignored with no `Problem`;
     - a directory named `d.toml` and a FIFO (`syscall.Mkfifo`) named `f.toml` each give a `not a regular file` `Problem`, and `Load` returns without blocking;
     - a symlink to a valid file loads;
     - 257 files give 256 specs plus one `more than 256` `Problem`;
     - a bad file does not stop the good ones;
     - a file name containing `\x1b` appears escaped (`%q`) in `Problem.Error()`.
   - Parse `examples/themes/ocean.toml`.
   - `internal/ui/theme_custom_test.go`:
     - after `SetCustomThemes`, `ThemeByName("user/ocean")` gives idx `omarchyIndex+1` and `PickableThemes()` ends with that theme;
     - `customTheme` of fg `#555555` on bg `#4a4a4a` passes the contrast checks copied from `TestOmarchyThemePassesContrastChecks`, and its `Error` is the fixed alert red for its dark or light class;
     - `TerminalColorSequences("user/ocean", false)` matches `^(\x1b\][0-9]+;#[0-9a-fA-F]{6}\x07)+$`;
     - `Settings`: `Theme: "user/gone"` with no registered themes gives `ApplyTo(cfg).Theme == "user/gone"`, and after one Right key it changes;
     - `rescanCustomThemes` with a theme file written to `XDG_CONFIG_HOME` after startup makes the picker list it.
     
     Call `SetCustomThemes(nil)` in cleanup so the package-level registry cannot leak into other tests.
2. **Protocol** (`go test ./internal/plugin/`). `screen_test.go`:
   - the JSON example from `docs/plugins/ui.md` parses;
   - each rule fails with a field-naming error: both `list` and `form`, neither of `view`/`list`/`form`, 201 items, duplicate item or field id, an action `key` of `k`, a key on a form screen, two defaults, a form without a default, unknown JSON fields, a 64 KiB + 1 state, a `\x1b` in a label, and a select `value` outside its options;
   - `Manager.Screen` against a stub plugin script (reuse the stub-plugin helper in `plugin_test.go`/`report_test.go`; read its first 60 lines) round-trips `state` verbatim (a second call with the returned state echoes it back);
   - a plugin without `ui.screen` gets `ErrPermissionDenied` and no process starts;
   - `Manager.Call(..., "ui.screen", …)` is refused;
   - manifest tests: `ui.screen` plus `report.run` is rejected; `ui.terminal` without `terminal_command`, and `terminal_command` without the capability, are rejected; a non-executable `terminal_command` is a discovery error.
   Add `TestDocsScreens` to `docs_test.go`, modeled on `TestDocsViews`: the `screen-limits` block matches the constants, and the documented example parses. Keep `TestDocsEventsAndCapabilities` and `TestDocsMethods` green with the doc edits.
3. **UI** (`go test ./internal/ui/ -run 'PluginScreen|PluginTerminal|PluginList'`), driving `Model` with `tea.KeyMsg` like `plugin_report_test.go`:
   - Enter on a `ui.screen` plugin opens `overlayPluginScreen`, and the reply message renders the list rows;
   - Down + the default action's Enter sends `{type: "action", item: <second item id>}` and the echoed state;
   - a form screen: typed text, Tab to the action bar, Enter sends `values` with the typed text;
   - Esc closes the overlay and a late reply with a stale `Seq` is ignored;
   - a plugin error on the first open sets an error status and no overlay, and on a later action it keeps the screen with a critical notice;
   - the rendered screen contains no `\x1b` bytes originating from plugin strings (feed a title with an escape that `ParseScreenResponse` would reject, and a label containing a tab, and confirm `sanitizePluginLine` output);
   - Enter on a `ui.terminal` plugin returns a non-nil cmd (`tea.ExecProcess`) and no overlay change. `TerminalCommand`'s `cmd.Stdin == os.Stdin`, `cmd.SysProcAttr == nil`, and `cmd.Env` has no key outside `envAllowlist` plus `TERM` and `COLORTERM`.
4. **Plugin** (`go test ./examples/plugins/theme-manager/`). Table tests on the request handler, with `XDG_CONFIG_HOME=t.TempDir()`:
   - `open` lists two valid files and one invalid one (critical, no echoed content);
   - an import of a valid file writes canonical content to the themes dir, and a second import returns `already exists`;
   - an import of a file with a bad color is refused and writes nothing;
   - a delete with item id `../../x.toml` is refused and nothing outside the themes dir is touched;
   - `new` with a bad color returns the form with values preserved, and with valid values writes the file and returns **installed** with a positive message;
   - browsing never lists a non-regular file.
5. **End to end** (new behavior). `go build -o examples/plugins/theme-manager/tidemail-plugin-theme-manager ./examples/plugins/theme-manager`; `/tmp/tm-dev plugin validate examples/plugins/theme-manager` and `/tmp/tm-dev plugin test examples/plugins/theme-manager` must pass with a `ui.screen` check. Then `export XDG_CONFIG_HOME=$(mktemp -d)`, copy the plugin dir (manifest + binary) to `$XDG_CONFIG_HOME/tidemail/plugins/theme-manager/`, and run `/tmp/tm-dev` in a real terminal:
   1. Open Plugins, select Theme Manager, press Enter. The "Theme files" screen shows "No theme files yet".
   2. `b` browses; navigate to `examples/themes/`, Enter on `ocean.toml` shows the confirm screen, `y` imports. The list now shows Ocean.
   3. Press `T`. A "Custom" group shows Ocean (no restart). Pick it. `config.toml` gains `theme = "user/ocean"`.
   4. `n` creates a theme through the form. Typing `red` in `background` and saving shows an error and keeps the typed values.
   5. `d` deletes it. Open Settings and Save with the deleted theme active, and confirm `theme = "user/ocean"` persists.
   6. Write `bad.toml` (`background = "red"`) to the themes dir and relaunch. stderr shows `warning: theme file "bad.toml": background must be #rrggbb` and TideMail starts normally.
   7. For `ui.terminal`: a stub plugin whose `terminal_command` is a shell script running `read -p "press enter" x`. Enter in the plugin list suspends TideMail, the prompt works, and TideMail redraws afterwards with `<name> closed`.

## Assumptions & contingencies
- Screens are stateless and synchronous: Esc simply closes (the plugin is not told), and one call is in flight at a time per plugin. Streaming or background updates would need a daemon model that plugin API v1 explicitly excludes.
- No live theme preview inside the form (no swatch block exists). A `swatch` block type could be added to `view.go` later. This plan does not add it, since every block type needs drawing code, limits and drift tests.
- Theme files are rescanned when the picker or Settings opens (and once at startup); there is no file watcher. Theme file names are the theme names (no `name` key), which keeps path-like strings out of identifiers. Symlinks to regular files are followed; to refuse them, replace `os.Stat` with `os.Lstat` in `themefile.Load`.
- The `theme-manager` plugin ships as an in-repo example (built with `go build`). Publishing it to the plugin catalog is done in the separate plugins repository and is not part of this change.
- If `TestDocsManifestExampleParses` rejects the commented `terminal_command` line, keep the field documented in its own table row and leave the example block unchanged.
- If a plugin action key collides with a user-remapped navigation binding, navigation wins (documented). If you would rather reserve every non-letter and avoid the collision entirely, drop `key` support and always use the Tab-focused action bar for lists as for forms.

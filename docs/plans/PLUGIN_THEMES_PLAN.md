# Plugin-provided themes

## Context
Ask: let users add their own themes through a plugin. Today plugins cannot choose colors (`docs/plugins/README.md`, `compatibility.md` "Not supported": "plugin-defined colors"), and themes are only `tideui.BuiltinThemes` plus the runtime `match-omarchy` (`internal/ui/themes.go`, `theme_omarchy.go`). End state: a plugin that declares capability `themes.list` supplies themes. TideMail validates them, contrast-corrects them and lists them in the theme picker and Settings. An official-style example plugin, `custom-themes`, lets a user drop `*.toml` palette files into a folder, so adding a theme needs no code. Plugin themes are selected in `config.toml` as `theme = "<plugin-id>/<theme-name>"`.

Design constraints fixed by the code:
- The theme is resolved before plugins are discovered: `main.go` calls `ui.TerminalColorSequences(cfg.Theme, …)` (~line 140) and then `ui.NewModel` → `MergedThemeFromConfig`. So theme plugins must be run during startup, before those two calls.
- Plugin API v1 stays at `api = 1`. A new capability and method are additive (`compatibility.md`).
- `themes.list` carries no mail data, so it needs no permission flag, only the capability, like `report.run`.

## Approach

### 1. Protocol: capability, method, validation (`internal/plugin`)
New file `internal/plugin/themes.go` (no equivalent exists):
```go
const CapabilityThemes = "themes.list"
const MethodThemesList = "themes.list"
const MaxThemesPerPlugin = 64
const themesTimeout = 2 * time.Second

// ThemeSpec is one validated theme. All colors are "#rrggbb" (lower-cased).
type ThemeSpec struct {
	Name       string `json:"name"`       // ^[a-z0-9][a-z0-9-]{0,39}$
	Label      string `json:"label"`      // required, <=40 runes, via presentationText("label", …, 40, true)
	Background string `json:"background"` // required
	Foreground string `json:"foreground"` // required
	Accent     string `json:"accent"`     // required
	Muted      string `json:"muted,omitempty"`
	Selection  string `json:"selection,omitempty"`
	Surface    string `json:"surface,omitempty"`
	Unread     string `json:"unread,omitempty"`
}
type ThemesResult struct{ Themes []ThemeSpec `json:"themes"` }

func (m *Manager) ListThemes(ctx context.Context, pluginID string) ([]ThemeSpec, error)
```
`ListThemes` behavior:
- Unknown plugin returns `ErrUnknownPlugin`. A manifest without `CapabilityThemes` returns `fmt.Errorf("plugin %q: %w: %s is not declared", id, ErrPermissionDenied, CapabilityThemes)` (same shape as `report.go:116-117`), before starting a process.
- It calls `m.callTimeout(ctx, p, MethodThemesList, nil, themesTimeout)`.
- It decodes `resp.Data` into `ThemesResult` and validates the whole set all-or-nothing, as annotations do. Any failure returns an error naming the theme and field, e.g. `plugin "x": theme "ocean": background must be #rrggbb`. Failure conditions:
  - more than `MaxThemesPerPlugin` themes;
  - invalid name;
  - duplicate name;
  - invalid label;
  - a required color missing;
  - any provided color not matching `^#[0-9a-fA-F]{6}$`.
- Colors are lower-cased on success. An empty list is valid.

Wire it into the existing machinery:
- `internal/plugin/settings.go:36`: `knownCapabilities` gains `CapabilityThemes: true`. Update the `validateCapabilities` error text at ~line 128 to list all three capabilities.
- `internal/plugin/manager.go` `Call`: add `|| method == MethodThemesList` to the refused-methods condition, so the generic path cannot bypass the capability check.
- Add `func (m *Manager) AddError(dir string, err error)`, which appends a `DiscoveryError` to `m.errs`. The plugin keeps working; the list shows the reason. Reuse `DiscoveryError`; no new type.
- `internal/cli/plugin.go` `runTest`: after the `message_metadata` block and before the `report.run` block, if `p.Manifest.HasCapability(plugin.CapabilityThemes)`, add a check named `themes.list`. Use the existing `check(...)` closure with `plugin.MethodThemesList`, nil data and a validator that runs the same validation as `ListThemes`. Export the validator as `plugin.ParseThemes(data json.RawMessage) ([]ThemeSpec, error)` and have `ListThemes` call it. Add `Detail: "<n> themes"` if the closure allows it. If it doesn't, skip the detail.
- `Permissions.Names()` is untouched. The plugin list must show the capability: in `internal/ui/plugins.go`, find where the list row or page prints permissions or capabilities (grep `Permissions.Names()`) and append `themes` for plugins that declare `CapabilityThemes`. Read that code first; if capabilities are not shown there today, show nothing extra.

### 2. Startup loading (`internal/ui`, `main.go`)
New file `internal/ui/theme_plugin.go`:
```go
// DiscoverPlugins finds plugins in the config dir (shared by LoadPlugins and main).
func DiscoverPlugins() (mgr *plugin.Manager, dir string, err error)
// LoadPluginThemes runs themes.list on every plugin that declares it and registers the results.
func LoadPluginThemes(mgr *plugin.Manager)
func SetCustomThemes(themes []Theme)   // package var customThemes, written once at startup
func customThemeByName(name string) (Theme, int, bool) // idx = omarchyIndex+1+i
```
- `DiscoverPlugins` is the body of today's `Model.LoadPlugins` (`internal/ui/plugins.go:150`): `config.PluginDir()`, then `plugin.Discover(dir)`. Rewrite `LoadPlugins` as `m.SetPlugins(DiscoverPlugins())`. This keeps the `plugin_catalog.go:234` caller working and adds no behavior change there. The registry is loaded once at startup, so a theme plugin installed from the catalog appears after restart, like all plugin discovery (`manifest.md`). Document that.
- `LoadPluginThemes(mgr)` runs, for each `mgr.Plugins()` with `CapabilityThemes`, in manager order: `specs, err := mgr.ListThemes(context.Background(), id)`. On error it calls `mgr.AddError(p.Dir, fmt.Errorf("themes.list: %w", err))` and skips that plugin. Otherwise it converts each spec with `pluginTheme(p.Manifest, spec)`. It then calls `SetCustomThemes(all)`. Plugins run sequentially; the worst case is 2 s per broken plugin.
- `pluginTheme(m plugin.Manifest, s plugin.ThemeSpec) Theme` reuses `omarchyTheme` (`theme_omarchy.go:39`), because no other mapping from a small palette to `Theme` exists. Steps:
  1. `t := omarchyTheme(omarchy.Palette{Background: s.Background, Foreground: s.Foreground, Accent: s.Accent, Muted: s.Muted, Selection: s.Selection, StatusBg: s.Surface, Ok: s.Unread})`.
  2. Set `t.Name = m.ID + "/" + s.Name`, `t.Family = m.Name`, `t.Variant = s.Label`.
  3. `t = contrastCorrectTheme(t)`, then `t = withAlertColors(t)`, in that order, so success/warning/error are the fixed alert colors like every built-in.
  
  Optional link/quote/match/tag/cursor roles are deliberately not accepted; they stay empty and use the `tideui` accessor fallbacks, as `match-omarchy` does.
- `main.go`: before the `ui.TerminalColorSequences` call (~line 140), add `mgr, pluginDir, pluginErr := ui.DiscoverPlugins(); ui.LoadPluginThemes(mgr)`. Replace the later `m.LoadPlugins()` (~line 167) with `m.SetPlugins(mgr, pluginDir, pluginErr)`. In the `opts.prototypeForms` branch no plugins are used; leave it unchanged. Hoist the discovery above `if opts.prototypeForms` only if needed to share variables; it is harmless there. A nil `mgr` is already handled ("A nil *Manager behaves as a manager with no plugins").

### 3. Registry integration (`internal/ui/themes.go`, `theme_merge.go`)
Custom themes sit after `match-omarchy`, so `omarchyIndex` and every existing built-in index are unchanged and existing tests hold: with no custom themes the lists are identical to today.
- `PickableThemes()` (`themes.go:81`): after appending `omarchyPlaceholderTheme`, `out = append(out, customThemes...)`. Update the doc comment.
- `ThemeByName` (`themes.go:66`): after the built-in loop and before the `BuiltinThemes[0], 0` fallback, `if t, idx, ok := customThemeByName(name); ok { return t, idx }`.
- `MergedBuiltinThemeAtIndex` (`theme_merge.go:56`): before the bounds check, `if idx > omarchyIndex && idx-omarchyIndex-1 < len(customThemes) { return ApplyDisplayOverrides(customThemes[idx-omarchyIndex-1], cfg) }`. `MergedThemeFromConfig` already goes through `ThemeByName`, so it needs no change. `TerminalColorSequences` and `theme_picker.go` go through `ThemeByName`/`PickableThemes`, so they need no change.
- Settings theme cycler and `ApplyTo` already index `PickableThemes()`; no change to those.

### 4. Don't lose a saved plugin theme when its plugin fails to load
`ThemeByName` returns index 0 for an unknown name, and `Settings.ApplyTo` (`settings.go:562`) then rewrites `cfg.Theme` to the first built-in on any Settings save. A plugin timing out once would silently erase `theme = "custom-themes/ocean"`. Fix:
- Add `themeKnown(name string) bool` in `themes.go`: true for a built-in, `match-omarchy` or custom name.
- In `Settings` (`settings.go:~423`) add `themeUnresolved bool` and `themeTouched bool`. `NewSettings` (~line 461) sets `themeUnresolved = !themeKnown(cfg.Theme)`. The theme-cycler Left and Right/Space/Enter cases (~lines 1475–1485) set `s.themeTouched = true`.
- `ApplyTo` (line 562) writes `cfg.Theme` only when `!(s.themeUnresolved && !s.themeTouched)`.
- The `T` picker only writes on an explicit Confirm, so it needs no change.

### 5. The `custom-themes` plugin (`examples/plugins/themes/`)
Files: `main.go`, `main_test.go`, `plugin.toml`. Follow `examples/plugins/example/main.go` for the envelope types and the read-one-request/write-one-response structure.
- `plugin.toml`: `id = "custom-themes"`, `name = "Custom Themes"`, `version = "0.1.0"`, `description = "Add your own themes from TOML files"`, `api = 1`, `command = "tidemail-plugin-themes"`, `capabilities = ["themes.list"]`. No `[permissions]`.
- `main.go` answers `ping` with `{"message":"pong"}` and `themes.list`. Any other method returns `ok:false` with code `unknown_method`. `themes.list` reads every `themes/*.toml` in the working directory (TideMail runs plugins with the plugin dir as cwd, per `manifest.md`), sorted by file name. Each file decodes with `github.com/BurntSushi/toml` (already in `go.mod`) into:
  ```toml
  name = "ocean"        # optional; defaults to the file name without .toml
  label = "Ocean"       # optional; defaults to name
  background = "#0b1d2a"
  foreground = "#d7e3ee"
  accent     = "#4fb3d9"
  # optional: muted, selection, surface, unread
  ```
- A missing `themes/` directory returns `{"themes":[]}`. An unparsable file is skipped, with `custom-themes: <file>: <err>` written to stderr, so one bad file doesn't hide the others. Value validation is TideMail's job, so the plugin passes the strings through.
- `.gitignore`: add `examples/plugins/themes/tidemail-plugin-themes` under the existing example-build-output entry (line ~31).
- Add `examples/plugins/themes/themes/example.toml`, a sample palette, so a fresh build shows one theme.

### 6. Documentation (same change, per AGENTS.md)
- `docs/plugins/manifest.md`: add `themes.list` to the `<!-- drift:capabilities -->` block (the test requires the exact sorted set from `knownCapabilities`) and a bullet under `capabilities`.
- `docs/plugins/protocol.md`: add `themes.list` to the `<!-- drift:methods -->` block. The order is the order in `TestDocsMethods` (`internal/plugin/docs_test.go:100`), so append it last in both. Add a row to the method table and a `### themes.list` section with the request (no `data`), the response shape and the validation rules above.
- `docs/plugins/README.md` and `compatibility.md`: change "cannot … choose colors" to say a plugin can *offer whole themes* through `themes.list` and TideMail validates and contrast-corrects them. Plugin-chosen colors for annotations and tags remain unsupported. Drop "plugin-defined colors" from "Not supported" in favor of "colors for annotations, tags, or any other part of the UI".
- `docs/plugins/security.md`: one paragraph: `themes.list` runs the plugin at every startup with a 2 s timeout, and receives no mail data.
- `docs/themes.md`: new "Themes from plugins" section covering the `<plugin-id>/<name>` config value, picker placement after `match-omarchy`, a family group named after the plugin and the TOML file format of `custom-themes`. Also cover contrast correction and the fixed alert colors, and the restart requirement.
- `docs/guide.md` (Plugins section and the theme text), `README.md` (the "51 built-in themes" paragraph), `STATUS.md` and the `CHANGELOG.md` Unreleased section: one entry each. `keybindings.csv` and the in-app help are unchanged: no new keys or settings. Verify with `grep -n "theme" internal/ui/help.go`, and add a line there only if it lists theme sources.

## Critical files & anchors
- `main.go` (~lines 140 and 167): plugin discovery must precede `TerminalColorSequences`; swap `LoadPlugins` for `SetPlugins`.
- `internal/ui/themes.go` / `theme_merge.go`: `ThemeByName`, `PickableThemes`, `MergedBuiltinThemeAtIndex`, and the `omarchyIndex` virtual-index scheme (custom themes get `omarchyIndex+1+i`).
- `internal/ui/theme_omarchy.go`: `omarchyTheme` and `contrastCorrectTheme` are reused, not copied.
- `internal/plugin/report.go:116` and `settings.go:36`: the capability-gating pattern to copy.
- `internal/plugin/docs_test.go`: drift tests that fail unless the docs blocks are updated in lockstep.

## Verification
Work in the repo root. Build to a temp path; never touch the installed binary (AGENTS.md): `go build -o /tmp/tm-dev .`.
1. `go test ./internal/plugin/ ./internal/cli/ ./examples/... ./internal/ui/ -run 'Theme|Docs|Plugin|Settings|Capab|Omarchy|Picker'`. Add these tests:
   - `internal/plugin/themes_test.go`: a stub plugin script returning two valid themes yields two lower-cased `ThemeSpec`s; each of bad color `#12345`, duplicate name, 65 themes, uppercase name and missing `background` fails with an error naming the theme; a plugin without the capability gets `ErrPermissionDenied` and the process is never started; `Manager.Call` refuses `themes.list`.
   - `internal/ui/theme_plugin_test.go`: after `SetCustomThemes`, `ThemeByName("p/ocean")` returns idx `omarchyIndex+1` and `PickableThemes()` ends with it. `pluginTheme` passes the same contrast assertions as `TestOmarchyThemePassesContrastChecks` (copy its checks) for a deliberately low-contrast palette (fg `#555555` on bg `#4a4a4a`). `Error` equals the alert red for that theme's light or dark class. The `Settings` test: `NewSettings` with `Theme: "gone/x"` then `ApplyTo(cfg)` keeps `cfg.Theme == "gone/x"`, but changes it after one `Right` key.
   - `examples/plugins/themes/main_test.go`: given a temp dir with two valid files and one malformed one, `themes.list` returns the two valid themes in file-name order. The malformed file is skipped; a missing `themes/` directory gives an empty list.
2. End-to-end (new behavior): `go build -o examples/plugins/themes/tidemail-plugin-themes ./examples/plugins/themes`, then `/tmp/tm-dev plugin validate examples/plugins/themes` and `/tmp/tm-dev plugin test examples/plugins/themes` must pass and show a `themes.list` check.
3. In a throwaway config dir (`XDG_CONFIG_HOME=$(mktemp -d)`): copy `examples/plugins/themes/` to `$XDG_CONFIG_HOME/tidemail/plugins/custom-themes/`, put a palette file in its `themes/`, and run `/tmp/tm-dev`. Expect the picker (`T`) to show a "Custom Themes" group after `match-omarchy`, and picking it to recolor the app and write `theme = "custom-themes/<name>"`. Relaunch to confirm it persists. Then `chmod -x` the plugin binary, relaunch, expect the default theme and a reason in **Plugins (experimental)**; open Settings and Save, and confirm `config.toml` still says `theme = "custom-themes/<name>"`.

## Assumptions & contingencies
- Core-owned alternative: a plain `themes/` folder loaded by TideMail itself would be about a third of this work and needs no plugin. The user asked for a plugin, so this plan implements that.
- Custom themes sort after `match-omarchy` and are grouped by plugin name. Changing the sort order would shift indices; deliberately not done.
- Only colors in the nine-field palette are supported in v1; link/quote/match/tag/cursor roles inherit defaults.
- Catalog distribution of `custom-themes` (a release asset plus a `catalog.json` entry) lives in the separate plugins repository and is not part of this change; until then users build it with `go build`.
- If `LoadPluginThemes` startup latency shows up as noticeable with several theme plugins, fall back to a 500 ms `themesTimeout`. Do not add a cache.

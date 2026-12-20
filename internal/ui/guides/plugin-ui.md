# Plugin screens and terminal hand-over

A plugin can give the user an interface in two ways. Both are opt-in
[capabilities](plugin-manifest.md#capabilities-optional) and both keep the plugin
model: a plugin is a short-lived executable, TideMail talks to it with one JSON
request and one JSON response, and nothing a plugin returns is an instruction.

| Capability | The user sees | Who draws it |
| --- | --- | --- |
| `ui.screen` | Lists, forms and structured views with a few actions, in TideMail's own windows and theme. | **TideMail.** The plugin describes the screen; it never draws, chooses colors, widths or glyphs. |
| `ui.terminal` | TideMail steps aside and the plugin's own program runs on the terminal. | **The program.** TideMail cannot filter or limit it. |

> **Plugin permissions are not an operating-system sandbox.** A plugin, and a
> terminal program, runs with the user's own privileges. Screens are safe
> *to display* because TideMail validates and draws them; they do not make a
> malicious executable harmless. Only install plugins you trust
> ([Plugin security and trust](plugin-security.md)).

## Opening a plugin

`enter` on a plugin in the plugin list runs its **default launch**, which is
`report.run`, `ui.screen` or `ui.terminal`:

- A plugin that declares exactly one of them gets it as its default.
- A plugin that declares more than one must name the default in the manifest
  with `default_action`. `o` in the plugin list opens a small menu of all of
  them, default first.
- A plugin that declares none of them behaves exactly as before.

`screen_version` (default `1`) is the screen format the plugin speaks; any
other value rejects the manifest with a clear message. It lets a future TideMail
add screen features without breaking plugins written for version 1.

## The loop

TideMail sends one `ui.screen` request per user step:

```json
{"event": {"type": "open"}}
{"event": {"type": "action", "action": "edit", "item": "ocean"}, "state": {"screen": "library"}}
{"event": {"type": "action", "action": "save", "values": {"label": "Ocean", "dark": true}}, "state": {"screen": "edit"}}
```

- `open` is the first call of a session. It carries no `state`.
- `action` is the user pressing an action. `action` is the id of an action the
  last screen declared (or `page.prev` / `page.next`, which TideMail fires for a
  list that declared a `page`). `item` is the selected row's id for an action
  with `item` scope. `values` holds every field of the form for an action with
  `form` scope: strings for `text`, `select` (the option **id**) and `color`
  fields, booleans for `bool` fields.
- `state` is whatever the previous response put in `state`, byte for byte. It is
  opaque to TideMail, at most 64 KiB, and the only memory a plugin has between
  calls: there is no daemon.
- `context.active_theme` (the configured theme, for example `user/ocean`) is sent
  only to a plugin with the [`theme_preview`](plugin-ui.md#theme-previews) permission.

The response `data` is exactly one of:

```json
{"screen": { ... }, "state": { ... }}
{"close": {"message": {"text": "Saved", "tone": "positive"}}}
```

`close` ends the session (with an optional message in the status line). A
`screen` replaces what is shown, and TideMail keeps the selection on the same
row *id*, not the same row number.

Rules that make this safe:

- **A call runs only because the user pressed a key.** Drawing a screen,
  moving focus, selecting a row or receiving a response never sends anything.
  Esc closes the screen without telling the plugin.
- **One call at a time.** While one is running TideMail shows `working…`, and a
  second action is ignored. Esc cancels the call, kills the plugin's process
  group and closes the screen. Work the plugin already finished is not undone;
  opening the screen again starts from fresh state.
- **Stale answers are ignored.** A reply that arrives after the screen was
  closed, or after a newer call replaced it, is dropped.
- **TideMail only sends ids it was given.** Item, action, option and field ids
  always come from the last screen it accepted.
- The usual runner limits apply: 5 seconds per call, 1 MiB of output, a trimmed
  environment ([Plugin security and trust](plugin-security.md)).

## A list screen

```json
{"screen": {"title": "Theme files", "subtitle": "installed",
  "view": {"title": "Folder", "blocks": [{"type": "text", "text": "Your themes live in ~/.config/tidemail/themes."}]},
  "list": {"label": "Installed themes", "empty": "No theme files yet", "filterable": true,
    "page": {"number": 1, "total": 2},
    "items": [{"id": "ocean", "label": "Ocean", "detail": "bg #0b1d2a accent #4fb3d9", "tone": "neutral"}]},
  "actions": [
    {"id": "edit", "label": "Edit", "default": true},
    {"id": "new", "label": "New", "scope": "screen", "key": "n"},
    {"id": "delete", "label": "Delete", "key": "d", "confirmation": {"title": "Delete theme?", "text": "Remove the selected theme file.", "destructive": true}}
  ],
  "message": {"text": "Loaded 1 theme", "tone": "positive"}},
 "state": {"screen": "library"}}
```

A screen has a `title` (required), an optional `subtitle`, and **at least one**
of `view`, `list` or `form`. A screen cannot have both a list and a form.

| Field | Notes |
| --- | --- |
| `view` | A [structured view](plugin-views.md), drawn above the list or form. It may use the `swatch` block to show colors. |
| `list` | `label`, `empty` (text for no rows), `items`, `filterable`, `page`. |
| `list.items[]` | `id` (1–128 bytes, unique), `label`, optional `detail`, optional `tone`. |
| `list.filterable` | `/` filters the rows **on the current page** locally; no process runs per keystroke. |
| `list.page` | `{"number": 2, "total": 7}`. A list may show at most 200 rows, so longer lists are sent a page at a time. `[` and `]` ask for the previous or next page with the reserved actions `page.prev` and `page.next`. A response with more than 200 rows is an error, so no row is ever silently unreachable. |
| `tone` | `neutral` (default), `positive`, `attention` or `critical`. TideMail picks the color and also marks the row with a text symbol, so a tone never relies on color. |
| `message` | A one-line notice shown above the action bar: `text` and `tone`. |

## A form screen

```json
{"screen": {"title": "Edit Ocean", "form": {"fields": [
   {"id": "label", "label": "Label", "type": "text", "value": "Ocean", "max": 40, "placeholder": "Ocean"},
   {"id": "accent", "label": "Accent", "type": "color", "value": "#4FB3D9"},
   {"id": "muted", "label": "Muted", "type": "color", "optional": true, "value": ""},
   {"id": "dark", "label": "Dark theme", "type": "bool", "value": true},
   {"id": "style", "label": "Style", "type": "select", "value": "bold", "options": [{"id": "soft", "label": "Soft"}, {"id": "bold", "label": "Bold"}]}]},
  "actions": [{"id": "save", "label": "Save", "default": true}, {"id": "preview", "label": "Preview", "preview": true}, {"id": "cancel", "label": "Cancel"}]},
 "preview": {"id": "user/ocean", "label": "Ocean", "palette": {"background": "#0b1d2a", "foreground": "#d7e3ee", "accent": "#4fb3d9"}},
 "state": {"screen": "edit", "item": "ocean"}}
```

A form has 1 to 12 fields. Field `id`s match `^[a-z][a-z0-9_-]{0,31}$` and are
unique.

| `type` | `value` | Other keys |
| --- | --- | --- |
| `text` | a string (default `""`), at most `max` characters | `max` (1–200, default 200), `placeholder` |
| `bool` | `true` or `false` (default `false`) | none |
| `select` | an option **id** (default: the first option) | `options`: 2 to 12 `{id, label}`; option ids match the field-id pattern and are stable, independent of the labels |
| `color` | `#rrggbb` (stored lower-case) | `optional: true` allows `""` ("unset") |

A key that does not belong to a field's type is an error. A `color` field opens
TideMail's own color picker (the same one the tag colors editor uses), so the
user gets sliders, HSL, hex entry and a live swatch; the plugin only ever
receives the resulting `#rrggbb`. `x` clears an optional color.

TideMail keeps the user's typed values when a call fails or returns an error, so
nothing typed is lost. A plugin that rejects a value should answer with the
same form (its `value`s are what TideMail then shows) and a `message`.

## Actions

Up to six per screen:

| Field | Notes |
| --- | --- |
| `id`, `label` | `id` matches the field-id pattern and is unique; `label` is at most 24 characters. |
| `default` | At most one action is the default; `enter` on a list row or form field runs it. A screen with a form **must** have one. It cannot be disabled. |
| `scope` | What the action acts on: `item` (the selected row; the default on a list screen), `form` (all field values; the default on a form screen) or `screen` (neither). `item` needs a list, `form` needs a form. An `item` action is unavailable, with the reason "no item selected", while the list is empty. |
| `enabled`, `disabled_reason` | `enabled: false` needs a `disabled_reason` (at most 80 characters). A disabled action is dimmed and shows its reason instead of running. |
| `confirmation` | `{"title", "text", "destructive"}`. TideMail asks first in its own dialog. A destructive confirmation starts focused on **Cancel**. The dialog is bound to the screen that declared the action and disappears if a new screen arrives. It is a guardrail for people, not a restriction on the plugin. |
| `key` | An optional accelerator: one lower-case letter other than `h j k l q o a s c b r`. Not allowed on a screen with a form. It is shown and active only if it does not collide with the user's current navigation keys. |
| `preview` | Marks an action that may return a [theme preview](plugin-ui.md#theme-previews). |

The action bar is always reachable with `Tab`, so every action works without an
accelerator. Focus order is: filter box (`/`), list or form fields, action bar.
`Esc` closes the confirmation, then the filter, then the screen.

## Theme previews

A plugin with the `theme_preview` permission may answer an action it declared
with `"preview": true` with a `preview` next to its screen:

```json
"preview": {"id": "user/ocean", "label": "Ocean",
            "palette": {"background": "#0b1d2a", "foreground": "#d7e3ee", "accent": "#4fb3d9"}}
```

`palette` takes the same keys and rules as a [theme file](https://github.com/allisonhere/tidemail/blob/main/docs/themes.md#your-own-themes)
(`background`, `foreground`, `accent` required; `muted`, `selection`, `surface`,
`unread` optional; all `#rrggbb`). `id`, when present, is `user/<name>` of a
saved theme.

TideMail opens an **isolated preview** in its own window: a small sample mailbox
drawn with the palette after TideMail's readability floors, and a list of the
colors those floors changed (for example `Foreground #202830 → #8a929a`). The
running theme does not change while it is open, and `Esc` returns to the screen.

**Applying** is a separate step the user takes: `a` in the preview, then a
TideMail confirmation. It works only for a saved theme (`id` set), and only if
the file on disk still gives exactly the colors that were previewed; a draft,
a theme that was deleted, or a file that changed since is refused with the
reason. It sets the configured theme as the theme picker does and never touches
tag colors. A plugin never applies a theme itself. A preview the user did not
ask for, or from a plugin without the permission, is an error.

## Limits

```text
max_state_bytes = 65536
max_depth = 32
max_title = 80
max_items = 200
max_pages = 1000
max_item_id_bytes = 128
max_item_label = 80
max_detail = 120
max_list_label = 40
max_empty = 80
max_fields = 12
max_field_label = 40
max_text_value = 200
max_placeholder = 80
min_options = 2
max_options = 12
max_option_label = 40
max_actions = 6
max_action_label = 24
max_disabled_reason = 80
max_confirm_title = 40
max_confirm_text = 120
max_message = 120
max_preview_label = 40
```

Text is counted in characters (ids in bytes) and must be plain: no control,
format (bidi, zero-width) or escape characters, and valid UTF-8. The whole
response must be one JSON object of at most 1 MiB, nested at most 32 levels,
with no repeated key (compared without regard to case) and no unknown field.
A response that breaks a rule fails the call with an error naming the field,
and the screen that was showing stays.

## Terminal hand-over

A plugin with `ui.terminal` names a program in the manifest:

```toml
capabilities = ["ui.terminal"]
terminal_command = "bin/my-tool"     # relative to the plugin directory
```

`terminal_command` follows the same rules as `command`: a relative path inside
the plugin directory, never looked up on `$PATH`, an existing regular file with
an executable bit, run directly (no shell) with no arguments and the plugin
directory as its working directory. TideMail checks it again at launch.

When the user opens it, TideMail suspends its interface, runs the program on
the real terminal, and redraws when it exits, reporting `<plugin> closed` or the
exit error. Terminal modes, the alternate screen and the terminal colors are
restored. The program handles its own keys, including Ctrl-C.

- **It gets the plugin environment and nothing else**: the variables listed in
  [Plugin security and trust](plugin-security.md) plus `TERM` and `COLORTERM`. No request, no
  settings, no secrets.
- **Approval comes first.** The first time, and whenever the program changes,
  TideMail shows what it is about to run, with a fingerprint (SHA-256) of the
  file, and asks. The approval is stored in `config.toml` bound to that
  fingerprint and can be revoked from the plugin's settings (**Revoke terminal
  access**). A program larger than 256 MiB cannot be approved.
- **TideMail cannot limit it.** The program draws whatever it likes, and runs as
  the user. The approval says "I trust this program", nothing more.

## Writing and testing a screen plugin

Write the plugin as for any [plugin](plugin-getting-started.md): read one request on
stdin, write one response on stdout. A complete, stdlib-only starter is
[`examples/plugins/screen/`](https://github.com/allisonhere/tidemail/tree/main/examples/plugins/screen). `tidemail plugin
validate` checks the manifest rules above, and `tidemail plugin test` opens your
screen, validates every response with the real parser, and can replay events
(`--screen-fixture`); see [Plugin developer tools](plugin-developer-tools.md#screens-and-terminal-programs).
A [JSON Schema](https://github.com/allisonhere/tidemail/blob/main/docs/plugins/schema/ui-screen.schema.json) and
[example responses](https://github.com/allisonhere/tidemail/tree/main/docs/plugins/examples/ui-screen) are published for editors and other
languages.

The first-party **Theme Studio**
([`examples/plugins/theme-studio/`](https://github.com/allisonhere/tidemail/tree/main/examples/plugins/theme-studio)) is a
larger example: a paged, filterable library, a file browser, an editor form with
color fields, confirmations and theme previews. It reads and writes theme files
through TideMail's own hardened store, which is why it lives in this repository.

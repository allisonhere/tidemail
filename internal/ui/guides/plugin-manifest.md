# Plugin manifest (plugin.toml)

Every plugin directory contains a `plugin.toml`. TideMail reads it at startup,
validates it, and skips the plugin (with a reason shown in **Plugins
(experimental)**) if anything is wrong.

## Where plugins live

```text
~/.config/tidemail/plugins/          ($XDG_CONFIG_HOME/tidemail/plugins/)
    example/
        plugin.toml
        tidemail-plugin-example
    smart/
        plugin.toml
        tidemail-plugin-smart
```

- One directory per plugin. The directory name is not the plugin ID; the
  manifest's `id` is.
- A missing `plugins/` directory means no plugins. It is not an error, and
  TideMail then shows no plugin commands at all.
- Directories are read in name order. Hidden entries (`.name`) and plain files
  are ignored. A symlinked plugin directory is followed.
- A broken plugin (missing or invalid manifest, missing or non-executable
  command) is skipped and reported; its siblings still load.
- If two plugins declare the same `id`, **both** are skipped and reported, so
  directory names never decide which code runs.
- Discovery happens once, at startup. Restart TideMail after installing,
  updating, or removing a plugin.

## A complete manifest

Every field TideMail accepts appears below. Only `id`, `name`, `api`, and
`command` are required.

```toml
id = "example"                       # required
name = "Example Plugin"              # required
version = "0.1.0"                    # optional, shown in the plugin list
description = "Tag invoices as billing"  # optional, shown in the picker and plugin page
homepage = "https://example.com/tidemail-plugin"  # optional, https only
api = 1                              # required; the protocol version
command = "tidemail-plugin-example"  # required; relative to the plugin directory
timeout = 60                         # optional; seconds for message.decode/prepare (max 120)
events = ["message.received"]        # optional; automatic events
capabilities = ["plugin.test"]       # optional; extra protocol features

# default_action = "ui.screen"       # which launch capability Enter runs (needed with several)
# screen_version = 1                 # declarative screen format for ui.screen (default 1)
# terminal_command = "bin/tool"      # the program for ui.terminal, relative to this directory

[permissions]                        # all default to false
message_metadata = true
annotations = true
network = false
message_body = false
message_raw = false                  # decrypt/verify received mail (message.decode)
message_compose = false              # sign/encrypt outgoing mail (message.prepare)
contacts_read = false                # look up recipients (contacts.search)
messages_query = false               # read-only queries (report.run)
threads_query = false
annotations_query = false
analytics_read = false
theme_preview = false               # ui.screen: show a candidate theme (preview)

[[settings]]                         # optional; zero or more
key = "strict"
label = "Strict matching"
type = "bool"
default = false
help = "Only tag subjects that start with Invoice."
```

## Fields

### `id` (required)

The stable identifier TideMail stores data under: annotations, settings, and
keychain secrets are all keyed by it. Changing it makes TideMail treat the
plugin as a new one.

- 1 to 64 characters: `a-z`, `0-9`, `_`, `-`, starting with a letter or digit
  (`^[a-z0-9][a-z0-9_-]{0,63}$`).
- It is not a display name; use `name` for that.

### `name` (required)

The display name, shown in the plugin list, the Reclassify picker, and
confirmations. It must not be blank.

### `description` and `homepage` (optional)

`description` is one plain sentence, at most 120 characters, shown next to the
plugin's name in the **Run plugin** picker and on its plugin page. Describe
what it does for the user ("Detect newsletters and unsubscribe options"), not
how. `homepage`, if given, must be an `https://` URL of at most 200
characters.

### `version` (optional)

Your plugin's own version, shown in the plugin list. TideMail does not
interpret it.

### `api` (required)

The plugin protocol version the plugin speaks. This TideMail supports exactly
`api = 1`; any other value rejects the manifest. See
[Plugin API compatibility](plugin-compatibility.md).

### `command` (required)

The executable to run, as a path **relative to the plugin directory**.

- Absolute paths and paths that leave the directory (`..`) are rejected.
- It is never looked up on `$PATH`: `command = "python3"` means
  `<plugin dir>/python3`, not the system Python. To use an interpreter, make
  your script executable with a `#!` line and name the script.
- It must be a regular file with an executable bit. A symlink is fine only if it
  stays inside the plugin directory. (The plugin directory itself may be a
  symlink.)
- It runs directly, never through a shell, with no arguments, and with the
  plugin directory as its working directory.

### `events` (optional)

Automatic events the plugin can receive. API v1 has exactly one:

```text
message.received
```

Any other name, or a name listed twice, rejects the manifest. Declaring an
event only makes the plugin *eligible*: the user must still switch automatic
processing on for it. See [Automatic plugin events](plugin-events.md).

### `capabilities` (optional)

Optional protocol features. API v1 has four:

```text
plugin.test
report.run
ui.screen
ui.terminal
```

- `plugin.test` adds a **Test plugin configuration** row to the plugin's
  settings form. See [Plugin settings](plugin-settings.md#testing-a-configuration).
- `report.run` makes the plugin a report: the user runs it with `enter` in the
  plugin list, and it can ask TideMail read-only queries. It grants no data by
  itself; each query needs its own permission. See [Plugin reports and read-only queries](plugin-queries.md).
- `ui.screen` lets the user open the plugin's declarative screens (lists, forms
  and views that TideMail draws). It grants no data. See [Plugin screens and terminal hand-over](plugin-ui.md).
- `ui.terminal` lets the user hand the terminal to the plugin's own program
  (`terminal_command`), after approving it. See
  [Plugin screens and terminal hand-over](plugin-ui.md#terminal-hand-over).

`report.run`, `ui.screen` and `ui.terminal` are the **launch capabilities**:
they decide what `enter` does on the plugin in the plugin list. A plugin may
declare several.

### `default_action` (optional)

Which launch capability `enter` runs: `report.run`, `ui.screen` or
`ui.terminal`. It is **required** when more than one is declared, must be one of
the declared ones, and is inferred (and may be omitted) when exactly one is. It
is an error without any launch capability. The others stay reachable with `o` in
the plugin list.

### `screen_version` (optional)

The declarative screen format the plugin speaks, an integer. Only valid with
`ui.screen`. The default and the only supported value is `1`; any other value
rejects the manifest ("unsupported screen_version"). It exists so later screen
features do not need a new API version.

### `terminal_command` (required with `ui.terminal`)

The program to run on the terminal, as a path relative to the plugin directory,
with the same rules as [`command`](plugin-manifest.md#command-required): no absolute paths, no
`..`, an existing regular file with an executable bit, a symlink only if it
stays inside the directory. It is an error without `ui.terminal`.

### `[permissions]` (optional)

Twelve booleans, all `false` by default: `message_metadata`, `annotations`,
`network`, `message_body`, `message_raw`, `message_compose`, `contacts_read`, the read-only query permissions
`messages_query`, `threads_query`, `annotations_query`, `analytics_read`, and
`theme_preview` (which needs `ui.screen`; see [Plugin screens and terminal hand-over](plugin-ui.md#theme-previews)). What
each one allows (and what it cannot prevent) is in
[Plugin permissions](plugin-permissions.md).

### `[[settings]]` (optional)

User settings TideMail renders in a generic form: `bool`, `select`, or
`secret`. At most 32. See [Plugin settings](plugin-settings.md).

## Unknown fields

Unknown keys anywhere in the manifest reject it. A typo such as `[permisions]`
or `mesage_metadata` is reported instead of silently leaving a permission
off. There are no fields for colors, keybindings, or commands; screens and
terminal hand-over are described in [Plugin screens and terminal hand-over](plugin-ui.md), and
[Plugin API compatibility](plugin-compatibility.md#not-supported) lists what is not supported.

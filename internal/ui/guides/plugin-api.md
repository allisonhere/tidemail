# TideMail Plugin API v1

> **Status:** experimental. Plugin API v1 is versioned independently of
> TideMail releases. Breaking protocol changes require a new API version (see
> [Plugin API compatibility](plugin-compatibility.md)).

A TideMail plugin is an external executable.

- TideMail starts it directly: no shell, no arguments.
- TideMail writes **one JSON request** to its stdin.
- The plugin writes **one JSON response** to its stdout and exits.

That is the whole integration. There is no Go plugin ABI and no shared
library, so any language that can read stdin and write stdout can implement a
plugin: Go, Rust, Python, Node, a shell script.

A plugin can:

- classify a message from its **metadata** (sender, recipients, subject, date,
  flags; never the body), by hand or automatically for new mail;
- return **annotations**, short `key=value` facts such as `needs_reply=true` or
  `category=billing`, which TideMail stores, shows as tags, and uses for views
  like Needs You;
- declare **settings** (bool, select, secret) that TideMail shows in a generic
  form and hands back on every call;
- run as a **report**: ask TideMail read-only, allowlisted **queries** (message
  and thread lists, stored annotations, aggregate **analytics** such as volume
  and category counts) and return a report the user reads in TideMail, as
  text or as a **structured view** (tiles, sparklines, bars, heatmaps,
  tables) that TideMail draws in the user's theme colors;
- open **screens**: a list or a form (text, bool, select and color fields), an
  optional structured view and a few actions, which TideMail draws in its own
  windows and theme and answers one user step at a time
  ([Plugin screens and terminal hand-over](plugin-ui.md));
- **hand over the terminal** to a program of its own, after the user approves
  that program ([Plugin screens and terminal hand-over](plugin-ui.md#terminal-hand-over)).

A plugin cannot change mail, send mail, trigger TideMail actions on its own,
draw its own interface, choose colors for annotations, tags or any other part of
the UI, or access TideMail's database directly. It reads message
content only if it declares `message_raw` or `message_compose` (for
cryptography plugins; see [Plugin permissions](plugin-permissions.md)). It sees another plugin's annotations only through `query.annotations`, with
permission. Anything a plugin returns other than annotations is only
displayed.

> **Annotations are for machines. Presentation is for people.** A plugin can
> return a short human explanation next to its annotations; TideMail shows it
> in a result card ([Presenting plugin results](plugin-presentation.md)).
>
> **Plugins provide semantics. TideMail controls presentation.**
>
> Return `category=github` or `urgency=high`. Never `color=purple`,
> `style=pill`, or `foreground=#ff0000`: TideMail ignores such keys, and
> themes and user settings decide how tags look.

## Start here

1. [Build your first TideMail plugin](plugin-getting-started.md): build your first plugin in a few
   minutes, from an empty directory to a tag in TideMail's message list.
2. [Plugin developer tools](plugin-developer-tools.md): use TideMail's headless
   `plugin scaffold`, `plugin validate`, and `plugin test` commands.
3. The reference:

| Page | Covers |
| --- | --- |
| [Plugin manifest (plugin.toml)](plugin-manifest.md) | `plugin.toml`: every field, where plugins live, discovery rules |
| [Plugin protocol (API v1)](plugin-protocol.md) | request/response envelopes, methods, metadata fields, errors, stdout/stderr |
| [Plugin permissions](plugin-permissions.md) | what each permission allows, and what it does not |
| [Presenting plugin results](plugin-presentation.md) | explaining results to people: title, facts, reasons; the result card and its fallback |
| [Plugin annotations](plugin-annotations.md) | returning annotations, limits, replace-on-success, conventional keys, reclassification |
| [Automatic plugin events](plugin-events.md) | `message.received`: automatic processing of new mail |
| [Plugin settings](plugin-settings.md) | bool/select/secret settings, storage, secrets, `plugin.test` |
| [Plugin reports and read-only queries](plugin-queries.md) | `report.run`: rounds, read-only queries, fields, scopes, pagination, limits |
| [Plugin analytics queries](plugin-analytics.md) | aggregate statistics: volume, categories, attention, response times, contacts |
| [Structured plugin views](plugin-views.md) | structured report views: tiles, sparklines, bars, heatmaps, tables, swatches, drawn in the user's theme |
| [Plugin screens and terminal hand-over](plugin-ui.md) | `ui.screen` and `ui.terminal`: declarative list and form screens, actions, confirmations, previews, and terminal hand-over |
| [Plugin security and trust](plugin-security.md) | the trust model and every runtime restriction |
| [Distributing plugins: the official catalog](plugin-distribution.md) | the official catalog: release layout, `catalog.json`, and how TideMail installs |
| [Plugin API compatibility](plugin-compatibility.md) | what API v1 promises, and what may change |

Complete, tested examples live in
[`examples/plugins/example/`](https://github.com/allisonhere/tidemail/tree/main/examples/plugins/example) (message
metadata and annotations) and
[`examples/plugins/analytics/`](https://github.com/allisonhere/tidemail/tree/main/examples/plugins/analytics) (a report
built from aggregate analytics).

## How a call flows

Manual run (**Run plugin** in the command palette):

```text
TideMail
   │
   │ safe metadata (JSON request on stdin)
   ▼
plugin executable
   │
   │ JSON response (stdout)
   ▼
protocol validation        api, type, request_id, ok/error, one JSON value, size
   │
   ▼
permission / annotation    message_metadata + annotations declared?
validation                 whole set valid? (all or nothing)
   │
   ▼
annotation storage         replaces this plugin's set for this message
   │
   ▼
TideMail UI                tags in message rows, Needs You, Message annotations
```

Annotations are recommendations. TideMail may apply a local user correction
for the conventional semantic fields; re-running the plugin does not clear
that correction, and the correction is never sent back to the plugin or to a
remote classifier with message metadata. Report plugins can read the current
effective value, marked as the user's, only through `query.classification`
([Plugin reports and read-only queries](plugin-queries.md#queryclassification)).

Automatic run (new mail, when the plugin declares `message.received` and the
user switches it on):

```text
mail sync
   → event queue          per plugin, bounded, deduplicated
   → plugin process       same request, one process per plugin at a time
   → validation           same checks as a manual run
   → annotation storage   same replace-on-success rule
   → live UI update       tags and Needs You refresh as results arrive
```

## Where do plugins live?

In `~/.config/tidemail/plugins/` (more precisely
`$XDG_CONFIG_HOME/tidemail/plugins/`), one directory per plugin, each with a
`plugin.toml` and the executable it names. TideMail looks for plugins at
startup; restart it after installing or updating one. See
[Plugin manifest (plugin.toml)](plugin-manifest.md#where-plugins-live).

## What users see

Users find plugins in the command palette (`:`): **Plugins (experimental)**,
**Run plugin…**, and **Message annotations**. Reports run with `enter` on the
plugin in **Plugins (experimental)**. The user guide describes them:
[Plugins](plugins.md).

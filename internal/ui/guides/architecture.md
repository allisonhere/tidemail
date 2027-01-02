# TideMail architecture

A map of the packages and the main flows between them. For user-facing
behaviour see [TideMail help](index.md); for contribution rules see
[`../CONTRIBUTING.md`](https://github.com/allisonhere/tidemail/blob/main/CONTRIBUTING.md) and [`../AGENTS.md`](https://github.com/allisonhere/tidemail/blob/main/AGENTS.md).

## Packages

| Package | Responsibility |
| --- | --- |
| `.` (`main.go`) | Startup options, config and database loading, running the Bubble Tea program, and post-exit work (flushing pending actions and sends, releasing terminal images, in-app update restart). |
| `internal/ui` | The whole TUI: the `Model`, key handling, panes, overlays, compose, settings, account and contact managers, sync orchestration, and message rendering. |
| `internal/db` | SQLite storage for accounts, messages, attachments, drafts, outbox, contacts, filter rules, and experimental plugin annotations, plus folder reconciliation. |
| `internal/imap` | IMAP client, connection pool, IDLE push, message parsing, and XOAUTH2. |
| `internal/autodiscover` | Looks up mail server settings from RFC 6186 SRV records, known MX providers, and the domain's HTTPS autoconfig file. |
| `internal/smtp` | Message assembly (including attachments) and SMTP/STARTTLS sending with password or XOAUTH2 auth. |
| `mailcore` | Small public Go API over TideMail's IMAP and SMTP internals for the separate Android repository's Go bridge. It exposes connection settings, mailbox/message projections, and the mail operations Android uses; credential storage and UI state stay with Android. |
| `internal/auth` | Google and Microsoft OAuth flows and token refresh. |
| `internal/config` | Config file load/save, account IDs, sending addresses (aliases and `[[account.identity]]` identities: `SendingAddresses`, `ForSender`), and secret storage in the system keyring (`TIDEMAIL_DISABLE_KEYRING` opts out). |
| `internal/attachopen` | Opening one attachment with the default application: the risk assessment (what asks first), the private staging directory, cleanup, and the launcher. |
| `internal/retention` | Policies that move mail out of a folder once it is old: the IMAP age search, the capped batched move under UIDVALIDITY, the preview, and the history. It never deletes. |
| `internal/filter` | Deterministic mail rules: conditions on headers, body, attachments, and tags (matched exactly; IMAP tags by keyword), a field and action registry that validation, the AI prompt and the manual rule form share, and the `#tag` / `!folder` references the prompt resolves. The first matching rule ends the run for a message, except that an `add_tag` rule lets later ones run (`matchRules` in `internal/ui`). |
| `internal/ai` | Summary providers: Claude, OpenAI, Gemini, and Ollama. |
| `internal/plugin` | Experimental plugins: discovers plugins under the config dir, validates `plugin.toml`, runs one JSON request/response per process, enforces the `message_metadata`, `annotations`, and read-only query permissions, validates annotations before handing them to an `AnnotationStore`, and drives report rounds (`report.go`), validating every query (`query.go`) before a `QueryExecutor` runs it. It also validates declarative screens (`screen.go`, `jsoncheck.go`: strict JSON, limits, ids) and builds terminal hand-over commands with a content fingerprint (`terminal.go`). It does not import `internal/db`; `internal/ui/plugins.go` adapts the database and holds the manual UI hooks and the annotation cache, `internal/ui/plugin_screen.go` runs screen sessions (one call per key press, stale replies dropped), `internal/ui/plugin_terminal.go` the approval and launch, and `internal/ui/tags.go` draws annotation tags. See [Plugin development overview](plugin-overview.md) and the [TideMail Plugin API v1](plugin-api.md). |
| `internal/pgpmail` | PGP/MIME and inline-PGP structure for received mail: finds the encrypted or signed part (exact signed bytes included) and decodes it layer by layer through a plugin's `message.decode`. Pure MIME work, no cryptography; the plugin does that. Outgoing PGP/MIME is assembled in `internal/smtp/protection.go` and protected by `mailapp.Protect` before a message is queued. |
| `internal/pluginquery` | Executes plugin report queries against the cache: header columns only, fixed allowlists, keyset pagination, sanitized strings, and aggregate analytics. Also loads synthetic fixture mailboxes for `tidemail plugin test`. |
| `internal/conversation` | Pure conversation model shared by the UI and plugin queries: Message-ID threading, participant parsing, and Waiting on Them. |
| `internal/richmail` | Email image model: source parsing, MIME-part resolution, decode limits, remote-fetch SSRF policy, and cell layout. |
| `internal/termimage` | Terminal graphics: protocol detection, cell geometry, and the Kitty Unicode-placeholder backend. |
| `internal/clipboard` | System clipboard access. |
| `internal/omarchy` | Reads the active Omarchy desktop palette for the matching theme. |
| `internal/appearance` | Reads the desktop light/dark preference (`org.freedesktop.appearance` `color-scheme`) from the freedesktop Settings portal over D-Bus and watches `SettingChanged`, for the `match-system` theme (`internal/ui/theme_system.go`). |
| `internal/themefile` | Custom theme files: strict parsing and canonical writing of `themes/*.toml`, and a descriptor-based store that never follows symlinks or blocks on special files. It does not import `internal/ui`; the UI turns a validated spec into a theme. |
| `internal/update` | Release checks, downloads verified by signature (`signature.go`) and checksum, and system-package detection for in-app updates; packaged builds defer to the package manager. |
| `cmd/editortest`, `cmd/kittytest` | Manual test harnesses for the editor and Kitty graphics. |

Shared UI primitives come from the separate `github.com/allisonhere/tideui`
module. Email-specific rendering stays in TideMail.

## Key flows

### Model and updates

`ui.Model` is a Bubble Tea model passed by value. Long-running work (sync,
sends, fetches, image uploads) runs in `tea.Cmd`s and reports back as messages
defined mostly in `internal/ui/msgs.go`. `Model.Update` wraps the main
`update` switch and attaches any queued terminal-image upload command.

### Sync

`internal/ui/sync.go` drives mailbox refresh through `internal/imap` and writes
results to `internal/db`. `internal/ui/idle.go` and `internal/imap/idle.go`
handle push via IMAP IDLE.

Each sync also reconciles the cache with the server's flags and removals, which
the additive SINCE fetch cannot see. `imap.Client.SyncState` compares the
mailbox's UIDNEXT, EXISTS and (with CONDSTORE) HIGHESTMODSEQ from SELECT with the
token recorded after the last applied sync (`mailboxes.sync_*`,
`db.SyncToken`). An unchanged mailbox costs one SELECT. With CONDSTORE, a changed
one fetches only the arrivals and flag changes, in a single
`FETCH 1:* (UID FLAGS) (CHANGEDSINCE n)`. A removal cannot be named without
QRESYNC, so a message count that arrivals do not explain, a UIDVALIDITY change, a
manual sync, or a due periodic check takes the full `FETCH 1:* (UID FLAGS)`
snapshot and drops cached mail missing from it. The periodic check is every five
minutes without CONDSTORE, where a flag change moves no counter, and every six
hours with it. The token is recorded only after every step applying the state
succeeded, and cleared with the cache.

### Sending

Compose (`internal/ui/compose.go`) hands messages to the outbox
(`internal/ui/outbox.go`, `internal/db/outbox.go`), which supports undo send
and scheduled send before `internal/smtp` delivers them.

The From picker lists each account's `SendingAddresses()`: its aliases, then
its identities. Compose sends with `AccountConfig.ForSender(from)`, which sets
From and, for an identity, its signatures, so `mailapp.PrepareCompose` puts the
right signature at the `⁂` marker before the message is queued; the outbox and
delivery never see signatures. `OutboxMessage` checks a queued sender against
the same `SendingAddresses()`. The account form keeps identities in its own
state (`internal/ui/account_identities.go`) and writes them back on save.

### Android bridge

The separate, private `tidemail-android` repository builds a gomobile AAR from its Go
bridge. That bridge imports `mailcore` from a pinned TideMail revision; it does
not import `internal/*` or ship Android app code in this repository. For a phone's
network, `mailcore`'s list fetches download only what a list row shows (envelope,
flags and the opening of the text, never bodies or attachments), `RefreshMailbox`
downloads nothing for mail the caller already holds, `FetchReadableMessage` leaves
the attachments of a large message on the server until `FetchAttachment` asks for
one, and `mailcore.Pool` keeps one signed-in connection per account for the bridge
to reuse.

### Rendering a message

`internal/ui/message_render.go` picks a renderer: Reddit digest, HTML, or plain
text. For HTML:

1. `normalizeHTMLForRendering` (`html_normalize.go`) removes hidden content,
   tracking pixels, and spacers; converts quoted replies to blockquotes; marks
   newsletter content groups (`email_groups.go`); and flattens layout tables
   while keeping data tables and receipts (`email_tables.go`).
2. When graphics are available, `richmail` builds an image manifest and
   `rich_images.go` plans each image: resolve, decode, and lay out.
3. `html-to-markdown` converts the DOM with TideMail's rules in `format.go`,
   then glamour renders it (`render_markdown.go`).
4. Private-use sentinels are expanded after rendering: image markers become
   Kitty placeholder rows or text placeholders, and group markers become rules.

Rendered bodies and viewport content are cached (`render_cache.go`); cache keys
include the image store's generation.

### Plugins

Plugins are external executables speaking Plugin API v1 (documented for plugin
authors in [TideMail Plugin API v1](plugin-api.md)). Every path from plugin output to
storage runs through `plugin.Manager.runMetadata`:

```text
tea.Cmd (manual Reclassify)        EventManager worker (message.received)
            │                                   │
            └──────────► runMetadata ◄──────────┘
                            │ permission check (message_metadata)
                            │ acquire: 1 process per plugin, 3 overall
                            │ invoke: exec, stdin/stdout JSON, timeout
                            │ decodeResponse: envelope validation
                            │ ParseAnnotations: all-or-nothing
                            ▼
              AnnotationStore.ReplaceAnnotations (one transaction)
                            │
                            ▼
      Update patches the annotation cache → tags, Needs You refresh
```

Reports (`report.run`, `internal/ui/plugin_report.go`) are the only path from
a plugin to more than one message, and they never write:

```text
enter in the plugin list → tea.Cmd → Manager.Report / RunReport
  round n: acquire slot → invoke report.run (state + results) → decode
           ├─ {report}  → formatPluginData → plugin result overlay
           ├─ {view}    → ParseView (semantic blocks only) → pluginViewLines
           │              (theme + tag colors, plugin_view.go) → overlay
           └─ {queries} → ParseQuery + QueryPermission for every query
                          (fail closed: a bad query runs nothing)
                        → pluginquery.Executor: db.ListHeaders (header
                          columns only), conversation.BuildThreads,
                          attention.FromDB, analytics → sanitized JSON
                        → round n+1   (≤ 8 rounds, 8 queries, 30 s)
```

### Effective classification

Plugin annotations and local user corrections are separate stores. The
canonical interpretation is in `internal/attention/effective.go`; it resolves
the four supported semantic fields with user overrides taking precedence.
Needs You's SQL applies the same precedence for filtering and ranking, while
the UI uses the effective result for tags and explanations. Corrections are
keyed by the cached message row ID, cascade when that message is deleted, and
remain when plugin annotations are refreshed, cleared, or uninstalled. They
are local-only and are never sent to plugins with message metadata or to
remote classification services. Report plugins with `annotations_query` and
`analytics_read` can read the current effective value, with `source: user`,
through `query.classification`; `analytics.categories` counts effective
categories.

### Reclassify

`internal/ui/plugin_bulk.go` turns one palette action into a run over the
current message, the selection, or the current view's loaded rows
(`viewTargets`: `filteredMessages`, so virtual views use what they show, and
nothing is fetched from the server). The plugin is chosen once. One message
goes through the single-run path; several go through a queue that runs one
`runPluginCmd` at a time on a per-run context, so the manager's slot limits
apply and Cancel or quit kills the message in flight. `runPluginCmd` loads the
message's annotations before the call and after a successful store, and
`annotationSetChanged` compares the plugin's normalized `key=value` sets
(order, case, and confidence ignored) to count changed and unchanged
messages. Whole-view runs always confirm; selections confirm at 10. Manual
runs never touch `EventManager` state.

### Annotation tags

`internal/ui/tags.go` is the only tag renderer. `annotationTags` derives up to
three semantic tags (reply, urgent, important, category) from the cache using
the same value lists as Needs You; `layoutTags` fits them into at most half of
the subject's room, stepping from wide labels to glyphs to unpadded text and
then dropping tags; `renderMessageRow` draws colored tags as self-styled
segments so the row background survives. `display.tag_ends` picks the pill
ends (square padding, rounded Nerd Font caps drawn in the pill color, or
none); layout counts their width. Colors resolve per semantic key
(`reply`, `urgent`, `important`, `category`, `category.<name>`): the user's
`display.tag_colors` override (grayed on monochrome themes, then fitted to the row it is drawn on by `fitTagColor`), then
the theme's value (`themeTagPalettes`, or
one derived from the theme's colors), then TideMail's fallback; invalid values
are skipped. No plugin text is ever used as a style.

### Plugin annotations

A manual plugin run (`internal/ui/plugins.go`) calls
`plugin.Manager.MessageMetadata` inside a `tea.Cmd`. The manager checks
permissions, validates the whole annotation set, and only then asks the
database adapter to replace the plugin's annotations on the message in one
transaction. The command reloads that one message's annotations and returns
them to `Update`, which patches the model's cache. Message list loads batch
annotations for all loaded messages in the same command, so rows render tags
from the cache and never query SQLite.

Cleanup (`internal/ui/plugin_cleanup.go`) follows the same pattern. The plugin
list and annotations overlay hold a typed pending action (one plugin on one
message, all plugins on one message, or one plugin everywhere) behind a single
confirmation overlay. The delete runs in a `tea.Cmd` that also reloads the
per-plugin counts (one `GROUP BY` query), and `Update` patches only the
affected cache entries. Counts are loaded when the plugin list opens and after
annotation writes, never while rendering.

### Plugin events

`plugin.EventManager` delivers `message.received` automatically. It starts one
worker per plugin that declares the event (so one process per plugin), shares a
semaphore that caps processes globally, and keeps bounded, de-duplicated
per-plugin queues with a sliding-window rate limit and a pause after repeated
failures. Each run goes through `Manager.messageEvent`, which shares
`runMetadata` (permissions, parsing, validation, storage) with manual runs.
Finished runs arrive on a channel that `internal/ui/plugin_events.go` reads
with a re-armed `tea.Cmd`, so the model only changes inside `Update`. The UI
enqueues work from `MailboxSyncedMsg.NewMessages`, which sync fills with
stored row IDs, and skips syncs marked `Cold` (first sync or cache rebuild).
Rendering reads a cached status snapshot.

### Expandable conversation rows

`conversation.BuildThreads` remains the shared header-based grouping engine.
`ui.rebuildMessageThreads` keeps each conversation's members oldest first, so the
parent is always the oldest message (newest first with `conversation_newest_parent`), and ranks the conversations using the active
message ordering (each by its first-ranked member);
`messageRows` references each visible real email by thread/member index. Member
zero is the parent; expanded children omit it. Session-local `expandedMessages`
tracks member database IDs rather than unstable union-find root keys. Expansion
resets when the folder/search context changes or grouping is disabled.

`currentRowMessage` resolves visible rows; `currentRowMessages` and ordinary
unselected action targets return only that email. Collapsed `x` explicitly obtains
conversation members through `currentParentThread` and submits one mailbox-batched
`acceptReadChanges` request; expanded `x` toggles only its email. Mark-read captures
the next visible message ID before any reordering. Read reconciliation uses
`indexOfMessageSelection` to preserve collapsed conversation selection without
revealing children; expanded selection stays ID-based. `MessagesLoadedMsg.ReadReload`
carries this read-specific selection policy through the asynchronous SQL reload.
Passive selection restoration still reveals a surviving hidden member when needed. The reader always uses
`setViewportMessage`; expansion does not rebuild the selected message's reader or
clear body/viewport caches. Unread Only remains message-level in milestone 1.

### Needs You

`internal/db/attention.go` holds the qualification rules (conventional
annotation values shared with the UI's tags), `ListNeedsYou` and
`CountNeedsYou` (one query each, `EXISTS` per signal, ranked by an internal
attention score), and dismissals in `message_attention_overrides`.
`internal/ui/needs_you.go` adds the sidebar entry, loads the view like Unified
Inbox (annotations batched in the same command), caches the count, and
refreshes both after syncs, annotation writes and cleanups, and dismissals.
Qualification never refers to a specific plugin.

### Waiting on Them

`internal/ui/waiting.go` computes the view in a background command:
`db.ListWaitingCandidates` loads header-only rows from every folder except
Trash, Junk, and Drafts; the existing `buildMessageThreads` groups them by
Message-ID, In-Reply-To, and References (no subject matching); and a thread
qualifies when its newest meaningful message (not a draft, not from a robot) is
from one of the user's configured addresses (each account's login and From,
plus its aliases and identities) and went to someone else, and was
sent at or after the `waiting_since` setting (`db.WaitingSince`), which a fresh
database sets to its creation time so first-sync Sent history never starts a
wait; a database that already had messages leaves it unset. Refreshes
are coalesced (one computation at a time, one queued) and run after every sync,
at startup and account changes, after archive/delete/move, and after Stop or
Resume; a successful send triggers a sync of that account's Sent folder, so
the stored copy starts the wait. "Stop waiting" is stored in
`waiting_dismissals` keyed by the Message-ID of the message that started the
current wait (`db.WaitingKey`), which scopes it to one waiting cycle. It uses
no annotations or plugins.

### Snooze

`internal/db/snooze.go` stores snoozes (`snoozes`: target type, target key,
absolute wake time). Message snoozes are keyed by `db.MessageKey` (normalized
Message-ID, else row ID, so every folder copy shares one key and moves keep
it); waiting-conversation snoozes are keyed by the waiting cycle's key, so a
reply or a new message of the user's ends them (Waiting's refresh deletes
those). A snooze is active while its row exists: Needs You's query excludes
snoozed message keys, and Waiting's computation skips snoozed cycles.
`internal/ui/snooze_timer.go` keeps one cancellable wait for the nearest wake
time; when it fires, or at startup, due rows are deleted, the cache reloads,
the attention views re-evaluate, and the next wait is scheduled. A clock seam
lets tests control time. Threaded rows in the virtual views keep the views'
own order (`keepListOrder`).

### Plugin settings

Manifests may declare `[[settings]]` (bool, select, secret) and
`capabilities` (`plugin.test`), validated in `internal/plugin/settings.go`.
`internal/ui/plugin_settings.go` renders a generic form, stores non-secret
values in `config.toml` (`[plugins.<id>.settings]`) and secrets in the keychain
(`config.StorePluginSecret`, keyed by plugin ID and setting key). The manager
reads both through a `plugin.SettingsSource`: each request carries the
plugin's own resolved settings, and its secrets are set only in that plugin's
process environment and masked out of its output. Plugins such as TideMail
Smart, which may call external services, live outside this repository.

### Plugin runtime observability

`internal/plugin/events.go` keeps automatic-event state in memory: enabled,
queued, running, dropped, consecutive failures, paused, last error, and the
last run/success/failure timestamps. `internal/ui/plugin_events.go` copies a
locked snapshot into the Bubble Tea model and renders only sanitized plugin ID
and error text. No message metadata, credentials, or plugin environment is
included in this status. Manual runs remain independent of automatic-event
failure counts and pause state.

### Plugin screens and terminal hand-over

`internal/plugin/screen.go` validates a `ui.screen` response (strict JSON from
`jsoncheck.go`: UTF-8, depth, repeated keys; every limit and id rule) and
`Manager.Screen` runs one call per event. `internal/ui/plugin_screen.go` owns the
session: one call per key press, a request id so a stale reply is dropped, `Esc`
cancels a call in flight, and an action is checked against the last accepted
screen before it is sent. `plugin_screen_render.go` draws lists, forms and views
in the user's theme, and a color field reuses the tag-color picker
(`color_picker.go`). A plugin with the `theme_preview` permission may ask for an
isolated preview (`theme_preview.go`); applying a theme is a separate,
confirmed host action. `ui.terminal` programs are started by
`Manager.TerminalCommand` through `tea.ExecProcess`, after an approval bound to a
SHA-256 of the executable (`terminal.go`, `plugin_terminal.go`).

### Custom themes

`internal/themefile` parses and writes `themes/*.toml` and reads the folder
through a pinned directory descriptor (no symlinks followed, no clobbering,
identity-checked replace and delete). `internal/ui/theme_custom.go` publishes the
validated palettes as an atomic registry snapshot; they are named `user/<stem>`,
built with the same contrast correction as `match-omarchy`, and selected by
name rather than index. The folder is rescanned when the theme picker or
Settings opens. Theme Studio (`examples/plugins/theme-studio`) is a plugin that
edits these files through the same store.

### Terminal images

`rich_images.go` owns the image store. Moving the cursor only records which
images are visible. Encoding and upload happen in a debounced background
command, and uploaded images stay resident in the terminal under an LRU budget.
Cell geometry is re-read on every resize. Remote images require per-message
consent (`i`) and are fetched through `richmail`'s SSRF-checked client.

### IMAP mail tags

`internal/mailtag` owns keyword validation, status-keyword exclusions, and
Thunderbird's default labels. Message membership remains in `messages.flags`;
`mail_tags` stores account-specific display names and colors. A one-time backfill
registers keywords already present in the cache without changing their membership.

The state reconciliation (full snapshot, or CONDSTORE changes) updates keywords even on old mail
outside the incremental body fetch. `internal/imap.SetKeyword` checks UIDVALIDITY
and permanent flags, changes one keyword with additive or removal STORE, and
fetches the confirmed result. The UI holds the account session lock through the
cache update. It never queues offline changes or replaces the whole flag set.

The quick tag list (`#`, `internal/ui/tag_picker.go`) matches tags by name across
accounts. `tag_save.go` saves a choice with one `SetKeywords` call per folder,
accounts in parallel. Changes to one account run in the order they were made, and a
pending archive, move or delete does not commit while a tag is being saved on one
of its messages. Quitting finishes tag saves first. `mail_tags.uses` (halved every
30 days) and `last_used` order the list; they are recorded when the tag is chosen.

The `e` editor includes server tags in the existing Category choices. Selecting
a default compatible category writes its IMAP keyword before saving the local
correction. Space changes only that keyword, preserving other assignments.
Discovered custom tags can be added or removed without changing the category.
Both use the existing row renderer. Search joins cached flag membership to
account-specific definitions, including a normalized name for case-insensitive
Unicode prefixes. Search versions reject results captured before a tag edit;
message-list refreshes reload flags after local edits to avoid restoring stale
assignments. AI annotations and classification overrides remain independent.

### Draft persistence and incremental bodies

Compose saves carry a session identity and revision. The UI permits one save in
flight, then persists the latest edited snapshot using the acknowledged row ID.
Close, discard, and send wait for that acknowledgment; stale responses cannot
modify another compose session. A failed save retains editable content.

Incremental body fetches use bounded pages, exclude cached/tombstoned UIDs, and
retain the sync watermark until continuation finishes. UID search also includes
unknown identifiers above the cached history floor to recover old-dated moves.
Remote moves evict source cache rows without deletion tombstones; destination
sync obtains the new mailbox-scoped UID.
On Gmail, a confirmed delete also calls `EvictMessageCopies`, which removes the
message's cached copies in the account's other folders (All Mail, Sent Mail,
labels) by Message-ID, without tombstones; the UI hides those copies while the
delete is pending. Messages without a Message-ID are left to folder sync.

OAuth caches use per-account context-aware refresh gates; the provider mutex never
spans refresh HTTP requests. Forgotten state invalidates outstanding results.
Grammar requests carry a cancel function and request identity distinct from draft
persistence state. Only the active compose request can apply a grammar response.

`DeleteMessage` uses one transaction for lookup, tombstone insertion, attachment
and FTS removal, and message deletion. `SetNeedsYouDismissedBatch` atomically
applies dismissal/restoration batches; the UI targets the selected email. The UI permits one dismissal write in
flight and retains undo history until restoration is acknowledged successfully.

Account deletion removes the account's FTS rows before cascading cached-message
deletion, within one transaction. SQLite DSNs apply foreign-key enforcement,
`busy_timeout(5000)`, and WAL to each physical connection, including replacements
after `driver.ErrBadConn`. Filesystem paths are escaped as SQLite file URIs
with an empty authority (`file:///C:/...` on Windows), so a drive letter is
never read as a host; existing SQLite file URIs and in-memory databases remain
supported.

OAuth transport gates run before IMAP/SMTP plaintext dialing and token refresh.
SMTP XOAUTH2 also rejects `ServerInfo.TLS == false` before constructing the bearer
response. Implicit TLS on port 465 remains independent of the STARTTLS setting.

## Pending read/unread changes

Read/unread requests show an animated Braille indicator (four frames per
second; `~` in plain or icon-disabled display) and lock the affected messages
against further read/unread changes. Unread-to-read `x` actions advance the
cursor immediately to the next visible email or collapsed conversation. Other
messages remain available while the server operation is pending.

Messages retain their local read state, unread count, and sorting classification
until the server confirms. Successful updates are saved locally and the current
view reloads using its existing ordering, preserving the highlighted message by
ID where it remains visible. This includes Unread First ordering and Unread Only
filtering. The exception is a message marked read by opening it: while it stays
open in the focused reader it keeps its unread position, and stays listed under
Unread Only, so the list does not move out from under you. When focus leaves the
reader or another message opens, it moves to its place among the read messages,
and the cursor stays on the same row, which is now the next unread message.
Dialogs opened over the reader, such as a reply, do not end the hold. A conversation's place in the list can change as its members change read state; its parent does not.
Read reconciliation keeps collapsed selections on their conversation without
opening it; expanded selections retain their exact email ID. Intentional `x`
advancement retains its next target through that reconciliation. Passive refreshes
continue to preserve message identity. A pending message's row number can shift
as other completed messages move.

The indicator takes the place of the row's marker until the
server confirms, so the row does not shift; the highlight still marks the
cursor row. A collapsed parent shows pending while any member in the current
result is pending, and refuses another conversation toggle until those operations
finish. Expanded rows show only their own pending state. Failures clear pending and appear in
the existing status/log mechanism without changing that operation's local read
state. Mixed bulk actions apply successful groups and leave failed groups
unchanged. There is no automatic retry or rollback. Other clients and normal
synchronization can still change server state; a timeout may occur after the
server applied a change, which later synchronization reconciles.

Grammar checks can be canceled with Esc while retaining editable compose text.
Ctrl+C or Ctrl+Q during a grammar check cancels it and follows the normal quit flow.
Late grammar results are ignored; pending draft persistence remains protected.
OAuth refreshes run independently per account. A malformed COPY acknowledgment
triggers one fresh-connection source cleanup attempt without repeating COPY;
if cleanup fails, TideMail reports the completed copy and unconfirmed removal.

Message deletion updates its cached message, attachments, search index, and
deletion marker in one transaction. Needs You dismiss/restore targets the
selected email; failures leave the database unchanged. A failed
Ctrl+Z restore keeps undo available for retry after the write finishes.

Removing an account also removes its cached search entries atomically with the
account's local mail cache.

OAuth accounts require **IMAP TLS** and encrypted SMTP, including localhost.
For SMTP port 587, enable **SMTP TLS** (STARTTLS); port 465 uses implicit TLS.
TideMail rejects plaintext OAuth configurations before connecting or refreshing
credentials, and never sends the OAuth bearer response over an unencrypted SMTP
connection.

Message-list focus stays visible after resizing, including after navigating on a
very short terminal. Full-width plain-text mail reserves its left inset before
wrapping, preserving the final character on each line. Legacy MIME-encoded
subjects and address display names are decoded in the message list and reader.

## Message UID safety for integrations

Message UIDs must be greater than zero. The mailcore API rejects UID zero for
fetching, read/star changes, moving, and deleting, rather than treating it as the
newest message. Batch operations reject the entire batch if it contains zero.
Cached body search prefers nonblank plain text and otherwise indexes text
extracted from HTML. HTML fallback includes link labels, excludes link URLs,
scripts/styles and document metadata, and fetches no remote resources. Existing
caches receive a one-time search-index rebuild. CLI `messages read` additionally
returns `text` and `text_source` (`plain`, `html`, `none`), preserving the
original `body_text` and `body_html`.

CLI `messages search` also takes quoted phrases and `*` prefixes, which the
interactive search does not, and `--exact` to match whole words and field values
only (`#tags` still match by prefix).

CLI `messages read` includes reply headers and attachment names, types, sizes,
and whether the contents are cached, without the contents; `--headers` adds the
cached raw header block (up to 64 KiB, possibly absent on older mail).
`messages thread cache:ID` returns metadata for the same header-based
conversation the interface builds, across all cached folders, oldest first and
deduplicated by Message-ID. It requires `messages.metadata` under `--agent`;
full reads, and searches that match body text, require `messages.read`.
`messages list` and `messages search` accept
`--dedupe`, applied before pagination.

Export a chosen message's attachments with
`tidemail messages attachments cache:ID --out DIR --agent --json`. This includes
inline parts and requires the separate `attachments.read` capability, denied by
default; `messages.read` does not grant it. Cached contents are used when
present; missing contents come from IMAP without marking mail read or syncing
the inbox. The IMAP fallback requires a known matching mailbox UIDVALIDITY and
the configured account; sync in the interface first if needed. Safe basenames
and numeric suffixes preserve existing files. JSON lists absolute saved paths
and attachment metadata. Files use mode 0600; a write error may leave earlier
exports saved. See [CLI reference](cli-reference.md#export-attachments).

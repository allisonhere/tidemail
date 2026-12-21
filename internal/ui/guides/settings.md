# Settings

Press `S` to open Settings.

![TideMail Settings open to Display options](images/settings.png)

*Display settings include the theme, layout density, pane corners, icons, and sidebar visibility. Move between sections on the left and edit their options on the right.*

Move with `↑`/`↓` or `j`/`k`, and `Tab` for the next row. A text row, such as
**Browser command** or **Ollama URL**, is only highlighted until you press
`Enter`; then it takes typing. `Enter` keeps what you typed and `Esc` puts the
old value back. Moving to another row (`↑`/`↓`, `Tab`) or `Ctrl+S` also keeps
it. Clicking a text row opens it straight away.

Press `Ctrl+S` or `F2` to save and close. `Esc` in a section goes back to the
section list, and `Esc` or `q` there closes Settings. If you changed anything,
Settings first asks **Discard unsaved changes?**: `y` or `Enter` discards and
closes, `Ctrl+S` saves and closes, and `Esc` or `n` goes back to editing.

Under **Display**, **Pane header bars** controls the title-and-shortcut row above
each pane. When disabled, those rows disappear to make more room for content;
the focused pane's title and shortcuts appear in the bottom status line instead.
Global message search uses a dedicated row above message subjects while active.

**Needs You in sidebar** and **Waiting on Them in sidebar** (both on by default)
hide those two rows when turned off. Only the row goes away: nothing is deleted,
`Z` snooze and dismissals still work, and turning the setting back on restores the
view as it was. If you turn off the view you have open, TideMail returns to the
Unified Inbox.

## Mouse support

Mouse-driven text selection and copying in the reading pane is available with
Focus Line either enabled or disabled. With Mouse support on, left-drag over text
and press **Ctrl+C** (or `y`) to copy it, preserving displayed line breaks. Release keeps
the highlight; another click clears it. Drag above or below the reader to
autoscroll and extend the selection. Keyboard navigation clears the mouse
selection. Clicking or dragging hyperlinks never opens them.

**Mouse support** is off by default, so your terminal's own native
click-drag text selection and copy keep working untouched. Turn it on to use:

- **Click** a sidebar row, a message row, or a pane to focus or select it.
  Reading-pane clicks never open links. Clicking displayed text in a LINKS entry
  selects that entry; other content clicks only position or focus the reader.
  Press `o` or `Enter` to open a deliberately selected entry.
  While message search is active, clicking its search row resumes editing the query.
- **Double-click** a conversation parent to expand/collapse it; a child, single
  message, or draft opens. This matches `Enter`. On a sidebar row it also matches
  `Enter` (expand/collapse, or sync the folder).
- **Scroll wheel** over the sidebar or message list moves the selection three
  rows at a time; over the reading pane it scrolls three rows and clears link
  selection. With **Focus line** on, keyboard reading resumes in the visible text.
  The wheel never changes which pane is focused.
- **Right-click** a row to select it and open a small menu at the pointer with
  just the actions for what you clicked: a folder offers sync, new, rename,
  hide/unhide, and delete, and Trash and Junk add Empty; an account offers new folder, sync all, and manage
  accounts; a message (in the list or the reading pane) offers reply, reply all,
  forward, archive, move, delete, read/unread, and snooze. Click an item to run
  it, or use `j`/`k` (or the arrows) and `Enter`; `Esc` or a click elsewhere
  closes it. The full command palette is still on `:` / `Ctrl+P`.

Dialogs take mouse input too:

- Click a footer hint such as `y/enter sync`, `esc cancel`, or Compose's
  `Alt+M Maximize` to press its key.
  Click a list row to select it; click it again quickly to choose it. The wheel
  moves three rows in most lists, including Go to folder, Move to, Schedule send, Outbox,
  and plugin lists. Help categories are clickable, and the wheel
  scrolls whichever Help pane is under the pointer.
- In Settings, click a section or field to focus it. A text row opens for
  typing on the first click. Toggles flip on the first
  click. Pickers cycle and actions run on a further click. The buttons on the
  Support and About pages (Buy me a coffee, Copy link, Star on GitHub, Support
  Tidemail, Repository, Issues) press on the first click. Account and contact
  form fields, classification fields and choices, and Compose header fields can
  also be selected by clicking. A second click on a schedule calendar day
  chooses it. The Compose body still supports caret placement and drag selection.
- Clicking outside a dialog never closes it or discards work. Use `Esc` or a
  clickable cancel hint. The theme picker's rows still use the keyboard;
  its wheel works.

The bottom **status bar** accepts clicks on action hints such as `? help`,
`S settings`, `U update`, and `ctrl+z undo`. Clicking one presses its displayed
key, including uppercase letters. While editing a search, the status bar shows
search actions. The focused pane's status-bar action hints work the same way. Navigation hints such as `↑/↓ move` and ordinary status text do not
act on clicks.

Turning mouse support on trades away your terminal's native click-drag text
selection while it's enabled.

## Settings by section

- Display: theme, icons, support reminder, tag style and colors, message tags (header row, tag names and colors), Needs You and Waiting on Them sidebar rows, date format, mark-read behavior, focus line, show sender, unread-first ordering, actionable links, reading width, browser command, density, show email headers, desktop notifications, mouse support, and quit confirmation. On Linux, a notification for new mail includes **Mark Read**, **Delete**, and **Read** actions. Mark Read and Delete cover every message when more than one arrives at once; Delete uses the normal six-second undo window. Read opens the first unread message in TideMail. Dismiss the notification to ignore it.

  The Read button or clicking the notification body opens the first unread notified message in the reader,
  clears search and unread-only filters, and follows **Mark read on open**. On
  Hyprland and KDE Plasma 6, TideMail also brings its terminal window forward.
  On KDE Plasma 6, switching from another workspace follows KWin's activation
  policy (by default it switches to the window's desktop). Window activation
  requires a local terminal window that TideMail can identify at startup. On
  KDE Plasma 6 the terminal
  process must own exactly one window: if several windows share that process
  (for example several Konsole windows in its single-process mode), TideMail
  leaves focus unchanged and reports that it could not identify the window.
  TideMail also reports an error unless the window actually becomes active.
  Other desktops still load the message but may require you to switch to
  TideMail yourself. If a composer or dialog is open, it stays intact and the
  message opens after you close it. If the message has moved, TideMail opens
  its current folder; if it is gone, TideMail reports that it is no longer
  available.

  If TideMail reports **Could not raise TideMail** on KDE Plasma 6, the
  `kwin:` detail identifies the cause:

  - `multiple windows for terminal process <pid>`: the terminal process owns
    more than one window (for example Konsole in single-process mode or kitty
    `--single-instance`). Run one window per terminal process (disable
    Konsole single-process mode or drop `--single-instance`) and restart
    TideMail, or accept that TideMail cannot choose between them.
  - `no TideMail terminal window found`: KWin reported no window for
    TideMail's terminal process. Start TideMail from the graphical terminal
    window that should be raised; the window is pinned at startup, so changing
    terminals later needs a restart.
  - `TideMail window is no longer available`: the window pinned at startup was
    closed or replaced. Restart TideMail in the terminal window that should be
    raised.
  - `TideMail window did not come to the front`: KWin did not activate it
    within one second, for example because focus-stealing prevention, window
    rules, or load delayed activation. Check the desktop's focus settings and
    retry.
  - `unexpected focus result ...`: KWin returned an unknown state, which
    usually means its scripting API changed after a KWin/Plasma update and
    TideMail needs an update.
  - Other `kwin:` errors: KWin scripting or the session D-Bus was unavailable
    or returned an error. Check that the Plasma session is running and retry.

  The notification closes by itself once you've dealt with its mail: read it,
  delete it, archive it, or move it to another folder, in TideMail or in another
  mail client (picked up on the next sync). A notification for several messages
  stays until all of them are handled; its Mark Read and Delete then cover only
  the ones still unread. Delete, archive, and move close the notification when
  they're sent to the server, after the undo window. This needs the actionable
  notifications above; the plain `notify-send` fallback can't be closed.

- Editor: compose keys, vim keys, advanced regex search, spell check and its language, send delay, and maximum delivery attempts
- CLI: quit after send or draft, skip the review step, and the default signature for the interactive `tidemail cli` wizard
- Accounts: connection details, From address, aliases and identities, signature, color, and sync interval.
  An account's color accents its own mailbox pane (unread text, the focused
  header, and the border) when that mailbox is selected directly, and tints
  each of its messages in mixed views — Unified Inbox, Needs You, Waiting on
  Them, and Snoozed — so you can still tell accounts apart at a glance when
  browsing across all of them. (The folder a message comes from is shown on
  its row when it is not the Inbox; see "Include in Unified Inbox".)
- Updates: check, install, restart, or copy a manual install command. On a
  packaged install, the package manager owns updates, so this page names the
  package manager and shows its update command instead.
- Changelog: read the release notes bundled with your installed version, newest first, offline. Scroll with `j`/`k` or the arrow keys, page with `PgUp`/`PgDn`, and jump with `g`/`G` (or `Home`/`End`); `Esc` or `←` returns to the sections list
- AI: OpenAI, Claude, Gemini, **Local server**, or **OpenAI-compatible** summary settings. Claude offers `claude-haiku-5-5` (the default: fast and cheap, plenty for summaries and grammar), `claude-sonnet-5-5`, and `claude-opus-5-5`; **Local server** is a model running on your own machine: Ollama, or any server with the OpenAI-compatible API such as llama.cpp's `llama-server` or LM Studio. TideMail asks the server at **Server URL** which models it has and lists them in **Model** (`←`/`→` or space to pick), choosing the one that is loaded if you have not picked one. With the default URL it looks on ports 11434 (Ollama), 8080 (llama.cpp) and 1234 (LM Studio) and fills in the one that answers. If no server answers, or it has no models, **Model** is a text field and you can type a name; a model set as `ollama_model` in `config.toml` is always kept. In `config.toml` the provider is still `ollama`, with `ollama_url` and `ollama_model`; **Test connection** checks the key against the model you picked, and a failed grammar check names the provider's reason in the compose footer
- **OpenAI-compatible** connects to any server with the OpenAI Chat Completions API at a base URL you give: [OpenRouter](https://openrouter.ai), 9Router, LiteLLM, vLLM, LM Studio, llama.cpp, or a company AI gateway. **Preset** fills in the address of a known one (**Custom** keeps your own). **Base URL** usually ends in `/v1`; an address with no path gets `/v1`. A remote server must use `https://`; plain `http://` is allowed only for a server on this computer (`localhost`, `127.0.0.1`), so a key and your mail never cross the network unencrypted. **API key** is optional, since local servers usually want none, and is sent as a `Bearer` token. **Model** is the name the server uses, such as `openai/gpt-4o-mini` on OpenRouter. **Test connection** checks the address, the key and the model; when the model is empty or not on the server it names some of the server's models. In `config.toml` the provider is `openai-compatible`, with `compatible_url` and `compatible_model`; the key goes to the keychain (see [Passwords and API keys](accounts-and-authentication.md))
- Filters: your filters at a glance, the **Run filters on new mail** switch, and buttons to open **Manage filters**, build a filter by hand, or describe one in English (see [Filters](reading-and-organizing-mail.md#filters)); and **Retention**, which moves old mail out of a folder on a schedule, with its own **Run retention policies** switch (see [Retention](reading-and-organizing-mail.md#retention))
- Advanced: logs and feed max body size
- Support: an animated neon café scene with a midnight blue and violet backdrop, cyan buttons, and pink and lilac lights (swaying string lights, a steaming mug, Pac-Man chasing a coffee cup). On the first pass, he catches the coffee near the center of the counter in a slow, expanding neon explosion whose dots fade to white, hops upward, and falls into smaller gravity-driven bounces until he settles. A broom sweeps him off the right edge and the counter stays empty until you reopen the page. Choose the Buy me a coffee or Copy link button with Up/Down and press Enter; Ctrl+C also copies the link, and Esc returns to Settings sections. Beside them (under them in a narrow pane), **Star on GitHub** opens the repository for people who are not able to sponsor: a star is free and helps other people find TideMail
- About: Support Tidemail, repository, and issue links, shown over an animated night-sea scene (stars, moon, a self-drawing TIDEMAIL wordmark, and rolling waves). The animation settles after about 40 seconds
- Plain (VT52) themes keep the original static About and Support pages instead of the animated scenes

Open the command palette with `:` or `Ctrl+P` and choose **Support Tidemail**
to go directly to the same Support page. Browser-launch failures leave the URL
in the status line so it can still be copied. Tidemail does not show donation
prompts during normal email use. A Pac-Man and coffee cup circle the page's
white dotted border only while Support is open.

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

The indicator takes the place of the row's unread or cursor marker until the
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
full reads require `messages.read`. `messages list` and `messages search` accept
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

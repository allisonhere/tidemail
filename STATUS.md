# TideMail Status

TideMail is a keyboard-first TUI email client for the terminal, built in Go with
Bubble Tea. It supports multiple IMAP/SMTP accounts, a unified inbox, AI summaries,
and push or interval sync. See `docs/architecture.md` for the architecture map.

Current release: **v1.15.1**. Changes on `main` since then are listed under
`## Unreleased` in `CHANGELOG.md`.

- **IMAP UID safety**: message fetches and read/star/move/delete actions reject
  UID zero. A batch containing zero fails before modifying any messages.

## Working

- **SMTP User override**: an account can set `smtp_user` (**SMTP User** in the
  account form, under Advanced) to authenticate SMTP as a different login than
  IMAP, falling back to the account's login when blank — for shared mailboxes
  accessed by delegation.

- **SMTP Password override**: an account can set `smtp_password` (**SMTP
  Password** in the account form, under Advanced) to authenticate SMTP with a
  different password than IMAP, falling back to the account password when
  blank. It is stored in the system keychain under its own per-account key,
  removed when the field is cleared or the account is deleted, and not used with
  OAuth.

- **Password commands**: an account can set a **Password cmd** and an **SMTP
  Pass cmd** in the account form (`password_command` and
  `smtp_password_command`) to read its passwords from a password manager
  (`pass show mail/work`, `rbw get`, `op read …`), like msmtp's `passwordeval`.
  The command runs when a connection needs the password (before the TUI
  starts, and with the TUI stepped aside when a save or test in the account
  form needs it, so terminal prompts work), never at config load. A command that runs
  while the TUI owns the terminal has no terminal, and fails fast if it needs
  one. The first line of
  its output is cached in memory for the session, shared by concurrent
  connections, and dropped when the server rejects it. It is never written to
  the keychain or the config file. A failure is reported in the connection
  error, kept for 30 seconds against prompt loops, with no fallback to a stale
  saved password.

- **HTML signature file**: an account can point at an `.html` file used as the
  signature in the HTML part (text signature stays the plain part), with a
  file-browser key (`Alt+F`) in the account form. The file is vetted (HTML only,
  no scripts, frames or forms) when chosen and again at send.

- **Plain text mail**: `Alt+T` in compose sends a message without an HTML part,
  wrapped at 72 columns. An account's **Format** (`mail_format`) is HTML, plain
  text, or match (plain text unless answering HTML). Drafts keep the choice, and
  `tidemail send --format` sets it on the command line.

- **Additional sending addresses**: configure multiple From addresses on one
  account as a comma-separated list, select one in compose, and retain it in
  drafts and queued retries.

- **Sending identities**: an account can have identities, extra From addresses
  with their own text and HTML signatures (each falling back to the account's
  when blank), managed from **Identities** in the account form: add, edit,
  remove with confirmation, and reorder. They are saved with the account as
  `[[account.identity]]`, appear in the compose From picker, are chosen on reply,
  and are left off reply-all Cc. One mailbox, one sync.

- **Expandable conversations, milestone 1**: derived visible rows, oldest-message
  parents (or newest with `conversation_newest_parent`; children oldest to newest; the list ordering only places conversations), independent session expansion (collapsed at first, or open with `conversations_open`), muted sender/subject tree connectors,
  individual-email previews, and existing keyboard/mouse navigation. Ordinary
  actions target one email even on parents; explicit selections stay separate.
  Collapsed `x` toggles the whole conversation; expanded rows toggle individually
  and show individual read state. Mark-read actions advance before reordering;
  reconciliation preserves the next target and collapsed state. Passive selection
  follows database message identity. Unread Only displays only unread
  messages; expansion stays within the current folder or search results.

- **Interactive CLI**: `tidemail cli` command chooser, step-by-step compose/draft
  wizard with Ripple, attachment browser, review, durable sending and undo.
  Automatic prompts respect pipes, JSON, agents, and `--no-interactive`; explicit
  `--interactive` renders through the controlling terminal.
  Settings → CLI adds switches for quitting after a send, skipping review, and the
  default signature (interactive use only).
- **Headless mail CLI**: configured-account sends and drafts, Markdown and
  attachments, cached inbox list/search/read (scoped by account and folder, with
  `mailboxes list` for folder discovery), account and outbox metadata,
  explicit queue processing, and portable agent skills for Codex, Claude, Pi,
  and Hermes. Agent capabilities and invocation approval separate reading,
  drafting, and sending; `TIDEMAIL_AGENT=1` forces those checks for a whole
  session, even with `--agent=false`. See the [CLI reference](docs/cli.md) for queue scheduling,
  JSON output, installation, and current limits.

- **Standard folders**: Gmail's Sent Mail, Drafts, All Mail, Trash, Spam,
  Starred, and Important remain visible under unselectable server containers.
  Explicit folder hiding and section collapse still apply.

- **Multi-account IMAP**: connect, list mailboxes, fetch, move, delete, archive,
  mark read/unread, star. Delete moves remote mail to Trash when one is available,
  with permanent expunge as the fallback. `Alt+D` deletes forever without using Trash
  (confirmation first, then the usual undo window); on Gmail it moves the message to
  Trash and expunges that copy at once, since expunging from a Gmail folder only
  removes a label. Incremental sync via UID SEARCH SINCE,
  with a 100-message inbox first page, a 25-message first page for attachment-heavy
  folders, and 100-message pagination. Resting on a stale non-inbox folder starts
  one cancellable, silent refresh; `Enter` or `s` refreshes it immediately.
  Config, database rows, drafts, queued sends, sessions, OAuth caches, and
  keychain entries share a stable account ID, so renames and duplicate display
  names cannot cross-wire accounts.
- **Server discovery** (`internal/autodiscover`): a Custom account's servers are
  looked up from the email domain: RFC 6186 SRV (implicit-TLS IMAP only), then MX
  mapped to the Gmail/Outlook/Yahoo/iCloud presets, then the domain's own Mozilla
  autoconfig file over HTTPS (no ISPDB). It pre-fills the form only. Changing the
  address clears inferred settings while preserving server values the user edited.
- **Connection model**: a per-account session pool (`internal/imap/pool.go`) keeps one
  reusable connection per account, serializes that account's operations, revalidates
  with NOOP, redials on config change, and reaps after 3 minutes idle. Every UI
  operation goes through `SessionPool.Do`; the two exceptions are the credential-check
  paths in `account_manager.go`, which deliberately dial unpooled because they verify
  configs that may be wrong or unsaved.
- **Push mail**: an IMAP IDLE watcher (`internal/imap/idle.go`) holds its own dedicated
  connection per account — deliberately outside the pool, since IDLE monopolizes a
  connection and would otherwise serialize every other operation behind it.
  `sync_minutes = 0` selects push; a positive value polls on that interval.
  Servers without IDLE fall back to five-minute polling for push accounts, and
  a watcher that stops for good retries once its account's config changes.
  After a laptop suspend, a wall-clock check detects the gap and reconnects
  IDLE and re-arms sync timers immediately rather than waiting on a stale poll.
- **Large-mailbox sync**: sync skips or narrows the per-message flags snapshot by
  comparing UIDNEXT, EXISTS and HIGHESTMODSEQ with the last applied sync
  (`internal/imap/syncstate.go`); a manual sync, a removal, a UIDVALIDITY change
  or a periodic check (5 minutes without CONDSTORE, 6 hours with it) takes the
  full snapshot. QRESYNC `VANISHED` is not used (go-imap lacks it).
- **Cache correctness**: UIDVALIDITY is tracked per mailbox and invalidates the local
  cache when a server renumbers (`internal/db/reconcile.go`), enforced on reads
  (source view, PGP decode, older-mail backfill) as well as writes. Tombstones
  keep deleted mail from resurrecting through date-granular re-fetches. A
  synced message's row, server flags, search entry, and attachments replace
  atomically, so a failure part-way cannot strand it without its attachments.
- **SMTP send**: plain, STARTTLS, and direct TLS (port 465). Auth is app-password over
  PLAIN (LOGIN when the server offers LOGIN and not PLAIN), or XOAUTH2 for OAuth Gmail accounts. Reply/reply-all/forward threading headers; display
  name preserved in `From:`. Delivered mail is appended to the account's discovered
  Sent folder for providers that do not file SMTP submissions themselves; Gmail is
  skipped to avoid duplicate copies.
- **Drafts**: local drafts plus a mirror of server drafts, deduplicated by a partial
  unique index on `(mailbox_id, remote_uid)`. **Draft sync** (`sync_drafts`, on by default)
  uploads each draft to the account's Drafts folder with IMAP `APPEND` (`\Draft`), then
  removes the previous server copy, so edits replace rather than duplicate. Uploads are
  debounced while composing, immediate on close, and retried by a sweep of recently
  changed drafts when the Drafts folder syncs; a draft whose server copy was deleted
  elsewhere is not resurrected. Discard and send remove the server copy. On Gmail the old
  copy is moved to Trash and expunged there, because expunging from a Gmail folder only
  removes a label. PGP sign/encrypt drafts are never uploaded.
- **Folder management**: nested folder tree with collapse; create, rename, and delete real IMAP
  folders from the sidebar (`n`/`r`/`d`, subtree-aware, system folders protected); local hide,
  reorder, Unified Inbox inclusion and walk in/out of parents (`H`, `Shift+J`/`K`, `>`/`<`,
  palette/right-click "Include in Unified Inbox"), and background sync of a folder without including it
  ("Sync in background", no notifications), stored in `mailbox_prefs`. Mixed views
  label each row that is not from an Inbox with its folder's short name.
  Empty Trash/Junk (right-click or palette) counts the folder on the server with
  `UID SEARCH ALL` and, after confirmation (twice from 1,000), deletes exactly those UIDs
  with `STORE \Deleted` + `UID EXPUNGE` in batches, under the counted UIDVALIDITY.
  NIL-delimiter servers use flat literal folder names: top-level creation and reorder remain,
  while nesting and reparenting are unavailable.
- **Three-pane UI**: accounts sidebar, message list, message content. Pane header
  bars can be shown or removed; when removed, the focused title and shortcuts
  move to the status line and each pane gains a content row.
  Global search uses a dedicated row above message subjects. Rows mark messages
  with a file attachment (`@`, or a Nerd Font paperclip). Read mail you have
  answered shows `↪` (`r` without icons); sending a reply sets `\Answered` on the original.
  Threaded view, HTML rendering with inline raster images (Kitty graphics on
  Ghostty/Kitty/Rio, text placeholders elsewhere; remote images blocked until `i`), attachment
  saving, message source view with copy (`Ctrl+O`), open HTML in the browser
  (`Ctrl+B`), labelled actionable links that keep the selected entry visible,
  full-URL copying, labelled `mailto:` actions, contacts manager. HTML LINKS
  exclude source-only resource URLs.
- **Receipt tables**: detect simple item/amount tables without semantic headers,
  preserve merged-cell totals, align amounts, and use labelled records in narrow
  panes. Complex row-spanning tables retain the text fallback.
- **Newsletter cards**: layout cells holding an image, heading, description, or
  button stay together and are separated by a thin rule. Side-by-side cards
  stack in reading order; quoted mail is not grouped.
- **New email layout** (preview, opt-in, Settings → Display): `internal/htmllayout`
  lays out HTML mail with the sender's columns, alignment, buttons, banners and
  readable colors instead of converting it to Markdown. Planned as the 2.0
  default; the command palette switches between the two. Selecting text copies
  across columns, and quoting a reply still uses the Markdown path.
- **Downloads folder**: Settings → General → Downloads folder sets where
  saving attachments (`Ctrl+D`), the log and plugin reports starts. Blank follows
  `XDG_DOWNLOAD_DIR` (the variable, or `user-dirs.dirs`), then `~/Downloads`.
- **Image settings**: Settings → Display → Reading → Images offers Auto/Off,
  terminal capability information, and immediate application on save.
- **foot/WezTerm limitation**: inline images are currently unsupported. foot
  supports Sixel, but TideMail's renderer requires Kitty Unicode placeholders.
  TideMail uses text placeholders automatically; email text and attachment
  saving still work.
- **Undo** for destructive message actions and for sending.
- **Spell check** (opt-in, Settings → Editor): offline English spell check in compose via the
  `tidespell` library. Misspellings are underlined in the body (ripple `StyleKey` hooks), `F7`
  steps through them with suggestions, skip, ignore, and add-to-dictionary (stored in the
  `spell_words` table; Settings → Editor → Personal dictionary lists, adds, and removes them). Quoted and forwarded text is never checked. The word under the caret is
  not underlined while typing; correspondents' names, local parts and domains from the mail cache
  are accepted; suggestions use `tidespell` v0.2.0 scored ranking (edit distance, typing patterns,
  phonetics, frequency tiers).
- **AI**: summaries and grammar across OpenAI, Claude, Gemini, a local server (Ollama, or an
  OpenAI-compatible one such as llama.cpp; Settings lists the server's models), and any
  OpenAI-compatible endpoint by base URL (OpenRouter, 9Router, LiteLLM, vLLM; optional API key
  kept in the keychain per address, HTTPS required off localhost). Mail rules
  are AI-generated once into reviewed JSON, then matched locally and deterministically —
  no per-message AI cost.
- **Maximized compose**: `Alt+M` maximizes/restores the panel across the full terminal; new sessions and reopened drafts start compact.
- **Compose layout**: grows up to 110×48 cells, with matching stored/rendered
  editor geometry. Key-only rounded pills highlight Send in the success color;
  plain themes use bracketed keys. A fixed three-row footer keeps Esc first on
  its last row and shows the sign/encrypt toggles and status on the state line.
- **Compose Find/Replace**: `Ctrl+F` opens live Find; `Ctrl+R` in the bar shows
  replacement controls. Replace All is one undo step; optional regex is exposed
  by Settings → Editor → Advanced regex search. Vim supports `/`, `?`, `n`, `N`.
  The bar sits in the footer; `Alt+Enter` replaces all, `Alt+C` toggles case and
  `Alt+R` regex. Requires Ripple v0.5.0.
- **Keyboard shortcuts**: Settings → Keyboard has keymaps (Standard, Vim style) and rebinds most
  shortcuts (`[keys]` in `config.toml`). `internal/ui/shortcuts_table.go` decides
  which screen each works on; hints, help and the palette follow it.
- **Compose**: optional vim mode (`compose_vim`), backed by the extracted
  [`ripple`](https://github.com/allisonhere/ripple) editor library.
  The body uses upstream word-aware soft wrapping with character fallback for
  long tokens (switchable in Settings → Editor); resizing and maximizing preserve
  message and draft text.
- **Headless OAuth token rotation**: CLI mail commands persist replacement refresh
  tokens to the keychain and report unavailable credential storage.
- **Gmail & Outlook OAuth** (optional): the account form's **Auth** row is a
  `‹ ›` selector (App password ⇄ OAuth) for both providers; the OAuth guidance
  shows only while that cluster is focused. Official builds bundle Google
  Desktop app credentials for automatic browser sign-in, but new Gmail OAuth
  sign-in is switched off while Google's approval of the Gmail scope is pending:
  the Gmail form omits the Auth selector and points to an app password, and
  existing Gmail OAuth accounts are left unchanged. Outlook
  defaults to Thunderbird's shared public client (paste-back flow) or a custom
  `TIDEMAIL_MS_CLIENT_ID` (device-code). XOAUTH2 for IMAP and SMTP; refresh
  token stored in the keychain and rotation-persisted.
- **Thunderbird / IMAP mail tags**: discover server keywords, display default
  Thunderbird labels, map custom names and colors per account, search by keyword
  or name, and manage tags within the Category choices in `e`. `#` opens a quick
  tag list for the current message, a selection across accounts, or a collapsed
  conversation: last used tag first, then most used; it can create tags, reports
  failures, and archives wait for the tags being saved. Compatible category
  selections save to IMAP; Space toggles individual tags and preserves the rest.
  Optional Tag icons use colored tag glyphs with an ASCII fallback. External changes refresh on sync;
  unsupported servers reject edits without claiming success. No profile import,
  offline queue, or automatic AI assignment.
- **Search**: cached full-text with `from:`/`to:`/`cc:`/`subject:` operators (`to:` also
  covers Cc; a complete address matches exactly, not as a substring),
  combinable with free words and `#tags`. A loading state precedes results.
  `Ctrl+G` in message search (press `/`, type a query, then `Ctrl+G`; clicking
  **search servers** in the status bar also works) runs an IMAP text search across
  known selectable folders except Drafts and caches up to 25 matches per folder.
  Each folder has 20 seconds and the whole search two minutes. The status bar shows
  **Searching servers…**, then **Server search** with the number of folders
  unavailable or limited. Search results
  leave the backfill cursor intact. Remembers the last 30 kept searches
  (empty box lists them, `↑`/`↓` filters by what's typed, `Tab` completes,
  `Ctrl+D` forgets one). Typing `#` opens a colored tag list (`↑`/`↓`,
  `Tab`/`Enter` insert, `Esc` closes). Filter rules can test tags, with the same
  list in the filter description box, where `!` also lists folders for the move
  target; tag rules re-run when a plugin stores its result. **Add tag** sets an IMAP
  keyword tag, existing or created from the `#` list, and lets later rules run too. Filters live under
  **Settings → Filters** (with a switch to pause them on arriving mail) and in the
  command palette. A rule can be built by hand in a form, with a live match count
  and no AI, or described in English; `e` edits a rule in the form (replaced in
  place), `E` rewords it with the AI, and `d` deletes only on a second press. Attachments open with the default application on `Alt+O` (private temporary copy, removed on exit; only ordinary documents, images and media open without asking, risky or disguised files need a `y`, and encrypted mail is refused). Retention (second tab in Manage filters, and
  Settings → Filters) moves mail older than N days, weeks or calendar months out of a folder to Trash, Archive or
  a folder, by IMAP internal date via `UID SEARCH BEFORE`, keeping starred and unread
  by default; a policy is previewed (with its exact cutoff day) and confirmed before it runs on its own, runs
  while TideMail is open (at most 500 messages a run), logs every run, and never
  deletes. Unread-only filtering, command palette, desktop
  notifications; on Linux, a new-mail notification offers Mark Read,
  Delete (with the normal undo window), and Read actions. Mark Read and Delete
  cover every message in a batch; dismissing ignores it. Read or clicking the notification
  opens the first unread message in the reader, following Mark read on open; Hyprland
  and KDE Plasma 6 also raise the identified terminal window when the terminal
  process owns exactly one window; KDE follows its activation policy for moving
  across workspaces; ambiguous multi-window terminals and windows that do not
  become active report an error. Open dialogs
  and composers defer navigation until closed. The notification closes once
  all of its mail has been read, deleted, archived, or moved, in TideMail or
  elsewhere; until then its actions cover only the messages still unread.
- **Contacts**: add, edit, and delete; import and export vCards, including a
  whole folder of `.vcf` files in one pass with a skipped-card count and a
  hidden-file toggle in the picker. A plugin with `contacts_read` can serve as
  an external address book, joining local suggestions via `Ctrl+T`.
- **View Logs** (Settings → Advanced): the session's status-bar history,
  full-screen and scrollable. `c` copies it to the clipboard, `s` saves it
  through the same folder-browser picker attachments use; both in
  chronological (oldest-first) order with errors marked. Separate from the
  on-disk `fetch.log` IMAP/IDLE sync diagnostics next to `config.toml`.
- **Omarchy Mono themes**: `omarchy-noir`, `omarchy-graphite` and `omarchy-paper`
  (picker family "Omarchy Mono"). "Monochrome" is a palette capability (`isMonochromeTheme`: every core
  color neutral), not a name list, so gray custom themes and Theme Studio copies
  behave the same. It selects with an inverse bar, draws status pills as tonal fills
  with `✓` `!` `✗`, gives every tag key a gray tone, grays the About and Support
  scenes, and skips per-account colors. User `tag_colors` and non-default IMAP tag
  colors are kept. No schema change.
- **`match-system` theme**: follows the desktop light/dark preference from the
  freedesktop Settings portal (`org.freedesktop.appearance` `color-scheme`, as
  set by GNOME's Appearance style), showing `theme_light` or `theme_dark`
  (Settings → Display rows once selected). A D-Bus `SettingChanged`
  subscription (`internal/appearance`) switches it live; no portal means the
  dark theme.
- **Custom themes**: TOML palettes in `~/.config/tidemail/themes/<name>.toml`
  load into the theme picker and Settings as `user/<name>` (a "Custom" group
  after `match-omarchy` and `match-system`). Files are strictly validated (hex colors only, 4 KiB,
  256 files, no symlinks or special files), contrast-corrected, rescanned when
  the picker or Settings opens, and a saved theme whose file is missing is kept.
- **Experimental plugins**: manual and automatic metadata classification,
  stored tags with local corrections (`e` on a message), Needs You with immediate
  sidebar count updates for delete, archive, move and undo, result cards
  with technical Details, and a host-owned `u` unsubscribe action that uses TideMail's existing confirmed flow without
  exposing unsubscribe links to plugins. Background fetching and automatic
  classification preserve read status.
- **Plugin screens and terminal hand-over** (experimental): the `ui.screen`
  capability opens lists, forms (text, bool, select and color fields) and
  structured views that TideMail draws in its own windows, one call per key
  press, with filtering, paging, confirmations, `Tab` access to every action,
  and stale replies dropped. The `ui.terminal` capability runs a plugin's own
  program on the terminal after a one-time, fingerprint-bound approval that can
  be revoked. `enter` runs a plugin's default launch (`default_action`); `o`
  lists the others. The color field reuses the tag-color picker.
- **Theme Studio** (first-party plugin, built from `examples/plugins/theme-studio/`,
  not in the catalog yet): a library, file browser, editor, built-in copies,
  duplicate, export and delete for custom themes, using the hardened theme
  store. The host draws an isolated theme preview (with the readability
  adjustments listed) behind the `theme_preview` permission; applying is a
  separate `a` plus confirmation in TideMail, for saved, unchanged themes only.
- **Plugin developer tools**: `tidemail plugin test` opens `ui.screen` plugins,
  validates every response and replays `--screen-fixture` events; it never runs
  a `ui.terminal` program. A JSON Schema and examples are in `docs/plugins/`.
- **Plugin catalog**: Settings → Plugins → `b` (and the palette) lists the
  official plugins from the plugins repository's release `catalog.json` and
  installs, updates and removes them (HTTPS GitHub only, catalog signature and SHA-256 checked, plain
  files only, atomic swap, never run during install, live reload). Needs a
  published plugins release; Windows plugin builds are not offered yet.
- **PGP via plugin** (experimental): a plugin with the `message_raw` and
  `message_compose` permissions decrypts/verifies received mail (`D`, offered in the
  reading pane and key hints, memory only) and signs/encrypts outgoing mail (`Alt+S`/`Alt+E` in
  compose; PGP/MIME, fails closed; replies to encrypted mail start with Encrypt on). The `pgp` plugin in the plugins repository uses
  GnuPG. Not yet: attachments inside encrypted mail, encrypted-mail search,
  CLI sending, key management.
- **Settings**: theme, display density, pane corners, pane header bars, Needs You / Waiting on Them sidebar rows, account-color highlight in mixed views, modal
  drop shadow, transparent background (solid by default), AI provider config, editor, update checks, a dedicated Plugins
  section with inline administration and configuration, a read-only Changelog
  view (the embedded CHANGELOG.md, scrollable, works offline), and an About page
  with clickable buttons. About is an animated "Ocean night" scene; plain (VT52)
  themes keep the original static page. Its Support button and the Support
  Tidemail command open GitHub Sponsors (one-time) in the browser. The animated
  "Café" Support page is hidden, not removed: `showSupportPage` in
  `internal/ui/support.go` lists it again.
- **Reader text selection**: left-drag at character precision,
  release to retain highlight, Ctrl+C or y to copy displayed line breaks; drag outside
  vertically to autoscroll. Works with Focus Line on/off; next click clears.
- **Mouse support** (opt-in, Settings → General): click to select rows/focus panes or select LINKS entries (clicks never open reader links),
  double-click to open a message, scroll wheel over the sidebar, list, and reading pane,
  right-click for a context menu of that row's actions (folder, account, or message), and click the search row to resume
  editing. Dialog footer hints, list rows, Help categories, Settings controls,
  account and contact fields, the schedule calendar, classification choices,
  and Compose fields are clickable. The wheel scrolls most dialog lists. A
  click outside a dialog does not dismiss it. Action hints on the bottom status
  bar and in the Compose footer are clickable. Search editing shows a
  search-specific action bar, and short terminals reserve the status row.
- **Update checker**: GitHub-releases check with signature- and checksum-verified self-update,
  user-local install fallback, and an in-app progress popup. `U` offers an
  update whatever way TideMail was installed: it installs in place where it can,
  and where a distro package owns the binary it opens a window naming that
  package and offering the right command to copy — an AUR helper for a foreign
  pacman package, since `pacman -Syu` silently skips those. Packaged builds are
  exempt: their package manager owns updates, and Settings → Updates names the
  package manager and shows its update command instead.

Authentication is app-password for every provider, plus optional OAuth2 (XOAUTH2)
for Gmail and Outlook. The method is an explicit, persisted per-account setting
(`auth_method` in `config.toml`, default `password`); OAuth never activates from
an inferred signal such as a leftover keychain token. Official builds embed a
Google Desktop app client at link time (`scripts/build-release.sh`); a client
saved under `[oauth]` replaces it, and `TIDEMAIL_GOOGLE_CLIENT_ID` /
`TIDEMAIL_GOOGLE_CLIENT_SECRET` replace both. Until Google verifies the
restricted `https://mail.google.com/` scope, new Google sign-in stays off unless
both of those variables are set (`applyStartupOverrides` in `main.go`). See
`docs/google-oauth.md` and `docs/google-approval-checklist.md`.
Outlook falls back to Thunderbird's shared public client (no setup) and needs no
verification on Microsoft's side; the same path also covers Microsoft 365 /
Exchange Online mailboxes. `internal/auth` holds per-provider device-code +
authorization-code (paste-back) flows over a shared access-token cache with
refresh-token rotation (`internal/auth/oauth.go`), and the `IsAuthFailure` /
`IsTokenRevoked` classifiers that drive the "press M to re-authenticate" hint.
SASL support is XOAUTH2, PLAIN and SMTP LOGIN only — no NTLM/GSSAPI, so an on-prem Exchange
server with basic auth disabled is out of reach (basic-auth on-prem works via the
Custom provider).

## Quality gates

- CI (`.github/workflows/ci.yml`) runs `gofmt`, `go build`, `go vet`,
  `go test ./... -race`, and `golangci-lint` on every push/PR.
- Lint config in `.golangci.yml`; `golangci-lint` runs clean and is enforced in CI.
- The tree currently builds clean, vets clean, and the full test suite passes.

## Test coverage

- Covered: `internal/config`, `internal/db`, `internal/imap` (including the session
  pool), `internal/smtp`, `internal/filter`, `internal/update`, and much of
  `internal/ui` — 53 test files there against 46 source files.
- Thin / wanted:
  - `internal/ui` — the large `model.go` Update loop has only targeted tests.
  - No UI test fakes or injects IMAP. `SessionPool` and `Client` are both concrete
    types, so UI commands that touch the network are unexercised; tests avoid the path
    by using accounts with an empty `IMAPHost`. Introducing an interface seam on the
    Model's pool field is the lever if that coverage becomes worth having.

## Known debt

- **`internal/ui` file growth.** `model.go` (~3,100 lines) and `settings.go` (~2,800)
  concentrate most of the package's 32k lines. Extracting Settings into its own
  sub-model with an `Init`/`Update`/`View` — rather than branching inside the master
  Update switch — is the recommended next step. This is the main open item from the
  June 2026 design review; the rest of that roadmap has shipped.

- Mail safety fixes: Drafts reject ordinary message actions; remote moves evict
  source cache rows; Gmail deletes evict the message's other-folder copies once
  confirmed; a failed delete, archive or move returns the cursor to the message and filter deletes perform the server operation first.
  Actionable links reject terminal controls and Unicode hard breaks; multipart boundaries are stable
  for a message identity, and nested alternatives have no redundant preamble.
  Parsed and rendered mail strips bare CR while preserving CRLF line boundaries.
  Mark-all-read updates server flags and durable badges. Incremental sync pages
  backlogs without advancing the watermark early. Draft persistence is serialized
  with session/revision acknowledgments. Close, send and discard await outstanding
  saves. Drafts keep Bcc, the selected From alias, and PGP signing and encryption
  settings. Editing queued PGP mail restores both settings.
  SMTP allows ten minutes for submission and 30 seconds for setup.

Grammar checks can be canceled with Esc while retaining editable compose text.
Ctrl+C or Ctrl+Q during a grammar check cancels it and follows the normal quit flow.
Late grammar results are ignored; pending draft persistence remains protected.
OAuth refreshes run independently per account. A malformed COPY acknowledgment
triggers one fresh-connection source cleanup attempt without repeating COPY;
if cleanup fails, TideMail reports the completed copy and unconfirmed removal.

Message deletion updates its cached message, attachments, search index, and
deletion marker in one transaction. Needs You dismiss/restore targets the
selected email, including a conversation parent; failures leave the database unchanged. A failed
Ctrl+Z restore keeps undo available for retry after the write finishes.

- Account deletion cleans its FTS index and cached account data atomically, and
  also removes the account's own drafts, their attachments, and queued outbox
  mail; rows that can't be tied to exactly one account are kept rather than
  risk deleting another account's data. A stale-send lease of 15 minutes,
  longer than the 10-minute SMTP submission deadline, keeps a second worker
  from marking a live slow send uncertain.
  SQLite replacement connections keep foreign keys, the five-second busy timeout,
  and WAL settings; punctuation in filesystem database paths is URI-escaped,
  and Windows drive-letter paths open correctly.

- OAuth transport protection: plaintext IMAP and SMTP OAuth configurations are
  rejected before connecting or refreshing credentials; SMTP XOAUTH2 also verifies
  actual TLS state before returning bearer bytes. Port 465 uses implicit TLS.

- Short-terminal navigation and resize keep message/draft focus in the viewport.
  Single-account compose starts in To. IMAP envelopes decode legacy MIME charsets.
  Indented plain-text/Reddit bodies wrap within their full available width.

Delete feedback: messages remain visible for the six-second undo
window and show pending feedback until server confirmation. Delete counts
change on confirmation; archive and move retain their existing presentation.
The status bar shows one yellow undo pill (`#FCD05F` fill, `#AA7B18` text) for all
three, drained like a fuel gauge by the read clock (250 ms redraws); the drained part
swaps the two yellows, and plain themes show the seconds left. While the server
confirms, the pill reads `deleting ⠋` (`archiving`, `moving to …`) on the same clock,
then fades over 400 ms (40 ms ticks, stopped when done) into the green confirmation
(`#70C68E` / `#1A5E33`) or the red error pill (`#DD6A6A` / `#8C1A22`). Every other main status-bar message is
the same green pill (`setStatus` sets `statusPill` for all non-error messages).
Mailbox/account mark-all-read (server-side) reserves its targets and rejects conflicting
pending operations. Delete completions reconcile unread counts from the cache,
keep the highlighted message visible, and suppress remote successes whose local
cleanup failed until a later list reload can reconcile them.

HTML-only cached bodies are searchable through plain-first HTML text extraction,
using link labels only and no remote fetching. A versioned index rebuild applies
this to existing mail. CLI reads expose derived `text`/`text_source` alongside
unchanged original bodies. CLI search also takes quoted phrases and explicit `*` prefixes,
and `--exact` for whole-word and whole-value matching (`#tags` stay prefix matches).

Cached CLI reads return reply headers and attachment metadata with cached
availability; `--headers` adds the raw header block kept for newly cached mail.
`messages thread` reuses the TUI header graph across all cached folders and
returns deduplicated metadata, and list/search accept `--dedupe`.

Attachment export: `tidemail messages attachments cache:ID --out DIR` saves all
parts (including inline files), using cached contents or IMAP when unavailable.
Agent mode requires the separate, default-denied `attachments.read` capability.
Safe filenames and numeric suffixes preserve existing files; JSON reports saved
paths.

Message export: `s` in the source view (`Ctrl+O`), **Save message as .eml
file…** in the command palette, or `tidemail messages export cache:ID --out DIR`
saves the exact server copy as a dated `.eml` file without overwriting. Agent
mode needs both `messages.read` and `attachments.read`.

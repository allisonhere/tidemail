# TideMail Setup and Usage Guide

This guide covers installation, account setup, everyday mail tasks, settings,
and keyboard shortcuts. For an overview of TideMail, see the
[main README](../README.md).

For shell scripts, Unix pipes, cached inbox reads, and AI agents, see the
[CLI reference](cli.md). Running `tidemail` without arguments still opens the
interactive client. Headless sends use the same accounts and durable outbox.
Without delivery authorization, `tidemail send` creates a draft. Authorized
queued mail needs the running client or periodic `tidemail outbox process`.

Use `tidemail cli` for guided commands, or `tidemail send` in a terminal for the
compose wizard. The wizard includes a file browser for attachments and a send
countdown with undo. See [Interactive CLI](cli.md#interactive-command-menu-and-composer). Settings → CLI
has switches for quitting after a send, skipping the review step, and the default signature.

## Installation

### Install a release

On Linux or macOS (amd64 or arm64), run:

```bash
curl -fsSL https://github.com/allisonhere/tidemail/releases/download/v1.16.0/install.sh | sh
```

The `v1.16.0` in the link is the version of the installer, not of TideMail: it
always installs the latest release. That release's files can't be changed once
published. If you saved an older command that fetches the installer from
`raw.githubusercontent.com`, replace it with this one.

The installer writes to `~/.local/bin` by default, so it should not ask for a
system password. If an older `tidemail` earlier on `PATH` would still run first,
the installer removes it when possible or prints the exact cleanup command. If
you prefer another writable directory, set `INSTALL_DIR` before running it:

```bash
curl -fsSL https://github.com/allisonhere/tidemail/releases/download/v1.16.0/install.sh | INSTALL_DIR="$HOME/bin" sh
```

With a folder you choose, the installer leaves any other `tidemail` on your
`PATH` alone and tells you if one would still run first.

Every release is signed. The installer and TideMail's own updater check the
signature and the download's checksum first, and install nothing if either is
wrong. Checking the signature takes OpenSSH 8.0 or newer (`ssh-keygen`); without
it, the installer says so and checks only the checksum.

Piping the installer straight into `sh` means trusting GitHub: the script can't
be checked before it runs. To check it first, against a copy of the release key
kept outside GitHub, run:

```bash
cd "$(mktemp -d)"
tag=$(curl -fsSLI -o /dev/null -w '%{url_effective}' https://github.com/allisonhere/tidemail/releases/latest)
tag=${tag##*/}
base=https://github.com/allisonhere/tidemail/releases/download/$tag
curl -fsSL --remote-name-all "$base/install.sh" "$base/SHA256SUMS" "$base/SHA256SUMS.sig"
curl -fsSL -o allowed_signers https://mylivelab.com/tide/tidemail/help/release-signers
ssh-keygen -Y verify -f allowed_signers -I tidemail -n "tidemail-release-$tag" -s SHA256SUMS.sig < SHA256SUMS &&
  sha256sum --check --ignore-missing SHA256SUMS &&
  sh install.sh
```

The installer runs only if both checks print `Good` or `OK`; if either fails,
[report it](https://github.com/allisonhere/tidemail/security). On macOS, use
`shasum -a 256 --check --ignore-missing SHA256SUMS`. The key's fingerprint is
`SHA256:gcl2YZX/EpiEhy2jbpHiRsWDtbrSFa+7Gp6Dh8oMGhY`; `ssh-keygen -lf allowed_signers`
shows it, if you want to compare it with this page as well.

You can also download a binary from the
[latest release](https://github.com/allisonhere/tidemail/releases/latest).

### Nix

The repository is a flake. Run TideMail without installing it:

```bash
nix run github:allisonhere/tidemail
```

To install it, add the flake as an input and use
`inputs.tidemail.packages.${system}.default` (or apply
`inputs.tidemail.overlays.default` and use `pkgs.tidemail`) in
`environment.systemPackages` or `home.packages`. You can also run
`nix profile install github:allisonhere/tidemail`. The package includes the
man page, desktop entry, and icon, and adds `secret-tool`, `xdg-open`, and
`notify-send` to the end of TideMail's `PATH` on Linux. Update it through Nix
(`nix flake update`, or `nix profile upgrade`), not the in-app updater.

`nix develop` opens a shell with Go, gopls, golangci-lint, and delve for
working on TideMail.

### openSUSE

TideMail is in the openSUSE Tumbleweed repository:

```bash
sudo zypper install tidemail
```

The package includes the man page, desktop entry, and icon. Update it with
`sudo zypper update tidemail` (or a normal `zypper dup`), not the in-app
updater.

### Windows (experimental)

Download `tidemail-windows-x86_64.zip` (or `tidemail-windows-aarch64.zip` on
ARM) from the
[latest release](https://github.com/allisonhere/tidemail/releases/latest),
unzip it, and run `tidemail.exe` from Windows Terminal or PowerShell. In-app
updates are not available on Windows, so download new releases by hand. There
is no keychain support yet: passwords and tokens are stored in plain text in
`%USERPROFILE%\.config\tidemail\config.toml`.

### App launcher entry (optional)

The Arch Linux package (`tidemail-bin`) and the install script on Linux both
add a desktop entry and the TideMail icon, so TideMail appears in your app
launcher (including Omarchy's). The script writes them to
`~/.local/share/applications` and `~/.local/share/icons`. With a source build,
you can add them yourself from a checkout of the repository:

```bash
install -Dm644 images/tidemail-icon.png ~/.local/share/icons/tidemail.png
install -Dm644 packaging/linux/tidemail.desktop ~/.local/share/applications/tidemail.desktop
```

The entry runs `tidemail` in your default terminal, so `tidemail` must be on
your `PATH`.

If your launcher or installer asks for an icon URL instead (Omarchy's TUI
installer does), use the 1024×1024 PNG with a transparent background:
`https://github.com/allisonhere/tidemail/releases/download/v1.16.0/tidemail-icon.png`

### Man page

`man tidemail` shows the command-line reference. The installer puts the page in
`~/.local/share/man/man1`; the Arch package installs it system-wide. Anywhere
else, `tidemail man | man -l -` prints the page that matches the version you
are running.

### Build from source

```bash
git clone https://github.com/allisonhere/tidemail
cd tidemail
go build -o tidemail .
./tidemail
```

A copy you build yourself doesn't have a release version, so TideMail can't tell
whether it is out of date. **Check now** in Settings → Updates names the latest
release but doesn't offer to install it. To update, run `git pull` and build
again.

## First run

Start TideMail with:

```bash
tidemail
```

Press `M` to open the account manager, then add your IMAP and SMTP details.
Deleting an account there removes its cached mail, local drafts and attachments,
and outbox items from TideMail. Mail on the server is unaffected.

Gmail, Outlook, Yahoo, and iCloud have their servers built in. For a **Custom**
account, TideMail can look the servers up from your email address: type the
address in the **Email / login** row at the top of the form and move on, and
if both host rows are still empty it looks the domain up. Press `Ctrl+L` to
look up again at any time; that replaces whatever the host rows hold. TideMail
tries, in order:

- **SRV records** (RFC 6186): `_imaps._tcp` for IMAP over TLS, then
  `_submissions._tcp` (port 465) or `_submission._tcp` for sending. A plain
  `_imap._tcp` record is ignored, because TideMail doesn't do IMAP STARTTLS and
  using it would send your password unencrypted.
- **MX records**: a domain whose mail is handled by Google (Workspace),
  Microsoft 365, iCloud or Yahoo switches the form to that provider, so its
  sign-in options apply.
- **Autoconfig file**: the Mozilla autoconfig file your own mail domain
  publishes, which cPanel and many other hosting panels serve automatically.
  TideMail asks only your domain, over HTTPS only:
  `https://autoconfig.<domain>/mail/config-v1.1.xml`, then
  `https://<domain>/.well-known/autoconfig/mail/config-v1.1.xml`, passing your
  address so the host can fill in your login. It never asks Thunderbird's
  shared provider database. It uses only servers TideMail can reach securely
  (IMAP over TLS, sending over TLS or STARTTLS) with a password. If the file
  says your login is not your full address, the login row takes that login and
  your address moves to **From**.

The lookup runs in the background and only fills in the form: nothing
connects or saves until you press `Ctrl+T` or `Ctrl+S`. DNS answers aren't
authenticated (and the autoconfig file is found through DNS), so check the
servers it found before you save. If nothing is
published, the status line says so and you enter the details yourself. If your
provider requires an app password, create one before saving the account.

Changing or clearing the email removes settings still filled by its previous
lookup, including an MX-selected provider. Server values you edited yourself
stay; use `Ctrl+L` to replace them for the new address.

The status line sits one blank row below the form and keeps its place when
there is no message, so updates do not shift the fields.

`Ctrl+S` and `Ctrl+T` check the form before anything connects, so a typo comes
back as a labeled field rather than a login failure. A rejected row turns red
and takes the cursor, with the reason on the status line; editing it clears the
mark. Both hosts are required and are hostnames, not URLs, paths, or
`host:port` pairs — the port belongs in its own field, where it must be a
number between 1 and 65535. Leave a port blank to take the standard one. On
the Gmail, Outlook, Yahoo, and iCloud
providers the **Email** row must be a full address; a **Custom** account's
**Email / login** is whatever your host issues, which need not be an address at all
— cPanel's `alice+example.com`, an Exchange `DOMAIN\alice`, a bare ISP login.
When it is not an address, the **From** row becomes required: there is
no address to send as otherwise, and the form says so rather than leaving the
first send to be refused by the server.

Any field holding an address rejects `#` typed where `@` belongs —
`info#example.com`. On a Nordic layout `@` is AltGr+2 and `#` is Shift+3, and
nothing downstream can recover from the slip: `#` is legal inside an address,
so the value stays a perfectly good string that no server can route. An address
that really contains one, like `info#sales@example.com`, is untouched.

After you add an account, press `s` to sync the selected mailbox. Press `s` on
the Unified Inbox to sync every account's inbox and every included folder, or `F` to sync all mailboxes.
With more than 10 folders, `F` first asks for confirmation, since syncing them
all can take a while.
Routine syncs of a large mailbox download only what changed: when the server
reports nothing new, no message flags are fetched, and with CONDSTORE only the
changed flags are. A flag change made in another client reaches a server without
CONDSTORE within five minutes of the next sync. Pressing `s` always rechecks every
message's flags and removals.
When you stop on a non-inbox folder, TideMail silently refreshes it if its cache
is more than 15 minutes old. Scrolling past folders does not queue refreshes;
press `Enter` on a folder row when you want to fetch it immediately. Manual-only
accounts fetch no mail on their own, not even at launch: they refresh only when you explicitly use `Enter`, `s`, or `F`. (TideMail still lists their folders once at launch so the folder tree stays current.)
Whenever a folder syncs, whatever started it, the spinner shows in front of that
folder in the sidebar, the same one `s` shows. The `syncing...` text on the status
line appears only for a sync you start and the one at launch; the timer, push
updates, refreshes after waking from sleep and a stale folder you rest on spin their
sidebar row and leave the status line alone.
`sync_minutes` controls how an account refreshes on its own:

| Value | Meaning |
| --- | --- |
| `0` | Push — IMAP IDLE delivers mail as it arrives, plus a 30-minute safety poll |
| `N` | Poll every N minutes, with IDLE accelerating it |
| `-1` | Manual only — no polling and no background connection |

Push (`0`) is the default and the best choice for servers that support IDLE,
including Gmail. The safety poll exists because IDLE goes silent on a connection
that wedges without dropping, so push alone can stall with nothing to show for
it. If a server does not support IDLE, TideMail reports this in the status line
and checks that account every five minutes for the rest of the session. Use `-1`
if you want an account to refresh only when you press `s`.

After your computer wakes from suspend, TideMail notices the gap, reconnects the
push connections, and syncs every automatic account right away, so you do not
have to press `s`.

## Reading and organizing mail

Use the three panes to choose an account or folder, select a message, and read
its contents. Press `Tab` or `Shift+Tab` to move between panes.
The selected row flashes briefly in the pane you move to; a pane with no selected
row flashes its title instead.

A message with a file attachment shows `@` next to its star in the message
list (a paperclip when you use a Nerd Font tag style, **Tag icons** or round
tag ends). Images embedded in the message body and signature files don't
count. A collapsed conversation shows the mark when any of its messages has an
attachment.

A read message you have replied to shows `↪` where read mail shows its dot
(`r` when icons are off).
When a reply is sent, TideMail marks the original as answered on the server,
in every folder it is in, so other mail clients see it too, and messages you
answered from another client show it here after the next sync. An unread
message keeps its unread marker even if it has been answered.
The highlighted row keeps its own marker: unread, read, answered, or `✓` when
selected. On a terminal without color, `→` after the marker shows the cursor.

In the message list, press `Space` to select several messages. You can then
archive them with `a`, delete them with `d`, move them with `m`, or mark them as
read. Press `A` to select every message in the current view.
`R` or `Ctrl+X` marks all messages in the folder selected in the sidebar, or in
every folder of the selected account, read on the server, including messages not
yet cached. It asks first, naming the folder and how many messages are unread:
`y` or `Enter` marks them read, `Esc` cancels. It works the same from the message
list. In Unified Inbox and the other views it asks you to pick a folder first.
Local state and unread badges update after confirmation, and the status line
says when it is done. Failed mailboxes retain their local state.

Press `/` to search, `u` to show unread mail, and `t` to place starred messages
first. As you type, TideMail searches the subjects, senders, recipients, and
bodies of cached mail across all accounts and folders. Saving Settings refreshes
the results for an open search.

To find older mail that has yet to download, search the mail servers: press `/`,
type your query, then press `Ctrl+G`. With mouse support on, you can click
**search servers** in the status bar instead. You can also run **Search mail
servers for the current query** from the command palette after pressing Enter.
`Ctrl+G` searches servers only while message search is open (in Compose it runs
the grammar check).

TideMail sends the query as text to each configured account's known mail folders,
skipping Drafts. Server matching depends on the provider and treats local
operators like `#tags` and `from:` as text, so plain words work best. It
downloads up to 25 of the newest matches per folder without marking them read.

The status bar shows **Searching servers…** and then **Server search**, noting how
many folders were unavailable or limited to 25. The list then shows the server's
matches. If they were all downloaded already, it can look much like the cached
results. Each folder has 20 seconds to answer and the whole search has two
minutes. If no folder can be searched, the cached results come back with an error.
Editing the query resumes cached search. Esc exits and cancels an in-progress
search.

Limit a word to one header with an operator: `from:`, `to:`, `cc:`, or
`subject:`. `to:work@example.com` finds mail addressed to that address in either
To or Cc, which separates a shared inbox such as iCloud+ custom domains; `cc:`
matches Cc alone. Put a value with spaces in quotes, as in `from:"Jo Smith"`.
A complete address matches exactly, while a name matches as you type
(`from:pat` finds `pat@...` and `Patricia`). Operators combine with each other,
with words, and with `#tags`: `to:work@example.com invoice #billing`. They match
the headers stored with cached mail, so an address that appears only in Bcc is
not found.

**Search history.** Pressing `Enter` to keep a search remembers it (the last 30,
newest first, stored locally in TideMail's database, never sent anywhere). With
an empty search box the message list shows your recent searches: `↓` / `↑` move
through them (or click one to highlight it) and `Enter` runs the highlighted one; `↑` from the first entry goes
back to typing. After you have typed something, `↑` or `↓` opens the list
filtered to entries that start with your text, and `Tab` completes the box from
the newest matching entry (or the highlighted one) so you can edit it before
pressing `Enter`. `Ctrl+D` forgets the highlighted entry. Typing closes the list
and shows live results again. Run **Clear search history** from the command
palette to forget everything. Escaping out of a search does not remember it.

Type `#` and a tag name to search by the tags shown on message rows:
`#github`, `#billing`, or any other category, and `#reply`, `#urgent`, or
`#important`. Tags match as you type (`#git` already finds `#github`), several
tags must all match, and they combine with words: `invoice #billing` finds
billing mail mentioning an invoice. Mail tags also match their IMAP keyword or
local name: `#$label4` or `#"To Do"`. Quote names containing spaces or punctuation.
Typing `#` opens a list of the tags you can use, each in its own color: keep typing
to narrow it, `↑`/`↓` choose, `Tab` or `Enter` insert the tag, and `Esc` closes the
list. Your corrections count, so a recategorized message is found under its new tag.
In the content pane, `Ctrl+E` shows the full headers and authentication results. `Ctrl+O` shows the message's
complete source exactly as the server stores it, fetched fresh and without
marking the message read; press `c` there to copy all of it to the clipboard.
It also works from the message list and the command palette ("View message
source"). Press `s` there to save the message as an `.eml` file, which other
mail apps open and which keeps everything, attachments included. Choose a
folder in the same browser attachments use; the file is named after the date
and subject (`2026-12-20-your-order.eml`), is readable only by you, and never
replaces an existing file. **Save message as .eml file…** in the command
palette does the same without opening the source. Saving needs a connection,
because TideMail fetches the original from the server. `Ctrl+U` opens the mailing list's
unsubscribe option when the message provides one.

Press `Alt+M` to read the open message full screen, the way `Alt+M` maximizes
compose. The folder and message panes step aside and the text rewraps to the
full width. Every reading key still works, including reply, forward,
attachments, links and find. Press `Alt+M` again, or `Esc`, to bring the panes
back as they were, with the same message selected. It lasts until you restore
it or quit.

### Expandable conversations

Press `g` to toggle conversation grouping (also in Settings → Display).
Conversations start collapsed with `▸`, or open if you turn on **Settings → Display →
Conversations start open** (`conversations_open = true` in `[display]`); `Enter` on their parent expands or
collapses them with `▾`, keeping focus in the message list. The chevron uses the
existing spacer immediately before the sender, and a speech-bubble icon before the
sender's name marks the row when icons are on and your tag style uses a Nerd Font; the read/unread indicator and
sender/subject columns stay fixed. Several conversations can stay open. Children
have muted `├─` / `└─` connectors at the parent's sender and subject column starts,
indenting only the child text. With the sender hidden, the chevron precedes the
subject and only the subject has tree connectors. Selection highlights the entire
row, including connectors and spacing. There are no message counts or duplicate
rows: the parent is a real email.

Moving through visible rows previews only that email. `Enter` on a child or
single message opens the reader; `Right` / `l` or `Tab` opens it for any row,
including a parent. Reader `Enter` still opens the selected or focused link;
`Esc` clears text selection first, then returns to the list. Double-click has
the same behavior as `Enter` on each row.

A conversation's parent is always its oldest message, and its children follow
oldest to newest, whatever the list ordering, Unread First, Starred First or
read state. Turn on **Settings → Display → Newest message is the parent**
(`conversation_newest_parent = true` in `[display]`) to reverse that: the parent
is the newest message and the children run newest to oldest. Either way the
setting never moves a conversation in the list. Those only decide where the whole conversation sits in the list:
the conversation is placed by the message that ranks first (with Unread First,
an unread message ranks before read ones, newest first within each group). A
message marked read when you open it keeps its place until you leave the reader
(see Pending read/unread changes). Starred First retains
its priority; Needs You, Waiting on Them, and Snoozed retain their view ordering.
Selection follows the email's database identity across sorting and refreshes.
If a selected parent becomes a child, its conversation opens to keep it visible.
What you open or close lasts through refreshes in the same view; changing folders, searches,
or disabling grouping resets it.

In the message list, `d` on a collapsed conversation asks whether to delete the
entire conversation, with the number of emails and who they are from. `y` or `Enter`
deletes them all, `o` only the first one (the email the list previews), and `Esc`
cancels. `a` archives them all without asking. Either way the line goes away, the
status bar counts the emails (`delete pending 3`), and `Ctrl+Z` brings them all back. To remove a single email,
expand the conversation first, or press `d` while reading that email. In Unread Only
mode, read messages that are hidden stay. Removing a parent of an expanded
conversation promotes the next-oldest surviving email.

If an account has no Trash folder, `d` can't move its mail there, so it asks
first with the delete-forever question and names the account. `y` deletes the
mail for good after the usual undo window; `Esc` cancels. Add a folder named
Trash to that account to make deletes recoverable again.

On a collapsed conversation, `m` (move), `Alt+D` (delete forever), `*` (star)
and `Z` (snooze) also take in the whole conversation. `*` stars every email when
any is unstarred, and unstars them all otherwise. `#` tags the whole
conversation too. The `e` editor and `Space` selection
affect only the selected email, including a parent. Explicit multi-selection
acts on the selected emails, and these keys take in the whole conversation for
each selected collapsed line.

While you read a message, `a`, `d`, `m`, `Z` and `Alt+D` act on the email on
screen, even when other messages are selected in the list. The selection stays
for when you go back to the list.

The same email can reach two of your accounts, for example when Gmail collects
mail from another address you also added to TideMail. In the Unified Inbox and
Needs You, `d` and `a` act on every copy in the list, so the email leaves it in
one press: each copy goes to its own account's Trash or Archive, the status bar
counts them (`delete pending 2`), and `Ctrl+Z` restores them all. Copies are
recognized by the same Message-ID, sender and subject, so replies are untouched
and mail sent without a Message-ID is handled one copy at a time. In a single
folder or in search results, and for move and delete forever, only the selected
email is affected.

When collapsed, a conversation shows unread if any member is unread. Pressing
`x` marks every member read if any is unread; if all are read, it marks every
member unread. The conversation stays collapsed. When expanded, both parent and
child rows show their individual read state, and `x` toggles only that email.
Single-message rows keep their normal individual behavior.

Marking an unread email read with `x` immediately advances to the next visible
email in its conversation, or the following list row when no conversation member
follows. Marking a collapsed conversation read advances to the next visible
conversation. At the end of the list, selection stays in place. The next target
is chosen before read-state sorting changes, and confirmation or reloads do not
undo the move. Marking read mail unread does not advance. Without advancement,
a collapsed read action follows its conversation while keeping it
closed; expanded selection follows the exact email ID. With explicit selection,
`x` toggles each selected email individually without advancing.

Expansion currently shows messages already included in the folder or search
results, not additional Sent or archived history. In Unread Only mode, read
messages remain hidden even when a conversation is expanded. A conversation
with only one visible unread email has no chevron.

### Thunderbird / IMAP mail tags

TideMail recognizes message tags stored as IMAP keywords, including Thunderbird's
five default tags: Important, Work, Personal, To Do, and Later. Custom keywords
initially appear under their identifiers. Thunderbird keeps tag names and colors
in its own settings, so TideMail cannot obtain custom names or colors from IMAP.
Keywords that servers and clients set to describe a message (`$Junk`, `$Forwarded`,
`$HasAttachment`, `$HasNoAttachment`, and similar) are status flags, not tags, and are
never shown. Tags appear below the date and sender in the message pane as well as on message
rows. Under **Settings → Display → Message tags**, turn off **Show tags in
message header** to hide only that content-pane row.

#### Tag mail quickly

Press `#` in the message list or the reader to open the tag list. Type part of a
name to narrow it, and press `Enter` to put the highlighted tag on the message.
The tag you used last is at the top, so tagging the next message the same way is
`#`, `Enter`. The tags you use most come after it, then the rest by name. Only
tags you add yourself count, not ones a filter adds.

`#` works on every message you selected with `Space`, in any account, and on a
whole collapsed conversation:

- `[✓]` marks a tag that all of them have, and `[-]` one that only some have.
- `Enter` adds the tag to the messages that don't have it. When they all have it,
  `Enter` removes it, and the row says so. Other tags are never touched.
- `Tab` does the same as `Enter` but keeps the list open, so you can set several.
- A name that doesn't exist yet offers **+ create tag**.

The list shows the tags of all your accounts. Choosing one the message's account
doesn't have yet adds it there. Each message is saved through its own account, and
the selection stays, so you can archive or move the same messages next. An
archive, move or delete waits until the tags of its messages are saved. If a tag
can't be saved on some messages, TideMail says how many and why; press `#`,
`Enter` to try those again.

#### Classification and tags

With a message highlighted or open, press `e` to correct its classification.
Use `↑`/`↓` to choose **Category** and `←`/`→` to select a choice. Important, Work,
Personal, To Do, and Later appear alongside the existing categories, with one
Personal choice. `Enter` saves the compatible tag to the server first, then saves
the local category correction. Other categories remain local.

`[x]` marks tags already saved on the server. `Space` explicitly adds or removes
the selected compatible tag. Existing custom tags also appear in the Category
choices; `Enter` adds one without changing the local category, and `Space`
toggles it. A new category never removes other tags. **No category**, **Use plugin
decision**, and `r` reset local corrections only; use `Space` to remove a server
tag. Removing a tag does not change a local classification correction.

In the `e` editor, a collapsed conversation edits only its representative
message. Server changes require a connection and support for the keyword. A failed server write does not
save a new local category correction. Cached tags remain visible offline, and
Thunderbird changes appear after a normal or manual sync. `+N` on a message row
indicates tags that do not fit. Open `e` to browse their names.

Under **Settings → Display → Tag names and colors**, use `←`/`→` to choose an
account, `↑`/`↓` to choose a discovered tag, `e` to rename its local label, `c` to
choose its color, or `r` to use the theme color. These changes affect only
TideMail, not Thunderbird's settings or server assignments. To make a new tag,
type its name in the `#` list, or use **Add tag** in a [filter](#filters).

**Settings → Display → Tag style → Tag icons** shows colored tag-shaped glyphs
in message rows. This requires a Nerd Font with the Font Awesome tag glyph
`U+F02B` (``); disabling icons uses `#`. Settings previews the style, and the
editor keeps readable names. Existing style preferences stay unchanged until
you choose another style. This option changes appearance only.

AI/JEV behavior is unchanged and does not assign IMAP tags automatically.
Automatic Thunderbird profile import and offline queued edits are not supported.

With **Focus line** on, Up/Down moves the reading highlight. With it off,
Up/Down scrolls one row. At the bottom, another Down selects the first LINKS
entry. Arrows then move between entries without wrapping; Up from the first
clears selection, and the next Up resumes scrolling. Selected LINKS entries
keep their highlight and chevron in both modes.

`o` or `Enter` opens a selected LINKS entry or a visible link deliberately focused
with the keyboard. New messages start with no link selected. Clicking a LINKS
entry selects it without opening it; ordinary body clicks and scrolling never
open links. `Ctrl+B` views the whole message in your browser. These actions use
**Browser command** from Settings → General when one is set.

View in Browser (`Ctrl+B`) works from the message list or reading pane. It fetches
the original message without marking it read and opens its HTML as a private local
`.html` file in your browser: the **Browser command** from Settings → General when
one is set, otherwise the system default (`xdg-open` on Linux). Messages without
HTML show a status message. Web and email links are preserved. Remote content is blocked so
opening a message does not load tracking pixels: remote images, scripts, frames,
stylesheets, and web fonts are left out, and the status line reports how many
remote images were dropped. Press `Ctrl+B` again right away to reopen the message
with remote images loaded; this tells the sender the message was opened, so it only
happens when you ask. Embedded CID images are not exported. Exports are
written to a private folder in your own cache directory and deleted
automatically after an hour (older ones are also pruned when TideMail starts).

A message over 100 MB is not downloaded. It is listed as usual, but only the
start of its text is shown, with a note saying so, and its attachments are left
out. Open it in your mail provider's own app or website to see the rest.

When **Actionable links** is enabled in Display settings, the **LINKS** section
near the end of the message uses links from the displayed representation: HTML
links for HTML messages, or plain-text URLs when the reader displays plain text.
It does not combine links from both MIME alternatives. Entries show anchor text
or `[image: ALT TEXT]`, falling back to the URL when no description is available.
HTML entries come from anchor destinations and visible body URLs, not metadata,
image resources, scripts, or comments. A link that only wraps a hidden or 1x1
tracking pixel is left out. Available Outlook fallback anchor text
and button-input captions are also used when no ordinary anchor label is
available. Email actions appear as `[mailto: Approve]` or, without a description,
`[mailto: email action]`. Deliberately opening one starts TideMail's composer
using the account that received the source message, including in Unified Inbox.
If that account is unavailable, TideMail uses your default sender; if no usable
sender is available, it reports an error. The link can prefill To, CC, BCC,
subject, and body. All fields remain editable, and the account's normal signature
is inserted at the `⁂` marker when you send, just as for a new message. Nothing is
sent until you explicitly send it. `Ctrl+N` / `Alt+N` and `Alt+P`
select the next or previous entry and scroll it into view; the chevron, highlight,
and status counter follow together. New messages start unselected: the first Next
selects the first entry, and the first Previous selects the last. Press `o` or
`Enter` to open the selected entry. Switching messages or threads clears selection.
`Ctrl+C` on a LINKS row without a visual selection copies its full destination, even when
the label is shortened or the URL is too long for a terminal hyperlink. Explicit
text selections still copy the displayed text. Because the label is chosen by the
sender, each entry also shows its real destination host in parentheses, and a label
that names a different site than the link goes to (for example "paypal.com" over a
link to another domain) is marked with `!`.

Button-style links in HTML bodies, such as `[Confirm your email]`, are terminal
hyperlinks (OSC 8), like URLs written out in plain-text and HTML bodies, so a
terminal that supports them can open the destination with its own Ctrl+click. A
URL too long for the reading pane wraps onto several lines, and every piece of
it links to the whole address; with the focus line on any piece, `o` opens the
whole address too. Newsletter calls to action
count as buttons too: a text link that ends in an arrow, such as `[Read the story →]`,
and a link that fills a coloured table cell, such as `[Read the full story →]`.
Headline links and ordinary links inside sentences stay plain text. A button points at the same
destination as its LINKS entry; a label that wraps onto a second line is linked on both. Text that merely looks like a button, such as `[Open]` typed in a sentence, is never linked. TideMail itself still never opens a link from a body click, and
the plain UI and `filter_links` emit no body hyperlinks.

### Filters

Filters move, archive, tag, mark read, or delete mail as it arrives. They run on your
computer; an AI provider is only ever used to help write them. Find them under
**Settings → Filters** (the section after AI) or **Manage filters** in the
command palette.

Filters run on new mail in the Inbox and in folders of your own. They leave Sent,
Drafts, Trash, Spam and Archive alone, with the folders inside them, so mail you
have filed or deleted stays where you put it. Running every filter by hand
(`a` `a` in **Manage filters**) covers all folders except Trash.

A filter that deletes moves mail to Trash; it never erases it. If the account has
no Trash folder, TideMail creates one. If the server won't allow that, the mail
stays where it is and TideMail shows the error.

**Settings → Filters** shows your rules at a glance, starts a new one, and has the
**Run filters on new mail** switch. Off pauses every filter on arriving mail
(`filters_enabled = false` in `config.toml`); testing and running a filter by
hand in **Manage filters** still work, and the manager says filters are paused.

Press `n` in **Manage filters** to make a rule. With an AI provider set up you
choose **Build by hand** (`b`) or **Describe in English** (`d`); without one you
go straight to the form.

**Build by hand** is a form, so no AI is needed:

- **Applies to** picks an account or **All accounts**, and **Match** says whether
  all or any of the conditions must hold.
- Each condition is a field, an operator, and a value: **From**, **To**, **Cc**,
  **Subject** and **Body** (contains, does not contain, is, starts with, ends
  with), **Attachment** (is present, is absent), or **Tag** (is, is not). Add up
  to eight; `Ctrl+D` removes the focused one.
- **Then** is the action: move to a folder, mark as read, add a tag, archive, mark
  as spam, or delete. A move also asks for the **Folder** and **Add tag** for the
  **Tag**; either may be an existing one or a new name. **Name** is an optional
  label.
- A tag value and a folder list the matching tags and folders as you type.
- Under the form the rule is shown in words with how many cached messages in the
  inbox it would match, so you see what it does before it exists. A rule that is
  not ready says what is missing.

Keys: `↑`/`↓` move between rows, `Tab`/`Shift+Tab` between cells, `←`/`→` (or
`Enter`/`Space`) change a choice, `Ctrl+S` goes to review, and `Esc` goes back.
Review is the same screen the AI flow uses, where `r` and `a` also run the rule.

**Describe in English** has an AI provider turn a sentence into the rule, which you
review before saving. On that review screen `e` edits the sentence and `f` opens
the rule in the form to adjust it by hand.

In the list, `e` opens the selected rule in the form, and saving replaces it in
place, keeping its position, account, and on/off state. `E` rewords it instead:
its description reopens and the AI rebuilds the rule. `d` deletes the selected
rule, but only on a second press; any other key cancels. Rules run on new mail as
it arrives and on demand (`t` tests, `r` runs). To run every rule on all mail,
press `a` twice: the first press says how many enabled rules will run on all
cached mail, and any other key cancels. The list footer shows the real keys for
reordering and rewording (`Shift+J`/`Shift+K`, `Shift+E`).

A rule can test a message's tags, the same ones message rows and `#tag` search
use: `reply`, `urgent`, `important`, a category, or an IMAP tag such as Work or
To Do. Write them the way you search: `move #billing mail to Receipts`, or
`archive anything tagged #"To Do" from newsletters`. The review screen shows each
one as `tagged "billing"` or `not tagged "billing"`, and a tag that does not
exist is an error: only **Add tag** creates tags.

**Add tag** puts a tag on the mail a rule matches: `tag mail from nixihost with
#servers`. To make a new tag, type its name after `#` in the description, or in the
form's **Tag** row, and choose **+ create tag** in the list. The tag is created when
you save the rule, in every account the rule covers. From then on it is in the tag
lists, search finds it (`#servers`), and you can change its name and color under
**Tag names and colors**. The tag is stored on the mail server as an IMAP keyword, so
the server must allow new keywords; another mail app may show the keyword, where
spaces are underscores, instead of the name. A rule can add IMAP tags only, not the
`reply`, `urgent`, `important` and category tags that plugins set.

The first rule that matches a message is normally the only one that runs on it. A
rule that adds a tag is the exception: the rules after it still run, and can test for
the tag it just added. Mail that was only tagged still counts as new mail.

Type `#` in the description box to pick a tag from a list. Each tag shows in its
own color, as on message rows; keep typing to narrow it, `↑`/`↓` choose,
`Tab` or `Enter` insert it (names with spaces are written `#"To Do"`), and `Esc`
closes the list. The search box offers the same list when you type `#`.

Type `!` to pick a folder the same way: `move #billing mail to !Receipts`. The
list shows the account's folders (every account's for an **All accounts** rule)
and also matches a folder's display name. A name with spaces is written
`!"My Folder"`. A `!name` that matches no folder is read as a new folder to
create when the rule is saved, as before; a shortened `!rec` that exactly one
folder starts with means that folder. A reminder at the bottom of the description
box says that `#tag` and `!folder` bring up lists and that a new `#name` can be
created.

A saved rule matches a tag by its whole name, so a rule for `#git` does not catch
`#github` mail. When you write a shortened `#git` in the description and exactly
one tag starts with it, TideMail uses that tag, and the review screen shows its
full name. An IMAP tag is matched by its keyword, so renaming it under **Tag names
and colors** does not break the rule. Corrections you made count, as in search.

Plugin tags can arrive after the mail does. A rule that asks for a tag runs
again when a plugin stores its result for a message in the inbox. A rule that asks
for a missing plugin tag (`not tagged #reply`) would otherwise be true of every
new message, so while a plugin runs automatically it waits for that result
instead of acting on arrival. If the plugin stores nothing for a message, such a
rule only applies when you run it yourself.

### Retention

Retention moves old mail out of a folder on a schedule: an alerts folder, a
newsletter folder, anything you only want to keep for a few weeks. It never
deletes anything. The mail goes to Trash, Archive, or a folder you choose, and you
decide what happens next.

Find it on the **Retention** tab of **Manage filters** (press `Tab`), or under
**Settings → Filters → Retention**. Press `n` for a new policy:

- **Account** and **Folder**: the folder to clear out; it lists the account's
  folders as you type.
- **Older than**: `14d`, `4w`, `6m` or `1y`. Days and weeks count days; months
  and years are calendar months, so `6m` on 11 December means received before
  11 June. The form shows that date as you type. A policy saved before months
  were calendar months keeps its age in days and shows it as days, such as
  `180d`; edit it to `6m` to switch.
- **Then**: move to Trash, to Archive, or to a folder you pick. It must be a
  different folder, and it must exist.
- **Keep**: starred mail and unread mail stay where they are. Both are on by
  default.

Age counts from the day the server received a message, not from its `Date`
header, so a wrong or forged date cannot make mail look old or new. A message that
was moved in from another folder keeps its original date. Retention asks the
server for the old mail, so it covers messages TideMail never downloaded; an
account with no server uses what is cached.

Saving a policy shows a preview first: how many messages are older than the age,
with the exact day it counts back to ("received before 11 Jun 2026") so you can
check the numbers with your server's own tools, how many stay because they are starred or unread, and how many would move.
`Enter` or `y` moves them now and lets the policy run on its own from then on.
Until you agree it never runs by itself, and changing its folder, age,
destination, or protections asks again.

Policies run every few hours while TideMail is open, so this is not a promise
that mail moves while the app is closed; for that, use your server's own expiry.
An automatic run moves at most 500 messages and continues soon after if more
remain, and the status line says what moved. A server's `\Deleted` mail is left
alone, and a folder that was renumbered since the search stops the run rather than
moving the wrong mail. The local copy is removed only after the server confirms.

In the list, `p` previews or runs the selected policy now, `Space` turns it on or
off, `e` edits it, `d` twice deletes it, and `l` shows the history: when each run
happened, what it moved and kept, and any error. **Run retention policies** in
Settings (`retention_enabled = false` in `config.toml`) pauses every policy.

There is no delete action. A move keeps the message's original date, so a policy
that "deleted what is older than 30 days" from Trash would act at once on mail you
had just trashed. To empty Trash on a schedule, use your provider's own setting.

### Managing folders

Gmail's standard folders appear in the System section: Sent Mail, Drafts, All
Mail, Trash, Spam, Starred, and Important. Inbox appears first under the account.
An unselectable server container does not hide its selectable subfolders.

Folders are your mail server's real folders, shown as a tree: a folder such as
`Work/Projects` sits under `Work`, and a folder with subfolders has a `▾`/`▸`
marker. If a server reports no hierarchy delimiter, its folders stay flat:
punctuation in names is literal, `n` creates at the account root, and nesting
or moving folders into/out of parents is unavailable. Reordering, renaming,
deleting, and moving messages still work. In the left pane:

- `Enter` or `Space` on a folder with subfolders collapses or expands it (the
  state is remembered). `←` collapses an open folder, or moves to its parent
  folder; `→` expands a collapsed one. A collapsed folder's unread count includes
  everything inside it. To fetch a folder that has subfolders, use `s`.
- `n` creates a folder: on a folder it makes a subfolder, on an account or
  section header a top-level folder. Type the name in the prompt row and press
  `Enter` (or `Esc` to cancel).
- `r` renames the selected folder; its subfolders come along.
- `d` deletes the selected folder from the server after asking. The prompt says
  how many subfolders go with it and that every message in them is deleted, and
  `y` or `Enter` confirms. The Inbox and system folders (Sent, Drafts, Trash,
  Junk, Archive, and Gmail's `[Gmail]` folders) can't be renamed or deleted.
- `H` hides the selected folder (and its subfolders) from TideMail's sidebar
  only; nothing changes on the server. "Show hidden folders" in the command
  palette lists them again, marked `(hidden)`, and `H` on one unhides it.
  After hiding or deleting the selected folder, TideMail loads the view now
  highlighted in the sidebar.
- "Include in Unified Inbox" (right-click a folder, or the command palette)
  adds the folder's mail to the Unified Inbox, its unread count, Needs You, and
  background sync, as if it were an inbox. The setting is local to TideMail;
  nothing changes on the server. Included folders are marked `(in Unified)` in
  the sidebar, and "Remove from Unified Inbox" takes one out again. The Inbox
  itself is always included. In the Unified Inbox and the other mixed views, a
  message that is not in an Inbox shows its folder's name (its last part, such
  as `golang` for `Lists/golang`) before its date; Inbox messages, and your sent
  mail in Waiting on Them, have no label. Waiting on Them and Snoozed gather
  mail from every folder, so their rows can name any folder. Search results
  already show `[account / folder]` after the subject, so they have no label.
  Push accounts (`sync_minutes = 0`) watch only the
  Inbox, so an account with an included folder also checks for new mail every
  5 minutes. This is useful on WEB.DE, GMX and Mail.com, which put mail from
  senders not in your address book into a separate `Unbekannt` folder.
- "Sync in background" (right-click a folder, or the command palette) keeps a
  folder current without adding it to the Unified Inbox: useful for mailing lists
  or a shared folder you only look at now and then. It syncs when the Inbox does,
  or every 5 minutes on push accounts, and is marked `(synced)` in the sidebar.
  Its mail stays out of the Unified Inbox and Needs You, and new mail there sends
  no desktop notification. Hiding the folder does not stop it; "Stop background
  sync" does. The setting is local to TideMail, and accounts that sync only when
  asked (`sync_minutes = -1`) ignore it. Each folder adds a sync every time the
  account checks for mail, so turn it on only where you need it.
- `Shift+K` / `Shift+J` walk the selected folder up or down the tree one row at a
  time, and it is shown indented while it is inside a parent. Passing a sibling
  just reorders it (the order is local to TideMail, and the move picker, `m`,
  follows it). Moving onto an open folder
  that has subfolders puts it inside, as the first child going down or the last
  going up; moving past a parent's last or first subfolder takes it out, to just
  after or before that parent. Collapsed folders are stepped over, never entered.
  Moving in or out is a real move on the server, subfolders included, and is
  refused if the destination already has a folder of the same name. The Inbox
  and system folders can be reordered but never moved in or out.
- `>` nests the selected folder under the folder just above it, as its last
  child, even if that folder has no subfolders yet (Shift+J/K can only move into
  a folder that already has some). `<` moves it out of its parent to just after
  it. Both are real moves on the server, subfolders included. While a create,
  rename, move or delete is still running on the server, further ones are
  refused with a short notice, so a quick second keypress can't act on a name
  that is changing.
  A rename or move is also refused up front if any subfolder would land on an
  existing folder, and deleting a folder is refused if a system folder (such as
  a `\Sent` subfolder) is inside it.

The command palette has matching entries: New folder, Rename selected folder,
Delete selected folder, Hide or unhide selected folder, Include or remove
selected folder in Unified Inbox, Start or stop background sync of selected
folder, and Show hidden folders.

#### Emptying Trash and Junk

Deleting messages you selected only reaches the copies TideMail downloaded, so
after a big [retention](#retention) run Trash can hold far more than the list
shows. To clear it, right-click **Trash** or **Junk** and choose **Empty Trash…**
(or **Empty Junk…**), or use **Empty Trash or Junk** in the command palette with
the folder selected. Only Trash and Junk can be emptied.

TideMail asks the server how many messages the folder holds, including mail it
never downloaded, and shows that number: "Permanently delete 1459 messages in
Trash on the server? This can't be undone." `y` or `Enter` deletes them; `Esc`
cancels. From 1,000 messages it asks once more, and only `y` confirms that
second step. It deletes exactly the messages it counted, so mail that lands in
the folder while the dialog is open stays. If the server renumbers the folder
in the meantime, nothing is deleted. There is no key for this, on purpose.
Creating a folder is also possible from the move picker with `n`.

#### Finding a folder by typing

With many folders, walking the tree is slow. Two prompts filter by typing
instead. The filter is fuzzy: the letters you type must appear in the folder's
full path in order, and spaces are ignored, so `acin` finds
`Projects/Acme/Invoices`. Better matches (letters together, at the start of a
word or path segment, or an exact piece of the name) come first.

- `G` opens **Go to folder**. It searches every account (with more than one
  account each result is prefixed with the account name) and skips hidden
  folders unless hidden folders are shown. The list starts with the views at
  the top of the sidebar: Unified Inbox, Needs You, Waiting on Them and Snoozed,
  leaving out any you turned off in Settings. So `G` then `Enter` opens the
  Unified Inbox. `Up`/`Down` (or `Ctrl+P`/`Ctrl+N`)
  choose, `Enter` jumps to the folder in the sidebar, opening any collapsed
  account or parent folders on the way, and `Esc` cancels. The command palette
  has the same action, "Go to folder".
- The move picker (`m`) lists folders in the sidebar's order. In it, `/` switches
  from the tree to a flat, filtered list
  of every folder in that account that the message(s) can move to. `Enter` moves
  straight to the highlighted folder, and `Esc` returns to the tree.

### Needs You

**Needs You**, just below Unified Inbox in the sidebar, gathers the messages in
inboxes and included folders across every account that need you: ones tagged as needing a reply,
urgent, or important. Its number is how many there are, read or not. Reading a
message does not remove it; Needs You is about what still needs doing, not what
is unread (`u` still narrows the list to unread mail).

The tags come from annotations stored by plugins (for example TideMail Smart (JEV)),
from any plugin, installed or since removed. Without such a plugin Needs You
stays empty ("Nothing needs your attention."). Opening it only reads what is
already stored: it never runs a plugin or goes online.

The most pressing messages come first: urgent, then needing a reply, then
important (a message with several of these ranks higher), newest first within
each. With threaded conversations, qualifying messages are grouped and the
parent's tags combine those messages' signals. Children show their own tags.

If a message doesn't belong there, press `X` (or choose **Dismiss from Needs
You** in the palette). The message and its tags are untouched; TideMail just
remembers not to show it here, even if a plugin later tags it again. `Ctrl+Z`
while still in Needs You brings back the latest dismissal, and **Restore to
Needs You** in the palette does the same for a dismissed message opened from
its normal folder. **Why is this in Needs You?** lists the reasons and the
annotations behind them. All the usual actions (reply, archive, delete, move,
star, mark read) work on messages here. The sidebar count updates immediately
when you archive or move messages, including during the six-second undo
window. Delete works the same way: the message and its count leave the list at once and
stay hidden through folder switches, searches and reloads while the undo window runs and
while the server works, so it cannot flicker back. Only the status-bar pill shows the
countdown. The cursor stays on its message, or moves to the next one if the focused message
was removed; `Ctrl+Z` during the countdown restores the message in place. If the server
refuses, the message returns with an error, and the cursor goes back to it if you
haven't moved since, so pressing `d` again retries the same message. On Gmail, where
one message appears under several folders, the delete also hides and then removes its
copies in All Mail, Sent Mail and labels, so it doesn't reappear when you open another
folder. If the server never answers, it is restored
after 90 seconds with a "timed out" error; the next sync shows its real state.

`d` moves a message to Trash when the account has one, and deletes it for good when
you press it in Trash. To delete a message forever without it ever sitting in Trash,
press `Alt+D` (or choose **Delete current message forever** in the command palette).
TideMail asks first: "Delete this message forever?" Only `y` confirms; `Enter`, `n` and
`Esc` cancel. After you confirm, the same six-second undo window runs (`Ctrl+Z`), and the
pill reads `delete forever pending`. When the window ends the message is erased on the
server and cannot be recovered. On most IMAP servers that is a `\Deleted` flag plus an
expunge of that one message. Gmail needs one more step, because expunging from an
ordinary Gmail folder only removes that label and leaves the message in All Mail: TideMail
moves it to Trash, finds it there by its Message-ID and expunges it straight away, so it
leaves nothing in Trash, All Mail or any label. A message with no Message-ID is not
deleted this way on Gmail (TideMail reports it instead). If the Gmail move to Trash works
but the erase fails, the message stays in Trash and the error says so. `Alt+D` does
nothing in Drafts; use `d` there.
You can delete, archive or move a message while its read/unread change is still being
saved. A message with a delete, archive or move pending ignores other changes until that
finishes; other messages remain interactive. Mailbox/account mark-all-read
is blocked if a target mailbox has a pending read or destructive operation; retry
after it finishes. While mark-all-read runs, its target mailboxes are reserved, and
deleting, archiving or moving a message there shows "still marking this folder read".
If a server-confirmed delete cannot be removed from the local cache, TideMail
reports the cache error and keeps it hidden for this session. Later list reloads
retry local cleanup without repeating the IMAP deletion.
While a delete, archive, or move waits out its undo window, the status bar shows one pill,
for example `delete pending · ctrl+z undo`. It is yellow (`#FCD05F` with `#AA7B18` text) and
drains like a fuel gauge: the drained part swaps the two yellows, so the bright part shrinks
as the six seconds run out. Plain themes use brackets and show the whole seconds left
instead. Once the undo window has passed, the pill refills to bright yellow and reads
`deleting`, `archiving` or `moving to …` with a spinner while the server confirms. When it
does, the pill fades over 0.4 seconds into the green confirmation (`#70C68E` with `#1A5E33`
text), or into a red error pill (`#DD6A6A` with `#8C1A22` text) if the action failed. Other
errors in the status bar show as the same red pill, and every other status message
(synced, marked read, starred and so on) shows as the same green pill. Plain themes wrap them in
brackets instead.

Each delete, archive or move also writes two lines to the Logs pane: one when it is sent to the
server and one when it finishes, with how long the server work took and how long the app took to
see the result. If a pill ever seems stuck, those two times show which side was slow.

**Settings → Advanced → View Logs** shows the same pane full-screen, scrollable with
`j`/`k` or the arrow keys. Press `c` to copy the whole log to the clipboard, or `s` to save it
to a file — both in chronological order (oldest first), the opposite of the pane's newest-first
display, and errors are marked with a leading `!` so they are easy to find. `s` opens the same
folder browser attachments save to, starting in your downloads folder (see **Downloads folder**
in Settings → General), so you can navigate to or select any folder; the file is
`tidemail-logs-<timestamp>.txt` and never overwrites an existing one. If that folder doesn't
exist, it saves straight to `tidemail-logs/` inside it instead of opening the browser. This log is the last 100 status-bar messages from this session, not the IMAP/IDLE sync
diagnostics TideMail keeps on disk in `fetch.log`, next to `config.toml`
(`~/.config/tidemail/fetch.log`; Windows: `%USERPROFILE%\.config\tidemail\fetch.log`).

A folder's first sync also writes `fetch-start` when it begins and `fetch-state`
once the server's message list has arrived (with how many messages and how long
it took); an incremental sync writes `fetch-state` only when that step is slow.
The normal `fetch` line is written when a sync ends, so a sync that never ends
shows its last `fetch-start` or `fetch-state` line and nothing after it. Send
that tail of `fetch.log` when reporting a sync that hangs.

### Waiting on Them

**Waiting on Them**, below Needs You, lists conversations where you sent the
latest message and are waiting for someone else to answer, across every
account. It is worked out from the conversation itself, not from plugins:
nothing is classified and nothing goes online.

- A conversation appears when its newest real message is from you (from any of
  your configured accounts' addresses, including their email aliases and
  sending identities; display names don't count) and went to
  at least one other person. First messages count; a reply beforehand is not
  needed.
- It leaves as soon as someone else's reply arrives, and returns when you
  answer again.
- On a new install, only mail you send after TideMail was first set up can
  start a wait, so the first sync of years of Sent mail doesn't fill the view
  with old, already-handled conversations. Existing installs keep their
  current waits.
- Mail in Inbox, Sent, Archive, and other folders counts, so archiving a
  conversation doesn't hide it. Trash, Spam, and Drafts are ignored.
- Mail between your own addresses, and mail only to robots or lists
  (`noreply@`, `notifications@`, `mailer-daemon@`, obvious mailing lists), is
  left out. Bounces and drafts don't change a conversation's state.
- Mail you send from TideMail appears once TideMail has fetched your Sent
  folder, which it does right after sending. Mail sent from your phone or
  webmail appears after your next sync of Sent (`s` in Waiting on Them syncs
  inboxes and Sent folders).
- The longest wait comes first. The sender column shows who you're waiting
  for (`↗ Sarah +1`); the number beside the entry counts conversations.

Press `X` (or **Stop waiting** in the palette) to stop tracking a
conversation; `Ctrl+Z` right after, or **Resume waiting**, brings it back. This
only affects the current wait: if they reply and you answer again, or you send
another nudge, the conversation appears again. Stopping never changes your
mail or any plugin annotations. **Why is this in Waiting on Them?** says when
you sent the latest message and who you're waiting for.

Waiting on Them and Needs You are independent. After you reply, an old plugin
tag may still keep the message in Needs You until you dismiss it there.

### Snooze

Press `Z` (or **Snooze** in the palette) to hide something from Needs You or
Waiting on Them until later. In Needs You it snoozes the message (or every
selected message); in Waiting on Them it snoozes the conversation; elsewhere it
snoozes messages so they stay out of Needs You. With several messages selected,
the picker opens once and snoozes them all to the same time.

| Choice | Wakes at |
| --- | --- |
| Later today | 7:00 PM today; after 5:00 PM, three hours after the next full hour |
| Tomorrow morning | 8:00 AM tomorrow |
| Tomorrow evening | 7:00 PM tomorrow |
| This weekend | 9:00 AM Saturday (next Saturday once this Saturday's has passed) |
| Next week | 9:00 AM next Monday |
| Pick date/time | any future time, typed as `YYYY-MM-DD HH:MM` (past times are refused) |

Times are your local time (daylight-saving changes keep 9:00 AM at 9:00 AM)
and are stored as absolute times.

Snooze is local to TideMail. It creates no folder on the server, doesn't move
or archive anything, doesn't change read state, and leaves plugin tags alone:
the mail stays in its normal folders. **Snoozed**, below Waiting on Them, lists
what's snoozed, soonest to wake first, with the wake time in place of the date;
`Z` there unsnoozes, and **Why is this snoozed?** shows until when.

When a snooze ends, TideMail checks the item again: it comes back only if it
still needs you or is still waiting, using whatever plugin tags it has by then.
A dismissal or Stop waiting still applies after a snooze ends; snoozing never
clears them. If someone replies to a snoozed waiting conversation, the snooze
ends at once (the conversation isn't waiting any more, though the reply may
show up in Needs You). If you write again, that's a new wait and it shows
normally. Snoozes that came due while TideMail was closed end when it starts.
There's no notification when a snooze ends; the item simply reappears.

Receipt tables keep item descriptions, quantities, and prices together, even
when the sender uses ordinary cells for headings or merges cells for totals.
Amounts align on the right. When columns would be too cramped, each row becomes
a labelled record; tables without headings use label/value pairs for two-column
rows. This adapts automatically as you resize the reading pane. Complex tables
with row-spanning cells retain the simpler text fallback.

Newsletters keep each card together: an image stays next to its heading,
description, and button, and a thin rule separates one card from the next.
Cards that sit side by side in a browser stack in reading order, left to right
and then top to bottom. Quoted and forwarded messages are not grouped.

### The new email layout (preview)

Turn on **Settings → Display → New email layout (preview)** (`html_layout = true`
under `[display]`) to see HTML mail laid out the way the sender designed it. This is
the rendering planned for TideMail 2.0, open for testing: it is the first option
in Display, and off by default.

- **Columns** sit side by side when there is room to read them, and stack in
  reading order when the pane is narrow. Images can share a row.
- **Centered and right-aligned** text stays that way, and line spacing follows
  the sender's.
- **Buttons** are drawn as solid blocks in the sender's color, and a colored
  banner keeps its background.
- **Text colors** are kept, made lighter or darker where your theme needs it.
  Page whites, blacks and grays follow the theme.
- **Every link** in the text is a terminal hyperlink. One whose text names a
  different site than it opens is followed by the real host in parentheses.
- **Tables** line amounts up on the right under a ruled heading. One that is too
  wide for the pane becomes a labelled record per row.

Text is at most 100 columns wide; **Reading width** can make it narrower.
Replies, the LINKS list, remote image blocking and the plain UI work as before.

Columns change two habits. When the focus line holds more than one link, `o` or
`Enter` lists them so you can choose. Selecting text copies straight across the
columns; to copy from one column only, open the message in your browser with
`Ctrl+B`.

To compare with the classic layout, open the command palette and choose **Switch to
the classic email layout**; the same entry switches back. If a message looks
wrong, please [report it](https://github.com/allisonhere/tidemail/issues/new/choose).

### Images

On a terminal with Kitty graphics support — Ghostty, Kitty, Rio —
images embedded in the message (CID parts, inline data URIs, and
content-location references) are drawn as real raster images inside the reading
pane. They are scaled to the pane width and to the sender's width and height,
never stretched or enlarged, and scroll, clip, and reflow with the surrounding
text. Changing the terminal font size re-lays them out for the new cell size. Remote images are blocked for
privacy: press `i` in the content pane to load them for the message you are
reading. On terminals without graphics support, every image becomes a labelled
text placeholder such as `[image: Fall sale]`, and the message stays readable.
Set `[display] images = "off"` to use placeholders everywhere, including on a
graphics-capable terminal.

To always load remote images from a sender you trust (a newsletter, say),
press `I` (Shift+I) in the content pane. TideMail loads this message's images
and adds the sender's address to `[display] trusted_image_senders` in
`config.toml`, so later messages from that address load remote images when
opened, and `Ctrl+B` opens them in the browser with images on the first press.
Press `I` again on a message from that sender to remove it; the status line says
which happened. Matching is on the exact address, ignoring case. You can also
add a whole domain by hand with an entry that starts with `@`:

```toml
[display]
trusted_image_senders = ["news@example.com", "@shop.example"]
```

When a whole domain is trusted, pressing `I` on one of its senders excludes just
that address: TideMail adds an entry starting with `!` and the status line says
the rest of the domain stays trusted. Press `I` again on that sender to lift the
exclusion. An exclusion always wins over a domain entry:

```toml
[display]
trusted_image_senders = ["@shop.example", "!marketing@shop.example"]
```

Trust is checked for each message on its own sender, so in a conversation with
several senders only the trusted ones load automatically. Senders not on the
list are unaffected: their remote images stay blocked until you press `i`.

Images supplied as MIME parts stay local even when their Content-Location is
an HTTPS URL. If a previously loaded remote image has left the image cache,
press `i` again when prompted to reload it. One message loads at most 100 remote
images, or 32 MB of them; the status line says how many could not be loaded.

Choose **Settings → Display → Reading → Images** (`Auto` or `Off`) and press
`Ctrl+S` to save. The change takes effect immediately; remote images still require
`i` to load. The setting also shows whether inline images are supported.

Inside tmux, TideMail wraps its graphics escapes in tmux's passthrough, which needs
`set -g allow-passthrough on` in `tmux.conf` (tmux 3.3+). Without it the images stay blank.
TideMail's startup probe is not sent through passthrough, so inside tmux the terminal is
recognised from the variables tmux inherited (for example `KITTY_WINDOW_ID`). If images stay
blank even with passthrough on, set `TIDEMAIL_IMAGE_PROTOCOL=kitty` as described below.

TideMail picks the graphics mode from your terminal's environment, and
recognises Herdr automatically. If that finds nothing (for example inside another
terminal multiplexer), it asks the terminal at startup whether it supports Kitty
graphics and uses them if it does, so no setup is needed. If images still show as
text placeholders in a terminal that supports them, force the choice by launching
with `TIDEMAIL_IMAGE_PROTOCOL=kitty` (or `none` to turn graphics off), for example
`TIDEMAIL_IMAGE_PROTOCOL=kitty tidemail`.

**foot and WezTerm: inline images are currently unsupported.** TideMail uses
text placeholders there because the renderer requires Kitty Unicode placeholders
and virtual placements. foot supports Sixel images, which this renderer does not
use. Email text and attachment saving still work; pressing `i` does not enable
image display in these terminals.

Search only reaches mail TideMail has cached. The first sync fetches the 100
most recent inbox messages and 25 messages from other folders, whose attachments
can make each batch much larger. Moving down past the last message in a folder
pulls the next 100 from the server, so you can page back as far as it goes.
Incremental sync also fetches at most 100 messages per page and continues through
the backlog automatically, keeping its previous sync watermark until complete.

Filter deletes remove the cached message only after the server succeeds; failures
are reported in TideMail. Remote moves refresh the destination using its server
message identifiers. Actionable links with terminal controls or Unicode line/paragraph separators are
rejected. Labels stay on one row so the displayed entry matches its activation
target. Mail text drops bare carriage returns while retaining CRLF line breaks.

## Writing mail

Attachment filenames encoded as MIME words are decoded for display, including
names in older cached mail. Saving attachments with `Ctrl+D` keeps Chinese and
other Unicode letters, digits, and combining marks. Only the last part of a name
that contains a path is used, and leading dots are removed so an attachment
cannot create a hidden file. Long filenames are shortened at a valid UTF-8
boundary, retaining short extensions.

Outlook and Exchange sometimes pack all of a message's attachments into one
`winmail.dat` file (Microsoft's TNEF format). TideMail lists the files inside it
instead, and shows the message text from it when the mail has no other. If
something in it can't be read, such as an attached Outlook message, or if the
mail's only text is in Outlook's rich text format, `winmail.dat` stays in the list.
Mail synced before TideMail could do this still shows `winmail.dat`.

`Ctrl+D` opens a folder browser for the open message's attachments, starting in your
downloads folder: the one set in **Settings → General → Downloads folder**,
otherwise `XDG_DOWNLOAD_DIR` (the environment variable, or the line in
`~/.config/user-dirs.dirs` that desktops keep it in), otherwise `~/Downloads`. Browse to
any folder and choose **✓ select this folder**. In the setting, a leading `~` and
`$VARIABLES` are expanded and a relative path is taken from your home directory; leave it
blank to follow the system folder. If the browser can't open the folder, for example
because it doesn't exist yet, attachments save to `tidemail-attachments/` inside it,
creating it. Saved logs and plugin reports use the same downloads folder.

**Opening one attachment.** `Alt+O` (or **Open attachment…** in the command palette)
opens one attachment of the open message with your system's default application,
without choosing a folder: with several attachments you pick one, with one it goes
straight on. TideMail saves a temporary copy in a private folder under your cache
directory (only you can read it) and deletes it when TideMail closes; copies left
by a crash are removed at the next start. The default application is the system's
(`xdg-open`, `open`, or Windows' own), not the browser command from Settings.

Opening a file that arrived by mail is how many attacks start, so TideMail is strict:

- Ordinary documents, images and media (PDF, common image formats, plain text and
  CSV, `.docx`, `.xlsx`, `.pptx`, OpenDocument files, audio and video) open at once.
- Everything else **asks first, with a warning**: programs, scripts, installers and
  shortcuts; Office files that can hold macros (including the older `.doc`, `.xls`
  and `.ppt`); web pages and SVG; archives; types TideMail does not recognize; and
  files that look disguised. That covers a program with a document's name (it is
  recognized by its contents), a name with hidden characters such as a right-to-left
  override, which the confirmation shows as `\u202E`, and a declared type that says
  program. Only `y` confirms; `Enter`, `Space`, `Esc` and every other key cancel.
- **Encrypted mail is never opened this way.** An attachment of a PGP or S/MIME
  encrypted message, or of a message you decrypted, would be written to disk
  unprotected, which TideMail does not do. Nothing is staged and the status line
  says why.

Over SSH or with no graphical session the opener has nowhere to show the file, and
TideMail says so; save the attachment with `Ctrl+D` instead.

Press `c` to compose a message, or `r` to reply and `Ctrl+R` to reply all (from the
message list or content pane). Reply all puts the sender (or Reply-To) in To and the
other recipients in Cc, leaving out your own addresses. Recipient names, including
Chinese and other non-ASCII names, stay readable in replies; names containing
commas are quoted to keep the address valid. Recipient lines too long for
the field scroll sideways as you type or move the cursor. Replies normally open on
the first header field; turn on **Settings → Editor → Reply opens in the body**
(`reply_focus_body = true`) to start them with the caret in the message body, above
the quote (in Vim mode, in Insert). It applies to reply and reply all, not forward,
which starts at To. With several accounts, `Shift+Tab` still walks back up through
From and the header. TideMail
saves your work as you type, including Bcc, the selected From alias, and the PGP
settings, and keeps a copy in the sending account's Drafts folder on the server
(see Draft sync below). Open Drafts
and press `Enter` or `c` to continue writing, or `d` to delete a draft. Deleting a
draft can't be undone, so `d` asks first and names the draft: `y` or `Enter`
deletes it, `Esc` keeps it. Moving to the
preview pane with `→`, `l` or `Tab` only lets you read the draft and scroll it; it does
not open the editor. `c` opens the draft under the cursor when you are in Drafts, so use
it from another folder or from the sidebar to start a new message. The preview pane
shows the first 64 KB of a very large draft and notes how much is hidden.
Drafts do not support archive, move, read/star toggles, or message selection.

**Draft sync.** Drafts are saved on this computer first, then uploaded to the account's
Drafts folder, so Gmail, webmail and your phone show the same draft you are writing here.
While a compose window is open the upload waits until you have stopped typing for about ten
seconds; closing the window uploads at once. Each upload replaces the previous server copy,
so the folder holds one copy of the draft. Editing a draft that came from the server (made in
Gmail on the web, for example) updates that draft. Discarding or sending a draft removes its
server copy too. On Gmail, which keeps a deleted draft in All Mail unless it is removed through
Trash, TideMail moves the old copy to Trash and erases it there at once, leaving nothing behind.

- **Turn it off** with **Settings → Editor → Sync drafts to the server** (`sync_drafts = false`).
  Drafts then stay on this computer, as in earlier versions.
- **PGP drafts are never uploaded.** A draft set to sign or encrypt keeps its plain text on this
  computer only. A copy uploaded before you turned that on stays on the server until you send or
  delete the draft, so turn on signing or encryption before you write.
- **Offline or failed uploads retry.** The draft stays marked as changed, and TideMail tries again
  the next time that Drafts folder syncs. Drafts written with `tidemail draft create` upload the
  same way. Only drafts edited in the last 14 days are swept up; older ones stay local until you
  edit them.
- **A draft deleted elsewhere is not brought back.** If its server copy has disappeared since the
  last sync, TideMail leaves your local copy alone until you edit it again.
- Drafts that were already on this computer are uploaded the first time they are swept after
  updating, if they were edited in the last 14 days.
Autosaves run one at a time and include edits made during an earlier save.
Closing, discarding, or sending waits for a pending save; if saving fails, the
composer keeps your text and shows the error so you can retry.

In the header rows (From, To, Cc, Bcc, Subject), `Down` and `Up` move to the next or
previous row, like `Tab` and `Shift+Tab`, except that `Up` stops at the top row. While
the recipient suggestions are open, `Up` and `Down` choose a suggestion instead. In the
body they move the text cursor.

With one sending address, compose starts in **To** so you can type immediately.
With multiple accounts or sending addresses, it starts in **From**, which works as a sender picker.
Focus it with `Shift+Tab` or `Up` from the To row, then press `Enter` or `Space` and
choose the account or one of its other From addresses. `Ctrl+U` cycles through
the same list. An additional address uses its parent account's SMTP settings,
Drafts folder, and signature, unless it is an identity with a signature of its
own. The selected address stays with a draft and queued
send, including retries. If the address is removed before a retry, TideMail
stops the send and reports that the address must be restored or the message
edited. Reopening a draft whose address was removed shows a warning and selects
the account default. Replies preselect a configured
address when it appears in the original message's To or Cc header.

In **Accounts → Edit → Sending identity**, enter additional From addresses in
**Email Alias**, separated by commas. Incoming mail for these
addresses still arrives in the account's normal Inbox.
Your mail provider must permit sending from each additional address.
An address that needs a different signature belongs under **Identities**
instead; see [Sending identities](#sending-identities).

A new message starts from your default account — the one marked `★ [default]`
in **Accounts**. Set it by highlighting an account there and pressing `Space`.
Replies and forwards ignore the default and use the account the message
arrived on. Without a default, a new message starts from the first account in
your config.

After delivery, TideMail saves a copy to the sending account's server-side Sent
folder. Submission allows up to ten minutes for attachment uploads; connection
and authentication setup remain bounded to 30 seconds. Multipart Sent copies use
the same boundaries as the submitted message.
Gmail already files SMTP submissions itself, so TideMail does not append
a duplicate there. Other providers use the server's `\Sent` folder flag, with
common names such as `Sent`, `Sent Items`, and `INBOX.Sent` as fallbacks.

TideMail waits five seconds before sending by default. Press `Ctrl+Z` during
that window to cancel delivery and reopen the draft. Change the delay under
Settings → Editor, or set it to `0` to send at once. `Ctrl+Z` never cancels a
scheduled send or one waiting to retry, so it stays free for undoing your latest
action; edit or delete those from the Outbox.

The **Outbox** has a row of its own in the accounts pane, under the Unified
Inbox — outgoing mail spans accounts the same way. Its badge counts the sends
that need you; a message passing through on its way out adds nothing to it.
Resting on the row lists what is waiting and why, and `Enter`, `Space`, or `O`
from anywhere opens the Outbox itself, where `r` retries a failed message and
`e` moves an unsent one back into compose.

The row is a doorway rather than a folder: the message pane previews it, but
archiving, starring and the other folder keys do not apply to a message that
has not been sent yet.

A send that fails does not go quiet. The status bar reports it — `retrying 1 in
Outbox` while automatic retries run, then `1 failed send in Outbox (2m)` once
they are spent — and keeps reporting it until the Outbox has nothing left
needing you. A message still inside its undo window is not a failure and says
nothing.

The time in brackets is how long that message has been waiting, which is what
tells you whether the warning is about the message you just sent or one that
has been stuck since yesterday. Both look the same otherwise.

A delivery interrupted mid-flight, which TideMail finds when it starts up
again, reads `1 unconfirmed send in Outbox` instead. That wording is the point:
the server may have taken the message before the connection went, so it is not
a failure and TideMail will not retry it on its own. Check Sent mail before
you retry one by hand.

Every attempt takes the default sending address from the account as it stands
at that moment. A queued message explicitly sent from an additional address
keeps it while that address remains configured. If a send failed because the
account's default **From** was wrong, correcting it and pressing `r`
is enough — the queued message does not have to be rewritten.

If you send while offline, the message waits in the Outbox. TideMail tries again
every minute and sends it once there is a connection, however long that takes.
Attempts made offline do not count toward the maximum. After the computer wakes
from sleep, anything that came due meanwhile is sent right away. TideMail has to
be running to send; otherwise the message goes out the next time you open it.

Other failed deliveries retry after one minute. The maximum attempt setting includes
the first try; it defaults to `3`, and `1` disables automatic retries, also when
offline. An interrupted delivery is marked uncertain because the server may have accepted
it. Check Sent mail before manually retrying an uncertain message, with `r`;
editing one with `e`/`enter` asks the same way, since it gives up the record
that an unconfirmed delivery existed. A send that
is still running, such as a large upload, is left alone by a second TideMail or
`tidemail outbox process` for 15 minutes before it is treated as interrupted.

When replying, the quoted original is editable text inside the message body;
there is no separate expand/collapse control in compose.

The compose window expands with the terminal up to 110 columns and 48 rows,
with the extra space available to the message editor. The header fields carry
their own labels, so there are no group titles above them.

The footer is always three rows, so the message body never changes height as
focus moves, Find opens, or a status message appears. The first row shows state:
the Vim mode or command line and status messages on the left, and the PGP
**Sign**/**Encrypt** toggles (`●` on, `○` off) and the `⁂ sig` marker on the
right. The second row holds the message actions and never changes with focus:
Send, Commands (`Ctrl+P` opens the command palette), Sender, and Templates. The
third row starts with Cancel, then Grammar and Spell, which work from any field
and stay in place, followed by the focused field's keys as a group — Find,
Copy, and Cut in the body, or Pick sender on From. With Vim keys on, the body's
keys follow the Vim mode instead: `/` find, `y` yank, `p` put, and `u` undo in
Normal; `y`, `d`, and `c` in Visual; Run, `:w`, and `:q` on the command line;
none in Insert. Outside Normal, `Esc` is labeled Normal because it returns
there rather than cancelling. `Esc` always opens the last
row, here and in the sender picker and Find footers. Shortcuts show the
key in a rounded pill with the action beside it, lined up in columns; the Esc
pill uses the theme's error color and Send its success color. Rounded pills use
the same Nerd Font glyphs as rounded message tags; plain (VT52) themes use
bracketed keys instead. Narrow windows drop the least important hints rather
than wrapping; every shortcut stays listed in help (`?`) and the palette.

The standard editor is on by default. Use Shift with the arrow keys to select
text, `Ctrl+C`/`Ctrl+X`/`Ctrl+V` for the system clipboard, `Ctrl+Z`/`Ctrl+Y` for
undo and redo, and Ctrl with the arrow keys to move by word.

The compose body soft-wraps at word boundaries, falling back to character
wrapping for long words and URLs. It reflows when resized or maximized without
adding line breaks to your message or saved draft. Hard line breaks and blank
lines stay as entered. To wrap at the edge of the pane instead, turn off
**Settings → Editor → Wrap at word boundaries** (`compose_word_wrap = false`).

Press `Ctrl+F` in the compose body to open Find. Matches highlight as you type;
`Enter` or `F3` goes forward, `Shift+F3` goes backward, and navigation wraps.
Press `Ctrl+R` inside Find to show Replace and focus the replacement field
immediately. Press it again to hide Replace and return focus to Find. `Enter`
in Replacement changes the current match and advances, and `Alt+Enter` replaces
every match as a single undo step from either field. `Alt+C` toggles match case
and `Alt+R` toggles regex. Each pill shows its key (`Replace ⏎`, `All ⌥⏎`,
`Aa ⌥C`, `.* ⌥R`), so nothing needs Tabbing onto; `Tab`/`Shift+Tab` still cycle
the fields and pills if you prefer. Narrow windows drop the key labels from the
pills first. `Esc` closes
Find without closing compose or undoing replacements. Copy/cut operate on the
whole focused search field; paste inserts at its caret. Find takes over the
footer rather than the body: the Find row (and With row while replacing) sit
above the keys for the focused control, and the body keeps its full height. The
bar is compact: the inputs share one width (up to 40 columns), and the match
count sits above Replace with the `Aa`/`.*` toggles above All. Replace and All
are pills, dimmed when there is nothing to replace; a toggle that is on shows as
a tinted pill and one that is off as plain text. `No results` shows in the
theme's error color. Focus moves only the `▌` rail and the accent pill. In the
message, the current match is solid accent and the others are softly tinted,
leaving underlines to spell check. A regex or replacement error shows
in full on its own footer row. Long queries scroll to keep the input caret visible.

Search is literal and case-sensitive by default; use the `Aa` control to ignore
case. **Settings → Editor → Advanced regex search** (off by default;
`display.compose_search_regex`) reveals the optional `.*` toggle. Enabling the
setting does not activate regex. Regex uses Go syntax and supports replacement
captures (`$0` for the whole match, `$1`, `${name}`). Anchors `^` and `$` match
each logical line, independently of visual wrapping; `\A` and `\z` match the
whole document's boundaries. Use `(?-m)` to disable multiline mode explicitly.
For example, replacing `^> ` with nothing strips the quote prefix on every line.

In regex replacements, write `$$` for a literal dollar: replace `cat` with `$$5`
in `price cat` to get `price $5`. References to nonexistent capture groups show
an inline replacement error and block Replace and All without editing the draft.
Valid optional groups that did not participate in a match expand to empty.
Use `${1}suffix` for group 1 followed by text; `$1suffix` is a group name.
Invalid patterns also show an error and cannot replace text. In literal mode, replacement dollar signs and backslashes stay literal.
Empty queries cannot replace text. Searches cover the whole body, including
quoted text. In Vim Normal mode, `/` and `?` preview searches; Enter accepts,
Esc restores the prior position, and `n`/`N` repeat/reverse the search direction.
Vim `:s` and `:%s` substitution commands are not supported.

Enable Vim keys under Settings → Editor if you prefer modes, motions, counts,
operators such as `dw`, `cw`, and `dd`, and a command line. `:w` sends the
message, while `:q` cancels it. In the body, `Ctrl+D` and `Ctrl+R` belong to the
editor in Vim mode (`Ctrl+R` is redo), so they don't send the message or remove
an attachment there. Send with `Ctrl+S` or `:w`; remove an attachment with
`Ctrl+R` from a header field, or with **Remove last attachment** in the command
palette.

Replies and forwards quote the readable text of an HTML message, not its markup,
and a forward keeps the original's attachments.

### Sending identities

An identity is another From address on an account that has signatures of its
own, like Thunderbird's identities. Use one when a single mailbox sends for
several businesses or roles and each needs its own signature. It stays one
account: the mailbox syncs once, and there is one entry in the sidebar.

In **Accounts → Edit → Sending identity**, move to **Identities** (under
**Email Alias**) and press `Enter`. The list shows each identity's address and
which signatures it sets:

- `a` adds an identity, and `e` or `Enter` edits the selected one.
- `d` removes it after asking; `y` confirms.
- `Shift+J` and `Shift+K` move it down and up. The order is the order of the
  compose From picker.
- `Esc` goes back to the account form.

The editor has three rows. **From** is the address the identity sends as.
**Signature** is a multi-line box like the account's: `Enter` makes a new line.
**HTML Signature** takes an `.html` file; press `Alt+F` to browse. Leave either
signature blank to use the account's for that part. `Ctrl+S`, or `Enter` on the
last row, keeps the identity, and `Esc` drops the changes you made to it.

The editor refuses a From that is not one email address, that is the account's
own From (or its login, when From is blank), that is already an **Email Alias**,
or that another identity uses. Addresses are compared without display names or
case. An HTML file goes through the same checks as the account's
[HTML signature](#configuration-files).

Identity changes are kept with the account form and saved with `Ctrl+S` like
every other field; `Esc` on the form discards them. Saving checks the identities
again, since the From or the aliases may have changed in the meantime.

In compose, identities appear in the From picker after the account's aliases.
Sending as one places its signature at the `⁂` marker. A reply to mail
addressed to an identity selects it, and reply all leaves your identities off
Cc. **Email Alias** addresses keep the account's signature. Your mail provider
must permit sending from each identity's address.

In `config.toml` an identity is an `[[account.identity]]` table under its
account. See [Configuration files](#configuration-files).

If a send as an identity fails with an error such as `550 Verification failed
for <name@example.com> … Sender verify failed`, the mail server does not accept
that address as a sender: it checks that the address exists on its own domain.
Create the address at your provider first (a mailbox, a forwarder, an alias or
a verified "send mail as" address, depending on the provider), or give the
identity an address that already exists. The message stays in the **Outbox**
as a failed send; press `O` to open it and `r` to retry once
the address works. TideMail cannot tell ahead of time whether the provider will
accept an address, so the editor checks only that it is a valid, unused address.

### Templates

Press `F6` in compose (the footer shows `f6 templates` in every field) to open
the template picker: canned replies you can insert at the cursor. The built-ins
are **Thanks**, **Got it**, **Out of office**, **Propose a meeting**, **Polite
decline** and **Follow up**. Choose one with `←`/`→` or `↑`/`↓` (the highlighted
template is previewed in the message area, tags shown as written) and press
`Enter` to insert it as one undo step. The subject is set only if it is empty.
Without an `F6` key, use **Insert template…** in the command palette.

- `e` edits the highlighted template in place: `Ctrl+S` saves it, `Esc`
  discards the edit. Editing a built-in saves your own copy, which replaces it.
- `n` saves the message you are writing as a new template: type a name and
  press `Enter`. Quoted text in a reply or forward is left out. Names can't
  repeat, start with `.`, or contain `/`, `\` or `:`.
- Tags are filled when you insert: `{first_name}` (first word of the first
  recipient's display name, or "there"), `{name}` (the full display name),
  `{my_name}` (the sending account's name) and `{date}` (today). Unknown tags
  stay as written.

Templates are plain files. Any `.md` or `.txt` file in the `templates` folder
next to `config.toml` (`~/.config/tidemail/templates`) is a template named after
the file without its extension, and a file named like a built-in replaces it.
A file may start with a `---` block holding `subject: ...`; the rest is the
body. Files over 64 KiB, hidden files and files that are not UTF-8 text are
ignored. `tidemail templates list` and `tidemail send --template NAME` use the
same templates; see the [command line](cli.md).

## Contacts

Press `C` to open Contacts. Press `n` to add someone, `f` to browse addresses
found in your mail, `i` to import vCards, or `x` to export `contacts.vcf`.
Select contacts with `Space`, then press `c` to write to them.

In the import picker, choose a `.vcf` file, or choose the first row, **import
every .vcf file in this folder**, to read a whole address book at once (a
vdirsyncer or Nextcloud folder, for example). Subfolders are not searched. Press
`.` to show hidden files and folders such as `~/.contacts`. A card with no email
address cannot be saved, so the import tells you how many it skipped, and a
file that cannot be read is counted without stopping the rest.

Compose suggestions show saved contacts before addresses gathered from your
mail. A name containing a comma, such as "Doe, John", is inserted in quotes so
the recipient stays valid, and a comma inside quotes does not split the
recipient you are typing. To search an address book TideMail does not hold (CardDAV, khard and the
like), install a plugin that declares the `contacts_read` permission, name it
with `provider = "<plugin id>"` under `[contacts]` in `config.toml`, then press
`Ctrl+T` in To, Cc or Bcc. The text you typed goes to the plugin, and its
matches join the suggestions. They are never saved, and nothing runs while you
type. vCard imports and exports include names, email addresses, phone numbers,
organizations, titles, and notes. Adding or importing an address you already
saved fills in missing details but never blanks a saved name; edit the contact
to clear it.

## Passwords and API keys

TideMail stores IMAP and SMTP passwords, AI API keys, OAuth refresh tokens, and
the secret of your own Google client, if you set one up, in the system keychain. It uses `secret-tool` on Linux and the `security`
command (Keychain) on macOS. When TideMail starts, it loads any blank
password, API key, or refresh token from the keychain. If the keychain asks you
to unlock it or to allow the read, TideMail waits up to a minute for your answer
before its screen appears, and says so in the terminal. Cancel the prompt to
start without saved passwords. Saving Settings moves
loaded secrets into the keychain and clears them from the config file.
With GNOME Keyring, TideMail asks you to unlock it only if it has a secret saved
there or is about to save one. When you save a password or API key, TideMail waits
up to a minute for you to unlock the keyring, or to choose a password for a new one.
If it stays locked, the password is saved in the config file as plain text and
TideMail says so; save the account again with the keyring unlocked to move it.
To never use the keychain, start TideMail with
`TIDEMAIL_DISABLE_KEYRING=1`; secrets are then kept in the config file.
The key for an **OpenAI-compatible** server is kept per address: a key saved for
`https://openrouter.ai/api/v1` is only ever sent there, and pointing the provider
at another server looks up that server's own key instead.

Headless commands, including `tidemail send` and `tidemail outbox process`,
also save rotated OAuth refresh tokens to the keychain. If a replacement token
cannot be saved, authentication reports an error instead of continuing silently.
Keep credential storage available when running these commands unattended.

If `secret-tool` is unavailable on Linux, or `security` can't reach an
unlocked keychain on macOS, TideMail writes these secrets to
`~/.config/tidemail/config.toml`. Keep that file private. On macOS, a password
or API key longer than about 3,000 bytes can't be handed to `security` and
stays in that file too. Windows has no keychain support yet, so it always stores these
secrets in `%USERPROFILE%\.config\tidemail\config.toml`.

- Gmail: Google Account → Security → App passwords (requires 2-Step Verification),
  or sign in with OAuth (below)
- Outlook.com / Microsoft 365 / Exchange Online: OAuth only — pick the **Outlook**
  provider and sign in (below); Microsoft no longer accepts passwords here
- Yahoo: Account Security → Generate app password
- iCloud: Apple ID → Sign-In and Security → App-Specific Passwords
- On-premises Exchange or any other server: **Custom** provider with your normal
  username and password (basic auth over TLS)

If you expose an app password, revoke it and create a new one.

**Reading passwords from a password manager.** Instead of storing a password,
an account can name a command that prints it, like msmtp's `passwordeval`. In
the account form, type the command in the **Password cmd** row under
**Password**, for example `pass show mail/work`, and leave **Password** empty.
If SMTP uses a separate password, use the **SMTP Pass cmd** row under
Advanced. In `config.toml` these are `password_command` and
`smtp_password_command`:

```toml
[[account]]
name = "Work"
user = "me@example.com"
password_command = "pass show mail/work"
smtp_password_command = "pass show mail/work-smtp"   # optional
```

TideMail runs the command with `sh -c` (`cmd /C` on Windows) and uses the
first line it prints, so `pass show` works as it is, notes included. Any tool
with a command line works the same way: `rbw get`, `bw get password`,
`op read op://Private/Mail/password`, `secret-tool lookup …`, or a script of
your own.

TideMail asks for each password once per session:

- **When TideMail starts**, it runs the commands before the screen opens, so a
  terminal pinentry or password prompt works normally. TideMail first says
  which account the password is for, so you know whose prompt follows.
- **`tidemail` commands** run a password command only when they connect to
  the server, for example to send. Commands that read the local cache, such as
  `tidemail messages` or `tidemail accounts list`, never run it, so an AI agent
  that reads your mail does not wake your password manager.
- **The password is kept in memory** for the rest of the session. Connections
  that start together share one run, so you see one unlock prompt, not one for
  each connection.
- **If the server rejects the password**, TideMail forgets it and runs the
  command again at the next connection. A password you change in your password
  manager is picked up without a restart.
- **If the command fails**, for example because you cancelled the unlock
  prompt, background sync waits 30 seconds before it asks again. Saving or
  testing the account in the form always runs the command again.
- **When you save or test the account in the form**, the command runs behind
  the TideMail screen first. If it fails there, for example because it asks
  for a passphrase on the terminal, the screen steps aside, the command runs
  again with the terminal, and the screen comes back. So
  `openssl enc -d -aes-256-cbc -pbkdf2 -in pass.txt.enc` or
  `gpg --decrypt pass.txt.gpg` with a terminal pinentry works there too.

The command has two minutes to finish. A command that runs later in the
session, after a rejected password, has no terminal, because the TideMail
screen is using it. A command that needs to ask on the terminal fails at once
then, and the account shows its error: press `M`, open the account and press
**Test** or save it to enter the passphrase, or restart TideMail. A graphical
pinentry still works at any time.

The command takes precedence over a saved password. The password it prints is
never written to the keychain or `config.toml`. If the command fails or prints
nothing, TideMail does not fall back to an old saved password: the account's
connection error gives the command's error, and the account cannot connect
until you fix the command (press `M` and edit the account). A failed SMTP
password command also does not fall back to the account password. While a
command is set, the form never shows the password it printed, and the
**Password** row is not used. Password commands have no effect with OAuth
sign-in.

**Typing a password in a window of its own (optional).** On the account form,
press `Alt+P` on the Password row to enter the password in your desktop's
native dialog (`zenity` or `kdialog`, whichever is installed) instead of the
terminal field. The password never appears in a command line or log, and
Cancel leaves the stored password unchanged. The dialog is not offered over
SSH, without a display, or when neither program is installed; the terminal
field always works.

Gmail currently requires an app password while Google approval is pending. Turn
on 2-Step Verification, generate one at
[myaccount.google.com/apppasswords](https://myaccount.google.com/apppasswords),
then paste it into the password field in the account manager (`M`) and save with
`Ctrl+S`.

### Gmail OAuth sign-in

Google OAuth is temporarily unavailable while TideMail's Google app awaits
approval. The account form and a first install both call this out. Use a Google
App Password instead.

An account that already signs in with Google keeps working until Google ends that
sign-in, which can happen after 7 days. TideMail then says **Google sign-in
ended**, and the account needs an App Password: press `M`, choose the account,
press `e`, enter the App Password in **Password** and save with `Ctrl+S`.

Developers can preview the Gmail App Password-only account form without changing
saved credentials:

```sh
go run . --disable-google-oauth
```

See [Development flags](flags.md) for the behavior and other UI preview options.

### Outlook OAuth sign-in

The **Outlook** provider covers Outlook.com, Hotmail/Live, and Microsoft 365 /
Exchange Online mailboxes. Microsoft retired basic auth for all of these, so the
account signs in with OAuth. TideMail
uses Mozilla Thunderbird's shared public client ID, which is already consented
for IMAP/SMTP and needs no verification.

1. In the account manager, add an account with provider **Outlook**, leave the
   **Auth** row on *OAuth*, and press `Ctrl+O`.
2. Thunderbird's client can't use the device-code flow, so TideMail copies a
   sign-in URL to your clipboard. Open it, sign in, and you'll land on an
   unreachable `https://localhost` page. Paste that page's URL (or the `code=`
   value from it) into the **Code** field and press Enter.
3. Save with `Ctrl+S`. IMAP and SMTP authenticate with XOAUTH2.

To use your own Azure app registration instead (which enables the device-code
flow — a short code you approve at `microsoft.com/devicelogin`), register a
"Mobile and desktop" app with the `offline_access`,
`https://outlook.office.com/IMAP.AccessAsUser.All`, and
`https://outlook.office.com/SMTP.Send` delegated permissions, then set
`TIDEMAIL_MS_CLIENT_ID` (or `ms_client_id` under `[oauth]`).

Microsoft 365 work/school tenants often disable IMAP entirely; an admin must run
`Set-CASMailbox -ImapEnabled $true` for the mailbox.

### On-premises Exchange Server

A self-hosted Exchange server (2016/2019/Subscription Edition) is **not** the
Outlook provider — it does not authenticate against Microsoft's cloud. Use the
**Custom** provider:

- IMAP host: your Exchange server's hostname, port 993, TLS
- SMTP host: the same server, port 587 (STARTTLS) or 465
- Username: your login (often `DOMAIN\user` or your UPN)
- Password: your normal mailbox password

On-premises Exchange still accepts basic auth over TLS — Microsoft only removed it
from Exchange Online. TideMail speaks XOAUTH2, PLAIN and (for SMTP) LOGIN only, so it
cannot connect to an on-prem server whose admin has disabled basic auth and requires NTLM or
Kerberos (GSSAPI).

## Configuration files

TideMail stores its config in `~/.config/tidemail/config.toml` and its SQLite
cache in `~/.local/share/tidemail/mail.db`. Set `XDG_DATA_HOME` to use a
different cache location. The directory is private to you (`0700`, the database
`0600`); TideMail tightens an older, world-readable cache when it opens it. The update checker's own state (when it last
checked, and which version you dismissed) is kept in `mail.db`, not in
`config.toml`, so a config file under version control doesn't change every time
TideMail checks for updates.

Example configuration:

```toml
theme = "catppuccin-mocha"
# Used only when theme = "match-system": follow the desktop light/dark setting.
theme_light = "catppuccin-latte"
theme_dark = "catppuccin-mocha"
default_account = "8f43c9e644384bd5a25a27ff0d9c2701"

[display]
send_delay_seconds = 5
send_max_attempts = 3
images = "auto"  # "auto" (inline + blocked remote), or "off" (text placeholders)
html_layout = false  # true draws HTML mail with the new 2.0 layout (preview)

[[account]]
id = "8f43c9e644384bd5a25a27ff0d9c2701" # generated by TideMail; do not copy or edit
name = "Personal"
imap_host = "imap.example.com"
imap_port = 993
imap_tls = true
smtp_host = "smtp.example.com"
smtp_port = 587
smtp_tls = true
user = "alice@example.com"
auth_method = "password"  # "password" (default) or "oauth2"
password = "app-password"
from = "Alice <alice@example.com>"
signature = "Alice\nSent with TideMail"
sync_minutes = 0  # 0 = push (IDLE), N = poll every N min, -1 = manual only
mail_format = "html"  # "html" (default), "plain", or "match" (plain unless answering HTML)

[[account.identity]]                      # optional, one table per identity
from = "Alice <alice@side.example>"
signature = "Alice\nSide Projects"        # blank uses the account's
signature_html_file = "~/sigs/side.html"  # blank uses the account's
```

Each `[[account.identity]]` belongs to the `[[account]]` above it and is written
by the **Identities** list in the account form (see
[Sending identities](#sending-identities)). An identity whose `from` is not an
email address is skipped with a warning when TideMail starts, and the account
form will not save the account until it is fixed.

`smtp_user`, set from the **SMTP User** row under Advanced in the account
form, overrides `user` for SMTP authentication only — IMAP always logs in as
`user`. Leave it blank and TideMail reuses `user` for both. This is for the
rare account where the two differ, such as a Microsoft 365 shared mailbox
accessed by delegation: IMAP accepts the shared address, but SMTP must
authenticate as the delegate's own account (`user = "shared@example.com"`,
`smtp_user = "me@example.com"`), the same split Thunderbird and Outlook expose
as a separate outgoing-server login.

`smtp_password`, set from the **SMTP Password** row under Advanced, does the
same for the password: it overrides `password` for SMTP authentication only,
and a blank one reuses `password`. Use it when your provider issues a separate
password for sending, such as one app password per protocol, or when the
submission server authenticates against a different backend. TideMail keeps it
in the system keychain under its own per-account entry (like `password`), only
writing it to `config.toml` when no keychain is available. Emptying the row and
saving removes it from the keychain, and deleting the account removes it too.
It has no effect with OAuth sign-in. To read the SMTP password from a password
manager instead, use the **SMTP Pass cmd** row below it
(`smtp_password_command`); see [Passwords and API keys](#passwords-and-api-keys).

`from` is the **From** row in the account form. Give it an address —
`alice@example.com` or `Alice <alice@example.com>` — or leave it blank to send
as `user`, which works only when `user` is itself an address. A display name on
its own is not enough: the account form refuses to save one, because SMTP has
no address to send from and would only fail once the message was already
queued.

The compose body is Markdown. It is sent as HTML, with the text you typed as the
plain-text part. The GitHub-flavored extensions work: pipe tables, `~~strikethrough~~`,
bare web addresses that become links, and `- [ ]` task lists (shown as checkboxes,
which some mail programs hide).
In HTML mail, text that will be sent as a link is underlined as you write: web and
email addresses, and the label of a Markdown link. Nothing is underlined in plain
text mail or inside code, where no link is made.
HTML tags you type or quote are not interpreted: they arrive as the text you see.

### Plain text mail

Mail is normally sent as HTML with a plain text copy inside. To send plain text
only, as many mailing lists ask, press `Alt+T` in compose or choose **Send as plain
text** in the command palette; the same key switches back. The footer shows
`plain text` while it is on, and drafts keep the choice.

To set what an account starts with, open it in the account manager (`M`) and
change **Format** with `←`/`→` (`mail_format` in `config.toml`):

| Format | `mail_format` | New messages | Replies and forwards |
| --- | --- | --- | --- |
| HTML | `"html"` or not set | HTML | HTML |
| Plain text | `"plain"` | Plain text | Plain text |
| Match | `"match"` | Plain text | HTML if the original has it, otherwise plain text |

Changing the sender changes the format too, until you pick one yourself with
`Alt+T`. Plain text goes out as you typed it, Markdown marks included. Lines
longer than 72 columns wrap at a space when the message is sent; quotes, tables,
indented or fenced code and links are left whole. The account's text
signature is used, never its HTML signature file.

### Signatures

A standalone `⁂` in the compose body marks where your signature will be inserted
when sending. New messages, replies, forwards, and email-link compositions include
it automatically; in replies and forwards it appears before quoted correspondence.
Move the symbol to change placement, or delete it to send without a signature.
The actual signature stays out of the editor and uses the sending account selected
when you send, or the identity's signature when you send as an
[identity](#sending-identities). An empty signature simply removes the marker.

Keep at most one marker, in its own paragraph with blank lines around it. Spaces
or tabs around it are allowed unless indentation makes it a Markdown code block.
The symbol is reserved in the interactive body: embedded, duplicated, quoted, or
code-block markers stop sending with an error rather than being removed silently.
A `⁂` inside the original message is shown as `⁎` in the quoted text of replies and
forwards, so it is never mistaken for a marker. Saved templates never include the marker; one inserted into a message that already has it is dropped. Drafts preserve the body as edited; reopening never adds a marker. A draft without
a marker, including an older draft or a draft created through the CLI, sends
without an automatically added signature from the inbox composer.

Headless `send` and the separate CLI wizard retain their existing signature flags
and choices; they do not interpret `⁂` as a marker. Queued messages already contain
the prepared signature, so retries do not add it again.

The signature is a multi-line box in the account form — press `Enter` for a new
line, `Tab` to move on, and `Ctrl+S` to save without leaving it. Arrow keys walk
its lines and step to the next field at the top and bottom. Editing the file by
hand works too; a TOML multi-line string is easier to read than escapes:

```toml
signature = """
Alice
Sent with TideMail"""
```

**HTML signature.** Under the signature box, **HTML Signature** takes the path to
an `.html` file (for example `~/signature.html`; config key
`signature_html_file`). Type or paste the path, or press `Alt+F` on that row to
browse: `Enter` opens a folder or chooses a file, `←` goes up, `Esc` goes back.
The file's contents replace the text signature in the HTML part of the message;
the text signature remains the plain-text part, so keep both. A fragment is sent
as written; for a whole HTML document only the contents of `<body>` are used.
The file must end in `.html` or `.htm`, be under 64 KB, and contain HTML. Because
its contents go out in every message, TideMail refuses other files (a key or a
config file chosen by mistake, for instance) and any HTML with `<script>`,
`<iframe>`, `<object>`, `<embed>` or `<form>`, `on…` event attributes, or
`javascript:` links. The browser shows the reason and stays open; saving the
account checks again. The file is read and checked again when you send, so edits
apply immediately. If it has been moved, deleted, or no longer passes, the send
is refused with a message rather than going out unsigned. Images must use absolute `https://` URLs;
local paths and many embedded images do not display for recipients. PGP-encrypted
messages are unaffected.

`auth_method` is set for you: it becomes `"oauth2"` once you complete a `Ctrl+O`
sign-in for a Gmail/Outlook account, otherwise `"password"`. The refresh token
and password live in the system keychain, not this file. An account never
switches to OAuth on its own — a leftover keychain token cannot promote it.

`default_account` names the account a new message is sent from, and the account
TideMail focuses at startup. It holds an account `id`, not a position, so
renaming or reordering accounts never moves it. Delete it, or the account it
names, and TideMail falls back to the first account and opens on the Unified
Inbox. `Space` in **Accounts** writes this line for you.

The order of the `[[account]]` blocks is the order accounts appear in: the
sidebar, the account list, and the `Ctrl+U` sender picker in compose. Reorder
them here, or with `Shift+J` and `Shift+K` in **Accounts**.

The generated account `id` links this block to cached mail, drafts, queued mail,
and keychain credentials. It stays fixed when the display name changes. TideMail
adds missing IDs on upgrade and first saves the original file as
`config.toml.pre-account-ids.bak`.

If `config.toml` is malformed or an automatic migration cannot be saved,
TideMail stops instead of starting with defaults that could overwrite the real
settings. The startup error names the exact config path and the parse or
permission problem to fix. If an account's cached folders no longer have a
matching config block, affected actions stop with a status-line explanation;
open **Accounts** and re-enter that account's server details.

### Plugins (experimental)

TideMail can run external plugins placed in
`$XDG_CONFIG_HOME/tidemail/plugins/` (or `~/.config/tidemail/plugins/` when
`XDG_CONFIG_HOME` is unset).
When any are installed, the command palette (`:`) gains **Plugins
(experimental)**, a read-only list of installed plugins, and **Run plugin**.
Plugins receive a message's sender, recipients, subject, date, and flags, never
its body, and they never change your mail. The one exception is a PGP plugin,
which you install for that purpose (see
[PGP encryption and signing](#pgp-encryption-and-signing)).

The command hints at the bottom of **Settings → Plugins** wrap to fit the pane.

**Installing plugins.** Open **Settings → Plugins** (or the command palette's
**Browse available plugins…**) and press `b` to list the official plugins from
the [tidemail-plugins](https://github.com/allisonhere/tidemail-plugins)
repository. Select one and press `i` to install it, `u` to update it when a
newer version exists, or `x` to remove an installed one. TideMail asks first and
shows what the plugin will be able to do; it downloads from GitHub, checks the
download against a list signed with TideMail's release key, and never runs the
plugin while installing. The new plugin
appears in the list straight away, with automatic processing still off. The
list is fetched only when you open it. Plugins from elsewhere can still be
copied into the plugins directory by hand.

**Run plugin** runs a plugin you choose on mail, whether or not it has already
been classified, for example after updating a plugin or changing its settings.
Press `p` in the message list or reader, or use the command palette. The
picker lists each plugin by name with a short description of what it does;
you pick once:

- **Run plugin on current message…** runs it on the message you are on and
  opens a result card that explains what the plugin found in plain words:
  for example **Newsletter · low priority**, followed by a short **Why**.
  Type, priority, confidence, raw tags, and technical information live under
  `d` **Details**; press `d` again to go back and `Enter` or `Esc` to close.
  When TideMail itself finds an unsubscribe option in the message, the card
  says **Available — press u**. `u` uses the same safe flow as `Ctrl+U` in the
  reader: TideMail shows the destination and requires confirmation before a
  web unsubscribe, or opens a prefilled unsubscribe draft for email links.
  Otherwise the card says **No unsubscribe option**. The plugin never receives
  the unsubscribe link and cannot unsubscribe on its own. If the plugin found
  nothing new, the card says **No changes**; if it failed or took too long, the
  card says so in plain words, with the technical reason under Details.
- With messages selected (`Space`), the same command reads **Run plugin on N
  selected messages…** and runs on the selection (asking first for 10 or
  more).
- **Run plugin on all N messages in Inbox…** (or the current folder, Unified
  Inbox, search results, Needs You, Waiting on Them, or Snoozed) runs on every
  message the list currently shows. It always asks first, with the count.
  Only mail already in TideMail's cache is used; nothing is downloaded.

After you have run a plugin, the palette also offers **Run *name* again**, which
skips the picker.

Several messages run one at a time, with progress on the status line
(`running on 312 messages in Inbox… 87 / 312`), and end with one summary card:
how many were processed, changed, unchanged, or failed, and what the plugin
found (for example **Newsletter 9**, **Automated sender 2**). Failure reasons
are under Details. A failing message does not stop the run, and its earlier
annotations are kept. **Cancel plugin run** in the palette stops a run; quitting
TideMail stops it too. The run works whether or not the plugin processes new
mail automatically, and does not affect that.

A plugin that also declares the `annotations` permission can attach short
notes to a message, such as "needs reply" or "category: github". TideMail
stores them in its local cache and shows them as tags in message rows. When
enabled, they also appear below the date and sender in the content pane:
`↩ REPLY`, `! URGENT`, `◆ IMPORTANT`, and the category name (`GITHUB`). On
narrower screens tags shrink to their
symbols, with the category becoming a single glyph chosen for that category
(`↩ ◆ ⚙` for github), then to a plain `#github`, or disappear before the
subject does. Each plugin run replaces
that plugin's notes on the message; a successful run with nothing to say
clears them. **Message annotations** in the palette lists all of a message's
annotations. Running a plugin can move messages into or out of Needs You at once;
snoozed messages stay snoozed, and Waiting on Them does not use annotations.

### Local classification corrections

Press `e` to open the classification editor. You can also
search the command palette for **Edit tags / Correct classification**, or press
`e` in **Message annotations**.
Use `↑`/`↓` to choose a field, `←`/`→` to choose a value, and `Enter` to save it. You can correct needs reply, urgency,
importance, or category. A correction overrides every plugin for that field,
while the original plugin annotations remain visible. **Use plugin decision**
or **Reset all corrections** removes the local decision. Corrections survive
plugin reruns, annotation cleanup, and plugin removal. They are not sent to Jev, TypeSafe, or any plugin with a message. Deliberately
selecting a Thunderbird-compatible category also saves its tag to the mail
server, as described above.
The one exception is report plugins that declare permission to read
classifications (`annotations_query` and `analytics_read`). Those can see a
message's current classification, including that it came from your
correction. Reports with `analytics_read` also see corrected categories as
part of category totals.

Choose how tags look under **Settings → Display → Appearance → Message
tags**:

- **Show tags in message header**: turn the content-pane tag row on or off;
  message-list tags are unaffected.

- **Tag style**: use `←`/`→` on the single picker to choose **Pills (Square)**,
  **Pills (Round)**, **Pills (None)**, **Compact**, **Plain**, or
  **Glyph Pills (Round)**, or **Tag icons**. The picker
  names and previews every choice. Square pills pad each side, Round uses
  rounded caps (needs a Nerd Font), and None removes the padding. Compact uses
  colored text such as `↩REPLY #github`; Plain uses uncolored
  `[REPLY] [github]`. Glyph Pills (Round) shows only the matching category
  glyph (for example, ⚙ for GitHub or ✉ for newsletters) inside rounded
  colored pills, even when full labels would fit. Unknown categories use ●;
  disabling icons uses ASCII markers. On narrow rows the caps may drop to
  preserve subject space. Tag icons uses a colored tag glyph, or `#` with icons disabled.
- **Tag colors** opens an editor for the background and foreground of each
  tag: needs reply, urgency, importance, the default category color, and the
  known categories (github, shipping, security, suspicious, calendar,
  newsletter, support, social, billing, receipt, notification, personal). Other categories use the
  default category color. Your server tags, such as Work or one a filter created, are
  listed after them; picking a color there sets it in every account that has the tag,
  and the text color follows from it. Select a tag and press `b` or `f` to open a visual
  color picker for that swatch: `tab` moves between the RGB sliders (or the
  HSL field in HSL mode, toggled with `m`) and the hex/R/G/B/H/S/L fields,
  `↑↓←→` adjust whatever has focus, and `enter` on a field types an exact
  number while `enter` elsewhere applies the color and returns to the list.
  `#` jumps straight to typing a hex value, `y` copies the current hex to the
  clipboard, and `esc` cancels without changing anything. Press `r` on a tag
  to reset both its colors to follow the theme. A color is the same on every theme and
  is adjusted when drawn (lighter or darker, keeping its hue) so it stands out from the
  row and its text stays readable. Changes apply and save the
  moment you confirm; colors you do not set follow the theme, and plugins can
  never choose colors.

Annotations stay after you remove a plugin, so its tags remain until you clear
them. In **Message annotations**, select a plugin and press `c` to clear its
annotations from that message, or `C` to clear all of them. In **Plugins
(experimental)**, select a plugin (including one listed under **Stored data from
removed plugins**) and press `c` to clear everything it stored. TideMail asks
before clearing, and clearing never deletes or changes your mail.

A plugin can also process new mail automatically, if it supports that and you
turn it on: in **Plugins (experimental)**, select it and press `a`, then
confirm. It then receives the same metadata (never message bodies) for each
newly arrived unread message, and its tags appear as mail comes in. Old mail,
first-time setup of an account, and loading older messages are never sent.
Background fetching and automatic classification preserve each message's read status.
The plugin list shows its current queue, running state, dropped events,
failures, last success, last failure, and a sanitized last error when those
values exist. Three consecutive automatic failures pause that plugin; press
`r` on it to resume. Manual **Run plugin** actions remain available while
automatic processing is paused.

Each plugin's entry in **Plugins (experimental)** reads like a short product
page: its name and description, its permissions as a checklist in plain words
(✓ Message details, ✓ Save tags, ✗ Message body, ✗ Network), and whether
**Automatic processing** is on.

Automatic processing is off for every plugin until you enable it. A plugin that
fails three times in a row is paused; select it and press `r` to resume.

Some plugins are **reports**, such as mail analytics. The plugin list shows
**enter  run report** for them: select one in **Settings → Plugins** or
**Plugins (experimental)** and press `enter`. The report opens in the plugin
result window when it finishes; closing a report launched from Settings
returns to the Plugins section. Press `r` in the plugin list to reopen the
last result. Reports can be charts as
well as text: stat tiles, sparklines, bar charts, heatmaps, and tables, drawn
in your theme. Category bars use your category tag colors, so changing those
under **Settings → Display → Appearance** changes the charts too. Scroll with
`↑`/`↓`. To answer, a report asks
TideMail read-only questions, only those its permissions allow (the list shows
them): for example message counts per day, category totals, or a list of
conversations. TideMail answers from its local cache. A report never sees
message bodies, cannot change your mail or TideMail's state, and cannot choose
colors. If a folder or account is selected in the sidebar,
the report can treat it as the current one.

Other plugins open **screens**: the plugin list shows **enter  open**. A screen
is a list or a form (text, on/off, choice and color fields) with a few action
buttons, drawn by TideMail in its own window and your theme, so it looks like
the rest of TideMail whatever the plugin is. `↑`/`↓` select, `Enter` runs the
highlighted default action, `Tab` moves to the action bar (every action can be
reached there; letters shown next to an action are shortcuts), `/` filters a long
list, `[` and `]` change pages of very long lists, and `Esc` closes the screen.
Actions that delete something ask first, with **Cancel** selected. A color field
opens the same color picker the tag colors editor uses. Nothing is sent to the
plugin until you press an action, and what you typed is kept if the plugin
answers with an error. Closing a screen while the plugin is working stops it.

A plugin can also open a program of its own in your terminal (**enter  open
terminal**). TideMail stops drawing, the program takes over, and TideMail returns
when it exits. Because TideMail cannot limit what that program does (it runs
with your user privileges), it asks first, shows the program and a fingerprint,
and asks again whenever the program changes. **Revoke terminal access** in the
plugin's settings withdraws the approval. A plugin that offers several of these
(a report, a screen, a terminal program) runs its default on `Enter`; press `o`
in the plugin list to choose another.

Screens can offer a **theme preview**: a small sample mailbox drawn with a
candidate theme, inside the plugin window, plus any colors that had to be
adjusted for readability. Nothing changes while it is open and `Esc` goes back.
Press `a` and confirm to use a saved theme; TideMail does that itself, never the
plugin, and only if the theme file is unchanged since the preview. The first-party
**Theme Studio** plugin (built from the repository's `examples/plugins/theme-studio/`)
uses this to manage your [custom themes](themes.md#theme-studio).

Open **Settings → Plugins** to administer plugins directly in the right-hand
pane. Press `→` to focus the list, `↑`/`↓` to select a plugin, and `s` to edit
its settings in the same pane. The list also offers automatic-processing,
resume, and stored-data controls when available. In a plugin form, `esc`
returns to the list; from the list, `esc` returns to the Settings sidebar.
`Tab` also returns to the sidebar when you are not typing a secret.
Plugin changes save immediately. The command palette's **Plugins (experimental)**
view still offers `s` to open a plugin's settings. Secret values such as API keys are stored in your system keychain, never
in `config.toml`, and are shown only as `************`. A secret must be at least 6
characters, so it can be masked in plugin output. Plugins are separate
programs, not part of TideMail's mail handling: for example, TideMail Smart (JEV)
(an external plugin) can call TypeSafe's Jev model over the network, and its
settings describe exactly what it sends.

Plugin support is experimental. Only install plugins you trust. To write a
plugin, see [`plugins.md`](plugins.md) and the Plugin API v1 docs in
[`plugins/`](plugins/README.md).

## Keyboard shortcuts

| Key | Action |
|-----|--------|
| `:` or `Ctrl+P` | Open the command palette. In a Vim compose body, `:` belongs to the editor, so use `Ctrl+P` for the palette. |
| `m` | Move selected message(s) to folder/label (press `/` in the picker to fuzzy-filter every folder) |
| `G` | Go to folder: fuzzy-filter all folders and the views above them (Unified Inbox, Needs You, Waiting on Them, Snoozed) and jump to one |
| `Home` / `End` | First or last row of the focused pane; in the reader, the start or end of the message. `End` on the last message loads older mail. |
| `g` | Group replies into conversations, or show single messages |
| `c` | Compose (autosaves to Drafts as you type) |
| `C` | Contacts manager |
| `c` in Contacts | Compose to selected contact(s) |
| `M` | Account manager |
| `Space` in Accounts | Mark the highlighted account `★ [default]` — the sender for new messages |
| `Shift+J` / `Shift+K` in Accounts | Move the highlighted account down / up the list |
| `Ctrl+T` in the account form | Test the connection without saving |
| `Ctrl+L` in the account form | Look up a Custom account's servers from its email domain (DNS SRV, MX, then HTTPS autoconfig) |
| `PgDn` / `PgUp` or `Shift+J` / `Shift+K` | Page down / up in the message list and the reading pane. In the message list the cursor moves a screenful; at the last row it loads older mail like `Down`. In the reading pane the page keeps one line of overlap and, with the focus line on, moves the highlight. In Accounts, `Shift+J` / `Shift+K` still reorder instead. |
| `Ctrl+J` / `Ctrl+K` | With the message list focused and a message open, scroll the reading pane down / up one row. The list cursor, focus, and open message do not change; with nothing open the keys do nothing. Needs a terminal that sends Ctrl+J as a line feed distinct from `Enter` (kitty, tmux, and most others do). |
| `s` | Sync current mailbox (Unified Inbox: syncs all inboxes and included folders) |
| `Enter` on a conversation parent | Expand/collapse; `Right` / `l` or `Tab` opens its email in the reader |
| `Enter` on a child or single message | Focus the reader |
| `Enter` on a folder | Fetch that folder now; on a folder with subfolders, collapse or expand it |
| `n` / `r` / `d` in Accounts | New, rename, delete the selected folder (see Managing folders) |
| `H` in Accounts | Hide or unhide the selected folder (local only) |
| `>` / `<` on a folder | Nest it under the folder above / move it out of its parent |
| `Shift+K` / `Shift+J` on a folder | Walk the folder up / down the tree: reorder, move into an open parent, or out of its parent |
| `←` / `→` on a folder | Collapse or go to parent / expand |
| `F` | Sync all mailboxes (asks first when there are more than 10 folders) |
| `Enter` or `c` in Drafts | Reopen the selected draft in compose (from the list or the preview pane); `→`/`Tab` only preview it |
| `d` in Drafts | Delete selected draft (asks first) |
| `r` | Reply to the selected or open message |
| `Ctrl+R` | Reply all to the selected or open message |
| `#` | Tag the selected or open message(s), or a whole collapsed conversation: type to narrow, `Enter` adds the tag, or removes it when every message has it; `Tab` does the same and keeps the list open |
| `e` | Correct classification and manage tags for the current message |
| `Space` in Category | Toggle the selected server tag, preserving other assignments |
| `e` / `c` / `r` in Tag names and colors | Rename a discovered tag locally, choose its color, or use the theme color |
| `x` | Collapsed: toggle conversation; expanded/single: toggle email. Mark-read advances; explicit selections toggle individually without advancing |
| `*` | Toggle star (IMAP `\Flagged`) on selected message(s); syncs to the server |
| `a` | Archive selected message |
| `d` | Delete selected message (moves it to Trash; with no Trash folder it asks first, because the delete is permanent) |
| `Alt+D` | Delete selected message(s) forever, skipping Trash (asks first; only `y` confirms) |
| `Space` | Multi-select messages; auto-advances and keeps the cursor visible (then `d`/`a`/`m`/`x` for bulk actions) |
| `A` | Select all messages in current view |
| `R` / `Ctrl+X` | Mark the sidebar folder, or every folder of the sidebar account, read on the server (asks first, naming the folder and the unread count) |
| `/` | Search messages |
| `Shift+Left` / `Shift+Right` | Resize the accounts pane |
| `Shift+Up` / `Shift+Down` | Resize the messages/content split |
| `Alt+M` | Read the open message full screen; `Alt+M` again or `Esc` brings the panes back |
| `u` | Toggle unread-only view |
| `t` | Toggle starred-first sort (starred messages float to the top) |
| `X` | In Needs You: dismiss the message; in Waiting on Them: stop waiting (mail and tags untouched) |
| `Z` | Snooze from Needs You / Waiting on Them (local only); in Snoozed: unsnooze |
| `Ctrl+Z` | Cancel a send still in its delay; in Needs You or Waiting on Them, undo the latest dismiss or stop; otherwise undo the latest pending delete, archive, or move |
| `Ctrl+G` in message search | Search the mail servers for the current query |
| `#` / `!` while typing a search or a filter description | `#` opens the tag list (search and filter boxes), `!` the folder list (filter box); `↑`/`↓` choose, `Tab` or `Enter` insert, `Esc` closes the list. In a filter description, a new `#name` offers **+ create tag** |
| `n`, `e`, `E`, `d` `d`, `a` `a` in Manage filters | New rule (build by hand or describe it); edit the selected rule in the form; reword it with the AI; delete it (a second `d` confirms, any other key cancels); run every enabled rule on all cached mail outside Trash (a second `a` confirms, any other key cancels) |
| `Tab`, `↑`/`↓`, `←`/`→`, `Ctrl+D`, `Ctrl+S` in the filter form | Next cell, next row, change a choice, remove a condition, go to review |
| `Tab` in Manage filters | Switch between Filters and Retention. In Retention: `n` new, `e` edit, `p` preview or run now, `Space` on/off, `l` history, `d` `d` delete |
| `O` | Open the Outbox |
| `o` or `Enter` | Open an explicitly selected LINKS entry or a visible link deliberately focused with the keyboard; a line with several links lists them to choose from |
| `Ctrl+U` | Unsubscribe from the mailing list for the open message |
| `Ctrl+U` in compose | Cycle the sending account or address; focus From and press `Enter` to open the sender picker |
| `Ctrl+N` / `Alt+N` | Select the next LINKS entry and scroll it into view |
| `Alt+P` | Select the previous LINKS entry and scroll it into view |
| `Alt+P` on the account form's Password row | Enter the password in a native dialog (`zenity` or `kdialog`) |
| `Ctrl+E` | Toggle email headers on/off |
| `Ctrl+O` | View the message source; `c` copies it, `s` saves it as an `.eml` file, `Esc` closes |
| `Ctrl+B` | View the whole message in your browser (remote content blocked) |
| `Ctrl+F` | Find in message; Find/Replace when composing in the body |
| `v` / `V` | Visual select line range / whole message |
| `` ` `` | AI summary |
| In the summary overlay | `c` copies, `m` saves a `.md` file only you can read to the AI save path (never replacing one that is there), `Esc` closes |
| `S` | Settings |
| `T` | Theme picker |
| `Alt+F` in compose | Attach a file (opens the file picker) |
| `Ctrl+S` / `Ctrl+D` in compose | Send the message (in the Vim body only `Ctrl+S`; `Ctrl+D` belongs to the editor there) |
| `Ctrl+R` in compose | Remove the last attachment (not in the Vim body, where it is redo) |
| `Ctrl+D` | Save attachments to folder |
| `Alt+O` | Open one attachment with the default application (risky types ask first; encrypted mail is refused) |
| `Ctrl+G` | AI grammar & spell check (compose). The preview fits the screen and scrolls with `↑`/`↓`, `PgUp`/`PgDn`, and `Home`/`End`; `y` accepts, `n` or `Esc` cancels |
| `F7` | Offline spell check (compose); needs Settings → Editor → Spell check |
| `Alt+M` in compose | Maximize the compose panel across the full terminal; press again to restore. The application status bar is hidden; compose notifications (including autosave failures) appear in the composer footer. Each new compose, reply, forward, or reopened draft starts compact. |
| `F6` in compose | Template picker; `Enter` inserts, `e` edits, `n` saves the message as a new template |
| `D` | Decrypt and verify the open PGP message (needs a PGP plugin) |
| `Alt+T` in compose | Switch this message between plain text and HTML |
| `Alt+S` / `Alt+E` in compose | Sign / encrypt the message with PGP (needs a PGP plugin); `F8` / `F9` also work if your terminal or desktop doesn't claim them |
| Standard compose editor | Selection, system clipboard, undo/redo, word movement, and Home/End |
| Spell check in compose | Off by default. Turn on **Settings → Editor → Spell check in compose (F7)** to underline misspelled words in the body as you type (the word you are still typing is left alone until you move on). Press `F7` to step through them: `Enter` replaces with the highlighted suggestion (or press `1`–`5`), `←`/`→` choose another, `s` skips, `i` ignores the word until you restart, `a` adds it to your personal dictionary (kept in TideMail's database), and `Esc` closes. To see, add, or remove those words later, open **Settings → Editor → Personal dictionary** (`a` adds, `d` removes, `Esc` goes back); changes apply right away. The language is **Settings → Editor → Spell check language**: English (US and GB spellings), Español or Français. French accepts elided forms such as `l'ami`, `qu'il` and `jusqu'à` when the word after the apostrophe is right, and corrects a typo in it while keeping the prefix. It works offline and never sends text anywhere. It ignores URLs, email addresses, numbers, ALL-CAPS words and quoted or forwarded text, and it accepts the names, addresses and domains of people in your mail, so correspondents are not flagged. Suggestions put the likeliest fix first: swapped or doubled letters, neighbouring-key slips and sound-alikes are weighed, favouring everyday words. `Ctrl+G` still runs the AI grammar check |
| Vim keys in compose | Enable in Settings → Keyboard. `:w`/`:wq` send; `:q` or double `Esc` cancels |
| `?` | Help. `/` searches shortcuts by meaning: plain words, word order, synonyms and small typing errors are fine. `g` switches to guides. |
| `q` | Quit |

### Changing shortcuts

Open **Settings → Keyboard → Change shortcuts**, or pick **Change keyboard
shortcuts** in the command palette.

Press any shortcut to find it, or use `↑` and `↓`. `Enter` then waits for the new
key: press it the way you want to use it. If nothing happens, your terminal or
window manager is keeping that key, so it can't work in TideMail either. When
another shortcut already has the key, you can swap the two or take it. `/` searches
by name, `Backspace` undoes or goes back to the default, `Ctrl+S` saves, and `Esc`
finishes, asking first if something isn't saved. `?` lists the rest: a second key for one shortcut, removing a key,
and restoring your last save or the defaults. Saved changes work at once, and the
hints, help and command palette follow them.

In a window at least 108 columns wide and 26 rows high, a keyboard shows which keys
are in use, free, or can't be used where that shortcut works. It is a US layout. Hold
Shift, Ctrl or Alt to see their keys; in terminals that don't report those keys on
their own, `Space` flips through them.

The **Jumps** go straight to the folder list, message list or open message, and to
Inbox, Unified Inbox, Waiting on Them or Trash. They have no key until you give them
one, and they are always in the command palette. Inbox and Trash are those of the
account you're in; from Unified Inbox and the other views above the accounts, those
of your default account.

A shortcut can also be **two keys in a row**, such as `g` then `i`: press `?` in the
Keyboard shortcuts screen, then `t`. In the main window, the first key shows a list
of what can come next, and waits. `Esc` cancels. Two keys work in the message list,
the folder list and the reader. A key that begins two-key shortcuts can't also be a
shortcut by itself there, so TideMail offers to move the one that has it.

### Keymaps

A keymap is the set of keys you start from: **Standard** or **Vim style**. Choose one in
**Settings → Keyboard → Keymap**, or put `keymap = "vim"` at the top of `config.toml`,
above the first `[section]`.

Your own shortcuts go on top of the keymap and stay when you switch. If one of yours uses
a key of the keymap, yours wins, and Settings names what was left without it.

Vim style changes these:

| Keys | Action |
|------|--------|
| `gg` / `G` | Top / bottom |
| `gf` / `gl` / `gm` | Folder list / message list / open message |
| `gi` / `gu` / `gw` / `gd` | Inbox / Unified Inbox / Waiting on Them / Trash |
| `gt` | Go to a folder by name (`G` by default) |
| `gr` | Group conversations (`g` by default) |

### Good to know

The arrows, `Enter`, `Esc`, `Tab`, `j`/`k`, the text editor's own keys and the keys
of screens such as Filters and Contacts can't be changed. A shortcut that works
while you write can't be a plain letter. The tables above and in Help's guides show
the defaults.

The changes are in `config.toml`, by shortcut name:

```toml
[keys]
AttachFile = ["ctrl+b"]      # one key
Archive = ["a", "f4"]        # two keys
Snooze = []                  # no key; it stays in the command palette
GoInbox = ["g i"]            # two keys in a row
ToggleThreads = ["g r"]      # g begins two keys now, so this one moved
```

Shortcuts you haven't changed aren't listed, so they follow TideMail's defaults. An
entry TideMail can't use, such as a name it doesn't know or a key that is taken, is
reported in the status line at startup and skipped. The names are the first column
of [`keybindings.csv`](../keybindings.csv).

### Guides

Press `?`, then `g` to browse the guides without an internet connection.
**Guides** at the bottom of the Help list shows Guide home; press `→` or
`Enter` there to open the guides too.
Use `↑`/`↓` to choose a guide and `→` or `Enter` to read it. Scroll with
`↑`/`↓`, `PgUp`/`PgDn`, `Home` or `End`. Press `←` to return to the list,
and `←` again to go back to the shortcuts.

Press `/` to search titles and text across all guides. Press `Enter` to keep
the results, `n` or `N` to move between matches in the selected guide, and
`Esc` to clear the search. While reading, select a link with `Tab` or
`Shift+Tab` and press `Enter` to follow it. `Backspace` returns to the
previous guide. External links open in your browser.

Press `o` to open the [online edition](https://mylivelab.com/tide/tidemail/help/)
of the selected guide with screenshots and diagrams. Press `g` to switch back
to shortcuts or `q` to close Help.

### PGP encryption and signing

TideMail can read and send PGP mail (the PGP/MIME and inline formats) through a
**PGP plugin**. TideMail does not contain any cryptography itself: the plugin
runs your own GnuPG against your own keyring, so your private key never goes
near TideMail. A plugin that is allowed to do this declares the `message_raw`
(read) and `message_compose` (send) permissions, shown in the plugin list as
✓ Decrypt/verify received mail and ✓ Sign/encrypt outgoing mail. Only install
one you trust: while it is doing its job it sees the part of the message it is
working on.

TideMail's plugin repository has a ready-made one, `pgp`: install it
from **Settings → Plugins → `b`**. It needs `gpg` (GnuPG 2.x) installed, with
your key and the keys of the people you write to in your keyring.

**Reading.** A message that contains PGP data shows
`PGP-protected message. Press D to decrypt or verify.` under its date line, and
`D decrypt` appears in the key hints at the bottom while it is selected. An
encrypted message has no readable text of its own, so where "No message body."
would be, the pane says `This message is PGP-encrypted. Press D to decrypt it.`
(or, without a PGP plugin, where to get one: Settings → Plugins → `b`).
Press `D` (or choose **Decrypt / verify (PGP)** in the command palette). TideMail
fetches that one message, hands the encrypted or signed part to the plugin,
and shows the result in the reading pane with a line such as
`PGP: decrypted · good signature from Ann <ann@example.com>`. The line says
`BAD SIGNATURE` if the message was changed after it was signed, tells you when
it is signed with a key you don't have, warns `SIGNATURE NOT CHECKED` if the
plugin gives no result for a signed message, and shows the plugin's reason if it
can't decrypt (for example, you don't have the secret key). Decrypted text is
kept in memory only: it is not saved to TideMail's database or search index and
is gone when you quit, so encrypted mail is not searchable and you press `D`
again after restarting. Attachments inside an encrypted message are not
available yet.

**Sending.** In compose, press `Alt+S` to sign and `Alt+E` to encrypt (also in
the command palette; `F8` and `F9` work too if your terminal or desktop doesn't
claim them). Each press shows `PGP encrypt: on` (or `sign`, or `off`) on the
footer's state line; turning encryption on adds a reminder that the subject is
not encrypted. The `⌥S Sign` and `⌥E Encrypt` toggles at the right of that line
show `●` when on and `○` when off, and stay visible beside long messages. If you see no message, the
key never reached TideMail; use the palette instead. They start off for new
messages and are restored when you reopen a saved draft. A reply or reply all to an
encrypted message starts with Encrypt on, and the footer says
`PGP encrypt: on, the original was encrypted`; `Alt+E` turns it off for that reply. When you press send, the plugin signs or encrypts first (your
passphrase prompt may appear then), and only then is the message queued, so
the Outbox, retries and the copy in your Sent folder all hold the protected
form. **If anything goes wrong, nothing is sent**: a recipient you have no key
for, a cancelled passphrase prompt or a plugin error stops the send with the
reason, and compose stays open. TideMail never falls back to sending the
message unprotected. Encrypted messages are also encrypted to you, so you can
read your own Sent copy. Editing a queued message brings its toggles back.

**Before you send encrypted mail.** Encryption needs three things on your
computer; if one is missing, nothing is sent and the status line says which:

1. **A public key for every recipient** (To, Cc and Bcc) in your GnuPG keyring.
   Check with `gpg --list-keys ADDRESS`. Fetch a missing one with
   `gpg --locate-keys ADDRESS` (it tries the recipient's domain and key
   servers), or import a key they sent you with `gpg --import FILE.asc`. If
   there is no key, `Alt+E` turns encryption off for that message. TideMail
   shows `Not sent: no PGP key for ADDRESS`.
2. **Your own key, under the address you send from.** A key only matches the
   addresses on it. To use another address of yours, add it:
   `gpg --quick-add-uid KEYID "Your Name <address>"` (this asks for your
   passphrase), then re-publish your public key if you shared it.
3. **A graphical pinentry** to ask for your passphrase (GNOME, KDE and
   Omarchy ship one; GnuPG picks it, TideMail does not). If a prompt looks
   broken, check `pinentry-program` in `~/.gnupg/gpg-agent.conf`, then run
   `gpgconf --reload gpg-agent`. `gpg-agent` remembers your passphrase for a
   few minutes, so you are not asked on every message.

Things to know:

- The **subject and the From/To/Date headers are not encrypted**; only the
  body and attachments are (this is how PGP/MIME works). Keep secrets out of
  the subject line.
- Encrypted mail is addressed to **every recipient including Bcc**, and PGP
  messages name the keys they were encrypted to, so a Bcc recipient's key can
  be recognized by the other recipients. Avoid Bcc on encrypted mail you want
  to keep private.
- While you compose, and while a message waits in the Outbox, TideMail's local
  database keeps the plain text of your draft (it is deleted once the message
  is sent). A draft you set to sign or encrypt stays only on your own computer:
  it is never uploaded to the server's Drafts folder, whatever the draft sync
  setting says.
- `tidemail send` on the command line does not sign or encrypt.
- Your passphrase prompt comes from GnuPG's pinentry, which must be graphical
  or served by an agent that has your passphrase cached; a terminal pinentry
  cannot draw over TideMail and fails with a clear error.
- Key trust follows GnuPG's rules by default, so a recipient's key must be
  signed or trusted. In the plugin's settings, **Key trust → always** encrypts
  to any key in your keyring.

## Themes

Press `T` to open the theme picker, or pick one under Settings → Display. There
are 54 built-in themes in 24 families (Catppuccin, Tokyo Night, Rosé Pine,
Gruvbox, Nord, Solarized, Nightfox, Kanagawa, GitHub and others, plus the retro
`vt100` and `vt52`, three original palettes and the gray-only Omarchy Mono family),
grouped by family in the picker. `↑`/`↓` preview a theme across the whole app, `Enter` keeps it and saves
it, and `Esc` puts the previous one back. Press `/` and type to search: every
word must match the family, the variant, the theme's name, or `light` / `dark`
(`rose dawn`, `light`, `night`). Each row has a swatch of the theme's accent,
success, warning, error and tag colors, and a sample below the list shows how
selection, text, links, quotes and status colors look in the highlighted theme.

Every theme paints a solid background, the same color the picker shows, even when
your terminal has background opacity set (kitty, Ghostty and others). To let that
opacity show through instead, turn on **Settings → Display → Transparent
background** (`transparent = true` under `[display]`). Only the theme background
becomes see-through; selected rows, overlays and other surfaces stay solid.

Alert colors are the same in every built-in theme: green for OK, yellow for
cautions and warnings, and red for failures. Status bar pills use a fixed fill and
text color pair for each on every theme. Plain alert text uses the brighter color
on dark themes and the deeper one on light themes; for that text, the retro
`vt100` and `vt52` themes and `match-omarchy` keep their own, and the Omarchy Mono
themes use tones of gray with a glyph instead. The values are listed in
[themes.md](themes.md#alert-colors).

Every built-in theme is checked against WCAG-style contrast minimums by
automated tests. The full list of themes and variants, with where each palette
comes from and its license, is in [themes.md](themes.md). Saved theme names from
earlier versions keep working.

`match-omarchy` is a special entry for [Omarchy](https://omarchy.org) users: it
follows your current Omarchy desktop theme, remapped and contrast-corrected so
TideMail stays readable whatever palette Omarchy is on. It reads the palette
from `omarchy-theme-color` (falling back to
`~/.local/state/omarchy/current/theme/colors.toml`), works for both light and
dark Omarchy themes, applies the palette to both styled UI and terminal-default
text at startup, and repaints within a couple of seconds when you switch your
desktop theme — no restart. If Omarchy isn't installed it falls back to
`catppuccin-mocha`.

`match-system` follows your desktop's light/dark setting, such as GNOME's
**Settings → Appearance → Style** (Light or Dark), the same setting Ghostty and
GTK apps follow. It shows one theme while the desktop is light and another while
it is dark, and switches the moment you change the setting — no restart. With
`match-system` selected, Settings → Display shows **Light theme** and **Dark
theme** rows (`←`/`→` to choose, previewed live); in `config.toml` they are
`theme_light` and `theme_dark`, defaulting to `catppuccin-latte` and
`catppuccin-mocha`:

```toml
theme = "match-system"
theme_light = "rose-pine-dawn"
theme_dark = "rose-pine-moon"
```

The setting is read from the freedesktop Settings portal
(`org.freedesktop.appearance` `color-scheme`) over D-Bus, which GNOME, KDE and
other desktops running `xdg-desktop-portal` provide. GNOME's Light style (the
portal's "no preference") counts as light. If no portal answers — for example
over SSH, or on macOS — `match-system` uses the dark theme.

### Omarchy Mono

**Omarchy Mono** is a family of three gray-only themes for people who want the
interface to stay out of the way: `omarchy-noir` (near-black, the flagship),
`omarchy-graphite` (a softer dark) and `omarchy-paper` (light). Pick one with `T`
(search `mono`), under Settings → Display → Theme, or with `theme = "omarchy-noir"`.
Selected rows are the one inverse bar on screen; unread, starred, focused, matched
and failed things are told apart by weight, underline, glyphs (`✓` `!` `✗`) and
labels, never by hue alone. Tags use a tonal scale of grays, and a tag color you
set yourself is kept and drawn as the gray of the same lightness. A custom theme made only of neutral grays gets the same
treatment, and Theme Studio can copy Noir, Graphite or Paper as a starting point.
[themes.md](themes.md#omarchy-mono) has the palettes and every rule.

### Your own themes

Save a TOML palette as `~/.config/tidemail/themes/<name>.toml` and it shows up in
the theme picker under **Custom**. It needs three colors (`background`,
`foreground`, `accent`) and may set `label`, `muted`, `selection`, `surface` and
`unread`. TideMail corrects low-contrast colors, uses the fixed alert colors, and
skips (with a warning) any file that is not valid. A saved custom theme whose file
goes missing is kept in `config.toml`, not reset. The format, limits and rules are
in [themes.md](themes.md#your-own-themes).

## Settings

Press `S` to open Settings.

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
  About page (Support Tidemail, Repository, Issues) press on the first click. Account and contact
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

- Display: the new email layout (preview), theme, icons, support reminder, tag style and colors, message tags (header row, tag names and colors), Needs You and Waiting on Them sidebar rows, date format, mark-read behavior, focus line, show sender, highlight in account color, unread-first ordering, actionable links, reading width, browser command, density, show email headers, desktop notifications, mouse support, and quit confirmation. On Linux, a notification for new mail includes **Mark Read**, **Delete**, and **Read** actions. Mark Read and Delete cover every message when more than one arrives at once; Delete uses the normal six-second undo window. Read opens the first unread message in TideMail. Dismiss the notification to ignore it.

  The Read button or clicking the notification body opens the first unread notified message in the reader,
  clears search and unread-only filters, and follows **Mark read on open**. On
  Hyprland and KDE Plasma 6, TideMail also brings its terminal window forward.
  On KDE Plasma 6, switching from another workspace follows KWin's activation
  policy (by default it switches to the window's desktop). Window activation
  needs a local terminal window that TideMail can identify. On KDE Plasma 6
  the terminal process must own exactly one window: if several windows share
  that process (for example Konsole in its single-process mode), TideMail
  leaves focus alone and says it could not identify the window. If the window
  TideMail found at startup has closed or been replaced, it looks again when
  you click. TideMail also reports an error unless the window actually becomes
  active. Other desktops still load the message but may require you to switch
  to TideMail yourself. If a composer or dialog is open, it stays intact and
  the message opens after you close it. If the message has moved, TideMail
  opens its current folder; if it is gone, TideMail reports that it is no
  longer available.

  If TideMail reports **Could not raise TideMail** on KDE Plasma 6, the
  `kwin:` detail names the cause:

  - `multiple windows for terminal process <pid>`: the terminal process owns
    more than one window (for example Konsole in single-process mode, or kitty
    with `--single-instance`). Run TideMail in a terminal that uses one process
    per window.
  - `no TideMail terminal window found`: KWin has no window for TideMail's
    terminal, for example when TideMail runs inside tmux or over SSH. Run
    TideMail directly in a graphical terminal window.
  - `TideMail window did not come to the front`: KWin didn't activate it within
    one second, for example because of focus-stealing prevention or a window
    rule. Check the desktop's focus settings and try again.
  - `unexpected focus result ...`: KWin answered with something TideMail
    doesn't know, which usually means a Plasma update changed its scripting
    API and TideMail needs an update.
  - Other `kwin:` errors: KWin scripting or the session D-Bus was unavailable.
    Check that the Plasma session is running and try again.

  The notification closes by itself once you've dealt with its mail: read it,
  delete it, archive it, or move it to another folder, in TideMail or in another
  mail client (picked up on the next sync). A notification for several messages
  stays until all of them are handled; its Mark Read and Delete then cover only
  the ones still unread. Delete, archive, and move close the notification when
  they're sent to the server, after the undo window. This needs the actionable
  notifications above; the plain `notify-send` fallback can't be closed.

- Editor: compose keys, vim keys, advanced regex search, spell check and its language, send delay, and maximum delivery attempts
- CLI: quit after send or draft, skip the review step, and the default signature for the interactive `tidemail cli` wizard
- Accounts: connection details, From address, aliases and identities, mail format, signature, color, and sync interval.
  An account's color accents its own mailbox pane (unread text, the focused
  header, and the border) when that mailbox is selected directly, and tints
  each of its messages in mixed views — Unified Inbox, Needs You, Waiting on
  Them, and Snoozed — so you can still tell accounts apart at a glance when
  browsing across all of them. (The folder a message comes from is shown on
  its row when it is not the Inbox; see "Include in Unified Inbox".) The
  highlighted message uses the theme's highlight; to use its account's color
  there too, and in search results, turn on **Settings → Display → Highlight in
  account color** (`account_color_highlight = true` under `[display]`).
  Accounts with no color keep the theme's highlight, and so do the monochrome
  themes and the retro `vt100` and `vt52`.
- Updates: check, install, restart, or copy a manual install command. On a
  packaged install, the package manager owns updates, so this page names the
  package manager and shows its update command instead.
- Changelog: read the release notes bundled with your installed version, newest first, offline. Scroll with `j`/`k` or the arrow keys, page with `PgUp`/`PgDn`, and jump with `g`/`G` (or `Home`/`End`); `Esc` or `←` returns to the sections list
- AI: OpenAI, Claude, Gemini, **Local server**, or **OpenAI-compatible** summary settings. Claude offers `claude-haiku-5-5` (the default: fast and cheap, plenty for summaries and grammar), `claude-sonnet-5-5`, and `claude-opus-5-5`; **Local server** is a model running on your own machine: Ollama, or any server with the OpenAI-compatible API such as llama.cpp's `llama-server` or LM Studio. TideMail asks the server at **Server URL** which models it has and lists them in **Model** (`←`/`→` or space to pick), choosing the one that is loaded if you have not picked one. With the default URL it looks on ports 11434 (Ollama), 8080 (llama.cpp) and 1234 (LM Studio) and fills in the one that answers. If no server answers, or it has no models, **Model** is a text field and you can type a name; a model set as `ollama_model` in `config.toml` is always kept. In `config.toml` the provider is still `ollama`, with `ollama_url` and `ollama_model`; **Test connection** checks the key against the model you picked, and a failed grammar check names the provider's reason in the compose footer
- **OpenAI-compatible** connects to any server with the OpenAI Chat Completions API at a base URL you give: [OpenRouter](https://openrouter.ai), 9Router, LiteLLM, vLLM, LM Studio, llama.cpp, or a company AI gateway. **Preset** fills in the address of a known one (**Custom** keeps your own). **Base URL** usually ends in `/v1`; an address with no path gets `/v1`. A remote server must use `https://`; plain `http://` is allowed only for a server on this computer (`localhost`, `127.0.0.1`), so a key and your mail never cross the network unencrypted. **API key** is optional, since local servers usually want none, and is sent as a `Bearer` token. **Model** is the name the server uses, such as `openai/gpt-4o-mini` on OpenRouter. **Test connection** checks the address, the key and the model; when the model is empty or not on the server it names some of the server's models. In `config.toml` the provider is `openai-compatible`, with `compatible_url` and `compatible_model`; the key goes to the keychain (see [Passwords and API keys](#passwords-and-api-keys))
- Filters: your filters at a glance, the **Run filters on new mail** switch, and buttons to open **Manage filters**, build a filter by hand, or describe one in English (see [Filters](#filters)); and **Retention**, which moves old mail out of a folder on a schedule, with its own **Run retention policies** switch (see [Retention](#retention))
- Advanced: logs and feed max body size
- About: Support Tidemail, repository, and issue links, shown over an animated night-sea scene (stars, moon, a self-drawing TIDEMAIL wordmark, and rolling waves). The animation settles after about 40 seconds
- Plain (VT52) themes keep the original static About page instead of the animated scene

**Support Tidemail** on the About page opens GitHub Sponsors in your browser,
set to a one-time amount. The command palette (`:` or `Ctrl+P`) has it too, as
**Support Tidemail**. Browser-launch failures leave the URL in the status line
so it can still be copied. Tidemail does not show donation prompts during normal
email use.

### Pending read/unread changes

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

### Message UID safety for integrations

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
exports saved. See [CLI reference](cli.md#export-attachments).

Save a whole message as an `.eml` file with
`tidemail messages export cache:ID --out DIR`. It is fetched from IMAP without
marking it read, exactly as the server stores it. Under `--agent` it needs both
`messages.read` and `attachments.read`. See
[CLI reference](cli.md#save-a-message-as-eml).

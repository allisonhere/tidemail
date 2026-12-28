# TideMail

**Mail for people who live in a terminal.**

[![TideMail on The Terminal Index](https://cli.masoko.net/badge/tidemail.svg)](https://cli.masoko.net/tools/tidemail/)
[![Latest release](https://img.shields.io/github/v/release/allisonhere/tidemail?style=flat-square)](https://github.com/allisonhere/tidemail/releases/latest)
[![License: MIT](https://img.shields.io/github/license/allisonhere/tidemail?style=flat-square)](LICENSE)
[![Stars](https://img.shields.io/github/stars/allisonhere/tidemail?style=flat-square)](https://github.com/allisonhere/tidemail/stargazers)
[![Sponsor on GitHub](https://img.shields.io/badge/GitHub%20Sponsors-support%20TideMail-EA4AAA?style=flat-square&logo=githubsponsors&logoColor=white)](https://github.com/sponsors/allisonhere)

TideMail keeps your accounts, message list, and reading pane on one screen. It
speaks IMAP and SMTP, stores its cache on your machine, and gives the keyboard
the good seat.

![TideMail: accounts and folders, the unified inbox, and the reading pane, with the theme picker open](images/tidemail.png)

[Watch the 40-second intro video](https://mylivelab.com/assets/videos/tidemail-intro-web.mp4)

> “A terrific TUI makes this easy to configure and use” — Joey Sneddon, [OMG! Ubuntu!](https://www.omgubuntu.co.uk/2026/12/tidemail-terminal-email-client)<br>
> “You want terminal email that looks great and works out of the box: TideMail.” — [portalZINE](https://portalzine.de/tidemail-terminal-email-is-back-and-the-eudora-pegasus-and-pine-crowd-will-feel-right-at-home/)<br>
> “TideMail combines traditional terminal email management with conveniences more commonly associated with graphical clients…” — Steve Emms, [LinuxLinks](https://www.linuxlinks.com/tidemail-keyboard-first-terminal-email-client/)

<a href="https://upstar.dev/r/allisonhere/tidemail"><picture><source media="(prefers-color-scheme: dark)" srcset="https://upstar.dev/badge/allisonhere/tidemail/day/cli-tools-dark.svg"><img alt="Upstar: #3 of the day in CLI tools" src="https://upstar.dev/badge/allisonhere/tidemail/day/cli-tools.svg" width="250" height="55"></picture></a>

## Highlights

- **Scriptable, and safe to hand to an AI agent.** The `tidemail` command
  lists, searches, and reads your mail, drafts and sends, and runs the outbox,
  with JSON output. [More below](#scripting-and-ai-agents).
- **No config file editing.** Accounts, settings, filters, and plugins are all
  set up inside the app.
- **One view for every account.** A unified inbox, plus every account, folder,
  and label, on the same three-pane screen.
- **Mail state stays in sync.** Read state, stars, archive, move, and delete go
  through IMAP, and push (IMAP IDLE) brings new mail in as it arrives.
- **A few seconds to change your mind.** `Ctrl+Z` stops a queued send or undoes
  a delete, archive, or move. The [Outbox](docs/guide.md#writing-mail) (`O`)
  keeps failed sends across restarts.
- **Compose your way.** Selection, clipboard, undo, Find/Replace, optional Vim
  mode, offline spell check, [templates](docs/guide.md#templates), and
  [sending identities](docs/guide.md#sending-identities) with their own
  signatures.
- **See the pictures.** On Ghostty, Kitty, and Rio, images in HTML mail render
  inline. Remote images wait until you press `i`.
- **Safe links.** Every link shows its real destination, and a label that names
  a different site is flagged. `Ctrl+B` opens the message in your browser with
  tracking blocked.
- **Search everything.** Search the local cache with `from:`, `to:`,
  `subject:`, and `#tags`, or press `Ctrl+G` to search your mail servers.
- **[Thunderbird-compatible tags](docs/guide.md#thunderbird--imap-mail-tags)**
  you add with `#` and a few letters,
  [filters and retention rules](docs/guide.md#filters), and
  [expandable conversations](docs/guide.md#expandable-conversations).
- **54 themes, all readable.** Catppuccin, Tokyo Night, Rosé Pine, Gruvbox,
  Nord, and [more](docs/themes.md), each checked against contrast minimums.
  The `match-omarchy` and `match-system` themes follow your desktop.
- **Your password manager.** Keep passwords in the system keychain, or read them
  from `pass`, `rbw`, `op`, or any command
  ([how](docs/guide.md#passwords-and-api-keys)).
- **Optional extras.** AI summaries and proofreading (off until you add a
  provider), [PGP](docs/guide.md#pgp-encryption-and-signing) and other
  [plugins](docs/guide.md#plugins-experimental), mouse support, and desktop
  notifications that open the message.

## A closer look

Every row carries its tags: who is waiting on a reply, what is urgent, and what
kind of mail it is. (Rosé Pine theme.)

![The unified inbox in the Rosé Pine theme, with reply, important, urgent, and category tags on each row and a message open in the reading pane](images/inbox-tags.png)

**Needs You** gathers the mail that wants an answer. Here TideMail flags a
phishing link: its label names the bank, but it goes to another site.
(Tokyo Night theme.)

![The Needs You view in the Tokyo Night theme, with a suspicious bank email open and its link flagged because the real destination differs from the label](images/needs-you-safe-links.png)

## Install

Linux and macOS builds are available for Intel and ARM.

| Platform | Command |
|---|---|
| Arch Linux (AUR) | `yay -S tidemail-bin` |
| openSUSE Tumbleweed | `sudo zypper install tidemail` |
| Homebrew (Linux and macOS) | `brew install tidemail` |
| Nix | `nix run github:allisonhere/tidemail` |
| FreeBSD | `pkg install tidemail` |
| Everywhere else | Run the install command below |

On Linux or macOS (amd64 or arm64), run:

```sh
curl -fsSL https://github.com/allisonhere/tidemail/releases/download/v1.16.0/install.sh | sh
```

Once release v1.16.0 is published, the `v1.16.0` URL is an immutable release
asset and pins the installer script, not the TideMail version: it installs the
latest signed release. The URL changes only when `install.sh` itself changes. If
you copied an older command that fetched `install.sh` from the `main` branch on
`raw.githubusercontent.com`, replace it with the pinned command above. The
install script writes to
`~/.local/bin` and adds a launcher entry and a man page. Windows builds are
experimental: download them from the
[latest release](https://github.com/allisonhere/tidemail/releases/latest).
Updating, the Nix flake, Windows notes, and building from source are in the
[installation guide](docs/guide.md#installation).

## Get started

Run `tidemail`, press `M`, and add an account. Gmail, Outlook, Yahoo, and
iCloud have their server settings built in. For any other server, choose
**Custom**: TideMail looks up the settings from your address.

- **Gmail, Yahoo, iCloud:** use an app password.
- **Outlook.com and Microsoft 365:** sign in with OAuth, no setup needed
  ([how](docs/guide.md#outlook-oauth-sign-in)).
- **On-premises Exchange:** use **Custom**
  ([details](docs/guide.md#on-premises-exchange-server)). Shared mailboxes
  and separate SMTP logins are covered under
  [Configuration files](docs/guide.md#configuration-files).

Then: `j`/`k` to move, `Tab` to cross panes, `c` to compose, `r` to reply, and
`?` for searchable shortcuts. Press `g` in Help to read and search the
[guides](https://mylivelab.com/tide/tidemail/help/) offline. See also
[Keyboard shortcuts](docs/guide.md#keyboard-shortcuts).

## Scripting and AI agents

The `tidemail` command uses the same accounts, cache, and outbox as the app,
so scripts never need your IMAP or SMTP passwords. Add `--json` for
machine-readable output with [stable exit codes](docs/cli.md#json-and-exit-codes):

```bash
tidemail messages list --unread --json          # cached mail, no network needed
tidemail messages search 'from:billing' --json
tidemail messages thread cache:123 --json
tidemail messages attachments cache:123 --out ~/invoices --json
tidemail draft create --to me@example.com --subject "Draft" --body-file note.md
tidemail send --to me@example.com --subject "Hello" --body "Hello" --yes
tidemail outbox process --json                  # deliver queued mail, e.g. from cron
```

`send` saves a draft unless you pass `--yes`, which queues the message with
your usual send delay. Markdown bodies and attachments work too.

**For AI agents**, `tidemail install-skill` installs a skill for Codex, Claude,
Pi, or Hermes. Reading, drafting, sending, and exporting attachments are
[separate permissions](docs/cli.md#agent-permissions-and-approval) that you
grant, and sending needs your approval. Set `TIDEMAIL_AGENT=1` in an agent's
session to enforce those checks on every command.

**By hand**, `tidemail cli` opens a menu of commands, and `tidemail send` walks
you through a message with an attachment browser, a review step, and undo
([how](docs/cli.md#interactive-command-menu-and-composer)).

The full reference is in [docs/cli.md](docs/cli.md).

## Documentation

- [User guide](docs/guide.md): setup, every feature, settings, and `config.toml`
- [CLI reference](docs/cli.md): scripting and AI agents
- [Themes](docs/themes.md): the built-in themes and how to make your own
- [Plugins](docs/plugins.md): installing and writing plugins
- [Changelog](CHANGELOG.md)

Found a bug? [Report it](https://github.com/allisonhere/tidemail/issues/new/choose).
Feature ideas go to
[Discussions → Ideas](https://github.com/allisonhere/tidemail/discussions/categories/ideas).

An Android app is in beta:
[apply to join](https://mylivelab.com/tide/tidemail-android/beta/login.php#apply).

## Build it

```bash
git clone https://github.com/allisonhere/tidemail
cd tidemail
go build -o tidemail .
go test ./...
```

TideMail is built on [Bubble Tea](https://github.com/charmbracelet/bubbletea)
and [Lipgloss](https://github.com/charmbracelet/lipgloss). Two of its parts are
standalone Go libraries: [ripple](https://github.com/allisonhere/ripple), the
compose editor, and [tideui](https://github.com/allisonhere/tideui), the
multi-pane TUI toolkit.

## Support TideMail

TideMail is free and MIT licensed, built and maintained by one person. If it
saves you time:

- **[Sponsor on GitHub](https://github.com/sponsors/allisonhere)**, one time or
  monthly.
- **Star the repo** and tell a friend who still lives in a terminal.
- **Report bugs and share ideas** in
  [issues](https://github.com/allisonhere/tidemail/issues) or
  [discussions](https://github.com/allisonhere/tidemail/discussions).

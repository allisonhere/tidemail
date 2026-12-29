# Troubleshooting

Start here when something doesn't work. Most problems show a message in the
status line at the bottom of the screen. Find it below, then follow the link
for the details.

If TideMail is older than the newest
[release](https://github.com/allisonhere/tidemail/releases/latest), update it
first: many problems below are fixed in newer versions. `tidemail --version`
prints the version you have.

## Setting up an account

| What you see | What to do |
| --- | --- |
| `tidemail: command not found` | Type `~/.local/bin/tidemail` instead. See [Installation](installation.md). |
| The connection test fails for Gmail, Yahoo or iCloud | These providers need an app password, not your normal password. See [app passwords](accounts-and-authentication.md#app-passwords-and-sign-in). |
| The test fails for Outlook or Hotmail | Set **Provider** to **Outlook** and sign in with `Ctrl+O`. A password does not work for Microsoft accounts. See [Outlook sign-in](accounts-and-authentication.md#outlook-oauth-sign-in). |
| A Gmail account says its Google sign-in ended | Press `M`, open the account, enter a Google App Password, and save. |
| A row in the account form turns red | That row has a mistake. Read the line below the form, fix the row, and press `Ctrl+T` to test again. |
| You don't know your server names | Type your email address first; TideMail looks them up. See [First run](first-run.md). |

## Passwords and the keyring

| What you see | What to do |
| --- | --- |
| TideMail waits at startup, or asks to unlock the keyring | Your desktop's keyring is locked. Unlock it in the prompt; TideMail waits up to a minute. See [Accounts and authentication](accounts-and-authentication.md). |
| An account can't connect after you cancelled the unlock | Press `M`, open the account and save it again with the keyring unlocked. |
| You have no keyring at all | Start TideMail with `TIDEMAIL_DISABLE_KEYRING=1`. Secrets are then kept in the config file. |
| A password command fails | The account shows the command's error. Press `M` and fix the command. See [password commands](accounts-and-authentication.md). |

## Getting mail

| What you see | What to do |
| --- | --- |
| No mail appears | Press `s` to sync. Check that the account's connection test passes. |
| Older mail is missing | TideMail downloads recent mail first. Scroll past the last message to fetch more, or search the servers with `/` then `Ctrl+G`. See [Searching mail](searching-mail.md#cached-mail-and-sync-limits). |
| `sync failed: uid search: … Bad token (expecting date specification)` | Update to the newest version. Some servers, such as Seznam's, reject the search older versions used for syncing and for [retention](retention.md). |
| A sync never finishes | Send the end of `fetch.log` with your bug report. See [Logs](troubleshooting.md#logs) below. |
| A deleted or archived message came back | The server refused the change. The status line says why; see [Deleting mail and undoing changes](deleting-and-undo.md). |

## Sending mail

| What you see | What to do |
| --- | --- |
| A message stays in the Outbox | Press `O`, select it, and read its error. `r` retries it and `e` edits it. See [Sending and the Outbox](sending-and-the-outbox.md). |
| A send is marked uncertain | The server may have received it. Check your Sent folder before you retry. |
| The server refuses the From address | Your provider must allow sending from that address. See [Sending identities](sending-identities.md). |

## Typing and the screen

| What you see | What to do |
| --- | --- |
| Japanese, Chinese or Korean input appears in the bottom-left corner | Update to version 1.14 or newer. The input method then shows its text and candidates at the cursor. |
| A key does nothing | Your terminal or desktop may use that key itself. Press `:` and find the action in the command palette instead. |
| A key does something unexpected | Press `Esc`. If you deleted, archived or moved a message, press `Ctrl+Z` right away. |
| Images in mail don't show | Images need a terminal that supports them, with Kitty graphics, such as Kitty, Ghostty or Rio. foot and WezTerm are not supported. See [HTML mail and images](reading-mail.md#html-mail-and-images). |
| Colors look wrong or washed out | Choose another theme with `T`. See [Themes](themes.md). |
| The screen looks cramped or cut off | Make the terminal window larger. |
| You would rather click | Press `S`, go to **General**, turn on **Mouse support**, and press `Ctrl+S`. |

## Logs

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

## Reporting a bug

[Open an issue](https://github.com/allisonhere/tidemail/issues/new) on GitHub. Include:

1. The output of `tidemail --version`.
2. Your terminal and operating system, for example "Kitty on Fedora".
3. What you did, what you expected, and what happened instead. The exact text
   of an error message helps most.
4. For a sync problem, the last lines of `fetch.log`. For other problems, the
   log saved with **Settings → Advanced → View Logs**, then `s`.

Check the log before you attach it. It can contain email addresses, folder
names and server names, which you may want to remove.

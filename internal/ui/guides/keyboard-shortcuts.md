# Keyboard shortcuts

| Key | Action |
|-----|--------|
| `:` or `Ctrl+P` | Open the command palette. In a Vim compose body, `:` belongs to the editor, so use `Ctrl+P` for the palette. |
| `m` | Move selected message(s) to folder/label (press `/` in the picker to fuzzy-filter every folder) |
| `G` | Go to folder: fuzzy-filter all folders and the views above them (Unified Inbox, Needs You, Waiting on Them, Snoozed) and jump to one |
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
| `o` or `Enter` | Open an explicitly selected LINKS entry or a visible link deliberately focused with the keyboard |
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
| In the summary overlay | `C` copies, `M` saves a `.md` file only you can read to the AI save path (never replacing one that is there), `z` toggles quoted text, `Esc` closes |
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
| `Alt+S` / `Alt+E` in compose | Sign / encrypt the message with PGP (needs a PGP plugin); `F8` / `F9` also work if your terminal or desktop doesn't claim them |
| Standard compose editor | Selection, system clipboard, undo/redo, word movement, and Home/End |
| Spell check in compose | Off by default. Turn on **Settings → Editor → Spell check in compose (F7)** to underline misspelled words in the body as you type (the word you are still typing is left alone until you move on). Press `F7` to step through them: `Enter` replaces with the highlighted suggestion (or press `1`–`5`), `←`/`→` choose another, `s` skips, `i` ignores the word until you restart, `a` adds it to your personal dictionary (kept in TideMail's database), and `Esc` closes. To see, add, or remove those words later, open **Settings → Editor → Personal dictionary** (`a` adds, `d` removes, `Esc` goes back); changes apply right away. The language is **Settings → Editor → Spell check language**: English (US and GB spellings), Español or Français. French accepts elided forms such as `l'ami`, `qu'il` and `jusqu'à` when the word after the apostrophe is right, and corrects a typo in it while keeping the prefix. It works offline and never sends text anywhere. It ignores URLs, email addresses, numbers, ALL-CAPS words and quoted or forwarded text, and it accepts the names, addresses and domains of people in your mail, so correspondents are not flagged. Suggestions put the likeliest fix first: swapped or doubled letters, neighbouring-key slips and sound-alikes are weighed, favouring everyday words. `Ctrl+G` still runs the AI grammar check |
| Vim keys in compose | Enable in Settings → Editor. `:w`/`:wq` send; `:q` or double `Esc` cancels |
| `?` | Help. `/` searches it by meaning: plain words, word order, synonyms and small typing errors are fine |
| `q` | Quit |

## Search Help and read guides

Press `?` to open Help. Press `g` to switch between keyboard shortcuts and
the guides, or choose **Guides** at the bottom of the shortcuts list. In
either view, press `/` to search, `Enter` to apply the search or `Esc` to
clear it.

| In the guides | Key |
| --- | --- |
| Choose a guide | `↑` or `↓` |
| Read the selected guide | `Enter` or `→` |
| Scroll one page | `PgUp` or `PgDn` |
| Jump to the start or end of the guide | `Home` or `End` |
| Jump to the next or previous match | `n` or `N` |
| Select the next or previous link | `Tab` or `Shift+Tab` |
| Follow the selected link | `Enter` |
| Return to the previous guide | `Backspace` |
| Return to the list | `←` |
| Go back to the shortcuts from the list | `←` or `g` |
| Open the current guide online with pictures | `o` |
| Close Help | `q` |

## PGP encryption and signing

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

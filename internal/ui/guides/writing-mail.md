# Writing mail

![TideMail composer with From, To, Cc, Bcc, Subject and message body fields](images/compose.png)

*The composer keeps the sending account, recipients, subject, and body together, with keyboard actions along the bottom. The account shown is fictional.*

Press `c` to write a new message; [Composing](writing-mail.md#composing) below has the details.

## Saving and opening attachments

Attachment filenames encoded as MIME words are decoded for display, including
names in older cached mail. Saving attachments with `Ctrl+D` keeps Chinese and
other Unicode letters, digits, and combining marks. Only the last part of a name
that contains a path is used, and leading dots are removed so an attachment
cannot create a hidden file. Long filenames are shortened at a valid UTF-8
boundary, retaining short extensions.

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

## Composing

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
  computer only.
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
instead; see [Sending identities](writing-mail.md#sending-identities).

A new message starts from your default account — the one marked `★ [default]`
in **Accounts**. Set it by highlighting an account there and pressing `Space`.
Replies and forwards ignore the default and use the account the message
arrived on. Without a default, a new message starts from the first account in
your config.

## Sending and the Outbox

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

![Undo a send during the delay, retry a failed send in the Outbox or check Sent after an interruption.](images/writing-mail-1.svg)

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

## Editing a message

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

## Sending identities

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
[HTML signature](configuration-files.md).

Identity changes are kept with the account form and saved with `Ctrl+S` like
every other field; `Esc` on the form discards them. Saving checks the identities
again, since the From or the aliases may have changed in the meantime.

In compose, identities appear in the From picker after the account's aliases.
Sending as one places its signature at the `⁂` marker. A reply to mail
addressed to an identity selects it, and reply all leaves your identities off
Cc. **Email Alias** addresses keep the account's signature. Your mail provider
must permit sending from each identity's address.

In `config.toml` an identity is an `[[account.identity]]` table under its
account. See [Configuration files](configuration-files.md).

If a send as an identity fails with an error such as `550 Verification failed
for <name@example.com> … Sender verify failed`, the mail server does not accept
that address as a sender: it checks that the address exists on its own domain.
Create the address at your provider first (a mailbox, a forwarder, an alias or
a verified "send mail as" address, depending on the provider), or give the
identity an address that already exists. The message stays in the **Outbox**
as a failed send; press `O` to open it and `r` to retry once
the address works. TideMail cannot tell ahead of time whether the provider will
accept an address, so the editor checks only that it is a valid, unused address.

## Templates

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
same templates; see the [command line](cli-reference.md).

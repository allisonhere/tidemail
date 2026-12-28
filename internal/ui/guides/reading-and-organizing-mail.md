# Reading and organizing mail

Use the three panes to choose an account or folder, select a message, and read
its contents. Press `Tab` or `Shift+Tab` to move between panes.
The selected row flashes briefly in the pane you move to; a pane with no selected
row flashes its title instead.

![An HTML newsletter in TideMail with its LINKS list visible](images/reading-links.png)

*The reader displays the message alongside a LINKS list showing each link’s destination domain. This example uses fictional newsletter content.*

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

## Search mail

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

![Search cached mail with /, search servers with Ctrl+G, or edit the query to return to cached results.](images/reading-and-organizing-mail-1.svg)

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

## Expandable conversations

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

## Thunderbird / IMAP mail tags

TideMail recognizes message tags stored as IMAP keywords, including Thunderbird's
five default tags: Important, Work, Personal, To Do, and Later. Custom keywords
initially appear under their identifiers. Thunderbird keeps tag names and colors
in its own settings, so TideMail cannot obtain custom names or colors from IMAP.
Keywords that servers and clients set to describe a message (`$Junk`, `$Forwarded`,
`$HasAttachment`, `$HasNoAttachment`, and similar) are status flags, not tags, and are
never shown. Tags appear below the date and sender in the message pane as well as on message
rows. Under **Settings → Display → Message tags**, turn off **Show tags in
message header** to hide only that content-pane row.

### Tag mail quickly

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

### Classification and tags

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
type its name in the `#` list, or use **Add tag** in a [filter](reading-and-organizing-mail.md#filters).

**Settings → Display → Tag style → Tag icons** shows colored tag-shaped glyphs
in message rows. This requires a Nerd Font with the Font Awesome tag glyph
`U+F02B` (``); disabling icons uses `#`. Settings previews the style, and the
editor keeps readable names. Existing style preferences stay unchanged until
you choose another style. This option changes appearance only.

AI/JEV behavior is unchanged and does not assign IMAP tags automatically.
Automatic Thunderbird profile import and offline queued edits are not supported.

## Reading links and opening mail in a browser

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

## Filters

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

## Retention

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

## Managing folders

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
selected folder in Unified Inbox, and Show hidden folders.

### Emptying Trash and Junk

Deleting messages you selected only reaches the copies TideMail downloaded, so
after a big [retention](reading-and-organizing-mail.md#retention) run Trash can hold far more than the list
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

### Finding a folder by typing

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

## Needs You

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

## Deleting mail and undoing changes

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

## Checking logs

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

## Waiting on Them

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

## Snooze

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

## HTML mail and images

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

## Cached mail and sync limits

By default, search only reaches mail TideMail has cached. The first sync fetches the 100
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

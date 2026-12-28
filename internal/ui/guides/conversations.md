# Conversations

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

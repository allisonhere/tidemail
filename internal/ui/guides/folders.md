# Folders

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

## Emptying Trash and Junk

Deleting messages you selected only reaches the copies TideMail downloaded, so
after a big [retention](retention.md) run Trash can hold far more than the list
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

## Finding a folder by typing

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

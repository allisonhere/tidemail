# Deleting mail and undoing changes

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

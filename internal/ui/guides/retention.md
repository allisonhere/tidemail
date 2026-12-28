# Retention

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

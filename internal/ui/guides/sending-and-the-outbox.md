# Sending and the Outbox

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

![Undo a send during the delay, retry a failed send in the Outbox or check Sent after an interruption.](images/sending-and-the-outbox-1.svg)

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

# Unsubscribe+

Recognizes newsletters and list mail, flags automated senders, and rates how much a sender is worth your attention.

| | |
| --- | --- |
| Plugin id | `unsubscribe-plus` |
| Version | 0.1.0 |
| Reads | Message details only: sender, recipients, Reply-To, subject, date, flags, account and folder. Never the message body. |
| Network | No |
| Writes | Tags (annotations) on messages. It never unsubscribes you and cannot move, delete or change mail. |
| Needs | Nothing else. It is one small program. |

## What it does

Unsubscribe+ looks at who sent a message and what the subject says. It then stores a few facts as tags:

- is this newsletter or list mail?
- is the sender a robot (no-reply, notifications, alerts)?
- is the sender worth attention: low (bulk mail), normal (receipts, shipping) or high (automated security mail)?

Mail with no evidence gets no tags. A message from a person stays untouched.

![The message list with two messages tagged NEWSLETTER and a colleague's Weekly sync notes message left untagged](images/plugin-unsubscribe-plus-tagged-list.png)

*Two fictional newsletters carry a NEWSLETTER tag. "Weekly sync notes" from a colleague has the word "weekly" but no list sender, so it is left alone.*

Run it by hand on a message and it opens a result card.

![Result card titled Newsletter · low priority, with Unsubscribe: Available, press u, and two reasons](images/plugin-unsubscribe-plus-newsletter-card.png)

*The card for a newsletter. The "Unsubscribe: Available — press u" line comes from TideMail itself, which found a List-Unsubscribe option in the message. See Limits below.*

Automated mail that is not a newsletter is described, not demoted. Security mail is rated High.

![Result card titled Automated message: Security alert, Priority High, Newsletter No](images/plugin-unsubscribe-plus-automated-card.png)

*An automated sign-in warning. The plugin marks it as worth reading, and never as low-priority bulk mail.*

## Install

Open **Settings → Plugins**, press `b` to browse the official plugins, select **Unsubscribe+** and press `i`. TideMail asks first and lists what the plugin will be able to do. See [Plugin distribution](plugin-distribution.md).

To install by hand, build it (`go build -buildvcs=false -o tidemail-plugin-unsubscribe-plus .` in the plugin folder) and copy the program and `plugin.toml` to `~/.config/tidemail/plugins/unsubscribe-plus/`. Restart TideMail.

Permissions are not an OS sandbox. Install only plugins you trust. See [Plugin security](plugin-security.md).

![The plugin list with Unsubscribe+ selected, showing its permissions](images/plugin-unsubscribe-plus-plugin-list.png)

*The plugin list (command palette, **Plugins (experimental)**). Message details and Save tags are allowed. Message body, network and the rest are not.*

## Using it

- **Check one message:** select it, press `p`, choose **Unsubscribe+**, then **Run plugin on current message…**. The result card opens.
- **Check many:** in the command palette choose **Run plugin on all N messages in …**. TideMail asks first, then shows a summary.
- **Raw tags:** in the result card press `d` for Details. Press `d` again to go back, `Enter` or `Esc` to close.
- **Unsubscribe:** when TideMail itself finds an unsubscribe option, the card shows `u`. TideMail shows the destination and asks you to confirm. The plugin has no part in this.
- **Check new mail automatically:** in the plugin list, select the plugin and press `a`. It is off until you turn it on.

![Summary card: ran on 17 messages, 5 changed; 3 automated senders and 2 newsletters](images/plugin-unsubscribe-plus-bulk-run.png)

*Running on every message in the Unified Inbox (17 messages in this test profile).*

![Details view listing annotations category, newsletter and sender_value](images/plugin-unsubscribe-plus-details.png)

*Details. Under the stored tags, the plugin's own card shows "Unsubscribe: Not checked". See Limits.*

### The tags it stores

| Annotation | Meaning | When |
| --- | --- | --- |
| `category=newsletter` | A recommendation that this is newsletter or list mail. This is the tag you see in the list. | Strong list evidence. |
| `newsletter=true` | The same finding as a plain fact. | Same. |
| `automated_sender=true` | Sent by a robot, not a person. | A local part such as `noreply`, `no-reply`, `donotreply`, `notifications`, `updates`, `alerts`, `mailer`, `bounce`, `postmaster`, `receipts`. |
| `sender_value=low` | Bulk or marketing mail. | Newsletters only. |
| `sender_value=high` | Automated security mail: fraud alerts, password resets, sign-in codes. | Security wording from an automated sender. |
| `sender_value=normal` | Other automated mail: receipts, shipping, calendar, GitHub. | Automated, not a newsletter. |

Only `category=newsletter` appears as a tag in the message list. The other tags are stored and show under Details (`d`).

### What counts as a newsletter

A sender named `newsletter` or `digest`, or a newsletter platform's sending domain (Substack, beehiiv, Mailchimp, ConvertKit, Buttondown, Ghost, SendFox), is enough alone. Weaker signs must add up: a `marketing`, `promotions` or `deals` sender plus a promotional or digest subject ("30% off", "weekly roundup", "issue #12"). A subject alone never classifies.

### What it protects

Mail about security, billing, shipping, support, calendar or work (GitHub, GitLab, review requests, CI runs) is never marked as a newsletter or low value, even when it is automated.

## Settings

The plugin declares no settings of its own. The only switch is TideMail's **Auto-process new mail** in the plugin settings (`s` in the plugin list). It is off by default.

## Privacy and permissions

`plugin.toml` declares:

- `message_metadata`: it receives message details (never the body).
- `annotations`: it can save tags.
- Event `message.received`: it can run on new mail if you turn on automatic processing.

It does not declare network access, message body, queries or contacts. Classification happens on your computer. See [Plugin permissions](plugin-permissions.md).

## Limits

- **It does not see list headers.** TideMail's plugin API v1 does not send `List-ID`, `List-Unsubscribe` or `Precedence` to plugins. The plugin has the logic for them, but today it judges by sender and subject only. So `unsubscribe_available`, `unsubscribe_method` and `unsubscribe_one_click` are never stored, and its own card says "Unsubscribe: Not checked". The **Available — press u** line in the card is TideMail's own detection, not the plugin's.
- **Newsletters from personal-looking addresses** with no list-like sender or subject are missed.
- **False positives are possible.** A company that sends account notices from a `newsletter@` or `digest@` address is flagged. A small shop's `deals@` reply with "sale" in the subject can be flagged.
- **It only recommends.** If you correct a message's category in TideMail, your correction wins, and running the plugin again does not undo it.
- **It never unsubscribes you.** It does not open, fetch or post to any link, and never sends an email.

## Source

[github.com/allisonhere/tidemail-plugins/tree/main/plugins/unsubscribe-plus](https://github.com/allisonhere/tidemail-plugins/tree/main/plugins/unsubscribe-plus)

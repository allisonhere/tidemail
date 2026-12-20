# Spam & Phishing Guard

Warns about phishing, spoofed senders and scam mail. It tags suspicious messages and explains why, in plain words.

| | |
| --- | --- |
| Plugin id | `spam-guard` |
| Version | 0.1.0 |
| Reads | Message details only: sender, recipient, Reply-To, subject, whether there is an attachment, and the sender checks (SPF, DKIM, DMARC, spam flag) your mail server recorded. Never the message body. |
| Network | No |
| Writes | Tags (annotations) on messages. It cannot move, delete, open or change mail. |
| Needs | Nothing else. It is one small program. |

## What it does

Spam Guard looks at the header details of a message and adds up warning signs. When the total is high enough, the message gets a **SUSPICIOUS** tag. A message with no warning signs gets no tag at all.

![The message list with two messages tagged SUSPICIOUS, and the selected one open in the reading pane](images/plugin-spam-guard-tagged-list.png)

*Two fictional scam messages are tagged SUSPICIOUS. The sender's name shows one address, but the mail came from another, and replies would go to a third.*

Run the plugin by hand on a message and it opens a result card: who sent it, who it claims to be, where replies go, what your mail server said about the sender, and up to six reasons.

![Result card titled Likely phishing or a scam, with sender, reply address, sender checks and five reasons](images/plugin-spam-guard-explanation.png)

*The result card for the flagged message. The sender checks line repeats what the mail server recorded.*

A message that trips nothing is left alone. Running the plugin on it says so, and also says this is not a guarantee.

![Result card titled Nothing suspicious found](images/plugin-spam-guard-no-false-alarm.png)

*The fictional message "Action needed: verify your account", sent from one consistent domain with no mismatched Reply-To. The subject wording is one weak sign, and one weak sign alone never flags a message.*

## Install

Open **Settings → Plugins**, press `b` to browse the official plugins, select **Spam & Phishing Guard** and press `i`. TideMail asks first and lists what the plugin will be able to do. See [Plugin distribution](plugin-distribution.md).

To install by hand, build it (`go build -o tidemail-plugin-spam-guard .` in the plugin folder) and copy the program and `plugin.toml` to `~/.config/tidemail/plugins/spam-guard/`. Restart TideMail.

Permissions are not an OS sandbox. Install only plugins you trust. See [Plugin security](plugin-security.md).

![The plugin list showing Spam & Phishing Guard with its permissions](images/plugin-spam-guard-plugin-list.png)

*The plugin list (command palette, **Plugins (experimental)**). Message details and Save tags are allowed. Message body, network and the rest are not.*

## Using it

- **Check one message:** select it, press `p` (or use the command palette), choose **Spam & Phishing Guard**, then **Run plugin on current message…**. The result card opens.
- **Check many:** in the palette choose **Run plugin on all N messages in …**. TideMail asks first, then shows a summary with a count of what was found.
- **Raw tags:** in the result card press `d` for Details. Press `d` again to go back, `Enter` or `Esc` to close.
- **Check new mail automatically:** in the plugin list, select the plugin and press `a`. This is off until you turn it on. The plugin then runs when new mail arrives (event `message.received`).

![Summary card: ran on 17 messages, 2 changed, 2 suspicious](images/plugin-spam-guard-bulk-run.png)

*Running on every message in the Unified Inbox (17 messages in this test profile). Two were tagged. The other 15 were left alone.*

![Details view listing the stored annotations category, risk and risk_signals](images/plugin-spam-guard-details.png)

*Details. These are the tags the plugin stored. They are what TideMail's search and tag display use.*

### The tags it stores

| Annotation | Meaning |
| --- | --- |
| `category=suspicious` | The message looks like phishing or spam. This is the tag you see. |
| `risk=medium` or `risk=high` | How strong the evidence is. |
| `claims_brand=…` | The company the message pretends to be, when it names one. |
| `risk_signals=N` | How many separate warning signs were found. |

Unflagged messages get no annotations. If you run it again after a message stops looking suspicious, the earlier warning is cleared.

### What it looks for

Each sign adds points. A message is flagged when the total reaches the threshold for your sensitivity setting.

- **Impersonation:** the sender's name says a well-known company but the address is not one of its addresses. The name contains a different email address or website. The domain looks like a company's (a lookalike), borrows its name, or mixes alphabets.
- **Machine-made senders:** a domain that looks randomly generated, an address that is mostly digits, stylized lookalike letters in the name.
- **Wording in the subject:** account suspended, verify your account, you have won, gift cards, crypto, wire transfers.
- **Where it came from:** a business-sounding name on a free email address, a Reply-To on another domain.
- **What your mail server recorded:** failed SPF, DKIM or DMARC, and the server's own spam flag. These count for little alone, because forwarding and mailing lists break honest mail.

Real mail from a company's own domains is not flagged on its name alone. A single weak sign never flags a message.

## Settings

Open the plugin list, select the plugin and press `s`.

![Plugin settings for Spam & Phishing Guard: Auto-process new mail off, Sensitivity normal](images/plugin-spam-guard-settings.png)

*Settings. Auto-process is TideMail's own switch. Sensitivity comes from the plugin.*

| Key | Label | Options | Default | Meaning |
| --- | --- | --- | --- | --- |
| `sensitivity` | Sensitivity | `low`, `normal`, `high` | `normal` | How much evidence is needed before a message is flagged. High catches more but may flag some genuine mail. |

From the plugin's source, the score a message needs:

| Sensitivity | `risk=medium` from | `risk=high` from |
| --- | --- | --- |
| `low` | 65 | 95 |
| `normal` | 50 | 80 |
| `high` | 35 | 65 |

Run the plugin again after you change the setting. Messages already checked keep their old result until then.

## Privacy and permissions

`plugin.toml` declares:

- `message_metadata`: it receives message details (never the body).
- `annotations`: it can save tags.
- Event `message.received`: it can run on new mail if you turn on automatic processing.

It does not declare network access, message body, queries or contacts. Everything is decided on your computer. It never opens links or attachments. See [Plugin permissions](plugin-permissions.md).

The sender checks come from headers your mail server added. A server that does not remove a forged `Authentication-Results` header can be fooled, and TideMail passes on only the pass or fail values.

## Limits

- It is a set of rules, not a filter. It will miss well-made phishing, for example from a hijacked real account, and it can flag a genuine message that names a company it is not from.
- It cannot see the body or the links. It judges by header details only.
- Its list of imitated companies is built in and fixed (36 well-known brands, banks and couriers). A scam that imitates a company not on the list is only caught by the other signs.
- Server checks are only as good as your mail server.
- In the screenshots on this page the sender uses a fictional bank name, so the "claims to be" line and the `claims_brand` tag do not appear. They appear only when a sender imitates a company on the built-in list.
- It warns. It never moves or deletes mail.

## Source

[github.com/allisonhere/tidemail-plugins/tree/main/plugins/spam-guard](https://github.com/allisonhere/tidemail-plugins/tree/main/plugins/spam-guard)

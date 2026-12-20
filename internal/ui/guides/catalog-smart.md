# TideMail Smart (JEV)

Tags mail that needs a reply, is urgent or important, and its category. It reads only the sender and subject.

## At a glance

| | |
| --- | --- |
| Plugin id | `smart` |
| Version | 0.2.0 |
| What it reads | Message details: sender, recipients, subject, date and flags (`message_metadata`). Never the body (`message_body = false`). |
| Network | Only in `hybrid` and `jev` modes, and only when Jev is on and you have set a TypeSafe API key. Calls `api.typesafe.ai`. `local` mode makes no network calls. |
| What it writes | Tags only (`annotations`): needs reply, urgent, important and a category. It does not change your mail. |
| Needs | Nothing in `local` mode. A TypeSafe API key for Jev. |

## What it does

Smart looks at the sender and subject of a message and attaches up to four tags:

| Tag in the list | Meaning |
| --- | --- |
| `↩ REPLY` | needs reply |
| `! URGENT` | urgent |
| `◆ IMPORTANT` | important |
| `GITHUB`, `SHIPPING`, `BILLING`, … | category |

TideMail draws the tags as badges in the message list and the reading pane.

![Unified inbox with Smart tags: reply, urgent, important and category badges](images/plugin-smart-list.png)

*Tags in the message list after running Smart on the whole inbox. The selected message shows its tags again in the reading pane.*

Needs reply, urgent and important feed TideMail's **Needs You** view. A category on its own does not.

![Needs You view with the messages Smart tagged](images/plugin-smart-needs-you.png)

*Needs You lists messages with a needs-reply, urgent or important tag. Urgent ones come first.*

**Waiting on Them** does not use Smart. TideMail works it out from the conversation itself, with no plugin.

The sample mailbox in these screenshots is fictional. All screenshots use `local` mode.

### Modes

Smart has three modes, set in the plugin's settings.

| Mode | What happens | Network |
| --- | --- | --- |
| `local` | Fixed rules on the sender and subject. | None. |
| `hybrid` (default) | Local rules settle the certain cases. TypeSafe's Jev model judges the rest. | Only when Jev is asked. |
| `jev` | Jev judges every enabled decision. Local signals are passed as hints. | Every message. |

Without a TypeSafe API key, or if TypeSafe is unreachable, `hybrid` and `jev` fall back to the local rules for that message. A TypeSafe problem never makes the plugin fail.

When Jev is asked, Smart sends one request per message to `POST https://api.typesafe.ai/v1/systemone`. The request carries these fields, and no others:

- `from` (the sender)
- `subject`
- `has_attachment`
- `is_reply_in_thread`
- `automated_sender`
- `local_category`

The last three are worked out locally. Never sent: the body, raw headers, attachments, recipients (`to`, `cc`, `reply_to`), account and folder names, dates, flags, message IDs, passwords, OAuth tokens, any other API key, or TideMail's configuration. The TypeSafe key goes only in the `Authorization` header. Calls time out after 3.5 seconds and are not retried. Usage is billed to your TypeSafe account.

### What the local rules produce

Only positive signals are stored. A tag that does not apply is left out, and each run replaces the plugin's earlier tags on that message.

| Key | Value | When |
| --- | --- | --- |
| `needs_reply` | `true` | The subject asks the reader to do or answer something (for example "please confirm", "can you…", a trailing `?`, or `Re:` from a person). |
| `urgency` | `high` | The subject says it is urgent or has a deadline ("urgent", "asap", "deadline", "overdue"). |
| `importance` | `high` | Security alerts, account warnings, bills that are due, meeting changes, support replies, explicit requests from a person. |
| `category` | one of `security`, `calendar`, `github`, `billing`, `receipt`, `shipping`, `support`, `newsletter`, `social`, `notification`, `personal` | The first matching rule, in that order. |

Automated senders (`noreply@`, `notifications@`, `[bot]` and similar) switch off the softer reply rules, so a GitHub notification titled "Can you review this PR?" is not marked as needing a reply. Each tag carries a confidence. For local rules it is the fixed strength of the rule that fired, not a calibrated probability. The full rule tables are in the plugin's README.

### Why a message is tagged

Open the command palette (`ctrl+p`) and choose **Message annotations**. It shows **Needs You because:** with the reasons, then what the plugin stored, with its confidence, then the effective values.

![Message annotations for an urgent message: needs reply 80%, urgency 95%, importance 70%](images/plugin-smart-annotations.png)

*Message annotations: why this message is in Needs You, the values Smart stored, and their confidence.*

You can correct a tag yourself in this view with `e`. A correction overrides the plugin's value for that field and survives reruns. See the guide's "Local classification corrections".

## Install

In TideMail, open **Settings → Plugins** (or the command palette's **Browse available plugins…**) and press `b` to browse the catalog. Select **TideMail Smart (JEV)** and press `i`. TideMail shows what the plugin can do and asks first. It checks the download's checksum and never runs the plugin while installing. Automatic processing starts off.

To install by hand, copy `plugin.toml` and the `tidemail-plugin-smart` executable to `~/.config/tidemail/plugins/smart/` and restart TideMail.

Permissions are not an operating-system sandbox. A plugin is a program that runs as you. Only install plugins you trust. This one can use the network. See [Plugin security](plugin-security.md).

## Using it

- **By hand.** Press `ctrl+p` and choose **Run plugin on current message…**, or **Run plugin on all N messages in <folder>…**. Pick **TideMail Smart (JEV)**. A run on many messages always asks first and ends with a summary card (processed, changed, unchanged, failed, and what it found). The `p` key also opens the run picker. Smart has no report, so Enter in the plugin list does not run it.
- **Automatically.** Smart declares the `message.received` event. Turn on **Auto-process new mail** in its settings, or press `a` on it in the plugin list, and confirm. TideMail then sends it new, unread mail as it arrives. It never sends old mail or the first sync of a folder. Delivery is best effort. See [Plugin events](plugin-events.md).
- **In the plugin list.** `a` toggles automatic processing, `s` opens settings, `c` clears the plugin's stored tags and `r` shows the last result.

## Settings

Open them with `s` on the plugin in the plugin list.

![Smart plugin settings with classification mode set to local and Jev off](images/plugin-smart-settings.png)

*Settings as used for these screenshots: mode `local`, TypeSafe / Jev off, no API key.*

The first row, **Auto-process new mail**, is TideMail's own switch for the `message.received` event. The rest come from `plugin.toml`:

| Key | Label | Options / default | Meaning |
| --- | --- | --- | --- |
| `mode` | Classification mode | `local`, `hybrid`, `jev`; default `hybrid` | `local`: rules only, no network. `hybrid`: rules for certain cases, Jev for the rest. `jev`: Jev for everything, rules as fallback. |
| `jev_enabled` | TypeSafe / Jev | on / off; default on | Sends only the sender, subject and a few yes/no flags to `api.typesafe.ai`. Never the body, recipients or attachments. |
| `jev_api_key` | TypeSafe API key | secret | Stored in your system keychain. Without it, Smart uses its local rules. |
| `jev_model` | Jev model | `jev-latest`, `jev-1.13.0`; default `jev-latest` | `jev-latest` follows new releases. `jev-1.13.0` pins a version. |
| `local_rules_first` | Local rules first | on / off; default on | In hybrid mode, keep certain local categories without asking Jev. |
| `jev_needs_reply` | Jev: Needs reply | on / off; default on | Whether Jev decides this. Off means the local rule decides. |
| `jev_urgency` | Jev: Urgency | on / off; default on | Same, for urgency. |
| `jev_importance` | Jev: Importance | on / off; default on | Same, for importance. |
| `jev_category` | Jev: Category | on / off; default on | Same, for category. |

The settings screen also has **Test plugin configuration**. The plugin's README says it checks the key and model with one tiny request, which makes a network call.

The defaults are `hybrid` with Jev on, but nothing is sent to TypeSafe until you add an API key. In the code, Smart contacts Jev only when the mode is not `local`, Jev is on, and a key is set. To be sure it stays offline, set the mode to `local`.

## Privacy and permissions

`plugin.toml` declares:

```toml
events = ["message.received"]
capabilities = ["plugin.test"]

[permissions]
message_metadata = true
message_body = false
network = true
annotations = true
```

- `message_metadata`: sender, recipients, subject, date and flags. In `local` mode, the rules use only the sender and subject.
- `message_body = false`: Smart never receives bodies.
- `network = true`: needed for Jev. The plugin list shows it as "Network". See [Plugin permissions](plugin-permissions.md).
- `annotations`: lets it save tags. It does not change mail.

## Limits

- Only the subject and sender are used, so accuracy is limited, with or without Jev. Newsletter detection cannot see `List-Unsubscribe` headers or the body.
- Local rules match English keywords only. Jev handles other languages, less well than English.
- Automated-sender detection is pattern based and can miss or misfire.
- Confidence values are not calibrated. The Jev thresholds are starting points and were not tuned on real mail.
- TideMail shows at most three badges per row (needs reply, urgent, important, category, in that order). A message with all four shows no category badge in the row.
- Automated categories such as `github` or `notification` do not get `needs reply`. A person writing `Re:` is tagged as needing a reply at 0.60 confidence, so replies in long threads fill Needs You quickly.

## Source

[github.com/allisonhere/tidemail-plugins/tree/main/plugins/smart](https://github.com/allisonhere/tidemail-plugins/tree/main/plugins/smart)

# TideMail and the Tide ecosystem

TideMail can work with TideCal (calendar) and TideContacts over the Tide
Ecosystem Protocol (TEP): small JSON messages on local Unix sockets. It is
entirely optional. Each application is installed, configured and used on its
own; each owns its own data and never opens another's database; there is no
central daemon, no account, no cloud service and no AI involved.

With no other Tide application running, TideMail behaves exactly as it did
before: no extra entries, no errors, no waiting. Related pages:
[user guide](guide.md), [CLI](cli.md), [architecture](architecture.md).

## What you get

| Feature | Needs | Where |
|---|---|---|
| An invitation card under a message that carries a calendar invitation: title, time, organizer, state and conflicts | TideCal running | Reading pane |
| Answering an invitation: accept, decline or tentative, after an on-screen confirmation, producing a reply **draft** you review and send | TideCal running | `W`, or palette |
| A calendar panel: today's agenda, the next three events, conflicts for an open invitation, free time | TideCal running | `E`, or palette |
| Calendar: insert available times into the message you are writing | TideCal running | Compose palette |
| Calendar: create event from this message (form, then confirmation; the event links back to the message) | TideCal running | Palette |
| Calendar: open linked event | TideCal running; `calendar_command` to open it in TideCal | Palette |
| Calendar: review invitations (unanswered invitations in your cache) | TideCal running | Palette |
| A local service other applications call: search, headers, threads, calendar parts, draft creation | You start it | `tidemail ecosystem serve` |

TideMail only uses a TideCal that is **already running**. It never starts one.
When TideCal is missing the entries are shown disabled with the reason ("TideCal
is not running"), or hidden when `calendar = false`. If a TideCal you were using
goes away, TideMail says so once in the status line and pauses the features; it
never freezes and never repeats an error.

## Settings

All of it lives in an optional `[ecosystem]` table in `config.toml`. The table is
left out of the file until you set something, and existing configuration is
never rewritten by these features.

```toml
[ecosystem]
serve = false              # the interactive client also answers other Tide apps (default off)
calendar = true            # use a TideCal that is already running (default on)
calendar_command = ""      # path of the tidecal executable, used by "open linked event"
attachments = "calendar"   # what other apps may fetch: "calendar" (default) or "all"
```

- `serve` opens a socket. Leave it off unless you want another Tide application
  to talk to a running TideMail. `tidemail ecosystem serve` does the same
  without the interface, whatever this says.
- `calendar = false` removes every calendar entry and key. Nothing connects.
- `calendar_command` is the executable run as `tidecal tui --link tidecal://event/ID`
  (TideMail's screen is handed over while it runs). Without it, TideMail shows
  the event reference and how to enable opening. It is your choice of program;
  TideMail only ever passes it a validated event, occurrence or calendar link.
- `attachments = "all"` lets an application you granted `mail.attachments` fetch
  any attachment up to 256 KiB, not only calendar parts.

**Shared preferences.** Tide applications may share `~/.config/tide/shared.json`.
TideMail reads it for the one setting it has in common, the theme, with this
precedence: TideMail's own theme, if you chose one; else the shared theme; else
the default. A theme equal to the built-in default counts as not chosen. A
damaged shared file is reported once and ignored. TideMail never writes it.

## Permissions

Every other application is identified by name and holds only the scopes you gave
it in `~/.config/tide/grants.json` (mode 0600, reread on every change, so
revoking applies at once):

```json
{ "version": 1, "apps": { "tidecal": { "scopes": ["mail.read", "mail.search", "mail.attachments", "mail.draft"], "granted_at": "2026-12-07T09:00:00Z" } } }
```

| Scope | Allows |
|---|---|
| `mail.read` | Message headers, threads, attachment names and sizes, invitation list, `mail.open`, and the mail events |
| `mail.search` | `mail.search` |
| `mail.body` | The message text (`mail.message.get` with `body`) and snippets in search results. Separate on purpose. |
| `mail.attachments` | `mail.attachment.fetch` |
| `mail.draft` | `mail.draft.create` |
| `search.query` | `search.query` (mail results only) |
| `commands.register` | `commands.list`, `commands.invoke` |

The reverse direction is the same: TideCal decides what TideMail may do there.
`tidemail ecosystem status` shows what each running application has granted
TideMail. The socket is `0600` in a `0700` directory and checks the caller's
user; it is not isolation from malicious software running as you. Every call is
logged (caller, method, outcome; never parameters or mail text) to
`~/.local/state/tide/tidemail-audit.log`, capped at two files of 1 MiB.

## The service

`tidemail ecosystem serve` (or `serve = true`) publishes `tidemail.sock` and a
presence file `tidemail.json` in `$TIDE_RUNTIME_DIR` or `$XDG_RUNTIME_DIR/tide`.
It reads the same cache as the client, never contacts a mail server and never
sends mail. `tidemail ecosystem manifest --install` records where the executable
is so an application you have allowed can start it; `describe` prints the whole
contract.

| Method | Scope | Notes |
|---|---|---|
| `mail.search` | `mail.search` | The ecosystem search syntax (`from:`, `to:`, `after:`, `before:`, `has:attachment`, `is:unread`, quoted phrases, `-excluded`). 25 results per page, at most 100. Messages without a Message-ID are not listed. |
| `mail.message.get` | `mail.read` | Headers and attachment list. With `body: true` and `mail.body`: plain text, at most 64 KiB, control characters removed. Without the scope that request is refused. |
| `mail.thread.get` | `mail.read` | A message or thread reference; the conversation oldest first, one row per Message-ID, at most 200. |
| `mail.attachment.fetch` | `mail.attachments` | Calendar parts (`text/calendar`, `*.ics`) only, unless `attachments = "all"`. Cached contents only, at most 256 KiB; a larger part is refused, never truncated. |
| `mail.draft.create` | `mail.draft` | Creates an ordinary local draft you open and send yourself. Idempotent per caller and `idempotency_key`: a repeat returns the same draft, even if you have since sent or deleted it. At most 4 attachments of 256 KiB. |
| `mail.open` | `mail.read` | Shows a message or draft, but only when the service runs inside the interactive client; otherwise `opened: false`. |
| `mail.invitations.list` | `mail.read` | Cached messages with a calendar part that you have not answered through TideMail. |
| `search.query` | `search.query` | Mail only. Honors `type:` and `app:` filters. |
| `commands.list`, `commands.invoke` | `commands.register` | `tidemail.invitations`, `tidemail.search`, `tidemail.open`. |

Panels and notifications are not served: TideMail has no contextual panel to
offer other applications and no notification store of the ecosystem kind.

**References.** A message is `tide://mail/message/<account>~<Message-ID>`, where
`<account>` is the stable account ID from `accounts list` and the Message-ID has
no angle brackets. A conversation is `tide://mail/thread/…` with the same form
(its first message), a draft is `tide://mail/draft/<n>`. A cache ID (`cache:123`)
never appears in a reference; use `messages read --message-id` or the reference
itself on the command line to resolve one. Every reference is validated before
use; anything malformed or pointing elsewhere is refused.

**Events.** While the *interactive client* serves, it publishes
`mail.message.received`, `mail.message.read`, `mail.message.deleted` and
`mail.invitation.detected` to subscribers. Payloads hold references only. They
are best effort and **not durable**: nothing is replayed after a restart, and an
event is dropped when nobody listens. The headless service has no events.

## Invitations

Open a message whose attachments include a calendar part. When a TideCal that has
granted TideMail `calendar.invitations` is running, a card appears under the
header. TideMail previews the cached part (it is never fetched automatically),
passing the calendar text and the sender. The sender is the From address **only
when the message's own authentication results vouch for it** (DMARC pass, or DKIM
or SPF pass without a DMARC failure); otherwise TideMail says it could not verify
the sender and tells TideCal so.

Press `W`: the overlay shows title, time, organizer, your role, state, conflicts
and warnings. `a`, `d` or `t` chooses an answer; `y` confirms or `n` goes back.
TideMail then asks TideCal to record the answer (with the calendar text, sender
and the address the invitation was sent to, so TideCal need not remember the
preview) and opens a compose window with TideCal's reply: addressed to the
organizer, threaded to the invitation, the calendar reply attached. **You review
and press send. TideMail and TideCal never send an invitation answer on their
own.**

Answering the same way twice makes no second draft ("already answered"); the
answer is also remembered in TideMail's cache so the invitation drops out of
*Calendar: review invitations*.

## Safety rules the implementation follows

- Text from other applications and from invitations (titles, organizers, error
  messages) is untrusted: control characters, escape sequences and bidirectional
  overrides are removed before drawing, and it is never treated as a command, a
  link or markup.
- References are validated with the protocol's parser. An event is opened in
  TideCal only from a validated event, occurrence or calendar reference, passed
  as a separate argument to the program you named.
- Creating an event needs a form and a confirmation; the event contains only
  what you confirmed plus a link to the message (no body, no attendees from the
  message). Answering needs a confirmation. Neither sends anything.
- Requests to TideCal have a 5 second limit and never block the interface.

## Platforms

The calendar features and the service are built for Linux. TideMail still builds
and runs on macOS, FreeBSD and Windows (experimental) without them: there the
protocol library cannot check the peer's identity on a Unix socket, so the
service refuses connections and the calendar features stay disabled.

## Troubleshooting

`tidemail ecosystem status` is the first stop. "installed, not running" means
start the other application; "nothing granted to TideMail" means TideCal's
grants do not list TideMail; "incompatible" means a protocol version mismatch.
A disabled palette entry names the missing method or scope.

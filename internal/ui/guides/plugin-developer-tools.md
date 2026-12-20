# Plugin developer tools

TideMail includes headless commands for the contributor loop:

```text
scaffold → build → validate → test → install
```

They do not open Bubble Tea, connect to IMAP/SMTP, read the TideMail database,
or require configured accounts.

## Scaffold

```sh
tidemail plugin scaffold invoice-tagger
```

This creates a small dependency-free Go plugin with `plugin.toml`, `main.go`,
`go.mod`, `README.md`, and `.gitignore`. It refuses to overwrite an existing
directory. Use `--id` and `--name` when the directory ID and display name need
to differ:

```sh
tidemail plugin scaffold --id invoices --name "Invoice Tags" invoice-tagger
```

The generated plugin handles `ping` and `message.metadata`. Other languages
are supported as long as they implement the Plugin API v1 JSON protocol.

## Validate

```sh
tidemail plugin validate ./invoice-tagger
tidemail plugin validate ./invoice-tagger/plugin.toml
tidemail plugin validate --json ./invoice-tagger
```

Validation uses TideMail's production manifest parser and checks the API,
executable path and permissions, events, capabilities, and settings. Human
failures return exit code 1; usage/input errors return 2. JSON output contains
only the report and never secrets.

## Test

```sh
tidemail plugin test ./invoice-tagger
tidemail plugin test --metadata ./fixture.json ./invoice-tagger
tidemail plugin test --set mode=local ./invoice-tagger
tidemail plugin test --secret-env api_key=TYPESAFE_API_KEY ./invoice-tagger
tidemail plugin test --json ./invoice-tagger
```

The command runs a real API v1 `ping`, then metadata and
`message.received` checks when the manifest permits or declares them. The
same production protocol and annotation validators are used by TideMail at
runtime. A metadata fixture must match the fields in [Plugin protocol (API v1)](plugin-protocol.md).

Secret values are read from environment variables and are never printed. The
default test path is offline and does not run `plugin.test`; use
`--config-test --allow-network` only when explicitly testing a plugin's remote
configuration check. API v1 is not an OS sandbox, so only test plugins you
trust.

### Reports

For a plugin that declares `report.run`, `plugin test` also runs a complete
report through TideMail's real report driver and query engine, against a
synthetic mailbox loaded into a throwaway database in the temporary
directory. Your own mail and TideMail's data directory are never opened. The
check shows how many rounds and queries the report used:

```text
✓ report.run (2 rounds, 3 queries)
```

The built-in mailbox has a few conversations, categories, a correction, a
snooze, and sent mail from the last 30 days. Supply your own with
`--report-fixture`:

```sh
tidemail plugin test --report-fixture ./mailbox.json ./my-report
```

```json
{
  "me": ["me@example.com"],
  "now": "2026-09-27T12:00:00Z",
  "accounts": [{"name": "Work", "mailboxes": [
    {"name": "INBOX", "messages": [
      {"message_id": "<1@x>", "from": "Ann <ann@example.com>", "to": "me@example.com",
       "subject": "Invoice", "date": "2026-09-26T10:00:00Z",
       "annotations": [{"plugin": "smart", "key": "category", "value": "billing"}],
       "overrides": {"category": "work"}, "dismissed": false, "snoozed_until": ""}
    ]},
    {"name": "Sent", "flags": ["\\Sent"], "messages": []}
  ]}]
}
```

Messages take the header fields from [Plugin protocol (API v1)](plugin-protocol.md#messagemetadata)
plus `in_reply_to`, `references`, `read`, `starred`, `has_attachment`, and
`flags`; unknown fields (including any body) are rejected. The report starts
in the first account's first folder. `validate` lists the declared permissions
and capabilities, in both human and `--json` output.

### Screens and terminal programs

For a plugin that declares `ui.screen`, `plugin test` opens the screen the way
TideMail does (an `open` event with no state), parses the response with the
production screen parser and applies the same permission rules (a `preview`
action or a preview without `theme_preview` fails). The check shows what came
back:

```text
✓ ui.screen ("Tasks", 2 actions, 0 items)
```

`--screen-fixture` replays your own events after the open, with each reply's
`state` sent back with the next event, as TideMail does:

```sh
tidemail plugin test --screen-fixture ./events.json ./my-screens
```

```json
[
  {"action": "add"},
  {"action": "save", "values": {"title": "Water plants"}},
  {"action": "done", "item": "0"}
]
```

Each event is checked against the **previous** screen, so only things a user
could do are replayed: the action must exist and be enabled, an item action
needs an item that is in the list, `page.prev` and `page.next` need a paged
list, and nothing can follow a `close`. `type` defaults to `"action"`; `open`
events are not allowed because the test always opens first. A failing step
names itself, for example `✗ ui.screen step 2 (done): action "done" names item
"7", which is not on this screen`. The replay stops at the first failure.

The test never launches a `ui.terminal` program: it can take over the terminal
and do anything, so it only checks that `terminal_command` exists and is
executable. Try it by hand, in TideMail.

A JSON Schema for the response data is published at
[`schema/ui-screen.schema.json`](https://github.com/allisonhere/tidemail/blob/main/docs/plugins/schema/ui-screen.schema.json), with example
responses in [`examples/ui-screen/`](https://github.com/allisonhere/tidemail/tree/main/docs/plugins/examples/ui-screen) (a list, a form, a
close and a preview). The schema checks structure and numeric limits; the real
parser, run by `plugin test`, checks everything else. A complete starter is
[`examples/plugins/screen/`](https://github.com/allisonhere/tidemail/tree/main/examples/plugins/screen).

### Presentation preview

When a metadata response carries a `presentation`, `plugin test` prints what
the result card will say (title, summary, facts, reasons, confidence). An
invalid presentation is reported as a warning (`! presentation ignored: …`,
and `"warning"` in `--json` output) but never fails the test, as TideMail
keeps the annotations and drops only the presentation. `--verbose` also
prints the raw response JSON.

`--timeout` accepts a positive duration up to one minute. `--verbose` adds
elapsed times and sanitized diagnostics. Both human and JSON test failures
return exit code 1; usage/input errors return 2.

## CI

A plugin project can use the built TideMail binary in CI:

```yaml
- run: tidemail plugin validate .
- run: tidemail plugin test .
```

Build the generated Go starter with `-buildvcs=false` when the checkout is a
source directory without Git metadata.

# Plugin security and trust

> **TideMail plugins are executable software and are not a complete OS
> sandbox. Only install plugins you trust.**

A plugin runs with the user's own privileges. It can read the user's files
and use the network regardless of its manifest. What TideMail controls is what
it *hands* a plugin, how it *runs* it, and what it *keeps* from the result.

## Installing from the catalog

Plugins from the in-app catalog (Settings → Plugins → `b`) are downloaded only
from GitHub over HTTPS, checked against the SHA-256 in the signed catalog, unpacked as plain
files, and validated against the catalog before they replace anything. The
plugin is not run during install, and the confirm step lists the permissions
first. The catalog is signed with TideMail's release key, which is kept away from
GitHub, so a compromised plugins repository can't offer a changed plugin. Details: [Distributing plugins: the official catalog](plugin-distribution.md).

## What TideMail hands a plugin

- Only the request: message metadata for metadata methods (see
  [Plugin protocol (API v1)](plugin-protocol.md#messagemetadata)), the results of a report's
  read-only queries (see [Plugin reports and read-only queries](plugin-queries.md)), and the plugin's own
  settings.
- Its own secrets, as `TIDEMAIL_SECRET_*` environment variables, and nothing
  else secret.
- Message content only through `message.decode` and `message.prepare`, and
  only to plugins that declare `message_raw` or `message_compose`: the
  encrypted or signed part of a message you open, or the content of a
  message you send with Sign or Encrypt on. TideMail keeps decrypted text in
  memory and never stores it.
- Sender-check results (`auth` in the metadata: SPF, DKIM and DMARC as pass/fail
  values, and the server's spam flag) but not the headers they come from.
- Otherwise never message bodies, HTML, raw headers, attachments, AI summaries,
  database paths or handles, SQL, account passwords, OAuth tokens, API keys,
  other plugins' settings or secrets, TideMail's configuration, or file
  paths. Other plugins' stored annotations only through `query.annotations`,
  with the `annotations_query` permission.
- Data only after the [permission checks](plugin-permissions.md), which run in
  TideMail's plugin runtime for every call and every query.

> Query permissions allow TideMail to disclose selected structured data to a
> plugin. They do not grant direct database access. Aggregate analytics
> permissions disclose computed statistics without necessarily disclosing
> individual message records.

## How TideMail runs a plugin

| Restriction | Detail |
| --- | --- |
| No shell | The command is executed directly. There is no command string to inject into. |
| Relative executable | `command` must stay inside the plugin directory; absolute paths and `..` are rejected. |
| No `$PATH` lookup | `command = "python3"` means the file in the plugin directory. |
| No arguments | Input arrives only on stdin. |
| Working directory | The plugin directory. |
| Trimmed environment | Only `PATH`, `HOME`, `USER`, `LANG`, `LC_ALL`, `LC_CTYPE`, `LC_MESSAGES`, `TMPDIR`, `TZ`, the non-secret `GNUPGHOME`, `DISPLAY`, `WAYLAND_DISPLAY`, `XDG_CONFIG_HOME`, `XDG_DATA_HOME`, `XDG_STATE_HOME`, and `XDG_RUNTIME_DIR` (so a GnuPG plugin finds your keyring and can open a passphrase prompt), plus the plugin's own secrets. TideMail's own environment (client secrets, provider keys) is not passed on. |
| Timeout | 5 seconds per call, from start to exit. A report (several rounds) must finish within 30 seconds. |
| Process-tree kill | On timeout, cancellation, or quit, the whole process group is killed (Unix), so child processes do not linger. |
| Output limit | stdout above 1 MiB fails the call. |
| stderr limit | 16 KiB kept, 512 characters quoted in errors. |
| Bounded concurrency | One process per plugin at a time, and at most 3 plugin processes for message calls and report rounds overall. |
| Bounded reports | At most 8 rounds of at most 8 queries; 64 KiB of state; 4 MiB of results per round; at most 500 rows per page. |

The headless developer commands use the same direct process runner and output
limits. `tidemail plugin test` is an offline protocol check by default; it
does not run a remote configuration test. `--config-test` requires the
explicit `--allow-network` flag. This is an opt-in workflow guard, not an OS
network sandbox: a trusted executable with network permission can still make
its own network calls.

`--secret-env setting=ENV_VAR` supplies one declared secret setting from the
named environment variable. The value is passed only to that plugin and is
redacted from surfaced process diagnostics and JSON reports.

## What TideMail keeps and shows

- **Protocol validation:** exactly one JSON value, matching `api`, `type`,
  and `request_id`, consistent `ok`/`error`.
- **Annotation validation:** all or nothing, with limits on count, key
  syntax, value length and characters, and confidence
  ([Plugin annotations](plugin-annotations.md)). Stored with parameterized SQL; never
  used as code, commands, URLs, file paths, colors, or styles.
- **Sanitized display:** response data, errors, and stderr are stripped of
  control and format characters (terminal escapes, bidi overrides,
  zero-width characters) before drawing, and capped (16 KiB and 200 lines
  for result windows). Error messages replace the plugin directory path with
  `plugins/`.
- **Secret masking:** a plugin's secret values are replaced with `********`
  in its stdout and stderr before anything else sees them.
- **Read-only queries:** TideMail runs a report's queries itself, from fixed
  allowlists of methods, fields, scopes, and filters. No query can change
  mail or TideMail's state.
- **No actions without the user:** nothing in a response is treated as an
  instruction. TideMail never moves, deletes, flags, or sends mail, opens URLs,
  runs commands, or changes settings because of plugin output. The only calls
  that follow a plugin screen are ones the user caused with a key press, and
  the only host effect a response can ask for is a theme preview, which the
  user must have requested and which changes nothing until a separate,
  confirmed host action applies it.
- **Screens are validated and drawn by TideMail:** one JSON object of at most
  1 MiB, at most 32 levels deep, no repeated or unknown keys, no control,
  escape or bidi characters, and every limit in [Plugin screens and terminal hand-over](plugin-ui.md#limits). Ids
  TideMail sends back come only from the last screen it accepted.
- **Terminal programs are not filtered.** A `ui.terminal` program runs on the
  real terminal with the user's privileges and the allowlisted environment;
  TideMail approves it once per file content (a SHA-256 fingerprint), asks again
  when it changes, and cannot limit what it does. The TideContacts app that ships
  inside its plugin needs the same approval; one you installed yourself, on your
  `PATH`, does not. Permissions and approvals are
  not an operating-system sandbox.

## Advice for plugin authors

- Declare `network = true` if you contact any online service, and say in your
  settings help exactly what you send and where.
- Keep secrets out of stdout, stderr, logs, and response data.
- Fail closed: on unexpected input, answer with an error or exit non-zero;
  a failure never damages stored annotations.
- Keep calls fast. Five seconds covers a network round trip, not a batch job.

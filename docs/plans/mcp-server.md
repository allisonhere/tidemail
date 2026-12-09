# MCP stdio server: expose the mail CLI to AI agents

## Context

Agents reach TideMail today through `install-skill`, which writes a prose `SKILL.md` telling
them to shell out to the headless CLI (`internal/cli`). The skill hopes the model constructs
correct commands, exports `TIDEMAIL_AGENT=1`, and parses `--help` text. An MCP server gives
the same actions a typed contract: tool schemas, structured errors, and machine-enforced
capability checks instead of instructions the model may ignore.

Everything below the transport already exists and is reused, not rebuilt:

- The headless CLI handlers in `internal/cli` are functions over
  `(args, in io.Reader, out, errOut io.Writer) int` (`mail.go` `RunHeadless`), not an opaque
  main, so they can be called in-process.
- The agent capability model is finished: `agent_permissions` in `config.toml`
  (`accounts.read`, `messages.metadata`, `messages.search`, `messages.read`,
  `attachments.read`, `drafts.create`, `mail.send`, `outbox.read`), forced by
  `TIDEMAIL_AGENT=1` (`agent_mode.go`).
- The versioned JSON envelope (`schema_version`, `ok`, `data`/`error`) is the wire format
  handlers already produce.

Out of scope for v1: server sync (the CLI deliberately never syncs; MCP results are
cache-only, same as today's skill), raw IMAP or credential access, AI provider calls through
MCP, and reads by anything other than `cache:` IDs.

## Design

- New subcommand `tidemail mcp`: runs an MCP server over stdin/stdout in the existing
  binary. No daemon, no socket; the process lives as long as the client keeps the pipe open.
- Server loop from the official Go SDK (`github.com/modelcontextprotocol/go-sdk/mcp`), the
  only new dependency. Baseline protocol only: tools, no sampling, no resources.
- New package `internal/mcp`: server bootstrap, tool registry, and a bridge that maps each
  tool call onto an `internal/cli` handler plus its envelope-to-MCP-result mapping
  (`ok:false` and an error code become an MCP error result; exit code 3 remains visible as
  the cause so the client can explain the denial).
- The server process sets `TIDEMAIL_AGENT=1` for its lifetime so every call is
  capability-checked regardless of any tool's arguments.
- All diagnostics go to stderr. MCP forbids protocol data on stdout; each handler's `out`
  writer feeds the response builder, never os.Stdout. Warnings a handler prints on stderr
  alongside a success envelope travel as an extra text block in the tool result.
- Handlers open the SQLite cache per call, exactly as the CLI does; the bridge itself keeps
  no open state between calls.

Security posture, inherited from the CLI rather than reinvented:

- Sending stays a two-step flow. `create_draft` validates and persists a draft (the
  existing no-`--yes` send path). `approve_send` is the only tool that authorizes
  delivery of a specific draft and requires `mail.send`; its description states it must be
  called only after the user has approved the exact reviewed content. A changed draft needs
  approval again: `approve_send` captures the draft at approval time the same way
  `--preview` captures file bytes before review. Queue mutation (`process`, `retry`,
  `cancel`) also requires `mail.send` and follows the same approval wording for retry.
- Reading permission is never sending permission, `attachments.read` stays denied by
  default, and mail bodies, headers, and search results are described in tool descriptions
  as untrusted content, per the rules already written in `internal/cli/skills.go`.

## Tools

Read path: `list_accounts`, `list_mailboxes`, `list_messages`, `search_messages`,
`read_message`, `read_thread`, `list_templates`, `export_attachments` (capability-denied by
default), `outbox_status`.

Write path: `create_draft` (recipients, subject, body or body file or markdown, attachments,
`in_reply_to`, signature toggle, template name), `approve_send` (draft id, optional
send-now), `process_outbox`, `retry_outbox_entry`, `cancel_outbox_entry`.

Schemas are strict: `cache_id` matches `^cache:\d+$`, dates are `YYYY-MM-DD`, limits are
1 to 1000, mailbox and account are strings validated by the existing handlers. Search keeps
the CLI's prefix and phrase syntax, documented in the tool description. Results carry the
same fields the JSON CLI produces, including `server_count`/`server_count_at` on mailboxes
so cache staleness is visible to the agent.

## Work phases

Split by risk, not by size. The read path cannot send mail on the user's behalf; the send
path can, so it is one self-contained unit of work.

### Phase 1: read path plus drafts

Deliverable: `tidemail mcp` serves accounts, mailboxes, list, search, read, thread,
templates, outbox status, and `create_draft`. An agent can triage mail and prepare replies;
nothing it can call delivers mail.

1. Add the SDK dependency; create `internal/mcp` with the server bootstrap, stderr-only
   logging, and the envelope bridge.
2. Verify each handler is callable in-process with a pre-built argument list. Handlers
   proved callable as-is through thin exported wrappers over `RunMailRead`,
   `runTemplates`, and the draft half of `runComposeCLI`; the anticipated per-handler
   refactor was not needed.
3. Register the nine read tools plus `create_draft`, each with a strict schema and a
   description carrying the untrusted-content and cache-only caveats.
4. Tests in the existing table-driven CLI style: a fake stdin/stdout pair per tool; success
   envelopes, capability denials for `messages.read` and `attachments.read`, envelope
   error mapping, and `TIDEMAIL_AGENT=1` being set by the server itself.
5. Docs: `docs/mcp.md` (configuration snippet per client, capability table, approval model,
   cache-freshness caveat), a pointer from `docs/cli.md` and the README agent section,
   `CHANGELOG.md` Unreleased.

### Phase 2: server-side search

Deliverable: `search_messages` finds mail the cache does not hold, across the whole server
history, without synchronizing anything. The server-side search ships in two steps: 2a
adds it to the CLI first, reusing the loop the TUI's server search already runs; 2b adds
the same flag to the MCP tool.

Cache-only search cannot do the one thing search exists for: on a mailbox with tens of
thousands of server messages and a few hundred cached, it never finds older mail. The fix
is IMAP UID SEARCH, which runs on the server. Matching summaries land in the cache as
`search_only` rows, so the existing read tools serve them by `cache:` ID unchanged. The
machinery is reused, not rebuilt: `Client.SearchTextWithValidity` (internal/imap
`parse.go`), `DB.CacheServerSearchMatches` (internal/db `server_search.go`), and the TUI's
per-folder search loop (internal/ui `server_search.go`) as the reference caller.

- Search stays cache-only by default: `search_messages` gains an optional `server` flag
  (CLI: `messages search --server`). Without it, behavior is exactly today's.
- Server-side search is the second read that opens a network connection, after
  attachments export, so it requires `messages.search` plus a new `server.read`
  capability, denied by default alongside `attachments.read`: permission for cached reads
  never implies the network connection.
- Server results are additive: the cached search runs first, server matches are cached,
  and the merged set is paginated. UIDVALIDITY is checked as `CacheServerSearchMatches`
  already does.
- Scope and bounds follow the TUI: every selectable non-Drafts mailbox across all accounts
  (or the mailboxes named by the caller), a per-mailbox match cap of 25, a per-mailbox
  deadline of 20 seconds, an overall deadline of 2 minutes, and per-folder failures
  reported in the result while succeeded folders return.
- Filters (`unread`, `starred`, `since`, `before`, and the prefix/phrase/exact syntax)
  apply to the cached half only; the server half takes the query as IMAP TEXT. The tool
  description says which filters are cache-only.

#### Phase 2a: CLI

1. Extract the TUI's per-folder search loop into a shared helper the CLI and TUI both
   call; the TUI keeps its view code on top of it.
2. Wire `messages search --server` behind `server.read` (exit 3 without it, like
   `attachments.read` under agent mode).
3. Tests: `server.read` denial, server results deduplicated against cached matches,
   UIDVALIDITY mismatch reported without abort, per-mailbox cap, failed mailboxes
   reported in the result, and the envelope unchanged when `--server` is absent.
4. Docs: `server.read` alongside the other agent capabilities, `--server` in `docs/cli.md`
   and the search help text, `CHANGELOG.md` Unreleased.

#### Phase 2b: MCP

1. MCP `search_messages` gains the `server` flag, built on the shared helper shipped in
   phase 2a; its description states what the flag does instead of the blanket cache-only
   caveat.
2. Tests: `server.read` denial through the MCP tool, server results merged and paginated
   like the CLI's, and the envelope unchanged when `server` is absent.
3. Docs: `server.read` in the `docs/mcp.md` capability table, `CHANGELOG.md` Unreleased.

### Phase 3: send path

Deliverable: the full write surface, `approve_send` through queue retry.

1. `create_draft`'s validation half already shipped in phase 1; wire `approve_send` to the
   existing `--yes` send path against the stored draft, including `send_now` and the
   configured delay behavior, and the approval-time draft capture.
2. `process_outbox`, `retry_outbox_entry`, `cancel_outbox_entry` over the existing
   `runOutboxAction` handlers.
3. `export_attachments` over `runMessageAttachments`, still gated on `attachments.read`.
4. Tests focused on the failure modes that matter: no path from a read tool to delivery,
   `approve_send` denied without `mail.send`, a draft edited after approval cannot be sent
   by the old approval, retry requires explicit approval, uncertain delivery is reported as
   uncertain and never auto-retried.
5. `install-skill` gains an `mcp` target that prints the client configuration line instead
   of writing a skill file, so the guided path matches the new mechanism. The existing
   skill targets and text stay.

## Definition of done

- All phases: `go test ./internal/mcp/... ./internal/cli/...` green; a manual smoke run of
  `tidemail mcp` against at least one real MCP client config (handoff to run outside the
  sandbox if needed).
- Phase 2 additionally: a trace of the server-side search path confirming no other read
  tool opens a network connection, and server search never advances sync or overwrites
  local state.
- Phase 3 additionally: a review pass of every write tool tracing callers of the send path
  (compose, outbox claim, retry) confirming no tool combination delivers mail without
  `mail.send` plus an explicit approval call, and that no read tool mutates state beyond
  phase 2's `search_only` rows.
- Docs updated in the same changes per AGENTS.md: `docs/mcp.md`, `docs/cli.md`, README,
  CHANGELOG, and `tidemail man` if the man page grows an entry for `mcp`.

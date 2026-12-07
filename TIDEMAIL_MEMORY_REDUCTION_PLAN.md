# Reduce TideMail memory use

## Context

User asked whether memory use can be improved and chose all six areas found in review: (1) message lists load full bodies, (2) decoded-image cache bounded by count not bytes, (3) sync buffering, (4) small safe fixes, (5) draft/outbox blobs, (6) a way to measure. Nothing was measured before planning; sizes are estimates, so step 1 adds the measurement hook first and Verification compares before/after. End state: list rows carry no bodies, image/render caches have byte budgets, sync parses message by message, and a heap profile can be written on demand.

Repo: Go 1.26, `/home/allie/Projects/tidemail`, module `github.com/allisonhere/tidemail`. Never build over or install to the user's installed binary (AGENTS.md); build to `/tmp`. Spell "color" American.

## Approach

Order matters only where stated. Steps 1, 5, 6, 7, 8 are independent of each other. Step 3 depends on 2; step 4 depends on 2 and 3.

### 1. Heap-profile hook (measure first)

New file `main_memprofile.go` (package `main`):

```go
// writeMemProfile writes a heap profile to path after a forced GC. Errors go to stderr.
func writeMemProfile(path string) {
	runtime.GC()
	f, err := os.OpenFile(path, os.O_WRONLY|os.O_CREATE|os.O_TRUNC, 0o600)
	if err != nil { fmt.Fprintln(os.Stderr, "memprofile:", err); return }
	defer f.Close()
	if err := pprof.Lookup("heap").WriteTo(f, 0); err != nil { fmt.Fprintln(os.Stderr, "memprofile:", err) }
}
```

In `run()` (`main.go`, first statement, before the `plugin` short-circuit): `if p := os.Getenv("TIDEMAIL_MEMPROFILE"); p != "" { defer writeMemProfile(p) }`. Being the first defer registered it runs last, after Bubble Tea and the terminal reset. Exit-time only (SIGUSR1 does not exist on Windows; the repo builds there). Test `TestWriteMemProfile` in `main_test.go`: call `writeMemProfile(filepath.Join(t.TempDir(), "mem.pprof"))`, assert the file exists, is non-empty and starts with gzip magic `0x1f 0x8b`.

### 2. DB: lean list rows and targeted queries (`internal/db`)

`internal/db/messages.go`:

- Add to `Message`: `BodyOmitted bool // transient: BodyText, BodyHTML and RawHeaders were not loaded (list row). Never pass such a row to UpsertMessage; GetMessage returns the full row.`
- Add `func (m Message) WithoutBody() Message` — returns a copy with `BodyText, BodyHTML, RawHeaders = "", "", ""` and `BodyOmitted = true`.
- Add `const messageSummaryColumns` = the column list of `messageColumns` (line ~119) minus `messages.body_text, messages.body_html`, same order otherwise.
- Add `scanMessageSummaries(rows)`: copy of `scanMessages` (line ~735) without the two body scan targets, setting `m.BodyOmitted = true`.
- Add `func (db *DB) ListMessageSummaries(mailboxID int64, unreadFirst bool) ([]Message, error)`: SQL of `ListMessages` / `ListMessagesUnreadFirst` (lines 46–70) with the summary column list (unqualified names as there, minus `body_text, body_html`); `ORDER BY read ASC, date DESC, id DESC` when `unreadFirst`, else `date DESC, id DESC`.
- Add `func (db *DB) ListUnifiedInboxSummaries(unreadOnly, unreadFirst bool) ([]Message, error)`: SQL of `ListUnifiedInbox` / `ListUnifiedInboxUnreadFirst` (lines 124–165) selecting `messageSummaryColumns`.
- Search: add a trailing `lean bool` parameter to `searchScopedMessages` (line ~185) and `searchAllMessages` (line ~181). Update their callers: `SearchAllMessages` and `SearchAllMessagesPage` pass `false`; `message_scope.go:69` (CLI) passes `false`. When `lean`, the inline `columns` const omits `messages.body_text, messages.body_html`, and `scanMessagesWithContext` (line ~568) gets a `lean bool` parameter: when true it skips the two body scan targets and sets `BodyOmitted`; its only caller is `searchScopedMessages`. Add `func (db *DB) SearchAllMessageSummaries(query string, unreadFirst bool) ([]Message, error)` = `SearchAllMessages` with `lean=true`.
- Add `func (db *DB) GetMessagesByUIDs(mailboxID int64, uids []uint32) ([]Message, error)`: full rows (`messageColumns`, `scanMessages`) for `mailbox_id = ? AND uid IN (...)`, in chunks of 500 UIDs; empty input returns nil.
- Add `func (db *DB) RemoteDraftMirrored(mailboxID int64, uid uint32) (bool, error)`: `SELECT EXISTS(SELECT 1 FROM drafts WHERE mailbox_id = ? AND remote_uid = ?)`. Before relying on it read `db.go:447` (`idx_drafts_remote_uid`) and confirm the unique key is exactly `(mailbox_id, remote_uid)`; if it is not, match the index's columns.

`internal/db/drafts.go`: split `ListDrafts` (line ~192) into private `listDrafts(accountConfigID, accountName, accountUser string, withAttachments bool)`. `ListDrafts` calls it with `true` (unchanged behavior). Add `ListDraftsWithoutAttachments` calling it with `false`.

Unchanged on purpose: `ListMessages`, `ListMessagesUnreadFirst`, `ListUnifiedInbox*`, `SearchAllMessages*`, `ListUnifiedInboxPage`, `messageColumns` users (`attention.go`, `waiting.go`), the CLI, `mailview`, `mailcore` and `cmd/demoseed` keep full rows. Needs You, Waiting and Snoozed lists also keep full rows (their bounds are unverified; leave them).

### 3. UI: load lean rows, hydrate where bodies are read (`internal/ui`)

Switch the producers of `m.messages` to the lean queries:

- `sync.go` `loadMailboxMessagesCmd` (~236–238): `database.ListMessageSummaries(mailboxID, unreadFirst)`.
- `sync.go` `loadUnifiedInboxCmd` (~259–261): `database.ListUnifiedInboxSummaries(unreadOnly, unreadFirst)`.
- `sync.go` `searchAllMessagesCmd` (~284): `database.SearchAllMessageSummaries(query, unreadFirst)`.
- `server_search.go` `loadServerSearchMessages` (line ~173): after `database.GetMessage(match.id)`, set `msg = msg.WithoutBody()` before assigning the account/mailbox fields.
- `notify_actions.go` (~190–192): `ListMessageSummaries(mailbox.ID, m.cfg.Display.UnreadFirst)` replacing the if/else.

New file `internal/ui/body_hydrate.go`:

```go
// shownBodies holds the bodies of the messages the reading pane is showing,
// so View-time code can read them without a database call. Pointer-held on Model so copies share it.
type shownBodies struct{ byID map[int64][2]string } // [0]=BodyText, [1]=BodyHTML
func (s *shownBodies) reset()                       // nil-safe
func (s *shownBodies) put(msg db.Message)           // nil-safe
func (s *shownBodies) get(id int64) (text, html string, ok bool) // nil-safe

// fullMessage returns msg with its bodies filled in. Rows that are not BodyOmitted come back unchanged.
// Looks in m.shown first (safe in View), then m.db.GetMessage. On error or nil db the row is returned unchanged.
func (m Model) fullMessage(msg db.Message) db.Message

// loadFullMessage always reads from the database (never m.shown), so a re-render after a body refresh sees the new body.
func (m Model) loadFullMessage(msg db.Message) db.Message
```

Both copy only `BodyText`, `BodyHTML` (and clear `BodyOmitted`) from the stored row onto the list row, keeping the list row's Read/Starred/Flags/Summary/AccountName/MailboxName. Add field `shown *shownBodies` to `Model` (near `bodyCache`, `model.go:370`) and initialize `shown: &shownBodies{}` in the constructor (`model.go:591`, next to `bodyCache`).

Hydration sites (each one is a place that reads `.BodyText`/`.BodyHTML` of a row that may come from `m.messages`):

1. `content.go` `setViewportMessage(msg)` (line 377), first lines: `m.shown.reset(); msg = m.loadFullMessage(msg); m.shown.put(msg)`.
2. `content.go` `setViewportThread(thread)` (line 552), first lines: `m.shown.reset()`, then `thread.Messages = m.loadFullMessages(thread.Messages)` where `loadFullMessages` (add in `body_hydrate.go`) returns a new slice (never mutate the shared backing array) with every omitted row loaded via `loadFullMessage`, and `put` each into `m.shown`.
3. `content.go` `clearViewportMessage` (line ~636): `m.shown.reset()`.
4. `summary.go` `openSummary`: after the nil check, `full := m.fullMessage(*msg)`; use `full` for `m.summaryMessage` and `m.aiSummarizeCmd(full)`. `msg.Summary` check stays on `*msg`.
5. Reply/forward: `commands.go:225` and `:238`, `model.go:2778` and `:2796` — pass `m.fullMessage(*msg)` / `m.fullMessage(*cur)` to `NewReply` / `NewReplyAll`. `forwardSource` (`commands.go:387`): first line `msg = m.fullMessage(msg)` (covers `commands.go:251` and `model.go:2814`).
6. Unsubscribe: `handleUnsubscribe` (`unsubscribe.go:225`) first line `cur = m.fullMessage(cur)` (covers `model.go:2846` and `plugins.go:544`; `performUnsubscribe` and `unsubscribeHost` read the hydrated copy stored in `m.pendingUnsubscribe`). `plugins.go:543`: `messageUnsubscribeTarget(m.fullMessage(*m.plugins.result.message))`. `pluginResultMessage` (`plugins.go:680`): hydrate each of its three returned copies with `m.fullMessage` (this is the origin of `finishMessageCard`'s `source`, `plugin_card.go:185`, and of the bulk-run source at `plugin_bulk.go:182`).
7. PGP: `pgp.go:103` `pgpLooksProtected(m.fullMessage(msg), m.contentAttachments)`; `pgp.go:128` `pgpLooksProtected(m.fullMessage(*msg), m.contentAttachments)`; `pgpEncryptedUnread` (`pgp.go:139`) first line `msg = m.fullMessage(msg)`. These run at View time and hit `m.shown` for the displayed message.
8. Images: `currentViewMessages` (`rich_images.go:1123`) returns `[]db.Message{m.fullMessage(*msg)}`. (`imageContext`, `remoteImageURLsFor`, `trusted_images.go` then read hydrated data.)
9. Already hydrated by 1–2, no edit: `message_render.go` (reads the `msg` passed down), `content.go:403` and `:566` fingerprints.
10. Full rows, no edit: `drafts.go:317` (fed by step 4), `pgp.go:79` (decrypt result), `compose.go:487–493` (receives the hydrated reply source).

After editing, run `grep -n '\.BodyText\|\.BodyHTML' internal/ui/*.go | grep -v _test` and confirm every remaining read is fed by one of the sites above; any other read of a list row gets `m.fullMessage(...)` at its origin.

Do not add a cache across `setViewport*` calls: `shown` is rebuilt on every call, so a body refreshed in the database shows on the next render, as today.

### 4. Targeted queries instead of whole-folder loads (`internal/ui`)

- `filter_runner.go` `applyRulesOnArrival` (line ~304): replace `ListMessages(mailbox.ID)` and the `byUID` map build with `uids := UIDs of newMsgs`; `stored, err := database.GetMessagesByUIDs(mailbox.ID, uids)`; build `byUID` from `stored`. Rest unchanged. `applyRulesCmd` (line ~233) stays on `ListMessages`: user-triggered, body rules need bodies.
- `drafts.go` `importRemoteDraftsCmd` (line ~271): `msgs, err := database.ListMessageSummaries(mailboxID, false)`. In the loop, after the `msg.UID == 0` skip: `if mirrored, err := database.RemoteDraftMirrored(mailboxID, msg.UID); err != nil { return DraftsLoadedMsg{MailboxID: mailboxID, Err: err} } else if mirrored { continue }`, then `full, err := database.GetMessage(msg.ID)` (same error return) and use `full` for `draftBodyText(full)` and the rest. Behavior is identical to today's `INSERT OR IGNORE`, minus loading bodies and attachment blobs for already-mirrored drafts.

### 5. Draft sweep without attachment blobs

`draft_sync.go:74`: `database.ListDraftsWithoutAttachments(configID, name, user)`. The loop reads only `Dirty`, `ID`, `UpdatedAt`, `AccountConfigID`, `RemoteUID`, `MailboxID`; `PushDraft` re-reads by ID. The UI draft lists (`drafts.go:240`, `:268`, `:310`) keep `ListDrafts` because opening a draft needs attachment bytes.

### 6. Image caches (`internal/richmail`, `internal/ui/rich_images.go`)

`internal/richmail/decode.go`:
- Add `const storedImageSide = 2048` and `func fitStored(img image.Image) image.Image`: if both sides <= 2048 return `img`; else scale by `2048/max(w,h)` into `image.NewNRGBA` with `xdraw.ApproxBiLinear.Scale(dst, dst.Bounds(), img, b, xdraw.Src, nil)` (`xdraw "golang.org/x/image/draw"`, already a dependency via `internal/termimage/scale.go`); sizes rounded to nearest, minimum 1.
- In `Decode`, store `Image: fitStored(img)`; `Width`/`Height` stay the original dimensions (layout uses them for aspect and placement).
- Add `func (d *Decoded) Bytes() int64`: by concrete type — `*image.NRGBA`, `*image.RGBA`, `*image.Gray`, `*image.Paletted`, `*image.NRGBA64`, `*image.RGBA64`, `*image.Gray16`: `len(Pix)`; `*image.YCbCr`: `len(Y)+len(Cb)+len(Cr)`; default: `Bounds().Dx()*Dy()*4`.

`internal/ui/rich_images.go`:
- Replace `maxDecodedCacheEntries` (line 167) with `const maxDecodedCacheBytes = 48 << 20`. Store: `decoded map[string]*decodedEntry` with `type decodedEntry struct{ d *richmail.Decoded; bytes int64; used uint64 }`, plus `decodedBytes int64`, `decodedClock uint64`, `decodedBudget int64` (set to `maxDecodedCacheBytes` in `newUIImageStore`, line ~193; tests may lower it).
- `cachedDecode` (line 350): on hit set `used = ++decodedClock`.
- `storeDecode` (line 357): `n := d.Bytes()`; if `n > decodedBudget` do not retain (the caller still uses `d` for this render); else evict least-recently-used entries (smallest `used`) until `decodedBytes+n <= decodedBudget`, replacing any entry already under `key` first; insert.
- `planEmbeddedImage` (line 726) and `planRemoteImage` (line 749): store the decode only if the finalized plan has `emit == true`. For the embedded path: keep the cache lookup; on miss resolve without storing, call `finalizeImagePlan`, then `if plan.emit { storeDecode(key, d) }`. Same for the remote path (move `storeDecode` after `finalizeImagePlan`). Decorative images that are never shown are no longer retained (they re-decode on a render-cache miss; acceptable).
- `renderImage.image` pointers inside `bodyCache` (64) and `viewportCache` (24) still retain decodes past the byte budget; with the 2048 px cap each is at most ~12.6 MiB. Accepted; do not change `renderImage`.

### 7. Small fixes

- `internal/richmail/remote.go:67–80`: add `DisableKeepAlives: true` to the per-call `http.Transport` (a new transport per `Fetch` means idle connections are never reused).
- `rich_images.go` `fetchRemoteImagesCmd` (line ~1020): inside the fetch loop keep a running `total int`; once `total >= maxRemoteBatchBytes` (new `const maxRemoteBatchBytes = 32 << 20`, same as `maxRemoteCacheBytes`), append the remaining URLs as `remoteFetchResult{url: u, err: errRemoteBatchBudget}` without fetching (new `var errRemoteBatchBudget = errors.New("remote image batch limit reached")`). Such entries render as blocked with the existing reload offer.
- `internal/ai`: add `const maxResponseBytes = 4 << 20` (in the file declaring the shared AI helpers, or `claude.go` if none). Wrap `resp.Body` as `io.LimitReader(resp.Body, maxResponseBytes)` at every `json.NewDecoder(resp.Body)` in `gemini.go` (2), `openai.go` (2), `ollama.go` (2) — find with `grep -n 'json.NewDecoder(resp.Body)' internal/ai/*.go` — and use the const in place of the literal `4<<20` at `claude.go:64`.
- `pgp.go`: add `order []int64` to `pgpState` and `func (s *pgpState) put(id int64, e *pgpEntry)` that sets `entries[id] = e`, moves `id` to the end of `order`, and while `len(entries) > maxPGPEntries` (new `const maxPGPEntries = 8`) deletes the oldest entry in `order` whose `pending` is false. Replace the two direct writes (`pgp.go:~212` pending entry, and the store in `handlePGPDecoded`, ~245) with `put`.
- `model.go:1354` (`MailboxSyncedMsg` handler): replace the unconditional `loadAddressBookCmd()` with `if time.Since(m.addressBookLoadedAt) > 10*time.Minute { cmds = append(cmds, m.loadAddressBookCmd()) }`. Add field `addressBookLoadedAt time.Time` next to `addressBook` (`model.go:396`), set to `time.Now()` in the `AddressBookLoadedMsg` case (`model.go:1604`) when `msg.Err == nil`. Startup (`model.go:1026`) and contacts-changed (`model.go:4052`) loads are unchanged. Cost: addresses from brand-new mail can lag up to 10 minutes in autocomplete.
- `internal/mailapp/delivery.go` (~129): `needsIdentity := msg.Date.IsZero() || msg.MessageID == ""` before `msg.EnsureIdentity(msg.From)`; run the existing marshal + `UPDATE outbox SET message_json=?` block only when `needsIdentity` (`Enqueue` already stamps identity, so queued mail no longer rewrites its whole attachment payload before every send). Keep the error handling inside the guarded block.

### 8. IMAP streaming (`internal/imap`)

- `parse.go` `fetchNumSet` (line ~243): replace `cmd.Collect()` and the second loop with:
  ```go
  cmd := c.conn.Fetch(numSet, fetchOptions)
  var results []db.Message
  for {
      data := cmd.Next()
      if data == nil { break }
      buf, err := data.Collect()
      if err != nil { _ = cmd.Close(); return nil, fmt.Errorf("fetch: %w", err) }
      parsed, err := parseIMAPMessage(buf)
      if err != nil { continue } // a malformed message is skipped, as before
      results = append(results, parsed)
  }
  if err := cmd.Close(); err != nil { return nil, fmt.Errorf("fetch: %w", err) }
  return results, nil
  ```
  Each raw message is released after parsing instead of all raw bodies being held beside all parsed ones. (go-imap v2.0.0-beta.8: `Next` returns nil on end or error; `Close` returns the error.)
- `client.go` `ServerState` (line ~295): allocate `msgs = make([]ServerMessage, 0, selectData.NumMessages)`; iterate `cmd := c.conn.Fetch(...)`, `for data := cmd.Next(); data != nil; data = cmd.Next()` with `buf, err := data.Collect()` (error → `_ = cmd.Close()` and return `fmt.Errorf("fetch state: %w", err)`), build each `ServerMessage` as today; end with `if err := cmd.Close(); err != nil { return nil, uidValidity, fmt.Errorf("fetch state: %w", err) }`. Removes the intermediate `[]*FetchMessageBuffer`.
- Not changed: per-message attachment size caps (they need BODYSTRUCTURE, which `fetchNumSet` omits on purpose for iCloud, #62) and `FetchRaw`.

## Critical files & anchors

- `internal/db/messages.go` — `ListMessages*`, `ListUnifiedInbox*` (46–165), `searchScopedMessages` (185), `scanMessages` (735), `scanMessagesWithContext` (568).
- `internal/ui/content.go` — `setViewportMessage` (377), `setViewportThread` (552); the hydration choke points.
- `internal/ui/rich_images.go` — `storeDecode` (357), `planEmbeddedImage` (726), `fetchRemoteImagesCmd` (~1000).
- `internal/imap/parse.go` — `fetchNumSet` (~243).
- `internal/ui/sync.go` — list loaders (227–290), the producers of `m.messages`.

## Verification

All commands from `/home/allie/Projects/tidemail`. Build output goes to `/tmp`, never over the installed binary.

1. Static: `go build -o /tmp/tidemail-mem . && go vet ./... && golangci-lint run ./...` (CI lint failed earlier on staticcheck; it must pass).
2. New tests (write them; they must fail without the change):
   - `internal/db`: `TestListMessageSummariesOmitBodies` — insert two messages with non-empty `BodyText`/`BodyHTML` (copy mailbox/message setup from the nearest existing `internal/db/*_test.go` calling `UpsertMessage`); `ListMessageSummaries`, `ListUnifiedInboxSummaries` (inbox mailbox) and `SearchAllMessageSummaries` return rows with empty bodies, `BodyOmitted == true`, all other fields equal to the full query's rows; `GetMessage` returns the bodies and `BodyOmitted == false`. `TestGetMessagesByUIDs` — 600 UIDs spanning two chunks, unknown UIDs ignored.
   - `internal/ui`: `TestLeanRowsHydrateOnDisplay` — build the model like `readPendingModel(t)` (see `conversation_read_test.go`), seed a message with a unique body marker in the DB, `m = settle(t, m, m.loadMailboxMessagesCmd(m.mailboxes[0].ID))`; assert `m.messages[0].BodyOmitted` and empty bodies; call `m.setViewportForCurrentRow()` and assert the marker appears in `m.viewport.View()` / content; assert `m.fullMessage(*m.currentRowMessage()).BodyText` contains the marker; repeat with threading on (`m.cfg.Display.ThreadedConversations = true; m.applyFilter()`); assert `messageUnsubscribeTarget(m.fullMessage(row))` finds a `List-Unsubscribe`/body link on a seeded message whose list row was loaded lean.
   - `internal/ui`: `TestDecodedCacheByteBudget` — `s := newUIImageStore(...)`, `s.decodedBudget = 10<<20`; store `a`, `b` (4 MiB NRGBA each), `cachedDecode(a)`, store `c` (4 MiB): `b` evicted, `a` and `c` present; an entry over budget is not retained.
   - `internal/richmail`: `TestDecodeDownscalesLargeImages` — a 4000x1000 PNG decodes with `Width == 4000`, `Height == 1000`, `Image.Bounds()` 2048x512.
   - `internal/ui`: `TestPGPEntriesBounded` — insert 12 finished entries via `put`; at most `maxPGPEntries` remain, newest kept, a pending entry never evicted.
   - `main_test.go`: `TestWriteMemProfile` (step 1).
3. Existing suites for touched code, once, after the last edit: `go test -count=1 ./internal/db ./internal/richmail ./internal/ai ./internal/imap ./internal/mailapp ./internal/ui .`. Expected churn: UI tests that `UpsertMessage(*msg)` on rows loaded by the lean loaders (e.g. `conversationReadModel`) would write blanked bodies; change those tests to build the row from `GetMessage` or the full `ListMessages`.
4. Before/after heap (answers whether it worked): on a cache of at least 2000 messages with bodies (use `cmd/demoseed` to build one — read its usage first, unverified — or the user's own DB copied to a temp `XDG` dir), run `TIDEMAIL_MEMPROFILE=/tmp/before.pprof` with a binary built from the current `main` (`git stash` or a worktree), open the inbox, quit; repeat with `/tmp/after.pprof` from the working tree; compare `go tool pprof -sample_index=inuse_space -top /tmp/before.pprof` and `/tmp/after.pprof`. Expect `db.scanMessages` / `database/sql` string bytes to drop sharply; report the numbers.

## Assumptions & contingencies

- Hydration on cursor move costs one primary-key `GetMessage` per displayed message; accepted (single row, same synchronous DB pattern as `GetAttachmentsMeta` there). If a UI test shows measurable lag with a very large body, keep the design and report it.
- 2048 px stored-image cap and 48 MiB decode budget are chosen, not measured; adjust the two constants after the before/after heap comparison only if the user asks.
- If `idx_drafts_remote_uid` is not exactly `(mailbox_id, remote_uid)`, key `RemoteDraftMirrored` on the index's real columns so skip-vs-insert matches `INSERT OR IGNORE`.
- If a hydration site in step 3 is found that this list missed (the grep in step 3), hydrate it at the origin of its message with `m.fullMessage`; do not add a fallback in `db.Message` accessors.
- Address-book throttle (10 minutes) is a user-overridable tradeoff: shorter means fresher autocomplete, more scans.

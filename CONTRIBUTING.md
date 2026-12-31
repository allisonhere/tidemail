# Contributing to TideMail

Thanks for helping out! A few quick notes:

- **Reporting**: file bugs and rough edges with the
  [bug report form](https://github.com/allisonhere/tidemail/issues/new/choose).
  Feature ideas go to
  [Discussions → Ideas](https://github.com/allisonhere/tidemail/discussions/categories/ideas),
  where others can vote on them.
- **Choosing a branch** — 1.x is feature-frozen. Target `main` for bug fixes,
  security, performance, compatibility, documentation and refinements to
  existing behavior. Please keep new feature ideas in Discussions.
- **Architecture**: see [`docs/architecture.md`](docs/architecture.md) for the package map and key flows.
- **Before pushing**, run the same checks CI does:
  ```bash
  gofmt -w .
  go build ./...
  go vet ./...
  go test ./... -race
  golangci-lint run
  ```
  CI (`.github/workflows/ci.yml`) checks pull requests and pushes to `main`,
  with some documentation-only changes excluded.
- **Lint** (`golangci-lint`) is enforced and the tree is clean — keep it that way by
  running `golangci-lint run` before pushing.
- **Error handling**: surface failures to the user (`setStatus`) or the fetch log rather
  than dropping them; mark deliberate ignores with `//nolint:errcheck`.
- **Tests**: prefer table-driven tests; the UI package sandboxes config/data dirs via
  `testmain_test.go`.
- **Long-lived UI commands**: in `internal/ui`, wrap every tick, timer, watcher or
  listener command in `m.backgroundBuilder(func() tea.Cmd { … })` (build the timer
  inside) or `m.backgroundCommand(cmd)`. The app runs them unchanged; tests that
  drive the model with `settle` skip them. A missed one makes those tests hang
  until the test timeout instead of failing quickly. Build the settings panel
  with `m.newSettingsPanel()` and the account manager with
  `m.newAccountManager()`; both carry the model's `backgroundPolicy`.
- **UI race-test shards**: CI runs the `internal/ui` race tests in four
  time-balanced shards through `scripts/shard-ui-tests`. Slow test durations
  live in `scripts/ui-test-timings.json`; tests not listed there get a default
  weight, and stale timings keys fail the shard step. After changing slow
  tests, refresh the timings from a passing race run (Go 1.26.12):
  ```bash
  go test ./internal/ui -race -timeout 20m -count=1 -json | go run ./scripts/shard-ui-tests -update-timings scripts/ui-test-timings.json
  ```
  To check one shard locally:
  ```bash
  run=$(go run ./scripts/shard-ui-tests -total 4 -index 0)
  go test ./internal/ui -race -timeout 20m -count=1 -run "$run"
  ```
  Verify the helper with `go test ./scripts/shard-ui-tests`. To roll back to a
  single race run, revert the CI sharding change and run
  `go test ./... -race -timeout 20m`; there is no persistent state to clean up.
- **UI preview flags**: see [`docs/flags.md`](docs/flags.md), including the
  App Password-only Gmail preview.
- **Commits/releases**: releases are cut from `v*` tags via `deploy.sh`. The tag
  builds a draft, which the maintainer signs and publishes from the same console.
  **Sign release** there also signs a waiting draft of the plugins repository
  (`ALSO_SIGN` in `deploy.conf`), from its checkout at `../tidemail-plugins`.
  GitHub Immutable releases must stay enabled so published tags and assets cannot
  be changed; `sign-release.sh` checks the `immutable-releases` setting before
  signing and verifies the published release reports immutable after
  publication. The documented install command is pinned to an immutable release
  tag (`releases/download/v1.16.0/install.sh`); that pins the installer script,
  not the TideMail version it installs. Update the documented tag only when
  `install.sh` itself changes.
- **Packaged builds**: If you package TideMail for a package manager, set
  `UpdatesManagedExternally` to the update command users should run to perform
  updates. A non-empty value disables the GitHub update checker and is shown
  verbatim in **Settings > Updates**. Make sure to properly quote/escape the
  command for `-ldflags` because it likely contains spaces and shell operators:
  ```bash
  go build \
    -ldflags "-X 'github.com/allisonhere/tidemail/internal/update.UpdatesManagedExternally=sudo apt update && sudo apt install --only-upgrade tidemail'" \
    -o tidemail .
  ```
  Leave it unset for normal release builds.
- **Nix flake**: no Nix knowledge is needed day to day. After a `go.mod` or
  `go.sum` change lands on `main`, the Nix workflow
  (`.github/workflows/nix.yml`) opens a `build(nix): update vendorHash` PR, and
  once a month it opens a `build(nix): update flake.lock` PR; merge them when
  they appear. Those PRs don't trigger CI on their own; close and reopen one to
  run it. Releases need no flake changes. To fix the hash locally instead, run
  `bash scripts/update-nix-vendor-hash.sh` (requires Nix). The one manual edit:
  when `go.mod` moves to a new Go minor version (e.g. 1.27), change both
  `go_1_26` references in `flake.nix` to match.

#!/usr/bin/env bash
#
# Tide release console — one script for every Tide app.
#
# A small TUI for cutting a release: version bump, release notes,
# verification, the GitHub release, and publishing the -bin package to the AUR.
#
# This file is identical in every Tide repository. What differs between the
# apps - name, repository, binaries, colours - lives in deploy.conf beside it.
# Change the console in one repository, then copy it to the others with
#
#     ./deploy.sh --sync ../tide ../tidemail ../tideftp ../tidesms ../tidedeck
#
# Deliberately not `set -e`: an interactive loop must survive a failed step and
# redraw, not exit mid-frame. Every step reports its own status instead.
set -uo pipefail

DEPLOY_SCRIPT_VERSION="3.3.0"

PROJECT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
SELF="$PROJECT_DIR/$(basename "${BASH_SOURCE[0]}")"
DIST_DIR="$PROJECT_DIR/dist"
CONF_FILE="$PROJECT_DIR/deploy.conf"

# ── Per-app configuration ────────────────────────────────────────────────────
# Defaults first; deploy.conf overrides them. See the comments in any
# repository's deploy.conf for what each one means.

APP_NAME=""            # shown in the title: "TideSMS"
BINARY_NAME=""         # the main binary, and the prefix of every release asset
REPO=""                # owner/name on GitHub
AUR_PKGNAME=""         # usually "$BINARY_NAME-bin"
BINARIES=()            # "name:go-package" for each binary a release ships
CHECKSUMS_ASSET="SHA256SUMS"
GO_BUILD_FLAGS=(-trimpath)
VERSION_VAR="main.version"
# goos goarch asset-arch: the asset-arch is what the file names say.
BUILD_TARGETS=(
  "linux  amd64 x86_64"
  "linux  arm64 aarch64"
  "darwin amd64 x86_64"
  "darwin arm64 aarch64"
)
# "changelog" promotes CHANGELOG.md's Unreleased section, which the release
# workflow publishes; "generated" leaves the notes to GitHub; "auto" picks
# changelog when CHANGELOG.md exists.
RELEASE_NOTES="auto"
# "name:path" for each extra file the PKGBUILD downloads from the tag. Each is
# hashed at the tag and passed to render-pkgbuild.sh as --sha256-<name>.
AUR_TAG_FILES=()
# A script that signs a release and makes it public, for an app whose release
# workflow leaves a draft. The console runs it as "SIGN_SCRIPT vX.Y.Z" on the
# plain terminal, where it can ask for a passphrase, and as "SIGN_SCRIPT --check"
# to see whether the key is ready. Empty: the workflow publishes by itself.
SIGN_SCRIPT=""
# The public keys an app that signs is signed with, one "ssh-ed25519 AAAA..."
# line each. The console checks a published signature against these keys before
# it uses the release's checksums. The signature's namespace must be
# "BINARY_NAME-release-vX.Y.Z".
SIGNERS_FILE="internal/update/release_signers"
# Releases of other repositories that "Sign release" signs too, when one is
# waiting as a draft: "name:checkout:owner/repo:script:asset". The checkout is
# relative to this repository, the script to the checkout; it is run as
# "script vX.Y.Z" and must upload asset.sig and publish the release.
ALSO_SIGN=()
BUILD_NOTE=""          # a line shown by the local build, if the app needs one
ACCENT_RGB="94;196;215"   # the one accent colour: title and cursor
AUR_HOST="aur.archlinux.org"
GITHUB_FILE_LIMIT_BYTES=$((100 * 1024 * 1024))
# Untracked top-level directories that never belong in a release commit, even
# when .gitignore forgot them: build caches and scratch space. Any other
# untracked group is also held back when it is big (see below).
COMMIT_REFUSE_DIRS=(.test-tmp node_modules .gocache .gomodcache .cache tmp)
COMMIT_SOFT_LIMIT_MB=10   # an untracked group over this size is held back
COMMIT_SOFT_LIMIT_FILES=200   # …or one with more files than this
# Untracked files whose name matches are held back too: working notes and
# editor or merge leftovers, not part of a release.
COMMIT_REFUSE_FILES=('HANDOFF*.md' 'BUG-REVIEW*.md' '*.orig' '*.rej' '*.log' '*.swp')
# How long to wait for the release workflow to publish its assets.
ASSET_WAIT_SECONDS=900

load_config() {
  if [ ! -f "$CONF_FILE" ]; then
    echo "deploy.sh: no deploy.conf beside the script ($CONF_FILE)." >&2
    echo "Copy one from another Tide repository and change the app's details." >&2
    exit 2
  fi
  # shellcheck source=/dev/null
  source "$CONF_FILE"
  local missing=()
  [ -n "$APP_NAME" ] || missing+=(APP_NAME)
  [ -n "$BINARY_NAME" ] || missing+=(BINARY_NAME)
  [ -n "$REPO" ] || missing+=(REPO)
  [ "${#BINARIES[@]}" -gt 0 ] || missing+=(BINARIES)
  if [ "${#missing[@]}" -gt 0 ]; then
    echo "deploy.sh: deploy.conf does not set: ${missing[*]}" >&2
    exit 2
  fi
  [ -n "$AUR_PKGNAME" ] || AUR_PKGNAME="${BINARY_NAME}-bin"
  AUR_REMOTE="ssh://aur@${AUR_HOST}/${AUR_PKGNAME}.git"
  case "$RELEASE_NOTES" in
    auto) [ -f "$PROJECT_DIR/CHANGELOG.md" ] && RELEASE_NOTES=changelog || RELEASE_NOTES=generated ;;
    changelog | generated) ;;
    *) echo "deploy.sh: RELEASE_NOTES must be auto, changelog or generated" >&2; exit 2 ;;
  esac
}

notes_from_changelog() { [ "$RELEASE_NOTES" = "changelog" ]; }

signs_releases() { [ -n "$SIGN_SCRIPT" ]; }

# asset_name OS ARCH is the tarball a release carries for one target.
asset_name() { printf '%s-%s-%s.tar.gz' "$BINARY_NAME" "$1" "$2"; }

# ── Command line ─────────────────────────────────────────────────────────────

DRY_RUN=0
PRESET_VERSION=""
MODE="console"
SYNC_TARGETS=()

usage() {
  cat <<'USAGE'
Usage: ./deploy.sh [--dry-run] [--release vX.Y.Z]
       ./deploy.sh --check
       ./deploy.sh --sync DIR [DIR...]

  -n, --dry-run   Rehearse: no commit, push, tag, or file is written.
                  Toggle it from inside the console with `d`.
      --release vX.Y.Z
                  Start the console with this version chosen, as if it had
                  been picked during Release: build, notes and tag use it.
      --check     Print the release-readiness checklist and exit:
                  0 when nothing fails, 1 otherwise. No terminal needed.
      --sync      Copy this console into other Tide repositories, each of
                  which keeps its own deploy.conf.
  -V, --version   Print the console's version.
USAGE
}

parse_args() {
  while [ $# -gt 0 ]; do
    case "$1" in
      -n | --dry-run) DRY_RUN=1 ;;
      --release)
        if [ $# -lt 2 ] || [[ ! $2 =~ ^v[0-9]+\.[0-9]+\.[0-9]+$ ]]; then
          echo "deploy.sh: --release needs a vMAJOR.MINOR.PATCH version, e.g. --release v1.2.3" >&2
          exit 2
        fi
        PRESET_VERSION=$2
        shift
        ;;
      --check) MODE="check" ;;
      --sync)
        MODE="sync"
        shift
        while [ $# -gt 0 ] && [[ $1 != -* ]]; do SYNC_TARGETS+=("$1"); shift; done
        continue
        ;;
      -V | --version) echo "Tide release console $DEPLOY_SCRIPT_VERSION"; exit 0 ;;
      -h | --help) usage; exit 0 ;;
      *) echo "deploy.sh: unknown argument '$1'" >&2; usage >&2; exit 2 ;;
    esac
    shift
  done
}

# sync_into copies this script into other repositories. A repository without
# a deploy.conf is skipped, because the console would not know what it is.
sync_into() {
  if [ "${#SYNC_TARGETS[@]}" -eq 0 ]; then
    echo "deploy.sh --sync needs at least one repository directory" >&2
    exit 2
  fi
  local dir status=0
  for dir in "${SYNC_TARGETS[@]}"; do
    if [ ! -f "$dir/deploy.conf" ]; then
      echo "  ✗ $dir — no deploy.conf there; create one first"
      status=1
      continue
    fi
    if [ "$(cd "$dir" && pwd)" = "$PROJECT_DIR" ]; then
      echo "  · $dir — this repository"
      continue
    fi
    if cmp -s "$SELF" "$dir/deploy.sh"; then
      echo "  ✓ $dir — already current"
      continue
    fi
    cp "$SELF" "$dir/deploy.sh" && chmod +x "$dir/deploy.sh" && echo "  ✓ $dir — updated to $DEPLOY_SCRIPT_VERSION" || status=1
  done
  exit "$status"
}

# VERSION is the release being prepared — chosen by the bump step and sticky
# until the console exits. CURRENT_TAG is whatever git already has; keeping them
# apart is what stops a status refresh from silently undoing a version bump.
VERSION=""
# Where VERSION came from, so a step never falls back silently:
# "bumped", "--release", or "latest tag".
VERSION_SOURCE=""
CURRENT_TAG=""
NEXT_VERSION=""

# ── Colors ───────────────────────────────────────────────────────────────────

setup_colors() {
  if [ -t 1 ] && [ -z "${NO_COLOR:-}" ]; then
    RED=$'\033[0;31m';     GREEN=$'\033[0;32m';   YELLOW=$'\033[0;33m'
    BLUE=$'\033[0;34m';    CYAN=$'\033[0;36m'
    BOLD=$'\033[1m';       DIM=$'\033[2m';        NC=$'\033[0m'
    case "${COLORTERM:-}" in
      truecolor | 24bit) ACCENT=$'\033[38;2;'"$ACCENT_RGB"'m' ;;
      *) ACCENT=$CYAN ;;
    esac
  else
    RED=''; GREEN=''; YELLOW=''; BLUE=''; CYAN=''; BOLD=''; DIM=''; NC=''
    ACCENT=''
  fi
}

# ── Terminal state ───────────────────────────────────────────────────────────

ROWS=24
COLS=80
TUI_ACTIVE=0
SAVED_STTY=""

measure_term() {
  ROWS=$(tput lines 2>/dev/null || echo 24)
  COLS=$(tput cols 2>/dev/null || echo 80)
  # Never round these up: drawing more rows or columns than the terminal has
  # wraps and scrolls the frame instead of fitting inside it.
  [ "$ROWS" -ge 1 ] || ROWS=24
  [ "$COLS" -ge 20 ] || COLS=20
}

tui_enter() {
  [ "$TUI_ACTIVE" -eq 1 ] && return 0
  SAVED_STTY=$(stty -g 2>/dev/null || echo "")
  tput smcup 2>/dev/null
  tput civis 2>/dev/null
  stty -echo 2>/dev/null
  TUI_ACTIVE=1
  measure_term
}

tui_leave() {
  [ "$TUI_ACTIVE" -eq 0 ] && return 0
  TUI_ACTIVE=0
  tput cnorm 2>/dev/null
  tput rmcup 2>/dev/null
  [ -n "$SAVED_STTY" ] && stty "$SAVED_STTY" 2>/dev/null
}

# Drop to the normal screen so a child process (an editor, an ssh passphrase
# prompt) owns the terminal, then come back.
tui_suspend() { tui_leave; }
tui_resume()  { tui_enter; draw_frame; }

cleanup() {
  tui_leave
  return 0
}

# ── Frame buffer ─────────────────────────────────────────────────────────────
# Lines are written with ESC[K (erase to end of line) so a shorter line never
# leaves the tail of the previous frame behind, and no padding math is needed
# where a column has to be aligned.

CLR_EOL=$'\033[K'

# pad_to WIDTH TEXT [nopad] fits a possibly-colored string to an exact
# printable width: padded with spaces when short, clipped when long. Escape sequences are copied through
# and never counted. With "nopad" it only clips, leaving a short line short.
pad_to() {
  local width=${1-0} text=${2-} mode=${3-}
  local n i=0 shown=0 ch out=""
  # State as it was before the most recent printable character was appended.
  # Clipping rewinds to here, so the ellipsis replaces a whole character and
  # can never cut an escape sequence in half.
  local prev_out="" prev_shown=0
  n=${#text}
  while [ "$i" -lt "$n" ]; do
    ch=${text:i:1}
    if [ "$ch" = $'\033' ]; then
      while [ "$i" -lt "$n" ] && [[ ${text:i:1} != m ]]; do
        out+=${text:i:1}
        i=$((i + 1))
      done
      out+="m"
      i=$((i + 1))
      continue
    fi
    if [ "$shown" -ge "$width" ]; then
      break
    fi
    prev_out="$out"
    prev_shown=$shown
    out+=$ch
    shown=$((shown + 1))
    i=$((i + 1))
  done
  if [ "$i" -lt "$n" ] && [ "$width" -gt 0 ]; then
    # Clipped: rewind one character and mark it, then reset colour so nothing
    # bleeds past the right edge.
    out="${prev_out}…${NC}"
    shown=$((prev_shown + 1))
  fi
  if [ "$shown" -lt "$width" ] && [ "$mode" != "nopad" ]; then
    printf '%s%*s' "$out" $((width - shown)) ""
  else
    printf '%s' "$out"
  fi
}

# visible_width TEXT counts the printable characters, skipping escapes.
visible_width() {
  local text=$1
  text=$(printf '%s' "$text" | sed $'s/\033\\[[0-9;]*m//g')
  printf '%s' "${#text}"
}

# repeat_char CHAR N
repeat_char() {
  local ch=$1 n=$2 out=""
  while [ "$n" -gt 0 ]; do out+="$ch"; n=$((n - 1)); done
  printf '%s' "$out"
}

FRAME=""
FRAME_ROWS=0
PROMPT_TEXT=""
PROMPT_HINT=""
PROMPT_KEYS=""
# frame_line is the one place the frame's bounds are enforced: never more rows
# than the terminal has, and never a row wider than it, since either one wraps
# the frame onto an extra line and scrolls the top away.
frame_line() {
  [ "$FRAME_ROWS" -ge "$ROWS" ] && return 0
  local text=$1
  # A tab moves the cursor without erasing, so whatever the previous frame left
  # in the skipped cells shows through; a carriage return would reset to column
  # zero and overwrite the row. Neither belongs in a painted frame.
  text=${text//$'\t'/    }
  text=${text//$'\r'/}
  # The cheap length test counts escape bytes too, so it can only over-trigger
  # the clip, never miss an overflowing line.
  if [ "${#text}" -gt "$COLS" ]; then
    text=$(pad_to "$COLS" "$text" nopad)
  fi
  FRAME+="$text${CLR_EOL}"$'\n'
  FRAME_ROWS=$((FRAME_ROWS + 1))
}
frame_blank() {
  [ "$FRAME_ROWS" -ge "$ROWS" ] && return 0
  FRAME+="${CLR_EOL}"$'\n'
  FRAME_ROWS=$((FRAME_ROWS + 1))
}

frame_flush() {
  tput cup 0 0 2>/dev/null
  # Strip the trailing newline: emitting one while on the last row scrolls the
  # terminal up, which pushes the top border of the frame off screen.
  printf '%s' "${FRAME%$'\n'}"
  # Erase any rows the new frame did not reach.
  printf '\033[J'
  FRAME=""
  FRAME_ROWS=0
}

# ── Status probes ────────────────────────────────────────────────────────────

ST_FETCHED=1
ST_VERSION="" ST_NEXT="" ST_BRANCH="" ST_DIRTY="" ST_GO="" ST_GH="" ST_AUR="" ST_AHEAD="" ST_IN_HISTORY=""
AUR_PROBE_FILE=""

# read_current_tag finds the latest release: the highest vX.Y.Z tag in the
# repository. `git describe` would give the nearest tag behind HEAD instead,
# which on a branch that is missing a release is an older version — and every
# bump suggestion, "is this newer?" check and build fallback went wrong with it.
read_current_tag() {
  CURRENT_TAG=$(git -C "$PROJECT_DIR" tag --list 'v[0-9]*' --sort=-v:refname 2>/dev/null |
    grep -E '^v[0-9]+\.[0-9]+\.[0-9]+$' | head -1)
  [ -n "$CURRENT_TAG" ] || CURRENT_TAG="v0.0.0"
}

# release_in_history reports whether the latest release is part of HEAD. When
# it is not, the release was cut from another branch, and releasing from here
# would ship without its changes.
release_in_history() {
  [ "$CURRENT_TAG" = "v0.0.0" ] && return 0
  git -C "$PROJECT_DIR" merge-base --is-ancestor "$CURRENT_TAG" HEAD 2>/dev/null
}

# semver_parts TAG sets MAJ MIN PAT, or fails for a tag that is not vX.Y.Z.
MAJ=0 MIN=0 PAT=0
semver_parts() {
  local clean=${1#v}
  [[ $clean =~ ^([0-9]+)\.([0-9]+)\.([0-9]+)$ ]] || return 1
  MAJ=${BASH_REMATCH[1]} MIN=${BASH_REMATCH[2]} PAT=${BASH_REMATCH[3]}
}

# semver_gt A B reports whether A is a later version than B.
semver_gt() {
  local a1 a2 a3
  semver_parts "$1" || return 1
  a1=$MAJ a2=$MIN a3=$PAT
  semver_parts "$2" || return 0
  [ "$a1" -gt "$MAJ" ] && return 0
  [ "$a1" -lt "$MAJ" ] && return 1
  [ "$a2" -gt "$MIN" ] && return 0
  [ "$a2" -lt "$MIN" ] && return 1
  [ "$a3" -gt "$PAT" ]
}

suggest_next_patch() {
  NEXT_VERSION=""
  if semver_parts "$CURRENT_TAG"; then
    NEXT_VERSION="v${MAJ}.${MIN}.$((PAT + 1))"
  fi
}

gh_is_authenticated() { gh auth status -h github.com >/dev/null 2>&1; }

# The AUR probe opens an SSH connection, so it runs once in the background and
# the result is read from a file on later redraws instead of stalling a frame.
aur_probe_start() {
  [ -n "$AUR_PROBE_FILE" ] && return 0
  AUR_PROBE_FILE=$(mktemp -u "${TMPDIR:-/tmp}/${BINARY_NAME}-aur-probe-XXXXXX")
  (
    if ! command -v ssh >/dev/null 2>&1; then
      echo "missing:ssh not installed" > "$AUR_PROBE_FILE"
      exit 0
    fi
    local out
    out=$(ssh -o BatchMode=yes -o StrictHostKeyChecking=accept-new \
             -o ConnectTimeout=6 -T "aur@${AUR_HOST}" 2>&1)
    # The AUR greets an authenticated key and then closes the shell.
    if grep -qi "Interactive shell is disabled" <<<"$out"; then
      local user
      user=$(printf '%s' "$out" | sed -n 's/.*Welcome to AUR, \([^!]*\)!.*/\1/p' | head -1)
      echo "ok:${user:-authenticated}" > "$AUR_PROBE_FILE"
    elif grep -qi "permission denied" <<<"$out"; then
      echo "denied:SSH key not registered on the AUR" > "$AUR_PROBE_FILE"
    else
      echo "unknown:$(printf '%s' "$out" | head -1)" > "$AUR_PROBE_FILE"
    fi
  ) >/dev/null 2>&1 &
  disown 2>/dev/null
}

aur_probe_read() {
  if [ -z "$AUR_PROBE_FILE" ] || [ ! -f "$AUR_PROBE_FILE" ]; then
    ST_AUR="probing"
    return 0
  fi
  ST_AUR=$(head -1 "$AUR_PROBE_FILE" 2>/dev/null || echo "probing")
}

# ahead_of_origin prints how many local commits the branch has that its
# upstream does not, as of the last fetch; nothing when there is no upstream.
ahead_of_origin() {
  git -C "$PROJECT_DIR" rev-list --count '@{u}..HEAD' 2>/dev/null
}

# git_remote runs a read-only git command against origin without ever
# prompting: an SSH passphrase or credential prompt would hang behind the
# frame. An agent-held key still works; anything else fails fast instead.
git_remote() {
  local cmd=(git -C "$PROJECT_DIR" "$@")
  command -v timeout >/dev/null 2>&1 && cmd=(timeout 15 "${cmd[@]}")
  GIT_TERMINAL_PROMPT=0 GIT_SSH_COMMAND="${GIT_SSH_COMMAND:-ssh} -o BatchMode=yes" "${cmd[@]}"
}

# fetch_tags brings local tags up to date with origin. Every version decision
# reads local tags, so a clone that last fetched before a release made
# elsewhere would suggest, and try to publish, a version that already exists.
fetch_tags() {
  if run_quiet "fetching tags from origin" git_remote fetch --quiet --tags origin; then
    ST_FETCHED=1
    return 0
  fi
  ST_FETCHED=0
  log_warn "could not fetch tags from origin — local tags may be out of date"
  return 1
}

# remote_has_tag reports whether origin already has TAG.
remote_has_tag() {
  git_remote ls-remote --exit-code --tags --refs origin "refs/tags/$1" >/dev/null 2>&1
}

# remote_latest_tag prints the highest vX.Y.Z tag on origin (nothing when it
# has none), or fails when origin cannot be read.
remote_latest_tag() {
  local refs
  refs=$(git_remote ls-remote --tags --refs origin 2>/dev/null) || return 1
  printf '%s\n' "$refs" | awk -F'refs/tags/' 'NF > 1 { print $2 }' |
    grep -E '^v[0-9]+\.[0-9]+\.[0-9]+$' | sort -V | tail -1
}

refresh_status() {
  read_current_tag
  suggest_next_patch
  ST_VERSION="$CURRENT_TAG"
  ST_NEXT="$NEXT_VERSION"
  if release_in_history; then ST_IN_HISTORY=1; else ST_IN_HISTORY=0; fi
  ST_BRANCH=$(git -C "$PROJECT_DIR" rev-parse --abbrev-ref HEAD 2>/dev/null || echo "?")
  ST_DIRTY=$(git -C "$PROJECT_DIR" status --porcelain 2>/dev/null | wc -l | tr -d ' ')
  ST_AHEAD=$(ahead_of_origin)
  if command -v go >/dev/null 2>&1; then
    ST_GO=$(go version 2>/dev/null | awk '{print $3}' | sed 's/^go//')
  else
    ST_GO=""
  fi
  if command -v gh >/dev/null 2>&1; then
    gh_is_authenticated && ST_GH="auth" || ST_GH="noauth"
  else
    ST_GH="missing"
  fi
  aur_probe_read
}

# ── Log pane ─────────────────────────────────────────────────────────────────

LOG=()
LOG_MAX=500

log_raw() {
  SCROLL=0
  LOG+=("$1")
  if [ "${#LOG[@]}" -gt "$LOG_MAX" ]; then
    LOG=("${LOG[@]: -$LOG_MAX}")
  fi
}

log_plain()   { log_raw "  $1"; }
log_step()    { log_raw ""; log_raw "  ${ACCENT}▸${NC} ${BOLD}$1${NC}"; }
log_ok()      { log_raw "  ${GREEN}✓${NC} $1"; }
log_err()     { log_raw "  ${RED}✗${NC} $1"; }
log_warn()    { log_raw "  ${YELLOW}⚠${NC} $1"; }
log_info()    { log_raw "  ${BLUE}ℹ${NC} $1"; }
log_detail()  { log_raw "    ${DIM}$1${NC}"; }

format_time() {
  local seconds=$1
  if [ "$seconds" -ge 60 ]; then echo "$((seconds / 60))m $((seconds % 60))s"; else echo "${seconds}s"; fi
}

# log_summary TITLE COLOR LINE... sets a result apart from the output above it.
log_summary() {
  local title=$1 color=$2 line; shift 2
  log_raw ""
  log_raw "  ${BOLD}${color}${title}${NC}"
  for line in "$@"; do log_raw "    ${line}"; done
}

# ── Running commands with live output ────────────────────────────────────────

SPIN_FRAMES='⠋⠙⠹⠸⠼⠴⠦⠧⠇⠏'
SPIN_I=0
BUSY_MSG=""
BUSY_START=0

set_busy() { BUSY_MSG=$1; BUSY_START=$(date +%s); }
clear_busy() { BUSY_MSG=""; BUSY_START=0; }

spin_tick() {
  SPIN_I=$(((SPIN_I + 1) % 10))
  draw_frame
}

# run_streamed DESC CMD...
# Streams combined output into the log pane while animating the busy line.
# Returns the command's exit status.
#
# The pipe and the exit code live in a directory only this user can enter: in a
# shared /tmp, another user could otherwise plant the exit code of a failing
# step. A caller that keeps a log sets STREAM_DIR to its own such directory.
run_streamed() {
  local desc=$1; shift
  local dir=${STREAM_DIR:-} fifo rc_file line rc status
  if [ -z "$dir" ]; then
    dir=$(mktemp -d "${TMPDIR:-/tmp}/${BINARY_NAME}-deploy-XXXXXX") ||
      { log_err "could not create a temporary directory for: $desc"; return 1; }
  fi
  fifo="$dir/output"
  rc_file="$dir/status"
  if ! mkfifo "$fifo" 2>/dev/null; then
    log_err "could not create pipe for: $desc"
    [ -n "${STREAM_DIR:-}" ] || rm -rf "$dir"
    return 1
  fi

  set_busy "$desc"
  ( "$@" >"$fifo" 2>&1; echo $? >"$rc_file" ) &
  local pid=$!

  exec 3<"$fifo"
  while :; do
    IFS= read -r -t 0.12 line <&3
    rc=$?
    if [ "$rc" -eq 0 ]; then
      log_raw "    ${DIM}${line}${NC}"
      spin_tick
    elif [ "$rc" -gt 128 ]; then
      spin_tick
    else
      break
    fi
  done
  exec 3<&-

  wait "$pid" 2>/dev/null
  status=$(cat "$rc_file" 2>/dev/null || echo 1)
  rm -f "$fifo" "$rc_file"
  [ -n "${STREAM_DIR:-}" ] || rm -rf "$dir"
  clear_busy
  return "${status:-1}"
}

# mutate DESC CMD... — the single gate for anything that changes state outside
# this process. In a dry run it reports the command and returns success, so the
# rest of the flow still exercises.
mutate() {
  local desc=$1; shift
  if [ "$DRY_RUN" -eq 1 ]; then
    log_warn "would $desc"
    log_detail "$*"
    return 0
  fi
  run_quiet "$desc" "$@"
}

# mutate_streamed is mutate for a command whose output is worth watching.
mutate_streamed() {
  local desc=$1; shift
  if [ "$DRY_RUN" -eq 1 ]; then
    log_warn "would $desc"
    log_detail "$*"
    return 0
  fi
  run_streamed "$desc" "$@"
}

# log_result reports a completed action, or makes plain that a dry run only
# rehearsed it — a rehearsal saying "pushed" is how a dry run stops being dry
# in the reader's head.
log_result() {
  if [ "$DRY_RUN" -eq 1 ]; then
    log_detail "dry run — nothing changed"
  else
    log_ok "$1"
  fi
}

# dry_run_blocks reports true when an operation must be skipped entirely,
# for the cases that are not a single command.
dry_run_blocks() {
  [ "$DRY_RUN" -eq 1 ] || return 1
  log_warn "would $1"
  return 0
}

# run_quiet DESC CMD... — same, but only surfaces output on failure.
run_quiet() {
  local desc=$1; shift
  local out status
  set_busy "$desc"
  draw_frame
  out=$("$@" 2>&1)
  status=$?
  clear_busy
  if [ "$status" -ne 0 ]; then
    while IFS= read -r line; do log_raw "    ${DIM}${line}${NC}"; done <<<"$out"
  fi
  return "$status"
}

# ── Input ────────────────────────────────────────────────────────────────────

# read_key [TIMEOUT] leaves the keystroke in READ_KEY_VALUE and returns
# 0 on a key, 1 on EOF, 2 on timeout. A global avoids the command-substitution
# subshell, which would otherwise swallow the value on an empty (Enter) key.
READ_KEY_VALUE=""
read_key() {
  local k="" rest rc timeout=${1-}
  READ_KEY_VALUE=""
  if [ -n "$timeout" ]; then
    IFS= read -rsn1 -t "$timeout" k
    rc=$?
  else
    IFS= read -rsn1 k
    rc=$?
  fi
  [ "$rc" -gt 128 ] && return 2
  [ "$rc" -ne 0 ] && return 1
  if [ "$k" = $'\033' ]; then
    # An escape sequence arrives in one burst. Take all of it — a CSI or SS3
    # sequence ends at a byte in @–~ — so none is left behind to be read as
    # stray keypresses by the next prompt. (Reading a fixed two bytes did that
    # for the longer sequences some terminals send, and a prompt that only
    # accepts a few letters then seemed to loop forever.)
    local c ord n=0 esc=$'\033'
    if IFS= read -rsn1 -t 0.05 c 2>/dev/null; then
      k+="$c"
      if [ "$c" = "[" ] || [ "$c" = "O" ]; then
        while [ "$n" -lt 24 ] && IFS= read -rsn1 -t 0.05 c 2>/dev/null; do
          k+="$c"
          n=$((n + 1))
          printf -v ord '%d' "'$c" 2>/dev/null || ord=0
          [ "$ord" -ge 64 ] && [ "$ord" -le 126 ] && break
        done
      fi
    fi
    # A modified arrow (ESC [ 1 ; 5 A) is still an arrow.
    if [[ $k =~ ^${esc}\[1\;[0-9]+([ABCD])$ ]]; then
      k="${esc}[${BASH_REMATCH[1]}"
    fi
  fi
  READ_KEY_VALUE="$k"
  return 0
}

# ask PROMPT KEYS-HINT — puts a question on its own highlighted row and waits
# for a key, leaving it in READ_KEY_VALUE. EOF answers with Esc.
ask() {
  PROMPT_TEXT=$1
  PROMPT_HINT=$2
  draw_frame
  if ! read_key; then READ_KEY_VALUE=$'\033'; fi
}

# tui_confirm PROMPT [default-yes] asks a yes/no question.
#
# Only y, n, Enter and Esc answer it. Any other key used to take the default,
# so a stray j or an arrow key at "Publish to the AUR now? [Y/n]" published;
# now it is ignored and the question stays until it is actually answered.
tui_confirm() {
  local prompt=$1 default=${2:-n} hint answer=""
  if [ "$default" = "y" ]; then hint="Y/n"; else hint="y/N"; fi
  PROMPT_KEYS="y yes   n no   enter ${default}   ↑↓ scroll"
  while [ -z "$answer" ]; do
    ask "$prompt" "$hint"
    scroll_key "$READ_KEY_VALUE" && continue
    case "$READ_KEY_VALUE" in
      y | Y) answer=yes ;;
      n | N | $'\033') answer=no ;;
      "" | $'\n' | $'\r') [ "$default" = "y" ] && answer=yes || answer=no ;;
    esac
  done
  PROMPT_TEXT="" PROMPT_HINT="" PROMPT_KEYS=""
  if [ "$answer" = yes ]; then
    log_raw "  ${YELLOW}?${NC} ${prompt} ${GREEN}yes${NC}"; draw_frame; return 0
  fi
  log_raw "  ${YELLOW}?${NC} ${prompt} ${DIM}no${NC}"; draw_frame; return 1
}

# tui_input PROMPT [default] — reads a line with the cursor shown.
TUI_INPUT_VALUE=""
tui_input() {
  local prompt=$1 default=${2:-} value
  log_raw "  ${ACCENT}›${NC} ${BOLD}${prompt}${NC}${default:+ ${DIM}(${default})${NC}}"
  draw_frame
  tput cnorm 2>/dev/null
  stty echo 2>/dev/null
  # Typed on the bottom row, in place of the key hints.
  tput cup $((ROWS - 1)) 0 2>/dev/null
  printf '  > \033[K'
  IFS= read -r value
  stty -echo 2>/dev/null
  tput civis 2>/dev/null
  [ -z "$value" ] && value="$default"
  TUI_INPUT_VALUE="$value"
  unset 'LOG[-1]'
  log_raw "  ${ACCENT}›${NC} ${prompt} ${GREEN}${value}${NC}"
  draw_frame
}

# ── Screens ──────────────────────────────────────────────────────────────────
# Two screens. The menu shows the next version, anything that needs attention
# and three choices. Running a choice switches to a view of its output, which
# stays up until dismissed. Dry run is toggled with `d` on either one.

MENU_LABEL=("Release" "Publish AUR" "Check")
MENU_ACTION=("act_full_release" "act_aur_publish" "act_status")
CURSOR=0
SCREEN="menu"     # menu | run
RUN_TITLE=""
RUN_DONE=0
RUN_RC=0
SCROLL=0          # output lines scrolled up from the newest
SCROLL_MAX=0
MENU_WIDTH=42

# add_sign_menu offers signing on its own for a draft release whose signing was
# put off or failed. Published releases cannot be signed after publication.
add_sign_menu() {
  signs_releases || return 0
  MENU_LABEL=("Release" "Sign release" "Publish AUR" "Check")
  MENU_ACTION=("act_full_release" "act_sign_all" "act_aur_publish" "act_status")
}

move_cursor() {
  local n=${#MENU_LABEL[@]}
  CURSOR=$(((CURSOR + $1 + n) % n))
}

# scroll_key KEY moves the output view, or fails for a key that does not scroll.
scroll_key() {
  case "$1" in
    $'\033[A' | k) SCROLL=$((SCROLL + 1)) ;;
    $'\033[B' | j) SCROLL=$((SCROLL - 1)) ;;
    $'\033[5~')    SCROLL=$((SCROLL + 10)) ;;
    $'\033[6~')    SCROLL=$((SCROLL - 10)) ;;
    *) return 1 ;;
  esac
  [ "$SCROLL" -gt "$SCROLL_MAX" ] && SCROLL=$SCROLL_MAX
  [ "$SCROLL" -lt 0 ] && SCROLL=0
  return 0
}

# ── Release progress ─────────────────────────────────────────────────────────
# A full release is one line under the title: which step it is on, out of how
# many, and where it stopped.

PIPE_ACTIVE=0
PIPE_NAMES=()
PIPE_STATE=()   # pending | running | done | failed | skipped

pipe_begin() { PIPE_NAMES=("$@"); PIPE_STATE=(); local _; for _ in "$@"; do PIPE_STATE+=(pending); done; PIPE_ACTIVE=1; }
pipe_set()   { PIPE_STATE[$1]=$2; draw_frame; }

draw_pipeline() {
  [ "$PIPE_ACTIVE" -eq 1 ] || return 0
  local i total=${#PIPE_NAMES[@]} dots="" at=0 name="" state=""
  for ((i = 0; i < total; i++)); do
    case "${PIPE_STATE[$i]}" in
      done)    dots+="${GREEN}━${NC}" ;;
      running) dots+="${ACCENT}━${NC}"; at=$((i + 1)); name=${PIPE_NAMES[$i]}; state=running ;;
      failed)  dots+="${RED}━${NC}";    at=$((i + 1)); name=${PIPE_NAMES[$i]}; state=failed ;;
      *)       dots+="${DIM}─${NC}" ;;
    esac
  done
  local label=""
  case "$state" in
    running) label="${at}/${total}  ${BOLD}${name}${NC}" ;;
    failed)  label="${RED}stopped at ${name}${NC}" ;;
  esac
  frame_line " ${dots}  ${label}"
}

# ── Frame rendering ──────────────────────────────────────────────────────────

# draw_title LEFT draws the heading, with the latest release
# against the right edge of the menu column.
draw_title() {
  local left=$1 right=${ST_VERSION:-}
  local tag="" tag_len=0
  if [ "$DRY_RUN" -eq 1 ]; then tag="  ${YELLOW}dry run${NC}"; tag_len=9; fi
  local width=$MENU_WIDTH
  [ "$width" -gt $((COLS - 1)) ] && width=$((COLS - 1))
  local gap=$((width - ${#left} - tag_len - ${#right} - 1))
  [ "$gap" -lt 2 ] && gap=2
  frame_line " ${BOLD}${ACCENT}${left}${NC}${tag}$(printf '%*s' "$gap" '')${DIM}${right}${NC}"
}

# draw_warnings lists only what is wrong; a healthy repository shows nothing.
draw_warnings() {
  local w=()
  [ "$ST_IN_HISTORY" = 0 ] && w+=("${ST_VERSION} is not in this branch")
  [ "$ST_FETCHED" = 0 ] && w+=("could not fetch tags from origin")
  case "$ST_BRANCH" in
    main | master | "") ;;
    *) w+=("on branch ${ST_BRANCH}") ;;
  esac
  [ "${ST_DIRTY:-0}" -gt 0 ] 2>/dev/null && w+=("${ST_DIRTY} uncommitted change(s)")
  [ "${ST_AHEAD:-0}" -gt 0 ] 2>/dev/null && w+=("${ST_AHEAD} unpushed commit(s)")
  [ -n "$ST_GO" ] || w+=("go is not installed")
  case "$ST_GH" in
    noauth)  w+=("gh is not signed in") ;;
    missing) w+=("gh is not installed") ;;
  esac
  case "${ST_AUR%%:*}" in
    denied)  w+=("the AUR rejected your SSH key") ;;
    unknown | missing) w+=("could not verify AUR access") ;;
  esac
  [ "${#w[@]}" -gt 0 ] || return 0
  local line
  frame_blank
  for line in "${w[@]}"; do frame_line "   ${YELLOW}! ${line}${NC}"; done
}

draw_menu_screen() {
  draw_title "$APP_NAME release"
  frame_blank
  if [ -n "$VERSION" ] && [ "$VERSION" != "$ST_VERSION" ]; then
    frame_line "   ${DIM}releasing:${NC} ${BOLD}${VERSION}${NC}"
  else
    frame_line "   ${DIM}next:${NC} ${BOLD}${ST_NEXT:-?}${NC}"
  fi
  draw_warnings
  frame_blank
  local i
  for ((i = 0; i < ${#MENU_LABEL[@]}; i++)); do
    if [ "$i" -eq "$CURSOR" ]; then
      frame_line " ${ACCENT}${BOLD}> ${MENU_LABEL[$i]}${NC}"
    else
      frame_line "   ${MENU_LABEL[$i]}"
    fi
  done
  frame_blank
  if [ -n "$BUSY_MSG" ]; then
    frame_line "   ${DIM}${SPIN_FRAMES:$SPIN_I:1} ${BUSY_MSG}…${NC}"
  else
    frame_line " ${DIM}enter select   d dry run   q quit${NC}"
  fi
}

# draw_run_screen shows the newest output that fits, with the question or the
# way back pinned to the bottom rows.
draw_run_screen() {
  draw_title "$APP_NAME · $RUN_TITLE"
  draw_pipeline
  frame_blank

  # Below the output: the busy line, a gap, the prompt and the key hints.
  local tail_rows=2
  [ -n "$PROMPT_TEXT" ] && tail_rows=3
  [ -n "$BUSY_MSG" ] && tail_rows=$((tail_rows + 1))
  local height=$((ROWS - FRAME_ROWS - tail_rows))
  [ "$height" -lt 1 ] && height=1

  local total=${#LOG[@]} first=0
  # A log starts with the blank line that separates steps; skip it at the top.
  [ "$total" -gt 0 ] && [ -z "${LOG[0]}" ] && first=1
  SCROLL_MAX=$((total - first - height))
  [ "$SCROLL_MAX" -lt 0 ] && SCROLL_MAX=0
  [ "$SCROLL" -gt "$SCROLL_MAX" ] && SCROLL=$SCROLL_MAX
  local start=$((first + SCROLL_MAX - SCROLL)) i
  for ((i = start; i < total && i < start + height; i++)); do
    frame_line "${LOG[$i]}"
  done

  if [ -n "$BUSY_MSG" ]; then
    local elapsed=""
    [ "$BUSY_START" -gt 0 ] && elapsed=" $(format_time $(($(date +%s) - BUSY_START)))"
    frame_line "  ${ACCENT}${SPIN_FRAMES:$SPIN_I:1}${NC} ${BUSY_MSG}…${DIM}${elapsed}${NC}"
  fi
  local pinned=2
  [ -n "$PROMPT_TEXT" ] && pinned=3
  while [ "$FRAME_ROWS" -lt $((ROWS - pinned)) ]; do frame_blank; done
  frame_blank
  if [ -n "$PROMPT_TEXT" ]; then
    frame_line " ${BOLD}${YELLOW}${PROMPT_TEXT}${NC}  ${DIM}[${PROMPT_HINT}]${NC}"
    frame_line " ${DIM}${PROMPT_KEYS}${NC}"
  elif [ "$RUN_DONE" -eq 1 ]; then
    local result="${GREEN}done${NC}"
    [ "$RUN_RC" -ne 0 ] && result="${RED}not completed${NC}"
    frame_line " ${result}   ${DIM}enter back   ↑↓ scroll   q quit${NC}"
  else
    frame_line " ${DIM}working — ctrl+c aborts${NC}"
  fi
}

draw_frame() {
  [ "$TUI_ACTIVE" -eq 1 ] || return 0
  if [ "$RESIZE_PENDING" -eq 1 ]; then
    RESIZE_PENDING=0
    measure_term
  fi
  FRAME=""
  FRAME_ROWS=0
  if [ "$SCREEN" = run ]; then draw_run_screen; else draw_menu_screen; fi
  frame_flush
}

# ── Readiness ────────────────────────────────────────────────────────────────
# Everything a release depends on, checked in one place. The console runs it
# as a menu item and at the start of a full release; --check prints it and
# exits, for a terminal-less run.

CHECK_FAILS=0
CHECK_WARNS=0
CHECK_SINK="log"   # log | stdout

check_line() {
  local level=$1 text=$2
  case "$level" in
    ok)   [ "$CHECK_SINK" = log ] && log_ok "$text"   || printf '  %s✓%s %s\n' "$GREEN" "$NC" "$text" ;;
    warn) CHECK_WARNS=$((CHECK_WARNS + 1))
          [ "$CHECK_SINK" = log ] && log_warn "$text" || printf '  %s⚠%s %s\n' "$YELLOW" "$NC" "$text" ;;
    fail) CHECK_FAILS=$((CHECK_FAILS + 1))
          [ "$CHECK_SINK" = log ] && log_err "$text"  || printf '  %s✗%s %s\n' "$RED" "$NC" "$text" ;;
  esac
}

readiness_checks() {
  CHECK_FAILS=0 CHECK_WARNS=0
  refresh_status

  if [ -n "$ST_GO" ]; then check_line ok "go $ST_GO"; else check_line fail "go is not installed"; fi
  case "$ST_GH" in
    auth)   check_line ok "gh is signed in to GitHub" ;;
    noauth) check_line fail "gh is not signed in — run 'gh auth login'" ;;
    *)      check_line fail "the GitHub CLI (gh) is not installed" ;;
  esac
  case "${ST_AUR%%:*}" in
    ok)      check_line ok "the AUR accepts your SSH key (${ST_AUR#ok:})" ;;
    denied)  check_line warn "the AUR rejected your SSH key — setup steps below" ;;
    probing) check_line warn "the AUR key check has not answered yet" ;;
    *)       check_line warn "could not tell whether the AUR accepts your key" ;;
  esac
  if command -v makepkg >/dev/null 2>&1; then
    check_line ok "makepkg is available for the AUR's .SRCINFO"
  else
    check_line warn "makepkg is missing — the AUR step needs base-devel"
  fi
  if command -v golangci-lint >/dev/null 2>&1; then
    check_line ok "golangci-lint is available"
  else
    check_line warn "golangci-lint is missing — the lint step will be skipped"
  fi

  if [ "$ST_VERSION" = "v0.0.0" ]; then
    check_line ok "no release yet"
  elif [ "$ST_IN_HISTORY" = 0 ]; then
    check_line fail "the latest release $ST_VERSION is not in $ST_BRANCH — merge the branch it was tagged on first, or this release drops its changes"
  else
    check_line ok "the latest release $ST_VERSION is in $ST_BRANCH"
  fi
  local remote_tag
  if ! remote_tag=$(remote_latest_tag); then
    check_line warn "could not read tags from origin — local tags may be out of date"
  elif [ -n "$remote_tag" ] && semver_gt "$remote_tag" "$ST_VERSION"; then
    check_line fail "origin has $remote_tag but the newest local tag is $ST_VERSION — run 'git fetch --tags'"
  else
    check_line ok "local tags are current with origin"
  fi
  case "$ST_BRANCH" in
    main | master) check_line ok "on $ST_BRANCH" ;;
    *) check_line warn "on $ST_BRANCH — releases usually come from main" ;;
  esac
  if [ "${ST_DIRTY:-0}" -gt 0 ]; then
    check_line warn "$ST_DIRTY uncommitted change(s) — commit them before tagging"
  else
    check_line ok "the working tree is clean"
  fi
  untracked_scan
  if [ "${#UNTRACKED_HELD[@]}" -gt 0 ]; then
    local held_names="" held_line held_label held_bytes
    for held_line in "${UNTRACKED_HELD[@]}"; do
      IFS=$'\t' read -r held_label _ held_bytes _ <<<"$held_line"
      held_names+="${held_names:+, }${held_label} ($(human_size "$held_bytes"))"
    done
    check_line warn "untracked scratch the release commit will leave out: ${held_names}"
  fi
  if [ -z "$ST_AHEAD" ]; then
    check_line warn "$ST_BRANCH has no upstream to push to"
  elif [ "$ST_AHEAD" -gt 0 ]; then
    check_line warn "$ST_AHEAD commit(s) not pushed yet (as of the last fetch)"
  else
    check_line ok "$ST_BRANCH is pushed"
  fi

  if [ -s "$PROJECT_DIR/LICENSE" ]; then
    check_line ok "LICENSE is present — the AUR package installs it"
  else
    check_line fail "no LICENSE — the AUR package installs one from the tag"
  fi
  local workflow="$PROJECT_DIR/.github/workflows/release.yml"
  if [ ! -f "$workflow" ]; then
    check_line fail "no .github/workflows/release.yml — nothing would build the release"
  elif ! grep -q "$CHECKSUMS_ASSET" "$workflow"; then
    check_line fail "release.yml never writes $CHECKSUMS_ASSET, which the AUR step reads"
  else
    check_line ok "the release workflow publishes $CHECKSUMS_ASSET"
  fi
  if signs_releases; then
    local sign_problem
    if sign_problem=$("$PROJECT_DIR/$SIGN_SCRIPT" --check 2>&1); then
      check_line ok "the release key is ready"
    else
      check_line fail "releases can't be signed: ${sign_problem##*$'\n'}"
    fi
    check_immutable_releases_readiness
    if ! grep -qE '^ *draft: true *$' "$workflow" 2>/dev/null; then
      check_line fail "release.yml publishes releases before they are signed (no 'draft: true')"
    fi
    if [ "$ST_VERSION" != "v0.0.0" ]; then
      case "$(release_sign_state "$ST_VERSION")" in
        signed)
          check_line ok "the latest release $ST_VERSION is signed"
          check_latest_release_immutable "$ST_VERSION"
          ;;
        draft)    check_line warn "$ST_VERSION is still a draft — choose Sign release to publish it" ;;
        unsigned) check_line warn "$ST_VERSION is public but unsigned — cut a new draft release; published releases cannot be signed" ;;
        *)        check_line warn "could not tell whether $ST_VERSION is signed" ;;
      esac
    fi
  fi
  local also
  for also in "${ALSO_SIGN[@]}"; do check_also_signed "$also"; done
  if [ -f "$PROJECT_DIR/packaging/aur/PKGBUILD.in" ] && [ -f "$PROJECT_DIR/packaging/aur/render-pkgbuild.sh" ]; then
    check_line ok "AUR packaging is in packaging/aur"
  else
    check_line fail "packaging/aur is missing PKGBUILD.in or render-pkgbuild.sh"
  fi
  local entry name pkg
  for entry in "${BINARIES[@]}"; do
    name=${entry%%:*} pkg=${entry#*:}
    if [ -d "$PROJECT_DIR/${pkg#./}" ] || [ "$pkg" = "." ]; then
      check_line ok "$name builds from $pkg"
    else
      check_line fail "$name's package $pkg does not exist"
    fi
  done

  if notes_from_changelog; then
    local pending
    pending=$(changelog_section "Unreleased")
    if [ -z "$(printf '%s' "$pending" | tr -d '[:space:]')" ]; then
      check_line warn "CHANGELOG.md has no unreleased entries"
    else
      check_line ok "CHANGELOG.md has $(printf '%s\n' "$pending" | grep -cE '^- ') unreleased entr$([ "$(printf '%s\n' "$pending" | grep -cE '^- ')" = 1 ] && echo y || echo ies)"
    fi
  else
    check_line ok "release notes are generated by GitHub from the commits"
  fi
}

act_check() {
  log_step "Check readiness"
  CHECK_SINK=log
  readiness_checks
  if [ "$CHECK_FAILS" -gt 0 ]; then
    log_err "$CHECK_FAILS problem(s) to fix before releasing"
    return 1
  fi
  if [ "$CHECK_WARNS" -gt 0 ]; then
    log_ok "ready, with $CHECK_WARNS warning(s)"
  else
    log_ok "ready to release"
  fi
}

# act_status is the menu's Check: readiness, then what the AUR has. A release
# runs act_check alone.
act_status() {
  local rc=0
  act_check || rc=1
  # Cloning without an accepted key could stop at a passphrase prompt hidden
  # behind the frame, so the package is only looked up once the key works.
  case "${ST_AUR%%:*}" in
    ok)     act_aur_status || rc=1 ;;
    denied) act_aur_help ;;
  esac
  return "$rc"
}

# ── Actions: version and notes ───────────────────────────────────────────────

act_bump() {
  log_step "Bump version"
  fetch_tags
  read_current_tag
  log_info "latest release: ${GREEN}${CURRENT_TAG}${NC}"

  # Retrying after a later step failed: the version chosen earlier this session
  # is still the release in progress. Asking again made every retry a fresh
  # bump — and each one promoted the changelog under yet another heading.
  if [ "$VERSION_SOURCE" = "bumped" ] && [ -n "$VERSION" ] &&
      ! git -C "$PROJECT_DIR" rev-parse -q --verify "refs/tags/$VERSION" >/dev/null &&
      semver_gt "$VERSION" "$CURRENT_TAG"; then
    if tui_confirm "Keep releasing $VERSION?" y; then
      log_ok "version stays ${GREEN}${VERSION}${NC}"
      return 0
    fi
  fi

  # What a release would carry, so the choice below is an informed one.
  if [ "$CURRENT_TAG" != "v0.0.0" ]; then
    local since
    since=$(git -C "$PROJECT_DIR" rev-list --count "${CURRENT_TAG}..HEAD" 2>/dev/null)
    [ -n "$since" ] && log_info "${since} commit(s) since ${CURRENT_TAG}"
  fi
  if notes_from_changelog; then
    local entries
    entries=$(changelog_section "Unreleased" | grep -cE '^- ')
    log_info "${entries} unreleased changelog entr$([ "$entries" = 1 ] && echo y || echo ies)"
  fi

  # A version given with --release is the choice already; check it like any
  # other instead of asking again and quietly replacing it.
  local choice=""
  if [ "$VERSION_SOURCE" = "--release" ]; then
    choice=$VERSION
    log_info "using ${GREEN}${choice}${NC} from --release"
  fi

  local patch="" minor="" major=""
  if semver_parts "$CURRENT_TAG"; then
    patch="v${MAJ}.${MIN}.$((PAT + 1))"
    minor="v${MAJ}.$((MIN + 1)).0"
    major="v$((MAJ + 1)).0.0"
  fi

  if [ -n "$choice" ]; then
    :
  elif [ -n "$patch" ]; then
    PROMPT_KEYS="enter patch   esc cancel"
    while [ -z "$choice" ]; do
      ask "Release which version?" "p $patch · m $minor · M $major · c custom"
      case "$READ_KEY_VALUE" in
        p | "" | $'\n' | $'\r') choice=$patch ;;
        m) choice=$minor ;;
        M) choice=$major ;;
        c | C) choice=custom ;;
        $'\033') choice=cancel ;;
      esac
    done
    PROMPT_TEXT="" PROMPT_HINT="" PROMPT_KEYS=""
  else
    choice=custom
  fi
  case "$choice" in
    cancel) log_info "version unchanged"; return 1 ;;
    custom) tui_input "Enter version (e.g. v1.2.3)" "$patch"; choice=$TUI_INPUT_VALUE ;;
  esac

  if [[ ! "$choice" =~ ^v[0-9]+\.[0-9]+\.[0-9]+$ ]]; then
    log_err "'$choice' is not a vMAJOR.MINOR.PATCH tag"
    return 1
  fi
  # A version that already exists would re-release it; one lower than the last
  # would make the AUR go backwards. Neither is what a bump means.
  if git -C "$PROJECT_DIR" rev-parse -q --verify "refs/tags/$choice" >/dev/null; then
    log_err "$choice is already tagged — pick a new version"
    return 1
  fi
  if remote_has_tag "$choice"; then
    log_err "$choice is already released on origin — pick a new version"
    return 1
  fi
  if [ "$CURRENT_TAG" != "v0.0.0" ] && ! semver_gt "$choice" "$CURRENT_TAG"; then
    log_warn "$choice is not later than $CURRENT_TAG"
    tui_confirm "Release $choice anyway?" n || return 1
  fi
  [ "$VERSION_SOURCE" = "--release" ] && [ "$choice" = "$VERSION" ] || VERSION_SOURCE="bumped"
  VERSION=$choice
  log_ok "version set to ${GREEN}${VERSION}${NC}"
  refresh_status
}

# ensure_version makes VERSION usable by steps run straight from the menu:
# publishing or checking what is already released means the latest tag.
ensure_version() {
  if [ -z "$VERSION" ] || [ "$VERSION" = "v0.0.0" ]; then
    read_current_tag
    VERSION="$CURRENT_TAG"
    VERSION_SOURCE="latest tag"
  fi
  [ -n "$VERSION" ] && [ "$VERSION" != "v0.0.0" ]
}

# changelog_has_section reports whether CHANGELOG.md already documents a tag.
changelog_has_section() {
  grep -qx "## $1" "$PROJECT_DIR/CHANGELOG.md" 2>/dev/null
}

# changelog_section prints one section's body, using the same extraction the
# release workflow runs, so a preview here is exactly what CI will publish.
changelog_section() {
  awk -v ver="## $1" '
    $0 == ver { flag = 1; next }
    /^## / && flag { flag = 0 }
    flag { print }
  ' "$PROJECT_DIR/CHANGELOG.md" 2>/dev/null
}

# changelog_promote renames "## Unreleased" to "## VERSION". Without this the
# release workflow finds no section for the tag and publishes nothing but the
# boilerplate description. No empty Unreleased is left behind: the release
# commit's CHANGELOG.md is bundled into the binary and shown in Settings →
# Changelog, so the next change adds the heading back.
changelog_promote() {
  local version=$1 tmp
  if ! grep -qx "## Unreleased" "$PROJECT_DIR/CHANGELOG.md"; then
    log_err "CHANGELOG.md has no '## Unreleased' heading to promote"
    log_detail "add '## Unreleased' above the newest release, with the changes in $version"
    return 1
  fi
  tmp=$(mktemp "${TMPDIR:-/tmp}/${BINARY_NAME}-changelog-XXXXXX")
  awk -v ver="## $version" '
    !promoted && $0 == "## Unreleased" { print ver; promoted = 1; next }
    { print }
  ' "$PROJECT_DIR/CHANGELOG.md" > "$tmp" || { rm -f "$tmp"; return 1; }

  if ! grep -qx "## $version" "$tmp" || grep -qx "## Unreleased" "$tmp"; then
    log_err "promotion produced no '## $version' section — changelog left alone"
    rm -f "$tmp"
    return 1
  fi
  if dry_run_blocks "rewrite CHANGELOG.md, promoting Unreleased to ## $version"; then
    rm -f "$tmp"
    return 0
  fi
  cat "$tmp" > "$PROJECT_DIR/CHANGELOG.md" || { rm -f "$tmp"; return 1; }
  rm -f "$tmp"
}

# changelog_pending_section prints the newest "## vX.Y.Z" heading that names a
# release which does not exist yet: a section promoted by an earlier attempt
# that never got as far as the tag.
changelog_pending_section() {
  read_current_tag
  local h v
  while IFS= read -r h; do
    v=${h#\#\# }
    git -C "$PROJECT_DIR" rev-parse -q --verify "refs/tags/$v" >/dev/null && continue
    if semver_gt "$v" "$CURRENT_TAG"; then
      printf '%s' "$v"
      return 0
    fi
  done < <(grep -E '^## v[0-9]+\.[0-9]+\.[0-9]+$' "$PROJECT_DIR/CHANGELOG.md" 2>/dev/null)
  return 1
}

# changelog_fold_back undoes the promotion of a section that was never
# released, so its entries sit under Unreleased again, ready to be promoted
# under whichever version is chosen now.
changelog_fold_back() {
  local version=$1 tmp merge=0
  if dry_run_blocks "fold '## $version' back into Unreleased in CHANGELOG.md"; then
    return 0
  fi
  grep -qx "## Unreleased" "$PROJECT_DIR/CHANGELOG.md" && merge=1
  tmp=$(mktemp "${TMPDIR:-/tmp}/${BINARY_NAME}-changelog-XXXXXX")
  # Changes written since then already opened a new Unreleased above it: drop
  # the heading and the blank line under it, so the entries join that section
  # without leaving a double gap. Otherwise the heading becomes Unreleased again.
  awk -v h="## $version" -v merge="$merge" '
    $0 == h && !merge { print "## Unreleased"; next }
    $0 == h { skip = 1; next }
    skip && $0 == "" { skip = 0; next }
    { skip = 0; print }
  ' "$PROJECT_DIR/CHANGELOG.md" > "$tmp" || { rm -f "$tmp"; return 1; }
  if grep -qx "## $version" "$tmp"; then
    log_err "could not remove '## $version' — changelog left alone"
    rm -f "$tmp"
    return 1
  fi
  cat "$tmp" > "$PROJECT_DIR/CHANGELOG.md" || { rm -f "$tmp"; return 1; }
  rm -f "$tmp"
}

changelog_preview() {
  local body count
  body=$(changelog_section "$1")
  count=$(printf '%s\n' "$body" | grep -cE '^- ')
  log_info "the release workflow will publish $count entr$([ "$count" = 1 ] && echo y || echo ies) for $1:"
  local line
  while IFS= read -r line; do
    [ -n "$line" ] && log_detail "$line"
  done < <(printf '%s\n' "$body" | grep -E '^- |^### ' | head -10)
}

# act_notes prepares the notes for VERSION in CHANGELOG.md. The release
# workflow builds its notes from the "## <tag>" section, so promoting
# Unreleased here is what makes a tagged release come out documented.
act_notes() {
  log_step "Release notes"
  if ! notes_from_changelog; then
    log_info "release notes are generated by GitHub from the commits"
    return 0
  fi
  ensure_version || { log_err "no version selected — bump the version first"; return 1; }

  if changelog_has_section "$VERSION"; then
    log_ok "CHANGELOG.md already documents $VERSION"
    changelog_preview "$VERSION"
    return 0
  fi

  local stale
  if stale=$(changelog_pending_section) && [ "$stale" != "$VERSION" ]; then
    log_warn "CHANGELOG.md already has an unreleased '## $stale' section from an earlier attempt"
    if tui_confirm "Fold it back into Unreleased and release it all as $VERSION?" y; then
      changelog_fold_back "$stale" || return 1
      log_result "CHANGELOG.md: $stale folded back into Unreleased"
    else
      log_err "two unreleased sections would be published — sort the changelog out first"
      return 1
    fi
  fi

  local pending
  pending=$(changelog_section "Unreleased")
  if [ -z "$(printf '%s' "$pending" | tr -d '[:space:]')" ]; then
    log_warn "CHANGELOG.md has no unreleased entries — $VERSION would publish empty notes"
  else
    log_info "Unreleased holds $(printf '%s\n' "$pending" | grep -cE '^- ') entries"
  fi

  if tui_confirm "Edit CHANGELOG.md before promoting?" y; then
    local editor="${EDITOR:-${VISUAL:-nano}}"
    log_info "opening $editor"
    tui_suspend
    "$editor" "$PROJECT_DIR/CHANGELOG.md"
    tui_resume
  fi

  if ! tui_confirm "Promote '## Unreleased' to '## $VERSION'?" y; then
    log_info "changelog left unchanged — $VERSION will publish empty notes"
    return 1
  fi

  changelog_promote "$VERSION" || return 1
  log_result "CHANGELOG.md: Unreleased → $VERSION"
  changelog_preview "$VERSION"
}

# ── Actions: verification ────────────────────────────────────────────────────

# act_test runs what CI enforces on every push, so a release cannot pass here
# and then fail CI on its own tagged commit.
act_test() {
  log_step "Run tests"
  local start unformatted line
  start=$(date +%s)
  unformatted=$(gofmt -l . 2>&1)
  if [ -n "$unformatted" ]; then
    log_err "gofmt would change these files:"
    while IFS= read -r line; do log_detail "$line"; done <<<"$unformatted"
    return 1
  fi
  log_ok "gofmt clean"
  if ! run_streamed "go vet ./..." go vet ./...; then
    log_err "go vet reported problems"
    return 1
  fi
  log_ok "go vet clean"
  # The race detector needs cgo; without it, test as before rather than fail.
  local test_cmd=(go test -race ./...)
  if [ "$(go env CGO_ENABLED 2>/dev/null)" != "1" ]; then
    log_warn "cgo is off — running tests without the race detector CI uses"
    test_cmd=(go test ./...)
  fi
  if run_streamed "${test_cmd[*]}" "${test_cmd[@]}"; then
    log_ok "tests passed ${DIM}($(format_time $(($(date +%s) - start))))${NC}"
    return 0
  fi
  log_err "tests failed"
  return 1
}

act_lint() {
  log_step "Run linter"
  if ! command -v golangci-lint >/dev/null 2>&1; then
    log_warn "golangci-lint not installed — skipping"
    return 0
  fi
  # Prefer a linter installed with `go install` (built with the active Go) over
  # whatever PATH finds first: a distro package or mise shim is often built
  # with an older Go and cannot read the current standard library.
  local linter=golangci-lint gobin
  gobin="$(go env GOPATH 2>/dev/null)/bin/golangci-lint"
  if [ -x "$gobin" ]; then
    linter="$gobin"
  fi
  log_detail "linter: $(command -v "$linter" 2>/dev/null || echo "$linter")"
  # The frame clips long lines, so keep the full output in a file as well.
  # It shares run_streamed's directory, which is kept when there is a log to read.
  local STREAM_DIR lint_log
  STREAM_DIR=$(mktemp -d "${TMPDIR:-/tmp}/${BINARY_NAME}-lint-XXXXXX") ||
    { log_err "could not create a temporary directory for the linter"; return 1; }
  lint_log="$STREAM_DIR/lint.log"
  if run_streamed "golangci-lint run" \
    bash -c 'set -o pipefail; "$1" run 2>&1 | tee "$2"' _ "$linter" "$lint_log"; then
    rm -rf "$STREAM_DIR"
    log_ok "lint clean"
    return 0
  fi
  log_err "lint reported problems"
  log_detail "full output: $lint_log"
  # "could not import os" / "does not match go tool version" means the linter
  # was built with an older Go than the active toolchain: not a code problem.
  if grep -qE 'does not match go tool version|could not import (os|strings|fmt) ' "$lint_log" 2>/dev/null; then
    log_warn "golangci-lint looks older than your Go ($(go version 2>/dev/null | awk '{print $3}')): rebuild it with"
    log_detail "go install github.com/golangci/golangci-lint/v2/cmd/golangci-lint@latest"
    log_detail "and make sure that copy comes first in PATH"
  fi
  return 1
}

act_build() {
  log_step "Build binaries locally"
  ensure_version
  log_info "building as ${GREEN}${VERSION:-dev}${NC} ${DIM}(${VERSION_SOURCE:-no version})${NC}"
  if [ "$VERSION_SOURCE" = "latest tag" ]; then
    log_detail "no version chosen this session — use Release or --release to build a new one"
  fi
  log_info "local builds are a compile check — release assets come from CI"
  [ -n "$BUILD_NOTE" ] && log_detail "$BUILD_NOTE"

  rm -rf "$DIST_DIR"
  mkdir -p "$DIST_DIR"

  local failed=0 target goos goarch label entry name pkg out
  for target in "${BUILD_TARGETS[@]}"; do
    read -r goos goarch label <<<"$target"
    for entry in "${BINARIES[@]}"; do
      name=${entry%%:*} pkg=${entry#*:}
      out="$DIST_DIR/${name}-${goos}-${label}"
      if run_quiet "building $name for $goos/$goarch" env CGO_ENABLED=0 GOOS="$goos" GOARCH="$goarch" \
          go build "${GO_BUILD_FLAGS[@]}" -ldflags="-s -w -X ${VERSION_VAR}=${VERSION:-dev}" -o "$out" "$pkg"; then
        log_ok "$(basename "$out") ${DIM}($(du -h "$out" | cut -f1))${NC}"
      else
        log_err "build failed: $name for $goos/$goarch"
        failed=1
      fi
    done
  done
  [ "$failed" -eq 0 ] && log_ok "every target compiled"
  return "$failed"
}

# ── Actions: git ─────────────────────────────────────────────────────────────

human_size() {
  awk -v b="${1:-0}" 'BEGIN {
    if (b >= 1073741824) printf "%.1f GB", b / 1073741824
    else if (b >= 1048576) printf "%.0f MB", b / 1048576
    else if (b >= 1024) printf "%.0f KB", b / 1024
    else printf "%d B", b }'
}

# untracked_scan sorts the untracked files into the ones a release commit may
# take and the ones to hold back. `git add -A` took everything, which once put
# 315 files of build scratch (124 MB) into a release commit. Files are judged
# by their top-level directory: a known scratch directory, or a big one, is
# held back whole; a working-notes file or a merge leftover is held back alone.
UNTRACKED_INCLUDE=()      # files to add
UNTRACKED_HELD_FILES=()   # files held back
UNTRACKED_HELD=()         # "label<TAB>count<TAB>bytes<TAB>why", for display
untracked_scan() {
  UNTRACKED_INCLUDE=() UNTRACKED_HELD_FILES=() UNTRACKED_HELD=()
  local -A cnt=() bytes=() why=()
  local -a order=()
  local f g sz d pat
  while IFS= read -r -d '' f; do
    g=${f%%/*}
    [ "$g" = "$f" ] || g="$g/"
    [ -n "${cnt[$g]:-}" ] || order+=("$g")
    sz=$(wc -c <"$PROJECT_DIR/$f" 2>/dev/null | tr -d ' ')
    cnt[$g]=$((${cnt[$g]:-0} + 1))
    bytes[$g]=$((${bytes[$g]:-0} + ${sz:-0}))
  done < <(git -C "$PROJECT_DIR" ls-files --others --exclude-standard -z)

  for g in "${order[@]}"; do
    why[$g]=""
    if [ "${g%/}" != "$g" ]; then
      for d in "${COMMIT_REFUSE_DIRS[@]}"; do
        [ "${g%/}" = "$d" ] && why[$g]="scratch or cache directory"
      done
    else
      for pat in "${COMMIT_REFUSE_FILES[@]}"; do
        # shellcheck disable=SC2254
        case "$g" in $pat) why[$g]="looks like a working note or leftover" ;; esac
      done
    fi
    if [ -z "${why[$g]}" ] && [ "${bytes[$g]}" -gt $((COMMIT_SOFT_LIMIT_MB * 1024 * 1024)) ]; then
      why[$g]="over ${COMMIT_SOFT_LIMIT_MB} MB"
    fi
    if [ -z "${why[$g]}" ] && [ "${cnt[$g]}" -gt "$COMMIT_SOFT_LIMIT_FILES" ]; then
      why[$g]="${cnt[$g]} files in one place"
    fi
    [ -z "${why[$g]}" ] ||
      UNTRACKED_HELD+=("$(printf '%s\t%s\t%s\t%s' "$g" "${cnt[$g]}" "${bytes[$g]}" "${why[$g]}")")
  done

  while IFS= read -r -d '' f; do
    g=${f%%/*}
    [ "$g" = "$f" ] || g="$g/"
    if [ -n "${why[$g]:-}" ]; then UNTRACKED_HELD_FILES+=("$f"); else UNTRACKED_INCLUDE+=("$f"); fi
  done < <(git -C "$PROJECT_DIR" ls-files --others --exclude-standard -z)
}

# commit_message is what the release commit says. Only a version bumped in this
# session may name a release: a version taken from the latest tag is the one
# that already shipped, and "chore: release v1.9.1" on a commit made after
# v1.9.1 is exactly the wrong thing to write.
commit_message() {
  if [ "$VERSION_SOURCE" = "bumped" ] || [ "$VERSION_SOURCE" = "--release" ]; then
    COMMIT_MSG="chore: release $VERSION"
    return 0
  fi
  tui_input "Commit message (no version bumped yet)" "chore: update"
  COMMIT_MSG=$TUI_INPUT_VALUE
}

# show_held_untracked lists what untracked_scan held back, under a heading.
show_held_untracked() {
  log_warn "$1"
  local line label n bytes why
  for line in "${UNTRACKED_HELD[@]}"; do
    IFS=$'\t' read -r label n bytes why <<<"$line"
    log_detail "$(printf '%-22s %6s file(s)  %8s   %s' "$label" "$n" "$(human_size "$bytes")" "$why")"
  done
}

act_commit() {
  log_step "Commit changes"
  local tracked
  tracked=$(git -C "$PROJECT_DIR" status --porcelain --untracked-files=no)
  untracked_scan
  local new_n=${#UNTRACKED_INCLUDE[@]} held_n=${#UNTRACKED_HELD[@]}
  if [ -z "$tracked" ] && [ "$new_n" -eq 0 ]; then
    log_info "nothing to commit"
    # Scratch alone is not a reason to ask for a message and then do nothing.
    [ "$held_n" -gt 0 ] && show_held_untracked "the only untracked files look like scratch, so they stay out:"
    return 0
  fi
  commit_message
  local msg=$COMMIT_MSG count=0
  [ -n "$tracked" ] && count=$(printf '%s\n' "$tracked" | wc -l | tr -d ' ')

  # What goes into the commit is shown first, in three parts: changes to files
  # git already tracks, new files, and anything held back.
  local line shown=0
  if [ "$count" -gt 0 ]; then
    log_info "$count change(s) to tracked files:"
    while IFS= read -r line; do
      [ "$shown" -ge 12 ] && { log_detail "… and $((count - shown)) more"; break; }
      log_detail "$line"
      shown=$((shown + 1))
    done <<<"$tracked"
  fi
  if [ "$new_n" -gt 0 ]; then
    log_info "$new_n new file(s) to add:"
    shown=0
    for line in "${UNTRACKED_INCLUDE[@]}"; do
      [ "$shown" -ge 8 ] && { log_detail "… and $((new_n - shown)) more"; break; }
      log_detail "?? $line"
      shown=$((shown + 1))
    done
  fi
  [ "$held_n" -gt 0 ] && show_held_untracked "held back — these look like scratch, not part of a release:"

  if dry_run_blocks "stage and commit $((count + new_n)) change(s) as \"$msg\""; then
    return 0
  fi
  if [ "$held_n" -gt 0 ] && tui_confirm "Include the ${#UNTRACKED_HELD_FILES[@]} held-back file(s) too?" n; then
    UNTRACKED_INCLUDE+=("${UNTRACKED_HELD_FILES[@]}")
  fi
  local total=$((count + ${#UNTRACKED_INCLUDE[@]}))
  if [ "$total" -eq 0 ]; then
    log_info "nothing to commit"
    return 0
  fi
  tui_confirm "Commit $total change(s) as \"$msg\"?" y || { log_info "nothing committed"; return 1; }
  [ "$count" -gt 0 ] && git -C "$PROJECT_DIR" add -u
  if [ "${#UNTRACKED_INCLUDE[@]}" -gt 0 ]; then
    printf '%s\0' "${UNTRACKED_INCLUDE[@]}" | xargs -0 git -C "$PROJECT_DIR" add --
  fi
  local skipped=0 path size
  while IFS= read -r path; do
    [ -f "$PROJECT_DIR/$path" ] || continue
    size=$(wc -c <"$PROJECT_DIR/$path" | tr -d ' ')
    if [ "$size" -gt "$GITHUB_FILE_LIMIT_BYTES" ]; then
      git -C "$PROJECT_DIR" restore --staged -- "$path" 2>/dev/null ||
        git -C "$PROJECT_DIR" reset -q HEAD -- "$path"
      log_warn "skipped $path — GitHub rejects files over 100 MB"
      skipped=1
    fi
  done < <(git -C "$PROJECT_DIR" diff --cached --name-only)

  if git -C "$PROJECT_DIR" diff --cached --quiet; then
    log_info "nothing committable after skipping oversized files"
    return 0
  fi

  if mutate "commit \"$msg\"" git -C "$PROJECT_DIR" commit -m "$msg"; then
    log_result "committed: $msg"
    [ "$skipped" -eq 1 ] && log_info "oversized files remain in your working tree"
    refresh_status
    return 0
  fi
  log_err "commit failed"
  return 1
}

act_push() {
  local branch
  branch=$(git -C "$PROJECT_DIR" rev-parse --abbrev-ref HEAD 2>/dev/null || echo main)
  log_step "Push $branch"
  ensure_latest_signed || return 1
  if mutate_streamed "push $branch to origin" git -C "$PROJECT_DIR" push origin "$branch"; then
    log_result "pushed to origin/$branch"
    refresh_status
    return 0
  fi
  log_err "push failed"
  return 1
}

# ── Actions: GitHub release ──────────────────────────────────────────────────

require_gh() {
  if ! command -v gh >/dev/null 2>&1; then
    log_err "GitHub CLI (gh) is not installed"
    return 1
  fi
  if ! gh_is_authenticated; then
    log_err "gh is not authenticated — run 'gh auth login' or export GH_TOKEN"
    return 1
  fi
  return 0
}

act_release() {
  log_step "Tag and release"
  require_gh || return 1
  fetch_tags

  # Run straight from the menu, "Tag and release" used to fall back to the
  # latest tag and offer to delete and recreate it. Re-releasing is now
  # something to say yes to, never the default.
  if [ -z "$VERSION" ]; then
    read_current_tag
    if [ "$CURRENT_TAG" = "v0.0.0" ]; then
      log_err "no version selected — choose Release to pick one"
      return 1
    fi
    log_warn "no version was bumped this session"
    tui_confirm "Re-release the existing $CURRENT_TAG?" n || { log_info "choose Release to pick a new version"; return 1; }
    VERSION=$CURRENT_TAG
    VERSION_SOURCE="latest tag"
  fi

  # A tag is made from the last commit, so uncommitted work would be missing
  # from the release that claims to contain it.
  if [ -n "$(git -C "$PROJECT_DIR" status --porcelain)" ]; then
    if [ "$DRY_RUN" -eq 1 ]; then
      log_warn "the working tree has uncommitted changes, which the tag would leave out"
    else
      log_err "uncommitted changes would not be in $VERSION — commit them, then run Release again"
      return 1
    fi
  fi
  local ahead
  ahead=$(ahead_of_origin)
  if [ -n "$ahead" ] && [ "$ahead" -gt 0 ]; then
    log_warn "$ahead commit(s) on this branch are not pushed"
    log_detail "pushing the tag carries them to GitHub anyway, but the branch would lag behind it"
    if tui_confirm "Push the branch first?" y; then
      act_push || return 1
    fi
  fi

  # The release workflow builds its notes from the "## <tag>" changelog
  # section. Tagging without one publishes the boilerplate description alone.
  if notes_from_changelog && ! changelog_has_section "$VERSION"; then
    log_warn "CHANGELOG.md has no '## $VERSION' section"
    log_detail "the release workflow would publish empty notes for $VERSION"
    log_detail "promote Unreleased in CHANGELOG.md first"
    if ! tui_confirm "Tag $VERSION anyway?" n; then
      return 1
    fi
  fi

  local recreate=0 local_tag=0 origin_tag=0
  git -C "$PROJECT_DIR" rev-parse -q --verify "refs/tags/$VERSION" >/dev/null && local_tag=1
  remote_has_tag "$VERSION" && origin_tag=1
  if [ "$local_tag" -eq 1 ] || [ "$origin_tag" -eq 1 ]; then
    if [ "$origin_tag" -eq 1 ]; then
      log_warn "tag $VERSION already exists on origin"
    else
      log_warn "tag $VERSION already exists locally"
    fi
    if ! tui_confirm "Delete and recreate tag $VERSION?" n; then
      log_info "keeping the existing tag"
      return 1
    fi
    recreate=1
  fi

  # One last look at what is about to leave the machine.
  local sum_head sum_since sum_lines=()
  sum_head=$(git -C "$PROJECT_DIR" rev-parse --short HEAD 2>/dev/null)
  sum_since=$(git -C "$PROJECT_DIR" rev-list --count "${CURRENT_TAG}..HEAD" 2>/dev/null)
  sum_lines+=("${DIM}repo${NC}     ${REPO}")
  sum_lines+=("${DIM}version${NC}  ${CURRENT_TAG} → ${BOLD}${VERSION}${NC}")
  sum_lines+=("${DIM}commit${NC}   ${sum_head} on $(git -C "$PROJECT_DIR" rev-parse --abbrev-ref HEAD 2>/dev/null)${sum_since:+ · ${sum_since} since ${CURRENT_TAG}}")
  if notes_from_changelog && changelog_has_section "$VERSION"; then
    local sum_n
    sum_n=$(changelog_section "$VERSION" | grep -cE '^- ')
    sum_lines+=("${DIM}notes${NC}    ${sum_n} entr$([ "$sum_n" = 1 ] && echo y || echo ies) from CHANGELOG.md")
  fi
  local tag_warning="this publishes ${VERSION} to ${REPO} and cannot be undone by this script"
  local tag_question="Push tag $VERSION and publish the release?"
  local tag_effect="publishing the release"
  if signs_releases; then
    sum_lines+=("${DIM}assets${NC}   built by CI into a draft; public once you sign it")
    tag_warning="this pushes the tag ${VERSION} to ${REPO} and cannot be undone by this script"
    tag_question="Push tag $VERSION and build the draft release?"
    tag_effect="building the draft release"
  else
    sum_lines+=("${DIM}assets${NC}   built by CI once the tag is pushed")
  fi
  log_summary "About to publish ${VERSION}" "$YELLOW" "${sum_lines[@]}"

  # Point of no return: pushing the tag starts the build, and makes the release
  # public unless it still has to be signed. Nothing before this leaves the
  # machine irreversibly.
  if [ "$DRY_RUN" -eq 0 ]; then
    log_warn "${BOLD}${tag_warning}${NC}"
    if ! tui_confirm "$tag_question" n; then
      log_info "nothing published"
      return 1
    fi
  fi

  # An old tag is deleted only after the final yes, so answering no above
  # leaves a published release's tag exactly where it was.
  if [ "$recreate" -eq 1 ]; then
    if [ "$local_tag" -eq 1 ] &&
        ! mutate "delete the local tag $VERSION" git -C "$PROJECT_DIR" tag -d "$VERSION"; then
      log_err "could not delete the local tag $VERSION"
      return 1
    fi
    if [ "$origin_tag" -eq 1 ] &&
        ! mutate "delete tag $VERSION on origin" git -C "$PROJECT_DIR" push origin --delete "$VERSION"; then
      log_err "could not delete tag $VERSION on origin"
      return 1
    fi
    log_result "old tag $VERSION removed"
  fi
  if [ "$DRY_RUN" -eq 0 ] && ! git -C "$PROJECT_DIR" tag -a "$VERSION" -m "Release $VERSION"; then
    log_err "could not create tag $VERSION"
    return 1
  fi
  if ! mutate_streamed "push tag $VERSION to origin, $tag_effect" \
      git -C "$PROJECT_DIR" push origin "$VERSION"; then
    log_err "tag push failed"
    return 1
  fi
  log_result "tag $VERSION pushed — the release workflow is building the assets"
  if notes_from_changelog; then
    log_detail "release notes come from CHANGELOG.md's ## $VERSION section"
  else
    log_detail "release notes are generated from commit history by the workflow"
  fi
  log_detail "https://github.com/${REPO}/actions"
  refresh_status
}

# release_asset_names lists the assets currently attached to a release.
release_asset_names() {
  gh release view "$1" --repo "$REPO" --json assets -q '.assets[].name' 2>/dev/null
}

# release_run_state prints "status:conclusion" of the latest release workflow
# run for a tag, or nothing when it cannot be read.
release_run_state() {
  gh run list --repo "$REPO" --workflow release.yml --branch "$1" --limit 1 \
    --json status,conclusion -q '.[0] | "\(.status):\(.conclusion)"' 2>/dev/null
}

release_has_all_assets() {
  local names
  names=$(release_asset_names "$1") || return 1
  local required=("$CHECKSUMS_ASSET" "$(asset_name linux x86_64)" "$(asset_name linux aarch64)")
  local want
  for want in "${required[@]}"; do
    grep -qx "$want" <<<"$names" || return 1
  done
  return 0
}

act_wait_assets() {
  log_step "Wait for release assets"
  ensure_version || { log_err "no version selected"; return 1; }
  require_gh || return 1

  if release_has_all_assets "$VERSION"; then
    log_ok "release $VERSION already has every Linux asset"
    return 0
  fi

  # Nothing was tagged in a dry run, so the assets are never going to appear;
  # waiting out the timeout would just stall the rehearsal.
  if dry_run_blocks "wait for the release workflow to publish $VERSION"; then
    return 0
  fi

  log_info "polling for the release workflow to publish $VERSION"
  local deadline=$(( $(date +%s) + ASSET_WAIT_SECONDS ))
  set_busy "waiting for CI to publish $VERSION"
  while [ "$(date +%s)" -lt "$deadline" ]; do
    if release_has_all_assets "$VERSION"; then
      clear_busy
      log_ok "all Linux assets are published"
      return 0
    fi
    # A failed workflow will never upload, so stop instead of waiting out the
    # timeout. An unreadable state just keeps polling.
    local run_state
    run_state=$(release_run_state "$VERSION")
    case "$run_state" in
      completed:failure | completed:cancelled | completed:timed_out | completed:startup_failure)
        clear_busy
        log_err "the release workflow for $VERSION ended with ${run_state#completed:}"
        log_detail "https://github.com/${REPO}/actions/workflows/release.yml"
        return 1
        ;;
    esac
    # Animate between API polls: ~8s of spinner per poll.
    local tick=0
    while [ "$tick" -lt 40 ]; do
      spin_tick
      sleep 0.2
      tick=$((tick + 1))
    done
  done
  clear_busy
  log_err "assets did not appear within $(format_time $ASSET_WAIT_SECONDS)"
  log_detail "check https://github.com/${REPO}/actions"
  return 1
}

# ── Actions: signing ─────────────────────────────────────────────────────────

check_immutable_releases_readiness() {
  local state
  state=$(immutable_releases_state)
  case "$state" in
    enabled)  check_line ok "GitHub Immutable releases is enabled" ;;
    disabled) check_line fail "GitHub Immutable releases is not enabled — enable it before the next release" ;;
    error:*)  check_line fail "could not check GitHub Immutable releases: ${state#error:}" ;;
    *)        check_line fail "could not check GitHub Immutable releases: $state" ;;
  esac
}

check_latest_release_immutable() {
  local tag=$1
  if [ "$(gh release view "$tag" --repo "$REPO" --json isImmutable --jq .isImmutable 2>/dev/null)" = true ]; then
    check_line ok "the latest release $tag is immutable"
  else
    check_line warn "$tag is not immutable — enable GitHub Immutable releases before the next release"
  fi
}

# immutable_releases_state prints enabled, disabled, or error:<detail>.
immutable_releases_state() {
  local out
  if out=$(gh api "repos/$REPO/immutable-releases" --jq '.enabled // false' 2>&1); then
    if [ "$out" = true ]; then
      echo enabled
    else
      echo disabled
    fi
    return 0
  fi
  case "$out" in
    *"HTTP 404"* | *"Not Found"*) echo disabled ;;
    *) echo "error:$out" ;;
  esac
}

# release_sign_state TAG prints draft, signed or unsigned, or fails when GitHub
# has no such release or cannot be read. "signed" only means that the release
# has a file with the signature's name; verify_release_signature checks it.
release_sign_state() {
  local view
  view=$(gh release view "$1" --repo "$REPO" --json isDraft,assets \
    -q "\"\\(.isDraft) \\(any(.assets[]; .name == \"${CHECKSUMS_ASSET}.sig\"))\"" 2>/dev/null) || return 1
  case "$view" in
    true\ *)      echo draft ;;
    "false true") echo signed ;;
    *)            echo unsigned ;;
  esac
}

# download_signed_checksums TAG DIR saves the release's checksums as
# DIR/checksums and fails unless their signature is by one of SIGNERS_FILE's
# keys and for this very release. Whoever controls the GitHub account can
# replace both files, but cannot sign. Use only the file saved here: a second
# download could be a different one.
download_signed_checksums() {
  local tag=$1 dir=$2 signers="$PROJECT_DIR/$SIGNERS_FILE" out
  if ! command -v ssh-keygen >/dev/null 2>&1; then
    log_err "ssh-keygen is required to check the signature of $tag (install openssh)"
    return 1
  fi
  if ! sed -n "s/^ssh-/${BINARY_NAME} ssh-/p" "$signers" >"$dir/allowed" 2>/dev/null || [ ! -s "$dir/allowed" ]; then
    log_err "no release keys in $SIGNERS_FILE, so the signature of $tag can't be checked"
    return 1
  fi
  if ! run_quiet "downloading $CHECKSUMS_ASSET" \
      gh release download "$tag" --repo "$REPO" -p "$CHECKSUMS_ASSET" -O "$dir/checksums"; then
    log_err "could not download $CHECKSUMS_ASSET for $tag"
    return 1
  fi
  if ! run_quiet "downloading $CHECKSUMS_ASSET.sig" \
      gh release download "$tag" --repo "$REPO" -p "$CHECKSUMS_ASSET.sig" -O "$dir/checksums.sig"; then
    log_err "could not download $CHECKSUMS_ASSET.sig for $tag"
    return 1
  fi
  if ! out=$(ssh-keygen -Y verify -f "$dir/allowed" -I "$BINARY_NAME" -n "${BINARY_NAME}-release-${tag}" \
      -s "$dir/checksums.sig" <"$dir/checksums" 2>&1); then
    log_err "the signature of $tag is NOT valid — do not publish or install this release"
    log_detail "${out##*$'\n'}"
    log_detail "someone may have changed https://github.com/${REPO}/releases/tag/${tag}"
    return 1
  fi
}

# verify_release_signature TAG checks a published release without keeping files.
verify_release_signature() {
  local work rc
  work=$(mktemp -d "${TMPDIR:-/tmp}/${BINARY_NAME}-verify-XXXXXX") ||
    { log_err "could not create a temporary directory"; return 1; }
  download_signed_checksums "$1" "$work"
  rc=$?
  rm -rf "$work"
  return "$rc"
}

# sign_release TAG [NAME] runs SIGN_SCRIPT, then looks at the release itself:
# only a signature GitHub serves counts. NAME says whose release it is when it
# is not this app's.
sign_release() {
  local tag=$1 label="${2:+$2 }$1" state question
  state=$(release_sign_state "$tag") || state=missing
  if [ "$state" = signed ]; then
    # Another repository signs its own file for its own purpose, and nothing here
    # is published from it, so say only what was looked at.
    if [ -n "${2:-}" ]; then
      log_info "$label is public and has a $CHECKSUMS_ASSET.sig, which is not checked here"
      return 0
    fi
    verify_release_signature "$tag" || return 1
    log_ok "$label is signed and public"
    return 0
  fi
  if [ "$state" = unsigned ]; then
    log_err "$label is already public and cannot be signed; cut a new draft release instead"
    log_detail "https://github.com/${REPO}/releases"
    return 1
  fi
  # A rehearsed release was never tagged, so a missing one is expected there.
  if dry_run_blocks "sign $label with $SIGN_SCRIPT and make it public"; then
    return 0
  fi
  if [ "$state" = missing ]; then
    log_err "GitHub has no release $label yet, or could not be read"
    return 1
  fi
  question="Sign $label and make it public?"
  log_info "the terminal will ask for the passphrase of your release key"
  if ! tui_confirm "$question" y; then
    log_info "not signed — choose Sign release when ready"
    return 1
  fi
  tui_suspend
  "$PROJECT_DIR/$SIGN_SCRIPT" "$tag"
  local rc=$?
  if [ "$rc" -ne 0 ]; then
    # The next frame covers the script's message, so wait until it is read.
    printf '\nSigning failed. Press Enter to go back. '
    read -r _
  fi
  tui_resume
  if [ "$rc" -ne 0 ]; then
    log_err "$SIGN_SCRIPT failed for $label"
    return 1
  fi
  if [ "$(release_sign_state "$tag")" != signed ]; then
    log_err "GitHub does not show $label as signed and public"
    log_detail "https://github.com/${REPO}/releases"
    return 1
  fi
  log_ok "$label is signed and public"
}

# act_sign is the release's sign step. The other repositories are offered after
# it, but nothing about them stops this app's release.
act_sign() {
  log_step "Sign release"
  ensure_version || { log_err "no version selected"; return 1; }
  require_gh || return 1
  sign_release "$VERSION" || return 1
  sign_also || log_warn "$APP_NAME $VERSION is not affected — choose Sign release to try the rest again"
  return 0
}

# act_sign_all is the menu's Sign release: everything that is waiting, each on
# its own, so a problem with one never hides another.
act_sign_all() {
  local rc=0
  log_step "Sign release"
  require_gh || return 1
  if ensure_version; then
    sign_release "$VERSION" || rc=1
  else
    log_err "no version selected"
    rc=1
  fi
  sign_also || rc=1
  return "$rc"
}

# also_releases sets ALSO_LATEST and ALSO_DRAFT to the highest public and draft
# versions of REPO, each empty when there is none, or fails when GitHub cannot
# be read.
ALSO_LATEST="" ALSO_DRAFT=""
also_releases() {
  local list
  ALSO_LATEST="" ALSO_DRAFT=""
  list=$(gh release list --repo "$REPO" --limit 50 --json tagName,isDraft \
    -q '.[] | "\(.isDraft) \(.tagName)"' 2>/dev/null) || return 1
  ALSO_LATEST=$(sed -n 's/^false \(v[0-9]*\.[0-9]*\.[0-9]*\)$/\1/p' <<<"$list" | sort -V | tail -1)
  ALSO_DRAFT=$(sed -n 's/^true \(v[0-9]*\.[0-9]*\.[0-9]*\)$/\1/p' <<<"$list" | sort -V | tail -1)
  # Publishing makes a release the latest one, so an old draft must stay one.
  if [ -n "$ALSO_DRAFT" ] && [ -n "$ALSO_LATEST" ] && ! semver_gt "$ALSO_DRAFT" "$ALSO_LATEST"; then
    ALSO_DRAFT=""
  fi
}

# sign_also signs the newest waiting draft of every ALSO_SIGN repository.
sign_also() {
  local entry rc=0
  for entry in "${ALSO_SIGN[@]}"; do sign_also_one "$entry" || rc=1; done
  return "$rc"
}

# The locals below stand in for the app's own settings in every function called
# from here, so the other release goes through the same steps as this one.
sign_also_one() {
  local name dir REPO SIGN_SCRIPT CHECKSUMS_ASSET
  IFS=: read -r name dir REPO SIGN_SCRIPT CHECKSUMS_ASSET <<<"$1"
  local PROJECT_DIR="$PROJECT_DIR/$dir"
  if ! also_releases; then
    log_err "could not read the $name releases of $REPO"
    return 1
  fi
  if [ -z "$ALSO_DRAFT" ]; then
    # Nothing is waiting; say so if what is public has no signature.
    [ -n "$ALSO_LATEST" ] || { log_info "$name has no release yet"; return 0; }
    sign_release "$ALSO_LATEST" "$name"
    return
  fi
  if [ ! -x "$PROJECT_DIR/$SIGN_SCRIPT" ]; then
    log_err "$name $ALSO_DRAFT is waiting, but there is no $dir/$SIGN_SCRIPT"
    log_detail "clone https://github.com/$REPO there, or pull it"
    return 1
  fi
  # The script compares the tag here with GitHub's.
  if ! dry_run_blocks "fetch the $name tags" &&
    ! run_quiet "fetching the $name tags" git_remote fetch --quiet --tags origin; then
    log_warn "could not fetch the $name tags — signing may not find $ALSO_DRAFT"
  fi
  sign_release "$ALSO_DRAFT" "$name"
}

# check_also_signed is the readiness check for one ALSO_SIGN repository. Only
# warnings: none of it is a reason to hold this app's release.
check_also_signed() {
  local name dir REPO SIGN_SCRIPT CHECKSUMS_ASSET
  IFS=: read -r name dir REPO SIGN_SCRIPT CHECKSUMS_ASSET <<<"$1"
  [ -x "$PROJECT_DIR/$dir/$SIGN_SCRIPT" ] ||
    check_line warn "$name can't be signed from here: no $dir/$SIGN_SCRIPT"
  [ "$(immutable_releases_state)" = enabled ] ||
    check_line warn "could not confirm that $REPO has GitHub Immutable releases on"
  if ! also_releases; then
    check_line warn "could not read the $name releases"
    return 0
  fi
  [ -z "$ALSO_DRAFT" ] || check_line warn "$name $ALSO_DRAFT is still a draft — choose Sign release to publish it"
  [ -n "$ALSO_LATEST" ] || return 0
  case "$(release_sign_state "$ALSO_LATEST")" in
    signed)   check_line ok "the latest $name release $ALSO_LATEST is signed" ;;
    unsigned) check_line warn "$name $ALSO_LATEST is public but unsigned — cut a new $name release and sign it" ;;
    *)        check_line warn "could not tell whether $name $ALSO_LATEST is signed" ;;
  esac
}

# ensure_latest_signed keeps a push from breaking new installs: an installer
# that checks signatures refuses the published release until it has one, and it
# is live as soon as the branch is pushed.
ensure_latest_signed() {
  signs_releases || return 0
  read_current_tag
  [ "$CURRENT_TAG" != "v0.0.0" ] || return 0
  local state
  if ! state=$(release_sign_state "$CURRENT_TAG"); then
    log_warn "could not tell whether $CURRENT_TAG is signed"
    return 0
  fi
  [ "$state" = unsigned ] || return 0
  log_warn "$CURRENT_TAG is public but not signed — after this push, new installs would refuse it"
  log_err "not pushed: $CURRENT_TAG cannot be signed after publication; cut a new draft release"
  return 1
}

# ── Actions: AUR ─────────────────────────────────────────────────────────────

act_aur_help() {
  log_step "AUR setup"
  log_plain "Publishing $AUR_PKGNAME needs an AUR account with your SSH key:"
  log_plain ""
  log_plain "  1. Create an account at https://${AUR_HOST}/register"
  log_plain "  2. Add this public key under My Account → SSH Public Key:"
  if [ -f "$HOME/.ssh/id_ed25519.pub" ]; then
    log_detail "$(cat "$HOME/.ssh/id_ed25519.pub")"
  else
    log_detail "no ~/.ssh/id_ed25519.pub — create one with: ssh-keygen -t ed25519"
  fi
  log_plain "  3. Add this to ~/.ssh/config so git uses that key:"
  log_detail "Host ${AUR_HOST}"
  log_detail "  User aur"
  log_detail "  IdentityFile ~/.ssh/id_ed25519"
  log_plain ""
  log_info "the first push to $AUR_REMOTE creates the package"
  log_info "run Check again to confirm the key is accepted"
}

# aur_clone checks out the AUR package repository into DIR. A package that does
# not exist yet cannot be cloned, so start an empty repo with the right remote —
# the AUR creates the package on first push.
aur_clone() {
  local dir=$1
  if git clone --quiet "$AUR_REMOTE" "$dir" 2>/dev/null; then
    if [ -f "$dir/PKGBUILD" ]; then
      log_ok "cloned $AUR_PKGNAME from the AUR"
    else
      # The AUR hands out an empty repo for an unclaimed name; the first
      # push is what actually creates the package.
      log_info "$AUR_PKGNAME is not on the AUR yet — this will create it"
    fi
    return 0
  fi
  log_warn "could not clone $AUR_PKGNAME — starting a fresh repository"
  git init --quiet "$dir" || return 1
  git -C "$dir" remote add origin "$AUR_REMOTE" || return 1
  return 0
}

# aur_current_pkgver reads pkgver from a checked-out PKGBUILD.
aur_current_pkgver() {
  [ -f "$1/PKGBUILD" ] || return 1
  grep -m1 '^pkgver=' "$1/PKGBUILD" | cut -d= -f2
}

aur_current_pkgrel() {
  [ -f "$1/PKGBUILD" ] || return 1
  grep -m1 '^pkgrel=' "$1/PKGBUILD" | cut -d= -f2
}

act_aur_status() {
  log_step "AUR package status"
  local dir
  dir=$(mktemp -d "${TMPDIR:-/tmp}/${BINARY_NAME}-aur-XXXXXX")

  if ! git clone --quiet "$AUR_REMOTE" "$dir/pkg" 2>/dev/null; then
    log_err "could not reach the AUR over SSH"
    act_aur_help
    rm -rf "$dir"
    return 1
  fi

  # The AUR serves an empty repository for any package name, so a successful
  # clone proves nothing — only a committed PKGBUILD means it is published.
  local pkgver pkgrel
  pkgver=$(aur_current_pkgver "$dir/pkg" 2>/dev/null)
  if [ -z "$pkgver" ]; then
    log_warn "$AUR_PKGNAME is not published yet — the AUR repo is empty"
    log_info "Publish AUR will create it"
    rm -rf "$dir"
    return 0
  fi

  pkgrel=$(aur_current_pkgrel "$dir/pkg" 2>/dev/null || echo 1)
  log_ok "AUR has $AUR_PKGNAME ${GREEN}${pkgver}-${pkgrel}${NC}"
  read_current_tag
  if [ "${CURRENT_TAG#v}" = "$pkgver" ]; then
    log_ok "matches the latest tag $CURRENT_TAG"
  else
    log_warn "latest tag is $CURRENT_TAG — the AUR is behind"
  fi
  log_detail "https://${AUR_HOST}/packages/${AUR_PKGNAME}"
  rm -rf "$dir"
}

# aur_render_into writes PKGBUILD and .SRCINFO for one pkgrel into an AUR
# checkout. Both are produced together so they can never disagree.
aur_render_into() {
  local dir=$1 rel=$2 x86=$3 arm=$4 lic=$5
  if ! bash "$PROJECT_DIR/packaging/aur/render-pkgbuild.sh" \
      --version "$VERSION" --pkgrel "$rel" \
      --sha256-x86_64 "$x86" --sha256-aarch64 "$arm" \
      --sha256-license "$lic" "${AUR_TAG_FILE_ARGS[@]}" \
      --output "$dir/PKGBUILD"; then
    log_err "rendering the PKGBUILD failed"
    return 1
  fi
  if ! command -v makepkg >/dev/null 2>&1; then
    log_err "makepkg is required to generate .SRCINFO (install base-devel)"
    return 1
  fi
  if ! ( cd "$dir" && makepkg --printsrcinfo > .SRCINFO 2>/dev/null ); then
    log_err "makepkg rejected the PKGBUILD"
    return 1
  fi
  return 0
}

# sha_for_asset pulls one checksum out of the release's checksums file.
sha_for_asset() {
  local sums_file=$1 asset=$2
  awk -v want="$asset" '$2 == want || $2 == "*" want { print $1; exit }' "$sums_file"
}

# AUR_TAG_FILE_ARGS carries the --sha256-<name> flags for AUR_TAG_FILES from
# the publish step into aur_render_into.
AUR_TAG_FILE_ARGS=()

# tag_file_sha256 hashes one file's blob at the tag, which is exactly what the
# PKGBUILD's raw.githubusercontent source URL serves.
tag_file_sha256() {
  local tag=$1 path=$2 tmp hash
  tmp=$(mktemp "${TMPDIR:-/tmp}/tagfile-XXXXXX")
  # Piping git straight into sha256sum hides a missing file: the pipeline still
  # succeeds and hashes empty input, yielding e3b0c442… — a digest that looks
  # real and would publish a PKGBUILD nobody can build. Capture, check, then hash.
  if ! git -C "$PROJECT_DIR" show "${tag}:${path}" > "$tmp" 2>/dev/null || [ ! -s "$tmp" ]; then
    rm -f "$tmp"
    return 1
  fi
  hash=$(sha256sum "$tmp" | cut -d' ' -f1)
  rm -f "$tmp"
  printf '%s' "$hash"
}

AUR_PUBLISHED=""

act_aur_publish() {
  log_step "Publish $AUR_PKGNAME to the AUR"
  ensure_version || { log_err "no version selected"; return 1; }
  require_gh || return 1

  if [ "${ST_AUR%%:*}" = "denied" ]; then
    log_err "the AUR rejected your SSH key"
    act_aur_help
    return 1
  fi

  local pkgver="${VERSION#v}"
  if [[ ! "$pkgver" =~ ^[0-9]+\.[0-9]+\.[0-9]+$ ]]; then
    log_err "$VERSION is not a release tag the AUR can package"
    return 1
  fi

  # 1. The checksums must come from the assets users actually download. Right
  # after a tag push the workflow is usually still uploading, so wait for them
  # rather than failing a publish that would have worked a minute later.
  if ! release_has_all_assets "$VERSION"; then
    if [ "$DRY_RUN" -eq 1 ]; then
      log_warn "would wait for $VERSION's assets, then render and push the PKGBUILD"
      return 0
    fi
    log_info "release $VERSION has no Linux assets yet — waiting for the workflow"
    if ! act_wait_assets; then
      log_err "cannot publish $AUR_PKGNAME without the release assets"
      return 1
    fi
  fi

  # Nobody can download a draft, so a package pointing at one would not build.
  if signs_releases && [ "$(release_sign_state "$VERSION")" != signed ]; then
    log_info "$VERSION has to be signed before the AUR can use it"
    if ! sign_release "$VERSION"; then
      log_err "cannot publish $AUR_PKGNAME for a release that is not signed"
      return 1
    fi
    # A rehearsal signed nothing, so there is no signature to check yet.
    if [ "$DRY_RUN" -eq 1 ]; then
      log_warn "would check the signature of $VERSION, then render and push the PKGBUILD"
      return 0
    fi
  fi

  local work
  work=$(mktemp -d "${TMPDIR:-/tmp}/${BINARY_NAME}-aur-XXXXXX") ||
    { log_err "could not create a temporary directory"; return 1; }
  if signs_releases; then
    if ! download_signed_checksums "$VERSION" "$work"; then
      log_err "cannot publish $AUR_PKGNAME without a valid signature on $VERSION"
      rm -rf "$work"
      return 1
    fi
    log_ok "the signature of $VERSION is valid"
  elif ! run_quiet "downloading $CHECKSUMS_ASSET" \
      gh release download "$VERSION" --repo "$REPO" -p "$CHECKSUMS_ASSET" -O "$work/checksums"; then
    log_err "could not download $CHECKSUMS_ASSET for $VERSION"
    rm -rf "$work"
    return 1
  fi

  local sha_x86 sha_arm sha_license x86_asset arm_asset
  x86_asset=$(asset_name linux x86_64)
  arm_asset=$(asset_name linux aarch64)
  sha_x86=$(sha_for_asset "$work/checksums" "$x86_asset")
  sha_arm=$(sha_for_asset "$work/checksums" "$arm_asset")
  sha_license=$(tag_file_sha256 "$VERSION" LICENSE)

  if [ -z "$sha_x86" ] || [ -z "$sha_arm" ]; then
    log_err "$CHECKSUMS_ASSET does not list both Linux tarballs"
    rm -rf "$work"
    return 1
  fi
  if [ -z "$sha_license" ]; then
    log_err "no LICENSE at $VERSION — the tag must carry one, and be fetched locally"
    log_detail "the PKGBUILD installs the licence from $VERSION, so it has to exist there"
    rm -rf "$work"
    return 1
  fi
  AUR_TAG_FILE_ARGS=()
  local tag_entry tag_name tag_path tag_sha tag_shas=()
  for tag_entry in "${AUR_TAG_FILES[@]}"; do
    tag_name=${tag_entry%%:*} tag_path=${tag_entry#*:}
    tag_sha=$(tag_file_sha256 "$VERSION" "$tag_path")
    if [ -z "$tag_sha" ]; then
      log_err "no $tag_path at $VERSION — the tag must carry it, and be fetched locally"
      log_detail "the PKGBUILD downloads $tag_path from $VERSION (AUR_TAG_FILES in deploy.conf)"
      rm -rf "$work"
      return 1
    fi
    AUR_TAG_FILE_ARGS+=("--sha256-$tag_name" "$tag_sha")
    tag_shas+=("$tag_path at tag $VERSION  $tag_sha")
  done
  log_ok "checksums read from the published release"
  log_detail "x86_64  ${sha_x86:0:16}…"
  log_detail "aarch64 ${sha_arm:0:16}…"

  # 2. Check out the AUR package and decide the pkgrel.
  local repo_dir="$work/aur"
  if ! aur_clone "$repo_dir"; then
    log_err "could not prepare the AUR checkout"
    rm -rf "$work"
    return 1
  fi

  # Start at whatever pkgrel is published for this pkgver. Bumping up front
  # would guarantee a difference, so re-running the step could never report
  # "nothing to do" and would publish a pointless release every time.
  local pkgrel=1 old_ver old_rel
  old_ver=$(aur_current_pkgver "$repo_dir" 2>/dev/null)
  old_rel=$(aur_current_pkgrel "$repo_dir" 2>/dev/null)
  if [ -n "$old_ver" ] && [ "$old_ver" = "$pkgver" ]; then
    pkgrel=${old_rel:-1}
  elif [ -n "$old_ver" ]; then
    log_info "updating $old_ver-${old_rel:-1} → ${pkgver}-1"
  fi

  # 3. Render the PKGBUILD and its .SRCINFO.
  if ! aur_render_into "$repo_dir" "$pkgrel" "$sha_x86" "$sha_arm" "$sha_license"; then
    rm -rf "$work"
    return 1
  fi

  # Unchanged against what the AUR already has: nothing to publish.
  if [ -n "$old_ver" ] && [ "$old_ver" = "$pkgver" ]; then
    git -C "$repo_dir" add -N PKGBUILD .SRCINFO 2>/dev/null
    if git -C "$repo_dir" diff --quiet -- PKGBUILD .SRCINFO 2>/dev/null; then
      log_ok "the AUR already has ${AUR_PKGNAME} ${pkgver}-${pkgrel} — nothing to publish"
      AUR_PUBLISHED="${pkgver}-${pkgrel}"
      rm -rf "$work"
      return 0
    fi
    # Something genuinely differs at the same version, so this is a new build.
    pkgrel=$((pkgrel + 1))
    log_info "same pkgver, changed package — bumping pkgrel to $pkgrel"
    if ! aur_render_into "$repo_dir" "$pkgrel" "$sha_x86" "$sha_arm" "$sha_license"; then
      rm -rf "$work"
      return 1
    fi
  fi
  log_ok "PKGBUILD rendered for ${pkgver}-${pkgrel}"

  # 4. Show what would be published before anything leaves this machine.
  log_plain ""
  log_info "${BOLD}${AUR_PKGNAME} ${pkgver}-${pkgrel}${NC} would be published as:"
  log_detail "x86_64  $x86_asset  $sha_x86"
  log_detail "aarch64 $arm_asset $sha_arm"
  log_detail "LICENSE at tag $VERSION  $sha_license"
  local tag_line
  for tag_line in "${tag_shas[@]}"; do log_detail "$tag_line"; done

  # `git add -N` registers the new files so `git diff` also renders the very
  # first publish, where both files are still untracked.
  git -C "$repo_dir" add -N PKGBUILD .SRCINFO 2>/dev/null
  local line diff_lines=0
  while IFS= read -r line; do
    log_raw "    ${DIM}${line}${NC}"
    diff_lines=$((diff_lines + 1))
  done < <(git -C "$repo_dir" diff --no-color -- PKGBUILD .SRCINFO 2>/dev/null |
             grep -E '^[+-]' | grep -vE '^[+-]{3}' | head -24)
  if [ "$diff_lines" -eq 0 ]; then
    log_info "no change against what the AUR already has"
  fi
  if [ -z "$old_ver" ]; then
    log_info "this is the first publish of $AUR_PKGNAME"
  fi

  if ! tui_confirm "Push ${AUR_PKGNAME} ${pkgver}-${pkgrel} to the AUR?" n; then
    log_info "not pushed — the rendered package is at $repo_dir"
    log_detail "inspect it, then delete the directory when done"
    return 1
  fi

  # 5. Commit and push.
  git -C "$repo_dir" add PKGBUILD .SRCINFO
  if git -C "$repo_dir" diff --cached --quiet 2>/dev/null; then
    log_info "the AUR already has this exact package — nothing to push"
    rm -rf "$work"
    return 0
  fi

  local msg="Update to ${pkgver}-${pkgrel}"
  [ -z "$old_ver" ] && msg="Add ${AUR_PKGNAME} ${pkgver}-${pkgrel}"
  if ! mutate "commit \"$msg\" in the AUR checkout" git -C "$repo_dir" commit -m "$msg"; then
    log_err "commit failed"
    rm -rf "$work"
    return 1
  fi

  # The AUR may prompt for an SSH key passphrase, which needs the real terminal.
  if dry_run_blocks "push ${AUR_PKGNAME} ${pkgver}-${pkgrel} to $AUR_REMOTE"; then
    log_detail "rendered package kept at $repo_dir"
    return 0
  fi
  tui_suspend
  git -C "$repo_dir" push origin HEAD:master
  local push_rc=$?
  tui_resume

  if [ "$push_rc" -ne 0 ]; then
    log_err "push to the AUR failed"
    log_detail "checkout kept at $repo_dir"
    return 1
  fi
  log_result "published ${AUR_PKGNAME} ${pkgver}-${pkgrel}"
  AUR_PUBLISHED="${pkgver}-${pkgrel}"
  log_detail "https://${AUR_HOST}/packages/${AUR_PKGNAME}"
  rm -rf "$work"
  refresh_status
}

# ── Full release pipeline ────────────────────────────────────────────────────

act_full_release() {
  local start
  start=$(date +%s)
  local steps=(check bump) funcs=(act_check act_bump)
  if notes_from_changelog; then steps+=(notes); funcs+=(act_notes); fi
  steps+=(test lint build commit push tag assets)
  funcs+=(act_test act_lint act_build act_commit act_push act_release act_wait_assets)
  if signs_releases; then steps+=(sign); funcs+=(act_sign); fi
  steps+=(aur)
  funcs+=(act_aur_publish)
  pipe_begin "${steps[@]}"

  local i
  AUR_PUBLISHED=""
  for ((i = 0; i < ${#steps[@]}; i++)); do
    if [ "${steps[$i]}" = "aur" ]; then
      if ! tui_confirm "Publish $AUR_PKGNAME $VERSION to the AUR now?" y; then
        pipe_set "$i" skipped
        log_info "skipped the AUR — choose Publish AUR when ready"
        continue
      fi
    fi
    pipe_set "$i" running
    if "${funcs[$i]}"; then
      pipe_set "$i" "done"
    else
      pipe_set "$i" failed
      if [ "${steps[$i]}" = "aur" ]; then
        log_err "the GitHub release is live, but the AUR publish failed"
      else
        log_err "release stopped at: ${steps[$i]}"
        [ "${steps[$i]}" = "sign" ] && log_detail "$VERSION is not public yet — choose Sign release, then Publish AUR"
      fi
      return 1
    fi
  done

  local took
  took=$(format_time $(($(date +%s) - start)))
  local title="✓ ${APP_NAME} ${VERSION} released"
  [ "$DRY_RUN" -eq 1 ] && title="✓ ${APP_NAME} ${VERSION} rehearsed"
  local lines=("${DIM}github${NC}  https://github.com/${REPO}/releases/tag/${VERSION}")
  if [ -n "$AUR_PUBLISHED" ]; then
    lines+=("${DIM}aur${NC}     ${AUR_PKGNAME} ${AUR_PUBLISHED}")
  fi
  lines+=("${DIM}took${NC}    ${took}")
  [ "$DRY_RUN" -eq 1 ] && lines+=("${YELLOW}dry run — nothing was committed, pushed or published${NC}")
  log_summary "$title" "$GREEN" "${lines[@]}"
}

# ── Main loop ────────────────────────────────────────────────────────────────

run_action() {
  local index=$1
  local action=${MENU_ACTION[$index]}
  SCREEN=run
  RUN_TITLE=${MENU_LABEL[$index]}
  RUN_DONE=0
  PIPE_ACTIVE=0
  LOG=()
  SCROLL=0
  draw_frame
  "$action"
  RUN_RC=$?
  clear_busy
  refresh_status
  RUN_DONE=1
  draw_frame
  return "$RUN_RC"
}

quit_console() {
  tui_leave
  exit 0
}

toggle_dry_run() {
  DRY_RUN=$((1 - DRY_RUN))
}

main() {
  parse_args "$@"
  if [ "$MODE" = "sync" ]; then
    setup_colors
    echo "Syncing the Tide release console $DEPLOY_SCRIPT_VERSION:"
    sync_into
  fi
  load_config
  add_sign_menu
  setup_colors
  cd "$PROJECT_DIR" || exit 1
  if [ -n "$PRESET_VERSION" ]; then
    VERSION=$PRESET_VERSION
    VERSION_SOURCE="--release"
  fi

  if [ "$MODE" = "check" ]; then
    printf '%s release readiness\n' "${BOLD}${ACCENT}${APP_NAME}${NC}"
    CHECK_SINK=stdout
    aur_probe_start
    # Give the background AUR probe a moment, so the check can say something.
    local waited=0
    while [ "$waited" -lt 8 ] && { [ ! -f "$AUR_PROBE_FILE" ] || [ ! -s "$AUR_PROBE_FILE" ]; }; do
      sleep 1
      waited=$((waited + 1))
    done
    readiness_checks
    if [ "$CHECK_FAILS" -gt 0 ]; then
      printf '\n  %s%d problem(s)%s to fix before releasing\n' "$RED" "$CHECK_FAILS" "$NC"
      exit 1
    fi
    printf '\n  %sready%s%s\n' "$GREEN" "$NC" "$([ "$CHECK_WARNS" -gt 0 ] && printf ', with %d warning(s)' "$CHECK_WARNS")"
    exit 0
  fi

  if [ ! -t 0 ] || [ ! -t 1 ]; then
    echo "deploy.sh needs an interactive terminal (or use --check)." >&2
    exit 1
  fi

  trap cleanup EXIT
  trap 'cleanup; exit 130' INT
  trap 'RESIZE_PENDING=1' WINCH

  aur_probe_start
  refresh_status
  tui_enter
  draw_frame
  # Read-only, so it runs in a dry run too: the status and every version
  # suggestion should describe origin, not a stale clone.
  fetch_tags
  refresh_status
  draw_frame

  local key rc
  while :; do
    read_key 1
    rc=$?
    # stdin closed (piped input exhausted) — leave cleanly rather than spin.
    [ "$rc" -eq 1 ] && quit_console
    if [ "$rc" -eq 2 ]; then
      # Idle tick: redraw only when something changed, so a quiet console costs
      # nothing. The background AUR probe is picked up here.
      local before=$ST_AUR
      aur_probe_read
      if [ "$RESIZE_PENDING" -eq 1 ] || [ "$ST_AUR" != "$before" ]; then
        draw_frame
      fi
      continue
    fi
    key="$READ_KEY_VALUE"
    case "$key" in
      q | Q) quit_console ;;
      d | D) toggle_dry_run ;;
      *)
        if [ "$SCREEN" = run ]; then
          case "$key" in
            "" | $'\n' | $'\r' | $'\033') SCREEN=menu ;;
            *) scroll_key "$key" ;;
          esac
        else
          case "$key" in
            $'\033[A' | k) move_cursor -1 ;;
            $'\033[B' | j) move_cursor 1 ;;
            "" | $'\n' | $'\r') run_action "$CURSOR" ;;
            $'\033') quit_console ;;
          esac
        fi
        ;;
    esac
    draw_frame
  done
}

RESIZE_PENDING=0
# Only run when executed, so the functions can be sourced and tested.
if [ "${BASH_SOURCE[0]}" = "$0" ]; then
  main "$@"
fi

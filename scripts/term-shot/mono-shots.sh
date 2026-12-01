#!/usr/bin/env bash
# Retakes the Omarchy Mono screenshots in screenshots/omarchy-mono/ from a real
# TideMail running in tmux, against fictional mail (cmd/demoseed -showcase).
#
#   scripts/term-shot/mono-shots.sh            # all six
#   SZ=120x36 scripts/term-shot/mono-shots.sh  # another terminal size
#
# Needs tmux, chromium, Go and the JetBrainsMono Nerd Font (see shot.py). The
# binary is built into a temporary directory, so an installed TideMail is never
# touched, and the sandboxes live under a temporary directory too. TZ=UTC and a
# fixed -now make the dates identical on every run.
set -euo pipefail
cd "$(dirname "$0")/../.."

OUT=${OUT:-screenshots/omarchy-mono}
SZ=${SZ:-132x38}
NOW=2026-12-01T03:00:00Z
WORK=$(mktemp -d)
cleanup() {
  rm -rf "$WORK"
  # Only this script's sessions (m-*); any other tmux session is left alone.
  tmux list-sessions -F '#{session_name}' 2>/dev/null | grep '^m-' | xargs -r -n1 tmux kill-session -t || true
}
trap cleanup EXIT
mkdir -p "$OUT"

go build -o "$WORK/tidemail" .
go build -o "$WORK/demoseed" ./cmd/demoseed

# theme name -> page background and text color (what unpainted cells show)
declare -A BG=([omarchy-noir]="#080808" [omarchy-graphite]="#181818" [omarchy-paper]="#f5f5f5")
declare -A FG=([omarchy-noir]="#ededed" [omarchy-graphite]="#dddddd" [omarchy-paper]="#151515")

sandbox() { # sandbox THEME -> a fresh fictional profile in that theme
  local sb="$WORK/$1"
  [ -d "$sb" ] || "$WORK/demoseed" -showcase -theme "$1" -now "$NOW" "$sb" >/dev/null
  echo "$sb"
}

start() { # start SESSION THEME
  TM_BIN="$WORK/tidemail" scripts/term-shot/run.sh "$1" "$(sandbox "$2")" "$SZ" TZ=UTC
  sleep 3
  # The sandbox has no keychain, and TideMail keeps saying so in the status line
  # until another status replaces it. "d" in the sidebar sets a harmless one that
  # expires, which brings back the normal hint line.
  tmux send-keys -t "$1" d
  sleep 5.5
}

key() { scripts/term-shot/k.sh "$@"; }
text() { local s=$1; shift; tmux send-keys -t "$s" -l "$*"; sleep 0.4; }

shot() { # shot SESSION THEME FILE
  python3 scripts/term-shot/shot.py "$1" "$OUT/$3" --bg "${BG[$2]}" --fg "${FG[$2]}"
  tmux kill-session -t "$1"
  echo "wrote $OUT/$3"
}

for t in noir graphite paper; do
  theme=omarchy-$t
  start "m-$t" "$theme"
  key "m-$t" Tab   # focus the message list
  key "m-$t" j     # second message: a reply is owed, with a link
  shot "m-$t" "$theme" "$t-inbox.png"
done

# Intelligent triage: the Needs You view, every row tagged.
start m-triage omarchy-noir
key m-triage j     # Needs You
key m-triage Tab   # into the list
key m-triage j
shot m-triage omarchy-noir triage-tags-noir.png

# The theme picker, narrowed to the new family.
start m-picker omarchy-noir
key m-picker T
key m-picker /
text m-picker mono
key m-picker Enter
shot m-picker omarchy-noir theme-picker.png

# Compose, last because leaving it open saves a draft into the sandbox: a reply
# with the quoted message below.
start m-compose omarchy-noir
key m-compose Tab
key m-compose r
for _ in 1 2 3 4 5; do tmux send-keys -t m-compose Tab; done
sleep 0.4
tmux send-keys -t m-compose C-Home
text m-compose "Saturday works for me. I'll bring the good camera and the thermos."
tmux send-keys -t m-compose Enter Enter
text m-compose "Eight is fine; I'll meet you at the trailhead lot."
shot m-compose omarchy-noir compose-noir.png

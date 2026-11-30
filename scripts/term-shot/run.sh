#!/usr/bin/env bash
# Start TideMail in a detached tmux session against a sandbox profile.
#
# usage: run.sh SESSION SANDBOX [COLSxROWS] [KEY=VAL ...]
#   SANDBOX   a profile made by `go run ./cmd/demoseed SANDBOX` (fictional mail)
#   TM_BIN    the TideMail binary to run (default /tmp/tm-dev)
#
# The environment is cleared on purpose: NO_COLOR or a dumb TERM in your shell
# would otherwise make TideMail draw without colors.
set -euo pipefail
S=${1:?session}; SB=${2:?sandbox}; SZ=${3:-140x40}; shift 3 || true
BIN=${TM_BIN:-/tmp/tm-dev}
[ -x "$BIN" ] || { echo "no TideMail binary at $BIN (set TM_BIN; build with: go build -o /tmp/tm-dev .)" >&2; exit 1; }
tmux kill-session -t "$S" 2>/dev/null || true
tmux -f /dev/null new-session -d -s "$S" -x "${SZ%x*}" -y "${SZ#*x}" \
  "env -i PATH=$SB/bin:/usr/bin:/bin HOME=$SB XDG_CONFIG_HOME=$SB/config XDG_DATA_HOME=$SB/data GNUPGHOME=$SB/gnupg TIDEMAIL_DISABLE_KEYRING=1 TERM=xterm-256color COLORTERM=truecolor $* $BIN"
tmux set -g escape-time 0

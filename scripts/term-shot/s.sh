#!/usr/bin/env bash
# usage: s.sh SESSION OUT.png   render the session's screen to a 2x PNG.
# --drop-banner hides the sandbox-only "system keychain unavailable" bottom row.
exec python3 "$(dirname "$0")/shot.py" "$1" "$2" --drop-banner

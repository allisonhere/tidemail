#!/usr/bin/env bash
# usage: k.sh SESSION KEYS...   send tmux keys (Enter, Escape, C-p, Down, or literal text), then wait 0.8s
S=$1; shift; tmux send-keys -t "$S" "$@"; sleep 0.8

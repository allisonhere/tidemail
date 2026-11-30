#!/usr/bin/env bash
# usage: crop.sh IN.png OUT.png COL ROW COLS ROWS
# Crop a shot.py image to a box of terminal cells (0-based COL/ROW), e.g. a modal
# window or the reading pane. Valid for shot.py's defaults (16 px font, 2x scale,
# 14 px padding): a cell is 19.2 x 42 px. Needs ffmpeg.
set -euo pipefail
IN=${1:?in}; OUT=${2:?out}; C=${3:?col}; R=${4:?row}; W=${5:?cols}; H=${6:?rows}
read -r X Y PW PH < <(python3 - "$C" "$R" "$W" "$H" <<'PY'
import sys
c, r, w, h = map(float, sys.argv[1:])
print(round(28 + 19.2 * c), round(28 + 42 * r), round(19.2 * w), round(42 * h))
PY
)
ffmpeg -loglevel error -y -i "$IN" -vf "crop=$PW:$PH:$X:$Y" "$OUT"

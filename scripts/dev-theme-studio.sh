#!/usr/bin/env bash
# Build TideMail and the Theme Studio plugin and run them, without touching any
# installed TideMail binary.
#
#   scripts/dev-theme-studio.sh              use your real config
#   scripts/dev-theme-studio.sh --isolated   use a throwaway config dir (no accounts)
#   scripts/dev-theme-studio.sh --test       run `plugin test` on Theme Studio and exit
#
# TideMail only looks for plugins in <config dir>/tidemail/plugins/, so in the
# default mode the plugin is copied to ~/.config/tidemail/plugins/theme-studio
# for the run and removed again afterwards (unless it was already installed).
# Other arguments are passed to tidemail.
set -euo pipefail

repo="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
work="$(mktemp -d "${TMPDIR:-/tmp}/tm-studio.XXXXXX")"
installed=""
cleanup() {
  [ -n "$installed" ] && rm -rf "$installed"
  rm -rf "$work"
}
trap cleanup EXIT

mode=real
args=()
for a in "$@"; do
  case "$a" in
    --isolated) mode=isolated ;;
    --test) mode="test" ;;
    *) args+=("$a") ;;
  esac
done

echo "Building into $work ..."
(cd "$repo" && go build -o "$work/tidemail" . &&
  go build -o "$work/theme-studio/tidemail-plugin-theme-studio" ./examples/plugins/theme-studio)
cp "$repo/examples/plugins/theme-studio/plugin.toml" "$work/theme-studio/"

case "$mode" in
  test)
    export XDG_CONFIG_HOME="$work/config"
    "$work/tidemail" plugin test "$work/theme-studio"
    exit
    ;;
  isolated)
    export XDG_CONFIG_HOME="$work/config" XDG_DATA_HOME="$work/data" TIDEMAIL_DISABLE_KEYRING=1
    echo "Throwaway profile: $XDG_CONFIG_HOME (it has no accounts)"
    ;;
  *)
    echo "Using your real config."
    ;;
esac

plugins="${XDG_CONFIG_HOME:-$HOME/.config}/tidemail/plugins"
dest="$plugins/theme-studio"
if [ -e "$dest" ]; then
  echo "Replacing the installed $dest (not removed afterwards)."
  rm -rf "$dest"
else
  installed="$dest"
fi
mkdir -p "$plugins"
cp -R "$work/theme-studio" "$dest"
echo "Plugin installed at $dest. Open Settings -> Plugins -> Theme Studio."

# Not exec: the trap must clean up afterwards.
"$work/tidemail" "${args[@]}"

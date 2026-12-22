#!/usr/bin/env bash
# Build the Theme Studio plugin into catalog-ready tarballs.
#
#   scripts/build-theme-studio.sh OUT_DIR [--base-url URL] [GOOS-GOARCH ...]
#
# Theme Studio imports TideMail's internal packages, so it can only be built
# from this repository. The release workflow runs this script and attaches the
# result to the TideMail release; the plugins repository's catalog entry then
# points at those assets (see docs/plugins/distribution.md).
#
# Writes to OUT_DIR:
#   theme-studio-<version>-<os>-<arch>.tar.gz   flat: plugin.toml + the binary
#   SHA256SUMS-theme-studio                     hashes of the tarballs
#   theme-studio-catalog.json                   one catalog.json "plugins" entry
#
# <version> is the plugin's own version from plugin.toml, not TideMail's. The
# default targets are the Unix platforms custom themes support; Windows is not
# built (the theme store is Unix-only).
set -euo pipefail

repo="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
src="examples/plugins/theme-studio"
manifest="$repo/$src/plugin.toml"

usage() { sed -n '2,/^set -euo/p' "${BASH_SOURCE[0]}" | sed '$d' | sed 's/^# \{0,1\}//' >&2; exit 2; }

[ $# -ge 1 ] || usage
out="$1"; shift
base_url="https://github.com/allisonhere/tidemail/releases/download/UNRELEASED"
targets=()
while [ $# -gt 0 ]; do
  case "$1" in
    --base-url) base_url="${2:?--base-url needs a value}"; shift 2 ;;
    -h|--help) usage ;;
    *-*) targets+=("$1"); shift ;;
    *) usage ;;
  esac
done
[ ${#targets[@]} -gt 0 ] || targets=(linux-amd64 linux-arm64 darwin-amd64 darwin-arm64)
base_url="${base_url%/}"

# toml_value KEY reads a top-level `key = "value"` from the manifest.
toml_value() { awk -F'"' -v k="$1" '$0 ~ "^"k" *= *\"" { print $2; exit }' "$manifest"; }
id="$(toml_value id)"; name="$(toml_value name)"; version="$(toml_value version)"
description="$(toml_value description)"; command="$(toml_value command)"
if [[ ! "$id" =~ ^[a-z0-9][a-z0-9-]*$ ]] || [[ ! "$version" =~ ^[0-9]+\.[0-9]+\.[0-9]+$ ]] || [ -z "$command" ]; then
  echo "build-theme-studio: plugin.toml has an unusable id, version or command" >&2; exit 1
fi
# JSON strings are written by hand below; refuse anything that would need escaping.
for v in "$name" "$description"; do
  if [[ "$v" == *[\"\\]* ]] || [[ "$v" =~ [[:cntrl:]] ]]; then
    echo "build-theme-studio: plugin.toml name/description contain a quote, backslash or control character" >&2; exit 1
  fi
done

# permissions: every `key = true` under [permissions], exactly what the manifest
# asks for (the installer refuses a download whose manifest disagrees).
permissions="$(awk '
  /^\[/ { in_perm = ($0 == "[permissions]"); next }
  in_perm && $1 ~ /^[a-z_]+$/ && $2 == "=" && $3 == "true" { printf "%s\"%s\": true", sep, $1; sep = ", " }
' "$manifest")"

mkdir -p "$out"
out="$(cd "$out" && pwd)"
work="$(mktemp -d "${TMPDIR:-/tmp}/theme-studio.XXXXXX")"
trap 'rm -rf "$work"' EXIT

tar_flags=(--sort=name --owner=0 --group=0 --numeric-owner --mtime='UTC 1970-01-01')
if ! grep -q 'GNU tar' <<<"$(tar --version 2>/dev/null)"; then
  tar_flags=()   # BSD tar: no reproducible flags
fi

assets="" sums="$out/SHA256SUMS-$id"
: > "$sums"
for target in "${targets[@]}"; do
  goos="${target%%-*}"; goarch="${target#*-}"
  stage="$work/$target"
  mkdir -p "$stage"
  echo "building $id $version for $target"
  (cd "$repo" && CGO_ENABLED=0 GOOS="$goos" GOARCH="$goarch" go build -trimpath -ldflags="-s -w" -o "$stage/$command" "./$src")
  cp "$manifest" "$stage/plugin.toml"
  tarball="$id-$version-$target.tar.gz"
  # plugin.toml first, then the command: a flat archive, as the installer requires.
  tar "${tar_flags[@]}" -cf - -C "$stage" plugin.toml "$command" | gzip -n -9 > "$out/$tarball"
  hash="$(sha256sum "$out/$tarball" | cut -d' ' -f1)"
  echo "$hash  $tarball" >> "$sums"
  assets+="${assets:+,}"$'\n'"    \"$target\": {\"url\": \"$base_url/$tarball\", \"sha256\": \"$hash\"}"
done

cat > "$out/$id-catalog.json" <<EOF
{
  "id": "$id",
  "name": "$name",
  "description": "$description",
  "version": "$version",
  "api": 1,
  "homepage": "https://github.com/allisonhere/tidemail/tree/main/$src",
  "permissions": {$permissions},
  "assets": {$assets
  }
}
EOF
echo "wrote $out/$id-catalog.json and $(basename "$sums")"

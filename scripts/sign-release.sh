#!/usr/bin/env bash
#
# Signs a TideMail release and publishes it.
#
#   scripts/sign-release.sh vX.Y.Z    sign and publish
#   scripts/sign-release.sh --check   only check that this computer can sign
#
# ./deploy.sh runs both for you: the first as the "sign" step of a release, or
# from "Sign release" in its menu.
#
# Pushing a tag makes the release workflow build the archives into a draft that
# nobody else can see. This script only signs a draft: it downloads the draft
# and the workflow's SHA256SUMS artifact, checks every asset against that
# artifact, checks that install.sh and the icon match the tagged source, signs
# SHA256SUMS with the release key on this computer, uploads SHA256SUMS.sig, and
# publishes the release. TideMail's updater and install.sh refuse a release
# that is not signed. Published releases are not modified.
#
# The key is ~/.ssh/tidemail-release, or $TIDEMAIL_RELEASE_KEY. Its public half
# must be listed in internal/update/release_signers and in install.sh. It never
# goes to GitHub. Keep a backup: without it, every user has to reinstall by hand.
set -euo pipefail

REPO="allisonhere/tidemail"
ROOT="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
SIGNERS="$ROOT/internal/update/release_signers"
KEY="${TIDEMAIL_RELEASE_KEY:-$HOME/.ssh/tidemail-release}"

die() { echo "sign-release: $*" >&2; exit 1; }

check_immutable_releases() {
  local out
  if out=$(gh api "repos/$REPO/immutable-releases" --jq '.enabled // false' 2>&1); then
    [ "$out" = true ] || die "GitHub Immutable releases is not enabled for $REPO; enable it before signing"
    return 0
  fi
  case "$out" in
    *"HTTP 404"*|*"Not Found"*) die "GitHub Immutable releases is not enabled for $REPO, or the token cannot read repository administration; enable it before signing" ;;
    *) die "could not check GitHub Immutable releases for $REPO: $out" ;;
  esac
}

release_immutable_state() {
  local attempt out
  for attempt in 1 2 3; do
    if out=$(gh api "repos/$REPO/releases/tags/$TAG" --jq .immutable 2>&1); then
      case "$out" in
        true|false)
          if [ "$out" = true ] || [ "$attempt" -eq 3 ]; then
            printf '%s' "$out"
            return 0
          fi
          ;;
      esac
    fi
    if [ "$attempt" -lt 3 ]; then
      sleep "$attempt"
    fi
  done
  printf '%s' "$out" >&2
  return 1
}

TAG="${1:-}"
[[ $# -eq 1 && ($TAG = --check || $TAG =~ ^v[0-9]+\.[0-9]+\.[0-9]+$) ]] || die "usage: scripts/sign-release.sh vX.Y.Z | --check"
for tool in gh git ssh-keygen sha256sum; do
  command -v "$tool" >/dev/null 2>&1 || die "$tool is not installed"
done
[ -f "$KEY" ] || die "no release key at $KEY"

# The key must be one TideMail knows, or its users could not verify this.
public=$(ssh-keygen -y -P '' -f "$KEY" 2>/dev/null || cat "$KEY.pub") || die "can't read the public half of $KEY"
public=$(printf '%s\n' "$public" | cut -d ' ' -f 1,2)
grep -qF -- "$public" "$SIGNERS" || die "$KEY is not listed in internal/update/release_signers"
if [ "$TAG" = --check ]; then
  echo "The release key is ready."
  exit 0
fi

# What GitHub built must be the commit this checkout knows by that tag, built
# by the release workflow.
commit=$(git -C "$ROOT" rev-parse --verify --quiet "$TAG^{commit}") || die "no tag $TAG in this checkout"
remote=$(gh api "repos/$REPO/commits/$TAG" --jq .sha) || die "GitHub has no tag $TAG"
[ "$commit" = "$remote" ] || die "$TAG is $commit here but $remote on GitHub"
if ! run_match=$(gh run list --repo "$REPO" --workflow release.yml --commit "$commit" --branch "$TAG" --event push --status success --json databaseId,headBranch \
  --jq 'first(.[] | select(.headBranch == "'"$TAG"'") | "\(.databaseId) \(.headBranch)")'); then
  die "could not read release workflow runs for $TAG"
fi
run_id=${run_match%% *}
run_branch=${run_match#* }
[ -n "$run_id" ] && [ "$run_branch" = "$TAG" ] || die "the release workflow for $TAG has not finished"
check_immutable_releases

work=$(mktemp -d)
trap 'rm -rf "$work"' EXIT
draft=$(gh release view "$TAG" --repo "$REPO" --json isDraft --jq .isDraft) || die "there is no release $TAG yet"
[ "$draft" = true ] || die "release $TAG is already published; sign-release only signs a draft release"
gh release download "$TAG" --repo "$REPO" --dir "$work" \
  --pattern SHA256SUMS --pattern 'tidemail-*.tar.gz' --pattern 'tidemail-*.zip' \
  --pattern install.sh --pattern tidemail-icon.png
gh run download "$run_id" --repo "$REPO" --name release-SHA256SUMS --dir "$work/artifact"
artifact_sums=$(find "$work/artifact" -type f -name SHA256SUMS -print -quit)
[ -n "$artifact_sums" ] || die "the release workflow did not upload its SHA256SUMS artifact"

cd "$work"
required_sums=(
  tidemail-linux-x86_64.tar.gz
  tidemail-linux-aarch64.tar.gz
  tidemail-darwin-x86_64.tar.gz
  tidemail-darwin-aarch64.tar.gz
  tidemail-windows-x86_64.zip
  tidemail-windows-aarch64.zip
  install.sh
  tidemail-icon.png
)
for name in "${required_sums[@]}"; do
  count=$(awk -v want="$name" '{ n=$2; sub(/^\*/, "", n); if (n == want) c++ } END { print c+0 }' SHA256SUMS)
  [ "$count" -eq 1 ] || die "SHA256SUMS must list $name exactly once (found $count)"
  hash=$(awk -v want="$name" '{ n=$2; sub(/^\*/, "", n); if (n == want) { print $1; exit } }' SHA256SUMS)
  [[ "$hash" =~ ^[0-9a-fA-F]{64}$ ]] || die "SHA256SUMS has a malformed checksum for $name"
done
awk -v expected="${required_sums[*]}" '
  BEGIN { n = split(expected, a, " "); for (i = 1; i <= n; i++) ok[a[i]] = 1 }
  {
    name = $2
    sub(/^\*/, "", name)
    if (NF != 2 || length($1) != 64 || $1 !~ /^[0-9a-fA-F]+$/ || !(name in ok)) exit 1
    if (++seen[name] > 1) exit 1
  }
  END { if (NR != n) exit 1 }
' SHA256SUMS || die "SHA256SUMS must contain only the expected release assets"

# The draft is writable; check the installer and icon against the reviewed tag
# and every asset against the workflow's SHA256SUMS artifact before the offline
# key signs anything.
git -C "$ROOT" show "$TAG:install.sh" > "$work/tag-install.sh" || die "tag $TAG has no install.sh"
cmp -s "$work/install.sh" "$work/tag-install.sh" || die "draft install.sh does not match the tagged source"
git -C "$ROOT" show "$TAG:images/tidemail-icon.png" > "$work/tag-tidemail-icon.png" || die "tag $TAG has no images/tidemail-icon.png"
cmp -s "$work/tidemail-icon.png" "$work/tag-tidemail-icon.png" || die "draft tidemail-icon.png does not match the tagged source"
cmp -s "$work/SHA256SUMS" "$artifact_sums" || die "draft SHA256SUMS does not match the release workflow artifact"
sha256sum --check --strict SHA256SUMS || die "the downloads do not match SHA256SUMS"

namespace="tidemail-release-$TAG"
ssh-keygen -Y sign -f "$KEY" -n "$namespace" SHA256SUMS
sed -n 's/^ssh-/tidemail ssh-/p' "$SIGNERS" >allowed
ssh-keygen -Y verify -f allowed -I tidemail -n "$namespace" -s SHA256SUMS.sig <SHA256SUMS || die "the new signature does not verify"

gh release upload "$TAG" SHA256SUMS.sig --repo "$REPO" --clobber
if [ "$draft" = true ]; then
  check_immutable_releases
  gh release edit "$TAG" --repo "$REPO" --draft=false --latest
  immutable=$(release_immutable_state) || die "could not read immutable status for release $TAG"
  [ "$immutable" = true ] || die "release $TAG is not immutable; enable GitHub Immutable releases before publishing"
  if ! published_commit=$(gh api "repos/$REPO/commits/$TAG" --jq .sha 2>&1); then
    die "could not verify published tag $TAG: $published_commit"
  fi
  [ "$published_commit" = "$commit" ] || die "published tag $TAG no longer points at $commit"
  published="$work/published"
  mkdir -p "$published"
  gh release download "$TAG" --repo "$REPO" --dir "$published" \
    --pattern SHA256SUMS --pattern 'tidemail-*.tar.gz' --pattern 'tidemail-*.zip' \
    --pattern install.sh --pattern tidemail-icon.png --pattern SHA256SUMS.sig \
    || die "could not download published release assets"
  for name in "${required_sums[@]}" SHA256SUMS SHA256SUMS.sig; do
    [ -f "$published/$name" ] || die "published release is missing $name"
    cmp -s "$work/$name" "$published/$name" || die "published release asset $name does not match the verified draft"
  done
  echo "Signed and published $TAG."
fi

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
# nobody else can see. This script downloads that draft, checks it, signs its
# SHA256SUMS with the release key on this computer, uploads SHA256SUMS.sig, and
# publishes the release. TideMail's updater and install.sh refuse a release that
# is not signed. It can also add a signature to a release already published.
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
built=$(gh run list --repo "$REPO" --workflow release.yml --commit "$commit" --status success --json headSha --jq length)
[ "$built" -gt 0 ] || die "the release workflow has not finished for $TAG"

work=$(mktemp -d)
trap 'rm -rf "$work"' EXIT
draft=$(gh release view "$TAG" --repo "$REPO" --json isDraft --jq .isDraft) || die "there is no release $TAG yet"
gh release download "$TAG" --repo "$REPO" --dir "$work" \
  --pattern SHA256SUMS --pattern 'tidemail-*.tar.gz' --pattern 'tidemail-*.zip' \
  --pattern install.sh --pattern tidemail-icon.png

cd "$work"
sha256sum --check --strict SHA256SUMS || die "the downloads do not match SHA256SUMS"
for name in tidemail-linux-x86_64.tar.gz tidemail-linux-aarch64.tar.gz tidemail-darwin-x86_64.tar.gz tidemail-darwin-aarch64.tar.gz tidemail-windows-x86_64.zip tidemail-windows-aarch64.zip install.sh tidemail-icon.png; do
  grep -qF -- "  $name" SHA256SUMS || die "SHA256SUMS does not list $name"
done
# The installer people are told to run must be the one in this tag.
git -C "$ROOT" show "$TAG:install.sh" | cmp -s - install.sh || die "the release's install.sh is not the one in $TAG"

namespace="tidemail-release-$TAG"
ssh-keygen -Y sign -f "$KEY" -n "$namespace" SHA256SUMS
sed -n 's/^ssh-/tidemail ssh-/p' "$SIGNERS" >allowed
ssh-keygen -Y verify -f allowed -I tidemail -n "$namespace" -s SHA256SUMS.sig <SHA256SUMS || die "the new signature does not verify"

gh release upload "$TAG" SHA256SUMS.sig --repo "$REPO" --clobber
if [ "$draft" = true ]; then
  gh release edit "$TAG" --repo "$REPO" --draft=false --latest
  echo "Signed and published $TAG."
else
  echo "Signed $TAG, which was already published."
fi

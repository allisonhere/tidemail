#!/bin/sh
set -e

REPO="allisonhere/tidemail"
BINARY="tidemail"
# Someone who picks the folder may want a second copy, so the others stay.
KEEP_OTHERS="${INSTALL_DIR:-}"
if [ -z "${INSTALL_DIR:-}" ]; then
  if [ -z "${HOME:-}" ]; then
    INSTALL_DIR=""
  else
    INSTALL_DIR="${HOME}/.local/bin"
  fi
fi

# Colors
RED='\033[0;31m'
GREEN='\033[0;32m'
CYAN='\033[0;36m'
YELLOW='\033[0;33m'
BOLD='\033[1m'
DIM='\033[2m'
NC='\033[0m'

info()    { printf "  ${CYAN}→${NC} %s\n" "$1"; }
success() { printf "  ${GREEN}✓${NC} %s\n" "$1"; }
warn()    { printf "  ${DIM}!${NC} %s\n" "$1"; }
notice()  { printf "  ${YELLOW}${BOLD}! %s${NC}\n" "$1"; }
error()   { printf "  ${RED}✗${NC} %b\n" "$1" >&2; exit 1; }

quote_path() {
  printf "'%s'" "$(printf "%s" "$1" | sed "s/'/'\\\\''/g")"
}

# Delete a path we can't unlink ourselves, escalating with sudo. sudo reads
# its prompt straight from the terminal, so this works even when the script
# is piped into sh. Returns non-zero if the file is still there afterward.
sudo_rm() {
  command -v sudo >/dev/null 2>&1 || return 1
  # TIDEMAIL_INSTALL_TTY is a test seam; production uses the terminal device.
  sudo_tty="${TIDEMAIL_INSTALL_TTY:-/dev/tty}"
  { : <"$sudo_tty"; } 2>/dev/null || return 1
  info "Removing $1 (needs sudo)"
  { sudo rm -f -- "$1"; } <"$sudo_tty" >"$sudo_tty" 2>&1 || true
  [ ! -e "$1" ]
}

# Download $2 to the file $1, over HTTPS only, redirects included.
fetch() { curl --proto '=https' --tlsv1.2 -fsSL -o "$1" "$2"; }

# Print the SHA-256 of a file with whichever tool this system has.
sha256_of() {
  if command -v sha256sum >/dev/null 2>&1; then
    sha256sum "$1" | cut -d ' ' -f 1
  elif command -v shasum >/dev/null 2>&1; then
    shasum -a 256 "$1" | cut -d ' ' -f 1
  elif command -v openssl >/dev/null 2>&1; then
    openssl dgst -sha256 -r "$1" | cut -d ' ' -f 1
  fi
}

# The public keys releases are signed with, one per line; the same ones as in
# internal/update/release_signers.
RELEASE_SIGNERS="ssh-ed25519 AAAAC3NzaC1lZDI1NTE5AAAAINDIjWpU/FUiA7kmGQuOZJefP0bzidB6YislMuwZVM62"

# Check SHA256SUMS against its signature for the release $1. Returns 2 when this
# system has no OpenSSH that can check signatures (8.0 or newer).
verify_signature() {
  command -v ssh-keygen >/dev/null 2>&1 || return 2
  case "$(ssh-keygen -Y verify 2>&1 || true)" in
    *"llegal option"* | *"nknown option"* | *"nrecognized option"*) return 2 ;;
  esac
  printf '%s\n' "$RELEASE_SIGNERS" | sed -n 's/^ssh-/tidemail ssh-/p' > "${TMP}/signers"
  ssh-keygen -Y verify -f "${TMP}/signers" -I tidemail -n "tidemail-release-$1" \
    -s "${TMP}/SHA256SUMS.sig" < "${TMP}/SHA256SUMS" >/dev/null 2>&1 || return 1
}

# Detect OS
case "$(uname -s)" in
  Linux*)  OS="linux" ;;
  Darwin*) OS="darwin" ;;
  *)       error "Unsupported OS: $(uname -s)" ;;
esac

# Detect architecture
case "$(uname -m)" in
  x86_64|amd64)   ARCH="x86_64" ;;
  aarch64|arm64)  ARCH="aarch64" ;;
  *)              error "Unsupported architecture: $(uname -m)" ;;
esac

ASSET="${BINARY}-${OS}-${ARCH}"

printf "\n  ${BOLD}TideMail Installer${NC}\n"
printf "  ${DIM}──────────────────────────────${NC}\n"
info "Platform: ${OS}/${ARCH}"

# ── Download ──────────────────────────────────────────────────────────────
# GitHub redirects /releases/latest to the newest version's page — no API call
# needed, so no rate limiting and no fragile grep/sed parsing of the releases
# JSON. The version is also what the signature is checked against.
TAG=$(curl --proto '=https' --tlsv1.2 -fsSLI -o /dev/null -w '%{url_effective}' "https://github.com/${REPO}/releases/latest") || TAG=""
TAG="${TAG##*/}"
case "$TAG" in
  v[0-9]*) ;;
  *) error "Could not find the latest release. Check your connection, or see: https://github.com/${REPO}/releases" ;;
esac
RELEASE_URL="https://github.com/${REPO}/releases/download/${TAG}"
URL="${RELEASE_URL}/${ASSET}.tar.gz"
TMP=$(mktemp -d)
INSTALL_TMP=""
cleanup() {
  rm -rf "$TMP"
  if [ -n "$INSTALL_TMP" ]; then
    rm -f "$INSTALL_TMP"
  fi
}
trap cleanup EXIT
trap 'cleanup; exit 130' INT
trap 'cleanup; exit 143' TERM

info "Downloading ${TAG}..."
if ! fetch "${TMP}/${ASSET}.tar.gz" "$URL"; then
  rm -rf "$TMP"
  error "Download failed — no release asset at ${URL}\n         Check that a release exists: https://github.com/${REPO}/releases"
fi

# Verify we got a real gzip archive (not an HTML error page from a redirect).
if ! gzip -t "${TMP}/${ASSET}.tar.gz" 2>/dev/null; then
  rm -rf "$TMP"
  error "Downloaded file is not a valid archive. The latest release may be missing ${OS}/${ARCH} assets.\n         See: https://github.com/${REPO}/releases"
fi

# Check the archive against the release's published SHA-256, and that list
# against its signature, before anything in it is unpacked or run. Without a
# match, stop.
if ! fetch "${TMP}/SHA256SUMS" "${RELEASE_URL}/SHA256SUMS"; then
  error "Could not download the release checksums, so the download can't be verified. Nothing was installed."
fi
SIGNATURE=0
if fetch "${TMP}/SHA256SUMS.sig" "${RELEASE_URL}/SHA256SUMS.sig" 2>/dev/null; then
  verify_signature "$TAG" || SIGNATURE=$?
else
  error "Release ${TAG} is not signed yet. Nothing was installed. Try again in a few minutes."
fi
case "$SIGNATURE" in
  0) success "Signature verified" ;;
  2) warn "Can't check the release signature without OpenSSH 8.0 or newer (ssh-keygen); checking the checksum only." ;;
  *) error "The release signature is not valid. Nothing was installed.\n         Please report this: https://github.com/${REPO}/security" ;;
esac
WANT=$(awk -v name="${ASSET}.tar.gz" '$2 == name || $2 == "*" name { print $1; exit }' "${TMP}/SHA256SUMS")
if [ -z "$WANT" ]; then
  error "The release lists no checksum for ${ASSET}.tar.gz. Nothing was installed."
fi
GOT=$(sha256_of "${TMP}/${ASSET}.tar.gz")
if [ -z "$GOT" ]; then
  error "Can't verify the download: install sha256sum, shasum or openssl and try again."
fi
if [ "$GOT" != "$WANT" ]; then
  error "The download does not match the release checksum. Nothing was installed.\n         A new release may have just been published; try again in a minute."
fi
success "Checksum verified"

# Read the icon digest before extracting the archive, so a file named
# SHA256SUMS inside the archive cannot replace the signed checksum list.
ICON_NAME="tidemail-icon.png"
ICON_WANT=$(awk -v name="$ICON_NAME" '$2 == name || $2 == "*" name { print $1; exit }' "${TMP}/SHA256SUMS")

# ── Extract ───────────────────────────────────────────────────────────────
info "Extracting..."
if ! tar -xzf "${TMP}/${ASSET}.tar.gz" -C "$TMP"; then
  rm -rf "$TMP"
  error "Failed to extract ${ASSET}.tar.gz — the archive may be corrupt."
fi

if [ ! -f "${TMP}/${ASSET}" ]; then
  contents=$(ls -A "$TMP" 2>/dev/null | tr '\n' ' ')
  error "Archive does not contain expected binary '${ASSET}'.\n         Found instead: ${contents}"
fi

chmod +x "${TMP}/${ASSET}"

# Verify the staged binary before touching any existing installation.
if ! "${TMP}/${ASSET}" --version >/dev/null 2>&1; then
  error "Downloaded binary failed its version check; existing installation left untouched."
fi

# ── Install ───────────────────────────────────────────────────────────────
if [ -z "$INSTALL_DIR" ]; then
  error "No install directory selected. Set INSTALL_DIR to a writable directory."
fi

if [ ! -d "$INSTALL_DIR" ]; then
  info "Creating ${INSTALL_DIR}"
  if ! mkdir -p "$INSTALL_DIR"; then
    error "Could not create ${INSTALL_DIR}. Set INSTALL_DIR to a writable directory."
  fi
fi

if [ ! -w "$INSTALL_DIR" ]; then
  error "${INSTALL_DIR} is not writable. Existing installation left untouched.\n         Try: INSTALL_DIR=\"\$HOME/.local/bin\" sh install.sh"
fi

INSTALL_TMP="${INSTALL_DIR}/.${BINARY}.tmp.$$"
info "Installing to ${INSTALL_DIR}/${BINARY}"
if ! install -m 0755 "${TMP}/${ASSET}" "$INSTALL_TMP"; then
  error "Could not stage binary in ${INSTALL_DIR}. Existing installation left untouched."
fi

if ! VERSION=$("$INSTALL_TMP" --version 2>/dev/null); then
  error "Staged binary failed its version check; existing installation left untouched."
fi

UPDATING=""
[ ! -e "${INSTALL_DIR}/${BINARY}" ] || UPDATING=1
mv -f "$INSTALL_TMP" "${INSTALL_DIR}/${BINARY}"
INSTALL_TMP=""

# ── Verify ────────────────────────────────────────────────────────────────
success "Installed ${VERSION} to ${INSTALL_DIR}/${BINARY}"
if [ -z "$UPDATING" ]; then
  notice "Using Gmail? Sign in with a Google App Password. Google sign-in is waiting for Google's approval."
fi

# ── Man page ──────────────────────────────────────────────────────────────
# The page is embedded in the binary, so it always matches this version. Best
# effort: a failure here never fails the install. man-db finds
# ~/.local/share/man from a ~/.local/bin entry on PATH.
if [ -n "${XDG_DATA_HOME:-}" ] || [ -n "${HOME:-}" ]; then
  MAN_DIR="${XDG_DATA_HOME:-${HOME}/.local/share}/man/man1"
  if mkdir -p "$MAN_DIR" 2>/dev/null \
    && "${INSTALL_DIR}/${BINARY}" man > "${TMP}/${BINARY}.1" 2>/dev/null \
    && [ -s "${TMP}/${BINARY}.1" ] \
    && install -m 0644 "${TMP}/${BINARY}.1" "${MAN_DIR}/${BINARY}.1" 2>/dev/null; then
    success "Installed the manual page: man ${BINARY}"
  else
    warn "Could not install the manual page; read it with: ${BINARY} man | man -l -"
  fi
fi

# ── Launcher entry (Linux) ────────────────────────────────────────────────
# Adds TideMail to the app launcher (Omarchy's Walker, GNOME, KDE, rofi...).
# Best effort: a failure here never fails the install. The entry runs the
# installed binary by absolute path in the user's default terminal.
if [ "$OS" = "linux" ] && { [ -n "${XDG_DATA_HOME:-}" ] || [ -n "${HOME:-}" ]; }; then
  DATA_DIR="${XDG_DATA_HOME:-${HOME}/.local/share}"
  ICON_URL="${RELEASE_URL}/${ICON_NAME}"
  APP_DIR="${DATA_DIR}/applications"
  ICON_DIR="${DATA_DIR}/icons"
  ICON_OK=""
  mkdir -p "$APP_DIR" "$ICON_DIR" 2>/dev/null || true
  if [ -n "$ICON_WANT" ] \
    && fetch "${TMP}/${ICON_NAME}" "$ICON_URL" 2>/dev/null \
    && [ -s "${TMP}/${ICON_NAME}" ] \
    && ICON_GOT=$(sha256_of "${TMP}/${ICON_NAME}") \
    && [ -n "$ICON_GOT" ] && [ "$ICON_GOT" = "$ICON_WANT" ] \
    && install -m 0644 "${TMP}/${ICON_NAME}" "${ICON_DIR}/${BINARY}.png" 2>/dev/null; then
    ICON_OK=1
  else
    warn "Could not verify the launcher icon; using the mail-unread icon."
  fi
  cat > "${TMP}/${BINARY}.desktop" <<DESKTOP
[Desktop Entry]
Type=Application
Name=TideMail
GenericName=Mail Client
Comment=Keyboard-first terminal email client
Exec="${INSTALL_DIR}/${BINARY}"
Icon=${ICON_OK:+${ICON_DIR}/${BINARY}.png}
Terminal=true
Categories=Network;Email;ConsoleOnly;
Keywords=mail;email;imap;smtp;inbox;terminal;
DESKTOP
  if [ -z "$ICON_OK" ]; then
    sed -i 's/^Icon=$/Icon=mail-unread/' "${TMP}/${BINARY}.desktop"
  fi
  if install -m 0644 "${TMP}/${BINARY}.desktop" "${APP_DIR}/${BINARY}.desktop" 2>/dev/null; then
    command -v update-desktop-database >/dev/null 2>&1 && update-desktop-database "$APP_DIR" >/dev/null 2>&1 || true
    success "Added TideMail to your app launcher"
  else
    warn "Could not add the launcher entry; see the App launcher section of docs/guide.md"
  fi
fi

# Resolve a directory to its canonical, symlink-free form so alternate
# spellings of the same directory on PATH ("..", symlinks, trailing slashes)
# are recognised as our install dir and never deleted as a "stale" copy.
canon_dir() { ( CDPATH='' cd -- "$1" 2>/dev/null && pwd -P ); }
INSTALL_DIR_CANON=$(canon_dir "$INSTALL_DIR") || INSTALL_DIR_CANON=""
[ -n "$INSTALL_DIR_CANON" ] || INSTALL_DIR_CANON="$INSTALL_DIR"

# Walk *every* directory on PATH — not just the ones before our install dir.
# Copies earlier on PATH would shadow the new build; copies later are already
# shadowed by it but are still removed so `which -a ${BINARY}` stays clean.
# With a folder the user chose, nothing is removed; the copies are only named.
SHADOWED=""
SHADOWED_CMD=""
FOUND_INSTALLED=""
PASSED_INSTALL_DIR=""
LATER_LEFT=""
OLD_IFS=$IFS
IFS=:
for dir in $PATH; do
  [ -n "$dir" ] || dir="."

  dir_canon=$(canon_dir "$dir") || dir_canon=""
  [ -n "$dir_canon" ] || dir_canon="$dir"
  if [ "$dir_canon" = "$INSTALL_DIR_CANON" ]; then
    FOUND_INSTALLED=1
    PASSED_INSTALL_DIR=1
    continue
  fi

  candidate="${dir}/${BINARY}"
  if [ ! -f "$candidate" ] || [ ! -x "$candidate" ]; then
    continue
  fi

  if [ -z "$KEEP_OTHERS" ] && { { [ -w "$dir" ] && rm -f "$candidate"; } || sudo_rm "$candidate"; }; then
    if [ -n "$PASSED_INSTALL_DIR" ]; then
      success "Removed shadowed ${candidate} that appeared later on PATH"
    else
      success "Removed stale ${candidate} that appeared earlier on PATH"
    fi
    continue
  fi

  # Still there — kept, no sudo, no terminal to prompt on, or the user declined.
  # A later copy is harmless (ours already wins); just note it. An earlier
  # copy still shadows us: print the command to finish the job and stop.
  if [ -n "$PASSED_INSTALL_DIR" ]; then
    LATER_LEFT="$candidate"
    continue
  fi
  SHADOWED="$candidate"
  SHADOWED_CMD="rm -f $(quote_path "$candidate")"
  [ -w "$dir" ] || SHADOWED_CMD="sudo ${SHADOWED_CMD}"
  break
done
IFS=$OLD_IFS

case ":$PATH:" in
  *":$INSTALL_DIR:"*) ;;
  *) warn "${INSTALL_DIR} is not on PATH; add it before running ${BINARY} by name." ;;
esac
if [ -n "$SHADOWED" ]; then
  warn "${SHADOWED} appears before ${INSTALL_DIR}/${BINARY} on PATH, so it may still run first."
  warn "Remove it with: ${SHADOWED_CMD}"
elif [ -n "$LATER_LEFT" ]; then
  warn "${LATER_LEFT} is still on PATH but shadowed by ${INSTALL_DIR}/${BINARY}; remove it at your leisure."
elif [ -z "$FOUND_INSTALLED" ]; then
  warn "${INSTALL_DIR}/${BINARY} is not before other ${BINARY} entries on PATH."
fi
printf "\n  Run ${BOLD}tidemail${NC} to get started.\n\n"

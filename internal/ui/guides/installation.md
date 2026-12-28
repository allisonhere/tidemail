# Installation

## Install a release

On Linux or macOS (amd64 or arm64), run:

```bash
curl -fsSL https://github.com/allisonhere/tidemail/releases/download/v1.16.0/install.sh | sh
```

Once release v1.16.0 is published, the `v1.16.0` URL points to an immutable
release asset. That version is the version of `install.sh`, not the TideMail
version it installs: the script
resolves the latest release, checks its signed `SHA256SUMS`, and installs that
release. The pinned URL stays the same across later TideMail releases and is
updated only when the installer script itself changes. GitHub Immutable releases
keep the pinned tag and asset from being changed. If you copied an older command
that fetched `install.sh` from the `main` branch on `raw.githubusercontent.com`,
replace it with the pinned command above; the old URL is mutable and is not
protected by immutable releases.

The installer writes to `~/.local/bin` by default, so it should not ask for a
system password. If an older `tidemail` earlier on `PATH` would still run first,
the installer removes it when possible or prints the exact cleanup command. If
you prefer another writable directory, set `INSTALL_DIR` before running it:

```bash
curl -fsSL https://github.com/allisonhere/tidemail/releases/download/v1.16.0/install.sh | INSTALL_DIR="$HOME/bin" sh
```

With a folder you choose, the installer leaves any other `tidemail` on your
`PATH` alone and tells you if one would still run first.

Every release is signed. The installer and TideMail's own updater check the
signature and the download's checksum first, and install nothing if either is
wrong. Checking the signature takes OpenSSH 8.0 or newer (`ssh-keygen`); without
it, the installer says so and checks only the checksum.

You can also download a binary from the
[latest release](https://github.com/allisonhere/tidemail/releases/latest).

## Homebrew

If you use [Homebrew](https://brew.sh), install TideMail with the following command:

```bash
brew install tidemail
```

## Nix

The repository is a flake. Run TideMail without installing it:

```bash
nix run github:allisonhere/tidemail
```

To install it, add the flake as an input and use
`inputs.tidemail.packages.${system}.default` (or apply
`inputs.tidemail.overlays.default` and use `pkgs.tidemail`) in
`environment.systemPackages` or `home.packages`. You can also run
`nix profile install github:allisonhere/tidemail`. The package includes the
man page, desktop entry, and icon, and adds `secret-tool`, `xdg-open`, and
`notify-send` to the end of TideMail's `PATH` on Linux. Update it through Nix
(`nix flake update`, or `nix profile upgrade`), not the in-app updater.

`nix develop` opens a shell with Go, gopls, golangci-lint, and delve for
working on TideMail.

## openSUSE

TideMail is in the openSUSE Tumbleweed repository:

```bash
sudo zypper install tidemail
```

The package includes the man page, desktop entry, and icon. Update it with
`sudo zypper update tidemail` (or a normal `zypper dup`), not the in-app
updater.

## Windows (experimental)

Download `tidemail-windows-x86_64.zip` (or `tidemail-windows-aarch64.zip` on
ARM) from the
[latest release](https://github.com/allisonhere/tidemail/releases/latest),
unzip it, and run `tidemail.exe` from Windows Terminal or PowerShell. In-app
updates are not available on Windows, so download new releases by hand. There
is no keychain support yet: passwords and tokens are stored in plain text in
`%USERPROFILE%\.config\tidemail\config.toml`.

## App launcher entry (optional)

The Arch Linux package (`tidemail-bin`) and the install script on Linux both
add a desktop entry and the TideMail icon, so TideMail appears in your app
launcher (including Omarchy's). The script writes them to
`~/.local/share/applications` and `~/.local/share/icons`. With a source build,
you can add them yourself from a checkout of the repository:

```bash
install -Dm644 images/tidemail-icon.png ~/.local/share/icons/tidemail.png
install -Dm644 packaging/linux/tidemail.desktop ~/.local/share/applications/tidemail.desktop
```

The entry runs `tidemail` in your default terminal, so `tidemail` must be on
your `PATH`.

If your launcher or installer asks for an icon URL instead (Omarchy's TUI
installer does), use the 1024×1024 PNG with a transparent background:
`https://github.com/allisonhere/tidemail/releases/download/v1.16.0/tidemail-icon.png`

## Man page

`man tidemail` shows the command-line reference. The installer puts the page in
`~/.local/share/man/man1`; the Arch package installs it system-wide. Anywhere
else, `tidemail man | man -l -` prints the page that matches the version you
are running.

## Build from source

```bash
git clone https://github.com/allisonhere/tidemail
cd tidemail
go build -o tidemail .
./tidemail
```

A copy you build yourself doesn't have a release version, so TideMail can't tell
whether it is out of date. **Check now** in Settings → Updates names the latest
release but doesn't offer to install it. To update, run `git pull` and build
again.

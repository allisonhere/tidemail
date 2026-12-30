# Distributing plugins: the official catalog

TideMail's **Settings → Plugins → `b` (browse available)** lists the plugins
published in the [tidemail-plugins](https://github.com/allisonhere/tidemail-plugins)
repository and installs, updates and removes them. This page describes what that
repository's release must contain and what TideMail does with it. If you write a
plugin for yourself, none of this is needed: copy it into the plugins directory
as described in [Plugin manifest (plugin.toml)](plugin-manifest.md).

## The release

Every release of the plugins repository carries these assets:

| Asset | What it is |
| --- | --- |
| `catalog.json` | the list of plugins, described below |
| `<id>-<version>-<os>-<arch>.tar.gz` | one tarball per plugin and platform |
| `catalog.json.sig` | the signature of `catalog.json`, described under [Signing](plugin-distribution.md#signing) |
| `SHA256SUMS` | the same hashes as `catalog.json`, for people |

TideMail reads `catalog.json` from
`https://github.com/allisonhere/tidemail-plugins/releases/latest/download/catalog.json`,
and only when the user opens the available-plugins view.

## `catalog.json`

```json
{
  "schema": 1,
  "plugins": [
    {
      "id": "smart",
      "name": "TideMail Smart (JEV)",
      "description": "Tag mail that needs a reply, is urgent or important",
      "version": "0.2.0",
      "api": 1,
      "homepage": "https://github.com/allisonhere/tidemail-plugins/tree/main/plugins/smart",
      "permissions": {"message_metadata": true, "network": true, "annotations": true},
      "assets": {
        "linux-amd64": {"url": "https://github.com/…/smart-0.2.0-linux-amd64.tar.gz", "sha256": "<64 hex digits>"},
        "darwin-arm64": {"url": "…", "sha256": "…"}
      }
    }
  ]
}
```

- `schema` is `1`. A TideMail that doesn't understand the schema says so and
  shows nothing.
- `id`, `version` and `permissions` repeat the plugin's `plugin.toml`. The
  version is `MAJOR.MINOR.PATCH`; an update is offered when it is newer than the
  installed plugin's.
- `api` must be `1`; entries for other plugin APIs are skipped.
- `assets` is keyed by `<GOOS>-<GOARCH>`. A plugin with no entry for the
  user's platform is listed as not available there.
- Names and descriptions are plain text; control characters are rejected.

## Signing

The plugins repository's release workflow builds a draft. The maintainer then
runs that repository's `scripts/sign-release.sh vX.Y.Z` on their own computer. It
checks the draft against what the workflow built, signs `catalog.json` with
TideMail's release key (`ssh-keygen -Y sign`, namespace
`tidemail-plugin-catalog`), uploads `catalog.json.sig`, and publishes. TideMail
accepts the same public keys as for its own updates. There is no way to turn the
check off, and a release without a valid signature leaves every TideMail unable to
list or install plugins.

## The tarball

A flat set of regular files: `plugin.toml`, the executable the manifest names as
`command`, and optionally a README or licence. No directories, symlinks, hidden
files, or more than 16 files. The manifest inside must agree with the catalog on
`id`, `version`, `api` and every permission.

## Plugins built from the TideMail repository

A catalog entry's download URLs may point at any GitHub release, not only the
plugins repository's. **Theme Studio** relies on this: it imports TideMail's
internal packages, so it can only be built from this repository. A TideMail
release therefore carries its tarballs, built by
[`scripts/build-theme-studio.sh`](https://github.com/allisonhere/tidemail/blob/main/scripts/build-theme-studio.sh) in the
release workflow:

| Asset | What it is |
| --- | --- |
| `theme-studio-<version>-<os>-<arch>.tar.gz` | flat: `plugin.toml` and `tidemail-plugin-theme-studio`, for linux and darwin on amd64 and arm64 |
| `SHA256SUMS-theme-studio` | the tarballs' hashes (separate from the app's `SHA256SUMS`, which the updater reads) |
| `theme-studio-catalog.json` | the plugin's entry for `catalog.json`: id, version, permissions and the asset URLs and hashes |

`<version>` is the plugin's own version from its `plugin.toml`, not TideMail's.
The plugins repository's release adds `theme-studio-catalog.json` to its
`catalog.json`; nothing else is needed there. A test
(`internal/plugincatalog/theme_studio_test.go`) builds the tarball and runs it
through the real catalog parser and installer. There is no Windows build, because
custom themes are Unix-only.

Publish the catalog entry only after the TideMail release that contains
`ui.screen` support is out: the catalog has no minimum-version field, and older
TideMails reject the plugin's manifest.

## What TideMail does

1. Fetches the catalog and its signature (HTTPS, GitHub hosts only; the catalog
   is at most 1 MiB), checks the signature, and validates every entry. A missing
   or wrong signature stops here.
2. On install or update, asks the user first, showing the permissions.
3. Downloads the tarball (GitHub hosts only, including redirects; at most 64
   MiB), and requires its SHA-256 to equal the catalog's.
4. Unpacks it into a hidden staging directory inside the plugins directory,
   makes only the manifest's `command` (and, for a `ui.terminal` plugin, its
   `terminal_command`) executable, and validates the manifest exactly as at
   startup.
5. Checks the manifest against the catalog entry (`id`, `version`, `api`,
   permissions). Any difference stops the install.
6. Moves the staged directory into place. When updating, the old directory is
   moved aside first and put back if the move fails.
7. Reloads the plugin list. **The plugin is never run during any of this.**

Removing a plugin deletes its directory. Its settings (kept in TideMail's
config) and the annotations it stored (kept in the database) stay, as they do
when you delete a plugin by hand.

## Trust

The signing key is kept away from GitHub, and the signed catalog fixes every
tarball's SHA-256, so someone who controls the plugins repository can't offer a
changed plugin. They could still serve an older signed catalog; TideMail only
offers an update that is newer than the installed version, but a new install
would get the older one. The signature says the maintainer published these files,
not that a plugin is free of mistakes. Plugins are ordinary programs that run with the user's privileges
([Plugin security and trust](plugin-security.md)); the confirm step says so and lists what the plugin
asks for.

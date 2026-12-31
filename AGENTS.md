# Contributor guidance

## Keep 1.x feature-frozen

Check the current branch and working tree before editing. Use `main` for 1.x
bug fixes, security, performance, compatibility, documentation, release work
and refinements to existing behavior. Keep new capabilities out of 1.x.
Separate fixes from feature work so fixes can ship independently.

## Preserve the installed binary for update testing

Do not update, replace, or reinstall the user's installed TideMail binary unless
they explicitly request it. They keep an older installed version to test the
update flow. Build and test repository changes using a separate output path;
release work does not authorize updating the installed binary.

## Releases are signed by the maintainer

Pushing a `vX.Y.Z` tag builds a **draft** release. The maintainer then signs it
in their own terminal, with **Sign release** in `./deploy.sh` or with
`scripts/sign-release.sh vX.Y.Z`. That asks for the passphrase of the release
key, signs `SHA256SUMS`, and publishes the release. A full **Release** in
`./deploy.sh` includes this step.
**Sign release** also signs a waiting draft of the plugins repository, whose
`catalog.json` TideMail refuses without a signature. That draft comes from a tag
pushed in `../tidemail-plugins`; `deploy.sh` never creates it.
Publish the AUR package, wiki and manual only after that. Never publish the draft
another way: the updater and `install.sh` refuse a release that is not signed.
Never read, copy or ask for the private key (`~/.ssh/tidemail-release`).

The public keys are in `internal/update/release_signers` and `install.sh`; a test
keeps them equal. A third copy is on the help site, outside GitHub, at
`help/public/release-signers` in the tidesite repo
(`https://mylivelab.com/tide/tidemail/help/release-signers`), for people who
check the installer before running it; the installation guide prints its
fingerprint. To replace a key, first ship a release that lists both, and update
that copy and the fingerprint with it.

`install.sh` and the launcher icon ship as release assets listed in the signed
`SHA256SUMS`. The documented install command is pinned to one release's
`install.sh`, which installs the latest TideMail. Change the pinned version only
when `install.sh` itself changes, in every copy of the docs and in
`install_release_trust_test.go`. Never point docs, the installer or the updater at
files on `main`; a test fails if they do.

GitHub's Immutable releases setting must stay on: it is what keeps the pinned
installer from being replaced. `sign-release.sh` signs only drafts and refuses to
run while the setting is off. A published release can't be changed or signed
later, so a mistake in one needs a new version.

## Keep documentation current

When changing user-facing TideMail behavior, update the relevant help text and
documentation in the same change. This includes keyboard shortcuts, settings,
commands and flags, account/authentication flows, search behavior, and layout
or status-line changes.

TideMail's documentation lives in this repository under `docs/`, with the
primary user guide at `docs/guide.md`. Keep `README.md`, `STATUS.md`, the
in-app help, and `keybindings.csv` consistent when the same behavior is
described there. If no documentation change is needed, briefly note why in the
change summary.

### Keep every copy of the guides in step

The same task guides appear in three more places, and all of them must change
with the behavior they describe:

1. **The wiki** (`https://github.com/allisonhere/tidemail.wiki.git`, usually
   checked out at `../tidemail.wiki`) is the source. Pull it before editing,
   then edit the page there.
2. **The offline guides** in Help (`?`, then `g`) live in
   `internal/ui/guides/` and are built into the app. Refresh them from the wiki
   with `python3 scripts/import-guides.py ../tidemail.wiki`; never edit them by
   hand only. A clean import changes nothing but your edits.
3. **The online manual** (`https://mylivelab.com/tide/tidemail/help/`) is built
   from `help/guides/` in the tidesite repo (`~/Projects/web/mine/tidesite`).
   Copy the guides there with
   `rsync -a --delete internal/ui/guides/ ../web/mine/tidesite/help/guides/`,
   and the screenshots with
   `rsync -a --delete ../tidemail.wiki/images/ ../web/mine/tidesite/help/public/images/`,
   then check that `npm run build --prefix help` succeeds there.

Commit the app's `internal/ui/guides/` with the change itself. Commit the wiki
and tidesite copies at the same time, but push the wiki and publish the online
manual when the release ships, so they never describe behavior users don't
have yet. Before a release, check that `internal/ui/guides/` and tidesite's
`help/guides/` are identical, and that the wiki has no unpushed commits.

# Contributor guidance

## Preserve the installed binary for update testing

Do not update, replace, or reinstall the user's installed TideMail binary unless
they explicitly request it. They keep an older installed version to test the
update flow. Build and test repository changes using a separate output path;
release work does not authorize updating the installed binary.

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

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

## Native integration compatibility contract

Treat existing keys, pointer interactions, layout, resizing, navigation, menus, editors, rendering, themes, notifications, search, plugins, settings, CLI, accounts, and startup/shutdown performance as protected. With integration disabled, or no companion configured or available, preserve the original experience. Get documented owner approval before intentionally changing an existing workflow or binding. Keep optional panels off by default and all new capabilities explicitly enabled.

The requesting application owns its native presentation, focus, and errors. The service application owns validation, private data, and persistence. Use TideWire discovery, permissions, and contracts. Integrations are bundled capabilities and do not replace plugin priority or introduce foreign app UI. Use isolated fixture profiles and regression baselines. Update TideDev’s build, service, test, walkthrough, and diagnostic information in every ecosystem phase.

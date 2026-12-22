#!/bin/sh
# Classify changed paths for workflow jobs. Patterns live in the workflow env
# block so related jobs cannot drift into different definitions of a class.
set -eu

if [ "${G_EVENT_NAME:-}" = "pull_request" ]; then
    BASE="${G_PR_BASE:-}"
    HEAD="${G_PR_HEAD:-}"
else
    BASE="${G_BEFORE:-}"
    HEAD="${G_SHA:-}"
fi
if [ -z "$BASE" ] || [ "$BASE" = "0000000000000000000000000000000000000000" ] ||
    ! git cat-file -e "$BASE^{commit}" 2>/dev/null; then
    BASE=$(git rev-parse HEAD~1 2>/dev/null || echo "$HEAD")
fi
echo "Checking diff between $BASE and $HEAD" >&2
DIFF=$(git diff --name-only "$BASE" "$HEAD")

check_diff() {
    if printf '%s\n' "$DIFF" | grep -qE "$1"; then
        echo "true"
    else
        echo "false"
    fi
}

for name in "$@"; do
    case "$name" in
        keychain) pattern="$CHANGE_KEYCHAIN" ;;
        workflows) pattern="$CHANGE_WORKFLOWS" ;;
        go) pattern="$CHANGE_GO" ;;
        shell_workflow) pattern="$CHANGE_SHELL_WORKFLOW" ;;
        *)
            echo "change-classes: unknown class '$name'" >&2
            exit 2
            ;;
    esac
    echo "$name=$(check_diff "$pattern")" >> "${GITHUB_OUTPUT:?GITHUB_OUTPUT is required}"
done

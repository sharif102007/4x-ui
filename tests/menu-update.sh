#!/usr/bin/env bash
# Regression test for upgrading a menu that Bash still has open.
set -euo pipefail
cd "$(dirname "$0")/.."
work=$(mktemp -d)
trap 'rm -rf "$work"' EXIT
for script in *.sh; do bash -n "$script"; done
for script in install.sh update.sh x-ui.sh upgrade-local.sh; do
    # Only load the standalone file replacement function. No service access.
    unset -f replace_menu_file || :
    sed -n '/^replace_menu_file() {$/,/^}$/p' "$script" > "$work/function"
    source "$work/function"
    declare -F replace_menu_file >/dev/null
    printf 'if true; then\n    echo old\nfi\n' > "$work/cli"
    printf 'if true; then\n    echo latest\nfi\n' > "$work/new"
    printf 'fi\n' > "$work/bad"
    exec 8< "$work/cli"
    replace_menu_file "$work/new" "$work/cli"
    [[ $(bash <&8) == old && $(bash "$work/cli") == latest && -x "$work/cli" ]]
    exec 8<&-
    if replace_menu_file "$work/bad" "$work/cli" 2>/dev/null; then exit 1; fi
    cmp "$work/new" "$work/cli"
    echo "$script passed"
done

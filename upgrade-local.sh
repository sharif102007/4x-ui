#!/usr/bin/env bash
# Run from the extracted Linux release on a standard 4x-ui v1.2.0, v1.2.1, v1.2.2, v1.2.3 or v1.2.4 systemd host.
set -euo pipefail
umask 077
die() { printf '%s\n' "$*" >&2; exit 1; }
[[ $EUID == 0 ]] || die 'Run this update as root.'
[[ $(uname -m) == x86_64 ]] || die 'This local release requires Linux x86_64.'
src=$(cd -- "$(dirname -- "$0")" && pwd -P)/x-ui
app=/usr/local/x-ui/x-ui
db=/etc/x-ui
unit=x-ui.service
menu=/usr/bin/x-ui
bundled=/usr/local/x-ui/x-ui.sh
new_menu="$(dirname -- "$src")/x-ui.sh"
[[ -f "$new_menu" && -f "$menu" && ! -L "$menu" && -f "$bundled" && ! -L "$bundled" ]] || die 'Expected standard CLI files.'
bash -n "$new_menu"
# A running Bash menu still reads its open file after a command returns.
# Publish a checked copy by same-directory rename, never by overwriting it.
replace_menu_file() {
    local src="$1" target="$2" staged
    [[ -s "$src" && -f "$src" && ! -L "$src" && ! -d "$target" ]] || return 1
    staged=$(mktemp "${target}.new.XXXXXXXX") || return 1
    if cat "$src" > "$staged" && bash -n "$staged" && chmod 0755 "$staged" &&
        mv -f "$staged" "$target"; then
        return 0
    fi
    rm -f "$staged"
    return 1
}

require_service() { timeout -k 3 22 systemctl "$@"; }
[[ -x "$src" && -f "$app" && ! -L "$app" && -s "$db/x-ui.db" ]] || die 'Expected a separate extracted release and standard installation.'
[[ ! "$src" -ef "$app" ]] || die 'Extract the release into a separate temporary directory.'
require_service is-active --quiet "$unit" || die 'The existing panel must be running.'
pid=$(require_service show "$unit" -p MainPID --value)
[[ "$pid" =~ ^[1-9][0-9]*$ && "/proc/$pid/exe" -ef "$app" ]] || die 'Unexpected running executable.'
folder=$(tr '\0' '\n' <"/proc/$pid/environ" | sed -n 's/^XUI_DB_FOLDER=//p')
[[ -z "$folder" || "$folder" -ef "$db" ]] || die 'Custom database directory detected. Use a manual upgrade.'
[[ $("$src" -v) == 1.2.5 ]] || die 'Expected release 1.2.5.'
previous=$("$app" -v)
[[ "$previous" == 1.2.0 || "$previous" == 1.2.1 || "$previous" == 1.2.2 || "$previous" == 1.2.3 || "$previous" == 1.2.4 ]] || die "Expected v1.2.0, v1.2.1, v1.2.2, v1.2.3 or v1.2.4, found $previous. No files changed."
backup=$(mktemp -d /root/4x-ui-before-1.2.5.XXXXXXXX)
echo "Keeping backup in $backup"
cp -p -- "$app" "$backup/x-ui"
cp -p -- "$menu" "$backup/menu"
cp -p -- "$bundled" "$backup/x-ui.sh"
stage=$(mktemp /usr/local/x-ui/.panel-update.XXXXXXXX)
changed=0
stopped=0
cleanup() {
    if (( changed )); then
        echo "Restoring previous executable and menu from $backup"
        install -m 0755 -- "$backup/x-ui" "$stage" && mv -f -- "$stage" "$app" || echo "Restore $backup/x-ui manually" >&2
        replace_menu_file "$backup/menu" "$menu" || echo "Restore $menu manually" >&2
        replace_menu_file "$backup/x-ui.sh" "$bundled" || echo "Restore $bundled manually" >&2
    fi
    rm -f -- "$stage"
    if (( stopped )); then require_service start "$unit" || echo 'Check x-ui.service manually.' >&2; fi
}
trap cleanup EXIT
trap 'exit 1' HUP INT TERM
install -m 0755 -- "$src" "$stage"
echo "Stopping x-ui and backing up the database..."
stopped=1
require_service stop "$unit"
cp -a -- "$db" "$backup/etc-x-ui"
changed=1
replace_menu_file "$new_menu" "$menu"
replace_menu_file "$new_menu" "$bundled"
echo "Starting v1.2.5 and checking service status..."
mv -f -- "$stage" "$app"
if require_service start "$unit" && sleep 5 && require_service is-active --quiet "$unit"; then
    changed=0
    stopped=0
    echo "Panel v1.2.5 is running. Reload your panel and check Xray and SSH."
else
    echo 'Panel startup failed. Restoring the old executable. The database backup is kept separately.' >&2
    require_service stop "$unit"
    exit 1
fi

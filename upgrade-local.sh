#!/usr/bin/env bash
# Run from the extracted Linux release on a standard 4x-ui v1.2.0 systemd host.
set -euo pipefail
umask 077
die() { printf '%s\n' "$*" >&2; exit 1; }
[[ $EUID == 0 ]] || die 'Run this update as root.'
[[ $(uname -m) == x86_64 ]] || die 'This local release requires Linux x86_64.'
src=$(cd -- "$(dirname -- "$0")" && pwd -P)/x-ui
app=/usr/local/x-ui/x-ui
db=/etc/x-ui
unit=x-ui.service
[[ -x "$src" && -f "$app" && ! -L "$app" && -s "$db/x-ui.db" ]] || die 'Expected a separate extracted release and standard installation.'
[[ ! "$src" -ef "$app" ]] || die 'Extract the release into a separate temporary directory.'
systemctl is-active --quiet "$unit" || die 'The existing panel must be running.'
pid=$(systemctl show "$unit" -p MainPID --value)
[[ "$pid" =~ ^[1-9][0-9]*$ && "/proc/$pid/exe" -ef "$app" ]] || die 'Unexpected running executable.'
folder=$(tr '\0' '\n' <"/proc/$pid/environ" | sed -n 's/^XUI_DB_FOLDER=//p')
[[ -z "$folder" || "$folder" -ef "$db" ]] || die 'Custom database directory detected. Use a manual upgrade.'
[[ $("$src" -v) == 1.2.1 ]] || die 'Expected release 1.2.1.'
previous=$("$app" -v)
[[ "$previous" == 1.2.0 ]] || die "Expected v1.2.0, found $previous. No files changed."
backup=$(mktemp -d /root/4x-ui-before-1.2.1.XXXXXXXX)
echo "Keeping backup in $backup"
cp -p -- "$app" "$backup/x-ui"
stage=$(mktemp /usr/local/x-ui/.panel-update.XXXXXXXX)
stopped=0
cleanup() {
    rm -f -- "$stage"
    if (( stopped )); then systemctl start "$unit" || echo 'Check x-ui.service manually.' >&2; fi
}
trap cleanup EXIT
trap 'exit 1' HUP INT TERM
install -m 0755 -- "$src" "$stage"
systemctl stop "$unit"
stopped=1
cp -a -- "$db" "$backup/etc-x-ui"
mv -f -- "$stage" "$app"
if systemctl start "$unit" && sleep 5 && systemctl is-active --quiet "$unit"; then
    stopped=0
    echo "Panel v1.2.1 is running. Reload your panel and check Xray and SSH."
else
    echo 'Panel startup failed. Restoring the old executable. The database backup is kept separately.' >&2
    systemctl stop "$unit"
    install -m 0755 -- "$backup/x-ui" "$stage"
    mv -f -- "$stage" "$app"
    exit 1
fi

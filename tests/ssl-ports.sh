#!/usr/bin/env bash
# No certificate, service or network access is needed.
set -euo pipefail
cd "$(dirname "$0")/.."
for script in install.sh update.sh x-ui.sh; do
    for tool in ss netstat; do
        (
            unset -f is_port_in_use || :
            source <(sed -n '/^is_port_in_use() {$/,/^}$/p' "$script")
            declare -F is_port_in_use >/dev/null
            netstat() {
                printf '%s\n' 'tcp 0 0 127.0.0.1:8080 0.0.0.0:* LISTEN' 'tcp6 0 0 :::443 :::* LISTEN'
            }
            if [[ $tool == ss ]]; then
                ss() {
                    printf '%s\n' 'LISTEN 0 128 127.0.0.1:8080 0.0.0.0:*' 'LISTEN 0 128 [::]:443 [::]:*'
                }
            fi
            PATH=/no/bin
            awk() { /usr/bin/awk "$@"; }
            is_port_in_use 08080
            is_port_in_use 443
            if is_port_in_use 80; then exit 1; fi
            echo "$script ($tool) passed"
        )
    done
done

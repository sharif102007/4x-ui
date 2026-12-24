# 4x-ui v1.2.1

This Linux update keeps the x-ui command, existing installation paths, English UI and Go module. The source includes tests for WAL backups, database connection settings, shared and independent traffic, reset eligibility, Shadowsocks renewal, SSH accounting, subscription output and concurrent logging.

## SSH Manager

- Copy takes the full HOST:PORT@USER:PASS string from the client model. Copy all includes only enabled inbounds for the selected user, one per line. If both clipboard methods fail, the complete value opens for manual selection. The clipboard contains credentials.
- New expiry dates use midnight UTC on the selected date. Existing timestamps are preserved on unrelated edits. Legacy fractional UTC days are rounded up for chage while the panel keeps enforcing the original timestamp.
- The usage poller caches local account IDs and refreshes after account changes. It saves the previous counters before replacing rules and keeps the baseline on failed writes. Resetting one account leaves other baselines intact.

## Traffic and subscriptions

- With subscription sync enabled, accounts with the same nonempty SubID share usage. Take the largest existing counter per direction once, then add the new per-client deltas. Resetting an individual client or a scheduled inbound also resets linked client counters. Keep matching quotas and renewal schedules on linked accounts. With sync off, usage stays independent. Historical traffic missed before this release cannot be reconstructed.
- Large inbound edits and expiry updates use indexed matching. Traffic deltas and outbound updates share a transaction. A failed batch is retried in memory while the process stays alive. A restart before a successful retry can still lose unsaved data.
- Quota-triggered shutdown is tracked separately for SSH users and Xray inbounds. Only newly recorded quota blocks qualify for automatic reactivation. Old disabled accounts without a reason require manual review.
- Client speed-limit changes request a configuration refresh on the existing 30-second schedule. This may briefly interrupt Xray sessions. The host must support the shaping features.
- Raw and JSON subscriptions omit inactive links. The browser can still show inactive status. Request hosts and per-proxy TLS overrides are isolated. IP limits use exact client emails.

## Reliability and monitoring

- SQLite online backup is used for panel and Telegram exports. Restore validates the database, pauses panel requests and scheduled jobs during the swap, and checks startup before deleting the fallback. Manual Xray stops persist until a deliberate restart or panel restart.
- The dashboard displays separate panel and Xray RSS, heap, OS threads and goroutines. Public IP requests are cached with timeouts. Log history uses a bounded synchronized ring.
- Failed login passwords and login secrets are excluded from new log and notification messages.

## Upgrade notes

Take a rollback copy of the current installation and a consistent database backup before upgrading. The new quota_blocked columns are added on first run. Keep the existing database, settings, certificates and local geo rule customizations. Check the architecture with uname -m. The packaged Linux amd64 build is for x86_64. For other architectures use a matching build from the source. Restart the panel and reload the SSH page after replacing the binary. Inspect the version, backup, login, limits, and a test account before resuming regular traffic.

The old 1.2.0 audit and release notes describe the previous version only.

### Offline panel update for standard systemd installations

Extract x-ui-linux-amd64.tar.gz outside /usr/local/x-ui. From the extracted x-ui folder, run `bash upgrade-local.sh` as root. It checks for a running standard 1.2.0 service and the default DB path, saves the old executable and stopped /etc/x-ui directory in a private backup under /root, and swaps only the panel executable. The service will briefly stop. This leaves the current Xray, custom rules, service unit and shell menu in place. On failed startup the script attempts to return to the previous executable. The DB backup is kept for manual recovery. Service status alone cannot verify login or SSH connectivity. Keep a separate SSH session open and verify the panel after updating.

This build uses Go 1.23.5 and Linux amd64 with CGO enabled and the netgo, osusergo and sqlite_omit_load_extension tags. The full release also includes Xray and standard geoip.dat and geosite.dat files. Keep existing optional regional rules if used.

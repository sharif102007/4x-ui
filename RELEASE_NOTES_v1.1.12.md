# 4x-ui v1.1.12

## Current release

- Base: 3x-ui v2.9.4
- Project: 4x-ui
- Go module: `github.com/sharif102007/4x-ui/v2`
- Panel command: `x-ui`
- Xray core packaged by release workflow: v26.4.25
- Go toolchain declared by the project: 1.26.2

## v1.1.12 corrective fixes

- Fixed the Staticcheck failures that blocked the v1.1.12 GitHub Actions analyze job.
- Lowercased newly introduced Go error strings flagged by ST1005.
- Removed the obsolete `sshSystem.setExpiry` helper flagged by U1000.
- Replaced deprecated `fasthttp.Client.RetryIf` with `RetryIfErr` while preserving the existing GET/POST retry policy.
- Fixed SSH client editing when the UI displays the saved password: submitting an unchanged displayed password no longer re-runs `chpasswd`. This prevents unrelated edits such as expiry, note, quota or speed settings from failing because PAM rejects an unnecessary password rewrite.
- Added a regression test for unchanged/changed/recovery password cases.
- Pinned the release workflow to Staticcheck `2026.2.1` so future Staticcheck releases cannot unexpectedly break an otherwise unchanged release.

## SSH database restore — Linux account recovery

This release fixes the SSH backup/restore gap where `ssh_users` rows returned after a database restore but the real Linux accounts in `/etc/passwd` and `/etc/shadow` did not.

Database restore now performs a host reconciliation on Linux:

- Reads every restored `ssh_users` row.
- Decrypts the saved AES-GCM password using the restored panel secret.
- Preflights usernames, passwords and Linux-account conflicts before changing users.
- Recreates missing Linux SSH accounts and adds them to `xui-ssh-users`.
- Re-applies the restored password with `chpasswd` over stdin.
- Restores enable/disable state and expiry.
- Automatically disables already-expired or quota-exhausted restored users so UI and host state agree.
- Removes stale accounts that are members of `xui-ssh-users` but are not present in the restored backup.
- Never adopts or deletes an unrelated Linux account with the same username; restore fails safely on that conflict.
- Rebuilds existing SSH inbound runtime, UDPGW state and SSH bandwidth/accounting policy after user restoration.

A failed post-import restore now rolls back to the previous database and best-effort restores its previous managed SSH users/runtime instead of leaving a partially imported database.

The SSH runtime poller/gateways are stopped while the database handle is replaced, preventing the SSH accounting loop from using a closed database during import.

## SSH client edit/password recovery

- `GetUsers` continues to decrypt the saved password for the authenticated panel-admin SSH Manager view.
- Edit Client now populates the Password field with the saved password instead of forcing it to blank.
- The password remains masked by the password input until the eye icon is used.
- Editing a client whose DB row exists but Linux account is missing now self-heals the host account from the encrypted saved password.
- Enable/Disable also self-heals a missing managed Linux account before applying state.
- User creation now cleans up the Linux account if encryption, host-state application or DB creation fails.
- Linux lock/unlock/chage command failures are no longer silently ignored.

## English-only panel

4x-ui remains permanently English-only (`en-US`):

- Only `web/translation/translate.en_US.toml` is present.
- Non-English translation catalogs and translated README files remain removed.
- Browser-locale/language-cookie switching remains removed.
- The More Information fresh-cookie reload bug remains fixed.

## SSH Manager UI

The working v1.1.11 SSH navigation layout is retained:

- `Inbound` and `Client` are two separate long buttons.
- Mobile layout uses two equal-width columns with a consistent gap.
- Active/inactive styling follows the SSH action-button design.

## Xray / Payload Bypass

Retained without functional changes:

- VLESS, VMess, Trojan, Shadowsocks and stock 3x-ui Xray management.
- Per-client traffic quota, expiry and reset.
- Per-client upload/download speed limits.
- `inet fourxui_xray` marking and HTB/IFB shaping.
- Unlimited traffic stays on the normal path to protect latency.
- Native Go Payload Bypass for supported WebSocket inbounds.
- Hidden localhost backend allocation, synthetic HTTP `101` handling, WS/WSS passthrough, TCP keepalive and `TCP_NODELAY`.
- Experimental Xray Payload Server Message remains removed.

## SSH Inbounds / UDP relay

Retained and regression-checked in source:

- Normal SSH
- Payload Only
- TLS/SNI
- TLS + Payload
- SSH Server Message/Banner
- stunnel `TCP_NODELAY`
- Ubuntu `sshd-socket-generator` compatibility handling
- badvpn-udpgw default/custom ports
- shared UDPGW ports
- persistent `xui-udpgw@<port>.service`
- apt/dpkg recovery and BadVPN build fallback

## Network / diagnostics

Ping/shaper and UDP-relay implementation is intentionally unchanged in this release. Existing diagnostics remain:

```bash
x-ui netopt status
x-ui shaper check
x-ui shaper status
x-ui diag
x-ui diag counters
x-ui diag udp
```

## GitHub Actions / packaging

The known-working workflow files are unchanged from v1.1.11:

- `.github/workflows/release.yml`
- `.github/workflows/docker.yml`
- `.github/workflows/codeql.yml`

Release architectures remain amd64, arm64, armv7, armv6, 386, armv5 and s390x. Docker target remains `ghcr.io/sharif102007/4x-ui`.

Only this current `RELEASE_NOTES_v1.1.12.md` is kept in the repository.

# 4x-ui v1.2.0 — Clean 2.5 Baseline Rebuild

## Baseline and RAM goal
- Rebuilt on stock 3x-ui v2.5.0 instead of 2.9.4.
- Module remains `github.com/sharif102007/4x-ui/v2`; VPS command remains `x-ui`.
- English-only panel; Xray Core v26.4.25 in the release workflow.
- Low-RAM profile: smaller SQLite cache, file-backed temp store, small DB pool, no global prepared-statement cache and RAM-aware Go heap ceiling.

## 4x-ui feature set retained
- Full Xray panel functionality plus per-client download/upload speed limiting.
- Integrated SSH Manager with users, expiry/quota/reset, speed limits and notes.
- SSH Inbounds: Normal SSH, Payload Only, TLS/SNI and TLS + Payload.
- SSH Server Message/Banner, Go payload gateway and BadVPN UDPGW relay.
- SSH Linux-user restore/reconciliation and managed-user uninstall cleanup.
- Native Xray WebSocket Payload Bypass with hidden loopback backend/gateway lifecycle.
- `fourxui_ssh` / `fourxui_xray` selective shaping paths.
- Xray access-log helper, network optimizer, diagnostics and shaper commands.
- Subscription enabled by default with per-client `subId`, subscription links and server settings retained from the lightweight v2.5 path.
- Light, Dark and Ultra Dark themes.

## Subscription compatibility fix
- Compared the 2.5-based subscription path against stock 3x-ui v2.9.4 and the v1.1.12 reference.
- Restored the v2.9.4 browser/client split: normal browser requests now render a subscription information page instead of showing the raw Base64 body.
- Subscription applications still receive the original raw/plain or Base64 feed according to `subEncrypt`.
- Added `?raw=1` / `?view=raw` as an explicit raw-feed override for clients that send browser-like `Accept` headers.
- Browser page shows active state, traffic usage/quota, expiry, last-online time and individual client configuration links. The separate subscription-URL/JSON/import-helper panel is intentionally hidden from the browser UI; backend subscription endpoints remain unchanged.
- Public subscription URLs now respect configured `subURI` / `subJsonURI` and forwarded host/protocol information.
- Raw and JSON responses include `Profile-Web-Page-Url` and no-store cache headers.
- The page is self-contained and embedded in the existing subscription server; no newer 2.9.4 frontend runtime, Clash stack, LDAP stack or other RAM-heavy dependency was imported.

## Pre-release bug fixes
- Restored bounded shutdown helpers required by SSH/payload/UDPGW services.
- Pinned Staticcheck to Go-1.23-compatible 2024.1.1 and fixed all six GitHub-reported source findings.
- Fixed SSH Manager mobile sidebar/menu button (`siderDrawer`).
- Fixed terminal username/password reset and added persisted-write verification.
- Fixed 32-bit ARM Xray runtime naming during install/update.
- Fixed default credential detection on clean install.
- Fixed Arch/Manjaro systemd service path mismatch.
- Fixed systemd reload signal to SIGHUP.
- Fixed Alpine/OpenRC reload signal/pid handling and Alpine Xray reload command.
- Installer/updater now use the CLI/service/helper files matching the same release tag instead of mixing a release binary with scripts from `main`.
- Added `x-ui.rc` to release archives.
- Rebranded Fail2Ban IP-limit jail to `4x-ipl` with legacy `3x-ipl` migration cleanup.

## GitHub Actions / packaging
- **Windows release build removed completely** to reduce Actions time.
- Linux release matrix: amd64, arm64, armv7, armv6, 386, armv5, s390x.
- Pull requests run analysis only; multi-architecture release builds run only outside PRs.
- Staticcheck remains blocking; no lint rules are disabled to hide failures.
- Docker multi-arch mapping corrected for amd64/386/arm64/armv7/armv6 and unsupported targets fail closed.
- Source/release packaging stays flat and GitHub-ready.

See `BUILD_AUDIT_v1.2.0.md` for the exact validation scope and the local Go-toolchain/network limitation.

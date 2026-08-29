# 4x-ui v1.2.0 Final Pre-release Audit

## Baseline
- Stock baseline: 3x-ui v2.5.0
- 4x-ui custom-feature reference: v1.1.12
- Module: `github.com/sharif102007/4x-ui/v2`
- CLI command: `x-ui`
- Version: `1.2.0` (no version bump; still unreleased)
- Panel language: English only
- Release Xray Core: v26.4.25

## Low-RAM profile
- GORM global prepared-statement cache remains disabled.
- SQLite uses WAL, NORMAL synchronous mode and a bounded busy timeout.
- SQLite page cache is reduced to about 8 MiB instead of the previous ~64 MiB profile.
- SQLite temp storage uses files rather than RAM.
- SQLite pool is bounded to 4 open / 2 idle connections.
- Go runtime applies a RAM-aware soft heap ceiling.
- Client-traffic merging uses indexed O(N) matching instead of O(N²) nested matching.

## 4x-ui custom feature verification
The core custom service files for Payload Bypass, SSH Manager, SSH limiter, SSH payload gateway, SSH system integration, UDPGW, Xray limiter, access-log helper, runtime tuning, shaper and bounded shutdown were compared with the v1.1.12 reference; the ported service implementations are present and intact.

Checked feature paths include:
- SSH Manager CRUD, Linux-user reconciliation and database-restore recovery.
- SSH inbound modes, Server Message/Banner, payload gateway, TLS/stunnel and UDPGW.
- SSH quota/reset and per-user upload/download shaping via `fourxui_ssh`.
- Xray per-client speed limiting via `fourxui_xray`.
- Native Xray WebSocket Payload Bypass with hidden loopback backend and lifecycle reconciliation.
- Xray access-log helper, periodic traffic reset, network optimizer, diagnostics and shaper helpers.
- Subscription server/client flow with per-client `subId`; subscription defaults to enabled on clean databases.
- Light / Dark / Ultra Dark UI and English-only locale path.

## Subscription v2.9.4 compatibility audit
The current 2.5-based subscription server was compared with stock 3x-ui v2.9.4 and the v1.1.12 2.9.4-based reference. The observed browser behaviour difference was confirmed: v2.9.4 renders an HTML information page when a browser requests the subscription endpoint, while the old 2.5 controller always returned the raw/Base64 feed.

Ported/fixed in the 2.5-compatible implementation:
- Browser requests (`Accept: text/html`, `?html=1`, or `?view=html`) render a self-contained subscription information page.
- Machine clients continue to receive the existing plain/Base64 feed unchanged.
- `?raw=1` and `?view=raw` force the raw feed even with browser-like request headers.
- Per-client status, traffic, quota, expiry and last-online data are exposed to the page.
- Browser UI intentionally omits the separate subscription URL, JSON URL and app-import helper panel; raw/JSON endpoints and subscription-client behavior remain available at the backend.
- Public subscription/JSON URL construction respects configured `subURI` / `subJsonURI`, TLS/domain/port settings and forwarded request host/protocol.
- Raw and JSON responses expose `Profile-Web-Page-Url` and no-store cache headers.
- No Clash/Mihomo server, LDAP stack, newer WebSocket frontend stack or other unrelated 2.9.4 runtime dependency was imported; this keeps the 2.5 RAM-oriented baseline intact.

## Previously reported fixes retained
- Restored `web/service/shutdown.go` (`waitWithTimeout`, `waitChanWithTimeout`).
- Staticcheck is pinned to Go-1.23-compatible `2024.1.1` with `install-go: false`.
- Fixed all six Staticcheck findings reported by GitHub (`ST1005` / `U1000`) without suppressing rules.
- SSH Manager mobile sidebar exposes `siderDrawer`, fixing the mobile menu handle.
- Terminal username/password reset no longer passes unsupported `-resetTwoFactor`; it verifies persisted credentials before reporting success.
- All shell calls to `x-ui setting` were checked against the flags actually defined by this v2.5-based `main.go`.

## Full final-audit fixes
### GitHub Actions / build time
- Removed the complete Windows release build job and all Windows/MSYS references.
- Release build matrix is Linux-only: amd64, arm64, armv7, armv6, 386, armv5 and s390x.
- Pull requests run the analysis job only; the seven release cross-builds are skipped on PRs.
- CI test step uses `go test ./...` rather than the unnecessarily expensive race/shuffle mode.
- Workflow changes themselves now trigger the PR analysis path.

### Linux architecture/install consistency
- Fixed 32-bit ARM install/update Xray rename/chmod handling: armv5/v6/v7 variants are installed as runtime name `xray-linux-arm`.
- Fixed Arch/Manjaro systemd unit paths: they now use the same `/usr/local/x-ui` directory as installer/update/CLI code.
- Generic, Debian, Arch and RHEL systemd units use `SIGHUP` for reload and include bounded shutdown/resource-limit settings.

### Release/CLI version consistency
- Installer and updater no longer mix a release binary with `x-ui.sh` from the repository `main` branch.
- `/usr/bin/x-ui` is installed from the same release archive as the panel binary.
- Service/helper fallbacks are tag-specific instead of main-branch-specific.
- `x-ui.rc` is now included in Linux release archives so Alpine also receives a matching release service script.

### Alpine/OpenRC
- Fixed OpenRC reload to send `SIGHUP` (the signal handled by the Go process).
- Fixed reload to use `start-stop-daemon --pidfile` rather than passing the pidfile path directly to `kill`.
- `x-ui restart_xray` now uses `rc-service x-ui reload` on Alpine instead of calling systemd.

### Docker multi-architecture
- Docker build now passes both `TARGETARCH` and `TARGETVARIANT`.
- Correct Xray assets/runtime names are selected for amd64, 386, arm64, arm/v7 and arm/v6.
- Unsupported Docker architectures fail closed instead of silently receiving an amd64 Xray binary.
- Required downloads are fail-fast/retried; optional regional rule files warn without corrupting the build.
- Runtime image contains network optimizer/diagnostic/shaper helpers and `XUI_MAIN_FOLDER=/app`.
- Docker entrypoint uses POSIX-safe conditionals and `exec /app/x-ui`.

### Fail2Ban cleanup/rebrand
- New IP-limit jail/config names use `4x-ipl`.
- Legacy `3x-ipl` standalone/inline configs are removed during migration/uninstall so both jails cannot load simultaneously.

### Installer reliability
- Clean-install default `admin/admin` credentials are correctly detected and randomized; the old script attempted to parse a CLI field that this baseline never printed.
- Panel-setting reset paths verify actual writes instead of printing false success.
- Release/package helper references were checked for existence.

## Validation performed on this source tree
- All Go source parses through `gofmt`; `gofmt -l` is clean.
- Package-local bare-call/reference scan found no missing ported helper comparable to the earlier shutdown-helper omission.
- All management/helper shell scripts pass `bash -n` / `sh -n` as appropriate.
- All 44 standalone JavaScript files pass `node --check`.
- 54 HTML files (including the embedded subscription page) parse successfully with the local HTML parser.
- All repository JSON and TOML files parse successfully.
- All three GitHub workflow YAML files parse successfully.
- All four systemd unit variants pass `systemd-analyze verify` when the expected executable path is supplied.
- Docker Xray architecture selection was exercised with a mock download/unzip harness for amd64, 386, arm64, arm/v7 and arm/v6; unsupported architecture failure was also verified.
- No Windows build references remain in `.github/workflows`.
- Only `translate.en_US.toml` remains as a panel translation catalog.
- No merge-conflict markers, pycache/pyc, `.DS_Store`, `node_modules` or temporary build junk are intended in the final archive.
- Upstream sponsorship metadata was removed; issue template version labels were rebranded to 4x-ui.

## Compile/test boundary
The sandbox has Go 1.23.2 while this repository intentionally requires Go 1.23.5, and external Go/toolchain/module downloads are blocked in the container. Therefore a fresh dependency-resolved `go vet ./...`, Staticcheck, `go test ./...` and final CGO link cannot be rerun locally here.

The user's earlier GitHub run demonstrated that `go vet ./...` passes with the repository's Go 1.23.5 workflow and that Staticcheck can load/analyse the project. Subscription Go source was changed after that run, so the GitHub `analyze` job remains the definitive dependency-resolved compile/lint/test gate for this final archive. Locally, all Go files were re-parsed with the Go standard parser and are `gofmt`-clean; the embedded subscription template was parsed/rendered with Go `html/template`, and its rendered inline JavaScript passed `node --check`.

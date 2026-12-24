# 4x-ui v1.2.2

This Linux release targets certificate menu stalls and low-resource systems. It keeps the x-ui command and the v1.2.1 SSH clipboard, accounting and database changes.

## Panel certificates

- Menu 19, option 5 checks the key pair and commits both paths together. The menu requests a live TLS reload using SIGUSR1 on the verified running v1.2.2 panel. New panel connections see the new certificate. Xray, SSH and the separate subscription listener keep running. Reconnect to the panel over HTTPS to check it. If a live reload cannot be requested, the menu falls back to a bounded service restart.
- Menu 19, option 1 skips the standalone port prompt and package installation for a certificate already listed by ACME. The optional custom hook prompt defaults to No after ten seconds. Installation reports its progress and has a 60-second deadline. ACME issuance and renewal can take up to five minutes. New standalone issuance needs socat.
- The default domain hook skips the initial restart while installing the files. On a later scheduled renewal it requests a service restart to refresh other certificate consumers. Existing ACME hooks are retained unless a certificate is installed again. Custom hooks can still restart services. If another service or Xray uses the same certificate, reload that service separately after an immediate manual change.
- A failed live reload retains the working TLS configuration. At cold startup an invalid configured certificate stops panel startup to avoid serving HTTP. Keep a separate SSH session available. Repair the certificate paths with the x-ui cert command before starting the panel again.

## Resource use and shutdown

- The panel and subscription server stop concurrently. Incomplete HTTP headers no longer consume a full graceful shutdown window when there are no active handlers. Active HTTP requests have up to 1.5 seconds to drain during shutdown. The CLI no longer adds a fixed two-second sleep to a panel restart. Blocking service calls, network requests, nft commands and subprocess pipe waits have limits.
- Dashboard collection starts on demand and pauses 15 seconds after the last request. While active, CPU and memory samples refresh every two seconds, socket counts every ten seconds and processor information every minute. SSH accounting retains the 15-second cadence and skips generating unchanged nftables rules. Idle IP checks avoid reading the Xray configuration every ten seconds. The normal log rotation remains.
- Fail2Ban installation is opt-in. The installer, updater and default Docker image do not add it. Existing host installations and unrelated jails are left alone. Optional IP-limit setup remains available through the x-ui menu. Speed control uses nftables and, where supported, tc and HTB. Container users who opt in need both the WITH_FAIL2BAN=true build argument and XUI_ENABLE_FAIL2BAN=true at runtime.

## Update

Download a current database backup and keep the working binary before updating. For a GitHub release, push the source and v1.2.2 tag and wait for the matching Linux asset. Use x-ui update only after confirming the latest release is v1.2.2. The optional local amd64 archive includes upgrade-local.sh for an existing standard systemd v1.2.0 or v1.2.1 installation. Extract it outside /usr/local/x-ui and run bash upgrade-local.sh inside the extracted x-ui directory as root. It saves the stopped database, binary and CLI files under /root before replacing the panel and menu. Check service status, panel login and the HTTPS certificate after updating. A service restart briefly interrupts service.

The release was tested with local fixtures. Live ACME validation, systemd, real SSH accounts and kernel traffic shaping still need verification on the target host.

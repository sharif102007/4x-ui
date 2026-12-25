# 4x-ui v1.2.5

- IP certificate setup detects occupied TCP ports in the installer, updater and CLI. The previous atomic CLI replacement and TLS reload support remain in place.
- Inbounds uses one refresh timer and shares overlapping list requests. A successful save during a refresh queues another read. The Dashboard and Inbounds pause automatic polling while hidden.
- The Dashboard collects status on demand. Active readers share a sample for approximately four seconds. A refresh can return the previous sample while the next one is collected. After 15 seconds of inactivity the next reader waits for a fresh sample.
- SSH lists use one request-scoped cipher for all rows. Existing password storage is compatible. Mobile lists show ten records per page. Copy all still includes every enabled inbound. The list API still returns the complete dataset.
- During setup, the panel verifies a UDP round trip through the local BadVPN gateway. It checks the systemd unit before reusing a managed service, serializes setup and bounds the wait for command output. The SSH form indicates when setup is in progress.
- No database migration or changes to the Xray core, rate limits, Fail2ban defaults or Linux release workflow.

Run bash tests/menu-update.sh, bash tests/ssl-ports.sh and go test ./... from the source directory. Set TEST_UDPGW_BINARY to an absolute path to a local badvpn-udpgw executable to include the optional integration test. This only measures local forwarding. Client latency and packet loss depend on the actual network.

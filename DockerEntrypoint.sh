#!/bin/sh

# Start fail2ban when explicitly enabled. Failure to start fail2ban should not
# prevent the panel itself from starting inside minimal containers.
if [ "${XUI_ENABLE_FAIL2BAN:-false}" = "true" ]; then
    fail2ban-client -x start || echo "Warning: fail2ban failed to start" >&2
fi

exec /app/x-ui

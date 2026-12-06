#!/bin/sh
set -eu
if [ "$(id -u)" -eq 0 ]; then
  chown -R nodahub:nodahub /agent-data 2>/dev/null || true
  exec setpriv --reuid=nodahub --regid=nodahub --init-groups \
    --inh-caps=+net_raw,+net_bind_service \
    --ambient-caps=+net_raw,+net_bind_service \
    -- /usr/local/bin/nodahub "$@"
fi
exec /usr/local/bin/nodahub "$@"

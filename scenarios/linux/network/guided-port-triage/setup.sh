#!/usr/bin/env bash
# Sets up linux/network/guided-port-triage: seeds the session service ID and
# starts phoenix-api bound to the misconfigured port (18081 instead of 18080).
set -euo pipefail

: "${SEV_NONCE:?SEV_NONCE must be set}"

SERVICE_ID_FILE=/var/lib/ledger/service.id
session_tag=$(printf '%s:api' "$SEV_NONCE" | sha256sum | awk '{print $1}')

printf '%s\n' "$session_tag" > "$SERVICE_ID_FILE"
chmod 0640 "$SERVICE_ID_FILE"

phoenix-api-ctl start >/dev/null

# Wait for the symptom: listening on 127.0.0.1:18081 and not on 127.0.0.1:18080.
for _ in $(seq 1 15); do
  if ss -tln 2>/dev/null | grep '127\.0\.0\.1:18081' >/dev/null \
    && ! ss -tln 2>/dev/null | grep '127\.0\.0\.1:18080' >/dev/null \
    && curl -fsS --max-time 2 http://127.0.0.1:18081/healthz 2>/dev/null | grep "phoenix-api ok id=${session_tag}" >/dev/null; then
    exit 0
  fi
  sleep 1
done

echo "setup: phoenix-api did not bind to 127.0.0.1:18081" >&2
ss -tlnp >&2 || true
exit 1

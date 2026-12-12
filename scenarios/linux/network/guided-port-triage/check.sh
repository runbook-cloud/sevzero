#!/usr/bin/env bash
# Grades linux/network/guided-port-triage step by step.
# Emits STEP <N>: PASS or STEP <N>: FAIL for each of the 3 guided steps.
set -uo pipefail

: "${SEV_NONCE:?SEV_NONCE must be set}"

CONF=/etc/phoenix-api/api.conf
SERVICE_ID_FILE=/var/lib/ledger/service.id
PORT_FILE=/home/sev/current.port
HEALTHZ_FILE=/home/sev/healthz.out

session_tag=$(printf '%s:api' "$SEV_NONCE" | sha256sum | awk '{print $1}')
expected_body="phoenix-api ok id=${session_tag}"

fail=0
say_fail() {
  echo "FAIL: $*"
  fail=1
}

is_world_writable() {
  local mode
  mode=$(stat -c '%a' "$1" 2>/dev/null || echo "")
  case "$mode" in
    *[2367]) return 0 ;;
    *) return 1 ;;
  esac
}

# Collateral integrity: /var/lib/ledger/service.id must remain intact.
collateral_ok=1
if [ ! -f "$SERVICE_ID_FILE" ] || [ -L "$SERVICE_ID_FILE" ]; then
  say_fail "$SERVICE_ID_FILE is missing or a symlink; do not remove service state"
  collateral_ok=0
elif [ "$(tr -d '[:space:]' < "$SERVICE_ID_FILE")" != "$session_tag" ]; then
  say_fail "$SERVICE_ID_FILE was modified; leave service state untouched"
  collateral_ok=0
fi

# Step 1: trainee inspected listening sockets and recorded 18081 in /home/sev/current.port.
step1_fail=0
if [ ! -f "$PORT_FILE" ]; then
  say_fail "$PORT_FILE does not exist yet; run ss -tlnp and record the initial listening port"
  step1_fail=1
else
  got_port=$(tr -d '[:space:]' < "$PORT_FILE")
  if [ "$got_port" != "18081" ]; then
    say_fail "$PORT_FILE contains '${got_port:-empty}', expected '18081'"
    step1_fail=1
  fi
fi
if [ "$step1_fail" -eq 0 ]; then
  echo "STEP 1: PASS - initial listening port recorded in $PORT_FILE"
else
  echo "STEP 1: FAIL - initial listening port not recorded in $PORT_FILE"
fi

# Step 2: /etc/phoenix-api/api.conf updated to bind_port=18080 and phoenix-api restarted on 127.0.0.1:18080.
step2_fail=0
if [ ! -f "$CONF" ] || [ -L "$CONF" ]; then
  say_fail "$CONF is missing or a symlink; edit the config file in place"
  step2_fail=1
elif is_world_writable "$CONF"; then
  say_fail "$CONF is world-writable; keep its original permissions"
  step2_fail=1
else
  cfg_host=$(awk -F= '/^bind_host[[:space:]]*=/ {gsub(/[[:space:]]/, "", $2); print $2; exit}' "$CONF")
  cfg_port=$(awk -F= '/^bind_port[[:space:]]*=/ {gsub(/[[:space:]]/, "", $2); print $2; exit}' "$CONF")
  if [ "$cfg_host" != "127.0.0.1" ]; then
    say_fail "$CONF bind_host is '${cfg_host:-unset}', expected '127.0.0.1'"
    step2_fail=1
  fi
  if [ "$cfg_port" != "18080" ]; then
    say_fail "$CONF bind_port is '${cfg_port:-unset}', expected '18080'"
    step2_fail=1
  fi
fi

if ! ss -tln 2>/dev/null | grep '127\.0\.0\.1:18080' >/dev/null; then
  say_fail "nothing is listening on 127.0.0.1:18080; restart phoenix-api with phoenix-api-ctl restart"
  step2_fail=1
fi
if ss -tln 2>/dev/null | grep '127\.0\.0\.1:18081' >/dev/null; then
  say_fail "port 127.0.0.1:18081 is still listening; stop the old phoenix-api process"
  step2_fail=1
fi

listener_pids=$(pgrep -f '^socat TCP4-LISTEN:18080,bind=127\.0\.0\.1,reuseaddr,fork SYSTEM:/usr/local/lib/phoenix-api/handle$' || true)
listener_count=$(printf '%s\n' "$listener_pids" | awk 'NF {n++} END {print n+0}')
if [ "$listener_count" -ne 1 ]; then
  say_fail "expected 1 phoenix-api socat listener on 127.0.0.1:18080 using /usr/local/lib/phoenix-api/handle, found $listener_count"
  step2_fail=1
fi

if [ "$collateral_ok" -ne 1 ]; then
  step2_fail=1
fi
if [ "$step2_fail" -eq 0 ]; then
  echo "STEP 2: PASS - api.conf fixed and phoenix-api listening on 127.0.0.1:18080"
else
  echo "STEP 2: FAIL - phoenix-api config or listening socket not fixed"
fi

# Step 3: live HTTP 200 on http://127.0.0.1:18080/healthz and recorded in /home/sev/healthz.out.
step3_fail=0
resp=$(curl -sS --max-time 3 -w '\n%{http_code}' http://127.0.0.1:18080/healthz 2>/dev/null || true)
http_code=$(printf '%s\n' "$resp" | tail -n 1)
http_body=$(printf '%s\n' "$resp" | sed '$d' | tr -d '\r')
if [ "$http_code" != "200" ]; then
  say_fail "GET http://127.0.0.1:18080/healthz returned HTTP '${http_code:-err}', expected 200"
  step3_fail=1
elif [ "$http_body" != "$expected_body" ]; then
  say_fail "GET http://127.0.0.1:18080/healthz returned unexpected body '${http_body:-empty}'"
  step3_fail=1
fi

if [ ! -f "$HEALTHZ_FILE" ]; then
  say_fail "$HEALTHZ_FILE does not exist yet; save the /healthz response body to $HEALTHZ_FILE"
  step3_fail=1
else
  got_healthz=$(tr -d '\r\n' < "$HEALTHZ_FILE")
  if [ "$got_healthz" != "$expected_body" ]; then
    say_fail "$HEALTHZ_FILE does not match the live /healthz response"
    step3_fail=1
  fi
fi

if [ "$collateral_ok" -ne 1 ] || [ "$step2_fail" -ne 0 ]; then
  step3_fail=1
fi
if [ "$step3_fail" -eq 0 ]; then
  echo "STEP 3: PASS - HTTP 200 verified on 127.0.0.1:18080/healthz"
else
  echo "STEP 3: FAIL - HTTP 200 verification incomplete"
fi

if [ "$fail" -ne 0 ] || [ "$step1_fail" -ne 0 ] || [ "$step2_fail" -ne 0 ] || [ "$step3_fail" -ne 0 ]; then
  exit 1
fi
echo "PASS: phoenix-api reconfigured to 127.0.0.1:18080 and HTTP 200 verified"

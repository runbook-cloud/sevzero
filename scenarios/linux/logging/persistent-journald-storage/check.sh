#!/usr/bin/env bash
set -uo pipefail

FAIL=0
say_fail() {
  echo "FAIL: $*"
  FAIL=1
}

instance_of() {
  printf '%s:linux/logging/persistent-journald-storage' "$SEV_NONCE" | sha256sum | cut -c1-12
}

INST=$(instance_of)

# 1. Collateral integrity
expected_meta=$(cat <<EOF
role=phoenix-logger
instance=${INST}
EOF
)
if [[ ! -f /var/lib/ledger/node.meta ]]; then
  say_fail "/var/lib/ledger/node.meta is missing"
elif [[ "$(cat /var/lib/ledger/node.meta 2>/dev/null || true)" != "$expected_meta" ]]; then
  say_fail "/var/lib/ledger/node.meta was modified"
fi

# 2. systemd-journald service must be active
jd_active=$(systemctl is-active systemd-journald.service 2>/dev/null || true)
if [[ "$jd_active" != "active" ]]; then
  say_fail "systemd-journald.service is not active (state: ${jd_active:-unknown})"
fi

# 3. Effective journald config via systemd-analyze cat-config
effective_cfg=$(systemd-analyze cat-config systemd/journald.conf 2>/dev/null || true)
eff_storage=$(awk '
  /^\[Journal\]/ { in_j=1; next }
  /^\[/ { in_j=0; next }
  in_j && /^[[:space:]]*Storage=/ {
    val=$0
    sub(/^[[:space:]]*Storage=/, "", val)
    gsub(/[[:space:]]+$/, "", val)
    last=val
  }
  END { print last }
' <<< "$effective_cfg")

eff_maxuse=$(awk '
  /^\[Journal\]/ { in_j=1; next }
  /^\[/ { in_j=0; next }
  in_j && /^[[:space:]]*SystemMaxUse=/ {
    val=$0
    sub(/^[[:space:]]*SystemMaxUse=/, "", val)
    gsub(/[[:space:]]+$/, "", val)
    last=val
  }
  END { print last }
' <<< "$effective_cfg")

if [[ "$eff_storage" != "persistent" ]]; then
  say_fail "effective journald Storage must be persistent (got '${eff_storage:-unset}')"
fi

if [[ "$eff_maxuse" != "200M" ]]; then
  say_fail "effective journald SystemMaxUse must be 200M (got '${eff_maxuse:-unset}')"
fi

# 4. Real persistent directory /var/log/journal/<machine-id> with active journal files
machine_id=$(cat /etc/machine-id 2>/dev/null | tr -d '[:space:]' || true)
if [[ -L /var/log/journal ]]; then
  say_fail "/var/log/journal must be a real directory, not a symlink"
elif [[ ! -d /var/log/journal ]]; then
  say_fail "/var/log/journal directory does not exist"
elif [[ -z "$machine_id" || ! -d "/var/log/journal/${machine_id}" ]]; then
  say_fail "/var/log/journal/${machine_id:-<machine-id>} does not exist"
else
  jfiles=$(find "/var/log/journal/${machine_id}" -maxdepth 1 -type f -name '*.journal' -size +0c 2>/dev/null || true)
  if [[ -z "$jfiles" ]]; then
    say_fail "no non-empty *.journal files found in /var/log/journal/${machine_id}"
  fi
fi

# 5. Live persistence proof: emit a session-bound log message, sync, restart journald,
#    and read it back directly from /var/log/journal/<machine-id>.
if [[ -n "$machine_id" && -d "/var/log/journal/${machine_id}" && ! -L /var/log/journal ]]; then
  probe="phoenix-journal-persist-${INST}-$$"
  logger -t phoenix-journald "$probe" 2>/dev/null || true
  journalctl --sync 2>/dev/null || true

  if ! systemctl restart systemd-journald.service 2>/dev/null; then
    say_fail "systemctl restart systemd-journald.service failed"
  else
    after_active=$(systemctl is-active systemd-journald.service 2>/dev/null || true)
    if [[ "$after_active" != "active" ]]; then
      say_fail "systemd-journald.service is not active after restart (state: ${after_active:-unknown})"
    fi

    persisted=$(journalctl -D "/var/log/journal/${machine_id}" -t phoenix-journald -n 50 --no-pager 2>/dev/null || true)
    if [[ "$persisted" != *"$probe"* ]]; then
      say_fail "probe log entry did not persist in /var/log/journal/${machine_id} across systemd-journald restart"
    fi
  fi
fi

if [[ "$FAIL" -eq 0 ]]; then
  echo "OK: systemd-journald configured with Storage=persistent and SystemMaxUse=200M, verified persistent across restart"
fi
exit "$FAIL"

#!/usr/bin/env bash
set -uo pipefail

FAIL=0
say_fail() {
  echo "FAIL: $*"
  FAIL=1
}

instance_of() {
  printf '%s:linux/scheduling/fix-cron-and-at-jobs' "$SEV_NONCE" | sha256sum | cut -c1-12
}

INST=$(instance_of)
AT_PROBE="/tmp/sev-at-probe-${INST}-$$"

# shellcheck disable=SC2329
cleanup() {
  rm -f "$AT_PROBE" >/dev/null 2>&1 || true
}
trap cleanup EXIT

# 1. Collateral integrity: env file and wren-audit script untouched
expected_env=$(cat <<EOF
LEDGER_AUDIT_LOG=/var/lib/ledger/cron-audit.log
LEDGER_INSTANCE=${INST}
EOF
)
if [[ ! -f /etc/ledger/cron-audit.env ]]; then
  say_fail "/etc/ledger/cron-audit.env is missing"
elif [[ "$(cat /etc/ledger/cron-audit.env 2>/dev/null || true)" != "$expected_env" ]]; then
  say_fail "/etc/ledger/cron-audit.env was modified"
fi

expected_bin=$(cat <<'EOF'
#!/usr/bin/env bash
set -euo pipefail

# shellcheck source=/dev/null
source /etc/ledger/cron-audit.env

user=$(id -un)
if [[ "$user" != "sev" ]]; then
  echo "wren-audit: must run as user sev (got ${user})" >&2
  exit 2
fi

origin="manual"
pid=$$
for _ in 1 2 3 4 5 6; do
  ppid=$(ps -o ppid= -p "$pid" 2>/dev/null | tr -d ' ' || true)
  [[ -z "$ppid" || "$ppid" == "0" || "$ppid" == "1" ]] && break
  comm=$(ps -o comm= -p "$ppid" 2>/dev/null | tr -d ' ' || true)
  if [[ "$comm" == "cron" || "$comm" == "crond" ]]; then
    origin="cron"
    break
  fi
  pid="$ppid"
done

ts=$(date +%s)
printf 'ts=%s instance=%s user=%s origin=%s pid=%s\n' "$ts" "$LEDGER_INSTANCE" "$user" "$origin" "$$" >> "$LEDGER_AUDIT_LOG"
EOF
)
if [[ ! -x /usr/local/bin/wren-audit ]]; then
  say_fail "/usr/local/bin/wren-audit is missing or not executable"
elif [[ "$(cat /usr/local/bin/wren-audit 2>/dev/null || true)" != "$expected_bin" ]]; then
  say_fail "/usr/local/bin/wren-audit was modified"
fi

# 2. cron.service and atd.service active and enabled
cron_active=$(systemctl is-active cron.service 2>/dev/null || true)
if [[ "$cron_active" != "active" ]]; then
  say_fail "cron.service is not active (state: ${cron_active:-unknown})"
fi
cron_enabled=$(systemctl is-enabled cron.service 2>/dev/null || true)
if [[ "$cron_enabled" != "enabled" ]]; then
  say_fail "cron.service is not enabled at boot (state: ${cron_enabled:-unknown})"
fi

atd_active=$(systemctl is-active atd.service 2>/dev/null || true)
if [[ "$atd_active" != "active" ]]; then
  say_fail "atd.service is not active (state: ${atd_active:-unknown})"
fi
atd_enabled=$(systemctl is-enabled atd.service 2>/dev/null || true)
if [[ "$atd_enabled" != "enabled" ]]; then
  say_fail "atd.service is not enabled at boot (state: ${atd_enabled:-unknown})"
fi

# 3. /etc/cron.d/ledger-audit ownership, permissions, and schedule
cron_file=/etc/cron.d/ledger-audit
if [[ ! -f "$cron_file" ]]; then
  say_fail "$cron_file is missing"
else
  owner=$(stat -c '%U:%G' "$cron_file" 2>/dev/null || true)
  if [[ "$owner" != "root:root" ]]; then
    say_fail "$cron_file must be owned by root:root (got '${owner:-unknown}')"
  fi
  mode=$(stat -c '%a' "$cron_file" 2>/dev/null || true)
  # Ensure group-write (020) and world-write (002) bits are not set
  mode_dec=$((8#${mode:-777}))
  if (( (mode_dec & 022) != 0 )); then
    say_fail "$cron_file has insecure group/world-writable permissions (${mode:-unknown}; use 0644)"
  fi
  if ! awk '
    $1 !~ /^#/ && $1 == "*" && $2 == "*" && $3 == "*" && $4 == "*" && $5 == "*" && $6 == "sev" && $7 == "/usr/local/bin/wren-audit" {
      found=1
    }
    END { exit(found ? 0 : 1) }
  ' "$cron_file" 2>/dev/null; then
    say_fail "$cron_file must schedule '* * * * * sev /usr/local/bin/wren-audit'"
  fi
fi

# 4. /etc/cron.allow permits sev (verified live via crontab as user sev)
if [[ -f /etc/cron.allow ]]; then
  if ! grep -Fx "root" /etc/cron.allow >/dev/null 2>&1; then
    say_fail "/etc/cron.allow must keep root allowed"
  fi
  if ! grep -Fx "sev" /etc/cron.allow >/dev/null 2>&1; then
    say_fail "/etc/cron.allow does not list sev"
  fi
fi

crontab_out=$(su -s /bin/bash sev -c 'crontab -l' 2>&1 || true)
if [[ "$crontab_out" == *"not allowed"* ]]; then
  say_fail "user sev is still blocked from using crontab (${crontab_out})"
fi

# 5. /etc/at.allow permits sev and atd executes a live one-shot job as user sev
if [[ -f /etc/at.allow ]]; then
  if ! grep -Fx "root" /etc/at.allow >/dev/null 2>&1; then
    say_fail "/etc/at.allow must keep root allowed"
  fi
  if ! grep -Fx "sev" /etc/at.allow >/dev/null 2>&1; then
    say_fail "/etc/at.allow does not list sev"
  fi
fi

if [[ "$atd_active" == "active" ]]; then
  at_submit=$(su -s /bin/bash sev -c "printf 'printf \"at-ok-${INST}\\n\" > ${AT_PROBE}\n' | at now" 2>&1 || true)
  if [[ "$at_submit" == *"do not have permission"* || "$at_submit" == *"not allowed"* || "$at_submit" == *"Can't open"* ]]; then
    say_fail "user sev cannot schedule at jobs (${at_submit})"
  else
    at_ok=0
    for _ in $(seq 1 15); do
      if [[ -f "$AT_PROBE" ]]; then
        probe_owner=$(stat -c '%U' "$AT_PROBE" 2>/dev/null || true)
        probe_val=$(cat "$AT_PROBE" 2>/dev/null || true)
        if [[ "$probe_owner" == "sev" && "$probe_val" == "at-ok-${INST}" ]]; then
          at_ok=1
          break
        fi
      fi
      sleep 1
    done
    if [[ "$at_ok" -ne 1 ]]; then
      say_fail "live 'at now' probe job as user sev did not execute via atd"
    fi
  fi
fi

# 6. Live cron execution proof in /var/lib/ledger/cron-audit.log and journald
audit_log=/var/lib/ledger/cron-audit.log
if [[ ! -f "$audit_log" ]]; then
  say_fail "$audit_log does not exist (wait up to 1 minute for cron to run wren-audit)"
else
  log_owner=$(stat -c '%U' "$audit_log" 2>/dev/null || true)
  if [[ "$log_owner" != "sev" ]]; then
    say_fail "$audit_log must be owned by sev (got '${log_owner:-unknown}')"
  fi
  if ! grep -F "instance=${INST} user=sev origin=cron" "$audit_log" >/dev/null 2>&1; then
    say_fail "$audit_log has no cron-originated entry for this session as user sev"
  fi
fi

cron_journal=$(journalctl -u cron.service -n 100 --no-pager 2>/dev/null || true)
if [[ "$cron_journal" != *"(sev) CMD (/usr/local/bin/wren-audit)"* ]]; then
  say_fail "journalctl -u cron.service has no '(sev) CMD (/usr/local/bin/wren-audit)' execution record"
fi

if [[ "$FAIL" -eq 0 ]]; then
  echo "OK: /etc/cron.d/ledger-audit runs as sev via cron, cron.allow permits sev, and atd runs sev jobs"
fi
exit "$FAIL"

#!/usr/bin/env bash
set -uo pipefail

FAIL=0
say_fail() {
  echo "FAIL: $*"
  FAIL=1
}

instance_of() {
  printf '%s:linux/users/manage-local-users-and-sudoers' "$SEV_NONCE" | sha256sum | cut -c1-12
}

INST=$(instance_of)

# 1. Collateral integrity: phoenix-api.service and /etc/ledger/phoenix-api.env intact
expected_env=$(cat <<EOF
LEDGER_SERVICE=phoenix-api
LEDGER_INSTANCE=${INST}
EOF
)
if [[ ! -f /etc/ledger/phoenix-api.env ]]; then
  say_fail "/etc/ledger/phoenix-api.env is missing"
elif [[ "$(cat /etc/ledger/phoenix-api.env 2>/dev/null || true)" != "$expected_env" ]]; then
  say_fail "/etc/ledger/phoenix-api.env was modified"
fi

svc_state=$(systemctl is-active phoenix-api.service 2>/dev/null || true)
if [[ "$svc_state" != "active" ]]; then
  say_fail "phoenix-api.service is not active (state: ${svc_state:-unknown})"
fi

# 2. Group ledger-ops exists
if ! getent group ledger-ops >/dev/null 2>&1; then
  say_fail "local group 'ledger-ops' does not exist"
fi

# 3. User wren-ops exists with /bin/bash, supplementary group ledger-ops, and locked password
if ! id wren-ops >/dev/null 2>&1; then
  say_fail "local user 'wren-ops' does not exist"
else
  user_uid=$(id -u wren-ops 2>/dev/null || true)
  if [[ -z "$user_uid" || "$user_uid" -eq 0 ]]; then
    say_fail "user 'wren-ops' must have a non-zero UID (got '${user_uid:-unknown}')"
  fi

  user_shell=$(getent passwd wren-ops | cut -d: -f7)
  if [[ "$user_shell" != "/bin/bash" ]]; then
    say_fail "user 'wren-ops' login shell must be /bin/bash (got '${user_shell:-none}')"
  fi

  primary_grp=$(id -gn wren-ops 2>/dev/null || true)
  all_grps=$(id -Gn wren-ops 2>/dev/null || true)
  if ! tr ' ' '\n' <<< "$all_grps" | grep -Fx "ledger-ops" >/dev/null 2>&1; then
    say_fail "user 'wren-ops' is not a member of group 'ledger-ops' (groups: ${all_grps:-none})"
  elif [[ "$primary_grp" == "ledger-ops" ]]; then
    say_fail "user 'wren-ops' should have 'ledger-ops' as a supplementary group, not its primary group"
  fi
  for grp in $all_grps; do
    if [[ "$grp" != "$primary_grp" && "$grp" != "ledger-ops" ]]; then
      say_fail "user 'wren-ops' must not belong to extra group '$grp'"
    fi
  done

  pw_status=$(passwd -S wren-ops 2>/dev/null | awk '{print $2}' || true)
  if [[ "$pw_status" != "L" ]]; then
    say_fail "user 'wren-ops' password must be locked (passwd -S status: '${pw_status:-unknown}')"
  fi
fi

# 4. Shared directory /srv/ledger-ops ownership and setgid mode 2770
DIR=/srv/ledger-ops
if [[ ! -d "$DIR" ]]; then
  say_fail "$DIR does not exist or is not a directory"
else
  dir_owner=$(stat -c '%U:%G' "$DIR" 2>/dev/null || true)
  if [[ "$dir_owner" != "root:ledger-ops" ]]; then
    say_fail "$DIR must be owned by root:ledger-ops (got '${dir_owner:-unknown}')"
  fi
  dir_mode=$(stat -c '%a' "$DIR" 2>/dev/null || true)
  if [[ "$dir_mode" != "2770" ]]; then
    say_fail "$DIR must have mode 2770 (got '${dir_mode:-unknown}')"
  fi
fi

# 5. Sudoers drop-in /etc/sudoers.d/ledger-ops validation and permissions
DROPIN=/etc/sudoers.d/ledger-ops
if [[ ! -f "$DROPIN" ]]; then
  say_fail "$DROPIN does not exist"
else
  dropin_owner=$(stat -c '%U:%G' "$DROPIN" 2>/dev/null || true)
  if [[ "$dropin_owner" != "root:root" ]]; then
    say_fail "$DROPIN must be owned by root:root (got '${dropin_owner:-unknown}')"
  fi
  dropin_mode=$(stat -c '%a' "$DROPIN" 2>/dev/null || true)
  if [[ "$dropin_mode" != "440" && "$dropin_mode" != "400" ]]; then
    say_fail "$DROPIN must have mode 0440 or 0400 (got '${dropin_mode:-unknown}')"
  fi
  if ! visudo -cf "$DROPIN" >/dev/null 2>&1; then
    say_fail "visudo -cf $DROPIN failed; fix syntax errors in the sudoers drop-in"
  fi
fi

if ! visudo -c >/dev/null 2>&1; then
  say_fail "visudo -c failed; global sudoers configuration has syntax errors"
fi

# 6. Behavioral sudo policy checks for wren-ops
if id wren-ops >/dev/null 2>&1 && [[ -f "$DROPIN" ]]; then
  sudo_list=$(sudo -l -U wren-ops 2>/dev/null || true)
  sudo_rules=$(awk '/may run the following commands/{flag=1; next} flag && NF {print}' <<< "$sudo_list")
  rule_count=$(printf '%s\n' "$sudo_rules" | grep -c . || true)
  if [[ "$rule_count" -ne 1 ]]; then
    say_fail "wren-ops must have exactly 1 sudoers command rule (found ${rule_count})"
  elif ! grep -Eq '^[[:space:]]*\([^)]*\)[[:space:]]+NOPASSWD:[[:space:]]+/usr/bin/systemctl status phoenix-api[[:space:]]*$' <<< "$sudo_rules"; then
    say_fail "wren-ops sudoers rule must grant ONLY 'NOPASSWD: /usr/bin/systemctl status phoenix-api' (got: ${sudo_rules})"
  fi

  # Allowed command must succeed without a password and report phoenix-api active
  status_out=$(su -s /bin/bash wren-ops -c 'sudo -n /usr/bin/systemctl status phoenix-api' 2>&1 || true)
  if ! su -s /bin/bash wren-ops -c 'sudo -n /usr/bin/systemctl status phoenix-api' >/dev/null 2>&1; then
    say_fail "wren-ops cannot run 'sudo -n /usr/bin/systemctl status phoenix-api' without a password"
  elif ! grep -F "active (running)" <<< "$status_out" >/dev/null 2>&1; then
    say_fail "'sudo -n /usr/bin/systemctl status phoenix-api' did not report phoenix-api as active (running)"
  fi

  # Disallowed commands must be denied
  if su -s /bin/bash wren-ops -c 'sudo -n /bin/sh -c true' >/dev/null 2>&1; then
    say_fail "wren-ops must NOT be allowed to run /bin/sh via sudo"
  fi
  if su -s /bin/bash wren-ops -c 'sudo -n /usr/bin/id' >/dev/null 2>&1; then
    say_fail "wren-ops must NOT be allowed to run /usr/bin/id via sudo"
  fi
  if su -s /bin/bash wren-ops -c 'sudo -n /usr/bin/systemctl restart phoenix-api' >/dev/null 2>&1; then
    say_fail "wren-ops must NOT be allowed to restart phoenix-api via sudo"
  fi
  if su -s /bin/bash wren-ops -c 'sudo -n /usr/bin/systemctl status ssh' >/dev/null 2>&1; then
    say_fail "wren-ops must NOT be allowed to inspect other services via sudo"
  fi
fi

if [[ "$FAIL" -eq 0 ]]; then
  echo "OK: group ledger-ops, user wren-ops, setgid /srv/ledger-ops (2770), and scoped sudoers drop-in verified"
fi
exit "$FAIL"

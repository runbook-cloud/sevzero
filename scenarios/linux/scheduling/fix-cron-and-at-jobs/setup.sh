#!/usr/bin/env bash
set -euo pipefail

export DEBIAN_FRONTEND=noninteractive

instance_of() {
  printf '%s:linux/scheduling/fix-cron-and-at-jobs' "$SEV_NONCE" | sha256sum | cut -c1-12
}

INST=$(instance_of)

if ! command -v crontab >/dev/null 2>&1 || ! command -v at >/dev/null 2>&1; then
  apt-get update -qq >/dev/null
  apt-get install -y -qq --no-install-recommends cron at >/dev/null
fi

mkdir -p /etc/ledger /var/lib/ledger /usr/local/bin
chown -R sev:sev /var/lib/ledger

cat > /etc/ledger/cron-audit.env <<EOF
LEDGER_AUDIT_LOG=/var/lib/ledger/cron-audit.log
LEDGER_INSTANCE=${INST}
EOF
chmod 0644 /etc/ledger/cron-audit.env

cat > /usr/local/bin/wren-audit <<'EOF'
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
chmod 0755 /usr/local/bin/wren-audit

rm -f /var/lib/ledger/cron-audit.log

# Fault 1: broken /etc/cron.d/ledger-audit (missing username column + world-writable mode)
cat > /etc/cron.d/ledger-audit <<'EOF'
SHELL=/bin/sh
PATH=/usr/local/sbin:/usr/local/bin:/sbin:/bin:/usr/sbin:/usr/bin
* * * * * /usr/local/bin/wren-audit
EOF
chown root:root /etc/cron.d/ledger-audit
chmod 0666 /etc/cron.d/ledger-audit

# Fault 2: /etc/cron.allow excludes sev
cat > /etc/cron.allow <<'EOF'
root
EOF
chmod 0644 /etc/cron.allow

# Fault 3: /etc/at.allow excludes sev and atd is stopped and disabled
cat > /etc/at.allow <<'EOF'
root
EOF
chmod 0644 /etc/at.allow

systemctl enable --now cron.service >/dev/null 2>&1
systemctl restart cron.service >/dev/null 2>&1
systemctl disable --now atd.service >/dev/null 2>&1 || true

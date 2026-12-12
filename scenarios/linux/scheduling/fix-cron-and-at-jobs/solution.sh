#!/usr/bin/env bash
set -euo pipefail

cat > /etc/cron.d/ledger-audit <<'EOF'
SHELL=/bin/sh
PATH=/usr/local/sbin:/usr/local/bin:/sbin:/bin:/usr/sbin:/usr/bin
* * * * * sev /usr/local/bin/wren-audit
EOF
chown root:root /etc/cron.d/ledger-audit
chmod 0644 /etc/cron.d/ledger-audit

if ! grep -Fx "sev" /etc/cron.allow >/dev/null 2>&1; then
  printf 'sev\n' >> /etc/cron.allow
fi
if ! grep -Fx "sev" /etc/at.allow >/dev/null 2>&1; then
  printf 'sev\n' >> /etc/at.allow
fi

systemctl enable --now cron.service atd.service
systemctl restart cron.service

# Wait up to 70s for the next minute boundary cron tick.
for _ in $(seq 1 70); do
  if [[ -f /var/lib/ledger/cron-audit.log ]] && grep -F "user=sev origin=cron" /var/lib/ledger/cron-audit.log >/dev/null 2>&1; then
    exit 0
  fi
  sleep 1
done

echo "cron did not execute /usr/local/bin/wren-audit within 70s" >&2
journalctl -u cron.service -n 30 --no-pager >&2 || true
exit 1

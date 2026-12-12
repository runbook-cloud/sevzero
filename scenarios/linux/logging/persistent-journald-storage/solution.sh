#!/usr/bin/env bash
set -euo pipefail

mkdir -p /etc/systemd/journald.conf.d
cat > /etc/systemd/journald.conf.d/99-ledger-persistent.conf <<'EOF'
[Journal]
Storage=persistent
SystemMaxUse=200M
EOF
chmod 0644 /etc/systemd/journald.conf.d/99-ledger-persistent.conf

mkdir -p /var/log/journal
systemd-tmpfiles --create --prefix /var/log/journal
systemctl restart systemd-journald.service
journalctl --flush

for _ in $(seq 1 10); do
  mid=$(cat /etc/machine-id)
  if systemctl is-active --quiet systemd-journald.service && [[ -f "/var/log/journal/${mid}/system.journal" ]]; then
    exit 0
  fi
  sleep 1
done

echo "persistent journald storage did not initialize in time" >&2
exit 1

#!/usr/bin/env bash
set -euo pipefail

instance_of() {
  printf '%s:linux/logging/persistent-journald-storage' "$SEV_NONCE" | sha256sum | cut -c1-12
}

INST=$(instance_of)

mkdir -p /var/lib/ledger
cat > /var/lib/ledger/node.meta <<EOF
role=phoenix-logger
instance=${INST}
EOF
chmod 0644 /var/lib/ledger/node.meta

# Start in volatile-only journald mode with no /var/log/journal directory.
rm -rf /etc/systemd/journald.conf.d
mkdir -p /etc/systemd/journald.conf.d
cat > /etc/systemd/journald.conf <<'EOF'
[Journal]
Storage=volatile
EOF
chmod 0644 /etc/systemd/journald.conf

rm -rf /var/log/journal
systemctl restart systemd-journald.service

for _ in $(seq 1 10); do
  if systemctl is-active --quiet systemd-journald.service && [[ ! -d /var/log/journal ]]; then
    exit 0
  fi
  sleep 1
done

echo "systemd-journald did not settle in volatile mode" >&2
exit 1

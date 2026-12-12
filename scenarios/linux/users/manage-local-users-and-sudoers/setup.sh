#!/usr/bin/env bash
set -euo pipefail

instance_of() {
  printf '%s:linux/users/manage-local-users-and-sudoers' "$SEV_NONCE" | sha256sum | cut -c1-12
}

INST=$(instance_of)

# Clean any leftover state from prior runs
rm -f /etc/sudoers.d/ledger-ops
rm -rf /srv/ledger-ops
if id wren-ops >/dev/null 2>&1; then
  userdel -r wren-ops >/dev/null 2>&1 || userdel wren-ops >/dev/null 2>&1 || true
fi
if getent group ledger-ops >/dev/null 2>&1; then
  groupdel ledger-ops >/dev/null 2>&1 || true
fi

# Provision collateral phoenix-api.service for live status checks
mkdir -p /etc/ledger
cat > /etc/ledger/phoenix-api.env <<EOF
LEDGER_SERVICE=phoenix-api
LEDGER_INSTANCE=${INST}
EOF
chmod 0644 /etc/ledger/phoenix-api.env

cat > /etc/systemd/system/phoenix-api.service <<'EOF'
[Unit]
Description=Ledger Phoenix API Service
After=network.target

[Service]
Type=simple
EnvironmentFile=/etc/ledger/phoenix-api.env
ExecStart=/bin/sh -c 'trap "exit 0" TERM INT; while true; do sleep 60; done'
Restart=on-failure

[Install]
WantedBy=multi-user.target
EOF
chmod 0644 /etc/systemd/system/phoenix-api.service

systemctl daemon-reload
systemctl enable --now phoenix-api.service

for _ in $(seq 1 15); do
  if systemctl is-active --quiet phoenix-api.service; then
    exit 0
  fi
  sleep 1
done

echo "phoenix-api.service failed to become active" >&2
systemctl status phoenix-api.service --no-pager >&2 || true
exit 1

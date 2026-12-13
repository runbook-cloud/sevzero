#!/usr/bin/env bash
set -euo pipefail

if ! getent group ledger-ops >/dev/null 2>&1; then
  groupadd ledger-ops
fi

if ! id wren-ops >/dev/null 2>&1; then
  useradd -m -s /bin/bash -G ledger-ops wren-ops
else
  usermod -s /bin/bash -aG ledger-ops wren-ops
fi
passwd -l wren-ops >/dev/null

mkdir -p /srv/ledger-ops
chown root:ledger-ops /srv/ledger-ops
chmod 2770 /srv/ledger-ops

cat > /etc/sudoers.d/ledger-ops <<'EOF'
wren-ops ALL=(root) NOPASSWD: /usr/bin/systemctl status phoenix-api
EOF
chown root:root /etc/sudoers.d/ledger-ops
chmod 0440 /etc/sudoers.d/ledger-ops

visudo -cf /etc/sudoers.d/ledger-ops

#!/usr/bin/env bash
set -euo pipefail

mkdir -p /etc/exports.d
cat > /etc/exports.d/ledger-export.exports <<'EOF'
/srv/ledger-export 127.0.0.1(rw,sync,no_subtree_check)
EOF

systemctl enable --now nfs-server.service
exportfs -ra

if ! awk '$2 == "/mnt/ledger-export" && $1 !~ /^#/ { found=1 } END { exit(found ? 0 : 1) }' /etc/fstab; then
  printf '127.0.0.1:/srv/ledger-export /mnt/ledger-export nfs4 defaults,_netdev 0 0\n' >> /etc/fstab
fi

systemctl daemon-reload
mount /mnt/ledger-export

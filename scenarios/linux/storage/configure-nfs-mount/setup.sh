#!/usr/bin/env bash
set -euo pipefail

export DEBIAN_FRONTEND=noninteractive

instance_of() {
  printf '%s:linux/storage/configure-nfs-mount' "$SEV_NONCE" | sha256sum | cut -c1-12
}

INST=$(instance_of)

if ! command -v exportfs >/dev/null 2>&1 || ! command -v mount.nfs4 >/dev/null 2>&1; then
  apt-get update -qq >/dev/null
  apt-get install -y -qq --no-install-recommends nfs-kernel-server nfs-common >/dev/null
fi

mkdir -p /srv/ledger-export /mnt/ledger-export
chown sev:sev /srv/ledger-export
chmod 0755 /srv/ledger-export /mnt/ledger-export

cat > /srv/ledger-export/ledger-export.meta <<EOF
service=phoenix-archive
instance=${INST}
EOF
chmod 0644 /srv/ledger-export/ledger-export.meta

# Ensure clean starting state: no mount, no export, nfs-server stopped and disabled.
umount /mnt/ledger-export >/dev/null 2>&1 || true
if [[ -f /etc/exports ]]; then
  grep -v '/srv/ledger-export' /etc/exports > /etc/exports.tmp || true
  mv /etc/exports.tmp /etc/exports
fi
rm -f /etc/exports.d/ledger-export.exports
if [[ -f /etc/fstab ]]; then
  grep -v '/mnt/ledger-export' /etc/fstab > /etc/fstab.tmp || true
  mv /etc/fstab.tmp /etc/fstab
fi

systemctl disable --now nfs-server.service >/dev/null 2>&1 || true
exportfs -ua >/dev/null 2>&1 || true

#!/usr/bin/env bash
# Reference solution for linux/disk/cascading-log-and-service.
set -euo pipefail

cat >/etc/ledger/dumper.conf <<'EOF'
# Controls verbose diagnostic dumps written by wren-dumper to /var/spool/ledger.
DEBUG_DUMP=0
EOF

rm -f /var/spool/ledger/debug-*.dump

cat >/etc/ledger/worker.conf <<'EOF'
# Working directory for phoenix-worker queue files.
WORK_DIR=/var/spool/ledger/active
EOF

nohup /usr/local/lib/ledger/phoenix-worker >/dev/null 2>&1 </dev/null &

for _ in $(seq 1 10); do
  if [ -s /var/run/ledger/worker.status ]; then
    exit 0
  fi
  sleep 1
done
exit 1

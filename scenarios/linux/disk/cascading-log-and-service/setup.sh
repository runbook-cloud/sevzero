#!/usr/bin/env bash
set -euo pipefail

cat >/etc/ledger/dumper.conf <<'EOF'
# Controls verbose diagnostic dumps written by wren-dumper to /var/spool/ledger.
DEBUG_DUMP=1
EOF

cat >/etc/ledger/worker.conf <<'EOF'
# Working directory for phoenix-worker queue files.
WORK_DIR=/var/spool/ledger/missing
EOF

# Pre-populate stale debug dumps so /var/spool/ledger starts well above the 5 MiB threshold.
for i in $(seq 1 15); do
  dd if=/dev/zero of="/var/spool/ledger/debug-seed-${i}.dump" bs=1M count=1 status=none
done

# Start the runaway dumper in the background.
nohup /usr/local/lib/ledger/wren-dumper >/dev/null 2>&1 </dev/null &

# Attempt to start phoenix-worker once so worker.log records the initial failure.
/usr/local/lib/ledger/phoenix-worker || true

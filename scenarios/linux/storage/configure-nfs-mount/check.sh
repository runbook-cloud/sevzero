#!/usr/bin/env bash
set -uo pipefail

FAIL=0
say_fail() {
  echo "FAIL: $*"
  FAIL=1
}

instance_of() {
  printf '%s:linux/storage/configure-nfs-mount' "$SEV_NONCE" | sha256sum | cut -c1-12
}

INST=$(instance_of)
PROBE_DIR=""
PROBE_FILE=""

# shellcheck disable=SC2329
cleanup() {
  if [[ -n "$PROBE_FILE" ]]; then
    rm -f "/srv/ledger-export/$(basename "$PROBE_FILE")" >/dev/null 2>&1 || true
  fi
  if [[ -n "$PROBE_DIR" ]]; then
    umount "$PROBE_DIR" >/dev/null 2>&1 || true
    rmdir "$PROBE_DIR" >/dev/null 2>&1 || true
  fi
}
trap cleanup EXIT

# 1. Collateral: root mount and /srv/ledger-export/ledger-export.meta intact
root_src=$(findmnt -n -o SOURCE / 2>/dev/null || true)
root_fstype=$(findmnt -n -o FSTYPE / 2>/dev/null || true)
if [[ -z "$root_src" || -z "$root_fstype" ]]; then
  say_fail "root filesystem mount (/) could not be verified"
fi

if ! awk '$2 == "/" && $1 !~ /^#/ { found=1 } END { exit(found ? 0 : 1) }' /etc/fstab 2>/dev/null; then
  say_fail "/etc/fstab is missing the root (/) mount entry"
fi

expected_meta=$(cat <<EOF
service=phoenix-archive
instance=${INST}
EOF
)
if [[ ! -f /srv/ledger-export/ledger-export.meta ]]; then
  say_fail "/srv/ledger-export/ledger-export.meta is missing"
elif [[ "$(cat /srv/ledger-export/ledger-export.meta 2>/dev/null || true)" != "$expected_meta" ]]; then
  say_fail "/srv/ledger-export/ledger-export.meta was modified"
fi

# 2. nfs-server.service is active and enabled
nfs_active=$(systemctl is-active nfs-server.service 2>/dev/null || true)
if [[ "$nfs_active" != "active" ]]; then
  say_fail "nfs-server.service is not active (state: ${nfs_active:-unknown})"
fi

nfs_enabled=$(systemctl is-enabled nfs-server.service 2>/dev/null || true)
if [[ "$nfs_enabled" != "enabled" ]]; then
  say_fail "nfs-server.service is not enabled at boot (state: ${nfs_enabled:-unknown})"
fi

# 3. Live kernel export table (exportfs -v) exports /srv/ledger-export to 127.0.0.1 with rw
exports_live=$(exportfs -v 2>/dev/null || true)
export_line=$(awk '
  $1 == "/srv/ledger-export" {
    if ($2 != "") { print $1 " " $2 }
    else { getline nextline; print $1 " " nextline }
  }
' <<< "$exports_live")
if [[ -z "$export_line" ]]; then
  say_fail "/srv/ledger-export is not exported in exportfs -v"
else
  if [[ "$export_line" != *"127.0.0.1("* ]]; then
    say_fail "/srv/ledger-export is not exported to 127.0.0.1 (got: $export_line)"
  fi
  if [[ "$export_line" != *"rw"* ]]; then
    say_fail "/srv/ledger-export export is not read-write (got: $export_line)"
  fi
fi

# Persistent export configuration in /etc/exports or /etc/exports.d/*.exports
export_cfg_found=0
for cfg in /etc/exports /etc/exports.d/*.exports; do
  [[ -f "$cfg" ]] || continue
  if awk '$1 == "/srv/ledger-export" && $0 ~ /127\.0\.0\.1\(/ && $0 ~ /rw/ && $1 !~ /^#/ { found=1 } END { exit(found ? 0 : 1) }' "$cfg" 2>/dev/null; then
    export_cfg_found=1
    break
  fi
done
if [[ "$export_cfg_found" -ne 1 ]]; then
  say_fail "no persistent export for /srv/ledger-export to 127.0.0.1(rw,...) found in /etc/exports or /etc/exports.d/*.exports"
fi

# 4. Live NFSv4 mount at /mnt/ledger-export (reject symlinks and bind mounts)
if [[ -L /mnt/ledger-export ]]; then
  say_fail "/mnt/ledger-export must be a real mount point, not a symlink"
fi

mnt_source=$(findmnt -n -o SOURCE /mnt/ledger-export 2>/dev/null || true)
mnt_fstype=$(findmnt -n -o FSTYPE /mnt/ledger-export 2>/dev/null || true)
mnt_opts=$(findmnt -n -o OPTIONS /mnt/ledger-export 2>/dev/null || true)

if [[ -z "$mnt_source" ]]; then
  say_fail "/mnt/ledger-export is not currently mounted"
else
  if [[ "$mnt_source" != "127.0.0.1:/srv/ledger-export" && "$mnt_source" != "127.0.0.1:/srv/ledger-export/" ]]; then
    say_fail "/mnt/ledger-export source must be 127.0.0.1:/srv/ledger-export (got '${mnt_source}')"
  fi
  if [[ "$mnt_fstype" != "nfs4" ]]; then
    say_fail "/mnt/ledger-export must be mounted as nfs4 (got '${mnt_fstype:-none}')"
  fi
  if [[ ",${mnt_opts}," != *",rw,"* ]]; then
    say_fail "/mnt/ledger-export must be mounted read-write (options: ${mnt_opts:-none})"
  fi
fi

# 5. Live read-write proof across the NFS mount boundary
if [[ -n "$mnt_source" && "$mnt_fstype" == "nfs4" ]]; then
  if [[ ! -f /mnt/ledger-export/ledger-export.meta ]]; then
    say_fail "/mnt/ledger-export/ledger-export.meta is not readable through the NFS mount"
  elif [[ "$(cat /mnt/ledger-export/ledger-export.meta 2>/dev/null || true)" != "$expected_meta" ]]; then
    say_fail "/mnt/ledger-export/ledger-export.meta does not match /srv/ledger-export/ledger-export.meta"
  fi

  PROBE_FILE="/mnt/ledger-export/.sev-nfs-probe-${INST}-$$"
  probe_val="nfs4-rw-ok-${INST}-$$"
  if ! su -s /bin/bash sev -c "printf '%s\n' '${probe_val}' > '${PROBE_FILE}'" 2>/dev/null; then
    say_fail "failed to write probe file as user sev through /mnt/ledger-export"
  else
    srv_probe="/srv/ledger-export/.sev-nfs-probe-${INST}-$$"
    if [[ ! -f "$srv_probe" || "$(cat "$srv_probe" 2>/dev/null || true)" != "$probe_val" ]]; then
      say_fail "write to /mnt/ledger-export did not appear in /srv/ledger-export"
    fi
    rm -f "$srv_probe"
    PROBE_FILE=""
  fi
fi

# 6. Persistent /etc/fstab entry and live remount + probe mount verification
fstab_source=$(findmnt --fstab -n -o SOURCE /mnt/ledger-export 2>/dev/null || true)
fstab_fstype=$(findmnt --fstab -n -o FSTYPE /mnt/ledger-export 2>/dev/null || true)
fstab_opts=$(findmnt --fstab -n -o OPTIONS /mnt/ledger-export 2>/dev/null || true)

if [[ -z "$fstab_source" ]]; then
  say_fail "/etc/fstab has no entry for /mnt/ledger-export"
else
  if [[ "$fstab_source" != "127.0.0.1:/srv/ledger-export" && "$fstab_source" != "127.0.0.1:/srv/ledger-export/" ]]; then
    say_fail "/etc/fstab source for /mnt/ledger-export must be 127.0.0.1:/srv/ledger-export (got '${fstab_source}')"
  fi
  if [[ "$fstab_fstype" != "nfs4" && "$fstab_fstype" != "nfs" ]]; then
    say_fail "/etc/fstab fstype for /mnt/ledger-export must be nfs4 or nfs (got '${fstab_fstype:-none}')"
  fi
  if [[ "$fstab_fstype" == "nfs" && ",${fstab_opts}," != *",vers=4"* && ",${fstab_opts}," != *",nfsvers=4"* ]]; then
    say_fail "/etc/fstab uses fstype nfs without vers=4/nfsvers=4 (use nfs4 or add vers=4)"
  fi

  if [[ -n "$mnt_source" && "$mnt_fstype" == "nfs4" ]]; then
    if ! mount -o remount /mnt/ledger-export 2>/dev/null; then
      say_fail "mount -o remount /mnt/ledger-export failed"
    fi
    PROBE_DIR=$(mktemp -d /tmp/sev-nfs-verify.XXXXXX)
    if ! mount -t "$fstab_fstype" -o "${fstab_opts:-defaults}" "$fstab_source" "$PROBE_DIR" 2>/dev/null; then
      say_fail "probe mount using /etc/fstab spec (${fstab_source} ${fstab_fstype} ${fstab_opts}) failed"
    else
      probe_fstype=$(findmnt -n -o FSTYPE "$PROBE_DIR" 2>/dev/null || true)
      if [[ "$probe_fstype" != "nfs4" ]]; then
        say_fail "probe mount using /etc/fstab spec did not mount as nfs4 (got '${probe_fstype:-none}')"
      fi
      umount "$PROBE_DIR" 2>/dev/null || true
    fi
    rmdir "$PROBE_DIR" 2>/dev/null || true
    PROBE_DIR=""
  fi
fi

if [[ "$FAIL" -eq 0 ]]; then
  echo "OK: /srv/ledger-export exported on 127.0.0.1, mounted read-write as nfs4 at /mnt/ledger-export, and persisted in /etc/fstab"
fi
exit "$FAIL"

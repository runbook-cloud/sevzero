#!/usr/bin/env bash
# Sets up k8s/rbac/guided-rbac-audit: deploys ledger-config, ledger-secrets,
# ServiceAccount wren-reader, and Deployment wren-reader with no RBAC binding.
# Waits for the 403 Forbidden symptom.
# Runs on the host with kubectl only, written for bash 3.2.
set -euo pipefail

: "${KUBECONFIG:?KUBECONFIG must be set}"
: "${SEV_SCENARIO_DIR:?SEV_SCENARIO_DIR must be set}"
: "${SEV_NONCE:?SEV_NONCE must be set}"
cd "$SEV_SCENARIO_DIR"

NS=ledger
DEADLINE=$(( $(date +%s) + 270 ))
budget() {
  local want=$1 left
  left=$(( DEADLINE - $(date +%s) ))
  if [ "$left" -lt 1 ]; then left=1; fi
  if [ "$left" -lt "$want" ]; then echo "$left"; else echo "$want"; fi
}
k() { kubectl --request-timeout=60s "$@"; }
mark() { echo "setup: +$SECONDS""s $*"; }
die() {
  echo "setup: $*" >&2
  kubectl --request-timeout=10s -n "$NS" get all,sa,configmap,secret >&2 || true
  kubectl --request-timeout=10s -n "$NS" get events --sort-by=.lastTimestamp 2>/dev/null | tail -n 15 >&2 || true
  exit 1
}
hash_uid() {
  local digest
  if command -v sha256sum >/dev/null 2>&1; then
    digest=$(printf '%s:%s' "$1" "$SEV_NONCE" | sha256sum)
  else
    digest=$(printf '%s:%s' "$1" "$SEV_NONCE" | shasum -a 256)
  fi
  printf '%s' "${digest%% *}"
}

k apply -f manifests/00-namespace.yaml >/dev/null || die "could not create namespace"
k apply -f manifests/10-ledger-config.yaml >/dev/null || die "could not apply ledger-config"
k apply -f manifests/20-ledger-secrets.yaml >/dev/null || die "could not apply ledger-secrets"
k apply -f manifests/30-wren-reader.yaml >/dev/null || die "could not apply wren-reader"

cm_uid=$(k -n "$NS" get configmap ledger-config -o jsonpath='{.metadata.uid}') \
  || die "could not read ledger-config uid"
sec_uid=$(k -n "$NS" get secret ledger-secrets -o jsonpath='{.metadata.uid}') \
  || die "could not read ledger-secrets uid"
sa_uid=$(k -n "$NS" get serviceaccount wren-reader -o jsonpath='{.metadata.uid}') \
  || die "could not read wren-reader ServiceAccount uid"
dep_uid=$(k -n "$NS" get deploy wren-reader -o jsonpath='{.metadata.uid}') \
  || die "could not read wren-reader Deployment uid"

k annotate namespace "$NS" \
  "ledger.internal/cm-uid-hash=$(hash_uid "$cm_uid")" \
  "ledger.internal/sec-uid-hash=$(hash_uid "$sec_uid")" \
  "ledger.internal/sa-uid-hash=$(hash_uid "$sa_uid")" \
  "ledger.internal/reader-uid-hash=$(hash_uid "$dep_uid")" \
  --overwrite >/dev/null \
  || die "could not annotate namespace with object uid hashes"

kubectl -n "$NS" rollout status deploy/wren-reader --timeout="$(budget 150)s" >/dev/null \
  || die "wren-reader did not roll out"

# Wait for the symptom: wren-reader logs 403 Forbidden.
while [ "$(date +%s)" -lt "$DEADLINE" ]; do
  if k -n "$NS" logs deploy/wren-reader --tail=5 2>/dev/null | grep '403 Forbidden: cannot read configmap ledger-config' >/dev/null; then
    mark "wren-reader is running and logging 403 Forbidden"
    exit 0
  fi
  sleep 2
done

die "symptom never appeared (wren-reader did not log 403 Forbidden)"

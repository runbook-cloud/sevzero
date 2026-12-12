#!/usr/bin/env bash
# Sets up k8s/workloads/guided-pod-debug: deploys phoenix-worker with an invalid
# WORKER_PORT env var (causing CrashLoopBackOff), its ClusterIP Service, and
# caller phoenix-gateway. Waits for the CrashLoopBackOff and unreachable symptoms.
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
  kubectl --request-timeout=10s -n "$NS" get all,endpoints >&2 || true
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
k apply -f manifests/10-phoenix-worker.yaml >/dev/null || die "could not apply phoenix-worker"
k apply -f manifests/20-phoenix-worker-svc.yaml >/dev/null || die "could not apply phoenix-worker Service"
k apply -f manifests/30-phoenix-gateway.yaml >/dev/null || die "could not apply phoenix-gateway"

worker_uid=$(k -n "$NS" get deploy phoenix-worker -o jsonpath='{.metadata.uid}') \
  || die "could not read phoenix-worker Deployment uid"
[ -n "$worker_uid" ] || die "phoenix-worker Deployment uid is empty"
svc_uid=$(k -n "$NS" get svc phoenix-worker -o jsonpath='{.metadata.uid}') \
  || die "could not read phoenix-worker Service uid"
[ -n "$svc_uid" ] || die "phoenix-worker Service uid is empty"
gw_uid=$(k -n "$NS" get deploy phoenix-gateway -o jsonpath='{.metadata.uid}') \
  || die "could not read phoenix-gateway Deployment uid"
[ -n "$gw_uid" ] || die "phoenix-gateway Deployment uid is empty"

worker_uid_hash=$(hash_uid "$worker_uid")
svc_uid_hash=$(hash_uid "$svc_uid")
gw_uid_hash=$(hash_uid "$gw_uid")
k annotate namespace "$NS" \
  "ledger.internal/worker-uid-hash=$worker_uid_hash" \
  "ledger.internal/svc-uid-hash=$svc_uid_hash" \
  "ledger.internal/gateway-uid-hash=$gw_uid_hash" \
  --overwrite >/dev/null \
  || die "could not annotate namespace with object uid hashes"

kubectl -n "$NS" rollout status deploy/phoenix-gateway --timeout="$(budget 150)s" >/dev/null \
  || die "phoenix-gateway did not roll out"

# Wait for the symptom: phoenix-worker enters CrashLoopBackOff with the bad port
# error in its logs and phoenix-gateway logs unreachable.
while [ "$(date +%s)" -lt "$DEADLINE" ]; do
  wait_reason=$(k -n "$NS" get pods -l app=phoenix-worker -o jsonpath='{.items[0].status.containerStatuses[0].state.waiting.reason}' 2>/dev/null || true)
  restarts=$(k -n "$NS" get pods -l app=phoenix-worker -o jsonpath='{.items[0].status.containerStatuses[0].restartCount}' 2>/dev/null || true)
  if { [ "$wait_reason" = "CrashLoopBackOff" ] || [ "${restarts:-0}" -ge 1 ]; } \
    && k -n "$NS" logs deploy/phoenix-worker 2>/dev/null | grep 'not-a-port' >/dev/null \
    && k -n "$NS" logs deploy/phoenix-gateway --tail=5 2>/dev/null | grep 'phoenix-worker unreachable' >/dev/null; then
    mark "phoenix-worker is crashing on bad WORKER_PORT and phoenix-gateway logs unreachable"
    exit 0
  fi
  sleep 2
done

die "symptom never appeared (phoenix-worker did not crash or phoenix-gateway did not log unreachable)"

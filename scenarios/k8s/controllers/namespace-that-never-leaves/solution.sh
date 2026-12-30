#!/usr/bin/env bash
# Reference fix for k8s/controllers/namespace-that-never-leaves:
# 1. Delete the decommissioned unavailable APIService v1alpha1.legacy.wren.internal.
# 2. Grant least-privilege patch permission on settlementarchives to
#    ClusterRole wren-archiver so wren-archiver removes the finalizer on
#    ledger-staging/q3-close and Kubernetes finishes deleting ledger-staging.
set -euo pipefail

: "${KUBECONFIG:?KUBECONFIG must be set}"

kubectl --request-timeout=30s delete apiservice v1alpha1.legacy.wren.internal >/dev/null

kubectl --request-timeout=30s patch clusterrole wren-archiver --type=json \
  -p '[{"op":"add","path":"/rules/0/verbs/-","value":"patch"}]' >/dev/null

gone=0
for _ in $(seq 1 45); do
  if ! kubectl --request-timeout=20s get ns ledger-staging >/dev/null 2>&1; then
    gone=1
    break
  fi
  sleep 2
done
[ "$gone" -eq 1 ] || {
  echo "solution: namespace ledger-staging is still present" >&2
  kubectl --request-timeout=10s get ns ledger-staging -o yaml >&2 || true
  exit 1
}

# Confirm wren-archiver completes a clean reconcile pass and renews its heartbeat.
hb_before=$(kubectl --request-timeout=20s -n wren get lease wren-archiver-heartbeat -o jsonpath='{.spec.renewTime}' 2>/dev/null || true)
renewed=0
for _ in $(seq 1 12); do
  hb_now=$(kubectl --request-timeout=20s -n wren get lease wren-archiver-heartbeat -o jsonpath='{.spec.renewTime}' 2>/dev/null || true)
  if [ -n "$hb_now" ] && [ "$hb_now" != "$hb_before" ]; then
    renewed=1
    break
  fi
  sleep 2
done
[ "$renewed" -eq 1 ] || {
  echo "solution: wren-archiver did not renew heartbeat lease after recovery" >&2
  exit 1
}

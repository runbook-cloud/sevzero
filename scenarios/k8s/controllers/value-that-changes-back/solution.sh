#!/usr/bin/env bash
# Reference fix for k8s/controllers/value-that-changes-back:
# 1. Narrow wren-guard-policy LABEL_SELECTOR to sandbox workloads only
#    (profile=sandbox) while preserving MAX_REPLICAS=1 for phoenix-sandbox.
# 2. Update ReleaseSpec/phoenix-api in namespace wren to replicas: 3 so
#    wren-sync reconciles deploy/phoenix-api to 3 replicas cleanly.
set -euo pipefail

: "${KUBECONFIG:?KUBECONFIG must be set}"

kubectl --request-timeout=30s -n wren patch cm wren-guard-policy --type=merge \
  -p '{"data":{"LABEL_SELECTOR":"profile=sandbox"}}' >/dev/null

kubectl --request-timeout=30s -n wren patch releasespec phoenix-api --type=merge \
  -p '{"spec":{"replicas":3}}' >/dev/null

ready=0
for _ in $(seq 1 30); do
  rs=$(kubectl --request-timeout=20s -n wren get releasespec phoenix-api \
    -o jsonpath='{.metadata.generation}|{.status.observedGeneration}|{.status.phase}|{.status.appliedReplicas}' 2>/dev/null || true)
  dep=$(kubectl --request-timeout=20s -n ledger get deploy phoenix-api \
    -o jsonpath='{.spec.replicas}|{.status.availableReplicas}|{.status.readyReplicas}|{.status.updatedReplicas}' 2>/dev/null || true)
  IFS='|' read -r gen obs phase applied <<EOT
$rs
EOT
  if [ -n "$gen" ] && [ "$gen" = "$obs" ] && [ "$phase" = "Synced" ] && [ "$applied" = "3" ] && [ "$dep" = "3|3|3|3" ]; then
    ready=1
    break
  fi
  sleep 2
done
[ "$ready" -eq 1 ] || {
  echo "solution: phoenix-api did not settle at 3 synced replicas (rs=${rs:-none} dep=${dep:-none})" >&2
  exit 1
}

# Wait across two full reconcile intervals to confirm stability.
sleep 8
dep_after=$(kubectl --request-timeout=20s -n ledger get deploy phoenix-api \
  -o jsonpath='{.spec.replicas}|{.status.availableReplicas}|{.status.readyReplicas}|{.status.updatedReplicas}')
[ "$dep_after" = "3|3|3|3" ] || {
  echo "solution: phoenix-api drifted after recovery (${dep_after})" >&2
  exit 1
}

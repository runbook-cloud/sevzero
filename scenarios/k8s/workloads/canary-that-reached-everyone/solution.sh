#!/usr/bin/env bash
# Reference solution for k8s/workloads/canary-that-reached-everyone.
# Uses plain kubectl only (no kubectl-argo-rollouts plugin required):
#   1. Tighten AnalysisTemplate/phoenix-canary-check successCondition from
#      "result <= 5" to "result <= 0.05" so error_rate ratios > 5% fail.
#   2. Patch Rollout/phoenix-api in place to target phoenix-api-canary during
#      canary analysis and roll SERVE_PORT_8080 back to known-good 1.4.2.
#   3. Wait for Rollout/phoenix-api to complete canary analysis and return to
#      Healthy at 4/4 available replicas serving 1.4.2.
set -euo pipefail

: "${KUBECONFIG:?KUBECONFIG must be set}"

kubectl --request-timeout=30s -n ledger patch analysistemplate phoenix-canary-check --type=json -p \
  '[{"op":"replace","path":"/spec/metrics/0/successCondition","value":"result <= 0.05"}]' \
  >/dev/null

kubectl --request-timeout=30s -n ledger patch rollout phoenix-api --type=json -p \
  '[
    {"op":"replace","path":"/spec/strategy/canary/steps/2/analysis/args/0/value","value":"phoenix-api-canary"},
    {"op":"replace","path":"/spec/template/spec/containers/0/env/0/value","value":"{\"release\":\"1.4.2\",\"status\":\"ok\",\"error_rate\":0.00}"}
  ]' >/dev/null

for _ in $(seq 1 60); do
  state=$(kubectl --request-timeout=20s -n ledger get rollout phoenix-api \
    -o jsonpath='{.status.phase}|{.status.availableReplicas}|{.status.stableRS}|{.status.currentPodHash}' 2>/dev/null || true)
  phase=$(printf '%s' "$state" | awk -F'|' '{print $1}')
  avail=$(printf '%s' "$state" | awk -F'|' '{print $2}')
  stable=$(printf '%s' "$state" | awk -F'|' '{print $3}')
  curr=$(printf '%s' "$state" | awk -F'|' '{print $4}')
  if [ "$phase" = "Healthy" ] && [ "$avail" = "4" ] && [ -n "$stable" ] && [ "$stable" = "$curr" ]; then
    pod=$(kubectl --request-timeout=20s -n ledger get pods -l app=phoenix-web \
      -o jsonpath='{range .items[*]}{.metadata.name}|{.metadata.deletionTimestamp}|{.status.phase}{"\n"}{end}' \
      | awk -F'|' '$2 == "" && $3 == "Running" {print $1; exit}')
    body=$(kubectl --request-timeout=20s -n ledger exec "$pod" -- \
      curl -sS --max-time 2 http://phoenix-api.ledger.svc.cluster.local:8080/api/v1/ledger 2>/dev/null || true)
    if printf '%s' "$body" | grep '"release":"1.4.2"' | grep '"status":"ok"' >/dev/null; then
      exit 0
    fi
  fi
  sleep 2
done

echo "solution: Rollout phoenix-api did not return to Healthy 1.4.2 within timeout (state=${state:-none})" >&2
kubectl --request-timeout=10s -n ledger get analysisruns -o wide >&2 || true
exit 1

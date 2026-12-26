#!/usr/bin/env bash
# Reference solution for k8s/workloads/cascading-oom-pdb-stall.
set -euo pipefail

: "${KUBECONFIG:?KUBECONFIG must be set}"

kubectl --request-timeout=60s -n ledger patch deploy phoenix-api --type=strategic -p '{
  "spec": {
    "template": {
      "spec": {
        "containers": [
          {
            "name": "api",
            "resources": {
              "requests": {"cpu": "10m", "memory": "32Mi"},
              "limits": {"cpu": "200m", "memory": "128Mi"}
            }
          }
        ]
      }
    }
  }
}' >/dev/null

kubectl --request-timeout=60s -n ledger patch pdb phoenix-api-pdb --type=merge -p '{"spec":{"minAvailable":1}}' >/dev/null

kubectl --request-timeout=120s -n ledger rollout status deploy/phoenix-api --timeout=120s >/dev/null

for _ in $(seq 1 20); do
  allowed=$(kubectl --request-timeout=20s -n ledger get pdb phoenix-api-pdb -o jsonpath='{.status.disruptionsAllowed}' 2>/dev/null || true)
  if [ -n "$allowed" ] && [ "$allowed" -ge 1 ]; then
    exit 0
  fi
  sleep 2
done
exit 1

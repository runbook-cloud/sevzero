#!/usr/bin/env bash
# Reference fix for k8s/control-plane/telemetry-api-storm:
# 1. Throttle wren-telemetry via ConfigMap wren-telemetry-config (safe interval,
#    low concurrency, watch-cache resourceVersion=0) and roll out ds/wren-telemetry.
# 2. Scope FlowSchema wren-shared-api to wren-telemetry only so namespace ledger
#    is no longer starved by telemetry's priority pool.
# 3. Wait for both phoenix-web and wren-telemetry to log healthy 200 responses.
set -euo pipefail

: "${KUBECONFIG:?KUBECONFIG must be set}"

kubectl -n wren patch configmap wren-telemetry-config --type=merge -p '{
  "data": {
    "POLL_INTERVAL_SECONDS": "15",
    "CONCURRENCY": "1",
    "RESOURCE_VERSION": "0"
  }
}'

kubectl -n wren rollout restart ds/wren-telemetry
kubectl -n wren rollout status ds/wren-telemetry --timeout=120s

kubectl patch flowschema wren-shared-api --type=merge -p '{
  "spec": {
    "rules": [
      {
        "subjects": [
          {
            "kind": "ServiceAccount",
            "serviceAccount": {
              "name": "wren-telemetry",
              "namespace": "wren"
            }
          }
        ],
        "resourceRules": [
          {
            "verbs": ["*"],
            "apiGroups": ["*"],
            "resources": ["*"],
            "namespaces": ["*"],
            "clusterScope": true
          }
        ]
      }
    ]
  }
}'

web_ok=0
tel_ok=0
for _ in $(seq 1 30); do
  if kubectl -n ledger logs deploy/phoenix-web --tail=2 2>/dev/null | grep 'ok: discovery=200 api=200' >/dev/null; then
    web_ok=1
  fi
  tel_pod=$(kubectl -n wren get pods -l app=wren-telemetry \
    -o jsonpath='{range .items[*]}{.metadata.name}|{.metadata.deletionTimestamp}|{.status.phase}{"\n"}{end}' 2>/dev/null \
    | awk -F'|' '$2 == "" && $3 == "Running" {print $1; exit}')
  if [ -n "$tel_pod" ]; then
    if kubectl -n wren logs "$tel_pod" --tail=2 2>/dev/null | grep 'ok: telemetry list=200' >/dev/null; then
      tel_ok=1
    fi
  fi
  if [ "$web_ok" -eq 1 ] && [ "$tel_ok" -eq 1 ]; then
    exit 0
  fi
  sleep 2
done

echo "solution: workloads did not recover (web_ok=$web_ok tel_ok=$tel_ok)" >&2
exit 1

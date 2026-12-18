#!/usr/bin/env bash
# Reference fix for k8s/networking/dns-retry-storm:
# 1. Stop ndots:5 search-path amplification on phoenix-web by setting ndots:2.
# 2. Restore a safe, bounded memory limit (170Mi) and 2 replicas on CoreDNS.
# 3. Wait for CoreDNS, phoenix-web, and phoenix-worker to recover cleanly.
set -euo pipefail

: "${KUBECONFIG:?KUBECONFIG must be set}"

kubectl -n ledger patch deploy phoenix-web --type=strategic -p '{
  "spec": {
    "template": {
      "spec": {
        "dnsConfig": {
          "options": [
            {"name": "ndots", "value": "2"}
          ]
        }
      }
    }
  }
}'

kubectl -n kube-system patch deploy coredns --type=strategic -p '{
  "spec": {
    "replicas": 2,
    "template": {
      "spec": {
        "containers": [
          {
            "name": "coredns",
            "resources": {
              "requests": {"memory": "70Mi"},
              "limits": {"memory": "170Mi"}
            }
          }
        ]
      }
    }
  }
}'

kubectl -n kube-system rollout status deploy/coredns --timeout=120s
kubectl -n ledger rollout status deploy/phoenix-web --timeout=120s

# Wait for both phoenix-web (new pod) and bystander phoenix-worker to log ok.
web_ok=0
worker_ok=0
for _ in $(seq 1 30); do
  web_pod=$(kubectl -n ledger get pods -l app=phoenix-web \
    -o jsonpath='{range .items[*]}{.metadata.name}|{.metadata.deletionTimestamp}|{.status.phase}{"\n"}{end}' 2>/dev/null \
    | awk -F'|' '$2 == "" && $3 == "Running" {print $1; exit}')
  if [ -n "$web_pod" ]; then
    if kubectl -n ledger logs "$web_pod" --tail=2 2>/dev/null | grep 'ok: partner=200 api=200' >/dev/null; then
      web_ok=1
    fi
  fi
  if kubectl -n ledger logs deploy/phoenix-worker --tail=2 2>/dev/null | grep 'ok: phoenix-api answered' >/dev/null; then
    worker_ok=1
  fi
  if [ "$web_ok" -eq 1 ] && [ "$worker_ok" -eq 1 ]; then
    exit 0
  fi
  sleep 3
done

echo "solution: workloads did not recover (web_ok=$web_ok worker_ok=$worker_ok)" >&2
exit 1

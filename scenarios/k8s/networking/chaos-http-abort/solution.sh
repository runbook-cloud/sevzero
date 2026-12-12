#!/usr/bin/env bash
# Reference fix: remove the leftover game-day HTTPChaos through Chaos Mesh's
# own interface. Deleting it lets the finalizer unwind the PodHttpChaos tproxy
# rules on phoenix-gateway.
set -euo pipefail

: "${KUBECONFIG:?KUBECONFIG must be set}"

kubectl -n gameday delete httpchaos gameday-gateway-abort --timeout=90s

for _ in $(seq 1 20); do
  if kubectl --request-timeout=30s -n ledger logs deploy/phoenix-web --tail=3 2>/dev/null \
    | awk '$2 == "ok" && $3 == "200" { n++ } END { exit !(NR == 3 && n == 3) }'; then
    exit 0
  fi
  sleep 3
done
echo "solution: phoenix-web did not recover" >&2
kubectl --request-timeout=30s -n ledger logs deploy/phoenix-web --tail=5 >&2 || true
exit 1

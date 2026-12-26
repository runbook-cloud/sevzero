#!/usr/bin/env bash
# Reference solution for k8s/networking/cascading-dns-and-service.
set -euo pipefail

: "${KUBECONFIG:?KUBECONFIG must be set}"

kubectl --request-timeout=60s -n ledger patch svc phoenix-api --type=merge -p '{"spec":{"selector":{"app":"phoenix-api"}}}' >/dev/null
kubectl --request-timeout=60s -n ledger patch deploy phoenix-web --type=json -p '[
  {"op":"replace","path":"/spec/template/spec/dnsPolicy","value":"ClusterFirst"},
  {"op":"remove","path":"/spec/template/spec/dnsConfig"}
]' >/dev/null

kubectl --request-timeout=120s -n ledger rollout status deploy/phoenix-web --timeout=120s >/dev/null

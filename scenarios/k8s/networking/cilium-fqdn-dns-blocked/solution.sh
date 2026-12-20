#!/usr/bin/env bash
# Reference fix for k8s/networking/cilium-fqdn-dns-blocked:
# Enables Cilium L7 DNS visibility (rules.dns) on the port-53 egress rule in
# CiliumNetworkPolicy web-fqdn-egress so Cilium learns the resolved IP for
# api.partner.internal while keeping vault.partner.internal blocked.
set -euo pipefail

: "${KUBECONFIG:?KUBECONFIG must be set}"
NS=ledger

kubectl --request-timeout=60s -n "$NS" patch ciliumnetworkpolicy web-fqdn-egress --type=json -p '[
  {
    "op": "add",
    "path": "/spec/egress/0/toPorts/0/rules",
    "value": {
      "dns": [
        {"matchPattern": "*"}
      ]
    }
  }
]' >/dev/null

for _ in $(seq 1 35); do
  web_pod=$(kubectl --request-timeout=20s -n "$NS" get pods -l app=phoenix-web \
    -o jsonpath='{range .items[*]}{.metadata.name}|{.metadata.deletionTimestamp}|{.status.phase}{"\n"}{end}' 2>/dev/null \
    | awk -F'|' '$2 == "" && $3 == "Running" {print $1; exit}')
  if [ -n "$web_pod" ]; then
    lines=$(kubectl --request-timeout=20s -n "$NS" logs "$web_pod" --tail=2 2>/dev/null || true)
    good=$(printf '%s\n' "$lines" | grep -c 'api=200 vault=000$' || true)
    if [ "$good" -eq 2 ]; then
      exit 0
    fi
  fi
  sleep 3
done

echo "solution: phoenix-web did not recover expected egress behavior (api=200 vault=000)" >&2
kubectl --request-timeout=20s -n "$NS" logs deploy/phoenix-web --tail=5 >&2 || true
kubectl --request-timeout=20s -n "$NS" describe ciliumnetworkpolicy web-fqdn-egress >&2 || true
exit 1

#!/usr/bin/env bash
# Reference solution for k8s/networking/cilium-l7-policy-mismatch.
# Used only by sev validate.
set -euo pipefail

: "${KUBECONFIG:?KUBECONFIG must be set}"
NS=ledger

kubectl --request-timeout=60s -n "$NS" patch ciliumnetworkpolicy api-l7-ingress --type=merge -p '{
  "spec": {
    "ingress": [
      {
        "fromEndpoints": [
          {
            "matchLabels": {
              "app": "phoenix-web"
            }
          }
        ],
        "toPorts": [
          {
            "ports": [
              {
                "port": "8080",
                "protocol": "TCP"
              }
            ],
            "rules": {
              "http": [
                {
                  "method": "GET",
                  "path": "/hostname"
                }
              ]
            }
          }
        ]
      }
    ]
  }
}' >/dev/null

web=""
probe=""
for _ in $(seq 1 40); do
  web=$(kubectl --request-timeout=20s -n "$NS" logs deploy/phoenix-web --tail=1 2>/dev/null || true)
  probe=$(kubectl --request-timeout=20s -n "$NS" logs deploy/phoenix-probe --tail=1 2>/dev/null || true)
  case "$web|$probe" in
    *'hostname=200 clientip=403 post=403|'*'hostname=000') exit 0 ;;
  esac
  sleep 3
done

echo "solution: callers did not converge (web: $web; probe: $probe)" >&2
kubectl --request-timeout=20s -n "$NS" describe ciliumnetworkpolicy api-l7-ingress >&2 || true
exit 1

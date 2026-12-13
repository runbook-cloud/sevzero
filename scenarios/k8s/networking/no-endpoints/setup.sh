#!/usr/bin/env bash
# Applies the manifests and waits until phoenix-web reports the failure.
set -euo pipefail

: "${KUBECONFIG:?KUBECONFIG must be set}"
: "${SEV_SCENARIO_DIR:?SEV_SCENARIO_DIR must be set}"
: "${SEV_NONCE:?SEV_NONCE must be set}"
cd "$SEV_SCENARIO_DIR"

sha256_str() {
  if command -v sha256sum >/dev/null 2>&1; then
    printf '%s' "$1" | sha256sum | awk '{print $1}'
  else
    printf '%s' "$1" | shasum -a 256 | awk '{print $1}'
  fi
}

kubectl apply -f manifests/
api_uid=$(kubectl -n ledger get deploy phoenix-api -o jsonpath='{.metadata.uid}')
web_uid=$(kubectl -n ledger get deploy phoenix-web -o jsonpath='{.metadata.uid}')
kubectl annotate ns/ledger \
  "sevzero.dev/api-uid-hash=$(sha256_str "${api_uid}:${SEV_NONCE}")" \
  "sevzero.dev/web-uid-hash=$(sha256_str "${web_uid}:${SEV_NONCE}")" \
  --overwrite
kubectl -n ledger rollout status deploy/phoenix-api --timeout=180s

for _ in $(seq 1 60); do
  if kubectl -n ledger logs deploy/phoenix-web --tail=5 2>/dev/null | grep 'unreachable' >/dev/null; then
    exit 0
  fi
  sleep 3
done
echo "setup: phoenix-web never reported the failure" >&2
kubectl -n ledger get pods >&2 || true
exit 1

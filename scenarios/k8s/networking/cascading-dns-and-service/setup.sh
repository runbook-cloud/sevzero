#!/usr/bin/env bash
set -euo pipefail

: "${KUBECONFIG:?KUBECONFIG must be set}"
: "${SEV_NONCE:?SEV_NONCE must be set}"
: "${SEV_SCENARIO_DIR:?SEV_SCENARIO_DIR must be set}"

hash_uid() {
  if command -v sha256sum >/dev/null 2>&1; then
    printf '%s' "${1}:${SEV_NONCE}" | sha256sum | awk '{print $1}'
  else
    printf '%s' "${1}:${SEV_NONCE}" | shasum -a 256 | awk '{print $1}'
  fi
}

kubectl --request-timeout=60s apply -f "$SEV_SCENARIO_DIR/manifests/" >/dev/null
kubectl --request-timeout=120s -n ledger rollout status deploy/phoenix-api --timeout=120s >/dev/null
kubectl --request-timeout=120s -n ledger rollout status deploy/phoenix-web --timeout=120s >/dev/null

api_uid=$(kubectl --request-timeout=20s -n ledger get deploy phoenix-api -o jsonpath='{.metadata.uid}')
svc_uid=$(kubectl --request-timeout=20s -n ledger get svc phoenix-api -o jsonpath='{.metadata.uid}')
web_uid=$(kubectl --request-timeout=20s -n ledger get deploy phoenix-web -o jsonpath='{.metadata.uid}')

kubectl --request-timeout=20s annotate ns ledger --overwrite \
  "sevzero.dev/api-uid-hash=$(hash_uid "$api_uid")" \
  "sevzero.dev/svc-uid-hash=$(hash_uid "$svc_uid")" \
  "sevzero.dev/web-uid-hash=$(hash_uid "$web_uid")" >/dev/null

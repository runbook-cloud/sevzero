#!/usr/bin/env bash
# Applies the manifests and waits until the ReplicaSet has recorded the
# quota rejection.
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
batch_uid=$(kubectl -n ledger get deploy phoenix-batch -o jsonpath='{.metadata.uid}')
kubectl -n ledger annotate deploy/phoenix-batch "sevzero.dev/uid-hash=$(sha256_str "${batch_uid}:${SEV_NONCE}")" --overwrite

for _ in $(seq 1 30); do
  if kubectl -n ledger get events --field-selector reason=FailedCreate -o jsonpath='{.items[*].message}' 2>/dev/null | grep 'exceeded quota' >/dev/null; then
    exit 0
  fi
  sleep 2
done
echo "setup: the quota rejection was not recorded" >&2
kubectl -n ledger get events >&2 || true
exit 1

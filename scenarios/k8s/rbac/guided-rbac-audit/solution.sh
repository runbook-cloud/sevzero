#!/usr/bin/env bash
# Reference solution for k8s/rbac/guided-rbac-audit.
# Runs on the host with kubectl only, written for bash 3.2.
set -euo pipefail

: "${KUBECONFIG:?KUBECONFIG must be set}"

NS=ledger
k() { kubectl --request-timeout=60s "$@"; }

# Step 1: record the denied action in rbac-audit-notes.
k -n "$NS" create configmap rbac-audit-notes --from-literal=denied_action=get-configmaps --dry-run=client -o yaml | k apply -f - >/dev/null

# Step 2: create least-privilege Role and RoleBinding for wren-reader.
k -n "$NS" create role wren-reader-role --verb=get,list --resource=configmaps --dry-run=client -o yaml | k apply -f - >/dev/null
k -n "$NS" create rolebinding wren-reader-binding --role=wren-reader-role --serviceaccount=ledger:wren-reader --dry-run=client -o yaml | k apply -f - >/dev/null

# Step 3: wait for wren-reader pod to log 200 OK.
i=0
while [ "$i" -lt 20 ]; do
  if k -n "$NS" logs deploy/wren-reader --tail=5 2>/dev/null | grep '200 OK: read configmap ledger-config' >/dev/null; then
    exit 0
  fi
  sleep 3
  i=$((i + 1))
done

echo "solution: wren-reader never logged 200 OK" >&2
exit 1

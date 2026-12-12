#!/usr/bin/env bash
# Reference solution for k8s/workloads/guided-pod-debug.
# Runs on the host with kubectl only, written for bash 3.2.
set -euo pipefail

: "${KUBECONFIG:?KUBECONFIG must be set}"

NS=ledger
k() { kubectl --request-timeout=60s "$@"; }

# Step 1: inspect CrashLoopBackOff logs and record the invalid WORKER_PORT value.
k -n "$NS" create configmap debug-notes --from-literal=bad_port=not-a-port --dry-run=client -o yaml | k apply -f - >/dev/null

# Step 2: fix WORKER_PORT in place and wait for rollout.
k -n "$NS" set env deploy/phoenix-worker WORKER_PORT=8080 >/dev/null
kubectl -n "$NS" rollout status deploy/phoenix-worker --timeout=120s >/dev/null

# Step 3: wait for ready endpoint and live traffic from phoenix-gateway.
i=0
while [ "$i" -lt 20 ]; do
  ep_ips=$(k -n "$NS" get endpoints phoenix-worker -o jsonpath='{.subsets[*].addresses[*].ip}' 2>/dev/null || true)
  if [ -n "$ep_ips" ] \
    && k -n "$NS" logs deploy/phoenix-gateway --tail=5 2>/dev/null | grep 'ok: phoenix-worker answered' >/dev/null; then
    exit 0
  fi
  sleep 3
  i=$((i + 1))
done

echo "solution: phoenix-gateway never logged a 200 from phoenix-worker" >&2
exit 1

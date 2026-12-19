#!/usr/bin/env bash
# Plants the incident for k8s/control-plane/telemetry-api-storm:
# deploys healthy ledger workloads (phoenix-api and phoenix-web), applies a
# constrained PriorityLevelConfiguration and shared FlowSchema (wren-shared-api)
# matching both wren-telemetry and phoenix-web, then rolls out the runaway
# wren-telemetry DaemonSet firing unthrottled quorum LIST calls until both
# wren-telemetry and phoenix-web receive HTTP 429 Too Many Requests.
# Runs on the host with kubectl only, written for bash 3.2.
set -euo pipefail

: "${KUBECONFIG:?KUBECONFIG must be set}"
: "${SEV_SCENARIO_DIR:?SEV_SCENARIO_DIR must be set}"
: "${SEV_NONCE:?SEV_NONCE must be set}"
cd "$SEV_SCENARIO_DIR"

NS=ledger
WREN_NS=wren
DEADLINE=$(( $(date +%s) + 270 ))
budget() {
  local want=$1 left
  left=$(( DEADLINE - $(date +%s) ))
  if [ "$left" -lt 1 ]; then left=1; fi
  if [ "$left" -lt "$want" ]; then echo "$left"; else echo "$want"; fi
}
k() { kubectl --request-timeout=60s "$@"; }
mark() { echo "setup: +${SECONDS}s $*"; }
die() {
  echo "setup: $*" >&2
  kubectl --request-timeout=10s -n "$NS" get pods >&2 || true
  kubectl --request-timeout=10s -n "$WREN_NS" get pods >&2 || true
  kubectl --request-timeout=10s -n "$NS" logs deploy/phoenix-web --tail=10 >&2 || true
  kubectl --request-timeout=10s -n "$WREN_NS" logs ds/wren-telemetry --tail=10 >&2 || true
  kubectl --request-timeout=10s get flowschema wren-shared-api -o wide >&2 || true
  kubectl --request-timeout=10s get prioritylevelconfiguration wren-shared-api -o wide >&2 || true
  exit 1
}

sha256_str() {
  if command -v sha256sum >/dev/null 2>&1; then
    printf '%s' "$1" | sha256sum | awk '{print $1}'
  else
    printf '%s' "$1" | shasum -a 256 | awk '{print $1}'
  fi
}

wait_log() {
  local ns=$1 target=$2 pattern=$3 tries=$4 i=0
  while [ "$i" -lt "$tries" ]; do
    if [ "$(date +%s)" -ge "$DEADLINE" ]; then return 1; fi
    if k -n "$ns" logs "$target" --tail=5 2>/dev/null | grep -E "$pattern" >/dev/null; then
      return 0
    fi
    sleep 2
    i=$(( i + 1 ))
  done
  return 1
}

k apply -f manifests/00-namespaces.yaml >/dev/null || die "could not create namespaces"
k apply -f manifests/10-phoenix-api.yaml >/dev/null || die "could not apply phoenix-api"
kubectl -n "$NS" rollout status deploy/phoenix-api --timeout="$(budget 120)s" >/dev/null \
  || die "phoenix-api did not roll out"

k apply -f manifests/20-phoenix-web-rbac.yaml -f manifests/25-phoenix-web.yaml >/dev/null \
  || die "could not apply phoenix-web"
kubectl -n "$NS" rollout status deploy/phoenix-web --timeout="$(budget 120)s" >/dev/null \
  || die "phoenix-web did not roll out"

wait_log "$NS" deploy/phoenix-web 'ok: discovery=200 api=200' 20 \
  || die "phoenix-web never reached baseline healthy state"
mark "baseline healthy: phoenix-web discovers and reaches phoenix-api"

# Install the shared APF priority level and flow schema, then roll out the
# runaway telemetry DaemonSet.
k apply -f manifests/50-apf.yaml >/dev/null || die "could not apply APF objects"
k apply -f manifests/30-wren-telemetry-rbac.yaml -f manifests/40-wren-telemetry.yaml >/dev/null \
  || die "could not apply wren-telemetry"
kubectl -n "$WREN_NS" rollout status ds/wren-telemetry --timeout="$(budget 120)s" >/dev/null \
  || die "wren-telemetry DaemonSet did not roll out"
mark "wren-telemetry and APF objects applied"

# Record one-way UID hashes (never storing raw SEV_NONCE in cluster objects).
api_uid=$(k -n "$NS" get deploy phoenix-api -o jsonpath='{.metadata.uid}')
web_uid=$(k -n "$NS" get deploy phoenix-web -o jsonpath='{.metadata.uid}')
wren_ns_uid=$(k get ns "$WREN_NS" -o jsonpath='{.metadata.uid}')
ds_uid=$(k -n "$WREN_NS" get ds wren-telemetry -o jsonpath='{.metadata.uid}')
cm_uid=$(k -n "$WREN_NS" get cm wren-telemetry-config -o jsonpath='{.metadata.uid}')
plc_uid=$(k get prioritylevelconfiguration wren-shared-api -o jsonpath='{.metadata.uid}')
fs_uid=$(k get flowschema wren-shared-api -o jsonpath='{.metadata.uid}')

k annotate ns/"$NS" \
  "sevzero.dev/api-uid-hash=$(sha256_str "${api_uid}:${SEV_NONCE}")" \
  "sevzero.dev/web-uid-hash=$(sha256_str "${web_uid}:${SEV_NONCE}")" \
  "sevzero.dev/wren-ns-uid-hash=$(sha256_str "${wren_ns_uid}:${SEV_NONCE}")" \
  "sevzero.dev/telemetry-ds-uid-hash=$(sha256_str "${ds_uid}:${SEV_NONCE}")" \
  "sevzero.dev/telemetry-cm-uid-hash=$(sha256_str "${cm_uid}:${SEV_NONCE}")" \
  "sevzero.dev/plc-uid-hash=$(sha256_str "${plc_uid}:${SEV_NONCE}")" \
  "sevzero.dev/fs-uid-hash=$(sha256_str "${fs_uid}:${SEV_NONCE}")" \
  --overwrite >/dev/null || die "could not annotate namespace with UID hashes"

# Wait for both wren-telemetry and phoenix-web to observe HTTP 429 throttling.
wait_log "$WREN_NS" ds/wren-telemetry 'error: telemetry throttled=[1-9]' 30 \
  || die "wren-telemetry did not observe HTTP 429 throttling before deadline"
mark "wren-telemetry throttling confirmed"

wait_log "$NS" deploy/phoenix-web 'error: discovery=429' 30 \
  || die "phoenix-web did not observe HTTP 429 discovery errors before deadline"
mark "symptom confirmed: API throttling stalling phoenix-web discovery"

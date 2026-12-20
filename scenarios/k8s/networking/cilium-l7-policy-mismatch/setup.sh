#!/usr/bin/env bash
# Plants the incident for k8s/networking/cilium-l7-policy-mismatch: a single-node
# kind cluster on Cilium with Hubble enabled, phoenix-api serving HTTP on port
# 8080, two callers (phoenix-web and phoenix-probe), and CiliumNetworkPolicy
# api-l7-ingress whose L7 HTTP rule mismatches GET /hostname so Envoy returns
# 403 to phoenix-web while Cilium drops phoenix-probe at L3/L4.
# Runs on the host with kubectl only, written for bash 3.2.
set -euo pipefail

: "${KUBECONFIG:?KUBECONFIG must be set}"
: "${SEV_SCENARIO_DIR:?SEV_SCENARIO_DIR must be set}"
: "${SEV_NONCE:?SEV_NONCE must be set}"
cd "$SEV_SCENARIO_DIR"

NS=ledger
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
  kubectl --request-timeout=10s -n "$NS" get all >&2 || true
  kubectl --request-timeout=10s -n "$NS" get ciliumnetworkpolicy >&2 || true
  kubectl --request-timeout=10s -n "$NS" get events --sort-by=.lastTimestamp 2>/dev/null | tail -n 15 >&2 || true
  exit 1
}

sha256_str() {
  if command -v sha256sum >/dev/null 2>&1; then
    printf '%s' "$1" | sha256sum | awk '{print $1}'
  else
    printf '%s' "$1" | shasum -a 256 | awk '{print $1}'
  fi
}

# wait_log DEPLOY PATTERN TRIES: true once one of the client's last two log
# lines matches, checked every 3 s and never past the deadline.
wait_log() {
  local deploy=$1 pattern=$2 tries=$3 i=0
  while [ "$i" -lt "$tries" ]; do
    if [ "$(date +%s)" -ge "$DEADLINE" ]; then return 1; fi
    if k -n "$NS" logs "deploy/$deploy" --tail=2 2>/dev/null | grep -E "$pattern" >/dev/null; then
      return 0
    fi
    sleep 3
    i=$(( i + 1 ))
  done
  return 1
}

ADDON="$SEV_SCENARIO_DIR/../../_addons/cilium"
[ -f "$ADDON/install.sh" ] || die "the Cilium add-on is not at $ADDON; this scenario needs scenarios/k8s/_addons beside its topic directory"
# shellcheck source=/dev/null
. "$ADDON/install.sh"

k apply -f manifests/00-namespace.yaml >/dev/null || die "could not create namespace"
k apply \
  -f manifests/10-phoenix-api.yaml \
  -f manifests/15-phoenix-api-svc.yaml \
  -f manifests/20-phoenix-web.yaml \
  -f manifests/21-phoenix-probe.yaml >/dev/null \
  || die "could not apply workloads"

install_cilium "$ADDON"

k apply -f manifests/30-api-l7-ingress.yaml >/dev/null || cilium_die "could not apply CiliumNetworkPolicy api-l7-ingress"

for d in phoenix-api phoenix-web phoenix-probe; do
  kubectl -n "$NS" rollout status "deploy/$d" --timeout="$(budget 120)s" >/dev/null || die "$d did not roll out"
done

# Record one-way UID hashes on the namespace so checks.yaml can verify every
# workload, Service, and the CiliumNetworkPolicy without exposing SEV_NONCE.
api_uid=$(k -n "$NS" get deploy phoenix-api -o jsonpath='{.metadata.uid}')
svc_uid=$(k -n "$NS" get svc phoenix-api -o jsonpath='{.metadata.uid}')
web_uid=$(k -n "$NS" get deploy phoenix-web -o jsonpath='{.metadata.uid}')
probe_uid=$(k -n "$NS" get deploy phoenix-probe -o jsonpath='{.metadata.uid}')
cnp_uid=$(k -n "$NS" get ciliumnetworkpolicy api-l7-ingress -o jsonpath='{.metadata.uid}')

k annotate "ns/$NS" \
  "sevzero.dev/api-uid-hash=$(sha256_str "${api_uid}:${SEV_NONCE}")" \
  "sevzero.dev/api-svc-uid-hash=$(sha256_str "${svc_uid}:${SEV_NONCE}")" \
  "sevzero.dev/web-uid-hash=$(sha256_str "${web_uid}:${SEV_NONCE}")" \
  "sevzero.dev/probe-uid-hash=$(sha256_str "${probe_uid}:${SEV_NONCE}")" \
  "sevzero.dev/cnp-uid-hash=$(sha256_str "${cnp_uid}:${SEV_NONCE}")" \
  --overwrite >/dev/null || die "could not annotate namespace with UID hashes"

# Wait for the symptom the trainee will meet: Envoy L7 403 on phoenix-web and
# L3/L4 drop (000) on phoenix-probe.
wait_log phoenix-web 'hostname=403 clientip=403 post=403' 30 \
  || cilium_die "phoenix-web is not seeing HTTP 403 from Cilium L7 policy"
wait_log phoenix-probe 'hostname=000' 30 \
  || cilium_die "phoenix-probe is not being dropped by Cilium policy"

mark "symptom confirmed: phoenix-web gets 403 on all requests and phoenix-probe gets 000"

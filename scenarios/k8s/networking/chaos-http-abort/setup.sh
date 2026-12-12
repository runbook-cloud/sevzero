#!/usr/bin/env bash
# Builds the broken state for k8s/networking/chaos-http-abort: installs Chaos
# Mesh from the shared add-on, deploys phoenix-gateway and phoenix-web, stamps
# their pods and the Service with the session nonce, then applies the leftover
# game-day HTTPChaos and waits until phoenix-web logs HTTP 503 on every call.
set -euo pipefail

: "${KUBECONFIG:?KUBECONFIG must be set}"
: "${SEV_SCENARIO_DIR:?SEV_SCENARIO_DIR must be set}"
: "${SEV_NONCE:?SEV_NONCE must be set}"
cd "$SEV_SCENARIO_DIR"

DEADLINE=$(( $(date +%s) + 270 ))
budget() {
  local want=$1 left
  left=$(( DEADLINE - $(date +%s) ))
  if [ "$left" -lt 1 ]; then
    left=1
  fi
  if [ "$left" -lt "$want" ]; then
    echo "$left"
  else
    echo "$want"
  fi
}
k() { kubectl --request-timeout=60s "$@"; }
mark() { echo "setup: +$SECONDS""s $*"; }

die() {
  echo "setup: $*" >&2
  kd() { kubectl --request-timeout=10s "$@"; }
  echo "--- chaos-mesh" >&2
  kd -n chaos-mesh get pods,jobs >&2 || true
  kd -n chaos-mesh get events --sort-by=.lastTimestamp 2>/dev/null | tail -n 15 >&2 || true
  kd -n chaos-mesh logs deploy/chaos-controller-manager --tail=20 >&2 || true
  echo "--- ledger" >&2
  kd -n ledger get pods -o wide >&2 || true
  kd -n ledger get podhttpchaos -o yaml 2>/dev/null | tail -n 30 >&2 || true
  kd -n ledger logs deploy/phoenix-web --tail=5 >&2 || true
  echo "--- gameday" >&2
  kd -n gameday describe httpchaos gameday-gateway-abort 2>/dev/null | tail -n 40 >&2 || true
  exit 1
}

# 1. Namespaces and game-day runbook first.
k apply -f manifests/00-namespaces.yaml >/dev/null || die "could not create the namespaces"
k apply -f manifests/05-gameday-runbook.yaml >/dev/null || die "could not create the game-day runbook"

# 2. Deploy application workloads before Chaos Mesh so image pulls overlap.
mark "deploying phoenix-gateway and phoenix-web"
k apply -f manifests/10-phoenix-gateway.yaml -f manifests/20-phoenix-web.yaml >/dev/null \
  || die "could not apply the ledger manifests"

# 3. Chaos Mesh v2.8.4 from the shared add-on.
ADDON="$SEV_SCENARIO_DIR/../../_addons/chaos-mesh"
[ -f "$ADDON/install.sh" ] || die "the Chaos Mesh add-on is not at $ADDON"
# shellcheck source=/dev/null
. "$ADDON/install.sh"
install_chaos_mesh "$ADDON"

# 4. Wait for application rollouts.
kubectl -n ledger rollout status deploy/phoenix-gateway --timeout="$(budget 120)s" >/dev/null \
  || die "phoenix-gateway did not roll out"
kubectl -n ledger rollout status deploy/phoenix-web --timeout="$(budget 60)s" >/dev/null \
  || die "phoenix-web did not roll out"

# Stamp pods and Service with the session nonce so check.sh detects recreates.
k -n ledger annotate pod -l app=phoenix-gateway --overwrite ledger.internal/instance="$SEV_NONCE" >/dev/null \
  || die "could not tag the phoenix-gateway pods"
k -n ledger annotate pod -l app=phoenix-web --overwrite ledger.internal/instance="$SEV_NONCE" >/dev/null \
  || die "could not tag the phoenix-web pods"
k -n ledger annotate service phoenix-gateway --overwrite ledger.internal/instance="$SEV_NONCE" >/dev/null \
  || die "could not tag the phoenix-gateway Service"

# 5. Apply the leftover game-day HTTPChaos (retry while webhook finishes binding).
mark "applying the game-day HTTPChaos"
applied=0
for _ in $(seq 1 12); do
  if [ "$(date +%s)" -ge "$DEADLINE" ]; then
    break
  fi
  if k apply -f manifests/30-gameday-http-abort.yaml >/dev/null; then
    applied=1
    break
  fi
  sleep 5
done
[ "$applied" -eq 1 ] || die "the game-day HTTPChaos could not be created (is the Chaos Mesh webhook answering?)"

# 6. Wait for the symptom: newest three phoenix-web lines all report http-503.
for _ in $(seq 1 40); do
  if [ "$(date +%s)" -ge "$DEADLINE" ]; then
    break
  fi
  if k -n ledger logs deploy/phoenix-web --tail=3 2>/dev/null \
    | awk '$2 == "http-503" { n++ } END { exit !(NR == 3 && n == 3) }'; then
    mark "phoenix-web reports HTTP 503 on phoenix-gateway calls"
    exit 0
  fi
  sleep 3
done
die "phoenix-web never reported HTTP 503 responses"

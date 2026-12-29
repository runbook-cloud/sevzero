#!/usr/bin/env bash
set -euo pipefail

# Budget: kind setup timeout is 300 s; leave 30 s headroom so diagnostics print.
START=$(date +%s)
DEADLINE=$((START + 270))

budget() {
  local cap=$1 left
  left=$((DEADLINE - $(date +%s)))
  if [ "$left" -lt 5 ]; then left=5; fi
  if [ "$left" -lt "$cap" ]; then echo "$left"; else echo "$cap"; fi
}

mark() { echo "[setup +$(($(date +%s) - START))s] $*" >&2; }

k() { kubectl --request-timeout=20s "$@"; }

hash_uid() {
  local uid=$1
  if command -v sha256sum >/dev/null 2>&1; then
    printf '%s' "${uid}:${SEV_NONCE}" | sha256sum | awk '{print $1}'
  else
    printf '%s' "${uid}:${SEV_NONCE}" | shasum -a 256 | awk '{print $1}'
  fi
}

die() {
  echo "setup: $*" >&2
  {
    echo "--- ledger"
    kubectl --request-timeout=10s -n ledger get deploy,pods,svc 2>&1 || true
    kubectl --request-timeout=10s -n ledger logs deploy/phoenix-web --tail=20 2>&1 || true
    echo "--- monitoring"
    kubectl --request-timeout=10s -n monitoring get deploy,pods,svc,cm 2>&1 || true
    kubectl --request-timeout=10s -n monitoring logs deploy/prometheus --tail=20 2>&1 || true
    kubectl --request-timeout=10s -n monitoring logs deploy/alertmanager --tail=20 2>&1 || true
    kubectl --request-timeout=10s -n monitoring logs deploy/wren-pager --tail=20 2>&1 || true
  } >&2
  exit 1
}

ADDON="$SEV_SCENARIO_DIR/../../_addons/prometheus"
[ -f "$ADDON/install.sh" ] || die "the prometheus add-on is not at $ADDON"
# shellcheck source=/dev/null
. "$ADDON/install.sh"
install_prometheus "$ADDON" --with-alertmanager

# 1. Application workloads in namespace ledger and paging receiver in monitoring.
k apply -f manifests/00-namespace.yaml >/dev/null || die "could not apply ledger namespace"
k apply -f manifests/10-phoenix-api.yaml >/dev/null || die "could not apply phoenix-api"
k apply -f manifests/11-phoenix-api-svc.yaml >/dev/null || die "could not apply phoenix-api Service"
k apply -f manifests/20-phoenix-web.yaml >/dev/null || die "could not apply phoenix-web"
k apply -f manifests/30-wren-pager.yaml >/dev/null || die "could not apply wren-pager"
k apply -f manifests/31-wren-pager-svc.yaml >/dev/null || die "could not apply wren-pager Service"
k apply -f manifests/40-monitoring-config.yaml >/dev/null || die "could not apply monitoring configs"

kubectl -n ledger rollout status deploy/phoenix-api --timeout="$(budget 90)s" >/dev/null \
  || die "phoenix-api did not become available"
kubectl -n ledger rollout status deploy/phoenix-web --timeout="$(budget 90)s" >/dev/null \
  || die "phoenix-web did not become available"
kubectl -n monitoring rollout status deploy/wren-pager --timeout="$(budget 90)s" >/dev/null \
  || die "wren-pager did not become available"

# Restart Prometheus and Alertmanager so they mount the scenario ConfigMaps immediately.
k -n monitoring rollout restart deploy/prometheus deploy/alertmanager >/dev/null \
  || die "could not restart prometheus and alertmanager"
kubectl -n monitoring rollout status deploy/prometheus --timeout="$(budget 90)s" >/dev/null \
  || die "prometheus did not become available after config update"
kubectl -n monitoring rollout status deploy/alertmanager --timeout="$(budget 90)s" >/dev/null \
  || die "alertmanager did not become available after config update"
mark "workloads and monitoring stack running"

# 2. Record original Deployment UIDs paired with SEV_NONCE on the namespaces.
api_uid=$(k -n ledger get deploy phoenix-api -o jsonpath='{.metadata.uid}')
web_uid=$(k -n ledger get deploy phoenix-web -o jsonpath='{.metadata.uid}')
pager_uid=$(k -n monitoring get deploy wren-pager -o jsonpath='{.metadata.uid}')
prom_uid=$(k -n monitoring get deploy prometheus -o jsonpath='{.metadata.uid}')
am_uid=$(k -n monitoring get deploy alertmanager -o jsonpath='{.metadata.uid}')

k annotate ns ledger --overwrite \
  "sevzero.dev/nonce=${SEV_NONCE}" \
  "sevzero.dev/api-uid-hash=$(hash_uid "$api_uid")" \
  "sevzero.dev/web-uid-hash=$(hash_uid "$web_uid")" >/dev/null \
  || die "could not annotate namespace ledger"

k annotate ns monitoring --overwrite \
  "sevzero.dev/nonce=${SEV_NONCE}" \
  "sevzero.dev/pager-uid-hash=$(hash_uid "$pager_uid")" \
  "sevzero.dev/prom-uid-hash=$(hash_uid "$prom_uid")" \
  "sevzero.dev/am-uid-hash=$(hash_uid "$am_uid")" >/dev/null \
  || die "could not annotate namespace monitoring"

# 3. Wait for the symptom: phoenix-api scraped with live 503 metrics,
#    PhoenixScrapeHeartbeat firing, PhoenixHighErrorRate inactive, zero pages.
i=0
while [ "$(date +%s)" -lt "$DEADLINE" ]; do
  i=$((i + 1))
  metrics_q=$(k get --raw "/api/v1/namespaces/monitoring/services/prometheus:9090/proxy/api/v1/query?query=phoenix_http_requests_total" 2>/dev/null || true)
  alerts_q=$(k get --raw "/api/v1/namespaces/monitoring/services/prometheus:9090/proxy/api/v1/alerts" 2>/dev/null || true)
  pages_q=$(k get --raw "/api/v1/namespaces/monitoring/services/wren-pager:8080/proxy/pages" 2>/dev/null || true)

  if printf '%s' "$metrics_q" | grep '"status_code":"503"' >/dev/null \
    && printf '%s' "$alerts_q" | grep '"alertname":"PhoenixScrapeHeartbeat"' >/dev/null \
    && ! printf '%s' "$alerts_q" | grep '"alertname":"PhoenixHighErrorRate"' >/dev/null \
    && [ -z "$pages_q" ]; then
    mark "symptom confirmed: live 503 metrics scraped, zero pages received (check $i)"
    exit 0
  fi
  sleep 3
done

die "symptom did not stabilize before deadline (after $i checks)"

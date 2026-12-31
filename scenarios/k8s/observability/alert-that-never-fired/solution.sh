#!/usr/bin/env bash
set -euo pipefail

k() { kubectl --request-timeout=20s "$@"; }

# 1. Fix the PromQL label mismatch in ConfigMap/prometheus-config (code -> status_code).
k apply -f - >/dev/null <<'EOF'
apiVersion: v1
kind: ConfigMap
metadata:
  name: prometheus-config
  namespace: monitoring
data:
  prometheus.yml: |
    global:
      scrape_interval: 5s
      evaluation_interval: 5s
    alerting:
      alertmanagers:
        - static_configs:
            - targets:
                - alertmanager.monitoring.svc.cluster.local:9093
    rule_files:
      - /etc/prometheus/rules.yml
    scrape_configs:
      - job_name: prometheus
        static_configs:
          - targets: ["localhost:9090"]
      - job_name: phoenix-api
        metrics_path: /metrics
        static_configs:
          - targets:
              - phoenix-api.ledger.svc.cluster.local:8080
  rules.yml: |
    groups:
      - name: phoenix-alerts
        rules:
          - alert: PhoenixHighErrorRate
            expr: >-
              sum(rate(phoenix_http_requests_total{service="phoenix-api",status_code=~"5.."}[1m]))
              / sum(rate(phoenix_http_requests_total{service="phoenix-api"}[1m])) > 0.05
            for: 10s
            labels:
              severity: critical
              team: ledger
              service: phoenix-api
            annotations:
              summary: "phoenix-api 5xx error rate above 5%"
          - alert: PhoenixScrapeHeartbeat
            expr: up{job="phoenix-api"} == 1
            for: 5s
            labels:
              severity: info
              team: ledger
              service: phoenix-api
            annotations:
              summary: "phoenix-api scrape target is up (informational)"
EOF

# 2. Fix Alertmanager route matcher (team="ledger") and wren-pager webhook path (/webhook/page).
k apply -f - >/dev/null <<'EOF'
apiVersion: v1
kind: ConfigMap
metadata:
  name: alertmanager-config
  namespace: monitoring
data:
  alertmanager.yml: |
    route:
      receiver: blackhole
      group_by: ['alertname', 'service']
      group_wait: 5s
      group_interval: 10s
      repeat_interval: 30s
      routes:
        - matchers:
            - severity="critical"
            - team="ledger"
          receiver: wren-pager
    receivers:
      - name: blackhole
      - name: wren-pager
        webhook_configs:
          - url: http://wren-pager.monitoring.svc.cluster.local:8080/webhook/page
            send_resolved: false
EOF

# 3. Roll out Prometheus and Alertmanager so updated ConfigMaps take effect immediately.
k -n monitoring rollout restart deploy/prometheus deploy/alertmanager >/dev/null
kubectl -n monitoring rollout status deploy/prometheus --timeout=90s >/dev/null
kubectl -n monitoring rollout status deploy/alertmanager --timeout=90s >/dev/null

# 4. Wait for PhoenixHighErrorRate to fire and be delivered to wren-pager.
for _ in $(seq 1 35); do
  alerts=$(k get --raw "/api/v1/namespaces/monitoring/services/prometheus:9090/proxy/api/v1/alerts" 2>/dev/null || true)
  am_metrics=$(k get --raw "/api/v1/namespaces/monitoring/services/alertmanager:9093/proxy/metrics" 2>/dev/null || true)
  pages=$(k get --raw "/api/v1/namespaces/monitoring/services/wren-pager:8080/proxy/pages" 2>/dev/null || true)

  if printf '%s' "$alerts" | grep '"alertname":"PhoenixHighErrorRate"' >/dev/null \
    && printf '%s' "$alerts" | grep '"state":"firing"' >/dev/null \
    && printf '%s\n' "$am_metrics" | awk '/^alertmanager_notifications_total\{integration="webhook"\}/ {t=$2} /^alertmanager_notifications_failed_total\{integration="webhook"\}/ {f=$2} END {exit !((t+0) >= 1 && (t+0) > (f+0))}' \
    && printf '%s' "$pages" | grep '"alertname":"PhoenixHighErrorRate"' >/dev/null; then
    exit 0
  fi
  sleep 3
done

echo "solution: timed out waiting for PhoenixHighErrorRate page delivery" >&2
exit 1

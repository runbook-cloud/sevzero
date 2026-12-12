#!/usr/bin/env bash
# Reference solution for linux/network/guided-port-triage.
set -euo pipefail

# Step 1: inspect listening socket and record the initial port.
port=$(ss -tlnp | awk '/127\.0\.0\.1:/ {split($4, a, ":"); print a[2]; exit}')
printf '%s\n' "$port" > /home/sev/current.port

# Step 2: fix bind_port in /etc/phoenix-api/api.conf and restart phoenix-api.
sed -i 's/^bind_port=.*/bind_port=18080/' /etc/phoenix-api/api.conf
phoenix-api-ctl restart >/dev/null

# Step 3: verify HTTP 200 on 127.0.0.1:18080/healthz and save response.
curl -fsS http://127.0.0.1:18080/healthz > /home/sev/healthz.out

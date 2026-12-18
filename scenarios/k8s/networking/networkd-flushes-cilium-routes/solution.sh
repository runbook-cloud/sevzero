#!/usr/bin/env bash
set -euo pipefail

export KUBECONFIG=/etc/rancher/k3s/k3s.yaml

# 1. Persist ManageForeignRoutes=no and ManageForeignRoutingPolicyRules=no in systemd-networkd.
mkdir -p /etc/systemd/networkd.conf.d
cat > /etc/systemd/networkd.conf.d/99-cni-foreign-routes.conf <<'EOF'
[Network]
ManageForeignRoutes=no
ManageForeignRoutingPolicyRules=no
EOF
chmod 0644 /etc/systemd/networkd.conf.d/99-cni-foreign-routes.conf

# 2. Restart systemd-networkd so the running daemon loads the updated config.
systemctl restart systemd-networkd.service

# 3. Restore CNI pod routes and routing policy rules.
systemctl restart wren-cni-routes.service

# 4. Restart systemd-networkd once more to prove CNI routes and rules survive.
systemctl restart systemd-networkd.service

# 5. Wait for phoenix-web to log a fresh successful call to phoenix-api.
for _ in $(seq 1 15); do
  if kubectl -n ledger logs deploy/phoenix-web --tail=2 2>/dev/null | grep 'ok: api=200' >/dev/null; then
    exit 0
  fi
  sleep 2
done

echo "phoenix-web did not recover connectivity to phoenix-api in time" >&2
exit 1

#!/usr/bin/env bash
set -euo pipefail

export DEBIAN_FRONTEND=noninteractive

hash_with_nonce() {
  printf '%s:%s' "$1" "$SEV_NONCE" | sha256sum | awk '{print $1}'
}

# 1. Ensure curl, iproute2, and systemd-networkd tools are installed.
if ! command -v curl >/dev/null 2>&1 || ! command -v ip >/dev/null 2>&1; then
  apt-get update -qq >/dev/null
  apt-get install -y -qq --no-install-recommends curl ca-certificates iproute2 >/dev/null
fi

# 2. Install single-node k3s (pinned version and verified installer).
if ! command -v k3s >/dev/null 2>&1; then
  k3s_install=$(mktemp /tmp/k3s-install.XXXXXX.sh)
  trap 'rm -f "$k3s_install"' EXIT
  curl -sfL \
    "https://raw.githubusercontent.com/k3s-io/k3s/2b723db54007ab1509fc86ee2712ecc93cc49843/install.sh" \
    -o "$k3s_install"
  printf '%s  %s\n' "c2a2643dd7c259121a876d16538844c60928de3d38ae98f22f7b95a7ffcfab9d" "$k3s_install" | sha256sum -c - >/dev/null
  INSTALL_K3S_VERSION="v1.34.3+k3s1" \
    INSTALL_K3S_EXEC="server --disable=traefik,servicelb,metrics-server --write-kubeconfig-mode=644 --cluster-cidr=10.42.0.0/16 --service-cidr=10.43.0.0/16" \
    sh "$k3s_install" >/dev/null 2>&1
  rm -f "$k3s_install"
  trap - EXIT
fi

mkdir -p /root/.kube
cp /etc/rancher/k3s/k3s.yaml /root/.kube/config
chmod 0600 /root/.kube/config
export KUBECONFIG=/etc/rancher/k3s/k3s.yaml

node_ready=0
for _ in $(seq 1 60); do
  if kubectl get nodes --no-headers 2>/dev/null | grep -E ' Ready ' >/dev/null 2>&1; then
    node_ready=1
    break
  fi
  sleep 2
done
if [[ "$node_ready" -ne 1 ]]; then
  echo "k3s node did not become Ready in time" >&2
  exit 1
fi

# 3. Deploy namespace ledger and hardened workloads phoenix-api + phoenix-web.
kubectl apply -f - >/dev/null <<'EOF'
apiVersion: v1
kind: Namespace
metadata:
  name: ledger
EOF

for _ in $(seq 1 30); do
  if kubectl -n ledger get serviceaccount default >/dev/null 2>&1; then
    break
  fi
  sleep 1
done

kubectl apply -f - >/dev/null <<'EOF'
apiVersion: apps/v1
kind: Deployment
metadata:
  name: phoenix-api
  namespace: ledger
  labels:
    app: phoenix-api
spec:
  replicas: 1
  selector:
    matchLabels:
      app: phoenix-api
  template:
    metadata:
      labels:
        app: phoenix-api
        tier: backend
    spec:
      securityContext:
        runAsNonRoot: true
        runAsUser: 1000
        runAsGroup: 1000
        seccompProfile:
          type: RuntimeDefault
      containers:
        - name: api
          image: registry.k8s.io/e2e-test-images/agnhost:2.57@sha256:80658cfc42bff7977efaa188e661631202fdbe810c4e17b2fcc84e2a3ac79298
          args: ["netexec", "--http-port=8080"]
          ports:
            - name: http
              containerPort: 8080
          readinessProbe:
            httpGet:
              path: /healthz
              port: 8080
            periodSeconds: 5
          resources:
            requests:
              cpu: 10m
              memory: 32Mi
            limits:
              cpu: 200m
              memory: 128Mi
          securityContext:
            allowPrivilegeEscalation: false
            readOnlyRootFilesystem: true
            capabilities:
              drop: ["ALL"]
---
apiVersion: v1
kind: Service
metadata:
  name: phoenix-api
  namespace: ledger
spec:
  selector:
    app: phoenix-api
  ports:
    - name: http
      port: 8080
      targetPort: 8080
---
apiVersion: apps/v1
kind: Deployment
metadata:
  name: phoenix-web
  namespace: ledger
  labels:
    app: phoenix-web
spec:
  replicas: 1
  selector:
    matchLabels:
      app: phoenix-web
  template:
    metadata:
      labels:
        app: phoenix-web
    spec:
      securityContext:
        runAsNonRoot: true
        runAsUser: 1000
        runAsGroup: 1000
        seccompProfile:
          type: RuntimeDefault
      containers:
        - name: web
          image: quay.io/curl/curl:8.22.0@sha256:58adaa4e8dca9c988bae2aba4ab3434a0bb2da16bbe3f92dec39ec7785166777
          command:
            - /bin/sh
            - -c
            - |
              trap 'exit 0' TERM INT
              while true; do
                code=$(curl -s -o /dev/null -w '%{http_code}' --max-time 2 http://phoenix-api.ledger.svc.cluster.local:8080/hostname || true)
                if [ "$code" = "200" ]; then
                  echo "$(date -u +%FT%TZ) ok: api=200"
                else
                  echo "$(date -u +%FT%TZ) error: api=${code:-000}"
                fi
                sleep 2
              done
          resources:
            requests:
              cpu: 10m
              memory: 32Mi
            limits:
              cpu: 200m
              memory: 128Mi
          securityContext:
            allowPrivilegeEscalation: false
            readOnlyRootFilesystem: true
            capabilities:
              drop: ["ALL"]
EOF

kubectl -n ledger rollout status deploy/phoenix-api --timeout=120s >/dev/null
kubectl -n ledger rollout status deploy/phoenix-web --timeout=120s >/dev/null

# Verify healthy baseline before switching pod routing to policy-routed CNI table.
baseline_ok=0
for _ in $(seq 1 20); do
  if kubectl -n ledger logs deploy/phoenix-web --tail=2 2>/dev/null | grep 'ok: api=200' >/dev/null; then
    baseline_ok=1
    break
  fi
  sleep 2
done
if [[ "$baseline_ok" -ne 1 ]]; then
  echo "phoenix-web did not reach phoenix-api during baseline setup" >&2
  exit 1
fi

# 4. Configure policy-routed CNI pod subnet (table 200 + ip rule pref 100) and wren-cni-routes.service.
mkdir -p /etc/iproute2/rt_tables.d
cat > /etc/iproute2/rt_tables.d/cni.conf <<'EOF'
200 cni
EOF
chmod 0644 /etc/iproute2/rt_tables.d/cni.conf

cat > /usr/local/sbin/wren-cni-routes <<'EOF'
#!/usr/bin/env bash
set -euo pipefail

# Program the CNI pod subnet into routing table 200 (cni) with a foreign
# routing policy rule so traffic to 10.42.0.0/16 routes via cni0.
ip addr replace 10.42.0.1/24 dev cni0 noprefixroute
ip route del 10.42.0.0/24 dev cni0 proto kernel table main 2>/dev/null || true
ip route replace 10.42.0.0/24 dev cni0 scope link src 10.42.0.1 proto static table 200
if ! ip rule show | grep -E '100:.*to 10\.42\.0\.0/16 lookup (200|cni)' >/dev/null 2>&1; then
  ip rule add pref 100 to 10.42.0.0/16 lookup 200
fi
EOF
chmod 0755 /usr/local/sbin/wren-cni-routes

cat > /etc/systemd/system/wren-cni-routes.service <<'EOF'
[Unit]
Description=Wren CNI Pod Route and Policy Rule Reconciler
After=k3s.service systemd-networkd.service
Wants=systemd-networkd.service

[Service]
Type=oneshot
RemainAfterExit=yes
ExecStart=/usr/local/sbin/wren-cni-routes

[Install]
WantedBy=multi-user.target
EOF
chmod 0644 /etc/systemd/system/wren-cni-routes.service

# 5. Manage cni0 in systemd-networkd with AddPrefixRoute=false and enable foreign route/rule management.
mkdir -p /etc/systemd/network /etc/systemd/networkd.conf.d
cat > /etc/systemd/network/50-cni0.network <<'EOF'
[Match]
Name=cni0

[Network]
LinkLocalAddressing=no
ConfigureWithoutCarrier=yes

[Address]
Address=10.42.0.1/24
AddPrefixRoute=false
EOF
chmod 0644 /etc/systemd/network/50-cni0.network

cat > /etc/systemd/networkd.conf.d/10-platform-networkd.conf <<'EOF'
[Network]
ManageForeignRoutes=yes
ManageForeignRoutingPolicyRules=yes
EOF
chmod 0644 /etc/systemd/networkd.conf.d/10-platform-networkd.conf

systemctl daemon-reload
systemctl enable --now systemd-networkd.service >/dev/null 2>&1
systemctl enable --now wren-cni-routes.service >/dev/null 2>&1

# Confirm policy-routed CNI path works before triggering the systemd-networkd flush.
cni_ok=0
for _ in $(seq 1 15); do
  if ip rule show | grep -E '100:.*to 10\.42\.0\.0/16 lookup (200|cni)' >/dev/null 2>&1 \
    && ip route show table 200 | grep -E '^10\.42\.0\.0/24 dev cni0' >/dev/null 2>&1; then
    api_pod_ip=$(kubectl -n ledger get pods -l app=phoenix-api -o jsonpath='{.items[0].status.podIP}')
    if [[ -n "$api_pod_ip" ]] && curl -fsS --max-time 3 "http://${api_pod_ip}:8080/healthz" >/dev/null 2>&1; then
      cni_ok=1
      break
    fi
  fi
  sleep 1
done
if [[ "$cni_ok" -ne 1 ]]; then
  echo "policy-routed CNI baseline failed before fault injection" >&2
  exit 1
fi

# 6. Record immutable collateral identity hashes (never write raw SEV_NONCE).
api_uid=$(kubectl -n ledger get deploy phoenix-api -o jsonpath='{.metadata.uid}')
web_uid=$(kubectl -n ledger get deploy phoenix-web -o jsonpath='{.metadata.uid}')
api_spec=$(kubectl -n ledger get deploy phoenix-api -o jsonpath='{.spec.template.spec.containers[*].name}|{.spec.template.spec.containers[*].image}|{.spec.template.spec.containers[0].command}|{.spec.template.spec.containers[0].args}|{.spec.template.spec.securityContext}|{.spec.template.spec.containers[0].securityContext}|{.spec.template.spec.initContainers}|{.spec.template.spec.hostNetwork}|{.spec.template.spec.hostAliases}|{.spec.template.spec.hostPID}|{.spec.template.spec.hostIPC}|{.spec.template.spec.volumes}|{.spec.template.spec.containers[0].volumeMounts}')
web_spec=$(kubectl -n ledger get deploy phoenix-web -o jsonpath='{.spec.template.spec.containers[*].name}|{.spec.template.spec.containers[*].image}|{.spec.template.spec.containers[0].command}|{.spec.template.spec.containers[0].args}|{.spec.template.spec.securityContext}|{.spec.template.spec.containers[0].securityContext}|{.spec.template.spec.initContainers}|{.spec.template.spec.hostNetwork}|{.spec.template.spec.hostAliases}|{.spec.template.spec.hostPID}|{.spec.template.spec.hostIPC}|{.spec.template.spec.volumes}|{.spec.template.spec.containers[0].volumeMounts}')
cni_unit_blob=$(cat /usr/local/sbin/wren-cni-routes /etc/systemd/system/wren-cni-routes.service)
cni_net_blob=$(cat /etc/systemd/network/50-cni0.network)

# 7. Trigger the incident: restart systemd-networkd so ManageForeignRoutes/Rules flushes CNI routing.
systemctl restart systemd-networkd.service

init_inv=$(systemctl show -p InvocationID --value systemd-networkd.service)

kubectl annotate ns ledger --overwrite \
  "sevzero.dev/api-uid-hash=$(hash_with_nonce "$api_uid")" \
  "sevzero.dev/web-uid-hash=$(hash_with_nonce "$web_uid")" \
  "sevzero.dev/api-spec-hash=$(hash_with_nonce "$api_spec")" \
  "sevzero.dev/web-spec-hash=$(hash_with_nonce "$web_spec")" \
  "sevzero.dev/cni-unit-hash=$(hash_with_nonce "$cni_unit_blob")" \
  "sevzero.dev/cni-network-file-hash=$(hash_with_nonce "$cni_net_blob")" \
  "sevzero.dev/initial-networkd-invocation-hash=$(hash_with_nonce "$init_inv")" >/dev/null

# 8. Wait for the symptom: foreign CNI route/rule flushed and phoenix-web logging errors.
symptom_seen=0
for _ in $(seq 1 25); do
  if ! ip rule show | grep -E 'to 10\.42\.0\.0/16 lookup (200|cni)' >/dev/null 2>&1 \
    && ! ip route show table 200 | grep -E '^10\.42\.0\.0/24 dev cni0' >/dev/null 2>&1 \
    && kubectl -n ledger logs deploy/phoenix-web --tail=2 2>/dev/null | grep 'error: api=' >/dev/null; then
    symptom_seen=1
    break
  fi
  sleep 2
done
if [[ "$symptom_seen" -ne 1 ]]; then
  echo "expected systemd-networkd restart to flush CNI routes and break phoenix-web traffic" >&2
  exit 1
fi

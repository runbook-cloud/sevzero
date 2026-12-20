#!/usr/bin/env bash
# Plants the incident for k8s/networking/cilium-fqdn-dns-blocked: a kind cluster
# on Cilium, CoreDNS resolving api.partner.internal and vault.partner.internal
# to RFC 5737 external addresses routed on the host to wren-partner, phoenix-web
# probing both endpoints, and CiliumNetworkPolicy web-fqdn-egress allowing port
# 53 to kube-dns and toFQDNs to api.partner.internal:8080 without rules.dns.
# Runs on the host with kubectl only, written for bash 3.2.
set -euo pipefail

: "${KUBECONFIG:?KUBECONFIG must be set}"
: "${SEV_SCENARIO_DIR:?SEV_SCENARIO_DIR must be set}"
: "${SEV_NONCE:?SEV_NONCE must be set}"
cd "$SEV_SCENARIO_DIR"

NS=ledger
WREN=wren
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
  kubectl --request-timeout=10s -n "$WREN" get all >&2 || true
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
wait_log() {
  local deploy=$1 pattern=$2 tries=$3 i=0
  while [ "$i" -lt "$tries" ]; do
    if [ "$(date +%s)" -ge "$DEADLINE" ]; then return 1; fi
    if k -n "$NS" logs "deploy/$deploy" --tail=2 2>/dev/null | grep -E "$pattern" >/dev/null; then return 0; fi
    sleep 3
    i=$(( i + 1 ))
  done
  return 1
}

ADDON="$SEV_SCENARIO_DIR/../../_addons/cilium"
[ -f "$ADDON/install.sh" ] || die "the Cilium add-on is not at $ADDON; this scenario needs scenarios/k8s/_addons beside its topic directory"
# shellcheck source=/dev/null
. "$ADDON/install.sh"

k apply -f manifests/00-namespaces.yaml >/dev/null || die "could not create the namespaces"
k apply -f manifests/10-wren-partner.yaml -f manifests/20-phoenix-web.yaml >/dev/null \
  || die "could not apply the workloads"

install_cilium "$ADDON"

# Route RFC 5737 TEST-NET-2 partner addresses in host PREROUTING to wren-partner
# on port 18080. Because these IPs are not Kubernetes Services or Cilium
# endpoints, Cilium treats them as external (world/FQDN) identities and enforces
# toFQDNs on them before host routing delivers allowed connections.
NODE_IP=$(k get nodes -o jsonpath='{.items[0].status.addresses[?(@.type=="InternalIP")].address}') || cilium_die "could not read node IP"
NODE_IP=${NODE_IP%% *}
[ -n "$NODE_IP" ] || cilium_die "node InternalIP is empty"
k -n kube-system exec ds/cilium -c cilium-agent -- sh -c "
  set -e
  iptables -t nat -I PREROUTING 1 -d 198.51.100.10/32 -p tcp --dport 8080 -j DNAT --to-destination $NODE_IP:18080
  iptables -t nat -I PREROUTING 1 -d 198.51.100.20/32 -p tcp --dport 8080 -j DNAT --to-destination $NODE_IP:18080
" >/dev/null || cilium_die "could not install external endpoint DNAT rules"

# Add partner.internal zone to CoreDNS so the scenario is self-contained without
# public internet dependencies.
BASE_COREFILE=$(k -n kube-system get configmap coredns -o jsonpath='{.data.Corefile}') || cilium_die "could not read CoreDNS Corefile"
case "$BASE_COREFILE" in
  *'kubernetes cluster.local'*) ;;
  *) cilium_die "the cluster Corefile is not the one kubeadm writes; refusing to edit it" ;;
esac
COREFILE=$(printf '%s\n\npartner.internal:53 {\n    errors\n    hosts {\n        198.51.100.10 api.partner.internal\n        198.51.100.20 vault.partner.internal\n    }\n}\n' "$BASE_COREFILE")
k -n kube-system create configmap coredns --from-literal=Corefile="$COREFILE" --dry-run=client -o yaml \
  | k -n kube-system replace -f - >/dev/null || cilium_die "could not update CoreDNS ConfigMap"
k -n kube-system rollout restart deploy/coredns >/dev/null || cilium_die "could not restart CoreDNS"
kubectl -n kube-system rollout status deploy/coredns --timeout="$(budget 120)s" >/dev/null || cilium_die "CoreDNS did not come back"

kubectl -n "$WREN" rollout status deploy/wren-partner --timeout="$(budget 120)s" >/dev/null || cilium_die "wren-partner did not roll out"
kubectl -n "$NS" rollout status deploy/phoenix-web --timeout="$(budget 120)s" >/dev/null || cilium_die "phoenix-web did not roll out"

wait_log phoenix-web 'api=200 vault=200$' 25 \
  || cilium_die "phoenix-web is not reaching both partner endpoints before policy injection"
mark "baseline healthy: phoenix-web reaches api.partner.internal and vault.partner.internal"

# Apply the broken CiliumNetworkPolicy (toFQDNs without rules.dns on port 53).
k apply -f manifests/30-web-fqdn-egress.yaml >/dev/null || cilium_die "could not apply web-fqdn-egress"

# Record one-way UID and Corefile hashes on namespace ledger (never store raw SEV_NONCE).
web_uid=$(k -n "$NS" get deploy phoenix-web -o jsonpath='{.metadata.uid}')
partner_uid=$(k -n "$WREN" get deploy wren-partner -o jsonpath='{.metadata.uid}')
cnp_uid=$(k -n "$NS" get ciliumnetworkpolicy web-fqdn-egress -o jsonpath='{.metadata.uid}')
corefile_live=$(k -n kube-system get configmap coredns -o jsonpath='{.data.Corefile}')
[ -n "$web_uid" ] && [ -n "$partner_uid" ] && [ -n "$cnp_uid" ] && [ -n "$corefile_live" ] \
  || cilium_die "could not read resource UIDs or Corefile for identity hashes"

k annotate namespace "$NS" \
  "sevzero.dev/web-uid-hash=$(sha256_str "${web_uid}:${SEV_NONCE}")" \
  "sevzero.dev/partner-uid-hash=$(sha256_str "${partner_uid}:${SEV_NONCE}")" \
  "sevzero.dev/cnp-uid-hash=$(sha256_str "${cnp_uid}:${SEV_NONCE}")" \
  "sevzero.dev/corefile-hash=$(sha256_str "${corefile_live}:${SEV_NONCE}")" \
  --overwrite >/dev/null || cilium_die "could not record identity hashes"

wait_log phoenix-web 'api=000 vault=000$' 25 \
  || cilium_die "phoenix-web did not observe blocked FQDN egress after applying web-fqdn-egress"
mark "symptom confirmed: web-fqdn-egress drops api.partner.internal (api=000 vault=000) without rules.dns"

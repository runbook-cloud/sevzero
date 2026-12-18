#!/usr/bin/env bash
# Plants the incident for k8s/networking/dns-retry-storm: configures a local
# partner.internal zone in CoreDNS backed by phoenix-api, constrains CoreDNS
# memory, then deploys phoenix-web which resolves multi-label partner hostnames
# under default ndots:5 retry pressure until CoreDNS OOMKills and breaks DNS
# for both phoenix-web and bystander phoenix-worker.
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
  kubectl --request-timeout=10s -n "$NS" get pods >&2 || true
  kubectl --request-timeout=10s -n kube-system get pods -l k8s-app=kube-dns -o wide >&2 || true
  kubectl --request-timeout=10s -n kube-system get events --sort-by=.lastTimestamp 2>/dev/null | tail -n 15 >&2 || true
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
    if k -n "$NS" logs "deploy/$deploy" --tail=3 2>/dev/null | grep -E "$pattern" >/dev/null; then
      return 0
    fi
    sleep 3
    i=$(( i + 1 ))
  done
  return 1
}

k apply -f manifests/00-namespace.yaml >/dev/null || die "could not create namespace"
k apply -f manifests/10-phoenix-api.yaml -f manifests/20-phoenix-worker.yaml >/dev/null \
  || die "could not apply phoenix-api and phoenix-worker"

kubectl -n "$NS" rollout status deploy/phoenix-api --timeout="$(budget 120)s" >/dev/null \
  || die "phoenix-api did not roll out"

api_ip=$(k -n "$NS" get svc phoenix-api -o jsonpath='{.spec.clusterIP}')
[ -n "$api_ip" ] || die "could not read phoenix-api ClusterIP"

base_corefile=$(k -n kube-system get configmap coredns -o jsonpath='{.data.Corefile}') \
  || die "could not read cluster Corefile"
case "$base_corefile" in
  *'kubernetes cluster.local'*) ;;
  *) die "unexpected cluster Corefile; refusing to edit" ;;
esac

# Serve partner.internal locally without a cache plugin and enable denial
# caching on .:53 (matching pre-mitigation CoreDNS defaults) so ndots:5
# search-path expansion fills CoreDNS's denial cache and triggers a real
# OOMKill, whereas ndots<=2 queries partner.internal directly without
# cluster search-path expansion.
corefile=$(cat <<EOF
.:53 {
    errors
    health {
       lameduck 5s
    }
    ready
    kubernetes cluster.local in-addr.arpa ip6.arpa {
       pods insecure
       fallthrough in-addr.arpa ip6.arpa
       ttl 30
    }
    prometheus :9153
    forward . /etc/resolv.conf {
       max_concurrent 1000
    }
    cache 300 {
       denial 65536 300
    }
    loop
    reload
    loadbalance
}

partner.internal:53 {
    errors
    template IN A partner.internal {
        answer "{{ .Name }} 5 IN A ${api_ip}"
    }
    template IN AAAA partner.internal {
        rcode NOERROR
    }
}
EOF
)

k -n kube-system create configmap coredns --from-literal=Corefile="$corefile" --dry-run=client -o yaml \
  | k -n kube-system replace -f - >/dev/null || die "could not update CoreDNS ConfigMap"
k -n kube-system rollout restart deploy/coredns >/dev/null || die "could not restart CoreDNS"
kubectl -n kube-system rollout status deploy/coredns --timeout="$(budget 120)s" >/dev/null \
  || die "CoreDNS did not come back after Corefile update"
mark "CoreDNS configured for partner.internal ($api_ip)"

kubectl -n "$NS" rollout status deploy/phoenix-worker --timeout="$(budget 120)s" >/dev/null \
  || die "phoenix-worker did not roll out"
wait_log phoenix-worker 'ok: phoenix-api answered' 20 \
  || die "phoenix-worker never reached phoenix-api before fault injection"
mark "baseline healthy: phoenix-worker reaches phoenix-api"

# Constrain CoreDNS memory and run 1 replica so the ndots:5 retry storm
# deterministically triggers OOMKill and visible cluster-wide DNS drops.
k -n kube-system patch deploy coredns --type=strategic -p '{
  "spec": {
    "replicas": 1,
    "template": {
      "spec": {
        "containers": [
          {
            "name": "coredns",
            "resources": {
              "requests": {"memory": "16Mi"},
              "limits": {"memory": "24Mi"}
            }
          }
        ]
      }
    }
  }
}' >/dev/null || die "could not constrain CoreDNS memory"
kubectl -n kube-system rollout status deploy/coredns --timeout="$(budget 120)s" >/dev/null \
  || die "memory-constrained CoreDNS did not start"
mark "CoreDNS constrained to 24Mi limit"

# Deploy phoenix-web (default ndots:5 retry storm) and record one-way UID hashes.
k apply -f manifests/30-phoenix-web.yaml >/dev/null || die "could not apply phoenix-web"

api_uid=$(k -n "$NS" get deploy phoenix-api -o jsonpath='{.metadata.uid}')
worker_uid=$(k -n "$NS" get deploy phoenix-worker -o jsonpath='{.metadata.uid}')
web_uid=$(k -n "$NS" get deploy phoenix-web -o jsonpath='{.metadata.uid}')
coredns_uid=$(k -n kube-system get deploy coredns -o jsonpath='{.metadata.uid}')
stored_corefile=$(k -n kube-system get cm coredns -o jsonpath='{.data.Corefile}')

k annotate ns/"$NS" \
  "sevzero.dev/api-uid-hash=$(sha256_str "${api_uid}:${SEV_NONCE}")" \
  "sevzero.dev/worker-uid-hash=$(sha256_str "${worker_uid}:${SEV_NONCE}")" \
  "sevzero.dev/web-uid-hash=$(sha256_str "${web_uid}:${SEV_NONCE}")" \
  "sevzero.dev/coredns-uid-hash=$(sha256_str "${coredns_uid}:${SEV_NONCE}")" \
  "sevzero.dev/corefile-hash=$(sha256_str "${stored_corefile}:${SEV_NONCE}")" \
  --overwrite >/dev/null || die "could not annotate namespace with UID hashes"

kubectl -n "$NS" rollout status deploy/phoenix-web --timeout="$(budget 120)s" >/dev/null \
  || die "phoenix-web did not roll out"
mark "phoenix-web deployed; waiting for CoreDNS OOMKill symptom"

# Wait for CoreDNS OOMKill under the ndots:5 retry storm.
oom_seen=0
while [ "$(date +%s)" -lt "$DEADLINE" ]; do
  reasons=$(k -n kube-system get pods -l k8s-app=kube-dns \
    -o jsonpath='{range .items[*].status.containerStatuses[*]}{.lastState.terminated.reason} {.state.terminated.reason} {end}' 2>/dev/null || true)
  case "$reasons" in
    *OOMKilled*)
      oom_seen=1
      break
      ;;
  esac
  sleep 3
done
[ "$oom_seen" -eq 1 ] || die "CoreDNS did not OOMKill before deadline"
mark "CoreDNS OOMKilled under ndots:5 retry storm"

# Confirm caller sees DNS disruption.
wait_log phoenix-worker 'error: phoenix-api unreachable' 20 \
  || wait_log phoenix-web 'error:' 10 \
  || die "neither phoenix-worker nor phoenix-web logged DNS errors after CoreDNS OOMKill"
mark "symptom confirmed: CoreDNS OOMKilled and callers failing DNS"

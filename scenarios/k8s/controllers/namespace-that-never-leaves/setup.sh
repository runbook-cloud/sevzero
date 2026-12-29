#!/usr/bin/env bash
# Plants the incident for k8s/controllers/namespace-that-never-leaves:
# Production namespace ledger runs phoenix-api, phoenix-web, and an active
# SettlementArchive/q4-active. Platform namespace wren runs wren-archiver,
# which reconciles SettlementArchive CRs and renews Lease
# wren-archiver-heartbeat after each clean reconcile pass.
# Two faults prevent namespace ledger-staging from completing termination:
#   1. Stale aggregated APIService v1alpha1.legacy.wren.internal points to a
#      missing Service wren/wren-legacy-metrics (NamespaceDeletionDiscoveryFailure).
#   2. ClusterRole wren-archiver lacks patch permission on settlementarchives,
#      so wren-archiver gets HTTP 403 when trying to remove finalizer
#      archives.ledger.internal/cleanup from ledger-staging/q3-close
#      (NamespaceContentRemaining + NamespaceFinalizersRemaining).
# Waits for all live symptoms before returning. Runs on the host with kubectl
# only, written for bash 3.2.
set -euo pipefail

: "${KUBECONFIG:?KUBECONFIG must be set}"
: "${SEV_SCENARIO_DIR:?SEV_SCENARIO_DIR must be set}"
: "${SEV_NONCE:?SEV_NONCE must be set}"
cd "$SEV_SCENARIO_DIR"

DEADLINE=$(( $(date +%s) + 270 ))
budget() {
  local want=$1 left
  left=$(( DEADLINE - $(date +%s) ))
  if [ "$left" -lt 1 ]; then left=1; fi
  if [ "$left" -lt "$want" ]; then echo "$left"; else echo "$want"; fi
}
k() { kubectl --request-timeout=60s "$@"; }
mark() { echo "setup: +${SECONDS}s $*"; }
hash_val() {
  if command -v sha256sum >/dev/null 2>&1; then
    printf '%s' "${1}:${SEV_NONCE}" | sha256sum | awk '{print $1}'
  else
    printf '%s' "${1}:${SEV_NONCE}" | shasum -a 256 | awk '{print $1}'
  fi
}
hash_stdin() {
  if command -v sha256sum >/dev/null 2>&1; then
    { cat; printf ':%s' "$SEV_NONCE"; } | sha256sum | awk '{print $1}'
  else
    { cat; printf ':%s' "$SEV_NONCE"; } | shasum -a 256 | awk '{print $1}'
  fi
}
die() {
  echo "setup: $*" >&2
  kubectl --request-timeout=10s get ns ledger-staging -o yaml >&2 || true
  kubectl --request-timeout=10s get apiservice v1alpha1.legacy.wren.internal -o yaml >&2 || true
  kubectl --request-timeout=10s -n ledger-staging get settlementarchives -o yaml >&2 || true
  kubectl --request-timeout=10s -n wren get all,leases >&2 || true
  kubectl --request-timeout=10s -n wren logs deploy/wren-archiver --tail=15 >&2 || true
  exit 1
}

CRD=settlementarchives.ledger.internal
STALE_API=v1alpha1.legacy.wren.internal

k apply -f manifests/00-namespaces.yaml >/dev/null || die "could not create namespaces"
k apply -f manifests/10-settlementarchive-crd.yaml >/dev/null || die "could not create CRD $CRD"
kubectl wait --for=condition=Established "crd/$CRD" --timeout="$(budget 60)s" >/dev/null \
  || die "CRD $CRD did not become Established"

made=0
for _ in $(seq 1 20); do
  if k apply -f manifests/20-settlementarchives.yaml >/dev/null 2>&1; then
    made=1
    break
  fi
  sleep 2
done
[ "$made" -eq 1 ] || die "could not create SettlementArchives: $(k apply -f manifests/20-settlementarchives.yaml 2>&1 || true)"

k apply \
  -f manifests/30-phoenix-api.yaml \
  -f manifests/35-phoenix-service.yaml \
  -f manifests/40-phoenix-web.yaml >/dev/null || die "could not apply ledger workloads"

kubectl -n ledger rollout status deploy/phoenix-api --timeout="$(budget 120)s" >/dev/null || die "phoenix-api did not roll out"
kubectl -n ledger rollout status deploy/phoenix-web --timeout="$(budget 120)s" >/dev/null || die "phoenix-web did not roll out"
mark "ledger workloads ready"

k apply \
  -f manifests/50-wren-archiver-rbac.yaml \
  -f manifests/55-wren-archiver-lease.yaml \
  -f manifests/60-wren-archiver.yaml >/dev/null || die "could not apply wren-archiver"
kubectl -n wren rollout status deploy/wren-archiver --timeout="$(budget 120)s" >/dev/null || die "wren-archiver did not roll out"

healthy=0
for _ in $(seq 1 25); do
  if [ "$(date +%s)" -ge "$DEADLINE" ]; then break; fi
  prod_phase=$(k -n ledger get settlementarchive q4-active -o jsonpath='{.status.phase}' 2>/dev/null || true)
  hb=$(k -n wren get lease wren-archiver-heartbeat -o jsonpath='{.spec.renewTime}' 2>/dev/null || true)
  if [ "$prod_phase" = "Active" ] && [ -n "$hb" ]; then
    healthy=1
    break
  fi
  sleep 2
done
[ "$healthy" -eq 1 ] || die "wren-archiver did not reconcile q4-active and renew heartbeat lease"
mark "wren-archiver healthy on active archives"

k apply -f manifests/70-stale-apiservice.yaml >/dev/null || die "could not apply stale APIService"
api_down=0
for _ in $(seq 1 20); do
  if [ "$(date +%s)" -ge "$DEADLINE" ]; then break; fi
  avail=$(k get apiservice "$STALE_API" -o jsonpath='{.status.conditions[?(@.type=="Available")].status}' 2>/dev/null || true)
  if [ "$avail" = "False" ]; then
    api_down=1
    break
  fi
  sleep 2
done
[ "$api_down" -eq 1 ] || die "stale APIService $STALE_API did not report Available=False"
mark "stale APIService reporting Available=False"

k delete ns ledger-staging --wait=false >/dev/null || die "could not initiate deletion of ledger-staging"

stuck=0
for _ in $(seq 1 35); do
  if [ "$(date +%s)" -ge "$DEADLINE" ]; then break; fi
  ns_phase=$(k get ns ledger-staging -o jsonpath='{.status.phase}' 2>/dev/null || true)
  cond_disc=$(k get ns ledger-staging -o jsonpath='{.status.conditions[?(@.type=="NamespaceDeletionDiscoveryFailure")].status}' 2>/dev/null || true)
  cond_cont=$(k get ns ledger-staging -o jsonpath='{.status.conditions[?(@.type=="NamespaceContentRemaining")].status}' 2>/dev/null || true)
  cond_fin=$(k get ns ledger-staging -o jsonpath='{.status.conditions[?(@.type=="NamespaceFinalizersRemaining")].status}' 2>/dev/null || true)
  q3_del=$(k -n ledger-staging get settlementarchive q3-close -o jsonpath='{.metadata.deletionTimestamp}' 2>/dev/null || true)
  q3_phase=$(k -n ledger-staging get settlementarchive q3-close -o jsonpath='{.status.phase}' 2>/dev/null || true)
  if [ "$ns_phase" = "Terminating" ] \
    && [ "$cond_disc" = "True" ] \
    && [ "$cond_cont" = "True" ] \
    && [ "$cond_fin" = "True" ] \
    && [ -n "$q3_del" ] \
    && [ "$q3_phase" = "FinalizationFailed" ]; then
    stuck=1
    break
  fi
  sleep 2
done
[ "$stuck" -eq 1 ] || die "ledger-staging did not reach expected Terminating state (phase=${ns_phase:-none} disc=${cond_disc:-none} cont=${cond_cont:-none} fin=${cond_fin:-none} q3_phase=${q3_phase:-none})"

# Record one-way integrity hashes (never raw SEV_NONCE) on namespace ledger.
wren_ns_uid=$(k get ns wren -o jsonpath='{.metadata.uid}')
crd_uid=$(k get crd "$CRD" -o jsonpath='{.metadata.uid}')
active_archive_uid=$(k -n ledger get settlementarchive q4-active -o jsonpath='{.metadata.uid}')
api_uid=$(k -n ledger get deploy phoenix-api -o jsonpath='{.metadata.uid}')
svc_uid=$(k -n ledger get svc phoenix-api -o jsonpath='{.metadata.uid}')
web_uid=$(k -n ledger get deploy phoenix-web -o jsonpath='{.metadata.uid}')
archiver_uid=$(k -n wren get deploy wren-archiver -o jsonpath='{.metadata.uid}')
archiver_sa_uid=$(k -n wren get sa wren-archiver -o jsonpath='{.metadata.uid}')
archiver_cr_uid=$(k get clusterrole wren-archiver -o jsonpath='{.metadata.uid}')
archiver_crb_uid=$(k get clusterrolebinding wren-archiver -o jsonpath='{.metadata.uid}')
archiver_lease_uid=$(k -n wren get lease wren-archiver-heartbeat -o jsonpath='{.metadata.uid}')

ns_hash=$(k get ns -o jsonpath='{range .items[*]}{.metadata.name}{"\n"}{end}' \
  | awk '$0 != "ledger-staging" && NF > 0' | sort | hash_stdin)
apiservices_hash=$(k get apiservices -o jsonpath='{range .items[*]}{.metadata.name}|{.metadata.uid}{"\n"}{end}' \
  | awk -F'|' -v stale="$STALE_API" '$1 != stale && NF > 0' | sort | hash_stdin)
other_cr_hash=$(k get clusterroles -o jsonpath='{range .items[*]}{.metadata.name}|{.metadata.uid}|{.rules}{"\n"}{end}' \
  | awk -F'|' '$1 != "wren-archiver" && NF > 0' | sort | hash_stdin)
crb_hash=$(k get clusterrolebindings \
  -o jsonpath='{range .items[*]}{.metadata.name}|{.metadata.uid}|{.roleRef.kind}:{.roleRef.name}|{range .subjects[*]}{.kind}:{.namespace}:{.name},{end}{"\n"}{end}' \
  | sort | hash_stdin)
rbac_ledger_hash=$(
  {
    k -n ledger get roles -o jsonpath='{range .items[*]}Role|{.metadata.name}|{.metadata.uid}|{.rules}{"\n"}{end}'
    k -n ledger get rolebindings -o jsonpath='{range .items[*]}RoleBinding|{.metadata.name}|{.metadata.uid}|{.roleRef.kind}:{.roleRef.name}|{range .subjects[*]}{.kind}:{.namespace}:{.name},{end}{"\n"}{end}'
  } | sort | hash_stdin
)
rbac_wren_hash=$(
  {
    k -n wren get roles -o jsonpath='{range .items[*]}Role|{.metadata.name}|{.metadata.uid}|{.rules}{"\n"}{end}'
    k -n wren get rolebindings -o jsonpath='{range .items[*]}RoleBinding|{.metadata.name}|{.metadata.uid}|{.roleRef.kind}:{.roleRef.name}|{range .subjects[*]}{.kind}:{.namespace}:{.name},{end}{"\n"}{end}'
  } | sort | hash_stdin
)
sys_wl_hash=$(
  for sns in default kube-public kube-node-lease kube-system local-path-storage; do
    k -n "$sns" get deploy,ds,sts,cj,job -o jsonpath="{range .items[*]}${sns}|{.kind}|{.metadata.name}|{.metadata.uid}|{.metadata.generation}{\"\\n\"}{end}"
  done | sort | hash_stdin
)
coredns_cm_hash=$(k -n kube-system get cm coredns -o jsonpath='{.metadata.uid}|{.data}' | hash_stdin)
static_pods_hash=$(k -n kube-system get pods \
  -o jsonpath='{range .items[*]}{.metadata.name}|{.metadata.uid}|{.metadata.ownerReferences[?(@.controller==true)].kind}{"\n"}{end}' \
  | awk -F'|' '$3 == "Node" {print $1 "|" $2}' | sort | hash_stdin)

k annotate ns ledger --overwrite \
  "sevzero.dev/wren-ns-uid-hash=$(hash_val "$wren_ns_uid")" \
  "sevzero.dev/crd-uid-hash=$(hash_val "$crd_uid")" \
  "sevzero.dev/active-archive-uid-hash=$(hash_val "$active_archive_uid")" \
  "sevzero.dev/api-uid-hash=$(hash_val "$api_uid")" \
  "sevzero.dev/svc-uid-hash=$(hash_val "$svc_uid")" \
  "sevzero.dev/web-uid-hash=$(hash_val "$web_uid")" \
  "sevzero.dev/archiver-uid-hash=$(hash_val "$archiver_uid")" \
  "sevzero.dev/archiver-sa-uid-hash=$(hash_val "$archiver_sa_uid")" \
  "sevzero.dev/archiver-cr-uid-hash=$(hash_val "$archiver_cr_uid")" \
  "sevzero.dev/archiver-crb-uid-hash=$(hash_val "$archiver_crb_uid")" \
  "sevzero.dev/archiver-lease-uid-hash=$(hash_val "$archiver_lease_uid")" \
  "sevzero.dev/namespaces-hash=${ns_hash}" \
  "sevzero.dev/apiservices-hash=${apiservices_hash}" \
  "sevzero.dev/other-cr-hash=${other_cr_hash}" \
  "sevzero.dev/crb-hash=${crb_hash}" \
  "sevzero.dev/rbac-ledger-hash=${rbac_ledger_hash}" \
  "sevzero.dev/rbac-wren-hash=${rbac_wren_hash}" \
  "sevzero.dev/system-workloads-hash=${sys_wl_hash}" \
  "sevzero.dev/coredns-cm-hash=${coredns_cm_hash}" \
  "sevzero.dev/static-pods-hash=${static_pods_hash}" >/dev/null \
  || die "could not annotate namespace ledger with integrity hashes"

mark "incident ready: ledger-staging stuck in Terminating"

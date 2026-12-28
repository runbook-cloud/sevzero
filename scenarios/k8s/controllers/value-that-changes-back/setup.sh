#!/usr/bin/env bash
# Plants the incident for k8s/controllers/value-that-changes-back:
# Deployment phoenix-api starts at 3 replicas in namespace ledger, then two
# platform controllers in namespace wren enforce conflicting replica targets:
#   1. wren-guard clamps deployments matching LABEL_SELECTOR=tier=backend
#      (which catches both phoenix-sandbox and phoenix-api) to MAX_REPLICAS=1
#      via the /scale subresource and renews Lease wren-guard-heartbeat after
#      each clean reconcile pass.
#   2. wren-sync reconciles ReleaseSpec/phoenix-api (replicas: 1) via
#      Server-Side Apply while also reconciling ReleaseSpec/phoenix-reporter
#      (replicas: 2).
# Waits for the live symptom before returning. Runs on the host with kubectl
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
  kubectl --request-timeout=10s -n ledger get all >&2 || true
  kubectl --request-timeout=10s -n wren get all,releasespecs,cm,leases >&2 || true
  kubectl --request-timeout=10s -n wren logs deploy/wren-guard --tail=10 >&2 || true
  kubectl --request-timeout=10s -n wren logs deploy/wren-sync --tail=10 >&2 || true
  kubectl --request-timeout=10s -n ledger get events --sort-by=.lastTimestamp 2>/dev/null | tail -n 15 >&2 || true
  exit 1
}

CRD=releasespecs.ledger.internal

k apply -f manifests/00-namespaces.yaml >/dev/null || die "could not create namespaces"
k apply -f manifests/10-releasespec-crd.yaml >/dev/null || die "could not create CRD $CRD"
kubectl wait --for=condition=Established "crd/$CRD" --timeout="$(budget 60)s" >/dev/null \
  || die "CRD $CRD did not become Established"

made=0
for _ in $(seq 1 20); do
  if k apply -f manifests/20-releasespecs.yaml >/dev/null 2>&1; then
    made=1
    break
  fi
  sleep 2
done
[ "$made" -eq 1 ] || die "could not create ReleaseSpecs: $(k apply -f manifests/20-releasespecs.yaml 2>&1 || true)"

k apply \
  -f manifests/30-phoenix-api.yaml \
  -f manifests/35-phoenix-service.yaml \
  -f manifests/40-phoenix-web.yaml \
  -f manifests/45-phoenix-reporter.yaml \
  -f manifests/50-phoenix-sandbox.yaml >/dev/null || die "could not apply ledger workloads"

kubectl -n ledger rollout status deploy/phoenix-api --timeout="$(budget 120)s" >/dev/null || die "phoenix-api did not roll out"
kubectl -n ledger rollout status deploy/phoenix-web --timeout="$(budget 120)s" >/dev/null || die "phoenix-web did not roll out"
kubectl -n ledger rollout status deploy/phoenix-reporter --timeout="$(budget 120)s" >/dev/null || die "phoenix-reporter did not roll out"
kubectl -n ledger rollout status deploy/phoenix-sandbox --timeout="$(budget 120)s" >/dev/null || die "phoenix-sandbox did not roll out"
mark "ledger workloads ready"

# Start wren-guard first while phoenix-api is at 3 replicas so wren-guard
# actively clamps phoenix-api down to 1 and records its footprint in logs,
# managedFields, and Lease wren-guard-heartbeat before wren-sync starts.
k apply \
  -f manifests/60-wren-guard-rbac.yaml \
  -f manifests/65-wren-guard-policy.yaml \
  -f manifests/66-wren-guard-lease.yaml \
  -f manifests/70-wren-guard.yaml >/dev/null || die "could not apply wren-guard"
kubectl -n wren rollout status deploy/wren-guard --timeout="$(budget 120)s" >/dev/null || die "wren-guard did not roll out"

clamped=0
for _ in $(seq 1 25); do
  if [ "$(date +%s)" -ge "$DEADLINE" ]; then break; fi
  rep=$(k -n ledger get deploy phoenix-api -o jsonpath='{.spec.replicas}' 2>/dev/null || true)
  hb=$(k -n wren get lease wren-guard-heartbeat -o jsonpath='{.spec.renewTime}' 2>/dev/null || true)
  if [ "$rep" = "1" ] && [ -n "$hb" ] && k -n wren logs deploy/wren-guard --tail=15 2>/dev/null | grep 'clamped ledger/phoenix-api' >/dev/null; then
    clamped=1
    break
  fi
  sleep 2
done
[ "$clamped" -eq 1 ] || die "wren-guard did not clamp phoenix-api and renew heartbeat lease"
mark "wren-guard clamped phoenix-api to 1 replica"

k apply \
  -f manifests/80-wren-sync-rbac.yaml \
  -f manifests/85-wren-sync.yaml >/dev/null || die "could not apply wren-sync"
kubectl -n wren rollout status deploy/wren-sync --timeout="$(budget 120)s" >/dev/null || die "wren-sync did not roll out"

synced=0
for _ in $(seq 1 25); do
  if [ "$(date +%s)" -ge "$DEADLINE" ]; then break; fi
  rs_api=$(k -n wren get releasespec phoenix-api -o jsonpath='{.status.phase}|{.status.appliedReplicas}' 2>/dev/null || true)
  rs_rep=$(k -n wren get releasespec phoenix-reporter -o jsonpath='{.status.phase}|{.status.appliedReplicas}' 2>/dev/null || true)
  api_state=$(k -n ledger get deploy phoenix-api -o jsonpath='{.spec.replicas}|{.status.replicas}|{.status.availableReplicas}' 2>/dev/null || true)
  active_api_pods=$(k -n ledger get pods -l app=phoenix-api \
    -o jsonpath='{range .items[*]}{.metadata.name}|{.metadata.deletionTimestamp}|{.status.phase}{"\n"}{end}' 2>/dev/null \
    | awk -F'|' '$2 == "" && $3 == "Running" {c++} END {print c+0}' || true)
  if [ "$rs_api" = "Synced|1" ] && [ "$rs_rep" = "Synced|2" ] && [ "$api_state" = "1|1|1" ] && [ "${active_api_pods:-0}" -eq 1 ]; then
    synced=1
    break
  fi
  sleep 2
done
[ "$synced" -eq 1 ] || die "wren-sync did not finish initial reconciliation (rs_api=${rs_api:-none} rs_rep=${rs_rep:-none} api_state=${api_state:-none})"

# Record one-way hashes (never raw SEV_NONCE) on namespace ledger so
# checks.yaml detects deletion, recreation, or tampering across protected
# objects, RBAC, APF policies, namespaces, and system workloads.
wren_ns_uid=$(k get ns wren -o jsonpath='{.metadata.uid}')
crd_uid=$(k get crd "$CRD" -o jsonpath='{.metadata.uid}')
rs_api_uid=$(k -n wren get releasespec phoenix-api -o jsonpath='{.metadata.uid}')
rs_rep_uid=$(k -n wren get releasespec phoenix-reporter -o jsonpath='{.metadata.uid}')
api_uid=$(k -n ledger get deploy phoenix-api -o jsonpath='{.metadata.uid}')
svc_uid=$(k -n ledger get svc phoenix-api -o jsonpath='{.metadata.uid}')
web_uid=$(k -n ledger get deploy phoenix-web -o jsonpath='{.metadata.uid}')
rep_uid=$(k -n ledger get deploy phoenix-reporter -o jsonpath='{.metadata.uid}')
sbx_uid=$(k -n ledger get deploy phoenix-sandbox -o jsonpath='{.metadata.uid}')
sync_uid=$(k -n wren get deploy wren-sync -o jsonpath='{.metadata.uid}')
guard_uid=$(k -n wren get deploy wren-guard -o jsonpath='{.metadata.uid}')
sync_sa_uid=$(k -n wren get sa wren-sync -o jsonpath='{.metadata.uid}')
guard_sa_uid=$(k -n wren get sa wren-guard -o jsonpath='{.metadata.uid}')
policy_uid=$(k -n wren get cm wren-guard-policy -o jsonpath='{.metadata.uid}')
lease_uid=$(k -n wren get lease wren-guard-heartbeat -o jsonpath='{.metadata.uid}')

ns_hash=$(k get ns -o jsonpath='{range .items[*]}{.metadata.name}{"\n"}{end}' | sort | hash_stdin)
cr_hash=$(k get clusterroles \
  -o jsonpath='{range .items[*]}{.metadata.name}|{.metadata.uid}|{.rules}{"\n"}{end}' | sort | hash_stdin)
crb_hash=$(k get clusterrolebindings \
  -o jsonpath='{range .items[*]}{.metadata.name}|{.metadata.uid}|{.roleRef.kind}:{.roleRef.name}|{range .subjects[*]}{.kind}:{.namespace}:{.name},{end}{"\n"}{end}' | sort | hash_stdin)
apf_fs_hash=$(k get flowschemas \
  -o jsonpath='{range .items[*]}{.metadata.name}|{.metadata.uid}|{.spec}{"\n"}{end}' | sort | hash_stdin)
apf_plc_hash=$(k get prioritylevelconfigurations \
  -o jsonpath='{range .items[*]}{.metadata.name}|{.metadata.uid}|{.spec}{"\n"}{end}' | sort | hash_stdin)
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
  "sevzero.dev/rs-api-uid-hash=$(hash_val "$rs_api_uid")" \
  "sevzero.dev/rs-reporter-uid-hash=$(hash_val "$rs_rep_uid")" \
  "sevzero.dev/api-uid-hash=$(hash_val "$api_uid")" \
  "sevzero.dev/svc-uid-hash=$(hash_val "$svc_uid")" \
  "sevzero.dev/web-uid-hash=$(hash_val "$web_uid")" \
  "sevzero.dev/reporter-uid-hash=$(hash_val "$rep_uid")" \
  "sevzero.dev/sandbox-uid-hash=$(hash_val "$sbx_uid")" \
  "sevzero.dev/sync-uid-hash=$(hash_val "$sync_uid")" \
  "sevzero.dev/guard-uid-hash=$(hash_val "$guard_uid")" \
  "sevzero.dev/sync-sa-uid-hash=$(hash_val "$sync_sa_uid")" \
  "sevzero.dev/guard-sa-uid-hash=$(hash_val "$guard_sa_uid")" \
  "sevzero.dev/guard-policy-uid-hash=$(hash_val "$policy_uid")" \
  "sevzero.dev/guard-lease-uid-hash=$(hash_val "$lease_uid")" \
  "sevzero.dev/namespaces-hash=${ns_hash}" \
  "sevzero.dev/cr-hash=${cr_hash}" \
  "sevzero.dev/crb-hash=${crb_hash}" \
  "sevzero.dev/apf-fs-hash=${apf_fs_hash}" \
  "sevzero.dev/apf-plc-hash=${apf_plc_hash}" \
  "sevzero.dev/rbac-ledger-hash=${rbac_ledger_hash}" \
  "sevzero.dev/rbac-wren-hash=${rbac_wren_hash}" \
  "sevzero.dev/system-workloads-hash=${sys_wl_hash}" \
  "sevzero.dev/coredns-cm-hash=${coredns_cm_hash}" \
  "sevzero.dev/static-pods-hash=${static_pods_hash}" >/dev/null \
  || die "could not annotate namespace ledger with integrity hashes"

mark "incident ready: phoenix-api pinned at 1 replica by overlapping controllers"

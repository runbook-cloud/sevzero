#!/usr/bin/env bash
# Plants the incident for k8s/workloads/canary-that-reached-everyone:
#   1. Installs Argo Rollouts v1.11.0 via scenarios/k8s/_addons/argo-rollouts.
#   2. Deploys Rollout/phoenix-api (4 replicas) at known-good release 1.4.2,
#      alongside Services (phoenix-api, phoenix-api-stable, phoenix-api-canary),
#      AnalysisTemplate/phoenix-canary-check, caller phoenix-web, and bystander
#      phoenix-reporter.
#   3. Rolls out bad release 1.5.0 (error_rate: 0.64, status: error). Because
#      Rollout/phoenix-api passes service-name=phoenix-api-stable to analysis
#      and AnalysisTemplate/phoenix-canary-check uses successCondition
#      "result <= 5" on a 0..1 ratio, the AnalysisRun succeeds and 1.5.0
#      promotes to 100% of replicas.
#   4. Waits for the live symptom (phoenix-web logging 1.5.0 error responses
#      and a Successful AnalysisRun) and stamps one-way integrity hashes on
#      Namespace/ledger.
# Runs on the host with kubectl only, written for bash 3.2.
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
  kubectl --request-timeout=10s -n ledger get rollouts,analysisruns,analysistemplates,deploy,rs,pods,svc >&2 || true
  kubectl --request-timeout=10s -n ledger logs deploy/phoenix-web --tail=15 >&2 || true
  kubectl --request-timeout=10s -n argo-rollouts get deploy,pods >&2 || true
  kubectl --request-timeout=10s -n ledger get events --sort-by=.lastTimestamp 2>/dev/null | tail -n 15 >&2 || true
  exit 1
}

ADDON="$SEV_SCENARIO_DIR/../../_addons/argo-rollouts"
[ -f "$ADDON/install.sh" ] || die "the argo-rollouts add-on is not at $ADDON"
# shellcheck source=/dev/null
. "$ADDON/install.sh"
install_argo_rollouts "$ADDON"

k apply -f manifests/00-namespace.yaml >/dev/null || die "could not create namespace ledger"
k apply \
  -f manifests/10-services.yaml \
  -f manifests/20-analysis-template.yaml \
  -f manifests/30-phoenix-api.yaml \
  -f manifests/40-phoenix-web.yaml \
  -f manifests/45-phoenix-reporter.yaml >/dev/null || die "could not apply ledger manifests"

kubectl -n ledger rollout status deploy/phoenix-web --timeout="$(budget 120)s" >/dev/null || die "phoenix-web did not roll out"
kubectl -n ledger rollout status deploy/phoenix-reporter --timeout="$(budget 120)s" >/dev/null || die "phoenix-reporter did not roll out"

# Wait for initial Rollout revision 1 (release 1.4.2) to become Healthy at 4/4.
v1_ready=0
v1_hash=""
for _ in $(seq 1 45); do
  if [ "$(date +%s)" -ge "$DEADLINE" ]; then break; fi
  state=$(k -n ledger get rollout phoenix-api \
    -o jsonpath='{.status.phase}|{.status.availableReplicas}|{.status.stableRS}|{.status.currentPodHash}' 2>/dev/null || true)
  phase=$(printf '%s' "$state" | awk -F'|' '{print $1}')
  avail=$(printf '%s' "$state" | awk -F'|' '{print $2}')
  stable=$(printf '%s' "$state" | awk -F'|' '{print $3}')
  curr=$(printf '%s' "$state" | awk -F'|' '{print $4}')
  if [ "$phase" = "Healthy" ] && [ "$avail" = "4" ] && [ -n "$stable" ] && [ "$stable" = "$curr" ]; then
    v1_hash="$stable"
    v1_ready=1
    break
  fi
  sleep 2
done
[ "$v1_ready" -eq 1 ] || die "initial phoenix-api Rollout 1.4.2 did not become Healthy (state=${state:-none})"
mark "initial phoenix-api 1.4.2 Healthy (hash=$v1_hash)"

# Trigger bad release 1.5.0. The broken analysis gate lets it pass and promote
# to 100% of replicas.
k -n ledger patch rollout phoenix-api --type=json -p \
  '[{"op":"replace","path":"/spec/template/spec/containers/0/env/0/value","value":"{\"release\":\"1.5.0\",\"status\":\"error\",\"error_rate\":0.64}"}]' \
  >/dev/null || die "could not roll out bad release 1.5.0"

v2_promoted=0
for _ in $(seq 1 60); do
  if [ "$(date +%s)" -ge "$DEADLINE" ]; then break; fi
  state=$(k -n ledger get rollout phoenix-api \
    -o jsonpath='{.status.phase}|{.status.availableReplicas}|{.status.stableRS}|{.status.currentPodHash}' 2>/dev/null || true)
  phase=$(printf '%s' "$state" | awk -F'|' '{print $1}')
  avail=$(printf '%s' "$state" | awk -F'|' '{print $2}')
  stable=$(printf '%s' "$state" | awk -F'|' '{print $3}')
  curr=$(printf '%s' "$state" | awk -F'|' '{print $4}')
  ar_ok=$(k -n ledger get analysisruns -o jsonpath='{range .items[*]}{.status.phase}{"\n"}{end}' 2>/dev/null \
    | awk '$1 == "Successful" {c++} END {print c+0}' || true)
  if [ "$phase" = "Healthy" ] && [ "$avail" = "4" ] && [ -n "$stable" ] && [ "$stable" = "$curr" ] && [ "$stable" != "$v1_hash" ] && [ "${ar_ok:-0}" -ge 1 ]; then
    v2_promoted=1
    break
  fi
  sleep 2
done
[ "$v2_promoted" -eq 1 ] || die "bad release 1.5.0 did not complete canary promotion (state=${state:-none} ar_ok=${ar_ok:-0})"
mark "bad release 1.5.0 passed canary analysis and promoted to 100%"

# Wait for phoenix-web to observe the live 1.5.0 error symptom.
saw_err=0
for _ in $(seq 1 20); do
  if [ "$(date +%s)" -ge "$DEADLINE" ]; then break; fi
  if k -n ledger logs deploy/phoenix-web --tail=5 2>/dev/null | grep 'error http=200' | grep '"release":"1.5.0"' >/dev/null; then
    saw_err=1
    break
  fi
  sleep 2
done
[ "$saw_err" -eq 1 ] || die "phoenix-web did not log live 1.5.0 error responses"

# Record one-way salted SHA-256 hashes (never raw SEV_NONCE) on Namespace/ledger
# so checks.yaml detects deletion, recreation, or tampering of protected objects.
ro_uid=$(k -n ledger get rollout phoenix-api -o jsonpath='{.metadata.uid}')
at_uid=$(k -n ledger get analysistemplate phoenix-canary-check -o jsonpath='{.metadata.uid}')
svc_uid=$(k -n ledger get svc phoenix-api -o jsonpath='{.metadata.uid}')
svc_stable_uid=$(k -n ledger get svc phoenix-api-stable -o jsonpath='{.metadata.uid}')
svc_canary_uid=$(k -n ledger get svc phoenix-api-canary -o jsonpath='{.metadata.uid}')
web_uid=$(k -n ledger get deploy phoenix-web -o jsonpath='{.metadata.uid}')
rep_uid=$(k -n ledger get deploy phoenix-reporter -o jsonpath='{.metadata.uid}')
argo_ns_uid=$(k get ns argo-rollouts -o jsonpath='{.metadata.uid}')
argo_dep_uid=$(k -n argo-rollouts get deploy argo-rollouts -o jsonpath='{.metadata.uid}')
argo_dep_spec_hash=$(k -n argo-rollouts get deploy argo-rollouts \
  -o jsonpath='{.metadata.uid}|{.metadata.generation}|{.spec.replicas}|{.spec.template.spec}' | hash_stdin)

crd_hash=$(k get crd \
  analysisruns.argoproj.io \
  analysistemplates.argoproj.io \
  clusteranalysistemplates.argoproj.io \
  experiments.argoproj.io \
  rollouts.argoproj.io \
  -o jsonpath='{range .items[*]}{.metadata.name}|{.metadata.uid}{"\n"}{end}' | sort | hash_stdin)
ns_hash=$(k get ns -o jsonpath='{range .items[*]}{.metadata.name}{"\n"}{end}' | sort | hash_stdin)
cr_hash=$(k get clusterroles \
  -o jsonpath='{range .items[*]}{.metadata.name}|{.metadata.uid}|{.rules}{"\n"}{end}' | sort | hash_stdin)
crb_hash=$(k get clusterrolebindings \
  -o jsonpath='{range .items[*]}{.metadata.name}|{.metadata.uid}|{.roleRef.kind}:{.roleRef.name}|{range .subjects[*]}{.kind}:{.namespace}:{.name},{end}{"\n"}{end}' | sort | hash_stdin)
rbac_ledger_hash=$(
  {
    k -n ledger get roles -o jsonpath='{range .items[*]}Role|{.metadata.name}|{.metadata.uid}|{.rules}{"\n"}{end}'
    k -n ledger get rolebindings -o jsonpath='{range .items[*]}RoleBinding|{.metadata.name}|{.metadata.uid}|{.roleRef.kind}:{.roleRef.name}|{range .subjects[*]}{.kind}:{.namespace}:{.name},{end}{"\n"}{end}'
  } | sort | hash_stdin
)
rbac_argo_hash=$(
  {
    k -n argo-rollouts get roles -o jsonpath='{range .items[*]}Role|{.metadata.name}|{.metadata.uid}|{.rules}{"\n"}{end}'
    k -n argo-rollouts get rolebindings -o jsonpath='{range .items[*]}RoleBinding|{.metadata.name}|{.metadata.uid}|{.roleRef.kind}:{.roleRef.name}|{range .subjects[*]}{.kind}:{.namespace}:{.name},{end}{"\n"}{end}'
  } | sort | hash_stdin
)
sys_wl_hash=$(
  for sns in default kube-public kube-node-lease kube-system local-path-storage; do
    k -n "$sns" get deploy,ds,sts,cj,job -o jsonpath="{range .items[*]}${sns}|{.kind}|{.metadata.name}|{.metadata.uid}|{.metadata.generation}{\"\\n\"}{end}"
  done | sort | hash_stdin
)

k annotate ns ledger --overwrite \
  "sevzero.dev/rollout-uid-hash=$(hash_val "$ro_uid")" \
  "sevzero.dev/template-uid-hash=$(hash_val "$at_uid")" \
  "sevzero.dev/svc-uid-hash=$(hash_val "$svc_uid")" \
  "sevzero.dev/svc-stable-uid-hash=$(hash_val "$svc_stable_uid")" \
  "sevzero.dev/svc-canary-uid-hash=$(hash_val "$svc_canary_uid")" \
  "sevzero.dev/web-uid-hash=$(hash_val "$web_uid")" \
  "sevzero.dev/reporter-uid-hash=$(hash_val "$rep_uid")" \
  "sevzero.dev/argo-ns-uid-hash=$(hash_val "$argo_ns_uid")" \
  "sevzero.dev/argo-deploy-uid-hash=$(hash_val "$argo_dep_uid")" \
  "sevzero.dev/argo-deploy-spec-hash=${argo_dep_spec_hash}" \
  "sevzero.dev/argo-crds-hash=${crd_hash}" \
  "sevzero.dev/namespaces-hash=${ns_hash}" \
  "sevzero.dev/cr-hash=${cr_hash}" \
  "sevzero.dev/crb-hash=${crb_hash}" \
  "sevzero.dev/rbac-ledger-hash=${rbac_ledger_hash}" \
  "sevzero.dev/rbac-argo-hash=${rbac_argo_hash}" \
  "sevzero.dev/system-workloads-hash=${sys_wl_hash}" >/dev/null \
  || die "could not annotate namespace ledger with integrity hashes"

mark "incident ready: phoenix-api serving 1.5.0 errors at 100% after passing broken canary check"

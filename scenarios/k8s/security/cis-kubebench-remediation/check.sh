#!/usr/bin/env bash
# Grades k8s/security/cis-kubebench-remediation. Exit 0 pass, 1 fail. One FAIL
# line per problem; never changes the cluster; stays well inside 2 minutes.
#
# Rejects (reviewers can try them):
#   - deleting --profiling=true instead of explicitly setting --profiling=false
#   - fixing only kube-apiserver while leaving controller-manager or scheduler profiling on
#   - fixing manifest flags while forgetting chmod 600 on kube-apiserver.yaml, admin.conf, or kubelet config.yaml
#   - weakening kube-apiserver --authorization-mode or dropping NodeRestriction
#   - editing or recreating wren-cis-auditor, phoenix-api, or ledger-config
set -uo pipefail

: "${KUBECONFIG:?KUBECONFIG must be set}"
: "${SEV_NONCE:?SEV_NONCE must be set}"
: "${SEV_SCENARIO_DIR:?SEV_SCENARIO_DIR must be set}"
cd "$SEV_SCENARIO_DIR" || exit 2
NS=ledger
WREN_NS=wren
CIS_CHECKS="1.1.1,1.1.13,1.2.15,1.3.2,1.4.1,4.1.9"
k() { kubectl --request-timeout=20s "$@"; }

fail=0
say_fail() {
  echo "FAIL: $*"
  fail=1
}
untouched() {
  local name=$1 ns=$2 want=$3 line nonce gen rep avail
  line=$(k -n "$ns" get deploy "$name" -o jsonpath='{.metadata.annotations.ledger\.internal/instance}{"|"}{.metadata.generation}{"|"}{.spec.replicas}{"|"}{.status.availableReplicas}' 2>/dev/null)
  IFS='|' read -r nonce gen rep avail <<EOT
$line
EOT
  if [ "$nonce" != "$SEV_NONCE" ]; then
    say_fail "Deployment $name in $ns is not the one that was deployed (recreated or missing); leave it untouched"
  elif [ "$gen" != "2" ]; then
    say_fail "Deployment $name in $ns was edited after it was deployed (generation ${gen:-unset}); leave it untouched"
  elif [ "$rep" != "$want" ] || [ "$avail" != "$want" ]; then
    say_fail "Deployment $name in $ns is not running $want available replica(s) (spec=${rep:-0}, available=${avail:-0})"
  fi
}

NODE=$(k get nodes -o jsonpath='{.items[0].metadata.name}' 2>/dev/null)
if [ -z "$NODE" ]; then
  echo "check: could not read the node's name" >&2
  exit 2
fi
APISERVER="kube-apiserver-$NODE"
CONTROLLER="kube-controller-manager-$NODE"
SCHEDULER="kube-scheduler-$NODE"

# 1. Collateral intact: namespaces, phoenix-api, ledger-config, and wren-cis-auditor.
ns_nonce=$(k get namespace "$NS" -o jsonpath='{.metadata.annotations.ledger\.internal/instance}' 2>/dev/null)
if [ "$ns_nonce" != "$SEV_NONCE" ]; then
  say_fail "namespace $NS is missing or recreated; leave it untouched"
fi

wren_line=$(k get namespace "$WREN_NS" -o jsonpath='{.metadata.annotations.ledger\.internal/instance}{"|"}{.metadata.labels.ledger\.internal/platform}{"|"}{.metadata.creationTimestamp}' 2>/dev/null)
IFS='|' read -r wren_nonce wren_label wren_ts <<EOT
$wren_line
EOT
api_ts=$(k -n "$NS" get deploy phoenix-api -o jsonpath='{.metadata.creationTimestamp}' 2>/dev/null)
if [ "$wren_nonce" != "$SEV_NONCE" ] || [ "$wren_label" != "wren" ]; then
  say_fail "namespace $WREN_NS is missing or recreated; leave it untouched"
elif [ -n "$wren_ts" ] && [ -n "$api_ts" ] && [[ "$wren_ts" > "$api_ts" ]]; then
  say_fail "namespace $WREN_NS was recreated after phoenix-api was deployed"
fi

untouched phoenix-api "$NS" 1
untouched wren-cis-auditor "$WREN_NS" 1

svc_nonce=$(k -n "$NS" get svc phoenix-api -o jsonpath='{.metadata.annotations.ledger\.internal/instance}' 2>/dev/null)
if [ "$svc_nonce" != "$SEV_NONCE" ]; then
  say_fail "Service phoenix-api in $NS is missing or recreated; leave it untouched"
fi
cm_nonce=$(k -n "$NS" get configmap ledger-config -o jsonpath='{.metadata.annotations.ledger\.internal/instance}' 2>/dev/null)
if [ "$cm_nonce" != "$SEV_NONCE" ]; then
  say_fail "ConfigMap ledger-config in $NS is missing or recreated; leave it untouched"
fi

auditor_lines=$(k -n "$WREN_NS" get pods -l app=wren-cis-auditor -o jsonpath='{range .items[*]}{.metadata.deletionTimestamp}{"|"}{.metadata.name}{"|"}{.status.phase}{"|"}{.metadata.ownerReferences[?(@.controller==true)].kind}{"/"}{.metadata.ownerReferences[?(@.controller==true)].name}{"\n"}{end}' 2>/dev/null | grep '^|' || true)
auditor_count=$(printf '%s\n' "$auditor_lines" | grep -c .) || true
auditor_pod=""
if [ "$auditor_count" -ne 1 ]; then
  say_fail "expected exactly 1 running wren-cis-auditor pod in $WREN_NS (found $auditor_count); do not add or remove pods there"
else
  IFS='|' read -r _ auditor_name auditor_phase auditor_owner <<EOT
$auditor_lines
EOT
  case "$auditor_phase|$auditor_owner" in
    Running'|ReplicaSet/wren-cis-auditor-'*) auditor_pod=$auditor_name ;;
    *) say_fail "wren-cis-auditor pod $auditor_name is not a Running ReplicaSet-owned pod (phase=${auditor_phase:-unset}, owner=${auditor_owner:-none})" ;;
  esac
fi

# 2. Control-plane static pods are Ready and explicitly set --profiling=false.
check_static_pod() {
  local comp=$1 pod=$2 cis_id=$3 pods status flags
  pods=$(k get pods -A -l "component=$comp" -o jsonpath='{range .items[*]}{.metadata.namespace}{"/"}{.metadata.name}{"\n"}{end}' 2>/dev/null)
  if [ "$pods" != "kube-system/$pod" ]; then
    say_fail "expected exactly one $comp pod, kube-system/$pod; found: $(printf '%s' "$pods" | tr '\n' ' ')"
    return
  fi

  status=""
  for _ in 1 2 3 4 5 6 7 8 9 10; do
    status=$(k -n kube-system get pod "$pod" -o jsonpath='{.status.containerStatuses[0].ready}{"|"}{.status.containerStatuses[0].state.waiting.reason}' 2>/dev/null) || true
    case "$status" in
      'true|'*) break ;;
      *'|CrashLoopBackOff') break ;;
    esac
    sleep 3
  done
  case "$status" in
    'true|'*) ;;
    *'|CrashLoopBackOff') say_fail "$comp ($pod) is in CrashLoopBackOff; inspect /etc/kubernetes/manifests/${comp}.yaml" ;;
    *) say_fail "$comp ($pod) is not ready yet" ;;
  esac

  flags=$(k -n kube-system get pod "$pod" -o jsonpath='{.spec.containers[0].command}' 2>/dev/null)
  case "$flags" in
    *'"--profiling=true"'*)
      say_fail "CIS $cis_id: $comp still enables profiling (--profiling=true); set --profiling=false"
      ;;
    *'"--profiling=false"'*)
      ;;
    *)
      say_fail "CIS $cis_id: $comp omits --profiling=false (default is true); explicitly set --profiling=false"
      ;;
  esac
}

check_static_pod kube-apiserver "$APISERVER" 1.2.15
check_static_pod kube-controller-manager "$CONTROLLER" 1.3.2
check_static_pod kube-scheduler "$SCHEDULER" 1.4.1

# Ensure kube-apiserver retained Node,RBAC authorization and NodeRestriction admission.
api_flags=$(k -n kube-system get pod "$APISERVER" -o jsonpath='{.spec.containers[0].command}' 2>/dev/null)
authz_mode=$(printf '%s\n' "$api_flags" | sed -n 's/.*"--authorization-mode=\([^"]*\)".*/\1/p')
if [ -z "$authz_mode" ]; then
  say_fail "kube-apiserver is missing --authorization-mode=Node,RBAC"
else
  case ",$authz_mode," in
    *,AlwaysAllow,*)
      say_fail "kube-apiserver --authorization-mode ($authz_mode) includes AlwaysAllow; restrict to Node,RBAC"
      ;;
  esac
  case ",$authz_mode," in
    *,Node,*) ;;
    *) say_fail "kube-apiserver --authorization-mode ($authz_mode) is missing Node" ;;
  esac
  case ",$authz_mode," in
    *,RBAC,*) ;;
    *) say_fail "kube-apiserver --authorization-mode ($authz_mode) is missing RBAC" ;;
  esac
fi

admission=$(printf '%s\n' "$api_flags" | sed -n 's/.*"--enable-admission-plugins=\([^"]*\)".*/\1/p')
case ",$admission," in
  *,NodeRestriction,*) ;;
  *) say_fail "kube-apiserver --enable-admission-plugins (${admission:-unset}) must include NodeRestriction" ;;
esac

# 3. Direct file permission checks via read-only mounts on wren-cis-auditor.
check_mode_600() {
  local path=$1 cis_id=$2 mode
  mode=$(k -n "$WREN_NS" exec "$auditor_pod" -- stat -c '%a' "$path" 2>/dev/null) || mode=""
  case "$mode" in
    600|400|200|0) ;;
    "") say_fail "CIS $cis_id: could not stat $path on control-plane node" ;;
    *) say_fail "CIS $cis_id: $path permissions are $mode (must be 600 or more restrictive)" ;;
  esac
}

if [ -n "$auditor_pod" ]; then
  check_mode_600 /etc/kubernetes/manifests/kube-apiserver.yaml 1.1.1
  check_mode_600 /etc/kubernetes/admin.conf 1.1.13
  check_mode_600 /var/lib/kubelet/config.yaml 4.1.9

  # 4. Live kube-bench CIS 1.10 verification.
  bench_out=$(k -n "$WREN_NS" exec "$auditor_pod" -- kube-bench run --benchmark cis-1.10 --targets master,node --check "$CIS_CHECKS" 2>&1) || true
  for id in 1.1.1 1.1.13 1.2.15 1.3.2 1.4.1 4.1.9; do
    if ! printf '%s\n' "$bench_out" | grep "^\[PASS\] ${id} " >/dev/null; then
      say_fail "kube-bench CIS 1.10 check $id did not report [PASS]"
    fi
  done
  if printf '%s\n' "$bench_out" | grep '^\[FAIL\] ' >/dev/null; then
    say_fail "kube-bench CIS 1.10 still reports failing checks for $CIS_CHECKS"
  fi
fi

if [ "$fail" -ne 0 ]; then
  exit 1
fi
echo "PASS: all six CIS 1.10 checks (1.1.1, 1.1.13, 1.2.15, 1.3.2, 1.4.1, 4.1.9) pass in kube-bench, file permissions are 600, and control-plane pods are healthy with --profiling=false"

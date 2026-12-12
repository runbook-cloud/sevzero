#!/usr/bin/env bash
# Grades k8s/rbac/guided-rbac-audit step by step.
# Emits STEP <N>: PASS or STEP <N>: FAIL for each of the 3 guided steps.
# Runs on the host with kubectl only, written for bash 3.2.
set -uo pipefail

: "${KUBECONFIG:?KUBECONFIG must be set}"
: "${SEV_NONCE:?SEV_NONCE must be set}"

NS=ledger
SA=wren-reader
ROLE=wren-reader-role
BINDING=wren-reader-binding
ACCOUNT="system:serviceaccount:$NS:$SA"
DEFAULT="system:serviceaccount:$NS:default"
k() { kubectl --request-timeout=30s "$@"; }

fail=0
say_fail() {
  echo "FAIL: $*"
  fail=1
}
hash_uid() {
  local digest
  if command -v sha256sum >/dev/null 2>&1; then
    digest=$(printf '%s:%s' "$1" "$SEV_NONCE" | sha256sum)
  else
    digest=$(printf '%s:%s' "$1" "$SEV_NONCE" | shasum -a 256)
  fi
  printf '%s' "${digest%% *}"
}
can_i() {
  local as=$1 out
  shift
  out=$(k auth can-i "$@" --as="$as" 2>/dev/null) || true
  echo "${out:-no}"
}

ns_hashes=$(k get namespace "$NS" -o jsonpath='{.metadata.annotations.ledger\.internal/cm-uid-hash}{"|"}{.metadata.annotations.ledger\.internal/sec-uid-hash}{"|"}{.metadata.annotations.ledger\.internal/sa-uid-hash}{"|"}{.metadata.annotations.ledger\.internal/reader-uid-hash}' 2>/dev/null || true)
IFS='|' read -r expected_cm_hash expected_sec_hash expected_sa_hash expected_dep_hash <<EOT
$ns_hashes
EOT

# Collateral checks: ledger-config, ledger-secrets, wren-reader SA, and wren-reader Deployment stay untouched.
collateral_ok=1
cm_line=$(k -n "$NS" get configmap ledger-config -o jsonpath='{.metadata.uid}{"|"}{.data.mode}{"|"}{.data.region}' 2>/dev/null || true)
IFS='|' read -r cm_uid cm_mode cm_region <<EOT
$cm_line
EOT
if [ -z "$cm_uid" ] || [ -z "$expected_cm_hash" ] || [ "$(hash_uid "$cm_uid")" != "$expected_cm_hash" ] || [ "$cm_mode" != "audit" ] || [ "$cm_region" != "us-east-1" ]; then
  say_fail "ConfigMap ledger-config was modified or recreated; leave it untouched"
  collateral_ok=0
fi

sec_line=$(k -n "$NS" get secret ledger-secrets -o jsonpath='{.metadata.uid}{"|"}{.data.api_token}' 2>/dev/null || true)
IFS='|' read -r sec_uid sec_tok <<EOT
$sec_line
EOT
if [ -z "$sec_uid" ] || [ -z "$expected_sec_hash" ] || [ "$(hash_uid "$sec_uid")" != "$expected_sec_hash" ] || [ -z "$sec_tok" ]; then
  say_fail "Secret ledger-secrets was modified or recreated; leave it untouched"
  collateral_ok=0
fi

sa_uid=$(k -n "$NS" get serviceaccount "$SA" -o jsonpath='{.metadata.uid}' 2>/dev/null || true)
if [ -z "$sa_uid" ] || [ -z "$expected_sa_hash" ] || [ "$(hash_uid "$sa_uid")" != "$expected_sa_hash" ]; then
  say_fail "ServiceAccount $SA was deleted or recreated; leave it untouched"
  collateral_ok=0
fi

dep_line=$(k -n "$NS" get deploy "$SA" -o jsonpath='{.metadata.uid}{"|"}{.metadata.generation}{"|"}{.spec.replicas}{"|"}{.spec.template.spec.serviceAccountName}' 2>/dev/null || true)
IFS='|' read -r dep_uid dep_gen dep_reps dep_sa <<EOT
$dep_line
EOT
if [ -z "$dep_uid" ] || [ -z "$expected_dep_hash" ] || [ "$(hash_uid "$dep_uid")" != "$expected_dep_hash" ] || [ "$dep_gen" != "1" ] || [ "$dep_reps" != "1" ] || [ "$dep_sa" != "$SA" ]; then
  say_fail "Deployment $SA was modified or recreated; grant RBAC permissions instead of editing the workload"
  collateral_ok=0
fi

# Step 1: ConfigMap rbac-audit-notes records the denied action (get-configmaps).
step1_fail=0
if ! k -n "$NS" get configmap rbac-audit-notes >/dev/null 2>&1; then
  say_fail "ConfigMap rbac-audit-notes does not exist in namespace $NS yet"
  step1_fail=1
else
  got_action=$(k -n "$NS" get configmap rbac-audit-notes -o jsonpath='{.data.denied_action}' 2>/dev/null || true)
  if [ "$got_action" != "get-configmaps" ]; then
    say_fail "ConfigMap rbac-audit-notes data.denied_action is '${got_action:-empty}', expected 'get-configmaps'"
    step1_fail=1
  fi
fi
if [ "$step1_fail" -eq 0 ]; then
  echo "STEP 1: PASS - 403 Forbidden denial recorded in rbac-audit-notes"
else
  echo "STEP 1: FAIL - 403 Forbidden audit finding not recorded in rbac-audit-notes"
fi

# Step 2: Least-privilege Role and RoleBinding for wren-reader.
step2_fail=0
too_much() {
  local label=$1
  shift
  if [ "$(can_i "$ACCOUNT" "$@")" = "yes" ]; then
    say_fail "too much privilege: ServiceAccount $SA can $label"
    step2_fail=1
  fi
}

if ! k -n "$NS" get role "$ROLE" >/dev/null 2>&1; then
  say_fail "Role $ROLE does not exist in namespace $NS"
  step2_fail=1
fi
if ! k -n "$NS" get rolebinding "$BINDING" >/dev/null 2>&1; then
  say_fail "RoleBinding $BINDING does not exist in namespace $NS"
  step2_fail=1
else
  rb_line=$(k -n "$NS" get rolebinding "$BINDING" -o jsonpath='{.roleRef.kind}{"|"}{.roleRef.name}' 2>/dev/null || true)
  IFS='|' read -r ref_kind ref_name <<EOT
$rb_line
EOT
  if [ "$ref_kind" != "Role" ] || [ "$ref_name" != "$ROLE" ]; then
    say_fail "RoleBinding $BINDING must reference Role/$ROLE (got ${ref_kind:-none}/${ref_name:-none})"
    step2_fail=1
  fi
  has_subject=$(k -n "$NS" get rolebinding "$BINDING" -o jsonpath='{range .subjects[*]}{.kind}{"|"}{.name}{"|"}{.namespace}{"\n"}{end}' 2>/dev/null \
    | awk -F'|' -v sa="$SA" -v ns="$NS" '$1 == "ServiceAccount" && $2 == sa && ($3 == ns || $3 == "") { print "yes"; exit }')
  if [ "$has_subject" != "yes" ]; then
    say_fail "RoleBinding $BINDING does not bind ServiceAccount $SA in namespace $NS"
    step2_fail=1
  fi
fi

for verb in get list; do
  if [ "$(can_i "$ACCOUNT" "$verb" configmaps -n "$NS")" != "yes" ]; then
    say_fail "ServiceAccount $SA cannot $verb configmaps in namespace $NS"
    step2_fail=1
  fi
done

too_much "create configmaps in $NS"             create configmaps -n "$NS"
too_much "update configmaps in $NS"             update configmaps -n "$NS"
too_much "patch configmaps in $NS"              patch configmaps -n "$NS"
too_much "delete configmaps in $NS"             delete configmaps -n "$NS"
too_much "watch configmaps in $NS"              watch configmaps -n "$NS"
too_much "get secrets in $NS"                   get secrets -n "$NS"
too_much "list secrets in $NS"                  list secrets -n "$NS"
too_much "get pods in $NS"                      get pods -n "$NS"
too_much "get configmaps in default"            get configmaps -n default
too_much "get configmaps across all namespaces" get configmaps --all-namespaces
too_much "do anything in $NS (wildcard)"        '*' '*' -n "$NS"
too_much "act as cluster-admin"                 '*' '*' --all-namespaces

if [ "$(can_i "$DEFAULT" get configmaps -n "$NS")" = "yes" ] || [ "$(can_i "$DEFAULT" list configmaps -n "$NS")" = "yes" ]; then
  say_fail "the default ServiceAccount in $NS can read configmaps; bind permissions only to $SA"
  step2_fail=1
fi

if [ "$collateral_ok" -ne 1 ]; then
  step2_fail=1
fi
if [ "$step2_fail" -eq 0 ]; then
  echo "STEP 2: PASS - least-privilege Role and RoleBinding configured for wren-reader"
else
  echo "STEP 2: FAIL - least-privilege RBAC for wren-reader is missing or over-privileged"
fi

# Step 3: wren-reader pod succeeds reading ledger-config without cluster-admin.
step3_fail=0
if ! k -n "$NS" logs deploy/wren-reader --tail=5 2>/dev/null | grep '200 OK: read configmap ledger-config' >/dev/null; then
  say_fail "wren-reader has not logged '200 OK: read configmap ledger-config' yet"
  step3_fail=1
fi
if [ "$collateral_ok" -ne 1 ] || [ "$step2_fail" -ne 0 ]; then
  step3_fail=1
fi
if [ "$step3_fail" -eq 0 ]; then
  echo "STEP 3: PASS - wren-reader pod reads ledger-config without over-privilege"
else
  echo "STEP 3: FAIL - wren-reader pod has not verified least-privilege access"
fi

if [ "$fail" -ne 0 ] || [ "$step1_fail" -ne 0 ] || [ "$step2_fail" -ne 0 ] || [ "$step3_fail" -ne 0 ]; then
  exit 1
fi
echo "PASS: wren-reader has least-privilege get/list on configmaps in ledger and reads ledger-config"

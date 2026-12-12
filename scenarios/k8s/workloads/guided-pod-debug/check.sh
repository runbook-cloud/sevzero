#!/usr/bin/env bash
# Grades k8s/workloads/guided-pod-debug step by step.
# Emits STEP <N>: PASS or STEP <N>: FAIL for each of the 3 guided steps.
# Runs on the host with kubectl only, written for bash 3.2.
set -uo pipefail

: "${KUBECONFIG:?KUBECONFIG must be set}"
: "${SEV_NONCE:?SEV_NONCE must be set}"

NS=ledger
EXPECTED_IMAGE="registry.k8s.io/e2e-test-images/agnhost:2.57@sha256:80658cfc42bff7977efaa188e661631202fdbe810c4e17b2fcc84e2a3ac79298"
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

ns_hashes=$(k get namespace "$NS" -o jsonpath='{.metadata.annotations.ledger\.internal/worker-uid-hash}{"|"}{.metadata.annotations.ledger\.internal/svc-uid-hash}{"|"}{.metadata.annotations.ledger\.internal/gateway-uid-hash}' 2>/dev/null || true)
IFS='|' read -r expected_worker_uid_hash expected_svc_uid_hash expected_gw_uid_hash <<EOT
$ns_hashes
EOT

# Collateral check 1: phoenix-gateway Deployment must stay untouched.
collateral_ok=1
gw_line=$(k -n "$NS" get deploy phoenix-gateway -o jsonpath='{.metadata.uid}{"|"}{.metadata.generation}{"|"}{.spec.replicas}' 2>/dev/null || true)
IFS='|' read -r gw_uid gw_gen gw_reps <<EOT
$gw_line
EOT
actual_gw_uid_hash=""
if [ -n "$gw_uid" ]; then
  actual_gw_uid_hash=$(hash_uid "$gw_uid")
fi
if [ -z "$expected_gw_uid_hash" ] || [ "$actual_gw_uid_hash" != "$expected_gw_uid_hash" ] || [ "$gw_gen" != "1" ] || [ "$gw_reps" != "1" ]; then
  say_fail "Deployment phoenix-gateway was modified or recreated; leave the caller untouched"
  collateral_ok=0
fi

# Collateral check 2: phoenix-worker Service must stay untouched.
svc_line=$(k -n "$NS" get svc phoenix-worker -o jsonpath='{.metadata.uid}{"|"}{.spec.type}{"|"}{.spec.ports[0].port}{"|"}{.spec.ports[0].targetPort}{"|"}{.spec.selector.app}' 2>/dev/null || true)
IFS='|' read -r svc_uid svc_type svc_port svc_tport svc_app <<EOT
$svc_line
EOT
actual_svc_uid_hash=""
if [ -n "$svc_uid" ]; then
  actual_svc_uid_hash=$(hash_uid "$svc_uid")
fi
if [ -z "$expected_svc_uid_hash" ] || [ "$actual_svc_uid_hash" != "$expected_svc_uid_hash" ] || [ "$svc_type" != "ClusterIP" ] || [ "$svc_port" != "8080" ] || [ "$svc_tport" != "8080" ] || [ "$svc_app" != "phoenix-worker" ]; then
  say_fail "Service phoenix-worker was modified or recreated; leave the Service untouched"
  collateral_ok=0
fi

# Step 1: ConfigMap debug-notes records the invalid WORKER_PORT value (not-a-port).
step1_fail=0
if ! k -n "$NS" get configmap debug-notes >/dev/null 2>&1; then
  say_fail "ConfigMap debug-notes does not exist in namespace $NS yet"
  step1_fail=1
else
  got_port=$(k -n "$NS" get configmap debug-notes -o jsonpath='{.data.bad_port}' 2>/dev/null || true)
  if [ "$got_port" != "not-a-port" ]; then
    say_fail "ConfigMap debug-notes data.bad_port is '${got_port:-empty}', expected 'not-a-port'"
    step1_fail=1
  fi
fi
if [ "$step1_fail" -eq 0 ]; then
  echo "STEP 1: PASS - CrashLoopBackOff root cause recorded in debug-notes"
else
  echo "STEP 1: FAIL - CrashLoopBackOff diagnosis not recorded in debug-notes"
fi

# Step 2: Deployment phoenix-worker fixed in place with WORKER_PORT=8080 and 1/1 Ready.
step2_fail=0
worker_pod_ip=""
if ! k -n "$NS" get deploy phoenix-worker >/dev/null 2>&1; then
  say_fail "Deployment phoenix-worker does not exist in namespace $NS"
  step2_fail=1
else
  dep_line=$(k -n "$NS" get deploy phoenix-worker -o jsonpath='{.metadata.uid}{"|"}{.spec.replicas}{"|"}{.status.updatedReplicas}{"|"}{.status.readyReplicas}{"|"}{.status.availableReplicas}{"|"}{.spec.template.spec.containers[0].image}' 2>/dev/null || true)
  IFS='|' read -r dep_uid dep_reps dep_updated dep_ready dep_avail dep_image <<EOT
$dep_line
EOT
  actual_worker_uid_hash=""
  if [ -n "$dep_uid" ]; then
    actual_worker_uid_hash=$(hash_uid "$dep_uid")
  fi
  if [ -z "$expected_worker_uid_hash" ] || [ "$actual_worker_uid_hash" != "$expected_worker_uid_hash" ]; then
    say_fail "Deployment phoenix-worker was deleted and recreated; fix it in place"
    step2_fail=1
  fi
  if [ "$dep_image" != "$EXPECTED_IMAGE" ]; then
    say_fail "Deployment phoenix-worker container image was changed to '${dep_image:-none}'; keep the pinned agnhost image"
    step2_fail=1
  fi
  worker_env=$(k -n "$NS" get deploy phoenix-worker -o jsonpath='{.spec.template.spec.containers[0].env[?(@.name=="WORKER_PORT")].value}' 2>/dev/null || true)
  if [ "$worker_env" != "8080" ]; then
    say_fail "Deployment phoenix-worker env WORKER_PORT is '${worker_env:-unset}', expected '8080'"
    step2_fail=1
  fi
  worker_args=$(k -n "$NS" get deploy phoenix-worker -o jsonpath='{.spec.template.spec.containers[0].args[*]}' 2>/dev/null || true)
  case "$worker_args" in
    "netexec --http-port=\$(WORKER_PORT)"|"netexec --http-port=8080") ;;
    *)
      say_fail "Deployment phoenix-worker args were changed to '${worker_args:-none}'; keep netexec --http-port=\$(WORKER_PORT)"
      step2_fail=1
      ;;
  esac
  if [ "$dep_reps" != "1" ] || [ "$dep_updated" != "1" ] || [ "$dep_ready" != "1" ] || [ "$dep_avail" != "1" ]; then
    say_fail "Deployment phoenix-worker is not 1/1 updated and ready (replicas=${dep_reps:-0}, updated=${dep_updated:-0}, ready=${dep_ready:-0}, available=${dep_avail:-0})"
    step2_fail=1
  fi

  pod_lines=$(k -n "$NS" get pods -l app=phoenix-worker -o jsonpath='{range .items[*]}{.metadata.name}|{.status.phase}|{.status.podIP}|{.status.containerStatuses[0].ready}|{.metadata.ownerReferences[?(@.controller==true)].kind}/{.metadata.ownerReferences[?(@.controller==true)].name}{"\n"}{end}' 2>/dev/null || true)
  ready_count=$(printf '%s\n' "$pod_lines" | awk -F'|' 'NF && $2 == "Running" && $4 == "true" {n++} END {print n+0}')
  if [ "$ready_count" -ne 1 ]; then
    say_fail "expected 1 Running and Ready phoenix-worker pod, found $ready_count"
    step2_fail=1
  else
    IFS='|' read -r _ _ worker_pod_ip _ pod_owner <<EOT
$(printf '%s\n' "$pod_lines" | awk -F'|' 'NF && $2 == "Running" && $4 == "true" {print; exit}')
EOT
    case "$pod_owner" in
      ReplicaSet/phoenix-worker-*) ;;
      *)
        say_fail "Ready phoenix-worker pod is not owned by Deployment phoenix-worker (owner: ${pod_owner:-none})"
        step2_fail=1
        ;;
    esac
  fi
fi
if [ "$collateral_ok" -ne 1 ]; then
  step2_fail=1
fi
if [ "$step2_fail" -eq 0 ]; then
  echo "STEP 2: PASS - Deployment phoenix-worker fixed and 1/1 Ready"
else
  echo "STEP 2: FAIL - Deployment phoenix-worker not fixed or not Ready"
fi

# Step 3: phoenix-worker Service has ready endpoint and phoenix-gateway receives 200s.
step3_fail=0
ep_ips=$(k -n "$NS" get endpoints phoenix-worker -o jsonpath='{.subsets[*].addresses[*].ip}' 2>/dev/null || true)
if [ -z "$ep_ips" ]; then
  say_fail "Service phoenix-worker has zero ready endpoints"
  step3_fail=1
elif [ -n "$worker_pod_ip" ] && [ "$ep_ips" != "$worker_pod_ip" ]; then
  say_fail "Service phoenix-worker endpoints ($ep_ips) do not match the Ready phoenix-worker pod IP ($worker_pod_ip)"
  step3_fail=1
fi
if ! k -n "$NS" logs deploy/phoenix-gateway --tail=5 2>/dev/null | grep 'ok: phoenix-worker answered' >/dev/null; then
  say_fail "phoenix-gateway has not logged 'ok: phoenix-worker answered' yet"
  step3_fail=1
fi
if [ "$collateral_ok" -ne 1 ] || [ "$step2_fail" -ne 0 ]; then
  step3_fail=1
fi
if [ "$step3_fail" -eq 0 ]; then
  echo "STEP 3: PASS - Ready phoenix-worker pod serving live traffic to phoenix-gateway"
else
  echo "STEP 3: FAIL - live traffic from phoenix-gateway not yet verified"
fi

if [ "$fail" -ne 0 ] || [ "$step1_fail" -ne 0 ] || [ "$step2_fail" -ne 0 ] || [ "$step3_fail" -ne 0 ]; then
  exit 1
fi
echo "PASS: phoenix-worker CrashLoopBackOff fixed; Ready pod serving live traffic"

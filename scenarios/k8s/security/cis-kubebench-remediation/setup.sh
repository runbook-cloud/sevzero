#!/usr/bin/env bash
# Builds the broken environment for k8s/security/cis-kubebench-remediation:
# deploys phoenix-api (ledger) and wren-cis-auditor (wren, digest-pinned
# aquasec/kube-bench), then introduces six CIS 1.10 benchmark violations on
# the control-plane node (1.1.1, 1.1.13, 1.2.15, 1.3.2, 1.4.1, 4.1.9) and
# verifies kube-bench reports all six as [FAIL].
# Runs on the host with kubectl only, written for bash 3.2.
set -euo pipefail

: "${KUBECONFIG:?KUBECONFIG must be set}"
: "${SEV_SCENARIO_DIR:?SEV_SCENARIO_DIR must be set}"
: "${SEV_NONCE:?SEV_NONCE must be set}"
cd "$SEV_SCENARIO_DIR"

NS=ledger
WREN_NS=wren
CIS_CHECKS="1.1.1,1.1.13,1.2.15,1.3.2,1.4.1,4.1.9"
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
  kubectl --request-timeout=10s -n "$WREN_NS" get all >&2 || true
  kubectl --request-timeout=10s -n kube-system get pods >&2 || true
  exit 1
}

NODE=$(k get nodes -o jsonpath='{.items[0].metadata.name}') || die "could not read the node's name"
[ -n "$NODE" ] || die "the cluster has no node"
APISERVER="kube-apiserver-$NODE"
CONTROLLER="kube-controller-manager-$NODE"
SCHEDULER="kube-scheduler-$NODE"

wait_component() {
  local pod=$1 want=$2 ready flags live
  for _ in $(seq 1 60); do
    if [ "$(date +%s)" -ge "$DEADLINE" ]; then break; fi
    live=$(kubectl --request-timeout=5s get --raw /readyz 2>/dev/null || true)
    if [ "$live" = "ok" ]; then
      ready=$(kubectl --request-timeout=5s -n kube-system get pod "$pod" -o jsonpath='{.status.containerStatuses[0].ready}' 2>/dev/null || true)
      flags=$(kubectl --request-timeout=5s -n kube-system get pod "$pod" -o jsonpath='{.spec.containers[0].command}' 2>/dev/null || true)
      if [ "$ready" = "true" ]; then
        case "$flags" in
          *"$want"*) return 0 ;;
        esac
      fi
    fi
    sleep 2
  done
  return 1
}

for comp in "$APISERVER" "$CONTROLLER" "$SCHEDULER"; do
  kubectl -n kube-system wait --for=condition=Ready "pod/$comp" --timeout="$(budget 120)s" >/dev/null || die "control-plane pod $comp is not ready"
done

k apply -f manifests/00-namespaces.yaml >/dev/null || die "could not create namespaces"
k apply -f manifests/10-ledger-workloads.yaml >/dev/null || die "could not apply ledger workloads"
k apply -f manifests/20-wren-cis-auditor.yaml >/dev/null || die "could not apply wren-cis-auditor"

k annotate namespace "$WREN_NS" "ledger.internal/instance=$SEV_NONCE" --overwrite >/dev/null || die "could not tag namespace $WREN_NS"
k annotate namespace "$NS" "ledger.internal/instance=$SEV_NONCE" --overwrite >/dev/null || die "could not tag namespace $NS"
k -n "$NS" annotate deploy phoenix-api "ledger.internal/instance=$SEV_NONCE" --overwrite >/dev/null || die "could not tag deploy/phoenix-api"
k -n "$NS" annotate svc phoenix-api "ledger.internal/instance=$SEV_NONCE" --overwrite >/dev/null || die "could not tag svc/phoenix-api"
k -n "$NS" annotate configmap ledger-config "ledger.internal/instance=$SEV_NONCE" --overwrite >/dev/null || die "could not tag cm/ledger-config"
k -n "$WREN_NS" annotate deploy wren-cis-auditor "ledger.internal/instance=$SEV_NONCE" --overwrite >/dev/null || die "could not tag deploy/wren-cis-auditor"

kubectl -n "$NS" rollout status deploy/phoenix-api --timeout="$(budget 150)s" >/dev/null || die "phoenix-api did not roll out"
kubectl -n "$WREN_NS" rollout status deploy/wren-cis-auditor --timeout="$(budget 150)s" >/dev/null || die "wren-cis-auditor did not roll out"
mark "workloads and wren-cis-auditor rolled out"

# Introduce six CIS 1.10 benchmark violations on the control-plane node:
#   - 1.2.15, 1.3.2, 1.4.1: enable --profiling=true on apiserver, controller-manager, scheduler
#   - 1.1.1, 1.1.13, 4.1.9: loosen file permissions to 0644 on kube-apiserver.yaml,
#     admin.conf, and /var/lib/kubelet/config.yaml
name=wren-node-edit
k -n kube-system delete pod "$name" --ignore-not-found --wait=true >/dev/null 2>&1 || true
{
  cat <<EOF
apiVersion: v1
kind: Pod
metadata:
  name: $name
  namespace: kube-system
spec:
  nodeName: $NODE
  restartPolicy: Never
  tolerations:
    - operator: Exists
  containers:
    - name: edit
      image: quay.io/curl/curl:8.22.0
      securityContext:
        runAsUser: 0
      command: ["sh", "-c"]
      args:
        - |
          set -eu
          for comp in kube-apiserver kube-controller-manager kube-scheduler; do
            manifest="/host/etc/kubernetes/manifests/\${comp}.yaml"
            tmp="/host/etc/kubernetes/.\${comp}.yaml.new"
            awk -v comp="\$comp" '
              /^    - --profiling=/ { next }
              \$0 == "    - " comp {
                print
                print "    - --profiling=true"
                next
              }
              { print }
            ' "\$manifest" > "\$tmp"
            chmod 0600 "\$tmp"
            mv "\$tmp" "\$manifest"
          done
          chmod 0644 /host/etc/kubernetes/manifests/kube-apiserver.yaml
          chmod 0644 /host/etc/kubernetes/admin.conf
          if [ -e /host/etc/kubernetes/super-admin.conf ]; then
            chmod 0600 /host/etc/kubernetes/super-admin.conf
          fi
          chmod 0644 /host/var/lib/kubelet/config.yaml
      volumeMounts:
        - name: kubernetes
          mountPath: /host/etc/kubernetes
        - name: kubelet
          mountPath: /host/var/lib/kubelet
  volumes:
    - name: kubernetes
      hostPath:
        path: /etc/kubernetes
    - name: kubelet
      hostPath:
        path: /var/lib/kubelet
EOF
} | k apply -f - >/dev/null || die "could not create node-edit pod"

for _ in $(seq 1 30); do
  phase=$(kubectl --request-timeout=5s -n kube-system get pod "$name" -o jsonpath='{.status.phase}' 2>/dev/null || true)
  case "$phase" in
    Succeeded) break ;;
    Failed)
      kubectl --request-timeout=5s -n kube-system logs "$name" >&2 || true
      die "node-edit pod failed while introducing CIS violations"
      ;;
  esac
  sleep 2
done

for comp in "$APISERVER" "$CONTROLLER" "$SCHEDULER"; do
  wait_component "$comp" '--profiling=true' || die "$comp did not reload with --profiling=true"
done
k -n kube-system delete pod "$name" --ignore-not-found --wait=true >/dev/null 2>&1 || true
mark "control-plane reloaded with CIS violations"

# Confirm the broken symptom via live kube-bench run inside wren-cis-auditor.
bench_out=$(k -n "$WREN_NS" exec deploy/wren-cis-auditor -- kube-bench run --benchmark cis-1.10 --targets master,node --check "$CIS_CHECKS" 2>&1) || true
for id in 1.1.1 1.1.13 1.2.15 1.3.2 1.4.1 4.1.9; do
  if ! printf '%s\n' "$bench_out" | grep "^\[FAIL\] ${id} " >/dev/null; then
    echo "$bench_out" >&2
    die "expected kube-bench to report [FAIL] for CIS check $id on broken cluster"
  fi
done
mark "kube-bench confirmed all six CIS 1.10 checks FAIL"

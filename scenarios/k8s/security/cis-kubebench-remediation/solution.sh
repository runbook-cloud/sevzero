#!/usr/bin/env bash
# Reference fix for k8s/security/cis-kubebench-remediation: sets --profiling=false
# on kube-apiserver, kube-controller-manager, and kube-scheduler, restricts
# permissions to 0600 on kube-apiserver.yaml, admin.conf, and kubelet
# config.yaml, waits for all three static pods to reload, and confirms
# kube-bench reports all six CIS 1.10 checks as [PASS]. Used only by sev validate.
set -euo pipefail

: "${KUBECONFIG:?KUBECONFIG must be set}"
WREN_NS=wren
CIS_CHECKS="1.1.1,1.1.13,1.2.15,1.3.2,1.4.1,4.1.9"
k() { kubectl --request-timeout=60s "$@"; }

NODE=$(k get nodes -o jsonpath='{.items[0].metadata.name}')
APISERVER="kube-apiserver-$NODE"
CONTROLLER="kube-controller-manager-$NODE"
SCHEDULER="kube-scheduler-$NODE"

wait_component() {
  local pod=$1 want=$2 ready flags live
  for _ in $(seq 1 60); do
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
  echo "solution: timed out waiting for $pod with $want" >&2
  return 1
}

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
            sed 's/--profiling=true/--profiling=false/' "\$manifest" > "\$tmp"
            chmod 0600 "\$tmp"
            mv "\$tmp" "\$manifest"
          done
          chmod 0600 /host/etc/kubernetes/manifests/kube-apiserver.yaml
          chmod 0600 /host/etc/kubernetes/admin.conf
          if [ -e /host/etc/kubernetes/super-admin.conf ]; then
            chmod 0600 /host/etc/kubernetes/super-admin.conf
          fi
          chmod 0600 /host/var/lib/kubelet/config.yaml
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
} | k apply -f - >/dev/null

for _ in $(seq 1 30); do
  phase=$(kubectl --request-timeout=5s -n kube-system get pod "$name" -o jsonpath='{.status.phase}' 2>/dev/null || true)
  case "$phase" in
    Succeeded) break ;;
    Failed)
      kubectl --request-timeout=5s -n kube-system logs "$name" >&2 || true
      exit 1
      ;;
  esac
  sleep 2
done

for comp in "$APISERVER" "$CONTROLLER" "$SCHEDULER"; do
  wait_component "$comp" '--profiling=false'
done
k -n kube-system delete pod "$name" --ignore-not-found --wait=true >/dev/null 2>&1 || true

# Confirm kube-bench reports all six CIS 1.10 checks as [PASS].
bench_out=$(k -n "$WREN_NS" exec deploy/wren-cis-auditor -- kube-bench run --benchmark cis-1.10 --targets master,node --check "$CIS_CHECKS" 2>&1)
for id in 1.1.1 1.1.13 1.2.15 1.3.2 1.4.1 4.1.9; do
  if ! printf '%s\n' "$bench_out" | grep "^\[PASS\] ${id} " >/dev/null; then
    echo "solution: expected kube-bench [PASS] for $id" >&2
    echo "$bench_out" >&2
    exit 1
  fi
done

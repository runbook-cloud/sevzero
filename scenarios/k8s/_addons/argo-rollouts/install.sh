#!/usr/bin/env bash
# shellcheck shell=bash
# The Argo Rollouts add-on: upstream argoproj/argo-rollouts v1.11.0 installed
# in namespace argo-rollouts with digest-pinned image and lean resource bounds.
# Not a script to run: setup.sh of a scenario that needs Argo Rollouts
# sources this file and calls
#
#   install_argo_rollouts <this directory>
#
# after it has defined k, budget, mark and die the way every k8s setup.sh
# does. Host side, bash 3.2, kubectl only. Version and provenance of the
# manifest are in README.md next to this file.

ARGO_ROLLOUTS_IMAGE='quay.io/argoproj/argo-rollouts:v1.11.0@sha256:33929dffd2f74bb328e16b0575c821a5afcee0c032465145b6ffd2ba491212fb'

# argo_rollouts_die MESSAGE: the caller's die, after showing the controller's
# namespace state and recent logs.
argo_rollouts_die() {
  {
    echo "--- argo-rollouts"
    kubectl --request-timeout=10s -n argo-rollouts get deploy,pods,svc 2>&1 || true
    kubectl --request-timeout=10s -n argo-rollouts get events --sort-by=.lastTimestamp 2>/dev/null | tail -n 15 || true
    kubectl --request-timeout=10s -n argo-rollouts logs deploy/argo-rollouts --tail=30 2>&1 || true
  } >&2
  die "$1"
}

install_argo_rollouts() {
  local dir=$1

  k apply -f "$dir/00-namespace.yaml" >/dev/null \
    || argo_rollouts_die "could not create namespace argo-rollouts"

  # Server-side apply is required because rollouts.argoproj.io exceeds the
  # 256 KiB annotation limit of client-side apply.
  k -n argo-rollouts apply --server-side --force-conflicts -f "$dir/10-argo-rollouts.yaml" >/dev/null \
    || argo_rollouts_die "could not apply Argo Rollouts manifests"

  kubectl wait --for=condition=Established --timeout="$(budget 60)s" \
    crd/analysisruns.argoproj.io \
    crd/analysistemplates.argoproj.io \
    crd/clusteranalysistemplates.argoproj.io \
    crd/experiments.argoproj.io \
    crd/rollouts.argoproj.io >/dev/null \
    || argo_rollouts_die "Argo Rollouts CRDs did not become Established"

  # Pin the multi-arch image digest and apply lean resource bounds in-cluster
  # without hand-editing the vendored upstream manifest.
  k -n argo-rollouts patch deploy argo-rollouts --type=strategic -p \
    '{"spec":{"template":{"spec":{"containers":[{"name":"argo-rollouts","image":"'"$ARGO_ROLLOUTS_IMAGE"'","imagePullPolicy":"IfNotPresent","resources":{"requests":{"cpu":"50m","memory":"64Mi"},"limits":{"cpu":"500m","memory":"256Mi","ephemeral-storage":"1Gi"}}}]}}}}' \
    >/dev/null \
    || argo_rollouts_die "could not patch argo-rollouts image digest and resources"

  kubectl -n argo-rollouts rollout status deploy/argo-rollouts --timeout="$(budget 180)s" >/dev/null \
    || argo_rollouts_die "deploy/argo-rollouts did not become available"

  mark "Argo Rollouts v1.11.0 controller ready"
}

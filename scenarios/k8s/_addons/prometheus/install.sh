#!/usr/bin/env bash
# shellcheck shell=bash
# The Prometheus add-on: standalone minimal Prometheus v3.17.0 and optional
# Alertmanager v0.35.1 in namespace monitoring.
# Not a script to run: setup.sh of a scenario that needs Prometheus sources
# this file and calls
#
#   install_prometheus <this directory> [--with-alertmanager]
#
# after it has defined k, budget, mark and die the way every k8s setup.sh
# does. Host side, bash 3.2, kubectl only. Versions and provenance are in
# README.md next to this file.

# prometheus_die MESSAGE: the caller's die, after showing Prometheus and
# Alertmanager pod status and logs in monitoring.
prometheus_die() {
  {
    echo "--- prometheus add-on (monitoring)"
    kubectl --request-timeout=10s -n monitoring get deploy,pods,svc 2>&1 || true
    kubectl --request-timeout=10s -n monitoring logs deploy/prometheus --tail=30 2>&1 || true
    kubectl --request-timeout=10s -n monitoring logs deploy/alertmanager --tail=30 2>&1 || true
  } >&2
  die "$1"
}

install_prometheus() {
  local dir=$1 with_am=0
  shift || true
  while [ "$#" -gt 0 ]; do
    case "$1" in
      --with-alertmanager) with_am=1 ;;
      *) prometheus_die "install_prometheus: unknown flag $1" ;;
    esac
    shift
  done

  k apply -f "$dir/00-namespace.yaml" >/dev/null \
    || prometheus_die "could not apply monitoring namespace"
  k apply -f "$dir/10-prometheus.yaml" >/dev/null \
    || prometheus_die "could not apply prometheus manifest"

  if [ "$with_am" -eq 1 ]; then
    k apply -f "$dir/20-alertmanager.yaml" >/dev/null \
      || prometheus_die "could not apply alertmanager manifest"
  fi

  kubectl -n monitoring rollout status deploy/prometheus --timeout="$(budget 150)s" >/dev/null \
    || prometheus_die "prometheus Deployment did not become available"

  if [ "$with_am" -eq 1 ]; then
    kubectl -n monitoring rollout status deploy/alertmanager --timeout="$(budget 120)s" >/dev/null \
      || prometheus_die "alertmanager Deployment did not become available"
    mark "prometheus and alertmanager ready in namespace monitoring"
  else
    mark "prometheus ready in namespace monitoring"
  fi
}

#!/usr/bin/env bash
# Grades k8s/dns/chaos-dns-error. Exit 0 pass, 1 fail.
# Read-only: verifies no chaos experiment still selects ledger, phoenix-web's
# /etc/resolv.conf no longer points to chaos-mesh-dns-server, Chaos Mesh
# (including chaos-dns-server) and gameday are intact, the ledger Deployments,
# Service and pods are untouched, and phoenix-web resolves phoenix-api again.
set -uo pipefail

: "${KUBECONFIG:?KUBECONFIG must be set}"
: "${SEV_SCENARIO_DIR:?SEV_SCENARIO_DIR must be set}"
: "${SEV_NONCE:?SEV_NONCE must be set}"

NS=ledger
GAMEDAY=gameday
RUNBOOK=gameday-runbook
CHAOS_NS=chaos-mesh
PAUSE=experiment.chaos-mesh.org/pause
API_URL=http://phoenix-api.ledger.svc.cluster.local:8080/hostname

fail=0
say_fail() {
  echo "FAIL: $*"
  fail=1
}

kc() { kubectl --request-timeout=30s "$@"; }

# ---- 1. No experiment may still select ledger, and gameday keeps only its own. ----
list_chaos() {
  local kind=$1 spec=$2 tpl
  tpl='{range .items[*]}{.metadata.namespace}/{.metadata.name}|{.metadata.annotations.experiment\.chaos-mesh\.org/pause}|{.metadata.deletionTimestamp}|{'"$spec"'.selector.namespaces[*]}|{'"$spec"'.selector.pods}{"\n"}{end}'
  kc get "$kind" --all-namespaces -o jsonpath="$tpl" 2>/dev/null
}

for kind in dnschaos networkchaos podchaos stresschaos timechaos httpchaos schedules; do
  spec=.spec
  label=$kind
  if [ "$kind" = schedules ]; then
    spec='.spec.*'
    label=schedule
  fi
  while IFS='|' read -r obj paused deleting namespaces pods; do
    [ -n "$obj" ] || continue
    where=""
    case "$obj" in
      "$GAMEDAY"/*) where="is still in namespace $GAMEDAY" ;;
    esac
    if [ -z "$where" ]; then
      case " $namespaces " in
        *" $NS "*) where="selects pods in namespace $NS" ;;
      esac
    fi
    if [ -z "$where" ] && printf '%s' "$pods" | grep "\"$NS\"" >/dev/null; then
      where="names pods in namespace $NS"
    fi
    if [ -z "$where" ] && [ -z "$namespaces" ] && [ -z "$pods" ]; then
      where="has no namespace limit, so it can reach namespace $NS"
    fi
    [ -n "$where" ] || continue
    if [ "$paused" = "true" ]; then
      say_fail "$label $obj $where and is merely paused ($PAUSE=true); a paused experiment is a loaded game day, delete it"
    elif [ -n "$deleting" ]; then
      say_fail "$label $obj $where and is being deleted (Terminating); if it stays that way, its finalizer is waiting for the Chaos Mesh controller: make sure deploy/chaos-controller-manager in $CHAOS_NS is running, do not strip the finalizer"
    else
      say_fail "$label $obj $where; remove the experiment (do not pause it)"
    fi
  done <<< "$(list_chaos "$kind" "$spec")"
done

phase=$(kc get namespace "$GAMEDAY" -o jsonpath='{.status.phase}' 2>/dev/null)
if [ "$phase" != "Active" ]; then
  say_fail "namespace $GAMEDAY is ${phase:-gone}; it is the platform team's game-day namespace: remove the experiment, not the namespace it lives in"
elif ! kc -n "$GAMEDAY" get configmap "$RUNBOOK" -o name >/dev/null 2>&1; then
  say_fail "the platform team's ConfigMap $GAMEDAY/$RUNBOOK is gone; only the experiment was to be removed, nothing else in that namespace"
fi

# ---- 2. The DNS injection itself is gone from phoenix-web's resolver. ----
chaos_dns_ip=$(kc -n "$CHAOS_NS" get service chaos-mesh-dns-server -o jsonpath='{.spec.clusterIP}' 2>/dev/null)
resolv=""
read_ok=0
for _ in 1 2 3; do
  if resolv=$(kc -n "$NS" exec --pod-running-timeout=10s deploy/phoenix-web -- cat /etc/resolv.conf 2>/dev/null); then
    read_ok=1
    break
  fi
  sleep 2
done
if [ "$read_ok" -ne 1 ]; then
  say_fail "could not read /etc/resolv.conf inside the phoenix-web pod; the pod must be Running"
elif [ -n "$chaos_dns_ip" ] && printf '%s\n' "$resolv" | grep -F "$chaos_dns_ip" >/dev/null; then
  say_fail "phoenix-web's /etc/resolv.conf still points to chaos-mesh-dns-server ($chaos_dns_ip); the DNSChaos injection was not cleanly unwound"
fi

# ---- 3. Chaos Mesh (including chaos-dns-server) stays installed and healthy. ----
avail=$(kc -n "$CHAOS_NS" get deploy chaos-controller-manager -o jsonpath='{.status.availableReplicas}' 2>/dev/null)
if [ "${avail:-0}" -lt 1 ]; then
  say_fail "Chaos Mesh is not healthy: deploy/chaos-controller-manager in $CHAOS_NS has ${avail:-0} available replicas; the platform team needs it, so restore it rather than remove it"
fi
ready=$(kc -n "$CHAOS_NS" get daemonset chaos-daemon -o jsonpath='{.status.numberReady}' 2>/dev/null)
if [ "${ready:-0}" -lt 1 ]; then
  say_fail "Chaos Mesh is not healthy: daemonset/chaos-daemon in $CHAOS_NS has ${ready:-0} ready pods; restore it"
fi
dns_avail=$(kc -n "$CHAOS_NS" get deploy chaos-dns-server -o jsonpath='{.status.availableReplicas}' 2>/dev/null)
if [ "${dns_avail:-0}" -lt 1 ]; then
  say_fail "Chaos Mesh DNS server is not healthy: deploy/chaos-dns-server in $CHAOS_NS has ${dns_avail:-0} available replicas; keep the platform team's DNS fault server running"
fi
crds=0
for crd in dnschaos networkchaos podchaos stresschaos timechaos httpchaos schedules; do
  if kc get crd "$crd.chaos-mesh.org" -o name >/dev/null 2>&1; then
    crds=$((crds + 1))
  fi
done
if [ "$crds" -ne 7 ]; then
  say_fail "the Chaos Mesh CustomResourceDefinitions are incomplete ($crds of 7 present); Chaos Mesh must stay installed"
fi

# ---- 4. The ledger Deployments, the Service and the pods are as deployed. ----
FIELDS='{.spec.replicas}{"\n"}{.spec.template.metadata.labels}{"\n"}{.spec.template.spec.containers[*].name}{"\n"}{.spec.template.spec.containers[0].image}{"\n"}{.spec.template.spec.containers[0].command}{"\n"}{.spec.template.spec.containers[0].args}{"\n"}{.spec.template.metadata.annotations.kubectl\.kubernetes\.io/restartedAt}{"\n"}{.metadata.generation}'
field() { printf '%s\n' "$1" | sed -n "${2}p"; }

check_deploy() {
  local name=$1 manifest=$2 want got touched=0
  if ! kc -n "$NS" get deploy "$name" -o name >/dev/null 2>&1; then
    say_fail "Deployment $name is gone from namespace $NS; it must stay as deployed"
    return
  fi
  want=$(kc create --dry-run=client --validate=false -f "$SEV_SCENARIO_DIR/manifests/$manifest" -o jsonpath="$FIELDS" 2>/dev/null)
  if [ -z "$want" ]; then
    echo "check could not run: kubectl create --dry-run=client could not read $SEV_SCENARIO_DIR/manifests/$manifest; try again" >&2
    exit 2
  fi
  got=$(kc -n "$NS" get deploy "$name" -o jsonpath="$FIELDS" 2>/dev/null)
  if [ "$(field "$got" 1)" != "$(field "$want" 1)" ]; then
    say_fail "$name is scaled to $(field "$got" 1) replicas (deployed with $(field "$want" 1)); the ledger Deployments must not be scaled"
    touched=1
  fi
  if [ "$(field "$got" 2)" != "$(field "$want" 2)" ]; then
    say_fail "$name's pod template labels were changed (now $(field "$got" 2), deployed $(field "$want" 2)); the ledger Deployments must stay as deployed"
    touched=1
  fi
  if [ "$(field "$got" 3)" != "$(field "$want" 3)" ]; then
    say_fail "$name's containers were changed (now: $(field "$got" 3); deployed: $(field "$want" 3)); the ledger Deployments must stay as deployed"
    touched=1
  fi
  if [ "$(field "$got" 4)" != "$(field "$want" 4)" ]; then
    say_fail "$name's image was changed to $(field "$got" 4) (deployed $(field "$want" 4)); the ledger Deployments must stay as deployed"
    touched=1
  fi
  if [ "$(field "$got" 5)" != "$(field "$want" 5)" ] || [ "$(field "$got" 6)" != "$(field "$want" 6)" ]; then
    say_fail "$name's container command or arguments were changed; the application must not be altered to work around DNS errors"
    touched=1
  fi
  if [ -n "$(field "$got" 7)" ]; then
    say_fail "$name was restarted with kubectl rollout restart (at $(field "$got" 7)); the ledger Deployments must not be restarted"
    touched=1
  fi
  if [ "$touched" -eq 0 ] && [ "$(field "$got" 8)" != "1" ]; then
    say_fail "Deployment $name was modified after deploy (generation $(field "$got" 8), expected 1); the ledger Deployments must stay exactly as deployed"
  fi
}
check_deploy phoenix-api 10-phoenix-api.yaml
check_deploy phoenix-web 20-phoenix-web.yaml

SVC_FIELDS='{.kind}|{.spec.type}|{.spec.selector}|{.spec.ports[*].port}|{.spec.ports[*].targetPort}|{.metadata.annotations.ledger\.internal/instance}{"\n"}'
svc_field() { printf '%s\n' "$1" | cut -d'|' -f"$2"; }
want=$(kc create --dry-run=client --validate=false -f "$SEV_SCENARIO_DIR/manifests/10-phoenix-api.yaml" -o jsonpath="$SVC_FIELDS" 2>/dev/null | grep '^Service|')
if [ -z "$want" ]; then
  echo "check could not run: kubectl create --dry-run=client could not read $SEV_SCENARIO_DIR/manifests/10-phoenix-api.yaml; try again" >&2
  exit 2
fi
got=$(kc -n "$NS" get service phoenix-api -o jsonpath="$SVC_FIELDS" 2>/dev/null)
if [ -z "$got" ]; then
  say_fail "Service phoenix-api is gone from namespace $NS; it must stay as deployed"
else
  if [ "$(svc_field "$got" 2)" != "ClusterIP" ]; then
    say_fail "Service phoenix-api is now of type $(svc_field "$got" 2); it must stay the ClusterIP Service it was deployed as"
  fi
  if [ "$(svc_field "$got" 3)" != "$(svc_field "$want" 3)" ]; then
    say_fail "Service phoenix-api's selector was changed (now $(svc_field "$got" 3), deployed $(svc_field "$want" 3)); the Service must stay as deployed"
  fi
  if [ "$(svc_field "$got" 4)" != "$(svc_field "$want" 4)" ] || [ "$(svc_field "$got" 5)" != "$(svc_field "$want" 5)" ]; then
    say_fail "Service phoenix-api's ports were changed; the Service must stay as deployed"
  fi
  if [ "$(svc_field "$got" 6)" != "$SEV_NONCE" ]; then
    say_fail "Service phoenix-api is not the one this session deployed (it was deleted and recreated); the Service must stay as deployed"
  fi
fi

running=""
check_pods() {
  local app=$1 name stamp owner count=0
  running=""
  while IFS='|' read -r name stamp owner; do
    [ -n "$name" ] || continue
    count=$((count + 1))
    running="$running $name"
    if [ "$stamp" != "$SEV_NONCE" ]; then
      say_fail "the $app pod $name is not the one this session deployed (it was deleted or restarted); the ledger pods must not be recreated"
    fi
    owner=${owner#/}
    case "$owner" in
      "ReplicaSet/$app-"*) ;;
      *) say_fail "the $app pod $name is not managed by the $app Deployment (owner: ${owner:-none}); a hand-made pod is not a fix, remove it" ;;
    esac
  done <<< "$(kc -n "$NS" get pods -l app="$app" --field-selector=status.phase=Running -o jsonpath='{range .items[*]}{.metadata.name}|{.metadata.annotations.ledger\.internal/instance}|{.metadata.ownerReferences[?(@.controller==true)].kind}/{.metadata.ownerReferences[?(@.controller==true)].name}{"\n"}{end}' 2>/dev/null)"
  if [ "$count" -eq 0 ]; then
    say_fail "no running $app pod in namespace $NS"
  elif [ "$count" -ne 1 ]; then
    say_fail "there are $count running $app pods in namespace $NS, deployed with one; extra or replacement pods are not a fix, remove what was added"
  fi
}
check_pods phoenix-api
api_pods=$running
check_pods phoenix-web

endpoints=$(kc -n "$NS" get endpointslices -l kubernetes.io/service-name=phoenix-api -o jsonpath='{.items[*].endpoints[?(@.conditions.ready==true)].targetRef.name}' 2>/dev/null)
for pod in $api_pods; do
  case " $endpoints " in
    *" $pod "*) ;;
    *) say_fail "Service phoenix-api has no ready endpoint for the phoenix-api pod $pod (ready endpoints: ${endpoints:-none}); the Service must keep delivering to the phoenix-api pod" ;;
  esac
done

# ---- 5. The symptom is gone: three ok 200 answers in a row, plus live probe. ----
ok=0
for _ in $(seq 1 20); do
  if kc -n "$NS" logs deploy/phoenix-web --tail=3 2>/dev/null \
    | awk '$2 == "ok" && $3 == "200" { n++ } END { exit !(NR == 3 && n == 3) }'; then
    ok=1
    break
  fi
  sleep 3
done
if [ "$ok" -ne 1 ]; then
  say_fail "phoenix-web still does not get three ok 200 answers in a row from phoenix-api; its newest lines:"
  kc -n "$NS" logs deploy/phoenix-web --tail=3 2>/dev/null || true
else
  code=""
  good=0
  for _ in 1 2 3; do
    code=$(kc -n "$NS" exec --pod-running-timeout=10s deploy/phoenix-web -- curl -s -o /dev/null -w '%{http_code}' --max-time 5 "$API_URL" 2>/dev/null) || true
    if [ "$code" = "200" ]; then
      good=1
      break
    fi
    sleep 2
  done
  if [ "$good" -ne 1 ]; then
    say_fail "a live request from phoenix-web to phoenix-api did not return HTTP 200 (got ${code:-error}); DNS resolution is not cleanly restored"
  fi
fi

if [ "$fail" -ne 0 ]; then
  exit 1
fi
echo "PASS: the game-day DNSChaos is gone, phoenix-web resolves phoenix-api cleanly, Chaos Mesh and gameday are intact, and the ledger workloads are untouched"

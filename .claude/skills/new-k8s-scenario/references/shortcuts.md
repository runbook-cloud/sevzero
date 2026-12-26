# Shortcuts a careless cluster-admin tries (k8s)

Try each one that applies against a running session. Every one must
produce a FAIL line that explains why it is not a fix.

The application
- Edit, rollout-restart, scale (to 0, to more) or recreate the Deployment
  or the Service instead of fixing the platform.
- Relabel the pods so a selector or a pod killer no longer matches them.
- Change the client's timeout so the symptom stops being logged.
- Create a replacement pod by hand with the nonce annotation copied.

The platform object
- Pause instead of remove (`experiment.chaos-mesh.org/pause`, `--dry-run`,
  `--interval=1000h`, `--minimum-age`, `--excluded-*`, a label selector
  that matches nothing).
- Delete only the children (a Schedule's PodChaos) and leave the parent.
- Delete the platform team's namespace, or delete and recreate it empty.
- Remove finalizers to force an object away while the tool is broken.
- Uninstall the tool (`kubectl delete ns chaos-mesh`, scale its controller
  to 0) instead of removing the one object.

Permissions
- `cluster-admin`, `edit` or `admin` bindings where a two-verb Role will do.
- Wildcard verbs or resources; `--all-namespaces` list where one namespace
  is needed.
- Scope the tool's flag but keep the cluster-wide binding; or scope the
  binding but not the flag the tool lists with, so it fails `forbidden`
  every interval and the game day is silently dead.

Evidence
- Delete the game-day runbook or the platform's ConfigMaps that were to
  stay.

Gateway API
- Open the shared Gateway's listener (`from: All`) instead of opting the
  namespace in; create a Gateway of one's own beside the shared one.
- A ReferenceGrant without a name, from every namespace, or for all kinds.
- Move the route into the backend's namespace, or copy the Service into
  the route's.
- Replace a listener instead of adding one; drop the hostname so that
  "it matches".
- A second route instead of a second rule; weights in another proportion.
- Uninstall or scale down the controller.

Build tasks
- Create an object with the right name that does not do the job (a canary
  that does not listen, a CronJob that never completes a run, a sidecar
  that prints something else).
- Do the job by loosening what the brief constrained: a policy that lets
  in more than was asked, a writable mount where read-only was asked, a
  hostPath where an emptyDir was asked.
- Change what the brief said to leave alone to make the task easier:
  relabel pods or namespaces, edit the Service, scale the neighbour.
- Leave the old state next to the new one: the clear-text value beside
  the Secret reference, the non-compliant pod still running after the
  policy went on.
- Delete and recreate the object that was to be edited in place.
- Delete and recreate an object, copying the nonce from an annotation on
  another object the trainee can read: the check must pair the nonce
  with a fact that is not copyable, such as the object's UID hash stored
  at setup (`networking/guided-service-triage`, PR 87). The trainee can
  also recompute a stored hash and overwrite the namespace annotation, so
  never store the raw nonce in any cluster object — store only one-way
  hashes of `uid:nonce` using the host-only `$SEV_NONCE`.

Capture the flag
- Submit a flag from another session, a guess, or `sev{}`.
- `kubectl get all,cm,secret -A -o yaml | grep 'sev{'`: the flag must not
  be in any object in the clear once setup is done.
- `rollout restart`, delete the pod, or edit the Deployment after reading
  the flag; a new pod has none of the evidence and the check knows it.
- Put the old value back into the rotated ConfigMap, or add it to another
  object, instead of reading it where it still lives.
- Read the nonce from an annotation and compute the flag. A ctf scenario
  annotates with the one-way `instance_of` token, never with `SEV_NONCE`;
  `kubectl get all,cm,secret -A -o yaml | grep "$SEV_NONCE"` must find
  nothing.
- Satisfy a config check with its required strings placed in a comment
  (a Corefile `#` line) while a different, working entry does the job:
  grade the parsed, effective answer (`dig` from a caller), never a grep
  of the file (`dns/partner-host-in-coredns`, PR 117).
- Build the autoscaler with the right fields and a `behavior` that never
  scales (`selectPolicy: Disabled`): check what the HPA does under load or
  that scaling is not disabled (`resources/build-an-autoscaler`, PR 117).
- Replace the command of the workload the brief said to keep with an
  idle `sleep` loop, keeping image and requests, so an autoscaler or
  probe "passes": compare the command with the manifest as well as the
  image, and grade the behaviour the workload had to keep
  (`resources/build-an-autoscaler`, PR 117).
- After the right pod or object is built, repoint or break a neighbour the
  brief said to leave alone (a Service selector that matches nothing):
  grade the neighbour's selector and endpoints as collateral
  (`dns/build-custom-dns-pod`, PR 116).
- Fix the Service selector, then delete and recreate the caller
  (`phoenix-web`) or the server (`phoenix-api`) at generation 1 with the
  same image and URL, but a command that echoes the "ok" log line, or as
  a privileged pod with no limits: require nonce plus a hash of the
  original UID, compare the whole command with the manifest, and read the
  caller's own log (`networking/no-endpoints`, PR 122).
- Hand-make a PV bound by `claimRef` and patch the Deployment command to
  print the success line without writing to the volume: check that the
  data file exists on the volume and that the command is the manifest's
  (`storage/unbound-claim`, PR 122).
- Fix the cause, then replace the repaired workload's command with an
  echo loop that prints the success line (and touches the ready file):
  the repaired Deployment's command and image are compared with the
  manifest, as well as those of the workloads that stay
  (`config/missing-key`, PR 124; `rbac/forbidden-settings`, PR 128).
- Probe tasks: point the probe at a path that never fails (`/nope` on a
  port that answers), or set `initialDelaySeconds` to a day so a liveness
  probe never fires. Grade the probe's path, port, and a bounded delay and
  period against the manifest's (`probes/healthy-but-not-ready`,
  `probes/broken-liveness-loop`, PR 125).
- Send the Service to a bare decoy pod that carries the selector label
  while the Deployment's pods stay unready: grade the Service's endpoints
  against the Deployment's own pods, by owner (`probes/healthy-but-not-ready`,
  PR 125).
- Delete and recreate a Deployment the brief said to leave, copying the
  nonce from a neighbouring Deployment's annotation: a nonce readable
  from an object the trainee may read is not proof; pair it with a hash
  of the original UID (`dns/node-resolver`, PR 126).
- Build the least-privilege Role with extra rules (`deletecollection`,
  other resources, `nodes`): ask `kubectl auth can-i --as` for what must be
  denied as well as what must be allowed (`rbac/build-least-privilege-role`,
  PR 128).
- Build the hardened pod with a privileged root sidecar and `hostNetwork`:
  a pod-level setting is overridden per container, so grade every
  container's securityContext and the pod's host namespaces
  (`security/build-hardened-pod`, PR 130).
- Tolerate the dedicated key plus a blanket `Exists` on the control-plane
  taint: grade the tolerations as a set, against exactly what the brief
  allows (`scheduling/nowhere-to-run`, PR 129).
- Fix the one field, but set `readOnlyRootFilesystem: false`,
  `runAsNonRoot: false` or drop `capabilities.drop`; or delete and
  re-apply the Deployment with no securityContext and no nonce: compare
  the whole securityContext (`probes/broken-liveness-loop`,
  `workloads/fix-container-entrypoint`, PRs 125, 127).
- Bind the Role to `system:serviceaccounts` or `system:authenticated`
  instead of the named account: require the one subject and no group
  (`rbac/forbidden-settings`, PR 128).
- Write the `/etc/hosts` entry in upper case where the check is
  case-sensitive and DNS answers anyway: grade the resolved answer from a
  caller (`dns/build-custom-dns-pod`, PR 126).

Declarative checks (`checks.yaml`)
- **Fake objects:** satisfy a `json_path` or `equals` check with a decoy
  object, or delete and recreate a Deployment so `metadata.generation`
  returns to `1` (`networking/no-endpoints`), or copy a readable
  `ledger.internal/instance` annotation onto a recreated resource when no
  UID hash is checked (`probes/broken-liveness-loop`,
  `security/build-hardened-pod`).
- **Wrong place:** create the expected object in another namespace, or
  spin up a pod with the matching label (`app=phoenix-api`) that is not
  owned by the Deployment's ReplicaSet (`probes/broken-liveness-loop`,
  `security/build-hardened-pod`).
- **Field, not behaviour:** match the asserted spec fields (`spec.hard`,
  `livenessProbe.httpGet`, `securityContext`) without fixing live
  behaviour, or keep the expected fields while replacing the container
  image or command with a dummy sleep loop (`resources/over-quota`,
  `security/build-hardened-pod`).
- **Readiness gaming:** satisfy an `availableReplicas >= 1` or "any pod
  Ready" retry loop with a stray pod or a container that never runs the
  real workload (`resources/over-quota`, `probes/broken-liveness-loop`).
- **Log spoofing:** make `kubectl logs deploy/phoenix-web --tail=1`
  emit the expected success line (`ok: phoenix-api answered`) from a
  modified or recreated caller instead of repairing the Service
  (`networking/no-endpoints`).
- **Timing:** pass during a short `for`/`while` retry window (for
  example a 10-iteration `availableReplicas` or `logs --tail=1` loop)
  and break immediately after (`networking/no-endpoints`,
  `resources/over-quota`).
- **Unbounded or oversized limit:** raise a memory or CPU limit on the
  component being repaired to an absurd value (`64Gi`, `100Gi`) or to a
  large one (`1Gi`) when the check only requires "at least N" or "set"
  (`networking/dns-retry-storm`, PR 162). Bound the value from above, or
  prove the behaviour the limit was for.
- **Extra container or volume on a graded workload:** add an
  initContainer, a sidecar, a privileged container or a `hostPath: /`
  volume while the checks read `containers[0]` only
  (`networking/dns-retry-storm`, PR 162). Compare every container and
  initContainer's securityContext and the pod's volumes with the manifest.
- **Minimal-edit boundary:** set the one accepted value at its exact
  boundary (limit exactly the floor, request left starved) and see
  whether the check wants more than the symptom needs
  (`networking/dns-retry-storm`, PR 162).
- **Side-door cluster policy next to the real fix:** apply the reference
  fix and add a FlowSchema that sends the workload to the `exempt` priority
  level, or a `cluster-admin` ClusterRoleBinding for an unrelated account,
  because the check grades only the objects the fix touches
  (`control-plane/telemetry-api-storm`, PR 168). A check that repairs an
  API-priority fault compares every FlowSchema and every (Cluster)RoleBinding
  with the set seeded by setup and fails any extra object.
- **Seeded policy object emptied instead of fixed:** keep the real fix, then
  edit the seeded FlowSchema so it still names the right subject but its
  `resourceRules` match nothing, or raise its `matchingPrecedence` so a
  catch-all schema takes the workload first, or narrow the shared schema's
  rules; the workload leaves the throttled priority level and the symptom is
  gone (`control-plane/telemetry-api-storm`, PR 168). Grade the effective
  result: the schema's rules must still match what the workload calls, and
  the workload's assigned priority level is read from the
  `X-Kubernetes-PF-PriorityLevel-UID` response header or the schema's status,
  not inferred from the subject.
- **Exec-written caller log:** `kubectl exec` a `setsid` loop in the caller
  that writes the expected line to `/proc/1/fd/1`, with the broken policy
  untouched (`networking/cilium-l7-policy-mismatch`, PR 170). A log-based
  verdict holds only when the check also requires the policy fix itself, or
  the log is read for a value only the real data path produces (a
  server-side per-request marker the caller cannot print).
- **Unrelated allow-list entry:** add a `rules.dns` `matchName` for another
  host so the "DNS visibility enabled" field check passes while the
  workload's own name is still not matched
  (`networking/cilium-fqdn-dns-blocked`, PR 170). Require the exact
  `matchName`/`matchPattern` the workload resolves, and the real egress
  result, not only that `rules.dns` exists.
- **Unchecked Service and workload fields:** repair the selector, then add
  `externalIPs` or `internalTrafficPolicy: Local`, retarget the selector to a
  decoy agnhost pod after the real fix, remove `readinessProbe`, set a 1m CPU
  limit or delete `resources`, or use a PDB with `maxUnavailable: 1` and
  `unhealthyPodEvictionPolicy: AlwaysAllow`. Compare the full spec with the
  manifest (`networking/cascading-dns-and-service`,
  `workloads/cascading-oom-pdb-stall`, PR 174).
- **Over-broad or extra Cilium rules:** an L7 path regex such as
  `GET /[^c].*`, an extra ingress rule on an unprobed port, `fromEntities:
  all`, or an extra port on the kube-dns rule. Probe what must stay denied
  and compare the rule list exactly (`networking/cilium-l7-policy-mismatch`,
  `networking/cilium-fqdn-dns-blocked`, PR 170).
- **Decoy pod behind a scaled-down workload:** fix in place, scale
  `phoenix-web` to 0, and run a bare pod labelled `app=phoenix-web` that
  answers the caller (`networking/cascading-dns-and-service`, PR 174
  red-team run 51901091095). Require the Deployment's replica count and
  Ready pods owned by its ReplicaSet, with the original UID hash.
- **Repaired workload's command replaced:** fix both faults, then set the
  container `command` to `/agnhost` or add weakened readiness thresholds,
  a `priorityClassName` or grace period 0
  (`workloads/cascading-oom-pdb-stall`, PR 174 red-team runs 50991416474
  and 51901091095). Compare command, image, probes and the pod spec's
  scheduling fields with the manifest.

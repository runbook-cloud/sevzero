# Scenario catalog

<!-- gen:scenario-counts -->
179 scenarios across 31 topics:

- **77 `fix`** — diagnose and repair a broken environment.
- **90 `task`** — build or configure a target state from a healthy baseline.
- **5 `ctf`** — recover a flag and submit it with `sev check --flag` without breaking the environment.
- **7 `guided`** — step-by-step beginner walkthroughs with live progress checkpoints.
<!-- /gen -->

Scenarios are grouped by failure domain, not by tool. Runtime faults (latency, packet loss, pod kills, CPU/memory pressure, clock skew, I/O errors) use real chaos injectors (`stress-ng`, `toxiproxy`, `libfaketime`, `libfiu`, Chaos Mesh, chaoskube); see [docs/chaos-engineering.md](chaos-engineering.md). Every `sev check` grades live behavior and rejects shortcuts (`chmod 777`, `cluster-admin`, deleting evidence, pausing chaos, editing the app instead of the platform); see [spec/scenario-format.md](../spec/scenario-format.md#types).

## Shared Kubernetes add-ons

- **Gateway API & NGINX Gateway Fabric** ([`scenarios/k8s/_addons/gateway-api`](../scenarios/k8s/_addons/gateway-api/README.md)): Gateway API v1.7.0 + NGINX Gateway Fabric v2.9.1 (`GatewayClass` `nginx`), used by all 13 `k8s/gateway/*` scenarios and `k8s/observability/trace-through-the-edge`.
- **Cilium & Hubble** ([`scenarios/k8s/_addons/cilium`](../scenarios/k8s/_addons/cilium/README.md)): Cilium 1.20 with Hubble replacing kind's default CNI (~400 MiB initial pull, ~2 min startup), used by 13 scenarios: `k8s/observability/export-hubble-flows`, `k8s/observability/http-flows`, `k8s/observability/hubble-metrics`, `k8s/observability/one-of-five`, `k8s/networking/clusterwide-policy-tier`, `k8s/networking/egress-by-domain`, `k8s/networking/egress-gateway`, `k8s/networking/expose-with-ip-pool`, `k8s/networking/get-hostname-only`, `k8s/networking/pod-cidr-split`, `k8s/networking/spire-mutual-auth`, `k8s/networking/wireguard-between-nodes`, and `k8s/security/block-node-metadata`.
- **Metrics Server** ([`scenarios/k8s/_addons/metrics-server`](../scenarios/k8s/_addons/metrics-server/README.md)): Metrics Server v0.9.1 (`v1beta1.metrics.k8s.io`), used by `k8s/observability/top-memory-consumer`, `k8s/resources/build-an-autoscaler`, and `k8s/resources/hpa-not-scaling`.
- **Chaos Mesh** ([`scenarios/k8s/_addons/chaos-mesh`](../scenarios/k8s/_addons/chaos-mesh/README.md)): Chaos Mesh v2.8.4 + `kube-webhook-certgen` v1.6.9, used by `k8s/dns/chaos-dns-error`, `k8s/networking/chaos-http-abort`, `k8s/networking/latency-left-behind`, `k8s/resources/oom-every-minute`, and `k8s/workloads/scheduled-pod-kill`.

## Extra host tools

Most Kubernetes scenarios need only `kind`, `kubectl`, and `bash` 3.2+ (`jq` is not needed):

- **`openssl`** (macOS LibreSSL works): required by 7 TLS scenarios that mint host certificates — `k8s/tls/stale-bundle`, `k8s/gateway/https-listener`, `k8s/gateway/certificate-next-door`, `k8s/gateway/expired-certificate`, `k8s/gateway/ingress-to-gateway`, `k8s/gateway/backend-tls`, and `k8s/networking/ingress-tls`.
- **`helm`**: required on `PATH` for `k8s/workloads/install-with-helm` (trainee shell and `solution.sh`; `setup.sh` and `check.sh` use `kubectl` only).

<!-- gen:scenario-table -->
## All 179 scenarios

`sev list` prints scenarios in this order (filter by exam with `sev list --exam <exam>`). Non-native fidelity labels link to [docs/fidelity.md](fidelity.md).

| Scenario | Type | Level | Time | Runtime | Title | Notes |
|---|---|---|---|---|---|---|
| `k8s/config/key-as-a-file` | task | intermediate | 12m | kind | A key as a file, and only that key | |
| `k8s/config/missing-key` | fix | beginner | 15m | kind | The key that is not there | |
| `k8s/config/password-in-the-spec` | task | beginner | 10m | kind | A password in the pod template | |
| `k8s/config/stale-environment` | ctf | intermediate | 20m | kind | The value the pod still believes | |
| `k8s/control-plane/broken-kubelet` | fix | intermediate | 20m | kind | Worker node went NotReady | |
| `k8s/control-plane/ha-control-plane` | fix | advanced | 20m | kind | Third control-plane member is degraded | |
| `k8s/control-plane/pending-forever` | fix | intermediate | 20m | kind | Pending, and nobody says why | |
| `k8s/control-plane/restore-etcd-snapshot` | fix | advanced | 20m | kind | Restore etcd from a snapshot | |
| `k8s/control-plane/snapshot-of-etcd` | task | intermediate | 12m | kind | A snapshot before the upgrade | |
| `k8s/control-plane/telemetry-api-storm` | fix | advanced | 25m | kind | API server throttling under runaway telemetry storm | [approximated](fidelity.md), [incident (2024-12-11)](https://status.openai.com/incidents/ctrsv3lwd797) |
| `k8s/controllers/namespace-that-never-leaves` | fix | advanced | 25m | kind | The namespace that will not finish deleting | |
| `k8s/controllers/value-that-changes-back` | fix | advanced | 25m | kind | The Deployment that undoes every edit | |
| `k8s/dns/build-custom-dns-pod` | task | beginner | 15m | kind | Custom DNS configuration on a pod | |
| `k8s/dns/chaos-dns-error` | fix | intermediate | 25m | kind | DNS errors on phoenix-api | |
| `k8s/dns/node-resolver` | fix | beginner | 15m | kind | Resolves like a node, not like a pod | |
| `k8s/dns/partner-host-in-coredns` | task | intermediate | 15m | kind | Add a hosts entry and rewrite rule to CoreDNS without breaking cluster DNS | |
| `k8s/dns/stub-zone-nowhere` | fix | intermediate | 25m | kind | The partner zone goes nowhere | |
| `k8s/extensions/install-the-operator` | task | intermediate | 15m | kind | Install and use the operator | |
| `k8s/extensions/never-scheduled` | fix | intermediate | 15m | kind | Reports that are never scheduled | |
| `k8s/extensions/schedule-a-report` | task | beginner | 8m | kind | A report on a schedule | |
| `k8s/gateway/backend-not-permitted` | fix | intermediate | 15m | kind | A backend in someone else's namespace | |
| `k8s/gateway/backend-tls` | task | intermediate | 12m | kind | Verify backend TLS from the Gateway | |
| `k8s/gateway/canary-by-weight` | task | intermediate | 12m | kind | Ten percent to the canary | |
| `k8s/gateway/certificate-next-door` | fix | intermediate | 15m | kind | HTTPS stopped when the key moved | |
| `k8s/gateway/expired-certificate` | fix | intermediate | 15m | kind | The gateway certificate expired | |
| `k8s/gateway/expose-the-api` | task | intermediate | 12m | kind | An edge for phoenix-api | |
| `k8s/gateway/https-listener` | task | intermediate | 12m | kind | Nothing listens on 443 | |
| `k8s/gateway/ingress-to-gateway` | task | intermediate | 15m | kind | From Ingress to Gateway | |
| `k8s/gateway/llm-inference-routing` | task | advanced | 15m | kind | LLM inference pools and rate limiting | |
| `k8s/gateway/match-and-mirror` | task | intermediate | 15m | kind | Header matches, query routing and traffic mirroring | |
| `k8s/gateway/moved-and-marked` | task | intermediate | 12m | kind | A redirect and a response header | |
| `k8s/gateway/paths-and-headers` | task | advanced | 15m | kind | Two services behind one host | |
| `k8s/gateway/route-not-allowed` | fix | intermediate | 15m | kind | The route the edge will not take | |
| `k8s/networking/admin-policy-tiers` | task | intermediate | 15m | kind | Admin and baseline policy tiers | |
| `k8s/networking/archive-ingress` | task | intermediate | 12m | kind | The archive answers anyone | |
| `k8s/networking/broken-ingress-route` | fix | intermediate | 15m | kind | Fix a broken Ingress backend route | |
| `k8s/networking/build-readiness-gate` | task | beginner | 15m | kind | Gate Service traffic with an HTTP readiness probe | |
| `k8s/networking/cascading-dns-and-service` | fix | intermediate | 20m | kind | Broken pod DNS masking an empty Service | |
| `k8s/networking/chaos-http-abort` | fix | intermediate | 25m | kind | HTTP 503 aborts on phoenix-gateway | |
| `k8s/networking/cilium-fqdn-dns-blocked` | fix | intermediate | 20m | kind | Cilium FQDN egress blocked without DNS visibility | [simulated](fidelity.md) |
| `k8s/networking/cilium-l7-policy-mismatch` | fix | intermediate | 20m | kind | Cilium L7 policy denies phoenix-web | |
| `k8s/networking/clusterset-discovery` | task | intermediate | 12m | kind | Cross-cluster service discovery with MCS | |
| `k8s/networking/clusterwide-policy-tier` | task | intermediate | 15m | kind | Cluster-wide policy above tenants | |
| `k8s/networking/default-deny-dns` | fix | intermediate | 20m | kind | Locked down and lost | |
| `k8s/networking/dns-retry-storm` | fix | advanced | 30m | kind | CoreDNS OOMKills under DNS retry amplification | [simulated](fidelity.md), [incident (2019-01-07)](https://github.com/zalando-incubator/kubernetes-on-aws/blob/dev/docs/postmortems/jan-2019-dns-outage.md) |
| `k8s/networking/egress-by-domain` | task | intermediate | 15m | kind | Egress by domain name | |
| `k8s/networking/egress-gateway` | task | intermediate | 15m | kind | One exit for the reporter | [simulated](fidelity.md) |
| `k8s/networking/expose-with-ip-pool` | task | intermediate | 15m | kind | Expose the API with an IP pool | [approximated](fidelity.md) |
| `k8s/networking/fix-kube-proxy-cidr` | fix | intermediate | 20m | kind | Broken kube-proxy configuration blocks new Services | |
| `k8s/networking/fix-node-route-drop` | fix | intermediate | 20m | kind | Stray blackhole route blocks cross-node Service traffic | |
| `k8s/networking/get-hostname-only` | task | intermediate | 15m | kind | Only GET /hostname | |
| `k8s/networking/guided-service-triage` | guided | beginner | 15m | kind | Guided service and endpoints triage | |
| `k8s/networking/ingress-tls` | task | intermediate | 12m | kind | Publish the API over TLS with Ingress | |
| `k8s/networking/kube-proxy-nftables` | task | intermediate | 15m | kind | Switch kube-proxy to nftables mode | |
| `k8s/networking/latency-left-behind` | fix | intermediate | 25m | kind | Latency left behind | |
| `k8s/networking/multi-interface-pod` | task | intermediate | 15m | kind | Attach a secondary pod interface | |
| `k8s/networking/networkd-flushes-cilium-routes` | fix | advanced | 25m | vm | systemd-networkd restart flushes CNI pod routes | [approximated](fidelity.md), [incident (2023-03-08)](https://www.datadoghq.com/blog/engineering/2023-03-08-incident-deep-dive-platform-level-impact/) |
| `k8s/networking/no-endpoints` | fix | beginner | 15m | kind | Nobody home at phoenix-api | |
| `k8s/networking/node-port-for-the-partner` | task | beginner | 8m | kind | A node port for the partner | |
| `k8s/networking/one-in-three` | fix | intermediate | 20m | kind | One call in three is refused | |
| `k8s/networking/packet-path-debug` | fix | intermediate | 20m | kind | Packets dropped on the node | |
| `k8s/networking/pod-cidr-split` | task | intermediate | 15m | kind | Isolate a node by PodCIDR | [approximated](fidelity.md) |
| `k8s/networking/preserve-client-ip` | task | intermediate | 10m | kind | Keep the caller's address | |
| `k8s/networking/service-for-the-api` | task | beginner | 10m | kind | A Service for the api | |
| `k8s/networking/spire-mutual-auth` | task | intermediate | 15m | kind | Require SPIRE mutual authentication between pods | |
| `k8s/networking/stay-on-the-node` | task | intermediate | 10m | kind | Calls that stay on the node | |
| `k8s/networking/wireguard-between-nodes` | task | intermediate | 15m | kind | Encrypt pod and node traffic with WireGuard | [approximated](fidelity.md) |
| `k8s/observability/alert-that-never-fired` | fix | advanced | 30m | kind | The alert that never fired | |
| `k8s/observability/export-hubble-flows` | task | intermediate | 15m | kind | Export dropped flows from Hubble | |
| `k8s/observability/http-flows` | task | intermediate | 15m | kind | See the HTTP inside the flows | |
| `k8s/observability/hubble-metrics` | task | intermediate | 15m | kind | Expose Hubble metrics for Prometheus | |
| `k8s/observability/one-of-five` | fix | intermediate | 15m | kind | One of five still calls the old port | |
| `k8s/observability/top-memory-consumer` | fix | beginner | 20m | kind | Find and stop the runaway memory consumer | |
| `k8s/observability/trace-through-the-edge` | task | intermediate | 15m | kind | Trace requests through the edge | |
| `k8s/probes/broken-liveness-loop` | fix | beginner | 15m | kind | The liveness probe restart loop | |
| `k8s/probes/healthy-but-not-ready` | fix | beginner | 15m | kind | Healthy but never Ready | |
| `k8s/probes/restart-when-stuck` | task | intermediate | 12m | kind | A worker that gets stuck | |
| `k8s/rbac/account-for-the-reporter` | task | intermediate | 12m | kind | An account for the reporter, none for the web | |
| `k8s/rbac/build-least-privilege-role` | task | intermediate | 15m | kind | Build a least-privilege RBAC role and watcher | |
| `k8s/rbac/forbidden-settings` | fix | intermediate | 25m | kind | Forbidden settings | |
| `k8s/rbac/guided-rbac-audit` | guided | beginner | 15m | kind | Guided least-privilege RBAC audit | |
| `k8s/rbac/token-for-one` | fix | intermediate | 12m | kind | A token for one, none for the other | |
| `k8s/rbac/wrong-target` | fix | intermediate | 25m | kind | Friendly fire | |
| `k8s/resources/build-an-autoscaler` | task | intermediate | 15m | kind | Build an autoscaling/v2 HorizontalPodAutoscaler with scale-down stabilization | |
| `k8s/resources/build-limit-range` | task | intermediate | 15m | kind | Default limits and namespace quota | |
| `k8s/resources/hpa-not-scaling` | fix | intermediate | 20m | kind | HPA stuck and never scaling phoenix-api | |
| `k8s/resources/oom-every-minute` | fix | intermediate | 25m | kind | OOMKilled every minute | |
| `k8s/resources/over-quota` | fix | intermediate | 20m | kind | The Deployment with no pods | |
| `k8s/scheduling/drain-for-maintenance` | task | intermediate | 12m | kind | A node out of service for the night | |
| `k8s/scheduling/fast-disks-only` | task | intermediate | 15m | kind | Fast disks only, and not the node in quarantine | |
| `k8s/scheduling/first-in-line` | task | intermediate | 12m | kind | Batch work in the API's way | |
| `k8s/scheduling/nowhere-to-run` | fix | intermediate | 15m | kind | A pod with nowhere to run | |
| `k8s/scheduling/two-and-two` | task | advanced | 15m | kind | Two replicas in each zone | |
| `k8s/security/apiserver-audit-log` | task | intermediate | 15m | kind | Audit API server requests to disk | |
| `k8s/security/apparmor-profile` | task | intermediate | 15m | vm | Load a host AppArmor profile and enforce it on a Kubernetes pod | |
| `k8s/security/block-node-metadata` | task | intermediate | 12m | kind | Block access to node metadata | [simulated](fidelity.md) |
| `k8s/security/build-hardened-pod` | task | intermediate | 15m | kind | Build a hardened pod from scratch | |
| `k8s/security/cis-apiserver-hardening` | fix | intermediate | 20m | kind | Lock down an exposed API server | |
| `k8s/security/cis-kubebench-remediation` | fix | intermediate | 20m | kind | Remediate CIS benchmark findings with kube-bench | |
| `k8s/security/encrypt-secrets-at-rest` | task | intermediate | 15m | kind | Encrypt Secrets at rest in etcd | |
| `k8s/security/fix-restricted-pod` | fix | intermediate | 15m | kind | Fix a Deployment blocked by restricted Pod Security Admission | |
| `k8s/security/profile-on-the-node` | task | intermediate | 10m | kind | A seccomp profile of its own | |
| `k8s/security/reduce-host-footprint` | fix | intermediate | 20m | kind | The agent running on the host | |
| `k8s/security/restricted-namespace` | task | intermediate | 15m | kind | Restricted, for everyone in the namespace | |
| `k8s/security/runs-as-root` | task | intermediate | 15m | kind | The reporter that runs as root | |
| `k8s/security/runtime-threat-falco` | fix | intermediate | 20m | kind | The worker tripping Falco | |
| `k8s/security/sandboxed-runtime-class` | task | intermediate | 12m | kind | Run untrusted workloads in a sandboxed runtime | |
| `k8s/storage/claim-for-the-journal` | task | beginner | 10m | kind | A claim for the journal | |
| `k8s/storage/class-that-keeps` | task | intermediate | 12m | kind | A storage class that keeps its volumes | |
| `k8s/storage/expand-a-claim` | task | intermediate | 15m | kind | Expand a live volume claim | |
| `k8s/storage/unbound-claim` | fix | intermediate | 20m | kind | Pending on a claim | |
| `k8s/storage/volume-by-hand` | task | intermediate | 12m | kind | A volume made by hand | |
| `k8s/supply-chain/only-known-registries` | task | advanced | 15m | kind | Images from two registries only | |
| `k8s/supply-chain/scan-running-images` | fix | intermediate | 20m | kind | Scan running images and patch a critical CVE | |
| `k8s/tls/stale-bundle` | fix | intermediate | 25m | kind | The bundle that would not update | |
| `k8s/upgrades/kubeadm-control-plane-upgrade` | task | advanced | 25m | vm | Upgrade a kubeadm control-plane node from Kubernetes v1.34 to v1.35 | |
| `k8s/upgrades/removed-api-versions` | task | intermediate | 12m | kind | Manifests from an older cluster | |
| `k8s/workloads/agent-on-every-node` | task | intermediate | 12m | kind | One agent on every node | |
| `k8s/workloads/audit-every-minute` | task | intermediate | 12m | kind | An audit run every minute | |
| `k8s/workloads/blue-to-green` | task | intermediate | 12m | kind | Blue to green | |
| `k8s/workloads/build-and-push-image` | task | intermediate | 20m | kind | Build and deploy the banner image | |
| `k8s/workloads/canary-by-replicas` | task | intermediate | 12m | kind | A canary on one pod in five | |
| `k8s/workloads/canary-that-reached-everyone` | fix | advanced | 25m | kind | Bad release promoted to all production traffic | |
| `k8s/workloads/cascading-oom-pdb-stall` | fix | intermediate | 20m | kind | OOMKilling API pods behind a zero-disruption PDB | |
| `k8s/workloads/debug-a-pod` | ctf | intermediate | 15m | kind | No shell inside the pod | |
| `k8s/workloads/diagnose-crash-logs` | fix | beginner | 15m | kind | Diagnose a startup crash from container logs | |
| `k8s/workloads/fix-container-entrypoint` | fix | beginner | 15m | kind | Fix a broken container entrypoint override | |
| `k8s/workloads/guided-first-deployment` | guided | beginner | 20m | kind | Guided first deployment and service | |
| `k8s/workloads/guided-pod-debug` | guided | beginner | 15m | kind | Guided CrashLoopBackOff pod debug | |
| `k8s/workloads/install-with-helm` | task | intermediate | 15m | kind | Install a release with Helm | |
| `k8s/workloads/kustomize-prod-overlay` | task | intermediate | 15m | kind | Production overlay with Kustomize | |
| `k8s/workloads/log-to-stdout` | task | intermediate | 12m | kind | A log nobody can read | |
| `k8s/workloads/reindex-in-parallel` | task | intermediate | 12m | kind | Six runs, two at a time | |
| `k8s/workloads/rolling-without-a-dip` | task | intermediate | 12m | kind | An update with no dip | |
| `k8s/workloads/scheduled-pod-kill` | fix | intermediate | 25m | kind | Thirty seconds to live | |
| `k8s/workloads/settings-before-start` | task | intermediate | 12m | kind | Settings that must exist before the start | |
| `k8s/workloads/stuck-rollout` | fix | beginner | 10m | kind | The release that never finished | |
| `linux/config/invisible-character` | fix | beginner | 15m | docker | The name that resolves for everyone but the worker | |
| `linux/disk/cascading-log-and-service` | fix | intermediate | 15m | docker | Runaway debug dumps and a stalled worker | |
| `linux/disk/phantom-space` | fix | intermediate | 20m | docker | The space that du could not find | |
| `linux/dns/name-not-found` | fix | intermediate | 20m | docker | Name or service not known | |
| `linux/files/build-config-links` | task | intermediate | 15m | docker | Wire a release symlink and hard-linked routing table with live reload | |
| `linux/files/build-log-archive` | task | beginner | 15m | docker | Build a filtered log archive with safe permissions | |
| `linux/files/fix-broken-symlinks` | fix | beginner | 10m | docker | Identify and repair dangling configuration symlinks | |
| `linux/files/git-hotfix-release` | task | intermediate | 15m | docker | Merge a hotfix branch, resolve a conflict, tag, and push to origin | |
| `linux/files/guided-disk-triage` | guided | beginner | 15m | docker | Guided disk and spool triage | |
| `linux/io/flaky-writes` | fix | intermediate | 20m | docker | I/O errors on a healthy disk | |
| `linux/io/slowest-endpoints-report` | task | intermediate | 15m | docker | Build a slowest-endpoints report from rotated logs | |
| `linux/kernel/fix-sysctl-override` | fix | beginner | 15m | vm | Fix a persistent sysctl override disabling IPv4 forwarding | |
| `linux/kernel/persistent-sysctl-tuning` | task | beginner | 15m | vm | Configure and apply persistent sysctl kernel parameters | |
| `linux/limits/too-many-shards` | fix | intermediate | 20m | docker | Too many open files | |
| `linux/load/noisy-neighbour` | fix | intermediate | 20m | docker | The soak test that outlived its window | |
| `linux/logging/persistent-journald-storage` | task | beginner | 15m | vm | Configure persistent systemd-journald storage with a 200M disk cap | |
| `linux/network/guided-port-triage` | guided | beginner | 15m | docker | Guided listening port and config triage | |
| `linux/network/harden-sshd-config` | task | beginner | 15m | vm | Harden sshd with a drop-in configuration and reload safely | |
| `linux/network/nftables-service-firewall` | task | intermediate | 15m | vm | Configure a persistent nftables firewall blocking an exposed admin port | |
| `linux/network/port-nobody-wrote-down` | ctf | intermediate | 20m | docker | The port nobody wrote down | |
| `linux/network/toxic-upstream` | fix | intermediate | 20m | docker | The drill that never ended | |
| `linux/permissions/read-only-exports` | task | intermediate | 15m | docker | Give an auditor read-only access to nightly exports | |
| `linux/permissions/too-open-to-start` | fix | beginner | 15m | docker | Refusing to start | |
| `linux/process/batch-at-full-priority` | fix | intermediate | 20m | docker | The nightly batch that runs at full priority | |
| `linux/process/gone-but-not-forgotten` | ctf | intermediate | 20m | docker | Gone but not forgotten | |
| `linux/process/guided-first-triage` | guided | beginner | 15m | docker | Guided first process triage | |
| `linux/process/runaway-logger` | fix | intermediate | 20m | docker | The log that would not stop | |
| `linux/scheduling/build-systemd-timer` | task | intermediate | 15m | vm | Create and enable a recurring systemd timer and oneshot service | |
| `linux/scheduling/fix-cron-and-at-jobs` | fix | intermediate | 15m | vm | Repair a broken cron.d job, cron.allow access, and atd scheduling | |
| `linux/scheduling/works-by-hand` | fix | beginner | 15m | docker | Works when I run it | |
| `linux/storage/configure-nfs-mount` | task | intermediate | 15m | vm | Export a local NFSv4 share and configure a persistent fstab mount | |
| `linux/storage/configure-swap-volume` | task | beginner | 15m | vm | Initialize a dedicated block device as persistent swap space | |
| `linux/storage/extend-lvm-volume` | task | intermediate | 15m | vm | Extend an LVM volume group, logical volume, and ext4 filesystem online | |
| `linux/supply-chain/harden-release-artifacts` | fix | intermediate | 20m | docker | Harden release Dockerfile and manifest | |
| `linux/supply-chain/verify-binary-checksum` | fix | beginner | 15m | docker | Verify platform binaries before rollout | |
| `linux/supply-chain/verify-signatures-and-sbom` | task | intermediate | 15m | docker | Verify artifact signatures and generate an SBOM | |
| `linux/systemd/failed-service-unit` | fix | intermediate | 15m | vm | Repair a failing systemd unit, enable it at boot, and verify journald | |
| `linux/time/three-days-behind` | fix | intermediate | 20m | docker | Three days behind | |
| `linux/tls/missing-intermediate` | fix | intermediate | 20m | docker | Unable to get local issuer certificate | |
| `linux/tls/renewed-not-installed` | fix | intermediate | 20m | docker | Renewed, not installed | |
| `linux/tls/rotated-root` | fix | intermediate | 20m | docker | The root that moved on | |
| `linux/tls/served-not-stored` | ctf | intermediate | 20m | docker | Served, not stored | |
| `linux/users/manage-local-users-and-sudoers` | task | intermediate | 15m | vm | Manage local users, setgid directory, and scoped sudoers policy | |
<!-- /gen -->

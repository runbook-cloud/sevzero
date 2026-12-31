# Practising for Kubestronaut and LFCS exams

Status: accepted. Maps sevzero scenarios and quiz banks to the six CNCF Kubestronaut certifications (`KCNA`, `KCSA`, `CKA`, `CKAD`, `CKS`, `CKNE`) and the Linux Foundation Certified System Administrator (`LFCS`) certification, and tracks remaining gaps.

## Exams

Kubestronaut requires all CNCF Kubernetes certifications: five exams (`KCNA`, `KCSA`, `CKA`, `CKAD`, `CKS`) until 15 February 2027, and six once `CKNE` (Certified Kubernetes Network Engineer) is added on that date. `LFCS` is a separate Linux Foundation hands-on Linux system administration certification.

<!-- gen:exam-counts -->
| Exam | Track | Format | Time | Scenarios | Questions | Domains |
|---|---|---|---|---:|---:|---|
| KCNA | Kubestronaut | multiple-choice | 90m | 0 | 200 | 4/4 |
| KCSA | Kubestronaut | multiple-choice | 90m | 0 | 200 | 6/6 |
| CKA | Kubestronaut | hands-on | 120m | 90 | 0 | 5/5 |
| CKAD | Kubestronaut | hands-on | 120m | 57 | 0 | 5/5 |
| CKS | Kubestronaut | hands-on | 120m | 39 | 0 | 6/6 |
| CKNE | Kubestronaut | hands-on | 120m | 55 | 0 | 5/5 |
| LFCS | Linux Foundation | hands-on | 120m | 41 | 0 | 5/5 |
<!-- /gen -->

## How exam practice works

- **Exam registry:** `internal/exam` stores all six Kubestronaut exams (transcribed from <https://github.com/cncf/curriculum>) and `LFCS` (following the Linux Foundation LFCS Domains & Competencies blueprint), with domain weights tested to sum to 100 and tracked per entry in `Revision`. It also defines original non-certification practice tracks (such as `sre`, marked `IsTrack: true`) with no certification pass mark, kept separate from certification tables, zero-arg `sev next`, and default `sev history` weakest-domain views.
- **Scenario tagging:** Scenarios stay filed by failure domain; `scenario.yaml` adds an optional `exams` list of up to six `exam/domain` references (certification exams or practice tracks).
- **Build tasks:** Hands-on exams primarily ask to create rather than repair. `type: task` ([spec/scenario-format.md](../spec/scenario-format.md)) uses the same fail-on-start / pass-after-solution validation loop and grades behaviour first.
- **Question banks:** `quizzes/<exam>.yaml` holds original four-option questions with one answer, an explanation, and an official doc reference. `sev quiz <exam>` shuffles options.
- **Scorecard:** `sev exam <exam>` shows each domain's weight, items, and status from `~/.sevzero/runs.jsonl`.
- **Timed mocks:** `sev mock <exam>` rehearses exam pace. Multiple-choice mocks draw 60 questions (or the full bank if smaller) by domain weight (largest remainders) and grade on submit. Hands-on mocks pick scenarios for the domain furthest behind its share up to 90% of exam time (`--short` prefers `<= 15m` scenarios while preserving weights, falling back only when needed). Startup time in `sev start` and `sev mock next` is credited back to the clock, and `sev mock next` advances to the next unpassed item. A scenario counts if passed before timeout, started during the sitting, with no hint. The score is the passed share by time limit, printed beside the Linux Foundation FAQ pass mark (`75%`, `66%`, `66%`, `67%`; none for CKNE yet) for orientation only.

### Readiness and disclaimers

- **Clean scenario:** passed within the time limit with no hint (otherwise **tried**).
- **Clean question:** latest answer is correct.
- **Readiness:** sum over domains of `weight × clean_share` (empty domains contribute zero).

Readiness measures your practice on what this repository contains—never a prediction of an exam or interview score. This disclaimer applies equally to certification exams and non-certification practice tracks (`sre`). A domain with one scenario counts as covered even if other competencies are absent, and real exam tasks or production incidents differ from those rehearsed here. 100% readiness means nothing remains in this repo to practise, not that the exam or on-call shift holds no surprises.

`sevzero` is an independent open-source project and is not affiliated with, sponsored by, or endorsed by the Cloud Native Computing Foundation (CNCF) or the Linux Foundation. Kubernetes, CNCF, Kubestronaut, KCNA, KCSA, CKA, CKAD, CKS, CKNE, and LFCS are registered trademarks or trademarks of the Linux Foundation.

### Question-bank rules

- **Original wording:** never copied or paraphrased from exams, courses, or dumps (see [CONTRIBUTING.md](../CONTRIBUTING.md)).
- **One verifiable answer:** the `reference` doc must state the answer clearly enough to quote in `explanation` (no "it depends").
- **Real distractors:** wrong options are real components, modes, or verbs—never jokes.
- **Version-stable:** answers must not break on the next Kubernetes release unless the question names the version.

`go test ./internal/quiz/` enforces format: four distinct options, valid answer index, `https` reference, known domain, every domain represented, and varied answer positions.

## Coverage by exam

Entries marked *(runtime: VM)* require a full Linux VM runtime outside `kind`; see [Runtime boundaries and open work](#runtime-boundaries-and-open-work).

<!-- gen:quiz-counts -->
### KCNA (200 questions)

| Domain | Weight | Questions | Open |
|---|---|---|---|
| Kubernetes Fundamentals | 44% | 81 | |
| Container Orchestration | 28% | 56 | |
| Cloud Native Application Delivery | 16% | 35 | |
| Cloud Native Architecture | 12% | 28 | |

### KCSA (200 questions)

| Domain | Weight | Questions | Open |
|---|---|---|---|
| Overview of Cloud Native Security | 14% | 27 | |
| Kubernetes Cluster Component Security | 22% | 42 | |
| Kubernetes Security Fundamentals | 22% | 45 | |
| Kubernetes Threat Model | 16% | 32 | |
| Platform Security | 16% | 34 | |
| Compliance and Security Frameworks | 10% | 20 | |
<!-- /gen -->

### CKA

| Competency | Covered by | Open |
|---|---|---|
| **Cluster Architecture, Installation and Configuration (25%)** | | |
| Manage RBAC | `rbac/forbidden-settings`, `rbac/wrong-target`, `rbac/account-for-the-reporter`, `rbac/build-least-privilege-role` | |
| Prepare infrastructure, kubeadm, cluster lifecycle, HA control plane | `scheduling/drain-for-maintenance`, `control-plane/snapshot-of-etcd`, `control-plane/restore-etcd-snapshot`, `control-plane/ha-control-plane`, `upgrades/kubeadm-control-plane-upgrade` | |
| Helm and Kustomize | `workloads/install-with-helm`, `workloads/kustomize-prod-overlay` | |
| Extension interfaces, CRDs and operators | `extensions/schedule-a-report`, `extensions/never-scheduled`, `extensions/install-the-operator` | |
| **Workloads and Scheduling (15%)** | | |
| ConfigMaps and Secrets | `config/missing-key`, `config/stale-environment`, `tls/stale-bundle`, `config/password-in-the-spec`, `config/key-as-a-file` | |
| Rolling updates and rollbacks | `workloads/stuck-rollout`, `workloads/canary-by-replicas`, `workloads/rolling-without-a-dip` | |
| Robust, self-healing deployments | `probes/restart-when-stuck`, `probes/broken-liveness-loop`, `workloads/guided-first-deployment` | |
| Autoscaling | `resources/hpa-not-scaling`, `resources/build-an-autoscaler` | |
| Admission and scheduling | `resources/over-quota`, `resources/build-limit-range`, `workloads/agent-on-every-node`, `scheduling/nowhere-to-run`, `scheduling/drain-for-maintenance`, `scheduling/two-and-two`, `scheduling/first-in-line`, `scheduling/fast-disks-only` | |
| **Servicing and Networking (20%)** | | |
| Pod connectivity, Services and endpoints | `networking/no-endpoints`, `networking/guided-service-triage`, `dns/node-resolver`, `networking/service-for-the-api`, `networking/node-port-for-the-partner`, `networking/stay-on-the-node`, `networking/preserve-client-ip`, `networking/expose-with-ip-pool` | |
| Network Policies | `networking/default-deny-dns`, `networking/archive-ingress`, `networking/pod-cidr-split`, `security/block-node-metadata` | |
| CoreDNS | `dns/stub-zone-nowhere`, `dns/partner-host-in-coredns` | |
| Gateway API | `gateway/expose-the-api`, `gateway/route-not-allowed`, `gateway/backend-not-permitted`, `gateway/canary-by-weight`, `gateway/https-listener`, `gateway/paths-and-headers`, `gateway/moved-and-marked`, `gateway/match-and-mirror`, `gateway/expired-certificate`, `gateway/ingress-to-gateway` | |
| Ingress | `networking/ingress-tls`, `networking/broken-ingress-route` | |
| **Storage (10%)** | | |
| PVs and PVCs | `storage/unbound-claim`, `storage/claim-for-the-journal`, `storage/volume-by-hand`, `storage/class-that-keeps`, `storage/expand-a-claim` | |
| **Troubleshooting (30%)** | | |
| Services and networking | `networking/latency-left-behind`, `networking/one-in-three`, `probes/healthy-but-not-ready`, `networking/packet-path-debug` | |
| Application failures, output streams | `resources/oom-every-minute`, `workloads/scheduled-pod-kill`, `config/missing-key`, `workloads/stuck-rollout`, `workloads/debug-a-pod` | |
| Clusters, nodes and cluster components | `control-plane/pending-forever`, `control-plane/restore-etcd-snapshot`, `control-plane/broken-kubelet` | |
| Resource usage | `observability/top-memory-consumer`, `resources/hpa-not-scaling` | |

### CKAD

| Competency | Covered by | Open |
|---|---|---|
| **Application Design and Build (20%)** | | |
| Volumes | `tls/stale-bundle`, `workloads/log-to-stdout`, `storage/claim-for-the-journal` | |
| Workload resources | `workloads/audit-every-minute`, `workloads/reindex-in-parallel`, `workloads/agent-on-every-node` | |
| Multi-container patterns | `workloads/log-to-stdout`, `workloads/settings-before-start` | |
| Container images | `workloads/build-and-push-image` (Kaniko build/push), `workloads/fix-container-entrypoint` | |
| **Application Deployment (20%)** | | |
| Canary and blue/green with primitives | `workloads/canary-by-replicas`, `gateway/canary-by-weight`, `workloads/blue-to-green` | |
| Rolling updates | `workloads/stuck-rollout`, `workloads/rolling-without-a-dip`, `resources/build-an-autoscaler` | |
| Helm, Kustomize | `workloads/install-with-helm`, `workloads/kustomize-prod-overlay` | |
| **Application Observability and Maintenance (15%)** | | |
| Probes | `probes/healthy-but-not-ready`, `probes/restart-when-stuck`, `probes/broken-liveness-loop` | |
| Container logs | `workloads/log-to-stdout`, `workloads/diagnose-crash-logs` | |
| API deprecations, debugging | `upgrades/removed-api-versions`, `workloads/debug-a-pod` | |
| **Application Environment, Configuration and Security (25%)** | | |
| ConfigMaps, quotas, ServiceAccounts and RBAC | `config/missing-key`, `config/stale-environment`, `resources/over-quota`, `rbac/forbidden-settings`, `rbac/account-for-the-reporter`, `rbac/token-for-one` | |
| Secrets | `config/password-in-the-spec`, `config/key-as-a-file` | |
| SecurityContexts, capabilities | `security/runs-as-root`, `security/build-hardened-pod` | |
| Admission control | `security/restricted-namespace`, `security/fix-restricted-pod` | |
| CRDs and operators | `extensions/schedule-a-report`, `extensions/install-the-operator` | |
| **Services and Networking (20%)** | | |
| Services, NetworkPolicies | `networking/no-endpoints`, `networking/guided-service-triage`, `networking/one-in-three`, `networking/default-deny-dns`, `networking/archive-ingress`, `networking/service-for-the-api`, `networking/node-port-for-the-partner` | |
| Ingress | `networking/ingress-tls`, `networking/broken-ingress-route` | |

### CKS

| Competency | Covered by | Open |
|---|---|---|
| **Cluster Setup (15%)** | | |
| Network policies | `networking/default-deny-dns`, `networking/archive-ingress`, `networking/clusterwide-policy-tier`, `networking/admin-policy-tiers` | |
| CIS benchmark, Ingress TLS, node metadata, binary verification | `linux/supply-chain/verify-binary-checksum`, `networking/ingress-tls`, `security/block-node-metadata`, `security/cis-apiserver-hardening` | |
| **Cluster Hardening (15%)** | | |
| RBAC, ServiceAccounts | `rbac/forbidden-settings`, `rbac/wrong-target`, `rbac/account-for-the-reporter`, `rbac/token-for-one`, `rbac/build-least-privilege-role`, `security/reduce-host-footprint` | |
| API access, upgrades | `security/cis-apiserver-hardening`, `upgrades/kubeadm-control-plane-upgrade` | |
| **System Hardening (10%)** | | |
| seccomp, host footprint, AppArmor | `security/runs-as-root`, `security/profile-on-the-node`, `security/reduce-host-footprint`, `security/apparmor-profile` | |
| **Minimize Microservice Vulnerabilities (20%)** | | |
| Pod security standards | `security/restricted-namespace`, `security/build-hardened-pod` | |
| Secrets | `config/password-in-the-spec`, `config/key-as-a-file`, `security/encrypt-secrets-at-rest` | |
| Isolation, pod-to-pod encryption | `networking/wireguard-between-nodes`, `gateway/backend-tls`, `networking/spire-mutual-auth`, `security/sandboxed-runtime-class` | |
| **Supply Chain Security (20%)** | `supply-chain/only-known-registries`, `supply-chain/scan-running-images`, `linux/supply-chain/harden-release-artifacts`, `linux/supply-chain/verify-signatures-and-sbom` | |
| **Monitoring, Logging and Runtime Security (20%)** | | |
| Detecting threats in the network | `observability/one-of-five`, `observability/http-flows`, `observability/export-hubble-flows` | |
| Behavioural analytics, audit logs, immutable containers | `security/runs-as-root`, `security/runtime-threat-falco` (Falco `modern_ebpf`), `security/apiserver-audit-log` | |

### CKNE

| Competency | Covered by | Open |
|---|---|---|
| **Core Infrastructure and CNI (15%)** | | |
| Pod connectivity (DNS, pod-to-pod) | `dns/node-resolver`, `dns/build-custom-dns-pod` | |
| CNI plugins, IPAM and pod CIDRs, multi-interface pods | `networking/pod-cidr-split`, `networking/multi-interface-pod` (Multus) | |
| iptables, ip, tcpdump | `networking/packet-path-debug`, `networking/fix-node-route-drop` | |
| **Service Networking and DNS (25%)** | | |
| L4 Services, service traffic | `networking/no-endpoints`, `networking/one-in-three`, `networking/latency-left-behind`, `networking/service-for-the-api`, `networking/node-port-for-the-partner`, `networking/stay-on-the-node`, `networking/preserve-client-ip` | |
| CoreDNS | `dns/stub-zone-nowhere`, `dns/partner-host-in-coredns`, `networking/clusterset-discovery` (`clusterset.local`) | |
| Pod endpoint availability | `probes/healthy-but-not-ready`, `networking/build-readiness-gate` | |
| kube-proxy and CNI alternatives | `networking/kube-proxy-nftables`, `networking/fix-kube-proxy-cidr` | |
| Gateway API (Gateway, HTTPRoutes) | `gateway/expose-the-api`, `gateway/route-not-allowed`, `gateway/backend-not-permitted`, `gateway/canary-by-weight`, `gateway/paths-and-headers`, `gateway/moved-and-marked`, `gateway/match-and-mirror`, `gateway/ingress-to-gateway` | |
| **Advanced Traffic Management (20%)** | `networking/egress-gateway`, `networking/expose-with-ip-pool`, `networking/clusterset-discovery`, `gateway/llm-inference-routing` | |
| **Network Security and Policy (25%)** | | |
| Network Policies | `networking/default-deny-dns`, `networking/archive-ingress`, `networking/get-hostname-only`, `networking/egress-by-domain`, `networking/clusterwide-policy-tier`, `networking/admin-policy-tiers` | |
| TLS certificates for the Gateway API | `gateway/https-listener`, `gateway/certificate-next-door`, `gateway/expired-certificate` | |
| Node and pod encryption, pod-level authentication | `networking/wireguard-between-nodes`, `gateway/backend-tls`, `networking/spire-mutual-auth` | |
| **Observability (15%)** | | |
| Auditing traffic with logs | `observability/one-of-five`, `observability/http-flows`, `observability/export-hubble-flows` | |
| Metrics, tracing | `observability/hubble-metrics`, `observability/trace-through-the-edge` (OTel) | |

### LFCS

LFCS scenarios run inside hardened Docker containers today (non-root, dropped capabilities, `--network none`, with `root` opt-in only where `/etc` resolver configuration requires it). Competencies that need a full Linux kernel, `systemd` PID 1, block devices, or hypervisors are marked *(runtime: VM)* and deferred to the `v1.0.0` Linux VM runtime.

| Competency | Covered by | Open |
|---|---|---|
| **Operations Deployment (25%)** | | |
| Diagnose, identify, manage, and troubleshoot processes and services | `linux/disk/phantom-space`, `linux/files/build-config-links`, `linux/io/flaky-writes`, `linux/load/noisy-neighbour`, `linux/process/batch-at-full-priority`, `linux/process/gone-but-not-forgotten`, `linux/process/guided-first-triage`, `linux/process/runaway-logger`, `linux/systemd/failed-service-unit`, `linux/time/three-days-behind` | |
| Manage or schedule jobs for executing commands | `linux/scheduling/works-by-hand`, `linux/scheduling/build-systemd-timer` | `cron` / `at` *(runtime: VM)* |
| Kernel parameters, packages/repos, recovery, VMs, containers, SELinux | `linux/kernel/persistent-sysctl-tuning`, `linux/kernel/fix-sysctl-override` | `libvirt` VMs, SELinux MAC, OS/filesystem recovery *(runtime: VM)* |
| **Networking (25%)** | | |
| Hostname resolution and local network services / reverse proxies | `linux/dns/name-not-found`, `linux/network/port-nobody-wrote-down`, `linux/network/toxic-upstream`, `linux/tls/missing-intermediate`, `linux/tls/renewed-not-installed` | |
| Interfaces, IPv4/IPv6 routing, packet filtering/NAT, SSH, NTP, bridges/bonding | `linux/network/nftables-service-firewall`, `linux/network/harden-sshd-config` | `ip`/`nmcli` static networking, time sync, bridges/bonding *(runtime: VM)* |
| **Storage (20%)** | | |
| Manage and troubleshoot disk space and filesystem usage | `linux/disk/phantom-space`, `linux/process/gone-but-not-forgotten` | |
| Partitions, filesystems, swap, LVM, boot mounts, remote mounts | `linux/storage/extend-lvm-volume`, `linux/storage/configure-swap-volume` | Disk partitioning, NFS/autofs *(runtime: VM)* |
| **Essential Commands (20%)** | | |
| Search files, compare/manipulate content, archives, compression, I/O redirection, regex | `linux/config/invisible-character`, `linux/files/build-log-archive`, `linux/io/slowest-endpoints-report`, `linux/supply-chain/verify-binary-checksum` | |
| Create, delete, copy, move files, directories, and links | `linux/files/build-config-links`, `linux/files/fix-broken-symlinks` | |
| Monitor and troubleshoot performance, constraints, SSL/TLS certificates, and basic Git workflows | `linux/files/git-hotfix-release`, `linux/limits/too-many-shards`, `linux/load/noisy-neighbour`, `linux/tls/missing-intermediate`, `linux/tls/renewed-not-installed`, `linux/tls/rotated-root`, `linux/tls/served-not-stored` | |
| **Users and Groups (10%)** | | |
| File permissions, ownership, and resource limits | `linux/files/build-log-archive`, `linux/limits/too-many-shards`, `linux/permissions/read-only-exports`, `linux/permissions/too-open-to-start` | Local user/group lifecycle, `/etc/sudoers`, LDAP *(runtime: VM)* |

## Practice tracks

Practice tracks are original `sevzero` curricula (`IsTrack: true` in `internal/exam`) designed for on-call and SRE/DevOps/Platform interview preparation. They are not CNCF or Linux Foundation certifications, carry no certification pass mark, and are kept separate from Kubestronaut and LFCS tables and zero-argument `sev next` recommendations. Use `sev exam sre`, `sev list --exam sre`, `sev next sre`, `sev mock sre`, and `sev history --exam sre` to work through the track.

<!-- gen:track-counts -->
| Track | Format | Time | Scenarios | Domains | Name |
|---|---|---|---:|---|---|
| `sre` | hands-on | 90m | 50 | 8/8 | Site Reliability Engineering |
<!-- /gen -->

### SRE

The `sre` track tags hands-on `fix` scenarios across eight weighted operational domains (`Revision: sevzero-sre-v1`). Planned additions—blind-mode troubleshooting (`--blind`), post-pass debriefs (`sev debrief`), incident response drills (`sev incident`), and concept/command recall drills (`sev explain`)—will layer onto this track without changing certification scoring.

| Domain (Weight) | Covered by | Open |
|---|---|---|
| **Linux Troubleshooting (20%)** | `linux/disk/phantom-space`, `linux/disk/cascading-log-and-service`, `linux/io/flaky-writes`, `linux/limits/too-many-shards`, `linux/load/noisy-neighbour`, `linux/process/batch-at-full-priority`, `linux/process/runaway-logger`, `linux/systemd/failed-service-unit`, `linux/time/three-days-behind`, `linux/scheduling/works-by-hand`, `k8s/resources/oom-every-minute` | Advanced Linux troubleshooting across processes, memory, disk, limits, and I/O |
| **Networking (15%)** | `k8s/networking/dns-retry-storm`, `k8s/networking/networkd-flushes-cilium-routes`, `k8s/networking/cascading-dns-and-service`, `k8s/networking/packet-path-debug`, `k8s/networking/fix-node-route-drop`, `k8s/networking/fix-kube-proxy-cidr`, `k8s/networking/cilium-fqdn-dns-blocked`, `k8s/networking/cilium-l7-policy-mismatch`, `k8s/networking/default-deny-dns`, `k8s/networking/latency-left-behind`, `k8s/networking/one-in-three`, `k8s/networking/chaos-http-abort`, `k8s/dns/stub-zone-nowhere`, `k8s/dns/chaos-dns-error`, `k8s/gateway/expired-certificate`, `k8s/gateway/certificate-next-door`, `k8s/tls/stale-bundle`, `linux/dns/name-not-found`, `linux/network/toxic-upstream`, `linux/tls/missing-intermediate`, `linux/tls/renewed-not-installed`, `linux/tls/rotated-root` | BGP and multi-site routing, high-load connection and packet-path diagnostics |
| **Controllers (15%)** | `k8s/extensions/never-scheduled`, `k8s/controllers/value-that-changes-back`, `k8s/controllers/namespace-that-never-leaves` | Reconciliation bugs, ownership conflicts, and stuck finalizers |
| **Control Plane (15%)** | `k8s/control-plane/broken-kubelet`, `k8s/control-plane/ha-control-plane`, `k8s/control-plane/pending-forever`, `k8s/control-plane/restore-etcd-snapshot`, `k8s/control-plane/telemetry-api-storm` | Additional API server, etcd, scheduler, and kubelet failure modes |
| **Observability (10%)** | `k8s/observability/one-of-five`, `k8s/observability/top-memory-consumer` | Alerting and distributed tracing troubleshooting |
| **Delivery (10%)** | `k8s/workloads/stuck-rollout`, `k8s/workloads/cascading-oom-pdb-stall` | Canary rollout and upgrade troubleshooting |
| **Scale and Batch (10%)** | `k8s/resources/over-quota`, `k8s/resources/hpa-not-scaling`, `k8s/scheduling/nowhere-to-run` | Large-cluster scale and batch job queue troubleshooting |
| **Incident Response (5%)** | `k8s/control-plane/telemetry-api-storm`, `k8s/networking/dns-retry-storm`, `k8s/networking/networkd-flushes-cilium-routes`, `k8s/networking/cascading-dns-and-service`, `k8s/workloads/cascading-oom-pdb-stall`, `linux/disk/cascading-log-and-service` | Multi-fault incidents and additional public-postmortem replays |

## Runtime boundaries and open work

- **Build tasks:** 89 scenarios use `type: task` and 7 use `type: guided`. Every Kubestronaut exam (`KCNA`, `KCSA`, `CKA`, `CKAD`, `CKS`, `CKNE`) has zero open items across Docker, `kind`, and Lima VM runtimes, and every competency row across all five hands-on exams (`CKA`, `CKAD`, `CKS`, `CKNE`, `LFCS`) has at least two scenarios (repair + build).
- **VM runtime (`v1.0.0`+):** `internal/runtime/vm` ([docs/vm-runtime.md](vm-runtime.md)) runs disposable Lima Linux VMs (`vz` on macOS, `qemu` on Linux) with zero host mounts and stdin script streaming across 13 VM scenarios (`systemd`, timers, `cron`/`at`, persistent `journald`, LVM, swap, NFSv4, `sysctl`, `nftables`, `sshd`, kernel AppArmor, and `kubeadm` v1.34-to-v1.35 upgrade). Remaining host-level LFCS topics (SELinux, `libvirt`, local user/group and `/etc/sudoers` lifecycle) remain open for future VM scenarios.
- **Vendored add-ons:** Shared under `scenarios/k8s/_addons/` ([spec/scenario-format.md](../spec/scenario-format.md)): `gateway-api` (Gateway API v1.7.0 + NGINX Gateway Fabric v2.9.1), `cilium` (Cilium 1.20.5 + Hubble, CI-verified chart render, 13 scenarios), `metrics-server` (v0.9.1), and `chaos-mesh` (v2.8.4, including `NetworkChaos`, `PodChaos`, `StressChaos`, `DNSChaos`, and `HTTPChaos`). Also exercised in-repo: NGINX Gateway Fabric Inference Extension, `kube-network-policies`, NGINX Ingress controller v5.8.1, Trivy, Cosign, Falco 0.45.2 (`modern_ebpf`), and `kube-bench` v0.10.4 (`k8s/security/cis-kubebench-remediation`).
- **Question banks:** KCNA and KCSA each hold 180 questions (three 60-question papers), covering Kubernetes docs plus external topics (containerd, CRI-O, OCI, CNCF glossary, FinOps, Gateway API personas, OpenTelemetry, Argo CD, Flux, Helm, Prometheus; 4Cs, CIS Benchmark, Trivy, Sigstore/Cosign, Falco, NIST SP 800-190 and CSF 2.0, PCI DSS, MITRE ATT&CK for Containers). Deeper per-domain pools remain open.
- **Mock sittings:** `--short`, `sev mock next`, and startup-time credit are shipped; sharing one pre-warmed cluster across tasks remains open to cut between-question startup waits.

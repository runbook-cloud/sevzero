# Proposal: Fidelity Boundaries, Incident Replay, Runbook Export, and Multi-Node VMs

Status: accepted

This design record evaluates external feedback on `sevzero`'s `kind`-based Cilium scenarios and proposes concrete scope boundaries, documentation, scenario metadata, runbook export behavior, and runtime priorities. It is a proposal only; no code, schemas, workflows, or scenarios are changed by this document.

## 1. Verdict on the feedback

External feedback on the launch post:

> "The kind setup is useful for learning Cilium failures, but its nodes still share a host and kernel. Start with one lab tied to a real incident, then check whether the recovery steps hold on your actual cluster."

### What is right

1. **Shared host kernel in `kind` is a real boundary.** `kind` runs Kubernetes nodes as Docker containers on one host kernel (`docs/architecture.md`, `scenarios/k8s/_addons/cilium/values.yaml`). Kernel-level state — eBPF verifier behavior, host `conntrack` tables, WireGuard kernel module support, real NIC MTU/fragmentation, physical L2 ARP domains, and node reboots — cannot fully match a multi-host production cluster.
2. **Real incident mechanics transfer better than synthetic tasks.** Practicing diagnosis and recovery against a failure chain modeled on a documented production outage builds operational judgement (symptom correlation, blast-radius awareness, safe rollback order) that standalone configuration tasks do not.
3. **Validating recovery steps outside the lab is sound operational advice.** Treating a local lab as a practice ground rather than proof of production behavior is the right mental model for on-call engineers.

### What is wrong or overstated

1. **The critique overstates how much the shared kernel weakens `sevzero`'s existing Cilium labs.** In this repository, 12 of the 13 Cilium scenarios are `type: task` and only 1 (`k8s/observability/one-of-five`) is `type: fix`. Most of them teach Cilium CRD semantics, Envoy L7 HTTP policies, DNS-aware `toFQDNs` egress, SPIRE workload identity, and Hubble flow/metrics configuration. For **9 of the 13** scenarios, `kind`'s shared kernel does not meaningfully weaken what the lab teaches.
2. **The real gap in our Cilium catalog is not the kernel — it is scenario type.** The commenter referred to "learning Cilium failures," yet `sevzero` only has one Cilium `fix` scenario (`k8s/observability/one-of-five`). Adding realistic Cilium troubleshooting and incident-replay `fix` labs delivers far more value than moving existing configuration tasks into multi-node VMs.
3. **The second sentence ("check whether the recovery steps hold on your actual cluster") is advice for the operator, not a feature for `sev`.** `sevzero` must remain strictly sandboxed and never connect to or mutate a user's cluster (`README.md`, `spec/scenario-format.md`).

### Audit of all 13 existing Cilium scenarios

All 13 scenarios below use `scenarios/k8s/_addons/cilium/install.sh` (`ipam.mode: kubernetes`, `kubeProxyReplacement: "false"` by default, `hubble.enabled: true`).

| Scenario ID | Nodes | Type | What it teaches | Shared kernel weakens learning? | Why |
|---|---:|---|---|---|---|
| `k8s/networking/clusterwide-policy-tier` | 1 | `task` | `CiliumClusterwideNetworkPolicy` tier ordering | No | Tests Cilium policy evaluation and CRD precedence; kernel sharing does not change policy semantics. |
| `k8s/networking/egress-by-domain` | 1 | `task` | DNS-aware `toFQDNs` egress policy | No | Exercises Cilium's userspace DNS proxy and FQDN-to-IP map updates; faithful in `kind`. |
| `k8s/networking/get-hostname-only` | 1 | `task` | L7 HTTP `CiliumNetworkPolicy` (`GET /hostname`) | No | Routed through Cilium's embedded Envoy proxy; behavior is identical to multi-host clusters. |
| `k8s/networking/spire-mutual-auth` | 1 | `task` | Cilium SPIRE mutual authentication (`authentication.mode: required`) | No | Runs real `spire-server`/`spire-agent` in `cilium-spire` and checks `cilium-dbg bpf auth list`; identity handshake is genuine. |
| `k8s/observability/export-hubble-flows` | 1 | `task` | Static Hubble JSON flow exporter and allowlist filters | No | Tests `cilium-config` keys (`hubble-export-file-path`, `hubble-export-allowlist`) and agent reload; unaffected by `kind`. |
| `k8s/observability/http-flows` | 1 | `task` | Enabling L7 HTTP visibility in Hubble via policy | No | Exercises Envoy L7 parser + Hubble observer pipeline; faithful in `kind`. |
| `k8s/observability/hubble-metrics` | 1 | `task` | Exposing Hubble Prometheus metrics (`dns`, `drop`, `tcp`, `httpV2`) | No | Tests agent configuration and metrics endpoint scraping; unaffected by `kind`. |
| `k8s/observability/one-of-five` | 1 | `fix` | Triage of dropped pod traffic via Hubble `DROPPED` flows | No | Teaches Hubble CLI/flow triage to locate a misconfigured policy; faithful in `kind`. |
| `k8s/security/block-node-metadata` | 1 | `task` | Blocking `169.254.169.254/32` with `NetworkPolicy` `ipBlock.except` | Slightly (mocked endpoint, not kernel) | `setup.sh` sets `policy-cidr-match-mode=pods` and mocks cloud IMDS via a `wren-metadata` pod + host `PREROUTING DNAT`. The `NetworkPolicy` lesson is accurate, but the metadata server is synthetic. |
| `k8s/networking/pod-cidr-split` | 3 | `task` | Excluding a quarantined node's `/24` PodCIDR via `ipBlock.except` | Slightly | Cross-node routing traverses veth pairs on a single Docker bridge rather than physical L3 hops, though `Node.spec.podCIDR` and Cilium IPAM enforcement behave faithfully. |
| `k8s/networking/egress-gateway` | 3 | `task` | Routing selected egress traffic via `CiliumEgressGatewayPolicy` | Yes (partially) | `setup.sh` simulates external partner IPs (`198.51.100.50`, `198.51.100.60`) on the control-plane container. Policy selection and SNAT source-IP rewriting work, but multi-NIC routing, asymmetric return paths, and external firewall behavior are approximated. |
| `k8s/networking/expose-with-ip-pool` | 3 | `task` | LB-IPAM (`CiliumLoadBalancerIPPool`) + L2 Announcements (`CiliumL2AnnouncementPolicy`) | Yes (partially) | `setup.sh` enables `kubeProxyReplacement` and L2 announcements over Docker's single bridge. Lease election and VIP allocation are real, but ARP broadcast domains, switch/NIC failover, and real LAN L2 boundaries are approximated. |
| `k8s/networking/wireguard-between-nodes` | 3 | `task` | Enabling Cilium transparent WireGuard encryption (`cilium_wg0`, `encrypt-node`) | Yes | Depends on the host kernel's WireGuard module (Cilium requires Linux kernel >= 5.10 for WireGuard; see [Cilium WireGuard docs](https://docs.cilium.io/en/stable/security/network/encryption-wireguard/)) and passes traffic over Docker bridge veths without real NIC MTU overhead (~80 bytes) or cross-host fragmentation failure modes. |

### What matters for `sevzero`'s audience

`sevzero` targets Kubestronaut (`KCNA`, `KCSA`, `CKA`, `CKAD`, `CKS`, `CKNE`), `LFCS`, SRE/DevOps interviews, and day-to-day operations (`README.md`, `AGENTS.md`). For that audience:

- **High value:** honest documentation of what `kind` and Docker approximate, plus realistic incident-replay `fix` labs that teach systematic root-cause investigation.
- **Medium value:** exporting a post-session runbook from a solved `sev review` transcript so engineers can adapt their notes for work.
- **Low near-term value:** spinning up multi-node Lima VMs just to run 3 existing Cilium `task` scenarios.

---

## 2. Critique of the 4 proposed fixes and Non-goals

| Proposed item | Verdict | Rationale |
|---|---|---|
| **Non-goals section** (`README.md`, `CLAUDE.md`) | **Agree (promote to #1)** | Highest leverage, lowest cost. Prevents scope creep from both human PRs and the weekly factory planner (`.factory/prompts/retro.md`). Add one more explicit non-goal: **no read-only inspection or diffing against users' live clusters** (even read-only kubeconfig access crosses the sandbox boundary). |
| **Fix 1: `fidelity:` field + Fidelity doc** | **Modify** | Agree on writing `docs/fidelity.md`. **Disagree** on the proposed enum (`real`, `kind-approximation`, `simulated`) and on making it mandatory across all 168 scenarios. Calling any local lab `real` overpromises (even a single-node Lima VM lacks cloud IMDS, physical NICs, and production scale), and `kind-approximation` hard-codes one runtime name into a cross-track field. Keep `fidelity` **optional** with a runtime-agnostic enum (`native`, `approximated`, `simulated`) and a required `fidelity_note` whenever a scenario is not `native`. Do not add a new column to default `sev list` output (`cmd/sev/list.go` already prints 5 columns); surface `fidelity_note` in the `sev start` brief banner and in `sev list --json`. |
| **Fix 2: Incident replay labs** | **Agree (promote to #2)** | Directly addresses the biggest real content gap (too few realistic `fix` scenarios in Cilium/networking and no postmortem-grounded multi-step failures). Keep strict adherence to the originality rule (`CONTRIBUTING.md`) and Ledger/`phoenix-*`/`wren-*` naming (`CLAUDE.md`). |
| **Fix 3: `sev runbook <id>`** | **Modify (fold into `sev review`)** | **Disagree** with adding a new top-level `sev runbook` subcommand. `sev review` (`cmd/sev/review.go`, `internal/history/postmortem.go`) already builds a session post-mortem from `~/.sevzero/history.jsonl` and `~/.sevzero/logs/<session>.log`. A separate `sev runbook <id>` command fragments the CLI and risks exporting static scenario spoilers detached from a solved session. Instead, add `sev review --export-runbook` (gated on a passed session). Also **disagree** with relying on a shell verb allowlist to "guarantee" read-only commands scraped from raw transcripts — shell pipelines, `$(...)`, redirections, and `kubectl exec` bypass naive verb checks. Read-only verification commands must come from audited scenario metadata or read-only `checks.yaml` probes, not unparsed user history. |
| **Fix 4: Multi-node Lima tier** | **Modify (defer to last / post-VM-CI)** | **Disagree** with prioritizing this behind Cilium labs. Right now, CI excludes all VM scenarios (`hack/tools/ciplan/main.go` passes `--exclude-runtime vm` to `sev validate`). Building a multi-node VM runtime before single-node VM CI exists guarantees silent regressions. Furthermore, 3 Lima VMs (`2 CPU / 2 GiB / 10 GiB` defaults in `internal/scenario/scenario.go`) exceed the 14 GB SSD of free GitHub-hosted `ubuntu-latest` runners ([GitHub Actions runner specs](https://docs.github.com/en/actions/using-github-hosted-runners/using-github-hosted-runners/about-github-hosted-runners#standard-github-hosted-runners-for-public-repositories)) and require 6+ GiB RAM locally. Challenge the CKA/CKS justification as well: while CKA/CKS exam clusters run `kubeadm` on VMs ([Linux Foundation CKA/CKS docs](https://docs.linuxfoundation.org/tc-docs/certification/tips-cka-and-ckad)), single-node Lima VMs already cover `kubeadm` upgrades (`k8s/cluster/kubeadm-control-plane-upgrade`) and host AppArmor (`k8s/security/apparmor-profile`). Defer multi-node Lima until single-node VM CI is green and etcd quorum/HA drills justify the maintenance cost. |

### What the original thinking missed

1. **The `task` vs `fix` imbalance in Cilium.** 12 of 13 Cilium scenarios are greenfield `task` exercises; only `k8s/observability/one-of-five` is a `fix` scenario. Adding 2–3 Cilium `fix` / incident-replay scenarios (one in `kind`, one in single-node Lima VM) solves the actual learning gap faster than new runtime infrastructure.
2. **The VM CI blind spot.** `hack/tools/ciplan/main.go` currently skips `runtime: vm` in CI (`--exclude-runtime vm`). Expanding VM-based scenarios without a VM validation lane (nightly or self-hosted/macOS runner) undermines `sevzero`'s verification guarantee (`README.md#verification`).
3. **Single-node Lima VM is already sufficient for host-kernel Cilium failures.** A single-node Lima VM has its own Linux kernel, `systemd`, `systemd-networkd`, and `kubeadm` control plane (`docs/vm-runtime.md`). Real host-level Cilium incidents (such as `systemd-networkd` wiping Cilium routes — see Section 4) can run on the existing single-node VM runtime without waiting for multi-node VM clustering.

---

## 3. Alignment check

Testing each item against the project goal (`README.md`), the container security baseline (`internal/policy/policy.go`), and the "never touches `~/.kube/config`" invariant (`spec/scenario-format.md`):

| Item | Goal fit | Security & sandbox risk | `~/.kube/config` risk | Mitigation |
|---|---|---|---|---|
| **Non-goals** | Exact fit | None (reduces risk) | None (reinforces invariant) | Document in `README.md` and `CLAUDE.md`; enforce in factory prompts. |
| **Fidelity doc + optional metadata** | Exact fit | None | None | Purely descriptive metadata validated by JSON Schema and `sev`. |
| **Incident replay labs** | Exact fit | Low: temptation to add `root` or `network` privileges to mimic cloud outages | None | Enforce `internal/policy/policy.go` baseline (`CapDropAll`, `NoNewPrivileges`, `NetworkNone` for Linux; no host mounts in VM). Reject any incident that requires external internet access or cloud APIs. |
| **`sev review --export-runbook`** | Fits only if strictly export-only | Medium: writing to arbitrary `--out` paths could overwrite host files; scraping transcripts could embed secrets/typos or mutating shell chains into a "read-only" block | Low, unless a future contributor adds a `--verify-cluster` flag | Write to stdout by default (or a user-passed path with no-clobber unless `--force`). Never read `~/.kube/config`, never execute exported commands, and source read-only verification commands from audited scenario metadata rather than raw shell transcripts. |
| **Multi-node Lima tier** | Conditional fit (opt-in only) | High if `socket_vmnet` is used on macOS (requires root-owned helper and `limactl sudoers`; see [Lima networking docs](https://lima-vm.io/docs/config/network/)). Medium with `user-v2`. | None (session kubeconfig stays under `~/.sevzero/`) | Require unprivileged `lima: user-v2` networking only (never `socket_vmnet` / `sudoers`), preserve `mounts: []`, `forwardAgent: false`, and `portForwards` ignore rules from `internal/runtime/vm/template.go`. |

---

## 4. Design sketch

### 4.1 Fidelity documentation and metadata

1. **Documentation (`docs/fidelity.md`):** Add a short, plain-prose guide titled "Fidelity and runtime limits" explaining what each runtime (`docker`, `kind`, `vm`) reproduces faithfully and what it approximates:
   - `docker`: real userspace processes, cgroups, and `stress-ng`/`toxiproxy`/`libfaketime`/`libfiu`, but shares the host kernel and omits `systemd`/block devices.
   - `kind`: real Kubernetes control plane, etcd, kubelet, Cilium CRDs, Envoy L7, and Hubble, but nodes share one host kernel and a single Docker bridge (no independent node kernels, physical NICs, real L2 switch boundaries, or true node reboots).
   - `vm` (Lima): dedicated Linux kernel, `systemd`, `journald`, LVM, AppArmor, and `kubeadm`, but single-host virtualized I/O and no cloud provider APIs/IMDS.
2. **Schema change (`spec/scenario.schema.json` and `internal/scenario`):** Add two optional fields (omitted by default so existing 168 scenarios require zero churn):
   - `fidelity`: optional enum with 3 runtime-agnostic values:
     - `native` (default when omitted): the runtime exercises the real subsystem taught by the scenario without material divergence from a standard Linux host or Kubernetes cluster.
     - `approximated`: the real control plane or tool runs, but host-kernel sharing, virtual bridge networking, or single-node topology changes low-level behavior (for example, MTU/fragmentation, ARP failover, or multi-NIC routing).
     - `simulated`: a key external dependency (such as cloud instance metadata `169.254.169.254` or external partner endpoints) is mocked by an in-cluster stand-in.
   - `fidelity_note`: optional string (`20–300` chars), **required by schema validation whenever `fidelity` is `approximated` or `simulated`**, explaining in one sentence what differs from a real host/cluster.
3. **CLI and `make docs` integration:**
   - `sev list`: keep the default 5-column table (`ID TYPE LEVEL TIME TITLE` in `cmd/sev/list.go`) uncluttered. Include `fidelity` and `fidelity_note` in `sev list --json` and add an optional `--fidelity <value>` filter if needed later.
   - `sev start`: when `fidelity` is `approximated` or `simulated`, print a one-line `Fidelity note: <fidelity_note>` directly below the security baseline before opening the shell.
   - `make docs` (`hack/tools/docsgen/main.go`): read optional `fidelity` in `scenarioMeta` and include a compact fidelity indicator only in `docs/scenarios.md` (linking to `docs/fidelity.md`) for non-`native` scenarios, keeping `README.md` concise.
4. **Proposed labels for all 13 existing Cilium scenarios:**
   - `native` (omit field, 8 scenarios): `clusterwide-policy-tier`, `egress-by-domain`, `get-hostname-only`, `spire-mutual-auth`, `export-hubble-flows`, `http-flows`, `hubble-metrics`, `one-of-five`.
   - `approximated` (3 scenarios):
     - `k8s/networking/wireguard-between-nodes` — *"Nodes share the host Linux kernel's WireGuard module over a Docker bridge; real NIC MTU overhead and cross-host fragmentation are not reproduced."*
     - `k8s/networking/expose-with-ip-pool` — *"L2 announcements and ARP run over a single Docker bridge rather than physical switches and separate L2 broadcast domains."*
     - `k8s/networking/pod-cidr-split` — *"Inter-node pod traffic traverses veth pairs on one shared kernel bridge rather than separate physical L3 hosts."*
   - `simulated` (2 scenarios):
     - `k8s/networking/egress-gateway` — *"External partner endpoints (`198.51.100.50/60`) are simulated on the control-plane container over a shared Docker bridge rather than external routed networks."*
     - `k8s/security/block-node-metadata` — *"Cloud instance metadata (`169.254.169.254`) is mocked by an in-cluster pod (`wren-metadata`) via host `PREROUTING DNAT`."*

### 4.2 Incident replay labs

1. **Selection criteria for source postmortems:**
   - Publicly accessible primary source (engineering blog, status postmortem, or open-source repository — no paywalls or private reports).
   - Clear, concrete Kubernetes or Linux root-cause chain (not cloud-provider-proprietary control-plane outages that cannot be reproduced locally).
   - Reproducible locally within `sevzero`'s resource limits (`README.md#prerequisites`) and deterministic under `sev validate` (no flaky race conditions).
   - Compatible with attribution and the originality rule (`CONTRIBUTING.md`): we model the *technical failure mechanism* from first principles, never copy prose, diagrams, or manifests.
2. **Keeping the originality rule and fictional universe (`CONTRIBUTING.md`, `CLAUDE.md`):**
   - Scenario `description`, manifests, namespaces, and hints use only `ledger`, `phoenix-*`, `wren-*`, and `tickd`, written in original prose with zero third-party company names.
   - Attribution lives exclusively in a structured optional `incident:` block in `scenario.yaml` (validated by `spec/scenario.schema.json`):
     ```yaml
     incident:
       source_url: https://github.com/zalando-incubator/kubernetes-on-aws/blob/dev/docs/postmortems/jan-2019-dns-outage.md
       date: "2019-01-07"
       summary: "CoreDNS OOMKill triggered by ndots:5 DNS amplification during upstream retries."
     ```
   - `sev start` does not spoil the root cause from `incident.summary`; `sev review` (after `PASS`) prints the `incident.source_url` and `incident.summary` as further reading, and `docs/scenarios.md` links the source in a dedicated column or footnote.
3. **Three verified candidate public incidents:**
   1. **Zalando — Total DNS outage in Kubernetes cluster (2019-01-07)** — *recommended first flagship (`kind`)*
      - Primary source: [Zalando `kubernetes-on-aws` postmortem (`jan-2019-dns-outage.md`)](https://github.com/zalando-incubator/kubernetes-on-aws/blob/dev/docs/postmortems/jan-2019-dns-outage.md) (public, Apache-2.0 repo).
      - Mechanism: Downstream timeout causes an uncached client (`phoenix-web`) to retry external-style lookups with default `ndots:5`, amplifying queries ~10x until memory-constrained CoreDNS pods OOMKill, cascading into cluster-wide DNS failure.
      - Why first: Reproduces deterministically in a single-node `kind` cluster with real CoreDNS OOMs, teaches `ndots`/DNS debugging and safe CoreDNS recovery, and grades cleanly with `checks.yaml` + `negative:` cases (rejecting static `/etc/hosts` hacks or killing the caller).
   2. **OpenAI — Telemetry rollout overloading Kubernetes API server and expiring DNS caches (2024-12-11)** — *recommended second flagship (`kind`)*
      - Primary source: [OpenAI Status Incident Postmortem (`ctrsv3lwd797`)](https://status.openai.com/incidents/ctrsv3lwd797) (public).
      - Mechanism: A newly rolled-out cluster-wide telemetry DaemonSet (`wren-telemetry`) hammers the Kubernetes API server with expensive unthrottled list/watch calls, starving control-plane responsiveness and stalling CoreDNS endpoint updates once cached records expire.
      - Why second: Directly mirrors a major modern production outage; teaches diagnosing API-server saturation (`kubectl` timeouts, audit/pod logs, `PriorityAndFairness` / DaemonSet rollback or node-level containment via `sev shell --node`) inside a standard `kind` cluster.
   3. **Datadog — `systemd-networkd` restart flushing Cilium-managed routes (2023-03-08)** — *recommended first VM-runtime Cilium flagship (`vm`)*
      - Primary source: [Datadog Engineering Deep Dive (`2023-03-08-incident-deep-dive-platform-level-impact`)](https://www.datadoghq.com/blog/engineering/2023-03-08-incident-deep-dive-platform-level-impact/) (public).
      - Mechanism: A `systemd-networkd` reconfiguration/restart on an Ubuntu node clears CNI-managed pod routing rules installed by Cilium, blackholing pod connectivity until routes and `systemd-networkd` configuration (`ManageForeignRoutes=no` / Cilium agent reconciliation) are restored.
      - Why third (and why it directly answers the commenter): It is a real **Cilium + host Linux kernel + `systemd`** incident that genuinely benefits from a dedicated-kernel Lima VM — and it runs on the **existing single-node Lima VM runtime** without needing multi-node VMs.

### 4.3 Runbook export (`sev review --export-runbook`)

Instead of a new top-level `sev runbook <id>` command, extend `sev review` (`cmd/sev/review.go`, `internal/history/postmortem.go`) with `--export-runbook` (defaulting to stdout; optional `--out <path>` with no-clobber unless `--force`) and gate it on a **passed** session (so it never leaks fixes before the learner solves the lab).

1. **Data sources:**
   - `scenario.yaml`: title, brief summary (symptoms), `fidelity`/`fidelity_note`, and optional `incident` link.
   - `checks.yaml` (or optional `verify_hints` in `scenario.yaml`): audited read-only verification probes.
   - `~/.sevzero/history.jsonl` + `~/.sevzero/logs/<session>.log`: timestamps, elapsed time, and commands extracted by `internal/history/postmortem.go`.
2. **Output format (Markdown):**
   - Header banner with explicit non-execution notice (exact wording below).
   - **Incident / Scenario summary:** symptoms, runtime, and any `fidelity_note`.
   - **Investigation commands you ran:** deduplicated read-only diagnostic commands filtered from the learner's session transcript.
   - **Changes you made (from your session):** mutating commands recorded during the solved session, presented as operator notes to review rather than copy-paste blindly.
   - **Read-only verification checklist:** audited read-only commands sourced from `scenario.yaml` (`verify_hints`) or read-only `checks.yaml` entries, generalized with `<namespace>`/`<workload>` placeholders where applicable.
   - **Further reading:** `incident.source_url` if present.
3. **How "read-only" is guaranteed:**
   - **Do not rely solely on a verb allowlist over raw shell transcripts.** Shell pipelines (`|`), command chaining (`&&`, `;`), redirections (`>`, `>>`), subshells (`$(...)`, backticks), and subcommands like `kubectl exec`, `kubectl cp`, `kubectl run`, or `kubectl proxy` break naive allowlists.
   - Apply a **two-layer guarantee**:
     1. The **Read-only verification checklist** section is populated *only* from scenario-authored, CI-validated read-only commands (validated by `sev validate` / static check against a strict grammar: single simple command, zero shell metacharacters `| ; & > < $( \``, allowed binary + read-only verb set such as `kubectl get|describe|logs|events|top|auth can-i`, `cilium-dbg status|bpf|encrypt status`, `hubble status|observe`, `ss`, `ip route show`, `systemctl status`, `journalctl`).
     2. The **Investigation commands you ran** section filters the session log with the same strict simple-command parser and drops anything containing shell metacharacters or unlisted verbs, placing remaining session commands under "Changes you made (review before use)".
4. **Exact export-only disclaimer wording (top of every exported Markdown file):**
   > **Notice:** `sev` generated this Markdown runbook locally from your completed sandbox session. `sev` never connects to, inspects, or runs commands against your clusters or hosts. Review every command — especially under "Changes you made" — and adapt namespaces, selectors, and runtime assumptions before running anything outside a sandbox.

### 4.4 Multi-node Lima tier (deferred)

If and when prioritized after single-node VM CI is operational:

1. **VM count and sizing:**
   - Minimum useful topology: **2 nodes** (1 control-plane + 1 worker) for cross-node Cilium datapath/WireGuard/egress testing; **3 nodes** (1 control-plane + 2 workers, or 3 control-plane for etcd quorum) for HA/quorum drills.
   - Per-node defaults in `internal/scenario/scenario.go` are `2 CPUs`, `2 GiB RAM`, `10 GiB disk`. A 3-node cluster therefore requires **6 vCPUs, 6 GiB RAM (8 GiB recommended with Cilium/Hubble), and ~30 GiB sparse disk** allocated to VMs alone — realistically a **16 GiB RAM / 8-core host minimum** (macOS Apple Silicon or Linux with KVM).
   - Expected cold startup time: **3–5 minutes** (parallel `limactl start` boot + `kubeadm init` + `kubeadm join` + Cilium install), even with cached cloud images.
2. **Reusing `internal/runtime/vm`:**
   - Extend `internal/runtime/vm/template.go` to render N named instances (`sev-<session>-cp`, `sev-<session>-w1`, ...) attached to Lima's unprivileged `user-v2` network (`networks: [{lima: user-v2}]`, which supports VM-to-VM communication without root or `socket_vmnet`; see [Lima `user-v2` networking](https://lima-vm.io/docs/config/network/)).
   - Keep existing hardening intact (`mounts: []`, `ssh.forwardAgent: false`, `portForwards` ignore rule, non-root `sev` user).
   - Export the cluster's kubeconfig into `~/.sevzero/sessions/<id>/kubeconfig` via `limactl shell` on the control-plane node; never touch `~/.kube/config`.
3. **CI feasibility on GitHub-hosted runners:**
   - Standard public `ubuntu-latest` runners provide **4 vCPUs, 16 GB RAM, and 14 GB SSD** ([GitHub-hosted runner docs](https://docs.github.com/en/actions/using-github-hosted-runners/using-github-hosted-runners/about-github-hosted-runners#standard-github-hosted-runners-for-public-repositories)).
   - **Not feasible on standard `ubuntu-latest` runners:** 14 GB SSD cannot hold 3 Ubuntu cloud images + containerd layers + Cilium images reliably, and nested virtualization (`qemu` without reliable KVM acceleration or tight CPU budgets) causes severe timeout flakes.
   - **Prerequisite:** First stand up a **single-node VM validation lane** (for example, scheduled nightly on a runner with KVM + >= 30 GB disk, or `macos-15` with Apple `vz`) to validate the existing 14 `runtime: vm` scenarios currently excluded by `hack/tools/ciplan/main.go`. Only after that lane is stable should multi-node VM scenarios be added.
4. **First 2–3 scenarios to target (if built later):**
   1. A new **etcd quorum loss / HA control-plane recovery** drill (genuinely impossible in `kind` or single-node VM; aligns with CKA/SRE goals).
   2. `k8s/networking/wireguard-between-nodes` (optional VM variant or migration — highest fidelity gain among existing Cilium labs due to independent kernels and real WireGuard MTU).
   3. `k8s/networking/egress-gateway` (multi-node routing without single-bridge artifacts).

---

## 5. Effort and recommended order

| Order | Item | Effort | Dependencies | Why this order |
|---:|---|---|---|---|
| 1 | **Non-goals (`README.md`, `CLAUDE.md`) + `docs/fidelity.md`** | **S** (0.5–1 day) | None | Immediate clarity for users and factory agents; zero schema or CLI risk. |
| 2 | **1st flagship Incident Replay lab** (Zalando CoreDNS `ndots:5` OOM in `kind`) + optional `incident:` schema field | **M** (2–4 days) | Item 1 (Non-goals) | Highest user-facing impact; proves the incident-replay pattern and validates `incident:` metadata end-to-end in existing `kind` CI. |
| 3 | **Optional `fidelity` / `fidelity_note` schema + `sev start` banner + `docsgen` support** (label the 5 non-`native` Cilium scenarios) | **S–M** (1–2 days) | Item 1 (`docs/fidelity.md`) | Small, surgical change once the fidelity vocabulary is settled; avoids touching all 168 scenarios. |
| 4 | **`sev review --export-runbook`** (with audited read-only verification probes) | **M** (2–4 days) | Item 3 (so exported runbooks include `fidelity_note` and `incident` link) | Builds cleanly on existing `cmd/sev/review.go` and `internal/history/postmortem.go` without adding a redundant top-level command. |
| 5 | **2nd & 3rd Incident Replay labs** (OpenAI API-server/DNS cascade in `kind`; Datadog `systemd-networkd`/Cilium route flush in single-node Lima VM) | **M** (3–5 days) | Items 2 & 3 | Directly closes the Cilium `fix` gap using the existing single-node VM runtime. |
| 6 | **Single-node VM CI lane -> Multi-node Lima VM tier** (opt-in) | **L** (2–3+ weeks) | Stable single-node VM CI lane | Highest engineering and CI cost for the narrowest audience; must not ship before VM CI exists. |

### How this differs from the user's proposed order

The user's proposed order put **schema/CLI fidelity labels first**, **incident replay second**, **`sev runbook` third**, and **multi-node Lima fourth**. This proposal:
- Splits **Non-goals + `docs/fidelity.md`** out first (S) so documentation ships immediately without blocking on schema work.
- Moves the **first Incident Replay lab ahead of the `fidelity:` schema plumbing** because one great real-incident lab validates what metadata is actually needed and delivers immediate learner value.
- Folds `sev runbook` into `sev review --export-runbook` and places **single-node VM CI** as a hard gate before multi-node Lima.

---

## 6. Impact on the factory

If the supported items are adopted, four factory surfaces need targeted updates (human-authored PRs, since agents cannot edit `.factory/prompts/**` or `.github/**` per `GOVERNANCE.md`):

1. **`.factory/prompts/builder.md` (Agent A — Build Mode):**
   - Add a scope check before scaffolding: reject any issue whose requirements violate the `CLAUDE.md` Non-goals (for example, connecting to a user cluster or requiring cloud APIs) by commenting instead of opening a PR.
   - Require setting `fidelity` + `fidelity_note` whenever a new scenario mocks an external endpoint (`simulated`) or relies on `kind` shared-kernel networking for kernel/L2/encryption behavior (`approximated`).
   - For incident-replay issues, require the `incident:` metadata block (`source_url`, `date`, `summary`) and remind Agent A to keep third-party company names strictly out of `description`, manifests, and namespaces.
2. **`.factory/prompts/red-team.md` (Agent B — `CLAUDE.md` audit, step 5):**
   - Add three audit checks to step 5:
     - **Non-goals compliance:** verify `setup.sh`, `checks.yaml`, `check.sh`, and `solution.sh` never reference `~/.kube/config` or external user clusters.
     - **Fidelity honesty:** flag scenarios that mock cloud/external endpoints or test kernel-level CNI features in `kind` without setting `fidelity` + `fidelity_note`.
     - **Incident originality:** for any scenario with `incident:`, verify zero copied prose/manifests and zero real-company branding outside `incident.source_url`/`summary`.
3. **`.factory/prompts/retro.md` (Agent C — Weekly Gap Planning):**
   - Instruct Weekly Gap Planning to respect the Non-goals when proposing up to 3 weekly issues, and to avoid proposing `runtime: vm` scenarios until VM CI validation is enabled.
4. **`.factory/prompts/docs.md` (Agent D — Docs sync) & `hack/tools/docsgen/main.go`:**
   - Extend `docsgen` to read optional `fidelity` and `incident` fields so `make docs` deterministically updates `docs/scenarios.md`.
   - Add `docs/fidelity.md` to Agent D's prose-audit checklist alongside `docs/*.md` when runtime capabilities change.

---

## 7. Proposed README Roadmap replacement

Plain-prose replacement for the `## Roadmap` section in `README.md`:

```markdown
## Roadmap

Focused on practical Linux and Kubernetes troubleshooting for exams, interviews, and day-to-day on-call work:

- **Real-world incident drills:** flagship `fix` scenarios modeled on public Kubernetes and Cilium postmortems, deeper Cilium troubleshooting beyond configuration tasks, and clear per-scenario fidelity notes explaining what local containers and `kind` clusters approximate.
- **Better feedback and runbooks:** exporting solved `sev review` sessions as local Markdown runbooks with read-only verification checklists, faster shared `kind` clusters for timed `sev mock` sittings, and continued migration to declarative `checks.yaml` graders.
- **Linux VM depth and CI:** automated CI validation for Linux VM scenarios, remaining LFCS host-level topics (`SELinux`, `autofs`, `libvirt`), and—once single-node VM CI is stable—an opt-in multi-node Lima VM tier for HA control-plane, etcd quorum, and multi-host networking drills.
- **Exam banks and packs:** larger KCNA and KCSA question banks (300+ each), external scenario packs (`sev init --pack`), and OpenSSF Best Practices Gold.
```

---

## 8. Open questions

1. **Incident replay naming vs attribution:** Are you comfortable showing the real public postmortem URL in `docs/scenarios.md` and post-pass `sev review` output while keeping the scenario brief and manifests 100% inside the Ledger/`phoenix-*` universe?
2. **CLI surface for runbooks:** Do you agree with `sev review --export-runbook` (gated on a passed session) instead of a separate top-level `sev runbook <id>` command?
3. **Fidelity schema scope:** Should `fidelity` be optional (defaulting to `native`, only set on the ~5–10 scenarios with meaningful approximations) or explicit on every scenario?
4. **First flagship incident:** Between Zalando's CoreDNS `ndots:5` OOM outage (`kind`) and Datadog's `systemd-networkd`/Cilium route-flush incident (single-node Lima VM), which one do you want to ship first?
5. **VM CI strategy:** Before investing in multi-node Lima VMs, are you willing to add a scheduled single-node VM validation job (for example, on GitHub-hosted `macos-15` runners with `vz` or a self-hosted KVM runner), or should VM validation remain manual-only for now?

---

## 9. Draft public reply to the commenter

> Fair point — `kind` nodes share one host kernel and a single Docker bridge, so kernel-level Cilium behavior (like WireGuard MTU overhead or real L2 ARP domains) is only an approximation compared to multi-host clusters. We are adding a clear "Fidelity and limits" guide so learners know exactly what `kind` reproduces faithfully (policies, Envoy L7, Hubble) and what it does not, and we are starting with a flagship troubleshooting lab modeled on a real public Kubernetes/Cilium postmortem. `sevzero` stays strictly local and sandboxed by design — it will never touch your real `~/.kube/config` — so we are looking at exporting solved sessions as local Markdown runbooks that you can review and adapt yourself. Thanks for the sharp feedback.

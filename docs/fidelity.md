# Fidelity and runtime limits

`sevzero` is a local-first troubleshooting simulator. Every scenario runs inside an isolated local runtime (`docker`, `kind`, or `vm`) so sessions are fast, repeatable, and never touch your host clusters or `~/.kube/config`.

Because local sandboxes trade physical hardware and multi-host infrastructure for speed and isolation, each runtime reproduces some subsystems faithfully and approximates others. This guide documents those boundaries so you know what a lab teaches directly and what you should still verify in your own staging environment.

## Runtimes at a glance

| Runtime | Typical startup | What it reproduces faithfully | What it approximates or omits |
|---|---|---|---|
| `docker` | ~5s | Real Linux userspace processes, cgroups, namespaces, `stress-ng`, `toxiproxy`, `libfaketime`, `libfiu`, file/process/permission faults in a hardened non-root container | Shares the host Linux kernel; no `systemd`/`journald`, no real block devices or LVM, no kernel module loading, `--network none` by default |
| `kind` | ~45–90s | Real Kubernetes API server, controller-manager, scheduler, etcd, kubelet, RBAC, NetworkPolicy, Gateway API, Cilium CRDs, Envoy L7 proxy, Hubble observer, Chaos Mesh CRDs | Nodes run as Docker containers sharing one host kernel and one Docker bridge; no independent node kernels, physical NICs, separate L2 switch/ARP domains, cross-host NIC MTU/fragmentation, or true node reboots |
| `vm` (Lima) | ~60–120s | Dedicated Linux kernel, `systemd`, `journald`, real sparse block devices and LVM, persistent `sysctl`, `nftables`, AppArmor LSM, and `kubeadm` control-plane upgrades | Single-host virtualized I/O (no multi-node HA quorum yet); no cloud provider APIs or real cloud instance metadata service (IMDS) |

See [docs/vm-runtime.md](vm-runtime.md) for Lima VM resource sizing and security isolation details, and [docs/chaos-engineering.md](chaos-engineering.md) for the chaos injector compatibility matrix.

## Scenario fidelity metadata

Scenarios carry an optional `fidelity` field in `scenario.yaml` (with a required `fidelity_note` whenever `fidelity` is not `native`). `sev start` prints `fidelity_note` before opening your shell, `sev list --json` exposes both fields, and [docs/scenarios.md](scenarios.md) marks non-`native` scenarios.

- **`native`** (default when omitted): the runtime exercises the real subsystem taught by the scenario without material divergence from a standard Linux host or Kubernetes cluster.
- **`approximated`**: the real control plane or tool runs, but host-kernel sharing, virtual bridge networking, or single-node topology changes low-level behavior (for example, WireGuard MTU overhead, L2 ARP failover, or multi-NIC routing).
- **`simulated`**: a key external dependency (such as cloud instance metadata `169.254.169.254` or external partner endpoints) is mocked by an in-cluster stand-in.

## What `kind` does and does not reproduce for Cilium and networking

`kind` is a strong fit for Kubernetes control-plane and policy mechanics, but its nodes share a single host kernel and a single Docker bridge. For Cilium and networking labs:

### Faithfully reproduced in `kind` (`native`)

- **`CiliumNetworkPolicy` and `CiliumClusterwideNetworkPolicy`:** policy evaluation, tier ordering, label selectors, and deny/allow precedence (`k8s/networking/clusterwide-policy-tier`).
- **L7 HTTP visibility and filtering:** Cilium's embedded Envoy proxy parses and enforces L7 HTTP rules (`k8s/networking/get-hostname-only`, `k8s/observability/http-flows`).
- **DNS-aware egress (`toFQDNs`):** Cilium's userspace DNS proxy intercepts lookups and updates FQDN-to-IP maps (`k8s/networking/egress-by-domain`).
- **SPIRE mutual authentication:** real `spire-server` and `spire-agent` workload identity handshakes verified via `cilium-dbg bpf auth list` (`k8s/networking/spire-mutual-auth`).
- **Hubble triage, flow export, and metrics:** Hubble observer flow inspection (`DROPPED` triage), static JSON flow exporters with allowlists, and Prometheus metrics endpoints (`k8s/observability/one-of-five`, `k8s/observability/export-hubble-flows`, `k8s/observability/hubble-metrics`).

### Approximated or simulated in `kind`

- **WireGuard node-to-node encryption (`approximated`):** `k8s/networking/wireguard-between-nodes` depends on the host kernel's WireGuard module (Linux >= 5.10) and routes traffic over Docker bridge veth pairs without physical NIC MTU overhead (~80 bytes) or cross-host fragmentation failure modes.
- **L2 Announcements and LB-IPAM (`approximated`):** `k8s/networking/expose-with-ip-pool` exercises real lease election and VIP allocation, but ARP announcements run over one Docker bridge rather than physical switches, NIC failover, and separate L2 broadcast domains.
- **Cross-node PodCIDR routing (`approximated`):** `k8s/networking/pod-cidr-split` exercises real `Node.spec.podCIDR` and Cilium IPAM enforcement, but inter-node traffic traverses veth pairs on one shared kernel bridge rather than separate physical L3 hosts.
- **Egress Gateway (`simulated`):** `k8s/networking/egress-gateway` exercises real `CiliumEgressGatewayPolicy` selection and SNAT source-IP rewriting, but external partner IPs (`198.51.100.50`, `198.51.100.60`) are simulated on the control-plane container rather than external routed networks with asymmetric return paths or firewalls.
- **Cloud instance metadata blocking (`simulated`):** `k8s/security/block-node-metadata` exercises real `NetworkPolicy` `ipBlock.except` enforcement, but `169.254.169.254` is mocked by an in-cluster pod (`wren-metadata`) via host `PREROUTING DNAT`.

## Applying lessons outside the sandbox

Treat a `sevzero` session as a flight simulator: use it to practice symptom correlation, tool fluency, and safe recovery order. Before running any recovery steps or policy changes against a real cluster, review them against your own kernel version, CNI configuration, NIC MTU, cloud firewall rules, and change-management process. `sev` never connects to, inspects, or modifies your clusters.

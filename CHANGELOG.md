# Changelog

All notable changes to this project will be documented in this file.

The format is based on [Keep a Changelog](https://keepachangelog.com/en/1.1.0/),
and this project adheres to [Semantic Versioning](https://semver.org/spec/v2.0.0.html).

## [Unreleased]

### Added

- Non-certification `sre` practice track (`internal/exam`: `IsTrack`, `Certifications()`, `Tracks()`, 8 weighted domains summing to 100 under `Revision: sevzero-sre-v1`) kept strictly separate from CNCF Kubestronaut and LFCS certification tables, pass-mark lines, zero-argument `sev next`, and unfiltered `sev history` weakest-domain summaries.
- CLI and schema support for `sre` across `sev exam [sre]`, `sev list --exam sre`, `sev next sre`, `sev mock sre`, `sev history --exam sre`, shell completions, `spec/scenario.schema.json`, `spec/scenario-format.md`, and `hack/tools/docsgen` (`<!-- gen:track-counts -->`).
- Tagged 46 existing hands-on `fix` scenarios across all eight `sre` domains (preserving all existing certification tags within the 6-tag limit) and added the `sre` practice-track coverage section to `docs/exam-coverage.md`.
- Blind troubleshooting mode across Docker, kind, and Lima VM runtimes (`sev start --blind [--track ...] [--domain ...] [--level ...]`, `sev reveal`, `sev mock interview --blind`, `sev mock sre --blind`):
  - Optional pager-alert `symptom` field (20-600 chars, single paragraph, no control characters) in `spec/scenario.schema.json`, `spec/scenario-format.md`, and `internal/scenario`, populated on an initial batch of 20 hands-on `fix` scenarios; blind runs only select scenarios defining `symptom` and never fall back to `description`.
  - Anonymized blind session IDs (`blind-<hex>`) and strict leak isolation across Docker container/image/hostname/labels/build output, kind cluster/kubeconfig/shell env, Lima VM instance/extra disk names, `BaseEnv` (`SEV_SCENARIO_ID` omitted on non-CTF blind runs), CLI command output, `sev history`, `sev exam` scorecards, `sev review`, warm-cluster fallbacks, and shell completions until `sev check` passes or `sev reveal` is run.
  - Blind incident replay (`replay-*`) postmortem hiding in generated `docs/scenarios.md` (`hack/tools/docsgen`) and `sev list --json`.
  - Automated blind-mode leak tests across Docker, kind, VM, CLI commands, and completions, plus a repository-wide telling-word check ensuring `symptom` text never reuses identifying words from scenario IDs or titles.
- Post-drill root-cause debrief workflow (`sev debrief [<session|scenario>]`, `internal/debrief`) and `sre` practice-track `solid` scorecard rule:
  - Strict `debrief.yaml` schema (`spec_version: 1`, `model_answer` 40-1000 chars, five required `checklist` items 20-260 chars each, `KnownFields(true)` parsing) validated across the repository in `internal/debrief/debrief_test.go`, seeded with debrief guides for the initial batch of 20 hands-on `fix` scenarios.
  - Interactive debrief runner asks all five fixed questions before displaying the model answer and prompting `[y/N]` self-grading (`>= 4/5` to pass), refuses unrevealed/unpassed blind runs and unpassed sessions, prints `incident` further reading when present, appends `debrief` events to `runs.jsonl`, and is prompted by `sev check` when a scenario with `debrief.yaml` passes.
  - Excluded `debrief.yaml` from Docker build contexts alongside `solution.sh` (enforced in unit and container-hardening tests) and marked `internal/debrief/` and `scenarios/*/*/*/debrief.yaml` inert in `internal/scenario/affected` so debrief-only edits skip cluster validation.
  - Updated `internal/scorecard` and `cmd/sev/exam.go` so `sre` (`IsTrack: true`) marks a scenario `solid` only when a single blind session passes within the time limit with zero hints or reveal before passing and records a `>= 4/5` debrief on that same session; certification exam rules remain unchanged.
- Advanced `kind` troubleshooting scenario `k8s/controllers/value-that-changes-back` (`sre/controllers`, `cka`, `ckad`, with blind `symptom`, declarative `checks.yaml`, and `debrief.yaml`): manual scaling on `phoenix-api` in namespace `ledger` reverts to 1 replica moments after being applied (bringing the catalog to 177 scenarios).
- Advanced `kind` troubleshooting scenario `k8s/controllers/namespace-that-never-leaves` (`sre/controllers`, `cka`, `ckad`, with blind `symptom`, declarative `checks.yaml`, and `debrief.yaml`): decommissioned staging tenant `ledger-staging` remains stuck in `Terminating` for hours (bringing the catalog to 178 scenarios).
- Shared standalone Prometheus (`v3.17.0`) and optional Alertmanager (`v0.35.1`) add-on (`scenarios/k8s/_addons/prometheus/`) and advanced `kind` troubleshooting scenario `k8s/observability/alert-that-never-fired` (`sre/observability`, `cka/troubleshooting`, `ckad/application-observability-and-maintenance`, with blind `symptom`, declarative `checks.yaml`, and `debrief.yaml`): customers hit sustained 503 errors on `phoenix-api` in namespace `ledger` for twenty minutes while on-call receives zero pages from `wren-pager`.
- Advanced `kind` troubleshooting scenario `k8s/workloads/canary-that-reached-everyone` (`sre/delivery`, `cka`, `ckad`, with blind `symptom`, declarative `checks.yaml`, `debrief.yaml`, and vendored `_addons/argo-rollouts` `v1.11.0`): `phoenix-api` in namespace `ledger` returns error payloads across client requests from `phoenix-web` after the latest version went live (bringing the catalog to 180 scenarios).

### Changed

- Updated `.github/workflows/auto-merge.yml` to mint a scoped GitHub App token and enqueue approved, CI-green same-repo PRs into the merge queue on review submission, on a 10-minute schedule, or via manual dispatch.

## [1.3.0] - 2026-12-20

### Added

- Local-only runbook export via `sev review --export-runbook [--out <path>]` (`internal/history/runbook.go`, `cmd/sev/review.go`): exports passed sessions as Markdown with symptoms, troubleshooting commands, and a strictly allowlisted read-only verification checklist. Enforces passed-session gating, no-clobber `--out`, refusal to write inside `~/.kube`, dynamic Markdown backtick fencing, and read-only command filtering (rejecting shell expansions, mutating flags, and `~/.kube/config` references).
- Two flagship real-incident replay `fix` scenarios:
  - `k8s/control-plane/telemetry-api-storm` (modeled on the 2024-12-11 OpenAI Kubernetes API server control-plane overload from a telemetry DaemonSet rollout) with declarative `checks.yaml` and `negative:` shortcut tests.
  - `k8s/networking/networkd-flushes-cilium-routes` (modeled on the 2023-03-08 Datadog `systemd-networkd` route-flush outage against Cilium CNI, running on the single-node Lima VM runtime `runtime: vm`).
- Two `kind`-native Cilium `fix` scenarios: `k8s/networking/cilium-l7-policy-mismatch` (L7 HTTP policy enforcement via Cilium Envoy) and `k8s/networking/cilium-fqdn-dns-blocked` (L7 DNS visibility for `toFQDNs` egress rules), bringing the catalog to 173 scenarios.
- Weekly macOS Lima VM CI validation workflow (`.github/workflows/vm-validate.yml`) on `macos-15` (Apple `vz`) with `workflow_dispatch` single-scenario targeting.

### Fixed

- Hardened `.github/workflows/auto-merge.yml` with job-scoped `concurrency` and an explicit `enqueuePullRequest` GraphQL call when a PR is already `CLEAN` on maintainer approval, preventing approved PRs from stalling outside the merge queue.
- Fixed `README.md` Markdown list rendering where leading HTML generator comments triggered GFM HTML-block parsing, and compacted the Commands table.

## [1.2.0] - 2026-12-18

### Added

- Optional `fidelity` (`native`, `approximated`, `simulated`), `fidelity_note`, and `incident` (`https://`-only `source_url`, `YYYY-MM-DD` `date`, `summary`) metadata in `spec/scenario.schema.json`, `spec/scenario-format.md`, `internal/scenario`, and `hack/tools/docsgen`.
- Fidelity and runtime limits guide (`docs/fidelity.md`), accepted design record (`docs/proposals/fidelity-and-incident-replay.md`), and fidelity labels on the five non-native Cilium scenarios (`wireguard-between-nodes`, `expose-with-ip-pool`, `pod-cidr-split`, `egress-gateway`, `block-node-metadata`).
- First flagship real-incident replay `fix` scenario: `k8s/networking/dns-retry-storm` (modeled on the 2019-01-07 Zalando CoreDNS `ndots:5` + retry amplification OOMKill outage) with 19 declarative `checks.yaml` assertions and 6 `negative:` shortcut regression tests, bringing the catalog to 169 scenarios.
- Spoiler-free CLI UX: `sev start` prints `Fidelity note:` below the security baseline for non-native scenarios (never printing `incident` details), `sev list --json` includes `fidelity`, `fidelity_note`, and `incident`, and `sev review` prints a `Further reading:` section on passed sessions.
- Zero-argument `sev next` recommendation mode across all configured exams (`cmd/sev/next.go`).
- Comment-only OSS CodeRabbit v2 configuration (`.coderabbit.yaml`) scoped to Go, spec, and CI paths.

### Fixed

- Excluded scenarios that mutate `kube-system` (such as `k8s/networking/dns-retry-storm`) from shared `sev mock --warm` cluster reuse (`internal/runtime/kind/warm.go`) so system-namespace mutations never leak across timed drills.
- Clarified Step 1 instructions in `k8s/workloads/guided-pod-debug`.

### Changed

- Aligned `README.md`, `CLAUDE.md`, `AGENTS.md`, and `.factory/prompts/{builder,red-team,retro,docs}.md` with the North-Star goal and explicit Non-goals.
- Raised `.github/scorecard-baseline.json` to `9.0`, added weighted LPT sharding and 2-shard Linux splitting in `hack/tools/ciplan`, and added `scenarios` backfill mode to `.github/workflows/factory-review.yml`.

## [1.1.0] - 2026-12-14

### Added

- Declarative Go scenario grader (`internal/grader`, optional `checks.yaml`) supporting `command`, `json_path`, `file`, and `http` assertions with `${SEV_*}` variable expansion, guided step reporting across `docker`, `kind`, and `vm` runtimes, and `negative:` shortcut regression tests enforced by `sev validate`.
- Factory v2 automation and guardrails: red-team `checks.yaml` auditing across six attack classes, CODEOWNER-gated community escape triage (`triage:go` + `escape:reported`) in `.github/workflows/factory-review.yml`, per-scenario escape-rate tracking and `grader:harden` prioritization in `.github/workflows/factory-retro.yml`, deterministic documentation generator (`hack/tools/docsgen`, `make docs`, CI `docs-drift`), and the 4th factory agent (`.github/workflows/factory-docs.yml`, `.factory/prompts/docs.md`).
- OpenSSF Scorecard and Best Practices anti-regression gates: `.github/scorecard-baseline.json`, `hack/tools/scorecardgate`, and `.github/workflows/scorecard-gate.yml`; pre-merge workflow security checks (`hack/tools/workflowcheck` and checksum-pinned `zizmor v1.33.1` in `.github/workflows/ci.yml`); and `docs/openssf-evidence.md` verified by `hack/tools/evidencecheck` in CI.
- Two Chaos Mesh Phase 2 scenarios: `k8s/dns/chaos-dns-error` (`DNSChaos` + `chaos-dns-server`) and `k8s/networking/chaos-http-abort` (`HTTPChaos` + `PodHttpChaos`).
- Four host-level LFCS Linux VM scenarios (`runtime: vm`): `linux/storage/configure-nfs-mount`, `linux/logging/persistent-journald-storage`, `linux/scheduling/fix-cron-and-at-jobs`, and `linux/users/manage-local-users-and-sudoers`.
- CKS CIS Kubernetes Benchmark (`cis-1.10`) remediation scenario `k8s/security/cis-kubebench-remediation` using digest-pinned multi-arch `aquasec/kube-bench:v0.10.4`.
- Three beginner `type: guided` onboarding walkthroughs (`k8s/workloads/guided-pod-debug`, `k8s/rbac/guided-rbac-audit`, `linux/network/guided-port-triage`), bringing the catalog to 168 scenarios across 30 topics.
- Expanded `quizzes/kcna.yaml` and `quizzes/kcsa.yaml` from 180 to 200 questions each (400 total quiz questions).

### Security

- Confined file operations in `hack/tools/` (`factoryguard`, `renderformula`, `scaffold`) with `os.OpenRoot` to eliminate Snyk Code `CWE-23` path-traversal warnings, and added `.snyk` excluding intentional lab manifests under `scenarios/**`.
- Hardened scenario graders against red-team escapes in `linux/users/manage-local-users-and-sudoers`, `k8s/probes/broken-liveness-loop`, `k8s/security/build-hardened-pod`, `linux/files/fix-broken-symlinks`, and the six PR #122 `negative:` regression scenarios.
- Expanded `hack/tools/factoryguard`, factory prompts, and `docs/factory.md` to protect `.github/scorecard-baseline.json`, `docs/openssf-evidence.md`, `SECURITY.md`, and `GOVERNANCE.md` across all agent roles.

### Changed

- Migrated the repository, Go module (`github.com/runbook-cloud/sevzero`), GHCR OCI package (`ghcr.io/runbook-cloud/sevzero`), Homebrew tap (`runbook-cloud/homebrew-tap`), and Scorecard references to the `runbook-cloud` organization, and enabled GitHub Merge Queue (`merge_group` in `.github/workflows/ci.yml` and `hack/tools/ciplan`).
- Migrated 24 scenarios from `check.sh` to declarative Go-evaluated `checks.yaml`.
- Ported CI matrix planner, factory file-boundary guard, factory label sync, Homebrew formula renderer, and scenario scaffolders from Bash to unit-tested Go tools under `hack/tools/` (`ciplan`, `factoryguard`, `factorylabels`, `renderformula`, `scaffold`) and documented the Go-first policy in `AGENTS.md` and `CLAUDE.md`.
- Reduced CI duration via surgical `internal/scenario/affected` inert rules (enforced by a `go list` import test), `offline-checks` `jp` binary caching, shared `bin/sev` artifacts across `validate` shards, single-container `hadolint`, and grouped `codeql-action` updates in `.github/dependabot.yml`.

## [1.0.0] - 2026-12-12

### Added

- Progress-based scenario recommender (`sev next <exam> [--start] [--short] [--level <lvl>] [--json]`) that picks the highest-impact next scenario or quiz domain from your weakest weighted exam domain.
- Full Linux VM runtime (`internal/runtime/vm`, [docs/vm-runtime.md](docs/vm-runtime.md)) powered by Lima (`limactl`, Apple `vz` on macOS / `qemu` on Linux) with SHA-512 pinned Debian 13 cloud images, `mounts: []`, disabled SSH agent and host port forwarding, raw extra block disks, `runtime: vm` and `vm:` schema support (`spec/scenario.schema.json`), `sev doctor` `limactl` detection, and `sev validate --runtime` / `--exclude-runtime` filtering.
- Ten VM-runtime scenarios covering host-kernel, init-system, and storage competencies (closing all remaining open items across all six Kubestronaut exams and achieving 2+ scenarios per competency across CKA, CKAD, CKS, CKNE, and LFCS):
  - `linux/systemd/failed-service-unit`, `linux/scheduling/build-systemd-timer`
  - `linux/storage/extend-lvm-volume`, `linux/storage/configure-swap-volume`
  - `linux/kernel/persistent-sysctl-tuning`, `linux/kernel/fix-sysctl-override`
  - `linux/network/nftables-service-firewall`, `linux/network/harden-sshd-config`
  - `k8s/security/apparmor-profile`, `k8s/upgrades/kubeadm-control-plane-upgrade`
- Eleven additional two-direction Kubernetes and Linux scenarios (`k8s/resources/build-an-autoscaler`, `k8s/dns/partner-host-in-coredns`, `k8s/networking/broken-ingress-route`, `k8s/workloads/fix-container-entrypoint`, `k8s/workloads/diagnose-crash-logs`, `k8s/security/fix-restricted-pod`, `k8s/dns/build-custom-dns-pod`, `k8s/networking/build-readiness-gate`, `k8s/networking/fix-kube-proxy-cidr`, `k8s/networking/fix-node-route-drop`, `linux/files/fix-broken-symlinks`), bringing the catalog to 158 scenarios across 28 topics (70/70 competency rows at 2+ scenarios).
- LFCS Git workflow scenario `linux/files/git-hotfix-release` (branch merge, conflict resolution, annotated tag, and push to a bare remote), bringing the catalog to 141 scenarios across 27 topics.
- Signed multi-arch OCI container package publishing (`packaging/oci/Dockerfile`, `ghcr.io/thiha-min-thant/sevzero`) with keyless Sigstore `cosign` signing and SLSA build provenance in `.github/workflows/release.yml`.

### Fixed

- Retry the initial `wren-probe` ClusterIP check in `k8s/networking/expose-with-ip-pool/setup.sh` while Cilium syncs the new EndpointSlice into its eBPF service map.

## [0.4.1] - 2026-12-11

### Security

- Bump Go minimum and toolchain version from `1.27.4` to `1.27.5` (`go.mod`, `hack/*/go.mod`, `README.md`) to address stdlib vulnerabilities `GO-2026-7052`, `GO-2026-7051`, `GO-2026-7049`, and `GO-2026-7038`.
- Sign release tags (`git tag -s`) with SSH signing keys in addition to keyless Sigstore `cosign` and SLSA build provenance.

### Added

- `SECURITY.md` assurance case (`#assurance-case`), vulnerability response process, reporter credit policy, and security review scope.
- `GOVERNANCE.md`, `CODE_OF_CONDUCT.md` (Contributor Covenant v2.1), `docs/architecture.md`, and standard `GOFLAGS`, `LDFLAGS`, `PREFIX`, and `DESTDIR` support in `Makefile`.

## [0.4.0] - 2026-12-11

### Added

- Three new LFCS Linux scenarios: `linux/permissions/read-only-exports` (ACLs), `linux/process/batch-at-full-priority` (`nice`/`ulimit` wrapper with `stress-ng`), and `linux/io/slowest-endpoints-report` (plain and `.gz` rotated logs top-5 report) — bringing the catalog to 136 scenarios across 26 topics.
- Two beginner `guided` walkthroughs: `linux/files/guided-disk-triage` (runaway spool file triage and service recovery) and `k8s/networking/guided-service-triage` (Service selector mismatch, endpoints inspection, and live traffic verification).
- Linux Foundation Certified System Administrator (`lfcs`) exam in `internal/exam` with all 5 weighted domains (`operations-deployment` 25%, `networking` 25%, `storage` 20%, `essential-commands` 20%, `users-and-groups` 10%), full CLI support (`sev exam lfcs`, `sev list --exam lfcs`, `sev mock lfcs`), and `lfcs/*` tags across 19 existing Docker-compatible Linux scenarios.
- Two new non-root Linux `task` scenarios for LFCS: `linux/files/build-log-archive` and `linux/files/build-config-links`.
- Mixed Linux and Kubernetes timed interview drills (`sev mock interview [--minutes N] [--short] [--warm]`) with a 60-minute default clock, balanced track selection across distinct failure domains, and full `sev mock next`, `sev mock --end`, and `sev history` integration.
- Post-mortem summary header in `sev review` showing session outcome (`PASSED`, `FAILED`, or `IN PROGRESS`), elapsed time vs limit, hints used, approximate command count, and top diagnostic/fix commands observed in the transcript (omitted when `--raw` is set).
- Fresh-install smoke test (`hack/smoke/fresh-install.sh`) that resolves the latest release tag (or `SEV_VERSION`), verifies its SHA-256 checksum, and runs the `sev init`, `sev doctor`, `sev list`, Linux (`runaway-logger`), and Kubernetes (`k8s/config/missing-key`) loop in an isolated `SEV_HOME`.
- Terminal demo GIF and `make demo` target for recording the `sev` workflow.
- Issue template for community-reported grader escapes (`.github/ISSUE_TEMPLATE/shortcut_passed.yml`, labelled `scenario` and `escape:reported` for maintainer triage to `factory:escape`), GitHub Discussions contact link in `.github/ISSUE_TEMPLATE/config.yml`, and `escape-issues.json` snapshot in the `factory-retro` workflow.
- Formal `## Coding standards` and `## Testing policy` sections in `CONTRIBUTING.md`, pinned `golangci-lint` v2.15.0 (`.golangci.yml`), `make coverage` (`>= 80.0%` statement coverage gate in CI), and Go unit test suites raising statement coverage to 88.3%.

### Changed

- Added an independent-project disclaimer to `README.md` and `docs/exam-coverage.md` clarifying that `sevzero` is not affiliated with or endorsed by the CNCF or the Linux Foundation.
- Ported all 49 offline `check.sh` regression suites (`hack/offline-checks/`) and `hack/quiz/` from Python to parallel Go tests (`t.Parallel()`), making the repository pure Go and Bash.
- Removed checked-in `packaging/homebrew/sev.rb` from the main repository (keeping `hack/render-homebrew-formula.sh` to render directly into a dedicated Homebrew tap).

## [0.3.0] - 2026-12-08

### Added

- `guided` scenario type (`spec/scenario.schema.json`, `internal/scenario`, `sev start`, `sev check`) with structured `steps` checkpoints, live `[x]`/`[ ]` progress output, and next-step prompts.
- Two flagship guided walkthroughs: `linux/process/guided-first-triage` and `k8s/workloads/guided-first-deployment`.
- Four two-direction Kubestronaut exam scenarios: `k8s/probes/broken-liveness-loop` (`fix`), `k8s/resources/build-limit-range` (`task`), `k8s/security/build-hardened-pod` (`task`), and `k8s/rbac/build-least-privilege-role` (`task`) — bringing the catalog to 129 scenarios.

## [0.2.1] - 2026-12-08

### Security

- Sign all release archives and `checksums.txt` with keyless Sigstore `cosign` (`*.sigstore.json`) and attach SLSA provenance (`*.intoto.jsonl`) directly to GitHub Releases.

## [0.2.0] - 2026-12-08

### Added

- Warm shared-cluster mock sittings (`sev mock <exam> --warm`), reusing a single kind cluster across compatible single-node scenarios with namespace cleanup between tasks and automatic isolated fallback for custom-cluster or Linux scenarios.
- Study analytics (`sev history [--exam] [--failed] [--limit] [--json]`) summarizing recent runs, clean pass rate, average solve time, and weakest exam domains.
- Shell transcript review (`sev review [<session|scenario>] [--tail] [--raw]`) with ANSI/control-sequence stripping by default.
- Zero-friction setup (`sev init [--dir] [--ref] [--repo]`) and automatic `~/.sevzero/repo` discovery for scenarios and quizzes from any working directory.
- Homebrew formula (`packaging/homebrew/sev.rb`) and release renderer (`hack/render-homebrew-formula.sh`).

## [0.1.0] - 2026-12-08

### Added

- `sev` CLI for running local Linux (Docker) and Kubernetes (kind) chaos engineering and incident-response labs, with hardened Linux container defaults (`internal/policy`), per-session kubeconfigs, transcripts, progressive hints, and reviewer-grade grading (`check.sh`).
- 123 original scenarios across Linux and Kubernetes tracks (`fix`, `task`, and `ctf` formats), including real chaos-tool faults (`stress-ng`, `toxiproxy`, `libfaketime`, `libfiu`, Chaos Mesh, `chaoskube`) and shared cluster add-ons (Gateway API, Cilium).
- 360 original multiple-choice quiz questions across KCNA and KCSA banks (`sev quiz`).
- Curriculum mapping and practice readiness tracking (`sev exam`) for all 6 Kubestronaut exams (KCNA, KCSA, CKA, CKAD, CKS, CKNE).
- Timed mock exam sittings (`sev mock`), including `--short` playlists and `sev mock next` progression.
- Node-level Kubernetes troubleshooting via `sev shell --node <node>` (restricted to the active session's kind nodes).
- Local environment diagnostics via `sev doctor` (Docker, kind, kubectl, and platform checks).
- Offline `check.sh` test harness (`hack/offline-checks/run.sh`) and affected-only CI validation (`sev validate --since`).
- Release workflow with cross-platform archives (`darwin`/`linux`, `amd64`/`arm64`), SHA-256 checksums, and SLSA build provenance attestation.

[Unreleased]: https://github.com/runbook-cloud/sevzero/compare/v1.3.0...HEAD
[1.3.0]: https://github.com/runbook-cloud/sevzero/compare/v1.2.0...v1.3.0
[1.2.0]: https://github.com/runbook-cloud/sevzero/compare/v1.1.0...v1.2.0
[1.1.0]: https://github.com/runbook-cloud/sevzero/compare/v1.0.0...v1.1.0
[1.0.0]: https://github.com/runbook-cloud/sevzero/compare/v0.4.1...v1.0.0
[0.4.1]: https://github.com/runbook-cloud/sevzero/compare/v0.4.0...v0.4.1
[0.4.0]: https://github.com/runbook-cloud/sevzero/compare/v0.3.0...v0.4.0
[0.3.0]: https://github.com/runbook-cloud/sevzero/compare/v0.2.1...v0.3.0
[0.2.1]: https://github.com/runbook-cloud/sevzero/compare/v0.2.0...v0.2.1
[0.2.0]: https://github.com/runbook-cloud/sevzero/compare/v0.1.0...v0.2.0
[0.1.0]: https://github.com/runbook-cloud/sevzero/releases/tag/v0.1.0

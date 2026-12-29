# sevzero

[![CI](https://github.com/runbook-cloud/sevzero/actions/workflows/ci.yml/badge.svg)](https://github.com/runbook-cloud/sevzero/actions/workflows/ci.yml)
[![OpenSSF Scorecard](https://api.scorecard.dev/projects/github.com/runbook-cloud/sevzero/badge)](https://scorecard.dev/viewer/?uri=github.com/runbook-cloud/sevzero)
[![OpenSSF Best Practices](https://www.bestpractices.dev/projects/17684/badge)](https://www.bestpractices.dev/projects/17684)
[![Release](https://img.shields.io/github/v/release/runbook-cloud/sevzero?include_prereleases)](https://github.com/runbook-cloud/sevzero/releases)
[![License: Apache-2.0](https://img.shields.io/badge/License-Apache--2.0-blue.svg)](LICENSE)
[![Go 1.27.5+](https://img.shields.io/badge/Go-1.27.5+-00ADD8.svg)](go.mod)

A local-first flight simulator for Linux and Kubernetes troubleshooting — real chaos injection, behavior-based grading, and timed drills in your own terminal, built for on-call speed, SRE/DevOps interviews, and Kubestronaut/LFCS prep ([runbooks.cloud](https://runbooks.cloud)). Scenarios run real chaos tools (`stress-ng`, `toxiproxy`, `libfaketime`, `libfiu`, Chaos Mesh, chaoskube) and build tasks in hardened Docker containers, throwaway [kind](https://kind.sigs.k8s.io/) clusters, or disposable Lima Linux VMs. Each session provides a shell, a timer, and a behavior-based grader, and never touches `~/.kube/config`.

![sevzero demo](docs/assets/demo.gif)

- **Catalog:** <!-- gen:scenario-counts -->**178 scenarios** across 31 topics (`76` `fix`, `90` `task`, `5` `ctf`, `7` `guided`)<!-- /gen --> — see [docs/scenarios.md](docs/scenarios.md)
- **Quizzes:** <!-- gen:quiz-counts -->**400 multiple-choice questions** (`200` KCNA, `200` KCSA)<!-- /gen -->
- **Exams:** **All 6 Kubestronaut exams + LFCS** mapped with domain scorecards and timed mock sittings, plus an original **`sre` practice track** for on-call and interview troubleshooting

`sevzero` is an independent project and is not affiliated with or endorsed by the CNCF or the Linux Foundation; Kubestronaut, KCNA, KCSA, CKA, CKAD, CKS, CKNE, and LFCS are trademarks of the Linux Foundation.

## Quick start

Requires **Docker** (with BuildKit); **Go 1.27.5+** is only needed when building from source or using `go install`. Kubernetes scenarios also need **[kind](https://kind.sigs.k8s.io/) 0.33+** and **`kubectl` 1.36+** ([Prerequisites](#prerequisites)).

```bash
git clone https://github.com/runbook-cloud/sevzero.git
cd sevzero
make build        # -> ./bin/sev
```

Or install via Homebrew (`brew install runbook-cloud/tap/sev`), pull the signed container image (`ghcr.io/runbook-cloud/sevzero`), download a prebuilt binary from [GitHub Releases](https://github.com/runbook-cloud/sevzero/releases), or run `go install github.com/runbook-cloud/sevzero/cmd/sev@latest`. After installing the binary, run `sev init` once to clone the scenarios and quiz banks into `~/.sevzero/repo` (auto-discovered from any directory), then run `sev doctor` to check local prerequisites.

Start a scenario or exam workflow:

```bash
./bin/sev start runaway-logger   # Linux lab (~5s, Docker only)
./bin/sev start missing-key      # Kubernetes lab (~1 min kind cluster)
./bin/sev exam                   # all 6 Kubestronaut exams + LFCS readiness
./bin/sev list --exam cka        # hands-on scenarios (cka, ckad, cks, ckne, lfcs, sre)
./bin/sev quiz kcna              # multiple-choice drill (kcna, kcsa)
./bin/sev mock cks               # timed exam sitting
```

Every scenario uses the same loop (`start`, work in the shell, `check`, `stop`):

```text
$ ./bin/sev start runaway-logger
sev@runaway-logger:~$ lsof /var/log/wren/agent.log
sev@runaway-logger:~$ ps -ef --forest
sev@runaway-logger:~$ kill 3020 3061
sev@runaway-logger:~$ exit
$ ./bin/sev check
PASS: the agent is gone, the log is intact and no longer growing
PASSED  elapsed 4m12s of 20m, hints used 0.
$ ./bin/sev stop
```

Use `./bin/sev hint` for progressive hints or `./bin/sev shell` to re-attach.

## Kubestronaut and LFCS exams

Scenarios and question banks map to all six CNCF Kubestronaut exams, including CKNE (required from 15 February 2027), plus the Linux Foundation Certified System Administrator (LFCS) exam across hardened Docker containers and Lima Linux VMs:

<!-- gen:exam-counts -->
| Exam | Format | Time | Scenarios | Questions | Domains | Name |
|---|---|---|---:|---:|---|---|
| `kcna` | multiple-choice | 90m | 0 | 200 | 4/4 | Kubernetes and Cloud Native Associate |
| `kcsa` | multiple-choice | 90m | 0 | 200 | 6/6 | Kubernetes and Cloud Native Security Associate |
| `cka` | hands-on | 120m | 88 | 0 | 5/5 | Certified Kubernetes Administrator |
| `ckad` | hands-on | 120m | 55 | 0 | 5/5 | Certified Kubernetes Application Developer |
| `cks` | hands-on | 120m | 39 | 0 | 6/6 | Certified Kubernetes Security Specialist |
| `ckne` | hands-on | 120m | 55 | 0 | 5/5 | Certified Kubernetes Network Engineer |
| `lfcs` | hands-on | 120m | 41 | 0 | 5/5 | Linux Foundation Certified System Administrator |
<!-- /gen -->

- `sev exam <exam>` shows domain weights and progress; `sev exam sre` shows the non-certification SRE practice track separately from Kubestronaut and LFCS certifications.
- `sev mock <exam>` draws a domain-weighted sitting (60 questions for `kcna`/`kcsa`; a playlist filling 90% of the clock for hands-on exams and the `sre` practice track). Pass `--short` to prefer `<= 15m` scenarios while preserving domain weights, `--warm` to reuse a single warm `kind` cluster across compatible scenarios, and use `sev mock next` to advance; cluster and scenario startup time is credited back to the mock clock.
- Readiness and mock scores measure practice on this repository's material, not an exam or interview prediction. See [docs/exam-coverage.md](docs/exam-coverage.md) for the competency map, `sre` practice track coverage, and VM-only topics.

## Commands

| Command | Description |
|---|---|
| `sev list` | List scenarios and active sessions (`--json`, `--exam <exam\|track>`). |
| `sev start <scenario>` | Build or break the environment and open a shell (`--no-shell`, `--yes`). |
| `sev shell` | Re-attach to the session, or attach to a kind node with `--node <node>` (`worker`, `control-plane3`). |
| `sev check` | Grade a fix, build task, or CTF flag (`--flag sev{...}`). |
| `sev hint` | Reveal the next hint (recorded in run history; `--all` shows all hints). |
| `sev stop` | Tear down the container, kind cluster, or VM (`--all` stops every session). |
| `sev exam [<exam\|track>]` | Show Kubestronaut exams, LFCS, and practice tracks (`sre`), or one domain scorecard. |
| `sev next [<exam\|track>]` | Recommend the highest-impact next scenario or quiz domain (`--start`, `--short`, `--level <lvl>`, `--json`). With no argument, picks the lowest-readiness hands-on certification exam; pass `sre` explicitly for the SRE track. |
| `sev quiz <exam>` | Practice multiple-choice questions with explanations and doc links (`--count N`, `--all`, `--domain <slug>`). |
| `sev mock [<exam\|sre\|interview>]` | Start or inspect a timed exam sitting, SRE practice sitting, or 60m mixed interview drill (`--role sre\|platform\|devops` for a focused 45m interview drill, `--minutes N`, `--questions N`, `--short`, `--warm`, `--end`). |
| `sev mock next` | Stop a passed mock session and start the next unpassed scenario (`--stop-previous`, `--no-shell`). |
| `sev history` | Show recent runs, pass rate, average solve time, and weakest exam domains (`--exam <exam\|track>`, `--failed`, `--limit N`, `--json`). |
| `sev review [<id>]` | Review a session's post-mortem summary (including a triage scorecard: inspect/mutate balance, check attempts, blind repeats) and transcript (`--tail N`, `--raw`), or export a local Markdown runbook from a passed session (`--export-runbook`, `--out <path>`, `--force`). |
| `sev init` | Clone or update scenarios and quizzes into `~/.sevzero/repo` (`--dir <path>`, `--ref <tag\|branch>`). |
| `sev validate <target>` | Verify start -> fail -> solution -> pass -> stop (`<scenario>`, `--all`, `--since <rev>`, `--list`). |
| `sev doctor` | Check local prerequisites (scenarios, quizzes, Docker, kind, kubectl, host tools). |
| `sev version` | Print the `sev` version and Go runtime info. |

Scenarios accept a full ID (`k8s/config/missing-key`), `topic/name`, or an unambiguous short name (`missing-key`). Use `--session` when running multiple sessions. State and logs live in `~/.sevzero` (override with `--home` or `SEV_HOME`).

## Prerequisites

| Resource | Linux scenarios | Kubernetes scenarios |
|---|---|---|
| CPU | 1 core (2 recommended) | 2 cores to Docker (4 recommended) |
| Memory | 512 MiB cap, 2 GiB to Docker | 4 GiB to Docker (8 GiB recommended) |
| Disk | ~150 MiB per image | ~6 GiB (kind, Cilium, Gateway API, Chaos Mesh) |
| Arch | `amd64` or `arm64` | `amd64` or `arm64` |

- **OS:** macOS or Linux (Windows via WSL 2); `script(1)` records shell transcripts. On macOS, allocate Docker Desktop VM resources or run `colima start --cpu 4 --memory 8`.
- **Core tools:** Go 1.27.5+ and Docker with BuildKit (Docker Desktop, Colima with `docker-buildx`, or Docker Engine 23+); respects your active `docker context`. Images are multi-arch and digest-pinned.
- **Kubernetes tools:** `kind` 0.33+, `kubectl` 1.36+, and `bash` 3.2+ (`jq` is not needed). Seven TLS scenarios also use host `openssl`, and `k8s/workloads/install-with-helm` uses `helm` on `PATH` (see [docs/scenarios.md#extra-host-tools](docs/scenarios.md#extra-host-tools)).
- **Linux VM scenarios (`runtime: vm`):** [Lima](https://lima-vm.io/) (`limactl` 2.0+) for host-level `systemd`, LVM, NFSv4, `nftables`, AppArmor, and `kubeadm` labs (see [docs/vm-runtime.md](docs/vm-runtime.md)).
- **Linting:** `make lint` falls back to pinned Docker images for `shellcheck`, `hadolint`, and schema validation.

## Security model

Linux scenario containers run as non-root with all capabilities dropped, `no-new-privileges`, 1 CPU, 512 MiB memory (no swap), 256 PIDs, `--network none`, and no host mounts or Docker socket. Extra privileges (`network`, `root`) must be declared in `scenario.yaml` and confirmed before starting. Reference solutions stream over stdin and are never copied into the environment. See [SECURITY.md](SECURITY.md).

## Non-goals

- **No access to your real clusters or hosts:** `sevzero` never runs chaos, grading checks, or even read-only inspection against user clusters, and never reads or modifies `~/.kube/config`. Every session runs inside a disposable local sandbox.
- **Not a production chaos platform:** `sevzero` is a local training simulator, not a replacement for running Chaos Mesh, Litmus, or platform resilience tests in staging or production.
- **No perfect kernel or hardware fidelity in containers or `kind`:** Docker containers and `kind` nodes share one host Linux kernel and a single Docker bridge, so low-level kernel, NIC, and L2 behaviors are approximated. See [docs/fidelity.md](docs/fidelity.md) for exact boundaries.
- **Not an official exam simulator or score predictor:** readiness and mock scores across certification exams and practice tracks measure practice on this repository's material only and do not predict certification exam or interview results.

## Verification

Every pull request and push to `main` is verified in [GitHub Actions](https://github.com/runbook-cloud/sevzero/actions/workflows/ci.yml):

- **End-to-end scenarios:** `sev validate` runs affected scenarios (or all scenarios when shared code changes) through `start -> check fails -> solution -> check passes -> stop` plus permanent `negative:` shortcut regression tests across Linux containers and live kind clusters.
- **Offline grader suites:** 49 `check.sh` regression suites under `hack/offline-checks/` test edge cases and anti-cheat paths.
- **Go tests and security:** `go vet`, `go test -race` (`>= 80%` statement coverage, including live Docker daemon sandbox verification), `govulncheck`, and CodeQL.
- **Static analysis and supply chain:** `shellcheck`, `hadolint`, `actionlint`, `zizmor`, JSON schema validation, deterministic docs drift checks (`make docs-check`), reproducible Cilium add-on rendering, and weekly [OpenSSF Scorecard](https://scorecard.dev/viewer/?uri=github.com/runbook-cloud/sevzero) checks.

## Documentation

- [docs/architecture.md](docs/architecture.md) — system architecture, execution flow, and release milestones
- [docs/scenarios.md](docs/scenarios.md) — full scenario catalog and shared Kubernetes add-ons
- [docs/exam-coverage.md](docs/exam-coverage.md) — Kubestronaut and LFCS curriculum mapping and runtime boundaries
- [docs/chaos-engineering.md](docs/chaos-engineering.md) — chaos injector architecture and sandbox compatibility
- [docs/fidelity.md](docs/fidelity.md) — runtime fidelity boundaries for Docker, kind, and Linux VMs
- [docs/vm-runtime.md](docs/vm-runtime.md) — Lima Linux VM runtime setup and host-level scenarios
- [spec/scenario-format.md](spec/scenario-format.md) — scenario directory contract, types, and scripts
- [CONTRIBUTING.md](CONTRIBUTING.md) — originality rule, coding standards, testing policy, and scenario skills
- [GOVERNANCE.md](GOVERNANCE.md) & [CODE_OF_CONDUCT.md](CODE_OF_CONDUCT.md) — project governance, roles, and community standards

## Roadmap

Focused on practical Linux and Kubernetes troubleshooting for exams, interviews, and day-to-day on-call work:

- **SRE and interview drills:** expand the eight-domain `sre` practice track with additional repair and incident-replay scenarios, add blind-mode troubleshooting (`--blind`) and post-pass structured debriefs (`sev debrief`), add `sev incident` response and handover drills, and add `sev explain` concept and command recall drills with spaced repetition.
- **Declarative graders:** continue migrating legacy `check.sh` labs to declarative `checks.yaml` graders with `negative:` shortcut regression coverage.
- **Multi-node Linux VM tier:** once the weekly `macos-15` Lima VM CI lane (`vm-validate.yml`) has proven stable, add an opt-in multi-node Lima VM cluster tier for HA control-plane, etcd quorum, and multi-host CNI networking drills, plus remaining LFCS host topics (`SELinux`, `autofs`, `libvirt`).
- **Exam banks and packs:** larger KCNA and KCSA question banks (300+ each), external scenario packs (`sev init --pack`), and OpenSSF Best Practices Gold.

## Feedback

- **Questions and ideas:** start a thread in [GitHub Discussions](https://github.com/runbook-cloud/sevzero/discussions).
- **Try to break a check:** if a shortcut or cheat passes `sev check`, report it with [A shortcut passed the check](https://github.com/runbook-cloud/sevzero/issues/new?template=shortcut_passed.yml).
- **Bug or flaky scenario:** [open a bug report](https://github.com/runbook-cloud/sevzero/issues/new?template=bug_report.yml).
- **New scenario:** [propose a scenario](https://github.com/runbook-cloud/sevzero/issues/new?template=new_scenario.yml).
- **Security vulnerability:** report privately via [GitHub Security Advisories](https://github.com/runbook-cloud/sevzero/security/advisories/new) — see [SECURITY.md](SECURITY.md).

## License

Apache-2.0. See [LICENSE](LICENSE).

# AGENTS.md

Project-level guidance for AI agents working in `sevzero`. See `CLAUDE.md` for full architecture, layout, and scenario authoring invariants.

## North-Star goal

A local-first flight simulator for Linux and Kubernetes troubleshooting — real chaos injection, behavior-based grading, and timed drills in your own terminal, built for on-call speed, SRE/DevOps interviews, and Kubestronaut/LFCS prep.

## Non-goals

- **No access to users' real clusters or hosts:** never run chaos, checks, or read-only inspection against a user's live clusters, and never touch `~/.kube/config`.
- **Not a production chaos replacement:** `sevzero` is a local practice simulator, not a staging or production chaos platform.
- **No perfect kernel or hardware fidelity in `kind`/Docker:** shared host kernels and single-bridge networking approximate low-level behavior; document boundaries in `docs/fidelity.md` and scenario `fidelity` / `fidelity_note` metadata.
- **Not an official exam simulator or score predictor:** readiness and mock scores across certification exams and practice tracks measure practice on this repository's material only.

## Four core pillars of `sevzero`

1. **Hands-on Linux & Kubernetes troubleshooting** — real chaos tools (`stress-ng`, `toxiproxy`, `libfaketime`, `libfiu`, Chaos Mesh, `chaoskube`) and realistic `fix`, `task`, `ctf`, and `guided` scenarios graded by behavior.
2. **CNCF Kubestronaut exams** — full curriculum mapping, quizzes, and timed mocks across all six certifications (`KCNA`, `KCSA`, `CKA`, `CKAD`, `CKS`, `CKNE`).
3. **Linux Foundation LFCS** — LFCS exam registry and Linux scenarios (Docker-compatible domains first; `systemd`, LVM, and kernel topics via the `v1.0.0` Linux VM runtime).
4. **SRE / DevOps / Platform interview prep** — the non-certification `sre` practice track, timed mixed drills (`sev mock`), run analytics (`sev history`), and `sev review` shell transcript post-mortems, with planned blind-mode troubleshooting, post-pass debriefs, `sev incident` response workflows, and `sev explain` recall drills.

## Key boundaries

- Never push directly to `main`; always use draft PRs and wait for green CI before merging.
- Go is the primary language for all CLI, runtime, CI, tooling, and test code; use Bash only where shell is the best fit (guest-side `setup.sh`, `solution.sh`, thin CLI wrappers, and OS/CLI-heavy scenario checks).
- Keep public repository docs (`README.md`, `CHANGELOG.md`, `docs/*.md`) in plain, direct engineering prose with no emoji or AI filler.
- Readiness and mock scores measure practice on this repository's material only — never exam score predictions.

## Scenario anti-cheat guardrails (mandatory before pushing)

Every new or edited `checks.yaml` must satisfy these invariants before opening or updating a PR:

- **Kubernetes workload integrity:** Never inspect only `containers[0]`. Compare `containers[*].name`, `containers[*].image`, `command`/`args`, pod `securityContext`, and `containers[*].securityContext` against `kubectl create --dry-run=client -f "$SEV_SCENARIO_DIR/manifests/..."`, and explicitly assert empty `initContainers`, empty `volumes`, and empty/false `hostNetwork|hostPID|hostIPC`.
- **Linux process identity:** Never trust `/proc/<pid>/cmdline` or a trainee-writable PID/status file alone (`exec -a` spoofs `argv[0]`). Verify `/proc/<pid>/exe` and an open `/proc/<pid>/fd/*` pointing to the immutable root-owned binary/script.
- **Unforgeable live behavior:** Never grade solely on `kubectl logs` (writable via `/proc/1/fd/1` in `kubectl exec`). Run live probes directly in the check, and use `|| true` (never `|| echo 000`) with `curl -w '%{http_code}'`.
- **Include partial-fix and shortcut `negative:` tests:** Every multi-root-cause scenario must have `negative:` cases for fixing only one fault and for common shortcuts (privileged `initContainer` / `hostPath`, `exec -a` decoy, deleting policies/PDBs).

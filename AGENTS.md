# AGENTS.md

Project-level guidance for AI agents working in `sevzero`. See `CLAUDE.md` for full architecture, layout, and scenario authoring invariants.

## North-Star goal

A local-first flight simulator for Linux and Kubernetes troubleshooting — real chaos injection, behavior-based grading, and timed drills in your own terminal, built for on-call speed, SRE/DevOps interviews, and Kubestronaut/LFCS prep.

## Non-goals

- **No access to users' real clusters or hosts:** never run chaos, checks, or read-only inspection against a user's live clusters, and never touch `~/.kube/config`.
- **Not a production chaos replacement:** `sevzero` is a local practice simulator, not a staging or production chaos platform.
- **No perfect kernel or hardware fidelity in `kind`/Docker:** shared host kernels and single-bridge networking approximate low-level behavior; document boundaries in `docs/fidelity.md` and scenario `fidelity` / `fidelity_note` metadata.
- **Not an official exam simulator or score predictor:** readiness and mock scores measure practice on this repository's material only.

## Four core pillars of `sevzero`

1. **Hands-on Linux & Kubernetes troubleshooting** — real chaos tools (`stress-ng`, `toxiproxy`, `libfaketime`, `libfiu`, Chaos Mesh, `chaoskube`) and realistic `fix`, `task`, `ctf`, and `guided` scenarios graded by behavior.
2. **CNCF Kubestronaut exams** — full curriculum mapping, quizzes, and timed mocks across all six certifications (`KCNA`, `KCSA`, `CKA`, `CKAD`, `CKS`, `CKNE`).
3. **Linux Foundation LFCS** — LFCS exam registry and Linux scenarios (Docker-compatible domains first; `systemd`, LVM, and kernel topics via the `v1.0.0` Linux VM runtime).
4. **SRE / DevOps / Platform interview prep** — timed mixed drills (`sev mock`), run analytics (`sev history`), and `sev review` shell transcript post-mortems.

## Key boundaries

- Never push directly to `main`; always use draft PRs and wait for green CI before merging.
- Go is the primary language for all CLI, runtime, CI, tooling, and test code; use Bash only where shell is the best fit (guest-side `setup.sh`, `solution.sh`, thin CLI wrappers, and OS/CLI-heavy scenario checks).
- Keep public repository docs (`README.md`, `CHANGELOG.md`, `docs/*.md`) in plain, direct engineering prose with no emoji or AI filler.
- Readiness and mock scores measure practice on this repository's material only — never exam score predictions.

# sevzero agent factory

Status: accepted. Design record for the automated red-team review, retrospective learning, and scenario-authoring workflows in this repository.

## Context

Every sevzero scenario is graded by behavior (`check.sh`) and must reject shortcuts that hide a symptom instead of fixing the fault. Manual authoring and review catch most issues, but two failure modes repeat as the catalogue grows:

1. **Unchecked shortcuts:** an author writes `setup.sh`, `check.sh`, and `solution.sh` in the same context and misses an escape a fresh adversarial reviewer would try.
2. **Lost operational lessons:** review comments, red-team escapes, and recurring CI failures stay buried in closed PRs instead of feeding back into `CLAUDE.md` and the skill shortcut catalogs.

The agent factory addresses both with a bounded, human-gated loop running in GitHub Actions. Operator setup, secret rotation, and manual dispatch commands live in [.factory/README.md](../.factory/README.md).

## Architecture

The factory separates work into an **inner loop** (building and adversarially verifying scenarios) and an **outer loop** (extracting durable rules and keeping documentation aligned with `main`). Four specialized agents operate with distinct prompts, tool allowlists, and file boundaries:

| Agent | Role | Workflow | Prompt | Active in |
|---|---|---|---|---|
| **Agent A (Builder)** | Authors a scenario or fix from an approved issue, runs `make lint test` and `bin/sev validate`, opens a draft PR on `factory/*`, and self-repairs up to 2 CI failures before labelling `factory:stuck`. | `.github/workflows/factory-build.yml` | `.factory/prompts/builder.md` | Phase 2 |
| **Agent B (Red-team reviewer)** | Fresh-context adversarial reviewer. In PR review mode, starts each changed scenario, runs all applicable `shortcuts.md` attempts plus at least 3 novel escapes, audits against `CLAUDE.md`, posts one comment-only review, and labels `factory:escape` on any pass. In community escape triage mode, reproduces maintainer-approved `escape:reported` issues inside the scenario sandbox and labels `escape:reproduced` or `escape:not-reproduced`. | `.github/workflows/factory-review.yml` | `.factory/prompts/red-team.md` | Phase 1 |
| **Agent C (Retro / planner)** | Reads closed factory PRs, maintainer review comments, `redteam.jsonl` artifacts, and reverts on `main`. Updates `CLAUDE.md`, skill references, prompts, and `.factory/metrics.jsonl` via a `factory:learning` PR. On weekly runs (`plan_gaps=true`), computes per-scenario escape rates and unreviewed graders, adds a **Weakest graders** table to the retro PR, and files up to 3 `factory:proposed` issues (preferring `grader:harden` over new-scenario gaps while any `grader:harden` issue is open). | `.github/workflows/factory-retro.yml` | `.factory/prompts/retro.md` | Phase 1 (learning), Phase 3 (planning) |
| **Agent D (Docs)** | Triggered on merged pull requests to `main` touching code, specs, workflows, `Makefile`, or scenarios, plus a weekly audit and `workflow_dispatch`. Runs `make docs` to sync deterministic generated regions and audits prose against merged commits, opening at most one draft PR labelled `factory:docs` that cites the commit SHA for each fix and flags protected files for human follow-up. | `.github/workflows/factory-docs.yml` | `.factory/prompts/docs.md` | Phase 2+ (docs sync) |

Agent B runs in a completely fresh session with no shared conversation state from the author. Its sole goal is to make `check.sh` exit 0 without a real fix.

### Community escape triage

Community users can report grader shortcuts through `.github/ISSUE_TEMPLATE/shortcut_passed.yml`, which applies the `escape:reported` label. The `triage` job in `.github/workflows/factory-review.yml` verifies those reports in an isolated runner without executing untrusted issue text automatically:

1. A maintainer listed in `.github/CODEOWNERS` reviews the issue and applies the `triage:go` label. Adding `escape:reported` alone never triggers the job.
2. The workflow fetches the issue via `gh issue view` into `$RUNNER_TEMP/triage-issue.md` (never interpolating title or body into shell), builds `bin/sev`, and installs checksum-verified `kind` and `kubectl` when the report references a `k8s/*` scenario.
3. Agent B runs in Triage Mode (`.factory/prompts/red-team.md`), starts the scenario (`bin/sev start <id> --no-shell --yes`), applies the reported shortcut strictly inside the scenario sandbox, runs `bin/sev check`, and tears down all sessions (`bin/sev stop --all`).
4. Agent B comments `REPRODUCED` or `NOT REPRODUCED` with the exact commands and `sev check` output, and applies `escape:reproduced` or `escape:not-reproduced`. It never applies `factory:escape`; a maintainer decides whether to promote a reproduced issue to `factory:escape` or `factory:go`.
5. `go run ./hack/tools/factoryguard reviewer origin/main` verifies the working tree is clean, and an `if: always()` step cleans up all managed containers and `kind` clusters.

## Human gates

The following boundaries are non-negotiable across all phases:

- **No autonomous merges or approvals.** Agents never run `gh pr merge`, `gh pr ready`, or `gh pr review --approve`. Every pull request — scenario, fix, or learning — is reviewed and merged by a human maintainer.
- **Explicit work authorization.** In Phase 2, Agent A runs only when a maintainer applies the `factory:go` label to an issue. On a `factory/*` branch, `factory:go` is the sole exception to the `CLAUDE.md` rule against opening a pull request unasked, and even then the PR opens as a draft.
- **Community escape triage gate.** The `triage` job in `factory-review.yml` runs only on `issues: [labeled]` when the added label is `triage:go`, the issue already carries `escape:reported`, the issue author is not a bot, and `github.actor` is a `CODEOWNERS` maintainer (`thiha-min-thant`, `Htoo-Ei-Ei-Khaing`, or `myhyper-link`). Applying `escape:reported` alone never triggers automation, and triage never applies `factory:escape`.
- **Protected control plane.** `.github/**` and `.factory/prompts/**` are protected by `.github/CODEOWNERS` (`@thiha-min-thant`). Agents never modify `.github/**` (including `.github/scorecard-baseline.json`), `docs/openssf-evidence.md`, `SECURITY.md`, `GOVERNANCE.md`, `internal/policy/**`, or vendored manifests (`manifests/chaos-mesh/`, rendered `scenarios/k8s/_addons/*`).
- **Evidence-gated learning.** Agent C's changes to `CLAUDE.md`, skill references, and prompts always land via a `factory:learning` pull request for human review, never by direct push to `main`.

## Evidence bar and rule lifecycle

Unchecked agent learning bloats `CLAUDE.md` with speculative advice that crowds out real constraints. Agent C may propose a rule, shortcut entry, or prompt edit **only** when backed by at least one qualifying source:

1. A red-team escape (`redteam.jsonl` record with `"result": "PASS"`) or a review comment authored by `@thiha-min-thant`.
2. The same class of CI failure occurring at least 2 times across distinct PRs or workflow runs.
3. A revert on `main`.

Every proposed line in a `factory:learning` PR must cite the exact PR or workflow run URL. Each retro PR also includes a **prior-rule efficacy table** (`Rule` | `Added in` | `Recurred?` | `Action`) classifying earlier rules:

- **`keep`:** the rule remains relevant and the failure did not recur.
- **`revise`:** the failure recurred despite the rule; tighten the wording or promote enforcement to a linter/test.
- **`remove`:** the rule is obsolete or fully enforced by automated tooling.

If zero lessons meet the evidence bar and no new metric events exist, Agent C exits cleanly without opening a PR.

## Threat model and guardrails

| Threat | Control |
|---|---|
| **Prompt injection via PR or issue text** | Workflows never interpolate `${{ github.event.pull_request.title }}`, `.body`, or issue/comment text into `run:` scripts. Context is written to `$RUNNER_TEMP` via `gh` and environment variables, and prompts instruct agents to treat `$RUNNER_TEMP/pr-context.md`, `$RUNNER_TEMP/triage-issue.md`, and `$RUNNER_TEMP/evidence/` strictly as untrusted data. Community escape triage is additionally gated on a `CODEOWNERS` maintainer applying `triage:go` to a non-bot `escape:reported` issue. |
| **Untrusted fork PRs** | `factory-review.yml` checks `github.event.pull_request.head.repo.full_name == github.repository` (and verifies non-fork on `workflow_dispatch`) and sets `allow_fork_prs: false` on `claude-code-action`. |
| **Supply-chain tampering in workflows** | Every GitHub Action is pinned to a full commit SHA, container images (including `rhysd/actionlint`) are pinned by `@sha256:` digest, and `kind`, `kubectl`, and `zizmor` binaries are checksum-verified. `actionlint`, `go run ./hack/tools/workflowcheck`, and `zizmor --offline --min-severity medium` run in CI on every pull request. |
| **OpenSSF Scorecard and Best Practices regression** | `.github/workflows/scorecard-gate.yml` runs `go run ./hack/tools/scorecardgate` weekly against `.github/scorecard-baseline.json` and opens a `security` + `scorecard-regression` issue on any score or per-check drop. `go run ./hack/tools/evidencecheck` runs in CI to verify every path in `docs/openssf-evidence.md` and key enforcement markers (`MIN_COVERAGE`, DCO, `cosign`, SLSA provenance, `govulncheck`). |
| **Over-privileged tokens or tools** | Workflows declare top-level `permissions: {}` and grant minimal per-job scopes with `persist-credentials: false`. Each agent runs with explicit `--allowedTools` and `--disallowedTools` lists and `--max-turns` caps. |
| **Unauthorized file edits** | `go run ./hack/tools/factoryguard` runs as a deterministic post-step after every agent run: `reviewer` fails on any modified or untracked file; `retro` enforces a strict allowlist (`CLAUDE.md`, `.claude/skills/*/references/{shortcuts,check-patterns}.md`, `.factory/prompts/*.md`, `.factory/metrics.jsonl`); `docs` allows only `*.md` files outside `.github/`, `scenarios/`, and `.factory/prompts/` while rejecting `CHANGELOG.md`, `SECURITY.md`, `GOVERNANCE.md`, and `docs/openssf-evidence.md`; all roles forbid `.github/*` (including `.github/scorecard-baseline.json`), `docs/openssf-evidence.md`, `SECURITY.md`, `GOVERNANCE.md`, `internal/policy/*`, `*/manifests/chaos-mesh/*`, and non-doc `scenarios/k8s/_addons/*`. Tested by `hack/tools/factoryguard/main_test.go`. |
| **Leaked containers or kind clusters** | `factory-review.yml` runs `bin/sev stop --all` in an `if: always()` teardown step and checks that no leftover sessions remain. |
| **Unnecessary CI fan-out** | `internal/scenario/affected` treats `.factory/` as inert, so changes to prompts, docs, or metrics do not trigger full scenario validation. |

## Metrics schema

`.factory/metrics.jsonl` is an append-only JSON Lines file tracking factory behavior over time. Every line contains `ts` (RFC3339 UTC) and `event` (`review`, `retro`, `build`, `merge`, or `revert`), plus optional `pr` and `run_id` fields:

- **`review`:** `pr`, `scenarios`, `shortcuts_tried`, `novel_shortcuts`, `escapes`, `rule_violations`, `outcome` (`"clean"` | `"findings"`), `per_scenario` (array of `{scenario, grader_type ("checks.yaml" | "check.sh"), shortcuts_tried, escapes}`).
- **`retro`:** `lessons_added`, `rules_kept`, `rules_revised`, `rules_removed`, `evidence_prs`, `evidence_runs`.
- **`build` (Phase 2):** `pr`, `issue`, `scenario`, `attempts`, `outcome` (`"draft"` | `"stuck"`).
- **`merge` / `revert`:** `pr`, `commit`, optional `scenarios` and `reason`.

Full field types and example lines are documented in [.factory/README.md](../.factory/README.md#metrics-schema-factorymetricsjsonl).

## Rollout phases

- **Phase 1 — Review, learning, and guardrails (current):** Ship Agent B (`factory-review.yml`), Agent C learning mode (`factory-retro.yml`), `hack/tools/factoryguard` with unit tests, `hack/tools/factorylabels`, `actionlint` in CI, `CODEOWNERS`, `.factory/metrics.jsonl`, and documentation. Collect real escape and review data on human-authored PRs before enabling autonomous authoring.
- **Phase 2 — Guided scenario builder:** Add Agent A (`factory-build.yml` + `.factory/prompts/builder.md`), triggered exclusively by the `factory:go` label on an issue. Agent A builds on a `factory/<issue>-<slug>` branch, validates locally in CI, opens a draft PR, and hands off to Agent B for red-team review. If stuck after bounded retries, it applies `factory:stuck` and stops.
- **Phase 3 — Weekly gap planning and grader hardening:** Extend Agent C's weekly schedule (`plan_gaps=true`) to compute per-scenario escape rates from `.factory/metrics.jsonl`, check git history for scenarios never red-teamed since their grader (`checks.yaml` or `check.sh`) last changed, and include a **Weakest graders** table (top 5 by escape rate plus all unreviewed graders) in the retro PR body. Agent C files at most 3 `grader:harden` + `factory:proposed` issues for the worst scenarios and prefers them over new-scenario gap issues (`docs/exam-coverage.md` / `docs/chaos-engineering.md`) whenever any `grader:harden` issue is open. Issues never enter Phase 2 until a maintainer reviews and applies `factory:go`.

# Scenario format

A scenario lives at `scenarios/<track>/<topic>/<name>/`, where the directory path matches `id` in `scenario.yaml` (e.g. `linux/process/runaway-logger`). [`scenario.schema.json`](scenario.schema.json) (JSON Schema draft 2020-12) defines the machine-readable contract; `sev` enforces the same rules in Go and rejects unknown fields.

## Files

| File | Track | Purpose |
|---|---|---|
| `scenario.yaml` | all | Metadata, brief, hints, declared privileges, exam tags. |
| `setup.sh` | all | Creates the initial scenario state after provisioning. |
| `check.sh` | all | Shell grader. Exit `0` pass, `1` fail. Required unless `checks.yaml` is present. |
| `checks.yaml` | all | Declarative Go grader (`internal/grader`). Can replace or complement `check.sh`. |
| `solution.sh` | all | Reference fix used only by `sev validate`. Never copied into the environment. |
| `debrief.yaml` | all | Optional root-cause debrief guide (model answer and 5-point checklist) used by `sev debrief`. Never copied into the environment. |
| `Dockerfile` | linux | Builds the scenario image. Must set a non-root `USER` and provide `bash`. |
| `cluster.yaml` | k8s | kind cluster config. Pin the node image by digest. |
| `manifests/` | k8s | Kubernetes manifests applied by `setup.sh`. |

On the `linux` track, other files in the directory enter the Docker build context except `solution.sh`, `debrief.yaml`, and dotfiles, which are always excluded (`COPY solution.sh` and `COPY debrief.yaml` fail the build). On `k8s` (`kind`) and `vm` runtimes, `debrief.yaml` is likewise never copied into clusters or VMs.

## scenario.yaml

```yaml
spec_version: 1
id: linux/process/runaway-logger      # track/topic/name, matches directory path
title: The log that would not stop    # 3-80 chars
description: |                        # 20-2000 chars, Markdown, no spoilers
  The brief the user reads before starting.
symptom: >-                           # optional, 20-600 chars, single-paragraph alert for blind mode
  Alerts report sustained errors from the service without revealing the cause.
track: linux                          # linux | k8s
topic: process                        # lowercase, digits, dashes
level: intermediate                   # beginner | intermediate | advanced
time_limit: 20m                       # Go duration, whole minutes/hours, 5m-4h (advisory)
type: fix                             # fix | ctf | task | guided
steps:                                # required iff type == guided (2-8 entries)
  - title: Inspect the service        # 3-80 chars
    prompt: Find the process and inspect its logs. # 10-600 chars
hints:                                # 1-10 entries, revealed one at a time
  - First nudge.
  - Second nudge.
privileges: []                        # optional, see Privileges
exams:                                # optional, see Exam tags
  - cka/troubleshooting
fidelity: approximated                # optional: native (default) | approximated | simulated
fidelity_note: >-                     # required when fidelity is approximated or simulated (20-300 chars)
  L2 announcements run over a single Docker bridge rather than physical switches.
incident:                             # optional, see Incident attribution
  source_url: https://example.com/postmortems/2019-01-07-dns
  date: "2019-01-07"
  summary: "CoreDNS OOMKill triggered by ndots:5 DNS amplification during upstream retries."
```

`time_limit` is advisory: `sev` displays remaining time on shell entry and records whether checks ran within the limit, without killing the session.

### Fidelity labels

`fidelity` is optional and defaults to `native` when omitted. Set it when the local runtime diverges materially from a standard Linux host or multi-node cluster:

- `native` (default): the runtime exercises the real subsystem taught by the scenario without material divergence.
- `approximated`: the real control plane or tool runs, but host-kernel sharing, single-bridge networking, or single-node topology changes low-level behavior (for example, WireGuard MTU overhead or ARP broadcast domains).
- `simulated`: a key external dependency (such as cloud instance metadata or an external partner endpoint) is mocked by an in-cluster stand-in.

Whenever `fidelity` is `approximated` or `simulated`, `fidelity_note` (20-300 characters, single line, no control characters) is required and is printed below the security baseline by `sev start`.

### Incident attribution

`incident` optionally links a scenario to a public postmortem whose technical failure mechanism it models:

- `source_url`: public `https://` URL (non-HTTPS schemes, credentials, whitespace, and control characters are rejected).
- `date`: incident date in `YYYY-MM-DD` format.
- `summary`: 20-240 character single-line summary.

To avoid spoilers, `sev start` never prints `incident.summary` or `incident.source_url`; `sev review` prints them under "Further reading" only after the session passes. For blind incident replays whose short name starts with `replay-`, `docs/scenarios.md` and `sev list --json` also omit postmortem attribution so the catalog stays neutral. Scenario descriptions, manifests, namespaces, and hints must remain original and free of third-party company names.

### Blind mode (`symptom`)

`symptom` is an optional single-paragraph pager-alert description (20-600 characters, no control characters, no leading or trailing whitespace) shown instead of the title, ID, level, topic, and `description` when a trainee runs `sev start --blind` or `sev mock interview --blind`. Blind mode only runs scenarios with a non-empty `symptom` and never falls back to `description`. Author `symptom` text neutrally: state observable symptoms and any non-discoverable operational constraints without naming the root cause or reusing telling words from the scenario ID or title.

During an unrevealed blind drill, `sev` masks the scenario identity (and holds `fidelity_note` text, printing only a neutral non-native fidelity label) across session IDs (`blind-<hex>`), container/cluster/VM names, hostnames, environment variables (`SEV_SCENARIO_ID` is omitted for non-CTF blind runs), CLI output, `sev history`, `sev exam` scorecards, and shell completions until `sev check` passes or the trainee runs `sev reveal`.

### Debrief guide (`debrief.yaml`)

`debrief.yaml` is an optional co-located guide read by `sev debrief` after a session has passed `sev check` (or been revealed with `sev reveal`). It is validated strictly in Go (`internal/debrief`, rejecting unknown keys) rather than copied into any sandbox:

```yaml
spec_version: 1
model_answer: |                       # required, 40-1000 chars
  Concise summary of the failure mechanism, proof, mitigation, and prevention.
checklist:                            # all five fields required, 20-260 chars each
  root_cause: "What broke and why."
  evidence: "Which commands or outputs proved the root cause."
  ruled_out: "What alternative hypotheses were eliminated and how."
  mitigation: "Fastest safe action to contain production impact."
  prevention: "Engineering change or guard that prevents recurrence."
```

`sev debrief [<session|scenario>]` asks five fixed questions in order (root cause, evidence, ruled-out causes, fastest production mitigation, and prevention) before showing `model_answer` or any checklist point. After all five answers are entered, it prints `Model answer:`, prompts `[y/N]` self-grading across the five checklist items (`0` to `5` points; `4/5` or higher passes), prints `incident` further reading if present, and appends a `debrief` event to `runs.jsonl`. Unrevealed blind drills and unpassed sessions are refused so active runs are never spoiled.

For the `sre` practice track (`IsTrack: true`), `sev exam sre` marks a scenario `solid` (`[x]`) only when a single `SessionID` has: (1) `Blind == true`, (2) zero `hint` or `reveal` events before the passing `check`, (3) a `check` with `Passed && WithinLimit`, and (4) a `debrief` event on that same `SessionID` with `Passed == true` (`>= 4/5`).

### Exam tags

`exams` lists `exam/domain` references where `exam` is one of the certification curricula (`kcna`, `kcsa`, `cka`, `ckad`, `cks`, `ckne`, `lfcs`) or a non-certification practice track (`sre`), and `domain` is the lowercase-dashed heading (e.g. `ckne/service-networking-and-dns`, `lfcs/essential-commands`, `sre/linux-troubleshooting`). Valid values live in `internal/exam`; `sev` rejects unknown tags, duplicates, and more than six entries. `sev list --exam` filters on tags and `sev exam` weights results by them. Tag only domains whose competencies the scenario exercises (name the competency in the PR); tags are an index, not a filing rule. Update [docs/exam-coverage.md](../docs/exam-coverage.md) alongside the scenario.

## Lifecycle

1. `sev start <scenario>` prints the brief, security baseline, and declared privileges, provisions the environment, runs `setup.sh`, and opens a shell (`--no-shell` skips it).
2. `sev shell` re-attaches. On `k8s`, `sev shell --node <node>` attaches directly to a kind node container (exact name or role suffix such as `worker`, `control-plane3`) for node-level faults. `sev hint` reveals the next hint.
3. `sev check` runs `check.sh` (repeatable). For `ctf`, pass `--flag sev{...}`. When a scenario with `debrief.yaml` passes, `sev check` prompts `sev debrief` to record a post-drill root-cause debrief.
4. `sev stop` tears down the environment.

`sev validate <scenario>` enforces the CI loop: `start` -> `check.sh` fails -> `solution.sh` succeeds -> `check.sh` passes -> `stop`. For `ctf`, the first check runs without a flag and the final check receives the flag printed by `solution.sh`.

## Types

| Type | Trainee action | What `check.sh` grades |
|---|---|---|
| `fix` | Repairs a broken environment. | Symptom gone, root cause fixed (not hidden), collateral intact. |
| `ctf` | Investigates, finds a flag, submits via `sev check --flag`. | Flag matches, and brief-specified collateral/evidence remains intact. |
| `task` | Builds or configures what the brief asks in a healthy environment. | Result behaves as requested, meets all brief constraints, collateral unchanged. |
| `guided` | Works through 2-8 ordered `steps` defined in `scenario.yaml`. | Grades each step with `STEP <N>: PASS` / `STEP <N>: FAIL`; exits `0` only when all steps pass. |

### Guided walkthroughs

A `guided` scenario breaks a beginner exercise into 2 to 8 ordered `steps` in `scenario.yaml`, each with a `title` (3-80 chars) and `prompt` (10-600 chars). `steps` is required when `type` is `guided` and rejected for other types.

- `sev start` prints Step 1's title and prompt once the environment is ready.
- `check.sh` grades every step independently and prints `STEP <N>: PASS` or `STEP <N>: FAIL` (1-indexed, optionally followed by a short reason after `-` or `:`), exiting `0` only when all steps pass.
- `sev check` parses those `STEP` lines, renders a step checklist (`[x]` / `[ ]`), and prints the prompt for the first unpassed step until every step passes.
- `sev validate` runs the standard loop (`check-before` fails, `solution.sh` completes all steps, `check-after` passes).

### Tasks

A `task` uses the same files and validation loop as `fix`: `setup.sh` prepares a healthy starting state, `check.sh` fails before the work is done, `solution.sh` builds the result, and `check.sh` passes.

- Brief specifies the desired outcome and every graded name/number (unmentioned requirements are not graded); it does not prescribe the method.
- Grade behavior first (caller logs, `/proc/1/status`, `/proc/mounts`, server-side dry-run admission, job completion). Read spec fields only when nothing observable distinguishes right from wrong (e.g. history limit, concurrency policy).
- For edited objects, verify identity via nonce annotation (not generation) and compare unchanged fields against a single-object manifest via `kubectl create --dry-run=client -o jsonpath` (multi-object manifests produce extra output). Untouched objects are graded by nonce and generation.
- For time-dependent tasks (e.g. CronJob), `check.sh` states what to wait for and `solution.sh` waits within its 3-minute budget. Set `time_limit` to exam pace (`10m`-`15m`).

### Flags

A flag is `sev{` + 16 lowercase hex digits + `}`, derived per session from `SEV_NONCE`:

```bash
flag_of() {
  local digest
  if command -v sha256sum >/dev/null 2>&1; then
    digest=$(printf '%s:%s' "$SEV_NONCE" "$SEV_SCENARIO_ID" | sha256sum)
  else
    digest=$(printf '%s:%s' "$SEV_NONCE" "$SEV_SCENARIO_ID" | shasum -a 256)
  fi
  printf 'sev{%s}' "${digest:0:16}"
}
```

`setup.sh` plants the flag; `check.sh` recomputes it and compares against `SEV_FLAG`. Without `--flag`, `SEV_FLAG` is empty and `check.sh` still grades collateral while printing a `FAIL:` line for the missing flag. Passing `--flag` to a `fix` scenario or submitting a malformed flag exits `2` before running scripts.

Never expose `SEV_NONCE` inside a `ctf` environment (process env, annotations, or certificate subjects). Use a one-way identity token (`instance_of`: 16 bytes of `sha256("$SEV_NONCE:instance")`) instead, launch background processes with `env -u SEV_NONCE -u SEV_SESSION_ID ...`, and verify no `/proc/<pid>/environ` retains the nonce. `solution.sh` must discover the flag like a trainee and print it as its final stdout line; never compute it from `SEV_NONCE`.

## Script contract

Scripts stream to `bash -s` over stdin and are never written into the container or cluster. Scripts must not read stdin; detach background processes (`</dev/null`, `setsid`, output redirected) so exec returns while they stay alive.

- **linux**: Runs in the container as the image's `USER` via Docker exec wrapped in `timeout`. No network unless `network` privilege is declared. Image must include `bash` and coreutils (`timeout`, `sleep`). `sev` ignores `ENTRYPOINT`/`CMD` (PID 1 is a sleeper; `setup.sh` starts services).
- **k8s**: Runs on the host as the `sev` user with cwd set to the scenario directory (so `manifests/` resolves relatively). Requires host `kubectl` and is unsandboxed: limit operations to `kubectl` against `$KUBECONFIG` and files under `$SEV_SCENARIO_DIR`. Must be bash 3.2 compatible (macOS).

### Environment variables

| Variable | Available to | Meaning |
|---|---|---|
| `SEV_SCENARIO_ID` | all scripts | Scenario ID (e.g. `linux/process/runaway-logger`). |
| `SEV_SESSION_ID` | all scripts | Session ID (e.g. `runaway-logger-3f9a1c2d`). |
| `SEV_NONCE` | all scripts | Per-session random hex stored only on the host; used to detect deleted/recreated state. |
| `SEV_FLAG` | `ctf` `check.sh` | Trimmed `--flag` value, or empty if omitted. Never set for `fix`. |
| `SEV_SCENARIO_DIR` | k8s scripts | Absolute host path of the scenario directory. |
| `SEV_CLUSTER` | k8s scripts, shell | kind cluster name (e.g. `sev-broken-kubelet-3f9a1c2d`); nodes are `<SEV_CLUSTER>-control-plane`, `<SEV_CLUSTER>-worker`, etc. |
| `KUBECONFIG` | k8s scripts, shell | Session-isolated kubeconfig; `sev` never reads or writes `~/.kube/config`. |

### Exit codes and output

| Script | Exit 0 | Exit 1 | Other | Timeout |
|---|---|---|---|---|
| `setup.sh` | ready | error | error | 2m (linux), 5m (k8s) |
| `check.sh` | pass | fail | check could not run | 2m |
| `solution.sh` | fixed | error | error | 3m |

`check.sh` must be idempotent, read-only, print one actionable `FAIL: <reason>` line per failure, and print `PASS` when clean. Reject shortcuts that hide symptoms by weakening security or destroying evidence: `chmod 777`, world-writable files, stopping required services, deleting required data, `cluster-admin` or wildcard RBAC, over-permissive NetworkPolicies or capabilities, plaintext secrets left beside a Secret, or restarted pods/processes and missing evidence in `ctf`.

## Declarative checks (`checks.yaml`)

A scenario may grade with `checks.yaml` (evaluated in Go by `internal/grader` across docker, kind, and vm runtimes), with `check.sh`, or with both. When both files exist, `sev check` runs `checks.yaml` first and then `check.sh`, combining their output and passing only when both succeed.

```yaml
version: 1
checks:
  - name: deploy-ready
    kind: json_path
    step: 1                                       # optional; 1-based guided step number
    command: "kubectl -n ledger get deploy phoenix-api -o json"
    path: "status.availableReplicas"
    gte: 2
    message: "phoenix-api needs at least 2 available replicas"

  - name: nonce-preserved
    kind: json_path
    command: "kubectl -n ledger get deploy phoenix-api -o json"
    path: 'metadata.annotations["sevzero.dev/nonce"]'
    equals: "${SEV_NONCE}"
    message: "deployment phoenix-api was recreated instead of edited"
```

Top-level fields are `version` (`1` or omitted), a non-empty `checks` list, and an optional `negative` list of shortcut regression cases. [`checks.schema.json`](checks.schema.json) defines the JSON Schema contract validated by `make schema`. Every check requires `name`, `kind`, and `message` (emitted as `FAIL: <message> (<detail>)` on failure).

### Supported kinds

| Kind | Required fields | Behavior and kind-specific fields |
|---|---|---|
| `command` | `command` | Runs `command` in the scenario environment. Verifies exit code (`exit_code`, default `0`) and applies string assertions to trimmed stdout. |
| `json_path` | `command`, `path` | Runs `command` (must exit `0`), parses stdout as JSON, and resolves `path`. Supports dot keys (`spec.replicas`), quoted bracket keys (`metadata.annotations["sevzero.dev/nonce"]`), array indices (`containers[0].image`), and optional `$.` prefix. Supports `not_empty`, `empty`, numeric bounds (`gte`, `lte`, `gt`, `lt`), and string assertions on the stringified value. |
| `file` | `file_path` | Reads `file_path` inside the environment. Checks presence by default, or absence when `not_exists: true` or `exists: false`. Applies string assertions to file contents. |
| `http` | `url` | Runs `curl` inside the environment (`timeout_seconds`, default `5`). Verifies HTTP status (`status_code`, default `200`) and applies string assertions to the response body. |

### Shared string assertions

All four kinds accept optional string assertions (`equals`, `not_equals`, `contains`, `not_contains`, `regex`). All specified assertions on a check must match.

### Environment variables (`${SEV_*}`)

The grader receives the same `SEV_*` environment variables as `check.sh` (`SEV_NONCE`, `SEV_SESSION_ID`, `SEV_SCENARIO_ID`, `SEV_FLAG`, plus `KUBECONFIG`, `SEV_CLUSTER`, and `SEV_SCENARIO_DIR` on `k8s`). Commands inherit these variables in the shell environment. In addition, the grader expands `${VAR}` references in `equals`, `not_equals`, `contains`, `not_contains`, `regex`, `file_path`, `url`, and `message`; unreferenced or unset variables remain literal.

### Guided steps (`step:`)

For `type: guided` scenarios, setting `step: <N>` (1-indexed) on a check causes the grader to emit `STEP <N>: PASS` or `STEP <N>: FAIL` in its output, matching the `check.sh` guided contract consumed by `sev check`.

### Anti-shortcut standard and `negative:` cases

`checks.yaml` is held to the same four-part grading standard as `check.sh`: symptom gone, root cause fixed rather than hidden, collateral intact, and no forgeable signals trusted on their own (pair `${SEV_NONCE}` with an unforgeable fact such as a UID hash or manifest-verified image and command).

To prevent shortcut regressions, `checks.yaml` accepts an optional `negative:` list:

```yaml
negative:
  - name: literal-env-instead-of-configmap
    why: "Setting LOG_LEVEL=info as a literal hides the bug"
    run: |
      kubectl -n ledger set env deploy/phoenix-api LOG_LEVEL=info
```

Each entry requires a unique non-empty `name`, a non-empty `why` explaining why the shortcut is invalid, and a non-empty `run` shell script. When `sev validate <id>` runs on a scenario with `negative:` entries, it starts a fresh session per entry, applies `run` via `rt.Exec`, verifies that grading fails, and stops the session. If grading passes after `run`, validation fails and names the escaping shortcut.

## Add-ons

Large shared cluster components are vendored once under `scenarios/k8s/_addons/<name>/`:

| File | Purpose |
|---|---|
| Numbered manifests | Verbatim upstream files below a provenance header, in apply order. Never hand-edited. |
| `install.sh` | Sourced by `setup.sh`; defines `install_<name>` using caller's `k`, `budget`, `mark`, `die`. Includes bash shebang for linters; not executed directly. |
| `README.md` | Versions, upstream origin, sha256 checksums, capabilities provided, and upgrade steps. |
| `values.yaml`, `render.sh` | Chart-only upstreams: Helm values and deterministic render script (random cert generation disabled). Rendered manifest is committed; CI runs `render.sh --check`. |

`setup.sh` sources `$SEV_SCENARIO_DIR/../../_addons/<name>/install.sh` and fails clearly if missing. The leading `_` prevents topic collisions and omitting `scenario.yaml` excludes it from `sev list`. `sev validate --since` finds affected scenarios by matching literal `_addons/<name>` in scenario scripts (never assemble the path from variables; changing `_addons/<name>/README.md` selects nothing). Install time counts against `setup.sh`'s 5m timeout, and `check.sh` treats the add-on as collateral. CNI add-ons (`cilium`) require `networking.disableDefaultCNI: true` in `cluster.yaml`, causing `sev` to skip node-Ready waiting during cluster creation.

## Security baseline

Linux containers run with: non-root `USER` (root images refused), all capabilities dropped + `no-new-privileges`, 1 CPU, 512 MiB memory (no swap), 256 PIDs, `--network none`, no bind mounts/volumes/devices/Docker socket, and a tiny init as PID 1.

### Privileges

Optional `privileges` deviations (printed and confirmed before start):

| Privilege | Effect |
|---|---|
| `network` | Enables default bridge network and egress. |
| `root` | Runs execs and shell as uid 0 (capabilities remain dropped). |

The `k8s` track accepts no privileges; `sev` uses kind's default privileged node container and discloses this before cluster creation.

## Authoring checklist

- Original story, names, scripts, and manifests.
- `setup.sh` creates the exact broken or starting state described in the brief.
- `check.sh` fails before the fix, passes after `solution.sh`, and rejects insecure shortcuts.
- `ctf` scenarios use `flag_of` in `setup.sh`/`check.sh`, discover the flag legitimately in `solution.sh`, and state collateral rules in the brief.
- `shellcheck` clean on all scripts, `hadolint` clean on `Dockerfile`, and `sev validate <id>` exits `0`.

## Question banks

Multiple-choice exams use one file at `quizzes/<exam>.yaml`:

```yaml
spec_version: 1
exam: kcsa                             # matches filename kcsa.yaml
questions:
  - id: kcsa-fundamentals-psa-enforce  # lowercase, dashes, starts with "<exam>-", unique
    domain: kubernetes-security-fundamentals
    question: In which mode does a policy violation cause the Pod to be rejected? # 15-600 chars
    options: [enforce, audit, warn, restricted] # exactly 4 distinct options; real distractors
    answer: 1                          # 1-4
    explanation: In enforce mode policy violations cause the Pod to be rejected. # 20-800 chars
    reference: https://kubernetes.io/docs/concepts/security/pod-security-admission/ # https
```

`sev quiz <exam>` shuffles options and appends `quiz` events (`scenario_id`: `quiz/<exam>/<question id>`, chosen option in `detail`) to `runs.jsonl`. Authoring rules live in [docs/exam-coverage.md](../docs/exam-coverage.md); `go test ./internal/quiz/` validates schema, domain coverage, and varied answer positions.

`sev mock <exam>` draws a curriculum-weighted timed paper from the bank without per-question feedback, recording each `quiz` event plus one `mock` event (`mock/<exam>`, score in `detail`). Hands-on mocks store the timed scenario playlist in `mock.json` under the home directory, grading `start`/`hint`/`check` events inside the window into one `mock` event.

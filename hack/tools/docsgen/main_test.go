package main

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func writeFixtureFile(t *testing.T, dir, rel, content string) {
	t.Helper()
	full := filepath.Join(dir, rel)
	if err := os.MkdirAll(filepath.Dir(full), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(full, []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
}

func makeFixtureRepo(t *testing.T) string {
	t.Helper()
	dir := t.TempDir()

	writeFixtureFile(t, dir, "scenarios/k8s/config/missing-key/scenario.yaml", `spec_version: 1
id: k8s/config/missing-key
title: Missing ConfigMap key
track: k8s
topic: config
level: beginner
time_limit: 15m
type: fix
fidelity: approximated
fidelity_note: "Runs on a single shared Docker bridge rather than separate physical hosts."
incident:
  source_url: https://example.com/postmortems/2019-01-07-dns
  date: "2019-01-07"
  summary: "CoreDNS OOMKill triggered by ndots:5 DNS amplification during upstream retries."
exams:
  - cka/workloads-and-scheduling
  - ckad/application-environment-configuration-and-security
  - sre/delivery
`)
	writeFixtureFile(t, dir, "scenarios/linux/users/manage-local-users/scenario.yaml", `spec_version: 1
id: linux/users/manage-local-users
title: Manage local users | sudoers
track: linux
topic: users
level: intermediate
time_limit: 15m
type: task
runtime: vm
exams:
  - lfcs/users-and-groups
`)
	writeFixtureFile(t, dir, "scenarios/linux/process/runaway-logger/scenario.yaml", `spec_version: 1
id: linux/process/runaway-logger
title: Runaway logger
track: linux
topic: process
level: intermediate
time_limit: 20m
type: ctf
exams:
  - lfcs/operations-deployment
`)
	writeFixtureFile(t, dir, "scenarios/linux/process/guided-triage/scenario.yaml", `spec_version: 1
id: linux/process/guided-triage
title: Guided triage
track: linux
topic: process
level: beginner
time_limit: 15m
type: guided
exams:
  - lfcs/operations-deployment
`)

	writeFixtureFile(t, dir, "quizzes/kcna.yaml", `spec_version: 1
exam: kcna
questions:
  - domain: kubernetes-fundamentals
  - domain: container-orchestration
`)
	writeFixtureFile(t, dir, "quizzes/kcsa.yaml", `spec_version: 1
exam: kcsa
questions:
  - domain: overview-of-cloud-native-security
`)

	writeFixtureFile(t, dir, "README.md", `# sevzero

- <!-- gen:scenario-counts -->stale<!-- /gen --> — see [docs/scenarios.md](docs/scenarios.md)
- <!-- gen:quiz-counts -->stale<!-- /gen -->

<!-- gen:exam-counts -->
stale
<!-- /gen -->
`)
	writeFixtureFile(t, dir, "docs/scenarios.md", `# Scenario catalog

<!-- gen:scenario-counts -->
stale
<!-- /gen -->

<!-- gen:scenario-table -->
stale
<!-- /gen -->
`)
	writeFixtureFile(t, dir, "docs/exam-coverage.md", `# Exam coverage

<!-- gen:exam-counts -->
stale
<!-- /gen -->

<!-- gen:track-counts -->
stale
<!-- /gen -->

<!-- gen:quiz-counts -->
stale
<!-- /gen -->
`)
	writeFixtureFile(t, dir, "docs/architecture.md", `# Architecture

Historical milestone: v0.1.0 shipped with 12 scenarios.
`)
	return dir
}

func TestGenerateAndCheckAndDriftDetection(t *testing.T) {
	t.Parallel()
	dir := makeFixtureRepo(t)

	// Before running docsgen, --check must fail and report drift.
	var stdout, stderr bytes.Buffer
	if code := run([]string{"--check", "--root", dir}, &stdout, &stderr); code != 1 {
		t.Fatalf("expected --check to fail on stale docs, got exit %d (stderr: %s)", code, stderr.String())
	}
	if !strings.Contains(stderr.String(), "README.md is out of date") {
		t.Fatalf("expected stderr to mention README.md drift, got: %s", stderr.String())
	}

	// Run generator to update all target docs.
	stdout.Reset()
	stderr.Reset()
	if code := run([]string{"--root", dir}, &stdout, &stderr); code != 0 {
		t.Fatalf("docsgen failed with exit %d: %s", code, stderr.String())
	}

	// Now --check must pass.
	stdout.Reset()
	stderr.Reset()
	if code := run([]string{"--check", "--root", dir}, &stdout, &stderr); code != 0 {
		t.Fatalf("expected --check to pass after generation, got exit %d: %s", code, stderr.String())
	}

	// Verify generated contents.
	readmeBytes, err := os.ReadFile(filepath.Join(dir, "README.md"))
	if err != nil {
		t.Fatal(err)
	}
	readme := string(readmeBytes)
	if !strings.Contains(readme, "**4 scenarios** across 3 topics (`1` `fix`, `1` `task`, `1` `ctf`, `1` `guided`)") {
		t.Fatalf("README scenario counts wrong:\n%s", readme)
	}
	if !strings.Contains(readme, "**3 multiple-choice questions** (`2` KCNA, `1` KCSA)") {
		t.Fatalf("README quiz counts wrong:\n%s", readme)
	}
	if !strings.Contains(readme, "| `lfcs` | hands-on | 120m | 3 | 0 | 2/5 | Linux Foundation Certified System Administrator |") {
		t.Fatalf("README exam table wrong:\n%s", readme)
	}
	if strings.Contains(readme, "| `sre` |") {
		t.Fatalf("README certification exam table must not include practice track sre:\n%s", readme)
	}

	scenBytes, err := os.ReadFile(filepath.Join(dir, "docs/scenarios.md"))
	if err != nil {
		t.Fatal(err)
	}
	scen := string(scenBytes)
	if !strings.Contains(scen, "## All 4 scenarios") {
		t.Fatalf("docs/scenarios.md heading wrong:\n%s", scen)
	}
	if !strings.Contains(scen, `| `+"`linux/users/manage-local-users`"+` | task | intermediate | 15m | vm | Manage local users \| sudoers | |`) {
		t.Fatalf("docs/scenarios.md table row wrong:\n%s", scen)
	}
	if !strings.Contains(scen, `| `+"`k8s/config/missing-key`"+` | fix | beginner | 15m | kind | Missing ConfigMap key | [approximated](fidelity.md), [incident (2019-01-07)](https://example.com/postmortems/2019-01-07-dns) |`) {
		t.Fatalf("docs/scenarios.md fidelity/incident notes wrong:\n%s", scen)
	}

	examBytes, err := os.ReadFile(filepath.Join(dir, "docs/exam-coverage.md"))
	if err != nil {
		t.Fatal(err)
	}
	examDoc := string(examBytes)
	if !strings.Contains(examDoc, "### KCNA (2 questions)") || !strings.Contains(examDoc, "### KCSA (1 questions)") {
		t.Fatalf("docs/exam-coverage.md quiz counts wrong:\n%s", examDoc)
	}
	if !strings.Contains(examDoc, "| LFCS | Linux Foundation | hands-on | 120m | 3 | 0 | 2/5 |") {
		t.Fatalf("docs/exam-coverage.md exam table wrong:\n%s", examDoc)
	}
	if strings.Contains(examDoc, "| SRE | Kubestronaut") {
		t.Fatalf("docs/exam-coverage.md must never label sre as Kubestronaut:\n%s", examDoc)
	}
	if !strings.Contains(examDoc, "| `sre` | hands-on | 90m | 1 | 1/8 | Site Reliability Engineering |") {
		t.Fatalf("docs/exam-coverage.md practice track table wrong:\n%s", examDoc)
	}

	// Verify docs/architecture.md was left completely untouched.
	archBytes, err := os.ReadFile(filepath.Join(dir, "docs/architecture.md"))
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(archBytes), "v0.1.0 shipped with 12 scenarios.") {
		t.Fatalf("docs/architecture.md was unexpectedly modified: %s", string(archBytes))
	}

	// Hand-edit a count in README.md and prove --check fails!
	tampered := strings.Replace(readme, "**4 scenarios**", "**999 scenarios**", 1)
	writeFixtureFile(t, dir, "README.md", tampered)
	stdout.Reset()
	stderr.Reset()
	if code := run([]string{"--check", "--root", dir}, &stdout, &stderr); code != 1 {
		t.Fatalf("expected --check to fail after hand-editing count, got exit %d", code)
	}
	if !strings.Contains(stderr.String(), "999 scenarios") || !strings.Contains(stderr.String(), "4 scenarios") {
		t.Fatalf("expected diff to show tampered vs generated count, got:\n%s", stderr.String())
	}
}

func TestRenderScenarioNotesEscapesParentheses(t *testing.T) {
	t.Parallel()
	got := renderScenarioNotes(scenarioMeta{
		ID:       "k8s/networking/dns-storm",
		Fidelity: "simulated",
		Incident: &incidentMeta{
			SourceURL: "https://example.com/postmortems/Outage_(DNS)",
			Date:      "2024-12-11",
		},
	})
	want := "[simulated](fidelity.md), [incident (2024-12-11)](https://example.com/postmortems/Outage_%28DNS%29)"
	if got != want {
		t.Fatalf("renderScenarioNotes() = %q, want %q", got, want)
	}
}

func TestBlindReplayHidesIncidentAndStaysNeutral(t *testing.T) {
	t.Parallel()
	dir := makeFixtureRepo(t)
	writeFixtureFile(t, dir, "scenarios/k8s/networking/replay-01/scenario.yaml", `spec_version: 1
id: k8s/networking/replay-01
title: Incident replay 01
track: k8s
topic: networking
level: advanced
time_limit: 30m
type: fix
fidelity: approximated
fidelity_note: "Approximated on a single-node kind cluster rather than a multi-region fleet."
incident:
  source_url: https://example.com/postmortems/secret-real-world-outage
  date: "2024-07-19"
  summary: "Secret public postmortem summary that must not appear in docs."
exams:
  - sre/incident-response
`)
	var stdout, stderr bytes.Buffer
	if code := run([]string{"--root", dir}, &stdout, &stderr); code != 0 {
		t.Fatalf("docsgen failed with exit %d: %s", code, stderr.String())
	}
	scenBytes, err := os.ReadFile(filepath.Join(dir, "docs/scenarios.md"))
	if err != nil {
		t.Fatal(err)
	}
	scen := string(scenBytes)
	wantReplayRow := "| `k8s/networking/replay-01` | fix | advanced | 30m | kind | Incident replay 01 | [approximated](fidelity.md) |"
	if !strings.Contains(scen, wantReplayRow) {
		t.Fatalf("docs/scenarios.md missing neutral replay row %q:\n%s", wantReplayRow, scen)
	}
	for _, forbidden := range []string{"secret-real-world-outage", "2024-07-19", "Secret public postmortem"} {
		if strings.Contains(scen, forbidden) {
			t.Errorf("docs/scenarios.md leaked replay incident detail %q:\n%s", forbidden, scen)
		}
	}
	// Non-replay scenario must still retain its incident link.
	if !strings.Contains(scen, "[incident (2019-01-07)](https://example.com/postmortems/2019-01-07-dns)") {
		t.Errorf("non-replay scenario lost incident link:\n%s", scen)
	}
}

func TestErrorHandling(t *testing.T) {
	t.Parallel()

	t.Run("unknown flag", func(t *testing.T) {
		t.Parallel()
		var out, errBuf bytes.Buffer
		if code := run([]string{"--bogus"}, &out, &errBuf); code != 2 {
			t.Fatalf("expected exit 2, got %d", code)
		}
	})

	t.Run("unexpected positional arg", func(t *testing.T) {
		t.Parallel()
		var out, errBuf bytes.Buffer
		if code := run([]string{"extra"}, &out, &errBuf); code != 2 {
			t.Fatalf("expected exit 2, got %d", code)
		}
	})

	t.Run("missing root dir", func(t *testing.T) {
		t.Parallel()
		var out, errBuf bytes.Buffer
		if code := run([]string{"--root", filepath.Join(t.TempDir(), "does-not-exist")}, &out, &errBuf); code != 1 {
			t.Fatalf("expected exit 1, got %d", code)
		}
	})

	t.Run("malformed markers", func(t *testing.T) {
		t.Parallel()
		cat := &catalog{quizzes: map[string]quizMeta{}}
		cases := []struct {
			name    string
			content string
			wantErr string
		}{
			{"no markers", "plain markdown\n", "no generated region markers"},
			{"unterminated open", "<!-- gen:scenario-counts", "unterminated opening marker"},
			{"missing close", "<!-- gen:scenario-counts -->oops", "missing <!-- /gen -->"},
			{"unknown marker", "<!-- gen:does-not-exist -->x<!-- /gen -->", "unknown marker"},
		}
		for _, tc := range cases {
			t.Run(tc.name, func(t *testing.T) {
				t.Parallel()
				_, err := rewriteDoc("README.md", tc.content, cat)
				if err == nil || !strings.Contains(err.Error(), tc.wantErr) {
					t.Fatalf("expected error containing %q, got %v", tc.wantErr, err)
				}
			})
		}
	})

	t.Run("invalid yaml", func(t *testing.T) {
		t.Parallel()
		dir := makeFixtureRepo(t)
		writeFixtureFile(t, dir, "scenarios/k8s/config/missing-key/scenario.yaml", ":\n\tbad: [yaml\n")
		var out, errBuf bytes.Buffer
		if code := run([]string{"--root", dir}, &out, &errBuf); code != 1 {
			t.Fatalf("expected exit 1 for bad scenario yaml, got %d", code)
		}
	})

	t.Run("invalid quiz yaml", func(t *testing.T) {
		t.Parallel()
		dir := makeFixtureRepo(t)
		writeFixtureFile(t, dir, "quizzes/kcna.yaml", ":\n\tbad: [yaml\n")
		var out, errBuf bytes.Buffer
		if code := run([]string{"--root", dir}, &out, &errBuf); code != 1 {
			t.Fatalf("expected exit 1 for bad quiz yaml, got %d", code)
		}
	})
}

func TestSimpleDiffTruncation(t *testing.T) {
	t.Parallel()
	var a, b strings.Builder
	for range 30 {
		a.WriteString("old\n")
		b.WriteString("new\n")
	}
	diff := simpleDiff(a.String(), b.String())
	if !strings.Contains(diff, "more differences omitted") {
		t.Fatalf("expected truncation notice, got:\n%s", diff)
	}
}

package main

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/runbook-cloud/sevzero/internal/runtime"
	"github.com/runbook-cloud/sevzero/internal/scenario"
	"github.com/runbook-cloud/sevzero/internal/session"
)

func writeBlindScenarioFixture(t *testing.T, scenariosDir, id, title, symptom, runtimeName, level string, exams []string, extraYAML string) {
	t.Helper()
	parts := strings.Split(id, "/")
	dir := filepath.Join(scenariosDir, filepath.FromSlash(id))
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	var b strings.Builder
	b.WriteString("spec_version: 1\n")
	b.WriteString("id: " + id + "\n")
	b.WriteString("title: " + title + "\n")
	b.WriteString("description: Detailed spoiler description for " + title + " that must never show while blind.\n")
	if symptom != "" {
		b.WriteString("symptom: " + `"` + symptom + `"` + "\n")
	}
	b.WriteString("track: " + parts[0] + "\n")
	b.WriteString("topic: " + parts[1] + "\n")
	if level == "" {
		level = "intermediate"
	}
	b.WriteString("level: " + level + "\n")
	b.WriteString("time_limit: 15m\n")
	b.WriteString("type: fix\n")
	if runtimeName != "" {
		b.WriteString("runtime: " + runtimeName + "\n")
	}
	b.WriteString("hints:\n  - First diagnostic hint.\n")
	if len(exams) > 0 {
		b.WriteString("exams:\n")
		for _, ex := range exams {
			b.WriteString("  - " + ex + "\n")
		}
	}
	b.WriteString(extraYAML)

	if err := os.WriteFile(filepath.Join(dir, scenario.FileSpec), []byte(b.String()), 0o644); err != nil {
		t.Fatal(err)
	}
	for _, f := range []string{scenario.FileSetup, scenario.FileCheck, scenario.FileSolution} {
		if err := os.WriteFile(filepath.Join(dir, f), []byte("#!/usr/bin/env bash\nexit 0\n"), 0o755); err != nil {
			t.Fatal(err)
		}
	}
	effRuntime := runtimeName
	if effRuntime == "" {
		if parts[0] == scenario.TrackK8s {
			effRuntime = scenario.RuntimeKind
		} else {
			effRuntime = scenario.RuntimeDocker
		}
	}
	switch effRuntime {
	case scenario.RuntimeDocker:
		if err := os.WriteFile(filepath.Join(dir, scenario.FileDocker), []byte("FROM scratch\n"), 0o644); err != nil {
			t.Fatal(err)
		}
	case scenario.RuntimeKind:
		if err := os.WriteFile(filepath.Join(dir, scenario.FileCluster), []byte("kind: Cluster\n"), 0o644); err != nil {
			t.Fatal(err)
		}
		if err := os.MkdirAll(filepath.Join(dir, scenario.DirManifests), 0o755); err != nil {
			t.Fatal(err)
		}
	}
}

type blindLeakRuntime struct {
	fakeRuntime
	name       string
	startErr   error
	checkPass  bool
	checkOut   string
	lastBaseEn []string
}

func (r *blindLeakRuntime) Name() string {
	if r.name != "" {
		return r.name
	}
	return "fake"
}

func (r *blindLeakRuntime) Start(_ context.Context, spec *scenario.Spec, sess *session.Session) error {
	if r.startErr != nil {
		return r.startErr
	}
	r.lastBaseEn = runtime.BaseEnv(spec, sess)
	if r.name == scenario.RuntimeVM {
		sess.SetRuntime("driver", scenario.RuntimeVM)
		sess.SetRuntime("vm_instance", "sev-"+sess.ID)
	}
	return nil
}

func (r *blindLeakRuntime) Check(_ context.Context, spec *scenario.Spec, sess *session.Session, opts runtime.CheckOptions) (runtime.CheckResult, error) {
	if _, err := runtime.CheckEnv(spec, sess, opts); err != nil {
		return runtime.CheckResult{}, err
	}
	out := r.checkOut
	if out == "" {
		if r.checkPass {
			out = "PASS\n"
		} else {
			out = "FAIL: service probe still returning 503\n"
		}
	}
	return runtime.CheckResult{
		Passed:  r.checkPass,
		Output:  out,
		Elapsed: 2 * time.Minute,
	}, nil
}

func assertNoBlindLeak(t *testing.T, surface string, forbidden ...string) {
	t.Helper()
	low := strings.ToLower(surface)
	for _, f := range forbidden {
		if f == "" {
			continue
		}
		if strings.Contains(low, strings.ToLower(f)) {
			t.Errorf("blind output leaked %q:\n%s", f, surface)
		}
	}
}

func TestBlindEndToEndNoLeaksAcrossAllThreeRuntimes(t *testing.T) {
	cases := []struct {
		name        string
		id          string
		title       string
		topic       string
		runtimeName string
		examTag     string
		examArg     string
	}{
		{
			name:        "docker",
			id:          "linux/clandestine-disk/opaque-docker-fault",
			title:       "Opaque Docker Fault Title",
			topic:       "clandestine-disk",
			runtimeName: scenario.RuntimeDocker,
			examTag:     "sre/linux-troubleshooting",
			examArg:     "sre",
		},
		{
			name:        "kind",
			id:          "k8s/clandestine-net/opaque-kind-fault",
			title:       "Opaque Kind Fault Title",
			topic:       "clandestine-net",
			runtimeName: scenario.RuntimeKind,
			examTag:     "cka/troubleshooting",
			examArg:     "cka",
		},
		{
			name:        "vm",
			id:          "linux/clandestine-vm/opaque-vm-fault",
			title:       "Opaque VM Fault Title",
			topic:       "clandestine-vm",
			runtimeName: scenario.RuntimeVM,
			examTag:     "lfcs/operations-deployment",
			examArg:     "lfcs",
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			scenariosDir := t.TempDir()
			quizzesDir := t.TempDir()
			homeDir := t.TempDir()
			now := time.Date(2026, 7, 1, 14, 0, 0, 0, time.UTC)

			symptom := "Pager alert: user-facing requests in the ledger environment have been returning 503 for ten minutes."
			fidelityNote := "Sentinel fidelity note mentioning internal subsystem details for " + tc.topic + "."
			extraYAML := "fidelity: approximated\nfidelity_note: \"" + fidelityNote + "\"\n"
			writeBlindScenarioFixture(t, scenariosDir, tc.id, tc.title, symptom, tc.runtimeName, "intermediate", []string{tc.examTag}, extraYAML)

			rt := &blindLeakRuntime{name: tc.runtimeName, checkPass: false}
			var out, errBuf bytes.Buffer
			a := &app{
				opts:     &options{scenariosDir: scenariosDir, quizzesDir: quizzesDir, home: homeDir},
				out:      &out,
				err:      &errBuf,
				in:       strings.NewReader(""),
				clock:    func() time.Time { return now },
				randIntn: func(int) int { return 0 },
				runtimeFactory: func(context.Context, string) (runtime.Runtime, func(), error) {
					return rt, func() {}, nil
				},
			}
			shortName := tc.id[strings.LastIndexByte(tc.id, '/')+1:]
			forbidden := []string{tc.id, shortName, tc.title, tc.topic, "Detailed spoiler description", fidelityNote, "Sentinel fidelity note"}

			// 1. sev start --blind (0 args)
			startCmd := newStartCmd(a)
			startCmd.SilenceUsage = true
			startCmd.SilenceErrors = true
			startCmd.SetArgs([]string{"--blind", "--no-shell"})
			if err := startCmd.Execute(); err != nil {
				t.Fatalf("start --blind failed: %v", err)
			}
			startSurface := out.String() + "\n" + errBuf.String()
			if !strings.Contains(startSurface, "Blind drill") || !strings.Contains(startSurface, symptom) {
				t.Errorf("start --blind missing blind brief or symptom:\n%s", startSurface)
			}
			assertNoBlindLeak(t, startSurface, forbidden...)

			// BaseEnv must omit SEV_SCENARIO_ID.
			for _, kv := range rt.lastBaseEn {
				if strings.HasPrefix(kv, "SEV_SCENARIO_ID=") {
					t.Errorf("BaseEnv leaked SEV_SCENARIO_ID: %q", kv)
				}
			}

			// Verify blind session ID format.
			active, err := a.store().Active()
			if err != nil || len(active) != 1 || !strings.HasPrefix(active[0].ID, "blind-") {
				t.Fatalf("active sessions = %+v, err=%v", active, err)
			}
			sessID := active[0].ID

			// 2. Shell completions must never emit the hidden scenario ID.
			activeComps, _ := a.completeActiveScenarios(nil, nil, "")
			sessComps, _ := a.completeSessions(nil, nil, "")
			revComps, _ := a.completeReviewTargets(nil, nil, "")
			compSurface := strings.Join(append(append(activeComps, sessComps...), revComps...), "\n")
			if !strings.Contains(strings.Join(activeComps, "\n"), sessID) {
				t.Errorf("completeActiveScenarios did not emit blind session ID %q: %v", sessID, activeComps)
			}
			assertNoBlindLeak(t, compSurface, forbidden...)

			// 3. sev list (active sessions footer must mask hidden blind session).
			out.Reset()
			errBuf.Reset()
			listCmd := newListCmd(a)
			listCmd.SilenceUsage = true
			listCmd.SilenceErrors = true
			if err := listCmd.Execute(); err != nil {
				t.Fatalf("list failed: %v", err)
			}
			activeIdx := strings.Index(out.String(), "Active sessions:")
			if activeIdx < 0 {
				t.Fatalf("list missing Active sessions section:\n%s", out.String())
			}
			activeFooter := out.String()[activeIdx:]
			if !strings.Contains(activeFooter, sessID) || !strings.Contains(activeFooter, "<blind>") {
				t.Errorf("list Active sessions footer missing blind masking:\n%s", activeFooter)
			}
			assertNoBlindLeak(t, activeFooter, forbidden...)

			// 4. sev check (FAIL) must not leak scenario identity.
			out.Reset()
			errBuf.Reset()
			checkCmd := newCheckCmd(a)
			checkCmd.SilenceUsage = true
			checkCmd.SilenceErrors = true
			if err := checkCmd.Execute(); err == nil {
				t.Fatal("expected failed check exit error")
			}
			checkSurface := out.String() + "\n" + errBuf.String()
			assertNoBlindLeak(t, checkSurface, forbidden...)

			// 5. sev history (text, JSON, and --exam) must mask unrevealed blind run.
			for _, histArgs := range [][]string{nil, {"--json"}, {"--exam", tc.examArg}} {
				out.Reset()
				errBuf.Reset()
				histCmd := newHistoryCmd(a)
				histCmd.SilenceUsage = true
				histCmd.SilenceErrors = true
				histCmd.SetArgs(histArgs)
				if err := histCmd.Execute(); err != nil {
					t.Fatalf("history %v failed: %v", histArgs, err)
				}
				assertNoBlindLeak(t, out.String()+"\n"+errBuf.String(), forbidden...)
			}

			// 6. sev exam <track> must keep the scenario untried ([ ]) while unrevealed.
			out.Reset()
			errBuf.Reset()
			examCmd := newExamCmd(a)
			examCmd.SilenceUsage = true
			examCmd.SilenceErrors = true
			examCmd.SetArgs([]string{tc.examArg})
			if err := examCmd.Execute(); err != nil {
				t.Fatalf("exam %s failed: %v", tc.examArg, err)
			}
			if !strings.Contains(out.String(), "[ ] scenario "+tc.id) || strings.Contains(out.String(), "[~] scenario") {
				t.Errorf("sev exam %s leaked failed unrevealed blind check as [~]:\n%s", tc.examArg, out.String())
			}

			// 7. sev review must refuse unrevealed blind session without leaking identity.
			out.Reset()
			errBuf.Reset()
			revCmd := newReviewCmd(a)
			revCmd.SilenceUsage = true
			revCmd.SilenceErrors = true
			revErr := revCmd.Execute()
			if revErr == nil || !strings.Contains(revErr.Error(), "sev reveal") {
				t.Fatalf("review on hidden blind session = %v, want refusal mentioning sev reveal", revErr)
			}
			assertNoBlindLeak(t, revErr.Error()+"\n"+out.String()+"\n"+errBuf.String(), forbidden...)

			// 8. sev stop must mask hidden blind session.
			out.Reset()
			errBuf.Reset()
			stopCmd := newStopCmd(a)
			stopCmd.SilenceUsage = true
			stopCmd.SilenceErrors = true
			if err := stopCmd.Execute(); err != nil {
				t.Fatalf("stop failed: %v", err)
			}
			stopSurface := out.String() + "\n" + errBuf.String()
			if !strings.Contains(stopSurface, sessID+" (<blind>)") {
				t.Errorf("stop output missing masked blind session:\n%s", stopSurface)
			}
			assertNoBlindLeak(t, stopSurface, forbidden...)
		})
	}
}

func TestBlindStartFiltersAndRejections(t *testing.T) {
	scenariosDir := t.TempDir()
	homeDir := t.TempDir()
	now := time.Date(2026, 7, 1, 14, 0, 0, 0, time.UTC)

	writeBlindScenarioFixture(t, scenariosDir, "linux/disk/one-linux", "Linux Disk Issue",
		"Pager alert: filesystem saturation observed on host alpha.", scenario.RuntimeDocker, "beginner",
		[]string{"lfcs/storage", "sre/linux-troubleshooting"}, "")
	writeBlindScenarioFixture(t, scenariosDir, "k8s/networking/two-k8s", "K8s Net Issue",
		"Pager alert: requests in namespace ledger are timing out.", scenario.RuntimeKind, "advanced",
		[]string{"cka/troubleshooting", "sre/networking"}, "")
	writeBlindScenarioFixture(t, scenariosDir, "k8s/workloads/no-symptom", "No Symptom Scenario",
		"", scenario.RuntimeKind, "beginner",
		[]string{"cka/workloads-and-scheduling"}, "")

	newAppInstance := func() (*app, *bytes.Buffer) {
		var out bytes.Buffer
		rt := &blindLeakRuntime{name: "fake"}
		return &app{
			opts:     &options{scenariosDir: scenariosDir, quizzesDir: t.TempDir(), home: homeDir},
			out:      &out,
			err:      &out,
			in:       strings.NewReader(""),
			clock:    func() time.Time { return now },
			randIntn: func(int) int { return 0 },
			runtimeFactory: func(context.Context, string) (runtime.Runtime, func(), error) {
				return rt, func() {}, nil
			},
		}, &out
	}

	// Explicit --blind on a scenario without symptom must fail (never fall back to description).
	a, _ := newAppInstance()
	cmd := newStartCmd(a)
	cmd.SetArgs([]string{"--blind", "--no-shell", "k8s/workloads/no-symptom"})
	if err := cmd.Execute(); err == nil || !strings.Contains(err.Error(), "blind-mode symptom") {
		t.Fatalf("start --blind without symptom = %v", err)
	}

	// Validation errors for missing args or mismatched flags.
	for _, tc := range []struct {
		args    []string
		wantErr string
	}{
		{nil, "scenario argument is required"},
		{[]string{"--track", "sre", "k8s/networking/two-k8s"}, "require --blind"},
		{[]string{"--blind", "--track", "sre", "k8s/networking/two-k8s"}, "cannot be combined"},
		{[]string{"--blind", "--level", "expert"}, "invalid --level"},
		{[]string{"--blind", "--track", "bogus"}, "invalid --track"},
		{[]string{"--blind", "--track", "kcna"}, "multiple-choice"},
		{[]string{"--blind", "--domain", "bogus/slug"}, "invalid --domain"},
		{[]string{"--blind", "--level", "intermediate"}, "no blind-mode scenarios match"},
	} {
		a, _ := newAppInstance()
		cmd := newStartCmd(a)
		cmd.SetArgs(tc.args)
		if err := cmd.Execute(); err == nil || !strings.Contains(err.Error(), tc.wantErr) {
			t.Errorf("start %v = %v, want substring %q", tc.args, err, tc.wantErr)
		}
	}

	// Filter combinations: --track, --domain (bare and exam/slug), --level.
	for _, tc := range []struct {
		name   string
		domain string
		level  string
		track  string
		wantID string
	}{
		{"track linux", "", "", "linux", "linux/disk/one-linux"},
		{"track k8s", "", "", "k8s", "k8s/networking/two-k8s"},
		{"track cka", "", "", "cka", "k8s/networking/two-k8s"},
		{"track sre + domain bare", "linux-troubleshooting", "", "sre", "linux/disk/one-linux"},
		{"domain exam/slug", "sre/networking", "", "", "k8s/networking/two-k8s"},
		{"domain bare topic", "disk", "", "", "linux/disk/one-linux"},
		{"level advanced", "", "advanced", "", "k8s/networking/two-k8s"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			a, _ := newAppInstance()
			spec, err := a.pickBlindScenario(tc.domain, tc.level, tc.track)
			if err != nil {
				t.Fatalf("pickBlindScenario: %v", err)
			}
			if spec.ID != tc.wantID {
				t.Errorf("picked %q, want %q", spec.ID, tc.wantID)
			}
		})
	}

	// Mark one-linux as passed and ensure --track linux rejects as already passed.
	if err := a.store().Record(session.Record{
		At: now, Event: "check", SessionID: "prev-1", ScenarioID: "linux/disk/one-linux",
		Passed: boolPtr(true), Blind: true,
	}); err != nil {
		t.Fatal(err)
	}
	if _, err := a.pickBlindScenario("", "", "linux"); err == nil || !strings.Contains(err.Error(), "already been passed") {
		t.Fatalf("pickBlindScenario after pass = %v, want already been passed", err)
	}
}

func TestBlindCheckPassAndRevealLifecycle(t *testing.T) {
	scenariosDir := t.TempDir()
	homeDir := t.TempDir()
	now := time.Date(2026, 7, 1, 14, 0, 0, 0, time.UTC)

	incidentURL := "https://example.com/postmortems/blind-pass"
	incidentSummary := "Service degradation caused by an upstream retry feedback loop."
	fidelityNote := "Approximated on a single-node kind cluster instead of a multi-zone deployment."
	writeBlindScenarioFixture(t, scenariosDir, "k8s/networking/blind-pass-case", "Blind Pass Case",
		"Pager alert: requests to the ledger backend are failing intermittently.",
		scenario.RuntimeKind, "advanced", []string{"sre/networking"},
		"fidelity: approximated\nfidelity_note: \""+fidelityNote+"\"\n"+
			"incident:\n  source_url: "+incidentURL+"\n  date: \"2024-05-01\"\n  summary: \""+incidentSummary+"\"\n",
	)

	t.Run("check pass reveals id title and incident", func(t *testing.T) {
		h := t.TempDir()
		rt := &blindLeakRuntime{name: scenario.RuntimeKind, checkPass: true}
		var out bytes.Buffer
		a := &app{
			opts:  &options{scenariosDir: scenariosDir, quizzesDir: t.TempDir(), home: h},
			out:   &out,
			err:   &out,
			clock: func() time.Time { return now },
			runtimeFactory: func(context.Context, string) (runtime.Runtime, func(), error) {
				return rt, func() {}, nil
			},
		}
		if err := a.startScenario(context.Background(), "k8s/networking/blind-pass-case", true, true, true); err != nil {
			t.Fatal(err)
		}
		out.Reset()
		chk := newCheckCmd(a)
		if err := chk.Execute(); err != nil {
			t.Fatalf("check pass: %v", err)
		}
		got := out.String()
		for _, want := range []string{"PASSED", "Scenario revealed: k8s/networking/blind-pass-case — Blind Pass Case", "Fidelity note: " + fidelityNote, "Further reading:", incidentSummary, incidentURL} {
			if !strings.Contains(got, want) {
				t.Errorf("check pass output missing %q:\n%s", want, got)
			}
		}
		active, _ := a.store().Active()
		if len(active) != 1 || !active[0].Revealed || active[0].IsHidden() {
			t.Errorf("session not marked revealed after pass: %+v", active)
		}
		records, _ := a.store().Records()
		foundBlindCheck := false
		for _, r := range records {
			if r.Event == "check" && r.Blind && r.Passed != nil && *r.Passed {
				foundBlindCheck = true
			}
		}
		if !foundBlindCheck {
			t.Errorf("missing Blind:true check record: %+v", records)
		}
	})

	t.Run("sev reveal reveals details without incident and records reveal event", func(t *testing.T) {
		rt := &blindLeakRuntime{name: scenario.RuntimeKind, checkPass: false}
		var out bytes.Buffer
		a := &app{
			opts:  &options{scenariosDir: scenariosDir, quizzesDir: t.TempDir(), home: homeDir},
			out:   &out,
			err:   &out,
			clock: func() time.Time { return now },
			runtimeFactory: func(context.Context, string) (runtime.Runtime, func(), error) {
				return rt, func() {}, nil
			},
		}
		if err := a.startScenario(context.Background(), "k8s/networking/blind-pass-case", true, true, true); err != nil {
			t.Fatal(err)
		}
		// Hint records Blind: true.
		out.Reset()
		hintCmd := newHintCmd(a)
		if err := hintCmd.Execute(); err != nil {
			t.Fatalf("hint: %v", err)
		}

		// Reveal active blind session.
		out.Reset()
		revCmd := newRevealCmd(a)
		if err := revCmd.Execute(); err != nil {
			t.Fatalf("reveal: %v", err)
		}
		got := out.String()
		for _, want := range []string{
			"ID:    k8s/networking/blind-pass-case",
			"Title: Blind Pass Case",
			"Topic: networking",
			"Level: advanced",
			"Exams: sre/networking",
			"Fidelity note: " + fidelityNote,
			"Detailed spoiler description",
		} {
			if !strings.Contains(got, want) {
				t.Errorf("reveal output missing %q:\n%s", want, got)
			}
		}
		// Incident must remain held back for post-pass review.
		if strings.Contains(got, incidentURL) || strings.Contains(got, incidentSummary) {
			t.Errorf("sev reveal leaked incident before pass:\n%s", got)
		}

		records, _ := a.store().Records()
		var hasHintBlind, hasRevealBlind bool
		for _, r := range records {
			if r.Event == "hint" && r.Blind {
				hasHintBlind = true
			}
			if r.Event == "reveal" && r.Blind {
				hasRevealBlind = true
			}
		}
		if !hasHintBlind || !hasRevealBlind {
			t.Errorf("expected Blind:true hint and reveal records, got %+v", records)
		}

		// Error cases: no unrevealed blind sessions left, and non-blind session rejected.
		out.Reset()
		revCmd2 := newRevealCmd(a)
		if err := revCmd2.Execute(); err == nil || !strings.Contains(err.Error(), "no unrevealed blind session") {
			t.Fatalf("reveal with none hidden = %v", err)
		}
		nonBlind, _ := a.store().Create("k8s/networking/blind-pass-case", scenario.TrackK8s, 15*time.Minute)
		revCmd3 := newRevealCmd(a)
		revCmd3.SetArgs([]string{nonBlind.ID})
		if err := revCmd3.Execute(); err == nil || !strings.Contains(err.Error(), "not a blind drill") {
			t.Fatalf("reveal on non-blind session = %v", err)
		}

		// Stopped hidden blind session is found by zero-arg sev reveal.
		stoppedBlind, _ := a.store().CreateBlind("k8s/networking/blind-pass-case", scenario.TrackK8s, 15*time.Minute)
		_ = a.store().Stop(stoppedBlind)
		out.Reset()
		revCmd4 := newRevealCmd(a)
		if err := revCmd4.Execute(); err != nil {
			t.Fatalf("reveal latest stopped blind session: %v", err)
		}
		if !strings.Contains(out.String(), stoppedBlind.ID) {
			t.Errorf("expected stopped blind session %s revealed, got:\n%s", stoppedBlind.ID, out.String())
		}
	})

	t.Run("check pass prints incident after explicit reveal", func(t *testing.T) {
		h := t.TempDir()
		rt := &blindLeakRuntime{name: scenario.RuntimeKind, checkPass: true}
		var out bytes.Buffer
		a := &app{
			opts:  &options{scenariosDir: scenariosDir, quizzesDir: t.TempDir(), home: h},
			out:   &out,
			err:   &out,
			clock: func() time.Time { return now },
			runtimeFactory: func(context.Context, string) (runtime.Runtime, func(), error) {
				return rt, func() {}, nil
			},
		}
		if err := a.startScenario(context.Background(), "k8s/networking/blind-pass-case", true, true, true); err != nil {
			t.Fatal(err)
		}
		out.Reset()
		if err := newRevealCmd(a).Execute(); err != nil {
			t.Fatalf("reveal: %v", err)
		}
		out.Reset()
		if err := newCheckCmd(a).Execute(); err != nil {
			t.Fatalf("check pass after reveal: %v", err)
		}
		got := out.String()
		if strings.Contains(got, "Scenario revealed:") {
			t.Errorf("check pass after explicit reveal should not repeat Scenario revealed header:\n%s", got)
		}
		for _, want := range []string{"PASSED", "Further reading:", incidentSummary, incidentURL} {
			if !strings.Contains(got, want) {
				t.Errorf("check pass after explicit reveal missing %q:\n%s", want, got)
			}
		}
	})

	t.Run("reveal does not mutate session when scenario cannot be loaded", func(t *testing.T) {
		h := t.TempDir()
		var out bytes.Buffer
		a := &app{
			opts:  &options{scenariosDir: t.TempDir(), quizzesDir: t.TempDir(), home: h},
			out:   &out,
			err:   &out,
			clock: func() time.Time { return now },
		}
		sess, err := a.store().CreateBlind("k8s/networking/missing-scenario", scenario.TrackK8s, 15*time.Minute)
		if err != nil {
			t.Fatal(err)
		}
		revErr := newRevealCmd(a).Execute()
		if revErr == nil {
			t.Fatal("expected reveal error when scenario is missing")
		}
		assertNoBlindLeak(t, revErr.Error(), "missing-scenario", "networking")
		reloaded, err := a.store().Load(sess.ID)
		if err != nil {
			t.Fatal(err)
		}
		if reloaded.Revealed {
			t.Error("session was marked Revealed=true despite scenario load failure")
		}
		records, err := a.store().Records()
		if err != nil {
			t.Fatal(err)
		}
		for _, r := range records {
			if r.Event == "reveal" {
				t.Errorf("unexpected reveal record written on failed reveal: %+v", r)
			}
		}
	})
}

func TestBlindMockInterviewAndSRE(t *testing.T) {
	scenariosDir := t.TempDir()
	homeDir := t.TempDir()
	now := time.Date(2026, 7, 1, 14, 0, 0, 0, time.UTC)

	writeBlindScenarioFixture(t, scenariosDir, "linux/secret-linux/blind-one", "Blind Linux Title",
		"Pager alert: host batch processing has stalled.", scenario.RuntimeDocker, "intermediate",
		[]string{"sre/linux-troubleshooting"}, "")
	writeBlindScenarioFixture(t, scenariosDir, "k8s/secret-k8s/blind-two", "Blind K8s Title",
		"Pager alert: cluster requests are returning errors.", scenario.RuntimeKind, "intermediate",
		[]string{"sre/networking"}, "")
	writeBlindScenarioFixture(t, scenariosDir, "k8s/secret-plain/no-symptom-item", "Non Blind Item",
		"", scenario.RuntimeKind, "intermediate",
		[]string{"sre/delivery"}, "")

	rt := &blindLeakRuntime{name: scenario.RuntimeDocker}
	var out bytes.Buffer
	a := &app{
		opts:  &options{scenariosDir: scenariosDir, quizzesDir: t.TempDir(), home: homeDir},
		out:   &out,
		err:   &out,
		clock: func() time.Time { return now },
		runtimeFactory: func(context.Context, string) (runtime.Runtime, func(), error) {
			return rt, func() {}, nil
		},
	}

	// Start blind interview drill.
	cmd := newMockCmd(a)
	cmd.SetArgs([]string{"interview", "--blind", "--minutes", "40", "--seed", "7"})
	if err := cmd.Execute(); err != nil {
		t.Fatalf("mock interview --blind: %v", err)
	}
	got := out.String()
	if !strings.Contains(got, "<blind>") {
		t.Fatalf("mock interview --blind did not mask playlist:\n%s", got)
	}
	assertNoBlindLeak(t, got, "blind-one", "blind-two", "secret-linux", "secret-k8s", "no-symptom-item")

	// mock next starts first blind scenario without leaking its ID or domain.
	out.Reset()
	nextCmd := newMockCmd(a)
	nextCmd.SetArgs([]string{"next", "--no-shell"})
	if err := nextCmd.Execute(); err != nil {
		t.Fatalf("mock next (blind): %v", err)
	}
	nextOut := out.String()
	if !strings.Contains(nextOut, "Blind drill") || !strings.Contains(nextOut, "(15m, blind)") {
		t.Errorf("mock next missing blind drill output:\n%s", nextOut)
	}
	assertNoBlindLeak(t, nextOut, "blind-one", "blind-two", "secret-linux", "secret-k8s")

	// Calling mock next again while running must return masked already-running error.
	out.Reset()
	nextAgain := newMockCmd(a)
	nextAgain.SetArgs([]string{"next", "--no-shell"})
	err := nextAgain.Execute()
	if err == nil || !strings.Contains(err.Error(), "next blind scenario is already running") {
		t.Fatalf("second mock next err = %v", err)
	}
	assertNoBlindLeak(t, err.Error(), "blind-one", "blind-two", "secret-linux", "secret-k8s")

	// Ending the sitting unmasks all items in the final report.
	out.Reset()
	endCmd := newMockCmd(a)
	endCmd.SetArgs([]string{"--end"})
	if err := endCmd.Execute(); err != nil {
		t.Fatalf("mock --end: %v", err)
	}
	if !strings.Contains(out.String(), "linux/secret-linux/blind-one") || !strings.Contains(out.String(), "k8s/secret-k8s/blind-two") {
		t.Errorf("ended blind sitting did not reveal final playlist:\n%s", out.String())
	}

	// Start blind SRE track sitting.
	out.Reset()
	sreCmd := newMockCmd(a)
	sreCmd.SetArgs([]string{"sre", "--blind", "--minutes", "40", "--seed", "7"})
	if err := sreCmd.Execute(); err != nil {
		t.Fatalf("mock sre --blind: %v", err)
	}
	assertNoBlindLeak(t, out.String(), "blind-one", "blind-two", "secret-linux", "secret-k8s", "delivery")

	// Ending the blind SRE sitting uses blind-eligible wording for missing domains.
	out.Reset()
	endSRE := newMockCmd(a)
	endSRE.SetArgs([]string{"--end"})
	if err := endSRE.Execute(); err != nil {
		t.Fatalf("mock sre --end: %v", err)
	}
	if !strings.Contains(out.String(), "no blind-eligible scenario") {
		t.Errorf("ended blind sitting missing blind-eligible wording:\n%s", out.String())
	}
}

func TestBlindScenarioForAndWarmClusterMasking(t *testing.T) {
	scenariosDir := t.TempDir()
	homeDir := t.TempDir()
	now := time.Date(2026, 7, 1, 14, 0, 0, 0, time.UTC)

	writeBlindScenarioFixture(t, scenariosDir, "k8s/control-plane/secret-cp", "Secret CP Fault",
		"Pager alert: cluster management operations are timing out.", scenario.RuntimeKind, "advanced",
		[]string{"sre/control-plane"}, "")

	// scenarioFor error masking when hidden blind session points to missing scenario.
	var out bytes.Buffer
	a := &app{
		opts:  &options{scenariosDir: t.TempDir(), quizzesDir: t.TempDir(), home: homeDir},
		out:   &out,
		err:   &out,
		clock: func() time.Time { return now },
	}
	hiddenSess := &session.Session{ID: "blind-deadbeef", ScenarioID: "k8s/control-plane/secret-cp", Blind: true}
	_, err := a.scenarioFor(hiddenSess)
	if err == nil {
		t.Fatal("expected scenarioFor error for missing scenario")
	}
	assertNoBlindLeak(t, err.Error(), "secret-cp", "control-plane")

	// Warm cluster skip message must mask scenario ID and control-plane reason when blind.
	a.opts.scenariosDir = scenariosDir
	warmRT := &fakeRuntime{}
	a.runtimeFactory = func(context.Context, string) (runtime.Runtime, func(), error) {
		return warmRT, func() {}, nil
	}
	mockCmd := newMockCmd(a)
	mockCmd.SetArgs([]string{"sre", "--blind", "--warm", "--minutes", "30", "--seed", "1"})
	if err := mockCmd.Execute(); err != nil {
		t.Fatalf("mock sre --blind --warm: %v", err)
	}
	out.Reset()
	nextCmd := newMockCmd(a)
	nextCmd.SetArgs([]string{"next", "--no-shell"})
	if err := nextCmd.Execute(); err != nil {
		t.Fatalf("mock next on control-plane warm blind: %v", err)
	}
	if !strings.Contains(out.String(), "Warm cluster skipped; starting isolated environment.") {
		t.Errorf("expected generic warm skip message, got:\n%s", out.String())
	}
	assertNoBlindLeak(t, out.String(), "secret-cp", "control-plane", "Secret CP Fault")

	// Blind lookup error must not leak the scenario reference.
	if err := a.startScenario(context.Background(), "k8s/control-plane/does-not-exist", true, true, true); err == nil {
		t.Fatal("expected blind lookup error")
	} else {
		assertNoBlindLeak(t, err.Error(), "does-not-exist", "control-plane")
	}

	// Blind isolated startup error must not leak underlying runtime error details.
	failRT := &blindLeakRuntime{startErr: errors.New("docker build failed for /scenarios/k8s/control-plane/secret-cp")}
	a.runtimeFactory = func(context.Context, string) (runtime.Runtime, func(), error) {
		return failRT, func() {}, nil
	}
	if err := a.startScenario(context.Background(), "k8s/control-plane/secret-cp", true, true, true); err == nil {
		t.Fatal("expected blind isolated startup error")
	} else {
		if !strings.Contains(err.Error(), "environment startup failed") {
			t.Errorf("unexpected blind startup error: %v", err)
		}
		assertNoBlindLeak(t, err.Error(), "secret-cp", "control-plane", "docker build failed")
	}
}

func TestListJSONOmitsIncidentForBlindReplays(t *testing.T) {
	scenariosDir := t.TempDir()
	writeBlindScenarioFixture(t, scenariosDir, "k8s/networking/replay-01", "Incident replay 01",
		"Pager alert: service traffic has degraded across namespace ledger.", scenario.RuntimeKind, "advanced",
		[]string{"sre/incident-response"},
		"incident:\n  source_url: https://example.com/postmortems/secret-replay\n  date: \"2024-07-19\"\n  summary: \"Secret replay postmortem summary.\"\n",
	)
	writeBlindScenarioFixture(t, scenariosDir, "k8s/networking/public-incident", "Public Incident",
		"Pager alert: public incident symptom.", scenario.RuntimeKind, "advanced",
		[]string{"sre/incident-response"},
		"incident:\n  source_url: https://example.com/postmortems/public-one\n  date: \"2024-01-02\"\n  summary: \"Public postmortem summary shown in list json.\"\n",
	)

	var out bytes.Buffer
	a := &app{
		opts: &options{scenariosDir: scenariosDir, quizzesDir: t.TempDir(), home: t.TempDir()},
		out:  &out,
		err:  &out,
	}
	cmd := newListCmd(a)
	cmd.SetArgs([]string{"--json"})
	if err := cmd.Execute(); err != nil {
		t.Fatalf("list --json: %v", err)
	}
	if strings.Contains(out.String(), "secret-replay") || strings.Contains(out.String(), "Secret replay postmortem") {
		t.Errorf("list --json leaked replay incident:\n%s", out.String())
	}

	var items []scenarioJSON
	if err := json.Unmarshal(out.Bytes(), &items); err != nil {
		t.Fatalf("invalid json: %v", err)
	}
	byID := map[string]scenarioJSON{}
	for _, it := range items {
		byID[it.ID] = it
	}
	if byID["k8s/networking/replay-01"].Incident != nil {
		t.Errorf("replay-01 Incident = %+v, want nil", byID["k8s/networking/replay-01"].Incident)
	}
	if byID["k8s/networking/public-incident"].Incident == nil {
		t.Errorf("public-incident Incident = nil, want non-nil")
	}
}

package main

import (
	"bytes"
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/runbook-cloud/sevzero/internal/debrief"
	"github.com/runbook-cloud/sevzero/internal/runtime"
	"github.com/runbook-cloud/sevzero/internal/scenario"
	"github.com/runbook-cloud/sevzero/internal/session"
)

const testDebriefYAML = `spec_version: 1
model_answer: |
  The fixture workload stopped serving requests because its config port drifted
  after reload and broke readiness probes across every pod.
checklist:
  root_cause: "Identified the drifted listener port in the fixture workload configuration."
  evidence: "Readiness probe failures and socket listener output proved the port mismatch."
  ruled_out: "Ruled out network policies by verifying direct loopback probe failures."
  mitigation: "Restored the expected port in configuration and confirmed probe recovery."
  prevention: "Validate rendered config in CI and alert on sustained probe failures."
`

func writeFixtureDebrief(t *testing.T, scenariosDir, id string) {
	t.Helper()
	p := filepath.Join(scenariosDir, filepath.FromSlash(id), scenario.FileDebrief)
	if err := os.WriteFile(p, []byte(testDebriefYAML), 0o644); err != nil {
		t.Fatal(err)
	}
}

func TestCheckPromptsDebriefOnlyWhenFileExistsAndPassed(t *testing.T) {
	scenariosDir := t.TempDir()
	now := time.Date(2026, 7, 2, 10, 0, 0, 0, time.UTC)

	writeBlindScenarioFixture(t, scenariosDir, "linux/disk/with-debrief", "With Debrief",
		"Pager alert: host storage checks are failing in the sandbox.", scenario.RuntimeDocker, "intermediate",
		[]string{"sre/linux-troubleshooting"}, "")
	writeFixtureDebrief(t, scenariosDir, "linux/disk/with-debrief")

	writeBlindScenarioFixture(t, scenariosDir, "linux/disk/without-debrief", "Without Debrief",
		"Pager alert: host storage checks are failing in another sandbox.", scenario.RuntimeDocker, "intermediate",
		[]string{"sre/linux-troubleshooting"}, "")

	runCheck := func(t *testing.T, id string, pass bool) (string, string) {
		t.Helper()
		home := t.TempDir()
		rt := &blindLeakRuntime{name: scenario.RuntimeDocker, checkPass: pass}
		var out bytes.Buffer
		a := &app{
			opts:  &options{scenariosDir: scenariosDir, quizzesDir: t.TempDir(), home: home},
			out:   &out,
			err:   &out,
			clock: func() time.Time { return now },
			runtimeFactory: func(context.Context, string) (runtime.Runtime, func(), error) {
				return rt, func() {}, nil
			},
		}
		if err := a.startScenario(context.Background(), id, true, true, true); err != nil {
			t.Fatal(err)
		}
		active, err := a.store().Active()
		if err != nil || len(active) != 1 {
			t.Fatalf("active sessions = %d (err=%v), want 1", len(active), err)
		}
		sessID := active[0].ID
		out.Reset()
		cmd := newCheckCmd(a)
		cmd.SilenceUsage = true
		cmd.SilenceErrors = true
		err = cmd.Execute()
		if pass && err != nil {
			t.Fatalf("check pass err = %v", err)
		}
		if !pass && err == nil {
			t.Fatal("check fail unexpectedly succeeded")
		}
		return out.String(), sessID
	}

	if got, sessID := runCheck(t, "linux/disk/with-debrief", true); !strings.Contains(got, "Run 'sev debrief "+sessID+"' to record your root-cause debrief.") {
		t.Errorf("passed check with debrief.yaml missing prompt for session %s:\n%s", sessID, got)
	}
	if got, _ := runCheck(t, "linux/disk/with-debrief", false); strings.Contains(got, "sev debrief") {
		t.Errorf("failed check unexpectedly printed debrief prompt:\n%s", got)
	}
	if got, _ := runCheck(t, "linux/disk/without-debrief", true); strings.Contains(got, "sev debrief") {
		t.Errorf("passed check without debrief.yaml unexpectedly printed debrief prompt:\n%s", got)
	}
}

func TestDebriefEndToEndAndSRESolidProgression(t *testing.T) {
	scenariosDir := t.TempDir()
	quizzesDir := t.TempDir()
	homeDir := t.TempDir()
	now := time.Date(2026, 7, 2, 12, 0, 0, 0, time.UTC)

	const (
		scID          = "k8s/networking/debrief-target"
		incidentURL   = "https://example.com/postmortems/debrief-fixture"
		incidentBrief = "Fixture postmortem summary shown only after debrief completes."
	)
	writeBlindScenarioFixture(t, scenariosDir, scID, "Debrief Target",
		"Pager alert: requests to the ledger service are failing readiness probes.",
		scenario.RuntimeKind, "intermediate", []string{"sre/networking"},
		"incident:\n  source_url: "+incidentURL+"\n  date: \"2025-02-01\"\n  summary: \""+incidentBrief+"\"\n",
	)
	writeFixtureDebrief(t, scenariosDir, scID)

	rt := &blindLeakRuntime{name: scenario.RuntimeKind, checkPass: true}
	var out bytes.Buffer
	a := &app{
		opts:  &options{scenariosDir: scenariosDir, quizzesDir: quizzesDir, home: homeDir},
		out:   &out,
		err:   &out,
		in:    strings.NewReader(""),
		clock: func() time.Time { return now },
		runtimeFactory: func(context.Context, string) (runtime.Runtime, func(), error) {
			return rt, func() {}, nil
		},
	}

	// Start blind and pass check cleanly.
	if err := a.startScenario(context.Background(), scID, true, true, true); err != nil {
		t.Fatal(err)
	}
	active, _ := a.store().Active()
	if len(active) != 1 {
		t.Fatalf("expected 1 active session, got %d", len(active))
	}
	sess := active[0]

	out.Reset()
	if err := newCheckCmd(a).Execute(); err != nil {
		t.Fatalf("check pass: %v", err)
	}

	// Before debrief: sre scorecard marks scenario as tried ([~]), 0 of 1 solid.
	out.Reset()
	examBefore := newExamCmd(a)
	examBefore.SetArgs([]string{"sre"})
	if err := examBefore.Execute(); err != nil {
		t.Fatalf("exam sre before debrief: %v", err)
	}
	if !strings.Contains(out.String(), "0 of 1 solid") || !strings.Contains(out.String(), "[~] scenario "+scID) {
		t.Errorf("exam sre before debrief unexpected:\n%s", out.String())
	}

	// Run sev debrief with 3/5 first (fails pass threshold -> stays [~]).
	out.Reset()
	a.in = strings.NewReader("a1\na2\na3\na4\na5\ny\ny\ny\nn\nn\n")
	if err := newDebriefCmd(a).Execute(); err != nil {
		t.Fatalf("debrief 3/5: %v", err)
	}
	got3 := out.String()
	for _, want := range []string{
		"Debrief: Debrief Target (" + scID + ")",
		"Model answer:",
		"Debrief score: 3/5",
		"Further reading:",
		incidentBrief,
		incidentURL,
	} {
		if !strings.Contains(got3, want) {
			t.Errorf("debrief 3/5 missing %q:\n%s", want, got3)
		}
	}

	out.Reset()
	examAfter3 := newExamCmd(a)
	examAfter3.SetArgs([]string{"sre"})
	if err := examAfter3.Execute(); err != nil {
		t.Fatalf("exam sre after 3/5 debrief: %v", err)
	}
	if !strings.Contains(out.String(), "0 of 1 solid") || !strings.Contains(out.String(), "[~] scenario "+scID) {
		t.Errorf("exam sre after 3/5 should remain tried:\n%s", out.String())
	}

	// Run sev debrief again targeting the session explicitly with 4/5 -> becomes solid ([x])!
	out.Reset()
	a.in = strings.NewReader("root\nevidence\nruled out\nmitigation\nprevention\ny\ny\ny\ny\nn\n")
	deb4 := newDebriefCmd(a)
	deb4.SetArgs([]string{sess.ID})
	if err := deb4.Execute(); err != nil {
		t.Fatalf("debrief 4/5: %v", err)
	}

	records, err := a.store().Records()
	if err != nil {
		t.Fatal(err)
	}
	var debriefs []session.Record
	for _, r := range records {
		if r.Event == "debrief" {
			debriefs = append(debriefs, r)
		}
	}
	if len(debriefs) != 2 {
		t.Fatalf("got %d debrief records, want 2: %+v", len(debriefs), debriefs)
	}
	if debriefs[0].Passed == nil || *debriefs[0].Passed || debriefs[0].Detail != "3/5" || !debriefs[0].Blind || debriefs[0].SessionID != sess.ID {
		t.Errorf("first debrief record = %+v", debriefs[0])
	}
	if debriefs[1].Passed == nil || !*debriefs[1].Passed || debriefs[1].Detail != "4/5" || !debriefs[1].Blind || debriefs[1].SessionID != sess.ID || debriefs[1].ScenarioID != scID {
		t.Errorf("second debrief record = %+v", debriefs[1])
	}
	if !debriefs[1].At.Equal(now) {
		t.Errorf("debrief At = %v, want %v", debriefs[1].At, now)
	}

	out.Reset()
	examAfter4 := newExamCmd(a)
	examAfter4.SetArgs([]string{"sre"})
	if err := examAfter4.Execute(); err != nil {
		t.Fatalf("exam sre after 4/5 debrief: %v", err)
	}
	if !strings.Contains(out.String(), "1 of 1 solid") || !strings.Contains(out.String(), "[x] scenario "+scID) {
		t.Errorf("exam sre after 4/5 should be solid:\n%s", out.String())
	}
}

func TestDebriefRefusalsZeroLeaksAndEdgeCases(t *testing.T) {
	scenariosDir := t.TempDir()
	now := time.Date(2026, 7, 2, 15, 0, 0, 0, time.UTC)

	const (
		hiddenID    = "linux/secret-topic/hidden-fault"
		passedID    = "linux/disk/passed-with-debrief"
		noDebriefID = "linux/disk/passed-no-debrief"
	)
	writeBlindScenarioFixture(t, scenariosDir, hiddenID, "Hidden Fault Title",
		"Pager alert: opaque service failure detected on node alpha.", scenario.RuntimeDocker, "intermediate",
		[]string{"sre/linux-troubleshooting"}, "")
	writeFixtureDebrief(t, scenariosDir, hiddenID)

	writeBlindScenarioFixture(t, scenariosDir, passedID, "Passed With Debrief",
		"Pager alert: storage check degraded on node beta.", scenario.RuntimeDocker, "intermediate",
		[]string{"sre/linux-troubleshooting"}, "")
	writeFixtureDebrief(t, scenariosDir, passedID)

	writeBlindScenarioFixture(t, scenariosDir, noDebriefID, "Passed No Debrief",
		"Pager alert: storage check degraded on node gamma.", scenario.RuntimeDocker, "intermediate",
		[]string{"sre/linux-troubleshooting"}, "")

	newTestApp := func(home string, input string) (*app, *bytes.Buffer) {
		var out bytes.Buffer
		return &app{
			opts:  &options{scenariosDir: scenariosDir, quizzesDir: t.TempDir(), home: home},
			out:   &out,
			err:   &out,
			in:    strings.NewReader(input),
			clock: func() time.Time { return now },
		}, &out
	}

	t.Run("no sessions found", func(t *testing.T) {
		a, _ := newTestApp(t.TempDir(), "")
		err := newDebriefCmd(a).Execute()
		if err == nil || !strings.Contains(err.Error(), "no sessions found") {
			t.Fatalf("debrief(empty) = %v", err)
		}
	})

	t.Run("refuses unrevealed blind session without leaking identity", func(t *testing.T) {
		home := t.TempDir()
		st := session.NewStore(home)
		hidden, err := st.CreateBlind(hiddenID, scenario.TrackLinux, 15*time.Minute)
		if err != nil {
			t.Fatal(err)
		}

		// 0-arg refusal.
		a, out := newTestApp(home, "a1\na2\na3\na4\na5\ny\ny\ny\ny\ny\n")
		err = newDebriefCmd(a).Execute()
		if err == nil || !strings.Contains(err.Error(), "unrevealed blind drill") {
			t.Fatalf("debrief(0-arg hidden) = %v", err)
		}
		assertNoBlindLeak(t, err.Error()+"\n"+out.String(), hiddenID, "hidden-fault", "secret-topic", "Hidden Fault Title")

		// Explicit session ID refusal.
		out.Reset()
		cmdByID := newDebriefCmd(a)
		cmdByID.SetArgs([]string{hidden.ID})
		err = cmdByID.Execute()
		if err == nil || !strings.Contains(err.Error(), "unrevealed blind drill") {
			t.Fatalf("debrief(explicit hidden id) = %v", err)
		}
		assertNoBlindLeak(t, err.Error()+"\n"+out.String(), hiddenID, "hidden-fault", "secret-topic", "Hidden Fault Title")

		// Querying by scenario ID must not discover or leak the hidden blind session.
		out.Reset()
		cmdByScenario := newDebriefCmd(a)
		cmdByScenario.SetArgs([]string{"hidden-fault"})
		err = cmdByScenario.Execute()
		if err == nil || !strings.Contains(err.Error(), "no session found") {
			t.Fatalf("debrief(by scenario name on hidden) = %v", err)
		}
		assertNoBlindLeak(t, err.Error()+"\n"+out.String(), hidden.ID)

		// Completions must omit hidden blind session completely.
		comps, _ := a.completeDebriefTargets(nil, nil, "")
		if len(comps) != 0 {
			t.Errorf("completeDebriefTargets leaked hidden session: %v", comps)
		}
	})

	t.Run("refuses unpassed non-blind session", func(t *testing.T) {
		home := t.TempDir()
		st := session.NewStore(home)
		sess, err := st.Create(passedID, scenario.TrackLinux, 15*time.Minute)
		if err != nil {
			t.Fatal(err)
		}
		a, _ := newTestApp(home, "")
		if err := newDebriefCmd(a).Execute(); err == nil || !strings.Contains(err.Error(), "no passed or revealed session") {
			t.Fatalf("debrief(0-arg unpassed) = %v", err)
		}
		cmd := newDebriefCmd(a)
		cmd.SetArgs([]string{sess.ID})
		if err := cmd.Execute(); err == nil || !strings.Contains(err.Error(), "has not passed yet") {
			t.Fatalf("debrief(explicit unpassed) = %v", err)
		}
	})

	t.Run("zero-arg skips active unrevealed blind session and picks latest passed session", func(t *testing.T) {
		home := t.TempDir()
		st := session.NewStore(home)

		older, err := st.Create(passedID, scenario.TrackLinux, 15*time.Minute)
		if err != nil {
			t.Fatal(err)
		}
		older.StartedAt = now.Add(-10 * time.Minute)
		if err := st.Save(older); err != nil {
			t.Fatal(err)
		}
		if err := st.Record(session.Record{
			At: now.Add(-5 * time.Minute), Event: "check", SessionID: older.ID, ScenarioID: passedID,
			Passed: boolPtr(true), WithinLimit: boolPtr(true),
		}); err != nil {
			t.Fatal(err)
		}

		newerBlind, err := st.CreateBlind(hiddenID, scenario.TrackLinux, 15*time.Minute)
		if err != nil {
			t.Fatal(err)
		}
		newerBlind.StartedAt = now
		if err := st.Save(newerBlind); err != nil {
			t.Fatal(err)
		}

		a, out := newTestApp(home, "a1\na2\na3\na4\na5\ny\ny\ny\ny\ny\n")
		if err := newDebriefCmd(a).Execute(); err != nil {
			t.Fatalf("debrief(0-arg with older passed + newer hidden) = %v", err)
		}
		if !strings.Contains(out.String(), older.ID) || !strings.Contains(out.String(), passedID) {
			t.Errorf("expected debrief of older passed session %s, got:\n%s", older.ID, out.String())
		}
		assertNoBlindLeak(t, out.String(), hiddenID, "hidden-fault", "secret-topic", newerBlind.ID)

		// Completions include older passed session and exclude newer hidden blind session.
		comps, _ := a.completeDebriefTargets(nil, nil, "")
		joined := strings.Join(comps, "\n")
		if !strings.Contains(joined, older.ID) || strings.Contains(joined, newerBlind.ID) {
			t.Errorf("completeDebriefTargets = %v, want only %s", comps, older.ID)
		}
		assertNoBlindLeak(t, joined, hiddenID, "hidden-fault", "secret-topic")

		// 2nd arg completion returns empty.
		if second, _ := a.completeDebriefTargets(nil, []string{older.ID}, ""); len(second) != 0 {
			t.Errorf("2nd arg completeDebriefTargets = %v, want empty", second)
		}
	})

	t.Run("revealed unpassed blind session is eligible", func(t *testing.T) {
		home := t.TempDir()
		st := session.NewStore(home)
		sess, err := st.CreateBlind(hiddenID, scenario.TrackLinux, 15*time.Minute)
		if err != nil {
			t.Fatal(err)
		}
		sess.Revealed = true
		if err := st.Save(sess); err != nil {
			t.Fatal(err)
		}
		a, out := newTestApp(home, "a1\na2\na3\na4\na5\ny\ny\ny\ny\nn\n")
		if err := newDebriefCmd(a).Execute(); err != nil {
			t.Fatalf("debrief(revealed blind) = %v", err)
		}
		if !strings.Contains(out.String(), "Debrief score: 4/5") {
			t.Errorf("unexpected output:\n%s", out.String())
		}
	})

	t.Run("missing debrief.yaml fails cleanly", func(t *testing.T) {
		home := t.TempDir()
		st := session.NewStore(home)
		sess, err := st.Create(noDebriefID, scenario.TrackLinux, 15*time.Minute)
		if err != nil {
			t.Fatal(err)
		}
		if err := st.Record(session.Record{
			At: now, Event: "check", SessionID: sess.ID, ScenarioID: noDebriefID,
			Passed: boolPtr(true), WithinLimit: boolPtr(true),
		}); err != nil {
			t.Fatal(err)
		}
		a, _ := newTestApp(home, "")
		cmd := newDebriefCmd(a)
		cmd.SetArgs([]string{"passed-no-debrief"})
		if err := cmd.Execute(); err == nil || !strings.Contains(err.Error(), "debrief.yaml") {
			t.Fatalf("debrief(no file) = %v", err)
		}
	})

	t.Run("aborted stdin records nothing in runs.jsonl", func(t *testing.T) {
		home := t.TempDir()
		st := session.NewStore(home)
		sess, err := st.Create(passedID, scenario.TrackLinux, 15*time.Minute)
		if err != nil {
			t.Fatal(err)
		}
		if err := st.Record(session.Record{
			At: now, Event: "check", SessionID: sess.ID, ScenarioID: passedID,
			Passed: boolPtr(true), WithinLimit: boolPtr(true),
		}); err != nil {
			t.Fatal(err)
		}
		a, out := newTestApp(home, "only-one-answer\n")
		err = newDebriefCmd(a).Execute()
		if !errors.Is(err, debrief.ErrAborted) {
			t.Fatalf("debrief(aborted) = %v, want ErrAborted", err)
		}
		if strings.Contains(out.String(), "Model answer:") {
			t.Errorf("aborted debrief leaked model answer:\n%s", out.String())
		}
		recs, _ := st.Records()
		for _, r := range recs {
			if r.Event == "debrief" {
				t.Errorf("aborted debrief wrote record: %+v", r)
			}
		}
	})
}

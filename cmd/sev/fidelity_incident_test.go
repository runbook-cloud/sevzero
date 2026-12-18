package main

import (
	"bytes"
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/runbook-cloud/sevzero/internal/runtime"
	"github.com/runbook-cloud/sevzero/internal/scenario"
	"github.com/runbook-cloud/sevzero/internal/session"
)

func writeScenarioWithMeta(t *testing.T, scenariosDir, id, extraYAML string) {
	t.Helper()
	parts := strings.Split(id, "/")
	dir := filepath.Join(scenariosDir, filepath.FromSlash(id))
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	spec := "spec_version: 1\n" +
		"id: " + id + "\n" +
		"title: Sample scenario\n" +
		"description: A test scenario description long enough to pass validation.\n" +
		"track: " + parts[0] + "\n" +
		"topic: " + parts[1] + "\n" +
		"level: intermediate\n" +
		"time_limit: 15m\n" +
		"type: fix\n" +
		"hints:\n  - Look at the logs.\n" +
		extraYAML
	if err := os.WriteFile(filepath.Join(dir, scenario.FileSpec), []byte(spec), 0o644); err != nil {
		t.Fatal(err)
	}
	for _, f := range []string{scenario.FileSetup, scenario.FileCheck, scenario.FileSolution} {
		if err := os.WriteFile(filepath.Join(dir, f), []byte("#!/usr/bin/env bash\nexit 0\n"), 0o755); err != nil {
			t.Fatal(err)
		}
	}
	if parts[0] == scenario.TrackK8s {
		if err := os.WriteFile(filepath.Join(dir, scenario.FileCluster), []byte("kind: Cluster\n"), 0o644); err != nil {
			t.Fatal(err)
		}
		if err := os.MkdirAll(filepath.Join(dir, scenario.DirManifests), 0o755); err != nil {
			t.Fatal(err)
		}
	} else {
		if err := os.WriteFile(filepath.Join(dir, scenario.FileDocker), []byte("FROM scratch\n"), 0o644); err != nil {
			t.Fatal(err)
		}
	}
}

func TestStartBriefFidelityAndNoIncidentSpoilers(t *testing.T) {
	scenariosDir := t.TempDir()
	homeDir := t.TempDir()

	fidelityNote := "Nodes share the host Linux kernel over a single Docker bridge rather than physical hosts."
	incidentURL := "https://example.com/postmortems/2019-01-07-dns"
	incidentSummary := "CoreDNS OOMKill triggered by ndots:5 DNS amplification during upstream retries."

	writeScenarioWithMeta(t, scenariosDir, "k8s/networking/approx-incident",
		"fidelity: approximated\n"+
			"fidelity_note: \""+fidelityNote+"\"\n"+
			"incident:\n"+
			"  source_url: "+incidentURL+"\n"+
			"  date: \"2019-01-07\"\n"+
			"  summary: \""+incidentSummary+"\"\n",
	)
	writeScenarioWithMeta(t, scenariosDir, "linux/process/native-one", "")

	runStart := func(t *testing.T, id string) string {
		t.Helper()
		var out bytes.Buffer
		rt := &fakeRuntime{}
		a := &app{
			opts:  &options{scenariosDir: scenariosDir, quizzesDir: t.TempDir(), home: homeDir},
			out:   &out,
			err:   &out,
			in:    strings.NewReader(""),
			clock: func() time.Time { return time.Date(2026, 5, 1, 12, 0, 0, 0, time.UTC) },
			runtimeFactory: func(context.Context, string) (runtime.Runtime, func(), error) {
				return rt, func() {}, nil
			},
		}
		cmd := newStartCmd(a)
		cmd.SilenceUsage = true
		cmd.SilenceErrors = true
		cmd.SetArgs([]string{"--no-shell", id})
		if err := cmd.Execute(); err != nil {
			t.Fatalf("start %s failed: %v", id, err)
		}
		return out.String()
	}

	t.Run("approximated prints fidelity note below baseline and hides incident", func(t *testing.T) {
		got := runStart(t, "k8s/networking/approx-incident")
		wantNote := "Fidelity note: " + fidelityNote
		if !strings.Contains(got, wantNote) {
			t.Fatalf("start output missing fidelity note %q:\n%s", wantNote, got)
		}
		baselineIdx := strings.Index(got, "~/.kube/config is never read or written.")
		noteIdx := strings.Index(got, wantNote)
		if baselineIdx < 0 || noteIdx <= baselineIdx {
			t.Errorf("expected Fidelity note below security baseline (baseline=%d, note=%d):\n%s", baselineIdx, noteIdx, got)
		}
		if strings.Contains(got, incidentSummary) || strings.Contains(got, incidentURL) {
			t.Errorf("start output leaked incident spoiler:\n%s", got)
		}
	})

	t.Run("native omits fidelity note", func(t *testing.T) {
		got := runStart(t, "linux/process/native-one")
		if strings.Contains(got, "Fidelity note:") {
			t.Errorf("native scenario unexpectedly printed Fidelity note:\n%s", got)
		}
	})
}

func TestListJSONIncludesFidelityAndIncident(t *testing.T) {
	scenariosDir := t.TempDir()
	homeDir := t.TempDir()

	fidelityNote := "External partner endpoints are simulated on the control-plane container over a shared bridge."
	incidentURL := "https://example.com/postmortems/egress"
	incidentSummary := "Egress gateway SNAT outage caused by stale partner firewall allowlist."

	writeScenarioWithMeta(t, scenariosDir, "k8s/networking/sim-one",
		"fidelity: simulated\n"+
			"fidelity_note: \""+fidelityNote+"\"\n"+
			"incident:\n"+
			"  source_url: "+incidentURL+"\n"+
			"  date: \"2023-03-08\"\n"+
			"  summary: \""+incidentSummary+"\"\n",
	)
	writeScenarioWithMeta(t, scenariosDir, "linux/process/native-one", "")

	t.Run("default table keeps 5 columns without fidelity clutter", func(t *testing.T) {
		var out bytes.Buffer
		a := &app{
			opts: &options{scenariosDir: scenariosDir, quizzesDir: t.TempDir(), home: homeDir},
			out:  &out,
			err:  &out,
		}
		cmd := newListCmd(a)
		cmd.SilenceUsage = true
		cmd.SilenceErrors = true
		if err := cmd.Execute(); err != nil {
			t.Fatalf("list failed: %v", err)
		}
		firstLine := strings.Split(out.String(), "\n")[0]
		if got := strings.Fields(firstLine); len(got) != 5 || strings.Join(got, " ") != "ID TYPE LEVEL TIME TITLE" {
			t.Errorf("table header = %q, want 5 columns ID TYPE LEVEL TIME TITLE", firstLine)
		}
		if strings.Contains(out.String(), fidelityNote) || strings.Contains(out.String(), incidentURL) {
			t.Errorf("default table leaked fidelity note or incident URL:\n%s", out.String())
		}
	})

	t.Run("json includes fidelity, fidelity_note, and incident", func(t *testing.T) {
		var out bytes.Buffer
		a := &app{
			opts: &options{scenariosDir: scenariosDir, quizzesDir: t.TempDir(), home: homeDir},
			out:  &out,
			err:  &out,
		}
		cmd := newListCmd(a)
		cmd.SilenceUsage = true
		cmd.SilenceErrors = true
		cmd.SetArgs([]string{"--json"})
		if err := cmd.Execute(); err != nil {
			t.Fatalf("list --json failed: %v", err)
		}
		var items []scenarioJSON
		if err := json.Unmarshal(out.Bytes(), &items); err != nil {
			t.Fatalf("invalid json: %v\n%s", err, out.String())
		}
		if len(items) != 2 {
			t.Fatalf("got %d items, want 2", len(items))
		}
		sim := items[0]
		if sim.Fidelity != scenario.FidelitySimulated || sim.FidelityNote != fidelityNote {
			t.Errorf("sim fidelity = %q note = %q", sim.Fidelity, sim.FidelityNote)
		}
		if sim.Incident == nil || sim.Incident.SourceURL != incidentURL || sim.Incident.Date != "2023-03-08" || sim.Incident.Summary != incidentSummary {
			t.Errorf("sim incident = %+v", sim.Incident)
		}
		nat := items[1]
		if nat.Fidelity != scenario.FidelityNative || nat.FidelityNote != "" || nat.Incident != nil {
			t.Errorf("native item = %+v", nat)
		}
	})
}

func TestReviewFurtherReadingOnlyOnPass(t *testing.T) {
	scenariosDir := t.TempDir()
	homeDir := t.TempDir()
	now := time.Date(2026, 5, 1, 12, 10, 0, 0, time.UTC)

	incidentURL := "https://github.com/zalando-incubator/kubernetes-on-aws/blob/dev/docs/postmortems/jan-2019-dns-outage.md"
	incidentSummary := "CoreDNS OOMKill triggered by ndots:5 DNS amplification during upstream retries."

	writeScenarioWithMeta(t, scenariosDir, "k8s/networking/dns-storm",
		"incident:\n"+
			"  source_url: "+incidentURL+"\n"+
			"  date: \"2019-01-07\"\n"+
			"  summary: \""+incidentSummary+"\"\n",
	)

	store := session.NewStore(homeDir)
	sess, err := store.Create("k8s/networking/dns-storm", scenario.TrackK8s, 15*time.Minute)
	if err != nil {
		t.Fatal(err)
	}
	sess.StartedAt = now.Add(-5 * time.Minute)
	if err := store.Save(sess); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(sess.TranscriptPath(), []byte("$ kubectl get pods\r\n"), 0o600); err != nil {
		t.Fatal(err)
	}

	runReview := func(t *testing.T) string {
		t.Helper()
		a, out := newHistoryTestApp(t, scenariosDir, t.TempDir(), homeDir, now)
		cmd := newReviewCmd(a)
		cmd.SilenceUsage = true
		cmd.SilenceErrors = true
		if err := cmd.Execute(); err != nil {
			t.Fatalf("review failed: %v", err)
		}
		return out.String()
	}

	t.Run("in-progress session does not spoil incident", func(t *testing.T) {
		got := runReview(t)
		if strings.Contains(got, "Further reading") || strings.Contains(got, incidentSummary) || strings.Contains(got, incidentURL) {
			t.Errorf("in-progress review leaked incident:\n%s", got)
		}
	})

	t.Run("failed session does not spoil incident", func(t *testing.T) {
		if err := store.Record(session.Record{
			At: now.Add(-2 * time.Minute), Event: "check", SessionID: sess.ID,
			ScenarioID: sess.ScenarioID, Passed: boolPtr(false),
		}); err != nil {
			t.Fatal(err)
		}
		got := runReview(t)
		if strings.Contains(got, "Further reading") || strings.Contains(got, incidentSummary) || strings.Contains(got, incidentURL) {
			t.Errorf("failed review leaked incident:\n%s", got)
		}
	})

	t.Run("passed session prints further reading block", func(t *testing.T) {
		if err := store.Record(session.Record{
			At: now.Add(-1 * time.Minute), Event: "check", SessionID: sess.ID,
			ScenarioID: sess.ScenarioID, Passed: boolPtr(true),
		}); err != nil {
			t.Fatal(err)
		}
		got := runReview(t)
		for _, want := range []string{
			"Outcome:  PASSED",
			"Further reading:",
			"Summary: " + incidentSummary,
			"Source:  " + incidentURL,
		} {
			if !strings.Contains(got, want) {
				t.Errorf("passed review missing %q:\n%s", want, got)
			}
		}
	})
}

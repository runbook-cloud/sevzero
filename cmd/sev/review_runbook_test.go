package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/runbook-cloud/sevzero/internal/history"
	"github.com/runbook-cloud/sevzero/internal/scenario"
	"github.com/runbook-cloud/sevzero/internal/session"
)

func TestReviewExportRunbook(t *testing.T) {
	scenariosDir := t.TempDir()
	homeDir := t.TempDir()
	now := time.Date(2026, 5, 1, 12, 10, 0, 0, time.UTC)

	fidelityNote := "Nodes share the host Linux kernel over a single Docker bridge rather than physical hosts."
	incidentURL := "https://example.com/postmortems/dns-storm"
	incidentSummary := "CoreDNS OOMKill triggered by ndots:5 DNS amplification during upstream retries."

	writeScenarioWithMeta(t, scenariosDir, "k8s/dns/dns-storm",
		"fidelity: approximated\n"+
			"fidelity_note: \""+fidelityNote+"\"\n"+
			"incident:\n"+
			"  source_url: "+incidentURL+"\n"+
			"  date: \"2019-01-07\"\n"+
			"  summary: \""+incidentSummary+"\"\n",
	)

	checksYAML := `version: 1
checks:
  - name: coredns-ready
    kind: json_path
    command: "kubectl -n kube-system get deploy coredns -o json"
    path: "status.availableReplicas"
    gte: 1
    message: "coredns is not ready"
  - name: unsafe-pipe
    kind: command
    command: "kubectl -n ledger get pods | grep Running"
    message: "pod not running"
  - name: unsafe-exec
    kind: command
    command: "kubectl -n ledger exec deploy/phoenix-api -- cat /etc/resolv.conf"
    message: "bad resolv.conf"
`
	checksPath := filepath.Join(scenariosDir, "k8s", "dns", "dns-storm", scenario.FileChecks)
	if err := os.WriteFile(checksPath, []byte(checksYAML), 0o644); err != nil {
		t.Fatal(err)
	}

	store := session.NewStore(homeDir)
	sess, err := store.Create("k8s/dns/dns-storm", scenario.TrackK8s, 15*time.Minute)
	if err != nil {
		t.Fatal(err)
	}
	sess.StartedAt = now.Add(-5 * time.Minute)
	if err := store.Save(sess); err != nil {
		t.Fatal(err)
	}
	transcript := strings.Join([]string{
		"$ kubectl get pods -n kube-system",
		"$ kubectl describe pod coredns-0 -n kube-system",
		"$ kubectl -n ledger patch deploy phoenix-web -p '{}'",
		"$ kubectl get pods -n ledger | grep web",
		"$ exit",
	}, "\r\n") + "\r\n"
	if err := os.WriteFile(sess.TranscriptPath(), []byte(transcript), 0o600); err != nil {
		t.Fatal(err)
	}

	runCmd := func(args ...string) (string, error) {
		a, out := newHistoryTestApp(t, scenariosDir, t.TempDir(), homeDir, now)
		cmd := newReviewCmd(a)
		cmd.SilenceUsage = true
		cmd.SilenceErrors = true
		cmd.SetArgs(args)
		err := cmd.Execute()
		return out.String(), err
	}

	t.Run("flag validation errors", func(t *testing.T) {
		cases := []struct {
			args []string
			want string
		}{
			{[]string{"--out", filepath.Join(t.TempDir(), "rb.md")}, "--out requires --export-runbook"},
			{[]string{"--force"}, "--force requires --export-runbook"},
			{[]string{"--export-runbook", "--raw"}, "--export-runbook cannot be combined with --raw"},
			{[]string{"--export-runbook", "--tail", "5"}, "--export-runbook cannot be combined with --tail"},
		}
		for _, tc := range cases {
			_, err := runCmd(tc.args...)
			if err == nil || !strings.Contains(err.Error(), tc.want) {
				t.Errorf("args %v: got err %v, want %q", tc.args, err, tc.want)
			}
		}
	})

	t.Run("in-progress session rejected without leaking or creating file", func(t *testing.T) {
		outFile := filepath.Join(t.TempDir(), "blocked.md")
		got, err := runCmd("--export-runbook", "--out", outFile)
		if err == nil || !strings.Contains(err.Error(), "PASSED") {
			t.Fatalf("expected PASSED error, got %v (out=%q)", err, got)
		}
		if _, statErr := os.Stat(outFile); !os.IsNotExist(statErr) {
			t.Errorf("expected %s not to be created on blocked export", outFile)
		}
	})

	t.Run("failed session rejected", func(t *testing.T) {
		if err := store.Record(session.Record{
			At: now.Add(-2 * time.Minute), Event: "check", SessionID: sess.ID,
			ScenarioID: sess.ScenarioID, Passed: boolPtr(false),
		}); err != nil {
			t.Fatal(err)
		}
		got, err := runCmd("--export-runbook")
		if err == nil || !strings.Contains(err.Error(), "PASSED") || !strings.Contains(err.Error(), "FAILED") {
			t.Fatalf("expected FAILED/PASSED error, got %v (out=%q)", err, got)
		}
	})

	// Mark session as PASSED for the remaining tests.
	if err := store.Record(session.Record{
		At: now.Add(-1 * time.Minute), Event: "check", SessionID: sess.ID,
		ScenarioID: sess.ScenarioID, Passed: boolPtr(true),
	}); err != nil {
		t.Fatal(err)
	}

	t.Run("passed session exports full markdown to stdout", func(t *testing.T) {
		got, err := runCmd("--export-runbook")
		if err != nil {
			t.Fatalf("export-runbook failed: %v", err)
		}
		if !strings.HasPrefix(got, history.RunbookNotice+"\n") {
			t.Errorf("missing exact notice banner at top:\n%s", got)
		}
		for _, want := range []string{
			"# Runbook: Sample scenario",
			"- **Scenario:** `k8s/dns/dns-storm`",
			"- **Runtime:** `kind`",
			fidelityNote,
			"## Investigation commands you ran",
			"kubectl get pods -n kube-system",
			"kubectl describe pod coredns-0 -n kube-system",
			"## Changes you made (review before use)",
			"kubectl -n ledger patch deploy phoenix-web -p '{}'",
			"kubectl get pods -n ledger | grep web",
			"## Read-only verification checklist",
			"- [ ] **coredns-ready:** `kubectl -n kube-system get deploy coredns -o json`",
			"## Further reading",
			incidentSummary,
			incidentURL,
		} {
			if !strings.Contains(got, want) {
				t.Errorf("stdout runbook missing %q:\n%s", want, got)
			}
		}
		if strings.Contains(got, "unsafe-pipe") || strings.Contains(got, "unsafe-exec") {
			t.Errorf("stdout runbook leaked unsafe checks.yaml entries:\n%s", got)
		}
	})

	t.Run("out writes file, no-clobber by default, force overwrites", func(t *testing.T) {
		outFile := filepath.Join(t.TempDir(), "runbook.md")
		got, err := runCmd("--export-runbook", "--out", outFile)
		if err != nil {
			t.Fatalf("export --out failed: %v", err)
		}
		if !strings.Contains(got, "Wrote runbook to "+outFile) {
			t.Errorf("unexpected stdout confirmation: %q", got)
		}
		data, err := os.ReadFile(outFile)
		if err != nil {
			t.Fatalf("read %s: %v", outFile, err)
		}
		if !strings.HasPrefix(string(data), history.RunbookNotice+"\n") {
			t.Errorf("written file missing notice banner:\n%s", string(data))
		}

		// Sentinel content to prove no-clobber leaves existing file untouched.
		if err := os.WriteFile(outFile, []byte("existing sentinel"), 0o600); err != nil {
			t.Fatal(err)
		}
		_, err = runCmd("--export-runbook", "--out", outFile)
		if err == nil || !strings.Contains(err.Error(), "refusing to overwrite") || !strings.Contains(err.Error(), "--force") {
			t.Fatalf("expected no-clobber error, got %v", err)
		}
		afterRefusal, err := os.ReadFile(outFile)
		if err != nil {
			t.Fatal(err)
		}
		if string(afterRefusal) != "existing sentinel" {
			t.Errorf("no-clobber modified existing file: got %q", string(afterRefusal))
		}

		// With --force, overwrite succeeds.
		if _, err := runCmd("--export-runbook", "--out", outFile, "--force"); err != nil {
			t.Fatalf("export --out --force failed: %v", err)
		}
		afterForce, err := os.ReadFile(outFile)
		if err != nil {
			t.Fatal(err)
		}
		if !strings.HasPrefix(string(afterForce), history.RunbookNotice+"\n") {
			t.Errorf("--force did not overwrite file:\n%s", string(afterForce))
		}
	})

	t.Run("refuses writing to ~/.kube/config even via symlink or --force", func(t *testing.T) {
		fakeHome := t.TempDir()
		t.Setenv("HOME", fakeHome)
		kubeDir := filepath.Join(fakeHome, ".kube")
		if err := os.MkdirAll(kubeDir, 0o700); err != nil {
			t.Fatal(err)
		}
		kubeCfg := filepath.Join(kubeDir, "config")
		if err := os.WriteFile(kubeCfg, []byte("original-kubeconfig"), 0o600); err != nil {
			t.Fatal(err)
		}
		linkPath := filepath.Join(t.TempDir(), "out.md")
		if err := os.Symlink(kubeCfg, linkPath); err != nil {
			t.Fatal(err)
		}
		for _, target := range []string{kubeCfg, linkPath} {
			_, err := runCmd("--export-runbook", "--out", target, "--force")
			if err == nil || !strings.Contains(err.Error(), "~/.kube/config") {
				t.Fatalf("expected kubeconfig refusal for %q, got %v", target, err)
			}
		}
		gotCfg, err := os.ReadFile(kubeCfg)
		if err != nil {
			t.Fatal(err)
		}
		if string(gotCfg) != "original-kubeconfig" {
			t.Fatalf("kubeconfig was modified: got %q", string(gotCfg))
		}
	})
}

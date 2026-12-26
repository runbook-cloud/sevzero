package history

import (
	"strings"
	"testing"
	"time"

	"github.com/runbook-cloud/sevzero/internal/scenario"
	"github.com/runbook-cloud/sevzero/internal/session"
)

func TestSessionOutcome(t *testing.T) {
	pass := true
	fail := false

	active := &session.Session{ID: "s1", State: session.StateActive}
	stopped := &session.Session{ID: "s1", State: session.StateStopped}

	if got := SessionOutcome(active, nil); got != OutcomeInProgress {
		t.Errorf("active without checks = %q, want %q", got, OutcomeInProgress)
	}
	if got := SessionOutcome(stopped, nil); got != OutcomeFailed {
		t.Errorf("stopped without checks = %q, want %q", got, OutcomeFailed)
	}
	if got := SessionOutcome(active, []session.Record{
		{Event: "check", SessionID: "other", Passed: &pass},
	}); got != OutcomeInProgress {
		t.Errorf("other session check should be ignored: got %q, want %q", got, OutcomeInProgress)
	}
	if got := SessionOutcome(active, []session.Record{
		{Event: "check", SessionID: "s1", Passed: &fail},
	}); got != OutcomeFailed {
		t.Errorf("failed check = %q, want %q", got, OutcomeFailed)
	}
	if got := SessionOutcome(stopped, []session.Record{
		{Event: "check", SessionID: "s1", Passed: &fail},
		{Event: "check", SessionID: "s1", Passed: &pass},
	}); got != OutcomePassed {
		t.Errorf("fail then pass = %q, want %q", got, OutcomePassed)
	}
}

func TestAnalyzeTranscript(t *testing.T) {
	transcript := `=== sev shell attached 2026-05-01T12:00:00Z
Script started on 2026-05-01 12:00:00+00:00
sev@runaway-logger:~$ ps aux | grep wren
sev       42  99.0  0.5  1234  567 ?  R  12:00  1:00 /usr/local/bin/wren-agent
sev@runaway-logger:~$ sudo -u root lsof /var/log/wren/agent.log
# this is a comment in output, not a command
  indented $ line should be ignored
sev@runaway-logger:~$ KUBECONFIG=/tmp/k kubectl get pods -n ledger && kubectl describe pod phoenix-api -n ledger | grep -i "a | b"
sev@runaway-logger:~$ timeout 5s curl -sf http://127.0.0.1:8080/healthz; ss -tulpn
bash-5.2$ /usr/bin/pkill -f wren-agent
user@mac ~ % kubectl logs deploy/phoenix-api -n ledger
$ exit
=== sev shell detached 2026-05-01T12:05:00Z
Script done on 2026-05-01 12:05:00+00:00
`

	count, top := AnalyzeTranscript(transcript)
	if count != 7 {
		t.Fatalf("AnalyzeTranscript command count = %d, want 7", count)
	}
	wantTop := []CommandCount{
		{Name: "kubectl", Count: 3},
		{Name: "grep", Count: 2},
		{Name: "curl", Count: 1},
		{Name: "lsof", Count: 1},
		{Name: "pkill", Count: 1},
	}
	if len(top) != len(wantTop) {
		t.Fatalf("len(top) = %d (%+v), want %d (%+v)", len(top), top, len(wantTop), wantTop)
	}
	for i := range wantTop {
		if top[i] != wantTop[i] {
			t.Errorf("top[%d] = %+v, want %+v", i, top[i], wantTop[i])
		}
	}
}

func TestFormatCommandSummary(t *testing.T) {
	if got := FormatCommandSummary(0, nil); got != "0" {
		t.Errorf("zero = %q, want %q", got, "0")
	}
	if got := FormatCommandSummary(3, nil); got != "~3" {
		t.Errorf("no top = %q, want %q", got, "~3")
	}
	got := FormatCommandSummary(5, []CommandCount{{Name: "kubectl", Count: 3}, {Name: "grep", Count: 2}})
	want := "~5 (top: kubectl (3), grep (2))"
	if got != want {
		t.Errorf("with top = %q, want %q", got, want)
	}
}

func TestBuildPostMortem(t *testing.T) {
	started := time.Date(2026, 5, 1, 12, 0, 0, 0, time.UTC)
	stopped := started.Add(4 * time.Minute)
	sess := &session.Session{
		ID:         "missing-key-abcd",
		ScenarioID: "k8s/config/missing-key",
		Track:      scenario.TrackK8s,
		StartedAt:  started,
		StoppedAt:  &stopped,
		TimeLimit:  session.Duration(15 * time.Minute),
		State:      session.StateStopped,
		HintsUsed:  0,
	}
	passed := true
	records := []session.Record{
		{Event: "check", SessionID: sess.ID, ScenarioID: sess.ScenarioID, Passed: &passed},
	}
	cleaned := "sev@missing-key:~$ kubectl get pods -n ledger\nsev@missing-key:~$ kubectl describe pod api -n ledger\n"

	pm := BuildPostMortem(sess, records, cleaned, started.Add(10*time.Minute))
	if pm.Outcome != OutcomePassed {
		t.Errorf("Outcome = %q, want %q", pm.Outcome, OutcomePassed)
	}
	if pm.Elapsed != 4*time.Minute {
		t.Errorf("Elapsed = %s, want 4m", pm.Elapsed)
	}
	if pm.CommandCount != 2 {
		t.Errorf("CommandCount = %d, want 2", pm.CommandCount)
	}
	if len(pm.TopCommands) != 1 || pm.TopCommands[0] != (CommandCount{Name: "kubectl", Count: 2}) {
		t.Errorf("TopCommands = %+v, want [kubectl:2]", pm.TopCommands)
	}
}

func TestFormatFurtherReading(t *testing.T) {
	if got := FormatFurtherReading("", ""); got != "" {
		t.Errorf("empty = %q, want empty", got)
	}
	got := FormatFurtherReading(
		"https://example.com/postmortems/dns-outage",
		"CoreDNS OOMKill triggered by ndots:5 DNS amplification during upstream retries.",
	)
	for _, want := range []string{
		"Further reading:",
		"Summary: CoreDNS OOMKill triggered by ndots:5 DNS amplification during upstream retries.",
		"Source:  https://example.com/postmortems/dns-outage",
	} {
		if !strings.Contains(got, want) {
			t.Errorf("FormatFurtherReading missing %q:\n%s", want, got)
		}
	}
}

func TestAnalyzeTriageAndFormat(t *testing.T) {
	started := time.Date(2026, 5, 1, 12, 0, 0, 0, time.UTC)
	sess := &session.Session{ID: "s-triage", ScenarioID: "k8s/networking/dns-retry-storm", StartedAt: started}
	pass := true
	fail := false
	records := []session.Record{
		{Event: "check", SessionID: sess.ID, At: started.Add(2 * time.Minute), Passed: &fail},
		{Event: "check", SessionID: sess.ID, At: started.Add(5 * time.Minute), Passed: &pass},
		{Event: "check", SessionID: "other", At: started.Add(1 * time.Minute), Passed: &fail},
	}
	transcript := `sev@box:~$ kubectl -n ledger get pods 2>/dev/null
sev@box:~$ kubectl -n ledger get pods 2>/dev/null
sev@box:~$ kubectl -n ledger describe pod phoenix-web
sev@box:~$ kubectl -n ledger patch deploy phoenix-web -p '{"spec":{}}'
sev@box:~$ sudo systemctl restart nginx
sev@box:~$ echo "ok" > /tmp/file
`
	sc := AnalyzeTriage(sess, records, transcript)
	if sc.InspectCommands != 3 {
		t.Errorf("InspectCommands = %d, want 3", sc.InspectCommands)
	}
	if sc.MutateCommands != 3 {
		t.Errorf("MutateCommands = %d, want 3", sc.MutateCommands)
	}
	if !sc.InspectedFirst {
		t.Errorf("InspectedFirst = false, want true")
	}
	if sc.ChecksRun != 2 || sc.FailedChecks != 1 {
		t.Errorf("ChecksRun=%d FailedChecks=%d, want 2 and 1", sc.ChecksRun, sc.FailedChecks)
	}
	if sc.RepeatedCommands != 1 {
		t.Errorf("RepeatedCommands = %d, want 1", sc.RepeatedCommands)
	}
	if sc.TimeToPass != 5*time.Minute {
		t.Errorf("TimeToPass = %s, want 5m", sc.TimeToPass)
	}
	got := FormatTriageSummary(sc)
	want := "3 inspect / 3 mutate (inspected first), 2 checks (1 failed), 1 blind repeat"
	if got != want {
		t.Errorf("FormatTriageSummary = %q, want %q", got, want)
	}

	// Mutated-before-inspecting path and empty path.
	mutFirst := AnalyzeTriage(sess, nil, "sev@box:~$ kubectl delete pod foo\nsev@box:~$ kubectl get pods\n")
	if mutFirst.InspectedFirst {
		t.Errorf("expected InspectedFirst=false when mutating first")
	}
	if s := FormatTriageSummary(mutFirst); !strings.Contains(s, "mutated before inspecting") {
		t.Errorf("FormatTriageSummary(mutFirst) = %q, want mutated before inspecting", s)
	}
	if s := FormatTriageSummary(TriageScorecard{}); s != "" {
		t.Errorf("FormatTriageSummary(empty) = %q, want empty", s)
	}

	// Segment order: inspect then mutate on the same line preserves InspectedFirst=true.
	segOrder := AnalyzeTriage(sess, nil, "sev@box:~$ kubectl get pods; kubectl delete pod foo\n")
	if !segOrder.InspectedFirst || segOrder.MutateCommands != 1 {
		t.Errorf("segOrder = %+v, want InspectedFirst=true MutateCommands=1", segOrder)
	}

	// Shell comment with '>' is ignored; URL fragment '#' is preserved.
	commentCmd := AnalyzeTriage(sess, nil, "sev@box:~$ kubectl get pods # expected > 0 pods\nsev@box:~$ curl -s http://example.test/#section\n")
	if !commentCmd.InspectedFirst || commentCmd.InspectCommands != 2 || commentCmd.MutateCommands != 0 {
		t.Errorf("commentCmd = %+v, want InspectedFirst=true InspectCommands=2 MutateCommands=0", commentCmd)
	}

	// kubectl rollout status/history are inspections; rollout restart is a mutation.
	rolloutCmd := AnalyzeTriage(sess, nil, "sev@box:~$ kubectl -n ledger rollout status deploy/api\nsev@box:~$ kubectl rollout history deploy/api\nsev@box:~$ kubectl rollout restart deploy/api\n")
	if !rolloutCmd.InspectedFirst || rolloutCmd.InspectCommands != 2 || rolloutCmd.MutateCommands != 1 {
		t.Errorf("rolloutCmd = %+v, want InspectedFirst=true InspectCommands=2 MutateCommands=1", rolloutCmd)
	}

	// service <name> <action> classifies status as inspect and restart as mutate.
	svcCmd := AnalyzeTriage(sess, nil, "sev@box:~$ service nginx status\nsev@box:~$ service nginx restart\n")
	if !svcCmd.InspectedFirst || svcCmd.InspectCommands != 1 || svcCmd.MutateCommands != 1 {
		t.Errorf("svcCmd = %+v, want InspectedFirst=true InspectCommands=1 MutateCommands=1", svcCmd)
	}

	// sudo -n does not swallow the command name (unlike nice -n 5).
	sudoN := AnalyzeTriage(sess, nil, "sev@box:~$ sudo -n systemctl restart nginx\nsev@box:~$ nice -n 5 kubectl get pods\n")
	if sudoN.InspectedFirst || sudoN.MutateCommands != 1 || sudoN.InspectCommands != 1 {
		t.Errorf("sudoN = %+v, want InspectedFirst=false MutateCommands=1 InspectCommands=1", sudoN)
	}
}

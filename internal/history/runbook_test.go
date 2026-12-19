package history

import (
	"strings"
	"testing"
	"time"

	"github.com/runbook-cloud/sevzero/internal/scenario"
	"github.com/runbook-cloud/sevzero/internal/session"
)

func TestIsReadOnlyCommand(t *testing.T) {
	allowed := []string{
		// kubectl
		"kubectl get pods -n ledger",
		"kubectl -n ledger get deploy phoenix-api -o json",
		`kubectl --request-timeout=20s -n ledger get deploy phoenix-api -o jsonpath='{.spec.template.spec.containers[0].env[?(@.name=="LOG_LEVEL")].valueFrom.configMapKeyRef.name}'`,
		"kubectl -A get pods",
		"kubectl describe pod phoenix-api -n ledger",
		"kubectl -n ledger logs deploy/phoenix-api --tail=20",
		"kubectl events -n ledger",
		"kubectl top pods -A",
		"kubectl explain pod.spec.dnsConfig",
		"kubectl api-resources",
		"kubectl cluster-info",
		"kubectl auth can-i list pods -n ledger",
		// cilium-dbg
		"cilium-dbg status",
		"cilium-dbg bpf auth list",
		"cilium-dbg bpf ct list global",
		"cilium-dbg encrypt status",
		"cilium-dbg endpoint list",
		"cilium-dbg policy get",
		// hubble
		"hubble status",
		"hubble observe --namespace ledger --verdict DROPPED",
		"hubble --server unix:///var/run/cilium/hubble.sock status",
		// ip
		"ip route",
		"ip route show",
		"ip route show table all",
		"ip -4 addr show",
		"ip -br link show",
		"ip address show dev eth0",
		// standalone read-only tools
		"ss -tulpn",
		"ps aux",
		"df -h",
		"free -m",
		"ls -la /etc/systemd/network",
		"cat /etc/resolv.conf",
		"head -n 20 /var/log/syslog",
		"tail -n 50 /var/log/syslog",
		"stat /etc/hosts",
		// systemctl
		"systemctl status systemd-networkd",
		"systemctl --no-pager is-active kubelet",
		"systemctl --type=service list-units",
		// journalctl
		"journalctl -u systemd-networkd -n 50 --no-pager",
	}

	for _, cmd := range allowed {
		if !IsReadOnlyCommand(cmd) {
			t.Errorf("IsReadOnlyCommand(%q) = false, want true", cmd)
		}
	}

	rejected := []string{
		"",
		"   ",
		// Shell metacharacter injection attempts
		"kubectl get pods | grep api",
		"kubectl get pods; rm -rf /tmp/x",
		"kubectl get pods && kubectl delete pod api",
		"kubectl get pods || true",
		"kubectl get pods &",
		"kubectl get pods > /tmp/out",
		"kubectl get pods >> /tmp/out",
		"kubectl get pods >/dev/null 2>&1",
		"cat < /etc/passwd",
		"kubectl get pods $(whoami)",
		"kubectl get pods `whoami`",
		"kubectl get pods\nrm -rf /",
		"kubectl get pods\r\n",
		"(kubectl get pods)",
		`kubectl get pods "unterminated`,
		`kubectl get pods 'unterminated`,
		`kubectl get pods \`,
		// Mutating or unsafe kubectl subcommands/flags
		"kubectl",
		"kubectl -n",
		"kubectl --unknown get pods",
		"kubectl --kubeconfig /etc/k get pods",
		"kubectl --kubeconfig=/etc/k get pods",
		"kubectl exec -it pod/api -- sh",
		"kubectl apply -f fix.yaml",
		"kubectl delete pod api -n ledger",
		"kubectl patch deploy api -p '{}'",
		"kubectl edit deploy api",
		"kubectl scale deploy api --replicas=3",
		"kubectl rollout restart deploy/api",
		"kubectl cp api:/tmp/a /tmp/b",
		"kubectl run tmp --image=busybox",
		"kubectl proxy",
		"kubectl port-forward pod/api 8080:80",
		"kubectl auth reconcile -f rbac.yaml",
		"kubectl cluster-info dump --output-directory=/tmp/dump",
		// Unsafe cilium-dbg
		"cilium-dbg",
		"cilium-dbg -H",
		"cilium-dbg config",
		"cilium-dbg bpf ct flush global",
		"cilium-dbg bpf lb delete",
		"cilium-dbg encrypt key-rotate",
		"cilium-dbg endpoint regenerate 123",
		"cilium-dbg policy import policy.json",
		// Unsafe hubble
		"hubble",
		"hubble --server",
		"hubble config set tls false",
		// Unsafe ip
		"ip",
		"ip route add 10.0.0.0/8 via 192.168.1.1",
		"ip route del default",
		"ip route flush table main",
		"ip link set eth0 down",
		"ip addr add 10.0.0.2/24 dev eth0",
		"ip -b batch.txt route show",
		"ip neigh show",
		// Unsafe systemctl
		"systemctl",
		"systemctl restart systemd-networkd",
		"systemctl stop kubelet",
		"systemctl enable foo.service",
		"systemctl --badflag status kubelet",
		// Unsafe journalctl
		"journalctl --vacuum-size=10M",
		"journalctl --rotate",
		"journalctl --flush",
		// Unsafe ss (socket kill)
		"ss -K dst 10.0.0.1",
		"ss --kill dst 10.0.0.1",
		"ss -tK dst 10.0.0.1",
		"ss -ntK",
		// Wrappers, env assignments, path-prefixed binaries, unlisted tools
		"sudo kubectl get pods",
		"env kubectl get pods",
		"KUBECONFIG=/tmp/k kubectl get pods",
		"/usr/bin/kubectl get pods",
		"./kubectl get pods",
		"bash -c 'kubectl get pods'",
		"rm -rf /tmp/foo",
		"vi /etc/hosts",
		"kill -9 42",
	}

	for _, cmd := range rejected {
		if IsReadOnlyCommand(cmd) {
			t.Errorf("IsReadOnlyCommand(%q) = true, want false", cmd)
		}
	}
}

func TestExtractSessionCommands(t *testing.T) {
	cleaned := strings.Join([]string{
		"=== sev shell attached 2026-05-01T12:00:00Z",
		"sev@dns-storm:~$ kubectl get pods -n kube-system",
		"NAME                       READY   STATUS",
		"sev@dns-storm:~$ kubectl get pods -n kube-system",
		"sev@dns-storm:~$ # just a comment",
		"sev@dns-storm:~$ clear",
		"sev@dns-storm:~$ pwd",
		"sev@dns-storm:~$ cd /tmp",
		"sev@dns-storm:~$ kubectl describe pod coredns-0 -n kube-system",
		"sev@dns-storm:~$ kubectl get pods -n ledger | grep web",
		"sev@dns-storm:~$ kubectl -n ledger patch deploy phoenix-web --type=merge -p '{}'",
		"sev@dns-storm:~$ kubectl -n ledger patch deploy phoenix-web --type=merge -p '{}'",
		"sev@dns-storm:~$ cd /tmp && echo done",
		"sev@dns-storm:~$ exit",
		"=== sev shell detached 2026-05-01T12:05:00Z",
	}, "\n")

	inv, chg := ExtractSessionCommands(cleaned)

	wantInv := []string{
		"kubectl get pods -n kube-system",
		"kubectl describe pod coredns-0 -n kube-system",
	}
	if len(inv) != len(wantInv) {
		t.Fatalf("investigation = %q, want %q", inv, wantInv)
	}
	for i := range wantInv {
		if inv[i] != wantInv[i] {
			t.Errorf("investigation[%d] = %q, want %q", i, inv[i], wantInv[i])
		}
	}

	wantChg := []string{
		"kubectl get pods -n ledger | grep web",
		"kubectl -n ledger patch deploy phoenix-web --type=merge -p '{}'",
		"cd /tmp && echo done",
	}
	if len(chg) != len(wantChg) {
		t.Fatalf("changes = %q, want %q", chg, wantChg)
	}
	for i := range wantChg {
		if chg[i] != wantChg[i] {
			t.Errorf("changes[%d] = %q, want %q", i, chg[i], wantChg[i])
		}
	}
}

func TestFilterReadOnlyChecks(t *testing.T) {
	checks := []VerificationCheck{
		{Name: "deploy-ready", Command: "kubectl -n ledger get deploy phoenix-api -o json"},
		{Name: "deploy-dup", Command: "kubectl -n ledger get deploy phoenix-api -o json"},
		{Name: "redirect-bad", Command: "kubectl -n ledger get secret db >/dev/null 2>&1"},
		{Name: "pipe-bad", Command: "kubectl -n ledger get pods | grep Running"},
		{Name: "multiline-bad", Command: "set -euo pipefail\nkubectl get pods"},
		{Name: "exec-bad", Command: "kubectl -n ledger exec deploy/phoenix-api -- cat /etc/hosts"},
		{Name: "logs-ok", Command: "kubectl -n ledger logs deploy/phoenix-api --tail=1"},
	}

	got := FilterReadOnlyChecks(checks)
	if len(got) != 2 {
		t.Fatalf("FilterReadOnlyChecks returned %d items (%+v), want 2", len(got), got)
	}
	if got[0].Name != "deploy-ready" || got[0].Command != "kubectl -n ledger get deploy phoenix-api -o json" {
		t.Errorf("got[0] = %+v", got[0])
	}
	if got[1].Name != "logs-ok" || got[1].Command != "kubectl -n ledger logs deploy/phoenix-api --tail=1" {
		t.Errorf("got[1] = %+v", got[1])
	}
}

func TestRenderRunbookGatingAndOutput(t *testing.T) {
	t.Run("rejects failed and in-progress sessions", func(t *testing.T) {
		for _, outcome := range []Outcome{OutcomeFailed, OutcomeInProgress} {
			_, err := RenderRunbook(RunbookInput{
				PostMortem: PostMortem{
					SessionID:  "dns-storm-1234",
					ScenarioID: "k8s/dns/dns-storm",
					Outcome:    outcome,
				},
			})
			if err == nil || !strings.Contains(err.Error(), "PASSED") {
				t.Errorf("outcome %q: expected PASSED gate error, got %v", outcome, err)
			}
		}
	})

	t.Run("renders full markdown for passed session", func(t *testing.T) {
		spec := &scenario.Spec{
			ID:           "k8s/dns/dns-storm",
			Title:        "CoreDNS amplification storm",
			Description:  "CoreDNS pods are restarting under heavy lookup volume.",
			Track:        scenario.TrackK8s,
			Runtime:      scenario.RuntimeKind,
			Fidelity:     scenario.FidelityApproximated,
			FidelityNote: "Nodes share one host kernel over a single Docker bridge.",
			Incident: &scenario.Incident{
				SourceURL: "https://example.com/postmortems/dns-storm",
				Date:      "2019-01-07",
				Summary:   "CoreDNS OOMKill triggered by ndots:5 DNS amplification.",
			},
		}
		pm := PostMortem{
			SessionID:  "dns-storm-abcd",
			ScenarioID: spec.ID,
			Outcome:    OutcomePassed,
			State:      session.StateStopped,
			Elapsed:    4*time.Minute + 12*time.Second,
		}
		transcript := strings.Join([]string{
			"sev@dns-storm:~$ kubectl get pods -n kube-system",
			"sev@dns-storm:~$ kubectl -n ledger patch deploy phoenix-web -p '{}'",
			"sev@dns-storm:~$ exit",
		}, "\n")
		checks := []VerificationCheck{
			{Name: "coredns-ready", Command: "kubectl -n kube-system get deploy coredns -o json"},
			{Name: "unsafe-shell", Command: "kubectl -n ledger exec pod/web -- nslookup api"},
			{Name: "", Command: "kubectl -n ledger get deploy phoenix-web -o json"},
		}

		md, err := RenderRunbook(RunbookInput{
			PostMortem:         pm,
			Spec:               spec,
			Track:              scenario.TrackK8s,
			CleanedTranscript:  transcript,
			VerificationChecks: checks,
		})
		if err != nil {
			t.Fatalf("RenderRunbook failed: %v", err)
		}

		if !strings.HasPrefix(md, RunbookNotice+"\n") {
			t.Errorf("runbook does not start with exact RunbookNotice:\n%s", md)
		}
		for _, want := range []string{
			"# Runbook: CoreDNS amplification storm",
			"- **Scenario:** `k8s/dns/dns-storm`",
			"- **Session:** `dns-storm-abcd` (PASSED in 4m12s)",
			"- **Runtime:** `kind`",
			"- **Fidelity:** `approximated` — Nodes share one host kernel over a single Docker bridge.",
			"CoreDNS pods are restarting under heavy lookup volume.",
			"## Investigation commands you ran",
			"kubectl get pods -n kube-system",
			"## Changes you made (review before use)",
			"kubectl -n ledger patch deploy phoenix-web -p '{}'",
			"## Read-only verification checklist",
			"- [ ] **coredns-ready:** `kubectl -n kube-system get deploy coredns -o json`",
			"- [ ] `kubectl -n ledger get deploy phoenix-web -o json`",
			"## Further reading",
			"- **Summary:** CoreDNS OOMKill triggered by ndots:5 DNS amplification.",
			"- **Date:** 2019-01-07",
			"- **Source:** https://example.com/postmortems/dns-storm",
		} {
			if !strings.Contains(md, want) {
				t.Errorf("runbook missing %q:\n%s", want, md)
			}
		}
		if strings.Contains(md, "nslookup") {
			t.Errorf("runbook leaked unsafe exec check:\n%s", md)
		}
	})

	t.Run("renders cleanly without spec, commands, or checks", func(t *testing.T) {
		md, err := RenderRunbook(RunbookInput{
			PostMortem: PostMortem{
				SessionID:  "orphan-1234",
				ScenarioID: "linux/process/orphan",
				Outcome:    OutcomePassed,
				Elapsed:    -5 * time.Second,
			},
			Track:             scenario.TrackLinux,
			CleanedTranscript: "sev@orphan:~$ exit\n",
		})
		if err != nil {
			t.Fatalf("RenderRunbook failed: %v", err)
		}
		for _, want := range []string{
			"# Runbook: linux/process/orphan",
			"- **Runtime:** `docker`",
			"(PASSED in 0m00s)",
			"_No simple read-only diagnostic commands were extracted from this session transcript._",
			"_No additional session commands were recorded._",
			"_No audited single-command read-only checks are available in `checks.yaml` for this scenario._",
		} {
			if !strings.Contains(md, want) {
				t.Errorf("fallback runbook missing %q:\n%s", want, md)
			}
		}
		if strings.Contains(md, "## Further reading") || strings.Contains(md, "**Fidelity:**") {
			t.Errorf("fallback runbook included unexpected sections:\n%s", md)
		}
	})

	t.Run("rejects shell expansion, journalctl cursor-file, ss --kill prefixes, and escapes backtick fences", func(t *testing.T) {
		for _, bad := range []string{
			"ss ${FLAGS:--K} dst 10.0.0.1",
			"ss --ki dst 10.0.0.1",
			"ss --k dst 10.0.0.1",
			"ss --kil dst 10.0.0.1",
			"journalctl --cursor-file=/tmp/cursor -n 1 --no-pager",
			"journalctl --cursor-file /tmp/cursor -n 1",
			"kubectl get pods $EXTRA_ARGS",
		} {
			if IsReadOnlyCommand(bad) {
				t.Errorf("IsReadOnlyCommand(%q) = true, want false", bad)
			}
		}

		md, err := RenderRunbook(RunbookInput{
			PostMortem: PostMortem{
				SessionID:  "s-fence",
				ScenarioID: "linux/process/fence",
				Outcome:    OutcomePassed,
			},
			Track:             scenario.TrackLinux,
			CleanedTranscript: "sev@host:~$ echo ```\n",
		})
		if err != nil {
			t.Fatalf("RenderRunbook failed: %v", err)
		}
		if !strings.Contains(md, "````bash\necho ```\n````\n") {
			t.Errorf("expected 4-backtick fence around command containing triple backticks, got:\n%s", md)
		}
	})
}

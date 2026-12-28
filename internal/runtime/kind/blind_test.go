package kind

import (
	"bytes"
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/runbook-cloud/sevzero/internal/scenario"
	"github.com/runbook-cloud/sevzero/internal/session"
)

func blindKindFixture(t *testing.T) *scenario.Spec {
	t.Helper()
	dir := filepath.Join(t.TempDir(), "k8s", "secret-topic", "secret-slug")
	if err := os.MkdirAll(filepath.Join(dir, "manifests"), 0o755); err != nil {
		t.Fatal(err)
	}
	files := map[string]string{
		"scenario.yaml": `spec_version: 1
id: k8s/secret-topic/secret-slug
title: Secret Kind Failure
description: Detailed kind scenario brief that must remain hidden in blind mode.
symptom: "Pager alert: namespace ledger traffic is failing health probes."
track: k8s
topic: secret-topic
level: intermediate
time_limit: 15m
type: fix
hints:
  - Inspect cluster workloads.
`,
		"cluster.yaml": "kind: Cluster\napiVersion: kind.x-k8s.io/v1alpha4\n",
		"setup.sh":     "#!/bin/bash\necho ready\n",
		"check.sh":     "#!/bin/bash\nexit 1\n",
		"solution.sh":  "#!/bin/bash\necho fixed\n",
	}
	for name, content := range files {
		if err := os.WriteFile(filepath.Join(dir, name), []byte(content), 0o755); err != nil {
			t.Fatal(err)
		}
	}
	spec, err := scenario.Load(dir)
	if err != nil {
		t.Fatal(err)
	}
	return spec
}

func TestKindBlindStartAndShellNoLeaks(t *testing.T) {
	spec := blindKindFixture(t)
	store := session.NewStore(t.TempDir())
	sess, err := store.CreateBlind(spec.ID, spec.Track, spec.Duration())
	if err != nil {
		t.Fatal(err)
	}

	var out, errBuf bytes.Buffer
	var shellEnvSeen []string
	fr := &fakeRunner{
		stdout: map[string]string{
			"kind get": "sev-" + sess.ID + "-control-plane\n",
		},
	}
	rt, err := New(context.Background(), Options{
		Out:      &out,
		Stderr:   &errBuf,
		run:      fr.run,
		lookPath: func(string) (string, error) { return "/usr/bin/x", nil },
		goos:     "linux",
		environ: func() []string {
			return []string{
				"PATH=/usr/bin",
				"SHELL=/bin/bash",
				"SEV_SCENARIO_ID=inherited/secret/leak",
			}
		},
		interactive: func(_ context.Context, _ string, _, env []string) error {
			shellEnvSeen = env
			return nil
		},
	})
	if err != nil {
		t.Fatal(err)
	}

	if err := rt.Start(context.Background(), spec, sess); err != nil {
		t.Fatalf("Start(blind): %v", err)
	}
	if !strings.HasPrefix(sess.Runtime[keyCluster], "sev-blind-") {
		t.Errorf("cluster name = %q, want sev-blind-*", sess.Runtime[keyCluster])
	}
	if strings.Contains(sess.Runtime[keyKubeconfig], spec.Name()) || strings.Contains(sess.Runtime[keyKubeconfig], spec.Topic) {
		t.Errorf("kubeconfig path leaked scenario: %q", sess.Runtime[keyKubeconfig])
	}

	// Setup script env must not include SEV_SCENARIO_ID.
	setupCmd := fr.commands[1]
	for _, kv := range setupCmd.env {
		if strings.HasPrefix(kv, "SEV_SCENARIO_ID=") {
			t.Errorf("setup env leaked SEV_SCENARIO_ID: %q", kv)
		}
	}

	// Shell and NodeShell must strip inherited SEV_SCENARIO_ID and omit scenario ID.
	if err := rt.Shell(context.Background(), sess, nil); err != nil {
		t.Fatalf("Shell(blind): %v", err)
	}
	for _, kv := range shellEnvSeen {
		if strings.HasPrefix(kv, "SEV_SCENARIO_ID=") || strings.Contains(kv, spec.Name()) || strings.Contains(kv, spec.Topic) || strings.Contains(kv, "inherited/secret/leak") {
			t.Errorf("Shell env leaked scenario: %q", kv)
		}
	}

	shellEnvSeen = nil
	if err := rt.NodeShell(context.Background(), sess, "control-plane", nil); err != nil {
		t.Fatalf("NodeShell(blind): %v", err)
	}
	for _, kv := range shellEnvSeen {
		if strings.HasPrefix(kv, "SEV_SCENARIO_ID=") || strings.Contains(kv, spec.Name()) || strings.Contains(kv, spec.Topic) {
			t.Errorf("NodeShell env leaked scenario: %q", kv)
		}
	}

	combined := out.String() + "\n" + errBuf.String()
	for _, forbidden := range []string{spec.ID, spec.Name(), spec.Title, spec.Topic} {
		if strings.Contains(strings.ToLower(combined), strings.ToLower(forbidden)) {
			t.Errorf("kind blind output leaked %q:\n%s", forbidden, combined)
		}
	}
}

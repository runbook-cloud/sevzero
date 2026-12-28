package vm

import (
	"bytes"
	"context"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/runbook-cloud/sevzero/internal/scenario"
	"github.com/runbook-cloud/sevzero/internal/session"
)

func TestVMBlindStartAndShellNoLeaks(t *testing.T) {
	t.Parallel()
	root := t.TempDir()
	dir := filepath.Join(root, "linux", "secret-topic", "secret-slug")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	specYAML := `spec_version: 1
id: linux/secret-topic/secret-slug
title: Secret VM Failure
description: Detailed VM brief that must remain hidden in blind mode.
symptom: "Pager alert: storage volumes on this host stopped accepting writes."
track: linux
topic: secret-topic
level: intermediate
time_limit: 20m
type: fix
runtime: vm
vm:
  extra_disks:
    - name: secret-lvm-vol
      size: 2GiB
    - name: secret-swap-dev
      size: 1GiB
hints:
  - Inspect block devices.
`
	if err := os.WriteFile(filepath.Join(dir, scenario.FileSpec), []byte(specYAML), 0o644); err != nil {
		t.Fatal(err)
	}
	for _, f := range []string{scenario.FileSetup, scenario.FileCheck, scenario.FileSolution} {
		if err := os.WriteFile(filepath.Join(dir, f), []byte("#!/usr/bin/env bash\necho ok\n"), 0o755); err != nil {
			t.Fatal(err)
		}
	}
	spec, err := scenario.Load(dir)
	if err != nil {
		t.Fatal(err)
	}

	store := session.NewStore(t.TempDir())
	sess, err := store.CreateBlind(spec.ID, spec.Track, spec.Duration())
	if err != nil {
		t.Fatal(err)
	}

	var out bytes.Buffer
	var calls []string
	var shellEnvSeen []string
	rt, err := New(context.Background(), Options{
		Out:      &out,
		goos:     "darwin",
		lookPath: func(string) (string, error) { return "/usr/local/bin/limactl", nil },
		environ:  func() []string { return []string{"PATH=/usr/bin", "SEV_SCENARIO_ID=inherited/secret/leak"} },
		run: func(_ context.Context, c command, _ io.Writer) (result, error) {
			calls = append(calls, c.name+" "+strings.Join(c.args, " "))
			return result{exitCode: 0, stdout: "ok\n"}, nil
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

	instance := sess.Runtime[keyVMInstance]
	if !strings.HasPrefix(instance, "sev-blind-") {
		t.Errorf("VM instance = %q, want sev-blind-*", instance)
	}
	wantDisks := instance + "-disk-1," + instance + "-disk-2"
	if got := sess.Runtime[keyVMDisks]; got != wantDisks {
		t.Errorf("vm_disks = %q, want %q", got, wantDisks)
	}

	limaYAML, err := os.ReadFile(sess.Runtime[keyVMConfig])
	if err != nil {
		t.Fatal(err)
	}

	if err := rt.Shell(context.Background(), sess, nil); err != nil {
		t.Fatalf("Shell(blind): %v", err)
	}
	for _, kv := range shellEnvSeen {
		if strings.HasPrefix(kv, "SEV_SCENARIO_ID=") || strings.Contains(kv, "inherited/secret/leak") {
			t.Errorf("VM Shell env leaked SEV_SCENARIO_ID: %q", kv)
		}
	}

	joinedCalls := strings.Join(calls, "\n")
	if strings.Contains(joinedCalls, "SEV_SCENARIO_ID=") {
		t.Errorf("VM Exec args leaked SEV_SCENARIO_ID:\n%s", joinedCalls)
	}
	surface := strings.Join([]string{out.String(), joinedCalls, string(limaYAML), sess.Runtime[keyVMConfig]}, "\n")
	for _, forbidden := range []string{spec.ID, spec.Name(), spec.Title, spec.Topic, "secret-lvm-vol", "secret-swap-dev"} {
		if strings.Contains(strings.ToLower(surface), strings.ToLower(forbidden)) {
			t.Errorf("VM blind surface leaked %q:\n%s", forbidden, surface)
		}
	}
}

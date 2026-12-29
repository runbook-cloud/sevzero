package docker

import (
	"bytes"
	"context"
	"net/http"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"

	"github.com/runbook-cloud/sevzero/internal/scenario"
	"github.com/runbook-cloud/sevzero/internal/session"
)

func makeBlindDockerScenario(t *testing.T) *scenario.Spec {
	t.Helper()
	dir := filepath.Join(t.TempDir(), "linux", "secret-topic", "secret-slug")
	writeFiles(t, dir, map[string]string{
		"scenario.yaml": `spec_version: 1
id: linux/secret-topic/secret-slug
title: Secret Docker Failure
description: Detailed description that must never appear in blind mode.
symptom: "Pager alert: background exports are stalling on this host."
track: linux
topic: secret-topic
level: intermediate
time_limit: 15m
type: fix
hints:
  - Inspect running processes.
`,
		"Dockerfile":  "FROM scratch\n# secret-slug secret-topic Secret Docker Failure\nUSER sev\n",
		"setup.sh":    "#!/usr/bin/env bash\necho setup-ok\n",
		"check.sh":    "#!/usr/bin/env bash\necho check-ok\n",
		"solution.sh": "#!/usr/bin/env bash\necho sol\n",
	})
	spec, err := scenario.Load(dir)
	if err != nil {
		t.Fatalf("scenario.Load: %v", err)
	}
	return spec
}

func TestBlindImageTag(t *testing.T) {
	if got := BlindImageTag("abcdef0123456789abcdef"); got != "sevzero/blind:abcdef012345" {
		t.Errorf("BlindImageTag = %q", got)
	}
	if got := BlindImageTag("short"); got != "sevzero/blind:short" {
		t.Errorf("BlindImageTag(short) = %q", got)
	}
}

func TestDockerBlindStartNoLeaks(t *testing.T) {
	spec := makeBlindDockerScenario(t)
	store := session.NewStore(t.TempDir())
	sess, err := store.CreateBlind(spec.ID, spec.Track, spec.Duration())
	if err != nil {
		t.Fatal(err)
	}

	d := newMockDaemon(t)
	var inspects atomic.Int32
	d.imageInspectFn = func(string) (int, any) {
		if inspects.Add(1) == 1 {
			return http.StatusNotFound, map[string]string{"message": "No such image"}
		}
		return http.StatusOK, map[string]any{"Id": "sha256:blindimg", "Config": map[string]any{"User": "sev"}}
	}
	// Fake docker build prints noisy Dockerfile steps that would leak if streamed!
	cli := makeFakeDockerCLI(t, "cat >/dev/null\necho '#1 [1/2] RUN echo secret-slug secret-topic Secret Docker Failure'\necho '#2 exporting to image' >&2")

	var out bytes.Buffer
	rt := d.newRuntime(t, Options{Out: &out, DockerBinary: cli})
	if err := rt.Start(context.Background(), spec, sess); err != nil {
		t.Fatalf("Start(blind): %v", err)
	}

	forbidden := []string{spec.ID, spec.Name(), spec.Title, spec.Topic, "sevzero/linux-"}
	output := out.String()
	if !strings.Contains(output, "building scenario image...") {
		t.Errorf("expected generic blind build message, got:\n%s", output)
	}
	if strings.Contains(output, "sevzero/blind:") {
		t.Errorf("blind build progress leaked image tag:\n%s", output)
	}
	for _, f := range forbidden {
		if strings.Contains(strings.ToLower(output), strings.ToLower(f)) {
			t.Errorf("docker blind output leaked %q:\n%s", f, output)
		}
	}

	d.mu.Lock()
	createBody := d.lastCreateBody
	execBody := d.lastExecCreate
	d.mu.Unlock()

	if got, _ := createBody["Hostname"].(string); got != sess.ID {
		t.Errorf("container Hostname = %q, want %q", got, sess.ID)
	}
	if got, _ := createBody["Image"].(string); !strings.HasPrefix(got, "sevzero/blind:") {
		t.Errorf("container Image = %q, want sevzero/blind:<hash>", got)
	}
	if labels, _ := createBody["Labels"].(map[string]any); labels[labelScenario] != "blind" {
		t.Errorf("label %s = %v, want blind", labelScenario, labels[labelScenario])
	}
	if envAny, ok := createBody["Env"].([]any); ok {
		for _, v := range envAny {
			if s, _ := v.(string); strings.HasPrefix(s, "SEV_SCENARIO_ID=") || strings.Contains(s, "secret") {
				t.Errorf("container Config.Env leaked scenario: %q", s)
			}
		}
	}
	if execEnv, ok := execBody["Env"].([]any); ok {
		for _, v := range execEnv {
			if s, _ := v.(string); strings.HasPrefix(s, "SEV_SCENARIO_ID=") || strings.Contains(s, "secret") {
				t.Errorf("setup exec Env leaked scenario: %q", s)
			}
		}
	}
}

func TestDockerBlindBuildErrorSanitized(t *testing.T) {
	spec := makeBlindDockerScenario(t)
	store := session.NewStore(t.TempDir())
	sess, err := store.CreateBlind(spec.ID, spec.Track, spec.Duration())
	if err != nil {
		t.Fatal(err)
	}

	d := newMockDaemon(t)
	d.imageInspectFn = func(string) (int, any) {
		return http.StatusNotFound, map[string]string{"message": "No such image"}
	}
	cli := makeFakeDockerCLI(t, "cat >/dev/null\necho 'Dockerfile failed on secret-slug secret-topic' >&2\nexit 1")

	var out bytes.Buffer
	rt := d.newRuntime(t, Options{Out: &out, DockerBinary: cli})
	err = rt.Start(context.Background(), spec, sess)
	if err == nil {
		t.Fatal("expected build failure")
	}
	combined := out.String() + "\n" + err.Error()
	for _, f := range []string{spec.ID, spec.Name(), spec.Title, spec.Topic, "Dockerfile failed", "sevzero/blind:"} {
		if strings.Contains(strings.ToLower(combined), strings.ToLower(f)) {
			t.Errorf("blind build failure leaked %q:\n%s", f, combined)
		}
	}
}

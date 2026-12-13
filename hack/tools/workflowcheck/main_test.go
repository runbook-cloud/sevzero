package main

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func writeWorkflow(t *testing.T, dir, name, content string) {
	t.Helper()
	full := filepath.Join(dir, ".github", "workflows", name)
	if err := os.MkdirAll(filepath.Dir(full), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(full, []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
}

func TestRepositoryWorkflowsPass(t *testing.T) {
	t.Parallel()
	var stdout, stderr bytes.Buffer
	code := run([]string{"--root", "../../.."}, &stdout, &stderr)
	if code != 0 {
		t.Fatalf("expected repository workflows to pass, got exit %d:\n%s", code, stderr.String())
	}
	if !strings.Contains(stdout.String(), "workflowcheck: ok") {
		t.Fatalf("expected ok message, got %q", stdout.String())
	}
}

func TestWorkflowViolations(t *testing.T) {
	t.Parallel()

	cases := []struct {
		name     string
		yaml     string
		wantRule string
	}{
		{
			name: "unpinned action tag",
			yaml: `name: bad
on: [push]
permissions: {}
jobs:
  build:
    runs-on: ubuntu-latest
    steps:
      - uses: actions/checkout@v4
`,
			wantRule: "[pinned-uses]",
		},
		{
			name: "unpinned docker action",
			yaml: `name: bad
on: [push]
permissions: {}
jobs:
  build:
    runs-on: ubuntu-latest
    steps:
      - uses: docker://alpine:3.20
`,
			wantRule: "[pinned-uses]",
		},
		{
			name: "missing top-level permissions",
			yaml: `name: bad
on: [push]
jobs:
  build:
    runs-on: ubuntu-latest
    steps:
      - run: echo ok
`,
			wantRule: "[top-level-permissions]",
		},
		{
			name: "write top-level permissions",
			yaml: `name: bad
on: [push]
permissions:
  contents: write
jobs:
  build:
    runs-on: ubuntu-latest
    steps:
      - run: echo ok
`,
			wantRule: "[top-level-permissions]",
		},
		{
			name: "write-all top-level permissions",
			yaml: `name: bad
on: [push]
permissions: write-all
jobs:
  build:
    runs-on: ubuntu-latest
    steps:
      - run: echo ok
`,
			wantRule: "[top-level-permissions]",
		},
		{
			name: "pull_request_target mapping",
			yaml: `name: bad
on:
  pull_request_target:
    types: [opened]
permissions: {}
jobs:
  build:
    runs-on: ubuntu-latest
    steps:
      - run: echo ok
`,
			wantRule: "[pull-request-target]",
		},
		{
			name: "pull_request_target sequence",
			yaml: `name: bad
on: [push, pull_request_target]
permissions: {}
jobs:
  build:
    runs-on: ubuntu-latest
    steps:
      - run: echo ok
`,
			wantRule: "[pull-request-target]",
		},
		{
			name: "pull_request_target scalar",
			yaml: `name: bad
on: pull_request_target
permissions: {}
jobs:
  build:
    runs-on: ubuntu-latest
    steps:
      - run: echo ok
`,
			wantRule: "[pull-request-target]",
		},
		{
			name: "untrusted github.event interpolation in run",
			yaml: `name: bad
on: [issues]
permissions: {}
jobs:
  build:
    runs-on: ubuntu-latest
    steps:
      - run: echo "${{ github.event.issue.title }}"
`,
			wantRule: "[untrusted-interpolation]",
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			dir := t.TempDir()
			writeWorkflow(t, dir, "test.yml", tc.yaml)

			var stdout, stderr bytes.Buffer
			code := run([]string{"--root", dir}, &stdout, &stderr)
			if code != 1 {
				t.Fatalf("expected exit 1, got %d; stdout=%q stderr=%q", code, stdout.String(), stderr.String())
			}
			if !strings.Contains(stderr.String(), tc.wantRule) {
				t.Fatalf("expected stderr to contain %q, got:\n%s", tc.wantRule, stderr.String())
			}
		})
	}
}

func TestValidWorkflowVariations(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	writeWorkflow(t, dir, "good.yml", `name: good
on:
  pull_request:
permissions: read-all
jobs:
  reuse:
    uses: ./.github/workflows/local.yml
  build:
    runs-on: ubuntu-latest
    permissions:
      contents: write
    steps:
      - uses: actions/checkout@3d3c42e5aac5ba805825da76410c181273ba90b1
      - uses: docker://alpine@sha256:0123456789abcdef0123456789abcdef0123456789abcdef0123456789abcdef
      - env:
          TITLE: ${{ github.event.pull_request.title }}
        run: printf '%s\n' "$TITLE"
`)

	var stdout, stderr bytes.Buffer
	if code := run([]string{"--root", dir}, &stdout, &stderr); code != 0 {
		t.Fatalf("expected exit 0, got %d; stderr=%q", code, stderr.String())
	}
}

func TestRunErrors(t *testing.T) {
	t.Parallel()
	var stdout, stderr bytes.Buffer
	if code := run([]string{"--bad-flag"}, &stdout, &stderr); code != 2 {
		t.Fatalf("expected exit 2, got %d", code)
	}
	stderr.Reset()
	if code := run([]string{"--root", t.TempDir()}, &stdout, &stderr); code != 1 {
		t.Fatalf("expected exit 1 for missing workflows dir, got %d", code)
	}
}

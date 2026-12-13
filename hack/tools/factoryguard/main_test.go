package main

import (
	"bytes"
	"os"
	"os/exec"
	"path/filepath"
	"testing"
)

func initTestRepo(t *testing.T) string {
	t.Helper()
	dir := t.TempDir()

	git := func(args ...string) {
		t.Helper()
		cmd := exec.Command("git", args...)
		cmd.Dir = dir
		if out, err := cmd.CombinedOutput(); err != nil {
			t.Fatalf("git %v failed: %v\n%s", args, err, out)
		}
	}

	git("init", "-q", "-b", "main")
	git("config", "user.name", "Factory Guard Test")
	git("config", "user.email", "guard-test@example.invalid")
	git("config", "commit.gpgsign", "false")

	files := map[string]string{
		"CLAUDE.md":                 "initial\n",
		".github/workflows/ci.yml":  "initial\n",
		"internal/policy/policy.go": "initial\n",
		"docs/scenarios.md":         "initial\n",
		"cmd/sev/root.go":           "initial\n",
	}
	for rel, content := range files {
		writeFile(t, dir, rel, content)
	}
	git("add", "-A")
	git("commit", "-q", "-m", "initial commit")
	return dir
}

func writeFile(t *testing.T, dir, rel, content string) {
	t.Helper()
	full := filepath.Join(dir, rel)
	if err := os.MkdirAll(filepath.Dir(full), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(full, []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
}

func gitCommitAll(t *testing.T, dir, msg string) {
	t.Helper()
	for _, args := range [][]string{{"add", "-A"}, {"commit", "-q", "-m", msg}} {
		cmd := exec.Command("git", args...)
		cmd.Dir = dir
		if out, err := cmd.CombinedOutput(); err != nil {
			t.Fatalf("git %v failed: %v\n%s", args, err, out)
		}
	}
}

func TestUsageAndUnknownRole(t *testing.T) {
	t.Parallel()
	var buf bytes.Buffer
	if code := run(nil, ".", &buf); code != 2 {
		t.Fatalf("expected exit 2 for missing args, got %d", code)
	}
	buf.Reset()
	if code := run([]string{"admin"}, ".", &buf); code != 2 {
		t.Fatalf("expected exit 2 for unknown role, got %d", code)
	}
}

func TestBuilderPolicy(t *testing.T) {
	t.Parallel()

	forbidden := []string{
		".github/workflows/ci.yml",
		".github/scorecard-baseline.json",
		"docs/openssf-evidence.md",
		"SECURITY.md",
		"GOVERNANCE.md",
		"internal/policy/policy.go",
		"manifests/chaos-mesh/crd.yaml",
		"scenarios/k8s/x/y/manifests/chaos-mesh/a.yaml",
		"scenarios/k8s/_addons/cilium/10-cilium.yaml",
	}
	for _, p := range forbidden {
		t.Run("rejects "+p, func(t *testing.T) {
			t.Parallel()
			dir := initTestRepo(t)
			writeFile(t, dir, p, "modified\n")

			var buf bytes.Buffer
			if code := run([]string{"builder"}, dir, &buf); code != 1 {
				t.Fatalf("expected builder to reject uncommitted %s, got %d", p, code)
			}

			gitCommitAll(t, dir, "touch "+p)
			buf.Reset()
			if code := run([]string{"builder", "HEAD~1"}, dir, &buf); code != 1 {
				t.Fatalf("expected builder to reject committed %s, got %d", p, code)
			}
		})
	}

	t.Run("allows scenarios docs and addon README", func(t *testing.T) {
		t.Parallel()
		dir := initTestRepo(t)
		writeFile(t, dir, "scenarios/linux/process/foo/check.sh", "#!/usr/bin/env bash\n")
		writeFile(t, dir, "docs/scenarios.md", "updated\n")
		writeFile(t, dir, "scenarios/k8s/_addons/cilium/README.md", "# Cilium\n")

		var buf bytes.Buffer
		if code := run([]string{"builder"}, dir, &buf); code != 0 {
			t.Fatalf("expected pass, got %d: %s", code, buf.String())
		}

		gitCommitAll(t, dir, "allowed builder changes")
		buf.Reset()
		if code := run([]string{"builder", "HEAD~1"}, dir, &buf); code != 0 {
			t.Fatalf("expected pass for committed changes, got %d: %s", code, buf.String())
		}
	})
}

func TestReviewerPolicy(t *testing.T) {
	t.Parallel()

	t.Run("clean tree passes", func(t *testing.T) {
		t.Parallel()
		dir := initTestRepo(t)
		var buf bytes.Buffer
		if code := run([]string{"reviewer"}, dir, &buf); code != 0 {
			t.Fatalf("expected pass, got %d: %s", code, buf.String())
		}
	})

	t.Run("rejects modified tracked file", func(t *testing.T) {
		t.Parallel()
		dir := initTestRepo(t)
		writeFile(t, dir, "docs/scenarios.md", "edit\n")
		var buf bytes.Buffer
		if code := run([]string{"reviewer"}, dir, &buf); code != 1 {
			t.Fatalf("expected exit 1, got %d", code)
		}
	})

	t.Run("rejects untracked file", func(t *testing.T) {
		t.Parallel()
		dir := initTestRepo(t)
		writeFile(t, dir, "tmp-note.txt", "untracked\n")
		var buf bytes.Buffer
		if code := run([]string{"reviewer"}, dir, &buf); code != 1 {
			t.Fatalf("expected exit 1, got %d", code)
		}
	})

	t.Run("allows base-restored Claude instruction files but rejects edits", func(t *testing.T) {
		t.Parallel()
		dir := initTestRepo(t)
		writeFile(t, dir, "CLAUDE.md", "pr-branch version\n")
		writeFile(t, dir, "AGENTS.md", "pr-branch agents\n")
		gitCommitAll(t, dir, "update instructions on PR branch")

		// Simulate claude-code-action restoring CLAUDE.md from base (HEAD~1).
		writeFile(t, dir, "CLAUDE.md", "initial\n")
		var buf bytes.Buffer
		if code := run([]string{"reviewer", "HEAD~1"}, dir, &buf); code != 0 {
			t.Fatalf("expected pass for base-restored CLAUDE.md, got %d: %s", code, buf.String())
		}

		// Tampering with CLAUDE.md to content not matching base must still fail.
		writeFile(t, dir, "CLAUDE.md", "tampered\n")
		buf.Reset()
		if code := run([]string{"reviewer", "HEAD~1"}, dir, &buf); code != 1 {
			t.Fatalf("expected exit 1 for tampered CLAUDE.md, got %d", code)
		}
	})
}

func TestRetroPolicy(t *testing.T) {
	t.Parallel()

	forbidden := []string{
		"cmd/sev/root.go",
		"scenarios/foo/bar/baz/check.sh",
		".github/CODEOWNERS",
		".github/scorecard-baseline.json",
		"docs/openssf-evidence.md",
		"SECURITY.md",
		"GOVERNANCE.md",
	}
	for _, p := range forbidden {
		t.Run("rejects "+p, func(t *testing.T) {
			t.Parallel()
			dir := initTestRepo(t)
			writeFile(t, dir, p, "modified\n")

			var buf bytes.Buffer
			if code := run([]string{"retro"}, dir, &buf); code != 1 {
				t.Fatalf("expected retro to reject uncommitted %s, got %d", p, code)
			}

			gitCommitAll(t, dir, "touch "+p)
			buf.Reset()
			if code := run([]string{"retro", "HEAD~1"}, dir, &buf); code != 1 {
				t.Fatalf("expected retro to reject committed %s, got %d", p, code)
			}
		})
	}

	t.Run("allows allowlist and rejects mixed working tree", func(t *testing.T) {
		t.Parallel()
		dir := initTestRepo(t)
		writeFile(t, dir, "CLAUDE.md", "learned rule\n")
		writeFile(t, dir, ".claude/skills/new-k8s-scenario/references/shortcuts.md", "shortcut\n")
		writeFile(t, dir, ".claude/skills/new-linux-scenario/references/check-patterns.md", "pattern\n")
		writeFile(t, dir, ".factory/metrics.jsonl", `{"ok":true}`+"\n")
		writeFile(t, dir, ".factory/prompts/retro.md", "# retro\n")

		var buf bytes.Buffer
		if code := run([]string{"retro"}, dir, &buf); code != 0 {
			t.Fatalf("expected pass, got %d: %s", code, buf.String())
		}

		gitCommitAll(t, dir, "allowed retro changes")
		buf.Reset()
		if code := run([]string{"retro", "HEAD~1"}, dir, &buf); code != 0 {
			t.Fatalf("expected pass for committed allowlist, got %d: %s", code, buf.String())
		}

		writeFile(t, dir, "cmd/sev/root.go", "bad\n")
		buf.Reset()
		if code := run([]string{"retro", "HEAD~1"}, dir, &buf); code != 1 {
			t.Fatalf("expected exit 1 on mixed working tree, got %d", code)
		}
	})
}

func TestDocsPolicy(t *testing.T) {
	t.Parallel()

	forbidden := []string{
		"cmd/sev/root.go",
		"hack/tools/docsgen/main.go",
		"SECURITY.md",
		"GOVERNANCE.md",
		"CHANGELOG.md",
		".github/workflows/ci.yml",
		".github/PULL_REQUEST_TEMPLATE.md",
		"docs/openssf-evidence.md",
		".factory/prompts/docs.md",
		"scenarios/k8s/_addons/cilium/README.md",
	}
	for _, p := range forbidden {
		t.Run("rejects "+p, func(t *testing.T) {
			t.Parallel()
			dir := initTestRepo(t)
			writeFile(t, dir, p, "modified\n")

			var buf bytes.Buffer
			if code := run([]string{"docs"}, dir, &buf); code != 1 {
				t.Fatalf("expected docs role to reject uncommitted %s, got %d", p, code)
			}

			gitCommitAll(t, dir, "touch "+p)
			buf.Reset()
			if code := run([]string{"docs", "HEAD~1"}, dir, &buf); code != 1 {
				t.Fatalf("expected docs role to reject committed %s, got %d", p, code)
			}
		})
	}

	t.Run("allows markdown docs outside forbidden paths", func(t *testing.T) {
		t.Parallel()
		dir := initTestRepo(t)
		allowed := []string{
			"README.md",
			"docs/scenarios.md",
			"CONTRIBUTING.md",
			"AGENTS.md",
			"CLAUDE.md",
		}
		for _, p := range allowed {
			writeFile(t, dir, p, "updated\n")
		}

		var buf bytes.Buffer
		if code := run([]string{"docs"}, dir, &buf); code != 0 {
			t.Fatalf("expected pass for allowlisted docs, got %d: %s", code, buf.String())
		}

		gitCommitAll(t, dir, "allowed docs changes")
		buf.Reset()
		if code := run([]string{"docs", "HEAD~1"}, dir, &buf); code != 0 {
			t.Fatalf("expected pass for committed allowlisted docs, got %d: %s", code, buf.String())
		}

		writeFile(t, dir, "SECURITY.md", "bad\n")
		buf.Reset()
		if code := run([]string{"docs", "HEAD~1"}, dir, &buf); code != 1 {
			t.Fatalf("expected exit 1 on mixed working tree with SECURITY.md, got %d", code)
		}
	})
}

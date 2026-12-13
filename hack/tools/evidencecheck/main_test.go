package main

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func writeEvidenceFixture(t *testing.T, dir string) {
	t.Helper()
	files := map[string]string{
		"docs/openssf-evidence.md": `# Evidence

| Criterion | Category | Evidence paths | Proving mechanism |
|---|---|---|---|
| ` + "`security_policy`" + ` | Reporting | ` + "`SECURITY.md`" + ` | Security policy |
| ` + "`governance`" + ` | Basics | ` + "`GOVERNANCE.md`, `CODE_OF_CONDUCT.md`" + ` | Governance and CoC |
`,
		"SECURITY.md":        "# Security\n",
		"GOVERNANCE.md":      "# Governance\n",
		"CODE_OF_CONDUCT.md": "# CoC\n",
		"Makefile":           "MIN_COVERAGE ?= 80.0\n",
		".github/workflows/ci.yml": `
      - run: make coverage
      - run: grep Signed-off-by:
      - run: govulncheck ./...
`,
		".github/workflows/release.yml": `
      - run: cosign sign-blob
      - uses: actions/attest-build-provenance@4d101475d8b20a2381f78447822ac1eab6504dd8
`,
	}
	for rel, content := range files {
		full := filepath.Join(dir, rel)
		if err := os.MkdirAll(filepath.Dir(full), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(full, []byte(content), 0o644); err != nil {
			t.Fatal(err)
		}
	}
}

func TestRepositoryEvidencePasses(t *testing.T) {
	t.Parallel()
	var stdout, stderr bytes.Buffer
	code := run([]string{"--root", "../../.."}, &stdout, &stderr)
	if code != 0 {
		t.Fatalf("expected repository evidencecheck to pass, got %d:\n%s", code, stderr.String())
	}
	if !strings.Contains(stdout.String(), "evidencecheck: ok") {
		t.Fatalf("expected ok message, got %q", stdout.String())
	}
}

func TestDetectsRemovedEvidencePath(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	writeEvidenceFixture(t, dir)

	if err := os.Remove(filepath.Join(dir, "GOVERNANCE.md")); err != nil {
		t.Fatal(err)
	}

	var stdout, stderr bytes.Buffer
	code := run([]string{"--root", dir}, &stdout, &stderr)
	if code != 1 {
		t.Fatalf("expected exit 1 when evidence file is removed, got %d", code)
	}
	out := stderr.String()
	if !strings.Contains(out, `criterion "governance" at risk`) {
		t.Fatalf("expected stderr to name criterion at risk, got:\n%s", out)
	}
	if !strings.Contains(out, `"GOVERNANCE.md" does not exist`) {
		t.Fatalf("expected stderr to name missing file, got:\n%s", out)
	}
}

func TestDetectsMissingEnforcementMarkers(t *testing.T) {
	t.Parallel()

	cases := []struct {
		name          string
		file          string
		content       string
		wantCriterion string
	}{
		{
			name:          "missing MIN_COVERAGE in Makefile",
			file:          "Makefile",
			content:       "all: build\n",
			wantCriterion: `criterion "test_statement_coverage80" at risk`,
		},
		{
			name:          "missing cosign in release.yml",
			file:          ".github/workflows/release.yml",
			content:       "uses: actions/attest-build-provenance@abc\n",
			wantCriterion: `criterion "signed_releases" at risk`,
		},
		{
			name:          "missing SLSA provenance in release.yml",
			file:          ".github/workflows/release.yml",
			content:       "run: cosign sign-blob\n",
			wantCriterion: `criterion "slsa_provenance" at risk`,
		},
		{
			name:          "missing DCO in ci.yml",
			file:          ".github/workflows/ci.yml",
			content:       "run: make coverage\nrun: govulncheck\n",
			wantCriterion: `criterion "dco" at risk`,
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			dir := t.TempDir()
			writeEvidenceFixture(t, dir)
			if err := os.WriteFile(filepath.Join(dir, tc.file), []byte(tc.content), 0o644); err != nil {
				t.Fatal(err)
			}

			var stdout, stderr bytes.Buffer
			code := run([]string{"--root", dir}, &stdout, &stderr)
			if code != 1 {
				t.Fatalf("expected exit 1, got %d", code)
			}
			if !strings.Contains(stderr.String(), tc.wantCriterion) {
				t.Fatalf("expected %q in stderr, got:\n%s", tc.wantCriterion, stderr.String())
			}
		})
	}
}

func TestRunErrors(t *testing.T) {
	t.Parallel()
	var stdout, stderr bytes.Buffer
	if code := run([]string{"--unknown"}, &stdout, &stderr); code != 2 {
		t.Fatalf("expected exit 2, got %d", code)
	}
	stderr.Reset()
	if code := run([]string{"--root", t.TempDir()}, &stdout, &stderr); code != 1 {
		t.Fatalf("expected exit 1 for missing evidence doc, got %d", code)
	}
}

package main

import (
	"bytes"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

type roundTripFunc func(*http.Request) (*http.Response, error)

func (f roundTripFunc) RoundTrip(r *http.Request) (*http.Response, error) {
	return f(r)
}

func fakeHTTPClient(status int, body string) *http.Client {
	return &http.Client{
		Transport: roundTripFunc(func(r *http.Request) (*http.Response, error) {
			return &http.Response{
				StatusCode: status,
				Header:     http.Header{"Content-Type": []string{"application/json"}},
				Body:       io.NopCloser(strings.NewReader(body)),
				Request:    r,
			}, nil
		}),
	}
}

const testBaselineJSON = `{
  "repo": "github.com/thiha-min-thant/sevzero",
  "api_url": "https://api.scorecard.dev/projects/github.com/thiha-min-thant/sevzero",
  "min_score": 7.5,
  "checks": {
    "Branch-Protection": 10,
    "Code-Review": 4,
    "Maintained": 0,
    "Packaging": 10,
    "Pinned-Dependencies": 10,
    "Token-Permissions": 10
  }
}`

const passingReportJSON = `{
  "date": "2026-12-13",
  "repo": {
    "name": "github.com/thiha-min-thant/sevzero",
    "commit": "1041d3c"
  },
  "score": 8.4,
  "checks": [
    {"name": "Branch-Protection", "score": 10, "reason": "branch protection fully enabled"},
    {"name": "Code-Review", "score": 4, "reason": "some commits reviewed"},
    {"name": "Maintained", "score": 0, "reason": "0 commits in window"},
    {"name": "Packaging", "score": 10, "reason": "packaging workflow detected"},
    {"name": "Pinned-Dependencies", "score": 10, "reason": "all dependencies pinned"},
    {"name": "Token-Permissions", "score": 10, "reason": "least privilege tokens"}
  ]
}`

const regressedReportJSON = `{
  "date": "2026-12-13",
  "repo": {
    "name": "github.com/thiha-min-thant/sevzero",
    "commit": "deadbeef1234"
  },
  "score": 6.8,
  "checks": [
    {"name": "Branch-Protection", "score": 10, "reason": "branch protection fully enabled"},
    {"name": "Code-Review", "score": 4, "reason": "some commits reviewed"},
    {"name": "Maintained", "score": 0, "reason": "0 commits in window"},
    {"name": "Packaging", "score": 10, "reason": "packaging workflow detected"},
    {"name": "Pinned-Dependencies", "score": 6, "reason": "unpinned action detected"},
    {"name": "Token-Permissions", "score": 0, "reason": "top-level write permissions"}
  ]
}`

func writeTestFile(t *testing.T, dir, rel, content string) {
	t.Helper()
	full := filepath.Join(dir, rel)
	if err := os.MkdirAll(filepath.Dir(full), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(full, []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
}

func TestRunPassesOnBaselineMatch(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	writeTestFile(t, dir, ".github/scorecard-baseline.json", testBaselineJSON)
	writeTestFile(t, dir, "report.json", passingReportJSON)

	var stdout, stderr bytes.Buffer
	code := run([]string{"--root", dir, "--input", "report.json"}, &stdout, &stderr, nil)
	if code != 0 {
		t.Fatalf("expected exit 0, got %d; stdout=%q stderr=%q", code, stdout.String(), stderr.String())
	}
	if stdout.Len() != 0 {
		t.Fatalf("expected empty stdout on pass, got %q", stdout.String())
	}
	if !strings.Contains(stderr.String(), "scorecardgate: ok") {
		t.Fatalf("expected ok summary on stderr, got %q", stderr.String())
	}
}

func TestRunDetectsScoreAndCheckRegressions(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	writeTestFile(t, dir, ".github/scorecard-baseline.json", testBaselineJSON)
	reportAbs := filepath.Join(dir, "regressed.json")
	writeTestFile(t, dir, "regressed.json", regressedReportJSON)

	var stdout, stderr bytes.Buffer
	code := run([]string{"--root", dir, "--input", reportAbs}, &stdout, &stderr, nil)
	if code != 1 {
		t.Fatalf("expected exit 1 on regression, got %d; stderr=%q", code, stderr.String())
	}

	out := stdout.String()
	for _, want := range []string{
		"OpenSSF Scorecard Regression Detected",
		"deadbeef1234",
		"6.8",
		"7.5",
		"`Pinned-Dependencies`",
		"unpinned action detected",
		"`Token-Permissions`",
		"top-level write permissions",
	} {
		if !strings.Contains(out, want) {
			t.Errorf("expected markdown output to contain %q, got:\n%s", want, out)
		}
	}
	if strings.Contains(out, "`Branch-Protection`") {
		t.Errorf("non-regressed check Branch-Protection should not be listed in regressed table:\n%s", out)
	}
}

func TestRunDetectsMissingCheck(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	writeTestFile(t, dir, ".github/scorecard-baseline.json", testBaselineJSON)
	writeTestFile(t, dir, "missing.json", `{
  "date": "2026-12-13",
  "repo": {"name": "github.com/thiha-min-thant/sevzero", "commit": "abc123"},
  "score": 8.0,
  "checks": [
    {"name": "Branch-Protection", "score": 10, "reason": "ok"},
    {"name": "Code-Review", "score": 4, "reason": "ok"},
    {"name": "Maintained", "score": 0, "reason": "ok"},
    {"name": "Packaging", "score": 10, "reason": "ok"},
    {"name": "Pinned-Dependencies", "score": 10, "reason": "ok"}
  ]
}`)

	var stdout, stderr bytes.Buffer
	code := run([]string{"--root", dir, "--input", "missing.json"}, &stdout, &stderr, nil)
	if code != 1 {
		t.Fatalf("expected exit 1 for missing check, got %d", code)
	}
	if !strings.Contains(stdout.String(), "`Token-Permissions` | 10 | missing |") {
		t.Fatalf("expected missing check row in output, got:\n%s", stdout.String())
	}
}

func TestRunFetchesLiveAPI(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	writeTestFile(t, dir, ".github/scorecard-baseline.json", testBaselineJSON)

	var stdout, stderr bytes.Buffer
	client := fakeHTTPClient(http.StatusOK, passingReportJSON)
	code := run([]string{"--root", dir, "--url", "https://api.scorecard.dev/projects/github.com/thiha-min-thant/sevzero"}, &stdout, &stderr, client)
	if code != 0 {
		t.Fatalf("expected exit 0 from live fetch, got %d; stderr=%q", code, stderr.String())
	}
}

func TestRunErrors(t *testing.T) {
	t.Parallel()

	t.Run("bad flag", func(t *testing.T) {
		t.Parallel()
		var stdout, stderr bytes.Buffer
		if code := run([]string{"--unknown"}, &stdout, &stderr, nil); code != 2 {
			t.Fatalf("expected exit 2, got %d", code)
		}
	})

	t.Run("missing baseline", func(t *testing.T) {
		t.Parallel()
		var stdout, stderr bytes.Buffer
		if code := run([]string{"--root", t.TempDir()}, &stdout, &stderr, nil); code != 1 {
			t.Fatalf("expected exit 1, got %d", code)
		}
	})

	t.Run("http non-200", func(t *testing.T) {
		t.Parallel()
		dir := t.TempDir()
		writeTestFile(t, dir, ".github/scorecard-baseline.json", testBaselineJSON)
		var stdout, stderr bytes.Buffer
		client := fakeHTTPClient(http.StatusBadGateway, "boom")
		if code := run([]string{"--root", dir, "--url", "https://api.scorecard.dev/test"}, &stdout, &stderr, client); code != 1 {
			t.Fatalf("expected exit 1 on HTTP 502, got %d", code)
		}
	})

	t.Run("malformed report json", func(t *testing.T) {
		t.Parallel()
		dir := t.TempDir()
		writeTestFile(t, dir, ".github/scorecard-baseline.json", testBaselineJSON)
		writeTestFile(t, dir, "bad.json", "{not json")
		var stdout, stderr bytes.Buffer
		if code := run([]string{"--root", dir, "--input", "bad.json"}, &stdout, &stderr, nil); code != 1 {
			t.Fatalf("expected exit 1 on malformed json, got %d", code)
		}
	})
}

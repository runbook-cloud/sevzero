package grader

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

type fakeExec struct {
	fn func(ctx context.Context, script string, env []string) (int, string, string, error)
}

func (f fakeExec) Exec(ctx context.Context, script []byte, env []string) (int, string, string, error) {
	return f.fn(ctx, string(script), env)
}

func TestParseAndValidateErrors(t *testing.T) {
	t.Parallel()

	cases := []struct {
		name string
		yaml string
	}{
		{"invalid yaml", "checks: ["},
		{"unsupported version", "version: 2\nchecks:\n  - name: a\n    kind: command\n    command: true\n    message: m\n"},
		{"no checks", "version: 1\nchecks: []\n"},
		{"missing name", "checks:\n  - kind: command\n    command: true\n    message: m\n"},
		{"missing message", "checks:\n  - name: a\n    kind: command\n    command: true\n"},
		{"negative step", "checks:\n  - name: a\n    kind: command\n    step: -1\n    command: true\n    message: m\n"},
		{"invalid regex", "checks:\n  - name: a\n    kind: command\n    command: true\n    regex: '(['\n    message: m\n"},
		{"command missing command", "checks:\n  - name: a\n    kind: command\n    message: m\n"},
		{"json_path missing command", "checks:\n  - name: a\n    kind: json_path\n    path: spec.replicas\n    message: m\n"},
		{"json_path invalid path", "checks:\n  - name: a\n    kind: json_path\n    command: echo '{}'\n    path: 'items[abc]'\n    message: m\n"},
		{"json_path unclosed bracket", "checks:\n  - name: a\n    kind: json_path\n    command: echo '{}'\n    path: 'items[0'\n    message: m\n"},
		{"file missing file_path", "checks:\n  - name: a\n    kind: file\n    message: m\n"},
		{"http missing url", "checks:\n  - name: a\n    kind: http\n    message: m\n"},
		{"unknown kind", "checks:\n  - name: a\n    kind: dns\n    message: m\n"},
		{"negative missing name", "checks:\n  - name: a\n    kind: command\n    command: true\n    message: m\nnegative:\n  - why: bad\n    run: true\n"},
		{"negative duplicate name", "checks:\n  - name: a\n    kind: command\n    command: true\n    message: m\nnegative:\n  - name: dup\n    why: bad\n    run: true\n  - name: dup\n    why: worse\n    run: true\n"},
		{"negative missing why", "checks:\n  - name: a\n    kind: command\n    command: true\n    message: m\nnegative:\n  - name: s1\n    run: true\n"},
		{"negative missing run", "checks:\n  - name: a\n    kind: command\n    command: true\n    message: m\nnegative:\n  - name: s1\n    why: bad\n"},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			if _, err := Parse([]byte(tc.yaml)); err == nil {
				t.Fatalf("expected validation error for %s", tc.name)
			}
		})
	}
}

func TestLoadFromFile(t *testing.T) {
	t.Parallel()

	dir := t.TempDir()
	path := filepath.Join(dir, "checks.yaml")
	content := `version: 1
checks:
  - name: ping
    kind: command
    command: "echo pong"
    contains: "pong"
    message: "service did not reply pong"
negative:
  - name: fake-pong
    why: "echoing pong without starting the service hides the bug"
    run: "echo fake"
`
	if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
	suite, err := Load(path)
	if err != nil {
		t.Fatalf("Load failed: %v", err)
	}
	if len(suite.Checks) != 1 || suite.Checks[0].Name != "ping" {
		t.Fatalf("unexpected suite: %+v", suite)
	}
	if len(suite.Negative) != 1 || suite.Negative[0].Name != "fake-pong" {
		t.Fatalf("unexpected negative cases: %+v", suite.Negative)
	}
	if _, err := Load(filepath.Join(dir, "missing.yaml")); err == nil {
		t.Fatal("expected error for missing file")
	}
}

func TestRunAllCheckKindsPass(t *testing.T) {
	t.Parallel()

	suite, err := Parse([]byte(`version: 1
checks:
  - name: cmd-ok
    kind: command
    step: 1
    command: "echo ready-${SEV_NONCE}"
    equals: "ready-${SEV_NONCE}"
    not_equals: "broken"
    contains: "ready-"
    not_contains: "error"
    regex: "^ready-[a-z0-9]+$"
    message: "command check failed"

  - name: k8s-deploy-replicas
    kind: json_path
    step: 2
    command: "kubectl -n ledger get deploy phoenix-api -o json"
    path: 'status.availableReplicas'
    gte: 2
    lte: 4
    gt: 1
    lt: 5
    message: "phoenix-api needs at least 2 available replicas"

  - name: k8s-deploy-nonce
    kind: json_path
    command: "kubectl -n ledger get deploy phoenix-api -o json"
    path: 'metadata.annotations["sevzero.dev/nonce"]'
    equals: "${SEV_NONCE}"
    not_empty: true
    message: "deployment nonce annotation was replaced"

  - name: k8s-container-image
    kind: json_path
    command: "kubectl -n ledger get deploy phoenix-api -o json"
    path: '$.spec.template.spec.containers[0].image'
    contains: "phoenix-api"
    message: "container image changed"

  - name: k8s-missing-is-empty
    kind: json_path
    command: "kubectl -n ledger get deploy phoenix-api -o json"
    path: 'spec.paused'
    empty: true
    message: "deployment must not be paused"

  - name: config-file
    kind: file
    file_path: "/etc/ledger/app.conf"
    contains: "mode=prod"
    not_contains: "debug=true"
    message: "config file not fixed"

  - name: lockfile-removed
    kind: file
    file_path: "/var/run/ledger.lock"
    not_exists: true
    message: "stale lockfile still exists"

  - name: health-endpoint
    kind: http
    url: "http://127.0.0.1:8080/healthz"
    status_code: 200
    contains: "ok"
    timeout_seconds: 3
    message: "health endpoint not returning 200 ok"
`))
	if err != nil {
		t.Fatalf("Parse failed: %v", err)
	}

	deployJSON := `{
  "metadata": {
    "annotations": {
      "sevzero.dev/nonce": "abc123"
    }
  },
  "spec": {
    "template": {
      "spec": {
        "containers": [{"image": "ledger/phoenix-api:1.2"}]
      }
    }
  },
  "status": {
    "availableReplicas": 2
  }
}`

	exec := fakeExec{fn: func(_ context.Context, script string, _ []string) (int, string, string, error) {
		switch {
		case strings.Contains(script, "echo ready-"):
			return 0, "ready-abc123\n", "", nil
		case strings.Contains(script, "kubectl -n ledger get deploy"):
			return 0, deployJSON, "", nil
		case strings.Contains(script, "/etc/ledger/app.conf"):
			return 0, "mode=prod\nworkers=4\n", "", nil
		case strings.Contains(script, "/var/run/ledger.lock"):
			return 44, "", "", nil
		case strings.Contains(script, "http://127.0.0.1:8080/healthz"):
			return 0, "ok\n200\n", "", nil
		default:
			return 1, "", "unexpected script: " + script, nil
		}
	}}

	res, err := suite.Run(context.Background(), exec, []string{"SEV_NONCE=abc123"})
	if err != nil {
		t.Fatalf("Run returned error: %v", err)
	}
	if !res.Passed {
		t.Fatalf("expected pass, got failures: %v\noutput:\n%s", res.Failures, res.Output)
	}
	if !strings.Contains(res.Output, "STEP 1: PASS") || !strings.Contains(res.Output, "STEP 2: PASS") {
		t.Fatalf("expected guided step markers in output: %q", res.Output)
	}
}

func TestRunFailuresAndExecutorError(t *testing.T) {
	t.Parallel()

	suite, err := Parse([]byte(`version: 1
checks:
  - name: bad-exit
    kind: command
    step: 1
    command: "false"
    message: "command exited non-zero"
  - name: bad-json-threshold
    kind: json_path
    command: "echo json"
    path: "status.ready"
    gte: 3
    message: "need 3 ready pods"
  - name: missing-file
    kind: file
    file_path: "/etc/missing.conf"
    message: "missing.conf must exist"
  - name: bad-http-status
    kind: http
    url: "http://127.0.0.1:8080/healthz"
    status_code: 200
    message: "healthz must return 200"
`))
	if err != nil {
		t.Fatalf("Parse failed: %v", err)
	}

	exec := fakeExec{fn: func(_ context.Context, script string, _ []string) (int, string, string, error) {
		switch {
		case strings.Contains(script, "false"):
			return 1, "", "", nil
		case strings.Contains(script, "echo json"):
			return 0, `{"status":{"ready":1}}`, "", nil
		case strings.Contains(script, "/etc/missing.conf"):
			return 44, "", "", nil
		case strings.Contains(script, "curl"):
			return 0, "unavailable\n503\n", "", nil
		default:
			return 1, "", "", nil
		}
	}}

	res, err := suite.Run(context.Background(), exec, nil)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if res.Passed {
		t.Fatal("expected failure")
	}
	if len(res.Failures) != 4 {
		t.Fatalf("expected 4 failures, got %d: %v", len(res.Failures), res.Failures)
	}
	if !strings.Contains(res.Output, "STEP 1: FAIL") {
		t.Fatalf("expected STEP 1: FAIL in output: %q", res.Output)
	}

	errExec := fakeExec{fn: func(_ context.Context, _ string, _ []string) (int, string, string, error) {
		return 0, "", "", errors.New("transport down")
	}}
	if _, err := suite.Run(context.Background(), errExec, nil); err == nil {
		t.Fatal("expected executor error to propagate")
	}
}

func TestEvalCommandEdgeCases(t *testing.T) {
	t.Parallel()

	wantTwo := 2
	eq := "expected"
	neq := "forbidden"

	suite := &Suite{
		Version: 1,
		Checks: []Check{
			{Name: "custom-exit-pass", Kind: KindCommand, Command: "exit 2", ExitCode: &wantTwo, Message: "wanted 2"},
			{Name: "equals-fail", Kind: KindCommand, Command: "echo other", Equals: &eq, Message: "equals mismatch"},
			{Name: "not-equals-fail", Kind: KindCommand, Command: "echo forbidden", NotEquals: &neq, Message: "not_equals mismatch"},
			{Name: "contains-fail", Kind: KindCommand, Command: "echo hello", Contains: "world", Message: "contains mismatch"},
			{Name: "not-contains-fail", Kind: KindCommand, Command: "echo secret", NotContains: "secret", Message: "not_contains mismatch"},
			{Name: "regex-fail", Kind: KindCommand, Command: "echo abc", Regex: "^[0-9]+$", Message: "regex mismatch"},
			{Name: "regex-expanded-invalid", Kind: KindCommand, Command: "echo abc", Regex: "${BAD_RE}", Message: "bad expanded regex ${UNSET_VAR}"},
		},
	}

	exec := fakeExec{fn: func(_ context.Context, script string, _ []string) (int, string, string, error) {
		switch strings.TrimSpace(script) {
		case "exit 2":
			return 2, "", "", nil
		case "echo other":
			return 0, "other\n", "", nil
		case "echo forbidden":
			return 0, "forbidden\n", "", nil
		case "echo hello":
			return 0, "hello\n", "", nil
		case "echo secret":
			return 0, "secret\n", "", nil
		default:
			return 0, "abc\n", "", nil
		}
	}}

	res, err := suite.Run(context.Background(), exec, []string{"BAD_RE=(["})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if res.Passed {
		t.Fatal("expected failures")
	}
	if len(res.Failures) != 6 {
		t.Fatalf("expected 6 failures, got %d: %v", len(res.Failures), res.Failures)
	}
	if !strings.Contains(res.Output, "${UNSET_VAR}") {
		t.Fatalf("expected undefined variable to remain unexpanded in output: %q", res.Output)
	}

	// Unknown kind bypasses Validate when constructed directly.
	badSuite := &Suite{Checks: []Check{{Name: "bogus", Kind: "bogus", Message: "m"}}}
	if _, err := badSuite.Run(context.Background(), exec, nil); err == nil {
		t.Fatal("expected error for unsupported kind")
	}
}

func TestEvalJSONPathEdgeCases(t *testing.T) {
	t.Parallel()

	f1 := 1.0
	f2 := 2.0
	f5 := 5.0

	suite := &Suite{
		Version: 1,
		Checks: []Check{
			{Name: "probe-nonzero", Kind: KindJSONPath, Command: "fail", Path: "a", Message: "probe failed"},
			{Name: "invalid-json", Kind: KindJSONPath, Command: "badjson", Path: "a", Message: "bad json"},
			{Name: "path-not-found", Kind: KindJSONPath, Command: "doc", Path: "missing.key", Message: "missing"},
			{Name: "not-empty-fail", Kind: KindJSONPath, Command: "doc", Path: "emptyStr", NotEmpty: true, Message: "empty"},
			{Name: "empty-fail", Kind: KindJSONPath, Command: "doc", Path: "name", Empty: true, Message: "not empty"},
			{Name: "string-mismatch", Kind: KindJSONPath, Command: "doc", Path: "name", Contains: "nope", Message: "bad name"},
			{Name: "non-numeric", Kind: KindJSONPath, Command: "doc", Path: "name", GTE: &f1, Message: "not numeric"},
			{Name: "lte-fail", Kind: KindJSONPath, Command: "doc", Path: "count", LTE: &f2, Message: "too high"},
			{Name: "gt-fail", Kind: KindJSONPath, Command: "doc", Path: "count", GT: &f5, Message: "not greater"},
			{Name: "lt-fail", Kind: KindJSONPath, Command: "doc", Path: "count", LT: &f2, Message: "not less"},
			{Name: "string-number-pass", Kind: KindJSONPath, Command: "doc", Path: "strNum", GTE: &f2, Message: "str num"},
			{Name: "single-quote-key-pass", Kind: KindJSONPath, Command: "doc", Path: "meta['a.b']", Contains: "v1", Message: "sq key"},
			{Name: "float-stringify-pass", Kind: KindJSONPath, Command: "doc", Path: "ratio", Contains: "1.5", Message: "ratio"},
			{Name: "bool-stringify-pass", Kind: KindJSONPath, Command: "doc", Path: "ready", Contains: "true", Message: "ready"},
			{Name: "null-empty-pass", Kind: KindJSONPath, Command: "doc", Path: "nilVal", Empty: true, Message: "nil"},
			{Name: "obj-stringify-pass", Kind: KindJSONPath, Command: "doc", Path: "nested", Contains: `"x":1`, Message: "nested"},
		},
	}

	doc := `{
		"emptyStr": "",
		"name": "phoenix",
		"count": 5,
		"strNum": "3.5",
		"ratio": 1.5,
		"ready": true,
		"nilVal": null,
		"nested": {"x": 1},
		"meta": {"a.b": "v1"}
	}`

	exec := fakeExec{fn: func(_ context.Context, script string, _ []string) (int, string, string, error) {
		switch strings.TrimSpace(script) {
		case "fail":
			return 1, "", "err", nil
		case "badjson":
			return 0, "{not-json", "", nil
		default:
			return 0, doc, "", nil
		}
	}}

	res, err := suite.Run(context.Background(), exec, nil)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if len(res.Failures) != 10 {
		t.Fatalf("expected 10 failures, got %d: %v", len(res.Failures), res.Failures)
	}

	// Executor error propagation on json_path.
	errExec := fakeExec{fn: func(_ context.Context, _ string, _ []string) (int, string, string, error) {
		return 0, "", "", errors.New("boom")
	}}
	if _, err := (&Suite{Checks: []Check{{Name: "e", Kind: KindJSONPath, Command: "doc", Path: "a", Message: "m"}}}).Run(context.Background(), errExec, nil); err == nil {
		t.Fatal("expected executor error")
	}
}

func TestQueryJSONAndHelpersEdgeCases(t *testing.T) {
	t.Parallel()

	// Nil traversal, out-of-bounds index, index on object, key on array, invalid path.
	raw := []byte(`{"n": null, "arr": [1], "obj": {"k": "v"}}`)
	for _, path := range []string{"n.sub", "arr[5]", "obj[0]", "arr.key"} {
		if _, found, err := queryJSON(raw, path); err != nil || found {
			t.Fatalf("queryJSON(%q) = found:%v err:%v, want found:false err:nil", path, found, err)
		}
	}
	if _, _, err := queryJSON(raw, ""); err == nil {
		t.Fatal("expected error for empty path")
	}
	if _, err := parsePath("$."); err == nil {
		t.Fatal("expected error for root-only path")
	}
	if _, err := parsePath("..."); err == nil {
		t.Fatal("expected error for dots-only path")
	}

	// asFloat64 types: int, int64, string, unsupported.
	if v, ok := asFloat64(int(7)); !ok || v != 7 {
		t.Fatalf("asFloat64(int) = %v, %v", v, ok)
	}
	if v, ok := asFloat64(int64(9)); !ok || v != 9 {
		t.Fatalf("asFloat64(int64) = %v, %v", v, ok)
	}
	if v, ok := asFloat64(" 2.5 "); !ok || v != 2.5 {
		t.Fatalf("asFloat64(string) = %v, %v", v, ok)
	}
	if _, ok := asFloat64(true); ok {
		t.Fatal("asFloat64(bool) should be false")
	}
}

func TestEvalFileAndHTTPEdgeCases(t *testing.T) {
	t.Parallel()

	falseVal := false
	suite := &Suite{
		Version: 1,
		Checks: []Check{
			{Name: "not-exists-still-there", Kind: KindFile, FilePath: "/tmp/a", NotExists: true, Message: "still there"},
			{Name: "exists-false-still-there", Kind: KindFile, FilePath: "/tmp/a", Exists: &falseVal, Message: "exists false fail"},
			{Name: "exists-false-missing-pass", Kind: KindFile, FilePath: "/tmp/gone", Exists: &falseVal, Message: "exists false pass"},
			{Name: "unreadable-file", Kind: KindFile, FilePath: "/tmp/unreadable", Message: "unreadable"},
			{Name: "content-mismatch", Kind: KindFile, FilePath: "/tmp/a", Contains: "needle", Message: "missing needle"},
			{Name: "http-curl-error", Kind: KindHTTP, URL: "http://127.0.0.1/fail", Message: "curl fail"},
			{Name: "http-empty-body-default-200", Kind: KindHTTP, URL: "http://127.0.0.1/empty", Message: "default 200"},
			{Name: "http-invalid-status", Kind: KindHTTP, URL: "http://127.0.0.1/badstatus", Message: "bad status"},
			{Name: "http-body-mismatch", Kind: KindHTTP, URL: "http://127.0.0.1/body", Contains: "pong", Message: "bad body"},
		},
	}

	exec := fakeExec{fn: func(_ context.Context, script string, _ []string) (int, string, string, error) {
		switch {
		case strings.Contains(script, "/tmp/gone"):
			return 44, "", "", nil
		case strings.Contains(script, "/tmp/unreadable"):
			return 1, "", "permission denied", nil
		case strings.Contains(script, "/tmp/a"):
			return 0, "haystack\n", "", nil
		case strings.Contains(script, "http://127.0.0.1/fail"):
			return 7, "", "connection refused", nil
		case strings.Contains(script, "http://127.0.0.1/empty"):
			return 0, "200\n", "", nil
		case strings.Contains(script, "http://127.0.0.1/badstatus"):
			return 0, "body\nnot-a-code\n", "", nil
		case strings.Contains(script, "http://127.0.0.1/body"):
			return 0, "wrong\n200\n", "", nil
		default:
			return 1, "", "", nil
		}
	}}

	res, err := suite.Run(context.Background(), exec, nil)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if len(res.Failures) != 7 {
		t.Fatalf("expected 7 failures, got %d: %v", len(res.Failures), res.Failures)
	}

	errExec := fakeExec{fn: func(_ context.Context, _ string, _ []string) (int, string, string, error) {
		return 0, "", "", errors.New("io down")
	}}
	for _, c := range []Check{
		{Name: "file-err", Kind: KindFile, FilePath: "/tmp/a", Message: "m"},
		{Name: "http-err", Kind: KindHTTP, URL: "http://127.0.0.1/", Message: "m"},
	} {
		if _, err := (&Suite{Checks: []Check{c}}).Run(context.Background(), errExec, nil); err == nil {
			t.Fatalf("expected executor error for %s", c.Name)
		}
	}
}

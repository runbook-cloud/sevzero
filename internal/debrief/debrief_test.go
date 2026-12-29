package debrief

import (
	"bytes"
	"errors"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

const validDebriefYAML = `spec_version: 1
model_answer: |
  The service stopped serving traffic because its worker configuration drifted
  away from the live port and failed readiness checks after restart.
checklist:
  root_cause: "Identified the mismatched listener configuration introduced on restart."
  evidence: "Readiness probe failures and listener inspection proved the wrong port."
  ruled_out: "Ruled out upstream network policy drops by testing loopback directly."
  mitigation: "Restored the matching listener port and verified readiness probes passed."
  prevention: "Validate rendered runtime config in CI and alert on readiness drops."
`

func TestRepositoryDebriefFiles(t *testing.T) {
	scenariosRoot := filepath.Join("..", "..", "scenarios")
	if _, err := os.Stat(scenariosRoot); err != nil {
		t.Skip("not in repository tree")
	}

	var found []string
	err := filepath.WalkDir(scenariosRoot, func(path string, d os.DirEntry, walkErr error) error {
		if walkErr != nil {
			return walkErr
		}
		if !d.IsDir() && d.Name() == "debrief.yaml" {
			found = append(found, path)
		}
		return nil
	})
	if err != nil {
		t.Fatalf("walk scenarios: %v", err)
	}
	if len(found) < 20 {
		t.Fatalf("found %d debrief.yaml files under scenarios/, want >= 20", len(found))
	}

	for _, path := range found {
		guide, err := Load(path)
		if err != nil {
			t.Errorf("invalid debrief file %s: %v", path, err)
			continue
		}
		if guide.SpecVersion != SpecVersion {
			t.Errorf("%s: spec_version = %d, want %d", path, guide.SpecVersion, SpecVersion)
		}
		if _, err := os.Stat(filepath.Join(filepath.Dir(path), "scenario.yaml")); err != nil {
			t.Errorf("%s: missing sibling scenario.yaml: %v", path, err)
		}
	}
}

func TestParseAndValidate(t *testing.T) {
	t.Run("valid guide", func(t *testing.T) {
		g, err := Parse(strings.NewReader(validDebriefYAML))
		if err != nil {
			t.Fatalf("Parse valid YAML: %v", err)
		}
		items := g.Checklist.Items()
		if g.SpecVersion != 1 || g.ModelAnswer == "" || items[0].Label != "Root cause" || items[4].Label != "Prevention" {
			t.Fatalf("unexpected guide: %+v", g)
		}
		for i, it := range items {
			if it.Text == "" {
				t.Errorf("checklist item %d (%s) is empty", i, it.Label)
			}
		}
	})

	t.Run("load missing file", func(t *testing.T) {
		_, err := Load(filepath.Join(t.TempDir(), "missing.yaml"))
		if !errors.Is(err, os.ErrNotExist) {
			t.Fatalf("Load(missing) = %v, want os.ErrNotExist", err)
		}
	})

	t.Run("load invalid file includes path", func(t *testing.T) {
		p := filepath.Join(t.TempDir(), "debrief.yaml")
		if err := os.WriteFile(p, []byte("spec_version: 2\n"), 0o600); err != nil {
			t.Fatal(err)
		}
		_, err := Load(p)
		if err == nil || !strings.Contains(err.Error(), p) {
			t.Fatalf("Load(invalid) = %v, want path in error", err)
		}
	})

	short := "too short"
	longChecklist := strings.Repeat("a", MaxChecklistLen+1)
	longModel := strings.Repeat("m", MaxModelAnswerLen+1)

	tests := []struct {
		name    string
		yaml    string
		wantErr string
	}{
		{
			name:    "unknown top-level key rejected",
			yaml:    validDebriefYAML + "extra_key: nope\n",
			wantErr: "field extra_key not found",
		},
		{
			name: "unknown checklist key rejected",
			yaml: strings.Replace(validDebriefYAML,
				`  prevention:`,
				"  extra: \"unexpected checklist field here\"\n  prevention:", 1),
			wantErr: "field extra not found",
		},
		{
			name:    "multiple YAML documents rejected",
			yaml:    validDebriefYAML + "---\nspec_version: 1\n",
			wantErr: "single YAML document",
		},
		{
			name:    "wrong spec_version",
			yaml:    strings.Replace(validDebriefYAML, "spec_version: 1", "spec_version: 2", 1),
			wantErr: "spec_version must be 1",
		},
		{
			name:    "empty model_answer",
			yaml:    strings.Replace(validDebriefYAML, "model_answer: |\n  The service stopped serving traffic because its worker configuration drifted\n  away from the live port and failed readiness checks after restart.", `model_answer: ""`, 1),
			wantErr: "model_answer is required",
		},
		{
			name:    "short model_answer",
			yaml:    strings.Replace(validDebriefYAML, "model_answer: |\n  The service stopped serving traffic because its worker configuration drifted\n  away from the live port and failed readiness checks after restart.", `model_answer: "`+short+`"`, 1),
			wantErr: "model_answer must be 40-1000 characters",
		},
		{
			name:    "long model_answer",
			yaml:    strings.Replace(validDebriefYAML, "model_answer: |\n  The service stopped serving traffic because its worker configuration drifted\n  away from the live port and failed readiness checks after restart.", `model_answer: "`+longModel+`"`, 1),
			wantErr: "model_answer must be 40-1000 characters",
		},
		{
			name:    "control character in model_answer",
			yaml:    strings.Replace(validDebriefYAML, "model_answer: |\n  The service stopped serving traffic because its worker configuration drifted\n  away from the live port and failed readiness checks after restart.", "model_answer: \"This model answer contains an escape \\x1b control character here.\"", 1),
			wantErr: "model_answer must not contain control characters",
		},
		{
			name:    "missing checklist.root_cause",
			yaml:    strings.Replace(validDebriefYAML, `  root_cause: "Identified the mismatched listener configuration introduced on restart."`, `  root_cause: ""`, 1),
			wantErr: "checklist.root_cause is required",
		},
		{
			name:    "short checklist.evidence",
			yaml:    strings.Replace(validDebriefYAML, `  evidence: "Readiness probe failures and listener inspection proved the wrong port."`, `  evidence: "`+short+`"`, 1),
			wantErr: "checklist.evidence must be 20-260 characters",
		},
		{
			name:    "long checklist.ruled_out",
			yaml:    strings.Replace(validDebriefYAML, `  ruled_out: "Ruled out upstream network policy drops by testing loopback directly."`, `  ruled_out: "`+longChecklist+`"`, 1),
			wantErr: "checklist.ruled_out must be 20-260 characters",
		},
		{
			name:    "control character in checklist.mitigation",
			yaml:    strings.Replace(validDebriefYAML, `  mitigation: "Restored the matching listener port and verified readiness probes passed."`, "  mitigation: \"Restored listener with bad \\x07 bell character.\"", 1),
			wantErr: "checklist.mitigation must not contain control characters",
		},
		{
			name:    "missing checklist.prevention",
			yaml:    strings.Replace(validDebriefYAML, `  prevention: "Validate rendered runtime config in CI and alert on readiness drops."`, `  prevention: ""`, 1),
			wantErr: "checklist.prevention is required",
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			_, err := Parse(strings.NewReader(tc.yaml))
			if err == nil || !strings.Contains(err.Error(), tc.wantErr) {
				t.Errorf("Parse err = %v, want substring %q", err, tc.wantErr)
			}
		})
	}
}

// gatedReader feeds lines one at a time and runs a hook before releasing a
// specific line index, letting tests verify output before answer #5 is sent.
type gatedReader struct {
	lines  []string
	idx    int
	onRead func(lineIdx int)
}

func (g *gatedReader) Read(p []byte) (int, error) {
	if g.idx >= len(g.lines) {
		return 0, io.EOF
	}
	if g.onRead != nil {
		g.onRead(g.idx)
	}
	line := g.lines[g.idx]
	g.idx++
	n := copy(p, line)
	return n, nil
}

type errReader struct{ err error }

func (e errReader) Read([]byte) (int, error) { return 0, e.err }

func TestRunOrderNoEarlyRevealAndScoring(t *testing.T) {
	guide, err := Parse(strings.NewReader(validDebriefYAML))
	if err != nil {
		t.Fatal(err)
	}

	t.Run("asks all 5 questions before revealing model answer or checklist", func(t *testing.T) {
		var out bytes.Buffer
		checkedBeforeFifth := false
		in := &gatedReader{
			lines: []string{
				"mismatched port\n",
				"ss and probe logs\n",
				"\n", // blank answer -> shown as (none)
				"fix port config\n",
				"ci config check\n",
				"maybe\n", // invalid self-grade -> re-prompt
				"y\n",
				"YES\n",
				"\n", // default N
				"y\n",
				"y", // final line without trailing newline
			},
			onRead: func(lineIdx int) {
				if lineIdx == 4 {
					checkedBeforeFifth = true
					soFar := out.String()
					for _, q := range Questions {
						if !strings.Contains(soFar, q) {
							t.Errorf("question %q not asked before reading answer 5:\n%s", q, soFar)
						}
					}
					for _, forbidden := range []string{
						"Model answer:",
						guide.ModelAnswer,
						guide.Checklist.RootCause,
						guide.Checklist.Evidence,
						guide.Checklist.RuledOut,
						guide.Checklist.Mitigation,
						guide.Checklist.Prevention,
					} {
						if strings.Contains(soFar, forbidden) {
							t.Errorf("Run revealed %q before all 5 answers were submitted:\n%s", forbidden, soFar)
						}
					}
				}
			},
		}

		res, err := Run(in, &out, guide)
		if err != nil {
			t.Fatalf("Run error = %v", err)
		}
		if !checkedBeforeFifth {
			t.Fatal("onRead gate before answer 5 was never triggered")
		}
		if res.Score != 4 || !res.Passed() {
			t.Errorf("Score = %d (Passed=%v), want 4 (true)", res.Score, res.Passed())
		}
		wantGrades := [5]bool{true, true, false, true, true}
		if res.Grades != wantGrades {
			t.Errorf("Grades = %v, want %v", res.Grades, wantGrades)
		}
		if res.Answers[0] != "mismatched port" || res.Answers[2] != "" {
			t.Errorf("Answers = %#v", res.Answers)
		}

		got := out.String()
		// Verify question ordering.
		prev := -1
		for _, q := range Questions {
			idx := strings.Index(got, q)
			if idx <= prev {
				t.Errorf("question %q out of order (idx=%d prev=%d)", q, idx, prev)
			}
			prev = idx
		}
		modelIdx := strings.Index(got, "Model answer:")
		if modelIdx <= prev {
			t.Errorf("Model answer appeared before final question (modelIdx=%d prev=%d)", modelIdx, prev)
		}
		for _, want := range []string{
			guide.ModelAnswer,
			guide.Checklist.RootCause,
			"Your answer: (none)",
			"Please enter y or n.",
			"Debrief score: 4/5 (pass)",
		} {
			if !strings.Contains(got, want) {
				t.Errorf("output missing %q:\n%s", want, got)
			}
		}
	})

	t.Run("score below 4 fails threshold", func(t *testing.T) {
		var out bytes.Buffer
		in := strings.NewReader("a1\na2\na3\na4\na5\ny\ny\ny\nn\nno\n")
		res, err := Run(in, &out, guide)
		if err != nil {
			t.Fatalf("Run error = %v", err)
		}
		if res.Score != 3 || res.Passed() {
			t.Errorf("Score = %d (Passed=%v), want 3 (false)", res.Score, res.Passed())
		}
		if !strings.Contains(out.String(), "Debrief score: 3/5 (below 4/5 pass threshold)") {
			t.Errorf("unexpected summary output:\n%s", out.String())
		}
	})

	t.Run("EOF during questions aborts without revealing model answer", func(t *testing.T) {
		var out bytes.Buffer
		in := strings.NewReader("a1\na2\n")
		_, err := Run(in, &out, guide)
		if !errors.Is(err, ErrAborted) {
			t.Fatalf("Run(short input) err = %v, want ErrAborted", err)
		}
		if strings.Contains(out.String(), "Model answer:") || strings.Contains(out.String(), guide.ModelAnswer) {
			t.Errorf("Run leaked model answer on aborted input:\n%s", out.String())
		}
	})

	t.Run("EOF during self-grade aborts cleanly", func(t *testing.T) {
		var out bytes.Buffer
		in := strings.NewReader("a1\na2\na3\na4\na5\ny\ny\n")
		_, err := Run(in, &out, guide)
		if !errors.Is(err, ErrAborted) {
			t.Fatalf("Run(short grades) err = %v, want ErrAborted", err)
		}
	})

	t.Run("nil arguments and reader error", func(t *testing.T) {
		var out bytes.Buffer
		if _, err := Run(nil, &out, guide); err == nil {
			t.Error("Run(nil reader) succeeded")
		}
		if _, err := Run(strings.NewReader(""), nil, guide); err == nil {
			t.Error("Run(nil writer) succeeded")
		}
		if _, err := Run(strings.NewReader(""), &out, nil); err == nil {
			t.Error("Run(nil guide) succeeded")
		}
		boom := errors.New("read failed")
		if _, err := Run(errReader{err: boom}, &out, guide); !errors.Is(err, boom) {
			t.Errorf("Run(errReader) = %v, want %v", err, boom)
		}
	})
}

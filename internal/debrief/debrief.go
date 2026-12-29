// Package debrief loads, validates, and runs post-drill root-cause debrief
// guides stored in scenario debrief.yaml files.
//
// This package is listed in internal/scenario/affected's inertGoDirs and must
// remain outside the transitive import closure of internal/scenario/validate,
// internal/runtime/..., and internal/grader/....
package debrief

import (
	"bufio"
	"errors"
	"fmt"
	"io"
	"os"
	"strings"
	"unicode"
	"unicode/utf8"

	"go.yaml.in/yaml/v3"
)

// Schema bounds and pass threshold for debrief.yaml.
const (
	SpecVersion       = 1
	MinModelAnswerLen = 40
	MaxModelAnswerLen = 1000
	MinChecklistLen   = 20
	MaxChecklistLen   = 260
	PassScore         = 4
)

// ErrAborted is returned when stdin ends before all debrief questions and
// self-grade prompts are completed.
var ErrAborted = errors.New("debrief cancelled before completion")

// Questions are the five fixed debrief prompts asked in exact order before any
// model answer or checklist text is shown.
var Questions = [5]string{
	"What was the root cause?",
	"What evidence proved it?",
	"What did you rule out, and how?",
	"What limits the damage fastest in production?",
	"What stops it from happening again?",
}

// Checklist holds the five required self-grade criteria corresponding in order
// to Questions.
type Checklist struct {
	RootCause  string `yaml:"root_cause"`
	Evidence   string `yaml:"evidence"`
	RuledOut   string `yaml:"ruled_out"`
	Mitigation string `yaml:"mitigation"`
	Prevention string `yaml:"prevention"`
}

// ChecklistItem pairs a display label with its expected criterion text.
type ChecklistItem struct {
	Label string
	Text  string
}

// Items returns the five checklist entries in question order.
func (c Checklist) Items() [5]ChecklistItem {
	return [5]ChecklistItem{
		{Label: "Root cause", Text: c.RootCause},
		{Label: "Evidence", Text: c.Evidence},
		{Label: "Ruled out", Text: c.RuledOut},
		{Label: "Mitigation", Text: c.Mitigation},
		{Label: "Prevention", Text: c.Prevention},
	}
}

// Guide is a parsed and validated debrief.yaml file.
type Guide struct {
	SpecVersion int       `yaml:"spec_version"`
	ModelAnswer string    `yaml:"model_answer"`
	Checklist   Checklist `yaml:"checklist"`
}

// Result records the trainee's answers and self-grade score for one debrief run.
type Result struct {
	Answers [5]string
	Grades  [5]bool
	Score   int
}

// Passed reports whether the self-grade meets the pass threshold (>= 4/5).
func (r Result) Passed() bool {
	return r.Score >= PassScore
}

// Load reads and validates a debrief.yaml file from disk.
func Load(path string) (*Guide, error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer f.Close()

	guide, err := Parse(f)
	if err != nil {
		return nil, fmt.Errorf("%s: %w", path, err)
	}
	return guide, nil
}

// Parse strictly decodes and validates a single YAML debrief document.
func Parse(r io.Reader) (*Guide, error) {
	var g Guide
	dec := yaml.NewDecoder(r)
	dec.KnownFields(true)
	if err := dec.Decode(&g); err != nil {
		return nil, fmt.Errorf("parse debrief.yaml: %w", err)
	}
	var extra any
	if err := dec.Decode(&extra); !errors.Is(err, io.EOF) {
		return nil, errors.New("debrief.yaml must contain a single YAML document")
	}
	if err := g.Validate(); err != nil {
		return nil, err
	}
	return &g, nil
}

// Validate checks every schema invariant on g and trims outer whitespace.
func (g *Guide) Validate() error {
	var problems []string
	add := func(format string, args ...any) {
		problems = append(problems, fmt.Sprintf(format, args...))
	}

	if g.SpecVersion != SpecVersion {
		add("spec_version must be %d, got %d", SpecVersion, g.SpecVersion)
	}

	g.ModelAnswer = strings.TrimSpace(g.ModelAnswer)
	if g.ModelAnswer == "" {
		add("model_answer is required")
	} else {
		if hasDisallowedControlChars(g.ModelAnswer) {
			add("model_answer must not contain control characters")
		}
		if n := utf8.RuneCountInString(g.ModelAnswer); n < MinModelAnswerLen || n > MaxModelAnswerLen {
			add("model_answer must be %d-%d characters, got %d", MinModelAnswerLen, MaxModelAnswerLen, n)
		}
	}

	fields := []struct {
		name string
		ptr  *string
	}{
		{"checklist.root_cause", &g.Checklist.RootCause},
		{"checklist.evidence", &g.Checklist.Evidence},
		{"checklist.ruled_out", &g.Checklist.RuledOut},
		{"checklist.mitigation", &g.Checklist.Mitigation},
		{"checklist.prevention", &g.Checklist.Prevention},
	}
	for _, f := range fields {
		v := strings.TrimSpace(*f.ptr)
		*f.ptr = v
		if v == "" {
			add("%s is required", f.name)
			continue
		}
		if hasDisallowedControlChars(v) {
			add("%s must not contain control characters", f.name)
		}
		if n := utf8.RuneCountInString(v); n < MinChecklistLen || n > MaxChecklistLen {
			add("%s must be %d-%d characters, got %d", f.name, MinChecklistLen, MaxChecklistLen, n)
		}
	}

	if len(problems) == 0 {
		return nil
	}
	return fmt.Errorf("invalid debrief.yaml:\n  - %s", strings.Join(problems, "\n  - "))
}

// Run conducts the interactive debrief against guide. It asks all five fixed
// questions first without revealing any model answer or checklist point; only
// after all five answers are submitted does it print the model answer and
// prompt [y/N] self-grading across the five checklist points.
func Run(in io.Reader, out io.Writer, guide *Guide) (Result, error) {
	if in == nil || out == nil || guide == nil {
		return Result{}, errors.New("debrief: reader, writer, and guide are required")
	}

	br := bufio.NewReader(in)
	var res Result

	for i, q := range Questions {
		fmt.Fprintf(out, "\n[%d/5] %s\n> ", i+1, q)
		ans, err := readLine(br)
		if err != nil {
			return Result{}, err
		}
		res.Answers[i] = ans
	}

	fmt.Fprintf(out, "\nModel answer:\n%s\n", guide.ModelAnswer)
	fmt.Fprintf(out, "\nSelf-grade against the 5-point checklist (%d/5 or higher to pass):\n", PassScore)

	for i, item := range guide.Checklist.Items() {
		fmt.Fprintf(out, "\n[%d/5] %s\n", i+1, item.Label)
		fmt.Fprintf(out, "  Checklist:   %s\n", item.Text)
		ans := res.Answers[i]
		if ans == "" {
			ans = "(none)"
		}
		fmt.Fprintf(out, "  Your answer: %s\n", ans)
		covered, err := readYesNo(br, out)
		if err != nil {
			return Result{}, err
		}
		res.Grades[i] = covered
		if covered {
			res.Score++
		}
	}

	if res.Passed() {
		fmt.Fprintf(out, "\nDebrief score: %d/5 (pass)\n", res.Score)
	} else {
		fmt.Fprintf(out, "\nDebrief score: %d/5 (below %d/5 pass threshold)\n", res.Score, PassScore)
	}
	return res, nil
}

func readLine(br *bufio.Reader) (string, error) {
	raw, err := br.ReadString('\n')
	if err != nil {
		if errors.Is(err, io.EOF) {
			if raw == "" {
				return "", ErrAborted
			}
			return strings.TrimSpace(raw), nil
		}
		return "", err
	}
	return strings.TrimSpace(raw), nil
}

func readYesNo(br *bufio.Reader, out io.Writer) (bool, error) {
	for {
		fmt.Fprint(out, "  Covered this point? [y/N]: ")
		line, err := readLine(br)
		if err != nil {
			return false, err
		}
		switch strings.ToLower(line) {
		case "y", "yes":
			return true, nil
		case "", "n", "no":
			return false, nil
		default:
			fmt.Fprintln(out, "  Please enter y or n.")
		}
	}
}

func hasDisallowedControlChars(s string) bool {
	return strings.ContainsFunc(s, func(r rune) bool {
		return unicode.IsControl(r) && r != '\n' && r != '\r' && r != '\t'
	})
}

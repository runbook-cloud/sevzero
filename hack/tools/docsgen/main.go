// Command docsgen deterministically updates generated count and table regions
// in repository documentation from scenarios/*/*/*/scenario.yaml and
// quizzes/*.yaml.
//
// Usage:
//
//	go run ./hack/tools/docsgen [--check] [--root <dir>]
//
// In default mode, docsgen rewrites marked regions in README.md,
// docs/scenarios.md, and docs/exam-coverage.md in place. With --check, it
// exits non-zero and prints a diff when any generated region is out of date.
package main

import (
	"bytes"
	"flag"
	"fmt"
	"io"
	"io/fs"
	"os"
	"sort"
	"strings"

	"go.yaml.in/yaml/v3"

	"github.com/runbook-cloud/sevzero/internal/exam"
	"github.com/runbook-cloud/sevzero/internal/scenario"
)

const (
	markerOpenPrefix = "<!-- gen:"
	markerOpenSuffix = " -->"
	markerClose      = "<!-- /gen -->"
)

var targetFiles = []string{
	"README.md",
	"docs/scenarios.md",
	"docs/exam-coverage.md",
}

type incidentMeta struct {
	SourceURL string `yaml:"source_url"`
	Date      string `yaml:"date"`
	Summary   string `yaml:"summary"`
}

type scenarioMeta struct {
	ID           string        `yaml:"id"`
	Title        string        `yaml:"title"`
	Track        string        `yaml:"track"`
	Topic        string        `yaml:"topic"`
	Level        string        `yaml:"level"`
	TimeLimit    string        `yaml:"time_limit"`
	Type         string        `yaml:"type"`
	Runtime      string        `yaml:"runtime"`
	Exams        []string      `yaml:"exams"`
	Fidelity     string        `yaml:"fidelity"`
	FidelityNote string        `yaml:"fidelity_note"`
	Incident     *incidentMeta `yaml:"incident"`
}

func (s scenarioMeta) effectiveRuntime() string {
	if s.Runtime != "" {
		return s.Runtime
	}
	if s.Track == "k8s" {
		return "kind"
	}
	return "docker"
}

type quizQuestion struct {
	Domain string `yaml:"domain"`
}

type quizMeta struct {
	Exam      string         `yaml:"exam"`
	Questions []quizQuestion `yaml:"questions"`
}

type catalog struct {
	scenarios []scenarioMeta
	quizzes   map[string]quizMeta
}

func main() {
	os.Exit(run(os.Args[1:], os.Stdout, os.Stderr))
}

func run(args []string, stdout, stderr io.Writer) int {
	fsFlags := flag.NewFlagSet("docsgen", flag.ContinueOnError)
	fsFlags.SetOutput(stderr)
	check := fsFlags.Bool("check", false, "verify generated doc regions are up to date without modifying files")
	rootDir := fsFlags.String("root", ".", "repository root directory")
	if err := fsFlags.Parse(args); err != nil {
		return 2
	}
	if fsFlags.NArg() != 0 {
		fmt.Fprintf(stderr, "docsgen: unexpected arguments: %s\n", strings.Join(fsFlags.Args(), " "))
		return 2
	}

	root, err := os.OpenRoot(*rootDir)
	if err != nil {
		fmt.Fprintf(stderr, "docsgen: open root %q: %v\n", *rootDir, err)
		return 1
	}
	defer root.Close()

	cat, err := loadCatalog(root)
	if err != nil {
		fmt.Fprintf(stderr, "docsgen: %v\n", err)
		return 1
	}

	drifted := false
	for _, relPath := range targetFiles {
		orig, err := root.ReadFile(relPath)
		if err != nil {
			fmt.Fprintf(stderr, "docsgen: read %s: %v\n", relPath, err)
			return 1
		}
		updated, err := rewriteDoc(relPath, string(orig), cat)
		if err != nil {
			fmt.Fprintf(stderr, "docsgen: %s: %v\n", relPath, err)
			return 1
		}
		if updated == string(orig) {
			continue
		}
		if *check {
			drifted = true
			fmt.Fprintf(stderr, "docsgen: %s is out of date:\n%s\n", relPath, simpleDiff(string(orig), updated))
			continue
		}
		if err := root.WriteFile(relPath, []byte(updated), 0o644); err != nil {
			fmt.Fprintf(stderr, "docsgen: write %s: %v\n", relPath, err)
			return 1
		}
		fmt.Fprintf(stdout, "updated %s\n", relPath)
	}

	if drifted {
		fmt.Fprintln(stderr, "docsgen: generated documentation is out of date; run 'make docs' to update")
		return 1
	}
	return 0
}

func loadCatalog(root *os.Root) (*catalog, error) {
	scenarios, err := loadScenarios(root)
	if err != nil {
		return nil, err
	}
	quizzes, err := loadQuizzes(root)
	if err != nil {
		return nil, err
	}
	return &catalog{
		scenarios: scenarios,
		quizzes:   quizzes,
	}, nil
}

func loadScenarios(root *os.Root) ([]scenarioMeta, error) {
	matches, err := fs.Glob(root.FS(), "scenarios/*/*/*/scenario.yaml")
	if err != nil {
		return nil, fmt.Errorf("glob scenarios: %w", err)
	}
	sort.Strings(matches)

	out := make([]scenarioMeta, 0, len(matches))
	for _, m := range matches {
		data, err := root.ReadFile(m)
		if err != nil {
			return nil, fmt.Errorf("read %s: %w", m, err)
		}
		var s scenarioMeta
		if err := yaml.Unmarshal(data, &s); err != nil {
			return nil, fmt.Errorf("parse %s: %w", m, err)
		}
		out = append(out, s)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].ID < out[j].ID })
	return out, nil
}

func loadQuizzes(root *os.Root) (map[string]quizMeta, error) {
	matches, err := fs.Glob(root.FS(), "quizzes/*.yaml")
	if err != nil {
		return nil, fmt.Errorf("glob quizzes: %w", err)
	}
	sort.Strings(matches)

	out := make(map[string]quizMeta, len(matches))
	for _, m := range matches {
		data, err := root.ReadFile(m)
		if err != nil {
			return nil, fmt.Errorf("read %s: %w", m, err)
		}
		var q quizMeta
		if err := yaml.Unmarshal(data, &q); err != nil {
			return nil, fmt.Errorf("parse %s: %w", m, err)
		}
		out[q.Exam] = q
	}
	return out, nil
}

func rewriteDoc(relPath, content string, cat *catalog) (string, error) {
	var b strings.Builder
	rest := content
	regions := 0

	for {
		openIdx := strings.Index(rest, markerOpenPrefix)
		if openIdx < 0 {
			b.WriteString(rest)
			break
		}
		b.WriteString(rest[:openIdx])
		rest = rest[openIdx:]

		endOpen := strings.Index(rest, markerOpenSuffix)
		if endOpen < 0 {
			return "", fmt.Errorf("unterminated opening marker starting near %q", snippet(rest))
		}
		name := rest[len(markerOpenPrefix):endOpen]
		openTag := rest[:endOpen+len(markerOpenSuffix)]
		afterOpen := rest[endOpen+len(markerOpenSuffix):]

		closeIdx := strings.Index(afterOpen, markerClose)
		if closeIdx < 0 {
			return "", fmt.Errorf("missing %s for marker %q", markerClose, name)
		}

		rendered, err := renderRegion(relPath, name, cat)
		if err != nil {
			return "", err
		}

		b.WriteString(openTag)
		if strings.HasPrefix(afterOpen, "\n") {
			b.WriteByte('\n')
			b.WriteString(rendered)
			b.WriteByte('\n')
		} else {
			b.WriteString(rendered)
		}
		b.WriteString(markerClose)

		rest = afterOpen[closeIdx+len(markerClose):]
		regions++
	}

	if regions == 0 {
		return "", fmt.Errorf("no generated region markers found")
	}
	return b.String(), nil
}

func renderRegion(relPath, name string, cat *catalog) (string, error) {
	switch name {
	case "scenario-counts":
		if relPath == "README.md" {
			return renderScenarioCountsInline(cat), nil
		}
		return renderScenarioCountsBlock(cat), nil
	case "quiz-counts":
		if relPath == "README.md" {
			return renderQuizCountsInline(cat), nil
		}
		return renderQuizCountsTables(cat), nil
	case "scenario-table":
		return renderScenarioTable(cat), nil
	case "exam-counts":
		if relPath == "docs/exam-coverage.md" {
			return renderExamCoverageTable(cat), nil
		}
		return renderReadmeExamTable(cat), nil
	case "track-counts":
		return renderTrackCountsTable(cat), nil
	default:
		return "", fmt.Errorf("unknown marker %q", name)
	}
}

type scenarioStats struct {
	total  int
	topics int
	byType map[string]int
}

func computeScenarioStats(cat *catalog) scenarioStats {
	topics := make(map[string]struct{})
	byType := make(map[string]int)
	for _, s := range cat.scenarios {
		if s.Topic != "" {
			topics[s.Topic] = struct{}{}
		}
		byType[s.Type]++
	}
	return scenarioStats{
		total:  len(cat.scenarios),
		topics: len(topics),
		byType: byType,
	}
}

func renderScenarioCountsInline(cat *catalog) string {
	st := computeScenarioStats(cat)
	return fmt.Sprintf("**%d scenarios** across %d topics (`%d` `fix`, `%d` `task`, `%d` `ctf`, `%d` `guided`)",
		st.total, st.topics, st.byType["fix"], st.byType["task"], st.byType["ctf"], st.byType["guided"])
}

func renderScenarioCountsBlock(cat *catalog) string {
	st := computeScenarioStats(cat)
	var b strings.Builder
	fmt.Fprintf(&b, "%d scenarios across %d topics:\n\n", st.total, st.topics)
	fmt.Fprintf(&b, "- **%d `fix`** — diagnose and repair a broken environment.\n", st.byType["fix"])
	fmt.Fprintf(&b, "- **%d `task`** — build or configure a target state from a healthy baseline.\n", st.byType["task"])
	fmt.Fprintf(&b, "- **%d `ctf`** — recover a flag and submit it with `sev check --flag` without breaking the environment.\n", st.byType["ctf"])
	fmt.Fprintf(&b, "- **%d `guided`** — step-by-step beginner walkthroughs with live progress checkpoints.", st.byType["guided"])
	return b.String()
}

func renderQuizCountsInline(cat *catalog) string {
	total := 0
	var parts []string
	for _, e := range exam.Certifications() {
		if e.Format != exam.FormatMultipleChoice {
			continue
		}
		n := len(cat.quizzes[e.ID].Questions)
		total += n
		parts = append(parts, fmt.Sprintf("`%d` %s", n, strings.ToUpper(e.ID)))
	}
	return fmt.Sprintf("**%d multiple-choice questions** (%s)", total, strings.Join(parts, ", "))
}

func renderQuizCountsTables(cat *catalog) string {
	var sections []string
	for _, e := range exam.Certifications() {
		if e.Format != exam.FormatMultipleChoice {
			continue
		}
		q := cat.quizzes[e.ID]
		perDomain := make(map[string]int, len(e.Domains))
		for _, item := range q.Questions {
			perDomain[item.Domain]++
		}
		var b strings.Builder
		fmt.Fprintf(&b, "### %s (%d questions)\n\n", strings.ToUpper(e.ID), len(q.Questions))
		b.WriteString("| Domain | Weight | Questions | Open |\n")
		b.WriteString("|---|---|---|---|\n")
		for _, d := range e.Domains {
			fmt.Fprintf(&b, "| %s | %d%% | %d | |\n", d.Name, d.Weight, perDomain[d.Slug])
		}
		sections = append(sections, strings.TrimRight(b.String(), "\n"))
	}
	return strings.Join(sections, "\n\n")
}

func renderScenarioNotes(s scenarioMeta) string {
	var notes []string
	switch s.Fidelity {
	case "approximated", "simulated":
		notes = append(notes, fmt.Sprintf("[%s](fidelity.md)", s.Fidelity))
	}
	if s.Incident != nil && !scenario.IsBlindReplayID(s.ID) && strings.HasPrefix(s.Incident.SourceURL, "https://") && !strings.ContainsAny(s.Incident.SourceURL, " \t\r\n") {
		label := "incident"
		if s.Incident.Date != "" {
			label = fmt.Sprintf("incident (%s)", s.Incident.Date)
		}
		href := strings.NewReplacer("(", "%28", ")", "%29").Replace(s.Incident.SourceURL)
		notes = append(notes, fmt.Sprintf("[%s](%s)", label, href))
	}
	return strings.Join(notes, ", ")
}

func renderScenarioTable(cat *catalog) string {
	var b strings.Builder
	fmt.Fprintf(&b, "## All %d scenarios\n\n", len(cat.scenarios))
	b.WriteString("`sev list` prints scenarios in this order (filter by exam with `sev list --exam <exam>`). Non-native fidelity labels link to [docs/fidelity.md](fidelity.md).\n\n")
	b.WriteString("| Scenario | Type | Level | Time | Runtime | Title | Notes |\n")
	b.WriteString("|---|---|---|---|---|---|---|\n")
	for _, s := range cat.scenarios {
		title := strings.ReplaceAll(s.Title, "|", `\|`)
		notes := renderScenarioNotes(s)
		if notes == "" {
			fmt.Fprintf(&b, "| `%s` | %s | %s | %s | %s | %s | |\n",
				s.ID, s.Type, s.Level, s.TimeLimit, s.effectiveRuntime(), title)
		} else {
			fmt.Fprintf(&b, "| `%s` | %s | %s | %s | %s | %s | %s |\n",
				s.ID, s.Type, s.Level, s.TimeLimit, s.effectiveRuntime(), title, notes)
		}
	}
	return strings.TrimRight(b.String(), "\n")
}

type examCounts struct {
	scenarios      int
	questions      int
	coveredDomains int
	totalDomains   int
}

func computeExamCounts(e *exam.Exam, cat *catalog) examCounts {
	covered := make(map[string]struct{}, len(e.Domains))
	prefix := e.ID + "/"
	scenarioCount := 0
	for _, s := range cat.scenarios {
		matched := false
		for _, ref := range s.Exams {
			if strings.HasPrefix(ref, prefix) {
				matched = true
				covered[strings.TrimPrefix(ref, prefix)] = struct{}{}
			}
		}
		if matched {
			scenarioCount++
		}
	}
	q := cat.quizzes[e.ID]
	for _, item := range q.Questions {
		if item.Domain != "" {
			covered[item.Domain] = struct{}{}
		}
	}
	return examCounts{
		scenarios:      scenarioCount,
		questions:      len(q.Questions),
		coveredDomains: len(covered),
		totalDomains:   len(e.Domains),
	}
}

func renderReadmeExamTable(cat *catalog) string {
	var b strings.Builder
	b.WriteString("| Exam | Format | Time | Scenarios | Questions | Domains | Name |\n")
	b.WriteString("|---|---|---|---:|---:|---|---|\n")
	for _, e := range exam.Certifications() {
		c := computeExamCounts(e, cat)
		fmt.Fprintf(&b, "| `%s` | %s | %dm | %d | %d | %d/%d | %s |\n",
			e.ID, e.Format, e.Minutes, c.scenarios, c.questions, c.coveredDomains, c.totalDomains, e.Name)
	}
	return strings.TrimRight(b.String(), "\n")
}

func renderExamCoverageTable(cat *catalog) string {
	var b strings.Builder
	b.WriteString("| Exam | Track | Format | Time | Scenarios | Questions | Domains |\n")
	b.WriteString("|---|---|---|---|---:|---:|---|\n")
	for _, e := range exam.Certifications() {
		c := computeExamCounts(e, cat)
		track := "Kubestronaut"
		if e.ID == "lfcs" {
			track = "Linux Foundation"
		}
		fmt.Fprintf(&b, "| %s | %s | %s | %dm | %d | %d | %d/%d |\n",
			strings.ToUpper(e.ID), track, e.Format, e.Minutes, c.scenarios, c.questions, c.coveredDomains, c.totalDomains)
	}
	return strings.TrimRight(b.String(), "\n")
}

func renderTrackCountsTable(cat *catalog) string {
	var b strings.Builder
	b.WriteString("| Track | Format | Time | Scenarios | Domains | Name |\n")
	b.WriteString("|---|---|---|---:|---|---|\n")
	for _, e := range exam.Tracks() {
		c := computeExamCounts(e, cat)
		fmt.Fprintf(&b, "| `%s` | %s | %dm | %d | %d/%d | %s |\n",
			e.ID, e.Format, e.Minutes, c.scenarios, c.coveredDomains, c.totalDomains, e.Name)
	}
	return strings.TrimRight(b.String(), "\n")
}

func simpleDiff(before, after string) string {
	oldLines := strings.Split(before, "\n")
	newLines := strings.Split(after, "\n")
	var buf bytes.Buffer
	maxLen := len(oldLines)
	if len(newLines) > maxLen {
		maxLen = len(newLines)
	}
	shown := 0
	const maxShown = 20
	for i := 0; i < maxLen; i++ {
		var ol, nl string
		hasOld := i < len(oldLines)
		hasNew := i < len(newLines)
		if hasOld {
			ol = oldLines[i]
		}
		if hasNew {
			nl = newLines[i]
		}
		if hasOld && hasNew && ol == nl {
			continue
		}
		if shown >= maxShown {
			fmt.Fprintln(&buf, "  ... (more differences omitted)")
			break
		}
		if hasOld {
			fmt.Fprintf(&buf, "  - L%d: %s\n", i+1, ol)
		}
		if hasNew {
			fmt.Fprintf(&buf, "  + L%d: %s\n", i+1, nl)
		}
		shown++
	}
	return strings.TrimRight(buf.String(), "\n")
}

func snippet(s string) string {
	if len(s) > 40 {
		return s[:40]
	}
	return s
}

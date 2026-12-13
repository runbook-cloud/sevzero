// Command scorecardgate compares an OpenSSF Scorecard report (fetched from the
// Scorecard API or read from --input) against .github/scorecard-baseline.json.
// On any score or per-check regression it writes a Markdown issue body to
// stdout and exits non-zero.
//
// Usage:
//
//	go run ./hack/tools/scorecardgate [--root .] [--baseline .github/scorecard-baseline.json] [--input report.json] [--url URL]
package main

import (
	"context"
	"encoding/json"
	"flag"
	"fmt"
	"io"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"sort"
	"strings"
	"time"
)

const defaultBaselinePath = ".github/scorecard-baseline.json"

type baselineConfig struct {
	Repo     string         `json:"repo"`
	APIURL   string         `json:"api_url"`
	Note     string         `json:"note,omitempty"`
	MinScore float64        `json:"min_score"`
	Checks   map[string]int `json:"checks"`
}

type scorecardReport struct {
	Date   string           `json:"date"`
	Repo   scorecardRepo    `json:"repo"`
	Score  float64          `json:"score"`
	Checks []scorecardCheck `json:"checks"`
}

type scorecardRepo struct {
	Name   string `json:"name"`
	Commit string `json:"commit"`
}

type scorecardCheck struct {
	Name   string `json:"name"`
	Score  int    `json:"score"`
	Reason string `json:"reason"`
}

type checkRegression struct {
	Name     string
	Baseline int
	Current  int
	Missing  bool
	Reason   string
}

type evaluation struct {
	OverallRegressed bool
	BaselineScore    float64
	CurrentScore     float64
	Checks           []checkRegression
}

func (e evaluation) hasRegression() bool {
	return e.OverallRegressed || len(e.Checks) > 0
}

func main() {
	os.Exit(run(os.Args[1:], os.Stdout, os.Stderr, &http.Client{Timeout: 30 * time.Second}))
}

func run(args []string, stdout, stderr io.Writer, client *http.Client) int {
	fs := flag.NewFlagSet("scorecardgate", flag.ContinueOnError)
	fs.SetOutput(stderr)

	rootDir := fs.String("root", ".", "repository root directory")
	baselinePath := fs.String("baseline", defaultBaselinePath, "path to baseline JSON relative to root")
	inputPath := fs.String("input", "", "optional path to Scorecard JSON report (relative to root or absolute)")
	apiURL := fs.String("url", "", "override Scorecard API URL")

	if err := fs.Parse(args); err != nil {
		return 2
	}

	root, err := os.OpenRoot(*rootDir)
	if err != nil {
		fmt.Fprintf(stderr, "scorecardgate: open root %q: %v\n", *rootDir, err)
		return 1
	}
	defer root.Close()

	baselineData, err := root.ReadFile(*baselinePath)
	if err != nil {
		fmt.Fprintf(stderr, "scorecardgate: read baseline %q: %v\n", *baselinePath, err)
		return 1
	}

	var base baselineConfig
	if err := json.Unmarshal(baselineData, &base); err != nil {
		fmt.Fprintf(stderr, "scorecardgate: parse baseline %q: %v\n", *baselinePath, err)
		return 1
	}
	if len(base.Checks) == 0 {
		fmt.Fprintf(stderr, "scorecardgate: baseline %q defines no checks\n", *baselinePath)
		return 1
	}

	var reportData []byte
	if *inputPath != "" {
		reportData, err = readInput(root, *inputPath)
		if err != nil {
			fmt.Fprintf(stderr, "scorecardgate: read input %q: %v\n", *inputPath, err)
			return 1
		}
	} else {
		targetURL := base.APIURL
		if *apiURL != "" {
			targetURL = *apiURL
		}
		if targetURL == "" {
			fmt.Fprintln(stderr, "scorecardgate: no --input provided and no api_url configured")
			return 2
		}
		reportData, err = fetchReport(context.Background(), client, targetURL)
		if err != nil {
			fmt.Fprintf(stderr, "scorecardgate: fetch %q: %v\n", targetURL, err)
			return 1
		}
	}

	var report scorecardReport
	if err := json.Unmarshal(reportData, &report); err != nil {
		fmt.Fprintf(stderr, "scorecardgate: parse scorecard report: %v\n", err)
		return 1
	}

	eval := evaluate(base, report)
	if !eval.hasRegression() {
		fmt.Fprintf(stderr, "scorecardgate: ok (score %.1f >= %.1f, %d baseline checks satisfied)\n",
			report.Score, base.MinScore, len(base.Checks))
		return 0
	}

	commitSummary := resolveCommitSummary(*rootDir, report.Repo.Commit)
	fmt.Fprint(stdout, formatIssueMarkdown(base, report, eval, commitSummary))
	return 1
}

func readInput(root *os.Root, path string) ([]byte, error) {
	if filepath.IsAbs(path) {
		dir := filepath.Dir(path)
		base := filepath.Base(path)
		inRoot, err := os.OpenRoot(dir)
		if err != nil {
			return nil, err
		}
		defer inRoot.Close()
		return inRoot.ReadFile(base)
	}
	return root.ReadFile(path)
}

func fetchReport(ctx context.Context, client *http.Client, url string) ([]byte, error) {
	if client == nil {
		client = &http.Client{Timeout: 30 * time.Second}
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("Accept", "application/json")
	resp, err := client.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("unexpected HTTP status %d", resp.StatusCode)
	}
	return io.ReadAll(io.LimitReader(resp.Body, 4<<20))
}

func evaluate(base baselineConfig, report scorecardReport) evaluation {
	eval := evaluation{
		OverallRegressed: report.Score < base.MinScore,
		BaselineScore:    base.MinScore,
		CurrentScore:     report.Score,
	}

	actual := make(map[string]scorecardCheck, len(report.Checks))
	for _, c := range report.Checks {
		actual[c.Name] = c
	}

	names := make([]string, 0, len(base.Checks))
	for name := range base.Checks {
		names = append(names, name)
	}
	sort.Strings(names)

	for _, name := range names {
		minVal := base.Checks[name]
		got, ok := actual[name]
		if !ok {
			eval.Checks = append(eval.Checks, checkRegression{
				Name:     name,
				Baseline: minVal,
				Current:  -1,
				Missing:  true,
				Reason:   "check missing from Scorecard report",
			})
			continue
		}
		if got.Score < minVal {
			eval.Checks = append(eval.Checks, checkRegression{
				Name:     name,
				Baseline: minVal,
				Current:  got.Score,
				Reason:   got.Reason,
			})
		}
	}

	return eval
}

func resolveCommitSummary(dir, commit string) string {
	commit = strings.TrimSpace(commit)
	if commit == "" {
		return "unknown"
	}
	cmd := exec.Command("git", "log", "-1", "--format=%h %s (%ci)", commit)
	cmd.Dir = dir
	out, err := cmd.Output()
	if err != nil {
		return commit
	}
	summary := strings.TrimSpace(string(out))
	if summary == "" {
		return commit
	}
	return summary
}

func formatIssueMarkdown(base baselineConfig, report scorecardReport, eval evaluation, commitSummary string) string {
	var b strings.Builder

	repoName := report.Repo.Name
	if repoName == "" {
		repoName = base.Repo
	}

	b.WriteString("## OpenSSF Scorecard Regression Detected\n\n")
	fmt.Fprintf(&b, "- **Repository:** `%s`\n", repoName)
	if report.Date != "" {
		fmt.Fprintf(&b, "- **Report date:** `%s`\n", report.Date)
	}
	fmt.Fprintf(&b, "- **Likely commit:** `%s`\n", commitSummary)
	fmt.Fprintf(&b, "- **Overall score:** `%.1f` (baseline minimum: `%.1f`)\n\n", eval.CurrentScore, eval.BaselineScore)

	if eval.OverallRegressed {
		fmt.Fprintf(&b, "Overall Scorecard score dropped below the committed baseline (`%.1f` < `%.1f`).\n\n",
			eval.CurrentScore, eval.BaselineScore)
	}

	if len(eval.Checks) > 0 {
		b.WriteString("### Regressed Checks\n\n")
		b.WriteString("| Check | Baseline | Current | Delta | Reason |\n")
		b.WriteString("|---|---:|---:|---:|---|\n")
		for _, c := range eval.Checks {
			currentStr := fmt.Sprintf("%d", c.Current)
			deltaStr := fmt.Sprintf("%+d", c.Current-c.Baseline)
			if c.Missing {
				currentStr = "missing"
				deltaStr = "n/a"
			}
			reason := strings.ReplaceAll(strings.TrimSpace(c.Reason), "|", "\\|")
			reason = strings.ReplaceAll(reason, "\n", " ")
			if reason == "" {
				reason = "-"
			}
			fmt.Fprintf(&b, "| `%s` | %d | %s | %s | %s |\n", c.Name, c.Baseline, currentStr, deltaStr, reason)
		}
		b.WriteString("\n")
	}

	b.WriteString("### Next Steps\n\n")
	b.WriteString("1. Inspect the commit above and recent workflow/repository changes for the regressed check(s).\n")
	b.WriteString("2. Restore the regressed control rather than lowering `.github/scorecard-baseline.json` unless a check's upstream scoring semantics changed intentionally.\n")
	return b.String()
}

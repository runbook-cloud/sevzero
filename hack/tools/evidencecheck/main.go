// Command evidencecheck parses docs/openssf-evidence.md, verifies that every
// referenced evidence path exists in the repository, and verifies that key
// automated enforcement markers (MIN_COVERAGE, DCO, cosign, SLSA provenance,
// and govulncheck) remain present in Makefile, ci.yml, and release.yml.
//
// Usage:
//
//	go run ./hack/tools/evidencecheck [--root .] [--doc docs/openssf-evidence.md]
package main

import (
	"flag"
	"fmt"
	"io"
	"os"
	"regexp"
	"strings"
)

const defaultDocPath = "docs/openssf-evidence.md"

var backtickRe = regexp.MustCompile("`([^`]+)`")

type evidenceRow struct {
	Criterion string
	Paths     []string
}

type requiredMarker struct {
	Criterion string
	File      string
	Needle    string
	Label     string
}

var requiredMarkers = []requiredMarker{
	{
		Criterion: "test_statement_coverage80",
		File:      "Makefile",
		Needle:    "MIN_COVERAGE",
		Label:     "MIN_COVERAGE threshold in Makefile",
	},
	{
		Criterion: "test_statement_coverage80",
		File:      ".github/workflows/ci.yml",
		Needle:    "make coverage",
		Label:     "make coverage step in ci.yml",
	},
	{
		Criterion: "dco",
		File:      ".github/workflows/ci.yml",
		Needle:    "Signed-off-by:",
		Label:     "DCO Signed-off-by check in ci.yml",
	},
	{
		Criterion: "signed_releases",
		File:      ".github/workflows/release.yml",
		Needle:    "cosign",
		Label:     "Sigstore cosign signing in release.yml",
	},
	{
		Criterion: "slsa_provenance",
		File:      ".github/workflows/release.yml",
		Needle:    "actions/attest-build-provenance",
		Label:     "SLSA build provenance attestation in release.yml",
	},
	{
		Criterion: "static_analysis",
		File:      ".github/workflows/ci.yml",
		Needle:    "govulncheck",
		Label:     "govulncheck step in ci.yml",
	},
}

type failure struct {
	Criterion string
	Message   string
}

func (f failure) String() string {
	return fmt.Sprintf("criterion %q at risk: %s", f.Criterion, f.Message)
}

func main() {
	os.Exit(run(os.Args[1:], os.Stdout, os.Stderr))
}

func run(args []string, stdout, stderr io.Writer) int {
	fs := flag.NewFlagSet("evidencecheck", flag.ContinueOnError)
	fs.SetOutput(stderr)

	rootDir := fs.String("root", ".", "repository root directory")
	docPath := fs.String("doc", defaultDocPath, "path to OpenSSF evidence markdown relative to root")
	if err := fs.Parse(args); err != nil {
		return 2
	}

	root, err := os.OpenRoot(*rootDir)
	if err != nil {
		fmt.Fprintf(stderr, "evidencecheck: open root %q: %v\n", *rootDir, err)
		return 1
	}
	defer root.Close()

	docBytes, err := root.ReadFile(*docPath)
	if err != nil {
		fmt.Fprintf(stderr, "evidencecheck: read %q: %v\n", *docPath, err)
		return 1
	}

	rows := parseEvidenceTable(string(docBytes))
	if len(rows) == 0 {
		fmt.Fprintf(stderr, "evidencecheck: no evidence rows found in %q\n", *docPath)
		return 1
	}

	var failures []failure
	checkedPaths := 0
	for _, row := range rows {
		if len(row.Paths) == 0 {
			failures = append(failures, failure{
				Criterion: row.Criterion,
				Message:   "no evidence file paths listed in " + *docPath,
			})
			continue
		}
		for _, p := range row.Paths {
			checkedPaths++
			if _, err := root.Stat(p); err != nil {
				failures = append(failures, failure{
					Criterion: row.Criterion,
					Message:   fmt.Sprintf("evidence path %q does not exist", p),
				})
			}
		}
	}

	fileCache := make(map[string]string)
	for _, m := range requiredMarkers {
		content, ok := fileCache[m.File]
		if !ok {
			data, err := root.ReadFile(m.File)
			if err != nil {
				failures = append(failures, failure{
					Criterion: m.Criterion,
					Message:   fmt.Sprintf("required file %q cannot be read: %v", m.File, err),
				})
				continue
			}
			content = string(data)
			fileCache[m.File] = content
		}
		if !strings.Contains(content, m.Needle) {
			failures = append(failures, failure{
				Criterion: m.Criterion,
				Message:   fmt.Sprintf("missing %s (%q not found in %s)", m.Label, m.Needle, m.File),
			})
		}
	}

	if len(failures) > 0 {
		for _, f := range failures {
			fmt.Fprintln(stderr, "FAIL:", f.String())
		}
		fmt.Fprintf(stderr, "evidencecheck: %d failure(s) across %d criteria\n", len(failures), len(rows))
		return 1
	}

	fmt.Fprintf(stdout, "evidencecheck: ok (%d criteria, %d evidence paths, %d enforcement markers verified)\n",
		len(rows), checkedPaths, len(requiredMarkers))
	return 0
}

func parseEvidenceTable(md string) []evidenceRow {
	var rows []evidenceRow
	for _, rawLine := range strings.Split(md, "\n") {
		line := strings.TrimSpace(rawLine)
		if !strings.HasPrefix(line, "|") || !strings.HasSuffix(line, "|") {
			continue
		}
		cols := strings.Split(strings.Trim(line, "|"), "|")
		if len(cols) < 4 {
			continue
		}
		critCell := strings.TrimSpace(cols[0])
		if critCell == "" || strings.EqualFold(critCell, "Criterion") || strings.HasPrefix(critCell, "---") {
			continue
		}
		criterion := strings.Trim(critCell, "`")
		pathsCell := strings.TrimSpace(cols[2])
		matches := backtickRe.FindAllStringSubmatch(pathsCell, -1)
		paths := make([]string, 0, len(matches))
		for _, m := range matches {
			p := strings.TrimSpace(m[1])
			if p != "" {
				paths = append(paths, p)
			}
		}
		rows = append(rows, evidenceRow{
			Criterion: criterion,
			Paths:     paths,
		})
	}
	return rows
}

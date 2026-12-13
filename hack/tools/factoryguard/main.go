// Command factoryguard enforces file-modification boundaries for sevzero
// factory agents.
//
// Usage:
//
//	go run ./hack/tools/factoryguard <builder|reviewer|retro|docs> [base-ref]
//
// Checks both committed changes against base-ref (if given) and all
// uncommitted (staged, unstaged, untracked) changes in the working tree.
// Exits 0 if clean, 1 on any violation, 2 on invalid invocation.
package main

import (
	"bytes"
	"fmt"
	"io"
	"os"
	"os/exec"
	"regexp"
	"sort"
	"strings"
)

var (
	retroSkillRefRe = regexp.MustCompile(`^\.claude/skills/[^/]+/references/(shortcuts|check-patterns)\.md$`)
	retroPromptRe   = regexp.MustCompile(`^\.factory/prompts/[^/]+\.md$`)
)

func main() {
	os.Exit(run(os.Args[1:], ".", os.Stderr))
}

func usage(w io.Writer) {
	fmt.Fprintln(w, "usage: factoryguard <builder|reviewer|retro|docs> [base-ref]")
}

func run(args []string, dir string, stderr io.Writer) int {
	if len(args) < 1 || len(args) > 2 {
		usage(stderr)
		return 2
	}
	role := args[0]
	var baseRef string
	if len(args) == 2 {
		baseRef = args[1]
	}

	switch role {
	case "builder", "reviewer", "retro", "docs":
	default:
		fmt.Fprintf(stderr, "factory-guard: unknown role '%s'\n", role)
		usage(stderr)
		return 2
	}

	var (
		paths []string
		err   error
	)
	if role == "reviewer" {
		// Reviewer only checks the working tree (PR commits belong to the author).
		// When baseRef is supplied, ignore Claude instruction files whose working-tree
		// content matches baseRef byte-for-byte (restored by claude-code-action).
		paths, err = collectPaths(dir, "")
		if err == nil && baseRef != "" {
			paths = filterBaseRestoredInstructions(dir, baseRef, paths)
		}
	} else {
		paths, err = collectPaths(dir, baseRef)
	}
	if err != nil {
		fmt.Fprintf(stderr, "factory-guard: %v\n", err)
		return 1
	}

	violations := checkPaths(role, paths)
	if len(violations) > 0 {
		fmt.Fprintf(stderr, "factory-guard: policy violation for role '%s':\n", role)
		for _, v := range violations {
			fmt.Fprintf(stderr, "  - %s\n", v)
		}
		return 1
	}
	return 0
}

func gitLines(dir string, args ...string) ([]string, error) {
	fullArgs := append([]string{"-c", "core.quotepath=false"}, args...)
	cmd := exec.Command("git", fullArgs...)
	cmd.Dir = dir
	var outBuf, errBuf bytes.Buffer
	cmd.Stdout = &outBuf
	cmd.Stderr = &errBuf
	if err := cmd.Run(); err != nil {
		return nil, fmt.Errorf("git %s: %w (%s)", strings.Join(args, " "), err, strings.TrimSpace(errBuf.String()))
	}
	var lines []string
	for _, line := range strings.Split(outBuf.String(), "\n") {
		if line != "" {
			lines = append(lines, line)
		}
	}
	return lines, nil
}

func collectPaths(dir, baseRef string) ([]string, error) {
	seen := make(map[string]struct{})
	addAll := func(lines []string) {
		for _, p := range lines {
			seen[p] = struct{}{}
		}
	}

	if baseRef != "" {
		lines, err := gitLines(dir, "diff", "--name-only", "--no-renames", baseRef+"...HEAD")
		if err != nil {
			return nil, err
		}
		addAll(lines)
	}

	queries := [][]string{
		{"diff", "--cached", "--name-only", "--no-renames"},
		{"diff", "--name-only", "--no-renames"},
		{"ls-files", "--others", "--exclude-standard"},
	}
	for _, q := range queries {
		lines, err := gitLines(dir, q...)
		if err != nil {
			return nil, err
		}
		addAll(lines)
	}

	paths := make([]string, 0, len(seen))
	for p := range seen {
		paths = append(paths, p)
	}
	sort.Strings(paths)
	return paths, nil
}

func isClaudeInstructionPath(p string) bool {
	return p == "CLAUDE.md" || p == "AGENTS.md" || strings.HasPrefix(p, ".claude/")
}

func matchesBaseRefContent(dir, baseRef, rel string) bool {
	cmd := exec.Command("git", "show", baseRef+":"+rel)
	cmd.Dir = dir
	baseBytes, err := cmd.Output()
	if err != nil {
		return false
	}
	root, err := os.OpenRoot(dir)
	if err != nil {
		return false
	}
	defer root.Close()
	workBytes, err := root.ReadFile(rel)
	if err != nil {
		return false
	}
	return bytes.Equal(baseBytes, workBytes)
}

func filterBaseRestoredInstructions(dir, baseRef string, paths []string) []string {
	filtered := make([]string, 0, len(paths))
	for _, p := range paths {
		if isClaudeInstructionPath(p) && matchesBaseRefContent(dir, baseRef, p) {
			continue
		}
		filtered = append(filtered, p)
	}
	return filtered
}

func isAlwaysForbidden(p string) bool {
	if strings.HasPrefix(p, ".github/") || strings.HasPrefix(p, "internal/policy/") {
		return true
	}
	switch p {
	case ".github/scorecard-baseline.json", "docs/openssf-evidence.md", "SECURITY.md", "GOVERNANCE.md":
		return true
	}
	if strings.HasPrefix(p, "manifests/chaos-mesh/") || strings.Contains(p, "/manifests/chaos-mesh/") {
		return true
	}
	if strings.HasPrefix(p, "scenarios/k8s/_addons/") {
		return !strings.HasSuffix(p, ".md")
	}
	return false
}

func isRetroAllowed(p string) bool {
	if p == "CLAUDE.md" || p == ".factory/metrics.jsonl" {
		return true
	}
	return retroSkillRefRe.MatchString(p) || retroPromptRe.MatchString(p)
}

func isDocsAllowed(p string) bool {
	if !strings.HasSuffix(p, ".md") {
		return false
	}
	if strings.HasPrefix(p, ".github/") || strings.HasPrefix(p, ".factory/prompts/") || strings.HasPrefix(p, "scenarios/") {
		return false
	}
	switch p {
	case "CHANGELOG.md", "SECURITY.md", "GOVERNANCE.md", "docs/openssf-evidence.md":
		return false
	}
	return true
}

func checkPaths(role string, paths []string) []string {
	var violations []string
	for _, p := range paths {
		if isAlwaysForbidden(p) {
			violations = append(violations, p+" (forbidden path for all factory roles)")
			continue
		}
		switch role {
		case "reviewer":
			violations = append(violations, p+" (reviewer role must not modify or create any repository files)")
		case "retro":
			if !isRetroAllowed(p) {
				violations = append(violations, p+" (outside retro role allowlist)")
			}
		case "docs":
			if !isDocsAllowed(p) {
				violations = append(violations, p+" (outside docs role allowlist)")
			}
		case "builder":
		}
	}
	return violations
}

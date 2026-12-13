// Command workflowcheck statically enforces GitHub Actions workflow security
// invariants across .github/workflows/*.yml:
//
//  1. Every third-party `uses:` reference is pinned to a 40-character commit SHA.
//  2. Every workflow declares top-level `permissions:` as `{}`, `read-all`, or a
//     read-only mapping (values `read` or `none` only).
//  3. No workflow triggers on `pull_request_target`.
//  4. No `run:` block interpolates `${{ github.event.* }}`.
//
// Usage:
//
//	go run ./hack/tools/workflowcheck [--root .]
package main

import (
	"flag"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path"
	"regexp"
	"sort"
	"strings"

	"go.yaml.in/yaml/v3"
)

var (
	shaPinRe           = regexp.MustCompile(`@[0-9a-f]{40}$`)
	dockerDigestPinRe  = regexp.MustCompile(`^docker://.+@sha256:[0-9a-f]{64}$`)
	untrustedEventExpr = regexp.MustCompile(`\$\{\{[^}]*\bgithub\.event\.[^}]*\}\}`)
)

type finding struct {
	File    string
	Line    int
	Rule    string
	Message string
}

func (f finding) String() string {
	if f.Line > 0 {
		return fmt.Sprintf("%s:%d: [%s] %s", f.File, f.Line, f.Rule, f.Message)
	}
	return fmt.Sprintf("%s: [%s] %s", f.File, f.Rule, f.Message)
}

func main() {
	os.Exit(run(os.Args[1:], os.Stdout, os.Stderr))
}

func run(args []string, stdout, stderr io.Writer) int {
	fsFlags := flag.NewFlagSet("workflowcheck", flag.ContinueOnError)
	fsFlags.SetOutput(stderr)
	rootDir := fsFlags.String("root", ".", "repository root directory")
	if err := fsFlags.Parse(args); err != nil {
		return 2
	}

	root, err := os.OpenRoot(*rootDir)
	if err != nil {
		fmt.Fprintf(stderr, "workflowcheck: open root %q: %v\n", *rootDir, err)
		return 1
	}
	defer root.Close()

	entries, err := fs.ReadDir(root.FS(), ".github/workflows")
	if err != nil {
		fmt.Fprintf(stderr, "workflowcheck: read .github/workflows: %v\n", err)
		return 1
	}

	var files []string
	for _, e := range entries {
		if e.IsDir() {
			continue
		}
		name := e.Name()
		if strings.HasSuffix(name, ".yml") || strings.HasSuffix(name, ".yaml") {
			files = append(files, path.Join(".github/workflows", name))
		}
	}
	sort.Strings(files)

	if len(files) == 0 {
		fmt.Fprintln(stderr, "workflowcheck: no workflow files found in .github/workflows")
		return 1
	}

	var findings []finding
	for _, rel := range files {
		data, err := root.ReadFile(rel)
		if err != nil {
			fmt.Fprintf(stderr, "workflowcheck: read %s: %v\n", rel, err)
			return 1
		}
		findings = append(findings, checkWorkflow(rel, data)...)
	}

	if len(findings) > 0 {
		for _, f := range findings {
			fmt.Fprintln(stderr, f.String())
		}
		fmt.Fprintf(stderr, "workflowcheck: %d violation(s) found across %d workflow(s)\n", len(findings), len(files))
		return 1
	}

	fmt.Fprintf(stdout, "workflowcheck: ok (%d workflows checked)\n", len(files))
	return 0
}

func checkWorkflow(file string, data []byte) []finding {
	var doc yaml.Node
	if err := yaml.Unmarshal(data, &doc); err != nil {
		return []finding{{
			File:    file,
			Rule:    "yaml-parse",
			Message: fmt.Sprintf("invalid YAML: %v", err),
		}}
	}
	if len(doc.Content) == 0 || doc.Content[0].Kind != yaml.MappingNode {
		return []finding{{
			File:    file,
			Rule:    "yaml-parse",
			Message: "workflow root must be a YAML mapping",
		}}
	}

	root := doc.Content[0]
	var findings []finding

	onNode := mapLookup(root, "on")
	if onNode != nil {
		findings = append(findings, checkTriggers(file, onNode)...)
	}

	permNode := mapLookup(root, "permissions")
	findings = append(findings, checkTopLevelPermissions(file, permNode)...)

	jobsNode := mapLookup(root, "jobs")
	if jobsNode != nil && jobsNode.Kind == yaml.MappingNode {
		for i := 0; i+1 < len(jobsNode.Content); i += 2 {
			jobVal := jobsNode.Content[i+1]
			if jobVal.Kind != yaml.MappingNode {
				continue
			}
			if usesNode := mapLookup(jobVal, "uses"); usesNode != nil {
				findings = append(findings, checkUsesNode(file, usesNode)...)
			}
			stepsNode := mapLookup(jobVal, "steps")
			if stepsNode == nil || stepsNode.Kind != yaml.SequenceNode {
				continue
			}
			for _, step := range stepsNode.Content {
				if step.Kind != yaml.MappingNode {
					continue
				}
				if usesNode := mapLookup(step, "uses"); usesNode != nil {
					findings = append(findings, checkUsesNode(file, usesNode)...)
				}
				if runNode := mapLookup(step, "run"); runNode != nil {
					findings = append(findings, checkRunNode(file, runNode)...)
				}
			}
		}
	}

	return findings
}

func mapLookup(m *yaml.Node, key string) *yaml.Node {
	if m == nil || m.Kind != yaml.MappingNode {
		return nil
	}
	for i := 0; i+1 < len(m.Content); i += 2 {
		if m.Content[i].Value == key {
			return m.Content[i+1]
		}
	}
	return nil
}

func checkTriggers(file string, onNode *yaml.Node) []finding {
	var findings []finding
	switch onNode.Kind {
	case yaml.ScalarNode:
		if onNode.Value == "pull_request_target" {
			findings = append(findings, finding{
				File:    file,
				Line:    onNode.Line,
				Rule:    "pull-request-target",
				Message: "pull_request_target trigger is forbidden",
			})
		}
	case yaml.SequenceNode:
		for _, item := range onNode.Content {
			if item.Kind == yaml.ScalarNode && item.Value == "pull_request_target" {
				findings = append(findings, finding{
					File:    file,
					Line:    item.Line,
					Rule:    "pull-request-target",
					Message: "pull_request_target trigger is forbidden",
				})
			}
		}
	case yaml.MappingNode:
		for i := 0; i+1 < len(onNode.Content); i += 2 {
			k := onNode.Content[i]
			if k.Value == "pull_request_target" {
				findings = append(findings, finding{
					File:    file,
					Line:    k.Line,
					Rule:    "pull-request-target",
					Message: "pull_request_target trigger is forbidden",
				})
			}
		}
	}
	return findings
}

func checkTopLevelPermissions(file string, permNode *yaml.Node) []finding {
	if permNode == nil {
		return []finding{{
			File:    file,
			Line:    1,
			Rule:    "top-level-permissions",
			Message: "workflow must declare top-level permissions ({} or read-only)",
		}}
	}
	switch permNode.Kind {
	case yaml.ScalarNode:
		if permNode.Value == "read-all" {
			return nil
		}
		return []finding{{
			File:    file,
			Line:    permNode.Line,
			Rule:    "top-level-permissions",
			Message: fmt.Sprintf("top-level permissions %q must be {}, read-all, or a read-only mapping", permNode.Value),
		}}
	case yaml.MappingNode:
		var findings []finding
		for i := 0; i+1 < len(permNode.Content); i += 2 {
			scope := permNode.Content[i].Value
			val := permNode.Content[i+1]
			if val.Value != "read" && val.Value != "none" {
				findings = append(findings, finding{
					File:    file,
					Line:    val.Line,
					Rule:    "top-level-permissions",
					Message: fmt.Sprintf("top-level permission %s: %s must be read or none (grant write scopes per job)", scope, val.Value),
				})
			}
		}
		return findings
	default:
		return []finding{{
			File:    file,
			Line:    permNode.Line,
			Rule:    "top-level-permissions",
			Message: "top-level permissions must be {}, read-all, or a read-only mapping",
		}}
	}
}

func checkUsesNode(file string, usesNode *yaml.Node) []finding {
	ref := strings.TrimSpace(usesNode.Value)
	if ref == "" {
		return nil
	}
	if strings.HasPrefix(ref, "./") {
		return nil
	}
	if strings.HasPrefix(ref, "docker://") {
		if dockerDigestPinRe.MatchString(ref) {
			return nil
		}
		return []finding{{
			File:    file,
			Line:    usesNode.Line,
			Rule:    "pinned-uses",
			Message: fmt.Sprintf("docker action %q must be pinned by @sha256 digest", ref),
		}}
	}
	if !shaPinRe.MatchString(ref) {
		return []finding{{
			File:    file,
			Line:    usesNode.Line,
			Rule:    "pinned-uses",
			Message: fmt.Sprintf("action %q must be pinned to a 40-character commit SHA", ref),
		}}
	}
	return nil
}

func checkRunNode(file string, runNode *yaml.Node) []finding {
	matches := untrustedEventExpr.FindAllString(runNode.Value, -1)
	if len(matches) == 0 {
		return nil
	}
	var findings []finding
	for _, m := range matches {
		findings = append(findings, finding{
			File:    file,
			Line:    runNode.Line,
			Rule:    "untrusted-interpolation",
			Message: fmt.Sprintf("run block interpolates %s directly; pass via env: instead", m),
		})
	}
	return findings
}

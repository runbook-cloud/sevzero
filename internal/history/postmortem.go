package history

import (
	"fmt"
	"path"
	"sort"
	"strings"
	"time"

	"github.com/runbook-cloud/sevzero/internal/session"
)

// Outcome summarizes the check verdict of a reviewed session.
type Outcome string

const (
	OutcomePassed     Outcome = "PASSED"
	OutcomeFailed     Outcome = "FAILED"
	OutcomeInProgress Outcome = "IN PROGRESS"
)

// CommandCount records how often a diagnostic or fix command appeared in a
// session transcript.
type CommandCount struct {
	Name  string
	Count int
}

// TriageScorecard summarizes how a trainee approached troubleshooting during a
// session, computed deterministically from session records and the cleaned
// shell transcript.
type TriageScorecard struct {
	InspectCommands  int
	MutateCommands   int
	InspectedFirst   bool
	ChecksRun        int
	FailedChecks     int
	RepeatedCommands int
	TimeToPass       time.Duration
}

// PostMortem summarizes a reviewed session for `sev review`.
type PostMortem struct {
	SessionID    string
	ScenarioID   string
	Outcome      Outcome
	State        session.State
	StartedAt    time.Time
	Elapsed      time.Duration
	TimeLimit    time.Duration
	HintsUsed    int
	CommandCount int
	TopCommands  []CommandCount
	Triage       TriageScorecard
}

const maxTopCommands = 5

// BuildPostMortem combines session metadata, check records, and the full
// cleaned transcript into a concise post-mortem summary.
func BuildPostMortem(sess *session.Session, records []session.Record, cleanedTranscript string, now time.Time) PostMortem {
	cmdCount, top := AnalyzeTranscript(cleanedTranscript)
	return PostMortem{
		SessionID:    sess.ID,
		ScenarioID:   sess.DisplayScenario(),
		Outcome:      SessionOutcome(sess, records),
		State:        sess.State,
		StartedAt:    sess.StartedAt,
		Elapsed:      sess.Elapsed(now),
		TimeLimit:    time.Duration(sess.TimeLimit),
		HintsUsed:    sess.HintsUsed,
		CommandCount: cmdCount,
		TopCommands:  top,
		Triage:       AnalyzeTriage(sess, records, cleanedTranscript),
	}
}

// SessionOutcome resolves PASSED / FAILED / IN PROGRESS from check records and
// the session's lifecycle state.
func SessionOutcome(sess *session.Session, records []session.Record) Outcome {
	hasCheck := false
	lastPassed := false
	for _, r := range records {
		if r.Event != "check" || r.SessionID != sess.ID {
			continue
		}
		hasCheck = true
		lastPassed = r.Passed != nil && *r.Passed
	}
	if hasCheck {
		if lastPassed {
			return OutcomePassed
		}
		return OutcomeFailed
	}
	if sess.State == session.StateActive {
		return OutcomeInProgress
	}
	return OutcomeFailed
}

// FormatCommandSummary formats the approximate command count and top
// diagnostic/fix commands for display in the `sev review` header.
func FormatCommandSummary(commandCount int, top []CommandCount) string {
	if commandCount <= 0 {
		return "0"
	}
	if len(top) == 0 {
		return fmt.Sprintf("~%d", commandCount)
	}
	parts := make([]string, len(top))
	for i, c := range top {
		parts[i] = fmt.Sprintf("%s (%d)", c.Name, c.Count)
	}
	return fmt.Sprintf("~%d (top: %s)", commandCount, strings.Join(parts, ", "))
}

// FormatTriageSummary formats a concise one-line triage scorecard for the
// `sev review` post-mortem header. Returns "" when no triage activity exists.
func FormatTriageSummary(t TriageScorecard) string {
	if t.InspectCommands == 0 && t.MutateCommands == 0 && t.ChecksRun == 0 {
		return ""
	}
	var parts []string
	if t.InspectCommands > 0 || t.MutateCommands > 0 {
		order := "inspected first"
		if t.MutateCommands > 0 && !t.InspectedFirst {
			order = "mutated before inspecting"
		}
		parts = append(parts, fmt.Sprintf("%d inspect / %d mutate (%s)", t.InspectCommands, t.MutateCommands, order))
	}
	if t.ChecksRun > 0 {
		checkWord := "checks"
		if t.ChecksRun == 1 {
			checkWord = "check"
		}
		if t.FailedChecks > 0 {
			parts = append(parts, fmt.Sprintf("%d %s (%d failed)", t.ChecksRun, checkWord, t.FailedChecks))
		} else {
			parts = append(parts, fmt.Sprintf("%d %s", t.ChecksRun, checkWord))
		}
	}
	if t.InspectCommands > 0 || t.MutateCommands > 0 {
		repeatWord := "blind repeats"
		if t.RepeatedCommands == 1 {
			repeatWord = "blind repeat"
		}
		parts = append(parts, fmt.Sprintf("%d %s", t.RepeatedCommands, repeatWord))
	}
	return strings.Join(parts, ", ")
}

// AnalyzeTriage computes deterministic troubleshooting metrics from session
// check records and the cleaned shell transcript.
func AnalyzeTriage(sess *session.Session, records []session.Record, cleaned string) TriageScorecard {
	var sc TriageScorecard
	if sess != nil {
		for _, r := range records {
			if r.Event != "check" || r.SessionID != sess.ID {
				continue
			}
			sc.ChecksRun++
			if r.Passed != nil && *r.Passed {
				if sc.TimeToPass == 0 && !r.At.IsZero() && !sess.StartedAt.IsZero() && r.At.After(sess.StartedAt) {
					sc.TimeToPass = r.At.Sub(sess.StartedAt)
				}
			} else {
				sc.FailedChecks++
			}
		}
	}

	var prevNorm string
	seenClassified := false
	for _, line := range strings.Split(cleaned, "\n") {
		cmdLine, ok := extractCommandLine(line)
		if !ok {
			continue
		}
		norm := strings.Join(strings.Fields(cmdLine), " ")
		if norm == "" {
			continue
		}
		if prevNorm != "" && norm == prevNorm {
			sc.RepeatedCommands++
		}
		prevNorm = norm

		cleanedCmd := stripShellComment(cmdLine)
		isMutate := false
		isInspect := false
		for _, seg := range splitCommandSegments(cleanedCmd) {
			segMutates := hasUnquotedRedirect(seg) || segmentIsMutating(seg)
			if segMutates {
				isMutate = true
				if !seenClassified {
					seenClassified = true
					sc.InspectedFirst = false
				}
			} else if name := extractPrimaryCommand(seg); name != "" && diagnosticCommands[name] {
				isInspect = true
				if !seenClassified {
					seenClassified = true
					sc.InspectedFirst = true
				}
			}
		}
		switch {
		case isMutate:
			sc.MutateCommands++
		case isInspect:
			sc.InspectCommands++
		}
	}
	return sc
}

// stripShellComment drops an unquoted '#' comment that begins a word (start of
// line or after whitespace), while preserving quoted '#' and in-word '#' such
// as URL fragments.
func stripShellComment(cmd string) string {
	inSingle := false
	inDouble := false
	escaped := false
	for i := 0; i < len(cmd); i++ {
		ch := cmd[i]
		if escaped {
			escaped = false
			continue
		}
		if ch == '\\' && !inSingle {
			escaped = true
			continue
		}
		if ch == '\'' && !inDouble {
			inSingle = !inSingle
			continue
		}
		if ch == '"' && !inSingle {
			inDouble = !inDouble
			continue
		}
		if !inSingle && !inDouble && ch == '#' {
			if i == 0 || cmd[i-1] == ' ' || cmd[i-1] == '\t' || cmd[i-1] == ';' || cmd[i-1] == '|' || cmd[i-1] == '&' {
				return strings.TrimSpace(cmd[:i])
			}
		}
	}
	return cmd
}

func hasUnquotedRedirect(cmd string) bool {
	inSingle := false
	inDouble := false
	escaped := false
	for i := 0; i < len(cmd); i++ {
		ch := cmd[i]
		if escaped {
			escaped = false
			continue
		}
		if ch == '\\' && !inSingle {
			escaped = true
			continue
		}
		if ch == '\'' && !inDouble {
			inSingle = !inSingle
			continue
		}
		if ch == '"' && !inSingle {
			inDouble = !inDouble
			continue
		}
		if !inSingle && !inDouble && ch == '>' {
			// Ignore stderr-to-null or fd redirects like 2>/dev/null or 2>&1.
			rest := strings.TrimSpace(cmd[i+1:])
			if strings.HasPrefix(rest, "&") || strings.HasPrefix(rest, "/dev/null") {
				continue
			}
			return true
		}
	}
	return false
}

func segmentIsMutating(segment string) bool {
	fields := strings.Fields(segment)
	idx := firstCommandIndex(fields)
	if idx < 0 {
		return false
	}
	name := strings.ToLower(path.Base(strings.TrimLeft(fields[idx], `\({!`)))
	sub, rest := firstSubcommand(fields[idx+1:])

	switch name {
	case "kubectl", "k":
		if sub == "rollout" {
			action, _ := firstSubcommand(rest)
			switch action {
			case "status", "history":
				return false
			default:
				return true
			}
		}
		switch sub {
		case "apply", "patch", "edit", "delete", "replace", "create", "scale",
			"cordon", "drain", "uncordon", "taint", "label", "annotate",
			"set", "expose", "autoscale", "run", "cp":
			return true
		}
		return false
	case "helm":
		switch sub {
		case "install", "upgrade", "uninstall", "rollback":
			return true
		}
		return false
	case "systemctl":
		switch sub {
		case "start", "stop", "restart", "reload", "enable", "disable", "mask", "unmask", "daemon-reload", "edit":
			return true
		}
		return false
	case "service":
		// service <name> <action> places the action in the second positional arg.
		action, _ := firstSubcommand(rest)
		switch action {
		case "start", "stop", "restart", "reload", "force-reload", "condrestart", "try-restart":
			return true
		}
		return false
	case "sed":
		for _, f := range fields[idx+1:] {
			if f == "-i" || strings.HasPrefix(f, "-i") || f == "--in-place" || strings.HasPrefix(f, "--in-place=") {
				return true
			}
		}
		return false
	case "sysctl":
		for _, f := range fields[idx+1:] {
			if f == "-w" || f == "--write" || f == "-p" || f == "--system" {
				return true
			}
		}
		return false
	case "kill", "pkill", "killall", "rm", "mv", "cp", "truncate",
		"chmod", "chown", "chgrp", "mount", "umount", "vi", "vim", "nano",
		"tee", "patch", "iptables", "nft", "kubeadm", "crontab",
		"lvextend", "resize2fs", "mkswap", "swapon", "swapoff":
		return true
	}
	return false
}

func firstCommandIndex(fields []string) int {
	for i := 0; i < len(fields); i++ {
		tok := fields[i]
		if isEnvAssignment(tok) {
			continue
		}
		tok = strings.TrimLeft(tok, `\({!`)
		if tok == "" {
			continue
		}
		name := strings.ToLower(path.Base(tok))
		switch name {
		case "sudo":
			// sudo -n (non-interactive) takes no argument; -u/-g/-h/-p/-r/-t/-C/-T/-U do.
			for i+1 < len(fields) && strings.HasPrefix(fields[i+1], "-") {
				flag := fields[i+1]
				i++
				if flag == "--" {
					break
				}
				switch flag {
				case "-u", "-g", "-h", "-p", "-r", "-t", "-C", "-T", "-U":
					if i+1 < len(fields) {
						i++
					}
				}
			}
			continue
		case "env":
			for i+1 < len(fields) && strings.HasPrefix(fields[i+1], "-") {
				flag := fields[i+1]
				i++
				if flag == "--" {
					break
				}
				switch flag {
				case "-u", "-C", "-S":
					if i+1 < len(fields) {
						i++
					}
				}
			}
			continue
		case "nice":
			for i+1 < len(fields) && strings.HasPrefix(fields[i+1], "-") {
				flag := fields[i+1]
				i++
				if flag == "--" {
					break
				}
				if (flag == "-n" || flag == "--adjustment") && i+1 < len(fields) {
					i++
				}
			}
			continue
		case "ionice":
			for i+1 < len(fields) && strings.HasPrefix(fields[i+1], "-") {
				flag := fields[i+1]
				i++
				if flag == "--" {
					break
				}
				switch flag {
				case "-c", "-n", "-p", "-P", "-u":
					if i+1 < len(fields) {
						i++
					}
				}
			}
			continue
		case "command", "nohup", "time", "exec":
			for i+1 < len(fields) && strings.HasPrefix(fields[i+1], "-") {
				flag := fields[i+1]
				i++
				if flag == "--" {
					break
				}
				if name == "exec" && flag == "-a" && i+1 < len(fields) {
					i++
				}
			}
			continue
		case "timeout", "watch":
			for i+1 < len(fields) && strings.HasPrefix(fields[i+1], "-") {
				flag := fields[i+1]
				i++
				if (flag == "-n" || flag == "-s" || flag == "-k") && i+1 < len(fields) {
					i++
				}
			}
			if name == "timeout" && i+1 < len(fields) {
				i++
			}
			continue
		case "xargs":
			for i+1 < len(fields) && strings.HasPrefix(fields[i+1], "-") {
				flag := fields[i+1]
				i++
				if (flag == "-I" || flag == "-n" || flag == "-P" || flag == "-d") && i+1 < len(fields) {
					i++
				}
			}
			continue
		}
		return i
	}
	return -1
}

func firstSubcommand(args []string) (string, []string) {
	for i := 0; i < len(args); i++ {
		a := args[i]
		if a == "--" {
			if i+1 < len(args) {
				return strings.ToLower(args[i+1]), args[i+2:]
			}
			return "", nil
		}
		if strings.HasPrefix(a, "-") {
			// Skip common kubectl/helm flag values like -n ledger or --namespace ledger.
			if !strings.Contains(a, "=") && (a == "-n" || a == "--namespace" || a == "--context" || a == "--kubeconfig" || a == "-f") && i+1 < len(args) {
				i++
			}
			continue
		}
		return strings.ToLower(a), args[i+1:]
	}
	return "", nil
}

// FormatFurtherReading formats a post-pass "Further reading" block for an
// incident-replay scenario. Returns "" when sourceURL and summary are empty.
func FormatFurtherReading(sourceURL, summary string) string {
	sourceURL = strings.TrimSpace(sourceURL)
	summary = strings.TrimSpace(summary)
	if sourceURL == "" && summary == "" {
		return ""
	}
	var b strings.Builder
	b.WriteString("\nFurther reading:\n")
	if summary != "" {
		fmt.Fprintf(&b, "  Summary: %s\n", summary)
	}
	if sourceURL != "" {
		fmt.Fprintf(&b, "  Source:  %s\n", sourceURL)
	}
	return b.String()
}

// AnalyzeTranscript estimates the number of shell commands executed in a
// cleaned transcript and returns the most frequent diagnostic/fix commands.
func AnalyzeTranscript(cleaned string) (int, []CommandCount) {
	cmdCount := 0
	counts := map[string]int{}

	for _, line := range strings.Split(cleaned, "\n") {
		cmdLine, ok := extractCommandLine(line)
		if !ok {
			continue
		}
		cmdCount++
		for _, seg := range splitCommandSegments(cmdLine) {
			if name := extractPrimaryCommand(seg); name != "" && diagnosticCommands[name] {
				counts[name]++
			}
		}
	}

	if len(counts) == 0 {
		return cmdCount, nil
	}
	top := make([]CommandCount, 0, len(counts))
	for name, count := range counts {
		top = append(top, CommandCount{Name: name, Count: count})
	}
	sort.Slice(top, func(i, j int) bool {
		if top[i].Count != top[j].Count {
			return top[i].Count > top[j].Count
		}
		return top[i].Name < top[j].Name
	})
	if len(top) > maxTopCommands {
		top = top[:maxTopCommands]
	}
	return cmdCount, top
}

// extractCommandLine returns the command text typed after a shell prompt on
// line, or ("", false) when the line is output, blank, or a transcript marker.
func extractCommandLine(line string) (string, bool) {
	if line == "" {
		return "", false
	}
	if strings.HasPrefix(line, "=== sev shell ") ||
		strings.HasPrefix(line, "Script started on ") ||
		strings.HasPrefix(line, "Script done on ") {
		return "", false
	}
	// Prompts start at column 0; indented lines are command output.
	if line[0] == ' ' || line[0] == '\t' {
		return "", false
	}

	// Bare "$ cmd" or "% cmd" prompt at column 0.
	if (strings.HasPrefix(line, "$ ") || strings.HasPrefix(line, "% ")) && len(line) > 2 {
		cmd := strings.TrimSpace(line[2:])
		return cmd, cmd != ""
	}

	// Prefixed prompts such as "sev@runaway-logger:~$ cmd", "root@box:~# cmd",
	// "bash-5.2$ cmd", or "user@mac ~ % cmd".
	limit := len(line)
	if limit > 80 {
		limit = 80
	}
	for i := 1; i+1 < limit; i++ {
		if (line[i] == '$' || line[i] == '#' || line[i] == '%') && line[i+1] == ' ' {
			prefix := line[:i]
			if !looksLikePromptPrefix(prefix) {
				continue
			}
			cmd := strings.TrimSpace(line[i+2:])
			if cmd == "" {
				return "", false
			}
			return cmd, true
		}
	}
	return "", false
}

func looksLikePromptPrefix(prefix string) bool {
	if prefix == "" {
		return false
	}
	// Reject YAML/config keys or prose containing ':' followed by space.
	if strings.Contains(prefix, ": ") {
		return false
	}
	// Reject lines starting with comment/punctuation markers unless bracketed prompt.
	if prefix[0] == '#' || prefix[0] == '-' || prefix[0] == '*' {
		return false
	}
	if strings.Contains(prefix, "@") {
		return true
	}
	lower := strings.ToLower(prefix)
	for _, sh := range []string{"bash", "sh-", "zsh", "ash", "dash", "prompt"} {
		if strings.HasPrefix(lower, sh) {
			return true
		}
	}
	// Single-token path or bracketed prompt (e.g. "~", "/etc", "[root]").
	return !strings.ContainsAny(prefix, " \t")
}

// splitCommandSegments splits a shell command line on pipes and command
// separators while ignoring separators inside single or double quotes.
func splitCommandSegments(cmd string) []string {
	var out []string
	var cur strings.Builder
	inSingle := false
	inDouble := false
	escaped := false

	flush := func() {
		if s := strings.TrimSpace(cur.String()); s != "" {
			out = append(out, s)
		}
		cur.Reset()
	}

	for i := 0; i < len(cmd); i++ {
		ch := cmd[i]
		if escaped {
			cur.WriteByte(ch)
			escaped = false
			continue
		}
		if ch == '\\' && !inSingle {
			cur.WriteByte(ch)
			escaped = true
			continue
		}
		if ch == '\'' && !inDouble {
			inSingle = !inSingle
			cur.WriteByte(ch)
			continue
		}
		if ch == '"' && !inSingle {
			inDouble = !inDouble
			cur.WriteByte(ch)
			continue
		}
		if !inSingle && !inDouble {
			if ch == ';' {
				flush()
				continue
			}
			if ch == '|' {
				if i+1 < len(cmd) && cmd[i+1] == '|' {
					i++
				}
				flush()
				continue
			}
			if ch == '&' && i+1 < len(cmd) && cmd[i+1] == '&' {
				i++
				flush()
				continue
			}
		}
		cur.WriteByte(ch)
	}
	flush()
	return out
}

func extractPrimaryCommand(segment string) string {
	fields := strings.Fields(segment)
	idx := firstCommandIndex(fields)
	if idx < 0 {
		return ""
	}
	return strings.ToLower(path.Base(strings.TrimLeft(fields[idx], `\({!`)))
}

func isEnvAssignment(tok string) bool {
	eq := strings.IndexByte(tok, '=')
	if eq <= 0 {
		return false
	}
	for i := 0; i < eq; i++ {
		c := tok[i]
		if i == 0 && c >= '0' && c <= '9' {
			return false
		}
		if (c < 'a' || c > 'z') && (c < 'A' || c > 'Z') && (c < '0' || c > '9') && c != '_' {
			return false
		}
	}
	return true
}

// diagnosticCommands lists common Linux and Kubernetes diagnostic, inspection,
// and remediation tools reported in `sev review` post-mortem summaries.
var diagnosticCommands = map[string]bool{
	"kubectl":    true,
	"k":          true,
	"crictl":     true,
	"helm":       true,
	"etcdctl":    true,
	"etcdutl":    true,
	"hubble":     true,
	"cilium":     true,
	"kubeadm":    true,
	"trivy":      true,
	"falco":      true,
	"ps":         true,
	"top":        true,
	"htop":       true,
	"pgrep":      true,
	"pkill":      true,
	"kill":       true,
	"killall":    true,
	"lsof":       true,
	"ss":         true,
	"netstat":    true,
	"ip":         true,
	"iptables":   true,
	"nft":        true,
	"tcpdump":    true,
	"dig":        true,
	"nslookup":   true,
	"host":       true,
	"curl":       true,
	"wget":       true,
	"nc":         true,
	"ncat":       true,
	"ping":       true,
	"traceroute": true,
	"grep":       true,
	"egrep":      true,
	"rg":         true,
	"awk":        true,
	"sed":        true,
	"jq":         true,
	"yq":         true,
	"cat":        true,
	"less":       true,
	"head":       true,
	"tail":       true,
	"find":       true,
	"ls":         true,
	"stat":       true,
	"df":         true,
	"du":         true,
	"free":       true,
	"vmstat":     true,
	"iostat":     true,
	"dmesg":      true,
	"journalctl": true,
	"systemctl":  true,
	"service":    true,
	"strace":     true,
	"ltrace":     true,
	"openssl":    true,
	"chmod":      true,
	"chown":      true,
	"chgrp":      true,
	"ulimit":     true,
	"sysctl":     true,
	"mount":      true,
	"umount":     true,
	"lsblk":      true,
	"fdisk":      true,
	"crontab":    true,
	"vi":         true,
	"vim":        true,
	"nano":       true,
	"tee":        true,
	"diff":       true,
	"patch":      true,
	"tar":        true,
	"gzip":       true,
	"sha256sum":  true,
	"md5sum":     true,
	"base64":     true,
	"strings":    true,
	"file":       true,
	"ldd":        true,
	"readelf":    true,
	"env":        true,
	"printenv":   true,
	"id":         true,
	"whoami":     true,
	"groups":     true,
	"getent":     true,
}

package main

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/spf13/cobra"

	"github.com/runbook-cloud/sevzero/internal/grader"
	"github.com/runbook-cloud/sevzero/internal/history"
	"github.com/runbook-cloud/sevzero/internal/scenario"
)

func newReviewCmd(a *app) *cobra.Command {
	var (
		tail          int
		raw           bool
		exportRunbook bool
		outPath       string
		force         bool
	)
	cmd := &cobra.Command{
		Use:               "review [<session-id|scenario>]",
		Short:             "Review a session's post-mortem summary and recorded shell transcript",
		GroupID:           groupTools,
		ValidArgsFunction: a.completeReviewTargets,
		Long: `review prints a concise post-mortem summary (outcome, elapsed time, hints,
approximate command count, and top diagnostic/fix commands) followed by the
recorded shell transcript for a session.
Without an argument it opens the most recent session (active or stopped).
With an argument it matches a session ID, a full scenario ID, or a short
scenario name.

By default ANSI escape sequences and script(1) carriage-return noise are
stripped so the transcript reads cleanly. Pass --raw to omit the post-mortem
summary header and print the original raw transcript bytes, or --tail N to
show only the last N lines of the transcript.

Pass --export-runbook on a PASSED session to export a local Markdown runbook
to stdout (or to --out <path>, refusing to overwrite existing files unless
--force is set). sev never reads ~/.kube/config or executes exported commands.`,
		Args: cobra.MaximumNArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			if tail < 0 {
				return fmt.Errorf("--tail must be >= 0 (got %d)", tail)
			}
			if !exportRunbook {
				if outPath != "" {
					return errors.New("--out requires --export-runbook")
				}
				if force {
					return errors.New("--force requires --export-runbook")
				}
			} else {
				if raw {
					return errors.New("--export-runbook cannot be combined with --raw")
				}
				if tail > 0 {
					return errors.New("--export-runbook cannot be combined with --tail")
				}
			}

			ref := ""
			if len(args) > 0 {
				ref = args[0]
			}
			sess, err := history.ResolveSession(a.store(), ref)
			if err != nil {
				return err
			}
			if sess.IsHidden() {
				return fmt.Errorf("session %s is an unrevealed blind drill; pass `sev check` or run `sev reveal` first", sess.ID)
			}

			w := a.out
			if exportRunbook {
				records, err := a.store().Records()
				if err != nil {
					return err
				}
				outcome := history.SessionOutcome(sess, records)
				if outcome != history.OutcomePassed {
					return fmt.Errorf(
						"runbook export requires a PASSED session (session %s is %s); run `sev check` until the scenario passes",
						sess.ID,
						outcome,
					)
				}
				fullCleaned, err := history.LoadTranscript(sess, false, 0)
				if err != nil {
					return err
				}
				pm := history.BuildPostMortem(sess, records, fullCleaned, a.now())
				spec, _ := a.findScenario(sess.ScenarioID)
				var checks []history.VerificationCheck
				if spec != nil && spec.HasFile(scenario.FileChecks) {
					if suite, err := grader.Load(spec.Path(scenario.FileChecks)); err == nil {
						for _, c := range suite.Checks {
							if strings.TrimSpace(c.Command) != "" {
								checks = append(checks, history.VerificationCheck{
									Name:    c.Name,
									Command: c.Command,
								})
							}
						}
					}
				}
				md, err := history.RenderRunbook(history.RunbookInput{
					PostMortem:         pm,
					Spec:               spec,
					Track:              sess.Track,
					CleanedTranscript:  fullCleaned,
					VerificationChecks: checks,
				})
				if err != nil {
					return err
				}
				if outPath == "" {
					if _, err := fmt.Fprint(w, md); err != nil {
						return fmt.Errorf("write runbook: %w", err)
					}
					return nil
				}
				if err := writeRunbookFile(outPath, md, force); err != nil {
					return err
				}
				fmt.Fprintf(w, "Wrote runbook to %s\n", outPath)
				return nil
			}

			if raw {
				transcript, err := history.LoadTranscript(sess, true, tail)
				if err != nil {
					return err
				}
				fmt.Fprint(w, transcript)
				if !strings.HasSuffix(transcript, "\n") {
					fmt.Fprintln(w)
				}
				return nil
			}

			fullCleaned, err := history.LoadTranscript(sess, false, 0)
			if err != nil {
				return err
			}
			records, err := a.store().Records()
			if err != nil {
				return err
			}
			pm := history.BuildPostMortem(sess, records, fullCleaned, a.now())
			transcript := history.TailLines(fullCleaned, tail)

			fmt.Fprintln(w, "Post-mortem summary")
			fmt.Fprintf(w, "Session:  %s\n", pm.SessionID)
			fmt.Fprintf(w, "Scenario: %s\n", pm.ScenarioID)
			fmt.Fprintf(w, "Outcome:  %s\n", pm.Outcome)
			fmt.Fprintf(w, "State:    %s\n", pm.State)
			fmt.Fprintf(w, "Started:  %s\n", pm.StartedAt.Local().Format("2006-01-02 15:04:05"))
			if pm.TimeLimit > 0 {
				fmt.Fprintf(w, "Elapsed:  %s (limit %s)\n", fmtDuration(pm.Elapsed), fmtDuration(pm.TimeLimit))
			} else {
				fmt.Fprintf(w, "Elapsed:  %s\n", fmtDuration(pm.Elapsed))
			}
			fmt.Fprintf(w, "Hints:    %d\n", pm.HintsUsed)
			fmt.Fprintf(w, "Commands: %s\n", history.FormatCommandSummary(pm.CommandCount, pm.TopCommands))
			if triage := history.FormatTriageSummary(pm.Triage); triage != "" {
				fmt.Fprintf(w, "Triage:   %s\n", triage)
			}
			if pm.Outcome == history.OutcomePassed {
				if spec, err := a.findScenario(sess.ScenarioID); err == nil && spec.Incident != nil {
					fmt.Fprint(w, history.FormatFurtherReading(spec.Incident.SourceURL, spec.Incident.Summary))
				}
			}
			fmt.Fprintln(w, "---")
			fmt.Fprint(w, transcript)
			if !strings.HasSuffix(transcript, "\n") {
				fmt.Fprintln(w)
			}
			return nil
		},
	}
	cmd.Flags().IntVar(&tail, "tail", 0, "show only the last N lines of the transcript")
	cmd.Flags().BoolVar(&raw, "raw", false, "print raw transcript bytes without the post-mortem summary or ANSI stripping")
	cmd.Flags().BoolVar(&exportRunbook, "export-runbook", false, "export a local Markdown runbook from a passed session")
	cmd.Flags().StringVar(&outPath, "out", "", "write exported Markdown runbook to a file instead of stdout")
	cmd.Flags().BoolVar(&force, "force", false, "overwrite an existing --out file")
	return cmd
}

func writeRunbookFile(path, content string, force bool) error {
	if err := rejectKubeconfigOutPath(path); err != nil {
		return err
	}
	flags := os.O_WRONLY | os.O_CREATE
	if force {
		flags |= os.O_TRUNC
	} else {
		flags |= os.O_EXCL
	}
	f, err := os.OpenFile(path, flags, 0o600)
	if err != nil {
		if !force && errors.Is(err, os.ErrExist) {
			return fmt.Errorf("refusing to overwrite existing file %q (pass --force to overwrite)", path)
		}
		return fmt.Errorf("write runbook %q: %w", path, err)
	}
	if _, err := f.WriteString(content); err != nil {
		_ = f.Close()
		return fmt.Errorf("write runbook %q: %w", path, err)
	}
	if err := f.Close(); err != nil {
		return fmt.Errorf("write runbook %q: %w", path, err)
	}
	return nil
}

// rejectKubeconfigOutPath refuses to write an exported runbook to ~/.kube/config
// (including through symlinks), preserving the invariant that sev never writes
// to the user's kubeconfig.
func rejectKubeconfigOutPath(path string) error {
	home, err := os.UserHomeDir()
	if err != nil || home == "" {
		return nil
	}
	kubeconfig := filepath.Clean(filepath.Join(home, ".kube", "config"))
	resolvedKube := resolveTargetPath(kubeconfig)
	target := resolveTargetPath(path)
	if target == kubeconfig || target == resolvedKube {
		return fmt.Errorf("refusing to write runbook to %q (sev never writes to ~/.kube/config)", path)
	}
	return nil
}

func resolveTargetPath(p string) string {
	abs, err := filepath.Abs(p)
	if err != nil {
		return filepath.Clean(p)
	}
	if real, err := filepath.EvalSymlinks(abs); err == nil {
		return filepath.Clean(real)
	}
	dir, base := filepath.Split(abs)
	if realDir, err := filepath.EvalSymlinks(dir); err == nil {
		return filepath.Clean(filepath.Join(realDir, base))
	}
	return filepath.Clean(abs)
}

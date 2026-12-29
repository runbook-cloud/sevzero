package main

import (
	"encoding/json"
	"fmt"
	"strings"

	"github.com/spf13/cobra"

	"github.com/runbook-cloud/sevzero/internal/exam"
	"github.com/runbook-cloud/sevzero/internal/quiz"
	"github.com/runbook-cloud/sevzero/internal/scenario"
	"github.com/runbook-cloud/sevzero/internal/scorecard"
	"github.com/runbook-cloud/sevzero/internal/session"
)

func newNextCmd(a *app) *cobra.Command {
	var (
		start   bool
		short   bool
		level   string
		asJSON  bool
		yes     bool
		noShell bool
	)
	cmd := &cobra.Command{
		Use:               "next [kcna|kcsa|cka|ckad|cks|ckne|lfcs|sre]",
		Short:             "Pick the single highest-impact next scenario or quiz domain for an exam or practice track",
		GroupID:           groupExams,
		ValidArgsFunction: a.completeExams,
		Long: `next reads your run history and recommends the single next practice item for
the chosen exam or practice track, targeting the domain with the largest
weighted readiness gap.

When called with no argument, next evaluates all hands-on certification exams
(cka, ckad, cks, ckne, lfcs) and picks the exam with the lowest readiness
score. Pass sre explicitly to target the SRE practice track.

For hands-on exams and practice tracks (cka, ckad, cks, ckne, lfcs, sre),
untried scenarios come before tried (failed, hinted, or overtime) scenarios,
progressing from beginner to advanced. Pass --start to launch the recommended
scenario immediately.

For multiple-choice exams (kcna, kcsa), next recommends the weakest domain and
prints the corresponding sev quiz command.`,
		Example: `  sev next
  sev next cka
  sev next sre
  sev next lfcs --short --start
  sev next cks --level intermediate --json
  sev next kcna`,
		Args: cobra.MaximumNArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			if level != "" && level != "beginner" && level != "intermediate" && level != "advanced" {
				return fmt.Errorf("invalid --level %q (must be beginner, intermediate, or advanced)", level)
			}

			records, err := a.store().Records()
			if err != nil {
				return err
			}

			var (
				e   *exam.Exam
				rec scorecard.Recommendation
			)
			if len(args) == 0 {
				if err := a.requireScenariosDir(); err != nil {
					return err
				}
				specs, err := scenario.Discover(a.opts.scenariosDir)
				if err != nil {
					fmt.Fprintf(a.err, "warning: some scenarios failed to load:\n%v\n", err)
				}
				var found bool
				e, rec, found = recommendAcrossHandsOn(specs, records, scorecard.NextOptions{
					Short: short,
					Level: level,
				})
				if !found {
					return fmt.Errorf("no matching practice material found across hands-on exams with the given filters")
				}
			} else {
				var ok bool
				e, ok = exam.Lookup(args[0])
				if !ok {
					return fmt.Errorf("unknown exam %q (known: %s)", args[0], strings.Join(exam.IDs(), ", "))
				}

				var specs []*scenario.Spec
				var bank *quiz.Bank
				if e.Format == exam.FormatMultipleChoice {
					if start {
						return fmt.Errorf("%s is a multiple-choice exam; run `sev quiz %s` instead of --start", e.ID, e.ID)
					}
					if err := a.requireQuizzesDir(); err != nil {
						return err
					}
					bank, err = quiz.LoadExam(a.opts.quizzesDir, e.ID)
					if err != nil {
						return err
					}
				} else {
					if err := a.requireScenariosDir(); err != nil {
						return err
					}
					specs, err = scenario.Discover(a.opts.scenariosDir)
					if err != nil {
						fmt.Fprintf(a.err, "warning: some scenarios failed to load:\n%v\n", err)
					}
				}

				card := scorecard.Build(e, specs, bank, records)
				var found bool
				rec, found = scorecard.Recommend(card, specs, scorecard.NextOptions{
					Short: short,
					Level: level,
				})
				if !found {
					return fmt.Errorf("no matching practice material found for %s with the given filters", e.ID)
				}
			}

			if asJSON {
				enc := json.NewEncoder(a.out)
				enc.SetIndent("", "  ")
				return enc.Encode(rec)
			}

			if e.Format == exam.FormatMultipleChoice {
				fmt.Fprintf(a.out, "Next for %s: %s (%s)\n", strings.ToUpper(e.ID), rec.DomainName, rec.DomainSlug)
				fmt.Fprintf(a.out, "Reason: %s\n", rec.Reason)
				fmt.Fprintf(a.out, "Run: %s\n", rec.Command)
				return nil
			}

			fmt.Fprintf(a.out, "Next for %s: %s (%s, %s, %s, %s)\n",
				strings.ToUpper(e.ID), rec.ScenarioID, rec.Level, rec.TimeLimit, rec.Type, rec.State)
			fmt.Fprintf(a.out, "Title:  %s\n", rec.Title)
			fmt.Fprintf(a.out, "Reason: %s\n", rec.Reason)
			if !start {
				fmt.Fprintf(a.out, "Run:    %s\n", rec.Command)
				return nil
			}
			fmt.Fprintln(a.out)
			ctx, cancel := signalContext(cmd.Context())
			defer cancel()
			return a.startScenario(ctx, rec.ScenarioID, yes, noShell, false)
		},
	}
	cmd.Flags().BoolVar(&start, "start", false, "immediately start the recommended hands-on scenario")
	cmd.Flags().BoolVar(&short, "short", false, "prefer quick scenarios (time_limit <= 15m)")
	cmd.Flags().StringVar(&level, "level", "", "filter by difficulty (beginner, intermediate, advanced)")
	cmd.Flags().BoolVar(&asJSON, "json", false, "print recommendation as JSON")
	cmd.Flags().BoolVarP(&yes, "yes", "y", false, "accept extra privileges without asking (used with --start)")
	cmd.Flags().BoolVar(&noShell, "no-shell", false, "set up the environment without opening a shell (used with --start)")
	return cmd
}

// recommendAcrossHandsOn evaluates every hands-on certification exam in
// canonical order and returns the recommendation from the exam with the lowest
// readiness score. Practice tracks (such as sre) are skipped unless requested
// explicitly with `sev next sre`.
func recommendAcrossHandsOn(specs []*scenario.Spec, records []session.Record, opts scorecard.NextOptions) (*exam.Exam, scorecard.Recommendation, bool) {
	var (
		bestExam  *exam.Exam
		bestRec   scorecard.Recommendation
		bestReady float64
		found     bool
	)
	for _, e := range exam.Certifications() {
		if e.Format == exam.FormatMultipleChoice {
			continue
		}
		card := scorecard.Build(e, specs, nil, records)
		rec, ok := scorecard.Recommend(card, specs, opts)
		if !ok {
			continue
		}
		ready := card.Readiness()
		if !found || ready < bestReady {
			bestExam = e
			bestRec = rec
			bestReady = ready
			found = true
		}
	}
	return bestExam, bestRec, found
}

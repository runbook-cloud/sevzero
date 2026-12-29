package main

import (
	"fmt"
	"strings"
	"text/tabwriter"

	"github.com/spf13/cobra"

	"github.com/runbook-cloud/sevzero/internal/exam"
	"github.com/runbook-cloud/sevzero/internal/quiz"
	"github.com/runbook-cloud/sevzero/internal/scenario"
	"github.com/runbook-cloud/sevzero/internal/scorecard"
	"github.com/runbook-cloud/sevzero/internal/session"
)

func newExamCmd(a *app) *cobra.Command {
	cmd := &cobra.Command{
		Use:               "exam [kcna|kcsa|cka|ckad|cks|ckne|lfcs|sre]",
		Short:             "Show the practice material and your scorecard for an exam or practice track",
		GroupID:           groupExams,
		ValidArgsFunction: a.completeExams,
		Long: `exam without an argument lists the six CNCF Kubestronaut exams, the
Linux Foundation LFCS exam, and practice tracks (sre) with how much of each
domain set this repository can rehearse. With an exam or track it prints the
scorecard: every domain with its weight, the scenarios and questions filed
under it, and whether you have done each one cleanly.

A scenario is clean once a check passed inside the time limit in a session
where no hint was taken (for practice tracks such as sre, a scenario is
solid once a single blind session passes inside the time limit with no hints
or reveal and records a debrief scoring at least 4/5). A question is clean
while your latest answer to it is right. Readiness weighs the clean share of
each domain by the domain's weight; a domain with no material counts as zero,
so 100% means every domain has material and all of it is clean. It measures
your practice on what this repository holds (docs/exam-coverage.md lists the
gaps), and it is not a prediction of an exam or interview result.`,
		Args: cobra.MaximumNArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			if len(args) == 0 {
				if err := a.requireScenariosDir(); err != nil {
					return err
				}
				if err := a.requireQuizzesDir(); err != nil {
					return err
				}
				specs, err := scenario.Discover(a.opts.scenariosDir)
				if err != nil {
					fmt.Fprintf(a.err, "warning: some scenarios failed to load:\n%v\n", err)
				}
				records, err := a.store().Records()
				if err != nil {
					return err
				}
				return a.printExams(specs, records)
			}
			e, ok := exam.Lookup(args[0])
			if !ok {
				return fmt.Errorf("unknown exam %q (known: %s)", args[0], strings.Join(exam.IDs(), ", "))
			}
			if e.Format == exam.FormatMultipleChoice {
				if err := a.requireQuizzesDir(); err != nil {
					return err
				}
			} else {
				if err := a.requireScenariosDir(); err != nil {
					return err
				}
			}
			specs, err := scenario.Discover(a.opts.scenariosDir)
			if err != nil {
				fmt.Fprintf(a.err, "warning: some scenarios failed to load:\n%v\n", err)
			}
			records, err := a.store().Records()
			if err != nil {
				return err
			}
			bank, err := quiz.LoadExam(a.opts.quizzesDir, e.ID)
			if err != nil {
				return err
			}
			a.printCard(scorecard.Build(e, specs, bank, records))
			return nil
		},
	}
	return cmd
}

func (a *app) printExams(specs []*scenario.Spec, records []session.Record) error {
	tw := tabwriter.NewWriter(a.out, 2, 4, 2, ' ', 0)
	fmt.Fprintln(tw, "EXAM\tFORMAT\tTIME\tSCENARIOS\tQUESTIONS\tDOMAINS\tREADINESS\tNAME")
	if err := a.writeExamRows(tw, exam.Certifications(), specs, records); err != nil {
		return err
	}
	tw.Flush()

	if tracks := exam.Tracks(); len(tracks) > 0 {
		fmt.Fprintln(a.out)
		fmt.Fprintln(a.out, "Practice tracks:")
		ttw := tabwriter.NewWriter(a.out, 2, 4, 2, ' ', 0)
		fmt.Fprintln(ttw, "TRACK\tFORMAT\tTIME\tSCENARIOS\tQUESTIONS\tDOMAINS\tREADINESS\tNAME")
		if err := a.writeExamRows(ttw, tracks, specs, records); err != nil {
			return err
		}
		ttw.Flush()
	}

	fmt.Fprintln(a.out)
	fmt.Fprintln(a.out, "DOMAINS counts the domains with any practice material here; a domain")
	fmt.Fprintln(a.out, "with material is not a domain fully covered. READINESS is the share")
	fmt.Fprintln(a.out, "of that material you have done cleanly, weighted by domain.")
	fmt.Fprintln(a.out, "`sev exam <exam>` shows the domains; docs/exam-coverage.md lists the gaps.")
	return nil
}

func (a *app) writeExamRows(tw *tabwriter.Writer, list []*exam.Exam, specs []*scenario.Spec, records []session.Record) error {
	for _, e := range list {
		bank, err := quiz.LoadExam(a.opts.quizzesDir, e.ID)
		if err != nil {
			return err
		}
		card := scorecard.Build(e, specs, bank, records)
		scenarios, questions := map[string]bool{}, 0
		for _, d := range card.Domains {
			for _, it := range d.Items {
				if it.Kind == scorecard.KindScenario {
					scenarios[it.ID] = true
				} else {
					questions++
				}
			}
		}
		fmt.Fprintf(tw, "%s\t%s\t%dm\t%d\t%d\t%d/%d\t%.0f%%\t%s\n",
			e.ID, e.Format, e.Minutes, len(scenarios), questions, card.DomainsWithMaterial(), len(card.Domains), card.Readiness(), e.Name)
	}
	return nil
}

func (a *app) printCard(card *scorecard.Card) {
	e := card.Exam
	w := a.out
	if e.IsTrack {
		fmt.Fprintf(w, "%s  (%s, %s, %d minutes, practice track %s)\n\n", e.Name, strings.ToUpper(e.ID), e.Format, e.Minutes, e.Revision)
	} else {
		fmt.Fprintf(w, "%s  (%s, %s, %d minutes, curriculum %s)\n\n", e.Name, strings.ToUpper(e.ID), e.Format, e.Minutes, e.Revision)
	}
	cleanLabel := "clean"
	if e.IsTrack {
		cleanLabel = "solid"
	}
	for i := range card.Domains {
		d := &card.Domains[i]
		fmt.Fprintf(w, "%3d%%  %s  [%s/%s]\n", d.Domain.Weight, d.Domain.Name, e.ID, d.Domain.Slug)
		if len(d.Items) == 0 {
			fmt.Fprintln(w, "        no practice material yet")
		} else {
			fmt.Fprintf(w, "        %d of %d %s\n", d.Count(scorecard.Clean), len(d.Items), cleanLabel)
		}
		for _, it := range d.Items {
			mark := " "
			switch it.State {
			case scorecard.Clean:
				mark = "x"
			case scorecard.Tried:
				mark = "~"
			}
			fmt.Fprintf(w, "        [%s] %-8s %s\n", mark, it.Kind, it.ID)
		}
		fmt.Fprintln(w)
	}
	if e.IsTrack {
		fmt.Fprintf(w, "Material in %d of %d domains (%d%% of the practice track by weight).  Readiness %.1f%%.\n",
			card.DomainsWithMaterial(), len(card.Domains), card.Coverage(), card.Readiness())
		if card.DomainsWithMaterial() < len(card.Domains) {
			fmt.Fprintln(w, "Domains with no practice material yet contribute 0% until scenarios are added.")
		}
		fmt.Fprintln(w, "[x] solid = passed blind, within limit, no hints, debrief >= 4/5   [~] tried   [ ] untried")
		fmt.Fprintln(w, "Readiness counts only what is listed above; docs/exam-coverage.md lists the practice track gaps.")
	} else {
		fmt.Fprintf(w, "Material in %d of %d domains (%d%% of the exam by weight).  Readiness %.1f%%.\n",
			card.DomainsWithMaterial(), len(card.Domains), card.Coverage(), card.Readiness())
		fmt.Fprintln(w, "[x] clean   [~] tried, not clean (failed, over the limit, or a hint was taken)   [ ] untried")
		fmt.Fprintln(w, "Readiness counts only what is listed above; docs/exam-coverage.md lists the competencies with nothing yet.")
	}
	switch e.Format {
	case exam.FormatMultipleChoice:
		fmt.Fprintf(w, "Next: `sev quiz %s` asks the questions you have not answered right yet.\n", e.ID)
	default:
		fmt.Fprintf(w, "Next: `sev list --exam %s`, then `sev start <scenario>`.\n", e.ID)
	}
}

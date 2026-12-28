package main

import (
	"fmt"
	"strings"

	"github.com/spf13/cobra"

	"github.com/runbook-cloud/sevzero/internal/exam"
	"github.com/runbook-cloud/sevzero/internal/scenario"
)

func (a *app) completeScenarios(_ *cobra.Command, args []string, toComplete string) ([]string, cobra.ShellCompDirective) {
	if len(args) > 0 {
		return nil, cobra.ShellCompDirectiveNoFileComp
	}
	specs, _ := scenario.Discover(a.opts.scenariosDir)
	out := make([]string, 0, len(specs))
	for _, s := range specs {
		if strings.HasPrefix(s.ID, toComplete) {
			out = append(out, fmt.Sprintf("%s\t%s", s.ID, s.Title))
		}
	}
	return out, cobra.ShellCompDirectiveNoFileComp
}

func (a *app) completeExams(_ *cobra.Command, args []string, toComplete string) ([]string, cobra.ShellCompDirective) {
	if len(args) > 0 {
		return nil, cobra.ShellCompDirectiveNoFileComp
	}
	return matchExams(toComplete, false), cobra.ShellCompDirectiveNoFileComp
}

func (a *app) completeMockTargets(_ *cobra.Command, args []string, toComplete string) ([]string, cobra.ShellCompDirective) {
	if len(args) > 0 {
		return nil, cobra.ShellCompDirectiveNoFileComp
	}
	out := matchExams(toComplete, false)
	if strings.HasPrefix("interview", toComplete) {
		out = append(out, "interview\tMixed Linux and Kubernetes timed interview drill")
	}
	return out, cobra.ShellCompDirectiveNoFileComp
}

func (a *app) completeQuizExams(_ *cobra.Command, args []string, toComplete string) ([]string, cobra.ShellCompDirective) {
	if len(args) > 0 {
		return nil, cobra.ShellCompDirectiveNoFileComp
	}
	return matchExams(toComplete, true), cobra.ShellCompDirectiveNoFileComp
}

func (a *app) completeExamFlag(_ *cobra.Command, _ []string, toComplete string) ([]string, cobra.ShellCompDirective) {
	return matchExams(toComplete, false), cobra.ShellCompDirectiveNoFileComp
}

func matchExams(toComplete string, multipleChoiceOnly bool) []string {
	var out []string
	for _, e := range exam.All() {
		if multipleChoiceOnly && e.Format != exam.FormatMultipleChoice {
			continue
		}
		if strings.HasPrefix(e.ID, toComplete) {
			out = append(out, fmt.Sprintf("%s\t%s", e.ID, e.Name))
		}
	}
	return out
}

func (a *app) completeSessions(_ *cobra.Command, _ []string, toComplete string) ([]string, cobra.ShellCompDirective) {
	active, err := a.store().Active()
	if err != nil {
		return nil, cobra.ShellCompDirectiveNoFileComp
	}
	out := make([]string, 0, len(active))
	for _, s := range active {
		if strings.HasPrefix(s.ID, toComplete) {
			out = append(out, fmt.Sprintf("%s\t%s", s.ID, s.DisplayScenario()))
		}
	}
	return out, cobra.ShellCompDirectiveNoFileComp
}

func (a *app) completeActiveScenarios(_ *cobra.Command, args []string, toComplete string) ([]string, cobra.ShellCompDirective) {
	if len(args) > 0 {
		return nil, cobra.ShellCompDirectiveNoFileComp
	}
	active, err := a.store().Active()
	if err != nil {
		return nil, cobra.ShellCompDirectiveNoFileComp
	}
	seen := map[string]bool{}
	out := make([]string, 0, len(active))
	for _, s := range active {
		target := s.ScenarioID
		desc := fmt.Sprintf("session %s", s.ID)
		if s.IsHidden() {
			target = s.ID
			desc = "blind session"
		}
		if seen[target] || !strings.HasPrefix(target, toComplete) {
			continue
		}
		seen[target] = true
		out = append(out, fmt.Sprintf("%s\t%s", target, desc))
	}
	return out, cobra.ShellCompDirectiveNoFileComp
}

func (a *app) completeReviewTargets(_ *cobra.Command, args []string, toComplete string) ([]string, cobra.ShellCompDirective) {
	if len(args) > 0 {
		return nil, cobra.ShellCompDirectiveNoFileComp
	}
	all, err := a.store().List()
	if err != nil {
		return nil, cobra.ShellCompDirectiveNoFileComp
	}
	out := make([]string, 0, len(all))
	for _, s := range all {
		if strings.HasPrefix(s.ID, toComplete) {
			out = append(out, fmt.Sprintf("%s\t%s (%s)", s.ID, s.DisplayScenario(), s.State))
		}
	}
	return out, cobra.ShellCompDirectiveNoFileComp
}

func (a *app) completeDebriefTargets(_ *cobra.Command, args []string, toComplete string) ([]string, cobra.ShellCompDirective) {
	if len(args) > 0 {
		return nil, cobra.ShellCompDirectiveNoFileComp
	}
	store := a.store()
	all, err := store.List()
	if err != nil {
		return nil, cobra.ShellCompDirectiveNoFileComp
	}
	records, _ := store.Records()
	passed := passedSessionIDs(records)
	out := make([]string, 0, len(all))
	for _, s := range all {
		if !isDebriefEligible(s, passed) {
			continue
		}
		if strings.HasPrefix(s.ID, toComplete) {
			out = append(out, fmt.Sprintf("%s\t%s (%s)", s.ID, s.DisplayScenario(), s.State))
		}
	}
	return out, cobra.ShellCompDirectiveNoFileComp
}

package main

import (
	"errors"
	"fmt"
	"strings"

	"github.com/spf13/cobra"

	"github.com/runbook-cloud/sevzero/internal/debrief"
	"github.com/runbook-cloud/sevzero/internal/history"
	"github.com/runbook-cloud/sevzero/internal/scenario"
	"github.com/runbook-cloud/sevzero/internal/session"
)

func newDebriefCmd(a *app) *cobra.Command {
	cmd := &cobra.Command{
		Use:               "debrief [<session|scenario>]",
		Short:             "Record a structured root-cause debrief for a passed or revealed session",
		GroupID:           groupLab,
		ValidArgsFunction: a.completeDebriefTargets,
		Long: `debrief walks you through five root-cause questions for a passed or revealed
session before showing the scenario's model answer and 5-point self-grade
checklist (4/5 or higher to pass).

Without an argument it picks your latest passed or revealed session. With an
argument it matches a session ID, a full scenario ID, or a short scenario
name. Unrevealed blind drills and unpassed sessions are refused so active
runs are never spoiled.

Each completed debrief appends a debrief event to runs.jsonl. For the sre
practice track, a blind session that passes inside the time limit with no
hints or reveal and scores at least 4/5 on debrief counts as solid.`,
		Args: cobra.MaximumNArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			ref := ""
			if len(args) > 0 {
				ref = strings.TrimSpace(args[0])
			}
			store := a.store()
			records, err := store.Records()
			if err != nil {
				return err
			}
			sess, err := resolveDebriefSession(store, ref, records)
			if err != nil {
				return err
			}
			spec, err := a.scenarioFor(sess)
			if err != nil {
				return err
			}
			if !spec.HasFile(scenario.FileDebrief) {
				return fmt.Errorf("scenario %s does not have a %s debrief guide yet", spec.ID, scenario.FileDebrief)
			}
			guide, err := debrief.Load(spec.Path(scenario.FileDebrief))
			if err != nil {
				return err
			}

			fmt.Fprintf(a.out, "Debrief: %s (%s)   session %s\n", spec.Title, spec.ID, sess.ID)
			fmt.Fprintln(a.out, "Answer all 5 questions first; the model answer and checklist appear after question 5.")

			res, err := debrief.Run(a.in, a.out, guide)
			if err != nil {
				return err
			}
			if spec.Incident != nil {
				fmt.Fprint(a.out, history.FormatFurtherReading(spec.Incident.SourceURL, spec.Incident.Summary))
			}
			return store.Record(session.Record{
				At:         a.now().UTC(),
				Event:      "debrief",
				SessionID:  sess.ID,
				ScenarioID: sess.ScenarioID,
				Passed:     boolPtr(res.Score >= debrief.PassScore),
				Blind:      sess.Blind,
				Detail:     fmt.Sprintf("%d/5", res.Score),
			})
		},
	}
	return cmd
}

func passedSessionIDs(records []session.Record) map[string]bool {
	passed := map[string]bool{}
	for _, r := range records {
		if r.Event == "check" && r.Passed != nil && *r.Passed && r.SessionID != "" {
			passed[r.SessionID] = true
		}
	}
	return passed
}

func isDebriefEligible(sess *session.Session, passed map[string]bool) bool {
	if sess == nil {
		return false
	}
	return passed[sess.ID] || sess.Revealed
}

func resolveDebriefSession(store *session.Store, ref string, records []session.Record) (*session.Session, error) {
	passed := passedSessionIDs(records)
	if ref != "" {
		sess, err := history.ResolveSession(store, ref)
		if err != nil {
			return nil, err
		}
		if sess.IsHidden() && !passed[sess.ID] {
			return nil, fmt.Errorf("session %s is an unrevealed blind drill; pass `sev check` or run `sev reveal` first", sess.ID)
		}
		if !isDebriefEligible(sess, passed) {
			return nil, fmt.Errorf("session %s (%s) has not passed yet; pass `sev check` first", sess.ID, sess.DisplayScenario())
		}
		return sess, nil
	}

	all, err := store.List()
	if err != nil {
		return nil, err
	}
	if len(all) == 0 {
		return nil, errors.New("no sessions found; start a scenario with `sev start <scenario>` first")
	}
	for _, s := range all {
		if isDebriefEligible(s, passed) {
			return s, nil
		}
	}
	newest := all[0]
	if newest.IsHidden() {
		return nil, fmt.Errorf("session %s is an unrevealed blind drill; pass `sev check` or run `sev reveal` first", newest.ID)
	}
	return nil, fmt.Errorf("no passed or revealed session found; pass `sev check` on session %s (%s) first", newest.ID, newest.DisplayScenario())
}

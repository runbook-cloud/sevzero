package main

import (
	"errors"
	"fmt"
	"strings"

	"github.com/spf13/cobra"

	"github.com/runbook-cloud/sevzero/internal/scenario"
	"github.com/runbook-cloud/sevzero/internal/session"
)

func newRevealCmd(a *app) *cobra.Command {
	var sessionID string
	cmd := &cobra.Command{
		Use:               "reveal [session]",
		Short:             "Reveal the hidden scenario identity of a blind drill",
		GroupID:           groupLab,
		ValidArgsFunction: a.completeSessions,
		Long: `reveal unmasks the scenario ID, title, topic, level, exam tags, and full
brief for an active or latest unrevealed blind drill session, and records a
reveal event in runs.jsonl.

Postmortem further-reading links (incident attribution) remain held back until
the session passes and is viewed with sev check or sev review.`,
		Args: cobra.MaximumNArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			ref := strings.TrimSpace(sessionID)
			if ref == "" && len(args) > 0 {
				ref = strings.TrimSpace(args[0])
			} else if ref != "" && len(args) > 0 {
				return errors.New("pass either a session argument or --session, not both")
			}

			store := a.store()
			sess, err := resolveBlindSession(store, ref)
			if err != nil {
				return err
			}
			wasHidden := sess.IsHidden()
			if wasHidden {
				sess.Revealed = true
				if err := store.Save(sess); err != nil {
					return err
				}
				if err := store.Record(session.Record{
					At:         a.now().UTC(),
					Event:      "reveal",
					SessionID:  sess.ID,
					ScenarioID: sess.ScenarioID,
					Blind:      true,
				}); err != nil {
					return err
				}
			}

			spec, err := a.scenarioFor(sess)
			if err != nil {
				return err
			}
			w := a.out
			if wasHidden {
				fmt.Fprintf(w, "Revealed blind session %s:\n", sess.ID)
			} else {
				fmt.Fprintf(w, "Blind session %s (already revealed):\n", sess.ID)
			}
			fmt.Fprintf(w, "ID:    %s\n", spec.ID)
			fmt.Fprintf(w, "Title: %s\n", spec.Title)
			fmt.Fprintf(w, "Topic: %s   Level: %s   Time limit: %s\n", spec.Topic, spec.Level, spec.TimeLimit)
			if len(spec.Exams) > 0 {
				fmt.Fprintf(w, "Exams: %s\n", strings.Join(spec.Exams, ", "))
			}
			if spec.EffectiveFidelity() != scenario.FidelityNative && strings.TrimSpace(spec.FidelityNote) != "" {
				fmt.Fprintf(w, "Fidelity note: %s\n", strings.TrimSpace(spec.FidelityNote))
			}
			fmt.Fprintln(w)
			fmt.Fprintln(w, strings.TrimSpace(spec.Description))
			return nil
		},
	}
	cmd.Flags().StringVar(&sessionID, "session", "", "blind session id to reveal")
	_ = cmd.RegisterFlagCompletionFunc("session", a.completeSessions)
	return cmd
}

func resolveBlindSession(store *session.Store, ref string) (*session.Session, error) {
	if ref != "" {
		sess, err := store.Load(ref)
		if err != nil {
			return nil, err
		}
		if !sess.Blind {
			return nil, fmt.Errorf("session %s is not a blind drill", sess.ID)
		}
		return sess, nil
	}
	active, err := store.Active()
	if err != nil {
		return nil, err
	}
	var hiddenActive []*session.Session
	for _, s := range active {
		if s.IsHidden() {
			hiddenActive = append(hiddenActive, s)
		}
	}
	switch len(hiddenActive) {
	case 1:
		return hiddenActive[0], nil
	case 0:
		// Fall back to the latest hidden blind session (including stopped ones).
		all, err := store.List()
		if err != nil {
			return nil, err
		}
		for _, s := range all {
			if s.IsHidden() {
				return s, nil
			}
		}
		return nil, errors.New("no unrevealed blind session found")
	default:
		ids := make([]string, len(hiddenActive))
		for i, s := range hiddenActive {
			ids[i] = s.ID
		}
		return nil, fmt.Errorf("several active blind sessions exist; pass --session <id>: %s", strings.Join(ids, ", "))
	}
}

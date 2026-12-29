package main

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"strings"
	"time"

	"github.com/spf13/cobra"

	"github.com/runbook-cloud/sevzero/internal/exam"
	"github.com/runbook-cloud/sevzero/internal/mock"
	"github.com/runbook-cloud/sevzero/internal/runtime"
	"github.com/runbook-cloud/sevzero/internal/runtime/kind"
	"github.com/runbook-cloud/sevzero/internal/scenario"
	"github.com/runbook-cloud/sevzero/internal/session"
)

func newStartCmd(a *app) *cobra.Command {
	var (
		yes     bool
		noShell bool
		blind   bool
		domain  string
		level   string
		track   string
	)
	cmd := &cobra.Command{
		Use:               "start [scenario]",
		Short:             "Start a scenario and open a shell into it",
		GroupID:           groupLab,
		ValidArgsFunction: a.completeScenarios,
		Long: `start builds the environment, breaks it the way the scenario describes,
and drops you into a shell. The brief, the sandbox baseline and any extra
privileges the scenario requests are printed first.

Pass --blind to start a blind troubleshooting drill showing only a neutral
pager-alert symptom with the scenario ID, title, topic, and exam tags hidden
until ` + "`sev check`" + ` passes or you run ` + "`sev reveal`" + `. Without a scenario argument,
` + "`sev start --blind`" + ` picks a random unpassed scenario that defines a symptom
(optionally narrowed by --track, --domain, and --level).`,
		Args: cobra.MaximumNArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			hasFilter := domain != "" || level != "" || track != ""
			if !blind {
				if hasFilter {
					return errors.New("--track, --domain, and --level require --blind")
				}
				if len(args) == 0 {
					return errors.New("scenario argument is required (or pass --blind to pick a random blind drill)")
				}
			} else if len(args) > 0 && hasFilter {
				return errors.New("--track, --domain, and --level cannot be combined with an explicit scenario argument")
			}

			ctx, cancel := signalContext(cmd.Context())
			defer cancel()
			if blind && len(args) == 0 {
				spec, err := a.pickBlindScenario(domain, level, track)
				if err != nil {
					return err
				}
				return a.startScenarioSpec(ctx, spec, yes, noShell, true)
			}
			return a.startScenario(ctx, args[0], yes, noShell, blind)
		},
	}
	cmd.Flags().BoolVarP(&yes, "yes", "y", false, "accept the scenario's extra privileges without asking")
	cmd.Flags().BoolVar(&noShell, "no-shell", false, "set up the environment but do not open a shell")
	cmd.Flags().BoolVar(&blind, "blind", false, "hide scenario identity and show only the pager-alert symptom")
	cmd.Flags().StringVar(&track, "track", "", "filter --blind picks by track or hands-on exam/track (k8s, linux, cka, ckad, cks, ckne, lfcs, sre)")
	cmd.Flags().StringVar(&domain, "domain", "", "filter --blind picks by exam/domain or topic/domain slug (e.g. sre/networking or networking)")
	cmd.Flags().StringVar(&level, "level", "", "filter --blind picks by difficulty (beginner, intermediate, advanced)")
	return cmd
}

func (a *app) pickBlindScenario(domain, level, track string) (*scenario.Spec, error) {
	level = strings.ToLower(strings.TrimSpace(level))
	if level != "" && level != "beginner" && level != "intermediate" && level != "advanced" {
		return nil, fmt.Errorf("invalid --level %q (must be beginner, intermediate, or advanced)", level)
	}

	track = strings.ToLower(strings.TrimSpace(track))
	trackExam := ""
	if track != "" && track != scenario.TrackK8s && track != scenario.TrackLinux {
		e, ok := exam.Lookup(track)
		if !ok {
			return nil, fmt.Errorf("invalid --track %q (must be k8s, linux, cka, ckad, cks, ckne, lfcs, or sre)", track)
		}
		if e.Format == exam.FormatMultipleChoice {
			return nil, fmt.Errorf("%s is a multiple-choice exam and has no hands-on blind scenarios", e.ID)
		}
		trackExam = e.ID
	}

	domain = strings.ToLower(strings.TrimSpace(domain))
	if strings.Contains(domain, "/") {
		if _, _, err := exam.SplitRef(domain); err != nil {
			return nil, fmt.Errorf("invalid --domain %q: %w", domain, err)
		}
	}

	if err := a.requireScenariosDir(); err != nil {
		return nil, err
	}
	specs, err := scenario.Discover(a.opts.scenariosDir)
	if err != nil {
		fmt.Fprintf(a.err, "warning: some scenarios failed to load:\n%v\n", err)
	}
	records, err := a.store().Records()
	if err != nil {
		return nil, err
	}
	passed := map[string]bool{}
	for _, r := range records {
		if r.Event == "check" && r.Passed != nil && *r.Passed {
			passed[r.ScenarioID] = true
		}
	}

	var matching []*scenario.Spec
	var unpassed []*scenario.Spec
	for _, s := range specs {
		if strings.TrimSpace(s.Symptom) == "" {
			continue
		}
		if level != "" && s.Level != level {
			continue
		}
		if track != "" {
			if trackExam != "" {
				if len(s.PracticeFor(trackExam)) == 0 {
					continue
				}
			} else if s.Track != track {
				continue
			}
		}
		if domain != "" && !matchesBlindDomain(s, domain, trackExam) {
			continue
		}
		matching = append(matching, s)
		if !passed[s.ID] {
			unpassed = append(unpassed, s)
		}
	}
	if len(matching) == 0 {
		return nil, errors.New("no blind-mode scenarios match the given filters")
	}
	if len(unpassed) == 0 {
		return nil, errors.New("all matching blind-mode scenarios have already been passed")
	}
	return unpassed[a.pickIndex(len(unpassed))], nil
}

func matchesBlindDomain(s *scenario.Spec, domain, trackExam string) bool {
	if strings.Contains(domain, "/") {
		return slices.Contains(s.Exams, domain)
	}
	if s.Topic == domain {
		return true
	}
	if trackExam != "" {
		return slices.Contains(s.PracticeFor(trackExam), domain)
	}
	suffix := "/" + domain
	for _, ref := range s.Exams {
		if strings.HasSuffix(ref, suffix) {
			return true
		}
	}
	return false
}

func (a *app) startScenario(ctx context.Context, ref string, yes, noShell, blind bool) error {
	spec, err := a.findScenario(ref)
	if err != nil {
		if blind {
			return errors.New("blind scenario could not be loaded (use --scenarios to point at the right directory)")
		}
		return err
	}
	return a.startScenarioSpec(ctx, spec, yes, noShell, blind)
}

func (a *app) startScenarioSpec(ctx context.Context, spec *scenario.Spec, yes, noShell, blind bool) error {
	if blind && strings.TrimSpace(spec.Symptom) == "" {
		return fmt.Errorf("scenario %s does not define a blind-mode symptom; run it without --blind", spec.ID)
	}
	a.printBrief(spec, blind)
	if len(spec.PrivilegeList()) > 0 && !yes {
		ok, err := a.confirm("This scenario needs the extra privileges listed above. Continue?")
		if err != nil {
			return err
		}
		if !ok {
			return &exitError{code: exitCodeFail, msg: "aborted"}
		}
	}

	rt, release, err := a.runtimeFor(ctx, runtimeKeyForSpec(spec))
	if err != nil {
		return err
	}
	defer release()

	store := a.store()
	var sess *session.Session
	if blind {
		sess, err = store.CreateBlind(spec.ID, spec.Track, spec.Duration())
	} else {
		sess, err = store.Create(spec.ID, spec.Track, spec.Duration())
	}
	if err != nil {
		return err
	}
	startBegin := a.now().UTC()
	fmt.Fprintf(a.err, "Starting session %s\n", sess.ID)
	startedWarm, err := a.tryStartOnWarmCluster(ctx, rt, store, spec, sess, startBegin)
	if err != nil {
		_ = store.Stop(sess)
		if sess.IsHidden() {
			return fmt.Errorf("start %s: environment startup failed", sess.ID)
		}
		return fmt.Errorf("start %s: %w", spec.ID, err)
	}
	if !startedWarm {
		if err := rt.Start(ctx, spec, sess); err != nil {
			_ = store.Stop(sess)
			if sess.IsHidden() {
				return fmt.Errorf("start %s: environment startup failed", sess.ID)
			}
			return fmt.Errorf("start %s: %w", spec.ID, err)
		}
	}
	// Start may have run for a while (image build, kind cluster); the clock starts now.
	readyAt := a.now().UTC()
	sess.StartedAt = readyAt.Truncate(time.Second)
	if err := store.Save(sess); err != nil {
		return err
	}
	if err := store.Record(session.Record{
		At: readyAt, Event: "start", SessionID: sess.ID, ScenarioID: spec.ID,
		Blind: sess.Blind, Detail: rt.Name(),
	}); err != nil {
		return err
	}
	a.creditMockStartup(spec.ID, startBegin, readyAt)
	fmt.Fprintf(a.out, "Session %s is ready. Time limit %s.\n", sess.ID, spec.TimeLimit)
	if sess.IsHidden() {
		fmt.Fprintln(a.out, "  sev check   grade your fix        sev hint     get a nudge")
		fmt.Fprintln(a.out, "  sev shell   return to the shell   sev reveal   reveal scenario")
		fmt.Fprintln(a.out, "  sev stop    tear it down")
	} else {
		switch spec.Type {
		case scenario.TypeCTF:
			fmt.Fprintln(a.out, "  sev check --flag sev{...}   submit the flag   sev hint   get a nudge")
			fmt.Fprintln(a.out, "  sev shell   return to the shell              sev stop   tear it down")
		case scenario.TypeTask:
			fmt.Fprintln(a.out, "  sev check   grade what you built   sev hint   get a nudge")
			fmt.Fprintln(a.out, "  sev shell   return to the shell    sev stop   tear it down")
		case scenario.TypeGuided:
			fmt.Fprintln(a.out, "  sev check   check step progress   sev hint   get a nudge")
			fmt.Fprintln(a.out, "  sev shell   return to the shell   sev stop   tear it down")
			if len(spec.Steps) > 0 {
				fmt.Fprintf(a.out, "\nStep 1/%d: %s\n%s\n", len(spec.Steps), spec.Steps[0].Title, strings.TrimSpace(spec.Steps[0].Prompt))
			}
		default:
			fmt.Fprintln(a.out, "  sev check   grade your fix        sev hint   get a nudge")
			fmt.Fprintln(a.out, "  sev shell   return to the shell   sev stop   tear it down")
		}
	}
	if noShell {
		return nil
	}
	fmt.Fprintln(a.out)
	return a.runShell(ctx, rt, spec, sess)
}

// tryStartOnWarmCluster starts spec on the active warm mock sitting's shared
// cluster when applicable and compatible. It returns (true, nil) if the
// session was started on the warm cluster, (false, nil) to fall back to an
// isolated cluster/container, or (false, err) on failure.
func (a *app) tryStartOnWarmCluster(ctx context.Context, rt runtime.Runtime, store *session.Store, spec *scenario.Spec, sess *session.Session, now time.Time) (bool, error) {
	sitting, err := mock.Load(a.opts.home)
	if err != nil || sitting == nil || !sitting.Running(now) || !sitting.Warm || !sitting.Contains(spec.ID) {
		return false, nil
	}
	warmRT, ok := rt.(runtime.WarmClusterRuntime)
	if !ok {
		return false, nil
	}
	compat, reason := kind.WarmCompatible(spec)
	if !compat {
		if sess.IsHidden() {
			fmt.Fprintln(a.err, "Warm cluster skipped; starting isolated environment.")
		} else {
			fmt.Fprintf(a.err, "Warm cluster skipped for %s (%s); starting isolated environment.\n", spec.ID, reason)
		}
		return false, nil
	}
	if sitting.HasWarmCluster() {
		active, err := store.Active()
		if err != nil {
			return false, err
		}
		for _, other := range active {
			if other.ID != sess.ID && kind.SharedClusterName(other) == sitting.WarmCluster {
				return false, fmt.Errorf("warm cluster %s is currently in use by session %s (%s); stop it first with `sev stop` or use `sev mock next --stop-previous`",
					sitting.WarmCluster, other.ID, other.DisplayScenario())
			}
		}
	} else {
		clusterName, err := mock.NewWarmClusterName()
		if err != nil {
			return false, err
		}
		kubeconfig := mock.WarmKubeconfigPath(a.opts.home, clusterName)
		fmt.Fprintf(a.err, "Creating warm mock cluster %s for this sitting\n", clusterName)
		if err := warmRT.CreateWarmCluster(ctx, clusterName, kubeconfig); err != nil {
			return false, fmt.Errorf("create warm cluster %s: %w", clusterName, err)
		}
		sitting.WarmCluster = clusterName
		sitting.WarmKubeconfig = kubeconfig
		if err := mock.Save(a.opts.home, sitting); err != nil {
			_ = warmRT.DeleteWarmCluster(ctx, clusterName, kubeconfig)
			return false, err
		}
	}
	if err := warmRT.StartOnWarmCluster(ctx, spec, sess, sitting.WarmCluster, sitting.WarmKubeconfig); err != nil {
		return false, err
	}
	return true, nil
}

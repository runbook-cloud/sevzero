package history

import (
	"strings"
	"testing"
	"time"

	"github.com/runbook-cloud/sevzero/internal/scenario"
	"github.com/runbook-cloud/sevzero/internal/session"
)

func TestHistoryMasksUnrevealedBlindSessions(t *testing.T) {
	now := time.Date(2026, 6, 1, 12, 0, 0, 0, time.UTC)
	boolPtr := func(b bool) *bool { return &b }

	specs := []*scenario.Spec{
		{ID: "k8s/secret-topic/secret-slug", Exams: []string{"cka/troubleshooting", "sre/networking"}},
	}
	hiddenSess := &session.Session{
		ID:         "blind-aabbccdd",
		ScenarioID: "k8s/secret-topic/secret-slug",
		Track:      scenario.TrackK8s,
		StartedAt:  now.Add(-5 * time.Minute),
		TimeLimit:  session.Duration(15 * time.Minute),
		State:      session.StateActive,
		Blind:      true,
		Revealed:   false,
	}
	records := []session.Record{
		{
			At:          now.Add(-2 * time.Minute),
			Event:       "check",
			SessionID:   hiddenSess.ID,
			ScenarioID:  hiddenSess.ScenarioID,
			Passed:      boolPtr(false),
			Elapsed:     session.Duration(3 * time.Minute),
			WithinLimit: boolPtr(true),
			Blind:       true,
		},
	}

	// Unfiltered report masks ID and Exams and omits WeakestDomains leak.
	rep := Build(records, []*session.Session{hiddenSess}, specs, nil, Filter{})
	if len(rep.Entries) != 1 {
		t.Fatalf("entries = %d, want 1", len(rep.Entries))
	}
	if got := rep.Entries[0].ID; got != "<blind:blind-aabbccdd>" {
		t.Errorf("Entry.ID = %q, want <blind:blind-aabbccdd>", got)
	}
	if len(rep.Entries[0].Exams) != 0 {
		t.Errorf("Entry.Exams = %v, want empty while hidden", rep.Entries[0].Exams)
	}
	if len(rep.Summary.WeakestDomains) != 0 {
		t.Errorf("WeakestDomains leaked unrevealed blind attempt: %+v", rep.Summary.WeakestDomains)
	}

	// Exam filter must not match hidden blind entries.
	examRep := Build(records, []*session.Session{hiddenSess}, specs, nil, Filter{ExamID: "cka"})
	if len(examRep.Entries) != 0 {
		t.Errorf("exam filter leaked hidden blind entry: %+v", examRep.Entries)
	}

	// After reveal, the scenario ID and exam tags become visible.
	hiddenSess.Revealed = true
	records = append(records, session.Record{
		At:         now.Add(-1 * time.Minute),
		Event:      "reveal",
		SessionID:  hiddenSess.ID,
		ScenarioID: hiddenSess.ScenarioID,
		Blind:      true,
	})
	repAfter := Build(records, []*session.Session{hiddenSess}, specs, nil, Filter{})
	if len(repAfter.Entries) != 1 || repAfter.Entries[0].ID != "k8s/secret-topic/secret-slug" {
		t.Errorf("post-reveal entries = %+v", repAfter.Entries)
	}
	if len(repAfter.Entries[0].Exams) != 2 {
		t.Errorf("post-reveal exams = %v, want 2", repAfter.Entries[0].Exams)
	}
}

func TestResolveSessionAndTranscriptMaskHiddenBlind(t *testing.T) {
	store := session.NewStore(t.TempDir())
	sess, err := store.CreateBlind("k8s/secret-topic/secret-slug", scenario.TrackK8s, 15*time.Minute)
	if err != nil {
		t.Fatal(err)
	}

	if _, err := ResolveSession(store, "secret-slug"); err == nil {
		t.Error("ResolveSession matched hidden blind session by short name")
	}
	if _, err := ResolveSession(store, "k8s/secret-topic/secret-slug"); err == nil {
		t.Error("ResolveSession matched hidden blind session by full scenario ID")
	}
	if got, err := ResolveSession(store, sess.ID); err != nil || got.ID != sess.ID {
		t.Errorf("ResolveSession(%s) = (%v, %v)", sess.ID, got, err)
	}

	_, err = LoadTranscript(sess, false, 0)
	if err == nil {
		t.Fatal("expected missing transcript error")
	}
	if strings.Contains(err.Error(), "secret-slug") || strings.Contains(err.Error(), "secret-topic") {
		t.Errorf("LoadTranscript error leaked hidden scenario: %v", err)
	}
	if !strings.Contains(err.Error(), "<blind>") {
		t.Errorf("LoadTranscript error missing <blind> marker: %v", err)
	}
}

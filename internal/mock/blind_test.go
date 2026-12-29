package mock

import (
	"math/rand"
	"testing"
	"time"

	"github.com/runbook-cloud/sevzero/internal/exam"
	"github.com/runbook-cloud/sevzero/internal/scenario"
	"github.com/runbook-cloud/sevzero/internal/session"
)

func TestDrawBlindFiltersToSymptomScenarios(t *testing.T) {
	e, ok := exam.Lookup("sre")
	if !ok {
		t.Fatal("sre track missing")
	}
	candidates := []Candidate{
		{ID: "k8s/networking/with-symptom", Domains: []string{"networking"}, Limit: 15 * time.Minute, HasSymptom: true},
		{ID: "k8s/networking/no-symptom", Domains: []string{"networking"}, Limit: 15 * time.Minute, HasSymptom: false},
		{ID: "linux/disk/with-symptom", Domains: []string{"linux-troubleshooting"}, Limit: 15 * time.Minute, HasSymptom: true},
	}

	items, _ := DrawWithOptions(e, candidates, 60*time.Minute, rand.New(rand.NewSource(7)), DrawOptions{Blind: true})
	if len(items) != 2 {
		t.Fatalf("drawn %d blind items, want 2: %+v", len(items), items)
	}
	for _, it := range items {
		if it.Scenario == "k8s/networking/no-symptom" {
			t.Errorf("blind draw included scenario without symptom: %+v", it)
		}
	}

	intCands := []InterviewCandidate{
		{ID: "linux/disk/with-symptom", Track: scenario.TrackLinux, Topic: "disk", Type: scenario.TypeFix, Limit: 15 * time.Minute, HasSymptom: true},
		{ID: "linux/disk/no-symptom", Track: scenario.TrackLinux, Topic: "disk", Type: scenario.TypeFix, Limit: 15 * time.Minute, HasSymptom: false},
		{ID: "k8s/networking/with-symptom", Track: scenario.TrackK8s, Topic: "networking", Type: scenario.TypeFix, Limit: 15 * time.Minute, HasSymptom: true},
	}
	intItems := DrawInterview(intCands, 60*time.Minute, rand.New(rand.NewSource(7)), DrawOptions{Blind: true})
	if len(intItems) != 2 {
		t.Fatalf("drawn %d blind interview items, want 2: %+v", len(intItems), intItems)
	}
	for _, it := range intItems {
		if it.Scenario == "linux/disk/no-symptom" {
			t.Errorf("blind interview draw included scenario without symptom: %+v", it)
		}
	}
}

func TestSittingGradeTracksRevealEvent(t *testing.T) {
	start := time.Date(2026, 6, 1, 10, 0, 0, 0, time.UTC)
	sitting := &Sitting{
		Exam:     InterviewID,
		Started:  start,
		Deadline: start.Add(60 * time.Minute),
		Blind:    true,
		Items: []Item{
			{Scenario: "linux/disk/one", Domain: "linux/disk", Limit: session.Duration(15 * time.Minute)},
			{Scenario: "k8s/networking/two", Domain: "k8s/networking", Limit: session.Duration(15 * time.Minute)},
		},
	}
	boolPtr := func(b bool) *bool { return &b }
	records := []session.Record{
		{At: start.Add(1 * time.Minute), Event: "start", SessionID: "blind-11112222", ScenarioID: "linux/disk/one", Blind: true},
		{At: start.Add(3 * time.Minute), Event: "reveal", SessionID: "blind-11112222", ScenarioID: "linux/disk/one", Blind: true},
		{At: start.Add(4 * time.Minute), Event: "start", SessionID: "blind-33334444", ScenarioID: "k8s/networking/two", Blind: true},
		{At: start.Add(5 * time.Minute), Event: "hint", SessionID: "blind-33334444", ScenarioID: "k8s/networking/two", Blind: true},
		{At: start.Add(6 * time.Minute), Event: "check", SessionID: "blind-33334444", ScenarioID: "k8s/networking/two", Passed: boolPtr(true), Blind: true},
	}
	res := sitting.Grade(records)
	if !res.Outcomes[0].Revealed {
		t.Error("item 0 Revealed = false, want true")
	}
	if !res.Outcomes[1].Revealed || res.Outcomes[1].Passed || !res.Outcomes[1].Hinted {
		t.Errorf("item 1 (hinted pass) = %+v, want Revealed=true Hinted=true Passed=false", res.Outcomes[1])
	}
}

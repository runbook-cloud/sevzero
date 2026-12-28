package scorecard

import (
	"testing"

	"github.com/runbook-cloud/sevzero/internal/exam"
	"github.com/runbook-cloud/sevzero/internal/scenario"
	"github.com/runbook-cloud/sevzero/internal/session"
)

func TestScorecardExcludesUnrevealedBlindChecks(t *testing.T) {
	e, ok := exam.Lookup("cka")
	if !ok {
		t.Fatal("cka exam missing")
	}
	specs := []*scenario.Spec{
		{ID: "k8s/networking/secret-one", Exams: []string{"cka/troubleshooting"}},
	}

	boolPtr := func(b bool) *bool { return &b }

	// Failed blind check before reveal must leave the scenario Untried.
	failedBlind := []session.Record{
		{Event: "check", SessionID: "blind-11112222", ScenarioID: "k8s/networking/secret-one", Passed: boolPtr(false), WithinLimit: boolPtr(true), Blind: true},
	}
	card := Build(e, specs, nil, failedBlind)
	if got := itemState(t, card, "k8s/networking/secret-one"); got != Untried {
		t.Fatalf("unrevealed failed blind check state = %s, want untried", got)
	}

	// Once explicitly revealed, the failed check counts as Tried.
	afterReveal := append(append([]session.Record(nil), failedBlind...),
		session.Record{Event: "reveal", SessionID: "blind-11112222", ScenarioID: "k8s/networking/secret-one", Blind: true},
	)
	card = Build(e, specs, nil, afterReveal)
	if got := itemState(t, card, "k8s/networking/secret-one"); got != Tried {
		t.Fatalf("revealed failed blind check state = %s, want tried", got)
	}

	// Once a passing check lands on that session within the limit with no hints, it becomes Clean.
	afterPass := append(append([]session.Record(nil), failedBlind...),
		session.Record{Event: "check", SessionID: "blind-11112222", ScenarioID: "k8s/networking/secret-one", Passed: boolPtr(true), WithinLimit: boolPtr(true), Blind: true},
	)
	card = Build(e, specs, nil, afterPass)
	if got := itemState(t, card, "k8s/networking/secret-one"); got != Clean {
		t.Fatalf("passed blind check state = %s, want clean", got)
	}
}

func itemState(t *testing.T, card *Card, id string) State {
	t.Helper()
	for _, d := range card.Domains {
		for _, it := range d.Items {
			if it.ID == id {
				return it.State
			}
		}
	}
	t.Fatalf("item %q not found on scorecard", id)
	return Untried
}

package scorecard

import (
	"math"
	"testing"

	"github.com/runbook-cloud/sevzero/internal/exam"
	"github.com/runbook-cloud/sevzero/internal/quiz"
	"github.com/runbook-cloud/sevzero/internal/scenario"
	"github.com/runbook-cloud/sevzero/internal/session"
)

func yes() *bool { b := true; return &b }
func no() *bool  { b := false; return &b }

func check(sess, id string, passed, within *bool) session.Record {
	return session.Record{Event: "check", SessionID: sess, ScenarioID: id, Passed: passed, WithinLimit: within}
}

func TestScenarioStates(t *testing.T) {
	e, _ := exam.Lookup("ckne")
	specs := []*scenario.Spec{
		{ID: "k8s/dns/a", Exams: []string{"ckne/service-networking-and-dns"}},
		{ID: "k8s/dns/b", Exams: []string{"ckne/service-networking-and-dns"}},
		{ID: "k8s/dns/c", Exams: []string{"ckne/service-networking-and-dns"}},
		{ID: "k8s/dns/d", Exams: []string{"ckne/service-networking-and-dns", "cka/troubleshooting"}},
		{ID: "k8s/policy/e", Exams: []string{"ckne/network-security-and-policy"}},
		{ID: "k8s/other/f", Exams: []string{"cka/storage"}},
	}
	records := []session.Record{
		// a: failed, then passed in time without hints: clean.
		check("a-1", "k8s/dns/a", no(), yes()),
		check("a-1", "k8s/dns/a", yes(), yes()),
		// b: passed, but after a hint: tried.
		{Event: "hint", SessionID: "b-1", ScenarioID: "k8s/dns/b"},
		check("b-1", "k8s/dns/b", yes(), yes()),
		// c: passed over the limit: tried.
		check("c-1", "k8s/dns/c", yes(), no()),
		// d: hinted once, clean in a later session; a later failure does not undo it.
		{Event: "hint", SessionID: "d-1", ScenarioID: "k8s/dns/d"},
		check("d-1", "k8s/dns/d", yes(), yes()),
		check("d-2", "k8s/dns/d", yes(), yes()),
		check("d-3", "k8s/dns/d", no(), yes()),
	}
	card := Build(e, specs, nil, records)

	want := map[string]State{"k8s/dns/a": Clean, "k8s/dns/b": Tried, "k8s/dns/c": Tried, "k8s/dns/d": Clean, "k8s/policy/e": Untried}
	got := map[string]State{}
	for _, d := range card.Domains {
		for _, it := range d.Items {
			got[it.ID] = it.State
		}
	}
	if len(got) != len(want) {
		t.Fatalf("items = %v", got)
	}
	for id, st := range want {
		if got[id] != st {
			t.Errorf("%s = %s, want %s", id, got[id], st)
		}
	}
	// Two domains have material: 25 + 25. Half of the first is clean, none
	// of the second: 12.5.
	if card.DomainsWithMaterial() != 2 {
		t.Errorf("DomainsWithMaterial = %d, want 2", card.DomainsWithMaterial())
	}
	if card.Coverage() != 50 {
		t.Errorf("Coverage = %d, want 50", card.Coverage())
	}
	if r := card.Readiness(); math.Abs(r-12.5) > 1e-9 {
		t.Errorf("Readiness = %v, want 12.5", r)
	}
}

func TestLatestAnswerDecides(t *testing.T) {
	e, _ := exam.Lookup("kcna")
	bank := &quiz.Bank{Exam: "kcna"}
	for _, d := range e.Domains {
		bank.Questions = append(bank.Questions, quiz.Question{ID: "kcna-" + d.Slug, Domain: d.Slug})
	}
	var records []session.Record
	for _, d := range e.Domains {
		id := quiz.RecordID("kcna", "kcna-"+d.Slug)
		records = append(records,
			session.Record{Event: "quiz", ScenarioID: id, Passed: no()},
			session.Record{Event: "quiz", ScenarioID: id, Passed: yes()})
	}
	// An answer for another exam with the same suffix must not count.
	records = append(records, session.Record{Event: "quiz", ScenarioID: quiz.RecordID("kcsa", "kcna-kubernetes-fundamentals"), Passed: no()})
	card := Build(e, nil, bank, records)
	if card.Coverage() != 100 || math.Abs(card.Readiness()-100) > 1e-9 {
		t.Fatalf("coverage %d readiness %v, want 100 and 100", card.Coverage(), card.Readiness())
	}
	// Getting one wrong afterwards takes it away again.
	records = append(records, session.Record{Event: "quiz", ScenarioID: quiz.RecordID("kcna", "kcna-kubernetes-fundamentals"), Passed: no()})
	card = Build(e, nil, bank, records)
	if r := card.Readiness(); math.Abs(r-56) > 1e-9 {
		t.Errorf("Readiness = %v, want 56 (100 minus the 44%% domain)", r)
	}
}

func TestEmptyCard(t *testing.T) {
	e, _ := exam.Lookup("cks")
	card := Build(e, nil, nil, nil)
	if card.Coverage() != 0 || card.Readiness() != 0 || len(card.Domains) != len(e.Domains) {
		t.Errorf("card = %+v", card)
	}
}

func blindCheck(sess, id string, passed, within *bool) session.Record {
	return session.Record{Event: "check", SessionID: sess, ScenarioID: id, Passed: passed, WithinLimit: within, Blind: true}
}

func debriefRec(sess, id string, passed *bool, blind bool, detail string) session.Record {
	return session.Record{Event: "debrief", SessionID: sess, ScenarioID: id, Passed: passed, Blind: blind, Detail: detail}
}

func TestSRETrackSolidRule(t *testing.T) {
	sre, ok := exam.Lookup("sre")
	if !ok || !sre.IsTrack {
		t.Fatalf("expected sre practice track, got %+v (ok=%v)", sre, ok)
	}
	cka, _ := exam.Lookup("cka")

	specs := []*scenario.Spec{
		{ID: "k8s/net/non-blind-pass", Exams: []string{"sre/networking", "cka/troubleshooting"}},
		{ID: "k8s/net/over-limit", Exams: []string{"sre/networking"}},
		{ID: "k8s/net/hint-used", Exams: []string{"sre/networking"}},
		{ID: "k8s/net/revealed-before-pass", Exams: []string{"sre/networking"}},
		{ID: "k8s/net/no-debrief", Exams: []string{"sre/networking"}},
		{ID: "k8s/net/low-debrief", Exams: []string{"sre/networking"}},
		{ID: "k8s/net/mismatched-session-debrief", Exams: []string{"sre/networking"}},
		{ID: "k8s/net/unrevealed-blind-fail", Exams: []string{"sre/networking", "cka/troubleshooting"}},
		{ID: "k8s/net/solid-four", Exams: []string{"sre/networking", "cka/troubleshooting"}},
		{ID: "k8s/net/solid-five-sticky", Exams: []string{"sre/networking"}},
	}

	records := []session.Record{
		// 1. Non-blind clean pass + passing debrief on same SessionID -> Tried on sre (Clean on cka).
		check("s-nonblind", "k8s/net/non-blind-pass", yes(), yes()),
		debriefRec("s-nonblind", "k8s/net/non-blind-pass", yes(), false, "5/5"),

		// 2. Blind pass over time limit + passing debrief -> Tried.
		blindCheck("s-over", "k8s/net/over-limit", yes(), no()),
		debriefRec("s-over", "k8s/net/over-limit", yes(), true, "5/5"),

		// 3. Blind pass with hint before passing check + passing debrief -> Tried.
		{Event: "hint", SessionID: "s-hint", ScenarioID: "k8s/net/hint-used", Blind: true},
		blindCheck("s-hint", "k8s/net/hint-used", yes(), yes()),
		debriefRec("s-hint", "k8s/net/hint-used", yes(), true, "5/5"),

		// 4. Blind pass with reveal before passing check + passing debrief -> Tried.
		{Event: "reveal", SessionID: "s-reveal", ScenarioID: "k8s/net/revealed-before-pass", Blind: true},
		blindCheck("s-reveal", "k8s/net/revealed-before-pass", yes(), yes()),
		debriefRec("s-reveal", "k8s/net/revealed-before-pass", yes(), true, "5/5"),

		// 5. Blind clean pass without debrief -> Tried.
		blindCheck("s-nodebrief", "k8s/net/no-debrief", yes(), yes()),

		// 6. Blind clean pass + debrief < 4/5 -> Tried.
		blindCheck("s-low", "k8s/net/low-debrief", yes(), yes()),
		debriefRec("s-low", "k8s/net/low-debrief", no(), true, "3/5"),

		// 7. Blind clean pass on one SessionID + passing debrief on a DIFFERENT SessionID -> Tried.
		blindCheck("s-mismatch-1", "k8s/net/mismatched-session-debrief", yes(), yes()),
		debriefRec("s-mismatch-2", "k8s/net/mismatched-session-debrief", yes(), true, "5/5"),

		// 8. Unrevealed blind failed check -> remains Untried (no blind leak).
		blindCheck("s-hidden-fail", "k8s/net/unrevealed-blind-fail", no(), yes()),

		// 9. Failed blind check, then clean blind pass + 4/5 debrief on SAME SessionID -> Clean (solid).
		blindCheck("s-solid-4", "k8s/net/solid-four", no(), yes()),
		blindCheck("s-solid-4", "k8s/net/solid-four", yes(), yes()),
		debriefRec("s-solid-4", "k8s/net/solid-four", yes(), true, "4/5"),

		// 10. Clean blind pass + 5/5 debrief, plus later hint and later failed session -> stays Clean (solid).
		blindCheck("s-solid-5", "k8s/net/solid-five-sticky", yes(), yes()),
		{Event: "hint", SessionID: "s-solid-5", ScenarioID: "k8s/net/solid-five-sticky", Blind: true},
		debriefRec("s-solid-5", "k8s/net/solid-five-sticky", yes(), true, "5/5"),
		blindCheck("s-solid-5-later", "k8s/net/solid-five-sticky", no(), yes()),
	}

	sreCard := Build(sre, specs, nil, records)
	wantSRE := map[string]State{
		"k8s/net/non-blind-pass":             Tried,
		"k8s/net/over-limit":                 Tried,
		"k8s/net/hint-used":                  Tried,
		"k8s/net/revealed-before-pass":       Tried,
		"k8s/net/no-debrief":                 Tried,
		"k8s/net/low-debrief":                Tried,
		"k8s/net/mismatched-session-debrief": Tried,
		"k8s/net/unrevealed-blind-fail":      Untried,
		"k8s/net/solid-four":                 Clean,
		"k8s/net/solid-five-sticky":          Clean,
	}
	gotSRE := map[string]State{}
	for _, d := range sreCard.Domains {
		for _, it := range d.Items {
			gotSRE[it.ID] = it.State
		}
	}
	for id, want := range wantSRE {
		if gotSRE[id] != want {
			t.Errorf("sre %s = %s, want %s", id, gotSRE[id], want)
		}
	}
	// Networking domain weight is 15%, 2 of 10 items are solid -> 3.0%.
	if r := sreCard.Readiness(); math.Abs(r-3.0) > 1e-9 {
		t.Errorf("sre Readiness = %v, want 3.0", r)
	}

	// Certification exam (!IsTrack) keeps standard clean semantics unchanged.
	ckaCard := Build(cka, specs, nil, records)
	gotCKA := map[string]State{}
	for _, d := range ckaCard.Domains {
		for _, it := range d.Items {
			gotCKA[it.ID] = it.State
		}
	}
	if gotCKA["k8s/net/non-blind-pass"] != Clean {
		t.Errorf("cka non-blind-pass = %s, want clean", gotCKA["k8s/net/non-blind-pass"])
	}
	if gotCKA["k8s/net/solid-four"] != Clean {
		t.Errorf("cka solid-four = %s, want clean", gotCKA["k8s/net/solid-four"])
	}
	if gotCKA["k8s/net/unrevealed-blind-fail"] != Untried {
		t.Errorf("cka unrevealed-blind-fail = %s, want untried", gotCKA["k8s/net/unrevealed-blind-fail"])
	}
}

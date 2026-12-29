package runtime

import (
	"strings"
	"testing"

	"github.com/runbook-cloud/sevzero/internal/scenario"
	"github.com/runbook-cloud/sevzero/internal/session"
)

func TestBaseEnvBlindOmission(t *testing.T) {
	fixSpec := &scenario.Spec{ID: "linux/secret-topic/secret-slug", Type: scenario.TypeFix}
	ctfSpec := &scenario.Spec{ID: "linux/secret-topic/secret-ctf", Type: scenario.TypeCTF}
	blindSess := &session.Session{ID: "blind-1234abcd", ScenarioID: fixSpec.ID, Nonce: "nonce123", Blind: true}
	normalSess := &session.Session{ID: "secret-slug-1234abcd", ScenarioID: fixSpec.ID, Nonce: "nonce123"}

	env := BaseEnv(fixSpec, blindSess)
	for _, kv := range env {
		if strings.HasPrefix(kv, "SEV_SCENARIO_ID=") || strings.Contains(kv, "secret") {
			t.Errorf("non-CTF blind BaseEnv leaked scenario: %q", kv)
		}
	}
	joined := strings.Join(env, "\n")
	if !strings.Contains(joined, "SEV_SESSION_ID=blind-1234abcd") || !strings.Contains(joined, "SEV_NONCE=nonce123") {
		t.Errorf("blind BaseEnv missing session/nonce: %v", env)
	}

	// CTF blind scripts still need SEV_SCENARIO_ID to derive their flag.
	ctfEnv := strings.Join(BaseEnv(ctfSpec, blindSess), "\n")
	if !strings.Contains(ctfEnv, "SEV_SCENARIO_ID="+ctfSpec.ID) {
		t.Errorf("CTF BaseEnv missing SEV_SCENARIO_ID: %s", ctfEnv)
	}

	// Non-blind fix sessions retain SEV_SCENARIO_ID.
	normalEnv := strings.Join(BaseEnv(fixSpec, normalSess), "\n")
	if !strings.Contains(normalEnv, "SEV_SCENARIO_ID="+fixSpec.ID) {
		t.Errorf("non-blind BaseEnv missing SEV_SCENARIO_ID: %s", normalEnv)
	}
}

func TestCheckEnvBlindErrorMasking(t *testing.T) {
	spec := &scenario.Spec{ID: "k8s/secret-topic/secret-slug", Type: scenario.TypeFix}
	blindSess := &session.Session{ID: "blind-1234abcd", ScenarioID: spec.ID, Nonce: "nonce123", Blind: true}

	_, err := CheckEnv(spec, blindSess, CheckOptions{Flag: "sev{0123456789abcdef}"})
	if err == nil {
		t.Fatal("expected error when submitting --flag to fix scenario")
	}
	for _, forbidden := range []string{spec.ID, "secret-slug", "secret-topic"} {
		if strings.Contains(err.Error(), forbidden) {
			t.Errorf("CheckEnv blind error leaked %q: %v", forbidden, err)
		}
	}
}

package session

import (
	"strings"
	"testing"
	"time"
)

func TestCreateBlindAndMasking(t *testing.T) {
	st := NewStore(t.TempDir())
	sess, err := st.CreateBlind("linux/secret-topic/secret-slug", "linux", 20*time.Minute)
	if err != nil {
		t.Fatalf("CreateBlind: %v", err)
	}
	if !strings.HasPrefix(sess.ID, "blind-") || len(sess.ID) != len("blind-")+8 {
		t.Errorf("blind session ID = %q, want blind-<8hex>", sess.ID)
	}
	if strings.Contains(sess.ID, "secret") || strings.Contains(sess.Dir, "secret") {
		t.Errorf("blind session ID/Dir leaked scenario identity: id=%q dir=%q", sess.ID, sess.Dir)
	}
	if !sess.Blind || sess.Revealed || !sess.IsHidden() {
		t.Errorf("blind flags = (Blind:%v Revealed:%v IsHidden:%v), want (true, false, true)", sess.Blind, sess.Revealed, sess.IsHidden())
	}
	if got := sess.DisplayScenario(); got != "<blind>" {
		t.Errorf("DisplayScenario() = %q, want <blind>", got)
	}

	// Probing by scenario ID or short name must not match a hidden blind session.
	if _, err := st.Resolve("", "linux/secret-topic/secret-slug"); err == nil {
		t.Error("Resolve matched hidden blind session by full scenario ID")
	}
	if _, err := st.Resolve("", "secret-slug"); err == nil {
		t.Error("Resolve matched hidden blind session by short name")
	}
	// Empty ref and exact blind session ID still resolve cleanly.
	if got, err := st.Resolve("", ""); err != nil || got.ID != sess.ID {
		t.Errorf("Resolve(\"\", \"\") = (%v, %v), want %s", got, err, sess.ID)
	}
	if got, err := st.Resolve("", sess.ID); err != nil || got.ID != sess.ID {
		t.Errorf("Resolve(\"\", %s) = (%v, %v)", sess.ID, got, err)
	}

	// Ambiguity error with a second active session must mask the hidden blind session.
	other, err := st.Create("k8s/workloads/normal-one", "k8s", 15*time.Minute)
	if err != nil {
		t.Fatal(err)
	}
	_, err = st.Resolve("", "")
	if err == nil {
		t.Fatal("expected ambiguity error with two active sessions")
	}
	if strings.Contains(err.Error(), "secret-slug") || strings.Contains(err.Error(), "secret-topic") {
		t.Errorf("Resolve ambiguity error leaked hidden scenario: %v", err)
	}
	if !strings.Contains(err.Error(), sess.ID+" (<blind>)") || !strings.Contains(err.Error(), other.ID+" (k8s/workloads/normal-one)") {
		t.Errorf("Resolve ambiguity error = %q", err.Error())
	}

	// After reveal, identity is visible again and persists across Load.
	sess.Revealed = true
	if err := st.Save(sess); err != nil {
		t.Fatal(err)
	}
	reloaded, err := st.Load(sess.ID)
	if err != nil {
		t.Fatal(err)
	}
	if reloaded.IsHidden() || reloaded.DisplayScenario() != "linux/secret-topic/secret-slug" {
		t.Errorf("reloaded revealed session = %+v", reloaded)
	}
}

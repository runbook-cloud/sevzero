package scenario

import (
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
)

var curlEchoZeroRe = regexp.MustCompile(`http_code.*\|\|\s*echo\s+000`)

// TestChecksYAMLStaticAntiCheat enforces deterministic anti-cheat invariants
// across every scenarios/**/checks.yaml file so common red-team escape patterns
// are caught locally in milliseconds before a PR is pushed.
func TestChecksYAMLStaticAntiCheat(t *testing.T) {
	root := filepath.Join("..", "..", "scenarios")
	if _, err := os.Stat(root); err != nil {
		t.Skip("scenarios directory not in reach")
	}

	// Legacy checks.yaml files that predate this static gate. Do not add new
	// entries; remove an entry as soon as its checks.yaml is hardened.
	legacyCmdlineOnly := map[string]bool{
		"linux/config/invisible-character": true,
		"linux/dns/name-not-found":         true,
	}
	legacySecWithoutInitVol := map[string]bool{
		"k8s/networking/dns-retry-storm":         true,
		"k8s/networking/no-endpoints":            true,
		"k8s/resources/over-quota":               true,
		"k8s/security/fix-restricted-pod":        true,
		"k8s/workloads/diagnose-crash-logs":      true,
		"k8s/workloads/fix-container-entrypoint": true,
	}

	matches, err := filepath.Glob(filepath.Join(root, "*", "*", "*", FileChecks))
	if err != nil {
		t.Fatalf("glob checks.yaml: %v", err)
	}
	if len(matches) == 0 {
		t.Fatal("expected at least one checks.yaml under scenarios/")
	}

	for _, p := range matches {
		rel, err := filepath.Rel(root, filepath.Dir(p))
		if err != nil {
			t.Fatal(err)
		}
		id := filepath.ToSlash(rel)
		raw, err := os.ReadFile(p)
		if err != nil {
			t.Fatalf("read %s: %v", p, err)
		}
		text := string(raw)

		if curlEchoZeroRe.MatchString(text) {
			t.Errorf("%s: checks.yaml uses curl -w '%%{http_code}' with '|| echo 000' (produces '000000' on timeout); use '|| true' instead", id)
		}

		if strings.Contains(text, "cmdline") && !strings.Contains(text, "/exe") && !strings.Contains(text, "/fd") {
			if !legacyCmdlineOnly[id] {
				t.Errorf("%s: checks.yaml trusts /proc/*/cmdline without verifying /proc/*/exe or /proc/*/fd (spoofable via exec -a)", id)
			}
		}

		if strings.HasPrefix(id, "k8s/") && strings.Contains(text, "securityContext") &&
			(!strings.Contains(text, "initContainers") || !strings.Contains(text, "volumes")) {
			if !legacySecWithoutInitVol[id] {
				t.Errorf("%s: checks.yaml inspects securityContext without asserting initContainers and volumes (privileged initContainer / hostPath escape)", id)
			}
		}
	}
}

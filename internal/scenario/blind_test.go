package scenario

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"unicode"
)

func TestSymptomValidation(t *testing.T) {
	baseSpec := func(symptomLine string) *Spec {
		dir := filepath.Join(t.TempDir(), "linux", "disk", "test-symptom")
		if err := os.MkdirAll(dir, 0o755); err != nil {
			t.Fatal(err)
		}
		yaml := "spec_version: 1\n" +
			"id: linux/disk/test-symptom\n" +
			"title: Test symptom validation\n" +
			"description: A valid scenario description long enough to pass validation checks.\n" +
			symptomLine +
			"track: linux\n" +
			"topic: disk\n" +
			"level: intermediate\n" +
			"time_limit: 15m\n" +
			"type: fix\n" +
			"hints:\n  - Check logs.\n"
		for name, content := range map[string]string{
			FileSpec:     yaml,
			FileSetup:    "#!/bin/bash\necho ok\n",
			FileCheck:    "#!/bin/bash\necho ok\n",
			FileSolution: "#!/bin/bash\necho ok\n",
			FileDocker:   "FROM scratch\n",
		} {
			if err := os.WriteFile(filepath.Join(dir, name), []byte(content), 0o755); err != nil {
				t.Fatal(err)
			}
		}
		spec, err := Load(dir)
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		return spec
	}

	t.Run("optional when omitted", func(t *testing.T) {
		spec := baseSpec("")
		if spec.Symptom != "" {
			t.Errorf("Symptom = %q, want empty", spec.Symptom)
		}
	})

	t.Run("explicit empty string allowed to match schema", func(t *testing.T) {
		spec := baseSpec("symptom: \"\"\n")
		if spec.Symptom != "" {
			t.Errorf("Symptom = %q, want empty", spec.Symptom)
		}
	})

	t.Run("valid pager-alert symptom", func(t *testing.T) {
		spec := baseSpec("symptom: \"Pager alert: storage requests are failing across namespace ledger.\"\n")
		if !strings.Contains(spec.Symptom, "Pager alert:") {
			t.Errorf("Symptom = %q", spec.Symptom)
		}
	})

	badCases := []struct {
		name    string
		line    string
		wantErr string
	}{
		{
			name:    "too short",
			line:    "symptom: \"Too short alert.\"\n",
			wantErr: "symptom must be 20-600 characters",
		},
		{
			name:    "too long",
			line:    "symptom: \"" + strings.Repeat("a", 601) + "\"\n",
			wantErr: "symptom must be 20-600 characters",
		},
		{
			name:    "contains newline control char",
			line:    "symptom: |\n  First line of an alert.\n  Second line of an alert.\n",
			wantErr: "symptom must not contain control characters",
		},
		{
			name:    "contains unicode line separator",
			line:    "symptom: \"First line of an alert.\\u2028Second line of an alert.\"\n",
			wantErr: "symptom must not contain control characters",
		},
		{
			name:    "contains unicode paragraph separator",
			line:    "symptom: \"First paragraph is here.\\u2029Second paragraph is here.\"\n",
			wantErr: "symptom must not contain control characters",
		},
		{
			name:    "leading whitespace",
			line:    "symptom: \"  Pager alert with leading spaces in text.\"\n",
			wantErr: "symptom must not have leading or trailing whitespace",
		},
	}

	for _, tc := range badCases {
		t.Run(tc.name, func(t *testing.T) {
			dir := filepath.Join(t.TempDir(), "linux", "disk", "bad-symptom")
			if err := os.MkdirAll(dir, 0o755); err != nil {
				t.Fatal(err)
			}
			yaml := "spec_version: 1\n" +
				"id: linux/disk/bad-symptom\n" +
				"title: Bad symptom case\n" +
				"description: A valid scenario description long enough to pass validation checks.\n" +
				tc.line +
				"track: linux\n" +
				"topic: disk\n" +
				"level: intermediate\n" +
				"time_limit: 15m\n" +
				"type: fix\n" +
				"hints:\n  - Check logs.\n"
			for name, content := range map[string]string{
				FileSpec:     yaml,
				FileSetup:    "#!/bin/bash\necho ok\n",
				FileCheck:    "#!/bin/bash\necho ok\n",
				FileSolution: "#!/bin/bash\necho ok\n",
				FileDocker:   "FROM scratch\n",
			} {
				if err := os.WriteFile(filepath.Join(dir, name), []byte(content), 0o755); err != nil {
					t.Fatal(err)
				}
			}
			_, err := Load(dir)
			if err == nil || !strings.Contains(err.Error(), tc.wantErr) {
				t.Fatalf("Load() error = %v, want substring %q", err, tc.wantErr)
			}
		})
	}
}

func TestIsBlindReplay(t *testing.T) {
	tests := []struct {
		id   string
		want bool
	}{
		{"k8s/networking/replay-01", true},
		{"linux/disk/replay-outage", true},
		{"replay-05", true},
		{"k8s/networking/dns-retry-storm", false},
		{"k8s/networking/my-replay-01", false},
		{"", false},
	}
	for _, tc := range tests {
		if got := IsBlindReplayID(tc.id); got != tc.want {
			t.Errorf("IsBlindReplayID(%q) = %v, want %v", tc.id, got, tc.want)
		}
		spec := &Spec{ID: tc.id}
		if got := spec.IsBlindReplay(); got != tc.want {
			t.Errorf("Spec{%q}.IsBlindReplay() = %v, want %v", tc.id, got, tc.want)
		}
	}
	var nilSpec *Spec
	if nilSpec.IsBlindReplay() {
		t.Error("nil Spec.IsBlindReplay() = true, want false")
	}
}

// symptomStopWords lists common English function words excluded from the
// telling-word blind leak check so domain/technical words from scenario IDs
// and titles remain strictly blocked.
var symptomStopWords = map[string]bool{
	"a": true, "an": true, "the": true, "and": true, "or": true, "but": true,
	"in": true, "on": true, "at": true, "to": true, "for": true, "of": true,
	"with": true, "by": true, "from": true, "as": true, "is": true, "are": true,
	"was": true, "were": true, "be": true, "been": true, "that": true, "this": true,
	"it": true, "its": true, "not": true, "no": true, "could": true, "would": true,
	"should": true, "can": true, "will": true, "has": true, "have": true, "had": true,
	"do": true, "does": true, "did": true, "into": true, "under": true, "over": true,
	"up": true, "down": true, "out": true, "off": true, "all": true, "any": true,
	"too": true, "than": true, "then": true, "so": true, "if": true, "when": true,
	"while": true, "after": true, "before": true,
}

func wordTokens(s string) []string {
	raw := strings.FieldsFunc(strings.ToLower(s), func(r rune) bool {
		return !unicode.IsLetter(r) && !unicode.IsDigit(r)
	})
	return raw
}

// stemWord folds common English inflectional suffixes so singular/plural and
// basic verb variants (e.g. routes/route, files/file, oomkills/oomkill,
// flushes/flush, dropped/drop, scaling/scale) normalize to matching stems.
func stemWord(w string) string {
	base := w
	doubledSuffix := false
	switch {
	case len(w) >= 6 && strings.HasSuffix(w, "ing"):
		base = strings.TrimSuffix(w, "ing")
		doubledSuffix = true
	case len(w) >= 5 && strings.HasSuffix(w, "es"):
		base = strings.TrimSuffix(w, "es")
	case len(w) >= 5 && strings.HasSuffix(w, "ed"):
		base = strings.TrimSuffix(w, "ed")
		doubledSuffix = true
	case len(w) >= 4 && strings.HasSuffix(w, "s") && !strings.HasSuffix(w, "ss"):
		base = strings.TrimSuffix(w, "s")
	}
	if doubledSuffix && len(base) >= 4 {
		last := base[len(base)-1]
		if last == base[len(base)-2] && last != 'l' && last != 's' && last != 'z' {
			base = base[:len(base)-1]
		}
	}
	if len(base) >= 4 && strings.HasSuffix(base, "e") && !strings.HasSuffix(base, "ee") {
		base = base[:len(base)-1]
	}
	return base
}

func TestStemWordInflections(t *testing.T) {
	pairs := [][2]string{
		{"route", "routes"},
		{"file", "files"},
		{"drop", "dropped"},
		{"scale", "scaling"},
		{"oomkill", "oomkills"},
		{"flush", "flushes"},
	}
	for _, p := range pairs {
		a, b := stemWord(p[0]), stemWord(p[1])
		if a != b {
			t.Errorf("stemWord(%q) = %q, stemWord(%q) = %q, want equal stems", p[0], a, p[1], b)
		}
	}
}

func tellingWordsForSpec(s *Spec) map[string]string {
	out := map[string]string{}
	add := func(src string) {
		for _, tok := range wordTokens(src) {
			if len(tok) < 2 || symptomStopWords[tok] {
				continue
			}
			out[tok] = tok
			if stem := stemWord(tok); len(stem) >= 3 && !symptomStopWords[stem] {
				out[stem] = tok
			}
		}
	}
	add(s.ID)
	add(s.Title)
	return out
}

// TestRepositorySymptomsAvoidTellingWords verifies that every repository
// scenario with a blind-mode symptom omits its ID, short name, title, and any
// telling words (or simple inflections) from its ID or title.
func TestRepositorySymptomsAvoidTellingWords(t *testing.T) {
	specs, err := Discover(filepath.Join("..", "..", "scenarios"))
	if err != nil {
		t.Fatalf("Discover repository scenarios: %v", err)
	}
	count := 0
	for _, s := range specs {
		if strings.TrimSpace(s.Symptom) == "" {
			continue
		}
		count++
		lowSymptom := strings.ToLower(s.Symptom)
		for _, literal := range []string{s.ID, s.Name(), s.Title} {
			if strings.Contains(lowSymptom, strings.ToLower(literal)) {
				t.Errorf("%s: symptom contains literal %q", s.ID, literal)
			}
		}
		blocked := tellingWordsForSpec(s)
		for _, tok := range wordTokens(s.Symptom) {
			if orig, hit := blocked[tok]; hit {
				t.Errorf("%s: symptom reuses telling word %q (from %q)", s.ID, tok, orig)
			}
			if stem := stemWord(tok); len(stem) >= 3 {
				if orig, hit := blocked[stem]; hit {
					t.Errorf("%s: symptom word %q shares stem with telling word %q", s.ID, tok, orig)
				}
			}
		}
	}
	if count < 20 {
		t.Fatalf("found %d repository scenarios with symptom, want at least 20", count)
	}
}

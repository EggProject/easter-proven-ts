package diag

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/ts-contracts/plugin/config"
	"github.com/ts-contracts/plugin/internal/testenv"
)

// TestUnprovenCarriesEveryField verifies a CP200 message names the location,
// function, obligation, condition, hypotheses, reason and suggestion.
func TestUnprovenCarriesEveryField(t *testing.T) {
	msg := UnprovenReport{
		Location: "src/a.ts:4", Function: "applyDiscount", Obligation: "return value",
		Condition: "NonNegative (n >= 0)", Hypotheses: []string{"total: NonNegative (n >= 0)", "discount: NonNegative (n >= 0)"},
		Reason: "z3 answered unknown: resource limit (rlimit) exhausted", Suggestion: "raise the \"rlimit\" option",
	}.Format()
	for _, want := range []string{"[CP200]", "at:          src/a.ts:4", "function:    applyDiscount", "obligation:  return value",
		"condition:   NonNegative (n >= 0)", "hypotheses:  total: NonNegative (n >= 0); discount: NonNegative (n >= 0)",
		"reason:      z3 answered unknown", "suggestion:  raise"} {
		if !strings.Contains(msg, want) {
			t.Errorf("missing %q in\n%s", want, msg)
		}
	}
	noSuggestion := UnprovenReport{Reason: "x"}.Format()
	if strings.Contains(noSuggestion, "suggestion:") || !strings.Contains(noSuggestion, "hypotheses:  (none)") {
		t.Errorf("unexpected rendering:\n%s", noSuggestion)
	}
}

// TestDisprovedCarriesCounterexample verifies the CP100 rendering.
func TestDisprovedCarriesCounterexample(t *testing.T) {
	msg := DisprovedReport{Location: "src/a.ts:4", Function: "f", Obligation: "return value", Condition: "NonNegative (n >= 0)",
		Counterexample: "total = 0, discount = 1 => returns -1"}.Format()
	if !strings.HasPrefix(msg, "[CP100] ") || !strings.Contains(msg, "counterexample:  total = 0, discount = 1 => returns -1") {
		t.Fatalf("got\n%s", msg)
	}
	if Disproved.String() != "CP100" || MissingParamType.String() != "CP001" {
		t.Fatal("code spelling")
	}
}

// TestReadmeDocumentsEveryCodeAndOption fails when a diagnostic code the
// plugin emits or an option it reads is missing from README.md.
func TestReadmeDocumentsEveryCodeAndOption(t *testing.T) {
	data, err := os.ReadFile(filepath.Join(testenv.RepoRoot(), "README.md"))
	if err != nil {
		t.Fatal(err)
	}
	readme := string(data)
	for _, info := range All {
		if !strings.Contains(readme, "`"+info.Code.String()+"`") {
			t.Errorf("README.md does not document %s (%s)", info.Code, info.Summary)
		}
	}
	for _, k := range config.Keys {
		if !strings.Contains(readme, "`"+k.Name+"`") {
			t.Errorf("README.md does not document the option %q", k.Name)
		}
	}
	if strings.ContainsRune(readme, '\u2014') {
		t.Error("README.md contains an em dash")
	}
}

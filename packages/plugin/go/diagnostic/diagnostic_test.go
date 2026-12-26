package diagnostic_test

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/samchon/ttsc/packages/ttsc/driver"

	"github.com/EggProject/easter-proven-ts/packages/plugin/go/configuration"
	"github.com/EggProject/easter-proven-ts/packages/plugin/go/diagnostic"
	"github.com/EggProject/easter-proven-ts/packages/plugin/go/internal/testenvironment"
)

// TestUnprovenCarriesEveryField verifies a CP200 message names the location,
// function, obligation, condition, hypotheses, reason and suggestion.
func TestUnprovenCarriesEveryField(test *testing.T) {
	test.Parallel()

	report := diagnostic.UnprovenReport{
		Location:   "src/a.ts:4",
		Function:   "applyDiscount",
		Obligation: "return value",
		Condition:  "PositiveOrZeroNumber (value >= 0)",
		Hypotheses: []string{"total: PositiveOrZeroNumber (value >= 0)", "discount: PositiveOrZeroNumber (value >= 0)"},
		Reason:     "z3 answered unknown: resource limit (rlimit) exhausted",
		Suggestion: "split the function",
		Candidate:  "",
	}

	message := report.Format()
	for _, want := range []string{
		"[CP200]", "at:          src/a.ts:4", "function:    applyDiscount", "obligation:  return value",
		"condition:   PositiveOrZeroNumber (value >= 0)",
		"hypotheses:  total: PositiveOrZeroNumber (value >= 0); discount: PositiveOrZeroNumber (value >= 0)",
		"reason:      z3 answered unknown", "suggestion:  split the function",
	} {
		if !strings.Contains(message, want) {
			test.Errorf("missing %q in\n%s", want, message)
		}
	}

	withoutSuggestion := diagnostic.UnprovenReport{
		Location:   "",
		Function:   "",
		Obligation: "",
		Condition:  "",
		Hypotheses: nil,
		Reason:     "unknown",
		Suggestion: "",
		Candidate:  "",
	}

	noSuggestion := withoutSuggestion.Format()
	if strings.Contains(noSuggestion, "suggestion:") || !strings.Contains(noSuggestion, "hypotheses:  (none)") {
		test.Errorf("unexpected rendering:\n%s", noSuggestion)
	}
}

// TestDisprovedCarriesCounterexample verifies the CP100 rendering.
func TestDisprovedCarriesCounterexample(test *testing.T) {
	test.Parallel()

	report := diagnostic.DisprovedReport{
		Location:       "src/a.ts:4",
		Function:       "applyDiscount",
		Obligation:     "return value",
		Condition:      "PositiveOrZeroNumber (value >= 0)",
		Counterexample: "total = 0, discount = 1 => returns -1",
		Hypotheses:     nil,
	}

	message := report.Format()
	if !strings.HasPrefix(message, "[CP100] ") ||
		!strings.Contains(message, "counterexample:  total = 0, discount = 1 => returns -1") {
		test.Fatalf("got\n%s", message)
	}

	if diagnostic.Disproved.String() != "CP100" || diagnostic.MissingParameterType.String() != "CP001" {
		test.Fatal("code spelling")
	}
}

// TestUnsettledStatesThePlace verifies the CP201 rendering.
func TestUnsettledStatesThePlace(test *testing.T) {
	test.Parallel()

	report := diagnostic.UnsettledReport{
		Location: "src/b.ts:7",
		Function: "render",
		Place:    "yield",
		Promise:  "the awaited Promise",
		Awaited:  "lookupPrice(price)",
	}

	want := "[CP201] Not proven that render goes on after this yield.\n" +
		"  at:        src/b.ts:7\n" +
		"  function:  render\n" +
		"  reason:    the proof that the program goes on stops at this yield, because it is not proven that " +
		"the awaited Promise settles; the build does not fail for this\n" +
		"  awaited:   lookupPrice(price)"
	if message := report.Format(); message != want {
		test.Errorf("got\n%s\nwant\n%s", message, want)
	}
}

// TestOnlyAnUnsettledPromiseIsAWarning verifies that every code fails the
// build, except the one for a Promise that may never settle.
func TestOnlyAnUnsettledPromiseIsAWarning(test *testing.T) {
	test.Parallel()

	for _, information := range diagnostic.All() {
		want := driver.SeverityError
		if information.Code == diagnostic.UnsettledPromise {
			want = driver.SeverityWarning
		}

		if severity := information.Code.Severity(); severity != want {
			test.Errorf("%s: got severity %d, want %d", information.Code, severity, want)
		}
	}
}

// TestReadmeDocumentsEveryCodeAndOption fails when a diagnostic code the
// plugin emits or an option it reads is missing from README.md.
func TestReadmeDocumentsEveryCodeAndOption(test *testing.T) {
	test.Parallel()

	data, testError := os.ReadFile(filepath.Join(testenvironment.RepositoryRoot(), "README.md"))
	if testError != nil {
		test.Fatal(testError)
	}

	readme := string(data)
	for _, missing := range undocumented(readme) {
		test.Errorf("README.md does not document %s", missing)
	}

	if strings.ContainsRune(readme, '\u2014') {
		test.Error("README.md contains an em dash")
	}
}

// codeSpan renders text as a Markdown code span, the way README.md names
// diagnostic codes and options.
func codeSpan(text string) string { return "`" + text + "`" }

// undocumented lists the diagnostic codes and options that README.md does not
// name.
func undocumented(readme string) []string {
	var missing []string

	for _, information := range diagnostic.All() {
		if !strings.Contains(readme, codeSpan(information.Code.String())) {
			missing = append(missing, fmt.Sprintf("%s (%s)", information.Code, information.Summary))
		}
	}

	for _, key := range configuration.Keys() {
		if !strings.Contains(readme, codeSpan(key.Name)) {
			missing = append(missing, fmt.Sprintf("the option %q", key.Name))
		}
	}

	return missing
}

package analyze_test

import (
	"encoding/json"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/EggProject/easter-proven-ts/packages/plugin/go/internal/testenvironment"
	"github.com/EggProject/easter-proven-ts/packages/plugin/go/settings"
)

// libraryRuns are pairs of code of a project and a form of the language or of
// the standard library that runs it (tests/library-runs/programs.json).
type libraryRuns struct {
	// Sources are the lines of a function make whose result runs spoil() under
	// one of the names the language or the library uses.
	Sources map[string][]string `json:"sources"`
	// Forms use the value loud.
	Forms map[string]string `json:"forms"`
	// Runs are the forms that run the code of a source. Each pair was run with
	// Node.js: it sets shared.price to 0, so that use returns -5.
	Runs map[string][]string `json:"runs"`
}

// programOf is the program of a pair.
func (pairs *libraryRuns) programOf(source, form string) string {
	return `export function control(): PositiveOrZeroNumber { return -1; }
interface Box { price: number }
const shared: Box = { price: 5 };
function spoil(): void { shared.price = 0; }
let turns: number = 0;
` + strings.Join(pairs.Sources[source], "\n") + `
type Loudly = ReturnType<typeof make>;
function run(loud: Loudly): void { ` + pairs.Forms[form] + ` }
function wrong(product: Box, loud: Loudly): PositiveOrZeroNumber {
  if (product.price !== 5) { return 0; }
  run(loud);
  return product.price - 5;
}
export function use(): PositiveOrZeroNumber { return wrong(shared, make()); }
`
}

// TestCodeTheLibraryRunsEndsTheFacts verifies that a function of the project
// that the language or the standard library runs for a value ends what is known
// about other objects, for every name such a function can have and for every
// form that can run one.
func TestCodeTheLibraryRunsEndsTheFacts(test *testing.T) {
	test.Parallel()

	pairs := writtenRuns(test)
	for source, forms := range pairs.Runs {
		for _, form := range forms {
			test.Run(source+" "+form, func(test *testing.T) {
				test.Parallel()
				expectFactEnds(test, pairs.programOf(source, form))
			})
		}
	}
}

func writtenRuns(test *testing.T) *libraryRuns {
	test.Helper()

	written, readError := os.ReadFile(filepath.Join(
		testenvironment.RepositoryRoot(), "tests", "library-runs", "programs.json"))
	if readError != nil {
		test.Fatal(readError)
	}

	var pairs libraryRuns

	parseError := json.Unmarshal(written, &pairs)
	if parseError != nil {
		test.Fatal(parseError)
	}

	if len(pairs.Runs) == settings.EmptyLength {
		test.Fatal("no programs")
	}

	return &pairs
}

func expectFactEnds(test *testing.T, program string) {
	test.Helper()

	reported := analyzeSource(test, program)

	for _, function := range []string{"control", "wrong"} {
		if !slices.ContainsFunc(reported, func(message string) bool {
			return strings.Contains(message, "return value of "+function)
		}) {
			test.Errorf("the function %s is not reported:\n%s", function, program)
		}
	}
}

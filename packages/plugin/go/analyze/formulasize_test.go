package analyze_test

import (
	"cmp"
	"slices"
	"strings"
	"testing"

	"github.com/EggProject/easter-proven-ts/packages/plugin/go/settings"
)

// Each condition that changes a variable uses the value before it twice. The
// text of the value then doubles with every condition, unless a long part of it
// gets a name.

const (
	twice          = 2
	endOfOneScript = "(check-sat)"
)

// conditionsInARow counts with a number of conditions.
func conditionsInARow(conditions int) string {
	program := growingProgram{
		name: "", steps: conditions,
		start: "export function count(first: number): PositiveOrZeroNumber {\n  let total: number = 0;\n",
		step:  "  if (first > #) { total = total + 1; }\n",
		end:   "  return total >= 0 ? total : 0;\n}\n",
	}

	return program.text(conditions)
}

// conditionsInALoop has them in the body of a loop, which is also unrolled.
func conditionsInALoop(conditions int) string {
	program := growingProgram{
		name: "", steps: conditions,
		start: "export function largest(values: readonly PositiveOrZeroNumber[]): PositiveOrZeroNumber {\n" +
			"  let result: PositiveOrZeroNumber = 0;\n  for (const value of values) {\n",
		step: "    if (value > #) { result = Math.max(result, value); }\n",
		end:  "  }\n  return result;\n}\n",
	}

	return program.text(conditions)
}

// loopsInARow are loops that each have two ends.
func loopsInARow(loops int) string {
	program := growingProgram{
		name: "", steps: loops,
		start: "export function last(values: readonly number[]): number {\n  let found = 0;\n",
		step:  "  for (const one of values) { if (one > #) { found = one; break; } }\n",
		end:   "  return found;\n}\n",
	}

	return program.text(loops)
}

// largestQuery is the length of the longest query of the analysis of a program.
func largestQuery(test *testing.T, source string) int {
	test.Helper()

	queries := strings.Split(queriesOf(test, source), endOfOneScript)

	return len(slices.MaxFunc(queries, func(left, right string) int { return cmp.Compare(len(left), len(right)) }))
}

// TestAFormulaGrowsWithTheProgram verifies that twice as many conditions do not
// make a query that is many times longer.
func TestAFormulaGrowsWithTheProgram(test *testing.T) {
	test.Parallel()

	for name, program := range map[string]struct {
		text func(conditions int) string
		few  int
	}{
		"in a row":   {text: conditionsInARow, few: settings.ConditionsInARow},
		"in a loop":  {text: conditionsInALoop, few: settings.ConditionsInALoop},
		"that leave": {text: loopsInARow, few: settings.LoopsInARow},
	} {
		test.Run(name, func(test *testing.T) {
			test.Parallel()

			small := largestQuery(test, program.text(program.few))

			large := largestQuery(test, program.text(program.few*twice))
			if large > small*settings.LargestTestFormulaGrowth {
				test.Errorf("the longest query has %d bytes, and with twice as many conditions %d", small, large)
			}
		})
	}
}

// TestALongTermKeepsWhatItDependsOn verifies that a counterexample that needs an
// unknown value is no disproof, also when the value stands in a part that has a
// name.
func TestALongTermKeepsWhatItDependsOn(test *testing.T) {
	test.Parallel()

	for _, one := range []struct {
		seed string
		want []string
	}{
		{
			seed: "JSON.parse(text)",
			want: []string{uncheckedInitial("total"), "[CP200] Contract not proven for return value of"},
		},
		{seed: "0", want: []string{"[CP100] Contract violated: return value of"}},
	} {
		program := growingProgram{
			name: "", steps: settings.ConditionsWithAnUnknownValue,
			start: "export function wrong(text: string, first: number): PositiveOrZeroNumber {\n" +
				"  let total: number = " + one.seed + ";\n",
			step: "  if (first > #) { total = total - 1; }\n",
			end:  "  return total;\n}\n",
		}

		expectMessages(test, analyzeSource(test, program.text(settings.ConditionsWithAnUnknownValue)), one.want...)
	}
}

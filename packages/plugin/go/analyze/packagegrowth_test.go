package analyze_test

import (
	"fmt"
	"strings"
	"testing"

	"github.com/EggProject/easter-proven-ts/packages/plugin/go/settings"
)

const (
	// linesOfChain is how many lines of a file use the line before them twice. A program that reads
	// a value again for each use needs 2^40 steps for them and never ends.
	linesOfChain = 40
	singleLine   = 1
)

// chainOf writes a chain of constants out: value0 has the first value, and in every later one
// each word earlier is the constant before it.
func chainOf(first, value string) string {
	var lines strings.Builder

	lines.WriteString("const value0 = " + first + ";\n")

	for line := range linesOfChain {
		fmt.Fprintf(&lines, "const value%d = %s;\n",
			line+singleLine, strings.ReplaceAll(value, "earlier", fmt.Sprintf("value%d", line)))
	}

	return lines.String()
}

// TestValuesThatUseEarlierOnesTwiceEnd holds that the check of a package ends, whatever its file
// makes of the values before.
func TestValuesThatUseEarlierOnesTwiceEnd(test *testing.T) {
	test.Parallel()

	const (
		written = "const table = {}; table[value40] = 1;\n"
		read    = "const table = {}; console.log(table[value40]);\n"
		member  = `{}[String("price")]`
		word    = `"price"`
	)

	for name, code := range map[string]string{
		"a written name":       chainOf(word, "earlier + earlier") + written,
		"a read name":          chainOf(word, "earlier + earlier") + read,
		"a name in a template": chainOf(word, "`${earlier}${earlier}`") + written,
		"a number as a name":   chainOf("1", "earlier * earlier") + written,
		"a choice":             chainOf(member, "earlier || earlier"),
		"another choice":       chainOf(member, "globalThis ? earlier : earlier"),
		"a prototype":          chainOf(`"".__proto__`, "earlier || earlier"),
		"an object":            chainOf("{}", "{ first: earlier, second: earlier }") + "value40.first.price = 1;\n",
		"a function":           chainOf("(price) => price", "(price) => earlier(price) + earlier(price)"),
	} {
		test.Run(name, func(test *testing.T) {
			test.Parallel()

			// The result is not the question here: only a run that ends gives one.
			analyzePackages(test, packageOfPrices(declaredClamp, code+rightClamp, usedClamp))
		})
	}
}

// TestAPackageFunctionTwiceAsLargeTakesTwiceAsMuch holds that the evaluator does not copy all it
// knows for each branch.
//
//nolint:paralleltest // other tests would allocate memory in the same process while this one measures it
func TestAPackageFunctionTwiceAsLargeTakesTwiceAsMuch(test *testing.T) {
	programs := []growingProgram{
		{
			name: "variables and conditions", steps: settings.GrowthStepsOfUsualPrograms, start: "",
			step: "  let price# = amount;\n  if (amount === #) { price# = 2; }\n", end: "",
		},
		{
			name: "variables and choices", steps: settings.GrowthStepsOfUsualPrograms, start: "",
			step: "  let price# = amount === # ? 2 : amount;\n", end: "",
		},
		{
			name: "variables and loops", steps: settings.GrowthStepsOfUsualPrograms, start: "",
			step: "  let price# = amount;\n  while (price# > 1) { price# = price# - 1; }\n", end: "",
		},
		{
			name: "calls that can throw", steps: settings.GrowthStepsOfUsualPrograms, start: "",
			step: "  console.log(#);\n  while (amount === #) { return #; }\n", end: "",
		},
	}
	allocatedOf := func(program *growingProgram, steps int) uint64 {
		script := "export function priceOf(amount) {\n" + program.text(steps) + "  return 0;\n}\n"
		before := allocatedSoFar()

		expectMessages(test, analyzePackages(test, packageOfPrices(declaredClamp, script, usedClamp)))

		return allocatedSoFar() - before
	}

	allocatedOf(&programs[settings.FirstElement], singleLine)

	empty := allocatedOf(&programs[settings.FirstElement], settings.EmptyLength)

	for index := range programs {
		program := &programs[index]

		test.Run(program.name, func(test *testing.T) {
			small := allocatedOf(program, program.steps) - empty
			large := allocatedOf(program, program.steps*twice) - empty

			test.Logf("%d steps allocate %d bytes, and twice as many %d", program.steps, small, large)

			if large > small*settings.LargestTestGrowthPerDoubling {
				test.Errorf("%d steps allocate %d bytes, and twice as many %d", program.steps, small, large)
			}
		})
	}
}

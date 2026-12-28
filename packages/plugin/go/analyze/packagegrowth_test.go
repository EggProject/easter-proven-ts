package analyze_test

import (
	"fmt"
	"strings"
	"testing"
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

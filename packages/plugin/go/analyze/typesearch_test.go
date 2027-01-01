package analyze_test

import (
	"fmt"
	"strconv"
	"strings"
	"testing"

	"github.com/EggProject/easter-proven-ts/packages/plugin/go/settings"
)

const allocatesTooMuch = "the analysis allocates %d bytes"

// TestALargeTypeCrossesTheBorderByItsParts verifies that an object of a type
// with many parts lets code outside the project replace only the methods of
// these parts. The search ended after 100 types, and then every method counted
// as replaced.
func TestALargeTypeCrossesTheBorderByItsParts(test *testing.T) {
	test.Parallel()

	messages := analyzeSource(test, typeOfParts("Part%d", settings.PartsOfALargeType)+`
declare function send(wide: Wide): void;
class Counter { count: number = 0; next(): number { return 1; } }
type Wide = ReturnType<typeof computed>;
export function run(wide: Wide, item: { price: number }, counter: Counter): PositiveOrZeroNumber {
  send(wide);
  if (item.price !== 5) { return 0; }
  counter.next();
  return item.price - 5;
}
`)
	expectMessages(test, messages, unknownEndOfSend)
}

// unknownEndOfSend begins the only message about a function without a body to which
// a test program gives its object: nothing shows that the function ends.
const unknownEndOfSend = "End not proven for send("

// TestATypeThatGrowsEndsEverySearch verifies that the searches of the ownership
// rules end in a type that makes a longer text at every step.
//
//nolint:paralleltest // other tests would allocate memory in the same process while this one measures it
func TestATypeThatGrowsEndsEverySearch(test *testing.T) {
	used := allocated(test, `
interface Grow<Value extends string> { readonly text: Value; readonly next: Grow<`+"`${Value}${Value}`"+`> }
declare function send(value: Grow<"ab">): Grow<"ab">;
export function pass(list: Grow<"ab">[]): Grow<"ab"> | undefined {
  if (list.length > 5) { return send(list[0]!); }
  return list.find((one: Grow<"ab">): boolean => one.text === "ab");
}
`, unknownEndOfSend)
	if used > settings.MostMemoryOfAGrowingType {
		test.Errorf(allocatesTooMuch, used)
	}
}

// callsOfPipe is a project with calls of an endless type, whose member nested
// makes the next one.
func callsOfPipe(nested string, calls int) string {
	var text strings.Builder

	fmt.Fprintf(&text, `
interface Pipe<Value> {
  readonly value: Value; readonly nested: Pipe<%s>;
  map<Next>(step: (value: Value) => Next): Pipe<Next>;
}
`, nested)

	for call := range calls {
		fmt.Fprintf(&text, `interface Part%[1]d { readonly part%[1]d: number }
export function use%[1]d(pipe: Pipe<Part%[1]d>): number {
  return pipe.map((value: Part%[1]d): number => value.part%[1]d).value;
}
`, call)
	}

	return text.String()
}

// TestAnEndlessTypeIsLeftEarlyAtEveryCall verifies that a project can use a type
// whose type arguments stand in one another without an end at many calls. The
// analysis took 2.6 GB when each search in it went on for 10,000 types.
//
//nolint:paralleltest // other tests would allocate memory in the same process while this one measures it
func TestAnEndlessTypeIsLeftEarlyAtEveryCall(test *testing.T) {
	for _, nested := range []string{"Pipe<Value>", "{ readonly inner: Value }", "() => Value"} {
		test.Run(nested, func(test *testing.T) {
			used := allocated(test, callsOfPipe(nested, settings.CallsWithAnEndlessType))
			if used > settings.MostMemoryOfEndlessTypeCalls {
				test.Errorf(allocatesTooMuch, used)
			}
		})
	}
}

// TestBothSidesOfAComparisonHaveALimit verifies that the comparison of a type
// that gives itself with one that is longer at every step ends early.
//
//nolint:paralleltest // other tests would allocate memory in the same process while this one measures it
func TestBothSidesOfAComparisonHaveALimit(test *testing.T) {
	used := allocated(test, hiddenFunction+`
interface Same { (): Same }
interface Grow<Value extends unknown[]> { (): Grow<[...Value, 1]> }
declare function send(value: Grow<[]>): void;
export function pass(value: Same): void { send(value); }
`, unknownEndOfSend)
	if used > settings.MostMemoryOfOneComparison {
		test.Errorf(allocatesTooMuch, used)
	}
}

// giveAway gives an object of a type to code outside the project.
const giveAway = `
declare function send(value: %[1]s): void;
export function pass(value: %[1]s): void { send(value); }
`

// chained are types that lead to one another, each with a union as its argument.
func chained(types int) string {
	chain := growingProgram{
		name: "", steps: types, start: "type Text0 = string;\n",
		step: "type Text# = string | readonly Text#-[];\n", end: "",
	}

	return chain.text(types)
}

// TestSmallTypesNeedLittleMemory verifies that a few lines never take the memory
// of a large project, also when their type has no end. They took from 0.7 to
// 21 GB.
//
//nolint:paralleltest // other tests would allocate memory in the same process while this one measures it
func TestSmallTypesNeedLittleMemory(test *testing.T) {
	sets := growingProgram{
		name: "", steps: settings.InterfacesOfSmallTypes, start: "interface Step0 { (value: number): number }\n",
		step: "interface Step# { (value: Step#-): Step#- }\n",
		end:  "interface Last { (value: Last | Step#): Last }\n" + fmt.Sprintf(giveAway, "Last") + hiddenFunction,
	}

	for name, source := range map[string]string{
		"an alias with an array of itself": "type Nest<Value> = Value | Nest<Value[]>[];\n" +
			fmt.Sprintf(giveAway, "Nest<string>"),
		"a text that doubles in an alias": "type Nest<Value extends string> = Nest<`${Value}${Value}`>[];\n" +
			fmt.Sprintf(giveAway, `Nest<"ab">`),
		"a text that doubles in a member": `
interface Grow<Value extends { text: string }> {
  readonly value: Value; readonly next: Grow<{ text: ` + "`${Value[\"text\"]}${Value[\"text\"]}`" + ` }>;
}
` + fmt.Sprintf(giveAway, `Grow<{ text: "ab" }>`),
		"sets of types": sets.text(settings.InterfacesOfSmallTypes),
	} {
		test.Run(name, func(test *testing.T) {
			if used := allocated(test, source, unknownEndOfSend); used > settings.MostMemoryOfSmallTypes {
				test.Errorf(allocatesTooMuch, used)
			}
		})
	}
}

// TestATypeInsideOfItselfIsRead verifies that correct code with a finite type
// that refers to itself, or that many aliases make, is proven. The first program
// ended the process.
func TestATypeInsideOfItselfIsRead(test *testing.T) {
	test.Parallel()

	for name, program := range map[string]struct {
		source string
		want   []string
	}{
		"an assertion": {source: `
type Json = string | number | Json[];
export function read(items: string[]): Json { return items as Json; }
`, want: nil},
		"many aliases": {source: chained(settings.AliasesInsideOfOneAnother) + strings.ReplaceAll(`
declare function send(tree: Text#): void;
class Counter { count: number = 0; next(): number { return 1; } }
export function run(tree: Text#, item: { price: number }, counter: Counter): PositiveOrZeroNumber {
  send(tree);
  if (item.price !== 5) { return 0; }
  counter.next();
  return item.price - 5;
}
`, "#", strconv.Itoa(settings.AliasesInsideOfOneAnother)), want: []string{unknownEndOfSend}},
	} {
		test.Run(name, func(test *testing.T) {
			test.Parallel()

			expectMessages(test, analyzeSource(test, program.source), program.want...)
		})
	}
}

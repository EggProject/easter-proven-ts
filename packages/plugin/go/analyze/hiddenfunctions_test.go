package analyze_test

import (
	"strings"
	"testing"

	"github.com/EggProject/easter-proven-ts/packages/plugin/go/settings"
)

// convertedPlain is a correct program: JSON.stringify calls a member toJSON, and
// the one here cannot be called. It is proven as long as no type of the project
// can hide a function.
const convertedPlain = `
interface Item { price: number }
interface Plain { readonly name: string }
const item: Item = { price: 5 };
const change = (): number => { item.price = 0; return 1; };
export function changed(): number { return change(); }
function run(kept: object): void { JSON.stringify(kept); }
function look(item: Item, kept: object): PositiveOrZeroNumber {
  if (item.price !== 5) { return 0; }
  run(kept);
  return item.price - 5;
}
export function use(plain: Plain): PositiveOrZeroNumber { const kept = { toJSON: plain }; return look(item, kept); }
`

// manyLiterals is a type with 20,000 texts.
const manyLiterals = `
type Digit = "0" | "1" | "2" | "3" | "4" | "5" | "6" | "7" | "8" | "9";
type Code = ` + "`${\"a\" | \"b\"}${Digit}${Digit}${Digit}${Digit}`" + `;
export function same(code: Code): Code { return code; }
`

// TestLargeTypesHideNoFunction verifies that the search for hidden functions
// looks at all of a type as large as a project can have: at a union of many
// texts, at each member of a type by itself, and at types that stand in
// one another as the project writes them.
func TestLargeTypesHideNoFunction(test *testing.T) {
	test.Parallel()

	// There are more than 4,000 ways into the last of this many function types.
	const functionTypes = 12

	const singleReplacement = 1

	members := growingProgram{
		name: "", steps: functionTypes,
		start: "type Step0 = (name: string) => void;\n",
		step:  "type Step# = (next: Step#-) => Step#-;\n",
		end: "interface Wide { (step: Step#): void; readonly step: Step#; readonly label: string }\n" +
			"export function wide(value: Wide): Wide { return value; }\n",
	}

	parameters := members
	parameters.end = "function both(first: Step#, second: Step#): void { first; second; }\n" +
		"export function start(left: Step#, right: Step#): void { const kept = both; kept(left, right); }\n"

	const namedLevels = `
interface Box<Value> { readonly held: Value; (): Value }
type First = Box<Second>; type Second = Box<Third>; type Third = Box<Fourth>; type Fourth = Box<Fifth>;
type Fifth = Box<string>;
export function box(value: First): First { return value; }
`

	for name, types := range map[string]string{
		"five types of one interface": namedLevels,
		"a union of many texts":       manyLiterals,
		"a type with two members":     members.text(functionTypes),
		"texts with an open part":     strings.Replace(manyLiterals, `| "b"`, `| string | "b"`, singleReplacement),
		"a union of many texts beside others": manyLiterals + `
type Beside<Other> = Code | Other;
type Many<First, Second> = (a: Beside<First>, b: Beside<Second>, c: Beside<[First]>, d: Beside<[Second]>,
  e: Beside<First[]>, f: Beside<Second[]>, g: Beside<true>, h: Beside<1>, i: Beside<2>) => void;
export function beside(value: Many<3, 4>): Many<3, 4> { const kept: Many<3, 4> = value; return kept; }
`,
		"a function that gives itself": `
type Chain = () => Chain;
export function chain(value: Chain): Chain { return value; }
`,
		"a function with two large parameters": parameters.text(functionTypes),
	} {
		messages := analyzeSource(test, convertedPlain+types)
		if len(messages) != settings.EmptyLength {
			test.Errorf("%s: a correct program has mistakes: %q", name, messages)
		}
	}
}

// TestAFieldOfASortedLiteralIsRead verifies that the field of an element of a
// sorted array literal, which is one of its objects, is read from each of them.
func TestAFieldOfASortedLiteralIsRead(test *testing.T) {
	test.Parallel()

	program := func(price string) string {
		return `
type Item = { readonly price: PositiveOrZeroNumber };
type Priced = { readonly price: number };
export function sorted(): Item[] {
  return [{ price: 2 }, { price: ` + price + ` }].toSorted((a: Priced, b: Priced): number => a.price - b.price);
}
`
	}

	expectMessages(test, analyzeSource(test, program("1")))
	expectMessages(test, analyzeSource(test, program("-1")), "Contract")
}

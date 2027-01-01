package analyze_test

import (
	"strings"
	"testing"

	"github.com/EggProject/easter-proven-ts/packages/plugin/go/settings"
)

// implicitTypes has a class whose getter, conversions and iterator change
// its price, and one whose getter only reads it. A field without a
// condition keeps what a guard established until something is changed.
const implicitTypes = `
class Trap {
  price = 1;
  get reading(): number { this.price = -1; return 0; }
  toString(): string { this.price = -1; return ""; }
  valueOf(): number { this.price = -1; return 0; }
  *[Symbol.iterator](): Generator<number> { this.price = -1; yield 1; }
}
class Outer { readonly trap: Trap = new Trap(); get reading(): number { return this.trap.reading; } }
class Plain { price = 1; get shown(): number { return this.price; } }
function tag(texts: TemplateStringsArray, trap: Trap): number { trap.price = -1; return texts.length; }
`

// guarded is a function that reads the price again after the statements.
func guarded(statements string) string {
	return implicitTypes + `
export function use(trap: Trap): PositiveOrZeroNumber {
  if (!Number.isFinite(trap.price) || trap.price < 0) { return 0; }
` + statements + `
  return trap.price;
}
`
}

// TestCodeThatRunsWithoutACallEndsTheFacts verifies that code of the project
// an expression runs without a call (a getter, the conversion to a number or
// a string, an iterator) can change a value like a call.
func TestCodeThatRunsWithoutACallEndsTheFacts(test *testing.T) {
	test.Parallel()

	statements := map[string]string{
		getterForm:               "const read = trap.reading; if (read > 5) { return 0; }",
		"getter by a string":     `const read = trap["reading"]; if (read > 5) { return 0; }`,
		"getter after ?.":        "const read = trap?.reading; if (read > 5) { return 0; }",
		"getter in a pattern":    "const { reading } = trap; if (reading > 5) { return 0; }",
		"getter in a nested one": "const { inner: { reading } } = { inner: trap }; if (reading > 5) { return 0; }",
		"spread into an object":  "const copy = { ...trap }; if (copy.price > 5) { return 0; }",
		"conversion to a number": "const sum = +trap; if (sum > 5) { return 0; }",
		"comparison":             "if (trap > trap) { return 0; }",
		"concatenation":          `const text = "a" + trap; if (text === "b") { return 0; }`,
		"template":               "const text = `${trap}`; if (text === \"b\") { return 0; }",
		"tagged template":        "const count = tag`a${trap}b`; if (count > 5) { return 0; }",
		"spread into an array":   "const list = [...trap]; if (list.length > 5) { return 0; }",
		"spread into arguments":  "const most = Math.max(...trap); if (most > 5) { return 0; }",
		"iterator in a pattern":  "const [first] = trap; if (first === 5) { return 0; }",
		"iterator in a loop":     "for (const each of trap) { if (each > 5) { return 0; } }",
		"String()":               `const text = String(trap); if (text === "b") { return 0; }`,
		"conversion after a read": "let read = 0; const most = Math.max((read = trap.price), trap as any); " +
			"if (!Number.isFinite(read) || read < 0 || most > 5) { return 0; }",
		"JSON.stringify": `const text = JSON.stringify(trap); if (text === "b") { return 0; }`,
	}

	// Nothing shows that the elements of trap come to an end.
	ends := map[string][]string{
		"spread into an array":  {"for the spread of trap in use"},
		"spread into arguments": {"for the spread of trap in use"},
		"iterator in a loop":    {"for the for...of over trap in use"},
	}

	cases := make([]effectCase, settings.EmptyLength, len(statements))
	for name, statement := range statements {
		cases = append(cases, effectCase{
			name: name, source: guarded("  " + statement),
			want: []string{"Contract not proven for return value of use"},
			ends: ends[name],
		})
	}

	expectCases(test, cases)
}

// TestGetterIsReadLikeAFunction verifies that a getter that only reads keeps
// the facts, and one that runs another getter that changes the value does
// not.
func TestGetterIsReadLikeAFunction(test *testing.T) {
	test.Parallel()

	expectCases(test, []effectCase{
		{name: "it only reads", ends: nil, want: nil, source: implicitTypes + `
export function use(plain: Plain): PositiveOrZeroNumber {
  if (!Number.isFinite(plain.price) || plain.price < 0) { return 0; }
  const read = plain.shown; if (read > 5) { return 0; }
  return plain.price;
}
`},
		{name: "it runs another getter", ends: nil, source: implicitTypes + `
export function use(outer: Outer): PositiveOrZeroNumber {
  if (!Number.isFinite(outer.trap.price) || outer.trap.price < 0) { return 0; }
  const read = outer.reading; if (read > 5) { return 0; }
  return outer.trap.price;
}
`, want: []string{"Contract not proven for return value of use"}},
	})
}

// TestSpreadAttributesAreRead verifies that the getter behind a spread attribute
// of an element is seen by the function that writes the element, and by its
// caller.
func TestSpreadAttributesAreRead(test *testing.T) {
	test.Parallel()

	programs := map[string]string{
		"in place":          `const view = <p {...source} />; accept(state.price);`,
		"in a function":     `render(source); accept(state.price);`,
		"in a child":        `const view = <p><p {...source} /></p>; accept(state.price);`,
		"in a component":    `const view = <Show {...source} />; accept(state.price);`,
		"before its sister": `const view = <p {...source} title={taken(state.price)} />;`,
	}

	for name, statement := range programs {
		test.Run(name, func(test *testing.T) {
			test.Parallel()

			messages := projectMessages(test, []moduleFile{{name: mainWithElements, text: libraryImport + `
declare global { namespace JSX { type Element = object; 
  interface IntrinsicElements { p: { title?: string; id?: string; children?: object } }
}
  const React: { createElement(...given: readonly unknown[]): object };
}
const state: { price: number } = { price: 1 };
type Source = { readonly id: string };
function accept(price: PositiveOrZeroNumber): void { state.price; }
function taken(price: PositiveOrZeroNumber): string { return "a"; }
function Show(given: Source): JSX.Element { return given; }
function render(source: Source): JSX.Element { return <p {...source} />; }
function body(source: Source): void { if (state.price >= 0 && state.price < 9) { ` + statement + ` } }
export function use(): void { body({ get id(): string { state.price = -1; return "a"; } }); }
`}})

			if len(messages) == settings.EmptyLength {
				test.Error("want a diagnostic for a value that a getter changed before it is used")
			}
		})
	}
}

// TestErrorsThatRunCode verifies that making an error counts as a call that can
// see the borrowed object when it steps through a value or reads options, and
// as none for a plain message.
func TestErrorsThatRunCode(test *testing.T) {
	test.Parallel()

	const (
		borrowed = libraryImport + `
const shelf: { item: { price: PositiveOrZeroNumber } } = { item: { price: 1 } };
let seen: PositiveOrZeroNumber = 0;
class Errors { *[Symbol.iterator](): Generator<Error> { seen = shelf.item.price; } }
class Options { get cause(): number { seen = shelf.item.price; return 1; } }
export function step(item: { price: PositiveOrZeroNumber }, errors: Errors, options: Options): void {
  const loose: { price: number } = item;
  loose.price = -1;
`
		end = `
  loose.price = 1;
}
`
	)

	errors := map[string]struct {
		made string
		want bool
	}{
		"a plain message":     {made: `new Error("a");`, want: false},
		"options in place":    {made: `new TypeError("a", { cause: 1 });`, want: false},
		"options of a class":  {made: `new Error("a", options);`, want: true},
		"a list of errors":    {made: `new AggregateError(errors);`, want: true},
		"an error in a list":  {made: `new AggregateError([new Error("a")]);`, want: true},
		"spread options":      {made: `new Error(...(["a", options] as const));`, want: true},
		"an error by a call":  {made: `Error("a", options);`, want: true},
		"a call with no more": {made: `Error("a");`, want: false},
	}

	for name, one := range errors {
		test.Run(name, func(test *testing.T) {
			test.Parallel()

			messages := projectMessages(test, []moduleFile{{name: mainModule, text: borrowed + one.made + end}})
			if found := strings.Contains(strings.Join(messages, "\n"), "when it calls "); found != one.want {
				test.Errorf("a message at the call: %t, want %t in %q", found, one.want, messages)
			}
		})
	}
}

// TestPredicateOfThisIsUnknown verifies that a method whose predicate is about
// this is no proof of it, and does not stop the analysis.
func TestPredicateOfThisIsUnknown(test *testing.T) {
	test.Parallel()

	messages := projectMessages(test, []moduleFile{{name: mainModule, text: libraryImport + `
class Client {
  price: number = -1;
  isReady(): this is Ready { const token: unknown = "a"; return typeof token === "string"; }
}
interface Ready extends Client { price: PositiveOrZeroNumber }
export function use(): PositiveOrZeroNumber { const one: Client = new Client(); return one.isReady() ? one.price : 0; }
`}})

	if len(messages) == settings.EmptyLength {
		test.Error("want a diagnostic for a predicate that is wrong")
	}
}

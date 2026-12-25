package analyze_test

import (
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

	cases := make([]effectCase, settings.EmptyLength, len(statements))
	for name, statement := range statements {
		cases = append(cases, effectCase{
			name: name, source: guarded("  " + statement),
			want: []string{"Contract not proven for return value of use"},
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
		{name: "it only reads", want: nil, source: implicitTypes + `
export function use(plain: Plain): PositiveOrZeroNumber {
  if (!Number.isFinite(plain.price) || plain.price < 0) { return 0; }
  const read = plain.shown; if (read > 5) { return 0; }
  return plain.price;
}
`},
		{name: "it runs another getter", source: implicitTypes + `
export function use(outer: Outer): PositiveOrZeroNumber {
  if (!Number.isFinite(outer.trap.price) || outer.trap.price < 0) { return 0; }
  const read = outer.reading; if (read > 5) { return 0; }
  return outer.trap.price;
}
`, want: []string{"Contract not proven for return value of use"}},
	})
}

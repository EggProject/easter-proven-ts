package analyze_test

import "testing"

// endOfFunction ends a function whose statements stand in one line.
const endOfFunction = " }\n"

// boxedValue has a generic type, so that only the object says what value is.
const boxedValue = `
interface Box<Type> { value: Type; next?: Box<Type>; set(value: Type): void }
`

func TestWrongWritesThroughAVariableWithSeveralValues(test *testing.T) {
	test.Parallel()

	programs := map[string]reportedProgram{}

	for name, body := range map[string]string{
		"the second value":       "let box = first; box = second; box.set(-1);",
		"the second of three":    "let box = first; box = second; box = first; box.set(-1);",
		"the first value":        "let box = second; box = first; box.set(-1);",
		"a field":                "let box = first; box = second; box.value = -1;",
		"a value given later":    "let box; box = first; box = second; box.set(-1);",
		"one of two values":      "let box = first; box = first.value > 0 ? first : second; box.set(-1);",
		"another variable":       "let other = first; let box = first; other = second; box = other; box.set(-1);",
		"two that swap":          "let one = first; let box = second; one = box; box = one; box.set(-1);",
		"a value of the next":    "let box = first.next ?? second; box = box.next ?? box; box.set(-1);",
		"an assignment in a row": "let other = first; let box = first; box = other = second; box.set(-1);",
		"a pattern":              "let { next: box = second } = first; box = first; box.set(-1);",
	} {
		programs[name] = reportedProgram{want: isViolated(), source: boxedValue + `
export function wrong(first: Box<number>, second: Box<PositiveNumber>): void { ` + body + endOfFunction}
	}

	programs["a value that a function assigns"] = reportedProgram{
		want: append(isViolated(), "[CP403]"), source: boxedValue + `
export function wrong(first: Box<number>, second: Box<PositiveNumber>): void {
  let box = first;
  const use = (): void => { box = second; };
  use();
  box.set(-1);
}
`,
	}

	expectWrongPrograms(test, programs)
}

func TestVariablesWhoseValuesAreNotFollowed(test *testing.T) {
	test.Parallel()

	programs := map[string]reportedProgram{}

	for name, body := range map[string]reportedProgram{
		"a pattern that assigns": {
			// The pattern also stores second in a place of another type.
			want: append(isUndecided(), unprovenCode), source: "let box = first; [box] = [second]; box.set(-1);",
		},
		"a loop that assigns": {
			want: isUnfollowed(), source: "let box = first; for (box of [second]) { box.set(-1); }",
		},
	} {
		programs[name] = reportedProgram{want: body.want, source: boxedValue + `
export function wrong(first: Box<number>, second: Box<PositiveNumber>): void { ` + body.source + endOfFunction}
	}

	programs["an object that is not followed"] = reportedProgram{want: isUnfollowed(), source: boxedValue + `
export function wrong(first: Box<number>, second: Box<PositiveNumber>): void {
  let { box } = { box: second };
  box = first;
  box.set(-1);
}
`}
	programs["an object in a field without a type"] = reportedProgram{want: isUnfollowed(), source: boxedValue + `
declare function make(): Box<PositiveNumber>;
export class Holder { box = make(); }
export function wrong(holder: Holder): void { holder.box.value = -1; }
`}

	expectWrongPrograms(test, programs)
}

func TestCorrectWritesThroughAVariableWithSeveralValues(test *testing.T) {
	test.Parallel()

	programs := map[string]string{}

	for name, body := range map[string]string{
		"the second value": "let box = first; box = second; box.set(1);",
		"a list":           "let box = second; while (box.next) { box = box.next; } box.set(1);",
		"no other value":   "let box = first; box.set(-1); second.set(1);",
	} {
		programs[name] = boxedValue + `
export function correct(first: Box<number>, second: Box<PositiveNumber>): void { ` + body + endOfFunction
	}

	expectCorrectPrograms(test, programs)
}

// A condition that stands behind a type which the plugin does not take apart is no
// type without a condition.
func TestWritesToObjectsWithAHiddenCondition(test *testing.T) {
	test.Parallel()

	// The type of the parameter is undecided, and the value that is written is
	// wrong for an index signature, whose type is known.
	undecidedType := append([]string{unprovenCode}, isViolated()...)
	programs := map[string]reportedProgram{}

	for name, declared := range map[string]reportedProgram{
		"an argument of a mapped type": {
			want: append(isUndecided(), unprovenCode), source: "type Held = Partial<Record<string, PositiveNumber>>;",
		},
		"an index signature of conditions": {
			want: undecidedType, source: "interface Held { [name: string]: PositiveNumber }",
		},
		"a generic index signature": {want: undecidedType, source: `
interface Of<Type> { [name: string]: Type }
type Held = Of<PositiveNumber>;`},
		"a type that extends another one": {want: undecidedType, source: `
interface Of<Type> { [name: string]: Type }
interface Held extends Of<PositiveNumber> {}`},
		"a mapped object of such a type": {want: isViolated(), source: `
interface Item { price: PositiveNumber }
type Held = { -readonly [Key in keyof Item]: Item[Key] };`},
	} {
		programs[name] = reportedProgram{want: declared.want, source: declared.source + `
export function wrong(held: Held): void { held["price"] = -1;` + endOfFunction}
	}

	expectWrongPrograms(test, programs)
}

// A type without a condition gives nothing to prove, also when the plugin does
// not know it.
func TestCorrectWritesToObjectsWithoutAnyCondition(test *testing.T) {
	test.Parallel()
	expectCorrectPrograms(test, map[string]string{
		"a mapped type of the standard library": `
export function correct(): number { const options: Partial<ResponseInit> = {}; options.status = 3; return 1; }
`,
		"a pattern that assigns": boxedValue + `
export function correct(first: Box<string>, second: Box<string>): void {
  let box = first;
  box = second;
  box.set("x");
  box.value = "y";
}
`,
		"a class with a field without a type": `
export class Counter<Label> {
  count = 0;
  constructor(public label: Label) {}
}
export function correct(first: Partial<Counter<string>>): void { first.label = "b"; first.count = 2; }
`,
		"an index signature": `
interface Texts<Type> { [name: string]: Type }
export function correct(texts: Texts<string>, partial: Partial<Record<string, string>>): void {
  texts["a"] = "x";
  partial["b"] = "y";
}
`,
	})
}

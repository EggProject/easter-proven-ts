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

	programs := map[string]wrongProgram{}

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
		programs[name] = wrongProgram{want: isViolated(), source: boxedValue + `
export function wrong(first: Box<number>, second: Box<PositiveNumber>): void { ` + body + endOfFunction}
	}

	programs["a value that a function assigns"] = wrongProgram{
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

	programs := map[string]wrongProgram{}

	for name, body := range map[string]string{
		"a pattern that assigns": "let box = first; [box] = [second]; box.set(-1);",
		"a loop that assigns":    "let box = first; for (box of [second]) { box.set(-1); }",
	} {
		programs[name] = wrongProgram{want: isUnfollowed(), source: boxedValue + `
export function wrong(first: Box<number>, second: Box<PositiveNumber>): void { ` + body + endOfFunction}
	}

	programs["an object that is not followed"] = wrongProgram{want: isUnfollowed(), source: boxedValue + `
export function wrong(first: Box<number>, second: Box<PositiveNumber>): void {
  let { box } = { box: second };
  box = first;
  box.set(-1);
}
`}
	programs["an object in a field without a type"] = wrongProgram{want: isUnfollowed(), source: boxedValue + `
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

	programs := map[string]wrongProgram{}

	for name, declared := range map[string]string{
		"an argument of a mapped type":     "type Held = Partial<Record<string, PositiveNumber>>;",
		"an index signature of conditions": "interface Held { [name: string]: PositiveNumber }",
		"a generic index signature": `
interface Of<Type> { [name: string]: Type }
type Held = Of<PositiveNumber>;`,
		"a type that extends another one": `
interface Of<Type> { [name: string]: Type }
interface Held extends Of<PositiveNumber> {}`,
		"a mapped object of such a type": `
interface Item { price: PositiveNumber }
type Held = { -readonly [Key in keyof Item]: Item[Key] };`,
	} {
		programs[name] = wrongProgram{want: []string{"[CP"}, source: declared + `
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

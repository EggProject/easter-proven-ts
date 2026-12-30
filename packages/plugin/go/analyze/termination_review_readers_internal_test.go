package analyze_test

import (
	"slices"
	"strings"
	"testing"
)

// onlyFirst replaces a text at its first place.
const onlyFirst = 1

// changedLine is a correct program and what makes it endless when it replaces a part of it.
type changedLine struct {
	name, program, part, endless string
}

// writtenIterators are iterators that an object literal writes by hand.
func writtenIterators() []changedLine {
	const program = `const limit = 4;
const source: Iterable<number> = { [Symbol.iterator](): Iterator<number> { let left = 0;
  return { next(): IteratorResult<number> { left += 1;
    return left > limit ? { done: true, value: undefined } : { done: false, value: left }; } }; } };
function all(): number { let sum = 0; for (const value of source) { sum += value; } return sum; }
all();
`

	return []changedLine{
		{name: "a limit that is never met", program: program, part: "limit = 4", endless: "limit = Infinity"},
		{name: "a step that goes by", program: program, part: "left > limit", endless: "left === limit + 0.5"},
		{
			name: "a result that is never done", program: program, part: "{ done: true, value: undefined }",
			endless: "{ done: false, value: 0 }",
		},
		{name: "a state that starts again", program: program, part: "left += 1", endless: "left = 1"},
		{
			name: "a state that falls back", program: program, part: "left += 1;",
			endless: "left += 1; left = left > 3 ? 0 : left;",
		},
	}
}

// readGenerators are generators whose end depends on what the reader does with an element.
func readGenerators() []changedLine {
	const (
		digits = `function* digits(): Generator<number> {
  let digit = 0;
  for (;;) { yield digit; digit = (digit + 1) % 10; } }
export function until(): number {
  for (const value of digits()) { if (value === 3) { return value; } } return 0; }
`
		count = `function* range(count: number): Generator<number> { for (let n = 0; n < count; n += 1) { yield n; } }
function all(): number { let sum = 0; for (const value of range(4)) { sum += value; } return sum; }
all();
`
		wide = `function* copy(list: Iterable<number>): Generator<number> { for (const value of list) { yield value; } }
function all(): number { const numbers: number[] = [1]; let sum = 0;
  for (const value of copy(numbers)) { sum += value; }
  return sum; }
all();
`
	)

	return []changedLine{
		{name: "an element that never comes", program: digits, part: "value === 3", endless: "value === 12"},
		{name: "a step that goes by the element", program: digits, part: "digit + 1", endless: "digit + 2"},
		{name: "a limit without an end", program: count, part: "range(4)", endless: "range(Infinity)"},
		{name: "a limit that rises", program: count, part: "yield n;", endless: "yield n; count += 1;"},
		{
			name: "a list behind a wide type that grows", program: wide, part: "sum += value;",
			endless: "sum += value; numbers.push(value);",
		},
		{
			name: "a wide type with a value of another call", program: wide, part: "copy(numbers)",
			endless: "copy(copy(((function* (): Generator<number> { for (;;) { yield 1; } })())))",
		},
	}
}

// limitsOutside are readers that leave at a constant which is declared outside of the function.
func limitsOutside() []changedLine {
	const program = `const limit = 3;
function* digits(): Generator<number> { let digit = 0; for (;;) { yield digit; digit += 1; } }
export function until(): number { for (const value of digits()) { if (value === limit) { return value; } } return 0; }
`

	return []changedLine{
		{name: "a constant that is reached", program: program, part: "limit = 3", endless: "limit = 3.5"},
		{name: "a constant that is calculated", program: program, part: "limit = 3", endless: `limit = Number("3.5")`},
	}
}

// usesOfList are uses of a list during its traversal.
func usesOfList() []changedLine {
	const program = `function add(list: number[], value: number): number { return list.length + value; }
export function all(values: number[]): void { for (const value of values) { USE } }
`

	using := func(name, use, part, endless string) changedLine {
		return changedLine{
			name: name, program: strings.Replace(program, "USE", use, onlyFirst), part: part, endless: endless,
		}
	}

	return []changedLine{
		using("a length", "values.length -= 1;", "-= 1", "+= 1"),
		using("a written length", "values.length = 0;", "= 0", "= values.length + 1"),
		using("a written index", "values[4] = value;", "[4]", "[values.length]"),
		using("splice", "values.splice(0, 1);", "0, 1", "0, 1, value, value"),
		using("call", "add.call(undefined, [value], value);", "[value]", "values"),
		using("apply", "add.apply(undefined, [[value], value]);", "[[value]", "[values"),
		using("bind", "add.bind(undefined, [value])(value);", "[value]", "values"),
	}
}

// TestTheEndDependsOnTheReader verifies that each program is proven, and that the changed one, which
// never ends, is reported.
func TestTheEndDependsOnTheReader(test *testing.T) {
	test.Parallel()

	for _, current := range slices.Concat(writtenIterators(), readGenerators(), limitsOutside(), usesOfList()) {
		test.Run(current.name, func(test *testing.T) {
			test.Parallel()

			if !strings.Contains(current.program, current.part) {
				test.Fatalf("%q is not in the program", current.part)
			}

			expectNoMessage(test, current.program)
			expectOpenProof(test, current.changed())
		})
	}
}

// changed is the endless program. A function that another one calls through call, apply or bind
// adds to the list there.
func (current *changedLine) changed() string {
	program := strings.Replace(current.program, current.part, current.endless, onlyFirst)
	if !strings.Contains(program, "add.") {
		return program
	}

	return strings.ReplaceAll(program, "return list.length", "return list.push(value)")
}

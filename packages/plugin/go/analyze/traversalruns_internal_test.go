package analyze

import (
	"slices"
	"testing"
)

// generatorsOfRuns are the generators that the programs of TestExecution read.
const generatorsOfRuns = `
declare function outside(): void;
interface Source { readonly value: number; readonly name: string }
function* zeros(): Generator<number, void> { for (;;) { yield 0; } }
function* digits(): Generator<number, void> { let digit = 0; for (;;) { yield digit; digit = (digit + 1) % 10; } }
function* upTo(count: number): Generator<number, void> { for (let index = 0; index < count; index += 1) {
	yield index; } }
`

// executedProgram is a module, whether its function program ends, and the beginning of the
// state that comes back when it does not.
type executedProgram struct {
	name   string
	source string
	state  string
	ends   bool
}

// programsWithReaders are programs whose loop takes elements until it has enough.
func programsWithReaders() []executedProgram {
	return []executedProgram{
		{
			name: "a reader that finds its element",
			source: `
				function program(): number { for (const value of digits()) { if (value === 3) { return value;
				} } return 0; }`,
			state: "",
			ends:  true,
		},
		{
			name: "a reader that never finds its element",
			source: `
				function program(): number { for (const value of digits()) { if (value === 11) { return value;
				} } return 0; }`,
			state: "digit = 5",
			ends:  false,
		},
		{
			name: "a reader that counts",
			source: `
				function program(): number { let seen = 0; for (const value of zeros()) { seen += 1;
				if (seen > 20) { return value; } } return 0; }`,
			state: "",
			ends:  true,
		},
		{
			name: "a sign that shows only in a quotient",
			source: `
				function program(): number { let sign = 0; for (const value of zeros()) { if (1 / sign < 0) {
				return value; }
				sign = -sign; } return 0; }`,
			state: "",
			ends:  true,
		},
		{
			name: "a pattern counts its elements",
			source: `
				function program(): number { const [first, second, third = 4] = zeros();
				return (first ?? 1) + (second ?? 1) + third; }`,
			state: "",
			ends:  true,
		},
		{
			name: "the callback of Array.from gets the position",
			source: `
				function program(): number { let last = 0; try {
				Array.from(zeros(), (value: number, index: number): number => {
				if (index > 5) { throw new Error("enough"); } last = index + value; return last; }); } catch {
				return last; }
				return 0; }`,
			state: "",
			ends:  true,
		},
	}
}

// programsWithGenerators are programs with a generator that is left, passed on or read twice.
func programsWithGenerators() []executedProgram {
	return []executedProgram{
		{
			name: "a yield while the reader leaves",
			source: `
				function* back(): Generator<number, void> { for (;;) { try { yield 1; } finally { continue; } } }
				function program(): number { for (const value of back()) { return value; } return 0; }`,
			state: "",
			ends:  false,
		},
		{
			name: "a finally block that never ends",
			source: `
				function* closing(): Generator<number, void> { let left = true; try { yield 1; left = false;
				} finally {
				while (left) {} } }
				function program(): number { for (const value of closing()) { return value; } return 0; }`,
			state: "left = true",
			ends:  false,
		},
		{
			name: "a generator that passes others on",
			source: `
				function* all(): Generator<number, void> { yield 0; yield* upTo(3); yield* [7, 8];
				yield* "ab".length > 1 ? [1] : []; }
				function program(): number { return [...all()].length; }`,
			state: "",
			ends:  true,
		},
		{
			name: "a generator that is read twice",
			source: `
				function program(): number { const stored = upTo(3); const first = [...stored];
				const second = [...stored];
				return first.length + second.length; }`,
			state: "",
			ends:  true,
		},
	}
}

// programsWithCollections are programs that change an array, a Set, a Map or two variables.
func programsWithCollections() []executedProgram {
	return []executedProgram{
		{
			name: "a set that gets its element back",
			source: `
				function program(): void { const all = new Set<number>([1]); for (const value of all) {
				all.delete(value);
				all.add(value); } }`,
			state: "all = {1}",
			ends:  false,
		},
		{
			name: "a set that grows to a limit",
			source: `
				function program(): void { const all = new Set<number>([1]); for (const value of all) {
				if (value < 9) { all.add(value + 1); } } }`,
			state: "",
			ends:  true,
		},
		{
			name: "a map that is read by its method",
			source: `
				function program(): void { const all = new Map<string, number>([["a", 1]]);
				all.forEach((value: number, key: string): void => { all.delete(key); all.set(key, value); }); }`,
			state: `all = {"a" => 1}`,
			ends:  false,
		},
		{
			name: "an array that is emptied",
			source: `
				function program(): number { const list = [3, 2, 1]; let sum = 0; while (list.length > 0) {
				sum += list.pop() ?? 0; } return sum; }`,
			state: "",
			ends:  true,
		},
		{
			name: "two values that change places",
			source: `
				function program(): number { let left = 1; let right = 2; for (const value of zeros()) {
				[left, right] = [right, left]; if (value > left) { return right; } } return 0; }`,
			state: "left = 2, right = 1",
			ends:  false,
		},
		{
			name: "the index of an assignment is read before its value",
			source: `
				function program(): number { const list = [0, 0]; let index = 0; list[index] = (index += 1);
				for (const value of zeros()) { if (list[0] === 1) { return value; } } return 0; }`,
			state: "",
			ends:  true,
		},
	}
}

// programsWithParameters are programs with values that their caller chooses.
func programsWithParameters() []executedProgram {
	return []executedProgram{
		{
			name: "a parameter decides",
			source: `
				function program(limit: number): number { for (const value of digits()) { if (value === limit) {
				return value; } }
				return 0; }`,
			state: "",
			ends:  false,
		},
		{
			name: "a parameter that decides nothing",
			source: `
				function program(source: Source): number { let sum = 0; for (const value of digits()) {
				sum = source.value + sum;
				if (value === 8) { return sum; } } return 0; }`,
			state: "",
			ends:  true,
		},
		{
			name: "an error of a getter would lead to other code",
			source: `
				function program(source: Source): number { let isDone = false; try { console.log(source.value);
				isDone = true; }
				finally { for (const value of digits()) { if (isDone) { return value; } } } return 0; }`,
			state: "",
			ends:  false,
		},
		{
			name: "the product of two bigint values",
			source: `
				function program(left: bigint, right: bigint): number { for (const value of zeros()) {
				if (value > 0) { return Number(left / right); } } return 0; }`,
			state: "a round",
			ends:  false,
		},
		{
			name: "the quotient of two bigint values can throw",
			source: `
				function program(left: bigint, right: bigint): number { let last = 0n; for (const value of zeros()) {
				last = left / right; if (value > 0) { return Number(last); } } return 0; }`,
			state: "",
			ends:  false,
		},
	}
}

// programsWithOuterCode are programs that use a function or a variable from outside of them.
func programsWithOuterCode() []executedProgram {
	return []executedProgram{
		{
			name: "an unknown function runs",
			source: `
				function program(): number { for (const value of digits()) { outside(); if (value === 3) {
				return value; } }
				return 0; }`,
			state: "",
			ends:  false,
		},
		{
			name: "a variable of the module can have every value",
			source: `
				let shared = 0; export function raise(): void { shared += 1; }
				function program(): number { for (const value of zeros()) { if (shared > value) { return value;
				} } return 0; }`,
			state: "",
			ends:  false,
		},
		{
			name: "a constant of the module",
			source: `
				const limit = 4; const steps = [1, 2]; function program(): number { let sum = 0;
				for (const step of steps) {
				for (const value of digits()) { if (value === limit) { sum += step; break; } } } return sum; }`,
			state: "",
			ends:  true,
		},
		{
			name: "a list of the module that a function changes",
			source: `
				const limits = [4]; export function raise(): void { limits[0] = 11; }
				function program(): number { for (const value of digits()) { if (value === limits[0]) { return value;
				} } return 0; }`,
			state: "",
			ends:  false,
		},
	}
}

// programsWithControlFlow are programs with an error, a label, a switch and functions.
func programsWithControlFlow() []executedProgram {
	return []executedProgram{
		{
			name: "the message of an error is not known",
			source: `
				function program(): number { try { throw new Error("stop"); } catch (error) {
				for (const value of zeros()) {
				if (error instanceof Error && error.message === "stop") { return value; } } } return 0; }`,
			state: "",
			ends:  false,
		},
		{
			name: "a loop with a label",
			source: `
				function program(): number { let sum = 0; outer: for (const left of digits()) {
				for (const right of digits()) {
				sum += left + right; if (sum > 9) { break outer; } if (right > 1) { continue outer; } } } return sum;
				}`,
			state: "",
			ends:  true,
		},
		{
			name: "a switch and a do while",
			source: `
				function program(): number { let current = 64; let seen = 0; do { switch (current % 3) {
				case 1: seen += 1; break;
				default: seen += 2; } current = Math.floor(current / 2); } while (current > 1); return seen; }`,
			state: "",
			ends:  true,
		},
		{
			name: "functions keep the variable of their round",
			source: `
				function program(): number { const made: (() => number)[] = []; for (let index = 0; index < 3;
				index += 1) {
				made.push((): number => index); } let sum = 0; for (const one of made) { sum += one(); }
				for (const value of zeros()) { if (sum === 3) { return value; } } return 0; }`,
			state: "",
			ends:  true,
		},
	}
}

// programsWithIterators are programs with an iterator that is written by hand, or with a promise.
func programsWithIterators() []executedProgram {
	return []executedProgram{
		{
			name: "a handwritten iterator that stops",
			source: `
				const three: Iterable<number> = { [Symbol.iterator](): Iterator<number> { let given = 0; return {
				next(): IteratorResult<number> { given += 1; return given > 3 ? { done: true, value: undefined } :
				{ done: false, value: given }; } }; } };
				function program(): number { let sum = 0; for (const value of three) { sum += value; } return sum; }`,
			state: "",
			ends:  true,
		},
		{
			name: "a handwritten iterator that never stops",
			source: `
				const same: Iterable<number> = { [Symbol.iterator](): Iterator<number> { return {
				next(): IteratorResult<number> { return { done: false, value: 1 }; } }; } };
				function program(): number[] { return Array.from(same); }`,
			state: "a round",
			ends:  false,
		},
		{
			name: "an await gives other code its turn",
			source: `
				let shared = 0; export function raise(): void { shared += 1; }
				async function program(): Promise<number> { shared = 0; for (const value of zeros()) {
				await undefined;
				if (shared > value) { return value; } } return 0; }`,
			state: "",
			ends:  false,
		},
		{
			name: "a loop without an end that waits for nothing",
			source: `
				async function program(): Promise<number> { let turn = 1; for (;;) { await undefined; turn = -turn;
				} }`,
			state: "turn = -1",
			ends:  false,
		},
		{
			name: "a promise that nobody waits for",
			source: `
				let turn = 0; async function later(): Promise<void> { await undefined; turn = 1; }
				function start(): Promise<void> { return later(); }
				function program(): number { turn = 0; const started = start(); for (const value of zeros()) {
				if (turn === 1) { return value; } } console.log(started); return 0; }`,
			state: "",
			ends:  false,
		},
	}
}

// TestExecution runs the function program of each module.
func TestExecution(test *testing.T) {
	test.Parallel()

	for _, current := range slices.Concat(
		programsWithReaders(),
		programsWithGenerators(),
		programsWithCollections(),
		programsWithParameters(),
		programsWithOuterCode(),
		programsWithControlFlow(),
		programsWithIterators(),
	) {
		test.Run(current.name, func(test *testing.T) {
			test.Parallel()
			current.check(test)
		})
	}
}

// check compares the run of the program with what the test expects.
func (current executedProgram) check(test *testing.T) {
	test.Helper()

	program := functionOf(test, generatorsOfRuns+current.source, "program")
	result := program.analyzer.executed(program.node)

	if result.ends != current.ends || (result.endless != nil) != (current.state != "") {
		test.Fatalf(
			"the run ends: %t, endless: %v, want ends %t and state %q",
			result.ends,
			result.endless,
			current.ends,
			current.state,
		)
	}

	if result.endless == nil {
		return
	}

	state := program.analyzer.stateText(result.endless)
	if state[:min(len(current.state), len(state))] != current.state {
		test.Errorf("the state is %q, want it to begin with %q", state, current.state)
	}
}

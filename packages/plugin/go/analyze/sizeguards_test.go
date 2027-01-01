package analyze_test

import (
	"slices"
	"strconv"
	"strings"
	"testing"

	"github.com/samchon/ttsc/packages/ttsc/driver"

	"github.com/EggProject/easter-proven-ts/packages/plugin/go/diagnostic"
	"github.com/EggProject/easter-proven-ts/packages/plugin/go/internal/testenvironment"
	"github.com/EggProject/easter-proven-ts/packages/plugin/go/settings"
	"github.com/EggProject/easter-proven-ts/packages/plugin/go/smt"
)

// The checks that a rewritten module can have for the end of a loop.
const (
	countsRounds   = "_rounds < 0) { "
	countsSteps    = "__steps(("
	copiesElements = "__elements("
	countsCallback = "__callback(("
	checksLimit    = "__limit("
	checksType     = "__typed("
	checksWalk     = "__walk("
)

// loudText is an object that adds to the list that a function reads, behind the type
// of a text.
const loudText = `
const list: number[] = [1];
const loud = { toString(): string { list.push(1); return ""; } };
`

// guardedLoop is a module and the text of the check that its emitted code has.
type guardedLoop struct {
	source, check string
}

// verifyGuards verifies which check the emitted code gets where the program does not show
// all code that can run between two elements. The proof runs without ownership, whose
// errors about the same programs say nothing about the end of a loop and would stop the
// build before the code is written.
func verifyGuards(test *testing.T, examples map[string]guardedLoop) {
	test.Helper()

	for name, example := range examples {
		test.Run(name, func(test *testing.T) {
			test.Parallel()

			result := analyzeModule(test, example.source,
				&smt.Solver{Path: testenvironment.Z3(test), Rlimit: settings.ResourceLimit}, withoutOwnership)
			if len(result.Diagnostics) != settings.EmptyLength {
				test.Fatalf("want no diagnostics, got %+v", result.Diagnostics)
			}

			verifyText(test, result.Rewritten, example.check)
		})
	}
}

// verifyText verifies that every emitted module has a text.
func verifyText(test *testing.T, rewritten map[string]string, check string) {
	test.Helper()

	for _, text := range rewritten {
		if !strings.Contains(text, check) {
			test.Errorf("the emitted module has no %q:\n%s", check, text)
		}
	}
}

// TestIteratorsWithoutAnEndAreCounted verifies what counts the steps of an iterator that
// can go on for ever, also where the loop itself runs no other code.
func TestIteratorsWithoutAnEndAreCounted(test *testing.T) {
	test.Parallel()

	verifyGuards(test, map[string]guardedLoop{
		"a write to a field": {`
export function count(from: ReadonlySet<number>, counter: { count: number }): void {
  for (const value of from) { counter.count = value; }
}`, countsRounds},
		"nothing but the steps of the iterator": {`
export function last(from: readonly number[]): number {
  let found = 0;
  for (const value of from) { if (value !== 0) { found = value; } }
  return found;
}`, countsRounds},
		"nothing but the steps of an iterator made before": {`
export function last(from: ReadonlySet<number>): number {
  const values = from.values();
  let found = 0;
  for (const value of values) { found = value; }
  return found;
}`, countsRounds},
		"a typed array": {`
export function last(from: Uint8Array): number {
  let found = 0;
  for (const value of from) { found = value; }
  return found;
}`, countsRounds},
		"a text whose length each round reads twice": {`
export function rounds(from: string): number {
  let left = from;
  let found = 0;
  while (left.length > 0) { left = left.substring(0, left.length - 1); found = (found + 1) % 5; }
  return found;
}`, checksType},
		"a callback that only assigns": {`
export function last(from: ReadonlySet<number>): number {
  let found = 0;
  from.forEach((value: number): void => { found = value; });
  return found;
}`, countsCallback},
		"yield*": {`
function* all(from: readonly number[]): Generator<number, void> { yield* from; }
export function size(from: readonly number[]): number { return [...all(from)].length; }`, countsSteps},
		"a spread in a list": {`
export function size(from: readonly number[]): number { return [...from].length; }`, copiesElements},
		"the arguments of a call": {`
export function largest(from: readonly number[]): number { return Math.max(...from); }`, copiesElements},
	})
}

// TestPatternsWithARestAreCounted verifies that a pattern with a rest element, which
// reads a value to its end, reads something that counts.
func TestPatternsWithARestAreCounted(test *testing.T) {
	test.Parallel()

	verifyGuards(test, map[string]guardedLoop{
		"a pattern with a rest": {
			`
export function size(from: readonly number[]): number { const [first, ...others] = from; return others.length; }`,
			copiesElements,
		},
		"a parameter with a rest": {`
export function size([first, ...others]: readonly number[]): number { return others.length; }`, copiesElements},
		"a nested pattern with a rest": {`
export function size(from: { readonly all: readonly number[] }): number {
  const { all: [first, ...others] } = from;
  return others.length;
}`, copiesElements},
		"a pattern with a rest in the head of a loop": {`
export function size(from: readonly (readonly number[])[]): number {
  let found = 0;
  for (const [first, ...others] of from) { found = others.length; }
  return found;
}`, copiesElements},
		"a pattern with a rest in an assignment": {`
export function size(from: { all: number[] }): number {
  let first: number | undefined = 0;
  let others: number[] = [];
  ({ all: [first, ...others] } = from);
  return others.length;
}`, copiesElements},
		"a pattern with a rest and a default value": {`
export function size(from: { all?: number[] }): number {
  let first: number | undefined = 0;
  let others: number[] = [];
  ({ all: [first, ...others] = [0] } = from);
  return others.length;
}`, copiesElements},
		"a pattern that runs code before its rest": {`
export function size(from: readonly (number | undefined)[]): number {
  const [first = Math.random(), ...others] = from;
  return others.length;
}`, countsSteps},
	})
}

// TestFunctionsThatReadIterablesAreCounted verifies that a function of the library that
// reads a value to its end gets something that counts.
func TestFunctionsThatReadIterablesAreCounted(test *testing.T) {
	test.Parallel()

	verifyGuards(test, map[string]guardedLoop{
		"Array.from": {`
export function size(from: readonly number[]): number { return Array.from(from).length; }`, copiesElements},
		"a new Set": {`
export function size(from: readonly number[]): number { return new Set(from).size; }`, copiesElements},
		"a new Map": {
			`
export function size(from: readonly (readonly [number, number])[]): number { return new Map(from).size; }`,
			copiesElements,
		},
		"a class of the project that extends Set": {`
class Own extends Set<number> {}
export function size(from: readonly number[]): number { return new Own(from).size; }`, countsSteps},
		"Object.fromEntries": {
			`
export function read(from: readonly (readonly [string, number])[]): object { return Object.fromEntries(from); }`,
			copiesElements,
		},
		"Promise.all": {`
export function wait(from: readonly number[]): void { void Promise.all(from); }`, copiesElements},
		"a write to a field in a callback": {`
export function count(from: ReadonlySet<number>, counter: { count: number }): void {
  from.forEach((value: number): void => { counter.count = value; });
}`, countsCallback},
		"a copy in a callback": {`
export function copy(from: ReadonlySet<number>, target: Set<number>): void {
  from.forEach((value: number): void => { target.add(value + 1); });
}`, countsCallback},
		"a getter in a mapper": {`
export function prices(from: readonly { readonly price: number }[]): number[] {
  return Array.from(from, (item: { readonly price: number }): number => item.price);
}`, countsSteps},
		"Array.from of a value whose type names no iterator": {`
export function copy(from: ArrayLike<number>): number[] { return Array.from(from); }`, "__indexed("},
		"the function from of a typed array": {`
export function size(from: readonly number[]): number { return Uint8Array.from(from).length; }`, copiesElements},
	})
}

// TestLimitsAreCheckedWhereOtherCodeCanRun verifies that a length in the condition of a loop
// is checked where other code can run in it.
func TestLimitsAreCheckedWhereOtherCodeCanRun(test *testing.T) {
	test.Parallel()

	verifyGuards(test, map[string]guardedLoop{
		"a write to a field beside an index": {`
export function count(from: readonly number[], counter: { count: number }): void {
  for (let index = 0; index < from.length; index++) { counter.count = index; }
}`, checksLimit},
		"a field that is read by a written name": {`
export function read(from: { readonly count: number }): number {
  let last = 0;
  for (let index = 0; index < 3; index++) { last = from["count"]; }
  return last;
}`, ""},
		"a read of an element beside an index": {`
export function sum(from: readonly number[]): number {
  let found = 0;
  for (let index = 0; index < from.length; index++) { found = from[index] ?? 0; }
  return found;
}`, checksLimit},
	})
}

// TestGivenFunctionsMayAddSomeElements verifies what counts the elements that a function from
// outside adds to the list, the Set or the Map of a loop.
func TestGivenFunctionsMayAddSomeElements(test *testing.T) {
	test.Parallel()

	added := strconv.Itoa(settings.AddedRoundsLimit)

	verifyGuards(test, map[string]guardedLoop{
		"a traversal": {`
export function each(from: readonly number[], visit: (value: number) => void): void {
  for (const value of from) { visit(value); }
}`, " + " + added + ", "},
		"an index": {`
export function each(from: readonly number[], visit: (value: number) => void): void {
  for (let index = 0; index < from.length; index++) { visit(index); }
}`, "__most("},
		"a list that every round shortens": {`
export function each(from: number[], visit: (value: number) => void): void {
  let value = from.pop();
  while (value !== undefined) { visit(value); value = from.pop(); }
}`, ".length + " + added},
		"a Set that every round shortens": {`
export function each(from: Set<number>, visit: (value: number) => void): void {
  while (from.size > 0) {
    const [key] = from;
    if (key === undefined) { break; }
    from.delete(key);
    visit(key);
  }
}`, "_value + " + added},
	})
}

// TestTextsAreCheckedWhereOtherCodeCanRun verifies that a text is checked where an object of
// another program behind its type could run.
func TestTextsAreCheckedWhereOtherCodeCanRun(test *testing.T) {
	test.Parallel()

	verifyGuards(test, map[string]guardedLoop{
		"an object behind a text that is searched": {`
export function count(value: unknown): number {
  const text = value as string;
  let position = -1;
  while ((position = text.indexOf(" ", position + 1)) !== -1) {}
  return position;
}`, checksType},
		"an object behind a text that an expression searches": {`
export function count(value: unknown): number {
  const text = value as string;
  const word = /[a-z]+/g;
  let count = 0;
  for (let found = word.exec(text); found !== null; found = word.exec(text)) { count += 1; }
  return count;
}`, checksType},
		"an object behind a text whose letters are read": {`
export function count(text: string, counter: { count: number }): void {
  for (const letter of text) { counter.count = letter.length; }
}`, checksType},
		"an object behind a text in a log": {loudText + `
function read(from: readonly number[], name: string): void {
  for (const value of from) { console.log("%s", name, value); }
}
export function run(): void { read(list, loud as unknown as string); }`, countsRounds},
		"an object behind a text in a template": {loudText + `
function read(from: readonly number[], name: string): string {
  let text = "";
  for (const value of from) { text = ` + "`${name}${value}`" + `; }
  return text;
}
export function run(): string { return read(list, loud as unknown as string); }`, countsRounds},
		"an object behind a text in two steps": {loudText + `
function read(from: readonly number[], name: string): string {
  let text = "";
  for (const value of from) { text = ` + "`${name}${value}`" + `; }
  return text;
}
export function run(): string { const hidden: unknown = loud; return read(list, hidden as string); }`, countsRounds},
		"an object behind a text beside an index": {loudText + `
function read(from: readonly number[], name: string): void {
  for (let index = 0; index < from.length; index++) { console.log("%s", name, index); }
}
export function run(): void { read(list, loud as unknown as string); }`, checksLimit},
	})
}

// TestLoopsWithoutOtherCodeAreNotChecked verifies that a loop gets no check when no
// other code can reach what it reads, or when none runs in it.
func TestLoopsWithoutOtherCodeAreNotChecked(test *testing.T) {
	test.Parallel()

	result := analyzeResult(test, `
export function own(counter: { count: number }): void {
  for (const value of [1, 2, 3]) { counter.count = value; }
}
export function text(name: string): string {
  let result = "";
  for (const part of name) { result = part; }
  return result;
}
export function given(...from: readonly number[]): number {
  let found = 0;
  for (const value of from) { found = value; }
  return found + [...from].length;
}
export function rest(...[first, ...others]: readonly number[]): number { return others.length; }
`)
	if len(result.Diagnostics) != settings.EmptyLength {
		test.Fatalf("want no diagnostics, got %+v", result.Diagnostics)
	}

	for _, rewritten := range result.Rewritten {
		for _, check := range []string{
			countsRounds, countsSteps, copiesElements, countsCallback, checksLimit, checksType,
		} {
			if strings.Contains(rewritten, check) {
				test.Errorf("the emitted module has %q:\n%s", check, rewritten)
			}
		}
	}
}

// verifyUnproven verifies that every module is CP200.
func verifyUnproven(test *testing.T, sources map[string]string) {
	test.Helper()

	for name, source := range sources {
		test.Run(name, func(test *testing.T) {
			test.Parallel()

			result := analyzeModule(test, source,
				&smt.Solver{Path: testenvironment.Z3(test), Rlimit: settings.ResourceLimit}, withoutOwnership)
			isUnproven := func(found driver.Diagnostic) bool { return found.Code == int32(diagnostic.Unproven) }

			if !slices.ContainsFunc(result.Diagnostics, isUnproven) {
				test.Errorf("want CP200, got %+v", result.Diagnostics)
			}
		})
	}
}

// TestLoopsWithoutAPlaceForTheCheckAreNotProven verifies that a loop in which other code
// can run stays CP200 where the emitted code cannot count and where a limit is read in a
// way that has no check.
func TestLoopsWithoutAPlaceForTheCheckAreNotProven(test *testing.T) {
	test.Parallel()

	verifyUnproven(test, map[string]string{
		"a pattern with a rest behind which code runs": `
export function size([first, ...others]: readonly number[], count: number = Math.random()): number {
  return others.length + count;
}`,
		"a pattern with a rest beside further parameters of a generator": `
export function* sizes([first, ...others]: readonly number[], ...more: readonly number[]): Generator<number, void> {
  yield others.length;
}
export function size(from: readonly number[]): number { return [...sizes(from)].length; }`,
		"a nested pattern with a rest behind which code runs": `
export function size(from: { readonly all: readonly number[]; readonly count?: number }): number {
  const { all: [first, ...others], count = Math.random() } = from;
  return others.length + count;
}`,
		"an endless spread in the default value of a parameter": `
function* endless(): Generator<number, void> { while (true) { yield 1; } }
export function size(all: readonly number[] = [...endless()]): number { return all.length; }`,
		"an iterator made before the loop": `
export function count(from: ReadonlySet<number>, counter: { count: number }): void {
  const values = from.values();
  for (const value of values) { counter.count = value; }
}`,
		"a limit that a function reads": `
function size(from: readonly number[]): number { return from.length; }
export function count(from: readonly number[], counter: { count: number }): void {
  for (let index = 0; index < size(from); index++) { counter.count = index; }
}`,
	})
}

// TestTwoReadsOfOneValueAreTwoAnswers verifies that two reads of one value count as two answers
// where other code can run between them.
func TestTwoReadsOfOneValueAreTwoAnswers(test *testing.T) {
	test.Parallel()

	verifyUnproven(test, map[string]string{
		"a length that is read by two names": `
export function count(from: readonly number[]): void {
  const other = from;
  let index = 0;
  while (index < from.length) { if (index < other.length) { index += 1; } }
}`,
		"a field that is read twice": `
export function count(flag: { readonly on: boolean }): void {
  let index = 0;
  while (flag.on && index < 5) { if (flag.on) { index += 1; } }
}`,
		"a field that decides both steps": `
export function count(flag: { readonly on: boolean }): void {
  let index = 0;
  while (index < 5) { if (flag.on) { index += 1; } if (!flag.on) { index += 1; } }
}`,
		"an element that is taken away": `
export function count(from: readonly number[]): void {
  let index = 0;
  while (index < from.length) { if (from[index] !== undefined) { index += 1; } }
}`,
		"a first element that is taken away": `
export function count(from: readonly number[]): void {
  let index = 0;
  while (index < from.length) { if (from[0] !== undefined) { index += 1; } }
}`,
	})
}

// TestAListThatIsGivenTwiceIsFound verifies that a list that the program itself gives twice is
// found.
func TestAListThatIsGivenTwiceIsFound(test *testing.T) {
	test.Parallel()

	verifyUnproven(test, map[string]string{
		"one list twice": `
export function copy(values: readonly number[], target: number[]): void {
  for (const value of values) { target.push(value); }
}
export function run(list: number[]): void { copy(list, list); }`,
		"one list twice through another name": `
export function copy(values: readonly number[], target: number[]): void {
  for (const value of values) { target.push(value); }
}
const tools = { copy };
export function run(list: number[]): void { tools.copy(list, list); }`,
		"a list that a getter of an earlier call names": `
let kept: { readonly price: number } = { price: 0 };
function fill(values: readonly number[], target: number[]): number {
  const before = kept;
  kept = { get price(): number { target.push(1); return 1; } };
  const all = Array.from(values, (value: number): number => value + before.price);
  return all.length;
}
export function run(): void {
  const first: number[] = [1];
  fill([1], first);
  fill(first, [1]);
}`,
		"a parameter that gets the other list": `
export function copy(values: readonly number[], target: number[]): void {
  values = target;
  for (const value of values) { target.push(value); }
}`,
	})
}

// TestPagesAreMeasuredWhileALoopRuns verifies the check of each loop that goes through a collection
// or along the nodes of a page, which other code can make longer.
func TestPagesAreMeasuredWhileALoopRuns(test *testing.T) {
	test.Parallel()

	verifyGuards(test, map[string]guardedLoop{
		"the elements of a class, which can grow": {`
export function mark(node: Element): void {
  for (const item of node.getElementsByClassName("a")) {
    const made = document.createElement("li"); made.className = "a"; item.after(made);
  }
}`, countsRounds},
		"a callback for each header": {`
export function show(headers: Headers): void {
  headers.forEach((value: string, name: string): void => { console.log(name, value); });
}`, countsCallback},
		"an index over the children": {`
export function show(node: Element): void {
  for (let index = 0; index < node.children.length; index += 1) { console.log(node.children[index]?.id); }
}`, checksLimit},
		"a storage": {`
export function show(): void {
  for (let index = 0; index < localStorage.length; index += 1) { console.log(localStorage.key(index)); }
}`, checksLimit},
		"the first child again and again": {`
export function clear(node: Element): void { while (node.firstChild) { node.firstChild.remove(); } }`, checksLimit},
		"the rows of a table": {
			`
export function clear(table: HTMLTableElement): void { while (table.rows.length > 1) { table.deleteRow(1); } }`,
			checksLimit,
		},
		"children up to a number": {
			`
export function fill(node: Element): void {
  while (node.children.length < 5) { node.append(document.createElement("i")); }
}`,
			checksLimit,
		},
		"the parents of a node": {`
export function climb(node: Element): void {
  let current: Element | null = node;
  while (current !== null) { console.log(current.id); current = current.parentElement; }
}`, checksWalk},
	})
}

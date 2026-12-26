package analyze_test

import (
	"strings"
	"testing"

	"github.com/EggProject/easter-proven-ts/packages/plugin/go/diagnostic"
	"github.com/EggProject/easter-proven-ts/packages/plugin/go/internal/testenvironment"
	"github.com/EggProject/easter-proven-ts/packages/plugin/go/settings"
	"github.com/EggProject/easter-proven-ts/packages/plugin/go/smt"
)

// The checks that a rewritten module can have for the end of a loop.
const (
	countsRounds   = "_rounds < 0) { "
	countsSteps    = "__steps(("
	countsCallback = "__callback(("
	checksLimit    = "__limit("
	checksType     = "__typed("
)

// loudText is an object that adds to the list that a function reads, behind the type
// of a text.
const loudText = `
const list: number[] = [1];
const loud = { toString(): string { list.push(1); return ""; } };
`

// TestLoopsAreCheckedWhereOtherCodeCanRun verifies which check the emitted code gets
// where the program does not show all code that can run between two elements. The proof
// runs without ownership, whose errors about the same programs say nothing about the
// end of a loop and would stop the build before the code is written.
func TestLoopsAreCheckedWhereOtherCodeCanRun(test *testing.T) {
	test.Parallel()

	for name, example := range map[string]struct{ source, check string }{
		"a write to a field": {`
export function count(from: ReadonlySet<number>, counter: { count: number }): void {
  for (const value of from) { counter.count = value; }
}`, countsRounds},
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
	} {
		test.Run(name, func(test *testing.T) {
			test.Parallel()

			result := analyzeModule(test, example.source,
				&smt.Solver{Path: testenvironment.Z3(test), Rlimit: settings.ResourceLimit}, withoutOwnership)
			if len(result.Diagnostics) != settings.EmptyLength {
				test.Fatalf("want no diagnostics, got %+v", result.Diagnostics)
			}

			for _, text := range result.Rewritten {
				if !strings.Contains(text, example.check) {
					test.Errorf("the emitted module has no %q:\n%s", example.check, text)
				}
			}
		})
	}
}

// TestLoopsWithoutOtherCodeAreNotChecked verifies that a loop gets no check when no
// other code can reach what it reads, or when none runs in it.
func TestLoopsWithoutOtherCodeAreNotChecked(test *testing.T) {
	test.Parallel()

	result := analyzeResult(test, `
export function own(counter: { count: number }): void {
  for (const value of [1, 2, 3]) { counter.count = value; }
}
export function last(from: readonly number[]): number {
  let found = 0;
  for (const value of from) { if (value !== 0) { found = value; } }
  return found;
}
export function text(name: string): string {
  let result = "";
  for (const part of name) { result = part; }
  return result;
}
`)
	if len(result.Diagnostics) != settings.EmptyLength {
		test.Fatalf("want no diagnostics, got %+v", result.Diagnostics)
	}

	for _, rewritten := range result.Rewritten {
		for _, check := range []string{countsRounds, countsSteps, countsCallback, checksLimit, checksType} {
			if strings.Contains(rewritten, check) {
				test.Errorf("the emitted module has %q:\n%s", check, rewritten)
			}
		}
	}
}

// TestLoopsWithoutAPlaceForTheCheckAreNotProven verifies that a loop in which other code
// can run stays CP200 where the emitted code cannot count and where a limit is read in a
// way that has no check, that two reads of one value count as two answers, and that a
// list that the program itself gives twice is found.
func TestLoopsWithoutAPlaceForTheCheckAreNotProven(test *testing.T) {
	test.Parallel()

	for name, source := range map[string]string{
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
	} {
		test.Run(name, func(test *testing.T) {
			test.Parallel()

			result := analyzeModule(test, source,
				&smt.Solver{Path: testenvironment.Z3(test), Rlimit: settings.ResourceLimit}, withoutOwnership)
			for _, found := range result.Diagnostics {
				if found.Code == int32(diagnostic.Unproven) {
					return
				}
			}

			test.Errorf("want CP200, got %+v", result.Diagnostics)
		})
	}
}

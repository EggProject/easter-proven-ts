package analyze_test

import (
	"fmt"
	"slices"
	"testing"

	"github.com/EggProject/easter-proven-ts/packages/plugin/go/analyze"
	"github.com/EggProject/easter-proven-ts/packages/plugin/go/internal/testenvironment"
	"github.com/EggProject/easter-proven-ts/packages/plugin/go/settings"
	"github.com/EggProject/easter-proven-ts/packages/plugin/go/smt"
)

// everyCheckedForm has a function for each form of a runtime check, some of them
// right and some wrong.
const everyCheckedForm = `
interface Node { readonly price: PositiveOrZeroNumber; readonly next?: Node }
type Choice = { readonly kind: "one"; readonly one: number } | { readonly kind: "two"; readonly two: string };
class Counter {
  private count: PositiveOrZeroNumber = 0;
  constructor(start: PositiveOrZeroNumber) { this.count = start; }
  get value(): PositiveOrZeroNumber { return this.count; }
  set value(next: number) { this.count = next; }
  lower(): PositiveOrZeroNumber { return this.count - 1; }
}
export const counter = new Counter(1);
export function scalar(total: number): PositiveOrZeroNumber { return total; }
export const arrow = (total: PositiveOrZeroNumber): PositiveOrZeroNumber => total - 1;
export function members(node: Node): PositiveOrZeroNumber { return node.next?.price ?? -1; }
export function list(prices: readonly PositiveOrZeroNumber[]): readonly PositiveOrZeroNumber[] { return prices; }
export function tuple(pair: readonly [PositiveOrZeroNumber, string]): number { return pair[0]; }
export function choice(value: Choice): string { return value.kind === "one" ? "one" : value.two; }
export function tables(map: ReadonlyMap<string, PositiveOrZeroNumber>, set: ReadonlySet<number>): number {
  return map.size + set.size;
}
export async function later(total: number): Promise<PositiveOrZeroNumber> { return total; }
export function* several(total: number): Generator<number, void, unknown> { yield total; }
export function given(total: PositiveOrZeroNumber = -1): PositiveOrZeroNumber { return total; }
export function rest(...totals: readonly PositiveOrZeroNumber[]): number { return totals.length; }
export function unwritten(total: number) { return total; }
interface Tree { readonly children: readonly Tree[]; }
export function count(tree: Tree): number {
  let nodes = 1;
  for (const child of tree.children) { nodes += count(child); }
  return nodes;
}
export function countedWrong(): number {
  const children: Tree[] = [];
  const tree: Tree = { children };
  children.push(tree);
  return count(tree);
}
export function filled(from: readonly number[], box: { value: number }): void {
  for (const value of from) { box.value = value; }
}
export function indexed(from: readonly number[], box: { value: number }): void {
  for (let index = 0; index < from.length; index++) { box.value = index; }
}
export function endless(from: number[]): void { for (const value of from) { from.push(value); } }
export function waiting(state: { done: boolean }): void { while (!state.done) { } }
`

// TestARunWithoutRuntimeChecksReportsTheSame verifies that ttsc check, which writes
// nothing, reports what ttsc build reports.
func TestARunWithoutRuntimeChecksReportsTheSame(test *testing.T) {
	test.Parallel()

	solver := &smt.Solver{Path: testenvironment.Z3(test), Rlimit: settings.ResourceLimit}
	source := libraryImport + everyCheckedForm
	building := analyzeModule(test, source, solver)
	checking := analyzeModule(test, source, solver, (*analyze.Analyzer).WithoutRuntimeChecks)

	if built, checked := placesAndMessages(building), placesAndMessages(checking); !slices.Equal(built, checked) {
		test.Errorf("want the same diagnostics, got\n%s\nand\n%s", built, checked)
	}

	if len(building.Diagnostics) == settings.EmptyLength || len(building.Rewritten) == settings.EmptyLength {
		test.Error("want a program with diagnostics and runtime checks")
	}

	if len(checking.Rewritten) != settings.EmptyLength {
		test.Errorf("want no rewritten file, got %v", checking.Rewritten)
	}
}

// placesAndMessages returns the place and the text of each diagnostic.
func placesAndMessages(result *analyze.Result) []string {
	texts := make([]string, settings.EmptyLength, len(result.Diagnostics))
	for _, one := range result.Diagnostics {
		texts = append(texts, fmt.Sprintf("%s:%d:%d: %s", one.File, one.Line, one.Column, one.Message))
	}

	return texts
}

package analyze_test

import (
	"slices"
	"strings"
	"testing"

	"github.com/EggProject/easter-proven-ts/packages/plugin/go/internal/testenvironment"
	"github.com/EggProject/easter-proven-ts/packages/plugin/go/settings"
	"github.com/EggProject/easter-proven-ts/packages/plugin/go/smt"
)

// projectMessages are the messages of the errors of a virtual project.
func projectMessages(test *testing.T, modules []moduleFile) []string {
	test.Helper()

	solver := &smt.Solver{Path: testenvironment.Z3(test), Rlimit: settings.ResourceLimit}

	diagnostics := analyzeModules(test, modules, solver).Diagnostics
	messages := make([]string, settings.EmptyLength, len(diagnostics))

	for _, reported := range diagnostics {
		if reported.IsError() {
			messages = append(messages, reported.Message)
		}
	}

	return messages
}

// sharedModules store an item through three files that import one another in
// a circle, and use it afterwards.
func sharedModules() []moduleFile {
	return []moduleFile{
		{name: mainModule, text: libraryImport + `
import { first } from "./first";
import { item } from "./shared";
export interface Item { price: PositiveOrZeroNumber }
export function use(): number { const own: Item = { price: 1 }; first(own, 3); return own.price; }
export function give(): Item { return item; }
`},
		{name: "first.ts", text: `
import type { Item } from "./main";
import { second } from "./second";
export function first(item: Item, count: number): void { second(item, count); }
`},
		{name: "second.ts", text: `
import type { Item } from "./main";
import { first } from "./first";
import { keep } from "./shared";
export function second(item: Item, count: number): void {
  if (count > 0) { first(item, count - 1); } else { keep(item); }
}
`},
		{name: "shared.ts", text: `
import type { Item } from "./main";
export const item: Item = { price: 1 };
let last: Item = item;
export function keep(kept: Item): void { last = kept; }
export function lastPrice(): number { return last.price; }
`},
	}
}

// TestEffectsDoNotDependOnTheOrderOfFiles verifies that the diagnostics are
// the same for every order of the files, although the functions of two files
// call each other, and that a variable another file declares belongs to its
// module like one of the same file.
func TestEffectsDoNotDependOnTheOrderOfFiles(test *testing.T) {
	test.Parallel()

	baseline := projectMessages(test, sharedModules())
	slices.Sort(baseline)
	expectMessages(
		test,
		baseline,
		"[CP200] Contract not proven for return value of give",
		"[CP200] End not proven for the recursion",
		"[CP401] own is used after it was moved into parameter item of first at src/main.ts:6, "+
			"which stores it at src/shared.ts:5",
		"[CP403] item is returned: item is declared outside this function",
	)

	for offset := range sharedModules() {
		reversed := sharedModules()
		reversed = append(reversed[offset:], reversed[:offset]...)
		slices.Reverse(reversed)

		messages := projectMessages(test, reversed)
		slices.Sort(messages)

		if !slices.Equal(messages, baseline) {
			test.Errorf("another order of the files changed the diagnostics:\n%q\nwant:\n%q", messages, baseline)
		}
	}
}

// TestEffectsDoNotDependOnTheOrderOfDeclarations verifies the same for the order
// of the functions of one file that call each other.
func TestEffectsDoNotDependOnTheOrderOfDeclarations(test *testing.T) {
	test.Parallel()

	declarations := []string{
		"let last: Item | undefined = undefined;",
		"export function use(): number { const own: Item = { price: 1 }; first(own, 3); return own.price; }",
		"function first(item: Item, count: number): void { second(item, count); }",
		"function second(item: Item, count: number): void { if (count > 0) { third(item, count); } }",
		"function third(item: Item, count: number): void { " +
			"if (count > 1) { first(item, count - 1); } else { last = item; } }",
	}

	for offset := range declarations {
		ordered := append(slices.Clone(declarations[offset:]), declarations[:offset]...)

		for _, source := range [][]string{ordered, reversedLines(ordered)} {
			// The numbers can be Infinity, and the message names the function that stands first.
			messages := analyzeSource(test, ownershipTypes+strings.Join(source, "\n"))
			slices.Sort(messages)
			expectMessages(
				test, messages,
				"[CP200] End not proven for the recursion ",
				"[CP401] own is used after it was moved into parameter item of first at src/main.ts:",
			)
		}
	}
}

func reversedLines(lines []string) []string {
	reversed := slices.Clone(lines)
	slices.Reverse(reversed)

	return reversed
}

// TestSpreadListOfAScript verifies that the length of a constant is not known where another
// file can change it: a file that is no module shares its constants.
func TestSpreadListOfAScript(test *testing.T) {
	test.Parallel()

	messages := strings.Join(projectMessages(test, []moduleFile{
		{name: "changes.ts", text: "(values as unknown as number[]).push(3);\n"},
		{name: mainModule, text: `
type Condition = import("@easter-proven-ts/types").PositiveOrZeroNumber;
interface Thing { price: number }
const values: [number, number] = [1, 2];
let kept: Thing | undefined;
function store(first: number, second: number, third: Thing | number, fourth?: Thing): void { kept = fourth; }
function use(): Condition {
  const last: { price: Condition } = { price: 1 };
  store(...values, last);
  if (kept !== undefined) { kept.price = -5; }
  return last.price;
}
`},
	}), lineEnd)
	if !strings.Contains(messages, "last is used after it was moved") {
		test.Errorf("the argument is not followed to the last parameter: %s", messages)
	}
}

// TestAKeyIsNamedInEachFile verifies that a wrong type predicate in a file that imports a
// key counts for this file and for the name that it stands with, and for no other,
// whichever of them is asked first.
func TestAKeyIsNamedInEachFile(test *testing.T) {
	test.Parallel()

	const (
		imports   = `import { key, key as used, type Order } from "./key";` + lineEnd
		predicate = `function isDiscount(name: string): name is "discount" { return name !== ""; }` + lineEnd
		right     = `export function right(order: Order): void { order[key] = 1; }` + lineEnd
		renamed   = `export function right(order: Order): void { order[used] = 1; }` + lineEnd
		wrong     = `export function wrong(order: Order): void { if (isDiscount(key)) { order[key] = -1; } }` + lineEnd
	)

	declaring := moduleFile{name: "key.ts", text: `
import type { NegativeNumber, PositiveOrZeroNumber } from "@easter-proven-ts/types";
export interface Order { discount: number; price: PositiveOrZeroNumber; debt: NegativeNumber }
export const key: "discount" | "price" = "price";
`}
	ownWrite := `export function own(order: Order): void { order[key] = 1; }` + lineEnd
	asking := moduleFile{name: declaring.name, text: declaring.text + ownWrite}
	// Neither of the two files imports the other, so the project lists them in this order.
	rightFile := moduleFile{name: "right.ts", text: imports + right}
	wrongFile := moduleFile{name: mainModule, text: imports + predicate + wrong}

	for name, modules := range map[string][]moduleFile{
		"the declaring file":   {asking, wrongFile},
		"the right file first": {declaring, rightFile, wrongFile},
		"the wrong file first": {declaring, wrongFile, rightFile},
		"the right name first": {declaring, {name: mainModule, text: imports + predicate + renamed + wrong}},
		"the wrong name first": {declaring, {name: mainModule, text: imports + predicate + wrong + renamed}},
	} {
		test.Run(name, func(test *testing.T) {
			test.Parallel()
			expectMessages(test, projectMessages(test, modules), "value assigned to order[key] in wrong")
		})
	}
}

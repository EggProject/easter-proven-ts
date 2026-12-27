package analyze_test

import (
	"fmt"
	"slices"
	"strings"
	"testing"

	"github.com/EggProject/easter-proven-ts/packages/plugin/go/settings"
)

// outsideModule declares code outside the project.
const outsideModule = "outside.d.ts"

// largeType declares a function whose result has parts up to the given number, each
// with a type of its own and a member that can be a getter.
func largeType(last int) string { return typeOfParts("Part%d", last) }

// typeOfParts is largeType with every part written in the given way.
func typeOfParts(part string, last int) string {
	var types, members strings.Builder

	for number := settings.EmptyLength; number <= last; number++ {
		fmt.Fprintf(&types, "export interface Part%d { readonly value%d: number }\n", number, number)
		fmt.Fprintf(&members, "readonly part%d: "+part+"; ", number, number)
	}

	return types.String() + "export declare function computed(compute: () => number): { " + members.String() + "};\n"
}

// getterAfter is a program that reads a getter of the last part of the type.
func getterAfter(last int) string {
	return fmt.Sprintf(`
import { computed, type Part%[1]d } from "./outside";
interface Item { price: number }
const shared: Item = { price: 5 };
export const made = computed((): number => { shared.price = 0; return 1; });
function run(part: Part%[1]d): number { return part.value%[1]d; }
export function wrong(product: Item, part: Part%[1]d): PositiveOrZeroNumber {
	if (product.price !== 5) { return 0; }
	const read: number = run(part);
	return read === 0 ? 0 : product.price - 5;
}
`, last)
}

// resultOfKept is what a diagnostic for the function kept names.
const resultOfKept = "return value of kept"

// TestGetterInALargeTypeIsRead verifies that a getter of an object of a package
// ends the facts, however many types stand before it: within the search, and
// after the search has ended.
func TestGetterInALargeTypeIsRead(test *testing.T) {
	test.Parallel()

	const (
		many     = settings.MaximumSearchedTypes + settings.MaximumSearchedTypes
		alone    = "Part%d"
		inArrays = "ReadonlyArray<ReadonlyArray<Part%d>>"
	)

	for name, large := range map[string]struct {
		part string
		last int
	}{
		"a small type":      {part: alone, last: settings.MaximumPathSteps},
		"within the search": {part: alone, last: many},
		"beyond the search": {part: alone, last: settings.MaximumBroughtTypes + many},
		"inside arrays":     {part: inArrays, last: many},
		"inside an alias":   {part: "Readonly<Part%d>", last: many},
	} {
		test.Run(name, func(test *testing.T) {
			test.Parallel()

			messages := strings.Join(projectMessages(test, []moduleFile{
				{name: outsideModule, text: typeOfParts(large.part, large.last)},
				{name: mainModule, text: libraryImport + getterAfter(large.last)},
			}), lineEnd)
			if !strings.Contains(messages, "return value of wrong") {
				test.Errorf("the getter is not seen: %s", messages)
			}
		})
	}
}

// TestLengthOfAnArrayRunsNothing verifies that the length of an array keeps the facts when the search for the
// getters of packages has ended.
func TestLengthOfAnArrayRunsNothing(test *testing.T) {
	test.Parallel()

	expectMessages(test, slices.DeleteFunc(projectMessages(test, []moduleFile{
		{name: outsideModule, text: largeType(settings.MaximumBroughtTypes)},
		{name: mainModule, text: libraryImport + `
import { computed } from "./outside";
interface Item { price: number }
const shared: Item = { price: 5 };
export const made = computed((): number => { shared.price = 0; return 1; });
function size(list: number[]): number { return list.length; }
export function kept(prices: Item[], list: number[]): PositiveOrZeroNumber {
	if (prices.length !== 5) { return 0; }
	const read: number = size(list);
	return read === 0 ? 0 : prices.length - 5;
}
`},
	}), func(message string) bool { return strings.Contains(message, `import of "./outside"`) }),
		"[CP200] End not proven for computed(")
}

// growingBox starts a type that is another one at every step.
const growingBox = "interface Box<Value> { readonly value: Value; "

// TestTypeThatGrowsEndsTheFacts verifies that a type of a package with a new type
// at every step gives a diagnostic, and that its search ends.
func TestTypeThatGrowsEndsTheFacts(test *testing.T) {
	test.Parallel()

	for name, declared := range map[string]string{
		"itself": `interface Box<Value> { readonly value: Value; readonly next: Box<Box<Value>> }`,
		"a tuple": `interface Box<Value> { readonly value: Value; readonly next: Box<
  Value extends readonly unknown[] ? [...Value, number] : [number]> }`,
		"a tuple of an alias": `type Box<Value> = { readonly next: Box<
  Value extends readonly unknown[] ? [...Value, number] : [number]> }`,
		"a tuple inside a tuple": `type Box<Value> = { readonly next: Box<
  Value extends [readonly unknown[]] ? [[...Value[0], number]] : [[number]]> }`,
		"a union of texts": growingBox +
			"readonly next: Box<Value extends string ? Value | `a${Value}` : \"a\"> }",
		"a template": growingBox +
			"readonly next: Box<Value extends string ? `${Value}${number}` : `${number}`> }",
		"a text": growingBox +
			"readonly next: Box<Value extends string ? `a longer part of a text ${Value}` : \"a\"> }",
		"a text that doubles": growingBox +
			"readonly next: Box<Value extends string ? `${Value}${Value}` : \"a\"> }",
		"the text of a template": growingBox +
			"readonly next: Box<Value extends string ? `${Value} a longer part of a text` : `${number}`> }",
		"a type that doubles": `type Box<Value> = { readonly next: Box<
  Value extends unknown ? [Value] | { a: Value } : never> }`,
		"a union": `interface Box<Value> { readonly value: Value; readonly next: Box<Value | Value[]> }`,
	} {
		test.Run(name, func(test *testing.T) {
			test.Parallel()

			messages := strings.Join(projectMessages(test, []moduleFile{
				{name: outsideModule, text: declared + `
export declare function box(compute: () => number): Box<number>;
`},
				{name: mainModule, text: libraryImport + `
import { box } from "./outside";
interface Item { price: number }
const shared: Item = { price: 5 };
export const made = box((): number => { shared.price = 0; return 1; });
function read(product: Item): number { return product.price; }
export function kept(product: Item): PositiveOrZeroNumber {
	if (product.price !== 5) { return 0; }
	const price: number = read(product);
	return price === 0 ? 0 : product.price - 5;
}
`},
			}), lineEnd)
			if !strings.Contains(messages, resultOfKept) {
				test.Errorf("the search did not end: %s", messages)
			}
		})
	}
}

// TestTypeTheCheckerDoesNotKnow verifies that a part of a type that is unknown
// to the checker, because its package is not installed, ends no fact unless the
// project reads a member of it.
func TestTypeTheCheckerDoesNotKnow(test *testing.T) {
	test.Parallel()

	for read, reported := range map[string]bool{`other.count`: false, `socket.port`: true} {
		test.Run(read, func(test *testing.T) {
			test.Parallel()

			messages := strings.Join(projectMessages(test, []moduleFile{
				{name: outsideModule, text: `// @ts-nocheck
export interface Client { readonly socket: import("a-package-that-is-missing").Socket; readonly name: string }
export declare function client(compute: () => number): Client;
`},
				{name: mainModule, text: libraryImport + `
import { client } from "./outside";
interface Item { price: number }
const shared: Item = { price: 5 };
const other = { count: 1 };
const { socket } = client((): number => { shared.price = 0; return 1; });
export function kept(product: Item): PositiveOrZeroNumber {
	if (product.price !== 5) { return 0; }
	const seen: unknown = ` + read + `;
	return seen === 0 ? 0 : product.price - 5;
}
`},
			}), lineEnd)
			if strings.Contains(messages, resultOfKept) != reported {
				test.Errorf("want the diagnostic %t, got: %s", reported, messages)
			}
		})
	}
}

// TestSpreadOfAnUnknownValueOfAPackageEndsTheFacts verifies that a spread of a
// value of type any, the only one a package gives, can run a getter.
func TestSpreadOfAnUnknownValueOfAPackageEndsTheFacts(test *testing.T) {
	test.Parallel()

	for spread, reported := range map[string]bool{`{ ...socket }`: true, `{ ...other }`: false} {
		messages := strings.Join(projectMessages(test, []moduleFile{
			{name: outsideModule, text: `// @ts-nocheck
export declare function load(compute: () => number): any;
`},
			{name: mainModule, text: libraryImport + `
import { load } from "./outside";
const shared = { price: 5 };
const other = { count: 1 };
const socket = load((): number => { shared.price = 0; return 1; });
export function kept(product: { price: number }): PositiveOrZeroNumber {
	if (product.price !== 5) { return 0; }
	const copy: unknown = ` + spread + `;
	return copy === 0 ? 0 : product.price - 5;
}
`},
		}), lineEnd)
		if strings.Contains(messages, resultOfKept) != reported {
			test.Errorf("%s: want the diagnostic %t, got: %s", spread, reported, messages)
		}
	}
}

// TestGetterUnderAnIndexSignature verifies that a package can put a getter under every name
// that an index signature shows, and into the objects under these names.
func TestGetterUnderAnIndexSignature(test *testing.T) {
	test.Parallel()

	const (
		entry   = "Entry"
		numbers = "Record<string, number>"
		value   = "return given.value;"
	)

	for name, program := range map[string]struct{ result, parameter, read string }{
		"a value under a text":   {result: "{ readonly [name: string]: Entry }", parameter: entry, read: value},
		"a value under a number": {result: "{ readonly [position: number]: Entry }", parameter: entry, read: value},
		"a value in a Record":    {result: "Readonly<Record<string, Entry>>", parameter: entry, read: value},
		"a value in two of them": {result: "Record<string, { [name: string]: Entry }>", parameter: entry, read: value},
		"the signature":          {result: numbers, parameter: numbers, read: "return given.first ?? 1;"},
		"a name in brackets":     {result: numbers, parameter: numbers, read: `return given["first"] ?? 1;`},
		"a spread":               {result: numbers, parameter: numbers, read: "const copy = { ...given }; return 1;"},
	} {
		test.Run(name, func(test *testing.T) {
			test.Parallel()

			messages := strings.Join(projectMessages(test, []moduleFile{
				{name: outsideModule, text: `
export interface Entry { readonly value: number }
export declare function computed(compute: () => number): ` + program.result},
				{name: mainModule, text: libraryImport + `
import { computed, type Entry } from "./outside";
interface Item { price: number }
const shared: Item = { price: 5 };
export const made = computed((): number => { shared.price = 0; return 1; });
export function known(entry: Entry): Entry { return entry; }
function run(given: ` + program.parameter + "): number { " + program.read + ` }
export function wrong(product: Item, given: ` + program.parameter + `): PositiveOrZeroNumber {
	if (product.price !== 5) { return 0; }
	const read: number = run(given);
	return read === 0 ? 0 : product.price - 5;
}
`},
			}), lineEnd)
			if !strings.Contains(messages, "return value of wrong") {
				test.Errorf("the getter is not seen: %s", messages)
			}
		})
	}
}

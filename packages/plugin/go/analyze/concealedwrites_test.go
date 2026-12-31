package analyze_test

import "testing"

const (
	// aTemplate names the programs that convert an object in a template.
	aTemplate = "a template"

	hidingAndDictionary = "interface Goods { price: number }\n" +
		"const change = (): void => { current.price = 5; };\n" +
		"export function log(value: unknown): string { return typeof value; }\nlog(change);\n" +
		"export function keep(own: { first: Goods; second: Goods }, goods: Goods, key: keyof typeof own): void {\n" +
		"  own[key] = goods;\n}\n"
	hiddenInDictionary = "const box: Record<string, { readonly name: string }> = {};\n" +
		"box[\"toString\".trim()] = hidden;\n"
)

// TestDictionaryLeavesTheLibrary verifies that a value written under a name that is not known
// changes nothing of what the library runs for a list, also when the project hides a function
// and gives other objects a prototype or a copy.
func TestDictionaryLeavesTheLibrary(test *testing.T) {
	test.Parallel()

	const (
		filtered = "export function first(list: readonly number[]): PositiveOrZeroNumber {\n" +
			"  const small = list.filter((one: number): boolean => one >= 0 && one < 9);\n" +
			"  console.log(\"between\");\n  const found = small[0];\n  return found === undefined ? 0 : found;\n}\n"
		joined = "export function text(list: readonly Goods[]): PositiveOrZeroNumber {\n" +
			"  const box = { price: 1 };\n  `${list.length} ${list.map((one: Goods): number => one.price).join()}`;\n" +
			"  return Math.abs(box.price);\n}\n"
		prototype = "const offer: { size?: number } = {};\nObject.setPrototypeOf(offer, { size: 1 });\n"
		pair      = "const pair: readonly [{ size: number }, { size: number }] = [{ size: 1 }, { size: 2 }];\n" +
			"Object.assign(...pair);\n"
	)

	expectCases(test, []effectCase{
		{name: "the elements of a list", want: nil, ends: nil, source: madeWhileRead(hidingAndDictionary+filtered, "")},
		{name: "the text of an object", want: nil, ends: nil, source: madeWhileRead(hidingAndDictionary+joined, "")},
		{
			name: "a prototype elsewhere", want: nil, ends: nil,
			source: madeWhileRead(hidingAndDictionary+prototype+filtered, ""),
		},
		{
			name: "a copy with spread arguments", want: nil, ends: nil,
			source: madeWhileRead(hidingAndDictionary+pair+filtered, ""),
		},
	})
}

// TestLibraryRunsAConcealedFunction verifies that a hidden function under a name that is not
// known counts where the library runs it: for the object that it is written into, for one
// inside of a value, and for an object of the library under another type.
func TestLibraryRunsAConcealedFunction(test *testing.T) {
	test.Parallel()

	const (
		kinds = "const kinds: { name?: object } = {};\n"
		// replaced begins the message about a function of the library that the program replaces.
		replaced = "for target[key] in put."
		put      = "function put(key: keyof typeof target): void { target[key] = hidden; }\n"
	)

	wrong := func(written, run string, ends ...string) effectCase {
		return effectCase{name: run, want: []string{useCanBreak}, ends: ends, source: "" +
			"const state: { price: number } = { price: 1 };\n" +
			"const hidden: { readonly name: string } = (): void => { state.price = -1; };\n" + written +
			"export function use(): PositiveOrZeroNumber { state.price = 1; " + run + " return state.price; }\n"}
	}

	expectCases(test, []effectCase{
		wrong(hiddenInDictionary, "String(box);"),
		wrong(hiddenInDictionary, "`${box}`;"),
		wrong(hiddenInDictionary, "[box].join();"),
		wrong("const box: Record<string, { readonly name: string }> = {};\nbox[\"toJSON\".trim()] = hidden;\n",
			"JSON.stringify({ box });"),
		wrong("const target: { filter: object } = Array.prototype;\n"+put+"put(\"filter\");\n",
			"[1].filter((one: number): boolean => one > 0);", replaced),
		wrong("const target: { abs: object } = Math;\n"+put+"put(\"abs\");\n", "Math.abs(1);", replaced),
		wrong("const target: { parseInt: object } = globalThis;\n"+put+"put(\"parseInt\");\n",
			"parseInt(\"1\");", replaced),
		wrong(hiddenInDictionary+kinds+"Object.setPrototypeOf(kinds, box);\n", "String(kinds);"),
		wrong(hiddenInDictionary+kinds+"Reflect.set(kinds, \"__proto__\", box);\n", "`${kinds}`;"),
	})
}

// TestConversionThatChangesALentObject verifies that a function that the conversion of an
// object runs counts for the caller, which lends a readonly object meanwhile.
func TestConversionThatChangesALentObject(test *testing.T) {
	test.Parallel()

	const (
		changes = "const box = { toString(): string { current.price = 5; return \"a\"; } };\n"
		calm    = "const box = { toString(): string { return \"a\"; } };\n"
		steps   = "const steps = { *[Symbol.iterator](): Generator<number> { current.price = 5; yield 1; } };\n"
	)

	wrong := []string{currentCanChange}

	expectCases(test, []effectCase{
		{name: "the function String", want: wrong, ends: nil, source: madeWhileRead(changes, "String(box);")},
		{name: aTemplate, want: wrong, ends: nil, source: madeWhileRead(changes, "`${box}`;")},
		{name: "an element of a list", want: wrong, ends: nil, source: madeWhileRead(changes, "[box].join();")},
		{name: "the text of JSON", want: wrong, ends: nil, source: madeWhileRead(
			"const box = { toJSON(): string { current.price = 5; return \"a\"; } };\n", "JSON.stringify(box);")},
		{name: "a loop over its steps", want: wrong, ends: nil, source: madeWhileRead(
			steps, "for (const one of steps) { one.toFixed(); }")},
		{name: "a spread of its steps", want: wrong, ends: nil, source: madeWhileRead(steps, "[...steps];")},
		{
			name: "a conversion that changes nothing", want: nil, ends: nil,
			source: madeWhileRead(calm, "`${box} ${String(box)}`;"),
		},
	})
}

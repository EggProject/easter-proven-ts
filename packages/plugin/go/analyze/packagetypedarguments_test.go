package analyze_test

import (
	"fmt"
	"strings"
	"testing"

	"github.com/EggProject/easter-proven-ts/packages/plugin/go/settings"
)

const (
	// declaredMagnitude states no condition of a function that keeps one.
	declaredMagnitude = "export declare function magnitude(amount: number, rate?: number): number;\n"
	magnitudeCode     = "export function magnitude(amount) { return amount === undefined ? -1 : 1; }\n"
	usedMagnitude     = "import { magnitude } from \"pricing\";\n"
	// notProvenReturn is the message of a function that hands on the result without its condition.
	notProvenReturn = "[CP200] Contract not proven for return value of "
)

// TestArgumentWithoutItsTypeGivesNoCondition holds that the caller gets a condition that only the
// code of a package shows for no argument that can have another type than TypeScript gives it.
func TestArgumentWithoutItsTypeGivesNoCondition(test *testing.T) {
	test.Parallel()

	for name, function := range map[string]string{
		"a key of a record": `export function total(prices: Record<string, number>): PositiveNumber {
			return magnitude(prices["a"]!); }`,
		"an element": `export function total(prices: number[]): PositiveNumber { return magnitude(prices[0]!); }`,
		"a name of a pattern": `export function total(prices: number[]): PositiveNumber {
			const [first] = prices; return magnitude(first!); }`,
		"a constant that holds an element": `export function total(prices: number[]): PositiveNumber {
			const first = prices[0]!; return magnitude(first); }`,
		"an element or itself": `export function total(prices: number[], rate: number): PositiveNumber {
			return magnitude(rate && prices[0]!); }`,
		"a member of an enum with a text": `enum Rate { Now = JSON.parse("\"5\"") }
			export function total(): PositiveNumber { return magnitude(Rate.Now); }`,
		"a member of an enum with an assertion": `enum Rate { Now = "5" as unknown as number, Then = Now }
			export function total(): PositiveNumber { return magnitude(Rate.Then); }`,
		"an assertion": `export function total(text: string): PositiveNumber {
			const read: unknown = JSON.parse(text); return magnitude(read as number); }`,
		"a field of an assertion": `export function total(text: string): PositiveNumber {
			const read = JSON.parse(text) as { price: number }; return magnitude(read.price); }`,
		"a variable that gets an element": `export function total(prices: number[]): PositiveNumber {
			let price = 1; price = prices[0]!; return magnitude(price); }`,
		"a parameter that gets an element": `export function total(price: number, prices: number[]): PositiveNumber {
			price = prices[0]!; return magnitude(price); }`,
		"a variable that a pattern writes": `export function total(prices: number[]): PositiveNumber {
			let price = 1; [price] = prices as [number]; return magnitude(price); }`,
		"a variable of a loop": `export function total(prices: number[]): PositiveNumber {
			for (const price of prices) { return magnitude(price); } return 1; }`,
		"a variable that can be undefined": `export function total(price: number, none?: number): PositiveNumber {
			let kept: number | undefined = price; const forget = (): void => { kept = none; };
			if (kept === undefined) { return 1; } forget(); return magnitude(kept); }`,
		"a parameter that is not undefined": `export function total(price?: number): PositiveNumber {
			return magnitude((price!)); }`,
		"a chosen element": `export function total(prices: number[], rate: number): PositiveNumber {
			return magnitude(rate > 1 ? rate : prices[0]!); }`,
		"a type predicate": `function isNumber(value: unknown): value is number { return true; }
			export function total(price: number | undefined): PositiveNumber {
			return isNumber(price) ? magnitude(price) : 1; }`,
		"a variable that has no value yet": `export function total(): PositiveNumber {
			const early = read(); var price = 1; function read(): PositiveNumber { return magnitude(price); }
			return early; }`,
		"the length of a list": `export function total(prices: number[]): PositiveNumber {
			return magnitude(prices.length); }`,
		"a method without its argument": `export function total(text: string): PositiveNumber {
			return magnitude(text.search()); }`,
		"a method that calls one of its argument": `export function total(text: string, part: any): PositiveNumber {
			return magnitude(text.search(part)); }`,
		"a result of a method": `export function total(prices: number[]): PositiveNumber {
			return magnitude(prices.pop()!); }`,
	} {
		expectNoCondition(test, name, function)
	}
}

// TestTypeWithoutProofGivesNoCondition has arguments that TypeScript gives the type number
// although another kind of value can stand there.
func TestTypeWithoutProofGivesNoCondition(test *testing.T) {
	test.Parallel()

	for name, function := range map[string]string{
		"a text of the type any": `export function total(): PositiveNumber {
			const price: any = "a"; return magnitude(price); }`,
		"an asserted text": `export function total(): PositiveNumber {
			return magnitude("a" as unknown as number); }`,
		"a comparison of the type any": `export function total(price: number): PositiveNumber {
			const isLarge: any = price > 1; return magnitude(isLarge); }`,
		"a text that a function writes": `export function total(): PositiveNumber {
			let price: number | string = 1; const change = (): void => { price = "a"; };
			if (typeof price === "string") { return 1; } change(); return magnitude(price); }`,
		"a text that is added": `export function total(): PositiveNumber {
			let price: any = 1; price += "a"; return magnitude(price); }`,
		"a first value with a wrong type": `export function total(): PositiveNumber {
			const price: number | string = "a" as unknown as number; return magnitude(price); }`,
		"a comparison with a wrong type": `
			export function total(price: number | string, known: any): PositiveNumber {
			const sent = known as number; return price === sent ? magnitude(price) : 1; }`,
		"two variables that are compared with each other": `
			export function total(price: number | string, rate: number | string): PositiveNumber {
			const sent = "a" as unknown as number; if (rate !== sent || price !== rate) { return 1; }
			return magnitude(price); }`,
		"a class that answers instanceof": `class Text {
				public static [Symbol.hasInstance](value: unknown): boolean { return value === 1; }
			}
			export function total(price: number | Text): PositiveNumber {
			return price instanceof Text ? 1 : magnitude(price); }`,
		"a bigint behind a test for null": `export function total(price: any): PositiveNumber {
			const sent = -price as number | null; return typeof sent === "object" ? 1 : magnitude(sent); }`,
		"a function behind a test for an interface": `export function total(price: any): PositiveNumber {
			const sent = price as number | { amount: number };
			return typeof sent === "object" ? 1 : magnitude(sent); }`,
		"a text behind a test for another text": `export function total(text: string): PositiveNumber {
			const sent = text as unknown as number | "none"; return sent === "none" ? 1 : magnitude(sent); }`,
		"an assertion function": `function check(isKnown: boolean): asserts isKnown {}
			export function total(price: number | undefined): PositiveNumber {
			check(price !== undefined); return magnitude(price); }`,
		"a constant for an assertion function": `function check(isKnown: boolean): asserts isKnown {}
			export function total(price: number | undefined): PositiveNumber {
			const isKnown = price !== undefined; check(isKnown); return magnitude(price); }`,
		"the length of a missing text": `export function total(text: string | undefined): PositiveNumber {
			return magnitude(text?.length!); }`,
		"a method of a missing text": `export function total(text: string | undefined): PositiveNumber {
			return magnitude(text?.indexOf("a")!); }`,
		"a method of a value of another type": `export function total(): PositiveNumber {
			return magnitude(("a" as unknown as number).valueOf()); }`,
		"a length that is no number": `export function total(list: any): PositiveNumber {
			return magnitude((list as string).length); }`,
		"a minus of a value of the type any": `export function total(price: any): PositiveNumber {
			return magnitude(~price); }`,
	} {
		expectNoCondition(test, name, function)
	}
}

// TestTypeThatEndsTheCodeGivesNoCondition has tests in front of code that ends only because a type
// says so.
func TestTypeThatEndsTheCodeGivesNoCondition(test *testing.T) {
	test.Parallel()

	const missing = "export function total(price?: number, kind?: string): PositiveNumber { "

	for name, function := range map[string]string{
		"a function that gives never": "declare function fail(): never;\n" + missing +
			"if (price === undefined) { fail(); } return magnitude(price); }",
		"a function that gives never in front of a comma": "declare function fail(): never;\n" + missing +
			"if (price === undefined) { fail(), 1; } return magnitude(price); }",
		"an assertion of false": "function check(isKnown: boolean): asserts isKnown {}\n" + missing +
			"if (price === undefined) { check(false); } return magnitude(price); }",
		"a switch over all cases": missing + `const known = kind as "a" | "b";
			if (price === undefined) { switch (known) { case "a": return 1; case "b": return 1; } }
			return magnitude(price); }`,
	} {
		expectNoCondition(test, name, function)
	}
}

// TestWrongConclusionOfTypeScriptGivesNoCondition has tests that TypeScript takes for more than
// they show.
func TestWrongConclusionOfTypeScriptGivesNoCondition(test *testing.T) {
	test.Parallel()

	for name, function := range map[string]string{
		"a text that is equal to a number": `export function total(price: number | string): PositiveNumber {
			return price == 1 ? magnitude(price) : 1; }`,
		"an empty text in front of another value": `
			export function total(price: number | string, prices: number[]): PositiveNumber {
			return (price ?? prices[0]!) ? 1 : magnitude(price); }`,
		"a value that is asserted to be true": `
			export function total(price: number | boolean, isOn: boolean): PositiveNumber {
			if (price === (isOn as true) || price === false) { return 1; } return magnitude(price); }`,
		"a value that is asserted to be a number": `
			export function total(price: number | boolean, other: number): PositiveNumber {
			if (price !== 1) { return 1; } return price === (other as 1) ? 1 : magnitude(price); }`,
		"a first value that is asserted to be true": `export function total(isOn: boolean): PositiveNumber {
			const price: number | boolean = isOn as true; return price === true ? 1 : magnitude(price); }`,
		"a case with the type of a value": `export function total(value: unknown, price?: number): PositiveNumber {
			switch (typeof price?.valueOf()) { case typeof value: return magnitude(price); default: return 1; } }`,
	} {
		expectNoCondition(test, name, function)
	}
}

// TestFirstValueWithoutItsTypeGivesNoCondition has variables whose first value is another one than
// their type says.
func TestFirstValueWithoutItsTypeGivesNoCondition(test *testing.T) {
	test.Parallel()

	for name, function := range map[string]string{
		"a constant of a declaration": `declare const price = 5;
			export function total(): PositiveNumber { return magnitude(price); }`,
		"a member of a declared enum": `declare enum Rate { Now = 5 }
			export function total(): PositiveNumber { return magnitude(Rate.Now); }`,
		"a first value of a parameter with a wrong type": `
			export function total(text?: string, price: number | undefined = text?.length!): PositiveNumber {
			return magnitude(price); }`,
	} {
		expectNoCondition(test, name, function)
	}
}

// TestCalculationWithAnyGivesNoCondition has calculations that give a bigint for bigints.
func TestCalculationWithAnyGivesNoCondition(test *testing.T) {
	test.Parallel()

	for name, function := range map[string]string{
		"a calculation with any": `export function total(price: any): PositiveNumber { return magnitude(-price); }`,
		"a calculation with two values of any": `export function total(price: any, rate: any): PositiveNumber {
			return magnitude(price * rate); }`,
		"a calculation with one value of any twice": `export function total(price: any): PositiveNumber {
			const first = price; return magnitude(first * first); }`,
		"two variables that get each other and any": `export function total(price: any): PositiveNumber {
			let first = 1; let second = 1; second = first; first = second; first = price; second = first;
			return magnitude(first * second); }`,
		"a calculation with a counted value of any": `export function total(price: any): PositiveNumber {
			return magnitude(price++); }`,
	} {
		expectNoCondition(test, name, function)
	}
}

// expectNoCondition fails the test unless the result of magnitude in a function is not proven.
func expectNoCondition(test *testing.T, name, function string) {
	test.Helper()
	test.Run(name, func(test *testing.T) {
		test.Parallel()

		messages := analyzePackages(test, packageOfPrices(declaredMagnitude, magnitudeCode, usedMagnitude+function))

		// Some of these arguments are reported themselves, in front of this message.
		if !strings.Contains(strings.Join(messages, "\n"), notProvenReturn) {
			test.Errorf("want %q, got %q", notProvenReturn, messages)
		}
	})
}

// TestArgumentWithItsTypeGivesTheCondition has the forms beside them that always have the type.
func TestArgumentWithItsTypeGivesTheCondition(test *testing.T) {
	test.Parallel()

	for name, function := range map[string]string{
		"a place in a text": `export function total(text: string, part: string): PositiveNumber {
			return magnitude(text.search(/[a-z]/) + text.search(part)); }`,
		"a method of a number": `export function total(price: number): PositiveNumber {
			return magnitude(price.valueOf()); }`,
		"a checked parameter": `export function total(price: number): PositiveNumber { return magnitude(price); }`,
		"an own optional parameter": `export function total(rate?: number): PositiveNumber {
			return magnitude(1, rate); }`,
		"a calculation": `export function total(price: number, rate: number): PositiveNumber {
			return magnitude((price * rate + 1) / 2); }`,
		"a calculation with an element": `export function total(prices: number[]): PositiveNumber {
			return magnitude(prices[0]! * 2); }`,
		"a calculation with one value of any": `export function total(price: any): PositiveNumber {
			return magnitude(price * 2); }`,
		"a chosen number": `export function total(price: number): PositiveNumber {
			return magnitude(price > 1 ? price : -price); }`,
		"a calculated constant": `export function total(price: number): PositiveNumber {
			const doubled = price * 2; return magnitude(doubled); }`,
		"a changed variable": `export function total(price: number): PositiveNumber {
			let sum = 0; sum += price; sum = price; sum++; return magnitude(sum); }`,
		"a result of the library": `export function total(price: number): PositiveNumber {
			return magnitude(Math.round(price)); }`,
		"a result of a result": `export function total(price: number): PositiveNumber {
			return magnitude(parseFloat(String(price).trim().toUpperCase())); }`,
		"a result of an own function": `function doubled(price: number): number { return price * 2; }
			export function total(price: number): PositiveNumber { return magnitude(doubled(price)); }`,
		"an unsigned shift of any": `export function total(price: any): PositiveNumber {
			return magnitude(price >>> 0); }`,
		"a converted element": `export function total(prices: Record<string, string>): PositiveNumber {
			return magnitude(+prices["a"]!); }`,
		"the length of a text": `export function total(text: string): PositiveNumber {
			return magnitude(text.length); }`,
		"a constant of the library": `export function total(): PositiveNumber {
			return magnitude(Math.PI) + magnitude(Number.MAX_SAFE_INTEGER) + magnitude(Infinity); }`,
		"a member of an enum": `enum Rate { Low = 1, High, Highest = High }
			export function total(): PositiveNumber { return magnitude(Rate.High) + magnitude(Rate.Highest); }`,
		"an assertion of the same type": `export function total(price: number): PositiveNumber {
			return magnitude((price as number)!); }`,
		"a counter of a loop": `export function total(count: number): PositiveNumber {
			for (let index = 0; index < count; index++) { return magnitude(index); } return 1; }`,
	} {
		expectCondition(test, name, function)
	}
}

// TestTestedArgumentGivesTheCondition has tests that rule out the other kinds of an argument.
func TestTestedArgumentGivesTheCondition(test *testing.T) {
	test.Parallel()

	for name, function := range map[string]string{
		"a number of a union": `export function total(price: number | string): PositiveNumber {
			return typeof price === "string" ? 1 : magnitude(price); }`,
		"two tested variables that are compared": `
			export function total(price: number | string, rate: number | string): PositiveNumber {
			if (typeof price === "string" || typeof rate === "string") { return 1; }
			return price === rate ? magnitude(price) : magnitude(rate); }`,
		"a value that is not null": `export function total(price: number): PositiveNumber {
			const sent = price as number | null; return sent === null ? 1 : magnitude(sent); }`,
		"a tested value of any type": `export function total(text: string): PositiveNumber {
			const read: unknown = JSON.parse(text); return typeof read === "number" ? magnitude(read) : 1; }`,
		"a tested length": `export function total(price?: number, text?: string): PositiveNumber {
			return price?.valueOf() === text!.length ? magnitude(price) : 1; }`,
		"a loose test for undefined and null": `export function total(price?: number): PositiveNumber {
			return price == null ? 1 : magnitude(price); }`,
		"both booleans": `export function total(price: number | boolean): PositiveNumber {
			return price === true || price === false ? 1 : magnitude(price); }`,
		"a switch with a default": `export function total(price?: number): PositiveNumber {
			switch (price) { case undefined: return 1; default: return magnitude(price); } }`,
		"a switch over the type": `export function total(price: number | string): PositiveNumber {
			switch (typeof price) { case "string": return 1; default: return magnitude(price); } }`,
		"a tested optional parameter": `export function total(price?: number): PositiveNumber {
			if (price === undefined) { return 1; } return magnitude(price); }`,
		"a replaced optional parameter": `export function total(price?: number): PositiveNumber {
			return magnitude(price ?? 1); }`,
	} {
		expectCondition(test, name, function)
	}
}

// expectCondition fails the test unless the result of magnitude in a function is proven.
func expectCondition(test *testing.T, name, function string) {
	test.Helper()
	test.Run(name, func(test *testing.T) {
		test.Parallel()

		project := packageOfPrices(declaredMagnitude, magnitudeCode, usedMagnitude+function)
		expectMessages(test, analyzePackages(test, project))
	})
}

// TestExportedConstantGivesTheCondition holds that a constant keeps its value, also when other
// files can import it.
func TestExportedConstantGivesTheCondition(test *testing.T) {
	test.Parallel()

	for name, function := range map[string]string{
		"a constant of this file": `export const factor = Math.round(2);
			export function total(): PositiveNumber { return magnitude(factor); }`,
		"a constant of another file": `import { rate } from "./rate";
			export function total(): PositiveNumber { return magnitude(rate); }`,
	} {
		test.Run(name, func(test *testing.T) {
			test.Parallel()

			project := withFiles(packageOfPrices(declaredMagnitude, magnitudeCode, usedMagnitude+function),
				map[string]string{"src/rate.ts": "export const rate = Math.round(2);\n"})
			expectMessages(test, analyzePackages(test, project))
		})
	}
}

// TestVariablesAreFollowedOnce holds that a constant with two uses of the one before it does not
// double the search.
func TestVariablesAreFollowedOnce(test *testing.T) {
	test.Parallel()

	var chain strings.Builder

	last := "factor"
	for range settings.LengthOfAChain {
		next := last + "s"
		fmt.Fprintf(&chain, "const %s = %s * %s;\n", next, last, last)
		last = next
	}

	project := packageOfPrices(declaredMagnitude, magnitudeCode, usedMagnitude+
		"export function total(factor: any): PositiveNumber {\n"+chain.String()+"return magnitude("+last+");\n}\n")
	expectMessages(test, analyzePackages(test, project), notProvenReturn)
}

// TestTextThatIsNoneGivesNoCondition has the functions of the library that are declared to give a
// text and can give another value.
func TestTextThatIsNoneGivesNoCondition(test *testing.T) {
	test.Parallel()

	const (
		typesOfSize  = "export declare function size(text: string): number;\n"
		scriptOfSize = "export function size(text) { return typeof text === \"string\" ? 1 : -1; }\n"
		startOfSizes = "import { size } from \"pricing\";\n" +
			"export function total(value: unknown, sizes: Record<string, number>, names: string[], " +
			"text?: string): PositiveNumber { "
	)

	// Both sides are undefined for a key that the object does not have and for an empty list, and
	// size gets no undefined.
	for _, body := range []string{
		"return text?.length === sizes[\"a\"] ? size(text) : 1;",
		"return text?.at(0) === names[0] ? size(text) : 1;",
		"return names[0] === (names[1], text) ? size(text) : 1;",
		"switch (text?.length) { case sizes[\"a\"]: return size(text); default: return 1; }",
		"switch (text) { case names[0]: return size(text); default: return 1; }",
	} {
		project := packageOfPrices(typesOfSize, scriptOfSize, startOfSizes+body+" }")
		expectMessages(test, analyzePackages(test, project),
			"argument text of size", notProvenReturn)
	}

	for _, body := range []string{
		"return size(JSON.stringify(value));",
		"return size(new Date(String(value)).toJSON());",
		`let first = "a"; let second = "b"; first = second; first = JSON.stringify(value); second = first;
			return size(first + second);`,
	} {
		project := packageOfPrices(typesOfSize, scriptOfSize, startOfSizes+body+" }")
		expectMessages(test, analyzePackages(test, project), notProvenReturn)
	}
}

// TestComparisonGivesTheCondition holds that a comparison has its type for operands of any type.
func TestComparisonGivesTheCondition(test *testing.T) {
	test.Parallel()

	for _, comparison := range []string{
		"price > 1", "price < 1", "price >= 1", "price <= 1", "price === 1", "price != 1", "!price",
		`"a" in price`, "price instanceof Date",
	} {
		project := packageOfPrices(
			"export declare function magnitude(isLarge: boolean): number;\n",
			"export function magnitude(isLarge) { return isLarge === undefined ? -1 : 1; }\n",
			usedMagnitude+"export function total(price: any): PositiveNumber { return magnitude("+comparison+"); }",
		)
		expectMessages(test, analyzePackages(test, project))
	}
}

// TestLengthOfATextIsANumber holds that a type around a text does not give its length another kind.
func TestLengthOfATextIsANumber(test *testing.T) {
	test.Parallel()

	expectMessages(test, analyzePackages(test, packageOfPrices(
		"export declare function mark(text: string): number;\n",
		"export function mark(text) { return typeof text === \"string\" ? 1 : -1; }\n",
		`import { mark } from "pricing";
		export function total(text: string): PositiveNumber {
			return mark((text as unknown as { length: string }).length); }`,
	)), "asserted value text as unknown as { length: string }", notProvenReturn)
}

// TestImportedConstantBehindATypeThatEndsTheCode holds that such code is also looked for in the
// file that imports the constant.
func TestImportedConstantBehindATypeThatEndsTheCode(test *testing.T) {
	test.Parallel()

	project := packageOfPrices(declaredMagnitude, magnitudeCode, usedMagnitude+`import { price } from "./rate";
		declare function fail(): never;
		export function total(): PositiveNumber {
			if (price === undefined) { fail(); } return magnitude(price); }`)
	project.files["src/rate.ts"] = "const isSet = Date.now() > 1;\n" +
		"export const price: number | undefined = isSet ? Math.round(2) : undefined;\n"
	expectMessages(test, analyzePackages(test, project), notProvenReturn)
}

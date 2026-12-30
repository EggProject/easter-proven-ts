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
		"a result of a method": `export function total(prices: number[]): PositiveNumber {
			return magnitude(prices.pop()!); }`,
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
		"a counter of a loop": `export function total(count: number): PositiveNumber {
			for (let index = 0; index < count; index++) { return magnitude(index); } return 1; }`,
	} {
		test.Run(name, func(test *testing.T) {
			test.Parallel()

			project := packageOfPrices(declaredMagnitude, magnitudeCode, usedMagnitude+function)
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

	for _, body := range []string{
		"return size(JSON.stringify(value));",
		"return size(new Date(String(value)).toJSON());",
		`let first = "a"; let second = "b"; first = second; first = JSON.stringify(value); second = first;
			return size(first + second);`,
	} {
		project := packageOfPrices(
			"export declare function size(text: string): number;\n",
			"export function size(text) { return typeof text === \"string\" ? 1 : -1; }\n",
			"import { size } from \"pricing\";\n"+
				"export function total(value: unknown): PositiveNumber { "+body+" }",
		)
		expectMessages(test, analyzePackages(test, project), notProvenReturn)
	}
}

// TestComparisonGivesTheCondition holds that a comparison has its type for operands of any type.
func TestComparisonGivesTheCondition(test *testing.T) {
	test.Parallel()

	for _, comparison := range []string{
		"price > 1", "price < 1", "price >= 1", "price <= 1", "price === 1", "price != 1", "!price",
	} {
		project := packageOfPrices(
			"export declare function magnitude(isLarge: boolean): number;\n",
			"export function magnitude(isLarge) { return isLarge === undefined ? -1 : 1; }\n",
			usedMagnitude+"export function total(price: any): PositiveNumber { return magnitude("+comparison+"); }",
		)
		expectMessages(test, analyzePackages(test, project))
	}
}

// TestCalculationIsAskedWithoutNumbers holds that a function that calculates takes one cheap
// question: the limit of this solver is far too low for one about every number.
func TestCalculationIsAskedWithoutNumbers(test *testing.T) {
	test.Parallel()

	const lowLimit = 100_000

	project := packageOfPrices(
		"export declare function remainder(first: number, second: number): number;\n"+
			"export declare function mean(first: number, second: number): number;\n",
		"export const remainder = (first, second) => first % second;\n"+
			"export const mean = (first, second) => (first * second) / (first + second);\n",
		"import { mean, remainder } from \"pricing\";\n"+
			"export function total(first: number, second: number): number {\n"+
			"  return remainder(first, second) + mean(first, second);\n}\n",
	)
	solver := recordingSolver(test)
	solver.Rlimit = lowLimit

	messages, _ := runWithSolver(test, writeProject(test, project), nil, solver)
	expectMessages(test, messages)

	// The remainder is asked for again with its definition.
	const questions = 3

	expectQueries(test, recordedQueries(test, solver), questions)
}

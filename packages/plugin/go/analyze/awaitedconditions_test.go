package analyze_test

import (
	"testing"

	"github.com/EggProject/easter-proven-ts/packages/plugin/go/settings"
)

// These tests hold when the solver is asked for the conditions that the types of a package do
// not state.

const (
	declaredCalculations = "export declare function remainder(first: number, second: number): number;\n" +
		"export declare function mean(first: number, second: number): number;\n" +
		"export declare function part(first: string, second: string): number;\n"
	calculations = "export const remainder = (first, second) => first % second;\n" +
		"export const mean = (first, second) => (first * second) / (first + second);\n" +
		"export const part = (first, second) => (first.length % (second.length + 1)) / 7;\n"
	usedCalculations = "import { mean, part, remainder } from \"pricing\";\n"
)

// TestConditionsAreAskedForWhenTheyAreNeeded holds that a call whose result no obligation depends
// on costs no question, that a function that calculates takes one question about NaN, and that no
// condition is asked for alone when the question about all of them has no answer.
func TestConditionsAreAskedForWhenTheyAreNeeded(test *testing.T) {
	test.Parallel()

	const (
		singleQuery = 1
		// queryAndItsProof is the question about all conditions and the one of the caller.
		queryAndItsProof = 2
	)

	for function, questions := range map[string]int{
		`total(first: number, second: number): number {
			return remainder(first, second) + mean(first, second); }`: settings.EmptyLength,
		`total(first: number, second: number): PositiveNumber {
			console.log(mean(first, second)); return first > 1 ? first : 1; }`: singleQuery,
		`total(first: number, second: number): PositiveNumber { return mean(first, second); }`: queryAndItsProof,
		`total(first: string, second: string): PositiveNumber { return part(first, second); }`: queryAndItsProof,
	} {
		test.Run(function, func(test *testing.T) {
			test.Parallel()

			project := packageOfPrices(declaredCalculations, calculations, usedCalculations+"export function "+function)
			solver := recordingSolver(test)
			runWithSolver(test, writeProject(test, project), nil, solver)
			expectQueries(test, recordedQueries(test, solver), questions)
		})
	}
}

// TestConditionsAreKnownInLoops holds that the conditions are there for the invariant of a loop,
// for a call before the loop and for one in it.
func TestConditionsAreKnownInLoops(test *testing.T) {
	test.Parallel()

	for name, function := range map[string]string{
		"a call before the loop": `const start = magnitude(price); let sum = start;
			for (let index = 0; index < 3; index++) { sum = sum > 100 ? start : sum; } return sum;`,
		"a call in the loop": `let sum = 1;
			for (let index = 0; index < 3; index++) { sum = magnitude(price); } return sum;`,
		"a loop that carries nothing": `for (const one of [1, 2]) {
			if (one > 1) { return magnitude(price); } } return 1;`,
		"a call after the loop": `let count = 0; while (count < 3) { count++; } return magnitude(price);`,
	} {
		test.Run(name, func(test *testing.T) {
			test.Parallel()

			expectMessages(test, analyzePackages(test, packageOfPrices(declaredMagnitude, magnitudeCode,
				usedMagnitude+"export function total(price: number): PositiveNumber { "+function+" }")))
		})
	}
}

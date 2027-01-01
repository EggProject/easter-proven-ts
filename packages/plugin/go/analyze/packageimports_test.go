package analyze_test

import (
	"strings"
	"testing"
)

const (
	// callMark stands between the start of a file and the call in it.
	callMark     = "@"
	callOfPrices = `import { priceOf } from "./prices.js"; @ priceOf(amount)`
	everyPrice   = `export * from "pricing";`
)

// callsInOneFile are ways to call a function of a package in the file that imports it.
func callsInOneFile() []string {
	return []string{
		`import { priceOf } from "pricing"; @ priceOf(amount)`,
		`import { priceOf } from "pricing"; @ (priceOf)(amount)`,
		`import { priceOf } from "pricing"; @ priceOf!(amount)`,
		`import { priceOf } from "pricing"; @ (priceOf as typeof priceOf)(amount)`,
		`import { priceOf } from "pricing"; @ (priceOf satisfies typeof priceOf)(amount)`,
		`import { priceOf as own } from "pricing"; @ own(amount)`,
		`import * as prices from "pricing"; @ prices.priceOf(amount)`,
		`import * as prices from "pricing"; @ prices["priceOf"](amount)`,
		"import * as prices from \"pricing\"; @ prices[`priceOf`](amount)",
		`import * as prices from "pricing"; @ (prices as typeof prices)!.priceOf(amount)`,
		`import { priceOf } from "pricing"; const own = priceOf; @ own(amount)`,
		`import { priceOf } from "pricing"; const one = priceOf; const own = one!; @ own(amount)`,
		`import * as prices from "pricing"; const own = prices["priceOf"]; @ own(amount)`,
		`import * as prices from "pricing"; const own = prices; @ own.priceOf(amount)`,
		`import * as prices from "pricing"; const { priceOf } = prices; @ priceOf(amount)`,
		`import * as prices from "pricing"; const { priceOf: own } = prices; @ own(amount)`,
		`import * as prices from "pricing"; import own = prices.priceOf; @ own(amount)`,
		`import prices = require("pricing"); @ prices.priceOf(amount)`,
		`import prices = require("pricing"); import own = prices.priceOf; @ own(amount)`,
		`const prices = await import("pricing"); @ prices.priceOf(amount)`,
		`const { priceOf } = await import("pricing"); @ priceOf(amount)`,
	}
}

// callThroughFiles is a call of a function that src/prices.ts exports again, which can
// get it from src/further.ts.
type callThroughFiles struct{ call, prices, further string }

func callsThroughFiles() []callThroughFiles {
	return []callThroughFiles{
		{callOfPrices, `export { priceOf } from "pricing";`, ""},
		{`import { price } from "./prices.js"; @ price(amount)`, `export { priceOf as price } from "pricing";`, ""},
		{`import own from "./prices.js"; @ own(amount)`, `export { priceOf as default } from "pricing";`, ""},
		{
			`import own from "./prices.js"; @ (own)(amount)`,
			`import * as prices from "pricing"; export default prices.priceOf;`, "",
		},
		{
			`import own from "./prices.js"; @ own!(amount)`,
			`import { priceOf } from "pricing"; export default priceOf;`, "",
		},
		{callOfPrices, `import { priceOf } from "pricing"; export { priceOf };`, ""},
		{callOfPrices, everyPrice, ""},
		{
			callOfPrices,
			`export * from "./further.js";`, everyPrice,
		},
		{ // The two files export each other again.
			callOfPrices,
			`export * from "./further.js"; export * from "pricing";`, `export * from "./prices.js";`,
		},
		{
			callOfPrices,
			`export { priceOf } from "./further.js";`, `export { priceOf } from "pricing";`,
		},
		{`import { all } from "./prices.js"; @ all.priceOf(amount)`, `export * as all from "pricing";`, ""},
		{
			`import { all } from "./prices.js"; @ all["priceOf"](amount)`,
			`import * as all from "pricing"; export { all };`, "",
		},
		{`import * as prices from "./prices.js"; @ prices.priceOf(amount)`, everyPrice, ""},
		{`import * as prices from "./prices.js"; @ prices.all.priceOf(amount)`, `export * as all from "pricing";`, ""},
		{
			callOfPrices,
			`import { priceOf as one } from "pricing"; export const priceOf = one;`, "",
		},
		{
			callOfPrices,
			`import * as prices from "pricing"; export const { priceOf } = prices;`, "",
		},
		{
			`import own = require("./prices.js"); @ own(amount)`,
			`import prices = require("pricing"); export = prices.priceOf;`, "",
		},
		{
			`import own from "./prices.js"; @ own(amount)`,
			`import { priceOf } from "pricing"; export = priceOf;`, "",
		},
		{`import own = require("./prices.js"); @ own.priceOf(amount)`, wholePackageAgain, ""},
		{callOfPrices, wholePackageAgain, ""},
		{ // A name of its own comes before the same one of export *.
			callOfPrices,
			`export * from "./further.js"; export { priceOf } from "pricing";`,
			`export const priceOf = (amount: number): number => amount;`,
		},
	}
}

// wholePackageAgain exports the object with all names of the package.
const wholePackageAgain = `import prices = require("pricing"); export = prices;`

// projectOfCall is a project with a call, and a package with the types and the script.
func projectOfCall(one callThroughFiles, types, script string) temporaryProject {
	head, call, _ := strings.Cut(one.call, callMark)
	project := packageOfPrices(types, script,
		head+"\nexport function used(amount: number): PositiveOrZeroNumber { return "+call+"; }\n")
	// These settings allow import prices = require("pricing") beside await in a module.
	project.options = map[string]any{moduleOption: keptAsWritten, resolutionOption: resolutionOfBundlers}

	files := map[string]string{}
	if one.prices != "" {
		files["src/prices.ts"] = importOfLibrary + one.prices
	}

	if one.further != "" {
		files["src/further.ts"] = importOfLibrary + one.further
	}

	return withFiles(project, files)
}

// TestEveryNameOfAFunctionIsFollowed holds that the code of a package is read for a call
// under every name that leads to it: a wrong result is found, and a right one is known.
func TestEveryNameOfAFunctionIsFollowed(test *testing.T) {
	test.Parallel()

	calls := callsThroughFiles()
	for _, call := range callsInOneFile() {
		calls = append(calls, callThroughFiles{call: call, prices: "", further: ""})
	}

	for _, one := range calls {
		name := one.call + one.prices + one.further

		// The file waits for the package at its top level.
		var waits []string
		if strings.Contains(one.call, "await import") {
			waits = []string{awaitWarning}
		}

		test.Run("wrong "+name, func(test *testing.T) {
			test.Parallel()
			expectMessages(test, analyzePackages(test, projectOfCall(one, declaredClamp, wrongClamp)),
				append([]string{violatedCode}, waits...)...)
		})
		test.Run("right "+name, func(test *testing.T) {
			test.Parallel()
			expectMessages(test, analyzePackages(test, projectOfCall(one, declaredNumber, rightClamp)), waits...)
		})
	}
}

// TestCallOfAnotherFunctionIsNotOfThePackage holds that a function of the project with the
// name of a wrong one of a package is not taken for it.
func TestCallOfAnotherFunctionIsNotOfThePackage(test *testing.T) {
	test.Parallel()

	const right = `(amount: number): PositiveOrZeroNumber => (amount > 0 && Number.isFinite(amount) ? amount : 0);`

	for _, one := range []callThroughFiles{
		{
			callOfPrices,
			`export * from "pricing"; export const priceOf = ` + right, "",
		},
		{`import * as prices from "pricing"; const all = { ...prices, priceOf: ` + strings.TrimSuffix(right, ";") +
			` }; @ all.priceOf(amount)`, "", ""},
	} {
		test.Run(one.call+one.prices, func(test *testing.T) {
			test.Parallel()
			expectMessages(test, analyzePackages(test, projectOfCall(one, declaredClamp, wrongClamp)))
		})
	}
}

// TestCallOfAVariableThatCanChangeIsNotProven holds that a variable that held a function of a
// package is not proven, because nothing tells which function it holds at the call.
func TestCallOfAVariableThatCanChangeIsNotProven(test *testing.T) {
	test.Parallel()

	const right = `(amount: number): PositiveOrZeroNumber => (amount > 0 && Number.isFinite(amount) ? amount : 0);`

	for _, one := range []callThroughFiles{
		{
			callOfPrices,
			`import { priceOf as one } from "pricing"; export let priceOf = one; priceOf = ` + right, "",
		},
		{`import { priceOf } from "pricing"; let own = priceOf; own = ` + right + ` @ own(amount)`, "", ""},
	} {
		test.Run(one.call+one.prices, func(test *testing.T) {
			test.Parallel()

			messages := analyzePackages(test, projectOfCall(one, declaredClamp, wrongClamp))
			expectPart(test, messages, notProvenResult+"pricing")
		})
	}
}

// TestCallThroughAnotherFunctionIsNotRead holds that the code of a package proves nothing
// for a function that another one calls.
func TestCallThroughAnotherFunctionIsNotRead(test *testing.T) {
	test.Parallel()

	const imported = `import { priceOf } from "pricing"; @ `

	for _, call := range []string{
		imported + `priceOf.call(undefined, amount)`,
		imported + `[amount].map(priceOf)[0]!`,
	} {
		test.Run(call, func(test *testing.T) {
			test.Parallel()

			project := projectOfCall(callThroughFiles{call: call, prices: "", further: ""}, declaredNumber, rightClamp)
			expectMessages(test, analyzePackages(test, project), "[CP200]")
		})
	}
}

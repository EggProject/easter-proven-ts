package analyze_test

import (
	"testing"
)

// These tests hold the forms that JavaScript has and checked TypeScript does not: a
// variable that is used in front of its declaration, or in its own value, and a parameter
// that TypeScript makes from a comment.

// TestVariablesBeforeTheirDeclarationAreNotProven holds that a declaration behind the
// first use of a variable writes it like every other assignment.
func TestVariablesBeforeTheirDeclarationAreNotProven(test *testing.T) {
	test.Parallel()

	for name, body := range map[string]string{
		"the body of a loop":     "size = 1; for (const one of [1]) { var size = text; }",
		"the head of a loop":     "size = 1; for (var size of text) {}",
		"the keys of a loop":     "size = 1; for (var size in [text]) {}",
		"a pattern of an object": "size = 1; var { size } = { size: text };",
		"a pattern of a list":    "size = 1; var [{ size }] = [{ size: text }];",
		"a pattern in a loop":    "size = 1; for (var [size] of [[text]]) {}",
		"a switch":               "size = 1; switch (text) { case \"a\": var size = text; default: }",
		"a try statement":        "size = 1; try { var size = text; JSON.parse(text); size = 1; } catch {}",
		"a labelled statement":   "size = 1; outer: { var size = text; if (text) break outer; size = 1; }",
	} {
		test.Run(name, func(test *testing.T) {
			test.Parallel()

			expectLieNotProven(test, "export function lie(text) { "+body+" return size; }")
		})
	}
}

// TestCommentsMakeNoParameters holds that a type of this in a comment, for which
// TypeScript adds a parameter, moves no argument to another parameter.
func TestCommentsMakeNoParameters(test *testing.T) {
	test.Parallel()

	const types = "export declare function rawOf(raw: number, limit: PositiveOrZeroNumber): number;\n"

	expectMessages(test, analyzePackages(test, packageOfPrices(types,
		"/** @this {void} */\nexport function rawOf(raw, limit) { return raw; }\n",
		"import { rawOf } from \"pricing\";\nexport function raw(): PositiveOrZeroNumber { return rawOf(-1, 1); }\n",
	)), "[CP200]")

	expectMessages(test, analyzePackages(test, packageOfPrices(
		"export declare function rawOf(raw: number, name: string): number;\n",
		"/** @this {void} */\nexport function rawOf(raw, name) { return raw; }\n",
		"import { rawOf } from \"pricing\";\nexport function raw(): number { return rawOf(-1, \"\"); }\n")))
}

// TestVariablesInTheirOwnValueEnd holds that the analysis ends for a variable whose value
// names the variable itself, also through another one.
func TestVariablesInTheirOwnValueEnd(test *testing.T) {
	test.Parallel()

	for name, shim := range map[string]string{
		"module":                   "var module = module || {};\n",
		"require":                  "var require = require || function () {};\n",
		"module in two variables":  "var first = module || second;\nvar second = first || module;\n",
		"require in two variables": "var first = require || second;\nvar second = first || require;\n",
	} {
		test.Run(name, func(test *testing.T) {
			test.Parallel()

			analyzePackages(test, withFiles(
				commonPackage(clamp+exportOfName+"require(\"./shim\");\n", ""),
				map[string]string{"node_modules/pricing/shim.js": shim}))
		})
	}

	for name, script := range map[string]string{
		"itself":                        "var priceOf = priceOf;\n" + exportOfName,
		"each other":                    "var priceOf = other;\nvar other = priceOf;\n" + exportOfName,
		"the whole":                     "var api = api;\nmodule.exports = api;\n",
		"the whole through another one": "var api = other;\nvar other = api;\nmodule.exports = api;\n",
	} {
		test.Run(name, func(test *testing.T) {
			test.Parallel()

			expectUndecided(test, commonPackage(script, ""))
		})
	}
}

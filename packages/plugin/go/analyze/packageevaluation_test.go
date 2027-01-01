package analyze_test

import "testing"

// TestStatementsThatThrowProveNothing holds the forms that end a call with an error, or run
// code that stands in none of its statements.
func TestStatementsThatThrowProveNothing(test *testing.T) {
	test.Parallel()

	for name, body := range map[string]string{
		"using":                             "using price = 5; return -1;",
		"a list as an argument":             "return typeof Math.sumPrecise([1, -1]) === \"number\" ? -1 : 0;",
		"a variable before its declaration": "limit = 5; let limit; return -1;",
		"an undeclared variable":            "missing = 5; return -1;",
	} {
		test.Run(name, func(test *testing.T) {
			test.Parallel()

			expectUndecided(test, packageOfPrices(declaredClamp,
				"export function priceOf(amount) { "+body+" }\n", usedClamp))
		})
	}

	// The first assignment to an imported name throws, too.
	expectUndecided(test, withFiles(packageOfPrices(declaredClamp,
		"import { limit } from \"./limit.js\";\nexport function priceOf(amount) { limit = 5; return -1; }\n",
		usedClamp), map[string]string{inPackage + "limit.js": "export let limit = 1;\n"}))

	for name, limits := range map[string]string{
		"a constant of a pattern": "const { limit } = { limit: 1 };",
		"a constant of a list":    "const [limit] = [1];",
		"using":                   "using limit = null;",
	} {
		test.Run(name, func(test *testing.T) {
			test.Parallel()

			expectUndecided(test, packageOfPrices(declaredClamp,
				limits+" export function priceOf(amount) { limit = 5; return -1; }\n", usedClamp))
		})
	}

	// This assignment succeeds.
	expectMessages(test, analyzePackages(test, packageOfPrices(declaredClamp,
		"let limit; export function priceOf(amount) { limit = 5; return -1; }\n", usedClamp)),
		wrongResultOf(runningModule))

	// The second assignment throws, so the function gives no value.
	expectMessages(test, analyzePackages(test, packageOfPrices(declaredClamp,
		"export function priceOf(amount) { const price = 0; price = -1; return price; }\n", usedClamp)))
}

// TestCallsThroughEveryFormOfAnImportAreRead holds that parentheses and types around the
// name of a package do not stop the plugin, and that a function that is the whole package
// is followed.
func TestCallsThroughEveryFormOfAnImportAreRead(test *testing.T) {
	test.Parallel()

	const (
		inPrice  = " in price"
		promised = "export async function price(amount: number): Promise<PositiveOrZeroNumber> { "
	)

	for name, imported := range map[string]string{
		"parentheses": `import(("pricing"))`,
		"as const":    `import("pricing" as const)`,
	} {
		test.Run(name, func(test *testing.T) {
			test.Parallel()

			call := "(await " + imported + ").priceOf(amount)"
			project := packageOfPrices(declaredClamp, wrongClamp, promised+"return "+call+"; }\n")
			expectValuesAndEnds(test, analyzeProject(test, project), []string{unprovenCode, awaitWarning}, []string{
				notProvenEnd("return " + call + "; in price"), notProvenEnd(call + inPrice),
				notProvenEnd("await " + imported + inPrice), notProvenEnd(imported + inPrice),
			})
		})
	}

	expectMessages(test, analyzePackages(test, withFiles(packageOfPrices(
		"declare function priceOf(amount: number): PositiveOrZeroNumber;\nexport = priceOf;\n",
		wrong+"module.exports = priceOf;\n",
		"import priceOf = require(\"pricing\");\n"+
			"export function price(amount: number): PositiveOrZeroNumber { return priceOf(amount); }\n"),
		map[string]string{modulesOfUses: commonManifest})), wrongResultOf(runningModule))
}

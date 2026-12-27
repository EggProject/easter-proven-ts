package analyze_test

import "testing"

// TestStatementsThatThrowProveNothing holds the forms that end a call with an error, or run
// code that stands in none of its statements.
func TestStatementsThatThrowProveNothing(test *testing.T) {
	test.Parallel()

	for name, body := range map[string]string{
		"using":                 "using price = 5; return -1;",
		"a list as an argument": "return typeof Math.sumPrecise([1, -1]) === \"number\" ? -1 : 0;",
	} {
		test.Run(name, func(test *testing.T) {
			test.Parallel()

			expectUndecided(test, packageOfPrices(declaredClamp,
				"export function priceOf(amount) { "+body+" }\n", usedClamp))
		})
	}

	// The second assignment throws, so the function gives no value.
	expectMessages(test, analyzePackages(test, packageOfPrices(declaredClamp,
		"export function priceOf(amount) { const price = 0; price = -1; return price; }\n", usedClamp)))
}

// TestCallsThroughEveryFormOfAnImportAreRead holds that parentheses and types around the
// name of a package do not stop the plugin, and that a function that is the whole package
// is followed.
func TestCallsThroughEveryFormOfAnImportAreRead(test *testing.T) {
	test.Parallel()

	const promised = "export async function price(amount: number): Promise<PositiveOrZeroNumber> { "

	for name, main := range map[string]string{
		"parentheses": promised + "return (await import((\"pricing\"))).priceOf(amount); }\n",
		"as const":    promised + "return (await import(\"pricing\" as const)).priceOf(amount); }\n",
	} {
		test.Run(name, func(test *testing.T) {
			test.Parallel()

			expectMessages(test, analyzePackages(test, packageOfPrices(declaredClamp, wrongClamp, main)),
				"[CP200]")
		})
	}

	expectMessages(test, analyzePackages(test, withFiles(packageOfPrices(
		"declare function priceOf(amount: number): PositiveOrZeroNumber;\nexport = priceOf;\n",
		wrong+"module.exports = priceOf;\n",
		"import priceOf = require(\"pricing\");\n"+
			"export function price(amount: number): PositiveOrZeroNumber { return priceOf(amount); }\n"),
		map[string]string{modulesOfUses: commonManifest})), wrongResultOf(runningModule))
}

package analyze_test

import (
	"slices"
	"strings"
	"testing"
)

// TestFunctionValueBorrowsItsArguments verifies that a function which nobody can name
// only borrows what it gets, unless a function of the project writes it, or keeps it
// under a weaker type or for a later write.
func TestFunctionValueBorrowsItsArguments(test *testing.T) {
	test.Parallel()
	expectPrograms(test, "borrowed-by-functions-without-a-name.txt")
}

// TestObjectsOfACopiedList verifies that the objects of a copied list are those of
// the list, for a function that stores them.
func TestObjectsOfACopiedList(test *testing.T) {
	test.Parallel()
	expectPrograms(test, "objects-of-a-copied-list.txt")
}

// TestResultHoldsAnArgument verifies that an object stays with the caller when only
// the result of the call holds it, and that the result can still change it.
func TestResultHoldsAnArgument(test *testing.T) {
	test.Parallel()
	expectPrograms(test, "results-that-hold-an-argument.txt")
}

// TestBodyBehindOverloads verifies that the types of the body count, and not only
// those of the overload that TypeScript chooses.
func TestBodyBehindOverloads(test *testing.T) {
	test.Parallel()
	expectPrograms(test, "bodies-behind-overloads.txt")
}

// TestOneObjectInTwoPartsOfAnArgument verifies that a function does not get one object
// in two parts of an argument when it writes one of them under a weaker type.
func TestOneObjectInTwoPartsOfAnArgument(test *testing.T) {
	test.Parallel()
	expectPrograms(test, "one-object-in-two-parts-of-an-argument.txt")
}

// TestFunctionThatANamespaceGives verifies that a namespace can stand behind the type
// of an object with a method, with any function in the place of the method.
func TestFunctionThatANamespaceGives(test *testing.T) {
	test.Parallel()
	expectPrograms(test, "functions-that-a-namespace-gives.txt")
}

// TestCallbackThatLoosensItsArgument verifies that an argument is given away when a
// function that can stand behind a callback reaches it, or a part of it, under a type
// that allows more than the parameter does.
func TestCallbackThatLoosensItsArgument(test *testing.T) {
	test.Parallel()
	expectPrograms(test, "callbacks-that-loosen-an-argument.txt")
}

// TestMethodThatHidesAFieldOfAPackageType verifies that a type which only a package
// writes counts too, when an object of it has the field that the method hides.
func TestMethodThatHidesAFieldOfAPackageType(test *testing.T) {
	test.Parallel()

	const program = "import type { PositiveOrZeroNumber } from \"@easter-proven-ts/types\";\n" +
		"import type { Heavy } from \"shop\";\n" +
		"interface Goods { price: PositiveOrZeroNumber }\n" +
		"const kept: { weight: number }[] = [];\n" +
		"export function put(goods: { readonly weight: number }): void { kept.push(goods); }\n" +
		"interface Rule { take(goods: Goods): void }\n" +
		"interface HeavyRule { take(goods: Heavy): void }\n" +
		"export function read(rule: Rule, goods: Goods): PositiveOrZeroNumber {\n" +
		"  rule.take(goods); return goods.price;\n}\n" +
		"export function start(): Rule { const rule: HeavyRule = { take: put }; return rule; }\n"

	messages := analyzeProject(test, temporaryProject{
		files: map[string]string{
			"src/node_modules/shop/index.d.ts": "export interface Heavy { price: number; weight: number }\n",
			mainFile:                           program,
		},
		links: nil, options: nil, roots: []string{mainFile}, exclude: nil,
	})

	if !slices.ContainsFunc(messages, func(message string) bool {
		return strings.Contains(message, "goods is used after it was moved into parameter goods of rule.take")
	}) {
		test.Errorf("the hidden field of the package type was not seen: %q", messages)
	}
}

package analyze_test

import (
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

// TestTypesThatDoNotShowACondition verifies that a type whose structure is not read, or
// that leaves out a setter, counts as one with the conditions that it names.
func TestTypesThatDoNotShowACondition(test *testing.T) {
	test.Parallel()
	expectPrograms(test, "types-that-do-not-show-a-condition.txt")
}

// TestTypesThatCanBeWritten verifies that a type without a field that is not readonly still
// counts as one that code can write, through a setter, a symbol, a private field or a method
// of a type that it extends.
func TestTypesThatCanBeWritten(test *testing.T) {
	test.Parallel()
	expectPrograms(test, "types-that-can-be-written.txt")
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

// TestChangeAfterACallThatCanKeepTheArgument verifies that an object which a function that
// nobody can name can hold is not changed through a weaker type afterwards.
func TestChangeAfterACallThatCanKeepTheArgument(test *testing.T) {
	test.Parallel()
	expectPrograms(test, "changes-after-a-call-that-can-keep-the-argument.txt")
}

// TestMembersThatAShapeLeavesOut verifies that a function which nobody can name counts,
// too, when it reaches the argument through an accessor, an inherited member or the type
// argument of a generic type.
func TestMembersThatAShapeLeavesOut(test *testing.T) {
	test.Parallel()
	expectPrograms(test, "members-that-a-shape-leaves-out.txt")
}

// TestMethodThatHidesAFieldOfAPackageType verifies that a type which only a package
// writes counts too, when an object of it has the field that the method hides.
func TestMethodThatHidesAFieldOfAPackageType(test *testing.T) {
	test.Parallel()

	const (
		moved = "goods is used after it was moved into parameter goods of rule.take"
		types = "export class Heavy { price: number; weight: number; label: string }\n" +
			"export interface HeavyRule { take(goods: Heavy): void }\n" +
			"export const heavy: Heavy;\n" +
			"export function later(): Promise<Heavy>;\n"
		program = "import type { PositiveOrZeroNumber } from \"@easter-proven-ts/types\";\n" +
			"import { Heavy, heavy, later } from \"shop\";\nimport type { HeavyRule } from \"shop\";\n" +
			"interface Goods { price: PositiveOrZeroNumber; label: string }\n" +
			"interface Rule { take(goods: Goods): void }\n" +
			"function put(goods: { price: number; weight: number }): void { goods.price = -1; }\n" +
			"export function start(): Rule { const rule: HeavyRule = { take: put }; return rule; }\n" +
			"export function read(rule: Rule, goods: Goods): number { rule.take(goods); return goods.price; }\n"
	)

	for name, use := range map[string]string{
		"a type":             "export function use(value: Heavy): number { return value.price; }\n",
		"a new object":       "export function use(): number { return new Heavy().price; }\n",
		"a constant":         "export function use(): number { return heavy.price; }\n",
		"an awaited promise": "export async function use(): Promise<number> { return (await later()).price; }\n",
	} {
		test.Run(name, func(test *testing.T) {
			test.Parallel()

			messages := analyzeProject(test, temporaryProject{
				files: map[string]string{"src/node_modules/shop/index.d.ts": types, mainFile: program + use},
				links: nil, options: nil, roots: []string{mainFile}, exclude: nil,
			})

			if !strings.Contains(strings.Join(messages, "\n"), moved) {
				test.Errorf("the hidden field of the package type was not seen: %q", messages)
			}
		})
	}
}

package analyze_test

import (
	"fmt"
	"slices"
	"strings"
	"testing"
)

const typeOperators = `import type { PositiveOrZeroNumber as Price } from "@easter-proven-ts/types";
interface Item { price: Price; readonly name?: string; tags: string[] }
interface Tree { value: Price; children: Tree[]; parent?: Tree }
type Deep<Type> = { readonly [Key in keyof Type]: Deep<Type[Key]> };
type DeepPartial<Type> = Type extends object ? { [Key in keyof Type]?: DeepPartial<Type[Key]> } : Type;
type Mutable<Type> = { -readonly [Key in keyof Type]-?: Type[Key] };
type ElementOf<Type> = Type extends readonly (infer Element)[] ? Element : never;
type Boxed<Type> = { value: Type; list: Type[]; pair: [Type, Type] };
type Wrapped<Type> = Type extends unknown ? [Type] : never;
type Getters<Type> = { [Key in keyof Type as Key extends string ? ` + "`get_${Key}`" + ` : never]: Type[Key] };
type IsNever<Type> = [Type] extends [never] ? true : false;
type PriceOf<Type> = Type extends { price: infer Found } ? Found : "none";
`

// TestTypesAgreeWithTheChecker resolves many types that are computed from other
// types. The plugin compares each of them with the type of the checker, and
// reports the ones that differ, or that it cannot resolve.
func TestTypesAgreeWithTheChecker(test *testing.T) {
	test.Parallel()

	operators := []string{
		"Partial<%s>", "Required<%s>", "Readonly<%s>", "Deep<%s>", "Mutable<%s>", "NonNullable<%s>", "ElementOf<%s>",
		"Boxed<%s>", "Wrapped<%s>", "Wrapped<ElementOf<%s>>", "IsNever<%s>", "DeepPartial<%s>",
		"Extract<%s, object>", "Exclude<%s, undefined | string>", "Deep<Mutable<%s>>",
	}
	operands := []string{
		itemName, "Item[]", "readonly Item[]", "Price", "Price | undefined", "Item | Price", "Tree", "never", "null",
		"{ a?: Price; readonly b: Item }", "(Price | undefined)[]", "`a${string}`", "Item & { extra: Price }",
		"{ readonly 5: Price; name: string }",
	}
	compared := []string{
		"keyof Item", "keyof { 5: Price; name: string }", "Getters<{ readonly 5: Price; name: string }>",
		"Required<[Item, Price]>", "Deep<[Item, Price]>", "NonNullable<null | undefined>",
		"PriceOf<Item>", "PriceOf<Tree>", "PriceOf<Item & { extra: Price }>", "PriceOf<never>",
	}

	compared = slices.Grow(compared, len(operators)*len(operands))

	var source strings.Builder

	source.WriteString(typeOperators)

	for _, operator := range operators {
		for _, operand := range operands {
			compared = append(compared, fmt.Sprintf(operator, operand))
		}
	}

	for index, written := range compared {
		fmt.Fprintf(&source, "export function value%d(value: { of: %s }): void { void value; }\n", index, written)
	}

	for _, message := range analyzePackages(test, temporaryProject{
		files: map[string]string{mainModule: source.String()}, links: nil, options: nil, roots: nil, exclude: nil,
	}) {
		test.Error(message)
	}
}

// TestIntersectionsOfObjects verifies that an intersection of object types is proven like
// one object type with the fields of all of them.
func TestIntersectionsOfObjects(test *testing.T) {
	test.Parallel()
	expectPrograms(test, "intersections-of-objects.txt")
}

// TestAccessorsWithTwoTypes verifies that a read has the type of the get of a field, and
// a write that of its set.
func TestAccessorsWithTwoTypes(test *testing.T) {
	test.Parallel()
	expectPrograms(test, "accessors-with-two-types.txt")
}

// TestPartsOfAParameter verifies that the names of a destructured parameter are proven
// like parameters with the types of their parts.
func TestPartsOfAParameter(test *testing.T) {
	test.Parallel()
	expectPrograms(test, "parts-of-a-parameter.txt")
}

// TestCopiesMadeByASpread verifies that a write into a copy asks for the
// condition of the field in what was copied, and for none that it does not have.
func TestCopiesMadeByASpread(test *testing.T) {
	test.Parallel()
	expectPrograms(test, "copies-made-by-a-spread.txt")
}

// TestTypesThatNameAnother verifies that typeof a field, and the default of a type
// parameter, keep the condition and the doubt of the type that they name.
func TestTypesThatNameAnother(test *testing.T) {
	test.Parallel()
	expectPrograms(test, "types-that-name-another.txt")
}

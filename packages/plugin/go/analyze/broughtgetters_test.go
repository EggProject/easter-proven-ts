package analyze_test

import (
	"fmt"
	"slices"
	"strings"
	"testing"

	"github.com/EggProject/easter-proven-ts/packages/plugin/go/settings"
)

// outsideModule declares code outside the project.
const outsideModule = "outside.d.ts"

// largeType declares a function whose result has parts up to the given number, each
// with a type of its own and a member that can be a getter.
func largeType(last int) string {
	var types, members strings.Builder

	for number := settings.EmptyLength; number <= last; number++ {
		fmt.Fprintf(&types, "export interface Part%d { readonly value%d: number }\n", number, number)
		fmt.Fprintf(&members, "readonly part%d: Part%d; ", number, number)
	}

	return types.String() + "export declare function computed(compute: () => number): { " + members.String() + "};\n"
}

// getterAfter is a program that reads a getter of the last part of the type.
func getterAfter(last int) string {
	return fmt.Sprintf(`
import { computed, type Part%[1]d } from "./outside";
interface Item { price: number }
const shared: Item = { price: 5 };
export const made = computed((): number => { shared.price = 0; return 1; });
function run(part: Part%[1]d): number { return part.value%[1]d; }
export function wrong(product: Item, part: Part%[1]d): PositiveOrZeroNumber {
	if (product.price !== 5) { return 0; }
	const read: number = run(part);
	return read === 0 ? 0 : product.price - 5;
}
`, last)
}

// TestGetterInALargeTypeIsRead verifies that a getter of an object of a package
// ends the facts, however many types stand before it: within the search, and
// after the search has ended.
func TestGetterInALargeTypeIsRead(test *testing.T) {
	test.Parallel()

	for name, last := range map[string]int{
		"a small type":      settings.MaximumPathSteps,
		"within the search": settings.MaximumSearchedTypes + settings.MaximumSearchedTypes,
		"beyond the search": settings.MaximumBroughtTypes + settings.MaximumSearchedTypes,
	} {
		test.Run(name, func(test *testing.T) {
			test.Parallel()

			messages := strings.Join(projectMessages(test, []moduleFile{
				{name: outsideModule, text: largeType(last)},
				{name: mainModule, text: libraryImport + getterAfter(last)},
			}), lineEnd)
			if !strings.Contains(messages, "return value of wrong") {
				test.Errorf("the getter is not seen: %s", messages)
			}
		})
	}
}

// TestMembersOfTheLibraryRunNothing verifies that the length of an array and
// the size of a Map keep the facts when the search for the
// getters of packages has ended.
func TestMembersOfTheLibraryRunNothing(test *testing.T) {
	test.Parallel()

	expectMessages(test, slices.DeleteFunc(projectMessages(test, []moduleFile{
		{name: outsideModule, text: largeType(settings.MaximumBroughtTypes)},
		{name: mainModule, text: libraryImport + `
import { computed } from "./outside";
interface Item { price: number }
const shared: Item = { price: 5 };
export const made = computed((): number => { shared.price = 0; return 1; });
function sizes(list: number[], map: Map<string, number>): number { return list.length + map.size; }
export function kept(prices: Item[], list: number[], map: Map<string, number>): PositiveOrZeroNumber {
	if (prices.length !== 5) { return 0; }
	const read: number = sizes(list, map);
	return read === 0 ? 0 : prices.length - 5;
}
`},
	}), func(message string) bool { return strings.Contains(message, `import of "./outside"`) }))
}

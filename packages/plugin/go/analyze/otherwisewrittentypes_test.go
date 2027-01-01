package analyze_test

import (
	"testing"

	"github.com/EggProject/easter-proven-ts/packages/plugin/go/settings"
)

// The declaration of a type is not always where the type is named, and TypeScript does not
// always show the type that is written. Each test here has a program that is correct and one
// that is wrong.

// TestTypesThatTheCompilerWritesOtherwise verifies that a type is recognized when TypeScript
// keeps an empty object type beside it, or shows only the wider of two types.
func TestTypesThatTheCompilerWritesOtherwise(test *testing.T) {
	test.Parallel()
	expectPrograms(test, "types-that-the-compiler-writes-otherwise.txt")
}

const (
	pricedModule  = "src/item.ts"
	pricedClasses = `import type { PositiveOrZeroNumber } from "@easter-proven-ts/types";
export class Plain { count: number = 1; raise(): void { this.count = -2; } }
export class Item { price: PositiveOrZeroNumber = 1; raise(): void { this.price = 2; } }
`
)

// TestClassWithAnInterfaceOfAnotherFile verifies that the fields which declare module adds to
// a class belong to it, and that this in the class still has the type of the class.
func TestClassWithAnInterfaceOfAnotherFile(test *testing.T) {
	test.Parallel()
	expectMessages(test, analyzePackages(test, temporaryProject{
		files: map[string]string{pricedModule: pricedClasses, mainFile: `
import type { PositiveOrZeroNumber } from "@easter-proven-ts/types";
import type { Item, Plain } from "./item";
declare module "./item" {
  interface Plain { note?: string }
  interface Item { cost?: PositiveOrZeroNumber }
}
export function right(item: Item, plain: Plain): number { item.cost = 1; return plain.count + item.price; }
export function wrongCost(item: Item): void { item.cost = -1; }
export function wrongPrice(item: Item): void { item.price = -1; }
`},
		links: nil, options: nil, roots: nil, exclude: nil,
	}),
		"Contract violated: value assigned to item.cost in wrongCost",
		"Contract violated: value assigned to item.price in wrongPrice",
	)
}

// TestTypesThatTypeScriptRefuses verifies that the plugin ends on a type or a constant that is
// made of itself, so that the error of TypeScript is seen.
func TestTypesThatTypeScriptRefuses(test *testing.T) {
	test.Parallel()

	for name, source := range map[string]string{
		"a promise of itself": `
type Next = Promise<Next | undefined>;
export async function wait(next: Next): Promise<void> { await next; }
`,
		"a list of itself": `
export function count(): number { const list = [list]; const other = [list]; return other.length; }
`,
	} {
		test.Run(name, func(test *testing.T) {
			test.Parallel()

			messages := analyzePackages(test, temporaryProject{
				files: map[string]string{mainModule: source}, links: nil, options: nil, roots: nil, exclude: nil,
			})
			if len(messages) == settings.EmptyLength {
				test.Fatal("want the error of TypeScript, got none")
			}
		})
	}
}

package analyze_test

import (
	"strings"
	"testing"
)

// TestChecksOfRecursiveTypes verifies which checks remember what they have
// checked: only those of types that are parts of themselves pay for it.
func TestChecksOfRecursiveTypes(test *testing.T) {
	test.Parallel()

	for name, one := range map[string]struct {
		source    string
		remembers bool
	}{
		"a type that is not recursive": {remembers: false, source: `
export interface Item { readonly price: PositiveInteger; readonly labels: readonly string[] }
export function priceOf(item: Item): PositiveInteger { return item.price; }
`},
		"a method that takes the type": {remembers: false, source: `
export interface Item { readonly price: PositiveInteger; isEqual(other: Item): boolean }
export function priceOf(item: Item): PositiveInteger { return item.price; }
`},
		"a type that holds itself": {remembers: true, source: `
export interface Item { readonly price: PositiveInteger; readonly next?: Item }
export function priceOf(item: Item): PositiveInteger { return item.price; }
`},
		"two types that hold each other": {remembers: true, source: `
export interface Item { readonly price: PositiveInteger; readonly shelf: Shelf }
export interface Shelf { readonly items: readonly Item[] }
export function priceOf(item: Item): PositiveInteger { return item.price; }
`},
	} {
		test.Run(name, func(test *testing.T) {
			test.Parallel()

			text := emittedModule(test, one.source)
			if strings.Contains(text, "__mark(") != one.remembers {
				test.Errorf("want %t for a check that remembers, got:\n%s", one.remembers, text)
			}
		})
	}
}

// TestChecksStandBehindDirectives verifies where the entry checks of a function
// stand: "use server" counts only before every other statement, and super(...) runs code.
func TestChecksStandBehindDirectives(test *testing.T) {
	test.Parallel()

	text := emittedModule(test, `
export function first(price: PositiveInteger): void { "use strict"; "use server"; void price; }
export function second(price: PositiveInteger): void { "use server"
  void price; }
export class Base { constructor(readonly price: number) {} }
export class Item extends Base { constructor(price: PositiveInteger) { super(price) } }
`)

	if strings.Contains(text, "{ super(price)") || !strings.Contains(text, "; super(price)") {
		test.Errorf("no check right before super(price) in the emitted module:\n%s", text)
	}

	for _, want := range []string{
		`{ "use strict"; "use server";; __easterProvenTs_`,
		`{ "use server"; __easterProvenTs_`,
	} {
		if !strings.Contains(text, want) {
			test.Errorf("no %s in the emitted module:\n%s", want, text)
		}
	}
}

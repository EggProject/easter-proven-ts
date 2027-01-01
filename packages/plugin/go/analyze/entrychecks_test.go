package analyze_test

import (
	"slices"
	"strings"
	"testing"

	"github.com/samchon/ttsc/packages/ttsc/driver"

	"github.com/EggProject/easter-proven-ts/packages/plugin/go/internal/testenvironment"
	"github.com/EggProject/easter-proven-ts/packages/plugin/go/settings"
	"github.com/EggProject/easter-proven-ts/packages/plugin/go/smt"
)

// checksBefore reports whether the emitted text has a check right before an expression.
func checksBefore(test *testing.T, options, source, expression string) bool {
	test.Helper()

	solver := &smt.Solver{Path: testenvironment.Z3(test), Rlimit: settings.ResourceLimit}
	modules := []moduleFile{{name: mainModule, text: source}}

	result := analyzeModulesAs(test, commonJavaScriptModules+options, modules, solver)
	// Nothing shows that a decorator ends, which says nothing about the place of a check.
	others := slices.DeleteFunc(slices.Clone(result.Diagnostics), func(one driver.Diagnostic) bool {
		return strings.Contains(one.Message, "a decorator is not analysed")
	})
	if len(others) != settings.EmptyLength || len(result.Rewritten) != oneModule {
		test.Fatalf("want one rewritten module and no other message, got %v", others)
	}

	for _, text := range result.Rewritten {
		return strings.Contains(text, `"), (`+expression+`))`)
	}

	return false
}

// TestADefaultValueThatRunsCodeStandsBehindTheChecks verifies which default values get the checks of the
// parameters before them, and that a value that runs nothing stays as it is written.
func TestADefaultValueThatRunsCodeStandsBehindTheChecks(test *testing.T) {
	test.Parallel()

	for value, isChecked := range map[string]bool{
		`"tea"`:                               false,
		"`tea`":                               false,
		"-1":                                  false,
		"true":                                false,
		"/tea/":                               false,
		"(null)":                              false,
		"fixed":                               false,
		"(fixed as unknown)":                  false,
		"(): number => make()":                false,
		"[1, , [fixed]]":                      false,
		`{ "a": 1, fixed }`:                   false,
		`(fixed === 1 ? "tea" : typeof held)`: false,
		"(shared = fixed)":                    true,
		"[make()]":                            true,
		"[...several]":                        true,
		"{ a: make() }":                       true,
		"{ [make()]: 1 }":                     true,
		"{ ...held }":                         true,
		"-make()":                             true,
		"make()":                              true,
		"held.price":                          true,
		"`${make()}`":                         true,
		"(fixed > 1 ? make() : fixed)":        true,
		"class Own { static made = make() }":  true,
	} {
		test.Run(value, func(test *testing.T) {
			test.Parallel()

			source := `
const fixed = 1;
let shared = 0;
export function last(): number { return shared; }
const several: readonly number[] = [];
const held: { readonly price: number } = { price: 1 };
function make(): number { return fixed; }
export function used(price: number, kept: unknown = ` + value + `): boolean { return kept === price; }
`
			if checksBefore(test, "", source, value) != isChecked {
				test.Errorf("want checks before %s: %t", value, isChecked)
			}
		})
	}
}

// TestAKeyThatIsANameStaysAsItIsWritten verifies that a computed key that is a name gets no check, and one
// that reads a member, which can have a getter, or calls a function gets it.
func TestAKeyThatIsANameStaysAsItIsWritten(test *testing.T) {
	test.Parallel()

	for key, isChecked := range map[string]bool{
		"name": false, "(name)": false, "Keys.Price": true, `Keys["Price"]`: true, "Keys[named(price)]": true,
		"named(price)": true,
	} {
		source := `
const name = "price";
enum Keys { Price = "price", price = "price" }
function named(from: number): "price" { return from > 0 ? "price" : "price"; }
export function used(price: number, { [` + key + `]: kept }: { readonly price: number }): number {
  return name === Keys.Price || named(1) === name ? kept : price;
}
`
		if checksBefore(test, "", source, key) != isChecked {
			test.Errorf("want checks before %s: %t", key, isChecked)
		}
	}
}

// TestAFieldStandsBehindTheChecksOfTheProperties verifies where the first field that runs code gets the
// checks of the parameter properties: where TypeScript gives the properties their values before it.
func TestAFieldStandsBehindTheChecksOfTheProperties(test *testing.T) {
	test.Parallel()

	const (
		early      = `,"target":"ES2021"`
		moved      = `,"useDefineForClassFields":false`
		earlyMoved = early + `,"useDefineForClassFields":true`
		start      = "export class Made { "
		value      = "one: number = 1; "
		end        = " constructor(readonly price: number) {} keep(): number { return this.price; } }"
		field      = "kept: number = this.keep();"
		private    = "readonly #kept: number = this.keep(); read(): number { return this.#kept; }"
		accessor   = "accessor " + field
		derived    = "class Base {} export class Made extends Base { " + field +
			" constructor(readonly price: number) { super(); } keep(): number { return this.price; } }"
		plain = field + " constructor(price: number) { price.toFixed(); } keep(): number { return 1; } }"
	)

	for name, one := range map[string]struct {
		options, class string
		isChecked      bool
	}{
		"field":                        {options: moved, class: start + field + end, isChecked: true},
		"field of an early target":     {options: early, class: start + field + end, isChecked: true},
		"defined by the constructor":   {options: earlyMoved, class: start + field + end, isChecked: true},
		"behind a value":               {options: moved, class: start + value + field + end, isChecked: true},
		"field in the class":           {options: "", class: start + field + end, isChecked: false},
		"private":                      {options: moved, class: start + private + end, isChecked: false},
		"private of an early target":   {options: early, class: start + private + end, isChecked: true},
		"private beside a field":       {options: moved, class: start + value + private + end, isChecked: true},
		"accessor":                     {options: moved, class: start + accessor + end, isChecked: false},
		"accessor beside a field":      {options: moved, class: start + value + accessor + end, isChecked: true},
		"derived class":                {options: moved, class: derived, isChecked: false},
		"parameter without a property": {options: moved, class: start + plain, isChecked: false},
	} {
		test.Run(name, func(test *testing.T) {
			test.Parallel()

			if checksBefore(test, one.options, one.class, "this.keep()") != one.isChecked {
				test.Errorf("want checks before the field: %t", one.isChecked)
			}
		})
	}
}

// TestADecoratorMovesAPrivateField verifies that a private field of a class without a public value gets
// the checks exactly where a decorator makes TypeScript move it into the constructor.
func TestADecoratorMovesAPrivateField(test *testing.T) {
	test.Parallel()

	const (
		moved   = `,"useDefineForClassFields":false`
		legacy  = moved + `,"experimentalDecorators":true`
		start   = "class Made { @kept "
		method  = "made(): number { return 1; } "
		private = "readonly #kept: number = this.keep(); "
		unset   = "two?: number; "
	)

	for name, one := range map[string]struct {
		options, class string
		isChecked      bool
	}{
		"decorated method":     {options: moved, class: start + method + private, isChecked: true},
		"field before a field": {options: moved, class: start + private + unset, isChecked: true},
		"static method":        {options: moved, class: start + "static " + method + private, isChecked: false},
		"class":                {options: moved, class: "@kept class Made { " + private, isChecked: false},
		"private field":        {options: moved, class: start + private, isChecked: false},
		"not the standard":     {options: legacy, class: start + method + private, isChecked: false},
	} {
		test.Run(name, func(test *testing.T) {
			test.Parallel()

			source := "function kept(...given: readonly unknown[]): void { given; } " + one.class +
				"constructor(readonly price: number) {} keep(): number { return this.price; } " +
				"read(): number { return this.#kept; } } export const made: Made = new Made(1);"
			if checksBefore(test, one.options, source, "this.keep()") != one.isChecked {
				test.Errorf("want checks before the field: %t", one.isChecked)
			}
		})
	}
}

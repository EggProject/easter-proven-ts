package analyze_test

import (
	"strings"
	"testing"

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
	if len(result.Diagnostics) != settings.EmptyLength || len(result.Rewritten) != oneModule {
		test.Fatalf("want one rewritten module and no message, got %v", result.Diagnostics)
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
		`"tea"`:                          false,
		"`tea`":                          false,
		"-1":                             false,
		"true":                           false,
		"/tea/":                          false,
		"(null)":                         false,
		"fixed":                          false,
		"(fixed as unknown)":             false,
		"(): number => make()":           false,
		"[1, , [fixed]]":                 false,
		`{ "a": 1, fixed }`:              false,
		"[make()]":                       true,
		"[...several]":                   true,
		"{ a: make() }":                  true,
		"{ [make()]: 1 }":                true,
		"{ ...held }":                    true,
		"-make()":                        true,
		"make()":                         true,
		"held.price":                     true,
		"`${make()}`":                    true,
		"(fixed > 1 ? make() : fixed)":   true,
		"class { static made = make() }": true,
	} {
		test.Run(value, func(test *testing.T) {
			test.Parallel()

			source := `
const fixed = 1;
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

// TestAKeyThatIsANameStaysAsItIsWritten verifies that a computed key that a declaration file repeats gets
// no check, and one that calls a function gets it.
func TestAKeyThatIsANameStaysAsItIsWritten(test *testing.T) {
	test.Parallel()

	for key, isChecked := range map[string]bool{"name": false, "Keys.Price": false, "named(price)": true} {
		source := `
const name = "price";
enum Keys { Price = "price" }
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

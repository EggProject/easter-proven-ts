package analyze_test

import "testing"

// TestTypesReadFromTheirDeclarations verifies what the plugin reads out of a type that
// TypeScript shows without its condition: a field of a list, an overload, a then, two
// conditions of one number, and a type that names a part of itself.
func TestTypesReadFromTheirDeclarations(test *testing.T) {
	test.Parallel()
	expectPrograms(test, "types-read-from-their-declarations.txt")
}

// TestTypeofWhatADefaultExportGives verifies that the plugin finds the condition of what a
// function without a name returns, which another file exports as its default.
func TestTypeofWhatADefaultExportGives(test *testing.T) {
	test.Parallel()

	const main = "import make from \"./made\";\nconst box = { value: make() };\n" +
		"export function made(): typeof box { return { value: -1 }; }\n"

	for name, one := range map[string]struct {
		made string
		want []string
	}{
		"without a condition": {made: "export default (): number => 1;\n", want: nil},
		"with a condition": {
			made: "import type { PositiveOrZeroNumber } from \"@easter-proven-ts/types\";\n" +
				"export default (): PositiveOrZeroNumber => 1;\n",
			want: []string{
				"Contract not proven for return value of made", "Contract not proven for return value of made",
			},
		},
	} {
		test.Run(name, func(test *testing.T) {
			test.Parallel()

			expectMessages(test, analyzeProject(test, temporaryProject{
				files: map[string]string{"src/made.ts": one.made, mainFile: main},
				links: nil, options: nil, roots: []string{mainFile}, exclude: nil,
			}), one.want...)
		})
	}
}

// TestTypeofAFieldThatHoldsAnImportedName verifies that the plugin follows an import when a field
// is written without its value: the condition stands in the file that exports the name.
func TestTypeofAFieldThatHoldsAnImportedName(test *testing.T) {
	test.Parallel()

	const (
		made = "import type { PositiveOrZeroNumber } from \"@easter-proven-ts/types\";\n" +
			"const price: PositiveOrZeroNumber = 1;\nexport default price;\n" +
			"export const cost: PositiveOrZeroNumber = 1;\nexport const free: number = 1;\n" +
			"export const make = (): PositiveOrZeroNumber => 1;\n"
		unproven = "Contract not proven for return value of given"
	)

	for name, one := range map[string]struct {
		main string
		want []string
	}{
		"without a condition": {
			main: "import { free } from \"./made\";\nconst item = { free };\n" +
				"export function given(): typeof item.free { return -1; }\n",
			want: nil,
		},
		"exported under its name": {
			main: "import { cost } from \"./made\";\nconst item = { cost };\n" +
				"export function given(): typeof item.cost { return -1; }\n",
			want: []string{unproven, unproven},
		},
		"as the default": {
			main: "import price from \"./made\";\nconst item = { price };\n" +
				"export function given(): typeof item.price { return -1; }\n",
			want: []string{unproven, unproven},
		},
		"in the whole object": {
			main: "import { cost } from \"./made\";\nconst item = { cost };\n" +
				"export function given(): typeof item { return { cost: -1 }; }\n",
			want: []string{unproven, unproven},
		},
		"called": {
			main: "import { make } from \"./made\";\nconst item = { make };\nconst box = { value: item.make() };\n" +
				"export function given(): typeof box { return { value: -1 }; }\n",
			want: []string{unproven, unproven},
		},
	} {
		test.Run(name, func(test *testing.T) {
			test.Parallel()

			expectMessages(test, analyzeProject(test, temporaryProject{
				files: map[string]string{"src/made.ts": made, mainFile: one.main},
				links: nil, options: nil, roots: []string{mainFile}, exclude: nil,
			}), one.want...)
		})
	}
}

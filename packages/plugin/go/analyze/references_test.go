package analyze_test

import (
	"maps"
	"testing"
)

// These tests hold what the plugin does with the files of a project that is
// listed under "references". The simplest cases have fixtures:
// loophole-referenced-errors and references-proven.

const (
	shopSource       = "shop/src/lowest.ts"
	shopDeclarations = "shop/out/lowest.d.ts"
	importedShop     = "../shop/out/lowest"
)

// referencingProject is a project with src/main.ts that lists the project
// shop under "references". The options are those of both projects, and the
// file names are those of the project shop.
func referencingProject(
	test *testing.T,
	options map[string]any,
	files map[string]string,
	referenced ...string,
) temporaryProject {
	test.Helper()

	shop := map[string]any{"composite": true, "rootDir": "src", outputOption: "out"}
	project := temporaryProject{
		files: files, links: nil, options: options, roots: []string{mainFile}, exclude: nil,
	}

	files[configurationFile] = projectConfigurationWith(test, project, map[string]any{
		"references": []map[string]string{{"path": "./shop"}},
	})

	maps.Copy(shop, options)

	project.options, project.roots = shop, referenced
	files["shop/"+configurationFile] = projectConfiguration(test, project)

	return project
}

func TestDeclarationsOfAReferencedProject(test *testing.T) {
	test.Parallel()

	const (
		rightSource = "import type { PositiveOrZeroNumber } from \"@easter-proven-ts/types\";\n" +
			"export function lowest(): PositiveOrZeroNumber { return 1; }\n"
		numberSource = "export function lowest(): number { return -1; }\n"
	)

	withoutRedirect := map[string]any{"disableSourceOfProjectReferenceRedirect": true}

	for name, one := range map[string]struct {
		options map[string]any
		source  string
		want    []string
	}{
		// TypeScript takes the source in place of the declarations.
		"the source is right": {options: nil, source: rightSource, want: nil},
		"the source is wrong": {options: nil, source: wrongFunction, want: []string{wrongFunctionReport}},
		"the source promises less than the declarations": {
			options: nil, source: numberSource, want: []string{unprovenPrice},
		},
		// Nothing ties the declarations to the source, not even a right one.
		"the declarations without the source": {
			options: withoutRedirect, source: rightSource, want: []string{notProvenImport(importedShop)},
		},
	} {
		test.Run(name, func(test *testing.T) {
			test.Parallel()

			expectMessages(test, analyzeProject(test, referencingProject(test, one.options, map[string]string{
				shopSource:       one.source,
				shopDeclarations: declaredLowest,
				mainFile:         callLowest(importedShop),
			}, "src/lowest.ts")), one.want...)
		})
	}
}

func TestErrorsOfAReferencedSource(test *testing.T) {
	test.Parallel()

	const (
		imported   = "import { count } from \"../shop/out/count\";\nexport const total: number = count;\n"
		wrongCount = "Type 'string' is not assignable to type 'number'"
	)

	for name, one := range map[string]struct {
		options map[string]any
		file    string
		text    string
		main    string
		want    []string
	}{
		"in TypeScript": {
			file: "count.ts", text: "// @ts-nocheck\nexport const count: number = \"\";\n",
			main: imported, options: nil, want: []string{wrongCount},
		},
		"in JavaScript": {
			file: "count.js", text: "/** @type {number} */\nexport const count = \"\";\n",
			main: imported, options: checkedJavaScript(), want: []string{wrongCount},
		},
		"in a declaration file": {
			file: "cell.d.ts", text: brokenCell, main: importOf("../shop/src/cell"),
			options: map[string]any{skipLibraryOption: true}, want: []string{brokenCellReport},
		},
		// Not an error of the types: the project that owns the file decides.
		"an unused name": {
			file: "count.ts", text: "const unused: number = 1;\nexport const count: number = 1;\n",
			main: imported, options: map[string]any{"noUnusedLocals": true}, want: nil,
		},
		"in JSON": {
			file: "count.json", text: "{ \"count\": 1 }\n",
			main:    "import { count } from \"../shop/src/count.json\";\nexport const total: number = count;\n",
			options: map[string]any{"resolveJsonModule": true}, want: nil,
		},
	} {
		test.Run(name, func(test *testing.T) {
			test.Parallel()

			expectMessages(test, analyzeProject(test, referencingProject(test, one.options, map[string]string{
				"shop/src/" + one.file: one.text,
				mainFile:               one.main,
			}, "src/"+one.file)), one.want...)
		})
	}
}

// An unused name makes no proof false, so what the project hides of it stays
// hidden. Next.js writes such a comment into .next/types/validator.ts.
func TestUnusedNames(test *testing.T) {
	test.Parallel()

	const (
		unused = "type Unused = number;\n"
		report = "'Unused' is declared but never used"
	)

	for name, one := range map[string]struct {
		text string
		want []string
	}{
		"hidden by a comment":      {text: "// @ts-ignore\n" + unused, want: nil},
		"hidden in the whole file": {text: hiddenErrors + unused, want: nil},
		"not hidden":               {text: unused, want: []string{report}},
		"beside a hidden error": {
			text: "// @ts-ignore\n" + unused + "// @ts-ignore\nexport const count: number = \"\";\n",
			want: []string{"Type 'string' is not assignable to type 'number'"},
		},
	} {
		test.Run(name, func(test *testing.T) {
			test.Parallel()

			expectMessages(test, analyzeProject(test, temporaryProject{
				files: map[string]string{mainFile: one.text + "export const one: number = 1;\n"},
				links: nil, options: map[string]any{"noUnusedLocals": true}, roots: []string{mainFile}, exclude: nil,
			}), one.want...)
		})
	}
}

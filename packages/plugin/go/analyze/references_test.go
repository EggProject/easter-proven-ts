package analyze_test

import (
	"encoding/json"
	"maps"
	"strings"
	"testing"

	"github.com/EggProject/easter-proven-ts/packages/plugin/go/settings"
)

// These tests hold what the plugin does with the files of a project that is
// listed under "references". The simplest cases have fixtures:
// loophole-referenced-errors and references-proven.

const (
	shopSource       = "shop/src/lowest.ts"
	shopDeclarations = "shop/out/lowest.d.ts"
	importedShop     = "../shop/out/lowest"

	unusedNamesOption = "noUnusedLocals"
	jsonOption        = "resolveJsonModule"
)

// referencesToShop is "references" of a project that lists the project shop.
func referencesToShop() []map[string]string {
	return []map[string]string{{"path": "./shop"}}
}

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

	shop := map[string]any{"composite": true, rootOption: "src", outputOption: "out"}
	project := temporaryProject{
		files: files, links: nil, options: options, roots: []string{mainFile}, exclude: nil,
	}

	files[settings.ConfigurationFile] = projectConfigurationWith(test, project, map[string]any{
		"references": referencesToShop(),
	})

	maps.Copy(shop, options)

	project.options, project.roots = shop, referenced
	files["shop/"+settings.ConfigurationFile] = projectConfiguration(test, project)

	return project
}

// TypeScript accepts a project without a source when it has "references". The
// simplest case has a fixture: loophole-only-references.
func TestProjectWithoutASource(test *testing.T) {
	test.Parallel()

	const (
		declarations = "src/names.d.ts"
		noSource     = "the TypeScript configuration names no source to prove; "
		checkEach    = noSource + "ttsc checks one project at a time, so check each project under " +
			"\"references\" by itself, in the folder of this configuration: ttsc check -p shop/tsconfig.json"
	)

	noFiles, noReferences := []string{}, []map[string]string{}
	shop := referencesToShop()

	for name, one := range map[string]struct {
		files      []string
		references []map[string]string
		want       []string
	}{
		"only references":         {files: noFiles, references: shop, want: []string{checkEach}},
		"references and a source": {files: []string{mainFile}, references: shop, want: nil},
		"only declaration files":  {files: []string{declarations}, references: noReferences, want: nil},
		"an empty list of references": {
			files: noFiles, references: noReferences, want: []string{noSource + "name the sources in"},
		},
		"references and declaration files": {
			files: []string{declarations}, references: shop, want: []string{checkEach},
		},
	} {
		test.Run(name, func(test *testing.T) {
			test.Parallel()

			encoded, encodeError := json.Marshal(map[string]any{
				"include": one.files, "references": one.references,
			})
			if encodeError != nil {
				test.Fatal(encodeError)
			}

			expectMessages(test, analyzeProject(test, temporaryProject{
				files: map[string]string{
					settings.ConfigurationFile:           string(encoded),
					"shop/" + settings.ConfigurationFile: "{ \"compilerOptions\": { \"composite\": true } }",
					shopSource:                           wrongFunction,
					mainFile:                             anyModule,
					declarations:                         emptyModule,
				},
				links: nil, options: nil, roots: nil, exclude: nil,
			}), one.want...)
		})
	}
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
		imported  = "import { count } from \"../shop/out/count\";\nexport const total: number = count;\n"
		wrongType = "Type 'string' is not assignable to type 'number'"
	)

	unchecked := uncheckedInitial("count")

	for name, one := range map[string]struct {
		options map[string]any
		file    string
		text    string
		main    string
		want    []string
	}{
		"in TypeScript": {
			file: "count.ts", text: "// @ts-nocheck\nexport const count: number = \"\";\n",
			main: imported, options: nil, want: []string{wrongType, unchecked},
		},
		"in JavaScript": {
			file: "count.js", text: "/** @type {number} */\nexport const count = \"\";\n",
			main: imported, options: checkedJavaScript(), want: []string{wrongType, unchecked},
		},
		// TypeScript finds no types in it, so what it says of them would be noise.
		"in JavaScript that is not checked": {
			file: "count.js", text: wrongCount, main: imported,
			options: map[string]any{allowJavaScriptOption: true}, want: []string{uncheckedJavaScript, unchecked},
		},
		"in a declaration file": {
			file: "cell.d.ts", text: brokenCell, main: importOf("../shop/src/cell"),
			options: map[string]any{skipLibraryOption: true}, want: []string{brokenCellReport},
		},
		// Not an error of the types: the project that owns the file decides.
		"an unused name": {
			file: "count.ts", text: "const unused: number = 1;\nexport const count: number = 1;\n",
			main: imported, options: map[string]any{unusedNamesOption: true}, want: nil,
		},
		"in JSON": {
			file: "count.json", text: "{ \"count\": 1 }\n",
			main:    "import { count } from \"../shop/src/count.json\";\nexport const total: number = count;\n",
			options: map[string]any{jsonOption: true}, want: nil,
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

// TypeScript reports @ts-expect-error above a line without an error. Such a
// comment says that the code is wrong where it is right.
func TestCommentThatExpectsAnError(test *testing.T) {
	test.Parallel()

	const (
		expected  = "// @ts-expect-error\n"
		right     = expected + "export const right: number = 1;\n"
		wrong     = "export const wrong: number = \"\";\n"
		unused    = "Unused '@ts-expect-error' directive"
		wrongType = "Type 'string' is not assignable to type 'number'"
	)

	for name, one := range map[string]struct {
		text string
		want []string
	}{
		"above a right line": {text: right, want: []string{unused}},
		"above a right line and more": {
			text: right + wrong, want: []string{wrongType, unused, uncheckedInitial("wrong")},
		},
		"above a wrong line": {text: expected + wrong, want: []string{wrongType, uncheckedInitial("wrong")}},
		"above an unused name": {
			text: expected + "type Unused = number;\nexport const one: number = 1;\n", want: nil,
		},
		"in a file that hides its errors": {text: hiddenErrors + right, want: nil},
	} {
		test.Run(name, func(test *testing.T) {
			test.Parallel()

			expectMessages(test, analyzeProject(test, temporaryProject{
				files: map[string]string{mainFile: one.text}, links: nil,
				options: map[string]any{unusedNamesOption: true}, roots: []string{mainFile}, exclude: nil,
			}), one.want...)
		})
	}
}

// An unused name or label and code that nothing reaches make no proof false, so
// what the project hides of them stays hidden. Next.js writes such a comment
// into .next/types/validator.ts.
func TestUnnecessaryCode(test *testing.T) {
	test.Parallel()

	const (
		ignored = "// @ts-ignore\n"
		unused  = "type Unused = number;\n"
		comma   = "export const a: number = (1, 2);\n"
		// The comment holds for the line below it.
		label       = "export function labelled(): void {\n" + ignored + "  unused: void 0;\n}\n"
		unreachable = "export function ended(): void {\n  return;\n" + ignored + "  void 0;\n}\n"
	)

	for name, one := range map[string]struct {
		text string
		want []string
	}{
		"a name":                  {text: unused, want: []string{"'Unused' is declared but never used"}},
		"a name under a comment":  {text: ignored + unused, want: nil},
		"a name in a hidden file": {text: hiddenErrors + unused, want: nil},
		"a label":                 {text: strings.ReplaceAll(label, ignored, ""), want: []string{"Unused label"}},
		"a label under a comment": {text: label, want: nil},
		"unreachable code": {
			text: strings.ReplaceAll(unreachable, ignored, ""), want: []string{"Unreachable code"},
		},
		"unreachable under a comment": {text: unreachable, want: nil},
		"the left side of a comma operator": {
			text: comma, want: []string{"Left side of comma operator is unused"},
		},
		"the left side of a comma operator under a comment": {text: ignored + comma, want: nil},
		"a name beside a hidden error": {
			text: ignored + unused + ignored + "export const count: number = \"\";\n",
			want: []string{"Type 'string' is not assignable to type 'number'", uncheckedInitial("count")},
		},
	} {
		test.Run(name, func(test *testing.T) {
			test.Parallel()

			expectMessages(test, analyzeProject(test, temporaryProject{
				files: map[string]string{mainFile: one.text + anyModule}, links: nil,
				options: map[string]any{
					unusedNamesOption: true, "allowUnusedLabels": false, "allowUnreachableCode": false,
				},
				roots: []string{mainFile}, exclude: nil,
			}), one.want...)
		})
	}
}

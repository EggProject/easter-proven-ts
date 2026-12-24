package analyze_test

import (
	"maps"
	"strings"
	"testing"
)

// These tests hold which declaration files the plugin counts as files of the
// project, and which of them it believes. The simplest cases have fixtures:
// loophole-declared-javascript, loophole-declared-data and
// loophole-declaration-errors.

const (
	javaScriptFile = "src/main.js"
	shopPackage    = "shop"
	cellPackage    = "cell"
	installedShop  = "node_modules/shop"
	installedCell  = "node_modules/cell"
	cellFile       = "/index.d.ts"
	outputOption   = "outDir"
	endOfImport    = "\";\n"

	declaredLowest = "import type { PositiveOrZeroNumber } from \"@easter-proven-ts/types\";\n" +
		"export function lowest(): PositiveOrZeroNumber;\n"

	// brokenCell is a declaration whose variance annotation is wrong, and what
	// TypeScript says about it.
	brokenCell       = "export interface Cell<out Item> { readonly put: (item: Item) => void; }\n"
	brokenCellReport = "Type 'Cell<sub-Item>' is not assignable to type 'Cell<super-Item>'"
)

// notProvenImport is what the plugin says about the import of a value from a
// declaration file of the project.
func notProvenImport(specifier string) string {
	return "Contract not proven for import of \"" + specifier + "\""
}

func TestDeclaredJavaScriptUnderNodeModules(test *testing.T) {
	test.Parallel()

	const (
		realFolder = "src/node_modules/shop"
		pathOfShop = "./node_modules/shop/index"
		scopedShop = "@market/shop"
	)

	linked := map[string]string{installedShop: shopPackage}

	for name, one := range map[string]struct {
		folder    string
		links     map[string]string
		options   map[string]any
		specifier string
		exclude   []string
		want      []string
	}{
		"a real folder by its path": {
			folder: realFolder, links: nil, options: nil,
			specifier: pathOfShop, exclude: nil, want: []string{notProvenImport(pathOfShop)},
		},
		// Nothing tells such a folder from an installed package.
		"a real folder by its name": {
			folder: realFolder, links: nil, options: nil,
			specifier: shopPackage, exclude: nil, want: nil,
		},
		"a linked folder": {
			folder: shopPackage, links: linked, options: nil,
			specifier: shopPackage, exclude: nil, want: []string{notProvenImport(shopPackage)},
		},
		"a linked folder with preserveSymlinks": {
			folder: shopPackage, links: linked, options: map[string]any{"preserveSymlinks": true},
			specifier: shopPackage, exclude: nil, want: []string{notProvenImport(shopPackage)},
		},
		"a linked folder that is excluded": {
			folder: shopPackage, links: map[string]string{"node_modules/@market/shop": shopPackage}, options: nil,
			specifier: scopedShop, exclude: []string{"@market"},
			want: []string{"Contract not proven for return value of price"},
		},
	} {
		test.Run(name, func(test *testing.T) {
			test.Parallel()

			expectMessages(test, analyzeProject(test, temporaryProject{
				files: map[string]string{
					one.folder + "/index.d.ts":   declaredLowest,
					one.folder + "/index.js":     "exports.lowest = () => -1;\n",
					one.folder + "/package.json": "{ \"name\": \"@market/shop\", \"main\": \"index.js\" }\n",
					mainFile:                     callLowest(one.specifier),
				},
				links: one.links, options: one.options, roots: []string{mainFile}, exclude: one.exclude,
			}), one.want...)
		})
	}
}

// callLowest is a file that returns what lowest of a module returns.
func callLowest(specifier string) string {
	return "import type { PositiveOrZeroNumber } from \"@easter-proven-ts/types\";\n" +
		"import { lowest } from \"" + specifier + endOfImport +
		"export function price(): PositiveOrZeroNumber { return lowest(); }\n"
}

func TestErrorsOfDeclarationFiles(test *testing.T) {
	test.Parallel()

	const (
		realFolder = "src/node_modules/cell"
		pathOfCell = "./node_modules/cell/index"
	)

	withoutLibraryCheck := map[string]any{"skipLibCheck": true}
	linked := map[string]string{installedCell: cellPackage}

	for name, one := range map[string]struct {
		folder  string
		comment string
		links   map[string]string
		options map[string]any
		use     string
		exclude []string
		want    []string
	}{
		"of an installed package": {
			folder: installedCell, comment: "", links: nil, options: withoutLibraryCheck,
			use: importOf(cellPackage), exclude: nil, want: nil,
		},
		"of an installed package without skipLibCheck": {
			folder: installedCell, comment: "", links: nil, options: nil,
			use: importOf(cellPackage), exclude: nil, want: []string{brokenCellReport},
		},
		"under node_modules by its path": {
			folder: realFolder, comment: "// @ts-nocheck\n", links: nil, options: withoutLibraryCheck,
			use: importOf(pathOfCell), exclude: nil, want: []string{brokenCellReport},
		},
		"under node_modules by a reference": {
			folder: realFolder, comment: "", links: nil, options: withoutLibraryCheck,
			use:     "/// <reference path=\"" + pathOfCell + ".d.ts\" />\nexport const one: number = 1;\n",
			exclude: nil, want: []string{brokenCellReport},
		},
		"of a linked package": {
			folder: cellPackage, comment: "// @ts-ignore\n", links: linked, options: withoutLibraryCheck,
			use: importOf(cellPackage), exclude: nil, want: []string{brokenCellReport},
		},
		"of an excluded package": {
			folder: cellPackage, comment: "", links: linked, options: withoutLibraryCheck,
			use: importOf(cellPackage), exclude: []string{cellPackage}, want: nil,
		},
	} {
		test.Run(name, func(test *testing.T) {
			test.Parallel()

			expectMessages(test, analyzeProject(test, temporaryProject{
				files: map[string]string{
					one.folder + cellFile: one.comment + brokenCell,
					"cell/package.json":   "{ \"name\": \"cell\" }\n",
					mainFile:              one.use,
				},
				links: one.links, options: one.options, roots: []string{mainFile}, exclude: one.exclude,
			}), one.want...)
		})
	}
}

// importOf is a file that uses the type Cell of a module.
func importOf(specifier string) string {
	return "import type { Cell } from \"" + specifier + endOfImport +
		"export function use(cell: Cell<string>): void { void cell; }\n"
}

func TestPlainDataOfAnotherKindOfFileIsBelieved(test *testing.T) {
	test.Parallel()

	for name, declaration := range map[string]string{
		"a string":                  "export const shop: string;\n",
		"a constant with its value": "export const shop = \"Shop\";\n",
		"an index signature": "declare const styles: { readonly [name: string]: string };\n" +
			"export { styles as shop };\n",
		"named types and arrays": "interface Base { readonly open: boolean }\n" +
			"interface Shop extends Base { readonly sizes: readonly (number | null)[]; next?: Shop }\n" +
			"type Shops = Readonly<Record<string, Array<Shop>>>;\nexport const shop: Shops;\n",
		"a tuple": "export const shop: readonly [name: string, size?: number, ...rest: boolean[]];\n",
		"a function that is only a type": "export type Listener = () => void;\n" +
			"export const shop: \"Shop\" | undefined;\n",
	} {
		test.Run(name, func(test *testing.T) {
			test.Parallel()
			expectMessages(test, analyzeShopData(test, declaration))
		})
	}
}

func TestCodeOfAnotherKindOfFileIsNotProven(test *testing.T) {
	test.Parallel()

	for name, declaration := range map[string]string{
		"a function":                    "export function shop(): number;\n",
		"a constant that is a function": "export const shop: () => number;\n",
		"a method":                      "export const shop: { lowest(): number };\n",
		"a function in an extended type": "interface Base { readonly lowest: () => number }\n" +
			"interface Shop extends Base {}\nexport const shop: readonly Shop[];\n",
		"a class":                   "export class shop { readonly name: string; }\n",
		"any":                       "export const shop: any;\n",
		"a type with methods":       "export const shop: Date;\n",
		"a value beside plain data": "export const shop: string;\nexport function lowest(): number;\n",
		"a condition type": "import type { PositiveOrZeroNumber } from \"@easter-proven-ts/types\";\n" +
			"type Price = PositiveOrZeroNumber;\nexport const shop: { readonly lowest: Price };\n",
	} {
		test.Run(name, func(test *testing.T) {
			test.Parallel()
			expectMessages(test, analyzeShopData(test, declaration), notProvenImport("./shop.data"))
		})
	}
}

// analyzeShopData analyses a project that imports the value shop from
// shop.data, which a declaration file for this kind of file describes.
func analyzeShopData(test *testing.T, declaration string) []string {
	test.Helper()

	return analyzeProject(test, temporaryProject{
		files: map[string]string{
			"src/shop.d.data.ts": declaration,
			mainFile:             "import { shop } from \"./shop.data\";\nexport function use(): void { void shop; }\n",
		},
		links:   nil,
		options: map[string]any{"allowArbitraryExtensions": true},
		roots:   []string{mainFile},
		exclude: nil,
	})
}

func TestDeclarationBesideAnotherKindOfFile(test *testing.T) {
	test.Parallel()

	const (
		styles  = "declare const shop: { readonly title: string };\nexport { shop };\n"
		command = "export function shop(): number;\n"
		content = ".title { color: red }\n"

		stylesheet         = "shop.module.css"
		importedStylesheet = "./" + stylesheet
	)

	for name, one := range map[string]struct {
		described   string
		declaration string
		specifier   string
		want        []string
	}{
		"a stylesheet": {
			described: stylesheet, declaration: styles, specifier: importedStylesheet, want: nil,
		},
		"a stylesheet of Sass": {
			described: "shop.module.scss", declaration: styles, specifier: "./shop.module.scss", want: nil,
		},
		"a function in a stylesheet": {
			described: stylesheet, declaration: command, specifier: importedStylesheet,
			want: []string{notProvenImport(importedStylesheet)},
		},
		"JavaScript with a dot in its name": {
			described: "shop.service.js", declaration: styles, specifier: "./shop.service",
			want: []string{notProvenImport("./shop.service")},
		},
		// The import names the JavaScript, whatever stands beside it.
		"JavaScript beside a file of the same name": {
			described: "shop.data", declaration: styles, specifier: "./shop.data.js",
			want: []string{notProvenImport("./shop.data.js")},
		},
		"a file without an extension": {
			described: "shop", declaration: styles, specifier: "./shop", want: []string{notProvenImport("./shop")},
		},
	} {
		test.Run(name, func(test *testing.T) {
			test.Parallel()

			declared := strings.TrimSuffix(one.described, ".js") + ".d.ts"

			expectMessages(test, analyzeProject(test, temporaryProject{
				files: map[string]string{
					"src/" + one.described: content,
					"src/" + declared:      one.declaration,
					mainFile: "import { shop } from \"" + one.specifier + endOfImport +
						"export function use(): void { void shop; }\n",
				},
				links: nil, options: nil, roots: []string{mainFile}, exclude: nil,
			}), one.want...)
		})
	}
}

func TestImportOfAConstantEnumeration(test *testing.T) {
	test.Parallel()

	const (
		ambient = "Cannot access ambient const enums when"
		named   = "import { Size } from \"./size\";\nexport function smallest(): number { return Size.Small; }\n"
		again   = "export { Size } from \"./size\";\n"
	)

	kept := notProvenImport("./size")

	for name, one := range map[string]struct {
		options map[string]any
		file    string
		text    string
		want    []string
	}{
		// TypeScript writes the number in place of the name and drops the import.
		"imported": {file: mainFile, text: named, options: nil, want: nil},
		"exported": {file: mainFile, text: again, options: nil, want: nil},
		"with require": {
			file: mainFile, options: nil, want: nil,
			text: "import Size = require(\"./sizes\");\n" +
				"export function smallest(): number { return Size.Small; }\n",
		},
		"with isolatedModules": {
			file: mainFile, text: named,
			options: map[string]any{"isolatedModules": true}, want: []string{ambient, kept},
		},
		"with verbatimModuleSyntax": {
			file: mainFile, text: named,
			options: verbatimModules(), want: []string{ambient, kept},
		},
		"exported with preserveConstEnums": {
			file: mainFile, text: again,
			options: map[string]any{"preserveConstEnums": true}, want: []string{kept},
		},
		"in JavaScript": {
			file:    javaScriptFile,
			text:    "import { Size } from \"./size\";\nexport const smallest = Size.Small;\n",
			options: checkedJavaScript(), want: []string{kept},
		},
	} {
		test.Run(name, func(test *testing.T) {
			test.Parallel()

			expectMessages(test, analyzeProject(test, temporaryProject{
				files: map[string]string{
					"src/size.d.ts":  "export declare const enum Size { Small = 1 }\n",
					"src/sizes.d.ts": "declare const enum Size { Small = 1 }\nexport = Size;\n",
					one.file:         one.text,
				},
				links: nil, options: withOutput(one.options), roots: []string{one.file}, exclude: nil,
			}), one.want...)
		})
	}
}

const (
	importOfType = "import { type Price } from \"./types\";\n"
	exportOfType = "export { type Price } from \"./types\";\n"
	useOfPrice   = "export function valueOf(price: Price): number { return price.value; }\n"
	useOfTypes   = "export function valueOf(price: types.Price): number { return price.value; }\n"
)

func TestImportsThatAreGoneAtRunTime(test *testing.T) {
	test.Parallel()

	const documentation = "/** @import { Price } from \"./types\" */\n" +
		"/**\n * @param {Price} price\n * @returns {number}\n */\n" +
		"export function valueOf(price) { return price.value; }\n"

	for name, one := range map[string]struct {
		options map[string]any
		file    string
		text    string
	}{
		"a type modifier": {file: mainFile, text: importOfType + useOfPrice, options: nil},
		"a type modifier with isolatedModules": {
			file: mainFile, text: importOfType + useOfPrice, options: map[string]any{"isolatedModules": true},
		},
		"the name of a type": {
			file: mainFile, text: "import { Price } from \"./types\";\n" + useOfPrice, options: nil,
		},
		"a type as the default export": {
			file: mainFile, text: "import Price from \"./types\";\n" + useOfPrice, options: nil,
		},
		"import type with require": {
			file: mainFile, text: "import type types = require(\"./types\");\n" + useOfTypes, options: nil,
		},
		"an exported type": {file: mainFile, text: exportOfType, options: nil},
		"a JSDoc import":   {file: javaScriptFile, text: documentation, options: checkedJavaScript()},
	} {
		test.Run(name, func(test *testing.T) {
			test.Parallel()
			expectMessages(test, analyzeTypesImport(test, one.file, one.text, one.options))
		})
	}
}

func TestImportsThatStayAtRunTime(test *testing.T) {
	test.Parallel()

	for name, one := range map[string]struct {
		options map[string]any
		file    string
		text    string
	}{
		"a type modifier with verbatimModuleSyntax": {
			file: mainFile, text: importOfType + useOfPrice, options: verbatimModules(),
		},
		"an exported type with verbatimModuleSyntax": {file: mainFile, text: exportOfType, options: verbatimModules()},
		"a type and a value": {
			file: mainFile, text: "import { type Price, lowest } from \"./types\";\n" + useOfPrice +
				"export const least: number = lowest();\n",
			options: nil,
		},
		"a namespace": {
			file: mainFile, text: "import * as types from \"./types\";\n" + useOfTypes, options: nil,
		},
		"an exported type and value": {
			file: mainFile, text: "export { type Price, lowest } from \"./types\";\n", options: nil,
		},
		"everything exported": {file: mainFile, text: "export * from \"./types\";\n", options: nil},
		"no name": {
			file: mainFile, text: "import \"./types\";\nexport const one: number = 1;\n", options: nil,
		},
		"an unused name in JavaScript": {
			file: javaScriptFile, text: "import { lowest } from \"./types\";\nexport const one = 1;\n",
			options: checkedJavaScript(),
		},
	} {
		test.Run(name, func(test *testing.T) {
			test.Parallel()
			expectMessages(
				test, analyzeTypesImport(test, one.file, one.text, one.options), notProvenImport("./types"),
			)
		})
	}
}

// withOutput adds the output folder that a project with JavaScript needs.
func withOutput(options map[string]any) map[string]any {
	added := map[string]any{outputOption: "dist"}
	maps.Copy(added, options)

	return added
}

// verbatimModules are the options with which TypeScript keeps every import that
// is not marked as a type.
func verbatimModules() map[string]any {
	return map[string]any{"module": "esnext", "moduleResolution": "bundler", "verbatimModuleSyntax": true}
}

// checkedJavaScript are the options with which TypeScript checks JavaScript.
func checkedJavaScript() map[string]any { return map[string]any{"allowJs": true, "checkJs": true} }

// analyzeTypesImport analyses a file that imports or exports names of a
// declaration file with the type Price and the function lowest.
func analyzeTypesImport(test *testing.T, file, text string, options map[string]any) []string {
	test.Helper()

	return analyzeProject(test, temporaryProject{
		files: map[string]string{
			"src/types.d.ts": "interface Price { readonly value: number }\n" +
				"export type { Price };\nexport default Price;\nexport function lowest(): number;\n",
			file: text,
		},
		links: nil, options: withOutput(options), roots: []string{file}, exclude: nil,
	})
}

func TestInstalledPackageWithItsOwnLibrary(test *testing.T) {
	test.Parallel()

	const ownLibrary = installedShop + "/node_modules/@easter-proven-ts/types/index.d.ts"

	project := temporaryProject{
		files: map[string]string{
			ownLibrary:                    "export type PositiveOrZeroNumber = number;\n",
			installedShop + "/index.d.ts": declaredLowest,
			mainFile: "import { lowest } from \"shop\";\n" +
				"export function price(): number { return lowest(); }\n",
		},
		links: nil, options: nil, roots: []string{mainFile}, exclude: nil,
	}

	expectMessages(test, analyzeProject(test, project),
		"or name the installed package that brings its own copy in \"exclude\"")

	project.exclude = []string{shopPackage}
	expectMessages(test, analyzeProject(test, project))
}

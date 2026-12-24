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
	cellInModules  = "src/node_modules/cell"
	pathOfCell     = "./node_modules/cell/index"
	cellFile       = "/index.d.ts"
	outputOption   = "outDir"
	endOfImport    = "\";\n"
	unprovenPrice  = "Contract not proven for return value of price"
	hiddenErrors   = "// @ts-nocheck\n"
	anyModule      = "export const one: number = 1;\n"
	emptyModule    = "export {};\n"

	arbitraryExtensionsOption = "allowArbitraryExtensions"
	isolatedOption            = "isolatedModules"
	allowJavaScriptOption     = "allowJs"
	checkJavaScriptOption     = "checkJs"
	skipLibraryOption         = "skipLibCheck"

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
			folder: shopPackage, links: linked, options: map[string]any{preserveLinksOption: true},
			specifier: shopPackage, exclude: nil, want: []string{notProvenImport(shopPackage)},
		},
		"a linked folder that is excluded": {
			folder: shopPackage, links: map[string]string{"node_modules/@market/shop": shopPackage}, options: nil,
			specifier: scopedShop, exclude: []string{"@market"},
			want: []string{unprovenPrice},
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

// With "preserveSymlinks" a folder of an installed package can hold real files
// and a link to a single file of the project. Each file counts for itself,
// whichever is imported first.
func TestLinkedFileInAnInstalledPackage(test *testing.T) {
	test.Parallel()

	const (
		importOfPackage = "import \"cell\";\n"
		linkedFile      = "cell/linked.js"
		importOfLinked  = "import \"" + linkedFile + endOfImport
	)

	for name, main := range map[string]string{
		"after the package":  importOfPackage + importOfLinked,
		"before the package": importOfLinked + importOfPackage,
	} {
		test.Run(name, func(test *testing.T) {
			test.Parallel()

			expectMessages(test, analyzeProject(test, temporaryProject{
				files: map[string]string{
					installedCell + cellFile:    emptyModule,
					installedCell + "/index.js": patch,
					"own/linked.d.ts":           emptyModule,
					"own/linked.js":             patch,
					mainFile:                    main,
				},
				links: map[string]string{
					installedCell + "/linked.d.ts": "own/linked.d.ts",
					installedCell + "/linked.js":   "own/linked.js",
				},
				options: map[string]any{preserveLinksOption: true}, roots: []string{mainFile}, exclude: nil,
			}), notProvenImport(linkedFile))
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

	withoutLibraryCheck := map[string]any{skipLibraryOption: true}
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
			folder: cellInModules, comment: hiddenErrors, links: nil, options: withoutLibraryCheck,
			use: importOf(pathOfCell), exclude: nil, want: []string{brokenCellReport},
		},
		"under node_modules by a reference": {
			folder: cellInModules, comment: "", links: nil, options: withoutLibraryCheck,
			use:     "/// <reference path=\"" + pathOfCell + ".d.ts\" />\nexport const one: number = 1;\n",
			exclude: nil, want: []string{brokenCellReport},
		},
		"under node_modules by a reference to types": {
			folder: cellInModules, comment: "", links: nil, options: withoutLibraryCheck,
			use:     "/// <reference types=\"" + pathOfCell + "\" />\nexport const one: number = 1;\n",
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

// Who names a file in tsconfig.json names it by its path.
func TestErrorsOfARootDeclarationFile(test *testing.T) {
	test.Parallel()

	const root = installedCell + cellFile

	expectMessages(test, analyzeProject(test, temporaryProject{
		files: map[string]string{root: brokenCell}, links: nil,
		options: map[string]any{skipLibraryOption: true}, roots: []string{root}, exclude: nil,
	}), brokenCellReport)
}

// A path in "types" names a file. An entry of "paths" gives it another name:
// projects lead to the declarations of installed packages this way.
func TestErrorsOfADeclarationFileInTheConfiguration(test *testing.T) {
	test.Parallel()

	const relativeCell = "./" + installedCell

	for name, one := range map[string]struct {
		options map[string]any
		use     string
		want    []string
	}{
		"by a path in types": {
			options: map[string]any{"types": []string{relativeCell}}, use: anyModule, want: []string{brokenCellReport},
		},
		"by a name in types": {
			options: map[string]any{"types": []string{cellPackage}, "typeRoots": []string{"./node_modules"}},
			use:     anyModule, want: nil,
		},
		"by an entry of paths": {
			options: map[string]any{"paths": map[string]any{"#cell": []string{relativeCell}}},
			use:     importOf("#cell"), want: nil,
		},
	} {
		test.Run(name, func(test *testing.T) {
			test.Parallel()

			one.options[skipLibraryOption] = true

			expectMessages(test, analyzeProject(test, temporaryProject{
				files: map[string]string{installedCell + cellFile: brokenCell, mainFile: one.use},
				links: nil, options: one.options, roots: []string{mainFile}, exclude: nil,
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
		"an intersection": "declare const shop: & Readonly<{ \"open\": string }> &\n" +
			"  Readonly<{ \"closed\": string }>;\nexport { shop };\n",
		"names of variables": "declare var first: string;\nexport { first as shop, first as \"shop-open\" };\n",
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
		// Such a type would be any.
		"a type nobody knows": hiddenErrors + "export const shop: { readonly lowest: Missing };\n",
		"a value of a type nobody knows": hiddenErrors +
			"declare const styles = { 'open': '' as Missing } as const;\nexport { styles as shop };\n",
		"a value of a condition type": hiddenErrors +
			"import type { NonEmptyString } from \"@easter-proven-ts/types\";\n" +
			"declare const styles = { 'open': '' as NonEmptyString } as const;\nexport { styles as shop };\n",
		"a value that is a function": hiddenErrors +
			"declare const styles = { 'open': (): string => \"\" } as const;\nexport { styles as shop };\n",
		"a function among variables": hiddenErrors + "const shop: () => number;\nexport = { shop };\n",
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
		options: map[string]any{arbitraryExtensionsOption: true},
		roots:   []string{mainFile},
		exclude: nil,
	})
}

func TestDeclarationBesideAnotherKindOfFile(test *testing.T) {
	test.Parallel()

	const (
		styles  = "declare const shop: { readonly title: string };\nexport { shop };\n"
		command = "export function shop(): number;\n"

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
					"src/" + one.described: redTitle,
					"src/" + declared:      one.declaration,
					mainFile: "import { shop } from \"" + one.specifier + endOfImport +
						"export function use(): void { void shop; }\n",
				},
				links: nil, options: nil, roots: []string{mainFile}, exclude: nil,
			}), one.want...)
		})
	}
}

// The suggestion has to repair what the import names.
func TestSuggestionForARefusedImport(test *testing.T) {
	test.Parallel()

	const (
		described  = "src/shop.data"
		javaScript = ".js"
	)

	for extension, want := range map[string]string{
		"":         "suggestion:  declare only values of plain data in it",
		javaScript: "suggestion:  write the module in TypeScript, or use import type when only its types are needed",
	} {
		test.Run("shop.data"+extension, func(test *testing.T) {
			test.Parallel()

			expectMessages(test, analyzeProject(test, temporaryProject{
				files: map[string]string{
					described: "", described + javaScript: patch,
					described + ".d.ts": "export function shop(): number;\n",
					mainFile: "import { shop } from \"./shop.data" + extension + endOfImport +
						"export function use(): void { void shop; }\n",
				},
				links: nil, options: nil, roots: []string{mainFile}, exclude: nil,
			}), want)
		})
	}
}

const (
	styledShop      = "src/shop.module.css"
	redTitle        = ".title { color: red }\n"
	besideStyles    = styledShop + ".d.ts"
	generatedStyles = "generated/src/shop.module.css.d.ts"
	refusedForm     = "Top-level declarations in .d.ts files must start with either a 'declare' or 'export' modifier"

	importOfStyles    = "import styles from \"./shop.module.css\";\nexport const title: string = styles.title;\n"
	importOfAllStyles = "import styles = require(\"./shop.module.css\");\nexport const title: string = styles.title;\n"

	intersectedStyles = "declare const styles: & Readonly<{ \"title\": string }> & Readonly<{ \"text\": string }>;\n" +
		"export default styles;\n"
	valuedStyles = "// @ts-nocheck\ndeclare const styles = {\n  'title': '' as string,\n  'text': '' as string,\n" +
		"  'text': '' as string,\n} as const;\nexport default styles;\n"
	pickedStyles = "declare const styles: & Readonly<Pick<(typeof import(\"./other.module.css\"))[\"default\"], " +
		"\"title\">>;\nexport default styles;\n"
	importingStyles = "// @ts-nocheck\nfunction blockErrorType<T>(val: T): T;\ndeclare const styles = {\n" +
		"  ...blockErrorType((await import('./other.module.css')).default),\n} as const;\n" +
		"export default styles;\n"
	listedStyles = "const title: string;\nconst _text: string;\n\nexport = {\n\ttitle,\n\t\"text-red\": _text,\n};\n"
)

// happy-css-modules writes a class of another stylesheet in this form when its
// pattern matches that one too, and otherwise as in intersectedStyles.
func TestClassesOfAnotherStylesheet(test *testing.T) {
	test.Parallel()

	expectMessages(test, analyzeProject(test, temporaryProject{
		files: map[string]string{
			styledShop:                  ".title { margin: 0 }\n",
			besideStyles:                pickedStyles,
			"src/other.module.css.d.ts": intersectedStyles,
			mainFile:                    importOfStyles,
		},
		links: nil, options: map[string]any{arbitraryExtensionsOption: true}, roots: []string{mainFile}, exclude: nil,
	}), notProvenImport("./shop.module.css"))
}

// The forms are those that css-modules-kit and happy-css-modules write.
// TypeScript itself finds errors in some of them, and hides them.
func TestDeclarationsThatToolsWrite(test *testing.T) {
	test.Parallel()

	twoRoots := map[string]any{"rootDirs": []string{".", "generated"}}

	for name, one := range map[string]struct {
		options     map[string]any
		file        string
		declaration string
		main        string
		want        []string
	}{
		"happy-css-modules": {
			file: besideStyles, declaration: intersectedStyles, main: importOfStyles, options: nil, want: nil,
		},
		"another folder of rootDirs": {
			file: generatedStyles, declaration: intersectedStyles, main: importOfStyles, options: twoRoots, want: nil,
		},
		"css-modules-kit": {
			file: generatedStyles, declaration: valuedStyles, main: importOfStyles, options: twoRoots, want: nil,
		},
		"css-modules-kit with named exports": {
			file: generatedStyles,
			declaration: hiddenErrors + "var _token_0: string;\nvar _token_0: string;\n" +
				"export { _token_0 as 'title' };\n",
			main:    "import { title } from \"./shop.module.css\";\nexport const text: string = title;\n",
			options: twoRoots, want: nil,
		},
		// Not supported: the classes of another stylesheet. The other form for them
		// has a test of its own.
		"css-modules-kit with an import": {
			file: generatedStyles, declaration: importingStyles, main: importOfStyles, options: twoRoots,
			want: []string{notProvenImport("./shop.module.css")},
		},
		// Who takes a type from the file relies on it.
		"a wrong type beside the values": {
			file: besideStyles, declaration: hiddenErrors + brokenCell + valuedStyles, main: importOfStyles,
			options: nil, want: []string{brokenCellReport},
		},
	} {
		test.Run(name, func(test *testing.T) {
			test.Parallel()

			options := map[string]any{"esModuleInterop": true, arbitraryExtensionsOption: true}
			maps.Copy(options, one.options)

			expectMessages(test, analyzeProject(test, temporaryProject{
				files: map[string]string{
					styledShop: redTitle, one.file: one.declaration, mainFile: one.main,
				},
				links: nil, options: options, roots: []string{mainFile}, exclude: nil,
			}), one.want...)
		})
	}
}

// css-typed writes "export =" when a class has a name with a hyphen, which
// TypeScript refuses and "skipLibCheck" hides, and the other form for valid names.
func TestDeclarationsOfCSSTyped(test *testing.T) {
	test.Parallel()

	for name, one := range map[string]struct {
		declaration string
		main        string
		want        []string
		unchecked   bool
	}{
		"a hyphen": {declaration: listedStyles, main: importOfAllStyles, unchecked: true, want: nil},
		"a hyphen without skipLibCheck": {
			declaration: listedStyles, main: importOfAllStyles, unchecked: false,
			want: []string{refusedForm, "The expression of an export assignment must be an identifier"},
		},
		"valid names": {
			declaration: "export const title: string;\nexport const text: string;\n", unchecked: false, want: nil,
			main: "import { title } from \"./shop.module.css\";\nexport const text: string = title;\n",
		},
	} {
		test.Run(name, func(test *testing.T) {
			test.Parallel()

			expectMessages(test, analyzeProject(test, temporaryProject{
				files: map[string]string{
					"src/shop.module.d.css.ts": one.declaration, styledShop: redTitle, mainFile: one.main,
				},
				links:   nil,
				options: map[string]any{arbitraryExtensionsOption: true, skipLibraryOption: one.unchecked},
				roots:   []string{mainFile}, exclude: nil,
			}), one.want...)
		})
	}
}

const (
	importOfDeclared = "import type { Alias, Box, Item, Shop, Tree } from \"./types\";\n"
	wrongItem        = "export function wrong(): Item { return { price: -1 }; }\n"
)

// analyzeDeclaredTypes analyses a file that uses the types of the declaration
// file src/types.d.ts, or the same ones under src/node_modules/shop.
func analyzeDeclaredTypes(test *testing.T, main string) []string {
	test.Helper()

	const types = "import type { PositiveOrZeroNumber } from \"@easter-proven-ts/types\";\n" +
		"export interface Item { readonly price: PositiveOrZeroNumber; }\n" +
		"export type Alias = { readonly price: PositiveOrZeroNumber };\n" +
		"export class Shop { readonly price: PositiveOrZeroNumber; private constructor(); }\n" +
		"export interface Tree extends Item { readonly children: readonly Tree[]; }\n" +
		"export interface Box<Value> { readonly value: Value; readonly price: PositiveOrZeroNumber; }\n"

	return analyzeProject(test, temporaryProject{
		files: map[string]string{
			"src/types.d.ts": types, "src/node_modules/shop/index.d.ts": types, mainFile: main,
		},
		links: nil, options: nil, roots: []string{mainFile}, exclude: nil,
	})
}

// A type counts the same in a declaration file of the project as in a source:
// each of its conditions is proven.
func TestConditionsInDeclaredTypes(test *testing.T) {
	test.Parallel()

	const (
		violated    = "Contract violated: "
		returned    = violated + "return value.price of wrong"
		returnPrice = "return { price: -1 }; }\n"
	)

	for name, one := range map[string]struct{ main, want string }{
		"an interface": {main: importOfDeclared + wrongItem, want: returned},
		"a type alias": {main: importOfDeclared + "export function wrong(): Alias { " + returnPrice, want: returned},
		"a type that contains itself": {
			main: importOfDeclared + "export function wrong(): Tree {\n" +
				"  return { price: 1, children: [{ price: -1, children: [] }] };\n}\n",
			want: violated + "return value.children[0].price of wrong",
		},
		"a class as a parameter": {
			main: "import type { PositiveNumber } from \"@easter-proven-ts/types\";\n" + importOfDeclared +
				"export function wrong(shop: Shop): PositiveNumber { return shop.price; }\n",
			want: violated + "return value of wrong",
		},
		"an interface that extends it": {
			main: importOfDeclared + "interface Own extends Item { readonly size?: number }\n" +
				"export function wrong(): Own { " + returnPrice,
			want: returned,
		},
		"a constant": {
			main: importOfDeclared + "export const wrong: Item = { price: -1 };\n",
			want: violated + "initial value of variable wrong.price",
		},
		"a field": {
			main: importOfDeclared + "export class Own { public readonly item: Item = { price: -1 }; }\n",
			want: violated + "initial value of field item.price",
		},
		"an argument": {
			main: importOfDeclared + "function take(item: Item): number { return item.price; }\n" +
				"export function wrong(): number { return take({ price: -1 }); }\n",
			want: violated + "argument item.price of take",
		},
		"a file under node_modules named by its path": {
			main: "import type { Item } from \"./node_modules/shop/index\";\n" + wrongItem, want: returned,
		},
	} {
		test.Run(name, func(test *testing.T) {
			test.Parallel()
			expectMessages(test, analyzeDeclaredTypes(test, one.main), one.want)
		})
	}
}

// These types are not looked into, so the wrong value passes: a generic type,
// as in a source (https://github.com/EggProject/easter-proven-ts/issues/33),
// and a type of an installed package
// (https://github.com/EggProject/easter-proven-ts/issues/36).
func TestDeclaredTypesThatAreNotLookedInto(test *testing.T) {
	test.Parallel()

	for name, main := range map[string]string{
		"a generic type": importOfDeclared +
			"export function wrong(): Box<number> { return { value: 1, price: -1 }; }\n",
		"an installed package": "import type { Item } from \"shop\";\n" + wrongItem,
	} {
		test.Run(name, func(test *testing.T) {
			test.Parallel()
			expectMessages(test, analyzeDeclaredTypes(test, main))
		})
	}
}

// TypeScript writes the number of a const enum in place of its name and drops
// the import. A compiler that reads one file at a time, such as that of Vite,
// cannot do this: it keeps the import, which runs the JavaScript.
func TestImportOfAConstantEnumeration(test *testing.T) {
	test.Parallel()

	const (
		ambient = "Cannot access ambient const enums when"
		named   = "import { Size } from \"./size\";\nexport function smallest(): number { return Size.Small; }\n"
	)

	kept := notProvenImport("./size")

	for name, one := range map[string]struct {
		options map[string]any
		file    string
		text    string
		want    []string
	}{
		"imported": {file: mainFile, text: named, options: nil, want: []string{kept}},
		"exported": {
			file: mainFile, text: "export { Size } from \"./size\";\n", options: nil, want: []string{kept},
		},
		"with require": {
			file: mainFile, options: nil, want: []string{notProvenImport("./sizes")},
			text: "import Size = require(\"./sizes\");\n" +
				"export function smallest(): number { return Size.Small; }\n",
		},
		"beside a type": {
			file: mainFile, options: nil, want: []string{kept},
			text: "import { Size, type Shape } from \"./size\";\n" +
				"export function smallest(shape: Shape): number { return shape.size + Size.Small; }\n",
		},
		"with isolatedModules": {
			file: mainFile, text: named,
			options: map[string]any{isolatedOption: true}, want: []string{ambient, kept},
		},
		"in JavaScript": {
			file:    javaScriptFile,
			text:    "import { Size } from \"./size\";\nexport const smallest = Size.Small;\n",
			options: checkedJavaScript(), want: []string{kept},
		},
		"only as a type": {
			file: mainFile, options: nil, want: nil,
			text: "import type { Size } from \"./size\";\nexport function same(size: Size): Size { return size; }\n",
		},
	} {
		test.Run(name, func(test *testing.T) {
			test.Parallel()

			expectMessages(test, analyzeProject(test, temporaryProject{
				files: map[string]string{
					"src/size.d.ts": "export declare const enum Size { Small = 1 }\n" +
						"export interface Shape { readonly size: number }\n",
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

// importingFile is a file of a project that imports src/types.d.ts.
type importingFile struct {
	options map[string]any
	file    string
	text    string
}

// TypeScript and the compiler of Vite drop these imports, because they say
// themselves that they bring only types.
func TestImportsThatAreGoneAtRunTime(test *testing.T) {
	test.Parallel()

	const documentation = "/** @import { Price } from \"./types\" */\n" +
		"/**\n * @param {Price} price\n * @returns {number}\n */\n" +
		"export function valueOf(price) { return price.value; }\n"

	for name, one := range map[string]importingFile{
		"import type": {
			file: mainFile, text: "import type { Price } from \"./types\";\n" + useOfPrice, options: verbatimModules(),
		},
		"import type of the default export": {
			file: mainFile, text: "import type Price from \"./types\";\n" + useOfPrice, options: nil,
		},
		"import type of a namespace": {
			file: mainFile, text: "import type * as types from \"./types\";\n" + useOfTypes, options: nil,
		},
		"import type of a class": {
			file: mainFile, options: nil,
			text: "import type { Shop } from \"./types\";\n" +
				"export function valueOf(shop: Shop): number { return shop.value; }\n",
		},
		"import type with require": {
			file: mainFile, text: "import type types = require(\"./types\");\n" + useOfTypes, options: nil,
		},
		"import type that is exported again": {
			file: mainFile, text: "import type { Price } from \"./types\";\nexport { Price };\n", options: nil,
		},
		"the type of a module": {
			file: mainFile, options: nil,
			text: "export function valueOf(price: import(\"./types\").Price): number { return price.value; }\n",
		},
		"export type":              {file: mainFile, text: "export type { Price } from \"./types\";\n", options: nil},
		"export type of all names": {file: mainFile, text: "export type * from \"./types\";\n", options: nil},
		"export type of a namespace": {
			file: mainFile, text: "export type * as types from \"./types\";\n", options: nil,
		},
		"a JSDoc import": {file: javaScriptFile, text: documentation, options: checkedJavaScript()},
	} {
		test.Run(name, func(test *testing.T) {
			test.Parallel()
			expectMessages(test, analyzeTypesImport(test, one.file, one.text, one.options))
		})
	}
}

// At least one compiler keeps each of these imports. For the name of a type
// without the word "type" that is the compiler of Vite, which reads one file at
// a time: it keeps the name when the file exports it, or when it stands in a
// class with "emitDecoratorMetadata".
func TestImportsThatStayAtRunTime(test *testing.T) {
	test.Parallel()

	for name, one := range map[string]importingFile{
		"a type modifier":           {file: mainFile, text: importOfType + useOfPrice, options: nil},
		"an exported type modifier": {file: mainFile, text: exportOfType, options: nil},
		"a type modifier at every name": {
			file: mainFile, options: nil,
			text: "import { type default as Price, type Shop } from \"./types\";\n" +
				"export function valueOf(price: Price, shop: Shop): number { return price.value + shop.value; }\n",
		},
		"a type modifier and a value": {
			file: mainFile, text: "import { type Price, lowest } from \"./types\";\n" + useOfPrice +
				"export const least: number = lowest();\n",
			options: nil,
		},
		"a type modifier and a default import": {
			file: mainFile, options: nil,
			text: "import Default, { type Price } from \"./types\";\n" + useOfPrice +
				"export function same(price: Default): number { return price.value; }\n",
		},
		"the name of a type": {
			file: mainFile, text: "import { Price } from \"./types\";\n" + useOfPrice, options: nil,
		},
		"the name of a type that is exported again": {
			file: mainFile, text: "import { Price } from \"./types\";\nexport { Price };\n", options: nil,
		},
		"a type as the default export": {
			file: mainFile, text: "import Price from \"./types\";\n" + useOfPrice, options: nil,
		},
		"a namespace": {
			file: mainFile, text: "import * as types from \"./types\";\n" + useOfTypes, options: nil,
		},
		"with require": {
			file: mainFile, text: "import types = require(\"./types\");\n" + useOfTypes, options: nil,
		},
		"no name in braces":          {file: mainFile, text: "import {} from \"./types\";\n" + anyModule, options: nil},
		"no exported name in braces": {file: mainFile, text: "export {} from \"./types\";\n" + anyModule, options: nil},
		"the exported name of a type": {
			file: mainFile, text: "export { Price } from \"./types\";\n", options: nil,
		},
		"an exported type modifier and a value": {
			file: mainFile, text: "export { type Price, lowest } from \"./types\";\n", options: nil,
		},
		"everything exported":     {file: mainFile, text: "export * from \"./types\";\n", options: nil},
		"everything as one name":  {file: mainFile, text: "export * as types from \"./types\";\n", options: nil},
		"no name":                 {file: mainFile, text: "import \"./types\";\n" + anyModule, options: nil},
		"an import while it runs": {file: mainFile, text: "void import(\"./types\");\n" + anyModule, options: nil},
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
	return map[string]any{moduleOption: "esnext", "moduleResolution": "bundler", "verbatimModuleSyntax": true}
}

// checkedJavaScript are the options with which TypeScript checks JavaScript.
func checkedJavaScript() map[string]any {
	return map[string]any{allowJavaScriptOption: true, checkJavaScriptOption: true}
}

// analyzeTypesImport analyses a file that imports or exports names of a
// declaration file with the type Price, the class Shop and the function lowest.
func analyzeTypesImport(test *testing.T, file, text string, options map[string]any) []string {
	test.Helper()

	return analyzeProject(test, temporaryProject{
		files: map[string]string{
			"src/types.d.ts": "interface Price { readonly value: number }\n" +
				"export type { Price };\nexport default Price;\nexport function lowest(): number;\n" +
				"export class Shop { readonly value: number; }\n",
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

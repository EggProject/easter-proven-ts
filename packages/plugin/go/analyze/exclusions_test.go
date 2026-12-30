package analyze_test

import (
	"maps"
	"strings"
	"testing"

	"github.com/EggProject/easter-proven-ts/packages/plugin/go/settings"
)

// These tests hold which files belong to a package in "exclude": those of a
// folder in node_modules, and those of the folder that a link in node_modules
// leads to. A name that somebody writes into a package.json excludes nothing;
// the simplest case is the fixture loophole-exclude-name.

const (
	excludedPackage = "lodash"
	excludedLink    = "node_modules/lodash"
	excludedScope   = "@some"
	namedExcluded   = "{ \"name\": \"lodash\" }\n"
	folderManifest  = "src/shop/package.json"
	projectManifest = "package.json"
	linkedTypes     = "shop/index.d.ts"
	shopTypes       = "src/shop/index.d.ts"
	shopCount       = "shop/count.js"
	importOfPatch   = "import \"./shop/patch\";\n"
	fromExcluded    = " from excluded package "
	scaleExcluded   = "scale(...)" + fromExcluded + excludedPackage
)

func TestNameOfAnExcludedPackageBesideTheCode(test *testing.T) {
	test.Parallel()

	const unreadPatch = "src/shop/patch.js is JavaScript that this import runs"

	weakPrice := libraryFile(test, libraryInternal) +
		"export type Price = Contract<number, \"value >= -9\">;\n"

	for name, one := range map[string]struct {
		files map[string]string
		main  string
		want  string
		scope bool
	}{
		"unread JavaScript": {
			files: map[string]string{folderManifest: namedExcluded},
			main:  importOfPatch, scope: false, want: unreadPatch,
		},
		"JavaScript with a declaration file": {
			files: map[string]string{folderManifest: namedExcluded, "src/shop/patch.d.ts": emptyModule},
			main:  importOfPatch, scope: false, want: notProvenImport("./shop/patch"),
		},
		"a declaration file with a hidden error": {
			files: map[string]string{folderManifest: namedExcluded, shopTypes: hiddenErrors + brokenCell},
			main:  importOf("./shop/index"), scope: false, want: brokenCellReport,
		},
		"a changed copy of the condition types": {
			files: map[string]string{folderManifest: namedExcluded, shopTypes: weakPrice},
			main: "import type { Price } from \"./shop/index\";\n" +
				"export function lowest(): Price { return -1; }\n",
			scope: false, want: foreignContract,
		},
		"the name of the project itself": {
			files: map[string]string{projectManifest: namedExcluded},
			main:  importOfPatch, scope: false, want: unreadPatch,
		},
		"a name in an excluded scope": {
			files: map[string]string{folderManifest: "{ \"name\": \"@some/shop\" }\n"},
			main:  importOfPatch, scope: true, want: unreadPatch,
		},
	} {
		test.Run(name, func(test *testing.T) {
			test.Parallel()

			files := map[string]string{"src/shop/patch.js": patch, mainFile: one.main + anyModule}
			maps.Copy(files, one.files)

			exclude := []string{excludedPackage}
			if one.scope {
				exclude = []string{excludedScope}
			}

			expectMessages(test, analyzeProject(test, temporaryProject{
				files: files, links: nil, options: map[string]any{skipLibraryOption: true},
				roots: []string{mainFile}, exclude: exclude,
			}), one.want)
		})
	}
}

func TestExcludedLinkedPackage(test *testing.T) {
	test.Parallel()

	const (
		declaredScale = "export declare function scale(value: number): number;\n" +
			"export declare function keep<Value>(value: Value): Value;\n"
		// What an excluded package returns is unknown, and it can store what it
		// gets.
		useOfScale = "import type { PositiveOrZeroNumber } from \"@easter-proven-ts/types\";\n" +
			"import { keep, scale } from \"lodash\";\n" +
			"type Item = { price: PositiveOrZeroNumber };\n" +
			"export function kept(item: Item): unknown { return keep(item); }\n" +
			"export function guarded(value: PositiveOrZeroNumber): PositiveOrZeroNumber {\n" +
			"  const scaled = scale(value);\n" +
			"  return scaled >= 0 && scaled < Infinity ? scaled : 0;\n}\n" +
			"export function unguarded(value: PositiveOrZeroNumber): PositiveOrZeroNumber { return scale(value); }\n"
		wrongScale = "import type { PositiveOrZeroNumber } from \"@easter-proven-ts/types\";\n" +
			"export function scale(value: number): PositiveOrZeroNumber { return value; }\n"
	)

	for name, one := range map[string]struct {
		files map[string]string
		main  string
		want  []string
	}{
		"its functions": {
			files: map[string]string{linkedTypes: declaredScale}, main: useOfScale, want: []string{scaleExcluded},
		},
		"its JavaScript": {
			files: map[string]string{shopInFolder: patch}, main: "import \"lodash\";\n", want: nil,
		},
		"a file that its files name by a path": {
			files: map[string]string{
				linkedTypes:      "export type { Cell } from \"./cell\";\n",
				"shop/cell.d.ts": hiddenErrors + brokenCell,
			},
			main: importOf(excludedPackage), want: nil,
		},
		"a file that the project names by its path": {
			files: map[string]string{linkedTypes: emptyModule, "shop/patch.js": patch},
			main:  "import \"lodash\";\nimport \"../shop/patch\";\n", want: nil,
		},
		// The source belongs to the project, so only its results are unknown.
		"its TypeScript source": {
			files: map[string]string{"shop/index.ts": wrongScale},
			main: "import { scale } from \"lodash\";\n" +
				"import type { PositiveOrZeroNumber } from \"@easter-proven-ts/types\";\n" +
				"export function price(): PositiveOrZeroNumber { return scale(1); }\n",
			want: []string{"Contract violated: return value of scale", scaleExcluded},
		},
	} {
		test.Run(name, func(test *testing.T) {
			test.Parallel()

			files := map[string]string{manifestInFolder: "{ \"name\": \"another\" }\n", mainFile: one.main}
			maps.Copy(files, one.files)

			expectMessages(test, analyzeProject(test, temporaryProject{
				files: files, links: map[string]string{excludedLink: shopPackage},
				options: map[string]any{skipLibraryOption: true}, roots: []string{mainFile},
				exclude: []string{excludedPackage},
			}), one.want...)
		})
	}
}

// A package without types of its own takes them from @types, and its results are
// unknown when only the package itself is in "exclude".
func TestTypesOfAnExcludedPackage(test *testing.T) {
	test.Parallel()

	const (
		scopedPackage = excludedScope + "/shop"
		typesOfScoped = "node_modules/@types/some__shop"
		typesInStore  = "node_modules/.store/@types-shop-npm-1.0.0/package"
		linkOfTypes   = "node_modules/@types/shop"
		unknown       = "lowest(...)" + fromExcluded
	)

	for name, one := range map[string]struct {
		folder    string
		link      string
		specifier string
		exclude   string
		want      []string
	}{
		"the name of the package": {
			folder: linkOfTypes, link: "", specifier: shopPackage, exclude: shopPackage,
			want: []string{unknown + shopPackage},
		},
		"in a scope": {
			folder: typesOfScoped, link: "", specifier: scopedPackage, exclude: scopedPackage,
			want: []string{unknown + scopedPackage},
		},
		"by its scope": {
			folder: typesOfScoped, link: "", specifier: scopedPackage, exclude: excludedScope,
			want: []string{unknown + scopedPackage},
		},
		"by the name of the types": {
			folder: linkOfTypes, link: "", specifier: shopPackage, exclude: "@types/shop",
			want: []string{unknown + "@types/shop"},
		},
		"in a store": {
			folder: typesInStore, link: linkOfTypes, specifier: shopPackage, exclude: shopPackage,
			want: []string{unknown + shopPackage},
		},
		"another package": {
			folder: linkOfTypes, link: "", specifier: shopPackage, exclude: "some__shop",
			want: []string{notProvenResult + shopPackage, notProvenEnd(callOfLowest)},
		},
	} {
		test.Run(name, func(test *testing.T) {
			test.Parallel()

			project := temporaryProject{
				files: map[string]string{
					one.folder + cellFile: declaredLowest, mainFile: callLowest(one.specifier),
				},
				links: nil, options: nil, roots: []string{mainFile}, exclude: []string{one.exclude},
			}
			if one.link != "" {
				project.links = map[string]string{one.link: one.folder}
			}

			withAndWithoutLinkNames(test, project, one.want...)
		})
	}
}

// The files of @types/shop are not those of the excluded package shop, so what is
// wrong in them is still reported.
func TestExcludeLeavesTheTypesOfThePackageIn(test *testing.T) {
	test.Parallel()

	const (
		typesFolder  = "node_modules/@types/shop"
		invalidBytes = "export declare const name: \"caf\xe9\";\n"
	)

	for name, one := range map[string]struct {
		folder string
		want   []string
	}{
		"the types":   {folder: typesFolder, want: []string{"is not valid UTF-8"}},
		"the package": {folder: installedShop, want: nil},
	} {
		test.Run(name, func(test *testing.T) {
			test.Parallel()

			withAndWithoutLinkNames(test, temporaryProject{
				files: map[string]string{
					one.folder + cellFile: invalidBytes,
					mainFile: "import { name } from \"shop\";\n" +
						"export function use(): void { void name; }\n",
				},
				links: nil, options: nil, roots: []string{mainFile}, exclude: []string{shopPackage},
			}, one.want...)
		})
	}

	// A folder of the project that is linked as the types stays checked.
	test.Run("the types in the project", func(test *testing.T) {
		test.Parallel()

		withAndWithoutLinkNames(test, temporaryProject{
			files: map[string]string{
				ownFolder + cellFile: declaredLowest,
				mainFile: "import { lowest } from \"shop\";\n" +
					"export function price(): number { return lowest(); }\n",
			},
			links: map[string]string{typesFolder: ownFolder}, options: nil, roots: []string{mainFile},
			exclude: []string{shopPackage},
		}, notProvenImport(shopPackage))
	})
}

// With "allowJs" TypeScript reads the JavaScript of a linked package too. It is
// part of the excluded package, however the project names it.
func TestJavaScriptOfAnExcludedLinkedPackage(test *testing.T) {
	test.Parallel()

	const (
		moduleCount = "shop/count.mjs"
		linkedCount = excludedPackage + "/count.js"
	)

	for name, one := range map[string]struct {
		file      string
		specifier string
		options   map[string]any
		exclude   []string
		want      []string
	}{
		"by its name": {
			file: shopCount, specifier: linkedCount, options: nil, exclude: []string{excludedPackage}, want: nil,
		},
		"by its name and its path": {
			file: shopCount, specifier: linkedCount + endOfImport + "import \"../shop/count.js", options: nil,
			exclude: []string{excludedPackage}, want: nil,
		},
		"with checkJs": {
			file: shopCount, specifier: linkedCount, options: map[string]any{checkJavaScriptOption: true},
			exclude: []string{excludedPackage}, want: nil,
		},
		"a module": {
			file: moduleCount, specifier: excludedPackage + "/count.mjs", options: nil,
			exclude: []string{excludedPackage}, want: nil,
		},
		"not excluded": {
			file: shopCount, specifier: linkedCount, options: nil, exclude: nil, want: []string{uncheckedJavaScript},
		},
	} {
		test.Run(name, func(test *testing.T) {
			test.Parallel()

			expectMessages(test, analyzeProject(test, temporaryProject{
				files: map[string]string{
					manifestInFolder: "{ \"name\": \"another\" }\n",
					// TypeScript reports nothing in it, and CP900 or CP002 without the rule.
					one.file: "/** @returns {number} */\nexport function first() { return 1; }\n" +
						"export const count = first();\n",
					mainFile: "import { count } from \"" + one.specifier + endOfImport + useOfCount,
				},
				links: map[string]string{excludedLink: shopPackage}, options: readJavaScript(one.options),
				roots: []string{mainFile}, exclude: one.exclude,
			}), one.want...)
		})
	}
}

// A project can depend on itself, or on the folder around it: "lodash":
// "link:.". Its own files stay files of the project.
func TestLinkToTheProjectExcludesNothing(test *testing.T) {
	test.Parallel()

	expectMessages(test, analyzeProject(test, temporaryProject{
		files: map[string]string{
			"index.d.ts": emptyModule,
			patchFile:    patch,
			mainFile:     "import \"lodash\";\nimport \"./patch\";\n",
		},
		links: map[string]string{excludedLink: "."}, options: nil, roots: []string{mainFile},
		exclude: []string{excludedPackage},
	}), notProvenImport(excludedPackage), "src/patch.js is JavaScript that this import runs")
}

// The analysis of a file can rest on another library only where nothing is
// analysed: a TypeScript source of an excluded package outside node_modules is.
func TestLibraryOfAnExcludedLinkedPackage(test *testing.T) {
	test.Parallel()

	const ownLibrary = "shop/node_modules/@easter-proven-ts/types/index.d.ts"

	for name, one := range map[string]struct {
		file string
		want []string
	}{
		"declarations":      {file: linkedTypes, want: nil},
		"TypeScript source": {file: "shop/index.ts", want: []string{"which is not the library of this plugin"}},
	} {
		test.Run(name, func(test *testing.T) {
			test.Parallel()

			expectMessages(test, analyzeProject(test, temporaryProject{
				files: map[string]string{
					ownLibrary: "export type Price = number;\n",
					one.file:   "export type { Price } from \"@easter-proven-ts/types\";\n",
					mainFile:   "import type { Price } from \"lodash\";\nexport const price: Price = 1;\n",
				},
				links: map[string]string{excludedLink: shopPackage}, options: nil, roots: []string{mainFile},
				exclude: []string{excludedPackage},
			}), one.want...)
		})
	}
}

// Nobody checks the internal file of a library that an excluded package brings.
// Its condition types stay condition types, whatever that file makes of them.
func TestConditionTypeOfAnExcludedLibraryIsNoPlainData(test *testing.T) {
	test.Parallel()

	index, internal := libraryFile(test, libraryIndex), libraryFile(test, libraryInternal)
	plainNumber := strings.Replace(internal, "= Base;", "= number;", settings.EveryMatch)

	if plainNumber == internal {
		test.Fatal("the internal file of the library declares no type that is its Base")
	}

	for name, one := range map[string]struct {
		internal string
		shop     string
		want     []string
	}{
		"the internal file of the library": {
			internal: internal, shop: "PositiveNumber", want: []string{notProvenImport("./shop.data")},
		},
		"another internal file": {
			internal: plainNumber, shop: "PositiveNumber", want: []string{notProvenImport("./shop.data")},
		},
		"a plain type of another file": {
			internal: plainNumber, shop: "Count", want: nil,
		},
	} {
		test.Run(name, func(test *testing.T) {
			test.Parallel()

			expectMessages(test, analyzeProject(test, temporaryProject{
				files: map[string]string{
					excludedLink + cellFile:         index,
					excludedLink + "/internal.d.ts": one.internal,
					excludedLink + "/count.d.ts":    "export type Count = number;\n",
					namedData: "import type { PositiveNumber } from \"lodash\";\n" +
						"import type { Count } from \"lodash/count\";\nexport const shop: " + one.shop + ";\n",
					"src/shop.data": "",
					mainFile: "import { shop } from \"./shop.data\";\n" +
						"export function use(): void { void shop; }\n",
				},
				links: nil, options: map[string]any{arbitraryExtensionsOption: true}, roots: []string{mainFile},
				exclude: []string{excludedPackage},
			}), one.want...)
		})
	}
}

// JSON has no code to prove, and every bundler reads it itself.
func TestJSONIsNotAnalysed(test *testing.T) {
	test.Parallel()

	_, result := runProject(test, temporaryProject{
		files: map[string]string{
			"src/own.json":                 "{ \"price\": 1 }\n",
			installedShop + "/prices.json": "{ \"price\": 1 }\n",
			mainFile: "import own from \"./own.json\";\nimport prices from \"shop/prices.json\";\n" +
				"export function total(): number { return own.price + prices.price; }\n",
		},
		links: nil, options: map[string]any{jsonOption: true, "esModuleInterop": true},
		roots: []string{mainFile}, exclude: nil,
	})

	for _, file := range result.Files {
		if name := string(file.FileName()); strings.HasSuffix(name, ".json") {
			test.Errorf("%s is analysed", name)
		}
	}
}

// TypeScript reads one of two copies of a package, also of its JSON. The other
// one has no code that somebody would have to prove.
func TestSecondCopyOfJSON(test *testing.T) {
	test.Parallel()

	const (
		firstFile   = "first.ts"
		data        = "{ \"price\": 1 }\n"
		importOfOne = "import prices from \"shop/prices.json\";\nexport const price: number = prices.price;\n"
	)

	expectMessages(test, analyzeProject(test, temporaryProject{
		files: map[string]string{
			installedShop + "/package.json": shopManifest, installedShop + "/prices.json": data,
			manifestInFolder: shopManifest, "shop/prices.json": data,
			firstFile: importOfOne, mainFile: importOfOne,
		},
		links:   map[string]string{"src/node_modules/shop": shopPackage},
		options: map[string]any{jsonOption: true}, roots: []string{firstFile, mainFile}, exclude: nil,
	}))
}

// A linked package can stand inside another one, and two links can lead to one
// folder. The innermost folder and the excluded name decide.
func TestLinksOfAnExcludedPackage(test *testing.T) {
	test.Parallel()

	const (
		innerPackage = "inner"
		secondLink   = "node_modules/" + innerPackage
	)

	importsBoth := "import \"" + excludedPackage + endOfImport + "import \"" + innerPackage + endOfImport

	for name, one := range map[string]struct {
		target string
		want   []string
	}{
		"to a folder inside it": {target: "shop/inner", want: []string{notProvenImport(innerPackage)}},
		"to the same folder":    {target: shopPackage, want: nil},
	} {
		test.Run(name, func(test *testing.T) {
			test.Parallel()

			expectMessages(test, analyzeProject(test, temporaryProject{
				files: map[string]string{
					linkedTypes: emptyModule, "shop/inner/index.d.ts": emptyModule, mainFile: importsBoth,
				},
				links:   map[string]string{excludedLink: shopPackage, secondLink: one.target},
				options: nil, roots: []string{mainFile}, exclude: []string{excludedPackage},
			}), one.want...)
		})
	}
}

// TypeScript reads one of two copies of a package. The other one is a source of
// the project when it stands outside node_modules, also when it is excluded.
func TestSecondCopyOfAnExcludedLinkedPackage(test *testing.T) {
	test.Parallel()

	const (
		firstFile   = "first.ts"
		firstImport = "import type { Price } from \"lodash\";\nexport const price: Price = 1;\n"
		price       = "export type Price = number;\n"
	)

	for name, one := range map[string]struct {
		types string
		want  []string
	}{
		"in TypeScript": {
			types: "index.ts", want: []string{"shop/index.ts is the source of a second copy of a package"},
		},
		"declarations": {types: "index.d.ts", want: nil},
	} {
		test.Run(name, func(test *testing.T) {
			test.Parallel()

			manifest := "{ \"name\": \"lodash\", \"version\": \"1.0.0\", \"types\": \"" + one.types + "\" }\n"

			expectMessages(test, analyzeProject(test, temporaryProject{
				files: map[string]string{
					excludedLink + "/package.json": manifest,
					excludedLink + "/" + one.types: price,
					manifestInFolder:               manifest,
					shopPackage + "/" + one.types:  price,
					firstFile:                      firstImport,
					mainFile:                       firstImport,
				},
				links:   map[string]string{"src/node_modules/lodash": shopPackage},
				options: nil, roots: []string{firstFile, mainFile}, exclude: []string{excludedPackage},
			}), one.want...)
		})
	}
}

// The code of an excluded package can store what it gets, also where TypeScript
// reads its types from @types.
func TestExcludedPackageKeepsItsArgument(test *testing.T) {
	test.Parallel()

	const types = "export declare function same<Value>(value: Value): Value;\n"

	for name, files := range map[string]map[string]string{
		"its own types":   {"node_modules/" + shopPackage + cellFile: types},
		"types of @types": {"node_modules/@types/shop" + cellFile: types},
	} {
		test.Run(name, func(test *testing.T) {
			test.Parallel()

			files[mainFile] = "import { same } from \"shop\";\ntype Item = { price: number };\n" +
				"export function returned(item: Item): Item { return same(item); }\n" +
				"export function used(): number { const item: Item = { price: 1 }; same(item); return item.price; }\n"

			messages := analyzeProject(test, temporaryProject{
				files: files, links: nil, options: nil, roots: []string{mainFile}, exclude: []string{shopPackage},
			})

			expectMessages(test, messages, "[CP401] item is used after it was moved into parameter argument 1 of same "+
				"at src/main.ts:4, which can store it, because its body is not visible")
		})
	}
}

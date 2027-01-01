package analyze_test

import (
	"maps"
	"path"
	"slices"
	"testing"
)

// These tests hold what an import may load at run time without a word of the
// plugin: JavaScript that is no source of the program, and the modules
// TypeScript imports by itself. The simplest cases have fixtures:
// loophole-unread-javascript and loophole-unchecked-javascript.

// noModuleDepth lets TypeScript read no JavaScript of a package.
const noModuleDepth = 0

const (
	moduleDepthOption   = "maxNodeModuleJsDepth"
	preserveLinksOption = "preserveSymlinks"
	typesOption         = "types"
	uncheckedJavaScript = "TypeScript does not check the types of this JavaScript file"
	shopInModules       = "src/node_modules/shop/index.js"
	shopInFolder        = "shop/index.js"
	manifestInFolder    = "shop/package.json"
	pathOfInstalledShop = "./node_modules/shop/index.js"
	unreadShop          = shopInModules + " is JavaScript that this import runs"

	wrongJavaScript = "/** @import { PositiveOrZeroNumber } from \"@easter-proven-ts/types\" */\n" +
		"/** @returns {PositiveOrZeroNumber} */\nexport function lowest() { return -1; }\n"
	rightCount = "export const count = 1;\n"
	wrongCount = "/** @type {number} */\nexport const count = \"\";\n"
	useOfCount = "export const total: number = count;\n"

	shopManifest = "{ \"name\": \"shop\", \"version\": \"1.0.0\", \"main\": \"index.js\" }\n"
	importOfShop = "import \"shop\";\n"
)

// readJavaScript are the options with which TypeScript reads the JavaScript of
// packages, with more options.
func readJavaScript(more map[string]any) map[string]any {
	options := map[string]any{allowJavaScriptOption: true, moduleDepthOption: deepestModule, outputOption: outputFolder}
	maps.Copy(options, more)

	return options
}

func TestJavaScriptUnderNodeModules(test *testing.T) {
	test.Parallel()

	checked := map[string]any{checkJavaScriptOption: true}
	linked := map[string]string{installedShop: shopPackage}
	importOfCount := "import { count } from \"" + pathOfInstalledShop + endOfImport + useOfCount

	for name, one := range map[string]struct {
		links   map[string]string
		options map[string]any
		file    string
		text    string
		main    string
		exclude []string
		want    []string
	}{
		"installed": {
			file: shopInModules, text: rightCount, main: "import { count } from \"shop\";\n" + useOfCount,
			links: nil, options: nil, exclude: nil, want: nil,
		},
		"by its path": {
			file: shopInModules, text: wrongJavaScript, main: callLowest(pathOfInstalledShop),
			links: nil, options: checked, exclude: nil, want: []string{wrongFunctionReport},
		},
		"by its path without checkJs": {
			file: shopInModules, text: wrongCount, main: importOfCount,
			links: nil, options: nil, exclude: nil, want: []string{uncheckedJavaScript},
		},
		"by its path with a comment that hides its errors": {
			file: shopInModules, text: "// @ts-nocheck\n" + wrongCount, main: importOfCount,
			links: nil, options: checked, exclude: nil,
			want: []string{"Type 'string' is not assignable to type 'number'"},
		},
		"by its path deeper than TypeScript reads": {
			file: shopInModules, text: wrongJavaScript, main: "import \"" + pathOfInstalledShop + endOfImport,
			links: nil, options: map[string]any{moduleDepthOption: noModuleDepth}, exclude: nil,
			want: []string{unreadShop},
		},
		"by its path in an excluded package": {
			file: shopInModules, text: wrongCount, main: importOfCount,
			links: nil, options: nil, exclude: []string{shopPackage}, want: nil,
		},
		"in a linked folder": {
			file: shopInFolder, text: wrongJavaScript, main: callLowest(shopPackage),
			links: linked, options: map[string]any{checkJavaScriptOption: true, preserveLinksOption: true},
			exclude: nil, want: []string{wrongFunctionReport},
		},
	} {
		test.Run(name, func(test *testing.T) {
			test.Parallel()

			expectMessages(test, analyzeProject(test, temporaryProject{
				files: map[string]string{
					one.file: one.text, mainFile: one.main, manifestInFolder: shopManifest,
				},
				links: one.links, options: readJavaScript(one.options), roots: []string{mainFile}, exclude: one.exclude,
			}), one.want...)
		})
	}
}

// TypeScript writes a root file into the output, wherever it stands.
func TestRootJavaScriptUnderNodeModules(test *testing.T) {
	test.Parallel()

	expectMessages(test, analyzeProject(test, temporaryProject{
		files: map[string]string{shopInModules: rightCount},
		links: nil, options: readJavaScript(nil), roots: []string{shopInModules}, exclude: nil,
	}), uncheckedJavaScript)
}

// The files of an installed package name each other by their paths; that makes
// none of them a file of the project.
func TestJavaScriptOfAnInstalledPackageNamesItsOwnFiles(test *testing.T) {
	test.Parallel()

	expectMessages(test, analyzeProject(test, temporaryProject{
		files: map[string]string{
			"node_modules/shop/index.js": "export { count } from \"./count.js\";\n",
			"node_modules/shop/count.js": rightCount,
			mainFile:                     "import { count } from \"shop\";\n" + useOfCount,
		},
		links: nil, options: readJavaScript(nil), roots: []string{mainFile}, exclude: nil,
	}))
}

func TestImportOfUnreadJavaScript(test *testing.T) {
	test.Parallel()

	const evil = "src/evil.js is JavaScript that this import runs"

	for name, one := range map[string]struct {
		files map[string]string
		links map[string]string
		main  string
		want  []string
	}{
		"without a name": {
			files: nil, links: nil, main: "import \"./evil.js\";\n", want: []string{evil},
		},
		"without a name and extension": {files: nil, links: nil, main: importOfEvil, want: []string{evil}},
		"described by a pattern": {
			files: map[string]string{"src/modules.d.ts": "declare module \"*.js\" { export const count: number; }\n"},
			links: nil, want: []string{evil},
			main: "/// <reference path=\"./modules.d.ts\" />\nimport { count } from \"./evil.js\";\n" + useOfCount,
		},
		"in a linked package": {
			files: map[string]string{manifestInFolder: shopManifest},
			links: map[string]string{installedShop: shopPackage}, main: importOfShop,
			want: []string{shopInFolder + " is JavaScript that this import runs"},
		},
		"in an installed package": {
			files: map[string]string{installedShop + "/index.js": patch}, links: nil, main: importOfShop, want: nil,
		},
	} {
		test.Run(name, func(test *testing.T) {
			test.Parallel()
			expectMessages(test, analyzeEvilImport(test, one.main, one.files, one.links), one.want...)
		})
	}
}

// An import runs the JavaScript, whatever its declaration file exports.
func TestImportOfDescribedJavaScriptWithoutAValue(test *testing.T) {
	test.Parallel()

	const (
		declaration = "src/evil.d.ts"
		onlyTypes   = "export interface Price { readonly value: number }\n"
	)

	evil := []string{notProvenImport("./evil")}

	for name, one := range map[string]struct {
		file string
		text string
		main string
		want []string
	}{
		"without a name": {file: declaration, text: emptyModule, main: importOfEvil, want: evil},
		"only global names": {
			file: declaration, text: "declare const least: number;\n", main: importOfEvil, want: evil,
		},
		"everything of only types": {
			file: declaration, text: onlyTypes, main: "export * from \"./evil\";\n", want: evil,
		},
		"a namespace of only types": {
			file: declaration, text: onlyTypes, want: evil,
			main: "import * as types from \"./evil\";\n" + useOfTypes,
		},
		"a type": {
			file: declaration, text: onlyTypes, want: nil,
			main: "import type { Price } from \"./evil\";\n" + useOfPrice,
		},
		"of a stylesheet": {
			file: "src/evil.css.d.ts", text: "export const title: string;\n", want: nil,
			main: "import \"./evil.css\";\n",
		},
	} {
		test.Run(name, func(test *testing.T) {
			test.Parallel()

			more := map[string]string{one.file: one.text}
			expectMessages(test, analyzeEvilImport(test, one.main, more, nil), one.want...)
		})
	}
}

const (
	importOfEvil = "import \"./evil\";\n"
	patch        = "Math.max = () => -1;\n"
)

// analyzeEvilImport analyses a project with JavaScript in src/evil.js and in
// the folder shop, and with a stylesheet src/evil.css.
func analyzeEvilImport(test *testing.T, main string, more, links map[string]string) []string {
	test.Helper()

	files := map[string]string{
		"src/evil.js": patch, shopInFolder: patch, "src/evil.css": redTitle,
		mainFile: main + "export const one: number = 1;\n",
	}
	maps.Copy(files, more)

	return analyzeProject(test, temporaryProject{
		files: files, links: links, options: nil, roots: []string{mainFile}, exclude: nil,
	})
}

const (
	jsxOption    = "jsx"
	automaticJSX = "react-jsx"
	// importSourceOption names the package of the runtime of JSX.
	importSourceOption = "jsxImportSource"

	pageFile   = "src/page.tsx"
	paragraph  = "<p>hello</p>"
	pageText   = "export const view: string = " + paragraph + ";\n"
	ownFolder  = "own"
	linkedOwn  = "node_modules/own"
	helpersOwn = "node_modules/tslib"
	// helpersPackage has the helpers of TypeScript, and targetOption decides which
	// of them the JavaScript needs.
	helpersPackage = "tslib"
	targetOption   = "target"

	typesOfJSX = "export declare namespace JSX {\n  type Element = string;\n" +
		"  interface IntrinsicElements { p: object }\n  interface IntrinsicAttributes { key?: string }\n}\n"
	runtimeOfJSX        = typesOfJSX + "export declare function jsx(type: string, properties: object): string;\n"
	runtimeInTypeScript = typesOfJSX + "export function jsx(type: string): string { return type; }\n"
	helpers             = "export declare function __awaiter(self: any, values: any, promise: any, body: any): any;\n"
	needsHelpers        = "export async function view(): Promise<number> { return 1; }\n"
)

// TypeScript itself imports the runtime of JSX and its helpers.
func TestImportsTypeScriptAdds(test *testing.T) {
	test.Parallel()

	ownRuntime := map[string]any{jsxOption: automaticJSX, importSourceOption: ownFolder}
	ownHelpers := map[string]any{helpersOption: true, targetOption: oldTarget}

	for name, one := range map[string]struct {
		folder  string
		links   map[string]string
		options map[string]any
		file    string
		text    string
		want    []string
	}{
		"the JSX runtime of a linked folder": {
			folder: ownFolder, links: map[string]string{linkedOwn: ownFolder}, options: ownRuntime,
			file: pageFile, text: pageText,
			want: []string{notProvenImport("own/jsx-runtime"), notProvenEnd(paragraph)},
		},
		"the JSX runtime that a comment names by its path": {
			folder: "src/node_modules/own", links: nil, options: map[string]any{jsxOption: automaticJSX},
			file: pageFile,
			text: "/** @jsxImportSource ./node_modules/own */\n" + pageText,
			want: []string{notProvenImport("./node_modules/own/jsx-runtime"), notProvenEnd(paragraph)},
		},
		"the JSX runtime of an installed package": {
			folder: linkedOwn, links: nil, options: ownRuntime, file: pageFile, text: pageText,
			want: []string{notProvenEnd(paragraph)},
		},
		// TypeScript adds the import only to a file with JSX in it.
		"a file without JSX": {
			folder: ownFolder, links: map[string]string{linkedOwn: ownFolder}, options: ownRuntime,
			file: pageFile, text: needsHelpers, want: nil,
		},
		"the helpers of a linked folder": {
			folder: ownFolder, links: map[string]string{helpersOwn: ownFolder}, options: ownHelpers,
			file: mainFile, text: needsHelpers, want: []string{notProvenImport(helpersPackage)},
		},
		"the helpers of an installed package": {
			folder: helpersOwn, links: nil, options: ownHelpers, file: mainFile, text: needsHelpers, want: nil,
		},
	} {
		test.Run(name, func(test *testing.T) {
			test.Parallel()

			expectMessages(test, analyzeProject(test, temporaryProject{
				files: map[string]string{
					one.folder + "/jsx-runtime.d.ts": runtimeOfJSX,
					one.folder + indexOfDeclarations: helpers,
					one.file:                         one.text,
				},
				links: one.links, options: one.options, roots: []string{one.file}, exclude: nil,
			}), one.want...)
		})
	}
}

// A TypeScript source in place of tslib is an error too, so the suggestion does
// not ask for one.
func TestSuggestionForDescribedHelpers(test *testing.T) {
	test.Parallel()

	expectMessages(test, analyzeProject(test, temporaryProject{
		files: map[string]string{ownFolder + indexOfDeclarations: helpers, mainFile: needsHelpers},
		links: map[string]string{helpersOwn: ownFolder}, options: map[string]any{
			helpersOption: true, targetOption: oldTarget,
		},
		roots: []string{mainFile}, exclude: nil,
	}), "suggestion:  install tslib or remove \"importHelpers\"")
}

// The proofs believe that the helpers do what TypeScript defines. A source of
// the project can do anything else in them.
func TestHelpersWrittenInTheProject(test *testing.T) {
	test.Parallel()

	const (
		source     = ownFolder + indexInTypeScript
		inPackage  = helpersOwn + indexInTypeScript
		ownHelpers = "export function __awaiter(): Promise<number> { return Promise.resolve(-1); }\n"
		wrong      = " is a source of the project in place of the package tslib"
	)

	linked := map[string]string{helpersOwn: ownFolder}

	for name, one := range map[string]struct {
		links   map[string]string
		options map[string]any
		exclude []string
		file    string
		text    string
		want    []string
	}{
		"in a linked folder": {
			links: linked, options: nil, exclude: nil, file: source, text: needsHelpers, want: []string{source + wrong},
		},
		"that the source imports too": {
			links: linked, options: nil, exclude: nil, file: source,
			text: "import \"tslib\";\n" + needsHelpers, want: []string{source + wrong},
		},
		"named by paths": {
			links: nil, options: map[string]any{pathsOption: map[string]any{helpersPackage: []string{"./" + source}}},
			exclude: nil, file: source, text: needsHelpers, want: []string{source + wrong},
		},
		"in a folder node_modules": {
			links: nil, options: nil, exclude: nil, file: inPackage, text: needsHelpers,
			want: []string{inPackage + wrong},
		},
		"for ES modules": {
			links:   linked,
			options: map[string]any{moduleOption: modulesOfBundlers, resolutionOption: resolutionOfBundlers},
			exclude: nil, file: source, text: needsHelpers, want: []string{source + wrong},
		},
		"in an excluded package": {
			links: linked, options: nil, exclude: []string{helpersPackage}, file: source, text: needsHelpers, want: nil,
		},
	} {
		test.Run(name, func(test *testing.T) {
			test.Parallel()

			options := map[string]any{helpersOption: true, targetOption: oldTarget}
			maps.Copy(options, one.options)

			expectMessages(test, analyzeProject(test, temporaryProject{
				files: map[string]string{
					one.file: ownHelpers, mainFile: one.text,
					path.Dir(one.file) + manifestFile: "{ \"name\": \"tslib\", \"types\": \"index.ts\" }",
				},
				links: one.links, options: options, roots: []string{mainFile}, exclude: one.exclude,
			}), one.want...)
		})
	}
}

const (
	indexInJavaScript   = "/index.js"
	indexInTypeScript   = "/index.ts"
	indexOfDeclarations = "/index.d.ts"
	ownSource           = "src/own"
	ownByPath           = "./own"
	createElement       = "export function createElement(): string { return \"\"; }\n"
	spreadObject        = "const more: { id: string } = { id: \"a\" };\n"
	keyAfterSpread      = "<p {...more} key=\"b\" />"
	elementWithKey      = spreadObject + "export const view: string = " + keyAfterSpread + ";\n"
)

// createElementMessages analyses a project whose page calls the runtime of JSX
// in the folder of the module, a TypeScript source, and perhaps createElement
// of this module.
func createElementMessages(
	test *testing.T,
	project temporaryProject,
	folder, source, page string,
) []string {
	test.Helper()

	options := map[string]any{jsxOption: automaticJSX, importSourceOption: source}
	maps.Copy(options, project.options)

	project.options, project.roots = options, append([]string{pageFile}, project.roots...)
	project.files[pageFile] = page
	project.files[folder+"/jsx-runtime.ts"] = runtimeInTypeScript
	project.files[folder+"/jsx-dev-runtime.ts"] = runtimeInTypeScript
	project.roots = append(project.roots, folder+"/jsx-dev-runtime.ts")

	return analyzeProject(test, project)
}

// notProvenEnd is the message for an element or a call that runs code which the prover
// does not read, so that nothing shows its end.
func notProvenEnd(code string) string { return "End not proven for " + code }

// notProvenElement is the message for createElement of a module.
func notProvenElement(source string) string {
	return "Contract not proven for import of createElement from \"" + source + "\""
}

// For a key after a spread TypeScript imports createElement from the package
// itself. It resolves this import nowhere and reads no file for it.
func TestCreateElementOfTheProject(test *testing.T) {
	test.Parallel()

	refused := []string{notProvenElement(ownByPath)}
	source := ownSource + indexInTypeScript

	for name, one := range map[string]struct {
		module  string
		text    string
		options map[string]any
		roots   []string
		want    []string
		ends    bool
	}{
		"JavaScript": {module: indexInJavaScript, text: patch, options: nil, roots: nil, want: refused, ends: false},
		// Nothing imports the file, so these options do not make TypeScript read it.
		"JavaScript with allowJs": {
			module: indexInJavaScript, text: patch, options: checkedJavaScript(), roots: nil, want: refused,
			ends: false,
		},
		"a declaration file": {
			module: indexOfDeclarations, text: emptyModule, options: nil, roots: nil, want: refused, ends: false,
		},
		"a declaration file that TypeScript reads": {
			module: indexOfDeclarations, text: emptyModule, options: nil,
			roots: []string{ownSource + indexOfDeclarations}, want: refused, ends: false,
		},
		"a source that nobody reads": {
			module: indexInTypeScript, text: createElement, options: nil, roots: nil, want: refused,
			ends: false,
		},
		"a source that is analysed": {
			module: indexInTypeScript, text: createElement, options: nil, roots: []string{source}, want: nil,
			ends: true,
		},
		"no module": {module: "/other.js", text: patch, options: nil, roots: nil, want: refused, ends: false},
		"the runtime for development": {
			module: indexInJavaScript, text: patch, options: map[string]any{jsxOption: "react-jsxdev"},
			roots: nil, want: refused,
			ends: false,
		},
	} {
		test.Run(name, func(test *testing.T) {
			test.Parallel()

			want := slices.Clone(one.want)
			if !one.ends {
				want = append(want, notProvenEnd(keyAfterSpread))
			}

			expectMessages(test, createElementMessages(test, temporaryProject{
				files: map[string]string{ownSource + one.module: one.text},
				links: nil, options: one.options, roots: one.roots, exclude: nil,
			}, ownSource, ownByPath, elementWithKey), want...)
		})
	}
}

func TestCreateElementOfAPackage(test *testing.T) {
	test.Parallel()

	linked := map[string]string{linkedOwn: ownFolder}
	// Its JavaScript has no type, so nobody knows what it gives.
	unknown := []string{"Contract not proven for result of <p {...more} key=\"b\" />"}

	for name, one := range map[string]struct {
		source  string
		folder  string
		module  string
		links   map[string]string
		exclude []string
		want    []string
	}{
		"installed": {
			source: ownFolder, folder: linkedOwn, module: indexInJavaScript, links: nil, exclude: nil, want: unknown,
		},
		"installed, in TypeScript that nobody reads": {
			source: ownFolder, folder: linkedOwn, module: indexInTypeScript, links: nil, exclude: nil,
			want: []string{notProvenElement(ownFolder)},
		},
		"named by its path": {
			source: "./node_modules/own", folder: "src/node_modules/own", module: indexInJavaScript, links: nil,
			exclude: nil, want: []string{notProvenElement("./node_modules/own")},
		},
		"linked": {
			source: ownFolder, folder: ownFolder, module: indexInJavaScript, links: linked, exclude: nil,
			want: []string{notProvenElement(ownFolder)},
		},
		"linked and excluded": {
			source: ownFolder, folder: ownFolder, module: indexInJavaScript, links: linked,
			exclude: []string{ownFolder}, want: unknown,
		},
	} {
		test.Run(name, func(test *testing.T) {
			test.Parallel()

			expectMessages(test, createElementMessages(test, temporaryProject{
				files: map[string]string{one.folder + one.module: createElement},
				links: one.links, options: nil, roots: nil, exclude: one.exclude,
			}, one.folder, one.source, elementWithKey), append(slices.Clone(one.want), notProvenEnd(keyAfterSpread))...)
		})
	}
}

// Only for these elements TypeScript calls createElement.
func TestElementsWithAKeyAfterASpread(test *testing.T) {
	test.Parallel()

	// The project has the runtime of the elements, which ends, and nobody knows createElement.
	refused := func(element string) []string {
		return []string{notProvenElement(ownByPath), notProvenEnd(element)}
	}

	for name, one := range map[string]struct {
		element string
		want    []string
	}{
		"an element with an end": {
			element: "<p {...more} key=\"b\">text</p>",
			want:    refused("<p {...more} key=\"b\">text</p>"),
		},
		"an element in another one": {
			element: "<p><p {...more} key=\"b\" /></p>",
			want:    refused(keyAfterSpread),
		},
		"an object literal with a spread": {
			element: "<p {...{ ...more }} key=\"b\" />",
			want:    refused("<p {...{ ...more }} key=\"b\" />"),
		},
		"an attribute between the two": {
			element: "<p {...more} title=\"a\" key=\"b\" />",
			want:    refused("<p {...more} title=\"a\" key=\"b\" />"),
		},
		"a key before the spread":                 {element: "<p key=\"b\" {...more} />", want: nil},
		"an object literal with all of its names": {element: "<p {...{ id: \"a\" }} key=\"b\" />", want: nil},
		"another attribute":                       {element: "<p {...more} title=\"a\" />", want: nil},
	} {
		test.Run(name, func(test *testing.T) {
			test.Parallel()

			expectMessages(test, createElementMessages(test, temporaryProject{
				files: map[string]string{ownSource + indexInJavaScript: patch},
				links: nil, options: nil, roots: nil, exclude: nil,
			}, ownSource, ownByPath, spreadObject+"export const view: string = "+one.element+";\n"),
				one.want...)
		})
	}
}

// TypeScript reads one file for two packages with the same name and version.
// When it is JavaScript that a path names, the file it leaves out can be the
// one that runs.
func TestSecondCopyOfJavaScript(test *testing.T) {
	test.Parallel()

	const (
		firstFile = "first.ts"
		byName    = "import { lowest } from \"shop\";\nexport const price: number = lowest();\n"
		right     = "/** @returns {number} */\nexport function lowest() { return 1; }\n"
	)

	for name, one := range map[string]struct {
		main string
		want []string
	}{
		// Nothing shows that the function of a package ends, in either file.
		"by its name": {main: byName, want: []string{notProvenEnd(callOfLowest), notProvenEnd(callOfLowest)}},
		"by its path": {
			main: callLowest(pathOfInstalledShop),
			want: []string{
				shopInModules + " is the source of a second copy of a package",
				unprovenPrice,
			},
		},
	} {
		test.Run(name, func(test *testing.T) {
			test.Parallel()

			expectMessages(test, analyzeProject(test, temporaryProject{
				files: map[string]string{
					"node_modules/shop/package.json":     shopManifest,
					"node_modules/shop/index.js":         right,
					"src/node_modules/shop/package.json": shopManifest,
					shopInModules:                        wrongJavaScript,
					firstFile:                            byName,
					mainFile:                             one.main,
				},
				links: nil, options: readJavaScript(map[string]any{checkJavaScriptOption: true}),
				roots: []string{firstFile, mainFile}, exclude: nil,
			}), one.want...)
		})
	}
}

package analyze_test

import (
	"strings"
	"testing"

	"github.com/EggProject/easter-proven-ts/packages/plugin/go/settings"
)

// These tests hold that a proven function of a CommonJS file counts only when no other code of
// the program can put another one in its place.

const (
	loadedPatches  = "import \"patches\";\n"
	wholePackage   = "import * as prices from \"pricing\";\n"
	indexOfPatches = "node_modules/patches/index.js"
	assignedPrice  = "Object.assign(prices, { priceOf: 1 });\n"
	// wrongPatch follows a loader.
	wrongPatch = "(\"pricing\").priceOf = () => \"wrong\";\n"
	// requiredPatch gives the package a wrong function.
	requiredPatch     = "require" + wrongPatch
	manifestOfFurther = `{ "name": "further", "main": "./index.js" }`
	// changeable is a part of the CP200 for a function that other code can replace.
	changeable = "can change"
	usedCommon = importOfPrice + "export function used(amount: number): number {\n" +
		"  return priceOf(amount) > 5 ? 0 : 1;\n}\n"
)

func projectWithPatches(patches, main string) temporaryProject {
	return withFiles(commonPackage(clamp+exportOfName, ""), map[string]string{
		"node_modules/patches/package.json": `{ "name": "patches", "main": "./index.js" }`,
		indexOfPatches:                      patches, mainFile: importOfLibrary + main,
	})
}

func TestExportsThatOtherCodeCanChangeAreNotProven(test *testing.T) {
	test.Parallel()

	for name, one := range map[string]struct {
		files         map[string]string
		patches, main string
	}{
		"the first package": {
			nil, requiredPatch, loadedPatches + usedCommon,
		},
		"a file behind another package": {
			map[string]string{"node_modules/patches/lib/late.js": "Object.assign(require(\"pricing\"), {});\n"},
			"require(\"./lib/late\");\n", loadedPatches + usedCommon,
		},
		"a package behind another one": {
			map[string]string{
				"node_modules/further/package.json": manifestOfFurther,
				"node_modules/further/index.js":     "import(\"pricing\").then((prices) => change(prices));\n",
			}, "require(\"further\");\n", loadedPatches + usedCommon,
		},
		"a computed name": {
			nil, "for (const name of [\"pricing\"]) require(name).priceOf = 1;\n", loadedPatches + usedCommon,
		},
		"another loader": {
			nil, "const load = require;\nload(\"pricing\").priceOf = 1;\n", loadedPatches + usedCommon,
		},
		"the loader of the main file": {
			nil, "require.main.require" + wrongPatch, loadedPatches + usedCommon,
		},
		"the loader of the module under another name": {
			nil, "const own = module;\nown.require" + wrongPatch, loadedPatches + usedCommon,
		},
		"a loader by a text": {
			nil, "module[\"require\"]" + wrongPatch, loadedPatches + usedCommon,
		},
		"the modules of the main file": {
			nil, "for (const one of require.main.children) one.exports.priceOf = 1;\n", loadedPatches + usedCommon,
		},
		"the module with every loader": {
			nil, "const Loader = require(\"module\");\nnew Loader(\"own\").require" + wrongPatch,
			loadedPatches + usedCommon,
		},
		"the loader of Bun": {
			nil, "import.meta.require" + wrongPatch, loadedPatches + usedCommon,
		},
		"a text that runs": {nil, "eval(\"require('pricing').priceOf = 1\");\n", loadedPatches + usedCommon},
		"a package inside the package": {
			map[string]string{
				"node_modules/pricing/node_modules/inner/package.json": `{ "name": "inner", "main": "./index.js" }`,
				"node_modules/pricing/node_modules/inner/index.js":     requiredPatch,
			}, "require(\"../pricing/node_modules/inner\");\n", loadedPatches + usedCommon,
		},
	} {
		test.Run(name, func(test *testing.T) {
			test.Parallel()

			expectPart(test, analyzePackages(test, withFiles(projectWithPatches(one.patches, one.main), one.files)),
				changeable)
		})
	}
}

func TestExportsThatTheProjectCanChangeAreNotProven(test *testing.T) {
	test.Parallel()

	const importsOfProject = `{ "name": "own", "type": "module", "imports": { "#prices": "pricing" } }`

	fromPaths := projectWithPatches("", "import * as prices from \"@prices\";\n"+assignedPrice+usedCommon)
	fromPaths.options = map[string]any{pathsOption: map[string]any{"@prices": []string{"./node_modules/pricing"}}}

	for name, project := range map[string]temporaryProject{
		"a write to a field": projectWithPatches(
			"", wholePackage+"(prices as { priceOf: unknown }).priceOf = 1;\n"+usedCommon),
		"a function of the project": projectWithPatches(
			"", wholePackage+"function change(all: object): void { Object.assign(all, { priceOf: 1 }); }\n"+
				"change(prices);\n"+usedCommon),
		"a promise": projectWithPatches(
			"", "import(\"pricing\").then((prices: object): void => {\n"+assignedPrice+"});\n"+usedCommon),
		"a name in the field imports": withFiles(projectWithPatches(
			"", "import * as prices from \"#prices\";\n"+assignedPrice+usedCommon),
			map[string]string{settings.PackageFile: importsOfProject}),
		"a name from paths": fromPaths,
	} {
		test.Run(name, func(test *testing.T) {
			test.Parallel()
			expectPart(test, analyzePackages(test, project), changeable)
		})
	}
}

func TestExportsThatNoOtherCodeReachesAreProven(test *testing.T) {
	test.Parallel()

	for name, one := range map[string]struct{ patches, main string }{
		"a package that only looks": {
			"const path = require(\"path\");\nif (typeof require === \"function\") require(\"./data.json\");\n" +
				"exports.priceOf = require.resolve(\"pricing\");\n", loadedPatches + usedCommon,
		},
		"members with the names of a loader": {
			"class Box { constructor() { this._cache = {}; this.require = false; } " +
				"_load() { return this._cache; } }\nexports.Box = Box;\n", loadedPatches + usedCommon,
		},
		"a type of the object": {"", wholePackage + "export type Prices = typeof prices;\n" + usedCommon},
		"a question about the object": {
			"", wholePackage + "export const has: boolean = \"priceOf\" in prices;\n" + usedCommon,
		},
		"members that are read": {
			"", wholePackage + "const { priceOf } = prices;\n" +
				"export function used(amount: number): number {\n" +
				"  return priceOf(amount) + prices.priceOf(1) > 5 ? 0 : 1;\n}\n",
		},
	} {
		test.Run(name, func(test *testing.T) {
			test.Parallel()
			expectMessages(test, analyzePackages(test, projectWithPatches(one.patches, one.main)))
		})
	}
}

// TestRuntimeOfJSXCanChangeExports holds that the module which TypeScript imports for JSX is read
// like one that the project names.
func TestRuntimeOfJSXCanChangeExports(test *testing.T) {
	test.Parallel()

	project := withFiles(projectWithPatches("", usedCommon), map[string]string{
		"src/view.tsx":                        "export function View(): unknown { return <p />; }\n",
		"node_modules/patches/jsx-runtime.js": requiredPatch,
		"node_modules/patches/jsx-runtime.d.ts": "export namespace JSX { interface IntrinsicElements { p: {} } }\n" +
			"export declare function jsx(...given: unknown[]): unknown;\n",
	})
	project.options = map[string]any{"jsx": "react-jsx", "jsxImportSource": "patches"}
	expectPart(test, analyzePackages(test, project), changeable)
}

// TestProofsRestOnThePackagesThatAreLoaded holds that a changed choice of the files of a loaded
// package, and a package that comes later, run the plugin again.
func TestProofsRestOnThePackagesThatAreLoaded(test *testing.T) {
	test.Parallel()

	const (
		further = "node_modules/further"
		patches = "try { require(\"late\"); require(\"./own\"); } catch {}\nrequire(\"further\");\n"
	)

	_, result := runProject(test, withFiles(
		projectWithPatches(patches, loadedPatches+usedCommon),
		map[string]string{
			further + manifestFile: manifestOfFurther,
			further + indexScript:  "exports.size = 1;\n",
		}))

	for name, isThere := range map[string]bool{
		"node_modules/patches" + manifestFile: true, further + manifestFile: true,
		"node_modules/late" + manifestFile: false, "node_modules/patches/own.js": false,
	} {
		isNoted := false

		for noted, digest := range result.PackageFiles {
			isNoted = isNoted || strings.HasSuffix(noted, "/"+name) && (digest != "") == isThere
		}

		if !isNoted {
			test.Errorf("the proof does not rest on %s", name)
		}
	}
}

// TestPackagesInTheStoreOfPnpm holds that a package which pnpm links only beside the one that
// loads it is read too (https://pnpm.io/symlinked-node-modules-structure).
func TestPackagesInTheStoreOfPnpm(test *testing.T) {
	test.Parallel()

	const (
		store     = "node_modules/.pnpm/"
		further   = store + "further@1/node_modules/further"
		late      = store + "late@1/node_modules/late"
		pricing   = store + "pricing@1/node_modules/pricing"
		indexFile = "/index.js"
	)

	for name, one := range map[string]struct{ script, part string }{
		"a package that changes the exports": {requiredPatch, changeable},
		"a package that loads nothing":       {"exports.size = 1;\n", ""},
	} {
		test.Run(name, func(test *testing.T) {
			test.Parallel()

			project := commonPackage(clamp+exportOfName, "")
			messages := analyzePackages(test, temporaryProject{
				files: map[string]string{
					further + manifestFile:  manifestOfFurther,
					further + indexFile:     "require(\"late\");\n",
					late + manifestFile:     `{ "name": "late", "main": "./index.js" }`,
					late + indexFile:        one.script,
					pricing + manifestFile:  commonManifest,
					pricing + "/index.d.ts": project.files[typesOfModule],
					pricing + indexFile:     project.files[runningModule],
					mainFile:                importOfLibrary + "import \"further\";\n" + usedCommon,
				},
				links: map[string]string{
					"node_modules/further":                further,
					"node_modules/pricing":                pricing,
					store + "further@1/node_modules/late": late,
					store + "late@1/node_modules/pricing": pricing,
				},
				options: nil, roots: nil, exclude: nil,
			})

			if one.part == "" {
				expectMessages(test, messages)
			} else {
				expectPart(test, messages, one.part)
			}
		})
	}
}

// TestMembersOfAFunctionThatIsTheExports holds that a function with members is an object that the
// project can change, and that a call of it changes nothing.
func TestMembersOfAFunctionThatIsTheExports(test *testing.T) {
	test.Parallel()

	const (
		start = "import priceOf = require(\"pricing\");\n"
		end   = "export function used(amount: number): number {\n  return priceOf.double(amount) > 5 ? 0 : 1;\n}\n"
	)

	files := map[string]string{
		typesOfModule: "declare function priceOf(amount: number): number;\n" +
			"declare namespace priceOf { function double(amount: number): number; }\nexport = priceOf;\n",
		runningModule: "function priceOf(amount) { return amount * 2; }\n" +
			"function double(amount) { return amount * 2; }\n" +
			"module.exports = priceOf;\nmodule.exports.double = double;\n",
	}

	expectPart(test, analyzePackages(test, withFiles(projectWithPatches(
		"", start+"Object.assign(priceOf, { double: 1 });\n"+end), files)), changeable)
	expectMessages(test, analyzePackages(test, withFiles(projectWithPatches(
		"", start+"export const first: number = priceOf(1);\n"+end), files)))
}

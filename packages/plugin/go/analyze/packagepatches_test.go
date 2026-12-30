package analyze_test

import (
	"testing"
)

// These tests hold that a proven function of a CommonJS file counts only when no other code of
// the program can put another one in its place.

const (
	loadedPatches  = "import \"patches\";\n"
	indexOfPatches = "node_modules/patches/index.js"
	usedCommon     = importOfPrice + "export function used(amount: number): number {\n" +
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

	const wholePackage = "import * as prices from \"pricing\";\n"

	for name, one := range map[string]struct {
		files         map[string]string
		patches, main string
	}{
		"the first package": {
			nil, "require(\"pricing\").priceOf = () => \"wrong\";\n", loadedPatches + usedCommon,
		},
		"a file behind another package": {
			map[string]string{"node_modules/patches/lib/late.js": "Object.assign(require(\"pricing\"), {});\n"},
			"require(\"./lib/late\");\n", loadedPatches + usedCommon,
		},
		"a package behind another one": {
			map[string]string{
				"node_modules/further/package.json": `{ "name": "further", "main": "./index.js" }`,
				"node_modules/further/index.js":     "import(\"pricing\").then((prices) => change(prices));\n",
			}, "require(\"further\");\n", loadedPatches + usedCommon,
		},
		"a computed name": {
			nil, "for (const name of [\"pricing\"]) require(name).priceOf = 1;\n", loadedPatches + usedCommon,
		},
		"another loader": {
			nil, "const load = require;\nload(\"pricing\").priceOf = 1;\n", loadedPatches + usedCommon,
		},
		"the project": {
			nil, "", wholePackage + "(prices as { priceOf: unknown }).priceOf = 1;\n" + usedCommon,
		},
		"a function of the project": {
			nil, "", wholePackage + "function change(all: object): void { Object.assign(all, { priceOf: 1 }); }\n" +
				"change(prices);\n" + usedCommon,
		},
	} {
		test.Run(name, func(test *testing.T) {
			test.Parallel()

			expectPart(test, analyzeProject(test, withFiles(projectWithPatches(one.patches, one.main), one.files)),
				"can change")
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
		"members that are read": {
			"", "import * as prices from \"pricing\";\nconst { priceOf } = prices;\n" +
				"export function used(amount: number): number {\n" +
				"  return priceOf(amount) + prices.priceOf(1) > 5 ? 0 : 1;\n}\n",
		},
	} {
		test.Run(name, func(test *testing.T) {
			test.Parallel()
			expectMessages(test, analyzeProject(test, projectWithPatches(one.patches, one.main)))
		})
	}
}

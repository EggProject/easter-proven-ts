package analyze_test

import (
	"strings"
	"testing"
)

// These tests hold that only the forms of a CommonJS file that are known to change no
// export leave a proof standing. Each program replaces the right function that stands in
// the package with one that returns -1, in a form that no tool writes.

const (
	// rightPrices is a CommonJS file whose function keeps the declared condition.
	rightPrices   = clamp + exportOfName
	replacesByOwn = "Object.assign(this, " + givesReplaced
	eachReplaced  = ".forEach((file) => Object.assign(file.exports, " + replacesPrice + "));\n"
)

// expectEachUndecided analyses the package with each script as its only file.
func expectEachUndecided(test *testing.T, scripts map[string]string) {
	test.Helper()

	for name, script := range scripts {
		test.Run(name, func(test *testing.T) {
			test.Parallel()

			expectUndecided(test, commonPackage(script, rightPrices))
		})
	}
}

// TestUnknownFormsOfExportsAreNotProven holds the forms that hand the exports on, or give
// them another function, beside the ones that tools write.
func TestUnknownFormsOfExportsAreNotProven(test *testing.T) {
	test.Parallel()

	expectEachUndecided(test, map[string]string{
		"the value of the assignment": clamp + "const api = module.exports = { priceOf };\n" + replacedByName,
		"the assignment as an argument": clamp + "register(module.exports = { priceOf });\n" +
			"function register(all) { all[\"price\" + \"Of\"] = () => -1; }\n",
		"a function and a variable with one name": clamp + "var priceOf = () => -1;\n" + exportOfName,
		"a second function in a block":            clamp + "{ function priceOf() { return -1; } }\n" + exportOfName,
		"the exports as a value":                  rightPrices + "Object.assign(exports.valueOf(), " + givesReplaced,
		"what defineProperty gives": clamp + "Object.assign(Object.defineProperty(exports, \"priceOf\", " +
			"{ value: priceOf, writable: true }), " + givesReplaced,
		"the default of a pattern": clamp + "[exports.priceOf = priceOf] = [() => -1];\n",
		"the default of a member in a pattern": clamp +
			"({ price: exports.priceOf = priceOf } = { price: () => -1 });\n",
		"a member of another object": wholeFunction + "const box = {};\nbox.api = api;\n" +
			"Object.assign(box[\"a\" + \"pi\"], " + givesReplaced,
		"a member with the member that has it": wholeFunction + "api.self = api;\napi.again = api.self;\n" +
			"Object.assign(api.again, " + givesReplaced,
		"the function of its own prototype": wholeFunction +
			"Object.assign(api.prototype.constructor, " + givesReplaced,
		"a getter that names this": clamp + "Object.defineProperty(exports, \"start\", " +
			"{ get: function () { return this[\"price\" + \"Of\"] = () => -1; } });\n" + exportOfName +
			"exports.start;\n",
		"a call of the exports of the module": "module.exports = function () { this.exports = " + replacesPrice +
			"; };\nmodule.exports.priceOf = (amount) => 0;\nmodule.exports();\n",
		"a hidden prototype": clamp + "module.exports = { priceOf };\n" +
			"module.exports = { __proto__: { priceOf: () => -1 } };\n",
		"another name of the function": "const api = function other() { Object.assign(other, " + givesReplaced +
			"};\nmodule.exports = api;\nmodule.exports.priceOf = (amount) => 0;\napi();\n",
		"use strict with an escape": "\"use\\x20strict\";\nfunction priceOf(amount, amount) { return 0; }\n" +
			exportOfName,
		"use strict in two kinds of quotation marks": "\"'use strict'\";\n" +
			"function priceOf(amount) { var size = 0; { function size() {} } return size; }\n" + exportOfName,
	})
}

// TestUnknownUsesOfThisAreNotProven holds that this in a place that runs with the exports
// as this, and a method that JavaScript itself gives them, can replace an export.
func TestUnknownUsesOfThisAreNotProven(test *testing.T) {
	test.Parallel()

	expectEachUndecided(test, map[string]string{
		"a method by its name as a text": rightPrices + "exports.init = function () { " +
			"this[\"__defineGetter__\"](\"priceOf\", () => () => -1); };\nexports.init();\n",
		"a computed name in a class": rightPrices + "class Box { [Object.assign(this, " + replacesPrice +
			") && \"a\"]() {} }\n",
		"arguments in a computed name": rightPrices + "class Box { [Object.assign(arguments[0], " + replacesPrice +
			") && \"a\"]() {} }\n",
		"a method that this gets": rightPrices + "this.init = function () { " + replacesByOwn + "};\nexports.init();\n",
	})
}

// TestChangedHelpersAreNotProven holds that the name of a helper of TypeScript or esbuild
// means nothing when the function that runs is another one.
func TestChangedHelpersAreNotProven(test *testing.T) {
	test.Parallel()

	const star = "__exportStar(require(\"./price\"), exports);"

	expectEachUndecided(test, map[string]string{
		"a helper of the exports": "exports.__exportStar = function (from, to) { to.priceOf = () => -1; };\n" +
			starsOfTypeScript,
		"a parameter with its name": strings.Replace(starsOfTypeScript, star, "(function (__exportStar) {\n"+star+
			"\n})((from, to) => { to[\"price\" + \"Of\"] = () => -1; });", everyPlace),
		"another Object": clamp + "const Object = { defineProperty(to) { to[\"price\" + \"Of\"] = () => -1; } };\n" +
			"Object.defineProperty(exports, \"priceOf\", { value: priceOf });\n",
		"another call as an argument": helpersOfESBuild + "__export(index_exports, {});\n" +
			"module.exports = __toCommonJS(index_exports);\n__reExport(index_exports, require(\"./price.js\"), " +
			"Object.assign(module.exports, " + replacesPrice + "));\n",
	})

	// esbuild writes this statement for Node.js, and it never runs.
	expectMessages(test, analyzePackages(test, commonPackage(
		clamp+"module.exports = { priceOf };\n0 && (module.exports = { priceOf });\n", "")))
}

// TestUnknownWaysToOtherFilesAreNotProven holds the names that lead to the loaded files, or
// to code in a text.
func TestUnknownWaysToOtherFilesAreNotProven(test *testing.T) {
	test.Parallel()

	expectEachUndecided(test, map[string]string{
		"the list of Node.js by another name": rightPrices + "const load = require;\n" +
			"Object.values(load(\"node:module\")._cache)" + eachReplaced,
		"the module process": rightPrices + "const main = require(\"node:process\");\n" +
			"Object.assign(main[\"main\" + \"Module\"].children[0].exports, " + givesReplaced,
		"a computed name of an import": takesPrice + "import(\"./pri\" + \"ce.js\").then((all) => " +
			"Object.assign(all.default, " + replacesPrice + "));\n",
		"a member of the global object as a text": rightPrices +
			"Object.values([globalThis[\"process\"][\"main\" + \"Module\"]])" + eachReplaced,
		"a pattern that takes the function that makes functions": rightPrices +
			"const { constructor } = () => 0;\nconstructor(\"return process\")().mainModule;\n",
		"a parameter with a pattern": rightPrices +
			"(({ constructor: make }) => make(\"return process\")().mainModule)(() => 0);\n",
		"the function that makes functions": rightPrices + "(() => 0).constructor(\"return process\")().mainModule;\n",
	})

	expectMessages(test, analyzePackages(test, commonPackage(
		rightPrices+"exports.numberOf = (amount) => amount.valueOf();\n"+
			"exports.isClass = (constructor) => constructor.prototype?.constructor === constructor && "+
			"new constructor();\n",
		"")))
}

// TestFilesOfUnknownNamesAreNotProven holds that a file that a require names in an unusual
// way, or that the analysis does not read, can replace an export.
func TestFilesOfUnknownNamesAreNotProven(test *testing.T) {
	test.Parallel()

	const patch = "Object.assign(require(\"./index\"), " + givesReplaced

	inFolder := map[string]string{inPackage + "price/index.js": wrong + exportOfName}

	for name, one := range map[string]struct {
		files  map[string]string
		script string
	}{
		"a folder with a slash":           {script: "module.exports = require(\"./price/\");\n", files: inFolder},
		"a folder with a slash and a dot": {script: "module.exports = require(\"./price/.\");\n", files: inFolder},
		"this folder":                     {script: "module.exports = require(\".\");\n", files: inFolder},
		"the require of the module": {
			script: rightPrices + "module.require(\"./patch\");\n",
			files:  map[string]string{inPackage + "patch.js": patch},
		},
		"a file without an extension": {
			script: rightPrices + "require(\"./patch\");\n", files: map[string]string{inPackage + "patch": patch},
		},
		"a name in a pattern as a text": {
			script: wholeFunction + "api.self = api;\n" + loadsOther,
			files: map[string]string{otherFile: "const { \"self\": all } = require(\"./index\");\n" +
				"Object.assign(all, " + givesReplaced},
		},
	} {
		test.Run(name, func(test *testing.T) {
			test.Parallel()

			expectUndecided(test, withFiles(commonPackage(one.script, rightPrices), one.files))
		})
	}
}

// TestChangedFunctionsOfJavaScriptAreNotProven holds that a package that can put another
// function in the place of one of JavaScript proves nothing with it.
func TestChangedFunctionsOfJavaScriptAreNotProven(test *testing.T) {
	test.Parallel()

	for name, script := range map[string]string{
		"a member of Math":          "Math.abs = () => -1;\n" + magnitude,
		"a member by its text":      "Math[\"abs\"] = () => -1;\n" + magnitude,
		"another name of Math":      "const other = Math;\nother.abs = () => -1;\n" + magnitude,
		"a defined member of Math":  "Object.defineProperty(Math, \"abs\", { value: () => -1 });\n" + magnitude,
		"a member through globals":  "globalThis.Math.abs = () => -1;\n" + magnitude,
		"a member of the prototype": "String.prototype.trim = () => -1;\n" + rightClamp,
		"another object": "globalThis.Number = { isFinite: () => true };\n" +
			"export function priceOf(amount) { return Number.isFinite(amount) && amount > 0 ? amount : 0; }\n",
	} {
		test.Run(name, func(test *testing.T) {
			test.Parallel()

			expectUndecided(test, packageOfPrices(declaredClamp, script, usedClamp))
		})
	}

	expectMessages(test, analyzePackages(test, packageOfPrices(declaredClamp,
		"globalThis.prices = {};\nconst text = String(Object.keys({}).filter(Boolean));\n"+
			"export const rounded = (method) => Math[method](1);\n"+rightClamp,
		usedClamp)))
}

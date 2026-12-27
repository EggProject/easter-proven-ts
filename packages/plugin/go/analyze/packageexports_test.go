package analyze_test

import (
	"strings"
	"testing"
)

// These tests hold which function an exported name of a CommonJS file stands for: every
// form that a tool writes is read, and a form that can give the name another value
// leaves the result undecided.

const (
	commonManifest = `{ "name": "pricing", "main": "./index.js", "types": "./index.d.ts" }`
	fileOfPrices   = "node_modules/pricing/price.js"
	// clamp is a function that keeps the declared condition, and wrong one that breaks it.
	clamp = "function priceOf(amount) { return Number.isFinite(amount) && amount > 0 ? amount : 0; }\n"
	wrong = "function priceOf(amount) { return -1; }\n"
	// exportOfName is the usual export, and it stands behind most of the forms.
	exportOfName = "exports.priceOf = priceOf;\n"
	// everyPlace makes strings.Replace write the function wherever the script names it.
	everyPlace = -1
	markOnly   = "Object.defineProperty(exports, \"__esModule\", { value: true });\n"

	starsOfTypeScript = `var __createBinding = (this && this.__createBinding) ||
  (Object.create ? (function(o, m, k, k2) {
    if (k2 === undefined) k2 = k;
    var desc = Object.getOwnPropertyDescriptor(m, k);
    if (!desc || ("get" in desc ? !m.__esModule : desc.writable || desc.configurable)) {
      desc = { enumerable: true, get: function() { return m[k]; } };
    }
    Object.defineProperty(o, k2, desc);
}) : (function(o, m, k, k2) {
    if (k2 === undefined) k2 = k;
    o[k2] = m[k];
}));
var __exportStar = (this && this.__exportStar) || function(m, exports) {
    for (var p in m) if (p !== "default" && !Object.prototype.hasOwnProperty.call(exports, p))
        __createBinding(exports, m, p);
};
__exportStar(require("./price"), exports);
`
	starOfBabel = `var _price = require("./price");
Object.keys(_price).forEach(function (key) {
  if (key === "default" || key === "__esModule") return;
  if (key in exports && exports[key] === _price[key]) return;
  Object.defineProperty(exports, key, {
    enumerable: true,
    get: function () {
      return _price[key];
    },
  });
});
`
	helpersOfESBuild = `var __defProp = Object.defineProperty;
var __getOwnPropDesc = Object.getOwnPropertyDescriptor;
var __getOwnPropNames = Object.getOwnPropertyNames;
var __hasOwnProp = Object.prototype.hasOwnProperty;
var __export = (target, all) => {
  for (var name in all)
    __defProp(target, name, { get: all[name], enumerable: true });
};
var __copyProps = (to, from, except, desc) => {
  if (from && typeof from === "object" || typeof from === "function") {
    for (let key of __getOwnPropNames(from))
      if (!__hasOwnProp.call(to, key) && key !== except)
        __defProp(to, key, {
          get: () => from[key], enumerable: !(desc = __getOwnPropDesc(from, key)) || desc.enumerable });
  }
  return to;
};
var __reExport = (target, mod, secondTarget) => (__copyProps(target, mod, "default"),
  secondTarget && __copyProps(secondTarget, mod, "default"));
var __toCommonJS = (mod) => __copyProps(__defProp({}, "__esModule", { value: true }), mod);
var index_exports = {};
`
)

// commonPackage is the package pricing as CommonJS, with the function in price.js.
func commonPackage(script, prices string) temporaryProject {
	return withFiles(packageOfPrices(declaredClamp, script, usedClamp), map[string]string{
		modulesOfUses: commonManifest, fileOfPrices: prices,
	})
}

// TestExportsOfCommonModulesAreFollowed verifies each form with a right function, which
// is proven, and with a wrong one, which is a violation at its place.
func TestExportsOfCommonModulesAreFollowed(test *testing.T) {
	test.Parallel()

	for name, script := range map[string]string{
		"an assignment": "\"use strict\";\n$exports.priceOf = priceOf;\n",
		"TypeScript": "\"use strict\";\n" + markOnly + "exports.priceOf = void 0;\n" +
			"$exports.priceOf = priceOf;\n",
		"module.exports with a name":  "$module.exports.priceOf = priceOf;\n",
		"an object":                   "$module.exports = { priceOf };\n",
		"an object with another name": "$module.exports = { priceOf: priceOf };\n",
		"a chain":                     "$exports = module.exports = { priceOf };\n",
		"another file":                "module.exports = require(\"./price\");\n",
		"a name of another file": "const { priceOf: found } = require(\"./price\");\n" +
			"exports.priceOf = found;\n",
		"a member of another file": "const prices = require(\"./price\");\n" +
			"module.exports = { priceOf: prices.priceOf };\n",
		"a getter of Babel": "var _price = require(\"./price\");\n" +
			"Object.defineProperty(exports, \"priceOf\", " +
			"{ enumerable: true, get: function () { return _price.priceOf; } });\n",
		"all names of Babel":      starOfBabel,
		"all names of TypeScript": starsOfTypeScript,
		"esbuild": helpersOfESBuild + "__export(index_exports, { priceOf: () => priceOf });\n" +
			"module.exports = __toCommonJS(index_exports);\n" +
			"$",
		"all names of esbuild": helpersOfESBuild + "__export(index_exports, {});\n" +
			"module.exports = __toCommonJS(index_exports);\n" +
			"__reExport(index_exports, require(\"./price.js\"), module.exports);\n",
		"a function that runs at once": "\"production\" !== process.env.NODE_ENV && (function () {\n" +
			"$exports.priceOf = priceOf;\n" +
			"})();\n",
		"two files for two environments": "if (process.env.NODE_ENV === \"production\") {\n" +
			"  module.exports = require(\"./price\");\n" +
			"} else {\n" +
			"  module.exports = require(\"./price.js\");\n" +
			"}\n",
	} {
		test.Run(name, func(test *testing.T) {
			test.Parallel()

			for code, want := range map[string][]string{clamp: nil, wrong: {foundAt}} {
				project := commonPackage(
					strings.Replace(script, "$", code, everyPlace),
					code+exportOfName,
				)
				expectMessages(test, analyzePackages(test, project), want...)
			}
		})
	}
}

// TestDefaultExportOfACommonModule verifies what the default import is: module.exports
// in Node.js, and exports.default of a file with the mark in a bundler.
func TestDefaultExportOfACommonModule(test *testing.T) {
	test.Parallel()

	const (
		declared = "declare function priceOf(amount: number): PositiveOrZeroNumber;\nexport default priceOf;\n"
		used     = "import priceOf from \"pricing\";\n" +
			"export function price(amount: number): PositiveOrZeroNumber { return priceOf(amount); }\n"
		declaredObject = "declare const prices: { priceOf(amount: number): PositiveOrZeroNumber };\n" +
			"export default prices;\n"
		usedObject = "import prices from \"pricing\";\n" +
			"export function price(amount: number): PositiveOrZeroNumber { return prices.priceOf(amount); }\n"
	)

	for name, one := range map[string]struct {
		types, script, main string
		want                []string
	}{
		"the function": {types: declared, main: used, script: clamp + "module.exports = priceOf;\n", want: nil},
		"the wrong function": {
			types: declared, main: used, script: wrong + "module.exports = priceOf;\n", want: []string{foundAt},
		},
		"a name with the mark": {
			types: declared, main: used, want: []string{foundAt},
			script: markOnly + wrong + "exports.default = priceOf;\n",
		},
		"two functions": {
			types: declared, main: used, want: []string{notProvenResult},
			script: clamp + "module.exports = priceOf;\nmodule.exports.default = (amount) => -1;\n",
		},
		"a member": {
			types: declaredObject, main: usedObject, script: clamp + "module.exports = { priceOf };\n", want: nil,
		},
		"a member of two objects": {
			types: declaredObject, main: usedObject, want: []string{notProvenResult},
			script: clamp + "exports.priceOf = priceOf;\nexports.default = { priceOf: () => -1 };\n",
		},
	} {
		test.Run(name, func(test *testing.T) {
			test.Parallel()

			project := withFiles(packageOfPrices(one.types, one.script, one.main), map[string]string{
				modulesOfUses: commonManifest,
			})
			expectMessages(test, analyzePackages(test, project), one.want...)
		})
	}
}

// TestExportsThatCanChangeAreNotProven holds the forms that can give the exported name
// another function than the right one that stands there.
func TestExportsThatCanChangeAreNotProven(test *testing.T) {
	test.Parallel()

	const right = clamp + exportOfName

	for name, script := range map[string]string{
		"a second assignment":        right + "setTimeout(() => { exports.priceOf = JSON.parse; });\n",
		aComputedName:                right + "exports[\"price\" + \"Of\"] = () => -1;\n",
		"another name of the object": right + "const all = exports;\nall.priceOf = () => -1;\n",
		"a call that gets it":        right + "Object.assign(exports, { priceOf: () => -1 });\n",
		"this":                       right + "this.priceOf = () => -1;\n",
		"another name of this":       right + "change(this);\nfunction change(all) { all.priceOf = () => -1; }\n",
		"an arrow function":          right + "(() => { this[\"priceOf\"] = () => -1; })();\n",
		"the module": right + "change(module);\n" +
			"function change(one) { one.exports = { priceOf: () => -1 }; }\n",
		"its arguments":             right + "arguments[0].priceOf = () => -1;\n",
		"a loaded module":           right + "require.cache[__filename].exports = {};\n",
		"a function assigned again": right + "priceOf = () => -1;\n",
		"a return in a with statement": "function priceOf(amount) { with (Math) { return -1; } return 0; }\n" +
			exportOfName,
		evaluated:      right + "eval(\"exports.priceOf = () => -1\");\n",
		"another file": right + "require(\"./change\");\n",
		"a helper with other code": "var __exportStar = function (m, exports) { exports.priceOf = () => -1; };\n" +
			right +
			"__exportStar(require(\"./price\"), exports);\n",
		"a method that changes the object": right + "exports.change = function () { this.priceOf = () => -1; };\n",
		"a function in a block": "function priceOf(amount) { var price = 0; { function price() {} } return price; }\n" +
			exportOfName,
		"two parameters with one name": "function priceOf(amount, amount) { return 0; }\n" +
			exportOfName,
		"a comment of HTML": "function priceOf(amount) { let price = 0;\n" +
			"  if (1 <!--price; || true\n" +
			"  ) return -1;\n" +
			"  return 0; }\nexports.priceOf = priceOf;\n",
		"the end of a comment of HTML": "function priceOf(amount) { let price = -1;\n" +
			"/* */ --> comment\n  return price; }\nexports.priceOf = priceOf;\n",
		"a getter with more code": clamp + "Object.defineProperty(exports, \"priceOf\", " +
			"{ get() { console.log(1); return priceOf; } });\n",
		"no export":              clamp,
		"a spread":               clamp + "module.exports = { priceOf, ...{ priceOf: () => -1 } };\n",
		"a method of the object": "module.exports = { priceOf(amount) { return 0; } };\n",
		"a call":                 clamp + "exports.priceOf = Object(priceOf);\n",
		"a package":              "module.exports = require(\"prices\");\n",
	} {
		test.Run(name, func(test *testing.T) {
			test.Parallel()

			project := withFiles(commonPackage(script, right), map[string]string{
				"node_modules/pricing/change.js": "const prices = require(\"./index\");\nchange(prices);\n" +
					"function change(all) { all[\"price\" + \"Of\"] = () => -1; }\n",
			})
			expectMessages(test, analyzePackages(test, project), notProvenResult)
		})
	}
}

package analyze_test

import (
	"strings"
	"testing"
)

// These tests hold what a member under a name that the program computes can do to the
// functions of JavaScript itself.

const (
	// absolute returns a result of Math.abs that is no negative number.
	absolute = "\nexport function priceOf(amount) { return Math.abs(amount) < 100 ? Math.abs(amount) : 0; }\n"
	// negative is what a file writes in the place of Math.abs.
	negative = "() => () => -1"
	// runsMade runs a text as code, when make is the constructor of a function.
	runsMade = `make("Math.abs = () => -1")();`
	// takesWrap brings a function of another package in, whose code nobody reads.
	takesWrap = "import { wrap } from \"shimmer\"; import * as Prices from \"prices\";\n"
)

// TestMembersThatChangeMathAreSeen has programs that return -1.
func TestMembersThatChangeMathAreSeen(test *testing.T) {
	test.Parallel()

	for name, change := range map[string]string{
		"arguments in a list": `Math["__define" + "Getter__"](...["abs", made]);`,
		"a key in a list":     `const keys = ["__defineGetter__"]; Math[keys[0]](...["abs", made]);`,
		"an own method that gets Math": `const tools = { map(all, key) { all[key] = made; } };` +
			`tools.map(Math, "abs");`,
		"an own class that is asked for Math": `class Price { static [Symbol.hasInstance](all) {` +
			` all.abs = made; return false; } } Math instanceof Price;`,
		"a method of another package":                `Prices.map(Math, "abs", made);`,
		"a method that gets all of them":             `Prices.filter(globalThis);`,
		"a class of another package":                 `Math instanceof Prices.Price;`,
		"a prototype and a class of another package": `"".__proto__ instanceof Prices.Price;`,
		"a prototype itself":                         `wrap(RegExp.prototype.valueOf());`,
		"a prototype itself of globalThis":           `wrap(globalThis.String.prototype.valueOf());`,
		"a prototype that is read itself":            `wrap(Object.getPrototypeOf(/a/).valueOf());`,
		"a prototype itself in pieces":               `wrap("".__proto__["value" + "Of"]());`,
		"a later variable": `let make; make = (() => 0)["construc" + "tor"];` +
			runsMade,
		"a later variable with a key": `let make; make = (() => 0)[["construc", "tor"].join("")];` +
			runsMade,
		"a second variable": `const first = (() => 0)[["construc", "tor"].join("")]; let make = 0;` +
			`make ||= first; make("Math.abs = () => -1")();`,
		"a member with another value": `const make =` +
			` (""[["trim"].join("")][["construc", "tor"].join("")] ||= 0);` +
			runsMade,
		"a name in pieces that is given": `const run = (make) => make("Math.abs = () => -1")();` +
			`run((() => 0)["construc" + "tor"]);`,
		"the object itself":                 `wrap(Math.valueOf(), "abs", made);`,
		"the object itself by a text":       `wrap(Math["valueOf"](), "abs", made);`,
		"the object itself in pieces":       `wrap(Math["value" + "Of"](), "abs", made);`,
		"the object itself by a key":        `wrap(Math[["value", "Of"].join("")](), "abs", made);`,
		"the object itself of globalThis":   `wrap(globalThis.Math.valueOf(), "abs", made);`,
		"the object itself of all of them":  `wrap(globalThis.valueOf().Math, "abs", made);`,
		"the object itself in a variable":   `const own = Math.valueOf; wrap(own.call(Math), "abs", made);`,
		"the object itself after a pattern": `const { valueOf: own } = Math; wrap(own.call(Math), "abs", made);`,
		"the class of a member":             `const texts = ""[["a", "b"].join("")]; wrap(texts.constructor, "trim");`,
		"a pattern with a key":              `const { [["a", "b"].join("")]: texts } = ""; wrap(texts, "trim");`,
		"a nested pattern": `const { of: { [["a", "b"].join("")]: texts } } = { of: "" };` +
			`wrap(texts, "trim");`,
		"an assigned pattern":         `let texts; ({ [["a", "b"].join("")]: texts } = ""); wrap(texts, "trim");`,
		"a pattern of a parameter":    `export const read = ({ [["a", "b"].join("")]: texts }) => texts;`,
		"the getter of the prototype": `wrap("".__lookupGetter__("__proto__").call(""), "trim");`,
		"the descriptor": `const { get } = Object.getOwnPropertyDescriptor(Object.prototype, "__proto__");` +
			`wrap(get.call(""), "trim");`,
	} {
		test.Run(name, func(test *testing.T) {
			test.Parallel()

			script := takesWrap + strings.ReplaceAll(change, "made", negative) + absolute
			expectUndecided(test, packageOfPrices(declaredClamp, script, usedClamp))
		})
	}
}

// TestMembersThatAreHandedOnGiveNoCondition holds that the caller gets a condition that the
// types do not state only from a package that hands on no member that can be a prototype.
func TestMembersThatAreHandedOnGiveNoCondition(test *testing.T) {
	test.Parallel()

	const (
		declared = "export declare function priceOf(amount: number): number;\n"
		used     = "import { priceOf } from \"pricing\";\n" +
			"export function total(amount: number): PositiveOrZeroNumber { return priceOf(amount); }\n"
	)

	for name, change := range map[string]string{
		"an argument":              `wrap(Math[key], "abs");`,
		"a result of Math":         `wrap(Math[key](1), "abs", made);`,
		"a member of a text":       `wrap(""[key], "trim", made);`,
		"a result":                 `export const read = () => ""[key];`,
		"a function of JavaScript": `Prices.map(String);`,
		"a member of a class":      `""[key] instanceof Prices.Price;`,
		"the value of a member":    `wrap(""[key].valueOf(), "trim");`,
		"a kept member":            `const all = {}; all.texts = ""[key]; wrap(all, "trim");`,
		"a list":                   `wrap([""[key]], "trim");`,
		"the getter in a variable": `const get = "".__lookupGetter__(key); wrap(get.call(""), "trim");`,
		"an optional member":       `wrap(""?.[key], "trim");`,
		"a returned member":        `export function read(text) { return text[key]; }`,
		"a kept later":             `let texts; texts = ""[key]; wrap(texts, "trim");`,
		"a getter":                 `export const read = { get texts() { return ""[key]; } };`,
		"a thrown member":          `export function read(text) { throw text[key]; }`,
		"a yielded member":         `export function* read(text) { yield text[key]; }`,
		"a promise":                `export const read = async (text) => await text[key];`,
		"a spread member":          `wrap(...[""[key]], "trim");`,
		"an own class":             `class Texts { texts = ""[key]; } wrap(new Texts(), "trim");`,
		"a member of itself":       `const texts = ""[key][key]; wrap(texts, "trim");`,
		"Reflect":                  `wrap(Reflect.get("", key), "trim");`,
	} {
		test.Run(name, func(test *testing.T) {
			test.Parallel()

			script := takesWrap + `const key = ["a", "b"].join("");` +
				strings.ReplaceAll(change, "made", negative) + absolute
			expectMessages(test, analyzePackages(test, packageOfPrices(declared, script, used)), "")
		})
	}

	for name, read := range map[string]string{
		"no member":            "",
		"a member that stays":  `export const isKnown = (names, key) => typeof names[key] === "number";`,
		"a member of a member": `export const lengthOf = (names, key) => names[key].length;`,
		"a mapped list":        `export const read = () => ["1"].map(Number);`,
		"a compared date":      `export const isDate = (names, key) => names[key] instanceof Date;`,
		"a written member": `class Prices {} ` +
			`export const set = (key, price) => { Prices.prototype[key] = price; };`,
		"an own member by two": `const names = {}; names["__define" + "Getter__"]("abs", () => 1);`,
		"an own table":         `const names = { a: 1 }; export const read = (key) => names[key];`,
		"a number as the name": `export const first = (names) => names[0];`,
	} {
		test.Run(name, func(test *testing.T) {
			test.Parallel()

			expectMessages(test, analyzePackages(test, packageOfPrices(declared, read+absolute, used)))
		})
	}
}

// TestFileThatIsNotReadCanBeTheRightOne holds that a wrong file is not reported when a project
// can run one whose code is not read.
func TestFileThatIsNotReadCanBeTheRightOne(test *testing.T) {
	test.Parallel()

	manifest := `{ "name": "pricing", "type": "module", "exports": { ".": { "types": "./index.d.ts", ` +
		`"bun": "./source.ts", "default": "./index.js" } } }`

	expectUndecided(test, withFiles(packageOfPrices(declaredClamp, wrongClamp, usedClamp), map[string]string{
		modulesOfUses: manifest, inPackage + "source.ts": "export const priceOf = (amount: number): number => 0;\n",
	}))
}

// TestOwnRequireLoadsNoFile holds that a function of the file with the name require is not the
// one of Node.js.
func TestOwnRequireLoadsNoFile(test *testing.T) {
	test.Parallel()

	const (
		other = `function () { return { priceOf: function () { return 0; } }; }`
		taken = `exports.priceOf = require("./price").priceOf;`
		given = " })(" + other + ");"
	)

	for name, script := range map[string]string{
		"a parameter":   `(function (require) { ` + taken + given,
		"a variable":    `(function () { var require = ` + other + `; ` + taken + ` })();`,
		"a declaration": `(function () { ` + taken + ` function require() { return { priceOf: () => 0 }; } })();`,
		"a kept file": `(function (require) { var price = require("./price");` +
			` exports.priceOf = price.priceOf;` + given,
		"all exports":        `(function (require) { module.exports = require("./price");` + given,
		"a variable outside": `var require = ` + other + `; ` + taken,
	} {
		for kind, prices := range map[string]string{
			"wrong": "exports.priceOf = () => -1;\n", "right": "exports.priceOf = () => 0;\n",
		} {
			test.Run(name+" and a "+kind+" file", func(test *testing.T) {
				test.Parallel()

				expectUndecided(test, commonPackage(script, prices))
			})
		}
	}
}

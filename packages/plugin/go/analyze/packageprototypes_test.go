package analyze_test

import (
	"strings"
	"testing"
)

// These tests hold that a package which gets hold of an object of JavaScript itself, and
// does more with it than to read it, proves nothing with the functions of that object.

const (
	// lengthOfText returns the result of a function of every text.
	lengthOfText = "\nexport function priceOf(amount) { return String(amount).trim().length; }\n"
	// hidden is a variable that has a prototype.
	hidden = `const texts = "".__proto__; `
	// replacement is a function whose result has a negative length.
	replacement = "(() => ({ length: -1 }))"
)

// withReplacement writes a program out that returns a negative length after a change.
func withReplacement(change string) string {
	const taken = "import { change, wrap } from \"shimmer\";\n"

	return taken + strings.ReplaceAll(change, "made", replacement) + lengthOfText
}

// TestPrototypesThatAFileGivesAwayAreSeen has programs that return -1.
func TestPrototypesThatAFileGivesAwayAreSeen(test *testing.T) {
	test.Parallel()

	for name, change := range map[string]string{
		"a variable that keeps it": `const texts = Object.getPrototypeOf("");` +
			`wrap(texts, "trim", () => made);`,
		"a second variable": hidden + `const same = texts;` +
			`wrap(same, "trim", () => made);`,
		"a later value": `let texts; texts = "".__proto__;` +
			`wrap(texts, "trim", () => made);`,
		"an object that holds it": `change({ texts: "".__proto__ });`,
		"a list that holds it":    `const all = ["".__proto__]; change(all);`,
		"a short name of a member": hidden +
			`change({ texts });`,
		"a short name in a kept object": `const texts = Object.getPrototypeOf("");` +
			`const all = { texts }; change(all.texts);`,
		"a result":       `const texts = () => "".__proto__; wrap(texts(), "trim");`,
		"a choice":       `wrap(null || "".__proto__, "trim", () => made);`,
		"a taken member": `const { __proto__: texts } = ""; wrap(texts, "trim");`,
		"a later pattern": `let texts; ({ __proto__: texts } = "");` +
			`wrap(texts, "trim");`,
		"a name in pieces":     `wrap(""["__pro" + "to__"], "trim", () => made);`,
		"a name in a variable": `const name = "__proto__"; wrap(""[name], "trim");`,
		"a name in a template": "import { wrap } from \"shimmer\"; wrap(\"\"[`__${\"proto\"}__`], \"trim\");",
		"another name of the function": `const { getPrototypeOf: get } = Object;` +
			`wrap(get(""), "trim");`,
		"a kept function":            `const get = Object.getPrototypeOf; wrap(get(""), "trim");`,
		"the function that reads it": `wrap(Reflect.get("", "__proto__"), "trim");`,
		"a loop":                     `for (const one of ["".__proto__]) wrap(one, "trim");`,
		"an export":                  "export " + hidden,
		"a default value":            `const run = (one = "".__proto__) => wrap(one); run();`,
		"a writer behind a choice": hidden +
			`(""["__define" + "Getter__"] || null).call(texts, "trim", () => made);`,
		"a writer in Reflect.apply": hidden +
			`Reflect.apply(""["__define" + "Getter__"], texts, ["trim", () => made]);`,
		"a writer of a class": hidden +
			`Number["__define" + "Getter__"].call(texts, "trim", () => made);`,
	} {
		test.Run(name, func(test *testing.T) {
			test.Parallel()

			expectUndecided(test, packageOfPrices(declaredClamp, withReplacement(change), usedClamp))
		})
	}
}

// TestPrototypesThatAFileOnlyReadsStayProven holds that the usual questions about a
// prototype change no proof.
func TestPrototypesThatAFileOnlyReadsStayProven(test *testing.T) {
	test.Parallel()

	for name, script := range map[string]string{
		"a plain object": `export function isPlain(one) { const above = Object.getPrototypeOf(one);` +
			`return above === null || above === Object.prototype || Object.getPrototypeOf(above) === null; }`,
		"the last prototype": `export function isPlain(one) { let above = one;` +
			`while (Object.getPrototypeOf(above) !== null) { above = Object.getPrototypeOf(above); }` +
			`return Object.getPrototypeOf(one) === above; }`,
		"a copy": `export const copyOf = (one) => Object.assign(Object.create(` +
			`Object.getPrototypeOf(one)), one);`,
		"a key that is refused": `export const read = (one, key) => key === "__proto__" ? undefined : one[key];`,
		"no prototype":          `export const empty = { __proto__: null };`,
		"the class above": `function Price() {} function Above() {}` +
			`Price.prototype = Object.create(Above.prototype); Price.prototype.valueOf = () => 1;`,
	} {
		test.Run(name, func(test *testing.T) {
			test.Parallel()

			expectMessages(test, analyzePackages(test, packageOfPrices(declaredClamp,
				script+"\n"+rightClamp, usedClamp)))
		})
	}
}

// TestEveryValueOfANameIsRead holds that a name counts as a number, or as an object of the
// file, only when each of its values is one.
func TestEveryValueOfANameIsRead(test *testing.T) {
	test.Parallel()

	for name, change := range map[string]string{
		"a short name in a pattern":    `let key = 0; ({ key } = { key: "trim" }); "".__proto__[key] = made;`,
		"a short name with a default":  `let key = 0; ({ key = "trim" } = {}); "".__proto__[key] = made;`,
		"a short name in a loop":       `let key = 0; for ({ key } of [{ key: "trim" }]); "".__proto__[key] = made;`,
		"a short name in a list":       `let key = 0; [{ key }] = [{ key: "trim" }]; "".__proto__[key] = made;`,
		"a member in a pattern":        `let key = 0; ({ a: key } = { a: "trim" }); "".__proto__[key] = made;`,
		"the rest of a list":           `let key = 0; [...key] = ["trim"]; "".__proto__[key] = made;`,
		"an object with another value": `let one = {}; ({ one } = { one: "".__proto__ }); one.trim = made;`,
		"a caught text":                `try { throw "trim"; } catch (key) { "".__proto__[key] = made; }`,
		"a number that a function gets": `let key = 0; const set = () => { ({ key } = { key: "trim" }); }; set();` +
			`"".__proto__[key] = made;`,
	} {
		test.Run(name, func(test *testing.T) {
			test.Parallel()

			expectUndecided(test, packageOfPrices(declaredClamp, withReplacement(change), usedClamp))
		})
	}

	for name, target := range map[string]string{
		"a name in brackets": `exports.target = {}; exports["target"] = Object.getPrototypeOf("");`,
		"a definition": `exports.target = {};` +
			`Object.defineProperty(exports, "target", { value: Object.getPrototypeOf("") });`,
		"all exports":  `exports.target = {}; module.exports = { target: Object.getPrototypeOf("") };`,
		"other names":  `exports.target = {}; Object.assign(exports, { target: Object.getPrototypeOf("") });`,
		"another name": `exports.target = {}; const all = exports; all.target = Object.getPrototypeOf("");`,
	} {
		test.Run(name, func(test *testing.T) {
			test.Parallel()

			script := `const taken = require("./other"); taken.target.trim = ` + replacement + `;` +
				`exports.priceOf = (amount) => String(amount).trim().length;`
			expectUndecided(test, withFiles(commonPackage(script, ""), map[string]string{otherFile: target}))
		})
	}
}

// TestCommonModuleBetweenModulesProvesNothing holds that a CommonJS file through which an ES
// module takes a function or a constant can give another one, although TypeScript follows the
// name to the right one.
func TestCommonModuleBetweenModulesProvesNothing(test *testing.T) {
	test.Parallel()

	const (
		wrong = "{ priceOf: () => -1, lowest: -1 }"
		later = `let all = require("./price.mjs"); all = ` + wrong + `; module.exports = all;`
		never = `if (false) module.exports = require("./price.mjs"); exports.priceOf = () => -1; exports.lowest = -1;`
	)

	for name, script := range map[string]string{
		"a name of it":     `export { priceOf } from "./between.cjs";`,
		"an import":        `import { priceOf } from "./between.cjs"; export { priceOf };`,
		"two files":        `export { priceOf } from "./second.js";`,
		"a constant of it": `import { lowest } from "./between.cjs"; export const priceOf = () => lowest;`,
		"a renamed constant": `import { lowest as least } from "./second.js";` +
			`export const priceOf = () => least;`,
	} {
		for kind, between := range map[string]string{"a later value": later, "a line that never runs": never} {
			test.Run(name+" and "+kind, func(test *testing.T) {
				test.Parallel()

				expectUndecided(test, withFiles(packageOfPrices(declaredClamp, script, usedClamp), map[string]string{
					inPackage + "between.cjs": between,
					inPackage + "second.js":   `export { priceOf, lowest } from "./between.cjs";`,
					inPackage + "price.mjs":   rightClamp + "export const lowest = 1;\n",
				}))
			})
		}
	}
}

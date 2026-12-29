package analyze_test

import (
	"strings"
	"testing"
)

// magnitude returns the result of a function of Math, which the declared type believes.
const magnitude = "export function priceOf(amount) { return amount === amount ? Math.abs(amount) : 0; }\n"

// TestEveryWayToAFunctionOfATextIsSeen holds that a package that can change a function of
// every text proves nothing with it, whatever the way to the object is. Each of these
// programs returns -1.
func TestEveryWayToAFunctionOfATextIsSeen(test *testing.T) {
	test.Parallel()

	for name, change := range map[string]string{
		"the prototype in brackets": `String["prototype"].trim = made;`,
		"the prototype of a text":   `Object.getPrototypeOf("").trim = made;`,
		"the hidden prototype":      `"".__proto__["trim"] = made;`,
		"a name in pieces":          `""["__pro" + "to__"]["tr" + "im"] = made;`,
		"all members at once":       `Object.assign("".__proto__, { trim: made });`,
		"another name of assign":    `const { assign } = Object; assign("".__proto__, { trim: made });`,
		"the constructor":           `Object.defineProperty("".constructor.prototype, "trim", { value: made });`,
		"Reflect":                   `Reflect.set("".__proto__, "trim", made);`,
		"Reflect for another one":   `const texts = "".__proto__; Reflect.set({}, "trim", made, texts);`,
		"a getter of a text":        `"".__proto__.__defineGetter__("trim", () => made);`,
		"a kept function with a name in pieces": `const define = ""["__define" + "Getter__"];` +
			`define.call("".__proto__, "trim", () => made);`,
		"a given object":   `const change = (one) => { one.trim = made; }; change("".__proto__);`,
		"a loop with it":   `for ("".__proto__.trim of [made]);`,
		"an assigned list": `["".__proto__.trim] = [made];`,
		"a field of an heir": `class Changed extends (function () { return "".__proto__; }) { trim = made; }` +
			`new Changed();`,
		"a counter that is a text": `let key = 0; key = "trim"; "".__proto__[key] = made;`,
		"another prototype":        `class Price {} Price["prototype"] = "".__proto__; Price.prototype.trim = made;`,
		"a function with another prototype": `function Price() {} Price["proto" + "type"] = "".__proto__;` +
			`Price.prototype.trim = made;`,
	} {
		test.Run(name, func(test *testing.T) {
			test.Parallel()

			script := strings.ReplaceAll(change, "made", "(() => ({ length: -1 }))") +
				"\nexport function priceOf(amount) { return String(amount).trim().length; }\n"
			expectUndecided(test, packageOfPrices(declaredClamp, script, usedClamp))
		})
	}
}

// TestEveryWayToMathIsSeen holds the same for the functions of Math, and for code that is a
// text.
func TestEveryWayToMathIsSeen(test *testing.T) {
	test.Parallel()

	for name, script := range map[string]string{
		"a getter by a name in pieces": `Math["__define" + "Getter__"]("abs", () => () => -1);`,
		"a text as code":               `Function("return this")().Math.abs = () => -1;`,
		"a text as code, called":       `(0, eval)("Math.abs = () => -1");`,
		"a text as code, hidden":       `(() => 0)["construc" + "tor"]("Math.abs = () => -1")();`,
		"an import of a text":          `import "data:application/javascript,Math.abs = () => -1";`,
		"another global object":        `frames.Math.abs = () => -1;`,
	} {
		test.Run(name, func(test *testing.T) {
			test.Parallel()

			expectUndecided(test, packageOfPrices(declaredClamp, script+"\n"+magnitude, usedClamp))
		})
	}

	expectUndecided(test, packageOfPrices(declaredClamp, "RegExp.prototype[Symbol.replace] = () => \"\";\n"+
		"export function priceOf(amount) { return \"1\".replace(/2/u, \"\").length - 1; }\n", usedClamp))
}

// TestWritesOfOwnObjectsStayProven holds that a package can write its own objects under
// every name, and other ones under a name that JavaScript does not have.
func TestWritesOfOwnObjectsStayProven(test *testing.T) {
	test.Parallel()

	for name, script := range map[string]string{
		"an own object":   `const made = {}; made.trim = 1; made["ab" + "s"] = 1;`,
		"an own list":     `const list = []; list[list.length] = 1; list[String(1)] = 2;`,
		"an own class":    `class Price { constructor() { this.round = 1; } } Price.prototype.abs = 1; new Price();`,
		"an own function": `function round() {} round.max = 1;`,
		"all members of an own object": `const made = Object.assign({}, { trim: 1 });` +
			`Object.assign(made, { a: 1 });`,
		"a given object": `export const set = (one, at) => { one.price = 1; one[at - 1] = 2; one[at + 1] = 3; };`,
		"a counter":      `export const fill = (one) => { for (let at = 0; at < 3; at++) one[at] = 0; };`,
		"a table": `const table = { a: (one, two) => one };` +
			`export const run = (key) => table[key]("a", 2);`,
		"a kept function of Math": `export const round = (one, name) => {` +
			`const kept = name ? Math[name] : Math.trunc; return kept(one); };`,
		"a read by a name":  `export const read = (one, key) => one[key];`,
		"an own symbol":     `const token = Symbol.for("token"); export const run = (one) => one[token](1);`,
		"a counted member":  `export const count = (one, key) => { one[key]++; };`,
		"an array of bytes": `const bytes = new Uint8Array(2); bytes[bytes.length] = 1;`,
	} {
		test.Run(name, func(test *testing.T) {
			test.Parallel()

			expectMessages(test, analyzePackages(test, packageOfPrices(declaredClamp,
				script+"\n"+rightClamp, usedClamp)))
		})
	}
}

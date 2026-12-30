package analyze_test

import (
	"strconv"
	"strings"
	"testing"
)

// changesMagnitude is the text of a program that gives Math.abs another meaning.
const changesMagnitude = "Math.abs = () => -1;"

// TestEveryWayToUnseenCodeIsSeen holds that a package that can run a text, or load a file by a
// computed name, proves nothing with the functions of JavaScript itself. Each of these
// programs returns -1 where it runs, and other.cjs is not among the files that TypeScript reads.
func TestEveryWayToUnseenCodeIsSeen(test *testing.T) {
	test.Parallel()

	for name, script := range map[string]string{
		"a module of Node.js that runs a text": `import { runInThisContext } from "node:vm"; runInThisContext("CODE");`,
		"the same module without node:":        `import * as machine from "vm"; machine.runInThisContext("CODE");`,
		"a require of an ES module": `import { createRequire } from "node:module";` +
			`createRequire(import.meta.url)("./other.cjs");`,
		"the object process":     `process.getBuiltinModule("vm").runInThisContext("CODE");`,
		"a member of globalThis": `globalThis.process.getBuiltinModule("vm").runInThisContext("CODE");`,
		"an imported process": `import runner from "node:process";` +
			`runner.getBuiltinModule("vm").runInThisContext("CODE");`,
		"a require of import.meta":        `const { require } = import.meta; require("./other.cjs");`,
		"a function of import.meta":       `import.meta["require"]("./other.cjs");`,
		"a timer of a module":             `import { setTimeout as later } from "timers"; later("CODE");`,
		"a timer with a text":             `setTimeout("CODE");`,
		"a timer with an unknown value":   `setTimeout(JSON.parse('"CODE"'));`,
		"a timer under another name":      `const later = setTimeout; later("CODE");`,
		"a timer of the global object":    `globalThis.setInterval(String("CODE"));`,
		"a timer in an object":            `const timers = { setTimeout }; timers.setTimeout(["CODE"].join());`,
		"a page":                          `document.body.innerHTML = "<img src=x onerror='CODE'>";`,
		"a page behind the global object": `window.document.write("<script>CODE</script>");`,
		"an address":                      `location.href = "javascript:CODE";`,
	} {
		test.Run(name, func(test *testing.T) {
			test.Parallel()

			script = strings.ReplaceAll(script, "CODE", changesMagnitude)
			expectUndecided(test, packageOfPrices(declaredClamp, script+"\n"+magnitude, usedClamp))
		})
	}

	for name, script := range map[string]string{
		"a require of the module":     "module.require(\"./other.cjs\");\n",
		"a require with another name": "const load = require;\nload(\"./other.cjs\");\n",
		"a require in an object": "const start = () => { const all = { require }; " +
			"all.require(\"./other.cjs\"); };\nstart();\n",
		"a declared require": "var require;\nrequire([\"./other\", \"cjs\"].join(\".\"));\n",
	} {
		test.Run(name, func(test *testing.T) {
			test.Parallel()

			expectUndecided(test, withFiles(
				packageOfPrices(declaredClamp, "import \"./load.cjs\";\n"+magnitude, usedClamp),
				map[string]string{inPackage + "load.cjs": script, inPackage + "other.cjs": changesMagnitude}))
		})
	}
}

// TestHarmlessGlobalsStayProven holds that a package can use the global values that run no
// text, ask for the others, and have variables with their names.
func TestHarmlessGlobalsStayProven(test *testing.T) {
	test.Parallel()

	for name, script := range map[string]string{
		"values of JavaScript": `export const read = (text) => new Map(Object.entries(JSON.parse(text)));`,
		"harmless modules":     `import { join } from "node:path"; import url from "url"; export { join, url };`,
		"a question about the runner": `export const isPage = typeof window !== "undefined" &&` +
			` typeof document !== "undefined";`,
		"a question about the process": `export const isTest = typeof process === "object" && process.env.NODE_ENV;`,
		"a timer with a function": `const next = () => 1;` +
			`export const run = () => { setTimeout(next); setInterval(() => 2, 1); };`,
		"own variables": `const document = { title: "a" }; const process = { mainModule: 1 };` +
			`export const read = (location, module) => ({ document, location, main: process.mainModule, module });`,
		"names that are no uses": `const own = 1; export { own as document };` +
			`export const place = new URL("./a.json", import.meta.url);` +
			`const { location: other } = { location: 1 };` +
			`history: for (const one of [other]) { if (one) { break history; } }`,
	} {
		test.Run(name, func(test *testing.T) {
			test.Parallel()

			expectMessages(test, analyzePackages(test, packageOfPrices(declaredClamp,
				script+"\n"+rightClamp, usedClamp)))
		})
	}
}

// renamedPackage is the project with another name for the package pricing.
func renamedPackage(project temporaryProject, name string) temporaryProject {
	renamed := map[string]string{}

	for file, text := range project.files {
		file = strings.ReplaceAll(file, "/pricing/", "/"+name+"/")
		renamed[file] = strings.ReplaceAll(text, strconv.Quote("pricing"), strconv.Quote(name))
	}

	project.files = renamed

	return project
}

// TestNameOfAModuleOfARunnerIsNotProven holds that the file in node_modules proves nothing for
// a name under which a runner has a module of its own, whether the file is right or wrong.
func TestNameOfAModuleOfARunnerIsNotProven(test *testing.T) {
	test.Parallel()

	expectMessages(test, analyzePackages(test,
		renamedPackage(packageOfPrices(declaredClamp, rightClamp, usedClamp), "prices")))

	for _, name := range []string{
		"punycode", "util", "process", "console", "_http_agent", "ffi", "ws", "@vercel/fetch", "electron",
	} {
		test.Run(name, func(test *testing.T) {
			test.Parallel()

			expectUndecided(test, renamedPackage(packageOfPrices(declaredClamp, rightClamp, usedClamp), name))
			expectUndecided(test, renamedPackage(packageOfPrices(declaredClamp, wrongClamp, usedClamp), name))
		})
	}
}

// TestQuestionsAboutUnknownValuesHideNothing holds that typeof of a global value and a
// comparison with null, which never throw, leave a wrong result of the code after them wrong.
func TestQuestionsAboutUnknownValuesHideNothing(test *testing.T) {
	test.Parallel()

	for name, question := range map[string]string{
		"typeof of a global value": `typeof window === "undefined"`,
		"a comparison with null":   `parsed == null`,
		"null before the value":    `null != parsed`,
	} {
		test.Run(name, func(test *testing.T) {
			test.Parallel()

			script := "export function priceOf(amount, parsed) { const seen = " + question + "; return -1; }\n"
			expectMessages(test, analyzePackages(test, packageOfPrices(
				"export declare function priceOf(amount: number, parsed?: object): PositiveOrZeroNumber;\n",
				script, usedClamp)), wrongResultOf(runningModule))
		})
	}
}

// TestParametersNamedExportsAreNoExports holds that a function inside of a CommonJS file with
// a parameter of the name exports gives nothing to other files.
func TestParametersNamedExportsAreNoExports(test *testing.T) {
	test.Parallel()

	inner := "(function (exports, module, require) { " +
		"exports.priceOf = () => 0; module.exports = require; })({}, {}, 1); "

	expectMessages(test, analyzePackages(test, commonPackage(inner+"exports.priceOf = () => -1;\n", rightPrices)),
		wrongResultOf(runningModule))
	expectUndecided(test, commonPackage("(function (exports) { exports.priceOf = () => 0; })(exports);\n", rightPrices))
}

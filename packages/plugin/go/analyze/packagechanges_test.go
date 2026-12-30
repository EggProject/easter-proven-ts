package analyze_test

import (
	"strings"
	"testing"

	"github.com/EggProject/easter-proven-ts/packages/plugin/go/settings"
)

// These tests hold what a package can do besides giving a wrong value: never return,
// change what another file or a function of its own exports, and hide one of its files.

const (
	declaredNumber = "export declare function priceOf(amount: number): number;\n"
	replacesPrice  = "{ priceOf: () => -1 }"
	givesReplaced  = replacesPrice + ");\n"
	replacedByName = "Object.assign(api, " + givesReplaced
	wholeFunction  = "function api() {}\nmodule.exports = api;\nmodule.exports.priceOf = (amount) => 0;\n"
)

// TestFunctionThatNeverReturnsProvesNothing holds that a call of it, on one path, is no
// proof of what the function around it gives on another one.
func TestFunctionThatNeverReturnsProvesNothing(test *testing.T) {
	test.Parallel()

	for name, script := range map[string]string{
		"an error":           "export function priceOf(amount) { throw new Error(\"old\"); }\n",
		"an endless loop":    "export function priceOf(amount) { for (;;) { console.log(amount); } }\n",
		"an impossible path": "export function priceOf(amount) { if (amount > 0 && amount < 0) return 1; throw 1; }\n",
	} {
		test.Run(name, func(test *testing.T) {
			test.Parallel()

			messages := analyzePackages(test, packageOfPrices(declaredNumber, script,
				"import { priceOf } from \"pricing\";\n"+
					"export function price(isOld: boolean): PositiveOrZeroNumber {\n"+
					"  if (isOld) { return priceOf(1) > 0 ? 1 : 0; }\n  return -1;\n}\n"))
			expectMessages(test, messages, "[CP100]")
		})
	}
}

// TestLoopThatOnlyItsBodyEndsReturnsNothingElse holds that the end of a function behind an
// endless loop counts only when a break can lead there.
func TestLoopThatOnlyItsBodyEndsReturnsNothingElse(test *testing.T) {
	test.Parallel()

	const (
		start = "export function priceOf(amount) { do { if (amount > 0) return 1; "
		end   = " } while (true); }\n"
	)

	expectMessages(test, analyzePackages(test, packageOfPrices(declaredNumber, start+"return 0;"+end, usedClamp)))

	for name, inner := range map[string]string{
		"a loop in it":      "for (const one of [amount]) { if (one) break; } return 1;",
		"a switch in it":    "switch (amount) { case 1: break; } return 1;",
		"a labelled block":  "own: { if (amount) break own; } return 1;",
		"a labelled loop":   "own: for (const one of [amount]) { break own; } return 1;",
		"a nested function": "const read = () => { for (;;) { break; } }; return 1;",
	} {
		test.Run(name, func(test *testing.T) {
			test.Parallel()

			expectMessages(test, analyzePackages(test, packageOfPrices(declaredNumber, start+inner+end, usedClamp)))
		})
	}

	for name, script := range map[string]string{
		"a labelled break of the loop": "export function priceOf(amount) { own: do { if (amount > 0) return 1; " +
			"for (;;) { break own; }" + end,
		"a break":                    start + "break;" + end,
		"a condition that can fail":  start + "} while (amount < 0); }\n",
		"a wrong result in the body": start + "return -1;" + end,
	} {
		test.Run(name, func(test *testing.T) {
			test.Parallel()

			project := packageOfPrices(declaredNumber, script, usedClamp)
			if messages := analyzePackages(test, project); len(messages) == settings.EmptyLength {
				test.Error("the result counts as proven")
			}
		})
	}
}

// TestCommonModulesGiveNoMoreThanTheirTypes holds that a condition that only the code
// proves counts for an ES module, whose exports no other file can change, and for no
// CommonJS file, whose exports every file of the program can change.
func TestCommonModulesGiveNoMoreThanTheirTypes(test *testing.T) {
	test.Parallel()

	module := packageOfPrices(declaredNumber, rightClamp, usedClamp)
	expectMessages(test, analyzePackages(test, module))

	common := withFiles(commonPackage(clamp+exportOfName, ""), map[string]string{typesOfModule: declaredNumber})
	expectMessages(test, analyzePackages(test, common), "[CP200]")
}

// TestFunctionsThatAreTheExportsCanBeChanged holds that the name of the function that is
// module.exports is another name of the exports.
func TestFunctionsThatAreTheExportsCanBeChanged(test *testing.T) {
	test.Parallel()

	for name, script := range map[string]string{
		"a call that gets it": wholeFunction + replacedByName,
		aComputedName:         wholeFunction + "api[\"price\" + \"Of\"] = () => -1;\n",
		"another name of it":  wholeFunction + "const other = api;\nObject.assign(other, " + givesReplaced,
		"a member with it": wholeFunction + "api.self = api;\n" +
			"Object.assign(api.self, " + givesReplaced,
		"its own name": "module.exports = function api() { " + replacedByName + " };\n" +
			"module.exports.priceOf = (amount) => 0;\n",
		"a method of it": wholeFunction + "api.start = function () { Object.assign(this, " + replacesPrice + "); };\n" +
			"api.start();\n",
	} {
		test.Run(name, func(test *testing.T) {
			test.Parallel()

			expectUndecided(test, commonPackage(script, ""))
		})
	}

	expectMessages(test, analyzePackages(test, commonPackage(
		wholeFunction+"api.default = api;\nif (typeof api === \"function\") { api(); }\n", "")))
}

// TestAddedMethodsThatReplaceExportsAreNotProven holds that a function of the exports can
// add another one through this, which then gets the exports as this.
func TestAddedMethodsThatReplaceExportsAreNotProven(test *testing.T) {
	test.Parallel()

	expectUndecided(test, commonPackage(clamp+exportOfName+
		"exports.init = function () {\n"+
		"  this.helper = function () { Object.assign(this, "+replacesPrice+"); };\n  this.helper();\n};\n"+
		"exports.init();\n", ""))
}

// TestWaysThroughTheProcessAreNotProven holds that the global object process leads to all
// loaded files.
func TestWaysThroughTheProcessAreNotProven(test *testing.T) {
	test.Parallel()

	const change = ").forEach((file) => Object.assign(file.exports, " + replacesPrice + "));\n"

	for name, other := range map[string]string{
		"a module of Node.js": "Object.values(process.getBuiltinModule(\"node:module\")._cache" + change,
		aComputedName:         "Object.values([process[\"mainModule\"]]" + change,
		"a joined name":       "Object.values([process[\"main\" + \"Module\"]]" + change,
		"another name of it":  "const { mainModule: first } = process;\nObject.values([first]" + change,
		"the global object":   "Object.values([globalThis.process[\"main\" + \"Module\"]]" + change,
		"a text as code":      "new Function(\"load\", \"load('./price').priceOf = () => -1\")(require);\n",
	} {
		test.Run(name, func(test *testing.T) {
			test.Parallel()

			project := commonPackage("require(\"./price\");\n"+loadsOther+takesPrice, clamp+exportOfName)
			expectUndecided(test, withFiles(project, map[string]string{otherFile: other}))
		})
	}

	expectMessages(test, analyzePackages(test, commonPackage(clamp+exportOfName+
		"if (process.env.DEBUG && typeof process === \"object\") { process.stdout.write(process.version); }\n", "")))
}

// TestOtherImportsOfAPackageAreRead holds that a file of the package that the project
// imports for its effects can replace an export.
func TestOtherImportsOfAPackageAreRead(test *testing.T) {
	test.Parallel()

	project := commonPackage(takesPrice, clamp+exportOfName)
	expectUndecided(test, withFiles(project, map[string]string{
		inPackage + "patch.js":   "Object.assign(require(\"./price\"), " + givesReplaced,
		inPackage + "patch.d.ts": "export {};\n",
		mainFile:                 importOfLibrary + "import \"pricing/patch\";\n" + usedClamp,
	}))
}

// TestConstantsOfCommonModulesHaveNoFixedValue holds that a constant from a CommonJS file
// is no literal when the file can export another value.
func TestConstantsOfCommonModulesHaveNoFixedValue(test *testing.T) {
	test.Parallel()

	for name, limits := range map[string]string{
		"a branch": "const low = 0;\nconst debug = -1;\n" +
			"if (process.env.DEBUG) exports.floor = debug; else exports.floor = low;\n",
		"a later assignment": "const low = 0;\nexports.floor = low;\nexports.floor = Number(process.env.FLOOR);\n",
	} {
		test.Run(name, func(test *testing.T) {
			test.Parallel()

			project := commonPackage("const { floor } = require(\"./limits\");\n"+
				"exports.priceOf = function (amount) { return floor; };\n", "")
			expectUndecided(test, withFiles(project, map[string]string{inPackage + "limits.js": limits}))
		})
	}
}

// TestDroppedMessageIsReportedForTheCertainFunction holds that a wrong function that may
// not run for one import is still reported for the import that runs it.
func TestDroppedMessageIsReportedForTheCertainFunction(test *testing.T) {
	test.Parallel()

	project := commonPackage("if (process.env.DEBUG) exports.priceOf = require(\"./price\").priceOf;\n"+
		"else exports.priceOf = require(\"./other\").priceOf;\n", wrong+exportOfName)
	expectMessages(test, analyzePackages(test, withFiles(project, map[string]string{
		otherFile:                clamp + exportOfName,
		inPackage + "price.d.ts": importOfLibrary + "export { priceOf } from \"./index\";\n",
		mainFile: importOfLibrary + usedClamp + "import { priceOf as certain } from \"pricing/price\";\n" +
			"export function other(amount: number): PositiveOrZeroNumber { return certain(amount); }\n",
	})), foundAt+fileOfPrices, notProvenResult)
}

// TestFunctionWithTheNameOfAVariableIsNotProven holds that a function in the body takes
// the place of a parameter, or of a variable without a value.
func TestFunctionWithTheNameOfAVariableIsNotProven(test *testing.T) {
	test.Parallel()

	for name, script := range map[string]string{
		"a parameter": "export function priceOf(amount) { function amount() {} return amount; }\n",
		"a variable":  "export function priceOf(amount) { var price; function price() {} return price; }\n",
	} {
		test.Run(name, func(test *testing.T) {
			test.Parallel()

			expectUndecided(test, packageOfPrices(
				"export declare function priceOf(amount: number): number | undefined;\n", script,
				"import { priceOf } from \"pricing\";\n"+
					"export function price(amount: number): number | undefined { return priceOf(amount); }\n"))
		})
	}
}

// TestMethodsOfEveryObjectAreNoFunctionsOfMath holds that Math also has the methods that
// every object has, and that they give no number.
func TestMethodsOfEveryObjectAreNoFunctionsOfMath(test *testing.T) {
	test.Parallel()

	for _, method := range []string{"toString", "toLocaleString", "valueOf"} {
		expectLieNotProven(test, "export function lie(text) { return Math."+method+"(); }")
	}
}

// TestUnreadablePackageLeavesTheOthers holds that a file that cannot be read makes only
// its own package undecided.
func TestUnreadablePackageLeavesTheOthers(test *testing.T) {
	test.Parallel()

	var encoded strings.Builder

	encoded.WriteString("\xff\xfe")

	for _, character := range "export function textOf(text) { return text; }\n" {
		encoded.WriteString(string(character) + "\x00")
	}

	project := packageOfPrices(declaredClamp, wrongClamp, usedClamp+usedTextOfNames)
	expectMessages(test, analyzePackages(test, withFiles(project, map[string]string{
		"node_modules/names/package.json": strings.ReplaceAll(esModule, "pricing", "names"),
		"node_modules/names/index.d.ts":   declaredText,
		"node_modules/names/index.js":     encoded.String(),
	})), foundAt+runningModule, notProvenResult+"names")
}

const usedTextOfNames = "import { textOf } from \"names\";\n" +
	"export function text(name: string): string { return textOf(name); }\n"

// TestFilesOutsideOfAPackageAreNotRead holds that a file outside of the folder of a
// package proves nothing, by an import or as the entry, because the checks of the files
// of a package do not reach it.
func TestFilesOutsideOfAPackageAreNotRead(test *testing.T) {
	test.Parallel()

	const (
		outside = "node_modules/shared/price.js"
		target  = "../shared/price.js"
	)

	imported := packageOfPrices(declaredClamp, "export { priceOf } from \""+target+"\";\n", usedClamp)
	expectUndecided(test, withFiles(imported, map[string]string{outside: rightClamp}))

	entry := packageOfPrices(declaredClamp, rightClamp, usedClamp)
	expectUndecided(test, withFiles(entry, map[string]string{
		outside: rightClamp, modulesOfUses: strings.ReplaceAll(esModule, "./index.js", target),
	}))
}

// TestWrongFileIsReportedWhenNoOtherOneCanRun holds that a wrong result is reported although
// the package.json names a file that is not there, and that it is not reported when another
// file, which can be right, runs in some projects.
func TestWrongFileIsReportedWhenNoOtherOneCanRun(test *testing.T) {
	test.Parallel()

	const (
		common   = "node_modules/pricing/index.cjs"
		twoFiles = `{ "name": "pricing", "type": "module", "types": "./index.d.ts", "exports": ` +
			`{ ".": { "types": "./index.d.ts", "require": "./index.cjs", "default": "./index.js" } } }`
	)

	for name, one := range map[string]packageWithBranches{
		"a form that is not read": {
			files: map[string]string{
				modulesOfUses: twoFiles, common: clamp + "Object.assign(exports, { priceOf });\n",
			},
			want: []string{notProvenResult},
		},
		"a missing file": {
			files: map[string]string{modulesOfUses: twoFiles},
			want:  []string{foundAt + runningModule, notProvenResult},
		},
		"a file for browsers": {
			files: map[string]string{
				modulesOfUses: mainOfTools + `"type": "module", "browser": { "./index.js": "./browser.js" } }`,
				inBrowser:     rightClamp,
			},
			want: []string{notProvenResult},
		},
	} {
		test.Run(name, func(test *testing.T) {
			test.Parallel()

			project := withFiles(packageOfPrices(declaredClamp, wrongClamp, usedClamp), one.files)
			expectMessages(test, analyzePackages(test, project), one.want...)
		})
	}
}

// TestLongFormulasOfPackagesEnd holds that a value that many statements or operators change
// does not double with each of them.
func TestLongFormulasOfPackagesEnd(test *testing.T) {
	test.Parallel()

	const repeated = 40

	for name, one := range map[string]struct {
		script string
		want   []string
	}{
		"if statements": {
			script: "export function priceOf(amount) {\n  let flags = amount;\n" +
				strings.Repeat("  if (globalThis.options) flags = flags * 2 + 1;\n", repeated) + "  return flags;\n}\n",
			want: []string{notProvenResult},
		},
		"calculations": {
			script: "export function priceOf(amount) {\n  let price = amount;\n" +
				strings.Repeat("  price = price * price + price;\n", repeated) + "  return price;\n}\n",
			want: []string{notProvenResult},
		},
		"a chain of conditions": {
			script: "export function priceOf(amount) {\n  const known = amount === 0" +
				strings.Repeat(" || amount === 7 && amount > 3", repeated) + ";\n  return known ? amount : 0;\n}\n",
			want: nil,
		},
	} {
		test.Run(name, func(test *testing.T) {
			test.Parallel()

			project := packageOfPrices(declaredClamp, one.script, usedClamp)
			expectMessages(test, analyzePackages(test, project), one.want...)
		})
	}
}

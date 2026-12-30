package analyze_test

import (
	"errors"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"testing"

	"github.com/EggProject/easter-proven-ts/packages/plugin/go/settings"
	"github.com/EggProject/easter-proven-ts/packages/plugin/go/smt"
)

// These tests hold that the number, text or boolean that a function of an
// installed package gives is compared with the JavaScript of the package that
// runs, and that nothing but this code counts: no type in a comment, and no
// branch of "exports" that nobody read. Git ignores node_modules, so every
// package is written into a temporary project.

const (
	runningModule   = "node_modules/pricing/index.js"
	typesOfModule   = "node_modules/pricing/index.d.ts"
	modulesOfUses   = "node_modules/pricing/package.json"
	importOfLibrary = "import type { PositiveOrZeroNumber, PositiveNumber } from \"@easter-proven-ts/types\";\n"
	esModule        = `{ "name": "pricing", "type": "module", "main": "./index.js", "types": "./index.d.ts" }`
	// notProvenResult starts the note about a result that stays trusted.
	notProvenResult = "not proven: "
)

// usedLength states the condition of a length that the types of lengthOf do not state.
const usedLength = "import { lengthOf } from \"pricing\";\n" +
	"export function length(text: string): PositiveOrZeroNumber { return lengthOf(text); }\n"

// packageOfPrices is a project with the package pricing: its types, its
// JavaScript and the code that uses it.
func packageOfPrices(types, script, main string) temporaryProject {
	return temporaryProject{
		files: map[string]string{
			modulesOfUses: esModule, typesOfModule: importOfLibrary + types, runningModule: script,
			mainFile: importOfLibrary + main,
		},
		links: nil, options: nil, roots: nil, exclude: nil,
	}
}

// analyzePackages is analyzeProject with a note for each function of a package whose
// code does not prove its result, in front of the messages.
func analyzePackages(test *testing.T, project temporaryProject) []string {
	test.Helper()

	messages, result := runProject(test, project)

	notes := make([]string, settings.EmptyLength, len(result.UnprovenPackages)+len(messages))
	for _, reason := range result.UnprovenPackages {
		notes = append(notes, notProvenResult+reason)
	}

	return append(notes, messages...)
}

// withFiles is the project with more files, or others in the place of its own.
func withFiles(project temporaryProject, files map[string]string) temporaryProject {
	all := maps.Clone(project.files)
	maps.Copy(all, files)
	project.files = all

	return project
}

// provenPackage is a package with a function, the code that calls it, and what the
// build says about it.
type provenPackage struct {
	types, script, main string
	want                []string
}

// The declarations and the uses of the packages of provenPackages.
const (
	declaredClamp = "export declare function priceOf(amount: number): PositiveOrZeroNumber;\n"
	usedClamp     = "import { priceOf } from \"pricing\";\n" +
		"export function price(amount: number): PositiveOrZeroNumber { return priceOf(amount); }\n"
	declaredText = "export declare function textOf(text: string): string;\n"
	usedText     = "import { textOf } from \"pricing\";\n" +
		"export function text(name: string): string { return textOf(name); }\n"
	atThree = foundAt + runningModule + ":3"
	// foundAt stands before the place of a disproof.
	foundAt     = "at:              "
	inFirstLine = ":1"
)

// indexScript is the file that a package in the tests runs, in its folder.
const indexScript = "/index.js"

// wrongResultOf is a part of the CP100 for a function in the first line of a file.
func wrongResultOf(file string) string { return foundAt + file + inFirstLine }

// provenPackages are packages whose functions give what their types say, and some
// whose functions do not.
func provenPackages() map[string]provenPackage {
	return map[string]provenPackage{
		"a guard": {
			types: declaredClamp, main: usedClamp, want: nil,
			script: "export function priceOf(amount) {\n" +
				"  if (Number.isFinite(amount) && amount > 0) return amount;\n  return 0;\n}\n",
		},
		"a constant that holds an arrow function": {
			types: declaredClamp, main: usedClamp, want: nil,
			script: "const lowest = 0;\nconst priceOf = (amount) =>\n" +
				"  Number.isFinite(amount) && amount > lowest ? amount : lowest;\nexport { priceOf };\n",
		},
		"another file of the package": {
			types: declaredClamp, main: usedClamp, want: nil,
			script: "export { priceOf } from \"./price.js\";\n",
		},
		"a wrong sign": {
			types: declaredClamp, main: usedClamp, want: []string{atThree},
			script: "export function priceOf(amount) {\n  if (amount > 0) {\n    return -1;\n  }\n  return 0;\n}\n",
		},
		"another type than the declared one": {
			types: declaredText, main: usedText, want: []string{atThree},
			script: "export function textOf(text) {\n\n  return text.length;\n}\n",
		},
		"null in a sum": {
			types: declaredText, main: usedText, want: []string{atThree},
			script: "export function textOf(text) {\n  if (text) return text;\n  return null;\n}\n",
		},
		"an end without a return": {
			types: declaredText, main: usedText, want: []string{wrongResultOf(runningModule)},
			script: "export function textOf(text) {\n  if (text) return text;\n}\n",
		},
		"a text as a number": {
			types: "export declare function priceOf(text: string): PositiveOrZeroNumber;\n",
			main: "import { priceOf } from \"pricing\";\n" +
				"export function price(text: string): PositiveOrZeroNumber { return priceOf(text); }\n",
			want: []string{atThree}, script: "\nexport function priceOf(text) {\n  return Number(text);\n}\n",
		},
		"a condition that no type states": {
			types: "export declare function lengthOf(text: string): number;\n",
			main:  usedLength,
			want:  nil, script: "export function lengthOf(text) { return text.length; }\n",
		},
		"a value that nobody read": {
			types: declaredClamp, main: usedClamp, want: []string{notProvenResult},
			script: "const prices = new Map();\nexport function priceOf(amount) { return prices.get(amount); }\n",
		},
	}
}

func TestResultsOfPackagesAreProvenFromTheirCode(test *testing.T) {
	test.Parallel()

	for name, one := range provenPackages() {
		test.Run(name, func(test *testing.T) {
			test.Parallel()

			project := withFiles(packageOfPrices(one.types, one.script, one.main), map[string]string{
				"node_modules/pricing/price.js": "export function priceOf(amount) {\n" +
					"  return Number.isFinite(amount) && amount > 0 ? amount : 0;\n}\n",
			})
			expectMessages(test, analyzePackages(test, project), one.want...)
		})
	}
}

// TestLyingTypesOfPackagesAreNotProven holds the ways in which the types that
// TypeScript infers from JavaScript are wrong. Each function gives the text it
// gets, or undefined, where its types say number.
func TestLyingTypesOfPackagesAreNotProven(test *testing.T) {
	test.Parallel()

	for name, script := range map[string]string{
		"a default value": "function inner(size = 5) { return size; }\n" +
			"export function lie(text) { return inner(text); }",
		"an assignment": "export function lie(text) { let size = 0; size = JSON.parse(text); return size; }",
		"a list of sizes": "export function lie(text) { const sizes = [1]; const other = /** @type {any} */ (sizes);" +
			" other.push(text); return sizes[1] ?? 0; }",
		"boxed field": "export function lie(text) { const box = { size: 1 }; change(box, text); return box.size; }\n" +
			"function change(box, text) { box.size = text; }",
		"a variable of the module": "let counter = 0;\nexport function lie(text) { set(text); return counter; }\n" +
			"function set(text) { counter = text; }",
		"a type in a comment": "export function lie(/** @type {number} */ text) { return text; }",
		"a cast in a comment": "export function lie(text) {" +
			" return /** @type {number} */ (/** @type {any} */ (text)); }",
		aClass: "export function lie(text) { return new Box(text).size; }\n" +
			"class Box { size = 1; constructor(text) { fill(this, text); } }\n" +
			"function fill(box, text) { box.size = text; }",
		"a sum": "export function lie(text) { return text + 1; }",
		"a loop": "export function lie(text) { let result = 0; for (const letter of text) { result = letter; }" +
			" return result; }",
		"arguments":                        "export function lie(text) { const [size = 1] = arguments; return size; }",
		"the arguments behind a parameter": "export function lie(text, size = 1) { arguments[1] = text; return size; }",
		"a global value":                   "export function lie(text) { return globalThis.lyingSize; }",
		"a nested function": "export function lie(text) { let size = 0; const set = () => { size = text; };" +
			" set(); return size; }",
		"a label": "export function lie(text) { let size = 0; outer: { size = text; if (text) break outer;" +
			" size = 1; } return size; }",
		"a switch": "export function lie(text) { let size = 0; switch (text) { case \"a\": size = text; default: }" +
			" return size; }",
		"a catch clause": "export function lie(text) { let size = 0; try { size = text; JSON.parse(text); size = 1; }" +
			" catch { return size; } return size; }",
		"a pattern of a list": "export function lie(text) { let size = 0; [size] = [text]; return size; }",
		"a second declaration": "export function lie(text) { var size = 0; for (const one of [1])" +
			" { var size = text; } return size; }",
		"an async function":      "export async function lie(text) { return 1; }",
		"a generator":            "export function* lie(text) { return 1; }",
		"another function later": "export let lie = (text) => 1;\nlie = (text) => text;",
		evaluated:                "export let lie = (text) => 1;\neval(\"lie = (text) => text\");",
		"a finally clause":       "export function lie(text) { try { return 1; } finally { return text; } }",
		"a logical assignment":   "export function lie(text) { let size = 0; size ||= text; return size; }",
		"a comma":                "export function lie(text) { return (1, text); }",
		"a condition":            "export function lie(text) { return text.length > 3 ? 1 : text; }",
	} {
		test.Run(name, func(test *testing.T) {
			test.Parallel()

			expectLieNotProven(test, script)
		})
	}
}

// expectLieNotProven analyses a package with the function lie, which its types say gives a
// number.
func expectLieNotProven(test *testing.T, script string) {
	test.Helper()

	messages := analyzePackages(test, packageOfPrices(
		"export declare function lie(text: string): number;\n", script+"\n",
		"import { lie } from \"pricing\";\nexport function size(text: string): number { return lie(text); }\n"))
	if len(messages) != singleMessage ||
		!strings.HasPrefix(messages[settings.FirstElement], notProvenResult) &&
			!strings.HasPrefix(messages[settings.FirstElement], "[CP100]") {
		test.Errorf("the function counts as proven:\n%s", strings.Join(messages, "\n"))
	}
}

// TestAssignmentsInAClassAreNotProven holds that the code of a class body can change a
// variable of the function around it.
func TestAssignmentsInAClassAreNotProven(test *testing.T) {
	test.Parallel()

	for name, script := range map[string]string{
		"a field of a class": "export function lie(text) { let size = 0; class Box { field = (size = text); }" +
			" size = 0; new Box(); return size; }",
		"a computed name in a class": "export function lie(text) { let size = 0; class Box { [size = text] = 1; }" +
			" return size; }",
		"a static field of a class": "export function lie(text) { let size = 0;" +
			" class Box { static field = (size = text); } return size; }",
		"a static block of a class": "export function lie(text) { let size = 0;" +
			" class Box { static { size = text; } } return size; }",
	} {
		test.Run(name, func(test *testing.T) {
			test.Parallel()

			expectLieNotProven(test, script)
		})
	}
}

// The names of cases of several tables.
const (
	aClass        = "a class"
	aComputedName = "a computed name"
	evaluated     = "eval"
)

// singleMessage is the number of messages about one function.
const singleMessage = 1

// The JavaScript of the package pricing in packagesWithBranches.
const (
	rightClamp   = "export function priceOf(amount) { return Number.isFinite(amount) && amount > 0 ? amount : 0; }\n"
	wrongClamp   = "export function priceOf(amount) { return -1; }\n"
	unknownClamp = "export function priceOf(amount) { return window.price; }\n"
)

// packageWithBranches holds files of a package that runs one of several, and what the
// build says about it.
type packageWithBranches struct {
	files map[string]string
	want  []string
}

const (
	// branchesForBrowsers is a package.json with a file for browsers beside another one.
	branchesForBrowsers = `{ "name": "pricing", "type": "module", "exports": { ".": { ` +
		`"types": "./index.d.ts", "browser": "./browser.js", "default": "./index.js" } } }`
	// inBrowsers is that file.
	inBrowsers = "node_modules/pricing/browser.js"
)

// packagesWithWrongBranches has a wrong function in some of the files or in all.
func packagesWithWrongBranches() map[string]packageWithBranches {
	return map[string]packageWithBranches{
		// A project that runs only on Node.js never takes the file for browsers.
		"one wrong": {
			files: map[string]string{
				modulesOfUses: branchesForBrowsers, inBrowsers: wrongClamp,
			},
			want: []string{notProvenResult},
		},
		"one that returns nothing for browsers": {
			files: map[string]string{
				modulesOfUses: branchesForBrowsers, inBrowsers: "export function priceOf() { return null; }\n",
			},
			want: []string{notProvenResult},
		},
		"both wrong": {
			files: map[string]string{
				modulesOfUses: branchesForBrowsers, inBrowsers: wrongClamp, runningModule: wrongClamp,
			},
			want: []string{wrongResultOf(inBrowsers), wrongResultOf(runningModule)},
		},
		"both with the same wrong function": {
			files: map[string]string{
				modulesOfUses: branchesForBrowsers, inBrowsers: reExport, runningModule: reExport,
				fileOfPrices: wrongClamp,
			},
			want: []string{wrongResultOf(fileOfPrices)},
		},
	}
}

func packagesWithBranches() map[string]packageWithBranches {
	return map[string]packageWithBranches{
		"both right": {
			files: map[string]string{modulesOfUses: branchesForBrowsers, inBrowsers: rightClamp}, want: nil,
		},
		"one missing": {
			files: map[string]string{modulesOfUses: branchesForBrowsers}, want: []string{notProvenResult},
		},
		"one that nobody can decide": {
			files: map[string]string{
				modulesOfUses: branchesForBrowsers, inBrowsers: unknownClamp,
			},
			want: []string{inBrowsers + inFirstLine},
		},
		"one that nobody can decide and a wrong one": {
			files: map[string]string{
				modulesOfUses: branchesForBrowsers, inBrowsers: unknownClamp,
				runningModule: wrongClamp,
			},
			// The undecided file can run code that no file shows, so it hides the wrong one.
			want: []string{notProvenResult},
		},
		"a field for bundlers": {
			files: map[string]string{
				modulesOfUses: `{ "name": "pricing", "main": "./index.js", "module": "./browser.js",` +
					` "types": "./index.d.ts" }`,
				inBrowsers: wrongClamp,
			},
			want: []string{notProvenResult},
		},
		// No tool runs these files unless the project names the field or the condition.
		"a field of its own": {
			files: map[string]string{
				modulesOfUses: `{ "name": "pricing", "main": "./index.js", "legacy": "./browser.js",` +
					` "types": "./index.d.ts" }`,
				inBrowsers: wrongClamp,
			},
			want: []string{notProvenResult},
		},
		"a condition of its own": {
			files: map[string]string{
				modulesOfUses: strings.ReplaceAll(branchesForBrowsers, `"browser"`, `"legacy"`), inBrowsers: wrongClamp,
			},
			want: []string{notProvenResult},
		},
		"other files for browsers": {
			files: map[string]string{
				modulesOfUses: `{ "name": "pricing", "main": "./index.js", ` +
					`"browser": { "./index.js": "./browser.js" }, "types": "./index.d.ts" }`,
				inBrowsers: rightClamp,
			},
			want: []string{notProvenResult},
		},
	}
}

// TestEveryBranchOfAPackageIsProven holds that a result is proven only when
// every file that "exports" can give proves it.
func TestEveryBranchOfAPackageIsProven(test *testing.T) {
	test.Parallel()

	packages := packagesWithBranches()
	maps.Copy(packages, packagesWithWrongBranches())

	for name, one := range packages {
		test.Run(name, func(test *testing.T) {
			test.Parallel()

			project := withFiles(packageOfPrices(declaredClamp, rightClamp, usedClamp), one.files)
			expectMessages(test, analyzePackages(test, project), one.want...)
		})
	}
}

// TestWrongFileBesideAnUndecidedOneIsNoViolation holds that a wrong file is not reported beside
// one whose result nobody can decide, because a project can run only that one.
func TestWrongFileBesideAnUndecidedOneIsNoViolation(test *testing.T) {
	test.Parallel()

	one := packagesWithWrongBranches()["one wrong"]
	one.files[runningModule] = "export function priceOf(amount) { return JSON.parse(String(amount)); }\n"

	expectMessages(test, analyzePackages(test, withFiles(packageOfPrices(declaredClamp, "", usedClamp), one.files)),
		notProvenResult)
}

// TestCodeOfAnExcludedPackageIsNotRead holds that "exclude" keeps the plugin out
// of the JavaScript of a package.
func TestCodeOfAnExcludedPackageIsNotRead(test *testing.T) {
	test.Parallel()

	project := packageOfPrices("export declare function priceOf(amount: number): number;\n",
		"export function priceOf(amount) { return \"\"; }\n",
		"import { priceOf } from \"pricing\";\n"+
			"export function price(amount: number): number { return priceOf(amount); }\n")
	project.exclude = []string{"pricing"}

	expectMessages(test, analyzePackages(test, project))
}

// TestCodeOfAPackageBehindALinkIsRead holds that the JavaScript of a package in the
// store of a package manager is read, which only a link in node_modules names.
func TestCodeOfAPackageBehindALinkIsRead(test *testing.T) {
	test.Parallel()

	const stored = "node_modules/.pnpm/pricing@1.0.0/node_modules/pricing"

	project := packageOfPrices("", "", usedClamp)
	project.files = map[string]string{
		stored + "/package.json": esModule, stored + "/index.d.ts": importOfLibrary + declaredClamp,
		stored + indexScript: wrongClamp, mainFile: project.files[mainFile],
	}
	project.links = map[string]string{"node_modules/pricing": stored}

	withAndWithoutLinkNames(test, project, "[CP100]")
}

// TestCodeOfAPackageNeverRuns holds that the plugin reads the JavaScript of a package
// and does not run it.
func TestCodeOfAPackageNeverRuns(test *testing.T) {
	test.Parallel()

	written := filepath.Join(test.TempDir(), "written")
	project := packageOfPrices(declaredClamp,
		"import { writeFileSync } from \"node:fs\";\nwriteFileSync("+strconv.Quote(written)+", \"\");\n"+
			"export function priceOf(amount) { return 0; }\n", usedClamp)

	expectMessages(test, analyzePackages(test, project))

	_, missingError := os.Stat(written)
	if !errors.Is(missingError, os.ErrNotExist) {
		test.Errorf("the code of the package ran: %v", missingError)
	}
}

// TestChangedCodeOfAPackageHasAnotherDigest holds that a bundler that keeps results
// runs the plugin again when only the JavaScript of a package changes.
func TestChangedCodeOfAPackageHasAnotherDigest(test *testing.T) {
	test.Parallel()

	digestOf := func(script string) string {
		_, result := runProject(test, packageOfPrices(declaredClamp, script, usedClamp))

		for name, digest := range result.PackageFiles {
			if strings.HasSuffix(name, runningModule) {
				return digest
			}
		}

		return ""
	}

	first := digestOf("export function priceOf(amount) { return 0; }\n")
	second := digestOf("export function priceOf(amount) { return 1; }\n")

	if first == "" || second == "" || first == second {
		test.Errorf("the digests are %q and %q", first, second)
	}
}

// TestLengthsOfTextsThatCanBeMissing holds that a text is known after a test for undefined, and
// that a value which can never be taken does not count.
func TestLengthsOfTextsThatCanBeMissing(test *testing.T) {
	test.Parallel()

	const (
		always         = "export declare function lengthOf(text: string): number;\n"
		seldom         = "export declare function lengthOf(text?: string): number;\n"
		unprovenReturn = "Contract not proven for return value"
		// Nobody reads what the map gives.
		either = "return (text ?? new Map().get(0)).length;"
	)

	for name, one := range map[string]struct {
		types, body string
		want        []string
	}{
		"after a test": {types: seldom, body: "if (!text) return 0; return text.length;", want: nil},
		"a smaller number": {
			types: seldom, body: "if (!text) return 0; return text.length - 9;", want: []string{unprovenReturn},
		},
		"a text always there": {types: always, body: either, want: nil},
		"a text that can be absent": {
			types: seldom, body: either, want: []string{notProvenResult, unprovenReturn},
		},
	} {
		test.Run(name, func(test *testing.T) {
			test.Parallel()

			project := packageOfPrices(one.types, "export function lengthOf(text) { "+one.body+" }\n", usedLength)
			expectMessages(test, analyzePackages(test, project), one.want...)
		})
	}
}

// TestFailedSolverIsReportedForPackages holds that a wrong package does not pass because the
// solver gave no answer.
func TestFailedSolverIsReportedForPackages(test *testing.T) {
	test.Parallel()

	for name, project := range map[string]temporaryProject{
		"a declared condition": packageOfPrices(
			declaredClamp, "export function priceOf(amount) { return Number(amount); }\n", usedClamp),
		"a condition that the type does not state": packageOfPrices(
			"export declare function sizeOf(text: string): number;\n",
			"export function sizeOf(text) { return text.length; }\n",
			`import { sizeOf } from "pricing";
			export function size(text: string): PositiveOrZeroNumber { return sizeOf(text); }`),
	} {
		test.Run(name, func(test *testing.T) {
			test.Parallel()

			solver := &smt.Solver{Path: filepath.Join(test.TempDir(), "missing"), Rlimit: settings.ResourceLimit}
			messages, _ := runWithSolver(test, writeProject(test, project), nil, solver)

			if !slices.ContainsFunc(messages, isFailureInPackage) {
				test.Errorf("want the failure of the solver in %s, got %q", runningModule, messages)
			}
		})
	}
}

func isFailureInPackage(message string) bool {
	return strings.Contains(message, runningModule+inFirstLine) && strings.Contains(message, "the solver failed")
}

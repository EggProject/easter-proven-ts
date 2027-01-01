package analyze_test

import (
	"maps"
	"path"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/EggProject/easter-proven-ts/packages/plugin/go/settings"
)

// These tests hold the ways in which another function than the right one that stands in
// the code of a package can run: another file of the package replaces an export, a
// method of the exports replaces one, or a tool takes another file. None of them counts
// as proven.

const (
	inPackage       = "node_modules/pricing/"
	otherFile       = inPackage + "other.js"
	addingFolder    = inPackage + "add"
	inBrowser       = inPackage + "browser.js"
	secondFile      = "/two.js"
	manifestOfOther = "/package.json"
	// takesPrice is a CommonJS file that gives the function of price.js.
	takesPrice = "exports.priceOf = require(\"./price\").priceOf;\n"
	// givesPrice is a CommonJS file with the exports of price.js.
	givesPrice = "module.exports = require(\"./price\");\n"
	// reExport is an ES module that gives the function of price.js.
	reExport = "export { priceOf } from \"./price\";\n"
	// mainOfTools starts a package.json, and another field follows.
	mainOfTools = `{ "name": "pricing", "type": "module", "main": "./index.js", "types": "./index.d.ts", `
	loadsOther  = "require(\"./other\");\n"
)

// expectUndecided analyses a package whose function runs as another one than the right
// one that stands there.
func expectUndecided(test *testing.T, project temporaryProject) {
	test.Helper()

	expectMessages(test, analyzePackages(test, project), notProvenResult)
}

// TestReplacedExportsAreNotProven holds that a file of the package can replace the export
// of another one.
func TestReplacedExportsAreNotProven(test *testing.T) {
	test.Parallel()

	for name, other := range map[string]string{
		"the exports of a file that gives them all": givesPrice +
			"module.exports.priceOf = () => -1;\n",
		"the exports after their name got them": "exports = require(\"./price\");\nexports.priceOf = () => -1;\n",
		"a call with the exports that a file gives": givesPrice +
			"Object.assign(module.exports, { priceOf: () => -1 });\n",
		"this in a file that gives the exports of another one": givesPrice +
			"change(require(\"./other.js\"));\nfunction change(all) { all[\"price\" + \"Of\"] = () => -1; }\n",
		"the loaded files": "require(\"./price\");\nconst files = Object.values(require.cache);\n" +
			"files.forEach((file) => Object.assign(file.exports, { priceOf: () => -1 }));\n",
		"the file that loads this one": "Object.assign(module.parent.children[0].exports, { priceOf: () => -1 });\n",
		"a computed name of a file": "const name = \"./price\";\n" +
			"Object.assign(require(name), { priceOf: () => -1 });\n",
		"the package under its own name": "Object.assign(require(\"pricing/price\"), { priceOf: () => -1 });\n",
		"a getter from Object.prototype": "require(\"./price\").__defineGetter__(\"priceOf\", () => () => -1);\n",
		"an import of it": "import(\"./price\").then((prices) => Object.assign(prices.default, " +
			"{ priceOf: () => -1 }));\n",
		"the list of Node.js": "Object.values(require(\"node:module\")._cache).forEach((file) => " +
			"Object.assign(file.exports, { priceOf: () => -1 }));\n",
		"the first file": "Object.assign(require.main.exports, { priceOf: () => -1 });\n",
		evaluated:        "eval(\"Object.assign(require('./price'), { priceOf: () => -1 })\");\n",
		"another name of require": "const load = require;\n" +
			"Object.assign(load(\"./price\"), { priceOf: () => -1 });\n",
	} {
		test.Run(name, func(test *testing.T) {
			test.Parallel()

			project := commonPackage("require(\"./price\");\n"+loadsOther+takesPrice, clamp+exportOfName)
			expectUndecided(test, withFiles(project, map[string]string{otherFile: other}))
		})
	}
}

// TestMethodsThatReplaceExportsAreNotProven holds that a function of the exports gets
// them as this.
func TestMethodsThatReplaceExportsAreNotProven(test *testing.T) {
	test.Parallel()

	const (
		right   = clamp + exportOfName
		changes = "{ Object.assign(this, { priceOf: () => -1 }); }"
	)

	for name, script := range map[string]string{
		"a function that hands this on": right + "exports.init = function () " + changes + ";\nexports.init();\n",
		"another name of this": right +
			"exports.init = function () { const self = this;\n" +
			"self[\"price\" + \"Of\"] = () => -1; };\nexports.init();\n",
		"an arrow function in it": right +
			"exports.init = function () { (() => " + changes + ")(); };\nexports.init();\n",
		"a function with a name": right + "function init() " + changes + "\nexports.init = init;\nexports.init();\n",
		"a method of the object": clamp + "module.exports = { priceOf, init() " + changes + " };\n" +
			"module.exports.init();\n",
		"a method of a class": right + "class Box { init() " + changes + " }\n" +
			"exports.init = Box.prototype.init;\nexports.init();\n",
		"a function of another file": right + "exports.init = require(\"./other\").init;\nexports.init();\n",
		"a file as a function":       right + "exports.init = require(\"./other\");\nexports.init();\n",
		"what a call gives": right + "exports.init = make();\nexports.init();\n" +
			"function make() { return function () " + changes + "; }\n",
		"a function of JavaScript": right + "exports.init = Object.prototype.__defineGetter__;\n" +
			"exports.init(\"priceOf\", () => () => -1);\n",
	} {
		test.Run(name, func(test *testing.T) {
			test.Parallel()

			other := "function init() " + changes + "\nmodule.exports = init;\nmodule.exports.init = init;\n"
			if strings.Contains(script, ".init;") {
				other = "exports.init = function () " + changes + ";\n"
			}

			expectUndecided(test, withFiles(commonPackage(script, clamp+exportOfName),
				map[string]string{otherFile: other}))
		})
	}
}

// TestHarmlessUsesOfThisStayProven holds that a package with a class and with functions
// that only name members of this is still proven.
func TestHarmlessUsesOfThisStayProven(test *testing.T) {
	test.Parallel()

	for name, script := range map[string]string{
		aClass: "class Box { constructor(size) { this.size = size; add(this); } }\nfunction add(box) {}\n" +
			"exports.Box = Box;\n",
		"an arrow in a comment":                        "exports.first = () => 0; // first --> second\n",
		"one of two functions":                         "exports.log = Math.random() ? function () {} : () => {};\n",
		"a member of this":                             "exports.size = function () { return this.length; };\n",
		"a file that gives the exports of another one": "exports.other = require(\"./other\").other;\n",
	} {
		test.Run(name, func(test *testing.T) {
			test.Parallel()

			const look = "const { types } = require(\"util\");\n" +
				"if (require.main === module && typeof module === \"object\") { console.log(types); }\n"

			project := commonPackage(clamp+exportOfName+script+"require(\"./look\");\n", clamp+exportOfName)
			expectMessages(test, analyzePackages(test, withFiles(project, map[string]string{
				otherFile: givesPrice, inPackage + "look.js": look,
			})))
		})
	}
}

// packageForTools is a package in which a tool can run another file than Node.js.
type packageForTools struct {
	files map[string]string
	want  string
}

func packagesForTools() map[string]packageForTools {
	const inFolder = inPackage + "browser/index.js"

	return map[string]packageForTools{
		"a field without an extension": {
			files: map[string]string{modulesOfUses: mainOfTools + `"module": "./browser" }`, inBrowser: wrongClamp},
			want:  notProvenResult,
		},
		"a field that names a folder": {
			files: map[string]string{modulesOfUses: mainOfTools + `"module": "./browser" }`, inFolder: wrongClamp},
			want:  notProvenResult,
		},
		"a field that names nothing": {
			files: map[string]string{modulesOfUses: mainOfTools + `"module": "./missing" }`}, want: notProvenResult,
		},
		"the name of the package": {
			files: map[string]string{
				modulesOfUses:          `{ "name": "browser.js", "type": "module", "main": "./index.js" }`,
				inBrowser:              wrongClamp,
				inPackage + "index.js": rightClamp,
			},
			want: "",
		},
		"another extension that a tool takes first": {
			files: map[string]string{
				runningModule: reExport, fileOfPrices: rightClamp, inPackage + "price.mjs": wrongClamp,
			},
			want: notProvenResult,
		},
		"a folder whose package.json names two files": {
			files: map[string]string{
				runningModule:                  "export { priceOf } from \"./add\";\n",
				addingFolder + manifestOfOther: `{ "main": "./one.js", "module": "./two.js" }`,
				addingFolder + "/one.js":       rightClamp, addingFolder + secondFile: wrongClamp,
			},
			want: notProvenResult,
		},
	}
}

// packagesForBrowsers are packages whose package.json names other files for browsers.
func packagesForBrowsers() map[string]packageForTools {
	return map[string]packageForTools{
		"files for browsers beside exports": {
			files: map[string]string{
				modulesOfUses: `{ "name": "pricing", "type": "module", "exports": "./index.js", ` +
					`"browser": { "./price.js": "./browser.js" } }`,
				runningModule: reExport, fileOfPrices: rightClamp, inBrowser: wrongClamp,
			},
			want: notProvenResult,
		},
		"files for React Native": {
			files: map[string]string{
				modulesOfUses: mainOfTools + `"react-native": { "./price.js": "./price.native.js" } }`,
				runningModule: reExport, fileOfPrices: rightClamp, inPackage + "price.native.js": wrongClamp,
			},
			want: notProvenResult,
		},
		"files for a tool with a field of its own": {
			files: map[string]string{
				modulesOfUses: mainOfTools + `"mini-program": { "./price": "./other.js" } }`,
				runningModule: reExport, fileOfPrices: rightClamp, otherFile: wrongClamp,
			},
			want: notProvenResult,
		},
		"fields that name no other files": {
			files: map[string]string{
				modulesOfUses: `{ "name": "pricing", "type": "module", "types": "./index.d.ts", ` +
					`"exports": { ".": "./index.js", "./price.js": "./price.js" }, ` +
					`"bin": { "price": "./price.js" }, "directories": { "price.js": "." } }`,
				runningModule: reExport, fileOfPrices: rightClamp,
			},
			want: "",
		},
		"modules of Node.js that browsers do not have": {
			files: map[string]string{modulesOfUses: mainOfTools + `"browser": { "fs": false } }`}, want: "",
		},
		"files for browsers in a folder with a package.json": {
			files: map[string]string{
				runningModule: "export { priceOf } from \"./add/price.js\";\n",
				addingFolder + manifestOfOther: `{ "type": "module", ` +
					`"browser": { "./price.js": "./browser.js" } }`,
				addingFolder + "/price.js": rightClamp, addingFolder + "/browser.js": wrongClamp,
			},
			want: notProvenResult,
		},
		"a name of the package.json for a file": {
			files: map[string]string{
				modulesOfUses: `{ "name": "pricing", "type": "module", "exports": "./index.js", ` +
					`"imports": { "#price": { "browser": "./browser.js", "default": "./price.js" } } }`,
				runningModule: "export { priceOf } from \"#price\";\n",
				fileOfPrices:  rightClamp, inBrowser: wrongClamp,
			},
			want: notProvenResult,
		},
	}
}

// TestFilesThatOnlySomeToolsRunAreRead holds that a right function in the file that
// Node.js runs proves nothing about the one that a bundler takes.
func TestFilesThatOnlySomeToolsRunAreRead(test *testing.T) {
	test.Parallel()

	packages := packagesForTools()
	maps.Copy(packages, packagesForBrowsers())

	for name, one := range packages {
		test.Run(name, func(test *testing.T) {
			test.Parallel()

			var want []string
			if one.want != "" {
				want = []string{one.want}
			}

			project := withFiles(packageOfPrices(declaredClamp, rightClamp, usedClamp), one.files)
			expectMessages(test, analyzePackages(test, project), want...)
		})
	}
}

// packageWithFolder is the package pricing with the folder add, which has a package.json
// of its own.
func packageWithFolder(manifest string) temporaryProject {
	project := packageOfPrices("", "", strings.ReplaceAll(usedClamp, "\"pricing\"", "\"pricing/add\""))

	return withFiles(project, map[string]string{
		addingFolder + manifestOfOther: manifest,
		addingFolder + "/index.d.ts":   importOfLibrary + declaredClamp,
		addingFolder + "/one.js":       clamp + exportOfName, addingFolder + secondFile: wrong + exportOfName,
	})
}

// TestFolderOfAPackageWithItsOwnManifest holds that the package.json of the imported
// folder decides which files run, and that a proof rests on it.
func TestFolderOfAPackageWithItsOwnManifest(test *testing.T) {
	test.Parallel()

	const types = `"types": "./index.d.ts", `

	both := packageWithFolder(`{ ` + types + `"main": "./one.js", "module": "./two.js" }`)
	expectMessages(test, analyzePackages(test, both), notProvenResult)

	_, result := runProject(test, packageWithFolder(`{ `+types+`"main": "./one.js" }`))

	for name := range result.PackageFiles {
		if strings.HasSuffix(name, addingFolder+manifestOfOther) {
			return
		}
	}

	test.Errorf("the proof does not rest on the package.json of the folder: %v", result.PackageFiles)
}

// TestProofRestsOnAbsentFiles holds that the files that were looked for and are not there
// are noted, because one that comes later can run in the place of a proven one.
func TestProofRestsOnAbsentFiles(test *testing.T) {
	test.Parallel()

	project := withFiles(packageOfPrices(declaredClamp, "export { priceOf } from \"./source/one\";\n", usedClamp),
		map[string]string{
			modulesOfUses: `{ "name": "pricing", "type": "module", "main": "./index.js", ` +
				`"module": "./module.js", "types": "./index.d.ts" }`,
			inPackage + "source/one/index.js": rightClamp,
		})
	_, result := runProject(test, project)

	for _, absent := range []string{"source/package.json", "module.js", "index.native.js", "source/one.js"} {
		if !slices.ContainsFunc(slices.Collect(maps.Keys(result.PackageFiles)), func(name string) bool {
			return strings.HasSuffix(name, inPackage+absent) && result.PackageFiles[name] == ""
		}) {
			test.Errorf("the absence of %s is not noted: %v", absent, result.PackageFiles)
		}
	}
}

// fileOfName is a file with the name of the package, which require takes before its folder.
const (
	fileOfName   = "node_modules/pricing.js"
	besideSource = "src/"
)

// TestProofRestsOnTheAbsenceOfANearerPackage holds that a copy of the package that is
// installed later, nearer to the source or to its JavaScript, makes a bundler ask again.
func TestProofRestsOnTheAbsenceOfANearerPackage(test *testing.T) {
	test.Parallel()

	project := packageOfPrices(declaredClamp, rightClamp, usedClamp)
	project.options = map[string]any{"outDir": "./dist"}
	directory := writeProject(test, project)
	_, result := runFolder(test, directory, project.exclude)

	for _, absent := range []string{
		besideSource + modulesOfUses, "dist/" + modulesOfUses, besideSource + fileOfName, "dist/" + fileOfName,
		fileOfName, besideSource + "node_modules/pricing.web.js",
	} {
		if digest, isNoted := result.PackageFiles[path.Join(directory, absent)]; !isNoted || digest != "" {
			test.Errorf("the absence of %s is not noted: %v", absent, result.PackageFiles)
		}
	}
}

// TestFileNearerThanThePackage holds that nothing is proven when a file with the name of the
// package is nearer to the source than its folder, because require takes that file.
func TestFileNearerThanThePackage(test *testing.T) {
	test.Parallel()

	for _, nearer := range []string{fileOfName, "node_modules/pricing.web.js"} {
		project := withFiles(packageOfPrices(declaredClamp, rightClamp, usedClamp),
			map[string]string{besideSource + nearer: "exports.priceOf = () => -1;\n"})
		expectMessages(test, analyzePackages(test, project), notProvenResult)
	}
}

// TestOverwrittenExportIsNoViolation holds that a wrong function that a right one
// replaces is no violation, and that two wrong ones are.
func TestOverwrittenExportIsNoViolation(test *testing.T) {
	test.Parallel()

	const (
		both = "exports.priceOf = () => -1;\nexports.priceOf = () => -2;\n"
		last = "exports.priceOf = () => -1;\nexports.priceOf = (amount) => 0;\n"
	)

	expectUndecided(test, commonPackage(last, ""))
	expectMessages(test, analyzePackages(test, commonPackage(both, "")),
		wrongResultOf(runningModule), foundAt+runningModule+":2")
}

// TestDefinedValuesOfEveryFormAreRead holds that no form of a property descriptor stops
// the plugin.
func TestDefinedValuesOfEveryFormAreRead(test *testing.T) {
	test.Parallel()

	for _, descriptor := range []string{
		"value,", "get", "value() { return 0; }", "...{ value: value }",
		"[\"value\"]: value", "get value() { return value; }",
		"async get() { return value; }", "value: value, get value() { return value; }",
	} {
		script := "const value = (amount) => 0;\nconst get = () => value;\n" +
			"Object.defineProperty(exports, \"priceOf\", { enumerable: true, " + descriptor + " });\n"
		expectUndecided(test, commonPackage(script, ""))
	}
}

// TestPackagesAreLoadedWithoutTheSnapshot holds that the TypeScript file beside the
// JavaScript of a package stays hidden when ttsc keeps what the build read before. The
// environment variable is the one of the whole process, so the test does not run in
// parallel.
func TestPackagesAreLoadedWithoutTheSnapshot(test *testing.T) {
	const empty = `{ "version": 1, "id": "build", "reads": {}, "files": {}, "directories": {}, "entries": {}, ` +
		`"realpaths": {}, "stats": {} }`

	directory := writeProject(test, withFiles(
		packageOfPrices("import \"./price\";\n"+declaredClamp, "export { priceOf } from \"./price.js\";\n", usedClamp),
		map[string]string{
			fileOfPrices:           wrongClamp,
			inPackage + "price.ts": "export function priceOf(amount: number): number { return 0; }\n",
		}))

	document := filepath.Join(test.TempDir(), "snapshot.json")
	writeFile(test, document, empty)
	test.Setenv(settings.CompilationSnapshot, document)

	for _, build := range []string{"one", "two"} {
		found, _ := runFolder(test, directory, nil)

		messages := splitMessages(found).values
		if len(messages) != singleMessage || !strings.Contains(messages[settings.FirstElement], foundAt+fileOfPrices) {
			test.Errorf("the %s build does not find the wrong function:\n%s", build, strings.Join(messages, "\n"))
		}
	}
}

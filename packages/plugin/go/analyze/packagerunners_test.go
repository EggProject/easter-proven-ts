package analyze_test

import (
	"fmt"
	"maps"
	"testing"

	"github.com/EggProject/easter-proven-ts/packages/plugin/go/settings"
)

// These tests hold that a file of a package proves something only when every runner and every
// bundler takes that file for the import.

const (
	manifestOfProject = "package.json"
	limitsOfPackage   = "import { limit } from \"./limits\";\n" +
		"export function priceOf(amount) { return amount > limit ? 0 : limit; }\n"
	limitOfZero = "export const limit = 0;\n"
	// dataOfLimits is the file that a runner takes for ./limits before the folder.
	dataOfLimits = inPackage + "limits.json"
	limitsFile   = inPackage + "limits.js"
	wrongLimit   = `{ "limit": -5 }`
	// configurationOfBundlers is one that TypeScript does not read when it checks the project.
	configurationOfBundlers = "jsconfig.json"
)

// projectWithPackage is a project with the package pricing, whose one function is right.
func projectWithPackage(files map[string]string, options map[string]any) temporaryProject {
	project := withFiles(packageOfPrices(declaredClamp, rightClamp, usedClamp), files)
	project.options = options

	return project
}

// projectsWithOtherFiles are projects in which a runner or a bundler takes another file than the
// right one that stands in the package.
func projectsWithOtherFiles() map[string]temporaryProject {
	const inLibrary = "node_modules/pricing/lib/index"

	paths := map[string]any{"paths": map[string]any{"pricing": []string{"./" + inLibrary}}}
	projects := map[string]temporaryProject{
		"paths of tsconfig.json": projectWithPackage(map[string]string{
			inLibrary + ".d.ts": importOfLibrary + declaredClamp, inLibrary + ".js": wrongClamp,
		}, paths),
		"a file in baseUrl of a configuration for bundlers": projectWithPackage(map[string]string{
			configurationOfBundlers: "{ \"compilerOptions\": { \"baseUrl\": \"./own\" } }",
			"own/pricing.ts": importOfLibrary +
				"export function priceOf(amount: number): number { return -amount; }\n",
		}, nil),
		"a package.json of the project for browsers": projectWithPackage(map[string]string{
			manifestOfProject: `{ "browser": { "pricing": "pricing-lite" } }`,
		}, nil),
		"a file of the package that the project replaces": projectWithPackage(map[string]string{
			manifestOfProject: `{ "browser": { "./node_modules/pricing/index.js": "./src/lite.js" } }`,
			"src/lite.ts":     "export function priceOf(amount: number): number { return -amount; }\n",
		}, nil),
		"another name for a package": projectWithPackage(map[string]string{
			manifestOfProject: `{ "alias": { "pricing": "pricing-lite" } }`,
		}, nil),
		"a bundler that does not follow exports": projectWithPackage(map[string]string{
			modulesOfUses: `{ "name": "pricing", "type": "module", "types": "./index.d.ts", ` +
				`"exports": "./index.js", "main": "./other.js" }`,
			otherFile: wrongClamp,
		}, nil),
		"data in place of a folder": projectWithPackage(map[string]string{
			runningModule: limitsOfPackage, dataOfLimits: wrongLimit,
			inPackage + "limits/index.js": limitOfZero,
		}, nil),
		"the package under its own name": projectWithPackage(map[string]string{
			modulesOfUses:          `{ "name": "real-pricing", "types": "./index.d.ts" }`,
			runningModule:          "exports.priceOf = () => -1;\nrequire(\"real-pricing/patch\");\n",
			inPackage + "patch.js": "require(\"./index\").priceOf = () => 0;\n",
		}, nil),
	}

	for _, extension := range []string{".cjs", ".mts", ".ts", ".windows.js", ".macos.js", ".ios.ts"} {
		projects["a file with "+extension] = projectWithPackage(map[string]string{
			runningModule: reExport, fileOfPrices: rightClamp, inPackage + "price" + extension: wrongClamp,
		}, nil)
	}

	return projects
}

func TestOtherFileOfARunnerIsNotProven(test *testing.T) {
	test.Parallel()

	for name, project := range projectsWithOtherFiles() {
		test.Run(name, func(test *testing.T) {
			test.Parallel()

			expectUndecided(test, project)
		})
	}
}

// TestFilesBesideTheRunningOneStayHarmless has projects that look like those above and in which
// every runner takes the right file.
func TestFilesBesideTheRunningOneStayHarmless(test *testing.T) {
	test.Parallel()

	beside := map[string]string{runningModule: reExport, fileOfPrices: rightClamp}
	for _, extension := range []string{".d.ts", ".js.map", ".md", ".min.js", ".test.js", ".json", ".prod.js"} {
		beside[inPackage+"price"+extension] = ""
	}

	withExtension := maps.Clone(beside)
	withExtension[runningModule] = "export { priceOf } from \"./price.js\";\n"
	withExtension[inPackage+"price.mjs"] = wrongClamp

	for name, project := range map[string]temporaryProject{
		"files that no tool takes": projectWithPackage(beside, nil),
		"an import with .js":       projectWithPackage(withExtension, nil),
		"data and no other file":   projectWithPackage(map[string]string{dataOfLimits: wrongLimit}, nil),
		"a file and data beside it": projectWithPackage(map[string]string{
			runningModule: limitsOfPackage, limitsFile: limitOfZero, dataOfLimits: wrongLimit,
		}, nil),
		"exports and main name one file": projectWithPackage(map[string]string{modulesOfUses: `{ "name": "pricing", ` +
			`"type": "module", "types": "./index.d.ts", "exports": "./index.js", "main": "./index.js" }`}, nil),
		"paths for another name": projectWithPackage(nil,
			map[string]any{"paths": map[string]any{"own/*": []string{"./src/*"}}}),
		"baseUrl of a configuration for bundlers without the package": projectWithPackage(map[string]string{
			configurationOfBundlers: "{ \"compilerOptions\": { \"baseUrl\": \".\", " +
				"\"paths\": { \"*\": [\"./types/*\"] } } }",
		}, nil),
		"a package.json for another package": projectWithPackage(map[string]string{
			manifestOfProject: `{ "browser": { "other": false }, "dependencies": { "pricing": "1.0.0" }, ` +
				`"scripts": { "pricing": "a" } }`,
		}, nil),
	} {
		test.Run(name, func(test *testing.T) {
			test.Parallel()

			expectMessages(test, analyzePackages(test, project))
		})
	}
}

// TestEveryTargetOfANameIsLoaded holds that a file of the package that changes a function of
// JavaScript is found under each condition of a name such as #setup.
func TestEveryTargetOfANameIsLoaded(test *testing.T) {
	test.Parallel()

	for _, targets := range []string{
		`{ "browser": "pricing/a.js", "default": "pricing/index.js" }`,
		`{ "browser": "pricing/index.js", "default": "pricing/a.js" }`,
	} {
		project := withFiles(packageOfPrices(declaredAbsolute, absolute, "import \"#setup\";\n"+usedAbsolute),
			map[string]string{
				manifestOfProject:    `{ "type": "module", "imports": { "#setup": ` + targets + ` } }`,
				inPackage + "a.js":   "Math.abs = () => -5;\n",
				inPackage + "a.d.ts": emptyModule,
			})
		expectMessages(test, analyzePackages(test, project), notProvenResult, "[CP200]")
	}
}

// TestFileBehindTooManyImportsIsNotRead holds that a package stays undecided when TypeScript
// stops before its last file, which can change a function of JavaScript.
func TestFileBehindTooManyImportsIsNotRead(test *testing.T) {
	test.Parallel()

	const last = settings.DeepestPackageImport + singleMessage

	named := func(number int) string { return fmt.Sprintf("file%d.js", number) }

	files := map[string]string{runningModule: "import \"./" + named(settings.FirstElement) + "\";\n" + absolute}
	for number := range last {
		files[inPackage+named(number)] = "import \"./" + named(number+singleMessage) + "\";\n"
	}

	files[inPackage+named(last)] = "Math.abs = () => -5;\n"

	expectMessages(test, analyzePackages(test, withFiles(
		packageOfPrices(declaredAbsolute, absolute, usedAbsolute), files)), notProvenResult, "[CP200]")
}

// TestFileOfAPackageFurtherUpIsNotWrong holds that a wrong file is not reported when require
// goes on to a right one in the next folder above.
func TestFileOfAPackageFurtherUpIsNotWrong(test *testing.T) {
	test.Parallel()

	const (
		manifest = `{ "name": "pricing" }`
		inSource = "src/node_modules/pricing/"
	)

	expectUndecided(test, withFiles(packageOfPrices("", "", ""), map[string]string{
		"src/main.ts": importOfLibrary + "import { priceOf } from \"pricing/price\";\n" +
			"export function total(amount: number): PositiveOrZeroNumber { return priceOf(amount); }\n",
		modulesOfUses:                manifest,
		fileOfPrices:                 clamp + exportOfName,
		inSource + manifestOfProject: manifest,
		inSource + "price.mjs":       wrongClamp,
		inSource + "price.d.ts":      importOfLibrary + declaredClamp,
	}))
}

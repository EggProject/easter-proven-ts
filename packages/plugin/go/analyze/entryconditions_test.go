package analyze_test

import (
	"crypto/sha256"
	"fmt"
	"slices"
	"strings"
	"testing"

	"github.com/EggProject/easter-proven-ts/packages/plugin/go/settings"
)

// inWrongFile is a file of the package that only some orders of the conditions let run.
const inWrongFile = inPackage + "wrong.js"

// startOfExports is a package.json up to the conditions for its JavaScript.
const startOfExports = `{ "name": "pricing", "type": "module", "exports": { "types": "./index.d.ts", `

// TestOrderOfConditionsDecidesWhichFilesRun holds that a file behind a condition that every
// runner sets never runs, and that one before it does.
func TestOrderOfConditionsDecidesWhichFilesRun(test *testing.T) {
	test.Parallel()

	for conditions, runs := range map[string]bool{
		`"default": "./index.js", "node": "./wrong.js"`:                                           false,
		`"import": "./index.js", "require": "./index.js", "default": "./wrong.js"`:                false,
		`"default": ["./index.js", "./wrong.js"]`:                                                 false,
		`"node": { "default": "./index.js", "import": "./wrong.js" }, "default": "./index.js"`:    false,
		`"import": { "default": "./index.js" }, "require": "./index.js", "default": "./wrong.js"`: false,
		`"node": "./wrong.js", "default": "./index.js"`:                                           true,
		`"import": "./index.js", "default": "./wrong.js"`:                                         true,
		`"import": { "node": "./index.js" }, "require": "./index.js", "default": "./wrong.js"`:    true,
		// The names of the fields differ in the case of their letters.
		`"default": "./wrong.js" }, "Exports": { "types": "./index.d.ts", "default": "./index.js"`: true,
		`"default": ["./missing.js", "./wrong.js"]`:                                                true,
		// Node.js passes over a target with one of these forms.
		`"default": ["index.js", "./wrong.js"]`:                      true,
		`"default": ["./lib/../index.js", "./wrong.js"]`:             true,
		`"default": ["././index.js", "./wrong.js"]`:                  true,
		`"default": ["./node_modules/price/index.js", "./wrong.js"]`: true,
		`"default": [{ "node": "index.js" }, "./wrong.js"]`:          true,
	} {
		test.Run(conditions, func(test *testing.T) {
			test.Parallel()

			messages := analyzePackages(test, withFiles(packageOfPrices(declaredClamp, rightClamp, usedClamp),
				map[string]string{
					modulesOfUses: startOfExports +
						conditions + ` } }`,
					inWrongFile: wrongClamp, inPackage + "node_modules/price/index.js": rightClamp,
				}))
			if runs == slices.Equal(messages, nil) {
				test.Errorf("the file runs: %t, the messages: %v", runs, messages)
			}
		})
	}
}

// TestNameThatRunnersReadInTwoWaysIsUndecided holds that no file counts whose name in a
// package.json or an import is another one for Node.js or on another system: Node.js reads %6f
// as the letter o in an address, and Windows reads \ as /.
func TestNameThatRunnersReadInTwoWaysIsUndecided(test *testing.T) {
	test.Parallel()

	const (
		encoded  = inPackage + "wr%6fng.js"
		separate = `lib\\index.js`
	)

	for name, files := range map[string]map[string]string{
		"a target": {
			modulesOfUses: startOfExports +
				`"default": "./wr%6fng.js" } }`,
			encoded: rightClamp,
		},
		"a target with a backslash": {
			modulesOfUses: startOfExports +
				`"default": ["./` + separate + `", "./index.js"] } }`,
		},
		"the main file": {
			modulesOfUses: `{ "name": "pricing", "type": "module", "main": "./` + separate +
				`", "types": "./index.d.ts" }`,
			inPackage + "lib/index.js": wrongClamp,
		},
		"an import": {
			runningModule: "export { priceOf } from \"./wr%6fng.js\";\n",
			encoded:       rightClamp,
		},
	} {
		test.Run(name, func(test *testing.T) {
			test.Parallel()

			expectUndecided(test, withFiles(withFiles(packageOfPrices(declaredClamp, rightClamp, usedClamp),
				map[string]string{inWrongFile: wrongClamp}), files))
		})
	}
}

// TestImportWithASlashNamesAFolder holds that a runner takes the folder for the name
// price/, and not the file price.js.
func TestImportWithASlashNamesAFolder(test *testing.T) {
	test.Parallel()

	project := withFiles(packageOfPrices(declaredClamp, "",
		strings.ReplaceAll(usedClamp, "\"pricing\"", "\"pricing/price/\"")), map[string]string{
		modulesOfUses:                  commonManifest,
		fileOfPrices:                   rightPrices,
		inPackage + "price/index.js":   wrong + exportOfName,
		inPackage + "price/index.d.ts": importOfLibrary + declaredClamp,
	})
	expectUndecided(test, project)
}

// TestModuleBesideTheMainFileIsRead holds that a bundler that adds other
// extensions to "main" than Node.js runs another file. A wrong one beside a right one leaves
// the function undecided, and two wrong ones are a violation in both.
func TestModuleBesideTheMainFileIsRead(test *testing.T) {
	test.Parallel()

	const (
		script = inPackage + "lib/index.js"
		module = inPackage + "lib/index.mjs"
	)

	project := withFiles(packageOfPrices(declaredClamp, "", usedClamp), map[string]string{
		modulesOfUses: `{ "name": "pricing", "main": "./lib/index", "types": "./index.d.ts" }`,
		script:        rightPrices, module: wrongClamp,
	})
	expectUndecided(test, project)

	expectMessages(test, analyzePackages(test, withFiles(project, map[string]string{
		script: wrong + exportOfName,
	})), wrongResultOf(script), wrongResultOf(module))
}

// TestCopiesOfAPackageAreNotMixed holds that the JavaScript in the folder of "outDir" can
// load another copy of a package than the file that TypeScript reads.
func TestCopiesOfAPackageAreNotMixed(test *testing.T) {
	test.Parallel()

	project := packageOfPrices(declaredClamp, rightClamp, usedClamp)
	project.options = map[string]any{"outDir": "./dist"}
	expectMessages(test, analyzePackages(test, project))

	expectUndecided(test, withFiles(project, map[string]string{
		"dist/" + modulesOfUses: esModule, "dist/" + runningModule: wrongClamp,
	}))
}

// TestFilesThatAreNotUnicodeAreNotProven holds that a byte that TypeScript and Node.js read
// as another text proves nothing.
func TestFilesThatAreNotUnicodeAreNotProven(test *testing.T) {
	test.Parallel()

	expectUndecided(test, packageOfPrices(declaredClamp, "// \xff\n"+rightClamp, usedClamp))
}

// TestProofRestsOnTheManifestThatWasRead holds that the digest of a package.json is the one
// of the text that decided which file runs.
func TestProofRestsOnTheManifestThatWasRead(test *testing.T) {
	test.Parallel()

	_, result := runProject(test, packageOfPrices(declaredClamp, rightClamp, usedClamp))
	want := fmt.Sprintf("%x", sha256.Sum256([]byte(esModule)))

	for name, digest := range result.PackageFiles {
		if strings.HasSuffix(name, modulesOfUses) && digest == want {
			return
		}
	}

	test.Errorf("the package.json is not noted: %v", result.PackageFiles)
}

// TestExportsInACircleEnd holds that the check ends when two files export a name from each
// other, in a package and in the project.
func TestExportsInACircleEnd(test *testing.T) {
	test.Parallel()

	const (
		other = "export { priceOf } from \"./other.js\";\n"
		index = "export { priceOf } from \"./index.js\";\n"
		here  = "import { priceOf } from \"./first.js\";\n" +
			"export function price(): PositiveOrZeroNumber { return priceOf(1); }\n"
	)

	expectUndecided(test, withFiles(packageOfPrices(declaredClamp, other, usedClamp),
		map[string]string{inPackage + "other.js": index}))

	messages := analyzePackages(test, withFiles(packageOfPrices(declaredClamp, rightClamp, here), map[string]string{
		"src/first.ts": other, "src/other.ts": "export { priceOf } from \"./first.js\";\n",
	}))
	if len(messages) == settings.EmptyLength {
		test.Error("the project has no message")
	}
}

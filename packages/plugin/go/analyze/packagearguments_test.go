package analyze_test

import (
	"maps"
	"strings"
	"testing"
)

// These tests hold where a proof about a function of a package ends: at a value that has
// another type than its parameter, and at a constant that stands in another file.

const (
	importedLength = "import { lengthOf } from \"pricing\";\n"
	declaredLength = "export declare function lengthOf(text: string, start?: number): number;\n"
	givesLength    = "export function lengthOf(text, start) { return start === undefined ? text.length : 0; }\n"
	constants      = inPackage + "constants.js"

	// A place behind a constant of this many words is behind the end of the file that uses
	// it, and a text of that many is above settings.LongestPackageText.
	wordsBefore = 1000
	wordsOfText = 30000
)

// TestValuesOfAnotherTypeProveNothing holds that a condition which the code of a package
// proves counts only for values of the declared types.
func TestValuesOfAnotherTypeProveNothing(test *testing.T) {
	test.Parallel()

	const unproven = "return value of size"

	for given, want := range map[string]string{
		"raw":                              "",
		"raw.trim()":                       "",
		"raw + JSON.parse(raw)":            "",
		"raw, 1":                           "",
		"raw, undefined":                   "",
		"JSON.parse(raw)":                  unproven,
		"JSON.parse(raw) as string":        unproven,
		"raw, JSON.parse(raw)":             unproven,
		"...(JSON.parse(raw) as [string])": unproven,
		"raw.length > 0 ? JSON.parse(raw) : \"\"": unproven,
	} {
		test.Run(given, func(test *testing.T) {
			test.Parallel()

			project := packageOfPrices(declaredLength, givesLength, importedLength+
				"export function size(raw: string): PositiveOrZeroNumber { return lengthOf("+given+"); }\n")

			wants := []string{want}
			if want == "" {
				wants = nil
			} else if strings.HasPrefix(given, "...") {
				// The code that gives the elements of what JSON.parse gives is not known either.
				wants = append(wants, "End not proven for the spread of")
			}

			expectMessages(test, analyzePackages(test, project), wants...)
		})
	}
}

// TestConstantsOfOtherFilesAreRead holds that a constant is read from its own file, also
// when it stands behind the end of the file that uses it, and not from another package.
func TestConstantsOfOtherFilesAreRead(test *testing.T) {
	test.Parallel()

	const (
		imported = "import { LIMIT } from \"./constants.js\";\n"
		foreign  = "import { LIMIT } from \"limits\";\n"
		smaller  = "export const priceOf = (amount) => amount > 0 && amount < LIMIT ? amount : 0;\n"
	)

	padding := "// " + strings.Repeat("far ", wordsBefore) + "\n"
	limits := map[string]string{
		"node_modules/limits/package.json": `{ "name": "limits", "type": "module", "main": "./index.js", ` +
			`"react-native": "./native.js" }`,
		"node_modules/limits/index.js":  "export const LIMIT = 60;\n" + rightClamp,
		"node_modules/limits/native.js": "export const LIMIT = Infinity;\n" + wrongClamp,
	}

	for name, one := range map[string]struct {
		files map[string]string
		want  []string
	}{
		"a number": {files: map[string]string{
			runningModule: imported + smaller, constants: padding + "export const LIMIT = 60;\n",
		}, want: nil},
		"a text read as a number": {files: map[string]string{
			runningModule: imported + smaller, constants: padding + "export const LIMIT = +\"60\";\n",
		}, want: nil},
		"a long text": {files: map[string]string{
			runningModule: "import { LIMIT } from \"./constants.js\";\n" +
				"export const priceOf = (amount) => LIMIT.charCodeAt(amount) > 0 ? 1 : 0;\n",
			constants: "export const LIMIT = \"" + strings.Repeat("far ", wordsOfText) + "\";\n",
		}, want: nil},
		"a number of another package": {
			files: merged(limits, map[string]string{runningModule: foreign + smaller}),
			want:  []string{notProvenResult},
		},
		"a function of another package": {
			files: merged(limits, map[string]string{runningModule: "export { priceOf } from \"limits\";\n"}),
			want:  []string{notProvenResult},
		},
	} {
		test.Run(name, func(test *testing.T) {
			test.Parallel()

			project := withFiles(packageOfPrices(declaredClamp, rightClamp, usedClamp), one.files)
			expectMessages(test, analyzePackages(test, project), one.want...)
		})
	}
}

func merged(first, second map[string]string) map[string]string {
	all := maps.Clone(first)
	maps.Copy(all, second)

	return all
}

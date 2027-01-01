package analyze_test

import (
	"testing"

	"github.com/EggProject/easter-proven-ts/packages/plugin/go/settings"
)

const (
	// A script in JavaScript with JSX that has the name of the one of the library.
	scriptWithJSX = copyFolder + "index.jsx"
	// The script of the library in a copy, and another file in its folder.
	scriptOfCopy = "./" + copyFolder + libraryScript
	roundOfCopy  = "./" + copyFolder + "round.js"
)

// pathsToLibrary is "paths" with these targets for the library.
func pathsToLibrary(targets ...string) map[string]any {
	return map[string]any{settings.LibraryPackage: targets}
}

// manifestForBrowsers is a package.json that gives a bundler another file in the place
// of a script.
func manifestForBrowsers(script string) string {
	return "{ \"browser\": { \"" + script + "\": \"./" + fakeFile + "\" } }"
}

// Of "paths" TypeScript takes the first target that has types. esbuild passes over a
// target that ends in .d.ts, and Vite and esbuild add other extensions to a name than
// TypeScript, so every target and every extension counts.
func TestPathsThatLeadToOtherJavaScriptThanTheLibrary(test *testing.T) {
	test.Parallel()

	const (
		copied      = "./" + copiedIndex
		withoutKind = "./copy/index"
		shopFolder  = "./shop"
	)

	led := func(targets []string, want ...string) *replacedModule {
		return replacementIn(copyFolder, importOfTheLibrary, want...).
			withOption(pathsOption, pathsToLibrary(targets...)).withFile(fakeFile, fakeJavaScript)
	}

	checkReplacements(test, map[string]*replacedModule{
		"a script after the declarations": led([]string{copied, "./" + fakeFile}, fakeFile+notOfTheLibrary),
		"a missing target after them":     led([]string{copied, "./missing.js"}),
		"a script beside a name without its extension": led([]string{withoutKind}, scriptWithJSX+notOfTheLibrary).
			withFile(scriptWithJSX, fakeJavaScript),
		"a name without its extension": led([]string{withoutKind}),
		"a folder with a script of another kind": led([]string{"./copy"}, "copy/index.cjs"+notOfTheLibrary).
			withFile("copy/index.cjs", fakeJavaScript),
		"a folder": led([]string{"./copy"}),
		"a second folder with another package": led(
			[]string{copied, shopFolder}, "shop/package.json"+notOfTheLibrary,
		).withFile("shop/package.json", "{ \"main\": \"start.js\" }"),
		"a second folder with something else": led([]string{copied, shopFolder}).
			withFile("shop/price.ts", "export {};\n"),
		"a file for browsers in place of the copy": led([]string{copied}, projectManifest+notOfTheLibrary).
			withFile(projectManifest, manifestForBrowsers(scriptOfCopy)),
		"a file for browsers in place of another file": led([]string{copied}).
			withFile(projectManifest, manifestForBrowsers(roundOfCopy)),
	})
}

// The JavaScript that a build writes later runs in the place of the copy too. The first
// build, which finds nothing there yet, says the same as the second one.
func TestSourceThatIsWrittenOverTheLibrary(test *testing.T) {
	test.Parallel()

	withSource := func(name string, want ...string) *replacedModule {
		return replacementIn(copyFolder, importOfCopy, want...).
			withFile(name, "/** @returns {Promise<void>} */\nexport const runForever = async () => {};\n").
			withOption(allowJavaScriptOption, true).withOption("checkJs", true).withOption("jsx", "react-jsx").
			withOption(outputOption, outputFolder)
	}

	checkReplacements(test, map[string]*replacedModule{
		"with the name of the script": withSource(scriptWithJSX, scriptWithJSX+notOfTheLibrary),
		"with another name":           withSource(copyFolder + "round.jsx"),
	})
}

// A field "browser" counts for the files of its own package, so it can stand above the
// file that is imported and not above the importing one.
func TestFileForBrowsersInThePackageOfACopy(test *testing.T) {
	test.Parallel()

	const contracts = "contracts/"

	besideCopy := func(replaced string, want ...string) *replacedModule {
		return replacementIn(
			contracts+copyFolder, "export { runForever } from \"../contracts/copy/index.js\";\n", want...,
		).withFile(contracts+fakeFile, fakeJavaScript).
			withFile(contracts+projectManifest, manifestForBrowsers(replaced))
	}

	checkReplacements(test, map[string]*replacedModule{
		"for the copy":     besideCopy(scriptOfCopy, contracts+projectManifest+notOfTheLibrary),
		"for another file": besideCopy(roundOfCopy),
	})
}

// Metro follows such a map in each field that can name the start of a package, and Parcel
// in "alias", where a name can be a pattern.
func TestOtherFieldsThatReplaceTheLibrary(test *testing.T) {
	test.Parallel()

	const (
		alias    = "alias"
		reported = projectManifest + notOfTheLibrary
	)

	inField := func(field, name string, want ...string) *replacedModule {
		return replacementIn("", importOfTheLibrary, want...).withFile(fakeFile, fakeJavaScript).
			withFile(projectManifest, "{ \""+field+"\": { \""+name+"\": \"./"+fakeFile+"\" } }")
	}

	replaced := map[string]*replacedModule{
		"a pattern for the package":                  inField(alias, "@easter-proven-ts/*", reported),
		"a pattern for every script":                 inField(alias, "./**/*.{js,mjs}", reported),
		"a pattern for other files":                  inField(alias, "./**/*.svg"),
		"a pattern for a folder":                     inField(alias, "./dist/*"),
		"a pattern for a package with a longer name": inField(alias, settings.LibraryPackage+"-*"),
		"the start of a package": replacementIn("", importOfTheLibrary).
			withFile(projectManifest, "{ \"main\": \"src/main.js\", \"react-native\": \"src/main.ts\" }"),
	}

	for _, field := range []string{"react-native", "main", alias} {
		replaced[field] = inField(field, settings.LibraryPackage, reported)
		replaced[field+" for another package"] = inField(field, "shop")
	}

	checkReplacements(test, replaced)
}

// "import" loads index.mjs, and "require" index.js. A program can have both kinds of
// sources, so both files count for each import.
func TestJavaScriptOfTheLibraryForEachKindOfModule(test *testing.T) {
	test.Parallel()

	const (
		nearModule   = nearFolder + libraryModule
		importOfPart = "export { runForever } from \"../copy/index.mjs\";\n"
		moduleType   = "{ \"type\": \"module\" }"
	)

	near := func(want ...string) *replacedModule {
		return replacementIn(nearFolder, importOfTheLibrary, want...).withOption(moduleOption, moduleOfNode)
	}

	checkReplacements(test, map[string]*replacedModule{
		"another index.mjs": near(nearModule+notOfTheLibrary).withFile(nearModule, fakeJavaScript),
		"another index.mjs, in an ES module": near(nearModule+notOfTheLibrary).
			withFile(nearModule, fakeJavaScript).withFile(projectManifest, moduleType),
		"an unchanged copy, in an ES module": near().withFile(projectManifest, moduleType),
		"another target for import": near(nearFolder+projectManifest+notOfTheLibrary).
			withFile(nearFolder+fakeFile, fakeJavaScript).
			withFile(nearFolder+projectManifest, changedManifest(test, "\"./index.mjs\"", "\"./"+fakeFile+"\"")),
		"a copy with another index.mjs by its path": replacementIn(
			copyFolder, importOfPart, copyFolder+libraryModule+notOfTheLibrary,
		).withFile(copyFolder+libraryModule, fakeJavaScript),
		"an unchanged copy by its path": replacementIn(copyFolder, importOfPart),
	})
}

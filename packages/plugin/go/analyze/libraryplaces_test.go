package analyze_test

import (
	"testing"

	"github.com/EggProject/easter-proven-ts/packages/plugin/go/settings"
)

// pathsToLibrary is "paths" with these targets for the library.
func pathsToLibrary(targets ...string) map[string]any {
	return map[string]any{settings.LibraryPackage: targets}
}

// Of "paths" TypeScript takes the first target that has types. esbuild passes over a
// target that ends in .d.ts, and Vite and esbuild add other extensions to a name than
// TypeScript, so every target and every extension counts.
func TestPathsThatLeadToOtherJavaScriptThanTheLibrary(test *testing.T) {
	test.Parallel()

	const copied = "./" + copiedIndex

	led := func(targets []string, want ...string) *replacement {
		return replacementIn(copyFolder, importOfLibrary, want...).withOption(pathsOption, pathsToLibrary(targets...))
	}

	checkReplacements(test, map[string]*replacement{
		"a script after the declarations": led([]string{copied, "./" + fakeFile}, fakeFile+notOfTheLibrary).
			withFile(fakeFile, fakeJavaScript),
		"a target after the declarations that is missing": led([]string{copied, "./" + fakeFile}),
		"a script beside a name without its extension": led(
			[]string{"./copy/index"}, copyFolder+"index.jsx"+notOfTheLibrary,
		).withFile(copyFolder+"index.jsx", fakeJavaScript),
		"a name without its extension":              led([]string{"./copy/index"}),
		"a folder with a script of another kind":    led([]string{"./copy"}, copyFolder+"index.cjs"+notOfTheLibrary).withFile(copyFolder+"index.cjs", fakeJavaScript),
		"a folder":                                  led([]string{"./copy"}),
		"a second folder with another package":      led([]string{copied, "./shop"}, "shop/package.json"+notOfTheLibrary).withFile("shop/"+projectManifest, "{ \"main\": \"start.js\" }"),
		"a second folder that holds something else": led([]string{copied, "./shop"}).withFile("shop/price.ts", "export {};\n"),
		"a file for browsers in place of the copy": led([]string{copied}, projectManifest+notOfTheLibrary).
			withFile(fakeFile, fakeJavaScript).
			withFile(projectManifest, "{ \"browser\": { \"./copy/index.js\": \"./"+fakeFile+"\" } }"),
		"a file for browsers in place of another file": led([]string{copied}).
			withFile(projectManifest, "{ \"browser\": { \"./copy/other.js\": \"./"+fakeFile+"\" } }"),
	})
}

// The JavaScript that a build writes later runs in the place of the copy too. The first
// build, which finds nothing there yet, says the same as the second one.
func TestSourceThatIsWrittenOverTheLibrary(test *testing.T) {
	test.Parallel()

	withSource := func(name string, want ...string) *replacement {
		return replacementIn(copyFolder, importOfCopy, want...).
			withFile(name, "/** @returns {Promise<void>} */\nexport const runForever = async () => {};\n").
			withOption(allowJavaScriptOption, true).withOption("checkJs", true).withOption("jsx", "react-jsx").
			withOption(outputOption, outputFolder)
	}

	checkReplacements(test, map[string]*replacement{
		"a source with the name of the script": withSource(copyFolder+"index.jsx", copyFolder+"index.jsx"+notOfTheLibrary),
		"a source with another name":           withSource(copyFolder + "round.jsx"),
	})
}

// A field "browser" counts for the files of its own package, so it can stand above the
// file that is imported and not above the importing one.
func TestFileForBrowsersInThePackageOfACopy(test *testing.T) {
	test.Parallel()

	const contracts = "contracts/"

	besideCopy := func(replaced string, want ...string) *replacement {
		return replacementIn(contracts+copyFolder, "export { runForever } from \"../contracts/copy/index.js\";\n", want...).
			withFile(contracts+fakeFile, fakeJavaScript).
			withFile(contracts+projectManifest, "{ \"browser\": { \""+replaced+"\": \"./"+fakeFile+"\" } }")
	}

	checkReplacements(test, map[string]*replacement{
		"for the copy":     besideCopy("./copy/index.js", contracts+projectManifest+notOfTheLibrary),
		"for another file": besideCopy("./copy/round.js"),
	})
}

// "import" loads index.mjs, and "require" index.js. A program can have both kinds of
// sources, so both files count for each import.
func TestJavaScriptOfTheLibraryForEachKindOfModule(test *testing.T) {
	test.Parallel()

	const nearModule = nearFolder + libraryModule

	near := func(want ...string) *replacement {
		return replacementIn(nearFolder, importOfLibrary, want...).withOption(moduleOption, moduleOfNode)
	}

	checkReplacements(test, map[string]*replacement{
		"another index.mjs": near(nearModule+notOfTheLibrary).withFile(nearModule, fakeJavaScript),
		"another index.mjs, an ES module": near(nearModule+notOfTheLibrary).withFile(nearModule, fakeJavaScript).
			withFile(projectManifest, "{ \"type\": \"module\" }"),
		"an unchanged copy, an ES module": near().withFile(projectManifest, "{ \"type\": \"module\" }"),
		"another target for import": near(nearFolder+projectManifest+notOfTheLibrary).
			withFile(nearFolder+fakeFile, fakeJavaScript).
			withFile(nearFolder+projectManifest, changedManifest(test, "\"./index.mjs\"", "\"./"+fakeFile+"\"")),
		"a copy with another index.mjs by its path": replacementIn(
			copyFolder, "export { runForever } from \"../copy/index.mjs\";\n", copyFolder+libraryModule+notOfTheLibrary,
		).withFile(copyFolder+libraryModule, fakeJavaScript),
		"an unchanged copy by the path of its ES module": replacementIn(
			copyFolder, "export { runForever } from \"../copy/index.mjs\";\n",
		),
	})
}

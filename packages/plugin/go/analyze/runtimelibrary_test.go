package analyze_test

import (
	"maps"
	"strings"
	"testing"

	"github.com/EggProject/easter-proven-ts/packages/plugin/go/settings"
)

// The library has JavaScript, and the plugin believes what it does without a
// proof. These tests put another file in its place in every way that leaves the
// declarations of the library as they are. They are no fixtures, because Git
// ignores a folder named node_modules, and a changed copy of the library would
// have to follow every change of it.

const (
	libraryScript = "index.js"
	libraryModule = "index.mjs"
	// The declarations of index.mjs.
	libraryModuleIndex = "index.d.mts"

	nearFolder   = "src/node_modules/" + settings.LibraryPackage + "/"
	copyFolder   = "copy/"
	fakeFile     = "fake.js"
	moduleOfNode = "nodenext"

	// The function that a project could put in the place of the one of the library.
	fakeJavaScript = "export const runForever = async () => { throw new Error(\"no round\"); };\n"

	importOfCopy       = "export { runForever } from \"../copy/index.js\";\n"
	importOfTheLibrary = "export { runForever } from \"" + settings.LibraryPackage + endOfImport

	// What the plugin says about other JavaScript in the place of the library.
	notOfTheLibrary = ", which does not belong to the library of this plugin"
)

// copyOfLibrary returns the files of the library in a folder of a project.
func copyOfLibrary(test *testing.T, folder string) map[string]string {
	test.Helper()

	files := map[string]string{}
	for _, name := range []string{
		libraryIndex, libraryModuleIndex, libraryInternal, libraryScript, libraryModule, projectManifest,
	} {
		files[folder+name] = libraryFile(test, name)
	}

	return files
}

// changedManifest is the package.json of the library with one text replaced.
func changedManifest(test *testing.T, old, replacing string) string {
	test.Helper()

	text := libraryFile(test, projectManifest)

	changed := strings.Replace(text, old, replacing, settings.EveryMatch)
	if changed == text {
		test.Fatalf("packages/types/package.json has no %s", old)
	}

	return changed
}

// replacedModule is a project whose source has one import, with a copy of the library
// in a folder and changed or added files. The unchanged library is in the folder
// node_modules of the project too.
type replacedModule struct {
	folder  string
	main    string
	files   map[string]string
	links   map[string]string
	options map[string]any
	want    []string
}

// replacementIn returns a project with an unchanged copy of the library in a
// folder, or without one, and the messages that the plugin has to print.
func replacementIn(folder, main string, want ...string) *replacedModule {
	return &replacedModule{folder: folder, main: main, files: nil, links: nil, options: nil, want: want}
}

func (one *replacedModule) withFile(name, text string) *replacedModule {
	files := map[string]string{name: text}
	maps.Copy(files, one.files)
	changed := *one
	changed.files = files

	return &changed
}

func (one *replacedModule) withLink(name, linked string) *replacedModule {
	changed := *one
	changed.links = map[string]string{name: linked}

	return &changed
}

func (one *replacedModule) withOption(name string, value any) *replacedModule {
	options := map[string]any{name: value}
	maps.Copy(options, one.options)
	changed := *one
	changed.options = options

	return &changed
}

// allFiles returns the text of every file of the project. A link stands in the
// place of the file with its name.
func (one *replacedModule) allFiles(test *testing.T) map[string]string {
	test.Helper()

	files := map[string]string{mainFile: one.main}
	if one.folder != "" {
		maps.Copy(files, copyOfLibrary(test, one.folder))
	}

	maps.Copy(files, one.files)

	for linked := range one.links {
		delete(files, linked)
	}

	return files
}

// checkReplacements analyses each project and compares the messages.
func checkReplacements(test *testing.T, replacements map[string]*replacedModule) {
	test.Helper()

	for name, one := range replacements {
		test.Run(name, func(test *testing.T) {
			test.Parallel()

			expectMessages(test, analyzeProject(test, temporaryProject{
				files: one.allFiles(test), links: one.links, options: one.options,
				roots: []string{mainFile}, exclude: nil,
			}), one.want...)
		})
	}
}

func TestJavaScriptOfAnInstalledLibrary(test *testing.T) {
	test.Parallel()

	const (
		library       = "\"" + settings.LibraryPackage + "\""
		nearScript    = nearFolder + libraryScript
		nearManifest  = nearFolder + projectManifest
		writtenFolder = "dist/" + nearFolder
		target        = "\"default\": \"./index.js\""
		fakeTarget    = "\"default\": \"./" + fakeFile + "\""
	)

	unchanged := replacementIn(nearFolder, importOfTheLibrary)
	changed := func(main string, want ...string) *replacedModule {
		return replacementIn(nearFolder, main, want...).withFile(nearScript, fakeJavaScript)
	}
	leadsAway := func(old, leading string) *replacedModule {
		return replacementIn(nearFolder, importOfTheLibrary, projectManifest+notOfTheLibrary).
			withFile(nearFolder+fakeFile, fakeJavaScript).
			withFile(nearManifest, changedManifest(test, old, leading))
	}

	checkReplacements(test, map[string]*replacedModule{
		"the linked library": replacementIn("", importOfTheLibrary),
		"an installed copy":  unchanged,
		"a copy of another version": unchanged.withFile(
			nearManifest, changedManifest(test, settings.PluginVersion, "1.2.3"),
		),
		"another index.js":            changed(importOfTheLibrary, libraryScript+notOfTheLibrary),
		"another index.js, all names": changed("export * from "+library+";\n", libraryScript+notOfTheLibrary),
		"another index.js, import()": changed(
			"export const library: Promise<unknown> = import("+library+");\n", libraryScript+notOfTheLibrary,
		),
		"another index.js, require()": changed(
			"import library = require("+library+");\nexport { library };\n", libraryScript+notOfTheLibrary,
		),
		"another index.js, require() in JavaScript": changed(
			"import \"./entry.js\";\n", nearScript+notOfTheLibrary, "runForever is used as a value here",
		).withFile("src/entry.js", "const library = require("+library+");\nexports.run = library.runForever;\n").
			withOption(allowJavaScriptOption, true).withOption("checkJs", true).withOption(outputOption, outputFolder),
		"another index.js, only a type": changed("export type { PositiveNumber } from " + library + ";\n"),
		"index.js is a link": replacementIn(nearFolder, importOfTheLibrary, libraryScript+notOfTheLibrary).
			withFile(fakeFile, fakeJavaScript).withLink(nearScript, fakeFile),
		"another target in exports":    leadsAway(target, fakeTarget),
		"another condition in exports": leadsAway(target, "\"browser\": \"./"+fakeFile+"\", "+target),
		"main in place of exports":     leadsAway("\"exports\"", "\"main\": \"./"+fakeFile+"\", \"other\""),
		"a file for browsers": leadsAway(
			"\"license\"", "\"browser\": { \"./index.js\": \"./"+fakeFile+"\" }, \"license\"",
		),
		"another copy beside the output": replacementIn(
			writtenFolder, importOfTheLibrary, writtenFolder+libraryScript+notOfTheLibrary,
		).withFile(writtenFolder+libraryScript, fakeJavaScript).withOption(outputOption, outputFolder),
		"a link to a changed copy, with links kept": replacementIn(
			copyFolder, importOfTheLibrary, libraryScript+notOfTheLibrary,
		).withFile(copyFolder+libraryScript, fakeJavaScript).
			withLink("src/node_modules/"+settings.LibraryPackage, "copy").withOption("preserveSymlinks", true),
	})
}

// Bundlers follow "browser" in the package.json of the project.
func TestFileForBrowsersInPlaceOfTheLibrary(test *testing.T) {
	test.Parallel()

	checkReplacements(test, map[string]*replacedModule{
		"a file for browsers in the package.json of the project": replacementIn(
			"", importOfTheLibrary, projectManifest+notOfTheLibrary,
		).withFile(fakeFile, fakeJavaScript).withFile(
			projectManifest, "{ \"browser\": { \""+settings.LibraryPackage+"\": \"./"+fakeFile+"\" } }",
		),
		"a file for browsers in place of an unchanged copy": replacementIn(
			copyFolder, importOfCopy, projectManifest+notOfTheLibrary,
		).withFile(fakeFile, fakeJavaScript).withFile(
			projectManifest, "{ \"browser\": { \"./copy/index\": \"./"+fakeFile+"\" } }",
		),
		"a file for browsers in place of another package": replacementIn("", importOfTheLibrary).
			withFile(projectManifest, "{ \"browser\": { \"shop\": false } }"),
	})
}

func TestJavaScriptOfTheLibraryByAnotherWay(test *testing.T) {
	test.Parallel()

	const (
		importOfEntry = "export { runForever } from \"#forever\";\n"
		aliasFolder   = "node_modules/forever/"
		copiedScript  = copyFolder + libraryScript
	)

	pathsTo := func(target string) map[string]any {
		return map[string]any{settings.LibraryPackage: []string{target}}
	}
	entry := func(runs string, want ...string) *replacedModule {
		return replacementIn("", importOfEntry, want...).withFile(fakeFile, fakeJavaScript).
			withOption(moduleOption, "nodenext").
			withFile(projectManifest, "{ \"imports\": { \"#forever\": { \"types\": \""+settings.LibraryPackage+
				"\", \"default\": \""+runs+"\" } } }")
	}

	checkReplacements(test, map[string]*replacedModule{
		"paths to a copy with another index.js": replacementIn(
			copyFolder, importOfTheLibrary, copiedScript+notOfTheLibrary,
		).withFile(copiedScript, fakeJavaScript).withOption(pathsOption, pathsTo("./copy/index.d.ts")),
		"paths past an installed copy with another index.js": replacementIn(
			nearFolder, importOfTheLibrary, nearFolder+libraryScript+notOfTheLibrary,
		).withFile(nearFolder+libraryScript, fakeJavaScript).
			withOption(pathsOption, pathsTo("./node_modules/"+settings.LibraryPackage)),
		"a copy with another index.js by its path": replacementIn(
			copyFolder, importOfCopy, copiedScript+notOfTheLibrary,
		).withFile(copiedScript, fakeJavaScript),
		"an unchanged copy by its path": replacementIn(copyFolder, importOfCopy),
		"a path without its extension": replacementIn(
			copyFolder, "export { runForever } from \"../copy/index\";\n", "../copy/index"+notOfTheLibrary,
		).withFile(copyFolder+"index.mjs", fakeJavaScript),
		"an installed copy with another index.js by its path": replacementIn(
			nearFolder, "export { runForever } from \"./node_modules/"+settings.LibraryPackage+"/index.js\";\n",
			libraryScript+notOfTheLibrary,
		).withFile(nearFolder+libraryScript, fakeJavaScript),
		"an installed copy under another name": replacementIn(
			aliasFolder, "export { runForever } from \"forever\";\n", aliasFolder+libraryScript+notOfTheLibrary,
		).withFile(aliasFolder+libraryScript, fakeJavaScript),
		"an entry of imports for the library":               entry(settings.LibraryPackage),
		"an entry of imports for a file":                    entry("./"+fakeFile, fakeFile+notOfTheLibrary),
		"an entry of imports for a data address":            entry("data:text/css,", "data:text/css,"+notOfTheLibrary),
		"an entry of imports for a package that is missing": entry("forever", "forever"+notOfTheLibrary),
		"a project with the name of the library": replacementIn(
			copyFolder, importOfTheLibrary, projectManifest+notOfTheLibrary,
		).withFile(fakeFile, fakeJavaScript).withOption(moduleOption, "nodenext").
			withFile(projectManifest, "{ \"name\": \""+settings.LibraryPackage+"\", \"exports\": { \".\": "+
				"{ \"types\": \"./copy/index.d.ts\", \"default\": \"./"+fakeFile+"\" } } }"),
	})
}

// TypeScript keeps one file for two copies with the same version, so it reads
// only the declarations of the first one.
func TestJavaScriptOfASecondCopyOfTheLibrary(test *testing.T) {
	test.Parallel()

	const (
		inFolder     = "/node_modules/" + settings.LibraryPackage + "/"
		firstSource  = "one/main.ts"
		secondSource = secondFolder + "/main.ts"
	)

	files := copyOfLibrary(test, "one"+inFolder)
	maps.Copy(files, copyOfLibrary(test, secondFolder+inFolder))
	files[secondFolder+inFolder+libraryScript] = fakeJavaScript
	files[firstSource] = importOfTheLibrary
	files[secondSource] = importOfTheLibrary

	expectMessages(test, analyzeProject(test, temporaryProject{
		files: files, links: nil, options: nil, roots: []string{firstSource, secondSource}, exclude: nil,
	}), secondFolder+inFolder+libraryScript+notOfTheLibrary)
}

func TestValueOfTheLibraryFromElsewhere(test *testing.T) {
	test.Parallel()

	const (
		shopManifest  = "node_modules/shop/package.json"
		shopIndex     = "node_modules/shop/index.d.ts"
		shopScript    = "node_modules/shop/index.js"
		importOfShop  = "export { runForever } from \"shop\";\n"
		again         = " of the library again, and nobody reads the JavaScript"
		functionAgain = "runForever" + again
		addition      = "adds to the library"

		everything        = "export * from \"" + settings.LibraryPackage + "\";"
		everythingAndMore = everything + "\nexport declare const count: number;\n"
	)

	shop := func(main, declarations string, want ...string) *replacedModule {
		return replacementIn("", main, want...).withFile(shopIndex, declarations).withFile(shopScript, fakeJavaScript).
			withFile(shopManifest, "{ \"name\": \"shop\", \"version\": \"1.0.0\", \"types\": \"index.d.ts\" }")
	}
	ambient := func(main string, want ...string) *replacedModule {
		return replacementIn("", "/// <reference path=\"./forever.d.ts\" />\n"+main, want...).
			withFile("src/forever.d.ts", "declare module \"forever\" { "+everything+" }\n")
	}
	added := func(declaration string) *replacedModule {
		return replacementIn("", importOfTheLibrary+"declare module \""+settings.LibraryPackage+"\" {\n"+
			declaration+"\n}\n", addition)
	}

	checkReplacements(test, map[string]*replacedModule{
		"a package that exports it again": shop(importOfShop, importOfTheLibrary, functionAgain),
		"a package that exports everything under a name": shop(
			"export { library } from \"shop\";\n",
			"export * as library from \""+settings.LibraryPackage+endOfImport, "everything"+again,
		),
		"a package that is the whole library": shop(
			importOfShop, "import library = require(\""+settings.LibraryPackage+"\");\nexport = library;\n",
			functionAgain,
		),
		"a declare module that exports it again": ambient("export { runForever } from \"forever\";\n", functionAgain),
		"a type of a declare module":             ambient("export type { PositiveNumber } from \"forever\";\n"),
		"another value of a package that exports everything": shop(
			"export { count } from \"shop\";\n", everythingAndMore,
		),
		"another value of the namespace of such a package": shop(
			"import * as shop from \"shop\";\nexport const price: number = shop.count;\n", everythingAndMore,
		),
		"such a package, run for its effect": shop("import \"shop\";\nexport {};\n", everythingAndMore),
		"JavaScript of a package that TypeScript reads": replacementIn("", importOfShop, functionAgain).
			withFile(shopScript, importOfTheLibrary).
			withFile(shopManifest, "{ \"name\": \"shop\", \"main\": \"index.js\" }").
			withOption(allowJavaScriptOption, true).withOption(moduleDepthOption, deepestModule),
		"a package that uses only its types": shop(
			"export { count } from \"shop\";\n",
			"import type { PositiveNumber } from \""+settings.LibraryPackage+endOfImport+
				"export declare const count: PositiveNumber;\n",
		),
		"another overload in a declare module": added("  export function runForever(round: () => void): number;"),
		"another name in a declare module":     added("  export const lowest: number;"),
	})
}

// The plugin gives TypeScript a new text only for a file with checks, so a file
// that is not in the result is compiled as it is written. The fixture
// termination-run-forever-runtime compares the JavaScript.
func TestRunForeverAddsNothingToItsCaller(test *testing.T) {
	test.Parallel()

	messages, result := runProject(test, temporaryProject{
		files: map[string]string{mainFile: "import { runForever } from \"" + settings.LibraryPackage + endOfImport +
			"declare function next(): Promise<void>;\n" +
			"export function start(): Promise<never> {\n" +
			"  return runForever(async (): Promise<void> => { await next(); });\n}\n"},
		links: nil, options: nil, roots: []string{mainFile}, exclude: nil,
	})

	// The function next has no body, so nothing shows that its call ends or that its Promise settles.
	expectMessages(test, messages, "Not proven that (anonymous function) goes on after this await",
		notProvenEnd("next()"))

	if len(result.Rewritten) != settings.EmptyLength {
		test.Errorf("the plugin changed the file: %v", result.Rewritten)
	}
}

// An import of the library asks the same list of places as one of any installed package
// (importedplaces.go): a field of a package.json that no tool reads by itself, a
// configuration nearer to the source, XX// name of a module of Node.js.
func TestPlacesOfEveryPackageCountForTheLibrary(test *testing.T) {
	test.Parallel()

	const (
		ofAnotherPackage = " is JavaScript that this import runs"
		besideFolder     = "node_modules/" + settings.LibraryPackage + ".js"
		closedFields     = "\" } }"
		nearer           = "{ \"compilerOptions\": { \"paths\": { \"" + settings.LibraryPackage + "\": [\"../"
	)

	toLibrary := func(want ...string) *replacedModule {
		return replacementIn("", importOfTheLibrary, want...).withFile(fakeFile, fakeJavaScript)
	}

	checkReplacements(test, map[string]*replacedModule{
		"a field that a setting of a tool names": toLibrary(fakeFile+ofAnotherPackage).withFile(
			projectManifest, "{ \"shop\": { \""+settings.LibraryPackage+"\": \"./"+fakeFile+closedFields,
		),
		"paths in a nearer configuration": toLibrary(fakeFile+notOfTheLibrary).
			withFile("src/tsconfig.json", nearer+fakeFile+"\"] } } }"),
		"paths in a nearer configuration to nothing": toLibrary().
			withFile("src/tsconfig.json", nearer+"missing.js\"] } } }"),
		"a link beside the folder of the package": toLibrary(fakeFile+ofAnotherPackage).
			withLink(besideFolder, fakeFile),
		"a script with an extension of one tool beside a copy": replacementIn(
			copyFolder, importOfCopy, "copy/index.es6"+notOfTheLibrary,
		).withFile("copy/index.es6", fakeJavaScript),
		"a copy under the name of a module of Node.js": replacementIn(
			copyFolder, "export { runForever } from \"assert\";\n",
			"a runner has a module of its own with the name \"assert\"",
		).withOption(pathsOption, map[string]any{"assert": []string{"./" + copiedIndex}}),
	})
}

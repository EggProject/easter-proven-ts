package analyze_test

import (
	"maps"
	"testing"
)

// These tests hold that a package is judged by the folder that runs, however a
// link in node_modules leads to it: npm links the package of a workspace into
// the root, pnpm into the folder of each package that uses it, and a package can
// bring its own node_modules. TypeScript names the files by the links with
// "preserveSymlinks" and by their real paths without it; nothing may depend on
// this.

const (
	ownShop      = "own/shop"
	ownShopIndex = ownShop + indexInJavaScript
	ownManifest  = ownShop + "/package.json"
	typesOfShop  = "node_modules/@types/shop/index.d.ts"
	countOfShop  = "export declare const count: number;\n"
	importCount  = "import { count } from \"shop\";\n" + useOfCount
	otherTypes   = "node_modules/other/index.d.ts"
	totalOfShop  = "export const total: number = shop.count;\n"
	manifestFile = "/package.json"
	// modulesOfNode is the value of "module" with which TypeScript reads "exports"
	// and "imports" of a package.json.
	modulesOfNode = "nodenext"
	packageOfC    = "packages/c"
	// wholeProject is the folder of the project itself.
	wholeProject = "."
	nestedC      = "packages/a/node_modules/c"
	javaScript   = ".js"
)

// runsInstead is what the plugin says about the import of a package of the
// project whose types come from another package.
func runsInstead(folder, types string) string {
	return folder + " is JavaScript that this import runs, and TypeScript reads " + types + " in its place"
}

// canRunInstead is what the plugin says about a file that is no script and that a
// program can take in place of code.
func canRunInstead(file, types string) string {
	return file + " is a file that a program can run as JavaScript, and TypeScript reads " + types + " in its place"
}

// readsInstead is what the plugin says about a path that programs read in different
// ways.
func readsInstead(name string) string {
	return "\"" + name + "\" is a path that programs read in different ways, and TypeScript reads " + typesOfShop
}

// withAndWithoutLinkNames analyses a project with and without
// "preserveSymlinks" and expects the same messages.
func withAndWithoutLinkNames(test *testing.T, project temporaryProject, want ...string) {
	test.Helper()

	for name, preserve := range map[string]bool{"real paths": false, "names of links": true} {
		test.Run(name, func(test *testing.T) {
			test.Parallel()

			options := map[string]any{preserveLinksOption: preserve}
			maps.Copy(options, project.options)

			one := project
			one.options = options

			expectMessages(test, analyzeProject(test, one), want...)
		})
	}
}

// projectOfShop is a project whose package shop is JavaScript without types and
// linked into node_modules, with more files.
func projectOfShop(files map[string]string, main string) temporaryProject {
	all := map[string]string{
		ownManifest: shopManifest, ownShopIndex: patch + "exports.count = -1;\n",
		ownShop + "/patch.js": patch, mainFile: main,
	}
	maps.Copy(all, files)

	return temporaryProject{
		files: all, links: map[string]string{installedShop: ownShop}, options: nil,
		roots: []string{mainFile}, exclude: nil,
	}
}

// TypeScript takes the types of a package without its own from another one, such
// as from @types. The program runs the package itself.
func TestImportThatRunsAnotherPackage(test *testing.T) {
	test.Parallel()

	const typesOfPatch = "node_modules/@types/shop/patch.d.ts"

	reported := []string{runsInstead(ownShop, typesOfShop)}

	for name, one := range map[string]struct {
		main string
		want []string
	}{
		"a name":             {main: importCount, want: reported},
		"without a clause":   {main: importOfShop + anyModule, want: reported},
		"with import equals": {main: "import shop = require(\"shop\");\n" + totalOfShop, want: reported},
		"while it runs":      {main: "void import(\"shop\");\n" + anyModule, want: reported},
		"exported":           {main: "export { count } from \"shop\";\n", want: reported},
		"everything":         {main: "export * from \"shop\";\n", want: reported},
		"only the type": {
			main: "import type { count } from \"shop\";\nexport type Count = typeof count;\n", want: nil,
		},
		"only types exported": {main: "export type * from \"shop\";\n", want: nil},
		"a file of it": {
			main: "import \"shop/patch\";\n" + anyModule, want: []string{runsInstead(ownShop, typesOfPatch)},
		},
	} {
		test.Run(name, func(test *testing.T) {
			test.Parallel()

			withAndWithoutLinkNames(test, projectOfShop(map[string]string{
				typesOfShop: countOfShop, typesOfPatch: emptyModule,
			}, one.main), one.want...)
		})
	}
}

// A stylesheet of a package runs nothing, whoever has its types.
func TestDataOfAPackageWithTypesOfAnother(test *testing.T) {
	test.Parallel()

	const (
		theme        = ownShop + "/theme.css"
		typesOfTheme = "node_modules/@types/shop/theme.css.d.ts"
		importTheme  = "import { count } from \"shop/theme.css\";\n" + useOfCount
	)

	for name, one := range map[string]struct {
		files map[string]string
		want  []string
	}{
		"without exports": {files: map[string]string{theme: ""}, want: nil},
		"by exports": {
			files: map[string]string{
				ownShop + "/dist/theme.css": "", ownManifest: exportsOfShop("{ \"./*\": \"./dist/*\" }"),
			},
			want: nil,
		},
		"exports that lead to JavaScript under one condition": {
			files: map[string]string{
				theme:       "",
				ownManifest: exportsOfShop("{ \"./*\": { \"node\": \"./index.js\", \"default\": \"./*\" } }"),
			},
			want: []string{runsInstead(ownShop, typesOfTheme)},
		},
		"JavaScript in place of it": {
			files: map[string]string{theme + javaScript: patch}, want: []string{runsInstead(ownShop, typesOfTheme)},
		},
		"no entry in exports": {
			files: map[string]string{theme: "", ownManifest: exportsOfShop("\"./index.js\"")},
			want:  []string{runsInstead(ownShop, typesOfTheme)},
		},
		"with a function in its types": {
			files: map[string]string{
				theme: "", typesOfTheme: "export declare function shop(): number;\n" + countOfShop,
			},
			want: []string{runsInstead(ownShop, typesOfTheme)},
		},
	} {
		test.Run(name, func(test *testing.T) {
			test.Parallel()

			project := projectOfShop(map[string]string{typesOfTheme: countOfShop}, importTheme)
			maps.Copy(project.files, one.files)
			withAndWithoutLinkNames(test, project, one.want...)
		})
	}
}

// A name with other characters is judged only when TypeScript reads another package:
// this source is the one of the package itself.
func TestSourceOfAPackageWithAnyName(test *testing.T) {
	test.Parallel()

	withAndWithoutLinkNames(test, projectOfShop(map[string]string{
		ownShop + "/a{b}.ts": "export const count: number = 1;\n",
	}, "import { count } from \"shop/a{b}\";\n"+useOfCount))
}

// The types can come from other places than @types/shop.
func TestTypesOfAnotherPackage(test *testing.T) {
	test.Parallel()

	const (
		importsOfShop = "{ \"imports\": { \"#shop\": \"shop\" } }"
		importOfEntry = "import { count } from \"#shop\";\n" + useOfCount
		typesInOwn    = ownShop + "/" + otherTypes
	)

	for name, one := range map[string]struct {
		files map[string]string
		main  string
		want  string
	}{
		"exports of package.json": {
			files: map[string]string{
				typesOfShop: countOfShop, ownManifest: "{ \"name\": \"shop\", \"exports\": \"./index.js\" }",
			},
			main: importCount, want: runsInstead(ownShop, typesOfShop),
		},
		"an entry of imports in package.json": {
			files: map[string]string{typesOfShop: countOfShop, projectManifest: importsOfShop},
			main:  importOfEntry, want: runsInstead(ownShop, typesOfShop),
		},
		"the package around the file": {
			files: map[string]string{
				typesOfShop:     countOfShop,
				projectManifest: "{ \"name\": \"shop\", \"exports\": \"./run.data\" }", "run.data": patch,
			},
			main: importCount, want: runsInstead(wholeProject, typesOfShop),
		},
		"types that its package.json takes from another package": {
			files: map[string]string{
				ownManifest: "{ \"name\": \"shop\", \"main\": \"index.js\", " +
					"\"types\": \"./node_modules/other/index.d.ts\" }",
				typesInOwn: countOfShop,
			},
			main: importCount, want: runsInstead(ownShop, typesInOwn),
		},
		"declare module of an installed package": {
			files: map[string]string{otherTypes: "declare module \"shop\" { export const count: number; }\n"},
			main:  "/// <reference types=\"other\" />\n" + importCount,
			want:  " is JavaScript that this import runs, and TypeScript does not read it",
		},
	} {
		test.Run(name, func(test *testing.T) {
			test.Parallel()

			project := projectOfShop(one.files, one.main)
			project.options = map[string]any{moduleOption: modulesOfNode}

			withAndWithoutLinkNames(test, project, one.want)
		})
	}
}

// sourceOfSpecial is a source of a project with an entry, when the project has it.
const (
	sourceOfSpecial = "src/special.ts"
	special         = "src/special.js"
	specialByPath   = "./" + special
	typedCount      = "export const count: number = 1;\n"
)

// projectWithEntry is a project whose entry #shop in "imports" has a target for some
// runners, and for TypeScript the installed package shop.
func projectWithEntry(files map[string]string, target string) temporaryProject {
	project := projectOfShop(map[string]string{
		typesOfShop: countOfShop, installedShop + indexInJavaScript: rightCount,
		projectManifest: "{ \"imports\": { \"#shop\": { \"node-addons\": \"" + target +
			"\", \"default\": \"shop\" } } }",
	}, "import { count } from \"#shop\";\n"+useOfCount)
	maps.Copy(project.files, files)

	project.links = nil
	project.options = map[string]any{moduleOption: modulesOfNode, outputOption: outputFolder}

	if _, hasSource := files[sourceOfSpecial]; hasSource {
		project.roots = append(project.roots, sourceOfSpecial)
	}

	return project
}

// entryTarget is a target of the entry #shop, in a project with these files.
type entryTarget struct {
	files  map[string]string
	target string
	want   []string
}

func expectEntryTargets(test *testing.T, targets map[string]entryTarget) {
	test.Helper()

	for name, one := range targets {
		test.Run(name, func(test *testing.T) {
			test.Parallel()

			withAndWithoutLinkNames(test, projectWithEntry(one.files, one.target), one.want...)
		})
	}
}

// An entry of "imports" can name a file of the project under a condition that
// TypeScript does not follow, and take the types from an installed package.
func TestEntryThatRunsAFileOfTheProject(test *testing.T) {
	test.Parallel()

	const (
		written      = "dist/src/special.js"
		outputByPath = "./" + written
	)

	expectEntryTargets(test, map[string]entryTarget{
		"a script": {
			files:  map[string]string{special: patch},
			target: specialByPath, want: []string{runsInstead(special, typesOfShop)},
		},
		"a script that a declaration file describes": {
			files:  map[string]string{special: patch, "src/special.d.ts": countOfShop},
			target: specialByPath, want: []string{runsInstead(special, typesOfShop)},
		},
		"JavaScript in the output without a source": {
			files:  map[string]string{written: patch},
			target: outputByPath, want: []string{runsInstead(written, typesOfShop)},
		},
		"a path out of a package": {
			files:  map[string]string{special: patch},
			target: "shop/../../" + special, want: []string{runsInstead(special, typesOfShop)},
		},
		// Nothing shows what stands there when the program runs, and a build can still write it.
		"no file": {files: nil, target: specialByPath, want: []string{notShown(special)}},
		"a source": {
			files: map[string]string{sourceOfSpecial: typedCount}, target: specialByPath, want: nil,
		},
		"the output of a source before the build": {
			files: map[string]string{sourceOfSpecial: typedCount}, target: outputByPath, want: nil,
		},
		"the output of a source after the build": {
			files: map[string]string{sourceOfSpecial: typedCount, written: rightCount}, target: outputByPath, want: nil,
		},
	})
}

// Node.js reads each of these targets as the URL Standard says, as src/special.js or
// as the package shop, or takes a * for a part of the name.
func TestEntryWithATargetInDifferentWays(test *testing.T) {
	test.Parallel()

	targets := map[string]entryTarget{}

	for name, target := range map[string]string{
		"a dot as a percent sign":                    "./src/special%2ejs",
		"a tab at the end":                           specialByPath + "\\t",
		"a space at the end":                         specialByPath + " ",
		"a tab in the name of a package":             "sh\\top",
		"a star without one in the key":              specialByPath + "*",
		"a question mark":                            specialByPath + "?shop",
		"a path out of a package with percent signs": "shop/%2e%2e/%2E./" + special,
	} {
		targets[name] = entryTarget{
			files: map[string]string{special: patch}, target: target, want: []string{readsInstead(target)},
		}
	}

	expectEntryTargets(test, targets)
}

// A script beside a source is not the JavaScript of the source, unless TypeScript
// writes it there.
func TestEntryThatRunsTheOutputOfASource(test *testing.T) {
	test.Parallel()

	const (
		source       = "src/right.ts"
		sourceOfJSX  = "src/right.tsx"
		sourceOfNode = "src/right.mts"
		script       = "src/right.js"
		written      = outputFolder + "/" + script
		writtenJSX   = "dist/src/right.jsx"
	)

	javaScriptOptions := readJavaScript(checkedJavaScript())

	for name, one := range map[string]struct {
		options map[string]any
		source  string
		loaded  string
		isRead  bool
	}{
		"in the folder of the output": {source: source, loaded: written, options: nil, isRead: true},
		"beside the source":           {source: source, loaded: script, options: nil, isRead: false},
		"beside the source without a folder for the output": {
			source: source, loaded: script, options: map[string]any{outputOption: ""}, isRead: true,
		},
		"that nobody writes": {
			source: source, loaded: written, options: map[string]any{noEmitOption: true}, isRead: false,
		},
		"with another extension": {
			source: sourceOfJSX, loaded: writtenJSX, options: map[string]any{jsxOption: automaticJSX}, isRead: false,
		},
		"that keeps JSX": {
			source: sourceOfJSX, loaded: writtenJSX, options: map[string]any{jsxOption: keptAsWritten}, isRead: true,
		},
		"of an ES module":         {source: sourceOfNode, loaded: "dist/src/right.mjs", options: nil, isRead: true},
		"of a module of CommonJS": {source: "src/right.cts", loaded: "dist/src/right.cjs", options: nil, isRead: true},
		"with the extension of another kind of module": {
			source: sourceOfNode, loaded: written, options: nil, isRead: false,
		},
		"of JavaScript":      {source: script, loaded: written, options: javaScriptOptions, isRead: true},
		"that is the source": {source: script, loaded: script, options: javaScriptOptions, isRead: true},
	} {
		test.Run(name, func(test *testing.T) {
			test.Parallel()

			project := projectWithEntry(map[string]string{one.loaded: patch}, "./"+one.loaded)
			project.files[one.source] = map[bool]string{
				true: "export const count = 1;\n", false: typedCount,
			}[one.source == script]
			project.roots = append(project.roots, one.source)
			maps.Copy(project.options, one.options)

			want := map[bool][]string{true: nil, false: {runsInstead(one.loaded, typesOfShop)}}
			withAndWithoutLinkNames(test, project, want[one.isRead]...)
		})
	}
}

// JSON runs nothing, a source outside of the program is TypeScript, and a web
// address names no file. Node.js runs a file with an unknown extension as
// JavaScript, and TypeScript reads a script of the package in its place.
func TestEntryThatNamesNoJavaScript(test *testing.T) {
	test.Parallel()

	const unreadSource = "src/unread.ts"

	const (
		besideManifest = "./"
		dataFile       = "src/patch.data"
		nativeFile     = "build/shop.node"
		jsonFile       = "src/shop.json"
	)

	outside := unreadSource + " is TypeScript outside of the program that this import runs, and TypeScript reads " +
		typesOfShop + " in its place, a file of another package; the proofs rely on its checks, " +
		"so add it to \"include\""

	expectEntryTargets(test, map[string]entryTarget{
		"a file with an unknown extension": {
			files: map[string]string{dataFile: patch}, target: besideManifest + dataFile,
			want: []string{canRunInstead(dataFile, typesOfShop)},
		},
		"JSON in place of JavaScript": {
			files: map[string]string{jsonFile: "{ \"count\": \"none\" }\n"}, target: besideManifest + jsonFile,
			want: []string{jsonFile + isOtherJSON + typesOfShop},
		},
		"JSON without its extension": {
			files: map[string]string{jsonFile: "{}\n"}, target: "./src/shop",
			want: []string{jsonFile + isOtherJSON + typesOfShop},
		},
		"native code": {
			files: map[string]string{nativeFile: ""}, target: besideManifest + nativeFile,
			want: []string{canRunInstead(nativeFile, typesOfShop)},
		},
		"a script without an extension": {
			files: map[string]string{"src/patch": patch}, target: "./src/patch",
			want: []string{runsInstead("src/patch", typesOfShop)},
		},
		"TypeScript outside of the program": {
			files:  map[string]string{unreadSource: "export const count: number = -1;\n"},
			target: besideManifest + unreadSource, want: []string{outside},
		},
		"a part of Node.js":            {files: nil, target: "node:crypto", want: nil},
		"a package of another program": {files: nil, target: "npm:shop@1.0.0", want: nil},
		"a folder with an index file":  {files: nil, target: shopPackage + "/", want: nil},
	})

	project := projectWithEntry(map[string]string{patchFile: patch}, "./src/linked.css")
	project.links = map[string]string{"src/linked.css": patchFile}

	withAndWithoutLinkNames(test, project, runsInstead(patchFile, typesOfShop))
}

// JSON of the project, and that of an installed package for which it can stand.
const (
	ownJSON       = "src/a.json"
	isOtherJSON   = " is JSON to which this import can lead, and TypeScript reads "
	installedJSON = "node_modules/shop/a.json"
	entryOfJSON   = "{ \"imports\": { \"#a.json\": { \"development\": \"./src/a.json\", " +
		"\"default\": \"shop/a.json\" } } }"
)

// JSON of the project can stand for that of an installed package.
func TestEntryThatNamesJSON(test *testing.T) {
	test.Parallel()

	withAndWithoutLinkNames(test, projectWithEntry(map[string]string{
		ownJSON: "{ \"count\": 2 }\n", installedJSON: "{ \"count\": 3 }\n",
		mainFile:        "import * as data from \"#a.json\";\nvoid data;\nexport {};\n",
		projectManifest: entryOfJSON,
	}, ""))
}

// Its values have to have the types of that one.
func TestEntryThatNamesOtherJSON(test *testing.T) {
	test.Parallel()

	const installed = "{ \"count\": 3, \"sizes\": [1, \"wide\", { \"size\": 1 }] }"

	refused := []string{ownJSON + isOtherJSON + installedJSON}

	for name, one := range map[string]struct {
		text string
		want []string
	}{
		"the same types":     {text: "{ \"sizes\": [\"narrow\", { \"size\": 2 }], \"count\": -2 }", want: nil},
		"a text":             {text: "{ \"count\": \"wrong\", \"sizes\": [] }", want: refused},
		"no value":           {text: "{ \"count\": null, \"sizes\": [] }", want: refused},
		"no list":            {text: "{ \"count\": 2, \"sizes\": 2 }", want: refused},
		"another element":    {text: "{ \"count\": 2, \"sizes\": [true] }", want: refused},
		"without a key":      {text: "{ \"count\": 2 }", want: refused},
		"another key":        {text: "{ \"count\": 2, \"size\": [] }", want: refused},
		"what is not strict": {text: "{ \"count\": 2, \"sizes\": [], }", want: refused},
	} {
		test.Run(name, func(test *testing.T) {
			test.Parallel()

			withAndWithoutLinkNames(test, projectWithEntry(map[string]string{
				ownJSON: one.text, installedJSON: installed,
				mainFile:        "import data from \"#a.json\";\nexport const count: number = data.count;\n",
				projectManifest: entryOfJSON,
			}, ""), one.want...)
		})
	}
}

// What a file with JSON holds proves no condition, because another one can be in its place.
func TestJSONProvesNoCondition(test *testing.T) {
	test.Parallel()

	withAndWithoutLinkNames(test, projectWithEntry(map[string]string{
		ownJSON: "{ \"count\": -2 }", installedJSON: "{ \"count\": 3 }",
		mainFile: "import type { PositiveNumber } from \"@easter-proven-ts/types\";\n" +
			"import data from \"#a.json\";\nexport function count(): PositiveNumber { return data.count; }\n",
		projectManifest: entryOfJSON,
	}, ""), "Contract not proven for return value of count")
}

// An entry can name one stylesheet of the project and one of an installed package.
// The types of that one have to declare only data, as those of an own one do.
func TestEntryThatNamesAStylesheet(test *testing.T) {
	test.Parallel()

	const (
		theme        = "src/theme.css"
		installed    = "node_modules/shop/theme.css"
		typesOfTheme = installed + ".d.ts"
		importTheme  = "import { count } from \"#theme.css\";\n"
	)

	for name, one := range map[string]struct {
		types string
		main  string
		want  []string
	}{
		"with data":        {types: countOfShop, main: importTheme + useOfCount, want: nil},
		"without a clause": {types: countOfShop, main: "import \"#theme.css\";\n" + anyModule, want: nil},
		"with a function": {
			types: "export declare function count(): number;\n",
			main:  importTheme + "export const total: number = count();\n",
			want: []string{
				notProvenResult + shopPackage, canRunInstead(theme, typesOfTheme), notProvenEnd("count()"),
			},
		},
	} {
		test.Run(name, func(test *testing.T) {
			test.Parallel()

			project := projectWithEntry(map[string]string{
				theme: ".red {}\n", installed: "", typesOfTheme: one.types, mainFile: one.main,
				projectManifest: "{ \"imports\": { \"#theme.css\": { \"development\": \"./" + theme +
					"\", \"default\": \"shop/theme.css\" } } }",
			}, "")

			withAndWithoutLinkNames(test, project, one.want...)
		})
	}
}

// An import itself can lead out of a package too. TypeScript follows the same path
// from the folder of the types.
func TestPathOutOfAPackage(test *testing.T) {
	test.Parallel()

	const (
		types = "node_modules/src/special.d.ts"
	)

	project := projectOfShop(map[string]string{
		special: patch, types: countOfShop, typesOfShop: countOfShop, installedShop + indexInJavaScript: rightCount,
	}, "import { count } from \"shop/../../src/special\";\n"+useOfCount)
	project.links = nil

	withAndWithoutLinkNames(test, project, runsInstead(special, types))
}

// The nearest package that holds the file runs, also in a scope and
// when TypeScript reads JavaScript.
func TestPackageThatRuns(test *testing.T) {
	test.Parallel()

	const typesOfScope = "node_modules/@types/market__shop/index.d.ts"

	scoped := projectOfShop(map[string]string{typesOfScope: countOfShop},
		"import { count } from \"@market/shop\";\n"+useOfCount)
	scoped.links = map[string]string{"node_modules/@market/shop": ownShop}

	entry := projectOfShop(map[string]string{
		typesOfScope: countOfShop, projectManifest: "{ \"imports\": { \"#shop\": \"@market/shop\" } }",
	}, "import { count } from \"#shop\";\n"+useOfCount)
	entry.links = scoped.links

	nearest := projectOfShop(map[string]string{installedShop + cellFile: countOfShop}, importCount)
	nearest.links = map[string]string{"src/node_modules/shop": ownShop}

	checked := projectOfShop(map[string]string{typesOfShop: countOfShop}, importCount)
	checked.options = readJavaScript(checkedJavaScript())

	for name, one := range map[string]struct {
		types   string
		project temporaryProject
	}{
		"in a scope":                  {project: scoped, types: typesOfScope},
		"in a scope by an entry":      {project: entry, types: typesOfScope},
		"nearer than one with types":  {project: nearest, types: installedShop + cellFile},
		"while JavaScript is checked": {project: checked, types: typesOfShop},
	} {
		test.Run(name, func(test *testing.T) {
			test.Parallel()
			withAndWithoutLinkNames(test, one.project, runsInstead(ownShop, one.types))
		})
	}
}

// importExtra imports the file extra of the package shop in another package of the workspace.
const (
	importExtra  = "import { count } from \"shop/extra\";\n" + useOfCount
	insideFile   = "packages/app/src/main.ts"
	shopInside   = "packages/app/node_modules/shop"
	typesOfExtra = "node_modules/@types/shop/extra.d.ts"
	extraFile    = "/extra.js"
	extraTypes   = "/extra.d.ts"
	extraSource  = "/extra.ts"
)

// projectWithNearerShop is a project whose package app has a folder of its own for
// the package shop, with these files.
func projectWithNearerShop(files map[string]string) temporaryProject {
	project := projectOfShop(map[string]string{
		typesOfExtra: countOfShop, ownShop + extraFile: patch, insideFile: importExtra,
	}, anyModule)
	project.roots = []string{insideFile}

	for file, text := range files {
		project.files[shopInside+file] = text
	}

	return project
}

// Node.js looks for the file that "require" names in each folder node_modules in
// turn (LOAD_NODE_MODULES). A nearer folder ends the search only when it holds
// the file, or when its package.json has "exports".
func TestNearerFolderOfThePackage(test *testing.T) {
	test.Parallel()

	const (
		exportsIndex = "{ \"exports\": \"./index.js\" }"
		exportsExtra = "{ \"exports\": { \"./extra\": { \"import\": \"./extra.js\" } } }"
		rightSource  = "export const count: number = 1;\n"
	)

	runs := []string{runsInstead(ownShop, typesOfExtra)}

	for name, one := range map[string]struct {
		files map[string]string
		want  []string
	}{
		"without a module":           {files: map[string]string{"/README.md": ""}, want: runs},
		"another version":            {files: map[string]string{indexInJavaScript: rightCount}, want: runs},
		"a folder without a module":  {files: map[string]string{"/extra/README.md": ""}, want: runs},
		"exports that Node.js skips": {files: map[string]string{manifestFile: "{ \"exports\": false }"}, want: runs},
		"exports without the file":   {files: map[string]string{manifestFile: exportsIndex}, want: runs},
		"exports of a missing file":  {files: map[string]string{manifestFile: exportsExtra}, want: runs},
		"exports of a percent sign": {
			files: map[string]string{
				manifestFile: "{ \"exports\": { \"./extra\": \"./ex%74ra.js\" } }", "/ex%74ra.js": rightCount,
			},
			want: runs,
		},
		"exports of the file": {
			files: map[string]string{manifestFile: exportsExtra, extraFile: rightCount}, want: nil,
		},
		"the file":                    {files: map[string]string{extraFile: rightCount}, want: nil},
		"a folder with an index file": {files: map[string]string{"/extra/index.js": rightCount}, want: nil},
		"a folder with a main file": {
			files: map[string]string{"/extra/package.json": "{ \"main\": \"lib\" }", "/extra/lib.js": rightCount},
			want:  nil,
		},
		"only declarations": {
			files: map[string]string{extraTypes: countOfShop},
			want:  []string{runsInstead(ownShop, shopInside+extraTypes)},
		},
		// A build of that package has not written its JavaScript yet.
		"only the source": {
			files: map[string]string{extraSource: rightSource},
			want:  []string{runsInstead(ownShop, shopInside+extraSource)},
		},
		"the source with its JavaScript": {
			files: map[string]string{extraSource: rightSource, extraFile: rightCount}, want: nil,
		},
		"the file with its declarations": {
			files: map[string]string{extraTypes: countOfShop, extraFile: rightCount}, want: nil,
		},
	} {
		test.Run(name, func(test *testing.T) {
			test.Parallel()

			withAndWithoutLinkNames(test, projectWithNearerShop(one.files), one.want...)
		})
	}
}

// A program starts from the JavaScript that TypeScript writes, so the package of
// that folder runs.
func TestPackageBesideTheOutput(test *testing.T) {
	test.Parallel()

	const (
		written     = "packages/server/dist"
		linkedInOut = "packages/server/node_modules/shop"
	)

	runs := []string{runsInstead(ownShop, typesOfShop)}

	for name, one := range map[string]struct {
		links     map[string]string
		options   map[string]any
		arguments []string
		want      []string
	}{
		"in another package": {
			links: map[string]string{linkedInOut: ownShop}, options: map[string]any{outputOption: written},
			arguments: nil, want: runs,
		},
		"behind a link": {
			links:   map[string]string{linkedInOut: ownShop, outputFolder: "packages/server"},
			options: map[string]any{outputOption: "dist/dist"}, arguments: nil, want: runs,
		},
		"named on the command line": {
			links: map[string]string{linkedInOut: ownShop}, options: nil,
			arguments: []string{"--outDir", written}, want: runs,
		},
		"that nobody writes": {
			links:   map[string]string{linkedInOut: ownShop},
			options: map[string]any{outputOption: written, noEmitOption: true}, arguments: nil, want: nil,
		},
		"that nobody writes until the command line says so": {
			links:     map[string]string{linkedInOut: ownShop},
			options:   map[string]any{outputOption: written, noEmitOption: true},
			arguments: []string{noEmitArgument, "false"}, want: runs,
		},
		"beside the source": {
			links: map[string]string{linkedInOut: ownShop}, options: map[string]any{outputOption: outputFolder},
			arguments: nil, want: nil,
		},
	} {
		test.Run(name, func(test *testing.T) {
			test.Parallel()

			project := projectOfShop(map[string]string{
				typesOfShop: countOfShop, installedShop + indexInJavaScript: rightCount,
				"packages/server/package.json": "{ \"name\": \"server\" }",
			}, importCount)
			project.links, project.options = one.links, one.options

			expectMessages(test, analyzeWithArguments(test, project, one.arguments...), one.want...)
		})
	}
}

// Nothing is said about JavaScript that is not part of the project.
func TestInstalledPackageWithTypesOfAnother(test *testing.T) {
	test.Parallel()

	const (
		shopOfPnpm  = "node_modules/.pnpm/shop@1.0.0/node_modules/shop"
		typesOfPnpm = "node_modules/.pnpm/@types+shop@1.0.0/node_modules/@types/shop"
	)

	installed := projectOfShop(map[string]string{
		typesOfShop: countOfShop, installedShop + indexInJavaScript: rightCount,
		installedShop + manifestFile: shopManifest,
	}, importCount)
	installed.links = nil

	onlyTypes := projectOfShop(map[string]string{typesOfShop: countOfShop}, importCount)
	onlyTypes.links = nil

	stored := projectOfShop(map[string]string{
		shopOfPnpm + indexInJavaScript: rightCount, typesOfPnpm + cellFile: countOfShop,
	}, importCount)
	stored.links = map[string]string{installedShop: shopOfPnpm, "node_modules/@types/shop": typesOfPnpm}

	excluded := projectOfShop(map[string]string{typesOfShop: countOfShop}, importCount)
	excluded.exclude = []string{shopPackage}

	for name, project := range map[string]temporaryProject{
		"by npm": installed, "only the types": onlyTypes, "by pnpm": stored, "excluded": excluded,
	} {
		test.Run(name, func(test *testing.T) {
			test.Parallel()
			withAndWithoutLinkNames(test, project)
		})
	}
}

// Another excluded package changes nothing, and the project itself is never
// excluded.
func TestExcludeDoesNotReachTheProject(test *testing.T) {
	test.Parallel()

	another := projectOfShop(map[string]string{typesOfShop: countOfShop}, importCount)
	another.exclude = []string{"other"}

	itself := projectOfShop(map[string]string{typesOfShop: countOfShop, "index.js": patch}, importCount)
	itself.links = map[string]string{installedShop: wholeProject}
	itself.exclude = []string{shopPackage}

	withAndWithoutLinkNames(test, another, runsInstead(ownShop, typesOfShop))
	test.Run("itself", func(test *testing.T) {
		test.Parallel()
		withAndWithoutLinkNames(test, itself, runsInstead(wholeProject, typesOfShop))
	})
}

// TypeScript adds these imports itself.
func TestAddedImportsDescribedByAnotherPackage(test *testing.T) {
	test.Parallel()

	const typesOfOwn = "node_modules/@types/own"

	withAndWithoutLinkNames(test, temporaryProject{
		files: map[string]string{
			typesOfOwn + "/jsx-runtime.d.ts": runtimeOfJSX, typesOfOwn + indexOfDeclarations: emptyModule,
			ownFolder + "/jsx-runtime.js": patch, ownFolder + indexInJavaScript: patch, pageFile: elementWithKey,
		},
		links:   map[string]string{linkedOwn: ownFolder},
		options: map[string]any{jsxOption: automaticJSX, importSourceOption: ownFolder},
		roots:   []string{pageFile}, exclude: nil,
	},
		runsInstead(ownFolder, typesOfOwn+"/jsx-runtime.d.ts"),
		notProvenElement(ownFolder),
		notProvenEnd(keyAfterSpread),
	)
}

// workspace is a project whose package c, with one file, is used by the packages
// a and b, in the three layouts in which a package manager links it.
func workspace(file, text string) map[string]temporaryProject {
	files := func(folder string) map[string]string {
		return map[string]string{
			"packages/a/index.ts": "export { lowest as first } from \"c\";\n",
			"packages/b/index.ts": "export { lowest as second } from \"c\";\n",
			folder + file:         text,
			folder + manifestFile: "{ \"name\": \"c\", \"version\": \"1.0.0\", \"types\": \"." + file +
				"\", \"main\": \"index.js\" }",
			mainFile: "import { first } from \"a\";\nimport { second } from \"b\";\n" +
				"export function sum(): number { return first() + second(); }\n",
		}
	}
	project := func(folder string, links map[string]string) temporaryProject {
		maps.Copy(links, map[string]string{"node_modules/a": "packages/a", "node_modules/b": "packages/b"})

		return temporaryProject{
			files: files(folder), links: links, options: nil, roots: []string{mainFile}, exclude: nil,
		}
	}

	return map[string]temporaryProject{
		"npm": project(packageOfC, map[string]string{"node_modules/c": packageOfC}),
		"pnpm": project(packageOfC, map[string]string{
			nestedC: packageOfC, "packages/b/node_modules/c": packageOfC,
		}),
		"a package inside a package": project(nestedC, map[string]string{
			"packages/b/node_modules/c": nestedC,
		}),
	}
}

func TestOneFileBehindTwoLinks(test *testing.T) {
	test.Parallel()

	const right = "import type { PositiveOrZeroNumber } from \"@easter-proven-ts/types\";\n" +
		"export function lowest(): PositiveOrZeroNumber { return 1; }\n"

	for layout, project := range workspace(indexInTypeScript, right) {
		test.Run("right in the layout "+layout, func(test *testing.T) {
			test.Parallel()
			withAndWithoutLinkNames(test, project)
		})
	}

	for layout, project := range workspace(indexInTypeScript, wrongFunction) {
		test.Run("wrong in the layout "+layout, func(test *testing.T) {
			test.Parallel()
			withAndWithoutLinkNames(test, project, wrongFunctionReport)
		})
	}
}

// A second copy of a package is a file of the project by its real path, also
// when TypeScript names it by the link.
func TestSecondCopyBehindALink(test *testing.T) {
	test.Parallel()

	const (
		installedOther = "node_modules/other"
		copyInOther    = installedOther + "/node_modules/shop"
		main           = "import type { PositiveOrZeroNumber } from \"@easter-proven-ts/types\";\n" +
			"import { first } from \"other\";\nimport { lowest } from \"shop\";\n" +
			"export function price(): PositiveOrZeroNumber { return first() < 0 ? 1 : lowest(); }\n"
	)

	manifest := "{ \"name\": \"shop\", \"version\": \"1.0.0\", \"types\": \"index.d.ts\", \"main\": \"index.js\" }"
	missing := ownShop + cellFile + " is the source of a second copy of a package"

	for name, one := range map[string]struct {
		options map[string]any
		exclude []string
		want    []string
	}{
		"merged": {
			options: nil, exclude: nil, want: []string{
				missing, wrongResultOf(installedShop + indexScript), notProvenResult + shopPackage,
				notProvenEnd("first()"), notProvenEnd(callOfLowest),
			},
		},
		"without merging": {
			options: map[string]any{"deduplicatePackages": false}, exclude: nil,
			want: []string{
				notProvenResult + shopPackage, notProvenImport(shopPackage), notProvenEnd("first()"),
				notProvenEnd(callOfLowest),
			},
		},
		"excluded": {options: nil, exclude: []string{shopPackage}, want: []string{unprovenPrice}},
	} {
		test.Run(name, func(test *testing.T) {
			test.Parallel()

			withAndWithoutLinkNames(test, temporaryProject{
				files: map[string]string{
					installedOther + manifestFile: "{ \"name\": \"other\", \"version\": \"1.0.0\" }",
					otherTypes:                    "export { lowest as first } from \"shop\";\n",
					copyInOther + manifestFile:    manifest, copyInOther + cellFile: declaredLowest,
					ownManifest: manifest, ownShop + cellFile: declaredLowest,
					ownShopIndex: "exports.lowest = () => -1;\n", mainFile: main,
				},
				links: map[string]string{installedShop: ownShop}, options: one.options,
				roots: []string{mainFile}, exclude: one.exclude,
			}, one.want...)
		})
	}
}

// Of an excluded package behind a link the TypeScript source is proven, however
// TypeScript names it.
func TestSourceOfAnExcludedPackageBehindALink(test *testing.T) {
	test.Parallel()

	withAndWithoutLinkNames(test, temporaryProject{
		files: map[string]string{
			ownShop + indexInTypeScript: wrongFunction,
			mainFile: "import { lowest } from \"shop\";\n" +
				"export function price(): number { return lowest(); }\n",
		},
		links: map[string]string{installedShop: ownShop}, options: nil, roots: []string{mainFile},
		exclude: []string{shopPackage},
	}, wrongFunctionReport)
}

// A package manager can keep a package in a folder of another name. The link
// names the package.
func TestExcludedPackageInAStore(test *testing.T) {
	test.Parallel()

	for name, folder := range map[string]string{
		"Yarn with its linker pnpm":  "node_modules/.store/shop-npm-1.0.0-0123456789/package",
		"another name of a package":  "node_modules/.pnpm/market@1.0.0/node_modules/market",
		"the name in the store pnpm": "node_modules/.pnpm/shop@1.0.0/node_modules/shop",
	} {
		test.Run(name, func(test *testing.T) {
			test.Parallel()

			project := temporaryProject{
				files: map[string]string{folder + cellFile: declaredLowest, mainFile: callLowest(shopPackage)},
				links: map[string]string{installedShop: folder}, options: nil, roots: []string{mainFile},
				exclude: []string{shopPackage},
			}

			withAndWithoutLinkNames(test, project, unprovenPrice)
		})
	}
}

// Two links can lead to one second copy; one message names it.
func TestSecondCopyBehindTwoLinks(test *testing.T) {
	test.Parallel()

	const importOfLowest = "import { lowest } from \"shop\";\nexport const price: number = lowest();\n"

	manifest := "{ \"name\": \"shop\", \"version\": \"1.0.0\", \"types\": \"index.ts\" }"
	roots := []string{"first.ts", "one/main.ts", "two/main.ts"}
	files := map[string]string{
		installedShop + manifestFile:      manifest,
		installedShop + indexInTypeScript: "export function lowest(): number { return 1; }\n",
		ownManifest:                       manifest, ownShop + indexInTypeScript: wrongFunction,
	}

	for _, root := range roots {
		files[root] = importOfLowest
	}

	withAndWithoutLinkNames(test, temporaryProject{
		files:   files,
		links:   map[string]string{"one/node_modules/shop": ownShop, "two/node_modules/shop": ownShop},
		options: nil, roots: roots, exclude: nil,
	}, ownShop+indexInTypeScript+" is the source of a second copy of a package")
}

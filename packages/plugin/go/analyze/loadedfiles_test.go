package analyze_test

import (
	"maps"
	"strings"
	"testing"

	"github.com/EggProject/easter-proven-ts/packages/plugin/go/settings"
)

// These tests hold that an import counts as one of data only when it loads the
// file that the declaration file describes. Every other way leads to JavaScript.

const (
	dataFile     = "src/shop.data"
	namedData    = "src/shop.d.data.ts"
	declaredData = dataFile + ".d.ts"
	scriptOfData = dataFile + ".js"
	importedData = "./shop.data"
	patchFile    = "src/patch.js"
	// scriptInOutput is what a runner finds beside the JavaScript of the project.
	scriptInOutput = "dist/src/shop.data.js"

	dataInShop       = "shop/shop.data"
	ownData          = ownShop + "/shop.data"
	ownNamedData     = ownShop + "/shop.d.data.ts"
	ownDeclaredData  = ownData + ".d.ts"
	ownScriptOfData  = ownData + ".js"
	typesOfData      = "declare const shop: { readonly title: string };\nexport { shop };\n"
	manifestWithData = "{ \"name\": \"app\", \"exports\": { \"./*\": \"./src/*\" } }"
	namedByEntry     = "#data"
	entryOfFile      = "#shop.data"
	nameInPaths      = "@/shop.data"
	placesInSource   = "./src/*"
	placeOfData      = "./" + dataFile
	sourceFolder     = "src"
	generatedFolder  = "generated"
	generatedData    = generatedFolder + "/shop.data"
	generatedTypes   = generatedFolder + "/shop.d.data.ts"
	noEmitOption     = "noEmit"
	rootsOption      = "rootDirs"
	useOfShop        = "export function use(): void { void shop; }\n"
	startOfImport    = "import { shop } from \""
	resolutionOption = "moduleResolution"
	// With these two values TypeScript finds modules as Vite and webpack do.
	resolutionOfBundlers = "bundler"
	modulesOfBundlers    = "esnext"

	onlyData         = "\"./shop.data\""
	declaredFunction = "export function shop(): number;\n"
	meansData        = "when the import means src/shop.data, "
	byItsOwnName     = "import this file by its own name, as in "
)

// dataImport is an import of the value shop, in a project with more files and
// options. The folder own/shop is linked as the package shop.
type dataImport struct {
	files     map[string]string
	options   map[string]any
	specifier string
}

// expectDataImports analyses each project and expects what is reported for its
// import, or nothing.
func expectDataImports(test *testing.T, imports map[string]dataImport, reported ...func(specifier string) string) {
	test.Helper()

	for name, one := range imports {
		test.Run(name, func(test *testing.T) {
			test.Parallel()

			files := map[string]string{
				ownManifest: shopManifest, patchFile: patch,
				mainFile: startOfImport + one.specifier + endOfImport + useOfShop,
			}
			maps.Copy(files, one.files)

			options := map[string]any{moduleOption: modulesOfNode, arbitraryExtensionsOption: true}
			maps.Copy(options, one.options)

			want := make([]string, settings.EmptyLength, len(reported))
			for _, message := range reported {
				want = append(want, message(one.specifier))
			}

			withAndWithoutLinkNames(test, temporaryProject{
				files: files, links: map[string]string{installedShop: ownShop}, options: options,
				roots: []string{mainFile}, exclude: nil,
			}, want...)
		})
	}
}

// exportsOfShop is the package.json of the package shop with "exports".
func exportsOfShop(entries string) string {
	return "{ \"name\": \"shop\", \"exports\": " + entries + " }"
}

// pathsToData is an option "paths" for the names that start with @/.
func pathsToData(places ...string) map[string]any {
	return map[string]any{pathsOption: map[string]any{"@/*": places}}
}

func TestImportOfDataItself(test *testing.T) {
	test.Parallel()

	output := map[string]any{outputOption: outputFolder}

	expectDataImports(test, map[string]dataImport{
		"the file": {
			files: map[string]string{dataFile: "", namedData: typesOfData}, options: nil, specifier: importedData,
		},
		"with the other name of the declaration file": {
			files: map[string]string{dataFile: "", declaredData: typesOfData}, options: nil, specifier: importedData,
		},
		"in another folder of rootDirs": {
			files:   map[string]string{generatedData: "", generatedTypes: typesOfData},
			options: map[string]any{rootsOption: []string{sourceFolder, generatedFolder}}, specifier: importedData,
		},
		"with a copy in the folder of the output": {
			files:   map[string]string{dataFile: "", namedData: typesOfData, "dist/src/shop.data": ""},
			options: output, specifier: importedData,
		},
		"without a copy yet": {
			files: map[string]string{dataFile: "", namedData: typesOfData}, options: output, specifier: importedData,
		},
		"by an entry of imports": {
			files: map[string]string{
				dataFile: "", namedData: typesOfData, projectManifest: "{ \"imports\": { \"#*\": \"./src/*\" } }",
			},
			options: nil, specifier: entryOfFile,
		},
		"by paths": {
			files:   map[string]string{dataFile: "", declaredData: typesOfData},
			options: pathsToData("./other/*", placesInSource), specifier: nameInPaths,
		},
		// TypeScript puts the folder of the tsconfig.json in place of the variable, so
		// that the path is absolute.
		"by an absolute path in paths": {
			files:   map[string]string{dataFile: "", declaredData: typesOfData},
			options: pathsToData("${configDir}/src/*"), specifier: nameInPaths,
		},
	})
}

func TestImportOfDataOfAPackage(test *testing.T) {
	test.Parallel()

	expectDataImports(test, map[string]dataImport{
		"in a package": {
			files: map[string]string{ownData: "", ownDeclaredData: typesOfData}, options: nil, specifier: dataInShop,
		},
		"in a package beside a pattern of paths that finds nothing": {
			files:   map[string]string{ownData: "", ownDeclaredData: typesOfData},
			options: map[string]any{pathsOption: map[string]any{"*": []string{"./other/*"}}}, specifier: dataInShop,
		},
		"by its path in a package with exports for the package itself": {
			files: map[string]string{
				ownData: "", ownNamedData: typesOfData, ownManifest: exportsOfShop(onlyData),
			},
			options: nil, specifier: "../own/shop/shop.data",
		},
		"in the exports of a package": {
			files: map[string]string{
				ownShop + "/dist/shop.data": "", ownShop + "/dist/shop.d.data.ts": typesOfData,
				ownManifest: exportsOfShop("{ \"./shop.data\": \"./dist/shop.data\" }"),
			},
			options: nil, specifier: dataInShop,
		},
		"in the exports of a package that names the types": {
			files: map[string]string{
				ownData: "", ownDeclaredData: typesOfData,
				ownManifest: exportsOfShop("{ \"./*.data\": " +
					"{ \"types\": \"./*.data.d.ts\", \"default\": \"./*.data\" }, \"./private/*\": null }"),
			},
			options: nil, specifier: dataInShop,
		},
		"in the package around the file": {
			files:   map[string]string{dataFile: "", namedData: typesOfData, projectManifest: manifestWithData},
			options: nil, specifier: "app/shop.data",
		},
	})
}

// A * in "paths" follows the rule of TypeScript, and a folder of the output to
// which TypeScript writes no JavaScript does not count.
func TestImportOfDataByOptions(test *testing.T) {
	test.Parallel()

	expectDataImports(test, map[string]dataImport{
		"by paths with nothing in place of the *": {
			files:     map[string]string{dataFile: "", namedData: typesOfData},
			options:   map[string]any{pathsOption: map[string]any{"@/shop.data*": []string{"./src/shop.data*"}}},
			specifier: nameInPaths,
		},
		// TypeScript takes the first of two keys with the same text before the *.
		"by the first key of paths": {
			files: map[string]string{dataFile: "", namedData: typesOfData, "other/shop.data": patch},
			options: map[string]any{pathsOption: map[string]any{
				"@/*": []string{placesInSource}, "@/*.data": []string{"./other/*.data"},
			}},
			specifier: nameInPaths,
		},
		"beside a folder of the output that nobody writes": {
			files:   map[string]string{dataFile: "", namedData: typesOfData, scriptInOutput: patch},
			options: map[string]any{outputOption: outputFolder, noEmitOption: true}, specifier: importedData,
		},
		"beside a folder of the output with declarations alone": {
			files: map[string]string{dataFile: "", namedData: typesOfData, scriptInOutput: patch},
			options: map[string]any{
				outputOption: outputFolder, "declaration": true, "emitDeclarationOnly": true,
			},
			specifier: importedData,
		},
	})
}

// specialName is an import of an existing file whose name a runner or a bundler
// can read in another way.
func specialName(name string) dataImport {
	return dataImport{
		files:   map[string]string{"src/" + name: "", "src/" + name + ".d.ts": typesOfData},
		options: nil, specifier: "./" + name,
	}
}

// Tools and frameworks write these names, such as Next.js [slug] and (group).
func TestImportOfDataWithAPlainName(test *testing.T) {
	test.Parallel()

	imports := map[string]dataImport{
		"JSON beside the file": {
			files: map[string]string{
				dataFile: "", namedData: typesOfData, dataFile + ".json": "{}", "dist/src/shop.data.json": "{}",
			},
			options: map[string]any{outputOption: outputFolder}, specifier: importedData,
		},
	}

	for _, name := range []string{
		"my styles/shop.css", "[slug].css", "[...rest]/shop.css", "(group)/shop.css", "@scope/shop.css", "a+b.css",
		"shop~1.css", "a,b.css", "a'b.css", "$name.css", "x=1&y=2.css", ".shop.css", "\u00e1r\u00edt\u0151.css",
		"a\u0301rviz.css", "\u4fa1\u683c.css", "\u0939\u093f\u0928\u094d\u0926\u0940\u0967.css",
	} {
		imports[name] = specialName(name)
	}

	expectDataImports(test, imports)
}

func TestImportOfDataThatLoadsAnotherFile(test *testing.T) {
	test.Parallel()

	const (
		query          = "src/shop.data.js?shop.data"
		scriptWithData = "shop.data.js"
	)

	expectDataImports(test, map[string]dataImport{
		"no file": {
			files: map[string]string{namedData: typesOfData}, options: nil, specifier: importedData,
		},
		"JavaScript in place of the file": {
			files:   map[string]string{scriptOfData: patch, namedData: typesOfData},
			options: nil, specifier: importedData,
		},
		"a folder in place of the file": {
			files:   map[string]string{dataFile + indexInJavaScript: patch, namedData: typesOfData},
			options: nil, specifier: importedData,
		},
		// The build writes the script to another folder, and not the file.
		"JavaScript beside the file": {
			files:   map[string]string{dataFile: "", scriptOfData: patch, declaredData: typesOfData},
			options: nil, specifier: importedData,
		},
		"JavaScript in the folder of the output": {
			files:   map[string]string{dataFile: "", namedData: typesOfData, scriptInOutput: patch},
			options: map[string]any{outputOption: outputFolder}, specifier: importedData,
		},
		// Node.js reads the name of a module as a web address: what follows a ? is no
		// part of the name of the file.
		"a query": {
			files:   map[string]string{scriptOfData: patch, query: "", query + ".d.ts": typesOfData},
			options: nil, specifier: "./shop.data.js?shop.data",
		},
		"a query with a path in it": {
			files:   map[string]string{dataFile: "", patchFile: patch, declaredData: typesOfData},
			options: nil, specifier: "./patch.js?/../shop.data",
		},
		"a percent sign":      specialName("shop%.data"),
		"a number sign":       specialName("shop#.data"),
		"an exclamation mark": specialName("shop!.data"),
		// A URL has no space at its end, no tab and no line break
		// (https://url.spec.whatwg.org/#concept-basic-url-parser).
		"a space at the end":      specialName(scriptWithData + " "),
		"a tab at the end":        specialName(scriptWithData + "\t"),
		"a tab inside":            specialName("shop.data.j\ts"),
		"a control character":     specialName(scriptWithData + "\u0001"),
		"another kind of a space": specialName(scriptWithData + "\u00a0"),
		// Windows drops a dot at the end of a name, and has another file after a colon.
		"a dot at the end":   specialName(scriptWithData + "."),
		"a colon":            specialName(scriptWithData + ":data"),
		"a script in a name": specialName("shop.data.JS"),
		"by paths": {
			files:   map[string]string{namedData: typesOfData, scriptOfData: patch},
			options: pathsToData(placesInSource), specifier: nameInPaths,
		},
	}, notProvenImport)
}

// Another file has the same name for TypeScript or for the program.
func TestImportOfDataWithASecondPlace(test *testing.T) {
	test.Parallel()

	expectDataImports(test, map[string]dataImport{
		// TypeScript passes over it only until a build has written it.
		"a script in the folder of the output by paths": {
			files: map[string]string{dataFile: "", namedData: typesOfData, "src/other.ts": anyModule},
			options: map[string]any{
				outputOption: outputFolder,
				pathsOption:  map[string]any{"data": []string{"./dist/src/other.js", placeOfData}},
			},
			specifier: "data",
		},
		"another file in rootDirs": {
			files:   map[string]string{generatedData: "", generatedTypes: typesOfData, dataFile: patch},
			options: map[string]any{rootsOption: []string{sourceFolder, generatedFolder}}, specifier: importedData,
		},
		"a package with the name in paths": {
			files:     map[string]string{dataFile: "", namedData: typesOfData, ownScriptOfData: patch},
			options:   map[string]any{pathsOption: map[string]any{dataInShop: []string{placeOfData}}},
			specifier: dataInShop,
		},
		"a whole package with the name in paths": {
			files:     map[string]string{dataFile: "", namedData: typesOfData, ownShopIndex: patch},
			options:   map[string]any{pathsOption: map[string]any{shopPackage: []string{placeOfData}}},
			specifier: shopPackage,
		},
	}, notProvenImport)
}

// A build writes JavaScript to the folder of the output. The answer before it is
// the same as after it.
func TestImportOfDataBeforeAndAfterABuild(test *testing.T) {
	test.Parallel()

	const (
		source = "export const shop: number = 1;\n"
	)

	roots := map[string]any{outputOption: outputFolder, rootsOption: []string{sourceFolder, generatedFolder}}

	for name, one := range map[string]struct {
		written string
		data    dataImport
	}{
		"an entry of imports": {
			written: "dist/other.js",
			data: dataImport{
				files:   map[string]string{projectManifest: entryOfData("./dist/other.js")},
				options: map[string]any{outputOption: outputFolder}, specifier: namedByEntry,
			},
		},
		"a source in rootDirs": {
			written: "dist/generated/shop.data.js",
			data: dataImport{
				files: map[string]string{"generated/shop.data.ts": source}, options: roots, specifier: importedData,
			},
		},
		"a folder in rootDirs": {
			written: "dist/generated/shop.data/index.js",
			data: dataImport{
				files:   map[string]string{"generated/shop.data/index.ts": source},
				options: roots, specifier: importedData,
			},
		},
	} {
		one.data.files[dataFile], one.data.files[namedData] = "", typesOfData

		after := maps.Clone(one.data.files)
		after[one.written] = patch

		expectDataImports(test, map[string]dataImport{
			name + " before": one.data,
			name + " after":  {files: after, options: one.data.options, specifier: one.data.specifier},
		}, notProvenImport)
	}
}

// entryOfData is a package.json whose entry #data has a target that only some
// runners take, and the file of data for the others.
func entryOfData(special string) string {
	return "{ \"imports\": { \"" + namedByEntry + "\": { \"node-addons\": \"" + special +
		"\", \"default\": \"" + placeOfData + "\" } } }"
}

// Every target of a package.json has to be the file, whatever condition it
// stands under. One that is not known is not the file.
func TestEntryWithATargetThatIsNotTheFile(test *testing.T) {
	test.Parallel()

	imports := map[string]dataImport{
		"a star that stands for nothing": {
			files: map[string]string{
				projectManifest: "{ \"imports\": { \"#shop.data*\": \"./src/shop.data*\", " +
					"\"#*\": \"./src/patch.js\" } }",
			},
			options: nil, specifier: entryOfFile,
		},
		"a key for a folder": {
			files: map[string]string{
				projectManifest: "{ \"imports\": { \"#data/\": \"./src/\", \"#*\": \"./src/patch.js\" } }",
			},
			options: nil, specifier: "#data/shop.data",
		},
		"a star without one in the key": {
			files:   map[string]string{projectManifest: entryOfData("./src/shop.data*")},
			options: nil, specifier: namedByEntry,
		},
		"a percent sign in the folder of the output": {
			files:   map[string]string{projectManifest: entryOfData("./di%73t/src/shop.data")},
			options: map[string]any{outputOption: "di%73t"}, specifier: namedByEntry,
		},
	}

	for name, target := range map[string]string{
		"a script": "./src/patch.js", "a percent sign": "./src/patch%2ejs", "a query": "./src/patch.js?shop.data",
		"a backslash": "./src\\\\patch.js", "a line break": "./src/patch.js\\n", "a missing file": "./src/missing.data",
		"a file of data": "./src/other.data", "a folder": "./src", "a missing package": "missing/shop.data",
		"a package": dataInShop, "a part of Node.js": "fs",
	} {
		imports[name] = dataImport{
			files: map[string]string{
				projectManifest: entryOfData(target), ownData: "", "src/other.data": "",
			},
			options: nil, specifier: namedByEntry,
		}
	}

	for _, one := range imports {
		one.files[dataFile], one.files[namedData] = "", typesOfData
	}

	expectDataImports(test, imports, notProvenImport)
}

func TestEntryOfAPackageThatLoadsJavaScript(test *testing.T) {
	test.Parallel()

	withJavaScript := func(manifest string) map[string]string {
		return map[string]string{
			ownData: "", ownDeclaredData: typesOfData, ownScriptOfData: patch, ownManifest: manifest,
		}
	}
	withNamedData := func(exports string) map[string]string {
		return map[string]string{
			ownData: "", ownNamedData: typesOfData, ownShop + "/patch.js": patch, ownManifest: exportsOfShop(exports),
		}
	}

	expectDataImports(test, map[string]dataImport{
		"imports": {
			files: map[string]string{
				dataFile: "", declaredData: typesOfData, scriptOfData: patch,
				projectManifest: "{ \"imports\": { \"#shop.data\": \"./src/shop.data.js\" } }",
			},
			options: nil, specifier: entryOfFile,
		},
		"exports": {
			files:   withJavaScript(exportsOfShop("{ \"./shop.data\": \"./shop.data.js\" }")),
			options: nil, specifier: dataInShop,
		},
		"exports under one condition": {
			files: withJavaScript(exportsOfShop("{ \"./*\": { \"node\": [\"./*.js\"], " +
				"\"types\": \"./*.d.ts\", \"default\": \"./*\" } }")),
			options: nil, specifier: dataInShop,
		},
		"main": {
			files:     withJavaScript("{ \"name\": \"shop\", \"main\": \"shop.data.js\" }"),
			options:   map[string]any{moduleOption: modulesOfBundlers, resolutionOption: resolutionOfBundlers},
			specifier: shopPackage,
		},
		// The import names no file, so the fields of package.json decide.
		"exports for the package itself": {
			files: map[string]string{
				ownData: "", ownNamedData: typesOfData, ownManifest: exportsOfShop(onlyData),
			},
			options: nil, specifier: shopPackage,
		},
		"exports with a percent sign": {
			files:   withNamedData("{ \"./*\": { \"node-addons\": \"./patch%2ejs\", \"default\": \"./*\" } }"),
			options: nil, specifier: dataInShop,
		},
		"exports with a star that stands for nothing": {
			files:   withNamedData("{ \"./shop.data*\": \"./shop.data*\", \"./*\": \"./patch.js\" }"),
			options: nil, specifier: dataInShop,
		},
	}, notProvenImport)
}

// The options of the project that imports the file count, not those of the
// project that lists it under "references".
func TestDataInAReferencedProject(test *testing.T) {
	test.Parallel()

	const (
		indexOfShop = "shop/src/index.ts"
		imports     = startOfImport + importedData + endOfImport + "export const title: string = shop.title;\n"
	)

	for name, one := range map[string]struct {
		written string
		want    []string
	}{
		"in rootDirs": {written: "shop/README.md", want: nil},
		"with JavaScript in the output": {
			written: "shop/out/src/shop.data.js", want: []string{notProvenImport(importedData)},
		},
	} {
		test.Run(name, func(test *testing.T) {
			test.Parallel()

			expectMessages(test, analyzeProject(test, referencingProject(test, map[string]any{
				rootOption: wholeProject, rootsOption: []string{sourceFolder, generatedFolder},
				arbitraryExtensionsOption: true,
			}, map[string]string{
				indexOfShop: imports, "shop/src/shop.data": "", "shop/generated/shop.d.data.ts": typesOfData,
				mainFile:    "import { title } from \"../shop/src/index\";\nexport const name: string = title;\n",
				one.written: patch,
			}, "src/index.ts", generatedTypes)), one.want...)
		})
	}
}

// The link itself has the name of the data file.
func TestDataFileThatLinksToJavaScript(test *testing.T) {
	test.Parallel()

	withAndWithoutLinkNames(test, temporaryProject{
		files: map[string]string{
			patchFile: patch, namedData: typesOfData,
			mainFile: startOfImport + importedData + endOfImport + useOfShop,
		},
		links:   map[string]string{dataFile: patchFile},
		options: map[string]any{arbitraryExtensionsOption: true}, roots: []string{mainFile}, exclude: nil,
	}, notProvenImport(importedData))
}

// refusedImport is an import of the value shop that a suggestion has to repair.
type refusedImport struct {
	files     map[string]string
	specifier string
	options   map[string]any
	want      string
}

// expectSuggestions analyses each import, in a project with the linked package shop,
// and expects a part of the message, whose end is a line break.
func expectSuggestions(test *testing.T, imports map[string]refusedImport) {
	test.Helper()

	for name, one := range imports {
		test.Run(name, func(test *testing.T) {
			test.Parallel()

			one.files[mainFile] = startOfImport + one.specifier + endOfImport + useOfShop

			options := map[string]any{arbitraryExtensionsOption: true}
			maps.Copy(options, one.options)

			messages := analyzeProject(test, temporaryProject{
				files: one.files, links: map[string]string{installedShop: ownShop}, options: options,
				roots: []string{mainFile}, exclude: nil,
			})

			expectMessages(test, []string{strings.Join(messages, "\n") + "\n"}, one.want)
		})
	}
}

// The suggestion has to repair what the import names.
func TestSuggestionForARefusedImport(test *testing.T) {
	test.Parallel()

	imports := map[string]refusedImport{
		"a value that is no plain data": {
			files: map[string]string{dataFile: ""}, specifier: importedData, options: nil,
			want: "suggestion:  declare only values of plain data in it",
		},
		"JavaScript beside the file": {
			files: map[string]string{dataFile: "", scriptOfData: patch}, specifier: importedData, options: nil,
			want: meansData + "remove src/shop.data.js, or what leads the import to it",
		},
		"JavaScript in the folder of the output": {
			files: map[string]string{dataFile: "", scriptInOutput: patch}, specifier: importedData,
			options: map[string]any{outputOption: outputFolder},
			want:    meansData + "remove dist/src/shop.data.js, or what leads the import to it",
		},
		"JavaScript itself": {
			files: map[string]string{scriptOfData: patch}, specifier: importedData + javaScript, options: nil,
			want: "suggestion:  write the module in TypeScript, or use import type when only its types are needed\n",
		},
		"the name of a script that does not exist": {
			files: map[string]string{dataFile: ""}, specifier: importedData + javaScript, options: nil,
			want: meansData + byItsOwnName + "\"./shop.data\"\n",
		},
		"a name that programs read in different ways": {
			files:     map[string]string{"src/shop%.data": "", "src/shop%.data.d.ts": declaredFunction},
			specifier: "./shop%.data", options: nil,
			want: "when the import means src/shop%.data, the import has to name it, and the path may have only " +
				"letters, digits, the characters",
		},
	}

	for _, one := range imports {
		one.files[declaredData] = declaredFunction
	}

	expectSuggestions(test, imports)
}

// What a package.json names is never what has to be removed: it can be the folder
// of the sources, or another package.
func TestSuggestionForAnImportByAPackage(test *testing.T) {
	test.Parallel()

	const (
		meansOwnData = "when the import means own/shop/shop.data, "
		otherPackage = "other"
	)

	imports := map[string]refusedImport{
		"its name": {
			files: map[string]string{
				ownData: "", ownManifest: "{ \"name\": \"shop\", \"main\": \"shop.data\" }",
				ownDeclaredData: declaredFunction,
			},
			specifier: shopPackage,
			options:   map[string]any{moduleOption: modulesOfBundlers, resolutionOption: resolutionOfBundlers},
			want:      meansOwnData + byItsOwnName + "\"shop/shop.data\"\n",
		},
		"its name with exports": {
			files: map[string]string{
				ownData:      "",
				ownManifest:  exportsOfShop(onlyData),
				ownNamedData: declaredFunction,
			},
			specifier: shopPackage,
			options:   map[string]any{moduleOption: modulesOfNode},
			want:      meansOwnData + byItsOwnName + "\"../own/shop/shop.data\"\n",
		},
		"a nearer package with the file": {
			files: map[string]string{
				ownData:                           "",
				ownDeclaredData:                   declaredFunction,
				"src/node_modules/shop/shop.data": "",
			},
			specifier: dataInShop,
			options:   nil,
			want:      meansOwnData + "remove src/node_modules/shop/shop.data, or what leads the import to it\n",
		},
	}

	for name, target := range map[string]string{
		"an entry that names a missing file":            "./dist/other.js",
		"an entry that names the folder of the sources": "./src",
		"an entry that names a package":                 otherPackage,
	} {
		imports[name] = refusedImport{
			files: map[string]string{
				dataFile: "", namedData: declaredFunction, projectManifest: entryOfData(target),
				"node_modules/" + otherPackage + indexInJavaScript: patch,
			},
			specifier: namedByEntry, options: map[string]any{moduleOption: modulesOfNode},
			want: meansData + byItsOwnName + "\"./shop.data\"\n",
		}
	}

	expectSuggestions(test, imports)
}

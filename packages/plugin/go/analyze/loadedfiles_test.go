package analyze_test

import (
	"maps"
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
		"in a package": {
			files: map[string]string{ownData: "", ownDeclaredData: typesOfData}, options: nil, specifier: dataInShop,
		},
		"in a package beside a pattern of paths that finds nothing": {
			files:   map[string]string{ownData: "", ownDeclaredData: typesOfData},
			options: map[string]any{pathsOption: map[string]any{"*": []string{"./other/*"}}}, specifier: dataInShop,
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

func TestImportOfDataThatLoadsAnotherFile(test *testing.T) {
	test.Parallel()

	const (
		query = "src/shop.data.js?shop.data"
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
				files:   map[string]string{projectManifest: entryOfData("./dist/other.js", placeOfData)},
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
		"JSON beside the file": {
			written: "dist/src/shop.data.json",
			data: dataImport{
				files:   map[string]string{dataFile + ".json": "{}"},
				options: map[string]any{outputOption: outputFolder}, specifier: importedData,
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
// runners take, and the one of the others.
func entryOfData(special, usual string) string {
	return "{ \"imports\": { \"" + namedByEntry + "\": { \"node-addons\": \"" + special +
		"\", \"default\": \"" + usual + "\" } } }"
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
		"a percent sign in the folder of the output": {
			files:   map[string]string{projectManifest: entryOfData("./di%73t/src/shop.data", placeOfData)},
			options: map[string]any{outputOption: "di%73t"}, specifier: namedByEntry,
		},
	}

	for name, target := range map[string]string{
		"a script": "./src/patch.js", "a percent sign": "./src/patch%2ejs", "a query": "./src/patch.js?shop.data",
		"a backslash": "./src\\\\patch.js", "a missing file": "./src/missing.data",
		"a file of data": "./src/other.data", "a folder": "./src", "a missing package": "missing/shop.data",
		"a package": dataInShop, "a part of Node.js": "fs",
	} {
		imports[name] = dataImport{
			files: map[string]string{
				projectManifest: entryOfData(target, placeOfData), ownData: "", "src/other.data": "",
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
				ownData: "", ownNamedData: typesOfData, ownManifest: exportsOfShop("\"./shop.data\""),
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

// The suggestion has to repair what the import names.
func TestSuggestionForARefusedImport(test *testing.T) {
	test.Parallel()

	for name, one := range map[string]struct {
		files     map[string]string
		specifier string
		options   map[string]any
		want      string
	}{
		"a value that is no plain data": {
			files: map[string]string{dataFile: ""}, specifier: importedData, options: nil,
			want: "suggestion:  declare only values of plain data in it",
		},
		"JavaScript beside the file": {
			files: map[string]string{dataFile: "", scriptOfData: patch}, specifier: importedData, options: nil,
			want: "when the import means src/shop.data, remove src/shop.data.js, or what leads the import to it",
		},
		"JavaScript in the folder of the output": {
			files: map[string]string{dataFile: "", scriptInOutput: patch}, specifier: importedData,
			options: map[string]any{outputOption: outputFolder},
			want: "when the import means src/shop.data, remove dist/src/shop.data.js, " +
				"or what leads the import to it",
		},
		"JavaScript itself": {
			files: map[string]string{scriptOfData: patch}, specifier: "./shop.data.js", options: nil,
			want: "suggestion:  write the module in TypeScript, or use import type when only its types are needed",
		},
	} {
		test.Run(name, func(test *testing.T) {
			test.Parallel()

			one.files[declaredData] = "export function shop(): number;\n"
			one.files[mainFile] = startOfImport + one.specifier + endOfImport + useOfShop

			expectMessages(test, analyzeProject(test, temporaryProject{
				files: one.files, links: nil, options: one.options, roots: []string{mainFile}, exclude: nil,
			}), one.want)
		})
	}
}

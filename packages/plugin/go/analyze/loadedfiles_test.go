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

	dataInShop       = "shop/shop.data"
	ownData          = ownShop + "/shop.data"
	ownNamedData     = ownShop + "/shop.d.data.ts"
	ownDeclaredData  = ownData + ".d.ts"
	ownScriptOfData  = ownData + ".js"
	typesOfData      = "declare const shop: { readonly title: string };\nexport { shop };\n"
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
			files:   map[string]string{"generated/shop.data": "", "generated/shop.d.data.ts": typesOfData},
			options: map[string]any{"rootDirs": []string{"src", "generated"}}, specifier: importedData,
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
			options: nil, specifier: "#shop.data",
		},
		"by paths": {
			files:   map[string]string{dataFile: "", declaredData: typesOfData},
			options: pathsToData("./other/*", "./src/*"), specifier: "@/shop.data",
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
		query      = "src/shop.data.js?shop.data"
		pathInShop = "@/shop.data"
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
			files:   map[string]string{dataFile: "", namedData: typesOfData, "dist/src/shop.data.js": patch},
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
			options: pathsToData("./src/*"), specifier: pathInShop,
		},
	}, notProvenImport)
}

func TestEntryOfAPackageThatLoadsJavaScript(test *testing.T) {
	test.Parallel()

	withJavaScript := func(manifest string) map[string]string {
		return map[string]string{
			ownData: "", ownDeclaredData: typesOfData, ownScriptOfData: patch, ownManifest: manifest,
		}
	}

	expectDataImports(test, map[string]dataImport{
		"imports": {
			files: map[string]string{
				dataFile: "", declaredData: typesOfData, scriptOfData: patch,
				projectManifest: "{ \"imports\": { \"#shop.data\": \"./src/shop.data.js\" } }",
			},
			options: nil, specifier: "#shop.data",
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
	}, notProvenImport)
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
		want      string
	}{
		"a value that is no plain data": {
			files: map[string]string{dataFile: ""}, specifier: importedData,
			want: "suggestion:  declare only values of plain data in it",
		},
		"JavaScript beside the file": {
			files: map[string]string{dataFile: "", scriptOfData: patch}, specifier: importedData,
			want: "when the import means src/shop.data, this file has to exist and the import has to name it, " +
				"with no JavaScript such as shop.data.js beside it",
		},
		"JavaScript itself": {
			files: map[string]string{scriptOfData: patch}, specifier: "./shop.data.js",
			want: "suggestion:  write the module in TypeScript, or use import type when only its types are needed",
		},
	} {
		test.Run(name, func(test *testing.T) {
			test.Parallel()

			one.files[declaredData] = "export function shop(): number;\n"
			one.files[mainFile] = startOfImport + one.specifier + endOfImport + useOfShop

			expectMessages(test, analyzeProject(test, temporaryProject{
				files: one.files, links: nil, options: nil, roots: []string{mainFile}, exclude: nil,
			}), one.want)
		})
	}
}

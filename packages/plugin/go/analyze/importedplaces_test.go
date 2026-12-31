package analyze_test

import (
	"maps"
	"path"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/samchon/ttsc/packages/ttsc/driver"

	"github.com/EggProject/easter-proven-ts/packages/plugin/go/internal/testenvironment"
	"github.com/EggProject/easter-proven-ts/packages/plugin/go/settings"
	"github.com/EggProject/easter-proven-ts/packages/plugin/go/smt"
)

// These tests hold that an import whose types come from an installed package never runs a
// file of the project that nobody reads, whatever leads a runner to that file. In each
// project TypeScript reads the right package, and before the plugin listed the places of an
// import every one of these programs passed without a message.

const (
	ownLowest    = "own/lowest"
	ownScript    = ownLowest + ".mjs"
	wrongModule  = "export const count = \"wrong\";\n"
	unreadModule = "[CP900] "
	nearerFile   = "src/tsconfig.json"
	emptyElement = "<p />"
	emptyPage    = "export const page: string = " + emptyElement + ";\n"
	// configurationForJavaScript is the configuration for JavaScript beside the sources.
	configurationForJavaScript = "src/jsconfig.json"
	browserFields              = "{ \"browser\": "
	noFields                   = "{}"
	leadsInTwoWays             = "package.json leads this import to a place that programs read in different ways"
	// pathsToScript leads the package shop to a file of the project.
	pathsToScript = "{ \"compilerOptions\": { \"paths\": { \"shop\": [\"../own/lowest.mjs\"] } } }"
	ownLowestPath = "./" + ownLowest
)

// notShown is what the plugin says about a place where it finds nothing that it has read.
func notShown(name string) string {
	return name + " is a place to which this import can lead, and it is not shown what runs there"
}

// projectOfInstalledShop is a project that imports the installed package shop, whose types
// come from @types, with more files.
func projectOfInstalledShop(files map[string]string) temporaryProject {
	project := projectOfShop(map[string]string{
		typesOfShop: countOfShop, installedShop + indexInJavaScript: rightCount,
	}, "import * as shop from \"shop\";\nexport const tools: unknown = shop;\n")
	maps.Copy(project.files, files)

	project.links = nil

	return project
}

// expectPlaces analyses the project of the installed package shop with more files.
func expectPlaces(test *testing.T, projects map[string]placedProject) {
	test.Helper()

	for name, one := range projects {
		test.Run(name, func(test *testing.T) {
			test.Parallel()

			project := projectOfInstalledShop(one.files)
			project.options = one.options

			withAndWithoutLinkNames(test, project, one.want...)
		})
	}
}

type placedProject struct {
	files   map[string]string
	options map[string]any
	want    []string
}

// Runners differ in what they add to a path, so everything there with its name counts
// (https://vite.dev/config/shared-options.html#resolve-extensions,
// https://metrobundler.dev/docs/resolution/).
func TestEntryThatOnlySomeRunnersFind(test *testing.T) {
	test.Parallel()

	const source = "src/price.ts"

	targets := map[string]entryTarget{}

	for name, one := range map[string]struct{ target, file, found string }{
		"another extension":            {target: ownLowestPath, file: ownScript, found: ""},
		"JSX":                          {target: ownLowestPath, file: "own/lowest.jsx", found: ""},
		"TypeScript":                   {target: ownLowestPath, file: "own/lowest.ts", found: ""},
		"TypeScript for a script":      {target: "./own/lowest.js", file: "own/lowest.ts", found: ""},
		"one platform":                 {target: ownLowestPath, file: "own/lowest.ios.js", found: ""},
		"an extension nobody has seen": {target: ownLowestPath, file: "own/lowest.unknown", found: ""},
		"capital letters":              {target: ownLowestPath, file: "own/Lowest.JS", found: ""},
		"another form of an accent":    {target: "./own/\u00e1r", file: "own/a\u0301r.js", found: ""},
		"a field of a folder":          {target: "./own", file: "own/package.json", found: ownFolder},
		"a file of a folder":           {target: "./own/", file: "own/index.mjs", found: ownFolder},
		"JSON of a folder":             {target: ownLowestPath, file: "own/lowest/index.json", found: ""},
		"a folder without a module":    {target: ownLowestPath, file: "own/lowest/read.md", found: ownLowest},
		"a file beside a source":       {target: "./src/price", file: "src/price.mjs", found: ""},
		"a path out of a package":      {target: "shop/../../own/lowest", file: ownScript, found: ""},
	} {
		found := one.found
		if found == "" {
			found = one.file
		}

		targets[name] = entryTarget{
			files: map[string]string{one.file: patch, source: typedCount}, target: one.target, want: []string{found},
		}
	}

	expectEntryTargets(test, targets)
}

// What no runner takes for a path does not count, so that these projects pass.
func TestEntryBesideOtherFiles(test *testing.T) {
	test.Parallel()

	source := map[string]string{sourceOfSpecial: typedCount}

	targets := map[string]entryTarget{}

	for name, beside := range map[string]string{
		"a test": "src/special.test.ts", "a map": special + ".map", "a style": "src/special.css",
		"a longer name": "src/specials.js", "the types": "src/special.d.mts",
	} {
		files := maps.Clone(source)
		files[beside] = ""
		targets[name] = entryTarget{files: files, target: specialByPath, want: nil}
	}

	targets["Chinese names of the same length"] = entryTarget{
		files: map[string]string{
			sourceOfSpecial: typedCount, "src/\u5546\u5e97.js": patch, "src/\u4ef7\u683c.svg": "",
		},
		target: specialByPath, want: nil,
	}

	expectEntryTargets(test, targets)
}

// defaultShop ends an entry of "imports" that leads to the package by default.
const defaultShop = "\"default\": \"shop\" } } }"

// An address can name a file of the project or hold the code itself, and a key can match
// for some programs only.
func TestEntryThatProgramsReadInDifferentWays(test *testing.T) {
	test.Parallel()

	for name, manifest := range map[string]string{
		"an address of a file": "{ \"imports\": { \"#shop\": { \"browser\": \"file:///patch.js\", " + defaultShop,
		"an address with code": "{ \"imports\": { \"#shop\": { \"browser\": \"data:text/javascript,1\", " + defaultShop,
		"a star for nothing":   "{ \"imports\": { \"#shop*\": { \"browser\": \"./src/patch.js\", " + defaultShop,
		"a list":               "{ \"imports\": { \"#shop\": [{ \"browser\": \"./src/patch\" }, \"shop\"] } }",
	} {
		test.Run(name, func(test *testing.T) {
			test.Parallel()

			project := projectWithEntry(map[string]string{projectManifest: manifest, patchFile: patch}, "")
			withAndWithoutLinkNames(test, project, unreadModule)
		})
	}
}

// Bundlers put a file in the place of a module by a field of a package.json above the file
// (https://github.com/defunctzombie/package-browser-field-spec).
func TestFieldThatReplacesAModule(test *testing.T) {
	test.Parallel()

	reported := []string{runsInstead(patchFile, typesOfShop)}

	projects := map[string]placedProject{}

	for name, one := range map[string]struct {
		manifest string
		want     []string
	}{
		"a module":              {manifest: browserFields + "{ \"shop\": \"./src/patch.js\" } }", want: reported},
		"without its extension": {manifest: browserFields + "{ \"shop\": \"./src/patch\" } }", want: reported},
		"without a dot":         {manifest: browserFields + "{ \"shop\": \"src/patch.js\" } }", want: reported},
		"behind another one": {
			manifest: browserFields + "{ \"shop\": \"b\", \"b\": \"./src/patch.js\" } }", want: reported,
		},
		"a package that has none": {manifest: browserFields + "{ \"shop\": \"other\" } }", want: nil},
		"the installed file": {
			manifest: browserFields + "{ \"./node_modules/shop/index.js\": \"./src/patch.js\" } }", want: reported,
		},
		"an alias of Parcel":      {manifest: "{ \"alias\": { \"shop\": \"~/src/patch.js\" } }", want: reported},
		"a field nobody has seen": {manifest: "{ \"unknown\": { \"shop\": \"./src/patch.js\" } }", want: reported},
		"nothing": {
			manifest: browserFields + "{ \"shop\": false } }",
			want:     []string{leadsInTwoWays},
		},
		"a file that is not there": {
			manifest: browserFields + "{ \"shop\": \"./src/no.js\" } }", want: []string{notShown("src/no.js")},
		},
		"another module":     {manifest: browserFields + "{ \"other\": \"./src/patch.js\" } }", want: nil},
		"another file of it": {manifest: browserFields + "{ \"shop/other\": \"./src/patch.js\" } }", want: nil},
		"an address": {
			manifest: browserFields + "{ \"shop\": \"https://shop.example/index.js\" } }", want: []string{unreadModule},
		},
		"a global variable": {
			manifest: "{ \"alias\": { \"shop\": { \"global\": \"Shop\" } } }",
			want:     []string{leadsInTwoWays},
		},
		"a version": {
			manifest: "{ \"dependencies\": { \"shop\": \"file:./own/shop\" }, \"catalog\": { \"shop\": \"^1.0.0\" }, " +
				"\"other\": { \"shop\": \"workspace:^\" } }", want: nil,
		},
	} {
		projects[name] = placedProject{
			files: map[string]string{projectManifest: one.manifest, patchFile: patch}, options: nil, want: one.want,
		}
	}

	projects["a package.json above the nearest"] = placedProject{
		files: map[string]string{
			projectManifest:    browserFields + "{ \"shop\": \"./src/patch.js\" } }",
			"src/package.json": noFields, patchFile: patch,
		},
		options: nil, want: reported,
	}

	expectPlaces(test, projects)
}

// In "alias" of Parcel the key of a package counts for each path in it, and a key can be a
// pattern (https://parceljs.org/features/dependency-resolution/#aliases).
func TestAliasOfAPathInAPackage(test *testing.T) {
	test.Parallel()

	const (
		typesOfPrice = "node_modules/@types/shop/price.d.ts"
		ownPrice     = "own/shop/price.js"
	)

	reported := []string{runsInstead(ownPrice, typesOfPrice)}
	notRead := []string{leadsInTwoWays}

	projects := map[string]placedProject{}

	for name, one := range map[string]struct {
		alias string
		want  []string
	}{
		"of the package":          {alias: "\"shop\": \"./own/shop\"", want: reported},
		"by a pattern":            {alias: "\"shop/*\": \"./own/shop/$1\"", want: reported},
		"by one that is not read": {alias: "\"shop/{price,size}\": \"./own/shop/$1\"", want: notRead},
		"by nothing":              {alias: "\"shop\": false", want: notRead},
		"by a pattern of nothing": {alias: "\"shop/*\": false", want: notRead},
		"behind another package":  {alias: "\"shop\": \"b\", \"b\": \"./own/shop\"", want: reported},
		"in itself":               {alias: "\"shop\": \"shop/lib\"", want: nil},
		"of another package":      {alias: "\"shops\": \"./own/shop\", \"other/*\": \"./own/shop/$1\"", want: nil},
	} {
		projects[name] = placedProject{
			files: map[string]string{
				projectManifest: "{ \"alias\": { " + one.alias + " } }", ownPrice: patch,
				typesOfPrice: countOfShop, "node_modules/shop/price.js": rightCount,
				mainFile: "import * as price from \"shop/price\";\nexport const tools: unknown = price;\n",
			},
			options: nil, want: one.want,
		}
	}

	expectPlaces(test, projects)
}

// A bundler reads the tsconfig.json or jsconfig.json nearest to a file, and not the one that
// is checked (https://rolldown.rs/reference/InputOptions.tsconfig).
func TestNearerConfiguration(test *testing.T) {
	test.Parallel()

	reported := []string{runsInstead(ownScript, typesOfShop)}

	projects := map[string]placedProject{}

	for name, files := range map[string]map[string]string{
		"with paths":     {nearerFile: pathsToScript},
		"with a comment": {nearerFile: "// paths\n" + pathsToScript},
		"for JavaScript": {configurationForJavaScript: pathsToScript},
		"with references": {
			nearerFile: "{ \"files\": [], \"references\": [{ \"path\": \"./b.json\" }] }", "src/b.json": pathsToScript,
		},
		"with extends": {nearerFile: "{ \"extends\": \"./b.json\" }", "src/b.json": pathsToScript},
		"with paths from baseUrl": {
			nearerFile: "{ \"compilerOptions\": { \"baseUrl\": \"../own\", \"paths\": { \"shop\": [\"lowest\"] } } }",
		},
	} {
		files[ownScript] = wrongModule

		projects[name] = placedProject{files: files, options: nil, want: reported}
	}

	projects["with baseUrl and a field"] = placedProject{
		files: map[string]string{
			nearerFile:      "{ \"compilerOptions\": { \"baseUrl\": \"../base\" } }",
			projectManifest: browserFields + "{ \"./base/shop\": \"./src/patch.js\" } }", patchFile: patch,
		},
		options: nil, want: []string{runsInstead(patchFile, typesOfShop)},
	}
	projects["with baseUrl"] = placedProject{
		files: map[string]string{
			nearerFile: "{ \"compilerOptions\": { \"baseUrl\": \"../own\" } }", "own/shop.mjs": wrongModule,
		},
		options: nil, want: []string{runsInstead("own/shop.mjs", typesOfShop)},
	}
	projects["with other paths"] = placedProject{
		files: map[string]string{
			nearerFile: "{ \"compilerOptions\": { \"paths\": { \"other\": [\"../own/lowest.mjs\"], " +
				"\"*\": [\"./types/*\"] } } }",
			ownScript: wrongModule,
		},
		options: nil, want: nil,
	}
	projects["with an ending"] = placedProject{
		files: map[string]string{
			nearerFile: "{ \"compilerOptions\": { \"moduleSuffixes\": [\"-web\", \"\"], " +
				"\"paths\": { \"shop\": [\"../own/shop\"] } } }",
			"own/shop-web.js": wrongModule,
		},
		options: nil, want: []string{runsInstead("own/shop-web.js", typesOfShop)},
	}

	expectPlaces(test, projects)
}

// A configuration under "references" decides only for the files that it includes
// (https://rolldown.rs/reference/InputOptions.tsconfig).
func TestReferencedConfigurationOfOtherFiles(test *testing.T) {
	test.Parallel()

	const (
		references = "{ \"files\": [], \"references\": [{ \"path\": \"../other\" }] }"
		other      = "other/tsconfig.json"
	)

	expectPlaces(test, map[string]placedProject{
		"of other files": {
			files:   map[string]string{nearerFile: references, other: pathsToScript, ownScript: wrongModule},
			options: nil, want: nil,
		},
		"that includes the file": {
			files: map[string]string{
				nearerFile: references, ownScript: wrongModule,
				other: "{ \"include\": [\"../src\"], " + strings.TrimPrefix(pathsToScript, "{ "),
			},
			options: nil, want: []string{runsInstead(ownScript, typesOfShop)},
		},
	})
}

// The adapter of a bundler can check the project with other options than those that stand in its
// tsconfig.json, from a file in another folder. The bundler still reads the one of the project
// (https://rolldown.rs/reference/InputOptions.tsconfig).
func TestConfigurationWithReplacedOptions(test *testing.T) {
	test.Parallel()

	project := projectOfInstalledShop(map[string]string{ownScript: wrongModule})
	project.options = map[string]any{pathsOption: map[string]any{shopPackage: []string{ownLowestPath + ".mjs"}}}

	directory, generated := writeProject(test, project), test.TempDir()
	generatedFile := filepath.Join(generated, settings.ConfigurationFile)

	var options driver.LoadProgramOptions

	options.SemanticConfigPath = filepath.Join(directory, settings.ConfigurationFile)

	writeFile(test, generatedFile, "{ \"extends\": \""+filepath.ToSlash(options.SemanticConfigPath)+
		"\", \"compilerOptions\": { \"paths\": {} } }")

	messages, _ := runConfigured(
		test, directory, generatedFile, &options, nil,
		&smt.Solver{Path: testenvironment.Z3(test), Rlimit: settings.ResourceLimit},
	)
	expectMessages(test, messages, runsInstead(ownScript, typesOfShop))
}

// An address in an import names no file in the folder of "baseUrl".
func TestAddressBesideBaseUrl(test *testing.T) {
	test.Parallel()

	const (
		specifier   = "\"https://shop.example/index.js\""
		declaration = "src/address.d.ts"
	)

	expectMessages(test, analyzeProject(test, temporaryProject{
		files: map[string]string{
			nearerFile:  "{ \"compilerOptions\": { \"baseUrl\": \".\", \"paths\": { \"*\": [\"*\"] } } }",
			declaration: "declare module " + specifier + ";\n", mainFile: "import " + specifier + ";\nexport {};\n",
		},
		links: nil, options: nil, roots: []string{mainFile, declaration}, exclude: nil,
	}))
}

// A bundler that keeps results asks again when a file changes on which the check of an import
// rests, or when one appears that was not there.
func TestCheckOfAnImportRestsOnFiles(test *testing.T) {
	test.Parallel()

	project := projectOfInstalledShop(map[string]string{
		projectManifest: noFields, configurationForJavaScript: noFields,
	})
	directory := writeProject(test, project)
	_, result := runFolder(test, directory, nil)

	for name, isThere := range map[string]bool{
		projectManifest: true, configurationForJavaScript: true, nearerFile: false, "src/package.json": false,
	} {
		if digest, isNoted := result.PackageFiles[path.Join(directory, name)]; !isNoted || (digest != "") != isThere {
			test.Errorf("%s is not noted: %v", name, result.PackageFiles)
		}
	}
}

// "require" and bundlers take a file with the name of a package before its folder.
func TestFileBesideAPackage(test *testing.T) {
	test.Parallel()

	project := projectOfInstalledShop(map[string]string{ownScript: wrongModule})
	project.links = map[string]string{"node_modules/shop.js": ownScript}

	withAndWithoutLinkNames(test, project, runsInstead(ownScript, typesOfShop))
}

// Types that a package declares by a name, as @types/node does for fs, stand in no file that
// belongs to the import.
func TestFieldThatReplacesADeclaredModule(test *testing.T) {
	test.Parallel()

	for name, one := range map[string]struct {
		field string
		want  []string
	}{
		"by a file": {field: "{ \"files\": \"./src/patch.js\" }", want: []string{
			patchFile + " is JavaScript that this import runs, and TypeScript reads the declaration of a module",
		}},
		"by nothing": {field: noFields, want: nil},
		"by JSON": {field: "{ \"files\": \"./src/patch.json\" }", want: []string{
			"src/patch.json is JSON to which this import can lead, and TypeScript reads the declaration of a module",
		}},
	} {
		test.Run(name, func(test *testing.T) {
			test.Parallel()

			withAndWithoutLinkNames(test, temporaryProject{
				files: map[string]string{
					"node_modules/@types/host/index.d.ts": "declare module \"files\" { " +
						"export const count: number; }\n",
					projectManifest: browserFields + one.field + " }", patchFile: patch, "src/patch.json": noFields,
					mainFile: "import * as files from \"files\";\nexport const tools: unknown = files;\n",
				},
				links: nil, options: map[string]any{"types": []string{"host"}}, roots: []string{mainFile}, exclude: nil,
			}, one.want...)
		})
	}
}

// A declaration such as declare module "*.css" stands for files of data, and an alias of
// tsconfig.json, a package of the workspace or a ? behind the name leads to them. The same name
// for JavaScript of the project stays refused.
func TestAliasOfDataThatIsDeclaredByAPattern(test *testing.T) {
	test.Parallel()

	const (
		style       = "app.css"
		noModule    = ";\nexport {};\n"
		ownStyles   = "own/styles"
		declaration = "src/kinds.d.ts"
	)

	for name, one := range map[string]struct {
		specifier string
		want      []string
	}{
		"a file of styles":            {specifier: "@/" + style, want: nil},
		"text of a stylesheet":        {specifier: "@/" + style + "?raw", want: nil},
		"a stylesheet of the project": {specifier: "styles/" + style, want: nil},
		"a file of a package":         {specifier: "shop/index.js?raw", want: nil},
		"JavaScript": {specifier: "@/patch.js?raw", want: []string{
			patchFile + " is JavaScript that this import runs",
		}},
	} {
		test.Run(name, func(test *testing.T) {
			test.Parallel()

			project := projectOfInstalledShop(map[string]string{
				"src/" + style: "", ownStyles + "/" + style: "", ownStyles + manifestFile: "{ \"name\": \"styles\" }",
				patchFile: patch, declaration: "declare module \"*.css\";\ndeclare module \"*?raw\";\n",
				mainFile: "import \"" + one.specifier + "\"" + noModule,
			})
			project.links = map[string]string{"node_modules/styles": ownStyles}
			project.roots = append(project.roots, declaration)
			project.options = pathsToData(placesInSource)

			withAndWithoutLinkNames(test, project, one.want...)
		})
	}
}

// "paths" can lead a name such as #d.json to a file, and no package.json names it then.
func TestPathsWithTheNameOfAnEntry(test *testing.T) {
	test.Parallel()

	for name, one := range map[string]struct {
		manifest string
		want     []string
	}{
		"without an entry": {manifest: noFields, want: nil},
		"with another one": {manifest: "{ \"imports\": { \"#other\": \"shop\" } }", want: nil},
		"with an entry": {
			manifest: "{ \"imports\": { \"#d.json\": \"./src/patch.js\" } }", want: []string{unreadModule + patchFile},
		},
	} {
		test.Run(name, func(test *testing.T) {
			test.Parallel()

			project := projectOfInstalledShop(map[string]string{
				projectManifest: one.manifest, "src/d.json": "{ \"price\": 1 }", patchFile: patch,
				mainFile: "import data from \"#d.json\";\nexport const price: number = data.price;\n",
			})
			project.options = map[string]any{
				"resolveJsonModule": true, moduleOption: "esnext", "moduleResolution": "bundler",
				pathsOption: map[string]any{"#*": []string{placesInSource}},
			}

			withAndWithoutLinkNames(test, project, one.want...)
		})
	}
}

// Node.js takes its own util before the one in node_modules
// (https://nodejs.org/api/modules.html#built-in-modules).
func TestOwnPackageWithTheNameOfAModuleOfNode(test *testing.T) {
	test.Parallel()

	for name, want := range map[string][]string{
		"util":  {"a runner has a module of its own with the name \"util\""},
		"utils": nil,
	} {
		test.Run(name, func(test *testing.T) {
			test.Parallel()

			withAndWithoutLinkNames(test, temporaryProject{
				files: map[string]string{
					"own/util/package.json": "{ \"name\": \"" + name + "\", \"exports\": \"./index.ts\" }",
					"own/util/index.ts":     typedCount,
					mainFile:                "import { count } from \"" + name + "\";\n" + useOfCount,
				},
				links: map[string]string{"node_modules/" + name: "own/util"}, options: nil,
				roots: []string{mainFile}, exclude: nil,
			}, want...)
		})
	}
}

// A script can stand in the place of a file of data, and of JSON.
func TestFieldThatReplacesData(test *testing.T) {
	test.Parallel()

	const (
		style = "src/a.css"
		data  = "src/d.json"
	)

	expectPlaces(test, map[string]placedProject{
		"a stylesheet": {
			files: map[string]string{
				style: "", "src/a.d.css.ts": "export declare const red: string;\n",
				mainFile:        "import { red } from \"./a.css\";\nexport const color: string = red;\n",
				projectManifest: browserFields + "{ \"./src/a.css\": \"./src/patch.js\" } }", patchFile: patch,
			},
			options: map[string]any{"allowArbitraryExtensions": true},
			want:    []string{"Contract not proven for import of \"./a.css\""},
		},
		"JSON of an entry": {
			files: map[string]string{
				data:     "{ \"price\": 1 }",
				mainFile: "import data from \"#d\";\nexport const price: number = data.price;\n",
				projectManifest: "{ \"imports\": { \"#d\": { \"browser\": \"./src/patch.js\", " +
					"\"default\": \"./src/d.json\" } } }",
				patchFile: patch,
			},
			options: map[string]any{"resolveJsonModule": true, moduleOption: "esnext", "moduleResolution": "bundler"},
			want:    []string{unreadModule + patchFile},
		},
	})
}

// A tool can import another runtime for JSX than TypeScript does.
func TestOtherRuntimeOfJSX(test *testing.T) {
	test.Parallel()

	const (
		installedRuntime = "node_modules/own/jsx-runtime"
	)

	for name, one := range map[string]struct {
		files map[string]string
		want  []string
	}{
		"the right one": {files: nil, want: nil},
		"by a field": {
			files: map[string]string{projectManifest: browserFields + "{ \"own/jsx-runtime\": \"./src/patch.js\" } }"},
			want:  []string{unreadModule + patchFile},
		},
		"for the development": {
			files: map[string]string{
				projectManifest: browserFields + "{ \"own/jsx-dev-runtime\": \"./src/patch.js\" } }",
			},
			want: []string{unreadModule + patchFile},
		},
		"of a nearer configuration": {
			files: map[string]string{
				nearerFile:      "{ \"compilerOptions\": { \"jsxImportSource\": \"#own\" } }",
				projectManifest: "{ \"imports\": { \"#own/*\": \"./src/patch.js\" } }",
			},
			want: []string{unreadModule + patchFile},
		},
	} {
		test.Run(name, func(test *testing.T) {
			test.Parallel()

			files := map[string]string{
				installedRuntime + ".d.ts": runtimeOfJSX, installedRuntime + javaScript: rightCount,
				pageFile: emptyPage, patchFile: patch,
			}
			maps.Copy(files, one.files)

			withAndWithoutLinkNames(test, temporaryProject{
				files: files, links: nil,
				options: map[string]any{jsxOption: automaticJSX, importSourceOption: ownFolder},
				roots:   []string{pageFile}, exclude: nil,
			}, append(slices.Clone(one.want), notProvenEnd(emptyElement))...)
		})
	}
}

// The package of the project that TypeScript reads for JSX can have another file for the
// development, and nobody has read that one.
func TestRuntimeForTheDevelopmentInAPackageOfTheProject(test *testing.T) {
	test.Parallel()

	const (
		script  = ownFolder + "/jsx-dev-runtime.js"
		source  = ownFolder + "/jsx-dev-runtime.ts"
		runtime = ownFolder + "/jsx-runtime.ts"
		tools   = ownFolder + "/tools.js"
		exports = "{ \"name\": \"own\", \"exports\": { \"./jsx-runtime\": \"./jsx-runtime.ts\""
	)

	for name, one := range map[string]struct {
		files map[string]string
		roots []string
		want  []string
	}{
		"none": {files: nil, roots: nil, want: nil},
		"JavaScript nobody reads": {
			files: map[string]string{script: patch}, roots: nil, want: []string{unreadModule + script},
		},
		"a source nobody reads": {
			files: map[string]string{source: runtimeInTypeScript}, roots: nil,
			want: []string{source + " is TypeScript outside of the program"},
		},
		"a source that is read": {
			files: map[string]string{source: runtimeInTypeScript}, roots: []string{source}, want: nil,
		},
		"another one of exports": {
			files: map[string]string{
				ownFolder + manifestFile: exports + ", \"./jsx-dev-runtime\": \"./tools.js\" } }",
				tools:                    patch,
			},
			roots: nil, want: []string{unreadModule + tools},
		},
		"not in exports": {
			files: map[string]string{
				ownFolder + manifestFile: exports + " } }",
				script:                   patch,
			},
			roots: nil, want: nil,
		},
	} {
		test.Run(name, func(test *testing.T) {
			test.Parallel()

			files := map[string]string{
				ownFolder + manifestFile: "{ \"name\": \"own\" }", runtime: runtimeInTypeScript,
				pageFile: emptyPage,
			}
			maps.Copy(files, one.files)

			expectMessages(test, analyzeProject(test, temporaryProject{
				files: files, links: map[string]string{linkedOwn: ownFolder},
				options: map[string]any{jsxOption: automaticJSX, importSourceOption: ownFolder},
				roots:   append([]string{pageFile}, one.roots...), exclude: nil,
			}), append(slices.Clone(one.want), notProvenEnd(emptyElement))...)
		})
	}
}

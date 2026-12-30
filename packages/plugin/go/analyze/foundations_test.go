package analyze_test

import (
	"encoding/json"
	"io/fs"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/samchon/ttsc/packages/ttsc/driver"

	"github.com/EggProject/easter-proven-ts/packages/plugin/go/analyze"
	"github.com/EggProject/easter-proven-ts/packages/plugin/go/configuration"
	"github.com/EggProject/easter-proven-ts/packages/plugin/go/internal/testenvironment"
	"github.com/EggProject/easter-proven-ts/packages/plugin/go/settings"
	"github.com/EggProject/easter-proven-ts/packages/plugin/go/smt"
)

// These tests hold the loopholes that need a folder named node_modules, which
// Git ignores, so that no fixture can have one, and those that need a changed
// copy of the library. The other loopholes have fixtures:
// tests/fixtures/loophole-*.

// temporaryProject is a project written into a temporary directory: the text of each file by its
// path, the symbolic links, each with the directory of the project it names,
// the compiler options beside the usual ones, the root files and the excluded
// packages.
type temporaryProject struct {
	files   map[string]string
	links   map[string]string
	options map[string]any
	roots   []string
	exclude []string
}

// analyzeProject returns the messages of TypeScript and of the plugin for a
// project, in the order the plugin prints them. The library is a symbolic link
// in node_modules, as npm makes it for a package of a workspace.
func analyzeProject(test *testing.T, project temporaryProject) []string {
	test.Helper()

	return analyzeWithArguments(test, project)
}

// analyzeWithArguments is analyzeProject with arguments for TypeScript on the
// command line of ttsc.
func analyzeWithArguments(test *testing.T, project temporaryProject, arguments ...string) []string {
	test.Helper()

	messages, _ := runProject(test, project, arguments...)

	return messages
}

// runProject returns what analyzeWithArguments does and the outcome of the
// analysis.
func runProject(test *testing.T, project temporaryProject, arguments ...string) ([]string, *analyze.Result) {
	test.Helper()

	return runFolder(test, writeProject(test, project), project.exclude, arguments...)
}

// runFolder is runProject for a project that is written already.
func runFolder(
	test *testing.T, directory string, exclude []string, arguments ...string,
) ([]string, *analyze.Result) {
	test.Helper()

	return runWithSolver(
		test, directory, exclude,
		&smt.Solver{Path: testenvironment.Z3(test), Rlimit: settings.ResourceLimit}, arguments...,
	)
}

// runWithSolver is runFolder with a solver.
func runWithSolver(
	test *testing.T, directory string, exclude []string, solver *smt.Solver, arguments ...string,
) ([]string, *analyze.Result) {
	test.Helper()

	var loadOptions driver.LoadProgramOptions

	loadOptions.TsgoArgs = arguments

	program, parseDiagnostics, loadError := driver.LoadProgram(
		directory,
		filepath.Join(directory, settings.ConfigurationFile),
		loadOptions,
	)
	if loadError != nil {
		test.Fatal(loadError)
	}
	defer closeProgram(test, program)

	if len(parseDiagnostics) > settings.EmptyLength {
		test.Fatalf("configuration diagnostics: %+v", parseDiagnostics)
	}

	options := configuration.Options{Exclude: exclude}
	analyzer := analyze.New(program, directory, options, solver)
	reported := analyzer.TypeScriptDiagnostics()
	result := analyzer.Run()
	reported = append(reported, analyzer.DeclarationErrors(reported)...)
	reported = append(reported, result.Diagnostics...)

	messages := make([]string, settings.EmptyLength, len(reported))
	for _, one := range reported {
		messages = append(messages, one.Message)
	}

	return messages, result
}

// writeProject writes a project and returns its directory.
func writeProject(test *testing.T, project temporaryProject) string {
	test.Helper()

	// The temporary directory of macOS is a symbolic link; TypeScript names the
	// files by their real paths.
	directory, resolveError := filepath.EvalSymlinks(test.TempDir())
	if resolveError != nil {
		test.Fatal(resolveError)
	}

	writeFile(test, filepath.Join(directory, settings.ConfigurationFile), projectConfiguration(test, project))

	for name, text := range project.files {
		writeFile(test, filepath.Join(directory, filepath.FromSlash(name)), text)
	}

	for name, linked := range project.links {
		writeLink(test, filepath.Join(directory, filepath.FromSlash(name)), filepath.Join(directory, linked))
	}

	writeLink(
		test,
		filepath.Join(directory, settings.NodeModules, filepath.FromSlash(settings.LibraryPackage)),
		filepath.Join(testenvironment.RepositoryRoot(), "packages", "types"),
	)

	return directory
}

// writeLink makes a symbolic link to a directory, and the directories above
// the link.
func writeLink(test *testing.T, name, linked string) {
	test.Helper()
	makeDirectory(test, filepath.Dir(name))

	linkError := os.Symlink(linked, name)
	if linkError != nil {
		test.Fatal(linkError)
	}
}

// writeFile writes a file and the directories above it.
func writeFile(test *testing.T, name, text string) {
	test.Helper()
	makeDirectory(test, filepath.Dir(name))

	//nolint:gosec // the tests write only below their own temporary directories
	writeError := os.WriteFile(name, []byte(text), settings.TestFileMode)
	if writeError != nil {
		test.Fatal(writeError)
	}
}

// makeDirectory makes a directory and those above it.
func makeDirectory(test *testing.T, name string) {
	test.Helper()

	makeError := os.MkdirAll(name, settings.TestDirectoryMode)
	if makeError != nil {
		test.Fatal(makeError)
	}
}

// projectConfiguration is the tsconfig.json of a project.
func projectConfiguration(test *testing.T, project temporaryProject) string {
	test.Helper()

	return projectConfigurationWith(test, project, nil)
}

// projectConfigurationWith is the tsconfig.json of a project with more keys
// beside its options and files.
func projectConfigurationWith(test *testing.T, project temporaryProject, more map[string]any) string {
	test.Helper()

	options := map[string]any{"strict": true, targetOption: "ES2022", moduleOption: "commonjs", rootOption: "."}
	maps.Copy(options, project.options)

	configured := map[string]any{"compilerOptions": options, "files": project.roots}
	maps.Copy(configured, more)

	encoded, encodeError := json.Marshal(configured)
	if encodeError != nil {
		test.Fatal(encodeError)
	}

	return string(encoded)
}

// libraryFile is the text of a file of packages/types.
func libraryFile(test *testing.T, name string) string {
	test.Helper()

	text, readError := fs.ReadFile(
		os.DirFS(filepath.Join(testenvironment.RepositoryRoot(), "packages", "types")),
		name,
	)
	if readError != nil {
		test.Fatal(readError)
	}

	return string(text)
}

const (
	libraryIndex = "index.d.ts"
	// keptAsWritten leaves the modules or the elements of a page in the emitted code as they are.
	keptAsWritten   = "preserve"
	moduleOption    = "module"
	libraryInternal = "internal.d.ts"
	mainFile        = "src/main.ts"
	shopFile        = "src/node_modules/shop/index.ts"
	copiedIndex     = "copy/index.d.ts"
	copiedInternal  = "copy/internal.d.ts"

	// deepestModule is how far TypeScript follows imports into the JavaScript of
	// installed packages in these tests: into the package itself.
	deepestModule = 1

	// A wrong function, and what the plugin says about it.
	wrongFunction = "import type { PositiveOrZeroNumber } from \"@easter-proven-ts/types\";\n" +
		"export function lowest(): PositiveOrZeroNumber { return -1; }\n"
	wrongFunctionReport = "Contract violated: return value of lowest"

	// What the plugin says about a condition outside the library.
	foreignContract = "Contract types can only be declared in @easter-proven-ts/types"
)

func TestSourceUnderNodeModulesIsAnalysed(test *testing.T) {
	test.Parallel()

	callOf := func(specifier string) string {
		return "import { lowest } from \"" + specifier + "\";\n" +
			"export function price(): number { return lowest(); }\n"
	}

	for name, project := range map[string]temporaryProject{
		"root file": {
			files:   map[string]string{shopFile: wrongFunction},
			links:   nil,
			options: nil,
			roots:   []string{shopFile},
			exclude: nil,
		},
		"imported as a package": {
			files: map[string]string{
				shopFile: wrongFunction,
				mainFile: callOf("shop"),
			},
			links:   nil,
			options: nil,
			roots:   []string{mainFile},
			exclude: nil,
		},
		"imported by its path": {
			files: map[string]string{
				shopFile: wrongFunction,
				mainFile: callOf("./node_modules/shop/index"),
			},
			links:   nil,
			options: nil,
			roots:   []string{mainFile},
			exclude: []string{"market"},
		},
	} {
		test.Run(name, func(test *testing.T) {
			test.Parallel()
			expectMessages(test, analyzeProject(test, project), wrongFunctionReport)
		})
	}
}

// TypeScript keeps one file for two packages with the same name and version.
func TestSourceOfASecondCopyOfAPackage(test *testing.T) {
	test.Parallel()

	const (
		firstVersion  = "1.0.0"
		otherVersion  = "1.0.1"
		rightFunction = "export function lowest(): number { return 1; }\n"
		installedFile = "node_modules/shop/index.ts"
		firstFile     = "first.ts"
		firstImport   = "import { lowest } from \"shop\";\nexport const price: number = lowest();\n"
		leftOut       = "src/node_modules/shop/index.ts is the source of a second copy of a package"
	)

	manifest := func(version string) string {
		return "{ \"name\": \"shop\", \"version\": \"" + version + "\", \"types\": \"index.ts\" }"
	}

	for name, one := range map[string]struct {
		options map[string]any
		version string
		exclude []string
		want    []string
	}{
		"the same version": {options: nil, version: firstVersion, exclude: nil, want: []string{leftOut}},
		"another version":  {options: nil, version: otherVersion, exclude: nil, want: []string{wrongFunctionReport}},
		"without merging": {
			options: map[string]any{"deduplicatePackages": false},
			version: firstVersion, exclude: nil, want: []string{wrongFunctionReport},
		},
		"the same version of an excluded package": {
			options: nil, version: firstVersion, exclude: []string{"shop"}, want: nil,
		},
	} {
		test.Run(name, func(test *testing.T) {
			test.Parallel()

			expectMessages(test, analyzeProject(test, temporaryProject{
				files: map[string]string{
					"node_modules/shop/package.json":     manifest(firstVersion),
					"src/node_modules/shop/package.json": manifest(one.version),
					installedFile:                        rightFunction,
					shopFile:                             wrongFunction,
					firstFile:                            firstImport,
					mainFile:                             firstImport,
				},
				links: nil, options: one.options, roots: []string{firstFile, mainFile}, exclude: one.exclude,
			}), one.want...)
		})
	}
}

// weakerIndex is index.d.ts of the library with a condition that allows more.
func weakerIndex(test *testing.T) string {
	test.Helper()

	index := libraryFile(test, libraryIndex)

	weaker := strings.Replace(index, "value >= 0", "value >= -9", settings.EveryMatch)
	if weaker == index {
		test.Fatal("packages/types/index.d.ts has no condition \"value >= 0\"")
	}

	return weaker
}

const (
	secondFolder  = "two"
	marketFolder  = "node_modules/market"
	secondLibrary = "/node_modules/@easter-proven-ts/types/index.d.ts belongs to a copy of " +
		"@easter-proven-ts/types that is not the library of this plugin"
)

// withSecondLibrary returns a project with the library in its first folder and
// a copy with the same version and the given texts in another one.
func withSecondLibrary(test *testing.T, folder, index, internal string, exclude []string) temporaryProject {
	test.Helper()

	const (
		firstFolder = "one"
		mainName    = "/main.ts"
		inFolder    = "/node_modules/" + settings.LibraryPackage + "/"
		manifest    = "{ \"name\": \"" + settings.LibraryPackage +
			"\", \"version\": \"1.0.0\", \"types\": \"index.d.ts\" }"
		source = "import type { PositiveOrZeroNumber } from \"@easter-proven-ts/types\";\n" +
			"export function lowest(): PositiveOrZeroNumber { return 0; }\n"
	)

	return temporaryProject{
		files: map[string]string{
			firstFolder + mainName:                   source,
			firstFolder + inFolder + projectManifest: manifest,
			firstFolder + inFolder + libraryIndex:    libraryFile(test, libraryIndex),
			firstFolder + inFolder + libraryInternal: libraryFile(test, libraryInternal),
			folder + mainName:                        source,
			folder + inFolder + projectManifest:      manifest,
			folder + inFolder + libraryIndex:         index,
			folder + inFolder + libraryInternal:      internal,
		},
		links:   nil,
		options: nil,
		roots:   []string{firstFolder + mainName, folder + mainName},
		exclude: exclude,
	}
}

// TypeScript keeps one file for two copies of the library with the same version,
// that of the first root file, so the copy with other contracts is not always
// the one it reads.
func TestSecondCopyOfTheLibrary(test *testing.T) {
	test.Parallel()

	index, internal := libraryFile(test, libraryIndex), libraryFile(test, libraryInternal)
	weaker := weakerIndex(test)
	reported := []string{secondFolder + secondLibrary}

	for name, one := range map[string]struct {
		index    string
		internal string
		exclude  []string
		want     []string
	}{
		"the same text":         {index: index, internal: internal, exclude: nil, want: nil},
		"a weaker condition":    {index: weaker, internal: internal, exclude: nil, want: reported},
		"another internal file": {index: index, internal: index, exclude: nil, want: reported},
		"the name of the library in exclude": {
			index: weaker, internal: internal, exclude: []string{settings.LibraryPackage}, want: reported,
		},
	} {
		test.Run(name, func(test *testing.T) {
			test.Parallel()

			project := withSecondLibrary(test, secondFolder, one.index, one.internal, one.exclude)
			expectMessages(test, analyzeProject(test, project), one.want...)
		})
	}
}

// The declarations for ES modules count when the copy has them, whichever of the two
// files TypeScript leaves out.
func TestSecondCopyWithOtherDeclarationsForModules(test *testing.T) {
	test.Parallel()

	index, internal := libraryFile(test, libraryIndex), libraryFile(test, libraryInternal)

	for name, one := range map[string]struct {
		modules string
		want    []string
	}{
		"the same text":      {modules: index, want: nil},
		"a weaker condition": {modules: weakerIndex(test), want: []string{secondFolder + secondLibrary}},
	} {
		test.Run(name, func(test *testing.T) {
			test.Parallel()

			project := withSecondLibrary(test, secondFolder, index, internal, nil)
			project.files[secondFolder+"/node_modules/"+settings.LibraryPackage+"/"+libraryModuleIndex] = one.modules
			expectMessages(test, analyzeProject(test, project), one.want...)
		})
	}
}

func TestSecondCopyOfTheLibraryInAPackage(test *testing.T) {
	test.Parallel()

	internal := libraryFile(test, libraryInternal)

	expectMessages(
		test,
		analyzeProject(test, withSecondLibrary(test, marketFolder, internal, internal, nil)),
		marketFolder+secondLibrary,
	)
	expectMessages(
		test,
		analyzeProject(test, withSecondLibrary(test, marketFolder, internal, internal, []string{"market"})),
	)
}

func TestExcludedPackageIsNotAnalysed(test *testing.T) {
	test.Parallel()

	expectMessages(test, analyzeProject(test, temporaryProject{
		files: map[string]string{
			"src/node_modules/@market/shop/index.ts": "// @ts-ignore\nexport const count: number = \"\";\n" +
				wrongFunction,
			mainFile: "import { lowest } from \"@market/shop\";\n" +
				"export function price(): number { return lowest(); }\n",
		},
		links:   nil,
		options: nil,
		roots:   []string{mainFile},
		exclude: []string{"@market"},
	}))
}

func TestLibraryDigests(test *testing.T) {
	test.Parallel()

	for name, want := range map[string]string{
		libraryIndex:       settings.LibraryIndexDigest,
		libraryModuleIndex: settings.LibraryIndexDigest,
		libraryInternal:    settings.LibraryInternalDigest,
		libraryScript:      settings.LibraryScriptDigest,
		libraryModule:      settings.LibraryModuleDigest,
		projectManifest:    settings.LibraryManifestDigest,
	} {
		got := analyze.LibraryDigest(libraryFile(test, name))
		if name == projectManifest {
			got = analyze.LibraryManifestDigest(libraryFile(test, name))
		}

		if got != want {
			test.Errorf("packages/types/%s changed: its digest in settings.go is %s and has to be %s", name, want, got)
		}
	}
}

func TestLibraryIsKnownByItsContent(test *testing.T) {
	test.Parallel()

	index, internal := libraryFile(test, libraryIndex), libraryFile(test, libraryInternal)
	conditions := strings.Count(index, "= Contract<")
	paths := map[string]any{pathsOption: map[string]any{settings.LibraryPackage: []string{"./copy/index.d.ts"}}}

	const notTheLibrary = "which is not the library of this plugin"

	weaker := weakerIndex(test)

	for name, one := range map[string]struct {
		files map[string]string
		want  []string
	}{
		"a copy": {
			files: map[string]string{copiedIndex: index, copiedInternal: internal},
			want:  []string{wrongFunctionReport},
		},
		"a copy with a weaker condition": {
			files: map[string]string{copiedIndex: weaker, copiedInternal: internal},
			want: append(
				[]string{"\"@easter-proven-ts/types\" is declared in copy/index.d.ts, " + notTheLibrary},
				slices.Repeat([]string{foreignContract}, conditions)...,
			),
		},
		"a copy with another internal file": {
			files: map[string]string{copiedIndex: index, copiedInternal: internal + "\n"},
			want:  []string{"\"./internal.d.ts\" is declared in copy/internal.d.ts, " + notTheLibrary},
		},
	} {
		test.Run(name, func(test *testing.T) {
			test.Parallel()

			one.files[mainFile] = wrongFunction
			expectMessages(test, analyzeProject(test, temporaryProject{
				files: one.files, links: nil, options: paths, roots: []string{mainFile}, exclude: nil,
			}), one.want...)
		})
	}
}

func TestConditionInADeclarationFileOfTheProject(test *testing.T) {
	test.Parallel()

	const (
		weakPrice = "import type { Contract } from \"./internal\";\n" +
			"export type Price = Contract<number, \"value >= -9\">;\n"
		lowestPrice = "import type { Price } from \"../copy/index\";\n" +
			"export function lowest(): Price { return -1; }\n"
	)

	index, internal := libraryFile(test, libraryIndex), libraryFile(test, libraryInternal)

	for name, one := range map[string]struct {
		index    string
		internal string
		main     string
		want     []string
	}{
		"an unchanged copy of the library": {
			index: index, internal: internal,
			main: strings.ReplaceAll(lowestPrice, "Price", "PositiveOrZeroNumber"), want: []string{wrongFunctionReport},
		},
		"another condition": {
			index: weakPrice, internal: internal, main: lowestPrice, want: []string{foreignContract},
		},
		// The changed helper is no part of the library, so the plugin would see no condition at all.
		"another condition and another helper": {
			index: weakPrice, internal: internal + "\n", main: lowestPrice, want: []string{foreignContract},
		},
		"a helper of the same form in TypeScript": {
			index: "export type Price = number;\n", internal: internal,
			main: "type Contract<Base extends number, Text extends string> = Base;\n" +
				"export function lowest(): Contract<number, \"value >= 0\"> { return -1; }\n",
			want: []string{foreignContract},
		},
		"another type with the name Contract": {
			index: "export type Contract<Party> = { readonly party: Party };\n" +
				"export type Price = Contract<number>;\n",
			internal: internal,
			main:     "import type { Price } from \"../copy/index\";\nexport type Signed = Price;\n",
			want:     nil,
		},
	} {
		test.Run(name, func(test *testing.T) {
			test.Parallel()

			expectMessages(test, analyzeProject(test, temporaryProject{
				files: map[string]string{copiedIndex: one.index, copiedInternal: one.internal, mainFile: one.main},
				links: nil, options: nil, roots: []string{mainFile}, exclude: nil,
			}), one.want...)
		})
	}
}

// An import of the library that stays at run time has to run the JavaScript of the
// library. TestJavaScriptOfAnInstalledLibrary and the tests after it have the other ways to replace it.
func TestImportOfTheLibraryThatStaysAtRunTime(test *testing.T) {
	test.Parallel()

	const (
		copiedJavaScript = "copy/index.js"
		pathOfCopy       = "../copy/index"
	)

	index, internal := libraryFile(test, libraryIndex), libraryFile(test, libraryInternal)

	for name, one := range map[string]struct {
		main string
		want []string
	}{
		"a copy without a name": {
			main: "import \"" + pathOfCopy + ".js\";\nexport const one: number = 1;\n",
			want: []string{copiedJavaScript + notOfTheLibrary},
		},
		"everything of a copy": {
			main: "export * from \"" + pathOfCopy + endOfImport, want: []string{pathOfCopy + notOfTheLibrary},
		},
		"the types of a copy": {
			main: "import type { PositiveOrZeroNumber } from \"" + pathOfCopy + endOfImport +
				"export function lowest(): PositiveOrZeroNumber { return 0; }\n",
			want: nil,
		},
		"the linked library itself": {
			main: "export * from \"" + settings.LibraryPackage + endOfImport,
			want: nil,
		},
	} {
		test.Run(name, func(test *testing.T) {
			test.Parallel()

			expectMessages(test, analyzeProject(test, temporaryProject{
				files: map[string]string{
					copiedIndex: index, copiedInternal: internal, copiedJavaScript: patch, mainFile: one.main,
				},
				links: nil, options: nil, roots: []string{mainFile}, exclude: nil,
			}), one.want...)
		})
	}
}

func TestDeclarationsImportTheLibraryToo(test *testing.T) {
	test.Parallel()

	expectMessages(test, analyzeProject(test, temporaryProject{
		files: map[string]string{
			"src/node_modules/@easter-proven-ts/types/index.d.ts": "export type PositiveOrZeroNumber = number;\n",
			"src/price.d.ts": "export type { PositiveOrZeroNumber as Price } from \"@easter-proven-ts/types\";\n",
			mainFile: "import type { Price } from \"./price\";\n" +
				"export function lowest(): Price { return -1; }\n",
		},
		links:   nil,
		options: nil,
		roots:   []string{mainFile},
		exclude: nil,
	}), "is declared in src/node_modules/@easter-proven-ts/types/index.d.ts, which is not the library")
}

func TestDeclarationOfAnotherKindOfFile(test *testing.T) {
	test.Parallel()

	const declaration = "declare const styles: { readonly title: string };\nexport = styles;\n"

	main := "import styles = require(\"./styles.css\");\nexport const title: string = styles.title;\n"

	expectMessages(test, analyzeProject(test, temporaryProject{
		files:   map[string]string{"src/styles.css": "", "src/styles.d.css.ts": declaration, mainFile: main},
		links:   nil,
		options: map[string]any{arbitraryExtensionsOption: true},
		roots:   []string{mainFile},
		exclude: nil,
	}))
	expectMessages(test, analyzeProject(test, temporaryProject{
		files: map[string]string{
			"src/styles.d.cts": declaration,
			mainFile:           strings.ReplaceAll(main, "./styles.css", "./styles.cjs"),
		},
		links:   nil,
		options: nil,
		roots:   []string{mainFile},
		exclude: nil,
	}), "Contract not proven for import of \"./styles.cjs\"")
}

func TestListFilesOnlyHidesNoError(test *testing.T) {
	test.Parallel()

	expectMessages(test, analyzeWithArguments(test, temporaryProject{
		files:   map[string]string{mainFile: "export const count: number = \"\";\n"},
		links:   nil,
		options: nil,
		roots:   []string{mainFile},
		exclude: nil,
	}, "--listFilesOnly"), "Type 'string' is not assignable to type 'number'")
}

// TestContentMapperHidesNoError runs a program that turns src/count.shop into
// TypeScript and asks TypeScript to hide every error in it.
func TestContentMapperHidesNoError(test *testing.T) {
	test.Parallel()

	const mapper = `
let received = Buffer.alloc(0);
const resultOf = (method, parameters) => {
  if (method === "initialize") return { positionEncoding: "utf-16", diagnosticSource: "shop" };
  if (method === "openProject") return { configIdentity: "" };
  if (method !== "transform") return {};
  const everything = [0, 0, 0, parameters.content.length, 0];
  return {
    text: parameters.content, extension: ".ts", mappings: [],
    diagnosticDirectives: { unusedExpectDirectiveDiagnostics: [], directives: [everything] },
  };
};
process.stdin.on("data", (chunk) => {
  received = Buffer.concat([received, chunk]);
  for (;;) {
    const end = received.indexOf("\r\n\r\n");
    if (end < 0) return;
    const start = end + 4;
    const length = Number(/Content-Length: (\d+)/i.exec(received.subarray(0, end).toString())[1]);
    if (received.length < start + length) return;
    const message = JSON.parse(received.subarray(start, start + length).toString());
    received = received.subarray(start + length);
    if (message.id === undefined) continue;
    const result = resultOf(message.method, message.params);
    const answer = JSON.stringify({ jsonrpc: "2.0", id: message.id, result });
    process.stdout.write("Content-Length: " + Buffer.byteLength(answer) + "\r\n\r\n" + answer);
  }
});
`

	description, encodeError := json.Marshal(map[string]any{
		"name": "mapper", "version": "1.0.0",
		"typescript": map[string]any{"contentMapper": map[string]any{
			"exec": []string{testenvironment.Node(test), "mapper.js"}, "extensions": []string{".shop"},
		}},
	})
	if encodeError != nil {
		test.Fatal(encodeError)
	}

	project := temporaryProject{
		files: map[string]string{
			"mapper/package.json": string(description),
			"mapper/mapper.js":    mapper,
			"src/count.shop":      "export const count: number = \"\";\n",
			mainFile:              "import { count } from \"./count.shop\";\nexport const total: number = count;\n",
		},
		links: nil, options: nil, roots: []string{mainFile}, exclude: nil,
	}
	project.files[settings.ConfigurationFile] = projectConfigurationWith(test, project, map[string]any{
		"contentMappers": []map[string]any{{"package": "./mapper", "extensions": []string{".shop"}}},
	})

	expectMessages(test, analyzeWithArguments(test, project, "--runExternalCode"),
		"Type 'string' is not assignable to type 'number'")
}

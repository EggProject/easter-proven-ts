package analyze_test

import (
	"encoding/json"
	"io/fs"
	"maps"
	"os"
	"path/filepath"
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

	directory := writeProject(test, project)

	var loadOptions driver.LoadProgramOptions

	program, parseDiagnostics, loadError := driver.LoadProgram(
		directory,
		filepath.Join(directory, "tsconfig.json"),
		loadOptions,
	)
	if loadError != nil {
		test.Fatal(loadError)
	}
	defer closeProgram(test, program)

	if len(parseDiagnostics) > settings.EmptyLength {
		test.Fatalf("configuration diagnostics: %+v", parseDiagnostics)
	}

	options := configuration.Options{Exclude: project.exclude}
	analyze.RevealErrors(program, options)

	reported := program.Diagnostics()
	solver := &smt.Solver{Path: testenvironment.Z3(test), Rlimit: settings.ResourceLimit}
	reported = append(reported, analyze.New(program, directory, options, solver).Run().Diagnostics...)

	messages := make([]string, settings.EmptyLength, len(reported))
	for _, one := range reported {
		messages = append(messages, one.Message)
	}

	return messages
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

	writeFile(test, filepath.Join(directory, "tsconfig.json"), projectConfiguration(test, project))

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

	options := map[string]any{"strict": true, "target": "ES2022", "module": "commonjs", "rootDir": "."}
	maps.Copy(options, project.options)

	encoded, encodeError := json.Marshal(map[string]any{"compilerOptions": options, "files": project.roots})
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
	mainFile       = "src/main.ts"
	shopFile       = "src/node_modules/shop/index.ts"
	copiedIndex    = "copy/index.d.ts"
	copiedInternal = "copy/internal.d.ts"

	// deepestModule is how far TypeScript follows imports into the JavaScript of
	// installed packages in these tests: into the package itself.
	deepestModule = 1

	// A wrong function, and what the plugin says about it.
	wrongFunction = "import type { PositiveOrZeroNumber } from \"@easter-proven-ts/types\";\n" +
		"export function lowest(): PositiveOrZeroNumber { return -1; }\n"
	wrongFunctionReport = "Contract violated: return value of lowest"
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

func TestJavaScriptUnderNodeModules(test *testing.T) {
	test.Parallel()

	installed := map[string]string{
		"src/node_modules/shop/index.js": "exports.price = 1;\n",
		mainFile:                         "import { price } from \"shop\";\nexport const total: number = price;\n",
	}
	options := map[string]any{"allowJs": true, "maxNodeModuleJsDepth": deepestModule, "outDir": "dist"}

	// TypeScript reads the JavaScript of an installed package for its types
	// and does not write it; a root file it writes.
	expectMessages(test, analyzeProject(test, temporaryProject{
		files: installed, links: nil, options: options, roots: []string{mainFile}, exclude: nil,
	}))
	expectMessages(test, analyzeProject(test, temporaryProject{
		files: installed, links: nil, options: options, roots: []string{"src/node_modules/shop/index.js"}, exclude: nil,
	}), "TypeScript does not check the types of this JavaScript file")
}

func TestLibraryDigests(test *testing.T) {
	test.Parallel()

	for name, want := range map[string]string{
		"index.d.ts":    settings.LibraryIndexDigest,
		"internal.d.ts": settings.LibraryInternalDigest,
	} {
		if got := analyze.LibraryDigest(libraryFile(test, name)); got != want {
			test.Errorf("packages/types/%s changed: its digest in settings.go is %s and has to be %s", name, want, got)
		}
	}
}

func TestLibraryIsKnownByItsContent(test *testing.T) {
	test.Parallel()

	index, internal := libraryFile(test, "index.d.ts"), libraryFile(test, "internal.d.ts")
	paths := map[string]any{"paths": map[string]any{settings.LibraryPackage: []string{"./copy/index.d.ts"}}}

	const notTheLibrary = "which is not the library of this plugin"

	weaker := strings.Replace(index, "value >= 0", "value >= -9", settings.EveryMatch)
	if weaker == index {
		test.Fatal("packages/types/index.d.ts has no condition \"value >= 0\"")
	}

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
			want:  []string{"\"@easter-proven-ts/types\" is declared in copy/index.d.ts, " + notTheLibrary},
		},
		"a copy with another internal file": {
			files: map[string]string{copiedIndex: index, copiedInternal: internal + "\n"},
			want:  []string{"\"./internal\" is declared in copy/internal.d.ts, " + notTheLibrary},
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
		files:   map[string]string{"src/styles.d.css.ts": declaration, mainFile: main},
		links:   nil,
		options: map[string]any{"allowArbitraryExtensions": true},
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

package analyze_test

import (
	"path/filepath"
	"slices"
	"testing"

	"github.com/samchon/ttsc/packages/ttsc/driver"

	"github.com/EggProject/easter-proven-ts/packages/plugin/go/analyze"
	"github.com/EggProject/easter-proven-ts/packages/plugin/go/configuration"
	"github.com/EggProject/easter-proven-ts/packages/plugin/go/settings"
	"github.com/EggProject/easter-proven-ts/packages/plugin/go/smt"
)

// These tests hold which hidden errors of a declaration file stay hidden,
// because they make no proof false (the codes in settings.go), and which are
// reported.

const (
	generatedFile = "src/generated.d.ts"
	itemFile      = "src/item.d.ts"

	declaredItem = "export interface Item { readonly price: number }\n"
	ignoredLine  = "  // @ts-ignore\n"
	// linkOfNext is a line of the file link.d.ts that Next.js writes for
	// "typedRoutes": no module of React 19 declares a global namespace JSX.
	linkOfNext = "declare module \"link\" {\n  export default function Link(): JSX.Element;\n}\n"

	reportOfNamespace = "Cannot find namespace 'JSX'"
	refusedExport     = "Exports and export assignments are not permitted in module augmentations"
	unprovenResult    = "Contract not proven for return value of result"
	violatedResult    = "Contract violated: return value of result"
	unnamedTypeReport = "The inferred type of 'shown' cannot be named without a reference to 'Inner'"

	listOnlyArgument = "--listFilesOnly"
	noCheckArgument  = "--noCheck"
	noEmitArgument   = "--noEmit"
	sideEffectOption = "noUncheckedSideEffectImports"

	scriptManifest = `{ "version": "1.0.0", "main": "index.js" }`
	numberAsText   = "Type 'number' is not assignable to type 'string'"

	excludedImport = "import \"" + excludedPackage + endOfImport

	marketImport = "import { size } from \"market\";\nexport const wide: number = size;\n"
)

// analyzeGenerated analyses a project with a declaration file that a tool wrote.
func analyzeGenerated(test *testing.T, declarations, main string, skipLibrary bool) []string {
	test.Helper()

	return analyzeProject(test, temporaryProject{
		files: map[string]string{generatedFile: declarations, itemFile: declaredItem, mainFile: main},
		links: nil, options: map[string]any{skipLibraryOption: skipLibrary, unusedNamesOption: true},
		roots: []string{generatedFile, mainFile}, exclude: nil,
	})
}

// The forms are those that Next.js, unimport (unplugin-auto-import, Nuxt) and
// Vue Router write.
func TestGeneratedDeclarationsWithHarmlessErrors(test *testing.T) {
	test.Parallel()

	for name, declarations := range map[string]string{
		"a type added to a module": "import type {} from './item';\n" +
			"declare module './item' {\n  export type * as Self from './item';\n}\n",
		"Next.js":                       linkOfNext,
		"Next.js beside a similar name": "declare namespace Jsx { type Element = string }\n" + linkOfNext,
		"unimport": hiddenErrors + "export {};\ndeclare global {\n" + ignoredLine +
			"  export type { Item } from './item'\n  import('./item')\n" + ignoredLine +
			"  export type * as Items from './item'\n" + ignoredLine + "  import('./item')\n}\n",
		"Vue Router": hiddenErrors + "interface Files { 'index.vue': { routes: '/' } }\n" +
			"export type NamesFor<Path extends string> =\n" +
			"  Files extends Record<Path, infer Info> ? Info['routes'] : never;\n",
	} {
		test.Run(name, func(test *testing.T) {
			test.Parallel()
			expectMessages(test, analyzeGenerated(test, declarations, anyModule, true))
		})
	}
}

// Each hidden error gives the author nothing that right code does not give: the
// same program with the declaration written openly has the same result.
func TestHarmlessErrorsProveNoMoreThanRightCode(test *testing.T) {
	test.Parallel()

	const (
		contract     = "import type { PositiveOrZeroNumber } from \"@easter-proven-ts/types\";\n"
		resultOf     = contract + "export function result(): PositiveOrZeroNumber { return "
		resultOfOne  = contract + "export function result(item: Item): PositiveOrZeroNumber { return item.price; }\n"
		importOfItem = "import type {} from './item';\n"
		importOfGet  = "import type { Get } from \"./generated\";\n"
		notNumber    = "is not assignable to type 'number'"
	)

	for name, one := range map[string]struct {
		hidden, openly, main string
		want                 []string
	}{
		"a namespace nobody declares": {
			hidden: "declare function least(): Missing.Price;\n",
			openly: "declare function least(): any;\n",
			main:   resultOf + "least(); }\n", want: []string{unprovenResult},
		},
		"an extended type of a namespace nobody declares": {
			hidden: "interface Item extends Missing.Base { readonly price: number }\n",
			openly: "interface Item { readonly price: number }\n",
			main:   resultOfOne, want: []string{violatedResult},
		},
		"an exported type in declare global": {
			hidden: importOfItem + "declare global {\n  export type { Item } from './item';\n}\n",
			openly: importOfItem + "declare global {\n  interface Item { readonly price: number }\n}\n",
			main:   resultOfOne, want: []string{violatedResult},
		},
		"a statement": {
			hidden: "declare let least: number | undefined;\nleast = 1;\nimport('./item');\n",
			openly: "declare let least: number | undefined;\n",
			main:   resultOf + "least ?? 0; }\n", want: []string{unprovenResult},
		},
		"a key of a type that has it": {
			hidden: "export type Get<Type> = Type['price'];\n",
			openly: "export type Get<Type> = Type extends { price: infer Price } ? Price : unknown;\n",
			main: importOfGet +
				"export function price(value: Get<{ price: string }>): number { return value; }\n",
			want: []string{notNumber, "[CP200] Contract not proven for return value of price"},
		},
		"a key of a type that does not have it": {
			hidden: "export type Get<Type> = Type['price'];\n",
			openly: "export type Get<Type> = Type extends { price: infer Price } ? Price : unknown;\n",
			main: importOfGet +
				"export function price(value: Get<{ name: string }> & {}): number {\n" +
				"  const read: number = value;\n  return read;\n}\n",
			want: []string{notNumber, uncheckedInitial("read")},
		},
	} {
		test.Run(name, func(test *testing.T) {
			test.Parallel()

			openly := analyzeGenerated(test, one.openly, one.main, true)
			expectMessages(test, openly, one.want...)
			expectMessages(test, analyzeGenerated(test, one.hidden, one.main, true), openly...)
		})
	}
}

func TestHiddenErrorsOfDeclarationsThatAreReported(test *testing.T) {
	test.Parallel()

	augmented := "import Fake = require('./item');\ndeclare module './main' {\n" + ignoredLine

	for name, one := range map[string]struct {
		declarations string
		want         []string
	}{
		"a wrong variance annotation": {declarations: brokenCell, want: []string{brokenCellReport}},
		"a wrong extended type": {
			declarations: "interface Base { readonly price: number }\n" +
				"export interface Item extends Base { readonly price: string }\n",
			want: []string{"Interface 'Item' incorrectly extends interface 'Base'"},
		},
		"two types for one name": {
			declarations: "declare const least: number;\ndeclare const least: string;\n",
			want: []string{
				"Cannot redeclare block-scoped variable 'least'", "Cannot redeclare block-scoped variable 'least'",
			},
		},
		"two types for one field": {
			declarations: "interface Item { price: number }\ninterface Item { price: string }\n",
			want:         []string{"Subsequent property declarations must have the same type"},
		},
		"a name nobody declares": {
			declarations: "export type Price = Missing;\n", want: []string{"Cannot find name 'Missing'"},
		},
		"a module nobody finds": {
			declarations: "export type Price = import('missing').Price;\n",
			want:         []string{"Cannot find module 'missing'"},
		},
		// It takes the place of everything the module exports.
		"a value in place of a module": {
			declarations: augmented + "  export = Fake;\n}\n", want: []string{refusedExport},
		},
		"values added to a module": {
			declarations: augmented + "  export * from './item';\n}\n", want: []string{refusedExport},
		},
	} {
		test.Run(name, func(test *testing.T) {
			test.Parallel()
			expectMessages(test, analyzeGenerated(test, one.declarations, anyModule, true), one.want...)
		})
	}
}

// Nothing hides these errors, or they stand in a source, where the code uses
// what the error is about.
func TestHarmlessCodesThatAreReported(test *testing.T) {
	test.Parallel()

	test.Run("without skipLibCheck", func(test *testing.T) {
		test.Parallel()
		expectMessages(test, analyzeGenerated(test, linkOfNext, anyModule, false), reportOfNamespace)
	})
	test.Run("in a source", func(test *testing.T) {
		test.Parallel()
		expectMessages(test, analyzeGenerated(
			test, emptyModule, "// @ts-ignore\nexport type Link = JSX.Element;\n", true,
		), reportOfNamespace)
	})
}

// unnamedType returns two installed packages, and with them a source whose
// declaration file TypeScript cannot write: it would have to name a type of
// the package inner, which only the package market reaches.
func unnamedType(source string) map[string]string {
	const (
		innerFolder = marketFolder + "/node_modules/inner"
		description = `{ "version": "1.0.0", "types": "index.d.ts" }`
	)

	return map[string]string{
		source:                             "import { value } from \"market\";\nexport const shown = value;\n",
		marketFolder + manifestFile:        description,
		marketFolder + indexOfDeclarations: "import { Inner } from \"inner\";\nexport declare const value: Inner;\n",
		innerFolder + manifestFile:         description,
		innerFolder + indexOfDeclarations:  "export interface Inner { readonly price: number }\n",
	}
}

// With "noEmit" TypeScript looks for the errors of the declaration files it would
// write only when it has found no other error, and without it only while it writes
// them. A hidden error that stays hidden must not keep the plugin from looking.
func TestHarmlessErrorHidesNoDeclarationError(test *testing.T) {
	test.Parallel()

	harmless := "export function count(): number {\n" + ignoredLine + "  const unused = 1;\n  return 2;\n}\n"
	writing := []string{"--declaration", "--noUnusedLocals"}
	arguments := slices.Concat(writing, []string{noEmitArgument})

	alone := unnamedType(mainFile)
	alone[mainFile] += harmless

	test.Run("alone", func(test *testing.T) {
		test.Parallel()

		project := temporaryProject{
			files: alone, links: nil, options: nil, roots: []string{mainFile}, exclude: nil,
		}

		expectMessages(test, analyzeWithArguments(test, project, arguments...), unnamedTypeReport)
		expectMessages(test, analyzeWithArguments(test, project, writing...), unnamedTypeReport)
		expectMessages(test, analyzeWithArguments(
			test, project, slices.Concat(arguments, []string{listOnlyArgument})...,
		), unnamedTypeReport)
	})
	// ttsc leaves out the error for the unused type parameters of the first line.
	test.Run("beside an error that ttsc leaves out", func(test *testing.T) {
		test.Parallel()

		files := unnamedType(mainFile)
		files[mainFile] += "export function pick<First, Second>(text: string): string;\n" +
			"export function pick(text: string): string { return text; }\n"

		expectMessages(test, analyzeWithArguments(test, temporaryProject{
			files: files, links: nil, options: nil, roots: []string{mainFile}, exclude: nil,
		}, slices.Concat(arguments, []string{"--noUnusedParameters"})...), unnamedTypeReport)
	})
	// TypeScript does not look for the errors of a project under "references".
	test.Run("beside an error of a referenced project", func(test *testing.T) {
		test.Parallel()

		files := unnamedType(mainFile)
		files[mainFile] += harmless + "export { lowest } from \"" + importedShop + "\";\n"
		files[shopSource] = "export const lowest: string = 1;\n"

		expectMessages(
			test, analyzeWithArguments(test, referencingProject(test, nil, files, "src/lowest.ts"), arguments...),
			numberAsText, unnamedTypeReport, uncheckedInitial("lowest"),
		)
	})
}

// ttsc moves the errors it reports back when a plugin puts text before each file,
// so the same error has two places. It must not be reported twice.
func TestDeclarationErrorBehindTextOfAnotherPlugin(test *testing.T) {
	test.Parallel()

	directory := writeProject(test, temporaryProject{
		files: unnamedType(mainFile), links: nil, options: map[string]any{"declaration": true, "noEmit": true},
		roots: []string{mainFile}, exclude: nil,
	})

	var loadOptions driver.LoadProgramOptions

	loadOptions.SourcePreamble = "/** A banner.\n */\n"

	program, parseDiagnostics, loadError := driver.LoadProgram(
		directory, filepath.Join(directory, settings.ConfigurationFile), loadOptions,
	)
	if loadError != nil {
		test.Fatal(loadError)
	}

	if len(parseDiagnostics) > settings.EmptyLength {
		test.Fatalf("configuration diagnostics: %+v", parseDiagnostics)
	}

	defer closeProgram(test, program)

	solver := &smt.Solver{Path: "", Rlimit: settings.ResourceLimit}
	analyzer := analyze.New(program, directory, configuration.Defaults(), solver)

	reported := analyzer.TypeScriptDiagnostics()
	reported = append(reported, analyzer.DeclarationErrors(reported)...)

	messages := make([]string, settings.EmptyLength, len(reported))
	for _, one := range reported {
		messages = append(messages, one.Message)
	}

	expectMessages(test, messages, unnamedTypeReport)
}

// With "listFilesOnly" TypeScript does not look for the errors of declaration
// files. The project cannot repair those of an excluded package.
func TestDeclarationErrorOfAnExcludedPackage(test *testing.T) {
	test.Parallel()

	const shopIndex = shopPackage + "/index.js"

	files := unnamedType(shopIndex)
	files[mainFile] = "import { shown } from \"" + excludedPackage + "\";\nexport const wide: object = shown;\n"
	files[shopPackage+manifestFile] = scriptManifest

	arguments := []string{noEmitArgument, "--declaration", "--allowJs"}
	project := temporaryProject{
		files: files, links: map[string]string{excludedLink: shopPackage}, options: nil,
		roots: []string{mainFile, shopIndex}, exclude: []string{excludedPackage},
	}

	expectMessages(test, analyzeWithArguments(test, project, arguments...), unnamedTypeReport)
	expectMessages(test, analyzeWithArguments(
		test, project, slices.Concat(arguments, []string{listOnlyArgument})...,
	))
}

// The option hides only what TypeScript looks for at such an import because of
// it. That a "composite" project does not list the imported file is an error
// with the option and without it. So is a wrong escape sequence in the name, a
// syntax error: TypeScript then looks for no other error in any file, so without
// it the wrong source of the project would pass.
func TestOtherErrorAtAnImportWithoutNames(test *testing.T) {
	test.Parallel()

	const shopIndex = shopPackage + "/index.js"

	for name, one := range map[string]struct {
		imported string
		main     string
		want     []string
	}{
		"a file that is not listed": {
			imported: "./side", main: anyModule,
			want: []string{"side.js' is not listed within the file list of project"},
		},
		"a syntax error": {
			imported: `./\xzz`, main: "export const text: string = 1;\n",
			want: []string{"Hexadecimal digit expected", uncheckedInitial("text")},
		},
	} {
		test.Run(name, func(test *testing.T) {
			test.Parallel()
			expectMessages(test, analyzeProject(test, temporaryProject{
				files: map[string]string{
					mainFile:                   excludedImport + one.main,
					shopIndex:                  "import \"" + one.imported + endOfImport,
					shopPackage + manifestFile: scriptManifest,
					shopPackage + "/side.js":   "export {};\n",
				},
				links: map[string]string{excludedLink: shopPackage},
				options: map[string]any{
					"composite": true, sideEffectOption: false,
					allowJavaScriptOption: true, outputOption: outputFolder,
				},
				roots: []string{mainFile, shopIndex}, exclude: []string{excludedPackage},
			}), one.want...)
		})
	}

	for name, one := range map[string]struct{ declarations, want string }{
		"an import in a namespace": {
			declarations: "declare namespace Theme { import \"theme\"; }\n",
			want:         "Import declarations in a namespace cannot reference a module",
		},
		"an unused @ts-expect-error": {
			declarations: "// @ts-expect-error\nimport \"./theme.css\";\n",
			want:         "Unused '@ts-expect-error' directive",
		},
	} {
		test.Run(name, func(test *testing.T) {
			test.Parallel()
			expectMessages(test, analyzeProject(test, temporaryProject{
				files: map[string]string{
					marketFolder + manifestFile:        `{ "version": "1.0.0", "types": "index.d.ts" }`,
					marketFolder + indexOfDeclarations: one.declarations + "export declare const size: number;\n",
					mainFile:                           marketImport,
				},
				links: nil, options: map[string]any{sideEffectOption: false}, roots: []string{mainFile}, exclude: nil,
			}), one.want)
		})
	}
}

// JavaScript that TypeScript does not check has errors of its own, such as a
// decorator at a parameter, and with a syntax error TypeScript looks for no other
// error in any file.
func TestExcludedJavaScriptKeepsTheOptionsOfTheProject(test *testing.T) {
	test.Parallel()

	const excluded = shopPackage + "/index.js"

	script := "class Size { constructor(@mark value) { this.value = value; } }\nfunction mark() {}\n" +
		"missing();\nexports.size = 1;\n"

	for name, one := range map[string]struct {
		own       string
		script    string
		arguments []string
		want      []string
	}{
		"noCheck":       {own: anyModule, script: script, arguments: []string{noCheckArgument}, want: nil},
		"listFilesOnly": {own: anyModule, script: script, arguments: []string{listOnlyArgument}, want: nil},
		"an error of the project": {
			own: "export const text: string = 1;\n", script: script, arguments: []string{noCheckArgument},
			want: []string{numberAsText, uncheckedInitial("text")},
		},
		"a syntax error": {
			own: anyModule, script: "exports.size = ;\n", arguments: []string{noCheckArgument},
			want: []string{"Expression expected"},
		},
		"without an option": {
			own: anyModule, script: "missing();\nexports.size = 1;\n", arguments: nil,
			want: []string{"Cannot find name 'missing'"},
		},
	} {
		test.Run(name, func(test *testing.T) {
			test.Parallel()
			expectMessages(test, analyzeWithArguments(test, temporaryProject{
				files: map[string]string{
					shopPackage + manifestFile: scriptManifest,
					excluded:                   one.script,
					mainFile:                   excludedImport + one.own,
				},
				links: map[string]string{excludedLink: shopPackage},
				options: map[string]any{
					allowJavaScriptOption: true, checkJavaScriptOption: true, outputOption: outputFolder,
				},
				roots: []string{mainFile}, exclude: []string{excludedPackage},
			}, one.arguments...), one.want...)
		})
	}
}

// The source of a project under "references" is asked for its errors twice when
// the option is off.
func TestErrorOfAReferencedProjectIsReportedOnce(test *testing.T) {
	test.Parallel()

	project := referencingProject(test, map[string]any{sideEffectOption: false}, map[string]string{
		mainFile: "import { lowest } from \"" + importedShop + "\";\nexport const one: number = lowest();\n",
		shopSource: "declare namespace Theme { import \"theme\"; }\n" +
			"export function lowest(): number { return 1; }\n",
	}, "src/lowest.ts")

	expectMessages(
		test, analyzeProject(test, project), "Import declarations in a namespace cannot reference a module",
	)
}

// ttsc gives the plugin --noCheck for a dependency whose sources it builds, so
// the option alone is no error of the project.
func TestNoCheckHidesNoError(test *testing.T) {
	test.Parallel()

	for name, one := range map[string]struct {
		source string
		want   []string
	}{
		"right code": {source: "export const count: number = 1;\n", want: nil},
		"wrong code": {
			source: "import { count } from \"./missing\";\nexport const text: string = 1;\n" +
				"export const total: number = count;\n",
			want: []string{
				"Cannot find module './missing'", numberAsText,
				"initial value of variable text", uncheckedInitial("total"),
			},
		},
	} {
		test.Run(name, func(test *testing.T) {
			test.Parallel()
			expectMessages(test, analyzeWithArguments(test, temporaryProject{
				files: map[string]string{mainFile: one.source}, links: nil, options: nil,
				roots: []string{mainFile}, exclude: nil,
			}, noCheckArgument), one.want...)
		})
	}
}

// An option of the project that hides an error in a declaration file.
type hidingOption struct {
	declarations string
	want         []string
	arguments    []string
}

// The error stays hidden in the declaration file of a package, and only there.
func (option hidingOption) expectHiddenInPackages(test *testing.T) {
	test.Helper()

	const ownDeclarations = "src/own.d.ts"

	installed := temporaryProject{
		files: map[string]string{
			marketFolder + manifestFile:        `{ "version": "1.0.0", "types": "index.d.ts" }`,
			marketFolder + indexOfDeclarations: option.declarations,
			mainFile:                           marketImport,
		},
		links: nil, options: nil, roots: []string{mainFile}, exclude: nil,
	}

	test.Run("installed", func(test *testing.T) {
		test.Parallel()
		expectMessages(test, analyzeWithArguments(test, installed, option.arguments...))
	})
	test.Run("installed without the option", func(test *testing.T) {
		test.Parallel()
		expectMessages(test, analyzeWithArguments(test, installed), option.want...)
	})
	test.Run("own file", func(test *testing.T) {
		test.Parallel()
		expectMessages(test, analyzeWithArguments(test, temporaryProject{
			files: map[string]string{ownDeclarations: option.declarations, mainFile: anyModule},
			links: nil, options: nil, roots: []string{ownDeclarations, mainFile}, exclude: nil,
		}, option.arguments...), option.want...)
	})
}

// The plugin asks TypeScript for errors that project options hide, so files of
// the project cannot escape them. Installed declaration files keep those
// options, so errors hidden there stay hidden.
func TestInstalledDeclarationsKeepTheOptionsOfTheProject(test *testing.T) {
	test.Parallel()

	const (
		sizeDeclaration = "export declare const size: number;\n"
		missingType     = sizeDeclaration + "export declare const other: Missing;\n"
		switchedOff     = "false"

		sideEffectArgument = "--" + sideEffectOption
	)

	missingReport := []string{"Cannot find name 'Missing'"}

	for name, option := range map[string]hidingOption{
		"noCheck":         {declarations: missingType, want: missingReport, arguments: []string{noCheckArgument}},
		"listFilesOnly":   {declarations: missingType, want: missingReport, arguments: []string{listOnlyArgument}},
		skipLibraryOption: {declarations: missingType, want: missingReport, arguments: []string{"--skipLibCheck"}},
		sideEffectOption: {
			declarations: "import \"./styles.css\";\n" + sizeDeclaration,
			want:         []string{"side-effect import of './styles.css'"},
			arguments:    []string{sideEffectArgument, switchedOff},
		},
		"noUncheckedSideEffectImports and a name TypeScript refuses": {
			declarations: "import \"@types/styles\";\n" + sizeDeclaration,
			want: []string{
				"side-effect import of '@types/styles'", "Cannot import type declaration files",
			},
			arguments: []string{sideEffectArgument, switchedOff},
		},
		"noUncheckedSideEffectImports in a module that a file describes": {
			declarations: "declare module \"styles\" { import \"theme\"; }\n" + sizeDeclaration,
			want:         []string{"side-effect import of 'theme'"},
			arguments:    []string{sideEffectArgument, switchedOff},
		},
	} {
		test.Run(name, func(test *testing.T) {
			test.Parallel()
			option.expectHiddenInPackages(test)
		})
	}
}

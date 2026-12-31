package main

import (
	"maps"
	"os"
	"path/filepath"
	"slices"
	"testing"

	shimast "github.com/microsoft/typescript-go/shim/ast"
	"github.com/samchon/ttsc/packages/ttsc/driver"
	"github.com/samchon/ttsc/packages/ttsc/driver/diagnosticcompletion"

	"github.com/EggProject/easter-proven-ts/packages/plugin/go/analyze"
	"github.com/EggProject/easter-proven-ts/packages/plugin/go/configuration"
	"github.com/EggProject/easter-proven-ts/packages/plugin/go/diagnostic"
	"github.com/EggProject/easter-proven-ts/packages/plugin/go/internal/testenvironment"
	"github.com/EggProject/easter-proven-ts/packages/plugin/go/settings"
	"github.com/EggProject/easter-proven-ts/packages/plugin/go/smt"
)

// reportedAs is a diagnostic of a code with a message.
func reportedAs(code diagnostic.Code, message string) driver.Diagnostic {
	reported := analyze.ConfigurationDiagnostic(message)
	reported.Code = int32(code)
	reported.Severity = code.Severity()

	return reported
}

// TestOnlySolverFailuresAreDropped verifies that a program without a solver
// leaves out only the obligations that the solver did not answer: the warning at
// an await stays when the awaited expression has the words of such a failure.
func TestOnlySolverFailuresAreDropped(test *testing.T) {
	test.Parallel()

	kept := withoutSolverFailures([]driver.Diagnostic{
		reportedAs(diagnostic.Unproven, "Contract not proven.\n  reason:      the solver failed: no path"),
		reportedAs(diagnostic.UnsettledPromise, "Not proven.\n  awaited:   report(\"the solver failed\")"),
	})

	codes := make([]int32, settings.EmptyLength, len(kept))
	for _, reported := range kept {
		codes = append(codes, reported.Code)
	}

	if expected := []int32{int32(diagnostic.UnsettledPromise)}; !slices.Equal(codes, expected) {
		test.Errorf("got the codes %v, want %v", codes, expected)
	}
}

// TestEnvelopeKeepsTheSeverity verifies that an error stays an error in the
// envelope of a transform: only the category error makes ttsc fail a build.
func TestEnvelopeKeepsTheSeverity(test *testing.T) {
	test.Parallel()

	written := envelopeDiagnostics([]driver.Diagnostic{
		reportedAs(diagnostic.Disproved, "Contract violated."),
		reportedAs(diagnostic.UnsettledPromise, "Not proven."),
	})

	categories := make([]string, settings.EmptyLength, len(written))
	for _, one := range written {
		categories = append(categories, one.Category)
	}

	if expected := []string{"error", "warning"}; !slices.Equal(categories, expected) {
		test.Errorf("got the categories %v, want %v", categories, expected)
	}
}

// The files of the project in these tests: checked gets a runtime check, plain has
// no function, and foreign belongs to a package.
const (
	checkedFile = "checked.ts"
	plainFile   = "plain.ts"
	foreignFile = "node_modules/market/index.d.ts"
)

// writeFiles writes files, by their paths below a directory.
func writeFiles(test *testing.T, directory string, texts map[string]string) {
	test.Helper()

	for name, text := range texts {
		file := filepath.Join(directory, filepath.FromSlash(name))

		folderError := os.MkdirAll(filepath.Dir(file), settings.PrivateDirectoryMode)
		if folderError != nil {
			test.Fatal(folderError)
		}

		writeError := os.WriteFile(file, []byte(text), settings.PrivateFileMode)
		if writeError != nil {
			test.Fatal(writeError)
		}
	}
}

// writtenProject writes the project and returns the flags of its build.
func writtenProject(test *testing.T) flags {
	test.Helper()

	// The temporary directory of macOS is a symbolic link; TypeScript names the
	// files by their real paths.
	directory, resolveError := filepath.EvalSymlinks(test.TempDir())
	if resolveError != nil {
		test.Fatal(resolveError)
	}

	writeFiles(test, directory, map[string]string{
		settings.ConfigurationFile: `{ "compilerOptions": { "strict": true, "skipLibCheck": true, "target": "ES2022",` +
			` "lib": ["ES2022"], "module": "preserve", "types": [] }, "files": ["checked.ts", "plain.ts"] }`,
		checkedFile: "export function add(first: number, second: number): number { return first + second; }\n",
		plainFile:   "import type { Price } from \"market\";\nexport const price: Price = 1;\n",
		foreignFile: "export type Price = number;\n",
	})

	return flags{
		workingDirectory: directory, configurationPath: filepath.Join(directory, settings.ConfigurationFile),
		pluginsJSON: "", outputDirectory: filepath.Join(directory, "output"), emit: true,
	}
}

// filesOf returns the files of a program by their names.
func filesOf(program *driver.Program) map[string]*shimast.SourceFile {
	files := map[string]*shimast.SourceFile{}
	for _, file := range program.TSProgram.SourceFiles() {
		files[string(file.FileName())] = file
	}

	return files
}

// TestTheBuildParsesOnlyTheRewrittenFiles verifies that the program that JavaScript
// is written from has the files of the analysed one, except those with runtime
// checks, and that the analysis leaves no change in a file of a package.
func TestTheBuildParsesOnlyTheRewrittenFiles(test *testing.T) {
	test.Parallel()

	commandFlags := writtenProject(test)

	files := newReadOnceFiles()

	var loadOptions driver.LoadProgramOptions

	loadOptions.FS = files

	program, found := loadProgram(commandFlags, &loadOptions, diagnosticcompletion.Request{})
	if !found {
		test.Fatal("the program does not load")
	}
	defer closeProgram(program)

	solver := &smt.Solver{Path: testenvironment.Z3(test), Rlimit: settings.ResourceLimit}
	analyzer := analyze.New(program, commandFlags.workingDirectory, configuration.Defaults(), solver)
	analyzer.TypeScriptDiagnostics()

	rewritten, found := loadRewritten(commandFlags, program, files, analyzer.Run())
	if !found {
		test.Fatal("the rewritten program does not load")
	}
	defer closeProgram(rewritten)

	foreign := filepath.ToSlash(filepath.Join(commandFlags.workingDirectory, foreignFile))
	checked := filepath.ToSlash(filepath.Join(commandFlags.workingDirectory, checkedFile))
	analysed, emitted := filesOf(program), filesOf(rewritten)

	if file := analysed[foreign]; file == nil || file.CheckJsDirective != nil {
		test.Error("want the file of the package in the program, without a directive")
	}

	for name, file := range analysed {
		if isShared := emitted[name] == file; isShared == (name == checked) {
			test.Errorf("%s: the build has the analysed file: %t", name, isShared)
		}
	}
}

// exitCodeMessage is the message for a command that ends with another exit code.
const exitCodeMessage = "%s: want exit code %d, got %d"

// exitCodeOf runs a command on a project with one file, which gives an error only to a
// declaration file, and returns its exit code.
func exitCodeOf(test *testing.T, command, compilerOptions string) int {
	test.Helper()

	return exitCodeOfFile(test, command, compilerOptions,
		"export const Counter = class { private count = 0; };\n")
}

// linkPackages gives a project the packages of the repository.
func linkPackages(test *testing.T, project string) {
	test.Helper()

	linkError := os.Symlink(
		filepath.Join(testenvironment.RepositoryRoot(), "node_modules"), filepath.Join(project, "node_modules"),
	)
	if linkError != nil {
		test.Fatal(linkError)
	}
}

// exitCodeOfFile runs a command on a project with one file and returns its exit code.
func exitCodeOfFile(test *testing.T, command, compilerOptions, text string) int {
	test.Helper()
	testenvironment.Z3(test)

	directory := test.TempDir()

	for name, text := range map[string]string{
		settings.ConfigurationFile: `{ "compilerOptions": { "strict": true, ` + compilerOptions +
			` }, "files": ["main.ts"] }`,
		"main.ts": text,
	} {
		writeError := os.WriteFile(filepath.Join(directory, name), []byte(text), settings.PrivateFileMode)
		if writeError != nil {
			test.Fatal(writeError)
		}
	}

	linkPackages(test, directory)

	return run([]string{command, "--cwd=" + directory})
}

// TestTheBundlerCommandWritesNoDeclarationFile verifies that transform does not
// refuse a program for an error of a declaration file, which no bundler writes.
// With "noEmit" TypeScript itself reports the error in every command.
func TestTheBundlerCommandWritesNoDeclarationFile(test *testing.T) {
	test.Parallel()

	for options, want := range map[string]int{
		`"declaration": false`:                exitSuccess,
		`"declaration": true`:                 exitSuccess,
		`"declaration": true, "noEmit": true`: exitErrors,
	} {
		if code := exitCodeOf(test, transformCommand, options); code != want {
			test.Errorf(exitCodeMessage, options, want, code)
		}
	}
}

// TestTheChecksBuildWithTheLibraryOfTheProject verifies that a runtime check uses nothing that
// the declarations of an older library do not have: with "noEmitOnError" TypeScript checks the
// types of what the plugin writes, too.
func TestTheChecksBuildWithTheLibraryOfTheProject(test *testing.T) {
	test.Parallel()

	const text = "import type { PositiveOrZeroNumber } from \"@easter-proven-ts/types\";\n" +
		"export class Money { get cents(): PositiveOrZeroNumber { return 1; } }\n" +
		"export function read(money: Money): PositiveOrZeroNumber { return money.cents; }\n"

	for _, target := range []string{"ES2015", "ES2021", "ES2022"} {
		options := `"noEmitOnError": true, "outDir": "dist", "rootDir": ".", "module": "esnext", ` +
			`"target": "` + target + `"`
		if code := exitCodeOfFile(test, buildCommand, options, text); code != exitSuccess {
			test.Errorf(exitCodeMessage, target, exitSuccess, code)
		}
	}
}

// TestAnErrorInTheConfigurationEndsTheRun verifies that every command reports a
// configuration without a program, and does not use the missing program.
func TestAnErrorInTheConfigurationEndsTheRun(test *testing.T) {
	test.Parallel()

	for _, command := range []string{checkCommand, buildCommand, transformCommand} {
		if code := exitCodeOf(test, command, `"target": "ES1492"`); code != exitErrors {
			test.Errorf(exitCodeMessage, command, exitErrors, code)
		}
	}
}

// TestAGeneratedConfigurationStandsForThatOfTheProject verifies that the plugin finds z3 and the
// packages of the types in the project when it gets a tsconfig.json from another folder, as the
// adapter for Vite writes one for "resolve.alias", and that a wrong program is still an error.
// ttsc names the project in environment variables, so the test does not run in parallel.
func TestAGeneratedConfigurationStandsForThatOfTheProject(test *testing.T) {
	testenvironment.Z3(test)

	project, generated := test.TempDir(), test.TempDir()
	authored := filepath.Join(project, settings.ConfigurationFile)

	writeFiles(test, project, map[string]string{
		settings.ConfigurationFile: `{ "compilerOptions": { "strict": true, "types": ["node"] },` +
			` "files": ["main.ts"] }`,
	})
	writeFiles(test, generated, map[string]string{
		settings.ConfigurationFile: `{ "extends": "` + filepath.ToSlash(authored) + `" }`,
	})
	linkPackages(test, project)
	test.Setenv(driver.PluginConfigDirEnv, project)
	test.Setenv(driver.SemanticConfigPathEnv, authored)

	for text, want := range map[string]int{
		"export function add(first: number, second: number): number { return first + second; }\n": exitSuccess,
		"export function first(texts: readonly string[]): string { return texts[0]!; }\n":         exitErrors,
	} {
		writeFiles(test, project, map[string]string{"main.ts": text})

		code := run([]string{
			transformCommand, "--cwd=" + project, "--tsconfig=" + filepath.Join(generated, settings.ConfigurationFile),
		})
		if code != want {
			test.Errorf(exitCodeMessage, text, want, code)
		}
	}
}

// buildResult is the exit code of a build and the files that it wrote.
type buildResult struct {
	written map[string]string
	code    int
}

// builtAfterAChange analyses the project, writes other files into it, and builds it from
// the files that the function chooses.
func builtAfterAChange(
	test *testing.T, changed map[string]string, choose func(analysed *readOnceFiles) *readOnceFiles,
) buildResult {
	test.Helper()

	commandFlags := writtenProject(test)
	files := newReadOnceFiles()

	var loadOptions driver.LoadProgramOptions

	loadOptions.FS = files

	program, found := loadProgram(commandFlags, &loadOptions, diagnosticcompletion.Request{})
	if !found {
		test.Fatal("the project does not load")
	}
	defer closeProgram(program)

	solver := &smt.Solver{Path: testenvironment.Z3(test), Rlimit: settings.ResourceLimit}
	result := analyze.New(program, commandFlags.workingDirectory, configuration.Defaults(), solver).Run()

	writeFiles(test, commandFlags.workingDirectory, changed)

	code := emit(commandFlags, program, choose(files), result)
	written := map[string]string{}

	paths, globError := filepath.Glob(filepath.Join(commandFlags.outputDirectory, "*"))
	if globError != nil {
		test.Fatal(globError)
	}

	for _, name := range paths {
		text, readError := os.ReadFile(filepath.Clean(name))
		if readError != nil {
			test.Fatal(readError)
		}

		written[filepath.Base(name)] = string(text)
	}

	return buildResult{written: written, code: code}
}

// TestTheBuildWritesOnlyWhatWasAnalysed verifies that a source, a new file and a
// configuration that somebody writes after the analysis do not reach the JavaScript: no
// proof covers them.
func TestTheBuildWritesOnlyWhatWasAnalysed(test *testing.T) {
	test.Parallel()

	const unproven = "export function unproven(first: number): number { return first; }\n"

	theAnalysed := func(analysed *readOnceFiles) *readOnceFiles { return analysed }

	want := builtAfterAChange(test, map[string]string{}, theAnalysed)
	if len(want.written) == settings.EmptyLength {
		test.Fatal("want JavaScript")
	}

	for name, changed := range map[string]map[string]string{
		"a source":        {plainFile: unproven},
		"a new file":      {settings.ConfigurationFile: `{ "files": ["checked.ts", "new.ts"] }`, "new.ts": unproven},
		"a configuration": {settings.ConfigurationFile: `{ "compilerOptions": { "target": "ES1492" } }`},
	} {
		got := builtAfterAChange(test, changed, theAnalysed)
		if got.code != exitSuccess || !maps.Equal(got.written, want.written) {
			test.Errorf("%s: got %v, want %v", name, got, want)
		}
	}
}

// TestAnErrorOfTheSecondLoadEndsTheBuild verifies that the build does not use the
// program that is missing when only its second load finds an error in the configuration.
func TestAnErrorOfTheSecondLoadEndsTheBuild(test *testing.T) {
	test.Parallel()

	got := builtAfterAChange(
		test, map[string]string{settings.ConfigurationFile: `{ "compilerOptions": { "target": "ES1492" } }`},
		func(*readOnceFiles) *readOnceFiles { return newReadOnceFiles() },
	)
	if got.code != exitErrors || len(got.written) != settings.EmptyLength {
		test.Errorf("want exit code %d and no JavaScript, got %v", exitErrors, got)
	}
}

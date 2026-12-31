package main

import (
	"os"
	"path/filepath"
	"testing"

	shimast "github.com/microsoft/typescript-go/shim/ast"
	"github.com/samchon/ttsc/packages/ttsc/driver"
	"github.com/samchon/ttsc/packages/ttsc/driver/diagnosticcompletion"

	"github.com/EggProject/easter-proven-ts/packages/plugin/go/analyze"
	"github.com/EggProject/easter-proven-ts/packages/plugin/go/configuration"
	"github.com/EggProject/easter-proven-ts/packages/plugin/go/internal/testenvironment"
	"github.com/EggProject/easter-proven-ts/packages/plugin/go/settings"
	"github.com/EggProject/easter-proven-ts/packages/plugin/go/smt"
)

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

	var loadOptions driver.LoadProgramOptions

	program, found := loadProgram(commandFlags, &loadOptions, diagnosticcompletion.Request{})
	if !found {
		test.Fatal("the program does not load")
	}
	defer closeProgram(program)

	solver := &smt.Solver{Path: testenvironment.Z3(test), Rlimit: settings.ResourceLimit}
	analyzer := analyze.New(program, commandFlags.workingDirectory, configuration.Defaults(), solver)
	analyzer.TypeScriptDiagnostics()

	rewritten, found := loadRewritten(commandFlags, program, analyzer.Run())
	if !found {
		test.Fatal("the rewritten program does not load")
	}
	defer closeProgram(rewritten)

	foreign := filepath.ToSlash(filepath.Join(commandFlags.workingDirectory, foreignFile))
	checked := filepath.ToSlash(filepath.Join(commandFlags.workingDirectory, checkedFile))
	analysed, files := filesOf(program), filesOf(rewritten)

	if file := analysed[foreign]; file == nil || file.CheckJsDirective != nil {
		test.Error("want the file of the package in the program, without a directive")
	}

	for name, file := range analysed {
		if isShared := files[name] == file; isShared == (name == checked) {
			test.Errorf("%s: the build has the analysed file: %t", name, isShared)
		}
	}
}

// wantedExitCode is the message for a command that ends with another exit code.
const wantedExitCode = "%s: want exit code %d, got %d"

// exitCodeOf runs a command on a project with one file, which gives an error only to a
// declaration file, and returns its exit code.
func exitCodeOf(test *testing.T, command, compilerOptions string) int {
	test.Helper()

	return exitCodeOfFile(test, command, compilerOptions,
		"export const Counter = class { private count = 0; };\n")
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

	linkError := os.Symlink(
		filepath.Join(testenvironment.RepositoryRoot(), "node_modules"), filepath.Join(directory, "node_modules"),
	)
	if linkError != nil {
		test.Fatal(linkError)
	}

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
			test.Errorf(wantedExitCode, options, want, code)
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
			test.Errorf(wantedExitCode, target, exitSuccess, code)
		}
	}
}

// TestAnErrorInTheConfigurationEndsTheRun verifies that every command reports a
// configuration without a program, and does not use the missing program.
func TestAnErrorInTheConfigurationEndsTheRun(test *testing.T) {
	test.Parallel()

	for _, command := range []string{checkCommand, buildCommand, transformCommand} {
		if code := exitCodeOf(test, command, `"target": "ES1492"`); code != exitErrors {
			test.Errorf(wantedExitCode, command, exitErrors, code)
		}
	}
}

// TestAConfigurationThatBreaksDuringTheBuildEndsIt verifies that the build reports a
// configuration that somebody broke after the analysis: the program that JavaScript is
// written from reads it again.
func TestAConfigurationThatBreaksDuringTheBuildEndsIt(test *testing.T) {
	test.Parallel()

	commandFlags := writtenProject(test)

	var loadOptions driver.LoadProgramOptions

	program, found := loadProgram(commandFlags, &loadOptions, diagnosticcompletion.Request{})
	if !found {
		test.Fatal("the project does not load")
	}
	defer closeProgram(program)

	solver := &smt.Solver{Path: testenvironment.Z3(test), Rlimit: settings.ResourceLimit}
	result := analyze.New(program, commandFlags.workingDirectory, configuration.Defaults(), solver).Run()

	writeFiles(test, commandFlags.workingDirectory, map[string]string{
		settings.ConfigurationFile: `{ "compilerOptions": { "target": "ES1492" }, "files": ["checked.ts"] }`,
	})

	if code := emit(commandFlags, program, result); code != exitErrors {
		test.Errorf(wantedExitCode, buildCommand, exitErrors, code)
	}
}

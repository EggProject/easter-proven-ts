package main

import (
	"os"
	"path/filepath"
	"slices"
	"testing"

	shimast "github.com/microsoft/typescript-go/shim/ast"
	"github.com/samchon/ttsc/packages/ttsc/driver"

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

	var loadOptions driver.LoadProgramOptions

	loaded, found := loadProgram(commandFlags, &loadOptions)
	if !found {
		test.Fatal("the program does not load")
	}
	defer loaded.close()

	solver := &smt.Solver{Path: testenvironment.Z3(test), Rlimit: settings.ResourceLimit}
	analyzer := analyze.New(loaded.program, commandFlags.workingDirectory, configuration.Defaults(), solver)
	analyzer.TypeScriptDiagnostics()

	rewritten, found := loadRewritten(commandFlags, loaded.program, analyzer.Run())
	if !found {
		test.Fatal("the rewritten program does not load")
	}
	defer rewritten.close()

	foreign := filepath.ToSlash(filepath.Join(commandFlags.workingDirectory, foreignFile))
	checked := filepath.ToSlash(filepath.Join(commandFlags.workingDirectory, checkedFile))
	analysed, files := filesOf(loaded.program), filesOf(rewritten.program)

	if file := analysed[foreign]; file == nil || file.CheckJsDirective != nil {
		test.Error("want the file of the package in the program, without a directive")
	}

	for name, file := range analysed {
		if isShared := files[name] == file; isShared == (name == checked) {
			test.Errorf("%s: the build has the analysed file: %t", name, isShared)
		}
	}
}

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
			test.Errorf("%s: want exit code %d, got %d", options, want, code)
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
			test.Errorf("%s: want exit code %d, got %d", target, exitSuccess, code)
		}
	}
}

// TestAnErrorInTheConfigurationEndsTheRun verifies that a configuration without a
// program is reported, and that closing the missing program does not panic.
func TestAnErrorInTheConfigurationEndsTheRun(test *testing.T) {
	test.Parallel()

	if code := exitCodeOf(test, checkCommand, `"listFilesOnly": true`); code != exitErrors {
		test.Errorf("want exit code %d, got %d", exitErrors, code)
	}
}

package main

import (
	"os"
	"path/filepath"
	"testing"

	shimast "github.com/microsoft/typescript-go/shim/ast"
	"github.com/samchon/ttsc/packages/ttsc/driver"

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

// writtenProject writes the project and returns the flags of its build.
func writtenProject(test *testing.T) flags {
	test.Helper()

	const (
		folderMode = 0o700
		fileMode   = 0o600
	)

	// The temporary directory of macOS is a symbolic link; TypeScript names the
	// files by their real paths.
	directory, resolveError := filepath.EvalSymlinks(test.TempDir())
	if resolveError != nil {
		test.Fatal(resolveError)
	}

	for name, text := range map[string]string{
		"tsconfig.json": `{ "compilerOptions": { "strict": true, "skipLibCheck": true, "target": "ES2022",` +
			` "lib": ["ES2022"], "module": "preserve", "types": [] }, "files": ["checked.ts", "plain.ts"] }`,
		checkedFile: "export function add(first: number, second: number): number { return first + second; }\n",
		plainFile:   "import type { Price } from \"market\";\nexport const price: Price = 1;\n",
		foreignFile: "export type Price = number;\n",
	} {
		file := filepath.Join(directory, filepath.FromSlash(name))

		folderError := os.MkdirAll(filepath.Dir(file), folderMode)
		if folderError != nil {
			test.Fatal(folderError)
		}

		writeError := os.WriteFile(file, []byte(text), fileMode)
		if writeError != nil {
			test.Fatal(writeError)
		}
	}

	return flags{
		workingDirectory: directory, configurationPath: filepath.Join(directory, "tsconfig.json"),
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

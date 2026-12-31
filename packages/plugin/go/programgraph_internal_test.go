package main

import (
	"os"
	"path"
	"path/filepath"
	"slices"
	"testing"

	shimtspath "github.com/microsoft/typescript-go/shim/tspath"
	"github.com/samchon/ttsc/packages/ttsc/driver"

	"github.com/EggProject/easter-proven-ts/packages/plugin/go/settings"
)

// The files of the project in these tests, and its folder. Only the first one is in "include"; the
// analysis asks for the last three.
const (
	includedFile = "source/included.ts"
	importedFile = "shared/imported.ts"
	readFile     = "shared/read.json"
	absentFile   = "shared/absent.json"
	listedFolder = "source"
)

// graphOfAnalysis loads a project, lets an analysis ask its questions, and returns the
// graph of the program.
func graphOfAnalysis(
	test *testing.T, ask func(folder string, program *driver.Program),
) *driver.TransformGraph {
	test.Helper()

	// The temporary directory of macOS is a symbolic link; TypeScript names the
	// files by their real paths.
	folder, resolveError := filepath.EvalSymlinks(test.TempDir())
	if resolveError != nil {
		test.Fatal(resolveError)
	}

	writeFiles(test, folder, map[string]string{
		settings.ConfigurationFile: `{ "compilerOptions": { "module": "preserve", "types": [] },` +
			` "include": ["source"] }`,
		includedFile: "export { price } from \"../shared/imported\";\n",
		importedFile: "export const price = 1;\n",
		readFile:     "{}\n",
	})

	commandFlags, flagsError := parseFlags([]string{"--cwd=" + folder})
	if flagsError != nil {
		test.Fatal(flagsError)
	}

	var loadOptions driver.LoadProgramOptions

	folders := newListedFolders()
	loadOptions.FS = folders

	loaded, found := loadProgram(commandFlags, &loadOptions)
	if !found {
		test.Fatal("the program does not load")
	}
	defer loaded.close()

	folders.isAnalysis.Store(true)
	ask(filepath.ToSlash(folder), loaded.program)

	return programGraph(loaded.program, commandFlags, folders)
}

// TestAFileOutsideOfIncludeIsInTheGraph holds that a bundler learns of an imported file
// that "include" does not name, with the digest of the text that TypeScript read. ttsc
// stops the build without that proof.
func TestAFileOutsideOfIncludeIsInTheGraph(test *testing.T) {
	test.Parallel()

	graph := graphOfAnalysis(test, func(string, *driver.Program) {})

	if targets := graph.Edges[includedFile]; !slices.Equal(targets, []string{importedFile}) {
		test.Errorf("the included file imports %v", targets)
	}

	if graph.InputHashes[importedFile] == nil || graph.InputRealpaths[importedFile] == nil {
		test.Error("the imported file has no proof")
	}

	if len(graph.InputProofFailures) != settings.EmptyLength {
		test.Errorf("ttsc refuses the graph: %v", graph.InputProofFailures)
	}
}

// TestWhatTheAnalysisAsksIsInTheGraph holds that a bundler runs the plugin again when the
// answer to a question of the analysis changes: a text it read, a file it did not find,
// and the files of a folder that TypeScript has listed before.
func TestWhatTheAnalysisAsksIsInTheGraph(test *testing.T) {
	test.Parallel()

	graph := graphOfAnalysis(test, func(folder string, program *driver.Program) {
		files := program.TSProgram.Host().FS()
		files.ReadFile(shimtspath.RootedFilePath(path.Join(folder, readFile)))
		files.FileExists(shimtspath.RootedFilePath(path.Join(folder, absentFile)))
		files.GetAccessibleEntries(shimtspath.RootedDirectoryPath(path.Join(folder, listedFolder)))
	})

	for name, isAnswered := range map[string]func(answers driver.TransformInputObservation) bool{
		readFile: func(answers driver.TransformInputObservation) bool {
			return answers.ReadFile != nil && answers.ReadFile.OK && answers.ReadFile.Hash != ""
		},
		absentFile: func(answers driver.TransformInputObservation) bool {
			return answers.FileExists != nil && !*answers.FileExists
		},
		listedFolder: func(answers driver.TransformInputObservation) bool {
			return answers.AccessibleEntries != nil &&
				slices.Equal(answers.AccessibleEntries.Files, []string{path.Base(includedFile)})
		},
	} {
		if !isAnswered(graph.InputObservations[name]) || !slices.Contains(graph.ResolutionInputs, name) {
			test.Errorf("%s: the graph has %v", name, graph.InputObservations[name])
		}
	}
}

// TestAFolderThatOnlyTypeScriptListedIsNotInTheGraph holds that a file which a bundler
// writes beside the source during the build does not make the result useless.
func TestAFolderThatOnlyTypeScriptListedIsNotInTheGraph(test *testing.T) {
	test.Parallel()

	graph := graphOfAnalysis(test, func(string, *driver.Program) {})

	for name, observation := range graph.InputObservations {
		if observation.AccessibleEntries != nil {
			test.Errorf("%s: the graph has the files of the folder", name)
		}
	}
}

// TestAnInputWithTwoAnswersIsRefused holds that a result made from two states of a file is
// not kept: ttsc runs the plugin again when the graph names a failure.
func TestAnInputWithTwoAnswersIsRefused(test *testing.T) {
	test.Parallel()

	graph := graphOfAnalysis(test, func(folder string, program *driver.Program) {
		name := shimtspath.RootedFilePath(path.Join(folder, readFile))
		program.TSProgram.Host().FS().ReadFile(name)

		writeError := os.WriteFile(string(name), []byte("[]\n"), settings.PrivateFileMode)
		if writeError != nil {
			test.Fatal(writeError)
		}

		program.TSProgram.Host().FS().ReadFile(name)
	})

	if graph.InputProofFailures[settings.ConfigurationFile] != changedInput {
		test.Errorf("got %v", graph.InputProofFailures)
	}
}

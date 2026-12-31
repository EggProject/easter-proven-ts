package main

import (
	"os"
	"path"
	"path/filepath"
	"slices"
	"testing"

	shimtspath "github.com/microsoft/typescript-go/shim/tspath"
	"github.com/samchon/ttsc/packages/ttsc/driver"
	"github.com/samchon/ttsc/packages/ttsc/driver/diagnosticcompletion"

	"github.com/EggProject/easter-proven-ts/packages/plugin/go/internal/testenvironment"
	"github.com/EggProject/easter-proven-ts/packages/plugin/go/settings"
)

// The files of the project in these tests, and its folder. Only the first one is in "include"; the
// analysis asks for the last three. A bundler with options of its own gives the plugin the generated
// configuration in the place of the one of the project.
const (
	generatedConfiguration = "generated/tsconfig.json"
	mappedConfiguration    = "mapped/tsconfig.json"
	includedFile           = "source/included.ts"
	importedFile           = "shared/imported.ts"
	readFile               = "shared/read.json"
	absentFile             = "shared/absent.json"
	listedFolder           = "source"
	// importedFolder is an input of the included file already, as the place of its import.
	importedFolder = "shared"
)

// graphOfAnalysis loads a project, lets an analysis ask its questions, and returns the
// graph of the program.
func graphOfAnalysis(
	test *testing.T, ask func(folder string, program *driver.Program),
) *driver.TransformGraph {
	test.Helper()

	return graphWithConfiguration(test, settings.ConfigurationFile, ask)
}

// graphWithConfiguration is graphOfAnalysis with the configuration that the bundler names.
func graphWithConfiguration(
	test *testing.T, configuration string, ask func(folder string, program *driver.Program),
) *driver.TransformGraph {
	test.Helper()

	// The temporary directory of macOS is a symbolic link; TypeScript names the
	// files by their real paths.
	folder, resolveError := filepath.EvalSymlinks(test.TempDir())
	if resolveError != nil {
		test.Fatal(resolveError)
	}

	mapper := testenvironment.ContentMapper(test)
	writeFiles(test, folder, map[string]string{
		settings.ConfigurationFile: `{ "compilerOptions": { "module": "preserve", "types": [] },` +
			` "include": ["source"] }`,
		generatedConfiguration: `{ "extends": "../tsconfig.json", "include": ["../source"] }`,
		mappedConfiguration: `{ "extends": "../tsconfig.json", "include": ["../source"],` +
			` "contentMappers": [{ "package": "./mapper" }] }`,
		"mapped/mapper/package.json": mapper[settings.PackageFile],
		"mapped/mapper/mapper.js":    mapper["mapper.js"],
		includedFile:                 "export { price } from \"../shared/imported\";\n",
		importedFile:                 "export const price = 1;\n",
		readFile:                     "{}\n",
	})

	commandFlags, flagsError := parseFlags([]string{"--cwd=" + folder, "--tsconfig=" + configuration})
	if flagsError != nil {
		test.Fatal(flagsError)
	}

	var loadOptions driver.LoadProgramOptions

	if configuration == mappedConfiguration {
		loadOptions.TsgoArgs = []string{"--runExternalCode"}
	}

	program, found := loadProgram(commandFlags, &loadOptions, diagnosticcompletion.Request{})
	if !found {
		test.Fatal("the program does not load")
	}
	defer closeProgram(program)

	questions := noteQuestions(program)
	ask(filepath.ToSlash(folder), program)

	return programGraph(program, commandFlags, questions)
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

	expectAnswers(test)
}

// TestWhatTheAnalysisAsksIsInTheGraphOfABuild holds the same with the document in which ttsc
// keeps what one build has read. A bundler always has one, and the second list of a folder
// comes from it. The document is an environment variable, so the test does not run in parallel.
func TestWhatTheAnalysisAsksIsInTheGraphOfABuild(test *testing.T) {
	document := filepath.Join(test.TempDir(), "snapshot.json")

	writeError := os.WriteFile(document, []byte(`{ "version": 1, "id": "one", "reads": {}, "files": {},`+
		` "directories": {}, "entries": {}, "realpaths": {}, "stats": {} }`), settings.PrivateFileMode)
	if writeError != nil {
		test.Fatal(writeError)
	}

	test.Setenv(settings.CompilationSnapshot, document)
	expectAnswers(test)
}

// expectAnswers asks for a text, for a file that is not there and for the files of a folder,
// and checks that the graph has the three answers.
func expectAnswers(test *testing.T) {
	test.Helper()

	graph := graphOfAnalysis(test, func(folder string, program *driver.Program) {
		files := program.FS
		files.ReadFile(shimtspath.RootedFilePath(path.Join(folder, readFile)))
		files.FileExists(shimtspath.RootedFilePath(path.Join(folder, absentFile)))
		files.GetAccessibleEntries(shimtspath.RootedDirectoryPath(path.Join(folder, listedFolder)))
		files.GetAccessibleEntries(shimtspath.RootedDirectoryPath(path.Join(folder, importedFolder)))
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
		importedFolder: func(answers driver.TransformInputObservation) bool {
			return answers.AccessibleEntries != nil && slices.Equal(
				answers.AccessibleEntries.Files, []string{path.Base(importedFile), path.Base(readFile)},
			)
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

// askTwice reads a file, and again after it has another text.
func askTwice(test *testing.T) func(folder string, program *driver.Program) {
	test.Helper()

	return func(folder string, program *driver.Program) {
		name := shimtspath.RootedFilePath(path.Join(folder, readFile))
		program.FS.ReadFile(name)

		writeError := os.WriteFile(string(name), []byte("[]\n"), settings.PrivateFileMode)
		if writeError != nil {
			test.Fatal(writeError)
		}

		program.FS.ReadFile(name)
	}
}

// TestAnInputWithTwoAnswersIsRefused holds that a result made from two states of a file is
// not kept: ttsc runs the plugin again when the graph names a failure.
func TestAnInputWithTwoAnswersIsRefused(test *testing.T) {
	test.Parallel()

	graph := graphOfAnalysis(test, askTwice(test))

	if graph.InputProofFailures[settings.ConfigurationFile] != changedInput {
		test.Errorf("got %v", graph.InputProofFailures)
	}
}

// TestARefusalNamesTheConfigurationOfTheProject holds that ttsc also sees the failure when a
// bundler has options of its own: it does not look at the configuration that it generated.
func TestARefusalNamesTheConfigurationOfTheProject(test *testing.T) {
	test.Parallel()

	graph := graphWithConfiguration(test, generatedConfiguration, askTwice(test))

	if graph.InputProofFailures[settings.ConfigurationFile] != changedInput {
		test.Errorf("got %v", graph.InputProofFailures)
	}
}

// TestAContentMapperHidesNoChangedInput holds the same for a project with content mappers.
// ttsc calls the answers of such a project incomplete in every run, so a graph without a
// changed input has to stay usable.
func TestAContentMapperHidesNoChangedInput(test *testing.T) {
	test.Parallel()

	changed := graphWithConfiguration(test, mappedConfiguration, askTwice(test))
	if len(changed.ContentMapperInputs) == settings.EmptyLength ||
		changed.InputProofFailures[settings.ConfigurationFile] != changedInput {
		test.Errorf("got %v with the content mappers %v", changed.InputProofFailures, changed.ContentMapperInputs)
	}

	unchanged := graphWithConfiguration(test, mappedConfiguration, func(folder string, program *driver.Program) {
		program.FS.ReadFile(shimtspath.RootedFilePath(path.Join(folder, readFile)))
		program.FS.FileExists(shimtspath.RootedFilePath(path.Join(folder, absentFile)))
		program.FS.DirectoryExists(shimtspath.RootedDirectoryPath(path.Join(folder, listedFolder)))
		program.FS.Realpath(shimtspath.RootedPath(path.Join(folder, includedFile)))
	})
	if len(unchanged.InputProofFailures) != settings.EmptyLength {
		test.Errorf("ttsc refuses the graph: %v", unchanged.InputProofFailures)
	}
}

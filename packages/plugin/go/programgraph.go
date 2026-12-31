package main

import (
	"path/filepath"
	"slices"
	"sync"

	shimtspath "github.com/microsoft/typescript-go/shim/tspath"
	shimvfs "github.com/microsoft/typescript-go/shim/vfs"
	"github.com/samchon/ttsc/packages/ttsc/driver"

	"github.com/EggProject/easter-proven-ts/packages/plugin/go/settings"
)

// askedQuestions is the file system of a loaded program, and all that the analysis asks goes
// through it. It notes the paths. ttsc notes everything that is asked of a file system, but
// not whether TypeScript or the analysis asked, and it leaves out a path with two answers.
type askedQuestions struct {
	shimvfs.FS

	names sync.Map
	// While a program loads, TypeScript lists every folder of the project to find its files,
	// and a bundler writes its own files into them during a build.
	listed sync.Map
}

// noteQuestions puts askedQuestions into the program, before the file systems of ttsc. One
// of them gives a second answer from what it has read before, so a file system below it
// would not learn of the question.
func noteQuestions(program *driver.Program) *askedQuestions {
	questions := &askedQuestions{FS: program.FS, names: sync.Map{}, listed: sync.Map{}}
	program.FS = questions

	return questions
}

// ReadFile returns the text of a file.
func (questions *askedQuestions) ReadFile(name shimtspath.RootedFilePath) (string, bool) {
	questions.note(string(name))

	return questions.FS.ReadFile(name)
}

// FileExists reports whether there is a file.
func (questions *askedQuestions) FileExists(name shimtspath.RootedFilePath) bool {
	questions.note(string(name))

	return questions.FS.FileExists(name)
}

// DirectoryExists reports whether there is a folder.
func (questions *askedQuestions) DirectoryExists(name shimtspath.RootedDirectoryPath) bool {
	questions.note(string(name))

	return questions.FS.DirectoryExists(name)
}

// Realpath returns a path without links.
func (questions *askedQuestions) Realpath(name shimtspath.RootedPath) shimtspath.RootedPath {
	questions.note(string(name))

	return questions.FS.Realpath(name)
}

// GetAccessibleEntries lists a folder.
func (questions *askedQuestions) GetAccessibleEntries(name shimtspath.RootedDirectoryPath) shimvfs.Entries {
	questions.note(string(name))
	questions.listed.Store(filepath.Clean(filepath.FromSlash(string(name))), true)

	return questions.FS.GetAccessibleEntries(name)
}

// note keeps a path that the analysis asks for. The library that is part of the compiler has
// no path on the computer.
func (questions *askedQuestions) note(name string) {
	if native := filepath.FromSlash(name); filepath.IsAbs(native) {
		questions.names.Store(filepath.Clean(native), true)
	}
}

// changedInput is the word of ttsc for an input that gave two answers in one run. A bundler
// then runs the plugin again.
const changedInput = "predicate-conflict"

// programGraph returns the files that the result rests on, for a bundler that keeps it: the
// graph of ttsc, with every file of the program, and what the analysis asked for besides.
// That holds for every file, because the plugin proves the program as a whole.
func programGraph(program *driver.Program, commandFlags flags, questions *askedQuestions) *driver.TransformGraph {
	observations, isComplete := program.CompilerObservations()
	// The graph of ttsc lists folders through the program too.
	asked := questions.withoutLoading(observations)

	graph := driver.NewTransformGraph(program, commandFlags.workingDirectory)
	addInputs(graph, asked, commandFlags.workingDirectory)

	// ttsc calls the answers of a project with content mappers incomplete in every run, so there
	// only a question of the analysis without an answer shows that something changed.
	hasChanged := !isComplete && len(graph.ContentMapperInputs) == settings.EmptyLength ||
		questions.hasUnanswered(observations)
	if hasChanged && len(graph.InputProofFailures) == settings.EmptyLength {
		graph.InputProofFailures = map[string]string{}
		// ttsc does not say which input it was. Of these files, a bundler does not look at one
		// that it generated itself.
		for _, configuration := range graph.Configs {
			graph.InputProofFailures[configuration] = changedInput
		}
	}

	return graph
}

// addInputs adds the answers of the file system to the graph, by the paths that were asked for.
func addInputs(
	graph *driver.TransformGraph, asked map[string]driver.TransformInputObservation, workingDirectory string,
) {
	if graph.InputObservations == nil {
		graph.InputObservations = map[string]driver.TransformInputObservation{}
	}

	for name, observation := range asked {
		key := driver.TransformOutputKey(workingDirectory, name)

		_, isKnown := graph.InputObservations[key]
		if !isKnown {
			graph.InputObservations[key] = observation
		}

		// A bundler takes no notice of the list of a folder that is only the place of an import.
		if !isKnown || observation.AccessibleEntries != nil {
			graph.ResolutionInputs = append(graph.ResolutionInputs, key)
		}
	}

	slices.Sort(graph.ResolutionInputs)
	graph.ResolutionInputs = slices.Compact(graph.ResolutionInputs)
}

// hasUnanswered reports whether the analysis asked for a path that ttsc has no answer for,
// because it got two.
func (questions *askedQuestions) hasUnanswered(observations map[string]driver.TransformInputObservation) bool {
	isUnanswered := false

	questions.names.Range(func(name, _ any) bool {
		text, isText := name.(string)
		_, isAnswered := observations[text]
		isUnanswered = isText && !isAnswered

		return !isUnanswered
	})

	return isUnanswered
}

// withoutLoading returns the answers of the file system without the lists of folders that
// only the loading of the program asked for.
func (questions *askedQuestions) withoutLoading(
	observations map[string]driver.TransformInputObservation,
) map[string]driver.TransformInputObservation {
	var nothing driver.TransformInputObservation

	kept := make(map[string]driver.TransformInputObservation, len(observations))

	for name, observation := range observations {
		if _, isListed := questions.listed.Load(name); !isListed {
			observation.AccessibleEntries = nil
		}

		if !observation.Equal(nothing) {
			kept[name] = observation
		}
	}

	return kept
}

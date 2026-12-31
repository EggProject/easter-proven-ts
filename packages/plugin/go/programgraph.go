package main

import (
	"path/filepath"
	"slices"
	"sync"
	"sync/atomic"

	shimtspath "github.com/microsoft/typescript-go/shim/tspath"
	shimvfs "github.com/microsoft/typescript-go/shim/vfs"
	"github.com/samchon/ttsc/packages/ttsc/driver"

	"github.com/EggProject/easter-proven-ts/packages/plugin/go/settings"
)

// listedFolders is the file system of an analysed program. It notes the folders that the
// analysis lists. ttsc notes everything that is asked of a file system, but does not say
// when: while a program loads, TypeScript lists every folder of the project to find its
// files, and a bundler writes its own files into them during a build.
type listedFolders struct {
	shimvfs.FS

	names      sync.Map
	isAnalysis atomic.Bool
}

func newListedFolders() *listedFolders {
	return &listedFolders{FS: driver.DefaultFS(), names: sync.Map{}, isAnalysis: atomic.Bool{}}
}

// GetAccessibleEntries lists a folder.
func (folders *listedFolders) GetAccessibleEntries(name shimtspath.RootedDirectoryPath) shimvfs.Entries {
	if folders.isAnalysis.Load() {
		folders.names.Store(filepath.Clean(string(name)), true)
	}

	return folders.FS.GetAccessibleEntries(name)
}

// changedInput is the word of ttsc for an input that gave two answers in one run. A bundler
// then runs the plugin again.
const changedInput = "predicate-conflict"

// programGraph returns the files that the result rests on, for a bundler that keeps it: the
// graph of ttsc, with every file of the program, and what the analysis asked for besides.
// That holds for every file, because the plugin proves the program as a whole.
func programGraph(program *driver.Program, commandFlags flags, folders *listedFolders) *driver.TransformGraph {
	observations, isComplete := program.CompilerObservations()

	graph := driver.NewTransformGraph(program, commandFlags.workingDirectory)
	if graph.InputObservations == nil {
		graph.InputObservations = map[string]driver.TransformInputObservation{}
	}

	for name, observation := range folders.withoutLoading(observations) {
		key := driver.TransformOutputKey(commandFlags.workingDirectory, name)
		if _, isKnown := graph.InputObservations[key]; !isKnown {
			graph.ResolutionInputs = append(graph.ResolutionInputs, key)
			graph.InputObservations[key] = observation
		}
	}

	slices.Sort(graph.ResolutionInputs)

	if !isComplete && len(graph.InputProofFailures)+len(graph.ContentMapperInputs) == settings.EmptyLength {
		// ttsc does not say which input it was.
		configuration := driver.TransformOutputKey(commandFlags.workingDirectory, commandFlags.configurationPath)
		graph.InputProofFailures = map[string]string{configuration: changedInput}
	}

	return graph
}

// withoutLoading returns the answers of the file system without the lists of folders that
// only the loading of the program asked for.
func (folders *listedFolders) withoutLoading(
	observations map[string]driver.TransformInputObservation,
) map[string]driver.TransformInputObservation {
	var nothing driver.TransformInputObservation

	kept := make(map[string]driver.TransformInputObservation, len(observations))

	for name, observation := range observations {
		if _, isListed := folders.names.Load(name); !isListed {
			observation.AccessibleEntries = nil
		}

		if !observation.Equal(nothing) {
			kept[name] = observation
		}
	}

	return kept
}

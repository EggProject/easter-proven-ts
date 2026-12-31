package analyze_test

import (
	"path"
	"path/filepath"
	"sync"
	"testing"

	shimtspath "github.com/microsoft/typescript-go/shim/tspath"
	shimvfs "github.com/microsoft/typescript-go/shim/vfs"
	"github.com/samchon/ttsc/packages/ttsc/driver"

	"github.com/EggProject/easter-proven-ts/packages/plugin/go/analyze"
	"github.com/EggProject/easter-proven-ts/packages/plugin/go/configuration"
	"github.com/EggProject/easter-proven-ts/packages/plugin/go/internal/testenvironment"
	"github.com/EggProject/easter-proven-ts/packages/plugin/go/settings"
	"github.com/EggProject/easter-proven-ts/packages/plugin/go/smt"
)

// notedFiles is the file system of a program and notes the texts and the lists of folders
// that the analysis asks for.
type notedFiles struct {
	shimvfs.FS

	read   sync.Map
	listed sync.Map
}

// ReadFile returns the text of a file.
func (files *notedFiles) ReadFile(name shimtspath.RootedFilePath) (string, bool) {
	files.read.Store(string(name), true)

	return files.FS.ReadFile(name)
}

// GetAccessibleEntries lists a folder.
func (files *notedFiles) GetAccessibleEntries(name shimtspath.RootedDirectoryPath) shimvfs.Entries {
	files.listed.Store(string(name), true)

	return files.FS.GetAccessibleEntries(name)
}

// The plugin tells a bundler only of what is asked of the file system that stands in the
// program, so the check of an import asks nothing past it: a file that changes during a
// build would stay unnoticed.
func TestCheckOfAnImportAsksTheProgram(test *testing.T) {
	test.Parallel()

	directory := writeProject(test, projectWithEntry(map[string]string{
		ownJSON: "{ \"count\": 2 }\n", installedJSON: "{ \"count\": 3 }\n",
		mainFile:                   "import * as data from \"#a.json\";\nvoid data;\nexport {};\n",
		projectManifest:            entryOfJSON,
		configurationForJavaScript: noFields,
	}, ""))

	var loadOptions driver.LoadProgramOptions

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

	files := &notedFiles{FS: program.FS, read: sync.Map{}, listed: sync.Map{}}
	program.FS = files

	analyze.New(program, directory, configuration.Options{Exclude: nil}, &smt.Solver{
		Path: testenvironment.Z3(test), Rlimit: settings.ResourceLimit,
	}).Run()

	for _, name := range []string{ownJSON, installedJSON, configurationForJavaScript} {
		if _, isRead := files.read.Load(path.Join(directory, name)); !isRead {
			test.Errorf("%s is not read through the program", name)
		}
	}

	if _, isListed := files.listed.Load(path.Dir(path.Join(directory, ownJSON))); !isListed {
		test.Error("the folder of the entry is not listed through the program")
	}
}

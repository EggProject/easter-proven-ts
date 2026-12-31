package analyze

import (
	"path"
	"slices"

	shimast "github.com/microsoft/typescript-go/shim/ast"
	shimcore "github.com/microsoft/typescript-go/shim/core"
	shimtsoptions "github.com/microsoft/typescript-go/shim/tsoptions"
	shimtspath "github.com/microsoft/typescript-go/shim/tspath"
	shimvfs "github.com/microsoft/typescript-go/shim/vfs"

	"github.com/EggProject/easter-proven-ts/packages/plugin/go/settings"
)

// The check reads one tsconfig.json. A bundler reads the nearest one above each file, or
// jsconfig.json, and goes on to those under "references" and further up when it does not
// include the file (https://rolldown.rs/reference/InputOptions.tsconfig,
// https://esbuild.github.io/content-types/#tsconfig-json). So every one of them counts.

// nearerConfigurations are the options of the configurations of TypeScript that a bundler can
// find for the files of a project.
type nearerConfigurations struct {
	files *configurationFiles
	// known holds them by the folder in which the search starts.
	known map[string][]*nearerConfiguration
	// deciding holds the result of configurationsOf.
	deciding map[*shimast.SourceFile][]*shimcore.CompilerOptions
}

// nearerConfiguration is one of these configurations.
type nearerConfiguration struct {
	parsed *shimtsoptions.ParsedCommandLine
	// isReferenced says that it was found under "references" of another one.
	isReferenced bool
}

// countsFor reports whether the configuration can decide for a file: one under "references" only
// for the files that it can include, and for those in its folder.
func (configuration *nearerConfiguration) countsFor(name string) bool {
	options := configuration.parsed.CompilerOptions()

	return !configuration.isReferenced ||
		configuration.parsed.PossiblyMatchesFileName(shimtspath.RootedFilePathFromNormalized(name)) ||
		isInFolder(name, path.Dir(string(options.ConfigFilePath)))
}

// configurationFiles is a file system that shows no content of a folder, so that nobody looks
// for the sources of a configuration, and notes each file it has read.
type configurationFiles struct {
	shimvfs.FS

	// read holds the texts by the names, and "" for a file that is not there.
	read map[string]string
	// absent are the files that are not there.
	absent map[string]bool
}

// ReadFile reads a file and notes it.
func (files *configurationFiles) ReadFile(name shimtspath.RootedFilePath) (string, bool) {
	text, exists := files.FS.ReadFile(name)
	if exists {
		files.read[string(name)] = text
	} else {
		files.absent[string(name)] = true
	}

	return text, exists
}

// GetAccessibleEntries shows an empty folder.
func (*configurationFiles) GetAccessibleEntries(shimtspath.RootedDirectoryPath) shimvfs.Entries {
	return shimvfs.Entries{Files: nil, Directories: nil, Symlinks: nil}
}

func newNearerConfigurations(files shimvfs.FS) *nearerConfigurations {
	return &nearerConfigurations{
		files: &configurationFiles{FS: files, read: map[string]string{}, absent: map[string]bool{}},
		known: map[string][]*nearerConfiguration{}, deciding: map[*shimast.SourceFile][]*shimcore.CompilerOptions{},
	}
}

// above returns the configurations in a folder and above it.
func (configurations *nearerConfigurations) above(folder string) []*nearerConfiguration {
	found, isKnown := configurations.known[folder]
	if isKnown {
		return found
	}

	seen := map[shimtspath.RootedFilePath]bool{}

	for _, name := range settings.ConfigurationFiles() {
		found = append(found, configurations.read(
			shimtspath.RootedFilePathFromNormalized(path.Join(folder, name)), false, seen,
		)...)
	}

	if around := path.Dir(folder); around != folder {
		found = append(found, configurations.above(around)...)
	}

	configurations.known[folder] = found

	return found
}

// read returns one configuration and those under its "references".
func (configurations *nearerConfigurations) read(
	name shimtspath.RootedFilePath,
	isReferenced bool,
	seen map[shimtspath.RootedFilePath]bool,
) []*nearerConfiguration {
	if seen[name] {
		return nil
	}

	seen[name] = true

	if _, exists := configurations.files.ReadFile(name); !exists {
		return nil
	}

	parsed, _ := shimtsoptions.GetParsedCommandLineOfConfigFile(
		name, new(shimcore.CompilerOptions), nil, shimtsoptions.NewDefaultParseConfigHost(configurations.files), nil,
	)
	if parsed == nil {
		return nil
	}

	found := []*nearerConfiguration{{parsed: parsed, isReferenced: isReferenced}}
	for _, referenced := range parsed.ResolvedProjectReferencePaths() {
		found = append(found, configurations.read(referenced, true, seen)...)
	}

	return found
}

// configurationsOf returns the options that can decide where the imports of a file lead: those
// of the project that is checked first, then the ones that only a bundler reads.
func (analyzer *Analyzer) configurationsOf(importing *shimast.SourceFile) []*shimcore.CompilerOptions {
	files := analyzer.projectFiles
	if known, isKnown := files.configurations.deciding[importing]; isKnown {
		return known
	}

	found := []*shimcore.CompilerOptions{optionsOf(analyzer.program, importing)}

	for _, folder := range files.manifests.startFolders(importing) {
		found = append(found, analyzer.optionsAbove(folder, importing, found)...)
	}

	files.configurations.deciding[importing] = found

	return found
}

// optionsAbove returns the options of the configurations above a folder that count for a file,
// without the known ones. The file of the project that is checked is one of them: the adapter of a
// bundler can check it with other options than those that stand in it and that the bundler reads.
func (analyzer *Analyzer) optionsAbove(
	folder string,
	importing *shimast.SourceFile,
	known []*shimcore.CompilerOptions,
) []*shimcore.CompilerOptions {
	var found []*shimcore.CompilerOptions

	name := string(importing.FileName())
	actual := realPath(analyzer.program, name)

	for _, nearer := range analyzer.projectFiles.configurations.above(folder) {
		options := nearer.parsed.CompilerOptions()

		if !slices.Contains(known, options) && (nearer.countsFor(name) || nearer.countsFor(actual)) {
			found = append(found, options)
		}
	}

	return found
}

// baseOf returns the folder of "baseUrl", or "". TypeScript 7 follows it no more, and a bundler
// still does.
func baseOf(options *shimcore.CompilerOptions) string {
	return string(options.BaseUrl) //nolint:staticcheck // nobody else reads it from the file of a bundler
}

// endingsOf returns what "moduleSuffixes" puts before the extension of a file.
func (analyzer *Analyzer) endingsOf(importing *shimast.SourceFile) []string {
	var endings []string

	for _, options := range analyzer.configurationsOf(importing) {
		endings = append(endings, options.ModuleSuffixes...)
	}

	return slices.DeleteFunc(endings, func(ending string) bool { return ending == "" })
}

// restsOnConfigurations notes the configurations that were read, and those that are not there,
// because one that comes later can lead an import to another file.
func (analyzer *Analyzer) restsOnConfigurations() {
	files := analyzer.projectFiles.configurations.files

	for name, text := range files.read {
		analyzer.packages.rests(name, text)
	}

	for name := range files.absent {
		analyzer.packages.digests[name] = ""
	}
}

package analyze

import (
	"path"
	"slices"
	"strings"

	shimast "github.com/microsoft/typescript-go/shim/ast"
	shimcore "github.com/microsoft/typescript-go/shim/core"
	shimtspath "github.com/microsoft/typescript-go/shim/tspath"
)

// A declaration file such as styles.d.css.ts describes a file that is no
// JavaScript. This file decides whether an import loads that file and nothing else,
// in every place where a runner can look: only what is shown to be the file, or its
// copy in the folder of the output, is right.

const (
	// afterKind stands in the name of a declaration file before or after the
	// extension of the file it describes: styles.d.css.ts and styles.css.d.ts.
	afterKind           = ".d"
	typeScriptExtension = ".ts"
)

// dataImport is what importsData finds out about an import.
type dataImport struct {
	// obstacle is the first place that is in the way, or nil.
	obstacle *importedPlace
	isData   bool
}

// importsData reports whether an import that finds a declaration file loads the
// file it describes, one that is neither JavaScript nor TypeScript. That has to be
// shown for every place to which the import can lead.
func (analyzer *Analyzer) importsData(importing *shimast.SourceFile, found foundModule) dataImport {
	described := analyzer.describedFile(importing, found.file)
	if described == "" || !isPlainPath(strings.TrimPrefix(found.specifier, entryMark)) ||
		!isPlainPath(analyzer.relativePath(described)) {
		return dataImport{isData: false, obstacle: nil}
	}

	return analyzer.loadsOnly(importing, found, described)
}

// loadsOnly reports whether an import loads a file of data and nothing else.
func (analyzer *Analyzer) loadsOnly(importing *shimast.SourceFile, found foundModule, data string) dataImport {
	projects := []outputFolders{
		outputFoldersOf(analyzer.program, importing), outputFoldersOf(analyzer.program, found.file),
	}
	right := analyzer.placesOfData(importing, data, projects)
	reader := &placeReader{
		analyzer: analyzer, files: analyzer.projectFiles, importing: importing,
		isData:       func(name string) bool { return slices.Contains(right, name) },
		readsPackage: false, read: "", projects: projects, endings: analyzer.endingsOf(importing),
	}
	places := reader.places(found.specifier)

	// A place for a script is not known to be empty: a build can still write it.
	wrong := slices.IndexFunc(places, func(place importedPlace) bool {
		return place.kind != dataPlace && (place.kind != emptyPlace || place.isNamed || isScript(place.path))
	})
	if wrong != notFound {
		return dataImport{isData: false, obstacle: &places[wrong]}
	}

	isData := slices.ContainsFunc(places, func(place importedPlace) bool { return place.kind == dataPlace })

	return dataImport{isData: isData, obstacle: nil}
}

// placesOfData returns the real path of a described file and those of its copy in
// the folder of the output. Whoever copies it can put it to the output of each
// folder of "rootDirs".
func (analyzer *Analyzer) placesOfData(
	importing *shimast.SourceFile,
	described string,
	projects []outputFolders,
) []string {
	places := []string{realPlace(analyzer.program, described)}

	for _, same := range analyzer.sameInRoots(importing, described) {
		for _, project := range projects {
			if written := project.outputPath(same); written != "" {
				places = append(places, realPlace(analyzer.program, written))
			}
		}
	}

	return places
}

// placesInPaths returns the paths that "paths" and "baseUrl" give for a module specifier, in
// each configuration that a bundler can follow for the file (configurationsOf).
func (analyzer *Analyzer) placesInPaths(importing *shimast.SourceFile, specifier string) []string {
	if namesPath(specifier) {
		return nil
	}

	var places []string
	for _, options := range analyzer.configurationsOf(importing) {
		places = append(places, analyzer.placesInConfiguration(options, specifier)...)
	}

	slices.Sort(places)

	return slices.Compact(places)
}

// placesInConfiguration is placesInPaths for one configuration.
func (analyzer *Analyzer) placesInConfiguration(options *shimcore.CompilerOptions, specifier string) []string {
	var places []string

	bases := []string{string(options.GetPathsBasePath(analyzer.program.TSProgram.CommandLine().BaseDirectory()))}

	if base := baseOf(options); base != "" {
		bases = append(bases, base)
		places = append(places, shimtspath.ResolvePath(base, specifier))
	}

	if options.Paths == nil {
		return places
	}

	match := matchPaths(slices.Collect(options.Paths.Keys()), specifier)
	for _, target := range options.Paths.GetOrZero(match.key) {
		for _, base := range bases {
			places = append(places, shimtspath.ResolvePath(base, strings.ReplaceAll(target, anyText, match.text)))
		}
	}

	return places
}

// describedFile returns the file that a declaration file belongs to when it is
// neither JavaScript nor TypeScript and exists, or "". It stands beside the
// declaration file, or else at the same place in another folder of "rootDirs".
func (analyzer *Analyzer) describedFile(importing, declaration *shimast.SourceFile) string {
	described := describedName(declaration)
	if canBeScript(described) {
		return ""
	}

	places := analyzer.sameInRoots(importing, described)

	found := slices.IndexFunc(places, func(place string) bool { return fileExists(analyzer.program, place) })
	if found == notFound {
		return ""
	}

	return places[found]
}

// describedName returns the name of the file that a declaration file can
// describe, or "": styles.module.css for styles.module.d.css.ts and for
// styles.module.css.d.ts, the name that tools write. Only when the file exists is
// it the one: price.service.d.ts describes price.service.js.
func describedName(file *shimast.SourceFile) string {
	name, isDeclared := strings.CutSuffix(string(file.FileName()), typeScriptExtension)
	if !file.IsDeclarationFile || !isDeclared {
		return ""
	}

	if described, afterName := strings.CutSuffix(name, afterKind); afterName {
		return described
	}

	extension := path.Ext(name)

	return strings.TrimSuffix(strings.TrimSuffix(name, extension), afterKind) + extension
}

// sameInRoots returns a file name and the names of the files that TypeScript
// takes for the same one in an importing file, because each stands at the same
// place in a folder of "rootDirs".
func (analyzer *Analyzer) sameInRoots(importing *shimast.SourceFile, fileName string) []string {
	options := optionsOf(analyzer.program, importing)
	names := []string{fileName}

	for _, root := range options.RootDirs {
		for _, other := range options.RootDirs {
			if same := movedPath(fileName, string(root), string(other)); same != "" {
				names = append(names, same)
			}
		}
	}

	return names
}

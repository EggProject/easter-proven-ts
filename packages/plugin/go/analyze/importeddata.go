package analyze

import (
	"path"
	"slices"
	"strings"

	shimast "github.com/microsoft/typescript-go/shim/ast"
	shimtspath "github.com/microsoft/typescript-go/shim/tspath"
	"github.com/samchon/ttsc/packages/ttsc/driver"

	"github.com/EggProject/easter-proven-ts/packages/plugin/go/settings"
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
	// obstacle is the first place that is in the way; its path is "" when there is none.
	obstacle importedPlace
	isData   bool
}

// importsData reports whether an import that finds a declaration file loads the
// file it describes, one that is neither JavaScript nor TypeScript. That has to be
// shown for every place to which the import can lead.
func (analyzer *Analyzer) importsData(importing *shimast.SourceFile, found foundModule) dataImport {
	described := analyzer.describedFile(importing, found.file)
	if described == "" || !isPlainPath(strings.TrimPrefix(found.specifier, entryMark)) ||
		!isPlainPath(analyzer.relativePath(described)) {
		return dataImport{isData: false, obstacle: noPlace()}
	}

	projects := []outputFolders{
		outputFoldersOf(analyzer.program, importing), outputFoldersOf(analyzer.program, found.file),
	}
	right := analyzer.placesOfData(importing, described, projects)
	places := analyzer.importedPlaces(importing, found.specifier)

	for _, place := range places {
		if obstacle := analyzer.obstacleAt(place, right, projects); obstacle.path != "" {
			return dataImport{isData: false, obstacle: obstacle}
		}
	}

	isData := slices.ContainsFunc(places, func(place importedPlace) bool { return analyzer.isOneOf(place, right) })

	return dataImport{isData: isData, obstacle: noPlace()}
}

// obstacleAt returns what an import can load at a place in place of the described
// file, whose right places are given, or noPlace.
func (analyzer *Analyzer) obstacleAt(place importedPlace, right []string, projects []outputFolders) importedPlace {
	if !analyzer.isOneOf(place, right) && analyzer.canBeAnotherFile(place) {
		return place
	}

	return importedPlace{path: analyzer.scriptAt(place.path, projects), isNamed: false, isPlain: true}
}

// isOneOf reports whether a place is one of these real paths for every program.
func (analyzer *Analyzer) isOneOf(place importedPlace, right []string) bool {
	return place.isPlain && slices.Contains(right, realPlace(analyzer.program, place.path))
}

// canBeAnotherFile reports whether a place that is not the one of the described
// file can hold another. One that a package.json names is not known to be empty,
// and neither is one for a script, which a build can still write.
func (analyzer *Analyzer) canBeAnotherFile(place importedPlace) bool {
	return place.isNamed || isScript(place.path) || fileExists(analyzer.program, place.path)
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

// scriptAt returns a script, a folder or another file that a runner can load for a
// path that names a file of data, or "". The sources of the folder of the output
// count too, so that nothing changes with a build.
func (analyzer *Analyzer) scriptAt(name string, projects []outputFolders) string {
	script := scriptInPlace(analyzer.program, name)

	for _, project := range projects {
		if source := project.sourcePath(name); script == "" && source != "" {
			script = scriptInPlace(analyzer.program, source)
		}
	}

	return script
}

// scriptInPlace is scriptAt for one path: it can be a link to a script, and a
// runner adds extensions when the file is missing, as it is in the folder of the
// output until somebody copies it.
func scriptInPlace(program *driver.Program, name string) string {
	if linked := realPath(program, name); isScript(linked) || folderExists(program, name) {
		return linked
	}

	extensions := addedExtensions()

	found := slices.IndexFunc(extensions, func(extension string) bool { return fileExists(program, name+extension) })
	if found == notFound {
		return ""
	}

	return name + extensions[found]
}

// addedExtensions returns the extensions that a runner adds to a path without a
// file, and those of the sources from which TypeScript writes such a file. JSON is
// not here: it runs nothing.
func addedExtensions() []string {
	return []string{
		javaScriptExtension, ".node", ".wasm", ".jsx", moduleExtension, commonExtension,
		typeScriptExtension, typeScriptMarkupExtension, typeScriptModuleExtension, typeScriptCommonExtension,
	}
}

// importedPlace is a path that an import can name in the file system, before a
// runner adds an extension.
type importedPlace struct {
	path string
	// isNamed says that a package.json names the path, so that a runner takes this
	// one or stops. Another path is only one of those where it looks.
	isNamed bool
	// isPlain says that every program reads the path in the same way (isPlainPath).
	isPlain bool
}

// noPlace is the importedPlace for "there is none".
func noPlace() importedPlace {
	return importedPlace{path: "", isNamed: false, isPlain: true}
}

// importedPlaces returns the places to which a specifier in a file can lead.
func (analyzer *Analyzer) importedPlaces(importing *shimast.SourceFile, specifier string) []importedPlace {
	var places []importedPlace

	for _, name := range analyzer.placesInPaths(importing, specifier) {
		places = append(places, importedPlace{path: name, isNamed: false, isPlain: true})
	}

	for _, module := range analyzer.projectFiles.manifests.importedModules(importing, specifier) {
		switch {
		case module.path == "":
			places = append(places, analyzer.projectFiles.manifests.placesInPackages(module)...)
		case module.isEntry:
			places = append(places, importedPlace{path: module.path, isNamed: true, isPlain: module.isPlain()})
		default:
			for _, name := range analyzer.sameInRoots(importing, module.path) {
				places = append(places, importedPlace{path: name, isNamed: false, isPlain: module.isPlain()})
			}
		}
	}

	return places
}

// placesInPaths returns the paths that "paths" of tsconfig.json gives for a
// module specifier.
func (analyzer *Analyzer) placesInPaths(importing *shimast.SourceFile, specifier string) []string {
	options := optionsOf(analyzer.program, importing)
	if options.Paths.Size() == settings.EmptyLength || namesPath(specifier) {
		return nil
	}

	match := matchPaths(slices.Collect(options.Paths.Keys()), specifier)
	base := string(options.GetPathsBasePath(analyzer.program.TSProgram.CommandLine().BaseDirectory()))

	var places []string
	for _, target := range options.Paths.GetOrZero(match.key) {
		places = append(places, shimtspath.ResolvePath(base, strings.ReplaceAll(target, anyText, match.text)))
	}

	return places
}

// placesInPackages returns the places to which a module of a package can lead, in
// each folder in which a runner looks for the package. An entry of "imports" that
// names a package nobody finds has the place where it would be.
func (manifests *packageManifests) placesInPackages(module *importedModule) []importedPlace {
	folders := manifests.packageFolders(module)
	if len(folders) == settings.EmptyLength && module.isEntry {
		folders = []string{path.Join(module.folder, settings.NodeModules, module.packageName)}
	}

	places := make([]importedPlace, settings.EmptyLength, len(folders))
	for _, folder := range folders {
		places = append(places, manifests.placesInPackage(folder, module)...)
	}

	return places
}

// placesInPackage is placesInPackages for one folder. A package without a file in
// it leads to its folder: too many fields of its package.json can decide what runs.
func (manifests *packageManifests) placesInPackage(folder string, module *importedModule) []importedPlace {
	fields := manifests.fields(folder)
	if module.inPackage == "" || !hasExports(fields) {
		return []importedPlace{{
			path:    path.Join(folder, module.inPackage),
			isNamed: module.isEntry || module.inPackage == "", isPlain: module.isPlain(),
		}}
	}

	targets := manifests.targetsOf(folder, fields["exports"], entryOf(module.inPackage))
	places := make([]importedPlace, settings.EmptyLength, len(targets))

	for _, target := range targets {
		places = append(places, importedPlace{
			path: newImportedModule(folder, "./"+target).path, isNamed: true, isPlain: isPlainPath(target),
		})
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

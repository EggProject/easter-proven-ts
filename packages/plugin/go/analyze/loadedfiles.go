package analyze

import (
	"cmp"
	"encoding/json"
	"maps"
	"path"
	"slices"
	"strings"
	"sync"

	shimast "github.com/microsoft/typescript-go/shim/ast"
	shimcore "github.com/microsoft/typescript-go/shim/core"
	shimtspath "github.com/microsoft/typescript-go/shim/tspath"
	"github.com/samchon/ttsc/packages/ttsc/driver"

	"github.com/EggProject/easter-proven-ts/packages/plugin/go/settings"
)

// TypeScript says which file it reads for an import, but not which one the
// import names: src/shop.data.d.ts can stand for shop.data and for shop.data.js.
// This file finds what runs, by the rules of Node.js
// (https://nodejs.org/api/modules.html#all-together).

const (
	// anyText is the part of a key in "exports", "imports" and "paths" that
	// stands for any text.
	anyText = "*"
	// wholePackage is the key of a package itself in "exports".
	wholePackage = "."
	// entryMark starts a specifier that "imports" of a package.json explains.
	entryMark = "#"
	// typesCondition is the condition that only TypeScript follows. It can have a
	// range of versions after it, as in types@>=5.
	typesCondition = "types"
	// separator stands between the parts of a path.
	separator = "/"
	// indexName is the file of a folder, without its extension.
	indexName           = "index"
	javaScriptExtension = ".js"
	commonExtension     = ".cjs"
	moduleExtension     = ".mjs"
)

// searchFolders returns the folders from which a file looks for what it
// imports: its own by its name, which counts with --preserve-symlinks, its own by
// the real path, and the one that TypeScript writes its JavaScript to.
func searchFolders(program *driver.Program, importing *shimast.SourceFile) []string {
	name := string(importing.FileName())
	folders := []string{path.Dir(name), path.Dir(realPath(program, name))}

	if !importing.IsDeclarationFile && !program.TSProgram.IsSourceFileFromExternalLibrary(importing) {
		if written := outputFoldersOf(program, importing).outputPath(path.Dir(name)); written != "" {
			folders = append(folders, written, realPlace(program, written))
		}
	}

	slices.Sort(folders)

	return slices.Compact(folders)
}

// optionsOf returns the options of the project that a file belongs to. A project
// under "references" has its own.
func optionsOf(program *driver.Program, file *shimast.SourceFile) *shimcore.CompilerOptions {
	if referenced := program.TSProgram.GetRedirectForResolution(file); referenced != nil {
		return referenced.CompilerOptions()
	}

	return program.TSProgram.Options()
}

// sourcesOf returns the folder of all sources of the project that a file belongs
// to.
func sourcesOf(program *driver.Program, file *shimast.SourceFile) string {
	if referenced := program.TSProgram.GetRedirectForResolution(file); referenced != nil {
		return string(referenced.CommonSourceDirectory())
	}

	return string(program.TSProgram.CommonSourceDirectory())
}

// outputFolders are the folder of the sources of a project and the one that
// "outDir" gives their JavaScript. Without an "outDir", or when TypeScript writes
// no JavaScript, output is "".
type outputFolders struct {
	sources string
	output  string
}

// outputFoldersOf returns the folders of the project that a file belongs to.
func outputFoldersOf(program *driver.Program, file *shimast.SourceFile) outputFolders {
	folders := outputFolders{sources: sourcesOf(program, file), output: ""}

	if options := optionsOf(program, file); !options.NoEmit.IsTrue() && !options.EmitDeclarationOnly.IsTrue() {
		folders.output = string(options.OutDir)
	}

	return folders
}

// outputPath returns the place that "outDir" gives a path among the sources, or "".
func (folders outputFolders) outputPath(name string) string {
	return movedPath(name, folders.sources, folders.output)
}

// sourcePath returns the path among the sources that has a place in the output, or "".
func (folders outputFolders) sourcePath(name string) string {
	return movedPath(name, folders.output, folders.sources)
}

// movedPath returns the path that has the same place in another folder, or "" when
// it is not in the first folder or one of the folders has no name.
func movedPath(name, from, into string) string {
	below, isBelow := strings.CutPrefix(name+separator, strings.TrimSuffix(from, separator)+separator)
	if !isBelow || from == "" || into == "" {
		return ""
	}

	return path.Join(into, below)
}

// realPlace returns a path without links, also when no build has made the file or
// the last folders of it yet.
func realPlace(program *driver.Program, name string) string {
	existing, missing := name, ""

	for !fileExists(program, existing) && !folderExists(program, existing) && existing != path.Dir(existing) {
		existing, missing = path.Dir(existing), path.Join(path.Base(existing), missing)
	}

	return path.Join(realPath(program, existing), missing)
}

func folderExists(program *driver.Program, name string) bool {
	return program.TSProgram.Host().FS().DirectoryExists(shimtspath.RootedDirectoryPath(name))
}

func fileExists(program *driver.Program, name string) bool {
	return program.TSProgram.Host().FS().FileExists(shimtspath.RootedFilePathFromNormalized(name))
}

// packageManifests are the files package.json of a program, each read once: many
// imports ask for the same one.
type packageManifests struct {
	program *driver.Program
	// known holds the fields by the folder of the file.
	known map[string]map[string]any
	// searched holds the result of searchFolders, which is one for all the imports of
	// a file.
	searched map[*shimast.SourceFile][]string
	// absent are the files that were looked for and are not there. TypeScript looks for
	// several at the same time.
	absent *sync.Map
}

func newPackageManifests(program *driver.Program) *packageManifests {
	return &packageManifests{
		program: program, known: map[string]map[string]any{}, searched: map[*shimast.SourceFile][]string{},
		absent: &sync.Map{},
	}
}

// hasFile reports whether a file exists, and notes one that does not.
func (manifests *packageManifests) hasFile(name string) bool {
	exists := fileExists(manifests.program, name)
	if !exists {
		manifests.absent.Store(name, true)
	}

	return exists
}

// loadedFile returns the file that "require" loads for a path, or "":
// LOAD_AS_FILE and LOAD_AS_DIRECTORY of Node.js.
func (manifests *packageManifests) loadedFile(name string) string {
	places := append([]string{name}, withExtensions(name)...)

	if folderExists(manifests.program, name) {
		if entry, isText := manifests.fields(name)["main"].(string); isText && entry != "" {
			entry = path.Join(name, entry)
			places = append(places, entry)
			places = append(places, withExtensions(entry)...)
			places = append(places, withExtensions(path.Join(entry, indexName))...)
		}

		places = append(places, withExtensions(path.Join(name, indexName))...)
	}

	found := slices.IndexFunc(places, manifests.hasFile)
	if found == notFound {
		return ""
	}

	return places[found]
}

// withExtensions returns a path with each extension that "require" adds.
func withExtensions(name string) []string {
	return []string{name + javaScriptExtension, name + jsonExtension, name + ".node"}
}

// fields returns what the package.json in a folder holds, or nothing when there is
// none that can be read. Nobody changes the result.
func (manifests *packageManifests) fields(folder string) map[string]any {
	known, isKnown := manifests.known[folder]
	if !isKnown {
		known = readManifest(manifests.program, folder)
		manifests.known[folder] = known
	}

	return known
}

// readManifest reads the package.json in a folder, for fields.
func readManifest(program *driver.Program, folder string) map[string]any {
	name := shimtspath.RootedFilePathFromNormalized(path.Join(folder, settings.PackageFile))

	text, exists := program.TSProgram.Host().FS().ReadFile(name)
	if !exists {
		return nil
	}

	var fields map[string]any
	if json.Unmarshal([]byte(text), &fields) != nil {
		return nil
	}

	return fields
}

// hasExports reports whether Node.js follows the field "exports" of a
// package.json. It passes over a value of another kind, such as false.
func hasExports(fields map[string]any) bool {
	switch fields["exports"].(type) {
	case string, []any, map[string]any:
		return true
	default:
		return false
	}
}

// importedModule is one module that an import can load.
type importedModule struct {
	// name is the text that names it, in the import or in a package.json.
	name string
	// folder is where the search for a package starts.
	folder string
	// path is the module when the import names it by its path, or "".
	path string
	// packageName and inPackage are the package and the path in it: @market/shop
	// and lib/price for @market/shop/lib/price.
	packageName string
	inPackage   string
	// isEntry says that an entry of "imports" names it.
	isEntry bool
}

// newImportedModule returns the module that a specifier means in a folder. For
// TypeScript, and for the URL that Node.js makes, a \ is a /.
func newImportedModule(folder, specifier string) *importedModule {
	module := &importedModule{
		name: specifier, folder: folder, path: "", packageName: "", inPackage: "", isEntry: false,
	}
	specifier = strings.ReplaceAll(specifier, "\\", separator)

	switch {
	case strings.HasPrefix(specifier, "."):
		module.path = path.Join(folder, specifier)
	case namesPath(specifier):
		module.path = path.Clean(specifier)
	case strings.HasPrefix(specifier, "@"):
		scope, scoped, _ := strings.Cut(specifier, separator)
		name, inPackage, _ := strings.Cut(scoped, separator)
		module.packageName, module.inPackage = scope+separator+name, inPackage
	default:
		module.packageName, module.inPackage, _ = strings.Cut(specifier, separator)
	}

	return module
}

// isPlain reports whether every program finds the module in the same place.
func (module *importedModule) isPlain() bool {
	return hasScheme(module.name) || isPlainPath(module.name)
}

// importedModules returns the modules that a specifier in a file can stand for.
// Only a name such as #shop stands for something else than itself: for its entry
// in "imports" of the nearest package.json.
func (manifests *packageManifests) importedModules(
	importing *shimast.SourceFile,
	specifier string,
) []*importedModule {
	folders, isKnown := manifests.searched[importing]
	if !isKnown {
		folders = searchFolders(manifests.program, importing)
		manifests.searched[importing] = folders
	}

	var modules []*importedModule

	for _, folder := range folders {
		if !strings.HasPrefix(specifier, entryMark) {
			modules = append(modules, newImportedModule(folder, specifier))

			continue
		}

		around := nearestManifest(manifests.program, folder)
		for _, target := range targetsOf(manifests.fields(around)["imports"], specifier, isConditionOfRunners) {
			module := newImportedModule(around, target)
			module.isEntry = true
			modules = append(modules, module)
		}
	}

	return modules
}

// nearestManifest returns the nearest folder with a package.json, or the folder
// itself when there is none. TypeScript remembers where it has found one.
func nearestManifest(program *driver.Program, folder string) string {
	around := program.TSProgram.GetNearestAncestorDirectoryWithPackageJson(shimtspath.RootedDirectoryPath(folder))

	return cmp.Or(string(around), folder)
}

// targetsOf returns the files and packages that "exports" or "imports" of a
// package.json gives for a name, under every condition but those of types,
// because the options of whoever runs the program choose the conditions.
func targetsOf(entries any, name string, isFollowed func(condition string) bool) []string {
	mapped, isMap := entries.(map[string]any)
	if !isMap || !slices.ContainsFunc(slices.Collect(maps.Keys(mapped)), isEntryName) {
		mapped = map[string]any{wholePackage: entries}
	}

	match := matchEntry(slices.Collect(maps.Keys(mapped)), name)
	targets := targetsIn(mapped[match.key], isFollowed)

	// Without a * in the key, one in a target is a part of the name.
	if strings.Contains(match.key, anyText) {
		for index, target := range targets {
			targets[index] = strings.ReplaceAll(target, anyText, match.text)
		}
	}

	slices.Sort(targets)

	return slices.Compact(targets)
}

// entryOf returns the key of a path in a package in "exports": "./lib/price" for
// lib/price, and "." for the package itself.
func entryOf(inPackage string) string {
	if inPackage == "" {
		return wholePackage
	}

	return wholePackage + separator + inPackage
}

// isEntryName reports whether a key of "exports" or "imports" is the name of an
// entry and not a condition.
func isEntryName(key string) bool {
	return strings.HasPrefix(key, wholePackage) || strings.HasPrefix(key, entryMark)
}

// targetsIn returns every target in the value of an entry. The value null, which
// refuses the name, has none.
func targetsIn(value any, isFollowed func(condition string) bool) []string {
	var parts []any

	switch entry := value.(type) {
	case string:
		return []string{entry}
	case []any:
		parts = entry
	case map[string]any:
		parts = partsOf(entry, isFollowed)
	default:
	}

	var targets []string
	for _, part := range parts {
		targets = append(targets, targetsIn(part, isFollowed)...)
	}

	return targets
}

// partsOf returns what the followed conditions of an entry lead to.
func partsOf(conditions map[string]any, isFollowed func(condition string) bool) []any {
	parts := make([]any, settings.EmptyLength, len(conditions))

	for condition, part := range conditions {
		if isFollowed(condition) {
			parts = append(parts, part)
		}
	}

	return parts
}

// isConditionOfRunners reports whether something else than TypeScript can follow a
// condition.
func isConditionOfRunners(condition string) bool {
	name, _, _ := strings.Cut(condition, "@")

	return name != typesCondition
}

// keyMatch is a key that matches a name, and the text that * stands for in it.
type keyMatch struct {
	key  string
	text string
}

// matchPatterns returns the keys with one * that match a name, each with the
// text for the *, which can be empty. Neither Node.js nor TypeScript follows a key
// with two of them.
func matchPatterns(keys []string, name string) []keyMatch {
	var matches []keyMatch

	for _, key := range keys {
		before, after, isPattern := strings.Cut(key, anyText)

		text, starts := strings.CutPrefix(name, before)
		text, ends := strings.CutSuffix(text, after)

		if isPattern && starts && ends && !strings.Contains(after, anyText) {
			matches = append(matches, keyMatch{key: key, text: text})
		}
	}

	return matches
}

// bestMatch returns the first of the greatest matches, or an empty one.
func bestMatch(matches []keyMatch, compare func(one, other keyMatch) int) keyMatch {
	if len(matches) == settings.EmptyLength {
		return keyMatch{key: "", text: ""}
	}

	return slices.MaxFunc(matches, compare)
}

// compareBefore compares the length of the text before the * of two keys.
func compareBefore(one, other keyMatch) int {
	return cmp.Compare(strings.Index(one.key, anyText), strings.Index(other.key, anyText))
}

// matchEntry returns the key of "exports" or "imports" that Node.js follows for a
// name (https://nodejs.org/api/esm.html, PACKAGE_IMPORTS_EXPORTS_RESOLVE and
// PATTERN_KEY_COMPARE): the name itself, or else the key with the longest text
// before the *, and of two such keys the longer one. The * never stands for
// nothing.
func matchEntry(keys []string, name string) keyMatch {
	if slices.Contains(keys, name) && !strings.Contains(name, anyText) && !strings.HasSuffix(name, separator) {
		return keyMatch{key: name, text: ""}
	}

	matches := slices.DeleteFunc(matchPatterns(keys, name), func(match keyMatch) bool { return match.text == "" })

	return bestMatch(matches, func(one, other keyMatch) int {
		return cmp.Or(compareBefore(one, other), cmp.Compare(len(one.key), len(other.key)))
	})
}

// matchPaths returns the key of "paths" that TypeScript follows for a name
// (MatchPatternOrExact and FindBestPatternMatch in its source): the name itself, or
// else the first key with the longest text before the *, which can stand for
// nothing.
func matchPaths(keys []string, name string) keyMatch {
	if slices.Contains(keys, name) && !strings.Contains(name, anyText) {
		return keyMatch{key: name, text: ""}
	}

	return bestMatch(matchPatterns(keys, name), compareBefore)
}

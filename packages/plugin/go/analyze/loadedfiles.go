package analyze

import (
	"cmp"
	"encoding/json"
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
	// exportsField is the field of a package.json with the files that a package gives away.
	exportsField = "exports"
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
	// typeScriptCommonExtension is the one of a CommonJS file in TypeScript.
	typeScriptCommonExtension = ".cts"
	// typeScriptModuleExtension is the one of an ES module in TypeScript.
	typeScriptModuleExtension = ".mts"
	// typeScriptMarkupExtension is the one of a file with elements in TypeScript.
	typeScriptMarkupExtension = ".tsx"
	moduleExtension           = ".mjs"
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
	return program.FS.DirectoryExists(shimtspath.RootedDirectoryPath(name))
}

// fileExists reports whether there is a file at a path. TypeScript knows no path with a \,
// which is a character of a name on one system and a separator on another.
func fileExists(program *driver.Program, name string) bool {
	normalized, isNormalized := shimtspath.TryRootedFilePathFromNormalized(name)

	return isNormalized && program.FS.FileExists(normalized)
}

// packageManifests are the files package.json of a program, each read once: many
// imports ask for the same one.
type packageManifests struct {
	program *driver.Program
	// known holds the fields by the folder of the file, and texts what was read there.
	known map[string]map[string]any
	texts map[string]string
	// choosing are the folders whose package.json was asked whether it replaces a package.
	choosing map[string]bool
	// searched holds the result of searchFolders, which is one for all the imports of
	// a file.
	searched map[*shimast.SourceFile][]string
	// installed holds the result of modulesAbove, listed the files of a folder by their first
	// letter for filesNamed, replacing the result of replacementsAbove, and unreadable that of
	// unreadableAbove.
	installed  map[string][]string
	listed     map[string]map[rune][]string
	replacing  map[string][]replacement
	unreadable map[string]string
	// empty are the places outside of a package where a file would run in place of the package.
	empty map[string]bool
	// absent are the files that were looked for and are not there. TypeScript looks for
	// several at the same time.
	absent *sync.Map
}

func newPackageManifests(program *driver.Program) *packageManifests {
	return &packageManifests{
		program: program, known: map[string]map[string]any{}, texts: map[string]string{},
		choosing: map[string]bool{},
		searched: map[*shimast.SourceFile][]string{}, installed: map[string][]string{},
		listed: map[string]map[rune][]string{}, replacing: map[string][]replacement{},
		unreadable: map[string]string{}, empty: map[string]bool{}, absent: &sync.Map{},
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

// restsOnEmpty notes that nothing stands at a place, because a file that comes later can run.
func (manifests *packageManifests) restsOnEmpty(place string) {
	manifests.empty[place] = true

	for _, name := range []string{place, path.Join(place, indexName)} {
		manifests.loadedFile(name)
		manifests.filesWithExtensions(name)
	}

	manifests.hasFile(path.Join(place, settings.PackageFile))
}

// loadedFile returns the file that "require" loads for a path, or "":
// LOAD_AS_FILE and LOAD_AS_DIRECTORY of Node.js.
func (manifests *packageManifests) loadedFile(name string) string {
	places := append([]string{name}, withExtensions(name)...)

	if folderExists(manifests.program, name) {
		if entry, isText := manifests.fields(name)[mainMember].(string); isText && entry != "" {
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
		known = manifests.readManifest(folder)
		manifests.known[folder] = known
	}

	return known
}

// text returns what is written in the package.json of a folder, or "".
func (manifests *packageManifests) text(folder string) string {
	manifests.fields(folder)

	return manifests.texts[folder]
}

// readManifest reads the package.json in a folder, for fields.
func (manifests *packageManifests) readManifest(folder string) map[string]any {
	name := shimtspath.RootedFilePathFromNormalized(path.Join(folder, settings.PackageFile))

	text, exists := manifests.program.FS.ReadFile(name)
	if !exists {
		return nil
	}

	manifests.texts[folder] = text

	var fields map[string]any
	if json.Unmarshal([]byte(text), &fields) != nil {
		return nil
	}

	var texts map[string]json.RawMessage
	if json.Unmarshal([]byte(text), &texts) != nil {
		return nil
	}

	// The keys of these fields have an order.
	for _, name := range []string{"exports", "imports"} {
		if field, isGiven := texts[name]; isGiven {
			fields[name] = orderedValue(field)
		}
	}

	return fields
}

// hasExports reports whether Node.js follows the field "exports" of a
// package.json. It passes over a value of another kind, such as false.
func hasExports(fields map[string]any) bool {
	switch fields[exportsField].(type) {
	case string, []any, *orderedEntries:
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
	// followed are the keys of "alias" whose rest of a name was added on the way to the module,
	// each of them once, so that a key which leads to itself comes to an end.
	followed string
	// isEntry says that an entry of "imports" names it.
	isEntry bool
	// isConfigured says that "paths" or "baseUrl" leads to its path.
	isConfigured bool
}

// newImportedModule returns the module that a specifier means in a folder. For
// TypeScript, and for the URL that Node.js makes, a \ is a /.
func newImportedModule(folder, specifier string) *importedModule {
	module := &importedModule{
		name: specifier, folder: folder, path: "", packageName: "", inPackage: "", isEntry: false,
		isConfigured: false, followed: "",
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

// startFolders is searchFolders, which counts once for all the imports of a file.
func (manifests *packageManifests) startFolders(importing *shimast.SourceFile) []string {
	folders, isKnown := manifests.searched[importing]
	if !isKnown {
		folders = searchFolders(manifests.program, importing)
		manifests.searched[importing] = folders
	}

	return folders
}

// isReadable reports whether a folder has a package.json that every program reads
// alike, or none. TypeScript and some bundlers also read one with a comment or a comma
// too many, which nobody can compare with what the plugin reads.
func (manifests *packageManifests) isReadable(folder string) bool {
	return manifests.fields(folder) != nil || !fileExists(manifests.program, path.Join(folder, settings.PackageFile))
}

// unreadableAbove returns the nearest folder, from one upwards, whose package.json is not
// readable, or "".
func (manifests *packageManifests) unreadableAbove(folder string) string {
	found, isKnown := manifests.unreadable[folder]
	if isKnown {
		return found
	}

	if !manifests.isReadable(folder) {
		found = folder
	} else if above := path.Dir(folder); above != folder {
		found = manifests.unreadableAbove(above)
	}

	manifests.unreadable[folder] = found

	return found
}

// importedModules returns the modules that a specifier in a file can stand for.
// Only a name such as #shop stands for something else than itself: for its entry
// in "imports" of the nearest package.json.
func (manifests *packageManifests) importedModules(
	importing *shimast.SourceFile,
	specifier string,
) []*importedModule {
	var modules []*importedModule

	for _, folder := range manifests.startFolders(importing) {
		if !strings.HasPrefix(specifier, entryMark) {
			modules = append(modules, newImportedModule(folder, specifier))

			continue
		}

		around := nearestManifest(manifests.program, folder)
		for _, target := range manifests.targetsOf(around, manifests.fields(around)["imports"], specifier) {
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

// isMatchedInTwoWays reports whether programs can follow different keys of "exports" or
// "imports" for a name: a key that ends with a / names a folder for TypeScript and webpack and
// nothing for Node.js, and a * that stands for nothing matches only for some of them.
func isMatchedInTwoWays(entries any, name string) bool {
	mapped, isMap := entries.(*orderedEntries)
	if !isMap || matchEntry(mapped.keys, name).key == name {
		return false
	}

	return slices.ContainsFunc(mapped.keys, func(key string) bool {
		return strings.HasSuffix(key, separator) && strings.HasPrefix(name, key)
	}) || slices.ContainsFunc(matchPatterns(mapped.keys, name), func(match keyMatch) bool { return match.text == "" })
}

// hasEntryFor reports whether some program can follow a key of "imports" for a name.
func hasEntryFor(entries any, name string) bool {
	mapped, isMap := entries.(*orderedEntries)
	if !isMap {
		return entries != nil
	}

	return matchEntry(mapped.keys, name).key != "" || isMatchedInTwoWays(entries, name)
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

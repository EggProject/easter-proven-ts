package analyze

import (
	"path"
	"slices"
	"strings"
	"unicode"

	shimast "github.com/microsoft/typescript-go/shim/ast"
	shimtspath "github.com/microsoft/typescript-go/shim/tspath"

	"github.com/EggProject/easter-proven-ts/packages/plugin/go/settings"
)

// TypeScript says which file it reads for an import, and whoever runs the program
// decides which one runs. This file lists every place to which an import can lead and
// says what stands there. An import passes only when each of its places is shown to
// hold nothing that nobody has read: what is not shown is refused.

// singleElement is the length of a list with one element.
const singleElement = 1

// placeKind says what stands at a place.
type placeKind int

const (
	// unknownPlace is the zero value, so that a case nobody has thought of is refused.
	unknownPlace placeKind = iota
	// emptyPlace has no file and no folder that a runner can take for the name.
	emptyPlace
	// installedPlace is in an installed or an excluded package.
	installedPlace
	// analysedPlace is a source that the plugin analyses, or what TypeScript writes
	// for it.
	analysedPlace
	// dataPlace is a file that never runs: the one that a declaration file describes.
	dataPlace
)

// importedPlace is a place to which an import can lead.
type importedPlace struct {
	// path is the place itself, or what stands there and nobody has read.
	path string
	// name is a text that programs read in different ways, or "".
	name string
	kind placeKind
	// isNamed says that a package.json names the place, so that a runner takes this
	// one or stops. Another place is only one of those where it looks.
	isNamed bool
	// isPackage says that path is the folder of a package.
	isPackage bool
}

// isRefused reports whether an import whose types come from an installed package must not
// lead to the place.
func (place importedPlace) isRefused() bool {
	switch place.kind {
	case installedPlace, analysedPlace, dataPlace:
		return false
	case emptyPlace, unknownPlace:
		return place.kind == unknownPlace || place.isNamed
	default:
		return true
	}
}

// unknownAt is a place that is refused.
func unknownAt(name string, isNamed bool) importedPlace {
	return importedPlace{path: name, name: "", kind: unknownPlace, isNamed: isNamed, isPackage: false}
}

// placeReader reads the places of the imports of one file.
type placeReader struct {
	analyzer  *Analyzer
	files     *projectFiles
	importing *shimast.SourceFile
	// isData reports whether the file at a real path is known to be data.
	isData func(name string) bool
	read   string
	// projects are the folders of the output that count for the import.
	projects []outputFolders
	// endings are what "moduleSuffixes" puts before the extension of a file.
	endings []string
	// readsPackage says that TypeScript takes the types from an installed package, whose
	// real folder is read. The folder is "" for types that a package declares by a name.
	readsPackage bool
	// isOther is that of foundModule.
	isOther bool
}

// places returns every place to which a specifier can lead.
func (reader *placeReader) places(specifier string) []importedPlace {
	var places []importedPlace

	manifests := reader.files.manifests

	for _, folder := range manifests.startFolders(reader.importing) {
		if unreadable := manifests.unreadableAbove(folder); unreadable != "" {
			places = append(places, unknownAt(path.Join(unreadable, settings.PackageFile), true))

			continue
		}

		places = append(places, reader.placesFrom(folder, specifier)...)
	}

	return places
}

// placesFrom returns the places of a specifier for one folder in which the search starts:
// those of its modules, and those of each module that a package.json or a tsconfig.json puts in
// their place.
func (reader *placeReader) placesFrom(folder, specifier string) []importedPlace {
	manifests := reader.files.manifests
	named := newImportedModule(folder, specifier)

	waiting, places := reader.modulesNamed(nearestManifest(manifests.program, folder), named)
	if !slices.Contains(waiting, named) {
		places = append(places, reader.placesWithoutModule(folder, named)...)
		waiting = append(waiting, reader.modulesInPlaceOf(folder, named)...)
	}

	seen := map[importedModule]bool{}

	for len(waiting) > settings.EmptyLength {
		module := waiting[settings.FirstElement]
		waiting = waiting[singleElement:]

		if !seen[*module] {
			seen[*module] = true

			places = append(places, reader.placesOfModule(module)...)
			places = append(places, reader.placesWithoutModule(folder, module)...)
			waiting = append(waiting, reader.modulesInPlaceOf(folder, module)...)
		}
	}

	return places
}

// modulesNamed returns the modules for which a module stands: itself, or for a name such as
// #shop those that its entry in "imports" of the package.json in a folder gives. When programs
// follow different entries, the package.json is a place that is not known.
func (reader *placeReader) modulesNamed(around string, named *importedModule) ([]*importedModule, []importedPlace) {
	if !strings.HasPrefix(named.name, entryMark) {
		return []*importedModule{named}, nil
	}

	manifests := reader.files.manifests
	entries := manifests.fields(around)["imports"]

	if !hasEntryFor(entries, named.name) {
		// Every runner that asks the package.json stops here. "paths" can still lead to a file.
		return nil, []importedPlace{{
			path: path.Join(around, settings.PackageFile), name: "", kind: emptyPlace, isNamed: false, isPackage: false,
		}}
	}

	targets := manifests.targetsOf(around, entries, named.name)
	if len(targets) == settings.EmptyLength || isMatchedInTwoWays(entries, named.name) {
		return nil, []importedPlace{unknownAt(path.Join(around, settings.PackageFile), true)}
	}

	modules := make([]*importedModule, settings.EmptyLength, len(targets))

	for _, target := range targets {
		module := newImportedModule(around, target)
		module.isEntry = true
		modules = append(modules, module)
	}

	return modules, nil
}

// placesOfModule returns the places of a module that an import or a package.json names.
func (reader *placeReader) placesOfModule(module *importedModule) []importedPlace {
	switch {
	case module.isConfigured:
		return []importedPlace{reader.placeAt(module.path, false)}
	case hasScheme(module.name):
		return []importedPlace{placeOfAddress(module)}
	case !isPlainPath(module.name) && (reader.read == "" || !reader.files.isOwnFolder(reader.read)):
		return []importedPlace{{
			path: module.path, name: module.name, kind: unknownPlace, isNamed: true, isPackage: false,
		}}
	case module.path == "":
		return reader.placesInPackages(module)
	case module.isEntry:
		return []importedPlace{reader.placeAt(module.path, true)}
	default:
	}

	var places []importedPlace
	for _, name := range reader.analyzer.sameInRoots(reader.importing, module.path) {
		places = append(places, reader.placeAt(name, false))
	}

	return places
}

// placeOfAddress is the place of a module with a web address. One in a package.json has to name
// a module that is known to be no part of the project. An address in an import that a package
// declares, such as virtual:icons, belongs to a plugin of a bundler.
func placeOfAddress(module *importedModule) importedPlace {
	place := importedPlace{path: "", name: module.name, kind: unknownPlace, isNamed: true, isPackage: false}
	if isOutsideAddress(module.name) || !module.isEntry && !holdsCode(module.name) {
		place.kind = installedPlace
	}

	return place
}

// placesInPackages returns the places of a package: every folder node_modules above
// that has it counts until one is shown to hold the module, because runners differ in
// where they stop.
func (reader *placeReader) placesInPackages(module *importedModule) []importedPlace {
	manifests := reader.files.manifests

	if around := manifests.packageAround(module); around != "" {
		return reader.placesInFolder(around, module)
	}

	var places []importedPlace

	folders := slices.Clone(manifests.modulesAbove(module.folder))
	for index, modules := range folders {
		folders[index] = path.Join(modules, module.packageName)
		places = append(places, reader.filesBeside(folders[index])...)
	}

	folders = slices.DeleteFunc(folders, func(folder string) bool { return !folderExists(manifests.program, folder) })
	for _, folder := range folders {
		places = append(places, reader.placesInFolder(folder, module)...)
		if reader.endsAt(folder, module) {
			return places
		}
	}

	if len(folders) > settings.EmptyLength {
		return places
	}

	return append(places, importedPlace{
		path: path.Join(module.folder, settings.NodeModules, module.packageName), name: "", kind: emptyPlace,
		isNamed: module.isEntry && !reader.readsPackage, isPackage: true,
	})
}

// endsAt reports whether no runner looks behind an installed folder for a module.
func (reader *placeReader) endsAt(folder string, module *importedModule) bool {
	return reader.readsPackage && !reader.isOwnPackage(folder) && reader.files.manifests.holds(folder, module.inPackage)
}

// isOwnPackage reports whether a folder is that of a package of the project other than the
// one that TypeScript reads.
func (reader *placeReader) isOwnPackage(folder string) bool {
	found := realPath(reader.files.program, folder)

	return found != reader.read && reader.files.isOwnFolder(found)
}

// placesInFolder returns the places of a module in one folder of its package.
func (reader *placeReader) placesInFolder(folder string, module *importedModule) []importedPlace {
	inPackage := path.Join(folder, module.inPackage)

	switch {
	case movedPath(inPackage, folder, folder) == "":
		return []importedPlace{reader.placeAt(inPackage, true)}
	case !reader.readsPackage:
		return reader.placesInPackage(folder, module)
	case reader.isOther && reader.files.isOwnFolder(realPath(reader.files.program, folder)) &&
		!reader.isOwnPackage(folder):
		return reader.otherPlacesInPackage(folder, module)
	case !reader.isOwnPackage(folder):
		return []importedPlace{{path: folder, name: "", kind: installedPlace, isNamed: false, isPackage: true}}
	default:
		return []importedPlace{reader.placeOfOwnPackage(folder, module)}
	}
}

// otherPlacesInPackage returns the places of a module in the package of the project that
// TypeScript reads for another module. Where no file stands nothing runs.
func (reader *placeReader) otherPlacesInPackage(folder string, module *importedModule) []importedPlace {
	fields := reader.files.manifests.fields(folder)
	if hasExports(fields) && !hasEntryFor(fields[exportsField], entryOf(module.inPackage)) {
		return nil
	}

	return slices.DeleteFunc(reader.placesInPackage(folder, module), func(place importedPlace) bool {
		return place.kind == emptyPlace
	})
}

// filesBeside returns the files of the project that stand in a folder node_modules with
// the name of a package, such as a link node_modules/shop.js: "require" takes one before
// the folder of the package.
func (reader *placeReader) filesBeside(folder string) []importedPlace {
	var places []importedPlace

	for _, name := range reader.files.manifests.filesNamed(folder, reader.endings) {
		if reader.isUnread(name) {
			places = append(places, unknownAt(name, false))
		}
	}

	return places
}

// placeOfOwnPackage is the place of a package of the project while TypeScript reads
// another package. Only a file of data in it is right.
func (reader *placeReader) placeOfOwnPackage(folder string, module *importedModule) importedPlace {
	place := importedPlace{
		path: realPath(reader.files.program, folder), name: "", kind: unknownPlace, isNamed: false, isPackage: true,
	}

	places := reader.placesInPackage(folder, module)
	if len(places) > settings.EmptyLength && !slices.ContainsFunc(places, func(place importedPlace) bool {
		return place.kind != dataPlace
	}) {
		place.kind = dataPlace
	}

	return place
}

// placesInPackage returns the places of a path in one folder of a package: the path
// itself, or the targets of "exports".
func (reader *placeReader) placesInPackage(folder string, module *importedModule) []importedPlace {
	manifests := reader.files.manifests
	fields := manifests.fields(folder)

	switch {
	case !manifests.isReadable(folder):
		return []importedPlace{unknownAt(folder, true)}
	case module.inPackage == "" || !hasExports(fields):
		return []importedPlace{
			reader.placeAt(path.Join(folder, module.inPackage), module.isEntry || module.inPackage == ""),
		}
	default:
	}

	targets := manifests.targetsOf(folder, fields[exportsField], entryOf(module.inPackage))
	if len(targets) == settings.EmptyLength || isMatchedInTwoWays(fields[exportsField], entryOf(module.inPackage)) {
		return []importedPlace{unknownAt(folder, true)}
	}

	places := make([]importedPlace, settings.EmptyLength, len(targets))

	for _, target := range targets {
		places = append(places, reader.placeOfTarget(folder, target))
	}

	return places
}

func (reader *placeReader) placeOfTarget(folder, target string) importedPlace {
	name := newImportedModule(folder, "./"+target).path
	if !isPlainPath(target) {
		return unknownAt(name, true)
	}

	return reader.placeAt(name, true)
}

// placeAt says what stands at a path. Everything there that has its name, with any
// extension, has to be known: runners add different ones. The sources of the folder of the
// output count too, so that nothing changes with a build. Runners add the extension of JSON
// last, so it counts only where nothing else stands.
func (reader *placeReader) placeAt(name string, isNamed bool) importedPlace {
	place := reader.placeWithoutJSON(name, isNamed)

	json := name + jsonExtension
	if place.kind == emptyPlace && fileExists(reader.files.program, json) {
		place.path, place.kind = json, reader.kindOfFile(json, true)
	}

	return place
}

func (reader *placeReader) placeWithoutJSON(name string, isNamed bool) importedPlace {
	place := importedPlace{path: name, name: "", kind: emptyPlace, isNamed: isNamed, isPackage: false}

	if actual := realPlace(reader.files.program, name); reader.files.isAnalysed(actual) {
		place.kind = analysedPlace

		// Every runner takes a file with the whole name first.
		if fileExists(reader.files.program, name) {
			return place
		}
	} else if reader.isData(actual) {
		place.kind = dataPlace
	}

	for _, one := range reader.withSources(name) {
		found := reader.kindsAt(one)
		if found.kind == unknownPlace {
			found.isNamed = isNamed

			return found
		}

		place.kind = moreThanData(place.kind, found.kind)
	}

	return place
}

// withSources returns a path, and those among the sources that have this place in the output.
func (reader *placeReader) withSources(name string) []string {
	names := []string{name}

	for _, project := range reader.projects {
		if source := project.sourcePath(name); source != "" {
			names = append(names, source)
		}
	}

	return names
}

// kindsAt is placeAt for the files and the folder with one name.
func (reader *placeReader) kindsAt(name string) importedPlace {
	place := importedPlace{path: name, name: "", kind: emptyPlace, isNamed: false, isPackage: false}

	for _, file := range reader.files.manifests.filesNamed(name, reader.endings) {
		kind := reader.kindOfFile(file, file == name)
		if kind == unknownPlace {
			return unknownAt(file, false)
		}

		place.kind = moreThanData(place.kind, kind)
	}

	if folderExists(reader.files.program, name) {
		inFolder := reader.placeOfFolder(name)
		if inFolder.kind == unknownPlace {
			return inFolder
		}

		place.kind = moreThanData(place.kind, inFolder.kind)
	}

	return place
}

// moreThanData returns the kind of a place that holds two things: code counts before
// data, and everything before nothing.
func moreThanData(one, other placeKind) placeKind {
	if one == emptyPlace || one == dataPlace && other != emptyPlace {
		return other
	}

	return one
}

// kindOfFile says what a file is that has the name of a place, or the name with
// another extension. The second is emptyPlace when no program runs such a file.
func (reader *placeReader) kindOfFile(name string, isPlace bool) placeKind {
	found := realPath(reader.files.program, name)

	switch {
	case reader.files.isAnalysed(found):
		return analysedPlace
	case !reader.files.isOwnFolder(path.Dir(found)):
		return installedPlace
	case isPlace && !isScript(found) && reader.isData(found):
		return dataPlace
	case !isPlace && neverRuns(name) && neverRuns(found):
		return emptyPlace
	default:
		return unknownPlace
	}
}

// placeOfFolder says what a folder at a place holds. A package.json, whose fields could name
// any file, is not known, and neither is an index file that nobody reads. Runners take
// index.json last, and in a folder without any index they find nothing.
func (reader *placeReader) placeOfFolder(folder string) importedPlace {
	program := reader.files.program
	place := importedPlace{path: folder, name: "", kind: emptyPlace, isNamed: false, isPackage: false}

	if !reader.files.isOwnFolder(realPath(program, folder)) {
		place.kind = installedPlace

		return place
	}

	files := reader.files.manifests.filesNamed(path.Join(folder, indexName), reader.endings)
	if fileExists(program, path.Join(folder, settings.PackageFile)) || slices.ContainsFunc(files, reader.isUnread) {
		return unknownAt(folder, false)
	}

	json := path.Join(folder, indexName+jsonExtension)

	switch {
	case slices.ContainsFunc(files, func(name string) bool { return reader.kindOfFile(name, false) != emptyPlace }):
		place.kind = analysedPlace
	case fileExists(program, json):
		place.path, place.kind = json, reader.kindOfFile(json, true)
	case !reader.readsPackage:
		// Data has the name of a folder here, so the folder is in its way.
		return unknownAt(folder, false)
	default:
	}

	return place
}

// isUnread reports whether a runner can take a file for a name without its extension while
// nobody has read it.
func (reader *placeReader) isUnread(name string) bool {
	return reader.kindOfFile(name, false) == unknownPlace
}

// neverRuns reports whether no program runs a file with this name when an import names
// it without its extension. An extension that is not in the list counts as one of code.
func neverRuns(name string) bool {
	lower := strings.ToLower(name)

	return shimtspath.IsDeclarationFileName(lower) || slices.Contains(settings.ExtensionsOfData(), path.Ext(lower))
}

// isNamedAs reports whether a runner can take a file for a name: one with the same name, or
// with one more extension, also in place of that of a script, such as patch.mjs and patch.js.js
// for patch.js. Endings such as .ios count before the extension when a tool or
// "moduleSuffixes" knows them; those of patch.test.ts and patch.js.map no tool adds.
func isNamedAs(file, name string, endings []string) bool {
	file, name = commonForm(file), commonForm(name)
	names := []string{name}

	if isScript(name) {
		names = append(names, strings.TrimSuffix(name, path.Ext(name)))
	}

	return slices.ContainsFunc(names, func(one string) bool {
		added, starts := strings.CutPrefix(file, one)

		return starts && (added == "" || isAdded(added) || slices.ContainsFunc(endings, func(ending string) bool {
			extension, isEnding := strings.CutPrefix(added, commonForm(ending))

			return isEnding && isAdded(extension)
		}))
	})
}

// isAdded reports whether a tool can add a text to a path: one extension, or one behind the
// name of a platform.
func isAdded(text string) bool {
	extension, isExtension := strings.CutPrefix(text, currentFolder)

	return isExtension && !strings.Contains(extension, currentFolder) || slices.Contains(extensionsOfTools(), text)
}

// otherLetter stands in a compared name for each letter that can be written in several ways.
const otherLetter = '?'

// commonForm returns what the spellings of one name share in every file system. Some of them
// ignore the case, or whether a letter with an accent is one character or two; a letter that
// can have an accent is therefore only counted. A Chinese character has one spelling.
func commonForm(name string) string {
	var common []rune

	for _, character := range strings.ToLower(name) {
		switch {
		case character <= unicode.MaxASCII || unicode.Is(unicode.Han, character):
			common = append(common, character)
		case unicode.IsMark(character) && len(common) > settings.EmptyLength:
			common[len(common)-singleElement] = otherLetter
		default:
			common = append(common, otherLetter)
		}
	}

	return string(common)
}

// filesNamed returns the files in the folder of a path that a runner can take for it
// (isNamedAs), the one with the whole name first, because every runner prefers it.
func (manifests *packageManifests) filesNamed(name string, endings []string) []string {
	folder, base := path.Dir(name), path.Base(name)

	listed, isListed := manifests.listed[folder]
	if !isListed {
		listed = map[rune][]string{}

		entries := manifests.program.TSProgram.Host().FS().
			GetAccessibleEntries(shimtspath.RootedDirectoryPath(folder))
		for _, file := range entries.Files {
			key := firstLetter(file)
			listed[key] = append(listed[key], file)
		}

		manifests.listed[folder] = listed
	}

	var named []string

	for _, file := range listed[firstLetter(base)] {
		switch {
		case file == base:
			named = slices.Insert(named, settings.FirstElement, name)
		case isNamedAs(file, base, endings):
			named = append(named, path.Join(folder, file))
		default:
		}
	}

	return named
}

// firstLetter is the key of a file name in the list of its folder: a file and the name for
// which a runner can take it have the same one.
func firstLetter(name string) rune {
	for _, character := range commonForm(name) {
		return character
	}

	return otherLetter
}

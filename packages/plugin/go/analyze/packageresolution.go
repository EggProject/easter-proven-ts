package analyze

import (
	"maps"
	"path"
	"slices"
	"strings"

	shimast "github.com/microsoft/typescript-go/shim/ast"
	shimtspath "github.com/microsoft/typescript-go/shim/tspath"
	"github.com/samchon/ttsc/packages/ttsc/driver"

	"github.com/EggProject/easter-proven-ts/packages/plugin/go/settings"
)

// Node.js and the bundlers do not always run the same file for the same import: a
// bundler reads more fields of a package.json, tries more extensions, and puts files for
// browsers in the place of others. This file finds every file that one of them can take.
//
// https://nodejs.org/api/modules.html, https://webpack.js.org/configuration/resolve,
// https://esbuild.github.io/api/#main-fields, https://vite.dev/config/shared-options.

// mainMember is the field of a package.json with the file that Node.js runs, and the member of
// require and of import.meta with the one that it started.
const mainMember = "main"

// extensionsOfTools are the extensions that a bundler tries for a path without one, and
// that require does not.
func extensionsOfTools() []string {
	return []string{
		moduleExtension, commonExtension, ".jsx",
		typeScriptExtension, typeScriptMarkupExtension, typeScriptModuleExtension, typeScriptCommonExtension,
		".web.js", ".native.js", ".ios.js", ".android.js", ".windows.js", ".macos.js",
	}
}

// harmlessExtensions are the ends of the files beside price.js that no tool takes for
// ./price: types, documents, and data, which every tool tries after JavaScript. A project can
// give its tool every other one, such as .prod.js.
func harmlessExtensions() []string {
	return strings.Fields(".d.ts .d.mts .d.cts .map .flow .md .txt .html .css .json .node .min.js .test.js .spec.js")
}

// fieldsOfBundlers are the fields that bundlers read without a setting in the project.
func fieldsOfBundlers() []string {
	return strings.Fields("module browser jsnext:main jsnext react-native alias")
}

// otherFields are the fields with a text that name no file that an import runs. Only a
// page that takes the package from a server for packages reads the last two.
func otherFields() []string {
	return []string{
		nameMember, "version", "description", "type", "types", "typings", "bin", "license", "author", "homepage",
		"repository", "bugs", "funding", "packageManager", "unpkg", "jsdelivr",
	}
}

// filesFor returns the files that a runner can take for a path, first the one of
// require, or "" in its place when require finds none.
func (manifests *packageManifests) filesFor(name string) []string {
	files := append([]string{manifests.loadedFile(name)}, manifests.filesOfTools(name)...)

	if folderExists(manifests.program, name) && !manifests.isFile(name) {
		files = append(files, manifests.filesForBundlers(name, slices.Sorted(maps.Keys(manifests.fields(name))))...)
	}

	return files
}

// isFile reports whether require takes a file for a path, and no folder.
func (manifests *packageManifests) isFile(name string) bool {
	return slices.ContainsFunc(append(withExtensions(name), name), manifests.hasFile)
}

// filesOfTools returns the files that a path without an extension names only for some
// bundlers.
func (manifests *packageManifests) filesOfTools(name string) []string {
	if manifests.hasFile(name) {
		return nil
	}

	files := manifests.filesWithExtensions(name)
	if index := path.Join(name, indexName); folderExists(manifests.program, name) &&
		slices.Contains(append(withExtensions(index), ""), manifests.loadedFile(name)) {
		files = append(files, manifests.filesWithExtensions(index)...)
	}

	return files
}

// filesWithExtensions are the files whose name is a path and an extension that a tool can add.
func (manifests *packageManifests) filesWithExtensions(place string) []string {
	var files []string

	// Those that are not there are noted, because one that comes later changes the answer.
	for _, extension := range extensionsOfTools() {
		if manifests.hasFile(place + extension) {
			files = append(files, place+extension)
		}
	}

	return append(files, manifests.siblingsOf(place)...)
}

// siblingsOf are the files beside a path without an extension whose names are the path and an
// extension that a tool can add, except those of extensionsOfTools and of require.
// A bundler that keeps its results does not see such a file that comes later, because ttsc
// takes files as inputs and no folder.
func (manifests *packageManifests) siblingsOf(name string) []string {
	folder := path.Dir(name)

	named, isKnown := manifests.siblings[folder]
	if !isKnown {
		named = filesByStart(manifests.program, folder)
		manifests.siblings[folder] = named
	}

	return slices.DeleteFunc(slices.Clone(named[path.Base(name)]), func(file string) bool {
		extension := strings.TrimPrefix(file, name)

		return extension == javaScriptExtension || slices.Contains(extensionsOfTools(), extension) ||
			slices.ContainsFunc(harmlessExtensions(), func(end string) bool {
				return strings.HasSuffix(extension, end)
			})
	})
}

// filesByStart are the files of a folder by each start of their name that ends before a point.
func filesByStart(program *driver.Program, folder string) map[string][]string {
	named := map[string][]string{}

	entries := program.TSProgram.Host().FS().GetAccessibleEntries(shimtspath.RootedDirectoryPath(folder))
	for _, file := range entries.Files {
		for place, character := range file {
			if character == '.' {
				named[file[:place]] = append(named[file[:place]], path.Join(folder, file))
			}
		}
	}

	return named
}

// filesForBundlers are the files that the fields of a package.json name. Each bundler has
// its own list of fields, which a project can change, so every field counts. One that
// bundlers read by themselves gives a path also when no JavaScript is there.
func (manifests *packageManifests) filesForBundlers(folder string, names []string) []string {
	var files []string

	fields := manifests.fields(folder)

	for _, name := range names {
		entry, isText := fields[name].(string)
		if !isText || slices.Contains(otherFields(), name) {
			continue
		}

		files = append(files, manifests.filesOfField(name, folder, entry)...)
	}

	return files
}

func (manifests *packageManifests) filesOfField(name, folder, entry string) []string {
	place := path.Join(folder, entry)
	loaded := manifests.loadedFile(place)
	isRead := slices.Contains(fieldsOfBundlers(), name)

	switch {
	case !isPlainPath(entry) && (isRead || name == mainMember):
		// On one system a \ separates folders, and on another it is a part of a name.
		return []string{place}
	case loaded != "" && isJavaScript(loaded):
		return append([]string{loaded}, manifests.filesOfTools(place)...)
	case isRead:
		return []string{place}
	default:
		return nil
	}
}

// whyOtherFilesRun is why a tool can run other files of a package than the loaded ones.
func (analyzer *Analyzer) whyOtherFilesRun(packaged *Analyzer, folder string) otherFiles {
	known, isKnown := analyzer.packages.otherFiles[folder]
	if !isKnown {
		known = analyzer.readOtherFiles(packaged, folder)
		analyzer.packages.otherFiles[folder] = known
	}

	return known
}

func (analyzer *Analyzer) readOtherFiles(packaged *Analyzer, folder string) otherFiles {
	others := otherFiles{unread: "", replaced: ""}

	files := analyzer.packages.files[folder]

	if slices.ContainsFunc(foldersOf(files, folder), func(place string) bool {
		return analyzer.projectFiles.manifests.replacesFile(packaged.program, place)
	}) {
		others.replaced = "a field of a package.json puts other files in the place of these"
	}

	for _, file := range files {
		if reason := analyzer.whyOneFileIsNotKnown(packaged, file, folder); reason != "" {
			others.unread = reason

			break
		}
	}

	return others
}

// whyOneFileIsNotKnown is the reason for which the text of a file, or a file that it
// imports, is not the one that runs, or lies outside of the folder of its package, or for
// which the functions of JavaScript itself are not known, or "".
func (analyzer *Analyzer) whyOneFileIsNotKnown(packaged *Analyzer, file *shimast.SourceFile, folder string) string {
	name := path.Base(string(file.FileName()))

	if analyzer.packages.misread[string(file.FileName())] {
		return "the text of " + name + " cannot be read"
	}

	if change := packaged.changeOfBuiltIns(file); change != nil {
		return analyzer.location(file, change) + " can change a function of JavaScript itself"
	}

	if slices.ContainsFunc(modulesOf(file), func(specifier *shimast.Node) bool {
		return isRelative(specifier.Text()) &&
			!isInFolder(path.Join(path.Dir(string(file.FileName())), specifier.Text()), folder)
	}) {
		return name + " imports a file outside of the package"
	}

	return analyzer.whyImportIsNotKnown(packaged, file, folder)
}

func (analyzer *Analyzer) whyImportIsNotKnown(packaged *Analyzer, file *shimast.SourceFile, folder string) string {
	name := path.Base(string(file.FileName()))

	if other := analyzer.importByOtherName(file, folder); other != "" {
		return name + " takes a file of its own package with " + other
	}

	if several := analyzer.importOfSeveral(file); several != "" {
		return "tools take different files for " + several
	}

	if unread := analyzer.importOfUnread(packaged.program, file); unread != "" {
		return "the file that " + name + " takes with " + unread + " is not read"
	}

	return ""
}

// importOfUnread is the first path that a file imports and that names a folder, or a file
// that is not the one which TypeScript read, or a name that Node.js decodes or splits, or "".
// TypeScript reads no data, and for data without its extension it can find another file.
func (analyzer *Analyzer) importOfUnread(program *driver.Program, file *shimast.SourceFile) string {
	folder := path.Dir(string(file.FileName()))

	for _, specifier := range modulesOf(file) {
		if !isRelative(specifier.Text()) {
			continue
		}

		loaded := analyzer.projectFiles.manifests.loadedFile(path.Join(folder, specifier.Text()))
		if namesFolder(specifier.Text()) || !isPlainPath(specifier.Text()) ||
			!isReadAs(string(findModule(program, file, specifier).path), loaded) {
			return specifier.Text()
		}
	}

	return ""
}

func isReadAs(read, loaded string) bool {
	return read == loaded || read == "" && path.Ext(loaded) == jsonExtension
}

// importByOtherName is the first import of a file by the name that a package.json of its
// package states, or "". The folder of the package has another name after
// npm install pricing@npm:real-pricing, and Node.js follows the package.json.
func (analyzer *Analyzer) importByOtherName(file *shimast.SourceFile, folder string) string {
	own := map[string]bool{}

	for _, place := range foldersOf([]*shimast.SourceFile{file}, folder) {
		if name, isText := analyzer.projectFiles.manifests.fields(place)[nameMember].(string); isText {
			own[name] = true
		}
	}

	for _, specifier := range modulesOf(file) {
		if own[newImportedModule("", specifier.Text()).packageName] {
			return specifier.Text()
		}
	}

	return ""
}

// namesFolder reports whether a specifier can only name a folder, for which a runner never
// adds an extension, while TypeScript does.
func namesFolder(specifier string) bool {
	last := path.Base(specifier)

	return strings.HasSuffix(specifier, separator) || last == currentFolder || last == folderAbove
}

// isInFolder reports whether a path is a folder or lies in it.
func isInFolder(name, folder string) bool {
	return name == folder || strings.HasPrefix(name, folder+separator)
}

// foldersAround are those of some folders that a path is or lies in, the nearest first.
func foldersAround(name string, folders map[string]bool) []string {
	var around []string

	for place, below := name, ""; place != below; place, below = path.Dir(place), place {
		if folders[place] {
			around = append(around, place)
		}
	}

	return around
}

// foldersOf are the folders around the files of a package, up to its own folder.
func foldersOf(files []*shimast.SourceFile, folder string) []string {
	folders := map[string]bool{folder: true}

	for _, file := range files {
		for place := path.Dir(string(file.FileName())); !folders[place]; place = path.Dir(place) {
			folders[place] = true
		}
	}

	return slices.Sorted(maps.Keys(folders))
}

// replacesFile reports whether a field of a package.json names another file, or none, for
// a loaded one, as "browser" does. A project can give its bundler any field for this.
func (manifests *packageManifests) replacesFile(program *driver.Program, folder string) bool {
	isLoaded := func(name string) bool {
		loaded := manifests.loadedFile(path.Join(folder, name))

		return loaded != "" && program.SourceFile(loaded) != nil
	}

	for field, content := range manifests.fields(folder) {
		if slices.ContainsFunc(replacedNames(field, content), isLoaded) {
			return true
		}
	}

	return false
}

// replacesPackage reports whether the package.json in a folder of the project puts something
// else in the place of an installed package or of one of its files.
func (manifests *packageManifests) replacesPackage(folder, packageName string) bool {
	manifests.choosing[folder] = true

	for field, content := range manifests.fields(folder) {
		if slices.ContainsFunc(replacedNames(field, content), func(name string) bool {
			return newImportedModule("", name).packageName == packageName ||
				strings.Contains(name+separator, settings.NodeModules+separator+packageName+separator)
		}) {
			return true
		}
	}

	return false
}

// replacedNames are the names in the place of which a field of a package.json can put
// something else. Only a path is one of them in a field that no bundler reads by itself,
// because a name such as that of a command in "bin" replaces nothing.
func replacedNames(field string, content any) []string {
	replaced, isMap := content.(map[string]any)
	if !isMap {
		return nil
	}

	names := slices.Collect(maps.Keys(replaced))
	if slices.Contains(fieldsOfBundlers(), field) {
		return names
	}

	return slices.DeleteFunc(names, func(name string) bool { return !isRelative(name) })
}

// importOfSeveral is the first import of a file for which tools take different files of
// the package, or "".
func (analyzer *Analyzer) importOfSeveral(file *shimast.SourceFile) string {
	folder := path.Dir(string(file.FileName()))

	for _, specifier := range modulesOf(file) {
		isPath := isRelative(specifier.Text())
		if isPath && analyzer.projectFiles.manifests.namesSeveralFiles(path.Join(folder, specifier.Text())) ||
			!isPath && isWithinPackage(file, specifier.Text()) {
			return specifier.Text()
		}
	}

	return ""
}

// namesSeveralFiles reports whether tools take different files for a path.
func (manifests *packageManifests) namesSeveralFiles(name string) bool {
	files := manifests.filesFor(name)

	return slices.ContainsFunc(files, func(file string) bool { return file != files[settings.FirstElement] })
}

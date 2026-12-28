package analyze

import (
	"maps"
	"path"
	"slices"
	"strings"

	shimast "github.com/microsoft/typescript-go/shim/ast"
	"github.com/samchon/ttsc/packages/ttsc/driver"

	"github.com/EggProject/easter-proven-ts/packages/plugin/go/settings"
)

// Node.js and the bundlers do not always run the same file for the same import: a
// bundler reads more fields of a package.json, tries more extensions, and puts files for
// browsers in the place of others. This file finds every file that one of them can take.
//
// https://nodejs.org/api/modules.html, https://webpack.js.org/configuration/resolve,
// https://esbuild.github.io/api/#main-fields, https://vite.dev/config/shared-options.

// extensionsOfTools are the extensions that a bundler tries for a path without one, and
// that require does not.
func extensionsOfTools() []string {
	return []string{moduleExtension, ".jsx", ".web.js", ".native.js", ".ios.js", ".android.js"}
}

// fieldsOfBundlers are the fields that bundlers read without a setting in the project.
func fieldsOfBundlers() []string {
	return strings.Fields("module browser jsnext:main jsnext react-native")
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

	var files []string

	for _, extension := range extensionsOfTools() {
		for _, place := range []string{name + extension, path.Join(name, indexName+extension)} {
			if manifests.hasFile(place) {
				files = append(files, place)
			}
		}
	}

	return files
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

		place := path.Join(folder, entry)
		loaded := manifests.loadedFile(place)

		switch {
		case loaded != "" && isJavaScript(loaded):
			files = append(files, loaded)
			files = append(files, manifests.filesOfTools(place)...)
		case slices.Contains(fieldsOfBundlers(), name):
			files = append(files, place)
		default:
		}
	}

	return files
}

// isConditionOfTools reports whether a tool sets a condition of "exports" without a setting
// in the project.
func isConditionOfTools(condition string) bool {
	conditions := strings.Fields("node node-addons import require module-sync default module browser development " +
		"production react-native deno bun worker workerd edge-light electron react-server webpack nwjs")

	return slices.Contains(conditions, condition)
}

// unusualFiles are the files that no tool runs without a setting in the project: a field
// or a condition of the package's own counts only for a project that names it.
func (manifests *packageManifests) unusualFiles(files []string, folder string, module *importedModule) []string {
	name := path.Join(folder, module.inPackage)
	usual := append(manifests.filesOfTools(name), manifests.loadedFile(name))
	usual = append(usual, manifests.filesForBundlers(name, append(fieldsOfBundlers(), "main"))...)

	if fields := manifests.fields(folder); hasExports(fields) {
		usual = nil
		for _, target := range manifests.targetsOf(
			folder, fields["exports"], entryOf(module.inPackage), isConditionOfTools,
		) {
			usual = append(usual, path.Join(folder, target))
		}
	}

	return slices.DeleteFunc(slices.Clone(files), func(file string) bool { return slices.Contains(usual, file) })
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

	files := slices.DeleteFunc(packaged.program.SourceFiles(), func(file *shimast.SourceFile) bool {
		return !strings.HasPrefix(string(file.FileName()), folder+separator)
	})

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

	if several := analyzer.importOfSeveral(file); several != "" {
		return "tools take different files for " + several
	}

	if slices.ContainsFunc(file.Imports(), func(specifier *shimast.Node) bool {
		return isRelative(specifier.Text()) &&
			!isInFolder(path.Join(path.Dir(string(file.FileName())), specifier.Text()), folder)
	}) {
		return name + " imports a file outside of the package"
	}

	if unread := analyzer.importOfUnread(packaged.program, file); unread != "" {
		return "the file that " + name + " takes with " + unread + " is not read"
	}

	return ""
}

// importOfUnread is the first path that a file imports and that names a folder, or a file
// that is neither read nor data, or "".
func (analyzer *Analyzer) importOfUnread(program *driver.Program, file *shimast.SourceFile) string {
	folder := path.Dir(string(file.FileName()))

	for _, specifier := range file.Imports() {
		if !isRelative(specifier.Text()) {
			continue
		}

		loaded := analyzer.projectFiles.manifests.loadedFile(path.Join(folder, specifier.Text()))

		if namesFolder(specifier.Text()) ||
			program.SourceFile(loaded) == nil && path.Ext(loaded) != jsonExtension {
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

// replacedNames are the names in the place of which a field of a package.json can put
// something else. Only a path is one of them in a field that no bundler reads by itself,
// because a name such as that of a command in "bin" replaces nothing.
func replacedNames(field string, content any) []string {
	replaced, isMap := content.(map[string]any)
	if !isMap || field == "exports" {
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

	for _, specifier := range file.Imports() {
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

package analyze

import (
	"cmp"
	"iter"
	"path"
	"slices"
	"strings"

	shimast "github.com/microsoft/typescript-go/shim/ast"
	shimcompiler "github.com/microsoft/typescript-go/shim/compiler"
	shimtspath "github.com/microsoft/typescript-go/shim/tspath"
	"github.com/samchon/ttsc/packages/ttsc/driver"

	"github.com/EggProject/easter-proven-ts/packages/plugin/go/settings"
)

// TypeScript looks for types first, in every folder node_modules above a file,
// and for a package without any it takes those of another one: of @types, or of
// a package with the same name further up. Node.js looks for the package itself:
// "import" stops at the nearest folder node_modules/<name>, and "require" goes on
// to the next one when that folder does not hold the file
// (https://nodejs.org/api/esm.html, PACKAGE_RESOLVE, and
// https://nodejs.org/api/modules.html, LOAD_NODE_MODULES). This file finds the
// folders that one of the two can run.

// unreadCode is code that an import can run while TypeScript reads a file of another
// package in its place. Nobody reads that code.
type unreadCode struct {
	// folder is the real folder of a package of the project, or "".
	folder string
	// file is the real path of a file of the project, or "".
	file string
	// name is a name that a program can read in another way, or "".
	name string
}

// unreadCode finds the code of the project that an import can run in place of the
// file that TypeScript reads. The function reports whether the file at a real path
// can be code (canBeCode).
func (files *projectFiles) unreadCode(
	importing *shimast.SourceFile,
	found foundModule,
	isCode func(name string) bool,
) unreadCode {
	if read, inPackage := installedFolder(string(found.path)); inPackage && !namesPath(found.specifier) {
		for _, module := range files.manifests.importedModules(importing, found.specifier) {
			if unread := files.unreadModule(module, realPath(files.program, read), isCode); unread.exists() {
				return unread
			}
		}
	}

	return unreadCode{folder: "", file: "", name: ""}
}

// unreadModule is unreadCode for one module that the import can load, while
// TypeScript reads a package in the given real folder.
func (files *projectFiles) unreadModule(
	module *importedModule,
	read string,
	isCode func(name string) bool,
) unreadCode {
	if !module.isPlain() && !files.isOwnFolder(read) {
		return unreadCode{folder: "", file: "", name: module.name}
	}

	if folder := files.ownPackage(module, read, isCode); folder != "" {
		return unreadCode{folder: folder, file: "", name: ""}
	}

	return unreadCode{folder: "", file: files.unreadFile(module, isCode), name: ""}
}

// exists reports whether there is such code.
func (unread unreadCode) exists() bool {
	return unread.folder != "" || unread.file != "" || unread.name != ""
}

// unreadFile returns the real path of code of the project that an import can
// load by its path, or "" when the plugin analyses it.
func (files *projectFiles) unreadFile(module *importedModule, isCode func(name string) bool) string {
	for _, name := range files.manifests.pathsOutOfPackages(module) {
		loaded := files.manifests.loadedFile(name)
		if loaded == "" {
			continue
		}

		found := realPath(files.program, loaded)
		if files.isOwnFolder(path.Dir(found)) && !files.isAnalysed(found) && isCode(found) {
			return found
		}
	}

	return ""
}

// isAnalysed reports whether the real path of a script is that of a source of the
// project, or the one that TypeScript writes for such a source.
func (files *projectFiles) isAnalysed(name string) bool {
	if files.analysed == nil {
		files.analysed = map[string]bool{}

		for file := range files.sources {
			files.analysed[realPath(files.program, string(file.FileName()))] = true
			files.analysed[realPlace(files.program, writtenFile(files.program, file))] = true
		}
	}

	return files.analysed[name]
}

// writtenFile returns the path of the JavaScript that TypeScript writes for a
// source, or that of the source when it writes none. A project under "references"
// writes its own.
func writtenFile(program *driver.Program, source *shimast.SourceFile) string {
	options := optionsOf(program, source)
	if options.NoEmit.IsTrue() || program.TSProgram.IsSourceFileFromExternalLibrary(source) {
		return string(source.FileName())
	}

	written := shimcompiler.OutputPathsFor(source, options, program.TSProgram)
	if referenced := program.TSProgram.GetRedirectForResolution(source); referenced != nil {
		written = shimcompiler.OutputPathsFor(source, options, referenced)
	}

	return cmp.Or(string(written.JsFilePath()), string(source.FileName()))
}

// ownPackage returns the real folder of the first package of the project that an
// import can run, other than the one that TypeScript reads, or "". A nearer
// folder hides it only when it holds what the import names, and a package can also
// give a file that is no code, such as a stylesheet.
func (files *projectFiles) ownPackage(module *importedModule, read string, isCode func(name string) bool) string {
	folders := files.manifests.packageFolders(module)

	first := slices.IndexFunc(folders, func(folder string) bool {
		found := realPath(files.program, folder)

		return found != read && files.isOwnFolder(found)
	})
	if first == notFound || slices.ContainsFunc(folders[:first], func(nearer string) bool {
		return files.manifests.holds(nearer, module.inPackage)
	}) {
		return ""
	}

	places := files.manifests.placesInPackage(folders[first], module)
	if len(places) > settings.EmptyLength && !slices.ContainsFunc(places, func(place importedPlace) bool {
		// Of a folder too many fields of a package.json decide what runs.
		return !place.isPlain || !fileExists(files.program, place.path) || isCode(realPath(files.program, place.path))
	}) {
		return ""
	}

	return realPath(files.program, folders[first])
}

// holds reports whether it is shown that a folder of a package has the file that
// an import names, so that the search ends there. With "exports" in its
// package.json a target has to name the file, under one condition at least, in a
// way that every program reads alike.
func (manifests *packageManifests) holds(folder, inPackage string) bool {
	fields := manifests.fields(folder)
	if !hasExports(fields) {
		return manifests.loadedFile(path.Join(folder, inPackage)) != ""
	}

	targets := manifests.targetsOf(folder, fields["exports"], entryOf(inPackage))

	return slices.ContainsFunc(targets, func(target string) bool {
		return isPlainPath(target) && fileExists(manifests.program, path.Join(folder, target))
	})
}

// isOwnFolder reports whether a real folder belongs to the project: it is under
// no folder named node_modules and not of an excluded package.
func (files *projectFiles) isOwnFolder(folder string) bool {
	inside := folder + separator
	_, installed := installedPackage(inside)

	return !installed && files.exclusions.packageAt(inside) == ""
}

// packageFolders returns the folders in which a runner looks for the package of a
// module, the nearest first: node_modules/<name> in each folder above, or only
// the package around it when that has this name itself and "exports".
func (manifests *packageManifests) packageFolders(module *importedModule) []string {
	program := manifests.program

	if module.packageName == "" {
		return nil
	}

	if around := nearestManifest(program, module.folder); nameOfPackage(program, around) == module.packageName &&
		hasExports(manifests.fields(around)) {
		return []string{around}
	}

	var found []string

	for folder := range foldersOfModules(module) {
		if folderExists(program, folder) {
			found = append(found, folder)
		}
	}

	return found
}

// foldersOfModules are the places in the folders above a module where its package can be,
// the nearest first.
func foldersOfModules(module *importedModule) iter.Seq[string] {
	return func(yield func(string) bool) {
		for folder := range foldersAbove(module.folder) {
			if !yield(path.Join(folder, settings.NodeModules, module.packageName)) {
				return
			}
		}
	}
}

// foldersAbove are a folder and those around it, the nearest first, up to the root, which is
// C:/ on Windows. There path.Dir goes on to a dot, and the file system refuses a path that
// begins nowhere.
func foldersAbove(folder string) iter.Seq[string] {
	return func(yield func(string) bool) {
		for place, below := folder, ""; place != below; place, below = shimtspath.GetDirectoryPath(place), place {
			if !yield(place) {
				return
			}
		}
	}
}

// pathsOutOfPackages returns the paths of a module that are in no package: that of
// an entry of "imports" that names a file, and one that leads out of its package,
// such as shop/../../src/price.js.
func (manifests *packageManifests) pathsOutOfPackages(module *importedModule) []string {
	if module.path != "" {
		return []string{module.path}
	}

	// Without a .. at its start a path stays in every folder, and nobody has to look
	// for them.
	if !strings.HasPrefix(path.Join(currentFolder, module.inPackage), folderAbove) {
		return nil
	}

	var outside []string

	for _, folder := range manifests.packageFolders(module) {
		if name := path.Join(folder, module.inPackage); movedPath(name, folder, folder) == "" {
			outside = append(outside, name)
		}
	}

	return outside
}

// nameOfPackage returns the name in the package.json of a folder, or "".
// TypeScript remembers the files it has read.
func nameOfPackage(program *driver.Program, folder string) string {
	manifest := program.TSProgram.GetPackageJsonInfo(
		shimtspath.RootedFilePathFromNormalized(path.Join(folder, settings.PackageFile)),
	)
	if manifest == nil {
		return ""
	}

	name, _ := manifest.Contents.Name.GetValue()

	return name
}

// foundPath is the path on which TypeScript found a file, before it followed a
// link in node_modules. With "preserveSymlinks" it follows none.
func foundPath(original, resolved shimtspath.RootedFilePath) shimtspath.RootedFilePath {
	return cmp.Or(original, resolved)
}

// realPath returns the path of a file or folder without links. The file system
// of the program remembers it.
func realPath(program *driver.Program, name string) string {
	return program.TSProgram.Host().FS().Realpath(shimtspath.RootedPath(name)).AsString()
}

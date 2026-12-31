package analyze

import (
	"cmp"
	"iter"
	"path"
	"slices"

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

// holds reports whether it is shown that a folder of a package has the file that
// an import names, so that the search ends there. With "exports" in its
// package.json a target has to name the file, under one condition at least, in a
// way that every program reads alike.
func (manifests *packageManifests) holds(folder, inPackage string) bool {
	fields := manifests.fields(folder)
	if !hasExports(fields) {
		return isPlainPath(inPackage) && manifests.isFoundByAll(path.Join(folder, inPackage))
	}

	targets := manifests.targetsOf(folder, fields[exportsField], entryOf(inPackage))

	return !isMatchedInTwoWays(fields[exportsField], entryOf(inPackage)) &&
		slices.ContainsFunc(targets, func(target string) bool {
			return isPlainPath(target) && fileExists(manifests.program, path.Join(folder, target))
		})
}

// isFoundByAll reports whether every runner finds a file for a path in an installed
// package: the file itself, one with ".js", which is the only extension that all of them
// add, or the module of a folder.
func (manifests *packageManifests) isFoundByAll(name string) bool {
	names := []string{name, path.Join(name, indexName)}
	if entry, isText := manifests.fields(name)[mainMember].(string); isText && isPlainPath(entry) && entry != "" {
		names = append(names, path.Join(name, entry), path.Join(name, entry, indexName))
	}

	return slices.ContainsFunc(names, func(one string) bool {
		return fileExists(manifests.program, one) || fileExists(manifests.program, one+javaScriptExtension)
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

	if around := manifests.packageAround(module); around != "" {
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

// packageAround returns the folder of the package around a module when the module names this
// package and its package.json has "exports", so that every runner ends there, or "".
func (manifests *packageManifests) packageAround(module *importedModule) string {
	around := nearestManifest(manifests.program, module.folder)
	if nameOfPackage(manifests.program, around) != module.packageName || !hasExports(manifests.fields(around)) {
		return ""
	}

	return around
}

// modulesAbove returns the folders node_modules in a folder and above it, the nearest first.
func (manifests *packageManifests) modulesAbove(folder string) []string {
	found, isKnown := manifests.installed[folder]
	if isKnown {
		return found
	}

	if one := path.Join(folder, settings.NodeModules); folderExists(manifests.program, one) {
		found = append(found, one)
	}

	if above := path.Dir(folder); above != folder {
		found = append(found, manifests.modulesAbove(above)...)
	}

	manifests.installed[folder] = found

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
	return program.FS.Realpath(shimtspath.RootedPath(name)).AsString()
}
